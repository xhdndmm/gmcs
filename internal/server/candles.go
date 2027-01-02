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

var candleBlockNames = map[string]struct{}{
	"minecraft:candle": {}, "minecraft:white_candle": {}, "minecraft:orange_candle": {},
	"minecraft:magenta_candle": {}, "minecraft:light_blue_candle": {}, "minecraft:yellow_candle": {},
	"minecraft:lime_candle": {}, "minecraft:pink_candle": {}, "minecraft:gray_candle": {},
	"minecraft:light_gray_candle": {}, "minecraft:cyan_candle": {}, "minecraft:purple_candle": {},
	"minecraft:blue_candle": {}, "minecraft:brown_candle": {}, "minecraft:green_candle": {},
	"minecraft:red_candle": {}, "minecraft:black_candle": {},
}

const (
	r1807CandleKindNone uint8 = iota
	r1807CandleKindCandle
	r1807CandleKindCake
)

type r1807CandleStateEntry struct {
	candleName      string
	candleItemID    int32
	lightState      uint16
	extinguishState uint16
	nextCountState  uint16
	kind            uint8
	count           uint8
	lit             bool
	hasCandleItem   bool
	hasLight        bool
	hasExtinguish   bool
	hasNextCount    bool
}

type r1807CandleTableData struct {
	minState          uint16
	maxState          uint16
	entries           []r1807CandleStateEntry
	ok                bool
	byCakeName        map[string]registry.BlockStateRange
	itemToCakeState   map[int32]uint16
	cakeBites0State   uint16
	hasCakeBites0     bool
	flintAndSteelID   int32
	hasFlintAndSteel  bool
	fireChargeID      int32
	hasFireCharge     bool
	addCandleSoundID  int32
	hasAddCandleSound bool
	flintUseSoundID   int32
	hasFlintUseSound  bool
	extinguishSoundID int32
	hasExtinguishSnd  bool
}

var r1807CandleTable = sync.OnceValue(func() *r1807CandleTableData {
	data := &r1807CandleTableData{
		byCakeName:      make(map[string]registry.BlockStateRange, len(candleBlockNames)),
		itemToCakeState: make(map[int32]uint16, len(candleBlockNames)),
	}
	if id, err := registry.ItemID(flintAndSteelName); err == nil {
		data.flintAndSteelID = id
		data.hasFlintAndSteel = true
	}
	if id, err := registry.ItemID("minecraft:fire_charge"); err == nil {
		data.fireChargeID = id
		data.hasFireCharge = true
	}
	if st, ok := cakeStateWithBites(0); ok {
		data.cakeBites0State = st
		data.hasCakeBites0 = true
	}
	data.addCandleSoundID, data.hasAddCandleSound = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.cake.add_candle")
	data.flintUseSoundID, data.hasFlintUseSound = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.flintandsteel.use")
	data.extinguishSoundID, data.hasExtinguishSnd = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.candle.extinguish")

	tmp := make(map[uint16]r1807CandleStateEntry, len(candleBlockNames)*18)
	first := true
	recordBounds := func(st uint16) {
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

	for candleName := range candleBlockNames {
		candleItemID, hasItem := registry.ItemID(candleName)
		if base, ok := registry.BlockStateIDs[candleName]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok && r.Name == candleName {
				for st := r.Start; st <= r.End; st++ {
					_, cachedProps, okProps := registry.StateProps(st)
					if !okProps {
						continue
					}
					entry := r1807CandleStateEntry{
						candleName:    candleName,
						candleItemID:  candleItemID,
						hasCandleItem: hasItem == nil,
						kind:          r1807CandleKindCandle,
						lit:           cachedProps["lit"] == "true",
					}
					cnt := 1
					switch cachedProps["candles"] {
					case "2":
						cnt = 2
					case "3":
						cnt = 3
					case "4":
						cnt = 4
					}
					entry.count = uint8(cnt)
					if !entry.lit {
						props := make(map[string]string, len(cachedProps)+1)
						for k, v := range cachedProps {
							props[k] = v
						}
						props["lit"] = "true"
						if next, ok := registry.BlockStateWithProps(candleName, props); ok {
							entry.lightState = next
							entry.hasLight = true
						}
					}
					if cnt < 4 {
						props := make(map[string]string, len(cachedProps)+1)
						for k, v := range cachedProps {
							props[k] = v
						}
						props["candles"] = string(rune('0' + cnt + 1))
						if next, ok := registry.BlockStateWithProps(candleName, props); ok {
							entry.nextCountState = next
							entry.hasNextCount = true
						}
					}
					tmp[st] = entry
					recordBounds(st)
				}
			}
		}

		cakeName := candleName + "_cake"
		base, ok := registry.BlockStateIDs[cakeName]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != cakeName || r.End-r.Start != 1 || base != r.End {
			continue
		}
		data.byCakeName[cakeName] = r
		if hasItem == nil {
			data.itemToCakeState[candleItemID] = r.End
		}
		tmp[r.Start] = r1807CandleStateEntry{
			candleName:      candleName,
			candleItemID:    candleItemID,
			hasCandleItem:   hasItem == nil,
			kind:            r1807CandleKindCake,
			lit:             true,
			extinguishState: r.End,
			hasExtinguish:   true,
		}
		tmp[r.End] = r1807CandleStateEntry{
			candleName:    candleName,
			candleItemID:  candleItemID,
			hasCandleItem: hasItem == nil,
			kind:          r1807CandleKindCake,
			lit:           false,
			lightState:    r.Start,
			hasLight:      true,
		}
		recordBounds(r.Start)
		recordBounds(r.End)
	}
	if first {
		return data
	}
	data.entries = make([]r1807CandleStateEntry, int(data.maxState-data.minState)+1)
	for st, entry := range tmp {
		data.entries[st-data.minState] = entry
	}
	data.ok = true
	return data
})

