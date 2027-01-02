//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

// 地表行走模型的 A* 寻路（供生物 AI 使用）。
//
// 网格模型：每个 (x, z) 列有一个“脚部 Y”（站立时脚底所在的坐标），
// 由 PathGrid 提供。相邻列之间允许最多 MaxStepUp 格上跳与 MaxFall 格下落，
// 其余情况视为不可通行。搜索为 4 邻接（无对角移动），代价含上下坡惩罚，
// 启发式为曼哈顿距离（可采纳，保证最短路）。
//
// 限制：只考虑地表列高度（不含头顶净空、水中游泳与飞行），
// 因此适用于地表行走的生物；搜索规模由 MaxNodes/MaxRange 约束，
// 超限返回 nil（调用方回退到直线移动）。
//
// 实现说明：每次搜索使用复用的工作区（sync.Pool），其中包含开放寻址
// 哈希表与显式二叉堆。表按 (x, z) 索引——网格对同一列总是返回同一个
// 脚部 Y，因此每列（包括不可行走的列）在一次搜索中最多查询一次网格；
// 与最初 map[PathNode]*pathInfo + container/heap 的实现相比，既消除了
// 每节点的堆分配与接口装箱，也避免了相邻扩展时的重复列查询。

import (
	"math"
	"sync"

	"gmcs/internal/registry"
)

// PathNode 是寻路中的一个格子位置（Y 为脚部坐标）。
type PathNode struct{ X, Y, Z int }

// PathGrid 报告列 (x, z) 是否可行走；可行走时返回脚部 Y。
type PathGrid func(x, z int) (feetY int, ok bool)

// PathOpenable 报告列 (x, z) 是否需要先打开门/栅栏门才能通过。
// FindPathWithOpenables 会为进入这类列追加 PathLimits.OpenableCost；
// nil 表示所有列都无需开门。
type PathOpenable func(x, z int) bool

// PathCostFunc 返回进入列 (x, z) 的额外地形代价（原版 PathType malus，
// 例如水/岩浆 8、火焰 8、灵魂沙 0.5、甜浆果丛 8）。
type PathCostFunc func(x, z int) float64

// pathSupportingState 报告方块碰撞形状是否存在顶面占满整格（16×16）的盒，
// 与 WalkNodeEvaluator 判断可站立支撑的语义一致；草/花/栅栏/墙/火把等
// 顶面不足一格或无碰撞的方块不能作为支撑，会继续向下寻找地面。
func pathSupportingState(state uint16) bool {
	if state == AirBlock || registry.IsWaterState(state) || registry.IsLavaState(state) {
		return false
	}
	for _, box := range registry.BlockStateShape(state) {
		if box.X1 == 0 && box.Z1 == 0 && box.X2 == 16 && box.Z2 == 16 {
			return true
		}
	}
	return false
}

// surfacePathFeet 从列顶向下寻找最近的真实支撑方块，并确认脚部格没有
// 碰撞阻挡（高草、花、火把、铁轨等空碰撞装置可以穿过）。
func surfacePathFeet(w *World, x, z int, waterAllowed bool) (int, bool) {
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return 0, false
	}
	lx, lz := x&15, z&15
	index := (lz << 4) | lx
	chunk.mu.RLock()
	var col Column
	hasCol := false
	if chunk.heights != nil {
		topValue := chunk.heights.top[index]
		solidValue := chunk.heights.solid[index]
		if topValue != 0 && solidValue != 0 {
			col = chunk.columnFromValuesLocked(lx, lz, topValue, solidValue)
			hasCol = true
		}
	}
	if !hasCol {
		chunk.mu.RUnlock()
		col = chunk.Column(lx, lz)
		chunk.mu.RLock()
	}
	feet, ok := chunk.surfacePathFeetLocked(lx, lz, col, waterAllowed)
	chunk.mu.RUnlock()
	return feet, ok
}

// SurfacePathGrid 返回基于世界高度列缓存的行走网格：
// 从列顶向下找到可站立支撑方块后，脚部 = 支撑方块 + 1；脚部格必须有空碰撞
// 形状，水/岩浆列不可行走。
func SurfacePathGrid(w *World) PathGrid {
	return func(x, z int) (int, bool) {
		return surfacePathFeet(w, x, z, false)
	}
}

