//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铁轨自动连接与红石状态。水平/上下层坡道、弯轨、交叉与多段传播在
// updateRailNeighbors 中递归重算；动力/激活铁轨响应红石，探测铁轨由
// tickVehicles 的矿车脉冲驱动。

const detectorRailPulseTicks = 20

const (
	r1704RailNone uint8 = iota
	r1704RailNormal
	r1704RailPowered
	r1704RailDetector
	r1704RailActivator
)

var r1704RailShapeNames = [10]string{
	"north_south",
	"east_west",
	"ascending_east",
	"ascending_west",
	"ascending_north",
	"ascending_south",
	"south_east",
	"south_west",
	"north_west",
	"north_east",
}

func r1704RailShapeIndex(shape string) uint8 {
	for i, s := range r1704RailShapeNames {
		if s == shape {
			return uint8(i)
		}
	}
	return 255
}

type r1704RailEntry struct {
	name      string
	kind      uint8
	shape     uint8
	powered   bool
	valid     bool
	byShape   [10]uint16
	hasShape  uint16
	byPowered [2]uint16
	hasPow    uint8
}

var r1704RailTable = sync.OnceValue(func() *[65536]r1704RailEntry {
	table := new([65536]r1704RailEntry)
	type shapeGroupKey struct {
		name        string
		waterlogged string
		powered     string
	}
	type powGroupKey struct {
		name        string
		waterlogged string
		shape       uint8
	}
	defs := [4]struct {
		name string
		kind uint8
	}{
		{"minecraft:rail", r1704RailNormal},
		{"minecraft:powered_rail", r1704RailPowered},
		{"minecraft:detector_rail", r1704RailDetector},
		{"minecraft:activator_rail", r1704RailActivator},
	}
	shapeGroups := make(map[shapeGroupKey][10]uint16)
	shapeMasks := make(map[shapeGroupKey]uint16)
	powGroups := make(map[powGroupKey][2]uint16)
	powMasks := make(map[powGroupKey]uint8)
	for _, def := range defs {
		states, ok := registry.BlockPropertyStates[def.name]
		if !ok {
			continue
		}
		for _, st := range states {
			sh := r1704RailShapeIndex(st.Props["shape"])
			wl := st.Props["waterlogged"]
			pw := st.Props["powered"]
			pow := pw == "true"
			table[st.ID] = r1704RailEntry{
				name:    def.name,
				kind:    def.kind,
				shape:   sh,
				powered: pow,
				valid:   true,
			}
			if sh < 10 {
				gk := shapeGroupKey{name: def.name, waterlogged: wl, powered: pw}
				arr := shapeGroups[gk]
				arr[sh] = st.ID
				shapeGroups[gk] = arr
				shapeMasks[gk] |= uint16(1) << sh
			}
			if pw == "true" || pw == "false" {
				pk := powGroupKey{name: def.name, waterlogged: wl, shape: sh}
				arr := powGroups[pk]
				var idx uint8
				if pow {
					idx = 1
				}
				arr[idx] = st.ID
				powGroups[pk] = arr
				powMasks[pk] |= uint8(1) << idx
			}
		}
	}
	for _, def := range defs {
		states, ok := registry.BlockPropertyStates[def.name]
		if !ok {
			continue
		}
		for _, st := range states {
			sh := r1704RailShapeIndex(st.Props["shape"])
			wl := st.Props["waterlogged"]
			pw := st.Props["powered"]
			gk := shapeGroupKey{name: def.name, waterlogged: wl, powered: pw}
			e := &table[st.ID]
			e.byShape = shapeGroups[gk]
			e.hasShape = shapeMasks[gk]
			pk := powGroupKey{name: def.name, waterlogged: wl, shape: sh}
			e.byPowered = powGroups[pk]
			e.hasPow = powMasks[pk]
		}
	}
	return table
})

