//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// paintingEntity 是服务器端的画实体。画是固定装饰实体，不参与 AI。
type paintingEntity struct {
	ID        int32
	UUID      [16]byte
	Dim       world.Dimension
	X, Y, Z   float64
	Direction byte
	Variant   int32
}

func (s *Server) paintingPackets(p *paintingEntity) [][]byte {
	if p == nil || s.paintingTypeID == 0 {
		return nil
	}
	return [][]byte{
		protocol.EncodeAddEntity(p.ID, p.UUID, s.paintingTypeID, p.X, p.Y, p.Z, 0, 0, 0, 0, 0),
		protocol.EncodeEntityMetadataByte(p.ID, protocol.EntityMetadataHangingDirectionIndex, p.Direction),
		protocol.EncodeEntityMetadataVarInt(p.ID, protocol.EntityMetadataPaintingVariantIndex, p.Variant),
	}
}

// tryPlacePainting 处理画物品右键：在点击面的相邻空气方块放置 1×1 画。
func (s *Server) tryPlacePainting(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s.paintingTypeID == 0 || player == nil || player.isDead() || use.Direction < 0 {
		return false
	}
	if len(registry.BlockStateShape(clicked)) == 0 {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok || !s.isAirState(w.BlockAt(x, y, z)) {
		return false
	}
	variant, ok := registry.SyncEntryID("minecraft:painting_variant", "minecraft:kebab")
	if !ok {
		return false
	}
	p := &paintingEntity{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		Direction: byte(use.Direction), Variant: variant,
	}
	s.entityMu.Lock()
	if s.paintings == nil {
		s.paintings = make(map[int32]*paintingEntity)
	}
	s.paintings[p.ID] = p
	targets := s.markTrackedNearbyLocked(dim, p.X, p.Z, player, p.ID)
	s.entityMu.Unlock()
	for _, packet := range s.paintingPackets(p) {
		player.tryWrite(packet)
		for _, target := range targets {
			target.tryWrite(packet)
		}
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeItemAt(player, player.selectedHotbarSlot())
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.place"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			p.X, p.Y, p.Z, 1, 1, 0), p.X, p.Z, s.playerSnapshot())
	}
	return true
}

// tryAttackPainting 处理攻击画：掉落画物品并删除实体。
func (s *Server) tryAttackPainting(player *session, targetID int32) bool {
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	p := s.paintings[targetID]
	if p == nil || p.Dim != player.dimensionID() ||
		math.Hypot(px-p.X, pz-p.Z) > playerAttackRange || math.Abs(py-p.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	delete(s.paintings, targetID)
	dim, x, y, z := p.Dim, p.X, p.Y, p.Z
	s.entityMu.Unlock()
	destroy := protocol.EncodeEntityDestroy([]int32{targetID})
	s.broadcastToNearby(dim, destroy, x, z, s.playerSnapshot())
	if stack, err := item.FromName("minecraft:painting", 1); err == nil {
		s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.break"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			x, y, z, 1, 1, 0), x, z, s.playerSnapshot())
	}
	return true
}
