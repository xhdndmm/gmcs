//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/item"
)

// villagerProfessionLevelTrades 是 2–5 级逐级解锁的报价池（每个职业每级
// 2 条）。物品名沿用 1.21.11 村民交易表的常见条目；需要动态数据组件
// （附魔、探索地图、药水等）的报价不在此列，避免生成客户端无法解析的
// 空组件堆栈。池为空或物品缺失时该级不追加报价。
var villagerProfessionLevelTrades = map[uint8][6][]villagerTrade{
	villagerProfessionFarmer: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:pumpkin_pie", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:apple", sellCount: 4},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:cookie", sellCount: 18},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:melon_slice", sellCount: 4},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cake", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:golden_carrot", sellCount: 3},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:glistering_melon_slice", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:rabbit_stew", sellCount: 1},
		},
	},
	villagerProfessionFisherman: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cod_bucket", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:campfire", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_salmon", sellCount: 6},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:salmon_bucket", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:pufferfish_bucket", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:tropical_fish_bucket", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:oak_boat", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:heart_of_the_sea", sellCount: 1},
		},
	},
	villagerProfessionShepherd: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:white_wool", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:black_wool", sellCount: 4},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:light_blue_wool", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cyan_wool", sellCount: 4},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:white_carpet", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:white_bed", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:white_banner", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:painting", sellCount: 1},
		},
	},
	villagerProfessionFletcher: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:flint", sellCount: 10},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bow", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:string", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:feather", sellCount: 5},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:crossbow", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:arrow", sellCount: 32},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:tipped_arrow", sellCount: 5, dynamic: "potion"},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:spectral_arrow", sellCount: 5},
		},
	},
	villagerProfessionLibrarian: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:ink_sac", sellCount: 5},
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:enchanted_book", sellCount: 1, dynamic: "enchanted_book"},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:book", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bookshelf", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:chiseled_bookshelf", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:lantern", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:name_tag", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:glass", sellCount: 4},
		},
	},
	villagerProfessionCartographer: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:item_frame", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 7, sell: "minecraft:map", sellCount: 1, dynamic: "ocean_explorer_map"},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:compass", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 8, sell: "minecraft:map", sellCount: 1, dynamic: "woodland_explorer_map"},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:item_frame", sellCount: 2},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:globe_banner_pattern", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:flower_banner_pattern", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:skull_banner_pattern", sellCount: 1},
		},
	},
	villagerProfessionCleric: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:redstone", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:glowstone", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:lapis_lazuli", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:experience_bottle", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:ender_pearl", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:potion", sellCount: 1, dynamic: "potion"},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:redstone_lamp", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:crying_obsidian", sellCount: 1},
		},
	},
	villagerProfessionArmorer: {
		2: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:iron_helmet", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:iron_leggings", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:iron_boots", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:shield", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:chainmail_helmet", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:chainmail_chestplate", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:diamond_helmet", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 8, sell: "minecraft:diamond_chestplate", sellCount: 1},
		},
	},
	villagerProfessionWeaponsmith: {
		2: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:iron_sword", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:bell", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:iron_axe", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:shield", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:iron_sword", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:flint_and_steel", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 8, sell: "minecraft:diamond_sword", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 8, sell: "minecraft:diamond_axe", sellCount: 1},
		},
	},
	villagerProfessionToolsmith: {
		2: {
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:iron_shovel", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:iron_pickaxe", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:bucket", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:iron_hoe", sellCount: 1},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:diamond_shovel", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 5, sell: "minecraft:diamond_hoe", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 9, sell: "minecraft:diamond_pickaxe", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 4, sell: "minecraft:shears", sellCount: 1},
		},
	},
	villagerProfessionButcher: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_chicken", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_mutton", sellCount: 4},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_beef", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_porkchop", sellCount: 4},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_rabbit", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:rabbit_stew", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_chicken", sellCount: 8},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_beef", sellCount: 8},
		},
	},
	villagerProfessionLeatherworker: {
		2: {
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:leather_leggings", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:leather_chestplate", sellCount: 1},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:leather_helmet", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:leather", sellCount: 4},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 2, sell: "minecraft:saddle", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:leather_boots", sellCount: 1},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 3, sell: "minecraft:leather_horse_armor", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:leather", sellCount: 8},
		},
	},
	villagerProfessionStoneMason: {
		2: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:polished_andesite", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:polished_granite", sellCount: 4},
		},
		3: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:polished_diorite", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:stone_bricks", sellCount: 4},
		},
		4: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:terracotta", sellCount: 4},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:dripstone_block", sellCount: 4},
		},
		5: {
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:quartz_block", sellCount: 1},
			{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:deepslate_bricks", sellCount: 4},
		},
	},
}

// r1708VillagerTradeItemIDs caches resolved item IDs for all villager level trades.
var r1708VillagerTradeItemIDs = sync.OnceValue(func() map[string]int32 {
	out := make(map[string]int32, 64)
	for _, levels := range villagerProfessionLevelTrades {
		for _, pool := range levels {
			for _, trade := range pool {
				for _, name := range [3]string{trade.buy, trade.buyB, trade.sell} {
					if name == "" {
						continue
					}
					if _, exists := out[name]; exists {
						continue
					}
					if id, ok := cachedItemIDByName(name); ok {
						out[name] = id
					}
				}
			}
		}
	}
	return out
})

