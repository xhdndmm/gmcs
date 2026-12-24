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
}

// DefaultPath3DLimits 返回常用限制（768 节点、48 格、允许垂直移动）。
func DefaultPath3DLimits() Path3DLimits {
	return Path3DLimits{MaxNodes: 768, MaxRange: 48, AllowVertical: true, MaxStepUp: 1, MaxFall: 3}
}

type path3DInfo struct {
	parent PathNode
	g      float64
	closed bool
}

type path3DItem struct {
	node PathNode
	f    float64
}

type path3DHeap []path3DItem

func (h *path3DHeap) push(item path3DItem) {
	*h = append(*h, item)
	i := len(*h) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if (*h)[parent].f <= (*h)[i].f {
			break
		}
		(*h)[parent], (*h)[i] = (*h)[i], (*h)[parent]
		i = parent
	}
}

func (h *path3DHeap) pop() path3DItem {
	old := *h
	top := old[0]
	last := len(old) - 1
	old[0] = old[last]
	*h = old[:last]
	i := 0
	for {
		left := 2*i + 1
		if left >= len(*h) {
			break
		}
		smallest := left
		if right := left + 1; right < len(*h) && (*h)[right].f < (*h)[left].f {
			smallest = right
		}
		if (*h)[i].f <= (*h)[smallest].f {
			break
		}
		(*h)[i], (*h)[smallest] = (*h)[smallest], (*h)[i]
		i = smallest
	}
	return top
}

func path3DAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func path3DChebyshev(a, b PathNode) int {
	dx, dy, dz := path3DAbs(a.X-b.X), path3DAbs(a.Y-b.Y), path3DAbs(a.Z-b.Z)
	return max(dx, max(dy, dz))
}

func path3DArrived(a, b PathNode) bool {
	return path3DAbs(a.X-b.X) <= 1 && path3DAbs(a.Y-b.Y) <= 1 && path3DAbs(a.Z-b.Z) <= 1
}

func path3DHeuristic(n, goal PathNode) float64 {
	dx, dy, dz := float64(n.X-goal.X), float64(n.Y-goal.Y), float64(n.Z-goal.Z)
	// 欧氏距离在 26 邻接（每步最多 √3）下可采纳。
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

type path3DScratch struct {
	infos map[PathNode]path3DInfo
	heap  path3DHeap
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
	return findPath3DInto(path3DCheckerFunc(grid), from, goal, limits, dst, cost)
}

// FindPath3DCheckerWithCostsInto 使用 Path3DChecker 接口执行带代价三维 A*，
// 不产生网格闭包分配。
func FindPath3DCheckerWithCostsInto(grid Path3DChecker, cost *Path3DCost, from, goal PathNode, limits Path3DLimits, dst []PathNode) []PathNode {
	return findPath3DInto(grid, from, goal, limits, dst, cost)
}

func findPath3DInto(grid interface{ Passable(x, y, z int) bool }, from, goal PathNode, limits Path3DLimits, dst []PathNode, cost *Path3DCost) []PathNode {
	if limits.MaxNodes <= 0 {
		limits.MaxNodes = 768
	}
	if limits.MaxRange <= 0 {
		limits.MaxRange = 48
	}
	if limits.MaxStepUp <= 0 {
		limits.MaxStepUp = 1
	}
	if limits.MaxFall <= 0 {
		limits.MaxFall = 3
	}
	if path3DChebyshev(from, goal) > limits.MaxRange {
		return nil
	}
	if !grid.Passable(from.X, from.Y, from.Z) || !grid.Passable(goal.X, goal.Y, goal.Z) {
		return nil
	}
	if path3DArrived(from, goal) {
		if dst == nil {
			return []PathNode{}
		}
		return dst[:0]
	}
	scratch := path3DScratchPool.Get().(*path3DScratch)
	infos := scratch.infos
	if infos == nil {
		infos = make(map[PathNode]path3DInfo, limits.MaxNodes)
	} else {
		clear(infos)
	}
	heap := scratch.heap[:0]
	infos[from] = path3DInfo{parent: from, g: 0}
	heap.push(path3DItem{node: from, f: path3DHeuristic(from, goal)})
	closedCount := 0
	var result []PathNode

search:
	for len(heap) > 0 {
		item := heap.pop()
		info, ok := infos[item.node]
		if !ok || info.closed {
			continue // 懒删除
		}
		if path3DArrived(item.node, goal) {
			out := dst[:0]
			for node := item.node; node != from; node = infos[node].parent {
				out = append(out, node)
			}
			for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
				out[i], out[j] = out[j], out[i]
			}
			if out == nil {
				out = []PathNode{}
			}
			result = out
			break search
		}
		info.closed = true
		infos[item.node] = info
		closedCount++
		if closedCount > limits.MaxNodes {
			break search
		}
		for dy := -1; dy <= 1; dy++ {
			if dy != 0 && !limits.AllowVertical {
				continue
			}
			for dx := -1; dx <= 1; dx++ {
				for dz := -1; dz <= 1; dz++ {
					if dx == 0 && dy == 0 && dz == 0 {
						continue
					}
					next := PathNode{X: item.node.X + dx, Y: item.node.Y + dy, Z: item.node.Z + dz}
					if dy > limits.MaxStepUp || dy < -limits.MaxFall {
						continue
					}
					if !grid.Passable(next.X, next.Y, next.Z) {
						continue
					}
					if existing, seen := infos[next]; seen && existing.closed {
						continue
					}
					step := math.Sqrt(float64(dx*dx + dy*dy + dz*dz))
					if cost != nil {
						if cost.Terrain != nil {
							if extra := cost.Terrain(next.X, next.Y, next.Z); extra > 0 {
								step += extra
							}
						}
						if cost.Openable != nil && cost.OpenableCost > 0 && cost.Openable(next.X, next.Y, next.Z) {
							step += cost.OpenableCost
						}
					}
					g := info.g + step
					if existing, seen := infos[next]; seen && existing.g <= g {
						continue
					}
					infos[next] = path3DInfo{parent: item.node, g: g}
					heap.push(path3DItem{node: next, f: g + path3DHeuristic(next, goal)})
				}
			}
		}
	}
	scratch.infos = infos
	scratch.heap = heap
	path3DScratchPool.Put(scratch)
	return result
}
