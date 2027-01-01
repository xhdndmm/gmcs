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

const maxItemFramesGlobal = 4096

// tryPlaceItemFrame 处理物品展示框物品右键墙面放置（空展示框）。
func (s *Server) tryPlaceItemFrame(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		s.itemFrameTypeID == 0 || use.Direction < 2 || use.Direction > 5 ||
		!paintingSupportState(clicked) {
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
	if len(s.frames) >= maxItemFramesGlobal {
		s.entityMu.Unlock()
		return false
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
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) || (hand != 0 && hand != 1) {
		return false
	}
	slot := player.selectedHotbarSlot()
	if hand == 1 {
		slot = item.SlotOffhand
	}
	px, py, pz, _, _ := player.playerPosition()
	if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
		return false
	}
	s.entityMu.Lock()
	frame := s.frames[targetID]
	if frame == nil || frame.Dim != player.dimensionID() ||
		math.Hypot(px-frame.X, pz-frame.Z) > 4 || math.Abs(py-frame.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	held := player.inventory.Get(slot)
	var packetBuf [2][]byte
	packets := packetBuf[:0]
	consume := false
	if held.IsEmpty() {
		frame.Rotation = (frame.Rotation + 1) & 7
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(frame.ID,
			protocol.EntityMetadataItemFrameRotationIndex, int32(frame.Rotation)))
	} else if frameItemStack(frame).IsEmpty() {
		setFrameItem(frame, held)
		frame.Rotation = 0
		packets = append(packets,
			protocol.EncodeEntityMetadataItemAt(frame.ID, protocol.EntityMetadataItemFrameItemIndex, frameItemStack(frame).AppendSlot(nil)),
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
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
		return false
	}
	s.entityMu.Lock()
	frame := s.frames[targetID]
	if frame == nil || frame.Dim != player.dimensionID() ||
		!attackInReach(player, px, py, pz, frame.X, frame.Y, frame.Z) {
		s.entityMu.Unlock()
		return false
	}
	delete(s.frames, targetID)
	dim, x, y, z := frame.Dim, frame.X, frame.Y, frame.Z
	content := frameItemStack(frame)
	s.entityMu.Unlock()
	var destroyIDs [1]int32
	destroyIDs[0] = targetID
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy(destroyIDs[:]), x, z, s.playerSnapshot())
	if s.rules.doEntityDrops.Load() {
		if !content.IsEmpty() {
			s.spawnItem(dim, content, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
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

// frameSupportValid 对应 ItemFrame.survives 的支撑与占位判定：后方支撑方块
// 必须是 solid 方块或红石二极管，且框体所在格无碰撞方块。
func frameSupportValid(w *world.World, frame *frameEntity) bool {
	if w == nil || frame == nil || int(frame.Direction) >= len(blockFaceOffsets) ||
		!finitePosition(frame.X, frame.Y, frame.Z) {
		return false
	}
	fx, fy, fz := int(math.Floor(frame.X)), int(math.Floor(frame.Y)), int(math.Floor(frame.Z))
	if !w.ChunkLoaded(fx, fz) {
		return true
	}
	if len(registry.BlockStateShape(w.BlockAtNoLoad(fx, fy, fz))) != 0 {
		return false
	}
	normal := blockFaceOffsets[frame.Direction]
	sx, sy, sz := fx-normal[0], fy-normal[1], fz-normal[2]
	if !w.ChunkLoaded(sx, sz) {
		return true
	}
	return paintingSupportState(w.BlockAtNoLoad(sx, sy, sz))
}

// refreshFramesAt 在方块变化后复核受影响物品展示框：支撑墙被移除/替换为
// 非固体方块，或框体占位被方块侵入时移除展示框并掉落框与内容物。
func (s *Server) refreshFramesAt(dim world.Dimension, x, y, z int) {
	if s == nil {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	var removedBuf [4]*frameEntity
	removed := removedBuf[:0]
	if !s.entityMu.TryLock() {
		return
	}
	for id, f := range s.frames {
		if f == nil || f.Dim != dim {
			continue
		}
		fx, fy, fz := int(math.Floor(f.X)), int(math.Floor(f.Y)), int(math.Floor(f.Z))
		normal := blockFaceOffsets[f.Direction]
		sx, sy, sz := fx-normal[0], fy-normal[1], fz-normal[2]
		if !((x == fx && y == fy && z == fz) || (x == sx && y == sy && z == sz)) {
			continue
		}
		if frameSupportValid(w, f) {
			continue
		}
		delete(s.frames, id)
		removed = append(removed, f)
	}
	s.entityMu.Unlock()
	for _, f := range removed {
		s.finishFrameRemoval(f)
	}
}

// finishFrameRemoval 广播删除并掉落展示框与其内容物（不依赖攻击者）。
func (s *Server) finishFrameRemoval(frame *frameEntity) {
	if s == nil || frame == nil {
		return
	}
	dim, x, y, z := frame.Dim, frame.X, frame.Y, frame.Z
	content := frameItemStack(frame)
	var destroyIDs [1]int32
	destroyIDs[0] = frame.ID
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy(destroyIDs[:]), x, z, s.playerSnapshot())
	if !s.rules.doEntityDrops.Load() {
		return
	}
	if !content.IsEmpty() {
		s.spawnItem(dim, content, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	dropName := "minecraft:item_frame"
	if frame.Glow {
		dropName = "minecraft:glow_item_frame"
	}
	if stack, err := item.FromName(dropName, 1); err == nil {
		s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
}
