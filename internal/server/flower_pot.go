//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// tryUseFlowerPot 实现 FlowerPotBlock 的空手取出与植物放入。
// 原版花盆没有方块实体，内容直接编码在 potted_* 方块状态里。
func (s *Server) tryUseFlowerPot(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	if name == "minecraft:flower_pot" {
		if player.sneaking {
			return false
		}
		stack := player.inventory.Get(player.selectedHotbarSlot())
		if stack.IsEmpty() {
			return false
		}
		itemName, ok := registry.ItemName(stack.ItemID)
		if !ok {
			return false
		}
		suffix := strings.TrimPrefix(itemName, "minecraft:")
		pottedName := "minecraft:potted_" + suffix
		state, exists := registry.BlockStateIDs[pottedName]
		if !exists {
			return false
		}
		if !w.SetBlock(use.X, use.Y, use.Z, state) {
			return false
		}
		stack.Count--
		if stack.Count <= 0 {
			player.inventory.Set(player.selectedHotbarSlot(), item.Stack{})
		} else {
			player.inventory.Set(player.selectedHotbarSlot(), stack)
		}
		player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, int16(player.selectedHotbarSlot()), stack.AppendSlot(nil)))
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(state))
		return true
	}
	if strings.HasPrefix(name, "minecraft:potted_") {
		if player.sneaking || !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
			return false
		}
		plant := "minecraft:" + strings.TrimPrefix(name, "minecraft:potted_")
		pot, ok := registry.BlockStateIDs["minecraft:flower_pot"]
		if !ok {
			return false
		}
		if !w.SetBlock(use.X, use.Y, use.Z, pot) {
			return false
		}
		if stack, err := item.FromName(plant, 1); err == nil {
			player.inventory.Add(stack)
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(pot))
		return true
	}
	return false
}