func r1807LookupCandle(t *r1807CandleTableData, state uint16) (r1807CandleStateEntry, bool) {
	if !t.ok || state < t.minState || state > t.maxState {
		return r1807CandleStateEntry{}, false
	}
	entry := t.entries[state-t.minState]
	return entry, entry.kind != r1807CandleKindNone
}

// tryUseCandle 实现 CandleBlock 的叠加与点燃。蜡烛的 candles/lit/
// waterlogged 都在方块状态里；这里保留现有 waterlogged，只修改前两者。
func (s *Server) tryUseCandle(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	t := r1807CandleTable()
	if t.hasCakeBites0 && current == t.cakeBites0State {
		return s.tryPlaceCandleOnCake(player, w, use, current)
	}
	entry, ok := r1807LookupCandle(t, current)
	if !ok {
		return false
	}
	if entry.kind == r1807CandleKindCake {
		return s.tryUseCandleCake(player, w, use, current)
	}
	stack := player.inventory.Get(player.selectedHotbarSlot())
	if stack.IsEmpty() {
		return false
	}
	if t.hasFlintAndSteel && stack.ItemID == t.flintAndSteelID {
		if entry.lit || !entry.hasLight {
			return false
		}
		if !w.SetBlock(use.X, use.Y, use.Z, entry.lightState) {
			return false
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(entry.lightState))
		return true
	}
	if !entry.hasCandleItem || stack.ItemID != entry.candleItemID || player.sneaking {
		return false
	}
	if entry.count >= 4 || !entry.hasNextCount {
		return false
	}
	if !w.SetBlock(use.X, use.Y, use.Z, entry.nextCountState) {
		return false
	}
	s.consumeItemAt(player, player.selectedHotbarSlot())
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(entry.nextCountState))
	return true
}

// isCandleCakeBlockName 报告方块名是否为蛋糕插蜡烛（含 16 种颜色）。
func isCandleCakeBlockName(name string) bool {
	return name == "minecraft:candle_cake" ||
		(strings.HasSuffix(name, "_candle_cake") && strings.HasPrefix(name, "minecraft:"))
}

// candleCakeCandleName 返回蜡烛蛋糕对应的蜡烛物品名：
// minecraft:red_candle_cake → minecraft:red_candle。
func candleCakeCandleName(blockName string) (string, bool) {
	if !isCandleCakeBlockName(blockName) {
		return "", false
	}
	return strings.TrimSuffix(blockName, "_cake"), true
}

// candleCakeStateWithLit 返回蜡烛蛋糕的 lit 状态。蜡烛蛋糕没有属性匹配表，
// 无法用 BlockStateWithProps；其 2 个状态在 reports/blocks.json 中按
// lit=true、lit=false（默认）连续排列，因此用区间起点/默认状态派生。
func candleCakeStateWithLit(name string, lit bool) (uint16, bool) {
	r, ok := r1807CandleTable().byCakeName[name]
	if !ok {
		return 0, false
	}
	if lit {
		return r.Start, true
	}
	return r.End, true
}

