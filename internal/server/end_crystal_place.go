//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// placeEndCrystal 处理末地水晶物品的 Use Item On：只能放在黑曜石/基岩上，
// 在点击面外侧生成实体并消耗一个物品。水晶同时加入 dragonCrystals，
// 因此原版末影龙会把它当作治疗水晶；在非末地维度只作为实体存在。
func (s *Server) placeEndCrystal(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	name, ok := s.blockNameOf(clicked)
	if !ok || (name != "minecraft:obsidian" && name != "minecraft:bedrock") {
		return false
	}
	if s.endCrystalTypeID == 0 {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x := float64(use.X+offset[0]) + 0.5
	y := float64(use.Y + offset[1])
	z := float64(use.Z+offset[2]) + 0.5
	if !s.insideBorder(x, z) {
		return false
	}
	crystal := &endCrystal{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: x, Y: y, Z: z,
	}
	packet := protocol.EncodeAddEntity(crystal.ID, crystal.UUID, s.endCrystalTypeID, x, y, z, 0, 0, 0, 0, 0)
	s.entityMu.Lock()
	s.dragonCrystals = append(s.dragonCrystals, crystal)
	resetDragon := dim == world.DimensionEnd && s.shouldRespawnDragonFightLocked()
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	if resetDragon {
		s.resetDragonFight()
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeSelectedItem(player, "minecraft:end_crystal")
	}
	return true
}