func r1708VillagerItemStack(name string, count int32) item.Stack {
	if name == "" || count <= 0 || count > 64 {
		return item.Empty()
	}
	if id, ok := r1708VillagerTradeItemIDs()[name]; ok {
		return item.Stack{ItemID: id, Count: count}
	}
	id, ok := cachedItemIDByName(name)
	if !ok {
		return item.Empty()
	}
	return item.Stack{ItemID: id, Count: count}
}

// buildVillagerOffer 把一条模板转成报价；物品缺失时返回 false。
func buildVillagerOffer(trade villagerTrade) (merchantOffer, bool) {
	trade = trade.normalized()
	buy := r1708VillagerItemStack(trade.buy, trade.buyCount)
	sell := r1708VillagerItemStack(trade.sell, trade.sellCount)
	if buy.IsEmpty() || sell.IsEmpty() {
		return merchantOffer{}, false
	}
	priceMultiplier := trade.priceMultiplier
	if !isFiniteFloat32(priceMultiplier) || priceMultiplier < 0 || priceMultiplier > 0.05 {
		priceMultiplier = 0.05
	}
	offer := merchantOffer{
		Buy: buy, Sell: sell, MaxUses: trade.maxUses, XP: trade.xp,
		PriceMultiplier: priceMultiplier,
	}
	if trade.buyB != "" {
		buyB := r1708VillagerItemStack(trade.buyB, trade.buyBCount)
		if buyB.IsEmpty() {
			return merchantOffer{}, false
		}
		offer.BuyB = &buyB
	}
	return offer, true
}

// villagerLevelPool 返回职业 + 等级的报价模板池；未知职业使用无业表。
func villagerLevelPool(profession uint8, level int32) []villagerTrade {
	if level <= 1 {
		if table, ok := villagerProfessionTrades[profession]; ok {
			return table
		}
		return unemployedVillagerTrades
	}
	if levels, ok := villagerProfessionLevelTrades[profession]; ok && level < int32(len(levels)) {
		return levels[level]
	}
	return nil
}

// selectVillagerTrades 从等级池中无重复选择 count 条；random 为 nil 时按
// 池顺序选择（存档恢复/确定性路径），否则使用服务器随机源。
func selectVillagerTrades(pool []villagerTrade, count int, random func(int) int) []villagerTrade {
	if count <= 0 || len(pool) == 0 {
		return nil
	}
	if count > len(pool) {
		count = len(pool)
	}
	if random == nil {
		return pool[:count]
	}
	picked := make([]villagerTrade, 0, count)
	return r1708SelectVillagerTradesInto(picked, pool, count, random)
}

func r1708SelectVillagerTradesInto(dst, pool []villagerTrade, count int, random func(int) int) []villagerTrade {
	if count <= 0 || len(pool) == 0 {
		return dst
	}
	if count > len(pool) {
		count = len(pool)
	}
	if random == nil {
		return append(dst, pool[:count]...)
	}
	var candBuf [16]villagerTrade
	var candidates []villagerTrade
	if len(pool) <= len(candBuf) {
		candidates = candBuf[:len(pool)]
		copy(candidates, pool)
	} else {
		candidates = append([]villagerTrade(nil), pool...)
	}
	startLen := len(dst)
	for len(dst)-startLen < count && len(candidates) > 0 {
		index := random(len(candidates))
		if index < 0 || index >= len(candidates) {
			index = 0
		}
		dst = append(dst, candidates[index])
		candidates = append(candidates[:index], candidates[index+1:]...)
	}
	return dst
}

func appendVillagerOffersForLevelWithServer(dst []merchantOffer, profession uint8, level int32, random func(int) int, server *Server) []merchantOffer {
	pool := villagerLevelPool(profession, level)
	count := 2
	if level <= 1 {
		count = len(pool)
	}
	var pickBuf [16]villagerTrade
	picked := r1708SelectVillagerTradesInto(pickBuf[:0], pool, count, random)
	for _, trade := range picked {
		if offer, ok := buildVillagerOfferWithServer(trade, random, server); ok {
			dst = append(dst, offer)
		}
	}
	return dst
}

// generateVillagerOffers 按职业与当前等级生成 1..level 的全部报价。
func generateVillagerOffers(profession uint8, level int32, random func(int) int) []merchantOffer {
	return generateVillagerOffersWithServer(profession, level, random, nil)
}

func generateVillagerOffersWithServer(profession uint8, level int32, random func(int) int, server *Server) []merchantOffer {
	if level < 1 {
		level = 1
	}
	if level > 5 {
		level = 5
	}
	offers := make([]merchantOffer, 0, 3+2*int(level-1))
	for l := int32(1); l <= level; l++ {
		offers = appendVillagerOffersForLevelWithServer(offers, profession, l, random, server)
	}
	return offers
}
