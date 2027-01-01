//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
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

type candleCakeStateMeta struct {
	name string
	lit  bool
}

var candleCakeTables = sync.OnceValue(func() struct {
	byName  map[string]registry.BlockStateRange
	byState map[uint16]candleCakeStateMeta
} {
	byName := make(map[string]registry.BlockStateRange, len(candleBlockNames))
	byState := make(map[uint16]candleCakeStateMeta, len(candleBlockNames)*2)
	for candleName := range candleBlockNames {
		cakeName := candleName + "_cake"
		base, ok := registry.BlockStateIDs[cakeName]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != cakeName || r.End-r.Start != 1 || base != r.End {
			continue
		}
		byName[cakeName] = r
		byState[r.Start] = candleCakeStateMeta{name: cakeName, lit: true}
		byState[r.End] = candleCakeStateMeta{name: cakeName, lit: false}
	}
	return struct {
		byName  map[string]registry.BlockStateRange
		byState map[uint16]candleCakeStateMeta
	}{byName: byName, byState: byState}
})

// tryUseCandle 实现 CandleBlock 的叠加与点燃。蜡烛的 candles/lit/
// waterlogged 都在方块状态里；这里保留现有 waterlogged，只修改前两者。
func (s *Server) tryUseCandle(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	if s.tryPlaceCandleOnCake(player, w, use, current) {
		return true
	}
	if s.tryUseCandleCake(player, w, use, current) {
		return true
	}
	name, cachedProps, ok := registry.StateProps(current)
	if !ok {
		return false
	}
	if _, isCandle := candleBlockNames[name]; !isCandle {
		return false
	}
	stack := player.inventory.Get(player.selectedHotbarSlot())
	if stack.IsEmpty() {
		return false
	}
	heldName, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return false
	}
	if heldName == "minecraft:flint_and_steel" {
		if cachedProps["lit"] == "true" {
			return false
		}
		// StateProps 返回注册表缓存 map；仅在写回前克隆副本。
		props := make(map[string]string, len(cachedProps)+1)
		for key, value := range cachedProps {
			props[key] = value
		}
		props["lit"] = "true"
		next, ok := registry.BlockStateWithProps(name, props)
		if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
		return true
	}
	if heldName != name || player.sneaking {
		return false
	}
	count, _ := strconv.Atoi(cachedProps["candles"])
	if count <= 0 {
		count = 1
	}
	if count >= 4 {
		return false
	}
	props := make(map[string]string, len(cachedProps)+1)
	for key, value := range cachedProps {
		props[key] = value
	}
	props["candles"] = strconv.Itoa(count + 1)
	next, ok := registry.BlockStateWithProps(name, props)
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	s.consumeItemAt(player, player.selectedHotbarSlot())
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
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
	r, ok := candleCakeTables().byName[name]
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
	name, ok := s.blockNameOf(current)
	if !ok || name != cakeBlockName {
		return false
	}
	bites, ok := cakeBitesOf(current)
	if !ok || bites != 0 {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName, ok := registry.ItemName(held.ItemID)
	if !ok || !(heldName == "minecraft:candle" || strings.HasSuffix(heldName, "_candle")) ||
		strings.HasSuffix(heldName, "_candle_cake") {
		return false
	}
	cakeName := heldName + "_cake"
	next, ok := candleCakeStateWithLit(cakeName, false)
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	s.consumeItemAt(player, player.selectedHotbarSlot())
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
	if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.cake.add_candle"); ok {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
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
	meta, ok := candleCakeTables().byState[state]
	if !ok {
		return false, false
	}
	return meta.lit, true
}

func r1308LookupCandleLit(state uint16) (bool, bool) {
	if state == world.AirBlock {
		return false, false
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		return false, false
	}
	if _, isCandle := candleBlockNames[name]; isCandle {
		lit, hasLit := props["lit"]
		if !hasLit {
			return false, false
		}
		return lit == "true", true
	}
	if isCandleCakeBlockName(name) {
		return candleCakeLitOf(state)
	}
	return false, false
}

// tryUseCandleCake 处理蜡烛蛋糕：打火石/火焰弹点燃；空手吃一片时蜡烛掉落，
// 方块变回 bites=1 的普通蛋糕（原版 CandleCakeBlock.useWithoutItem）。
func (s *Server) tryUseCandleCake(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if current == world.AirBlock {
		return false
	}
	meta, ok := candleCakeTables().byState[current]
	if !ok {
		return false
	}
	name, lit := meta.name, meta.lit
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName, _ := registry.ItemName(held.ItemID)
	if heldName == flintAndSteelName || heldName == "minecraft:fire_charge" {
		if lit {
			return true
		}
		state, ok := candleCakeStateWithLit(name, true)
		if !ok || !w.SetBlock(use.X, use.Y, use.Z, state) {
			return false
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(state))
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.flintandsteel.use"); ok {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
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
	if lit && use.CursorY > 0.5 {
		state, ok := candleCakeStateWithLit(name, false)
		if !ok || !w.SetBlock(use.X, use.Y, use.Z, state) {
			return false
		}
		dim := player.dimensionID()
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(state))
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.candle.extinguish"); ok {
			s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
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
	if candleName, ok := candleCakeCandleName(name); ok {
		if candle, err := item.FromName(candleName, 1); err == nil {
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
	name, ok := s.blockNameOf(state)
	if !ok || !isCandleCakeBlockName(name) {
		return
	}
	candleName, ok := candleCakeCandleName(name)
	if !ok {
		return
	}
	if candle, err := item.FromName(candleName, 1); err == nil {
		s.spawnItem(dim, candle, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
			0, 0.2, 0, itemPickupDelayPlayer)
	}
}
