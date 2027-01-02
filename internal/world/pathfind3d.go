//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"
	"sync"
)

// 三维 A* 寻路（水生/飞行生物使用）。
//
// 与地表 PathGrid 不同，3D 网格按脚部坐标 (x,y,z) 判断节点是否可通行，
// 允许垂直移动与 26 邻接。寻路本身不关心方块类型；调用方提供的网格负责
// 水体/空气/方块碰撞语义。

// Path3DGrid 报告脚部节点 (x,y,z) 是否可通行。
type Path3DGrid func(x, y, z int) bool

// Path3DChecker 是避免闭包分配的三维网格接口。AI 热路径把查询上下文
// 放在可复用的 Server 字段里实现该接口，避免每次寻路把闭包转成函数值
// 逃逸到堆上（此前每个水生/飞行生物每次 A* 产生 1 次 alloc）。
type Path3DChecker interface {
	Passable(x, y, z int) bool
}

type path3DCheckerFunc Path3DGrid

func (f path3DCheckerFunc) Passable(x, y, z int) bool { return f(x, y, z) }

// Path3DLimits 限制一次三维寻路。
type Path3DLimits struct {
	MaxNodes int
	MaxRange int
	// AllowVertical 允许直接上下移动（游泳/飞行）；false 时只允许水平移动。
	AllowVertical bool
	// MaxStepUp/MaxFall 限制相邻节点的垂直落差（地面行走用）。
	MaxStepUp int
	MaxFall   int
	// GroundMode 启用地面洞穴 3D 行走模式：允许按 [-MaxFall, MaxStepUp] 跨越台阶/落差，
	// 禁止原地垂直爬升（dx==0 && dz==0），并应用下跳/跳跃代价。
	GroundMode bool
}

// Path3DCost 是可选的三维寻路代价模型。Terrain 返回进入节点的额外代价
// （如水体/岩浆/伤害方块；<=0 表示无额外代价），Openable 报告节点是否需要
// 先打开门/活板门/栅栏门，OpenableCost > 0 时进入该节点增加对应代价。
// 代价只影响路线选择，不改变可通行性；与地表 PathCostFunc / OpenableCost
// 语义保持一致。
type Path3DCost struct {
	Terrain      func(x, y, z int) float64
	Openable     func(x, y, z int) bool
	OpenableCost float64
	// JumpCost 是 GroundMode 或向上攀爬（dy > 0）时的额外起跳代价（与 2D pathJumpCost 一致）。
	JumpCost float64
}

// DefaultPath3DLimits 返回常用限制（768 节点、48 格、允许垂直移动）。
func DefaultPath3DLimits() Path3DLimits {
	return Path3DLimits{MaxNodes: 768, MaxRange: 48, AllowVertical: true, MaxStepUp: 1, MaxFall: 3}
}

var path3DStepDist = [4]float64{
	0,
	1.0,
	math.Sqrt2,
	math.Sqrt(3),
}

type path3DNode struct {
	x, y, z int32
	parent  int32
	g       float64
	closed  bool
}

type path3DBucket struct {
	gen uint32
	idx int32
}

type path3DItem struct {
	idx int32
	f   float64
}

type path3DHeap []path3DItem

func (h *path3DHeap) push(item path3DItem) {
	s := append(*h, item)
	i := len(s) - 1
	itemF := item.f
	for i > 0 {
		parent := (i - 1) >> 1
		p := s[parent]
		if p.f <= itemF {
			break
		}
		s[i] = p
		i = parent
	}
	s[i] = item
	*h = s
}

func (h *path3DHeap) pop() path3DItem {
	s := *h
	top := s[0]
	last := len(s) - 1
	item := s[last]
	s = s[:last]
	if last > 0 {
		i := 0
		half := last >> 1
		itemF := item.f
		for i < half {
			left := (i << 1) + 1
			child := s[left]
			if right := left + 1; right < last {
				if r := s[right]; r.f < child.f {
					left = right
					child = r
				}
			}
			if itemF <= child.f {
				break
			}
			s[i] = child
			i = left
		}
		s[i] = item
	}
	*h = s
	return top
}

const (
	maxPath3DNodes = 1 << 16
	maxPath3DRange = 1024
	maxPath3DStep  = 64
)

func path3DAbsDiff(a, b int) uint64 {
	if a >= b {
		return uint64(a) - uint64(b)
	}
	return uint64(b) - uint64(a)
}

func path3DInInt32Range(x, y, z int) bool {
	return x >= math.MinInt32 && x <= math.MaxInt32 &&
		y >= math.MinInt32 && y <= math.MaxInt32 &&
		z >= math.MinInt32 && z <= math.MaxInt32
}

