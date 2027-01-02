//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"math/bits"
	"sync"

	"gmcs/internal/world"
)

// 末影龙 24 节点路径图（对照反编译 1.21.11/26.3 EnderDragon.findClosestNode /
// findPath 与 DragonHoldingPatternPhase.findNewTarget）。
//
// 节点布局：
//   - 0..11： 外圈半径 60，12 等分，高度图 + 5，最低 73；
//   - 12..19：中圈半径 40，8 等分，高度图 + 15，最低 73；
//   - 20..23：内圈半径 20，4 等分，高度图 + 5，最低 73。
//
// 三角函数使用原版 Mth.sin/cos 的 65536 项查表（SIN_SCALE =
// 10430.378350470453），坐标按 Java float 运算后 floor，以保证节点坐标与
// 反编译实现一致。

const (
	dragonNodeCount = 24
	// dragonOrbitWaypointRadius/BaseY 保留给既有调用方与起飞/血条测试；
	// 实际盘旋目标由 24 节点图决定。
	dragonOrbitWaypointRadius = 40.0
)

type dragonNode struct {
	X, Y, Z int
}

// dragonNodeAdjacency 是反编译 EnderDragon.nodeAdjacency 的 24 个位掩码：
// 第 i 个掩码的第 j 位表示节点 i 与节点 j 相邻。
var dragonNodeAdjacency = [dragonNodeCount]int32{
	0:  6146,
	1:  8197,
	2:  8202,
	3:  16404,
	4:  32808,
	5:  32848,
	6:  65696,
	7:  131392,
	8:  131712,
	9:  263424,
	10: 526848,
	11: 525313,
	12: 1581057,
	13: 3166214,
	14: 2138120,
	15: 6373424,
	16: 4358208,
	17: 12910976,
	18: 9044480,
	19: 9706496,
	20: 15216640,
	21: 13688832,
	22: 11763712,
	23: 8257536,
}

const (
	mthSinScale = 10430.378350470453
)

var mthSinTable = func() [65536]float32 {
	var table [65536]float32
	for i := range table {
		table[i] = float32(math.Sin(float64(i) / mthSinScale))
	}
	return table
}()

func mthSin(value float64) float32 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	index := int64(value*mthSinScale) & 65535
	return mthSinTable[index]
}

func mthCos(value float64) float32 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	index := int64(value*mthSinScale+16384.0) & 65535
	return mthSinTable[index]
}

type r1806DragonNodeBase struct {
	x, z        int
	yAdjustment int
}

var r1806DragonNodeBaseCoords = sync.OnceValue(func() [dragonNodeCount]r1806DragonNodeBase {
	var base [dragonNodeCount]r1806DragonNodeBase
	for i := 0; i < dragonNodeCount; i++ {
		var nodeX, nodeZ int
		yAdjustment := 5
		if i < 12 {
			multiplier := float32(i)
			angle := float32(-math.Pi) + float32(math.Pi/12)*multiplier
			nodeX = int(math.Floor(float64(float32(60.0) * mthCos(float64(2.0*angle)))))
			nodeZ = int(math.Floor(float64(float32(60.0) * mthSin(float64(2.0*angle)))))
		} else if i < 20 {
			multiplier := float32(i - 12)
			angle := float32(-math.Pi) + float32(math.Pi/8)*multiplier
			nodeX = int(math.Floor(float64(float32(40.0) * mthCos(float64(2.0*angle)))))
			nodeZ = int(math.Floor(float64(float32(40.0) * mthSin(float64(2.0*angle)))))
			yAdjustment += 10
		} else {
			multiplier := float32(i - 20)
			angle := float32(-math.Pi) + float32(math.Pi/4)*multiplier
			nodeX = int(math.Floor(float64(float32(20.0) * mthCos(float64(2.0*angle)))))
			nodeZ = int(math.Floor(float64(float32(20.0) * mthSin(float64(2.0*angle)))))
		}
		base[i] = r1806DragonNodeBase{x: nodeX, z: nodeZ, yAdjustment: yAdjustment}
	}
	return base
})

// dragonNodesFor 按世界高度图计算 24 个节点坐标。world 为 nil 或高度图不可用时
// 退回高度图值 64（与旧近似/轻量测试兼容）。
func dragonNodesFor(w *world.World) [dragonNodeCount]dragonNode {
	var nodes [dragonNodeCount]dragonNode
	base := r1806DragonNodeBaseCoords()
	for i := 0; i < dragonNodeCount; i++ {
		nodeX, nodeZ := base[i].x, base[i].z
		heightmapY := 64
		if w != nil {
			if y, err := commandHeightmapY(w, "motion_blocking_no_leaves", nodeX, nodeZ); err == nil {
				heightmapY = y
			}
		}
		nodeY := heightmapY + base[i].yAdjustment
		if nodeY < 73 {
			nodeY = 73
		}
		nodes[i] = dragonNode{X: nodeX, Y: nodeY, Z: nodeZ}
	}
	return nodes
}

func (d *dragonEntity) ensureDragonNodes(w *world.World) {
	if d == nil || d.NodesReady {
		return
	}
	d.Nodes = dragonNodesFor(w)
	d.NodesReady = true
}

// dragonHoldingTargetNode 复刻 DragonHoldingPatternPhase.findNewTarget 的节点
// 选择：默认沿当前顺时针/逆时针方向走一步；有水晶时目标归一到外圈 0..11，
// 无水晶时归一到中圈 12..19（原版 targetNodeIndex -= 12; &7; += 12）。
func dragonHoldingTargetNode(current int, clockwise, innerOnly bool) int {
	if current < 0 || current >= dragonNodeCount {
		current = 0
	}
	target := current
	if clockwise {
		target++
	} else {
		target--
	}
	if !innerOnly {
		target %= 12
		if target < 0 {
			target += 12
		}
	} else {
		target -= 12
		target &= 7
		target += 12
	}
	return target
}