// tryPlaceCandleOnCake 把蜡烛放到完整蛋糕上，生成未点燃的蜡烛蛋糕并消耗蜡烛
// （原版 CandleBlock/CakeBlock 交互；蛋糕有 bites=0 时才允许）。
func (s *Server) tryPlaceCandleOnCake(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	t := r1807CandleTable()
	if !t.hasCakeBites0 || current != t.cakeBites0State {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	next, ok := t.itemToCakeState[held.ItemID]
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	s.consumeItemAt(player, player.selectedHotbarSlot())
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
	if t.hasAddCandleSound {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(t.addCandleSoundID, protocol.SoundCategoryBlock,
			float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
			player.dimensionID(), float64(use.X)+0.5, float64(use.Z)+0.5, nil)
	}
	return true
}

// candleCakeLitOf 返回蜡烛蛋糕状态是否点燃；无法确认布局时返回 false,false。
func candleCakeLitOf(state uint16) (bool, bool) {
	if state == world.AirBlock {
		return false, false
	}
	entry, ok := r1807LookupCandle(r1807CandleTable(), state)
	if !ok || entry.kind != r1807CandleKindCake {
		return false, false
	}
	return entry.lit, true
}

func r1308LookupCandleLit(state uint16) (bool, bool) {
	if state == world.AirBlock {
		return false, false
	}
	entry, ok := r1807LookupCandle(r1807CandleTable(), state)
	if !ok {
		return false, false
	}
	return entry.lit, true
}

// tryUseCandleCake 处理蜡烛蛋糕：打火石/火焰弹点燃；空手吃一片时蜡烛掉落，
// 方块变回 bites=1 的普通蛋糕（原版 CandleCakeBlock.useWithoutItem）。
func (s *Server) tryUseCandleCake(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	t := r1807CandleTable()
	entry, ok := r1807LookupCandle(t, current)
	if !ok || entry.kind != r1807CandleKindCake {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if (t.hasFlintAndSteel && held.ItemID == t.flintAndSteelID) || (t.hasFireCharge && held.ItemID == t.fireChargeID) {
		if entry.lit {
			return true
		}
		if !entry.hasLight || !w.SetBlock(use.X, use.Y, use.Z, entry.lightState) {
			return false
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(entry.lightState))
		if t.hasFlintUseSound {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(t.flintUseSoundID, protocol.SoundCategoryBlock,
				float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
				player.dimensionID(), float64(use.X)+0.5, float64(use.Z)+0.5, nil)
		}
		return true
	}
	if !held.IsEmpty() {
		return false
	}
	// 原版 CandleCakeBlock.useWithoutItem：空手点击点燃蜡烛的上半区（CursorY > 0.5）
	// 时只熄灭蜡烛，不吃蛋糕也不掉落蜡烛。
	if entry.lit && use.CursorY > 0.5 {
		if !entry.hasExtinguish || !w.SetBlock(use.X, use.Y, use.Z, entry.extinguishState) {
			return false
		}
		dim := player.dimensionID()
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(entry.extinguishState))
		if t.hasExtinguishSnd {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(t.extinguishSoundID, protocol.SoundCategoryBlock,
				float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
				dim, float64(use.X)+0.5, float64(use.Z)+0.5, nil)
		}
		return true
	}
	if !player.eatCakeSlice() {
		return true
	}
	next, ok := cakeStateWithBites(1)
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
		return true
	}
	if entry.candleName != "" {
		if candle, err := item.FromName(entry.candleName, 1); err == nil {
			s.spawnItem(player.dimensionID(), candle, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5,
				0, 0.2, 0, itemPickupDelayPlayer)
		}
	}
	dim := player.dimensionID()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.updateRedstoneAround(dim, use.X, use.Y, use.Z)
	health, food, saturation := player.healthStatus()
	player.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	return true
}

// dropCandleCakeCandle 在蜡烛蛋糕被破坏时只掉出对应的蜡烛（蛋糕本体不返还）。
func (s *Server) dropCandleCakeCandle(dim world.Dimension, w *world.World, x, y, z int, state uint16) {
	entry, ok := r1807LookupCandle(r1807CandleTable(), state)
	if !ok || entry.kind != r1807CandleKindCake || entry.candleName == "" {
		return
	}
	if candle, err := item.FromName(entry.candleName, 1); err == nil {
		s.spawnItem(dim, candle, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
			0, 0.2, 0, itemPickupDelayPlayer)
	}
}
