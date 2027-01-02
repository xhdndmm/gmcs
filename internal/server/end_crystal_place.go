//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	maxEndCrystals         = 256
	maxEndCrystalsPerChunk = 16
)

func isEndCrystalBaseState(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	return ok && (name == "minecraft:obsidian" || name == "minecraft:bedrock")
}

// placeEndCrystal 处理末地水晶物品的 Use Item On：只能放在黑曜石/基岩上，
// 在点击面外侧生成实体并消耗一个物品。水晶同时加入 dragonCrystals，
// 因此原版末影龙会把它当作治疗水晶；在非末地维度只作为实体存在。
func (s *Server) placeEndCrystal(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() {
		return false
	}
	gameMode := player.gameModeID()
	if gameMode == uint8(config.GameModeSpectator) || gameMode == uint8(config.GameModeAdventure) {
		return false
	}
	if player.dimensionID() != dim {
		return false
	}
	if !isEndCrystalBaseState(clicked) {
		return false
	}
	if s.endCrystalTypeID == 0 {
		return false
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	bx, by, bz := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(by); !ok {
		return false
	}
	if s.spawnProtected(player, bx, bz) {
		return false
	}
	x := float64(bx) + 0.5
	y := float64(by)
	z := float64(bz) + 0.5
	if !finitePosition(x, y, z) || !s.insideBorder(x, z) {
		return false
	}
	slot := player.selectedHotbarSlot()
	creative := gameMode == uint8(config.GameModeCreative)
	var crystalItemID int32
	if !creative {
		id, err := registry.ItemID("minecraft:end_crystal")
		if err != nil {
			return false
		}
		crystalItemID = id
		held := player.inventory.Get(slot)
		if held.IsEmpty() || held.ItemID != crystalItemID || held.Count <= 0 {
			return false
		}
	}
	chunkX, chunkZ := bx>>4, bz>>4
	crystal := &endCrystal{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: x, Y: y, Z: z,
	}
	packet := protocol.EncodeAddEntity(crystal.ID, crystal.UUID, s.endCrystalTypeID, x, y, z, 0, 0, 0, 0, 0)
	var consumedSlot []byte
	s.entityMu.Lock()
	if len(s.dragonCrystals) >= maxEndCrystals {
		s.entityMu.Unlock()
		return false
	}
	chunkCount := 0
	for _, existing := range s.dragonCrystals {
		if existing == nil || existing.Dim != dim {
			continue
		}
		ex, ey, ez := int(math.Floor(existing.X)), int(math.Floor(existing.Y)), int(math.Floor(existing.Z))
		if ex == bx && ey == by && ez == bz {
			s.entityMu.Unlock()
			return false
		}
		if ex>>4 == chunkX && ez>>4 == chunkZ {
			chunkCount++
		}
	}
	if chunkCount >= maxEndCrystalsPerChunk {
		s.entityMu.Unlock()
		return false
	}
	if !creative {
		after, ok := player.inventory.ConsumeMatching(slot, crystalItemID, 1)
		if !ok {
			s.entityMu.Unlock()
			return false
		}
		consumedSlot = after.AppendSlot(nil)
	}
	s.dragonCrystals = append(s.dragonCrystals, crystal)
	resetDragon := dim == world.DimensionEnd && s.shouldRespawnDragonFightLocked()
	s.entityMu.Unlock()
	if !creative {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), consumedSlot))
	}
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	if resetDragon {
		s.resetDragonFight()
	}
	return true
}
