//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// bedSpawnPoint 是玩家通过床设置的重生点（脚格坐标 + 站立高度）。
// 由 stateMu 保护；只允许主世界。
type bedSpawnPoint struct {
	Dim     world.Dimension
	X, Y, Z float64
}

// setBedSpawn 记录玩家的床重生点。
func (s *session) setBedSpawn(point bedSpawnPoint) {
	if point.Dim != world.DimensionOverworld || !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return
	}
	s.stateMu.Lock()
	s.bedSpawn = &point
	s.stateMu.Unlock()
}

// bedSpawnSnapshot 返回床重生点副本；未设置时 ok=false。
func (s *session) bedSpawnSnapshot() (bedSpawnPoint, bool) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.bedSpawn == nil {
		return bedSpawnPoint{}, false
	}
	return *s.bedSpawn, true
}

// clearBedSpawn 清除床重生点。
func (s *session) clearBedSpawn() {
	s.stateMu.Lock()
	s.bedSpawn = nil
	s.stateMu.Unlock()
}

// tryUseBed 处理右键床：主世界设置重生点。睡觉/跳过夜晚与 occupied
// 状态尚未实现，这里只实现原版“设置重生点”的交互结果。
func (s *Server) tryUseBed(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	table, ok := registry.PlacementBeds[name]
	if !ok {
		return false
	}
	facing, part, ok := bedPartsOf(table, state)
	if !ok {
		return false
	}
	if dim != world.DimensionOverworld {
		player.tryWrite(protocol.EncodeSystemChat("床只能在主世界设置重生点。"))
		return true
	}
	offset := stairsFacingOffsets[facing]
	footX, footZ := use.X, use.Z
	if part == bedPartHead {
		footX -= offset[0]
		footZ -= offset[2]
	}
	// 头格必须仍是同一张床，避免只破坏一半时留下失效重生点。
	headX, headZ := footX+offset[0], footZ+offset[2]
	head := w.BlockAt(headX, use.Y, headZ)
	headName, headOK := s.blockNameOf(head)
	if !headOK || headName != name {
		return false
	}
	player.setBedSpawn(bedSpawnPoint{
		Dim: dim,
		X:   float64(footX) + 0.5,
		Y:   float64(use.Y) + 1,
		Z:   float64(footZ) + 0.5,
	})
	player.tryWrite(protocol.EncodeSystemChat("已设置重生点。"))
	if s.isNight() {
		player.setSleeping(true)
		player.tryWrite(protocol.EncodeSystemChat("你已入睡。"))
	} else {
		player.tryWrite(protocol.EncodeSystemChat("只能在夜晚睡觉。"))
	}
	return true
}

// validBedSpawn 报告记录的重生点是否仍对应一张完整的床。
func (s *Server) validBedSpawn(point bedSpawnPoint) bool {
	if point.Dim != world.DimensionOverworld {
		return false
	}
	w := s.worldFor(point.Dim)
	if w == nil {
		return false
	}
	x, z := int(math.Floor(point.X)), int(math.Floor(point.Z))
	y := int(math.Floor(point.Y)) - 1
	state := w.BlockAt(x, y, z)
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	table, ok := registry.PlacementBeds[name]
	if !ok {
		return false
	}
	facing, part, ok := bedPartsOf(table, state)
	if !ok || part != bedPartFoot {
		return false
	}
	offset := stairsFacingOffsets[facing]
	head := w.BlockAt(x+offset[0], y, z+offset[2])
	headName, headOK := s.blockNameOf(head)
	return headOK && headName == name
}
