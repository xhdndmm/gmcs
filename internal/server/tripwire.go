//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 绊线：TripWireBlock / TripWireHookBlock 的简化移植。
//
// 语义：
//   - 绊线只有两端都连接到朝向线内的绊线钩时才成为有效线路；
//   - 任意非旁观实体进入线路上的绊线方块检测盒 → 整条线路通电，
//     绊线 powered=true、两端钩 powered/attached=true，钩向相邻方块输出 15；
//   - 实体离开后由 10 tick 计划刻重算（与原版相同的延迟）；
//   - 绊线钩自身通电时沿 facing 方向输出 15。
//
// 与压力板一致，实体进入检测只扫描未通电的绊线；已通电线路由计划刻负责
// 释放，避免站立不动时每 tick 扫描整条线路。

const (
	tripwireName     = "minecraft:tripwire"
	tripwireHookName = "minecraft:tripwire_hook"

	// tripwireMaxLength 是原版 TripWireHookBlock 的最大连线长度（不含钩）。
	tripwireMaxLength = 40
	// tripwireUpdateDelay 是原版 TripWireBlock 的计划刻延迟。
	tripwireUpdateDelay = 10
)

// tripwireAxis 是绊线可连接的两种水平轴。
type tripwireAxis struct {
	negative string
	positive string
}

var tripwireAxes = [2]tripwireAxis{
	{negative: "north", positive: "south"},
	{negative: "west", positive: "east"},
}

// tripwireLine 是一条有效绊线的方块坐标（wires 按 negative→positive 排列）。
type tripwireLine struct {
	wires [][3]int
	hooks [][3]int
}

// tripwireStateFast 是“未通电绊线”的数组查表，供实体进入扫描热路径过滤。
var tripwireStateFast = buildTripwireStateFast()

func buildTripwireStateFast() [65536]uint8 {
	var table [65536]uint8
	states := registry.BlockPropertyStates[tripwireName]
	for _, state := range states {
		if state.Props["powered"] == "false" {
			table[state.ID] = 1
		}
	}
	return table
}

const (
	twBitNorth uint8 = 1 << iota
	twBitSouth
	twBitWest
	twBitEast
	twBitPowered
	twBitAttached
	twBitDisarmed
)

type tripwireTablesData struct {
	wireBits  [128]uint8
	wireByBit [128]uint16
	wireStart uint16
	wireOK    bool

	hookBits  [16]uint8
	hookByBit [4][2][2]uint16 // [facing][attached][powered]
	hookStart uint16
	hookOK    bool
}

var tripwireTables = sync.OnceValue(func() *tripwireTablesData {
	d := &tripwireTablesData{}
	if states, ok := registry.BlockPropertyStates[tripwireName]; ok && len(states) > 0 {
		minID, maxID := states[0].ID, states[0].ID
		for _, st := range states {
			if st.ID < minID {
				minID = st.ID
			}
			if st.ID > maxID {
				maxID = st.ID
			}
		}
		if maxID-minID < 128 {
			d.wireStart = minID
			for _, st := range states {
				var bits uint8
				if st.Props["north"] == "true" {
					bits |= twBitNorth
				}
				if st.Props["south"] == "true" {
					bits |= twBitSouth
				}
				if st.Props["west"] == "true" {
					bits |= twBitWest
				}
				if st.Props["east"] == "true" {
					bits |= twBitEast
				}
				if st.Props["powered"] == "true" {
					bits |= twBitPowered
				}
				if st.Props["attached"] == "true" {
					bits |= twBitAttached
				}
				if st.Props["disarmed"] == "true" {
					bits |= twBitDisarmed
				}
				d.wireBits[st.ID-minID] = bits
				d.wireByBit[bits] = st.ID
			}
			d.wireOK = true
		}
	}
	if states, ok := registry.BlockPropertyStates[tripwireHookName]; ok && len(states) > 0 {
		minID, maxID := states[0].ID, states[0].ID
		for _, st := range states {
			if st.ID < minID {
				minID = st.ID
			}
			if st.ID > maxID {
				maxID = st.ID
			}
		}
		if maxID-minID < 16 {
			d.hookStart = minID
			for _, st := range states {
				f := uint8(horizontalFacingIndex(st.Props["facing"]))
				var attached, powered uint8
				if st.Props["attached"] == "true" {
					attached = 1
				}
				if st.Props["powered"] == "true" {
					powered = 1
				}
				d.hookBits[st.ID-minID] = f | (attached << 2) | (powered << 3)
				d.hookByBit[f][attached][powered] = st.ID
			}
			d.hookOK = true
		}
	}
	return d
})

func (d *tripwireTablesData) wireBitsOf(state uint16) (uint8, bool) {
	if !d.wireOK || state == world.AirBlock || state < d.wireStart || state >= d.wireStart+128 {
		return 0, false
	}
	return d.wireBits[state-d.wireStart], true
}

