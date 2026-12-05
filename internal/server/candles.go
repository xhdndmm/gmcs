//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"strings"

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

// tryUseCandle 实现 CandleBlock 的叠加与点燃。蜡烛的 candles/lit/
// waterlogged 都在方块状态里；这里保留现有 waterlogged，只修改前两者。
func (s *Server) tryUseCandle(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, cachedProps, ok := registry.StateProps(current)
	if !ok {
		return false
	}
	if _, isCandle := candleBlockNames[name]; !isCandle {
		return false
	}
	// StateProps 返回注册表缓存 map；就地修改会污染后续区块/测试。
	props := make(map[string]string, len(cachedProps)+1)
	for key, value := range cachedProps {
		props[key] = value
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
		if props["lit"] == "true" {
			return false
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
	count, _ := strconv.Atoi(props["candles"])
	if count <= 0 {
		count = 1
	}
	if count >= 4 {
		return false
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

// candleItemName 返回蜡烛方块对应的物品名（与方块同名）。
func candleItemName(blockName string) string {
	if _, ok := candleBlockNames[blockName]; ok {
		return strings.TrimSpace(blockName)
	}
	return ""
}
