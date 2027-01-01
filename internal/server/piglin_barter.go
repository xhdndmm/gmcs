//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// piglinBarterEntry 是原版 piglin_bartering 战利品表的一条目。
// 数据来自 1.21.11 data/minecraft/loot_table/gameplay/piglin_bartering.json：
// weight 为抽取权重，[min,max] 为 set_count 的均匀区间，
// potion 为 set_potion 的药水名（空表示无 potion_contents），
// enchant 表示 enchant_randomly(soul_speed)。
type piglinBarterEntry struct {
	name    string
	weight  int
	min     int
	max     int
	potion  string
	enchant bool
}

// piglinBarterTotalWeight 是上表权重之和（469）。
const piglinBarterTotalWeight = 469

var piglinBarterTable = []piglinBarterEntry{
	{name: "minecraft:book", weight: 5, min: 1, max: 1, enchant: true},
	{name: "minecraft:iron_boots", weight: 8, min: 1, max: 1, enchant: true},
	{name: "minecraft:potion", weight: 8, min: 1, max: 1, potion: "minecraft:fire_resistance"},
	{name: "minecraft:splash_potion", weight: 8, min: 1, max: 1, potion: "minecraft:fire_resistance"},
	{name: "minecraft:potion", weight: 10, min: 1, max: 1, potion: "minecraft:water"},
	{name: "minecraft:iron_nugget", weight: 10, min: 10, max: 36},
	{name: "minecraft:ender_pearl", weight: 10, min: 2, max: 4},
	{name: "minecraft:dried_ghast", weight: 10, min: 1, max: 1},
	{name: "minecraft:string", weight: 20, min: 3, max: 9},
	{name: "minecraft:quartz", weight: 20, min: 5, max: 12},
	{name: "minecraft:obsidian", weight: 40, min: 1, max: 1},
	{name: "minecraft:crying_obsidian", weight: 40, min: 1, max: 3},
	{name: "minecraft:fire_charge", weight: 40, min: 1, max: 1},
	{name: "minecraft:leather", weight: 40, min: 2, max: 4},
	{name: "minecraft:soul_sand", weight: 40, min: 2, max: 8},
	{name: "minecraft:nether_brick", weight: 40, min: 2, max: 8},
	{name: "minecraft:spectral_arrow", weight: 40, min: 6, max: 12},
	{name: "minecraft:gravel", weight: 40, min: 8, max: 16},
	{name: "minecraft:blackstone", weight: 40, min: 8, max: 16},
}

// piglinBarterEntryForRoll 按权重返回命中的条目；roll 必须在
// [0,piglinBarterTotalWeight) 内。
func piglinBarterEntryForRoll(roll int) (piglinBarterEntry, bool) {
	if roll < 0 || roll >= piglinBarterTotalWeight {
		return piglinBarterEntry{}, false
	}
	for _, entry := range piglinBarterTable {
		if roll < entry.weight {
			return entry, true
		}
		roll -= entry.weight
	}
	return piglinBarterEntry{}, false
}

// rollPiglinBarter 掷一次以物易物结果。
func (s *Server) rollPiglinBarter() (item.Stack, bool) {
	if s == nil {
		return item.Stack{}, false
	}
	const maxPiglinBarterDropCount = 64
	entry, ok := piglinBarterEntryForRoll(s.nextInt(piglinBarterTotalWeight))
	if !ok || entry.min <= 0 || entry.max < entry.min {
		return item.Stack{}, false
	}
	count := entry.min
	if entry.max > entry.min {
		count += s.nextInt(entry.max - entry.min + 1)
	}
	if count <= 0 {
		return item.Stack{}, false
	}
	if count > maxPiglinBarterDropCount {
		count = maxPiglinBarterDropCount
	}
	stack, err := item.FromName(entry.name, int32(count))
	if err != nil || stack.IsEmpty() {
		return item.Stack{}, false
	}
	if entry.potion != "" {
		if potionID, ok := registry.PotionIDByName(entry.potion); ok {
			// Stack.PotionID 使用 1-based 编码（N-1 为药水注册表 ID）。
			stack.PotionID = potionID + 1
		}
	}
	if entry.enchant {
		if id, ok := registry.EnchantmentID("minecraft:soul_speed"); ok {
			if maxLevel, ok := registry.EnchantmentMaxLevel(id); ok && maxLevel > 0 {
				stack = stack.WithEnchantment(id, int32(1+s.nextInt(int(maxLevel))))
			}
		}
	}
	return stack, true
}