// SurfaceSwimPathGrid 返回两栖生物（原版使用 AmphibiousPathNavigation 的
// 生物，如青蛙/海龟）的水陆通用行走网格：除地表网格的可走列外，水面列也
// 可通行，脚部取最上层水方块的上一格（贴水面移动）。
// 近似：gmcs 的生物脚部高度只有整数，且没有浮力，因此两栖生物在水面高度
// 移动而不是像原版那样贴水面游泳；水与陆地的步进代价也相同（原版
// WaterBoundPathNavigation 会区分水中节点）。
// 水面高度必须与服务端 mobGroundY 的两栖规则一致，否则浅水可走、深水被
// 湖底落差困住。
func SurfaceSwimPathGrid(w *World) PathGrid {
	return func(x, z int) (int, bool) {
		return surfacePathFeet(w, x, z, true)
	}
}

// PathLimits 限制一次寻路的规模与允许的落差。
type PathLimits struct {
	// MaxNodes 是最大扩展节点数（超出返回 nil）。
	MaxNodes int
	// MaxRange 是起终点最大曼哈顿距离（超出直接返回 nil）。
	MaxRange int
	// MaxStepUp 是相邻列允许的最大上跳格数。
	MaxStepUp int
	// MaxFall 是相邻列允许的最大下落格数。
	MaxFall int
	// OpenableCost 是进入 PathOpenable 报告为 true 的列（需要开门的列）时
	// 追加的代价，单位为“步”。<= 0 表示不惩罚开门路线。
	OpenableCost float64
}

// pathOpenableCost 是开门路线的默认额外代价。
// 原版依据（近似）：原版 WalkNodeEvaluator 的移动代价不区分门；开门需要
// 生物贴到门边并等门打开（约 6 tick），即使走门更短也会明显慢于绕行。
// gmcs 用固定 2 步代价近似这段停顿，让能开门的生物优先选择不用开门的
// 绕行路线。这是近似，不是原版代价函数。
const pathOpenableCost = 2.0

// DefaultPathLimits 返回常用限制（512 节点、48 格、上跳 1、下落 3、开门 +2）。
func DefaultPathLimits() PathLimits {
	return PathLimits{MaxNodes: 512, MaxRange: 48, MaxStepUp: 1, MaxFall: 3, OpenableCost: pathOpenableCost}
}

// pathSlot 是哈希表中的一个格子状态。
type pathSlot struct {
	key    uint64 // 打包的列坐标（高 32 位 X、低 32 位 Z）
	feetY  int32  // 列的脚部 Y（walked 为 false 时无意义）
	parent int32  // 父槽位下标；起点为 -1
	g      float64
	gen    uint32 // 所属搜索的世代号（不等于当前世代即为空槽）
	walked bool   // 列可行走
	closed bool   // 已扩展
}

// pathHeapItem 是显式最小堆元素（按 f 排序）。
type pathHeapItem struct {
	slot int32
	f    float64
}

// pathSearch 是复用的 A* 工作区。
type pathSearch struct {
	slots      []pathSlot
	heap       []pathHeapItem
	generation uint32
}

var pathSearchPool = sync.Pool{New: func() any { return &pathSearch{} }}

// pathKey 把列坐标 (x, z) 打包为哈希键。
func pathKey(x, z int) uint64 {
	return uint64(uint32(int32(x)))<<32 | uint64(uint32(int32(z)))
}

// pathUnpackX 从键还原 X，pathUnpackZ 还原 Z。
func pathUnpackX(key uint64) int { return int(int32(key >> 32)) }
func pathUnpackZ(key uint64) int { return int(int32(key & 0xFFFFFFFF)) }

// pathHash 是键的混合哈希（splitmix64 终轧，低冲突）。
func pathHash(key uint64) uint64 {
	h := key * 0x9E3779B97F4A7C15
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	return h
}

