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
	pos := [3]int{x, y, z}
	dir := fenceGateFacingByIndex(facingIndex)
	front := offsetDir(pos, dir)
	back := offsetDir(pos, oppositeDir(dir))
	if !w.ChunkLoaded(front[0], front[2]) || !w.ChunkLoaded(back[0], back[2]) {
		return 0, false
	}
	if isWallState(w.BlockAtNoLoad(front[0], front[1], front[2])) ||
		isWallState(w.BlockAtNoLoad(back[0], back[1], back[2])) {
		return 1, true
	}
	return 0, true
}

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
	_, ok := fenceGateStateCache()[state]
	return ok
}

// isDoorState 报告方块状态是否为门。
func isDoorState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	_, ok := doorStateCache()[state]
	return ok
}

// isTrapdoorState 报告方块状态是否为活板门。
func isTrapdoorState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	_, ok := trapdoorStateCache()[state]
	return ok
}

// placeFenceGate 放置栅栏门（单格）。
func (s *Server) placeFenceGate(player *session, w *world.World, dim world.Dimension,
	x, y, z int, name string, yaw float32) bool {
	if player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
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
	if !w.SetBlock(x, y, z, state) {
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
	if current == world.AirBlock {
		return false
	}
	entry, ok := fenceGateStateCache()[current]
	if !ok {
		return false
	}
	var next uint16
	var opening bool
	if entry.variant == 0 {
		open, exists := registry.PlacementFenceGatesOpen[entry.name]
		if !exists {
			return false
		}
		next, opening = open[entry.inWall][entry.facing], true
	} else {
		closed, exists := registry.PlacementFenceGates[entry.name]
		if !exists {
			return false
		}
		next, opening = closed[entry.inWall][entry.facing], false
	}
	if !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
	s.playFenceGateSound(player.dimensionID(), [3]int{use.X, use.Y, use.Z}, opening)
	return true
}

// refreshOpenable 按邻居信号更新门/活板门/栅栏门的 open/powered，
// 对应原版 xxxBlock.neighborChanged（powered 变化时同步 open）。
func (s *Server) refreshOpenable(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if state == world.AirBlock {
		return
	}
	if entry, ok := fenceGateStateCache()[state]; ok {
		signal := s.bestNeighborSignal(w, pos) > 0
		s.refreshFenceGateEntry(w, dim, pos, state, signal, entry)
		return
	}
	if entry, ok := trapdoorStateCache()[state]; ok {
		signal := s.bestNeighborSignal(w, pos) > 0
		s.refreshTrapdoorEntry(w, dim, pos, signal, entry)
		return
	}
	if entry, ok := doorStateCache()[state]; ok && entry.variant <= 1 {
		signal := s.bestNeighborSignal(w, pos) > 0
		s.refreshDoorEntry(w, dim, pos, signal, entry)
	}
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
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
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
	if w.SetBlock(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
		s.playTrapdoorSound(dim, pos, entry.name, signal)
	}
}

// refreshDoorEntry 更新门的上下两格。
func (s *Server) refreshDoorEntry(w *world.World, dim world.Dimension, pos [3]int,
	signal bool, entry doorLookupEntry) {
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
	lower, upper := table[0][entry.facing][entry.hinge], table[1][entry.facing][entry.hinge]
	if w.SetBlock(pos[0], baseY, pos[2], lower) {
		s.broadcastBlockUpdate(dim, pos[0], baseY, pos[2], int32(lower))
	}
	if w.SetBlock(pos[0], baseY+1, pos[2], upper) {
		s.broadcastBlockUpdate(dim, pos[0], baseY+1, pos[2], int32(upper))
	}
	s.playDoorSound(dim, [3]int{pos[0], baseY, pos[2]}, entry.name, signal)
}