func (d *tripwireTablesData) hookInfoOf(state uint16) (facing uint8, attached bool, powered bool, ok bool) {
	if !d.hookOK || state == world.AirBlock || state < d.hookStart || state >= d.hookStart+16 {
		return 0, false, false, false
	}
	bits := d.hookBits[state-d.hookStart]
	return bits & 3, (bits & 4) != 0, (bits & 8) != 0, true
}

func dirBitOf(dir string) uint8 {
	switch dir {
	case "north":
		return twBitNorth
	case "south":
		return twBitSouth
	case "west":
		return twBitWest
	case "east":
		return twBitEast
	}
	return 0
}

// tripwireConnected 报告绊线状态是否在 dir 方向连接。
func tripwireConnected(props map[string]string, dir string) bool {
	return props != nil && props[dir] == "true"
}

// tripwireBox 返回绊线实体检测盒（原版 TripWireBlock SHAPE 的无附着版本，
// 高 1/16 格）。
func tripwireBox(x, y, z int) world.Box {
	return world.Box{
		MinX: float64(x) + 1.0/16, MinY: float64(y), MinZ: float64(z) + 1.0/16,
		MaxX: float64(x) + 15.0/16, MaxY: float64(y) + 1.0/16, MaxZ: float64(z) + 15.0/16,
	}
}

type r1704TripwireDirInfo struct {
	dx, dz     int
	bit        uint8
	oppBit     uint8
	facingIdx  uint8
	oppFaceIdx uint8
}

// north(0), south(1), west(2), east(3) — matching horizontalFacingIndex
var r1704TripwireDirs = [4]r1704TripwireDirInfo{
	{dx: 0, dz: -1, bit: twBitNorth, oppBit: twBitSouth, facingIdx: 0, oppFaceIdx: 1},
	{dx: 0, dz: 1, bit: twBitSouth, oppBit: twBitNorth, facingIdx: 1, oppFaceIdx: 0},
	{dx: -1, dz: 0, bit: twBitWest, oppBit: twBitEast, facingIdx: 2, oppFaceIdx: 3},
	{dx: 1, dz: 0, bit: twBitEast, oppBit: twBitWest, facingIdx: 3, oppFaceIdx: 2},
}

var r1704TripwireAxisIdx = [2][2]uint8{
	{0, 1}, // north, south
	{2, 3}, // west, east
}

