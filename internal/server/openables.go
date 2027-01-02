//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 可开合方块：门、活板门、栅栏门的放置与红石联动。
//
// 对照 1.21.11 服务端字节码：
//   - FenceGateBlock.getStateForPlacement：facing = 玩家水平朝向，
//     open/powered = 放置位置是否有邻居信号，in_wall = 沿 facing 轴的前后
//     邻居是否为 `minecraft:walls` 标签方块（邻居变化时由 refreshOpenable
//     按 updateShape 语义重新计算）；
//   - DoorBlock/TrapDoorBlock/FenceGateBlock.neighborChanged：powered 变化时
//     把 powered 与 open 一起设置；门的两半由 updateShape 同步。
//
// 门铰链在 placement.go 的 doorHingeIndex 中按 DoorBlock.getHinge 计算
// （邻居坚固面/相邻下半格门 + 点击位置回退）。
//
// 已知近似（见 docs/TODO.md）：开合音效按方块材质分组广播，不使用逐方块
// BlockSetType 的完整数据。

// fenceGateFacingByIndex 返回栅栏门 facing 索引对应的方向名（与放置表一致：
// 0=north、1=south、2=west、3=east）。
func fenceGateFacingByIndex(index int) string {
	switch index {
	case 1:
		return "south"
	case 2:
		return "west"
	case 3:
		return "east"
	}
	return "north"
}

// 0=north, 1=south, 2=west, 3=east
var r1704FacingOffsets = [4][2]int{
	{0, -1},
	{0, 1},
	{-1, 0},
	{1, 0},
}

// fenceGateInWallIndex 返回栅栏门的 in_wall 索引（0/1）：沿 facing 轴的前后两个
// 邻居任一属于 `minecraft:walls` 标签即为 1。原版 FenceGateBlock 的
// getStateForPlacement 与 updateShape 都按 facing 轴判定。
// ok=false 表示两个邻居所在区块未全部加载，无法判定（调用方应保留现有值）。
func fenceGateInWallIndex(w *world.World, x, y, z, facingIndex int) (index int, ok bool) {
	if w == nil {
		return 0, false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0, false
	}
	if facingIndex < 0 || facingIndex > 3 {
		facingIndex = 0
	}
	off := r1704FacingOffsets[facingIndex]
	fx, fz := x+off[0], z+off[1]
	bx, bz := x-off[0], z-off[1]
	if !w.ChunkLoaded(fx, fz) || !w.ChunkLoaded(bx, bz) {
		return 0, false
	}
	if isWallState(w.BlockAtNoLoad(fx, y, fz)) ||
		isWallState(w.BlockAtNoLoad(bx, y, bz)) {
		return 1, true
	}
	return 0, true
}

const (
	r1704OpenableNone uint16 = iota
	r1704OpenableFenceGate
	r1704OpenableTrapdoor
	r1704OpenableDoor
)

type r1704FenceGateEntry struct {
	name       string
	inWall     uint8
	facing     uint8
	variant    uint8 // 0=closed, 1=open, 2=powered
	toggle     uint16
	hasToggle  bool
	byVarWall  [3][2]uint16
	hasVarWall [3][2]bool
}

type r1704TrapdoorEntry struct {
	name       string
	half       uint8
	facing     uint8
	variant    uint8 // 0=closed, 1=open, 2=powered
	closed     uint16
	powered    uint16
	hasClosed  bool
	hasPowered bool
}

type r1704DoorEntry struct {
	name         string
	half         uint8
	facing       uint8
	hinge        uint8
	variant      uint8 // 0=closed, 1=open, 2=powered
	lowerClosed  uint16
	upperClosed  uint16
	lowerPowered uint16
	upperPowered uint16
	hasClosed    bool
	hasPowered   bool
}

type r1704OpenableData struct {
	tag   [65536]uint16 // high 2 bits = kind, low 14 bits = 0-based slice index
	gates []r1704FenceGateEntry
	traps []r1704TrapdoorEntry
	doors []r1704DoorEntry
}

