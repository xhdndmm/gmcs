//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"math/bits"
)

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
	heapIndex [dragonNodeCount]int8
	heap      [dragonNodeCount]int8
	size      int
}

var dragonNeg1Nodes = [dragonNodeCount]int8{
	-1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1,
}

func (h *dragonPathHeap) init() {
	h.heapIndex = dragonNeg1Nodes
	h.size = 0
}

func (h *dragonPathHeap) costAt(index int) float32 {
	return h.cost[h.heap[index]]
}

func (h *dragonPathHeap) place(index, node int) {
	h.heap[index] = int8(node)
	h.heapIndex[node] = int8(index)
}

func (h *dragonPathHeap) upHeap(start int) {
	index := start
	node := int(h.heap[index])
	cost := h.cost[node]
	for index > 0 {
		parent := (index - 1) >> 1
		if !(cost < h.costAt(parent)) {
			break
		}
		h.place(index, int(h.heap[parent]))
		index = parent
	}
	h.place(index, node)
}

func (h *dragonPathHeap) downHeap(start int) {
	index := start
	size := h.size
	node := int(h.heap[index])
	cost := h.cost[node]
	for {
		left := 1 + (index << 1)
		right := left + 1
		if left >= size {
			break
		}
		leftCost := h.costAt(left)
		rightCost := float32(math.Inf(1))
		if right < size {
			rightCost = h.costAt(right)
		}
		child, childCost := left, leftCost
		if !(leftCost < rightCost) {
			child, childCost = right, rightCost
		}
		if !(childCost < cost) {
			break
		}
		h.place(index, int(h.heap[child]))
		index = child
	}
	h.place(index, node)
}

func (h *dragonPathHeap) insert(node int) {
	if h == nil || node < 0 || node >= dragonNodeCount || h.size >= dragonNodeCount {
		return
	}
	if h.heapIndex[node] >= 0 {
		return
	}
	h.heap[h.size] = int8(node)
	h.size++
	h.upHeap(h.size - 1)
}

func (h *dragonPathHeap) pop() int {
	if h.size == 0 {
		return -1
	}
	popped := int(h.heap[0])
	h.size--
	last := int(h.heap[h.size])
	if h.size > 0 {
		h.heap[0] = int8(last)
		h.downHeap(0)
	}
	h.heapIndex[popped] = -1
	return popped
}

func (h *dragonPathHeap) changeCost(node int, cost float32) {
	if h == nil || node < 0 || node >= dragonNodeCount || !isFiniteFloat32(cost) {
		return
	}
	at := int(h.heapIndex[node])
	if at < 0 || at >= h.size {
		return
	}
	old := h.cost[node]
	h.cost[node] = cost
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
	if d == nil || from < 0 || from >= dragonNodeCount || to < 0 || to >= dragonNodeCount {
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
	cameFrom := dragonNeg1Nodes
	var g [dragonNodeCount]float32
	var h [dragonNodeCount]float32
	var closedMask uint32
	var open dragonPathHeap
	open.init()
	startDist := dragonNodeDistanceF(start, end)
	h[from] = startDist
	open.cost[from] = startDist
	open.insert(from)
	closest := from
	closestDist := startDist
	firstMask := ^uint32(0) << uint(first)
	bestTail := -1
	for open.size > 0 {
		current := open.pop()
		if current == to {
			bestTail = current
			break
		}
		node := nodes[current]
		distToEnd := h[current]
		if distToEnd < closestDist {
			closest = current
			closestDist = distToEnd
		}
		closedMask |= 1 << uint(current)
		adj := uint32(dragonNodeAdjacency[current]) & firstMask &^ closedMask
		gCur := g[current]
		for adj != 0 {
			next := bits.TrailingZeros32(adj)
			adj &= adj - 1
			neighbor := nodes[next]
			reached := gCur + dragonNodeDistanceF(node, neighbor)
			inOpen := open.heapIndex[next] >= 0
			if inOpen && !(reached < g[next]) {
				continue
			}
			cameFrom[next] = int8(current)
			g[next] = reached
			hVal := h[next]
			if !inOpen {
				hVal = dragonNodeDistanceF(neighbor, end)
				h[next] = hVal
				open.cost[next] = reached + hVal
				open.insert(next)
			} else {
				open.changeCost(next, reached+hVal)
			}
		}
	}
	if bestTail < 0 {
		if closest == from {
			return out
		}
		bestTail = closest
	}
	var rev [dragonNodeCount]int8
	pos := dragonNodeCount
	for at := bestTail; at >= 0; at = int(cameFrom[at]) {
		pos--
		rev[pos] = int8(at)
	}
	count := dragonNodeCount - pos
	extra := 0
	if last != nil {
		extra = 1
	}
	points := d.pathPointsBuf[:count+extra]
	revSlice := rev[pos:]
	if count > 0 {
		_ = points[count-1]
		_ = revSlice[count-1]
	}
	for i := 0; i < count; i++ {
		n := nodes[revSlice[i]]
		points[i] = dragonPathPoint{X: float64(n.X), Y: float64(n.Y), Z: float64(n.Z), YDraw: true}
	}
	if last != nil {
		points[count] = *last
	}
	return dragonPathState{Points: points, Next: 0, Valid: true}
}
