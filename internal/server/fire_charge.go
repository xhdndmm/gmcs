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

var (
	r1906FireChargeItemID = sync.OnceValues(func() (int32, error) {
		return registry.ItemID("minecraft:fire_charge")
	})
	r1906FireChargeSoundID = sync.OnceValues(func() (int32, bool) {
		return registry.StaticEntryID("minecraft:sound_event", "minecraft:item.firecharge.use")
	})
)

// 火焰弹（minecraft:fire_charge）的方块交互：点燃 TNT、未点燃的营火/灵魂营火、
// 蜡烛与蜡烛蛋糕。原版火焰弹是消耗品；创造模式由 consumeItemMatching 处理。
// 火焰弹也可作为发射器弹药，发射器路径独立实现。
func (s *Server) tryUseFireCharge(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok {
		return false
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	if !finitePosition(float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5) {
		return false
	}
	slot := player.selectedHotbarSlot()
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	var fireChargeID int32
	if !creative {
		id, err := r1906FireChargeItemID()
		if err != nil {
			return false
		}
		fireChargeID = id
		held := player.inventory.Get(slot)
		if held.IsEmpty() || held.ItemID != fireChargeID || held.Count <= 0 {
			return false
		}
	}
	name, ok := registry.BlockNameByState(current)
	if !ok {
		return false
	}
	pos := [3]int{use.X, use.Y, use.Z}
	switch {
	case name == "minecraft:tnt":
		if !s.primeTntBlock(dim, w, use.X, use.Y, use.Z) {
			return false
		}
	case isCampfireBlockName(name):
		if campfireLitOf(current) {
			return false
		}
		if !s.setCampfireLit(dim, pos, true) {
			return false
		}
	case isCandleCakeBlockName(name):
		if lit, ok := candleCakeLitOf(current); !ok || lit {
			return false
		}
		next, ok := candleCakeStateWithLit(name, true)
		if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	default:
		if _, isCandle := candleBlockNames[name]; !isCandle {
			return false
		}
		blockName, props, ok := registry.StateProps(current)
		if !ok || props["lit"] == "true" {
			return false
		}
		nextProps := make(map[string]string, len(props))
		for key, value := range props {
			nextProps[key] = value
		}
		nextProps["lit"] = "true"
		next, ok := registry.BlockStateWithProps(blockName, nextProps)
		if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	}
	if !creative {
		if after, ok := player.inventory.ConsumeMatching(slot, fireChargeID, 1); ok {
			var slotBuf [64]byte
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), after.AppendSlot(slotBuf[:0])))
		}
	}
	if soundID, ok := r1906FireChargeSoundID(); ok {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
			float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
			dim, float64(use.X)+0.5, float64(use.Z)+0.5, nil)
	}
	return true
}

// candleBlockNameOf 返回蜡烛方块名；非蜡烛返回空串。
func candleBlockNameOf(state uint16) string {
	name, _, ok := registry.StateProps(state)
	if !ok {
		return ""
	}
	if _, isCandle := candleBlockNames[name]; isCandle {
		return name
	}
	return ""
}