// dragonFindClosestNode 返回离 (x,y,z) 最近的节点索引；minIndex=12 用于
// 无存活水晶时只在 12..23 中搜索。原版初始最近距离为 10000.0。
func (d *dragonEntity) dragonFindClosestNode(x, y, z float64, minIndex int) int {
	if d == nil || math.IsNaN(x) || math.IsNaN(y) || math.IsNaN(z) ||
		math.IsInf(x, 0) || math.IsInf(y, 0) || math.IsInf(z, 0) {
		return 0
	}
	if !d.NodesReady {
		d.ensureDragonNodes(nil)
	}
	if minIndex < 0 {
		minIndex = 0
	}
	if minIndex >= dragonNodeCount {
		return 0
	}
	nodeX := math.Floor(x)
	nodeY := math.Floor(y)
	nodeZ := math.Floor(z)
	closestDist := 10000.0
	closestIndex := 0
	for i := minIndex; i < dragonNodeCount; i++ {
		dx := float64(d.Nodes[i].X) - nodeX
		dy := float64(d.Nodes[i].Y) - nodeY
		dz := float64(d.Nodes[i].Z) - nodeZ
		dist := dx*dx + dy*dy + dz*dz
		if dist < closestDist {
			closestDist = dist
			closestIndex = i
		}
	}
	return closestIndex
}

func dragonNodeDistance(a, b dragonNode) float64 {
	dx := float64(a.X - b.X)
	dy := float64(a.Y - b.Y)
	dz := float64(a.Z - b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func dragonNodeAdaptiveDistance(a, b dragonNode) float64 {
	return dragonNodeDistance(a, b)
}

// dragonFindPath 在 24 节点邻接图上执行原版 A* 寻路，返回从 start 到 end 的
// 节点索引序列（包含起终点）。无路径时按原版回退到离终点最近的已访问节点；
// 起点独自可达（closest == from）时返回 nil。minIndex=12 时忽略外层节点作为
// 后继（原版无水晶的最小节点索引）。
func (d *dragonEntity) dragonFindPath(startIndex, endIndex, minIndex int) []int {
	if d == nil || startIndex < 0 || startIndex >= dragonNodeCount || endIndex < 0 || endIndex >= dragonNodeCount {
		return nil
	}
	if !d.NodesReady {
		d.ensureDragonNodes(nil)
	}
	if minIndex < 0 {
		minIndex = 0
	}
	if minIndex >= dragonNodeCount {
		if startIndex == endIndex {
			return []int{startIndex}
		}
		return nil
	}
	var closedMask, openMask uint32
	var g, h, f [dragonNodeCount]float64
	var cameFrom [dragonNodeCount]int
	cameFrom[startIndex] = -1
	from := d.Nodes[startIndex]
	to := d.Nodes[endIndex]
	g[startIndex] = 0
	startH := dragonNodeDistance(from, to)
	h[startIndex] = startH
	f[startIndex] = startH
	openMask = 1 << uint(startIndex)
	closest := startIndex
	closestDist := startH
	minNodeMask := ^((uint32(1) << uint(minIndex)) - 1)
	for openMask != 0 {
		openIndex := -1
		var bestF float64
		for m := openMask; m != 0; m &= m - 1 {
			i := bits.TrailingZeros32(m)
			if openIndex < 0 || f[i] < bestF {
				openIndex = i
				bestF = f[i]
			}
		}
		openNode := openIndex
		openBit := uint32(1) << uint(openNode)
		openMask &^= openBit
		if openNode == endIndex {
			return dragonReconstructNodePath(cameFrom, startIndex, endIndex)
		}
		if h[openNode] < closestDist {
			closest = openNode
			closestDist = h[openNode]
		}
		closedMask |= openBit
		curNode := d.Nodes[openNode]
		gCur := g[openNode]
		adj := uint32(dragonNodeAdjacency[openNode]) & minNodeMask &^ closedMask
		for adj != 0 {
			i := bits.TrailingZeros32(adj)
			bit := uint32(1) << uint(i)
			adj &^= bit
			tentativeG := gCur + dragonNodeAdaptiveDistance(curNode, d.Nodes[i])
			inOpen := openMask&bit != 0
			if !inOpen || tentativeG < g[i] {
				cameFrom[i] = openNode
				g[i] = tentativeG
				var hi float64
				if !inOpen {
					hi = dragonNodeDistance(d.Nodes[i], to)
					h[i] = hi
					openMask |= bit
				} else {
					hi = h[i]
				}
				f[i] = tentativeG + hi
			}
		}
	}
	if closest == startIndex {
		if startIndex == endIndex {
			return []int{startIndex}
		}
		return nil
	}
	return dragonReconstructNodePath(cameFrom, startIndex, closest)
}

func dragonReconstructNodePath(cameFrom [dragonNodeCount]int, start, end int) []int {
	if start < 0 || start >= dragonNodeCount || end < 0 || end >= dragonNodeCount {
		return nil
	}
	var buf [dragonNodeCount]int
	pos := dragonNodeCount - 1
	buf[pos] = end
	node := end
	steps := 0
	for node != start && steps < dragonNodeCount {
		parent := cameFrom[node]
		if parent < 0 || parent >= dragonNodeCount || pos == 0 {
			break
		}
		node = parent
		pos--
		buf[pos] = node
		steps++
	}
	length := dragonNodeCount - pos
	path := make([]int, length)
	copy(path, buf[pos:])
	return path
}