// reset 为一次新搜索准备容量充足的工作区。不清零旧数据，用世代号区分
// 新旧内容；容量按最大插入量推导：每次扩展最多写入 4 个新槽位、扩展
// 次数不超过 maxNodes，因此插入量 ≤ 4·maxNodes+1，取容量 ≥ 6·maxNodes+16
// 的上幂可保证负载始终不超过 75%（探测一定能遇到空槽）。
func (ps *pathSearch) reset(maxNodes int) {
	need := 16
	for need < 6*maxNodes+16 {
		need <<= 1
	}
	if cap(ps.slots) < need {
		ps.slots = make([]pathSlot, need)
	} else {
		ps.slots = ps.slots[:need]
	}
	heapCap := maxNodes * 2
	if heapCap < 64 {
		heapCap = 64
	}
	if cap(ps.heap) < heapCap {
		ps.heap = make([]pathHeapItem, 0, heapCap)
	} else {
		ps.heap = ps.heap[:0]
	}
	ps.generation++
	if ps.generation == 0 {
		// 世代号回绕：清空一次以区分残留内容（约 40 亿次搜索后才发生）。
		clear(ps.slots)
		ps.generation = 1
	}
}

// probe 返回键对应的槽位下标（found=true）；若键不在表中，返回可直接插入的空槽位下标（found=false）。
func (ps *pathSearch) probe(key uint64) (int32, bool) {
	mask := uint64(len(ps.slots) - 1)
	gen := ps.generation
	slots := ps.slots
	for i := pathHash(key) & mask; ; i = (i + 1) & mask {
		slot := &slots[i]
		if slot.gen != gen {
			return int32(i), false
		}
		if slot.key == key {
			return int32(i), true
		}
	}
}

// find 返回键对应的槽位下标；键不在表中时返回 -1。
func (ps *pathSearch) find(key uint64) int32 {
	slot, found := ps.probe(key)
	if !found {
		return -1
	}
	return slot
}

// insert 写入新槽位并返回其下标；调用方必须保证键不在表中。
func (ps *pathSearch) insert(key uint64, feetY int32, walked bool, g float64, parent int32) int32 {
	slot, _ := ps.probe(key)
	s := &ps.slots[slot]
	s.gen = ps.generation
	s.key = key
	s.feetY = feetY
	s.walked = walked
	s.g = g
	s.parent = parent
	s.closed = false
	return slot
}

// push 把槽位按 f 值送入最小堆。
func (ps *pathSearch) push(slot int32, f float64) {
	h := append(ps.heap, pathHeapItem{})
	i := len(h) - 1
	for i > 0 {
		parent := (i - 1) >> 1
		p := h[parent]
		if p.f <= f {
			break
		}
		h[i] = p
		i = parent
	}
	h[i] = pathHeapItem{slot: slot, f: f}
	ps.heap = h
}

// pop 弹出并返回 f 值最小的元素；调用方必须保证堆非空。
func (ps *pathSearch) pop() pathHeapItem {
	h := ps.heap
	top := h[0]
	last := len(h) - 1
	item := h[last]
	h = h[:last]
	ps.heap = h
	if last == 0 {
		return top
	}
	i := 0
	half := last >> 1
	itemF := item.f
	for i < half {
		left := (i << 1) + 1
		child := h[left]
		if right := left + 1; right < last && h[right].f < child.f {
			left = right
			child = h[right]
		}
		if itemF <= child.f {
			break
		}
		h[i] = child
		i = left
	}
	h[i] = item
	return top
}

// reconstruct 从终点沿父链回溯，返回不含起点的正向路径（新分配，可安全
// 逃逸到调用方；工作区随后归还池中）。
func (ps *pathSearch) reconstruct(end, start int32) []PathNode {
	count := 0
	for slot := end; slot != start; slot = ps.slots[slot].parent {
		count++
	}
	path := make([]PathNode, count)
	slot := end
	for i := count - 1; i >= 0; i-- {
		state := &ps.slots[slot]
		path[i] = PathNode{X: pathUnpackX(state.key), Y: int(state.feetY), Z: pathUnpackZ(state.key)}
		slot = state.parent
	}
	return path
}

func absDiffUint64(a, b int) uint64 {
	if a >= b {
		return uint64(a) - uint64(b)
	}
	return uint64(b) - uint64(a)
}

// manhattanDistance 返回水平曼哈顿距离。
func manhattanDistance(ax, az, bx, bz int) int {
	dx := absDiffUint64(ax, bx)
	dz := absDiffUint64(az, bz)
	if dx > uint64(math.MaxInt)-dz {
		return math.MaxInt
	}
	return int(dx + dz)
}