func path3DChebyshev(a, b PathNode) uint64 {
	dx := path3DAbsDiff(a.X, b.X)
	dy := path3DAbsDiff(a.Y, b.Y)
	dz := path3DAbsDiff(a.Z, b.Z)
	return max(dx, max(dy, dz))
}

func path3DArrived(ax, ay, az int, b PathNode) bool {
	return path3DAbsDiff(ax, b.X) <= 1 && path3DAbsDiff(ay, b.Y) <= 1 && path3DAbsDiff(az, b.Z) <= 1
}

func path3DHeuristic(nx, ny, nz int, goal PathNode) float64 {
	dx := float64(nx) - float64(goal.X)
	dy := float64(ny) - float64(goal.Y)
	dz := float64(nz) - float64(goal.Z)
	// 欧氏距离在 26 邻接（每步最多 √3）下可采纳。
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func path3DHash(x, y, z int32) uint64 {
	h := uint64(uint32(x))*0x9E3779B97F4A7C15 ^
		uint64(uint32(y))*0xBF58476D1CE4E5B9 ^
		uint64(uint32(z))*0x94D049BB133111EB
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	return h
}

type path3DScratch struct {
	nodes   []path3DNode
	buckets []path3DBucket
	heap    path3DHeap
	gen     uint32
}

func (s *path3DScratch) reset(maxNodes int) {
	need := 1024
	target := maxNodes * 4
	for need < target {
		need <<= 1
	}
	if len(s.buckets) < need {
		s.buckets = make([]path3DBucket, need)
		s.gen = 1
	} else {
		s.gen++
		if s.gen == 0 {
			clear(s.buckets)
			s.gen = 1
		}
	}
	if cap(s.nodes) < maxNodes {
		s.nodes = make([]path3DNode, 0, maxNodes)
	} else {
		s.nodes = s.nodes[:0]
	}
	heapCap := maxNodes * 2
	if cap(s.heap) < heapCap {
		s.heap = make(path3DHeap, 0, heapCap)
	} else {
		s.heap = s.heap[:0]
	}
}

func (s *path3DScratch) growBuckets() {
	newCap := len(s.buckets) * 2
	if newCap < 1024 {
		newCap = 1024
	}
	buckets := make([]path3DBucket, newCap)
	mask := uint64(newCap - 1)
	gen := s.gen
	nodes := s.nodes
	for idx := range nodes {
		n := &nodes[idx]
		for p := path3DHash(n.x, n.y, n.z) & mask; ; p = (p + 1) & mask {
			if buckets[p].gen != gen {
				buckets[p] = path3DBucket{gen: gen, idx: int32(idx)}
				break
			}
		}
	}
	s.buckets = buckets
}

func (s *path3DScratch) findOrInsert(x, y, z int32, parent int32, g float64) (int32, bool) {
	nodes := s.nodes
	buckets := s.buckets
	mask := uint64(len(buckets) - 1)
	gen := s.gen
	hash := path3DHash(x, y, z)
	for p := hash & mask; ; p = (p + 1) & mask {
		b := &buckets[p]
		if b.gen != gen {
			if len(nodes)*4 >= len(buckets)*3 {
				s.growBuckets()
				buckets = s.buckets
				mask = uint64(len(buckets) - 1)
				for q := hash & mask; ; q = (q + 1) & mask {
					if buckets[q].gen != gen {
						b = &buckets[q]
						break
					}
				}
			}
			idx := int32(len(nodes))
			s.nodes = append(nodes, path3DNode{
				x: x, y: y, z: z,
				parent: parent,
				g:      g,
			})
			b.gen = gen
			b.idx = idx
			return idx, false
		}
		n := &nodes[b.idx]
		if n.x == x && n.y == y && n.z == z {
			return b.idx, true
		}
	}
}

var path3DScratchPool = sync.Pool{New: func() any { return &path3DScratch{} }}

// FindPath3D 在三维网格上执行 A*。返回不含起点的节点序列；起点已到达
// 返回非 nil 空序列；无路径/超限返回 nil。
func FindPath3D(grid Path3DGrid, from, goal PathNode, limits Path3DLimits) []PathNode {
	return FindPath3DInto(grid, from, goal, limits, nil)
}

// FindPath3DInto 与 FindPath3D 相同，但把结果写入调用方提供的 dst 切片
// 的复用容量中，并把 A* 的开放表/堆放入进程级 sync.Pool 复用，用于 AI
// 每 tick 寻路热路径（避免每次寻路分配 map/堆/路径切片）。
func FindPath3DInto(grid Path3DGrid, from, goal PathNode, limits Path3DLimits, dst []PathNode) []PathNode {
	if grid == nil {
		return nil
	}
	return findPath3DInto(path3DCheckerFunc(grid), from, goal, limits, dst, nil)
}

// FindPath3DCheckerInto 使用 Path3DChecker 接口执行三维 A*，行为与
// FindPath3DInto 相同但不产生闭包分配。
func FindPath3DCheckerInto(grid Path3DChecker, from, goal PathNode, limits Path3DLimits, dst []PathNode) []PathNode {
	return findPath3DInto(grid, from, goal, limits, dst, nil)
}

// FindPath3DWithCosts 在三维网格上执行带地形/开门代价的 A*。cost 为 nil
// 时与 FindPath3D 完全等价。
func FindPath3DWithCosts(grid Path3DGrid, cost *Path3DCost, from, goal PathNode, limits Path3DLimits) []PathNode {
	return FindPath3DWithCostsInto(grid, cost, from, goal, limits, nil)
}

// FindPath3DWithCostsInto 与 FindPath3DWithCosts 相同，但复用 dst 容量。
func FindPath3DWithCostsInto(grid Path3DGrid, cost *Path3DCost, from, goal PathNode, limits Path3DLimits, dst []PathNode) []PathNode {
	if grid == nil {
		return nil
	}
	return findPath3DInto(path3DCheckerFunc(grid), from, goal, limits, dst, cost)
}

// FindPath3DCheckerWithCostsInto 使用 Path3DChecker 接口执行带代价三维 A*，
// 不产生网格闭包分配。
func FindPath3DCheckerWithCostsInto(grid Path3DChecker, cost *Path3DCost, from, goal PathNode, limits Path3DLimits, dst []PathNode) []PathNode {
	return findPath3DInto(grid, from, goal, limits, dst, cost)
}

func findPath3DInto(grid Path3DChecker, from, goal PathNode, limits Path3DLimits, dst []PathNode, cost *Path3DCost) []PathNode {
	if grid == nil {
		return nil
	}
	if !path3DInInt32Range(from.X, from.Y, from.Z) || !path3DInInt32Range(goal.X, goal.Y, goal.Z) {
		return nil
	}
	if limits.MaxNodes <= 0 {
		limits.MaxNodes = 768
	} else if limits.MaxNodes > maxPath3DNodes {
		limits.MaxNodes = maxPath3DNodes
	}
	if limits.MaxRange <= 0 {
		limits.MaxRange = 48
	} else if limits.MaxRange > maxPath3DRange {
		limits.MaxRange = maxPath3DRange
	}
	if limits.MaxStepUp <= 0 {
		limits.MaxStepUp = 1
	} else if limits.MaxStepUp > maxPath3DStep {
		limits.MaxStepUp = maxPath3DStep
	}
	if limits.MaxFall <= 0 {
		limits.MaxFall = 3
	} else if limits.MaxFall > maxPath3DStep {
		limits.MaxFall = maxPath3DStep
	}
	if path3DChebyshev(from, goal) > uint64(limits.MaxRange) {
		return nil
	}
	if !grid.Passable(from.X, from.Y, from.Z) || !grid.Passable(goal.X, goal.Y, goal.Z) {
		return nil
	}
	if path3DArrived(from.X, from.Y, from.Z, goal) {
		if dst == nil {
			return []PathNode{}
		}
		return dst[:0]
	}

	var (
		hasJumpCost  bool
		jumpBaseCost float64
		terrainFn    func(x, y, z int) float64
		openableFn   func(x, y, z int) bool
		openableCost float64
	)
	if cost != nil {
		if cost.JumpCost > 0 && !math.IsNaN(cost.JumpCost) && !math.IsInf(cost.JumpCost, 0) {
			hasJumpCost = true
			jumpBaseCost = cost.JumpCost
		}
		terrainFn = cost.Terrain
		if cost.Openable != nil && cost.OpenableCost > 0 && !math.IsNaN(cost.OpenableCost) && !math.IsInf(cost.OpenableCost, 0) {
			openableFn = cost.Openable
			openableCost = cost.OpenableCost
		}
	}

	minDY, maxDY := -1, 1
	if limits.GroundMode {
		minDY = -limits.MaxFall
		maxDY = limits.MaxStepUp
	}
	gx, gy, gz := goal.X, goal.Y, goal.Z
	groundMode := limits.GroundMode
	allowVertical := limits.AllowVertical
	maxStepUp := limits.MaxStepUp
	maxFall := limits.MaxFall
	maxNodes := limits.MaxNodes

	scratch := path3DScratchPool.Get().(*path3DScratch)
	scratch.reset(maxNodes)
	startIdx, _ := scratch.findOrInsert(int32(from.X), int32(from.Y), int32(from.Z), -1, 0)
	scratch.heap.push(path3DItem{idx: startIdx, f: path3DHeuristic(from.X, from.Y, from.Z, goal)})
	closedCount := 0
	var result []PathNode

search:
	for len(scratch.heap) > 0 {
		item := scratch.heap.pop()
		cur := &scratch.nodes[item.idx]
		if cur.closed {
			continue // 懒删除
		}
		cx, cy, cz := int(cur.x), int(cur.y), int(cur.z)
		if path3DArrived(cx, cy, cz, goal) {
			steps := 0
			for idx := item.idx; idx != startIdx; idx = scratch.nodes[idx].parent {
				steps++
			}
			var out []PathNode
			if steps == 0 {
				if dst != nil {
					out = dst[:0]
				} else {
					out = []PathNode{}
				}
			} else {
				if cap(dst) >= steps {
					out = dst[:steps]
				} else {
					out = make([]PathNode, steps)
				}
				idx := item.idx
				for i := steps - 1; i >= 0; i-- {
					n := &scratch.nodes[idx]
					out[i] = PathNode{X: int(n.x), Y: int(n.y), Z: int(n.z)}
					idx = n.parent
				}
			}
			result = out
			break search
		}
		cur.closed = true
		curG := cur.g
		closedCount++
		if closedCount > maxNodes {
			break search
		}
		// 缓存当前高度 cy 的四正交邻格通行性，避免在 dy<=0 的多个对角分支中重复调用 grid.Passable。
		var cardX, cardZ [3]bool
		cardX[0] = grid.Passable(cx-1, cy, cz)
		cardX[2] = grid.Passable(cx+1, cy, cz)
		cardZ[0] = grid.Passable(cx, cy, cz-1)
		cardZ[2] = grid.Passable(cx, cy, cz+1)
		for dy := minDY; dy <= maxDY; dy++ {
			if dy != 0 && !allowVertical {
				continue
			}
			if dy > maxStepUp || dy < -maxFall {
				continue
			}
			ny := cy + dy
			dy2 := dy * dy
			dyExtraCost := 0.0
			if groundMode && dy < 0 {
				dyExtraCost = 0.2 * float64(-dy)
			} else if hasJumpCost && dy > 0 {
				dyExtraCost = jumpBaseCost + 0.4*float64(dy)
			}
			// 缓存 dy > 0 层四正交邻格通行性，消除每个 dy > 0 对角分支的重复 grid.Passable 调用。
			var nyCardX, nyCardZ [3]bool
			layerX, layerZ := &cardX, &cardZ
			if dy > 0 {
				nyCardX[0] = grid.Passable(cx-1, ny, cz)
				nyCardX[2] = grid.Passable(cx+1, ny, cz)
				nyCardZ[0] = grid.Passable(cx, ny, cz-1)
				nyCardZ[2] = grid.Passable(cx, ny, cz+1)
				layerX, layerZ = &nyCardX, &nyCardZ
			}
			hdy := ny - gy
			hdy2 := float64(hdy * hdy)
			for dx := -1; dx <= 1; dx++ {
				nx := cx + dx
				dxy2 := dx*dx + dy2
				hdx := nx - gx
				hdxy2 := hdy2 + float64(hdx*hdx)
				okX := layerX[dx+1]
				for dz := -1; dz <= 1; dz++ {
					if dy == 0 && dx == 0 && dz == 0 {
						continue
					}
					if groundMode && dx == 0 && dz == 0 {
						continue
					}
					nz := cz + dz
					// 防对角切角：水平对角移动时两侧正交邻格必须可通行（防止飞行/地面生物穿墙角）。
					if dx != 0 && dz != 0 {
						if !okX || !layerZ[dz+1] || !grid.Passable(nx, ny, nz) {
							continue
						}
					} else if dy >= 0 && dx != 0 {
						if !okX {
							continue
						}
					} else if dy >= 0 && dz != 0 {
						if !layerZ[dz+1] {
							continue
						}
					} else if !grid.Passable(nx, ny, nz) {
						continue
					}
					var step float64
					if distSq := dxy2 + dz*dz; distSq < len(path3DStepDist) {
						step = path3DStepDist[distSq]
					} else {
						step = math.Sqrt(float64(distSq))
					}
					step += dyExtraCost
					if terrainFn != nil {
						if extra := terrainFn(nx, ny, nz); extra > 0 && !math.IsNaN(extra) && !math.IsInf(extra, 0) {
							step += extra
						}
					}
					if openableFn != nil && openableFn(nx, ny, nz) {
						step += openableCost
					}
					g := curG + step
					if math.IsNaN(g) || math.IsInf(g, 0) {
						continue
					}
					nextIdx, seen := scratch.findOrInsert(int32(nx), int32(ny), int32(nz), item.idx, g)
					if seen {
						existing := &scratch.nodes[nextIdx]
						if existing.closed || existing.g <= g {
							continue
						}
						existing.g = g
						existing.parent = item.idx
					}
					hdz := nz - gz
					scratch.heap.push(path3DItem{idx: nextIdx, f: g + math.Sqrt(hdxy2+float64(hdz*hdz))})
				}
			}
		}
	}
	path3DScratchPool.Put(scratch)
	return result
}
