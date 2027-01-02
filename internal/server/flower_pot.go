//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type flowerPotTable struct {
	potState           uint16
	hasPot             bool
	pottedByItemName   map[string]uint16
	plantByPottedState map[uint16]string
}

var cachedFlowerPotTable = sync.OnceValue(func() flowerPotTable {
	potState, hasPot := registry.BlockStateIDs["minecraft:flower_pot"]
	pottedByItemName := make(map[string]uint16, 32)
	plantByPottedState := make(map[uint16]string, 32)
	const pottedPrefix = "minecraft:potted_"
	for name, state := range registry.BlockStateIDs {
		if !strings.HasPrefix(name, pottedPrefix) {
			continue
		}
		plant := "minecraft:" + name[len(pottedPrefix):]
		pottedByItemName[plant] = state
		plantByPottedState[state] = plant
	}
	return flowerPotTable{
		potState:           potState,
		hasPot:             hasPot,
		pottedByItemName:   pottedByItemName,
		plantByPottedState: plantByPottedState,
	}
})

type r1908FlowerPotTable struct {
	potState           uint16
	hasPot             bool
	pottedByItemID     map[int32]uint16
	plantByPottedState map[uint16]item.Stack
}

var r1908CachedFlowerPotTable = sync.OnceValue(func() r1908FlowerPotTable {
	base := cachedFlowerPotTable()
	pottedByItemID := make(map[int32]uint16, len(base.pottedByItemName))
	plantByPottedState := make(map[uint16]item.Stack, len(base.plantByPottedState))
	for plantName, state := range base.pottedByItemName {
		if id, err := registry.ItemID(plantName); err == nil {
			pottedByItemID[id] = state
		}
	}
	for state, plantName := range base.plantByPottedState {
		if stack, err := item.FromName(plantName, 1); err == nil {
			plantByPottedState[state] = stack
		}
	}
	return r1908FlowerPotTable{
		potState:           base.potState,
		hasPot:             base.hasPot,
		pottedByItemID:     pottedByItemID,
		plantByPottedState: plantByPottedState,
	}
})

// tryUseFlowerPot 实现 FlowerPotBlock 的空手取出与植物放入。
// 原版花盆没有方块实体，内容直接编码在 potted_* 方块状态里。
func (s *Server) tryUseFlowerPot(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	table := r1908CachedFlowerPotTable()
	if !table.hasPot {
		return false
	}
	if current == table.potState {
		if player.sneaking {
			return false
		}
		slot := player.selectedHotbarSlot()
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			return false
		}
		state, exists := table.pottedByItemID[stack.ItemID]
		if !exists {
			return false
		}
		if !w.SetBlock(use.X, use.Y, use.Z, state) {
			return false
		}
		stack.Count--
		if stack.Count <= 0 {
			player.inventory.Set(slot, item.Stack{})
		} else {
			player.inventory.Set(slot, stack)
		}
		var slotBuf [64]byte
		player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, int16(slot), stack.AppendSlot(slotBuf[:0])))
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(state))
		return true
	}
	if plantStack, ok := table.plantByPottedState[current]; ok {
		if player.sneaking || !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
			return false
		}
		if !w.SetBlock(use.X, use.Y, use.Z, table.potState) {
			return false
		}
		player.inventory.Add(plantStack)
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(table.potState))
		return true
	}
	return false
}