var r1704OpenableTable = sync.OnceValue(func() *r1704OpenableData {
	d := &r1704OpenableData{
		gates: make([]r1704FenceGateEntry, 0, len(registry.PlacementFenceGates)*24),
		traps: make([]r1704TrapdoorEntry, 0, len(registry.PlacementTrapdoors)*24),
		doors: make([]r1704DoorEntry, 0, len(registry.PlacementDoors)*48),
	}
	for name, closed := range registry.PlacementFenceGates {
		open, hasOpen := registry.PlacementFenceGatesOpen[name]
		powered, hasPowered := registry.PlacementFenceGatesPowered[name]
		for inWall := 0; inWall < 2; inWall++ {
			for facing := 0; facing < 4; facing++ {
				var byVarWall [3][2]uint16
				var hasVarWall [3][2]bool
				for wIdx := 0; wIdx < 2; wIdx++ {
					byVarWall[0][wIdx] = closed[wIdx][facing]
					hasVarWall[0][wIdx] = true
					if hasOpen {
						byVarWall[1][wIdx] = open[wIdx][facing]
						hasVarWall[1][wIdx] = true
					}
					if hasPowered {
						byVarWall[2][wIdx] = powered[wIdx][facing]
						hasVarWall[2][wIdx] = true
					}
				}
				// closed (variant 0)
				if len(d.gates) < 16384 {
					idx := uint16(len(d.gates))
					d.gates = append(d.gates, r1704FenceGateEntry{
						name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 0,
						toggle: open[inWall][facing], hasToggle: hasOpen,
						byVarWall: byVarWall, hasVarWall: hasVarWall,
					})
					d.tag[closed[inWall][facing]] = (r1704OpenableFenceGate << 14) | idx
				}
				// open (variant 1)
				if hasOpen && len(d.gates) < 16384 {
					idx := uint16(len(d.gates))
					d.gates = append(d.gates, r1704FenceGateEntry{
						name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 1,
						toggle: closed[inWall][facing], hasToggle: true,
						byVarWall: byVarWall, hasVarWall: hasVarWall,
					})
					d.tag[open[inWall][facing]] = (r1704OpenableFenceGate << 14) | idx
				}
				// powered (variant 2)
				if hasPowered && len(d.gates) < 16384 {
					idx := uint16(len(d.gates))
					d.gates = append(d.gates, r1704FenceGateEntry{
						name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 2,
						toggle: closed[inWall][facing], hasToggle: true,
						byVarWall: byVarWall, hasVarWall: hasVarWall,
					})
					d.tag[powered[inWall][facing]] = (r1704OpenableFenceGate << 14) | idx
				}
			}
		}
	}
	for name, closed := range registry.PlacementTrapdoors {
		open, hasOpen := registry.PlacementTrapdoorsOpen[name]
		powered, hasPowered := registry.PlacementTrapdoorsPowered[name]
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				cl := closed[half][facing]
				var pw uint16
				if hasPowered {
					pw = powered[half][facing]
				}
				if len(d.traps) < 16384 {
					idx := uint16(len(d.traps))
					d.traps = append(d.traps, r1704TrapdoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), variant: 0,
						closed: cl, powered: pw, hasClosed: true, hasPowered: hasPowered,
					})
					d.tag[cl] = (r1704OpenableTrapdoor << 14) | idx
				}
				if hasOpen && len(d.traps) < 16384 {
					idx := uint16(len(d.traps))
					d.traps = append(d.traps, r1704TrapdoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), variant: 1,
						closed: cl, powered: pw, hasClosed: true, hasPowered: hasPowered,
					})
					d.tag[open[half][facing]] = (r1704OpenableTrapdoor << 14) | idx
				}
				if hasPowered && len(d.traps) < 16384 {
					idx := uint16(len(d.traps))
					d.traps = append(d.traps, r1704TrapdoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), variant: 2,
						closed: cl, powered: pw, hasClosed: true, hasPowered: true,
					})
					d.tag[pw] = (r1704OpenableTrapdoor << 14) | idx
				}
			}
		}
	}
	for name, closed := range registry.PlacementDoors {
		open, hasOpen := registry.PlacementDoorsOpen[name]
		powered, hasPowered := registry.PlacementDoorsPowered[name]
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					lc, uc := closed[0][facing][hinge], closed[1][facing][hinge]
					var lp, up uint16
					if hasPowered {
						lp, up = powered[0][facing][hinge], powered[1][facing][hinge]
					}
					if len(d.doors) < 16384 {
						idx := uint16(len(d.doors))
						d.doors = append(d.doors, r1704DoorEntry{
							name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 0,
							lowerClosed: lc, upperClosed: uc, lowerPowered: lp, upperPowered: up,
							hasClosed: true, hasPowered: hasPowered,
						})
						d.tag[closed[half][facing][hinge]] = (r1704OpenableDoor << 14) | idx
					}
					if hasOpen && len(d.doors) < 16384 {
						idx := uint16(len(d.doors))
						d.doors = append(d.doors, r1704DoorEntry{
							name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 1,
							lowerClosed: lc, upperClosed: uc, lowerPowered: lp, upperPowered: up,
							hasClosed: true, hasPowered: hasPowered,
						})
						d.tag[open[half][facing][hinge]] = (r1704OpenableDoor << 14) | idx
					}
					if hasPowered && len(d.doors) < 16384 {
						idx := uint16(len(d.doors))
						d.doors = append(d.doors, r1704DoorEntry{
							name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 2,
							lowerClosed: lc, upperClosed: uc, lowerPowered: lp, upperPowered: up,
							hasClosed: true, hasPowered: true,
						})
						d.tag[powered[half][facing][hinge]] = (r1704OpenableDoor << 14) | idx
					}
				}
			}
		}
	}
	return d
})