// pathHeuristic 是八邻接网格的 octile 距离启发式（目标允许“相邻即到达”，
// 因此减去 1 仍然可采纳）。
func pathHeuristic(n, goal PathNode) float64 {
	dx := absDiffUint64(n.X, goal.X)
	dz := absDiffUint64(n.Z, goal.Z)
	if dx < dz {
		dx, dz = dz, dx
	}
	d := float64(dx) + (math.Sqrt2-1)*float64(dz)
	if d <= 1 {
		return 0
	}
	return d - 1
}

// pathJumpCost 是上跳一格（需要起跳）的额外代价。
// 原版依据（近似）：原版 WalkNodeEvaluator 的移动代价只用节点间距离，并不
// 显式惩罚跳跃；但生物跳上一格要经过约 10 tick 的起跳与滞空（跳跃初速度
// 0.42、重力 0.08），而水平走一格约 5 tick，因此原版生物实际上明显倾向于
// 绕行而不是反复起跳。gmcs 用显式额外代价近似这个时间差，避免路径贴着地形
// 边缘连续上跳。这是近似，不是原版代价函数。
const pathJumpCost = 1.0

// pathStepCost 是相邻列移动的代价：对角移动按 √2，上跳 +pathJumpCost 且
// 每格 +0.4，下落每格 +0.1。
func pathStepCost(dy int, diagonal bool) float64 {
	cost := 1.0
	if diagonal {
		cost = math.Sqrt2
	}
	if dy > 0 {
		cost += pathJumpCost + 0.4*float64(dy)
	} else if dy < 0 {
		cost += 0.1 * float64(-dy)
	}
	return cost
}

// pathArrived 报告节点 n 是否视为到达目标：八邻接相邻（切比雪夫距离 ≤ 1）
// 且高度差不超过 1 格（生物可触及的范围）。
func pathArrived(n, goal PathNode) bool {
	dx := n.X - goal.X
	if dx < 0 {
		dx = -dx
	}
	dz := n.Z - goal.Z
	if dz < 0 {
		dz = -dz
	}
	if dx > 1 || dz > 1 {
		return false
	}
	dy := n.Y - goal.Y
	return dy >= -1 && dy <= 1
}

// FindPath 在行走网格上做 A* 搜索。
//
// from 是起点（其 Y 会被网格值覆盖）；goal 是目标格。当搜索到达目标格
// 或与目标水平相邻（曼哈顿距离 ≤ 1、高度差 ≤ 1）时结束——后者让生物可以
// 停在不可站立的玩家旁边。
//
// 返回不含起点的节点序列（最后一项为终点/相邻点）；起点已到达时返回
// 非 nil 空序列；无路径或超限返回 nil。
func FindPath(grid PathGrid, from, goal PathNode, limits PathLimits) []PathNode {
	return FindPathWithOpenables(grid, nil, from, goal, limits)
}

// FindPathWithOpenables 与 FindPath 相同，但进入 openable 报告为 true 的列
// 时追加 limits.OpenableCost 代价，用于让生物比较“绕行”与“开门通过”。
// 追加代价只抬高实际 g 值、不改变启发式，因此启发式仍然可采纳，搜索仍
// 返回该代价模型下的最短路。
func FindPathWithOpenables(grid PathGrid, openable PathOpenable, from, goal PathNode, limits PathLimits) []PathNode {
	return FindPathWithCosts(grid, openable, nil, from, goal, limits)
}

// FindPathWithCosts 在 FindPathWithOpenables 基础上追加目标列的 PathCostFunc
// 地形代价（原版 WalkNodeEvaluator 的 PathType malus）。额外代价只抬高 g，
// 不影响可采纳启发式。
const (
	maxAllowedPathNodes = 16384
	maxAllowedPathRange = 256
)

