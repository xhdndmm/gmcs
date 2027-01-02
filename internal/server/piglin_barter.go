//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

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

type r1908PiglinBarterResolved struct {
	itemID          int32
	potionIDPlusOne int32
	min             int
	max             int
	enchant         bool
	valid           bool
}

type r1908PiglinBarterTableData struct {
	entries         []r1908PiglinBarterResolved
	rollToIdx       [piglinBarterTotalWeight]uint8
	soulSpeedID     int32
	soulSpeedMaxLvl int32
	hasSoulSpeed    bool
}

var r1908CachedPiglinBarter = sync.OnceValue(func() r1908PiglinBarterTableData {
	var data r1908PiglinBarterTableData
	if id, ok := registry.EnchantmentID("minecraft:soul_speed"); ok {
		if maxLevel, ok := registry.EnchantmentMaxLevel(id); ok && maxLevel > 0 {
			data.soulSpeedID = id
			data.soulSpeedMaxLvl = maxLevel
			data.hasSoulSpeed = true
		}
	}
	data.entries = make([]r1908PiglinBarterResolved, len(piglinBarterTable))
	cursor := 0
	for i, entry := range piglinBarterTable {
		resolved := r1908PiglinBarterResolved{
			min:     entry.min,
			max:     entry.max,
			enchant: entry.enchant,
		}
		if id, err := registry.ItemID(entry.name); err == nil {
			resolved.itemID = id
			resolved.valid = true
		}
		if entry.potion != "" {
			if potionID, ok := registry.PotionIDByName(entry.potion); ok {
				// Stack.PotionID 使用 1-based 编码（N-1 为药水注册表 ID）。
				resolved.potionIDPlusOne = potionID + 1
			}
		}
		data.entries[i] = resolved
		for w := 0; w < entry.weight && cursor < piglinBarterTotalWeight; w++ {
			data.rollToIdx[cursor] = uint8(i)
			cursor++
		}
	}
	return data
})

// piglinBarterEntryForRoll 按权重返回命中的条目；roll 必须在
// [0,piglinBarterTotalWeight) 内。
func piglinBarterEntryForRoll(roll int) (piglinBarterEntry, bool) {
	if roll < 0 || roll >= piglinBarterTotalWeight {
		return piglinBarterEntry{}, false
	}
	idx := r1908CachedPiglinBarter().rollToIdx[roll]
	return piglinBarterTable[idx], true
}

// rollPiglinBarter 掷一次以物易物结果。
func (s *Server) rollPiglinBarter() (item.Stack, bool) {
	if s == nil {
		return item.Stack{}, false
	}
	const maxPiglinBarterDropCount = 64
	roll := s.nextInt(piglinBarterTotalWeight)
	if roll < 0 || roll >= piglinBarterTotalWeight {
		return item.Stack{}, false
	}
	data := r1908CachedPiglinBarter()
	resolved := data.entries[data.rollToIdx[roll]]
	if !resolved.valid || resolved.min <= 0 || resolved.max < resolved.min {
		return item.Stack{}, false
	}
	count := resolved.min
	if resolved.max > resolved.min {
		count += s.nextInt(resolved.max - resolved.min + 1)
	}
	if count <= 0 {
		return item.Stack{}, false
	}
	if count > maxPiglinBarterDropCount {
		count = maxPiglinBarterDropCount
	}
	stack := item.Stack{
		ItemID:   resolved.itemID,
		Count:    int32(count),
		PotionID: resolved.potionIDPlusOne,
	}
	if stack.IsEmpty() {
		return item.Stack{}, false
	}
	if resolved.enchant && data.hasSoulSpeed {
		stack = stack.WithEnchantment(data.soulSpeedID, int32(1+s.nextInt(int(data.soulSpeedMaxLvl))))
	}
	return stack, true
}