type fenceGateLookupEntry struct {
	name    string
	inWall  uint8
	facing  uint8
	variant uint8 // 0=closed, 1=open, 2=powered
}

var fenceGateStateCache = sync.OnceValue(func() map[uint16]fenceGateLookupEntry {
	cache := make(map[uint16]fenceGateLookupEntry, len(registry.PlacementFenceGates)*24)
	for name, table := range registry.PlacementFenceGates {
		for inWall := 0; inWall < 2; inWall++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[inWall][facing]] = fenceGateLookupEntry{name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 0}
			}
		}
	}
	for name, table := range registry.PlacementFenceGatesOpen {
		for inWall := 0; inWall < 2; inWall++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[inWall][facing]] = fenceGateLookupEntry{name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 1}
			}
		}
	}
	for name, table := range registry.PlacementFenceGatesPowered {
		for inWall := 0; inWall < 2; inWall++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[inWall][facing]] = fenceGateLookupEntry{name: name, inWall: uint8(inWall), facing: uint8(facing), variant: 2}
			}
		}
	}
	return cache
})

// isWallState 报告方块状态是否属于 minecraft:walls 标签（原版 BlockTags.WALLS）。
func isWallState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return registry.BlockTagContains("minecraft:walls", state)
}

// isFenceGateState 报告方块状态是否为栅栏门。
func isFenceGateState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return (r1704OpenableTable().tag[state] >> 14) == r1704OpenableFenceGate
}

// isDoorState 报告方块状态是否为门。
func isDoorState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return (r1704OpenableTable().tag[state] >> 14) == r1704OpenableDoor
}

// isTrapdoorState 报告方块状态是否为活板门。
func isTrapdoorState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return (r1704OpenableTable().tag[state] >> 14) == r1704OpenableTrapdoor
}

