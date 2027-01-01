//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var enchantingTableEnchantIDs = sync.OnceValue(func() []int32 {
	enchants := make([]int32, 0, registry.EnchantmentCount)
	for id := int32(0); id < registry.EnchantmentCount; id++ {
		if registry.InEnchantingTable(id) {
			enchants = append(enchants, id)
		}
	}
	if len(enchants) == 0 {
		enchants = append(enchants, 0)
	}
	return enchants
})

type r1305EnchantEntry struct {
	id       int32
	maxLevel int32
}

var r1305EnchantingTableEntries = sync.OnceValue(func() []r1305EnchantEntry {
	ids := enchantingTableEnchantIDs()
	entries := make([]r1305EnchantEntry, len(ids))
	for i, id := range ids {
		maxLevel, ok := registry.EnchantmentMaxLevel(id)
		if !ok || maxLevel < 1 {
			maxLevel = 1
		}
		entries[i] = r1305EnchantEntry{id: id, maxLevel: maxLevel}
	}
	return entries
})

var villagerDynamicPotions = [...]int32{
	registry.PotionRegeneration, registry.PotionSwiftness,
	registry.PotionFireResistance, registry.PotionHealing,
}

// buildVillagerOfferWithServer 在静态模板基础上补充原版动态数据组件：
// 附魔书随机附魔、制图师探索地图（创建 MapItemSavedData 并锁定）、牧师/
// 箭矢药水（potion_contents）。random 为 nil 时使用确定性选择。
func buildVillagerOfferWithServer(trade villagerTrade, random func(int) int, server *Server) (merchantOffer, bool) {
	if trade.dynamic == "" {
		return buildVillagerOffer(trade)
	}
	trade = trade.normalized()
	base, ok := buildVillagerOffer(villagerTrade{
		buy: trade.buy, buyCount: trade.buyCount, sell: trade.sell, sellCount: trade.sellCount,
		buyB: trade.buyB, buyBCount: trade.buyBCount, maxUses: trade.maxUses, xp: trade.xp,
		priceMultiplier: trade.priceMultiplier,
	})
	if !ok {
		return merchantOffer{}, false
	}
	switch trade.dynamic {
	case "enchanted_book":
		enchants := r1305EnchantingTableEntries()
		entry := enchants[0]
		level := int32(1)
		if random != nil {
			entry = enchants[random(len(enchants))%len(enchants)]
			if entry.maxLevel > 1 {
				level = 1 + int32(random(int(entry.maxLevel))%int(entry.maxLevel))
			}
		} else if entry.maxLevel > 1 {
			level = entry.maxLevel
		}
		base.Sell.Enchantments = []item.EnchantmentEntry{{ID: entry.id, Level: level}}
	case "ocean_explorer_map", "woodland_explorer_map":
		centerX, centerZ := 2048, 0
		if trade.dynamic == "woodland_explorer_map" {
			centerX, centerZ = -2048, 2048
		}
		mapID := int32(1)
		if server != nil {
			state := server.createMap(world.DimensionOverworld, centerX, centerZ)
			state.Locked = true
			state.Scale = 2
			mapID = state.ID
		}
		base.Sell = base.Sell.WithMapID(mapID)
	case "potion":
		potion := villagerDynamicPotions[0]
		if random != nil {
			potion = villagerDynamicPotions[random(len(villagerDynamicPotions))%len(villagerDynamicPotions)]
		}
		// item.Stack.PotionID 保存 1 基索引（0 表示无组件）。
		base.Sell.PotionID = potion + 1
	default:
		return base, true
	}
	return base, true
}
