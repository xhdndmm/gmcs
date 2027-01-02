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

type r1307CopperStateEntry struct {
	waxTarget    uint16
	unwaxTarget  uint16
	scrapeTarget uint16
	hasWax       bool
	hasUnwax     bool
	hasScrape    bool
	valid        bool
}

type r1307CopperTableData struct {
	minState    uint16
	maxState    uint16
	ok          bool
	entries     []r1307CopperStateEntry
	honeycombID int32
	honeycombOK bool
	axeIDs      [7]int32
	axeCount    int
}

var r1307CopperTable = sync.OnceValue(func() r1307CopperTableData {
	var data r1307CopperTableData
	if id, err := registry.ItemID("minecraft:honeycomb"); err == nil {
		data.honeycombID = id
		data.honeycombOK = true
	}
	axeNames := [7]string{
		"minecraft:wooden_axe",
		"minecraft:stone_axe",
		"minecraft:iron_axe",
		"minecraft:golden_axe",
		"minecraft:diamond_axe",
		"minecraft:netherite_axe",
		"minecraft:copper_axe",
	}
	for _, axeName := range axeNames {
		if id, err := registry.ItemID(axeName); err == nil {
			data.axeIDs[data.axeCount] = id
			data.axeCount++
		}
	}
	tmp := make(map[uint16]r1307CopperStateEntry, 512)
	resolveTarget := func(target string, props map[string]string) (uint16, bool) {
		st, ok := registry.BlockStateWithProps(target, props)
		if !ok {
			st, ok = registry.BlockStateIDs[target]
		}
		return st, ok
	}
	first := true
	for name, base := range registry.BlockStateIDs {
		if !strings.Contains(name, "copper") && !strings.Contains(name, "lightning_rod") {
			continue
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != name {
			continue
		}
		isWaxed := strings.HasPrefix(name, "minecraft:waxed_")
		var waxTargetName, unwaxTargetName, scrapeTargetName string
		if isWaxed {
			unwaxTargetName = copperNameWithoutWax(name)
		} else {
			waxTargetName = "minecraft:waxed_" + strings.TrimPrefix(name, "minecraft:")
			if scraped, ok := copperScrapeName(name); ok {
				scrapeTargetName = scraped
			}
		}
		for st := r.Start; st <= r.End; st++ {
			_, props, _ := registry.StateProps(st)
			entry := r1307CopperStateEntry{valid: true}
			if waxTargetName != "" {
				entry.waxTarget, entry.hasWax = resolveTarget(waxTargetName, props)
			}
			if unwaxTargetName != "" {
				entry.unwaxTarget, entry.hasUnwax = resolveTarget(unwaxTargetName, props)
			}
			if scrapeTargetName != "" {
				entry.scrapeTarget, entry.hasScrape = resolveTarget(scrapeTargetName, props)
			}
			tmp[st] = entry
			if first {
				data.minState, data.maxState = st, st
				first = false
			} else {
				if st < data.minState {
					data.minState = st
				}
				if st > data.maxState {
					data.maxState = st
				}
			}
		}
	}
	if first {
		return data
	}
	data.entries = make([]r1307CopperStateEntry, int(data.maxState-data.minState)+1)
	for st, entry := range tmp {
		data.entries[st-data.minState] = entry
	}
	data.ok = true
	return data
})

func r1307IsAxeItemID(t *r1307CopperTableData, itemID int32) bool {
	for i := 0; i < t.axeCount; i++ {
		if t.axeIDs[i] == itemID {
			return true
		}
	}
	return false
}

var r1807CopperTablePtr = sync.OnceValue(func() *r1307CopperTableData {
	data := r1307CopperTable()
	return &data
})

func (s *Server) r1307SetCopperStateID(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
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

func (s *Server) setCopperState(w *world.World, dim world.Dimension, x, y, z int, target string, props map[string]string) bool {
	state, ok := registry.BlockStateWithProps(target, props)
	if !ok {
		state, ok = registry.BlockStateIDs[target]
	}
	if !ok {
		return false
	}
	return s.r1307SetCopperStateID(w, dim, x, y, z, state)
}

// tryUseCopper 处理铜方块上的蜜脾/斧头交互。返回 true 表示已消费交互。
func (s *Server) tryUseCopper(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1807CopperTablePtr()
	if !t.ok || state < t.minState || state > t.maxState {
		return false
	}
	entry := t.entries[state-t.minState]
	if !entry.valid {
		return false
	}
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	if held.IsEmpty() {
		return false
	}
	if t.honeycombOK && held.ItemID == t.honeycombID {
		if !entry.hasWax {
			return false
		}
		if !s.r1307SetCopperStateID(w, dim, use.X, use.Y, use.Z, entry.waxTarget) {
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
	if r1307IsAxeItemID(t, held.ItemID) {
		var target uint16
		var hasTarget bool
		sounds := copperSoundIDs()
		var soundID int32
		var hasSound bool
		if entry.hasUnwax {
			target, hasTarget = entry.unwaxTarget, true
			soundID, hasSound = sounds.waxOffID, sounds.waxOffOK
		} else if entry.hasScrape {
			target, hasTarget = entry.scrapeTarget, true
			soundID, hasSound = sounds.scrapeID, sounds.scrapeOK
		}
		if !hasTarget {
			return false
		}
		if !s.r1307SetCopperStateID(w, dim, use.X, use.Y, use.Z, target) {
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