// placeFenceGate 放置栅栏门（单格）。
func (s *Server) placeFenceGate(player *session, w *world.World, dim world.Dimension,
	x, y, z int, name string, yaw float32) bool {
	if s == nil || player == nil || w == nil || player.isDead() {
		return false
	}
	if mode := player.gameModeID(); mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	if w.Dimension() != dim || player.dimensionID() != dim {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	closed, ok := registry.PlacementFenceGates[name]
	if !ok {
		return false
	}
	facingIndex := horizontalFacingIndex(yawToFacing(yaw))
	// 原版 FenceGateBlock.getStateForPlacement：in_wall 由沿 facing 轴的两侧
	// 邻居是否为 `minecraft:walls` 标签方块决定。
	inWall, _ := fenceGateInWallIndex(w, x, y, z, facingIndex)
	state := closed[inWall][facingIndex]
	if s.bestNeighborSignal(w, [3]int{x, y, z}) > 0 {
		if powered, ok := registry.PlacementFenceGatesPowered[name]; ok {
			state = powered[inWall][facingIndex]
		}
	}
	if !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	s.updateRedstoneAround(dim, x, y, z)
	s.updateFluidsAround(dim, x, y, z)
	s.consumeHeldItem(player)
	return true
}

// toggleFenceGate 处理右键开合栅栏门。
func (s *Server) toggleFenceGate(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if w.Dimension() != player.dimensionID() {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok {
		return false
	}
	if !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
		return false
	}
	if current == world.AirBlock {
		return false
	}
	tbl := r1704OpenableTable()
	tag := tbl.tag[current]
	if (tag >> 14) != r1704OpenableFenceGate {
		return false
	}
	entry := &tbl.gates[tag&0x3fff]
	if !entry.hasToggle {
		return false
	}
	next := entry.toggle
	opening := entry.variant == 0
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(w.Dimension(), use.X, use.Y, use.Z, int32(next))
	s.playFenceGateSound(w.Dimension(), [3]int{use.X, use.Y, use.Z}, opening)
	return true
}

// refreshOpenable 按邻居信号更新门/活板门/栅栏门的 open/powered，
// 对应原版 xxxBlock.neighborChanged（powered 变化时同步 open）。
func (s *Server) refreshOpenable(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil || state == world.AirBlock {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	tbl := r1704OpenableTable()
	tag := tbl.tag[state]
	switch tag >> 14 {
	case r1704OpenableFenceGate:
		signal := s.bestNeighborSignal(w, pos) > 0
		s.r1704RefreshFenceGate(w, dim, pos, state, signal, &tbl.gates[tag&0x3fff])
	case r1704OpenableTrapdoor:
		signal := s.bestNeighborSignal(w, pos) > 0
		s.r1704RefreshTrapdoor(w, dim, pos, signal, &tbl.traps[tag&0x3fff])
	case r1704OpenableDoor:
		entry := &tbl.doors[tag&0x3fff]
		if entry.variant <= 1 {
			signal := s.bestNeighborSignal(w, pos) > 0
			s.r1704RefreshDoor(w, dim, pos, signal, entry)
		}
	}
}

func (s *Server) r1704RefreshFenceGate(w *world.World, dim world.Dimension, pos [3]int,
	state uint16, signal bool, entry *r1704FenceGateEntry) {
	variant := int(entry.variant)
	target := variant
	switch {
	case signal && variant != 2:
		target = 2
	case !signal && variant == 2:
		target = 0
	}
	wantInWall := int(entry.inWall)
	if index, known := fenceGateInWallIndex(w, pos[0], pos[1], pos[2], int(entry.facing)); known {
		wantInWall = index
	}
	if !entry.hasVarWall[target][wantInWall] {
		return
	}
	next := entry.byVarWall[target][wantInWall]
	if next == state {
		return
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	if target != variant {
		s.playFenceGateSound(dim, pos, target != 0)
	}
}

func (s *Server) r1704RefreshTrapdoor(w *world.World, dim world.Dimension, pos [3]int,
	signal bool, entry *r1704TrapdoorEntry) {
	if (entry.variant == 2) == signal {
		return
	}
	var next uint16
	if signal {
		if !entry.hasPowered {
			return
		}
		next = entry.powered
	} else {
		if !entry.hasClosed {
			return
		}
		next = entry.closed
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
		s.playTrapdoorSound(dim, pos, entry.name, signal)
	}
}

func (s *Server) r1704RefreshDoor(w *world.World, dim world.Dimension, pos [3]int,
	signal bool, entry *r1704DoorEntry) {
	if (entry.variant == 2) == signal {
		return
	}
	var lower, upper uint16
	if signal {
		if !entry.hasPowered {
			return
		}
		lower, upper = entry.lowerPowered, entry.upperPowered
	} else {
		if !entry.hasClosed {
			return
		}
		lower, upper = entry.lowerClosed, entry.upperClosed
	}
	baseY := pos[1]
	if entry.half == 1 {
		baseY = pos[1] - 1
	}
	if _, ok := world.SectionIndex(baseY); !ok {
		return
	}
	if _, ok := world.SectionIndex(baseY + 1); !ok {
		return
	}
	if w.SetBlockLoaded(pos[0], baseY, pos[2], lower) {
		s.broadcastBlockUpdate(dim, pos[0], baseY, pos[2], int32(lower))
	}
	if w.SetBlockLoaded(pos[0], baseY+1, pos[2], upper) {
		s.broadcastBlockUpdate(dim, pos[0], baseY+1, pos[2], int32(upper))
	}
	s.playDoorSound(dim, [3]int{pos[0], baseY, pos[2]}, entry.name, signal)
}

// variantOf 返回状态在关闭/打开/通电三种变体中的下标；-1 表示未识别。
func variantOf(state uint16, closed, open, powered uint16) int {
	switch state {
	case closed:
		return 0
	case open:
		return 1
	case powered:
		return 2
	}
	return -1
}

// refreshFenceGateEntry 更新栅栏门：既按邻居信号维护 open/powered，也按沿 facing 轴
// 的墙体邻居维护 in_wall（原版 FenceGateBlock.neighborChanged + updateShape）。
func (s *Server) refreshFenceGateEntry(w *world.World, dim world.Dimension, pos [3]int,
	state uint16, signal bool, entry fenceGateLookupEntry) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	variant := int(entry.variant)
	target := variant
	switch {
	case signal && variant != 2:
		target = 2
	case !signal && variant == 2:
		target = 0
	}
	inWall := int(entry.inWall)
	facing := int(entry.facing)
	wantInWall := inWall
	if index, known := fenceGateInWallIndex(w, pos[0], pos[1], pos[2], facing); known {
		wantInWall = index
	}
	var next uint16
	var ok bool
	switch target {
	case 0:
		var table [2][4]uint16
		table, ok = registry.PlacementFenceGates[entry.name]
		if ok {
			next = table[wantInWall][facing]
		}
	case 1:
		var table [2][4]uint16
		table, ok = registry.PlacementFenceGatesOpen[entry.name]
		if ok {
			next = table[wantInWall][facing]
		}
	case 2:
		var table [2][4]uint16
		table, ok = registry.PlacementFenceGatesPowered[entry.name]
		if ok {
			next = table[wantInWall][facing]
		}
	}
	if !ok || next == state {
		return
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	if target != variant {
		// 只有开合变化才播音效（in_wall 外观变化是静默的）。
		s.playFenceGateSound(dim, pos, target != 0)
	}
}

// refreshTrapdoorEntry 更新活板门。
func (s *Server) refreshTrapdoorEntry(w *world.World, dim world.Dimension, pos [3]int,
	signal bool, entry trapdoorLookupEntry) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if (entry.variant == 2) == signal {
		return
	}
	var next uint16
	var ok bool
	if signal {
		var powered [2][4]uint16
		powered, ok = registry.PlacementTrapdoorsPowered[entry.name]
		if ok {
			next = powered[entry.half][entry.facing]
		}
	} else {
		var closed [2][4]uint16
		closed, ok = registry.PlacementTrapdoors[entry.name]
		if ok {
			next = closed[entry.half][entry.facing]
		}
	}
	if !ok {
		return
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
		s.playTrapdoorSound(dim, pos, entry.name, signal)
	}
}

// refreshDoorEntry 更新门的上下两格。
func (s *Server) refreshDoorEntry(w *world.World, dim world.Dimension, pos [3]int,
	signal bool, entry doorLookupEntry) {
	if s == nil || w == nil {
		return
	}
	if (entry.variant == 2) == signal {
		return
	}
	var table [2][4][2]uint16
	var ok bool
	if signal {
		table, ok = registry.PlacementDoorsPowered[entry.name]
	} else {
		table, ok = registry.PlacementDoors[entry.name]
	}
	if !ok {
		return
	}
	baseY := pos[1]
	if entry.half == 1 {
		baseY = pos[1] - 1
	}
	if _, ok := world.SectionIndex(baseY); !ok {
		return
	}
	if _, ok := world.SectionIndex(baseY + 1); !ok {
		return
	}
	lower, upper := table[0][entry.facing][entry.hinge], table[1][entry.facing][entry.hinge]
	if w.SetBlockLoaded(pos[0], baseY, pos[2], lower) {
		s.broadcastBlockUpdate(dim, pos[0], baseY, pos[2], int32(lower))
	}
	if w.SetBlockLoaded(pos[0], baseY+1, pos[2], upper) {
		s.broadcastBlockUpdate(dim, pos[0], baseY+1, pos[2], int32(upper))
	}
	s.playDoorSound(dim, [3]int{pos[0], baseY, pos[2]}, entry.name, signal)
}