func railNameByState(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	e := r1704RailTable()[state]
	if !e.valid {
		return "", false
	}
	return e.name, true
}

func isRailBlockName(name string) bool {
	return name == "minecraft:rail" || name == "minecraft:powered_rail" ||
		name == "minecraft:detector_rail" || name == "minecraft:activator_rail"
}

// detectorRailPress 是矿车压住探测铁轨后待结算的供电更新。矿车物理在
// entityMu 内推进，供电/红石传播放到锁外统一执行。
type detectorRailPress struct {
	dim world.Dimension
	pos [3]int
}

// updateDetectorRail 把被矿车压住的探测铁轨置为 powered，并在占用期间每
// tick 刷新卸压计划刻：矿车持续在轨时保持 15，矿车离开后由
// tickDetectorRail 在最后的计划刻到点（20 tick）时清零。
func (s *Server) updateDetectorRail(w *world.World, press detectorRailPress) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(press.pos[1]); !ok {
		return
	}
	state := w.BlockAtNoLoad(press.pos[0], press.pos[1], press.pos[2])
	e := r1704RailTable()[state]
	if e.kind != r1704RailDetector {
		return
	}
	if !e.powered {
		if e.hasPow&(1<<1) == 0 {
			return
		}
		if !s.r1408SetRedstoneState(w, press.pos[0], press.pos[1], press.pos[2], e.byPowered[1]) {
			return
		}
	}
	s.rescheduleRedstoneTick(press.dim, press.pos, detectorRailPulseTicks)
}

// isRailState 报告方块状态是否为任意铁轨（供红石消费者分派）。
func isRailState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return r1704RailTable()[state].valid
}

// railStateShape 返回铁轨状态的 shape 属性。
func railStateShape(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	e := r1704RailTable()[state]
	if !e.valid || e.shape >= 10 {
		return "", false
	}
	return r1704RailShapeNames[e.shape], true
}

// railStateWithShape 复制当前铁轨状态并替换 shape（保留 powered/waterlogged 等属性）。
func railStateWithShape(name string, current uint16, shape string) uint16 {
	sh := r1704RailShapeIndex(shape)
	if sh < 10 {
		e := r1704RailTable()[current]
		if e.valid && e.name == name && e.hasShape&(uint16(1)<<sh) != 0 {
			return e.byShape[sh]
		}
	}
	var props map[string]string
	if _, old, ok := registry.StateProps(current); ok {
		props = make(map[string]string, len(old)+1)
		for key, value := range old {
			props[key] = value
		}
	} else {
		props = make(map[string]string, 1)
	}
	props["shape"] = shape
	if state, ok := registry.BlockStateWithProps(name, props); ok {
		return state
	}
	return current
}

type railDirection struct {
	name string
	dx   int
	dz   int
}

var railDirections = [...]railDirection{
	{"north", 0, -1},
	{"south", 0, 1},
	{"west", -1, 0},
	{"east", 1, 0},
}

// railAt 报告从 (x,y,z) 沿方向偏移的方块是否为铁轨。
func railAt(w *world.World, x, y, z, dx, dz int) (uint16, string, bool) {
	state := w.BlockAtNoLoad(x+dx, y, z+dz)
	name, ok := railNameByState(state)
	if !ok {
		return 0, "", false
	}
	return state, name, true
}

