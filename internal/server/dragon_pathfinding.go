//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// 本文件移植自反编译 1.21.11/26.3 EnderDragon.findPath 的浮点
// A* 与 BinaryHeap 顺序（对照 Java 源码与 jsprismarine 的逐行校验向量）：
//   - 代价、启发式与节点距离均按 Java float（float32）运算；
//   - 等代价节点的 BinaryHeap 弹出顺序与 Java 一致；
//   - 可选的 last 终点（玩家/传送门）会作为路径最后一个点追加到节点序列。

type dragonPathPoint struct {
	X, Y, Z float64
	// YDraw 为原版 PathNode.hasYDrawing：普通节点导航时加 random*20 高度，
	// 玩家/传送门等最终目标点不加。
	YDraw bool
}

type dragonPathState struct {
	Points []dragonPathPoint
	Next   int
	Valid  bool
}

func (p *dragonPathState) done() bool {
	return !p.Valid || p.Next >= len(p.Points)
}

func (p *dragonPathState) reset() {
	p.Points = p.Points[:0]
	p.Next = 0
	p.Valid = false
}

type dragonPathHeap struct {
	cost      [dragonNodeCount]float32
	heapIndex [dragonNodeCount]int
	heap      []int
}

func newDragonPathHeap() *dragonPathHeap {
	h := &dragonPathHeap{heap: make([]int, 0, dragonNodeCount)}
	for i := range h.heapIndex {
		h.heapIndex[i] = -1
	}
	return h
}

func (h *dragonPathHeap) costAt(index int) float32 {
	return h.cost[h.heap[index]]
}

func (h *dragonPathHeap) place(index, node int) {
	h.heap[index] = node
	h.heapIndex[node] = index
}

func (h *dragonPathHeap) upHeap(start int) {
	index := start
	node := h.heap[index]
	cost := h.cost[node]
	for index > 0 {
		parent := (index - 1) >> 1
		if !(cost < h.costAt(parent)) {
			break
		}
		h.place(index, h.heap[parent])
		index = parent
	}
	h.place(index, node)
}

func (h *dragonPathHeap) downHeap(start int) {
	index := start
	node := h.heap[index]
	cost := h.cost[node]
	for {
		left := 1 + (index << 1)
		right := left + 1
		if left >= len(h.heap) {
			break
		}
		leftCost := h.costAt(left)
		rightCost := float32(math.Inf(1))
		if right < len(h.heap) {
			rightCost = h.costAt(right)
		}
		child, childCost := left, leftCost
		if !(leftCost < rightCost) {
			child, childCost = right, rightCost
		}
		if !(childCost < cost) {
			break
		}
		h.place(index, h.heap[child])
		index = child
	}
	h.place(index, node)
}

func (h *dragonPathHeap) insert(node int) {
	h.heap = append(h.heap, node)
	h.upHeap(len(h.heap) - 1)
}

func (h *dragonPathHeap) pop() int {
	if len(h.heap) == 0 {
		return -1
	}
	popped := h.heap[0]
	last := h.heap[len(h.heap)-1]
	h.heap = h.heap[:len(h.heap)-1]
	if len(h.heap) > 0 {
		h.heap[0] = last
		h.downHeap(0)
	}
	h.heapIndex[popped] = -1
	return popped
}

func (h *dragonPathHeap) changeCost(node int, cost float32) {
	old := h.cost[node]
	h.cost[node] = cost
	at := h.heapIndex[node]
	if cost < old {
		h.upHeap(at)
	} else {
		h.downHeap(at)
	}
}

func dragonNodeDistanceF(a, b dragonNode) float32 {
	dx := float32(b.X - a.X)
	dy := float32(b.Y - a.Y)
	dz := float32(b.Z - a.Z)
	return float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
}

// findDragonPathPoints 对照 EnderDragon.findPath(start, end, lastNodeType)。
// last 为 nil 时路径只包含节点；否则最后一个点追加为指定世界坐标（原版
// PathNode 终点行为）。返回的 Path.Valid 表示是否找到路径。
func (d *dragonEntity) findDragonPathPoints(from, to int, last *dragonPathPoint, first int) dragonPathState {
	var out dragonPathState
	if from < 0 || from >= dragonNodeCount || to < 0 || to >= dragonNodeCount {
		return out
	}
	if first < 0 {
		first = 0
	}
	if first > dragonNodeCount {
		first = dragonNodeCount
	}
	nodes := &d.Nodes
	start, end := nodes[from], nodes[to]
	cameFrom := [dragonNodeCount]int{}
	for i := range cameFrom {
		cameFrom[i] = -1
	}
	var g [dragonNodeCount]float32
	var closed [dragonNodeCount]bool
	open := newDragonPathHeap()
	open.cost[from] = dragonNodeDistanceF(start, end)
	open.insert(from)
	closest := from
	route := func(tail int) dragonPathState {
		indices := []int{tail}
		for at := cameFrom[tail]; at >= 0; at = cameFrom[at] {
			indices = append([]int{at}, indices...)
		}
		points := make([]dragonPathPoint, 0, len(indices)+1)
		for _, idx := range indices {
			n := nodes[idx]
			points = append(points, dragonPathPoint{X: float64(n.X), Y: float64(n.Y), Z: float64(n.Z), YDraw: true})
		}
		if last != nil {
			points = append(points, *last)
		}
		return dragonPathState{Points: points, Next: 0, Valid: true}
	}
	for len(open.heap) > 0 {
		current := open.pop()
		node := nodes[current]
		if current == to {
			return route(current)
		}
		nearest := nodes[closest]
		if dragonNodeDistanceF(node, end) < dragonNodeDistanceF(nearest, end) {
			closest = current
		}
		closed[current] = true
		for next := first; next < dragonNodeCount; next++ {
			if dragonNodeAdjacency[current]&(1<<uint(next)) == 0 || closed[next] {
				continue
			}
			neighbor := nodes[next]
			reached := g[current] + dragonNodeDistanceF(node, neighbor)
			inOpen := open.heapIndex[next] >= 0
			if inOpen && !(reached < g[next]) {
				continue
			}
			cameFrom[next] = current
			g[next] = reached
			estimate := reached + dragonNodeDistanceF(neighbor, end)
			if inOpen {
				open.changeCost(next, estimate)
			} else {
				open.cost[next] = estimate
				open.insert(next)
			}
		}
	}
	if closest == from {
		return out
	}
	return route(closest)
}
