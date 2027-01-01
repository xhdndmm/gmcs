//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铜氧化/打蜡方块交互：蜜脾打蜡、斧头除蜡/刮氧化层。
// 随机氧化见 copper_oxidation.go；这里处理玩家可主动控制的转换。

var copperScrapePairs = [3][2]string{
	{"minecraft:oxidized_", "minecraft:weathered_"},
	{"minecraft:weathered_", "minecraft:exposed_"},
	{"minecraft:exposed_", "minecraft:"},
}

var copperSoundIDs = sync.OnceValue(func() struct {
	waxOnID  int32
	waxOnOK  bool
	waxOffID int32
	waxOffOK bool
	scrapeID int32
	scrapeOK bool
} {
	var out struct {
		waxOnID  int32
		waxOnOK  bool
		waxOffID int32
		waxOffOK bool
		scrapeID int32
		scrapeOK bool
	}
	out.waxOnID, out.waxOnOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.honeycomb.wax_on")
	out.waxOffID, out.waxOffOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.axe.wax_off")
	out.scrapeID, out.scrapeOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.axe.scrape")
	return out
})

func copperNameWithoutWax(name string) string {
	if strings.HasPrefix(name, "minecraft:waxed_") {
		return "minecraft:" + strings.TrimPrefix(name, "minecraft:waxed_")
	}
	return name
}

func copperScrapeName(name string) (string, bool) {
	base := copperNameWithoutWax(name)
	for _, pair := range copperScrapePairs {
		if strings.HasPrefix(base, pair[0]) {
			remainder := strings.TrimPrefix(base, pair[0])
			if pair[1] == "minecraft:" && remainder == "copper" {
				remainder = "copper_block"
			}
			return pair[1] + remainder, true
		}
	}
	// 无氧化前缀的 copper_* 方块不可再刮。
	return "", false
}

func (s *Server) setCopperState(w *world.World, dim world.Dimension, x, y, z int, target string, props map[string]string) bool {
	state, ok := registry.BlockStateWithProps(target, props)
	if !ok {
		state, ok = registry.BlockStateIDs[target]
	}
	if !ok {
		return false
	}
	if !w.SetBlock(x, y, z, state) {
		return false
	}
	if isOxidizableCopperState(state) {
		s.registerCopperAt(dim, x, y, z)
	} else {
		s.unregisterCopperAt(dim, x, y, z)
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	return true
}

// tryUseCopper 处理铜方块上的蜜脾/斧头交互。返回 true 表示已消费交互。
func (s *Server) tryUseCopper(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	name, ok := s.blockNameOf(state)
	if !ok || (!strings.Contains(name, "copper") && !strings.Contains(name, "lightning_rod")) {
		return false
	}
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	heldName, _ := registry.ItemName(held.ItemID)

	if heldName == "minecraft:honeycomb" {
		if strings.HasPrefix(name, "minecraft:waxed_") {
			return false
		}
		_, props, _ := registry.StateProps(state)
		target := "minecraft:waxed_" + strings.TrimPrefix(name, "minecraft:")
		if !s.setCopperState(w, dim, use.X, use.Y, use.Z, target, props) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) {
			held.Count--
			if held.Count <= 0 {
				held = item.Empty()
			}
			player.inventory.Set(slot, held)
			player.syncInventorySlot(slot)
		}
		sounds := copperSoundIDs()
		if sounds.waxOnOK {
			s.playSoundAt(dim, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, sounds.waxOnID)
		}
		return true
	}
	if heldName == "minecraft:wooden_axe" || heldName == "minecraft:stone_axe" ||
		heldName == "minecraft:iron_axe" || heldName == "minecraft:golden_axe" ||
		heldName == "minecraft:diamond_axe" || heldName == "minecraft:netherite_axe" ||
		heldName == "minecraft:copper_axe" {
		target := ""
		sounds := copperSoundIDs()
		var soundID int32
		var hasSound bool
		if strings.HasPrefix(name, "minecraft:waxed_") {
			target = copperNameWithoutWax(name)
			soundID, hasSound = sounds.waxOffID, sounds.waxOffOK
		} else if scraped, ok := copperScrapeName(name); ok {
			target = scraped
			soundID, hasSound = sounds.scrapeID, sounds.scrapeOK
		}
		if target == "" {
			return false
		}
		_, props, _ := registry.StateProps(state)
		if !s.setCopperState(w, dim, use.X, use.Y, use.Z, target, props) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) {
			player.damageInventoryItem(slot, 1)
			player.syncInventorySlot(slot)
		}
		if hasSound {
			s.playSoundAt(dim, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, soundID)
		}
		return true
	}
	return false
}

func (s *Server) playCopperSound(dim world.Dimension, use protocol.UseItemOn, name string) {
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", name); ok {
		s.playSoundAt(dim, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, sound)
	}
}