// desiredRailShapeIndex 根据同层邻居与上下层坡道邻居计算铁轨应使用的 shape 索引（0..9）。
func desiredRailShapeIndex(w *world.World, x, y, z int) uint8 {
	// 索引顺序对应 railDirections：0=north, 1=south, 2=west, 3=east。
	// shape 索引对应 r1704RailShapeNames：
	// 0=north_south, 1=east_west, 2=ascending_east, 3=ascending_west,
	// 4=ascending_north, 5=ascending_south, 6=south_east, 7=south_west,
	// 8=north_west, 9=north_east.
	table := r1704RailTable()
	var connected, above, below [4]bool
	for i, dir := range railDirections {
		nx, nz := x+dir.dx, z+dir.dz
		if st := w.BlockAtNoLoad(nx, y, nz); st != world.AirBlock && table[st].valid {
			connected[i] = true
			continue
		}
		if st := w.BlockAtNoLoad(nx, y+1, nz); st != world.AirBlock && table[st].valid {
			above[i] = true
		}
		if st := w.BlockAtNoLoad(nx, y-1, nz); st != world.AirBlock && table[st].valid {
			below[i] = true
		}
	}
	// 单方向高一层：该方向为坡道上升端。
	if above[0] && !above[1] {
		return 4 // ascending_north
	}
	if above[1] && !above[0] {
		return 5 // ascending_south
	}
	if above[3] && !above[2] {
		return 2 // ascending_east
	}
	if above[2] && !above[3] {
		return 3 // ascending_west
	}
	// 反向坡道：当前轨道比该方向邻居高，从邻居向上进入当前轨道。
	if below[0] && !below[1] {
		return 5 // ascending_south
	}
	if below[1] && !below[0] {
		return 4 // ascending_north
	}
	if below[3] && !below[2] {
		return 3 // ascending_west
	}
	if below[2] && !below[3] {
		return 2 // ascending_east
	}
	n, s := connected[0], connected[1]
	wst, e := connected[2], connected[3]
	switch {
	case n && s && e && wst:
		// 四向交叉优先保持直轨（南北），避免退化成弯轨。
		return 0 // north_south
	case n && s && !e && !wst:
		return 0 // north_south
	case e && wst && !n && !s:
		return 1 // east_west
	case n && e:
		return 9 // north_east
	case n && wst:
		return 8 // north_west
	case s && e:
		return 6 // south_east
	case s && wst:
		return 7 // south_west
	case n || s:
		return 0 // north_south
	case e || wst:
		return 1 // east_west
	default:
		return 0 // north_south
	}
}

// desiredRailShape 根据同层邻居与上下层坡道邻居计算铁轨应使用的 shape。
func desiredRailShape(w *world.World, x, y, z int) string {
	return r1704RailShapeNames[desiredRailShapeIndex(w, x, y, z)]
}

var r2205RailSupportBits = sync.OnceValue(func() *[1024]uint64 {
	bits := new([1024]uint64)
	count := registry.BlockWaterloggedStateCount
	if count > 65536 {
		count = 65536
	}
	for id := 0; id < count; id++ {
		if id == int(world.AirBlock) {
			continue
		}
		if len(registry.BlockStateShape(uint16(id))) > 0 {
			bits[id>>6] |= 1 << (id & 63)
		}
	}
	return bits
})

// railCanSurvive 报告铁轨下方是否有可提供支撑的方块。
func (s *Server) railCanSurvive(w *world.World, x, y, z int) bool {
	if w == nil || y <= world.WorldMinY {
		return false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if below == world.AirBlock {
		return false
	}
	return r2205RailSupportBits()[below>>6]&(1<<(below&63)) != 0
}

// railPlacementState 返回玩家放置铁轨时应使用的状态。
func (s *Server) railPlacementState(w *world.World, x, y, z int, name string, current uint16) uint16 {
	if s == nil || w == nil {
		return current
	}
	sh := desiredRailShapeIndex(w, x, y, z)
	table := r1704RailTable()
	e := table[current]
	var state uint16
	if sh < 10 && e.valid && e.name == name && e.hasShape&(uint16(1)<<sh) != 0 {
		state = e.byShape[sh]
	} else {
		state = railStateWithShape(name, current, desiredRailShape(w, x, y, z))
	}
	if name == "minecraft:powered_rail" || name == "minecraft:activator_rail" {
		if s.bestNeighborSignal(w, [3]int{x, y, z}) > 0 ||
			s.bestNeighborSignal(w, [3]int{x, y + 1, z}) > 0 {
			e := table[state]
			if e.valid && e.hasPow&(1<<1) != 0 {
				state = e.byPowered[1]
			} else if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "true"
				if updated, ok := registry.BlockStateWithProps(name, next); ok {
					state = updated
				}
			}
		}
	}
	return state
}

