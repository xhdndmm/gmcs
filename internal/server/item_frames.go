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

// tryPlaceItemFrame 处理物品展示框物品右键墙面放置（空展示框）。
func (s *Server) tryPlaceItemFrame(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s.itemFrameTypeID == 0 || use.Direction < 2 || use.Direction > 5 ||
		len(registry.BlockStateShape(clicked)) == 0 {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok || w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName, _ := registry.ItemName(held.ItemID)
	frame := &frameEntity{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		Direction: byte(use.Direction),
		Glow:      heldName == "minecraft:glow_item_frame",
	}
	// 入表前生成包；展示框随后可能被其他玩家旋转或放入物品。
	packets := s.framePackets(frame)
	s.entityMu.Lock()
	if s.frames == nil {
		s.frames = make(map[int32]*frameEntity)
	}
	s.frames[frame.ID] = frame
	targets := s.markTrackedNearbyLocked(dim, frame.X, frame.Z, player, frame.ID)
	s.entityMu.Unlock()
	for _, packet := range packets {
		player.tryWrite(packet)
		for _, target := range targets {
			target.tryWrite(packet)
		}
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeItemAt(player, player.selectedHotbarSlot())
	}
	return true
}

// tryUseItemFrame 处理空手旋转或放入物品。
func (s *Server) tryUseItemFrame(player *session, targetID int32, hand int32) bool {
	if player == nil || player.isDead() {
		return false
	}
	slot := player.selectedHotbarSlot()
	if hand == 1 {
		slot = item.SlotOffhand
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	frame := s.frames[targetID]
	if frame == nil || frame.Dim != player.dimensionID() ||
		math.Hypot(px-frame.X, pz-frame.Z) > 4 || math.Abs(py-frame.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	held := player.inventory.Get(slot)
	var packets [][]byte
	consume := false
	if held.IsEmpty() {
		frame.Rotation = (frame.Rotation + 1) & 7
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(frame.ID,
			protocol.EntityMetadataItemFrameRotationIndex, int32(frame.Rotation)))
	} else if frame.ItemID == 0 {
		frame.ItemID = held.ItemID
		frame.Rotation = 0
		packets = append(packets,
			protocol.EncodeEntityMetadataItemAt(frame.ID, protocol.EntityMetadataItemFrameItemIndex, held.AppendSlot(nil)),
			protocol.EncodeEntityMetadataVarInt(frame.ID, protocol.EntityMetadataItemFrameRotationIndex, 0))
		consume = true
	}
	dim, x, z := frame.Dim, frame.X, frame.Z
	s.entityMu.Unlock()
	if len(packets) == 0 {
		return true
	}
	for _, packet := range packets {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		player.tryWrite(packet)
	}
	if consume {
		s.consumeItemAt(player, slot)
	}
	return true
}

// tryAttackItemFrame 处理攻击展示框：掉落框和内容物并移除实体。
func (s *Server) tryAttackItemFrame(player *session, targetID int32) bool {
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	frame := s.frames[targetID]
	if frame == nil || frame.Dim != player.dimensionID() ||
		!attackInReach(player, px, py, pz, frame.X, frame.Y, frame.Z) {
		s.entityMu.Unlock()
		return false
	}
	delete(s.frames, targetID)
	dim, x, y, z, itemID := frame.Dim, frame.X, frame.Y, frame.Z, frame.ItemID
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy([]int32{targetID}), x, z, s.playerSnapshot())
	if s.rules.doEntityDrops.Load() {
		if itemID != 0 {
			s.spawnItem(dim, item.Stack{ItemID: itemID, Count: 1}, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
		dropName := "minecraft:item_frame"
		if frame.Glow {
			dropName = "minecraft:glow_item_frame"
		}
		if stack, err := item.FromName(dropName, 1); err == nil {
			s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
	}
	return true
}