var pathNeighbors = [8][2]int{
	{1, 0}, {-1, 0}, {0, 1}, {0, -1},
	{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
}

func FindPathWithCosts(grid PathGrid, openable PathOpenable, terrainCost PathCostFunc, from, goal PathNode, limits PathLimits) []PathNode {
	if grid == nil {
		return nil
	}
	if limits.MaxNodes <= 0 {
		limits.MaxNodes = 512
	} else if limits.MaxNodes > maxAllowedPathNodes {
		limits.MaxNodes = maxAllowedPathNodes
	}
	if limits.MaxRange <= 0 {
		limits.MaxRange = 48
	} else if limits.MaxRange > maxAllowedPathRange {
		limits.MaxRange = maxAllowedPathRange
	}
	if limits.MaxStepUp <= 0 {
		limits.MaxStepUp = 1
	}
	if limits.MaxFall <= 0 {
		limits.MaxFall = 3
	}
	if feet, ok := grid(from.X, from.Z); ok {
		from.Y = feet
	}
	if feet, ok := grid(goal.X, goal.Z); ok {
		goal.Y = feet
	}
	if manhattanDistance(from.X, from.Z, goal.X, goal.Z) > limits.MaxRange {
		return nil
	}
	if pathArrived(from, goal) {
		return []PathNode{}
	}

	search := pathSearchPool.Get().(*pathSearch)
	defer pathSearchPool.Put(search)
	search.reset(limits.MaxNodes)

	start := search.insert(pathKey(from.X, from.Z), int32(from.Y), true, 0, -1)
	search.push(start, pathHeuristic(from, goal))

	visited := 0
	gen := search.generation
	slots := search.slots
	mask := uint64(len(slots) - 1)
	openableCostValid := openable != nil && limits.OpenableCost > 0 && !math.IsNaN(limits.OpenableCost) && !math.IsInf(limits.OpenableCost, 0)
	openableCost := limits.OpenableCost

	for len(search.heap) > 0 {
		item := search.pop()
		state := &slots[item.slot]
		if state.closed {
			continue // 懒删除：槽位可能以更优代价被重新入堆
		}
		currentX := pathUnpackX(state.key)
		currentY := int(state.feetY)
		currentZ := pathUnpackZ(state.key)
		current := PathNode{X: currentX, Y: currentY, Z: currentZ}
		if pathArrived(current, goal) {
			return search.reconstruct(item.slot, start)
		}
		state.closed = true
		currentG := state.g
		visited++
		if visited > limits.MaxNodes {
			return nil
		}
		var cardX, cardZ [3]bool
		for ni, d := range pathNeighbors {
			diagonal := ni >= 4
			// 禁止从两个不可行走的方块之间斜穿（贴墙切角）。
			if diagonal {
				if !cardX[d[0]+1] || !cardZ[d[1]+1] {
					continue
				}
			}
			nx, nz := currentX+d[0], currentZ+d[1]
			key := pathKey(nx, nz)
			var next int32
			found := false
			for i := pathHash(key) & mask; ; i = (i + 1) & mask {
				s := &slots[i]
				if s.gen != gen {
					next = int32(i)
					break
				}
				if s.key == key {
					next = int32(i)
					found = true
					break
				}
			}
			nextState := &slots[next]
			if !found {
				// 首次访问该列：查询网格并缓存（不可行走的列同样缓存，
				// 避免相邻扩展时反复查询同一列）。
				feet, ok := grid(nx, nz)
				nextState.gen = gen
				nextState.key = key
				nextState.closed = false
				nextState.parent = -1
				if !ok {
					nextState.feetY = 0
					nextState.walked = false
					nextState.g = 0
					continue
				}
				nextState.feetY = int32(feet)
				nextState.walked = true
				nextState.g = math.Inf(1)
			}
			if !nextState.walked {
				continue
			}
			if ni < 2 {
				cardX[d[0]+1] = true
			} else if ni < 4 {
				cardZ[d[1]+1] = true
			}
			if nextState.closed {
				continue
			}
			dy := int(nextState.feetY) - currentY
			if dy > limits.MaxStepUp || dy < -limits.MaxFall {
				continue
			}
			g := currentG + pathStepCost(dy, diagonal)
			if nextState.g <= g {
				continue
			}
			if terrainCost != nil {
				if extra := terrainCost(nx, nz); extra > 0 && !math.IsNaN(extra) && !math.IsInf(extra, 0) {
					g += extra
					if nextState.g <= g {
						continue
					}
				}
			}
			if openableCostValid && openable(nx, nz) {
				g += openableCost
				if nextState.g <= g {
					continue
				}
			}
			nextState.g = g
			nextState.parent = item.slot
			search.push(next, g+pathHeuristic(PathNode{X: nx, Y: int(nextState.feetY), Z: nz}, goal))
		}
	}
	return nil
}

// surfacePathFeetLocked 在调用方已持有 c.mu.RLock() 且已拿到 col 的前提下，
// 计算 (lx, lz) 列的可行走脚部高度，供并行寻路按单次读锁批量探测复用。
func (c *Chunk) surfacePathFeetLocked(lx, lz int, col Column, waterAllowed bool) (int, bool) {
	if !col.HasTop || !col.HasSolid || registry.IsLavaState(col.TopState) {
		return 0, false
	}
	if registry.IsWaterState(col.TopState) {
		if !waterAllowed {
			return 0, false
		}
		return col.TopY + 1, true
	}
	for y := col.TopY; y >= WorldMinY; y-- {
		state := c.getBlockStateLocked(lx, y, lz)
		if registry.IsWaterState(state) || registry.IsLavaState(state) {
			return 0, false
		}
		if !pathSupportingState(state) {
			continue
		}
		feet := y + 1
		feetState := c.getBlockStateLocked(lx, feet, lz)
		if feetState != AirBlock && len(registry.BlockStateShape(feetState)) != 0 {
			return 0, false
		}
		return feet, true
	}
	return 0, false
}

// SurfaceColumnProbe 在单次区块读锁内同时完成列顶查询、地表可行走脚部计算以及
// [rangeY0, rangeY0+len(rangeOut)) 与 [feet, feet+bodyHeight) 方块状态读取，
// 供并行 AI 寻路按区块缓存复用，消除重复的 World/Chunk 锁竞争。
func (c *Chunk) SurfaceColumnProbe(lx, lz int, waterAllowed bool, rangeY0 int, rangeOut []uint16,
	bodyHeight int, bodyOut []uint16) (col Column, feet int, walkable bool) {
	if c == nil || lx < 0 || lx >= SectionSize || lz < 0 || lz >= SectionSize {
		return Column{}, 0, false
	}
	index := (lz << 4) | lx
	c.mu.RLock()
	hasCol := false
	if c.heights != nil {
		topValue := c.heights.top[index]
		solidValue := c.heights.solid[index]
		if topValue != 0 && solidValue != 0 {
			col = c.columnFromValuesLocked(lx, lz, topValue, solidValue)
			hasCol = true
		}
	}
	if !hasCol {
		c.mu.RUnlock()
		col = c.Column(lx, lz)
		c.mu.RLock()
	}
	for i := range rangeOut {
		rangeOut[i] = c.getBlockStateLocked(lx, rangeY0+i, lz)
	}
	feet, walkable = c.surfacePathFeetLocked(lx, lz, col, waterAllowed)
	if walkable && bodyHeight > 0 {
		n := bodyHeight
		if n > len(bodyOut) {
			n = len(bodyOut)
		}
		for i := 0; i < n; i++ {
			bodyOut[i] = c.getBlockStateLocked(lx, feet+i, lz)
		}
	}
	c.mu.RUnlock()
	return col, feet, walkable
}

// SurfaceTerrainProbe 在单次区块读锁内返回列顶状态及地表可行走时的脚部/支撑方块状态，
// 供并行 AI 寻路地形代价计算复用，避免多次加锁与世界哈希表查表。
func (c *Chunk) SurfaceTerrainProbe(lx, lz int) (topState, feetState, supportState uint16, walkable bool) {
	if c == nil || lx < 0 || lx >= SectionSize || lz < 0 || lz >= SectionSize {
		return AirBlock, AirBlock, AirBlock, false
	}
	index := (lz << 4) | lx
	c.mu.RLock()
	var col Column
	hasCol := false
	if c.heights != nil {
		topValue := c.heights.top[index]
		solidValue := c.heights.solid[index]
		if topValue != 0 && solidValue != 0 {
			col = c.columnFromValuesLocked(lx, lz, topValue, solidValue)
			hasCol = true
		}
	}
	if !hasCol {
		c.mu.RUnlock()
		col = c.Column(lx, lz)
		c.mu.RLock()
	}
	topState = col.TopState
	feet, ok := c.surfacePathFeetLocked(lx, lz, col, false)
	if ok {
		feetState = c.getBlockStateLocked(lx, feet, lz)
		supportState = c.getBlockStateLocked(lx, feet-1, lz)
		walkable = true
	}
	c.mu.RUnlock()
	return topState, feetState, supportState, walkable
}