// refreshRail 按红石信号更新动力/激活铁轨的 powered；探测铁轨由矿车脉冲
// 控制，不使用普通红石输入。
func (s *Server) refreshRail(w *world.World, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	e := r1704RailTable()[state]
	if e.kind != r1704RailPowered && e.kind != r1704RailActivator {
		return
	}
	powered := s.bestNeighborSignal(w, pos) > 0 || s.bestNeighborSignal(w, [3]int{pos[0], pos[1] + 1, pos[2]}) > 0
	if e.powered == powered {
		return
	}
	var idx uint8
	if powered {
		idx = 1
	}
	if e.hasPow&(uint8(1)<<idx) == 0 {
		return
	}
	s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], e.byPowered[idx])
}

type r2205RailPos struct{ x, y, z int }

type r2205RailUpdateScratch struct {
	visited map[r2205RailPos]struct{}
	queue   []r2205RailPos
}

var r2205RailUpdateScratchPool = sync.Pool{
	New: func() any {
		return &r2205RailUpdateScratch{
			visited: make(map[r2205RailPos]struct{}, 32),
			queue:   make([]r2205RailPos, 0, 64),
		}
	},
}

// updateRailNeighbors 递归重算 (x,y,z) 附近铁轨的 shape，包括上下层
// 坡道邻居；使用 visited 避免多段坡道/环路重复更新。
func (s *Server) updateRailNeighbors(dim world.Dimension, w *world.World, x, y, z int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	sc := r2205RailUpdateScratchPool.Get().(*r2205RailUpdateScratch)
	visited := sc.visited
	queue := append(sc.queue[:0], r2205RailPos{x, y, z})
	defer func() {
		clear(visited)
		sc.queue = queue[:0]
		if cap(queue) <= 4096 {
			r2205RailUpdateScratchPool.Put(sc)
		}
	}()
	const maxVisitedRails = 512
	table := r1704RailTable()
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		if _, seen := visited[current]; seen || len(visited) >= maxVisitedRails {
			continue
		}
		visited[current] = struct{}{}
		for _, dx := range [3]int{-1, 0, 1} {
			for _, dy := range [3]int{-1, 0, 1} {
				for _, dz := range [3]int{-1, 0, 1} {
					if dx == 0 && dy == 0 && dz == 0 {
						continue
					}
					nx, ny, nz := current.x+dx, current.y+dy, current.z+dz
					if _, ok := world.SectionIndex(ny); !ok {
						continue
					}
					state := w.BlockAtNoLoad(nx, ny, nz)
					e := table[state]
					if !e.valid {
						continue
					}
					sh := desiredRailShapeIndex(w, nx, ny, nz)
					updatedState := state
					if sh < 10 && e.shape != sh && e.hasShape&(uint16(1)<<sh) != 0 {
						next := e.byShape[sh]
						if next != state && w.SetBlockLoaded(nx, ny, nz, next) {
							s.broadcastBlockUpdate(dim, nx, ny, nz, int32(next))
							updatedState = next
						}
					}
					npos := r2205RailPos{nx, ny, nz}
					if _, seen := visited[npos]; !seen && len(visited) < maxVisitedRails {
						queue = append(queue, npos)
					}
					s.refreshRail(w, [3]int{nx, ny, nz}, updatedState)
				}
			}
		}
	}
}

// updateRailsAround 在铁轨被移除后重算周围铁轨的 shape。
func (s *Server) updateRailsAround(dim world.Dimension, w *world.World, x, y, z int) {
	s.updateRailNeighbors(dim, w, x, y, z)
}