// tripwireLineAt 从任意绊线方块出发寻找一条两端都有正确朝向钩子的线路。
// 若方块在交叉点同时属于两条有效线路，会合并两条线路的方块与钩子；
// 任一条有效线路即可通电。没有完整钩子对时返回 nil。
func (s *Server) tripwireLineAt(w *world.World, pos [3]int) *tripwireLine {
	if w == nil {
		return nil
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return nil
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	tb := tripwireTables()
	bits, ok := tb.wireBitsOf(state)
	if !ok {
		return nil
	}
	var wiresBuf [tripwireMaxLength*2 + 2][3]int
	var wireCount int
	var hooksBuf [4][3]int
	var hookCount int
	addWire := func(cell [3]int) {
		for i := 0; i < wireCount; i++ {
			if wiresBuf[i] == cell {
				return
			}
		}
		if wireCount < len(wiresBuf) {
			wiresBuf[wireCount] = cell
			wireCount++
		}
	}
	addHook := func(cell [3]int) {
		for i := 0; i < hookCount; i++ {
			if hooksBuf[i] == cell {
				return
			}
		}
		if hookCount < len(hooksBuf) {
			hooksBuf[hookCount] = cell
			hookCount++
		}
	}
	valid := false
	for _, pair := range r1704TripwireAxisIdx {
		negDir := r1704TripwireDirs[pair[0]]
		posDir := r1704TripwireDirs[pair[1]]
		if (bits&negDir.bit) == 0 && (bits&posDir.bit) == 0 {
			continue
		}
		var axWires [tripwireMaxLength*2 + 1][3]int
		var axHooks [2][3]int
		nWires, ok := s.r1704TripwireAxisAtBits(w, tb, pos, bits, negDir, posDir, &axWires, &axHooks)
		if !ok {
			continue
		}
		valid = true
		if wireCount == 0 {
			copy(wiresBuf[:nWires], axWires[:nWires])
			wireCount = nWires
			hooksBuf[0] = axHooks[0]
			hooksBuf[1] = axHooks[1]
			hookCount = 2
		} else {
			for i := 0; i < nWires; i++ {
				addWire(axWires[i])
			}
			addHook(axHooks[0])
			addHook(axHooks[1])
		}
	}
	if !valid {
		return nil
	}
	line := &tripwireLine{
		wires: make([][3]int, wireCount),
		hooks: make([][3]int, hookCount),
	}
	copy(line.wires, wiresBuf[:wireCount])
	copy(line.hooks, hooksBuf[:hookCount])
	return line
}

// r1704TripwireAxisAtBits 沿一条轴展开线路，使用调用方栈缓冲避免堆分配。
func (s *Server) r1704TripwireAxisAtBits(
	w *world.World,
	tb *tripwireTablesData,
	pos [3]int,
	startBits uint8,
	negDir, posDir r1704TripwireDirInfo,
	outWires *[tripwireMaxLength*2 + 1][3]int,
	outHooks *[2][3]int,
) (int, bool) {
	var negative [tripwireMaxLength][3]int
	negLen := 0
	cur := pos
	curBits := startBits
	for i := 0; i < tripwireMaxLength; i++ {
		if (curBits & negDir.bit) == 0 {
			break
		}
		next := [3]int{cur[0] + negDir.dx, cur[1], cur[2] + negDir.dz}
		nextState := w.BlockAtNoLoad(next[0], next[1], next[2])
		bits, ok := tb.wireBitsOf(nextState)
		if !ok || (bits&posDir.bit) == 0 {
			break
		}
		negative[negLen] = next
		negLen++
		cur = next
		curBits = bits
	}
	negativeEnd := cur
	var positive [tripwireMaxLength][3]int
	posLen := 0
	cur = pos
	curBits = startBits
	for i := 0; i < tripwireMaxLength; i++ {
		if (curBits & posDir.bit) == 0 {
			break
		}
		next := [3]int{cur[0] + posDir.dx, cur[1], cur[2] + posDir.dz}
		nextState := w.BlockAtNoLoad(next[0], next[1], next[2])
		bits, ok := tb.wireBitsOf(nextState)
		if !ok || (bits&negDir.bit) == 0 {
			break
		}
		positive[posLen] = next
		posLen++
		cur = next
		curBits = bits
	}
	positiveEnd := cur
	if negLen+posLen+1 < 2 {
		return 0, false
	}
	negHookPos := [3]int{negativeEnd[0] + negDir.dx, negativeEnd[1], negativeEnd[2] + negDir.dz}
	posHookPos := [3]int{positiveEnd[0] + posDir.dx, positiveEnd[1], positiveEnd[2] + posDir.dz}
	if !s.r1704TripwireHookFacingIdx(w, tb, negHookPos, negDir.oppFaceIdx) ||
		!s.r1704TripwireHookFacingIdx(w, tb, posHookPos, posDir.oppFaceIdx) {
		return 0, false
	}
	idx := 0
	for i := negLen - 1; i >= 0; i-- {
		outWires[idx] = negative[i]
		idx++
	}
	outWires[idx] = pos
	idx++
	copy(outWires[idx:], positive[:posLen])
	idx += posLen
	outHooks[0] = negHookPos
	outHooks[1] = posHookPos
	return idx, true
}

func (s *Server) r1704TripwireHookFacingIdx(w *world.World, tb *tripwireTablesData, pos [3]int, facingIdx uint8) bool {
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	f, _, _, ok := tb.hookInfoOf(state)
	return ok && f == facingIdx
}

// tripwireHookFacing 报告 pos 是否为 facing 指定的绊线钩。
func (s *Server) tripwireHookFacing(w *world.World, pos [3]int, facing string) ([3]int, bool) {
	if s.r1704TripwireHookFacingIdx(w, tripwireTables(), pos, uint8(horizontalFacingIndex(facing))) {
		return pos, true
	}
	return pos, false
}

// updateTripwireAt 重算一条线路的通电状态；由实体进入与计划刻调用。
func (s *Server) updateTripwireAt(w *world.World, dim world.Dimension, pos [3]int) {
	if w == nil {
		return
	}
	line := s.tripwireLineAt(w, pos)
	if line == nil {
		return
	}
	powered := false
	for _, cell := range line.wires {
		if s.countEntitiesInPlateBoxLimit(dim, tripwireBox(cell[0], cell[1], cell[2]), false, 1) > 0 {
			powered = true
			break
		}
	}
	s.applyTripwirePower(w, dim, line, powered)
	if powered {
		s.scheduleRedstoneTick(dim, pos, tripwireUpdateDelay)
	}
}

// setTripwireState 写入已查表的绊线/钩子状态，语义与 setRedstoneBlock 一致但避免属性 map 分配。
func (s *Server) setTripwireState(w *world.World, x, y, z int, oldState, newState uint16) bool {
	if !w.SetBlockLoaded(x, y, z, newState) {
		return false
	}
	dim := w.Dimension()
	s.playRedstoneComponentSound(dim, [3]int{x, y, z}, oldState, newState)
	s.broadcastBlockUpdate(dim, x, y, z, int32(newState))
	s.updateRedstoneAround(dim, x, y, z)
	return true
}

// applyTripwirePower 把通电状态写入线路上所有绊线与钩子（仅变化时写方块）。
func (s *Server) applyTripwirePower(w *world.World, dim world.Dimension, line *tripwireLine, powered bool) {
	if w == nil || line == nil {
		return
	}
	tb := tripwireTables()
	var poweredU8 uint8
	if powered {
		poweredU8 = 1
	}
	for _, cell := range line.wires {
		state := w.BlockAtNoLoad(cell[0], cell[1], cell[2])
		bits, ok := tb.wireBitsOf(state)
		if !ok {
			continue
		}
		isPowered := (bits & twBitPowered) != 0
		if isPowered == powered {
			continue
		}
		nextBits := bits &^ twBitPowered
		if powered {
			nextBits |= twBitPowered
		}
		s.setTripwireState(w, cell[0], cell[1], cell[2], state, tb.wireByBit[nextBits])
	}
	for _, cell := range line.hooks {
		state := w.BlockAtNoLoad(cell[0], cell[1], cell[2])
		f, attached, isPowered, ok := tb.hookInfoOf(state)
		if !ok {
			continue
		}
		if isPowered == powered && attached {
			continue
		}
		s.setTripwireState(w, cell[0], cell[1], cell[2], state, tb.hookByBit[f][1][poweredU8])
	}
}

// updateTripwireConnections 在放置绊线或钩子后更新本格与水平邻居的连接属性。
// 绊线只连接绊线或朝向本格的钩子；钩子在相邻绊线存在时标记 attached。
func (s *Server) updateTripwireConnections(w *world.World, dim world.Dimension, pos [3]int) {
	if w == nil {
		return
	}
	tb := tripwireTables()
	curState := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	curWireBits, isCurWire := tb.wireBitsOf(curState)
	curHookFacing, curHookAttached, curHookPowered, isCurHook := uint8(0), false, false, false
	if !isCurWire {
		curHookFacing, curHookAttached, curHookPowered, isCurHook = tb.hookInfoOf(curState)
		if !isCurHook {
			return
		}
	}
	// 先更新本格：绊线按邻居决定连接；钩子按 facing 前方的绊线决定 attached。
	if isCurWire {
		nextBits := curWireBits
		for _, d := range r1704TripwireDirs {
			nState := w.BlockAtNoLoad(pos[0]+d.dx, pos[1], pos[2]+d.dz)
			_, connect := tb.wireBitsOf(nState)
			if !connect {
				if nf, _, _, ok := tb.hookInfoOf(nState); ok && nf == d.oppFaceIdx {
					connect = true
				}
			}
			if connect {
				nextBits |= d.bit
			} else {
				nextBits &^= d.bit
			}
		}
		if nextBits != curWireBits {
			s.setTripwireState(w, pos[0], pos[1], pos[2], curState, tb.wireByBit[nextBits])
		}
	} else if isCurHook {
		fd := r1704TripwireDirs[curHookFacing&3]
		nState := w.BlockAtNoLoad(pos[0]+fd.dx, pos[1], pos[2]+fd.dz)
		_, attached := tb.wireBitsOf(nState)
		if attached != curHookAttached {
			var attU8, powU8 uint8
			if attached {
				attU8 = 1
			}
			if curHookPowered {
				powU8 = 1
			}
			s.setTripwireState(w, pos[0], pos[1], pos[2], curState, tb.hookByBit[curHookFacing][attU8][powU8])
		}
	}
	// 再更新邻居：让已有绊线/钩子连接到新方块。
	for _, d := range r1704TripwireDirs {
		nx, ny, nz := pos[0]+d.dx, pos[1], pos[2]+d.dz
		nState := w.BlockAtNoLoad(nx, ny, nz)
		if nState == world.AirBlock {
			continue
		}
		if nBits, ok := tb.wireBitsOf(nState); ok {
			connect := isCurWire
			if isCurHook && curHookFacing == d.facingIdx {
				connect = true
			}
			nextBits := nBits
			if connect {
				nextBits |= d.oppBit
			} else {
				nextBits &^= d.oppBit
			}
			if nextBits != nBits {
				s.setTripwireState(w, nx, ny, nz, nState, tb.wireByBit[nextBits])
			}
			continue
		}
		if nf, nAttached, nPowered, ok := tb.hookInfoOf(nState); ok {
			if isCurWire && !nAttached {
				var powU8 uint8
				if nPowered {
					powU8 = 1
				}
				s.setTripwireState(w, nx, ny, nz, nState, tb.hookByBit[nf][1][powU8])
			}
		}
	}
}
