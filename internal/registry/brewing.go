//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "sync"

// 酿造配方表：对照 1.21.11 官方服务端的 PotionBrewing.addVanillaMixes
// （经官方 mappings 翻译的 javap 字节码，2026-10 核对）逐条移植。
//
// 原版配方在代码中硬编码（不在数据包中），因此本文件为手写数据；
// 修改任意条目时必须重新对照字节码，不要凭 wiki 猜测。
//
// 结构（对照 PotionBrewing）：
//   - potionMixes    药水配方：from 药水 + 材料 → to 药水（瓶子物品不变）；
//   - containerMixes 容器配方：from 瓶子物品 + 材料 → to 瓶子物品（药水不变）；
//   - ingredients    全部材料（= 上述两类配方的材料并集，PotionBrewing.isIngredient）。
//
// 原版 addStartMix(item, to) 会展开为两条药水配方：
// 水瓶 + item → 平凡的药水（MUNDANE）、粗制的药水 + item → to。

// 药水种类 ID（minecraft:potion 注册表的 protocol_id，客户端内置）。
const (
	PotionWater              = 0
	PotionMundane            = 1
	PotionThick              = 2
	PotionAwkward            = 3
	PotionNightVision        = 4
	PotionLongNightVision    = 5
	PotionInvisibility       = 6
	PotionLongInvisibility   = 7
	PotionLeaping            = 8
	PotionLongLeaping        = 9
	PotionStrongLeaping      = 10
	PotionFireResistance     = 11
	PotionLongFireResistance = 12
	PotionSwiftness          = 13
	PotionLongSwiftness      = 14
	PotionStrongSwiftness    = 15
	PotionSlowness           = 16
	PotionLongSlowness       = 17
	PotionStrongSlowness     = 18
	PotionTurtleMaster       = 19
	PotionLongTurtleMaster   = 20
	PotionStrongTurtleMaster = 21
	PotionWaterBreathing     = 22
	PotionLongWaterBreathing = 23
	PotionHealing            = 24
	PotionStrongHealing      = 25
	PotionHarming            = 26
	PotionStrongHarming      = 27
	PotionPoison             = 28
	PotionLongPoison         = 29
	PotionStrongPoison       = 30
	PotionRegeneration       = 31
	PotionLongRegeneration   = 32
	PotionStrongRegeneration = 33
	PotionStrength           = 34
	PotionLongStrength       = 35
	PotionStrongStrength     = 36
	PotionWeakness           = 37
	PotionLongWeakness       = 38
	PotionLuck               = 39
	PotionSlowFalling        = 40
	PotionLongSlowFalling    = 41
	PotionWindCharged        = 42
	PotionWeaving            = 43
	PotionOozing             = 44
	PotionInfested           = 45
)

const brewingPotionCount = PotionInfested + 1

// brewingContainerMix 保存单条容器配方（原版共 2 条）。
type brewingContainerMix struct {
	from int32
	ing  int32
	to   int32
}

// brewingTables 是解析后的酿造表（物品 ID 在首次使用时解析）。
// 所有热路径查询均使用密集数组/切片或定长字段比较，避免 map 哈希查找。
type brewingTables struct {
	// ingSlotByItem[itemID] 为材料槽位索引（1-based）；0 表示不是酿造材料。
	ingSlotByItem []uint8
	// potionMixTable[fromPotion][ingSlot-1] = toPotion+1；0 表示无对应配方（热路径查询）。
	potionMixTable [brewingPotionCount][]uint8
	// r1601PotionMixFlat / r1601PotionMixStride 为单次连续扁平索引视图。
	r1601PotionMixFlat   []uint8
	r1601PotionMixStride int
	// potionMixes 保留完整药水配方映射（供包内测试校验条目数；热路径查询走 potionMixTable）。
	potionMixes map[uint64]int32
	// containerMixes 为全部容器配方（原版固定 2 条）。
	containerMixes [2]brewingContainerMix
	// containerMixCount 为已解析的有效容器配方数。
	containerMixCount int
	// containerItems 为全部药水容器物品 ID（potion/splash/lingering，未解析为 -1）。
	containerItems [3]int32
	// ingredients 保留完整材料集合（供包内测试校验条目数；热路径查询走 ingSlotByItem）。
	ingredients map[int32]struct{}
}

// brewingTableData 惰性构建酿造表；物品名缺失时跳过对应条目（官方注册表
// 数据完整时不会发生，测试会断言条目数量）。
var brewingTableData = sync.OnceValue(func() *brewingTables {
	type pendingMix struct {
		from   int32
		itemID int32
		to     int32
	}
	var mixes []pendingMix
	ingSlot := make(map[int32]uint8, 32)
	var maxItemID int32 = -1
	trackItem := func(id int32) {
		if id > maxItemID {
			maxItemID = id
		}
	}
	ensureIng := func(itemID int32) uint8 {
		if slot, ok := ingSlot[itemID]; ok {
			return slot
		}
		slot := uint8(len(ingSlot) + 1)
		ingSlot[itemID] = slot
		trackItem(itemID)
		return slot
	}

	// item 解析物品名；注册表数据缺失时返回 -1（条目跳过）。
	item := func(name string) int32 {
		id, err := ItemID(name)
		if err != nil {
			return -1
		}
		return id
	}

	// —— 基础（水瓶直接酿造的三种）——
	reg := func(from int32, itemID int32, to int32) {
		if itemID < 0 {
			return
		}
		ensureIng(itemID)
		mixes = append(mixes, pendingMix{from: from, itemID: itemID, to: to})
	}
	reg(PotionWater, item("minecraft:glowstone_dust"), PotionThick)
	reg(PotionWater, item("minecraft:redstone"), PotionMundane)
	reg(PotionWater, item("minecraft:nether_wart"), PotionAwkward)
	// —— addStartMix 展开（水瓶 → 平凡；粗制 → 效果）——
	start := func(itemID int32, to int32) {
		if itemID < 0 {
			return
		}
		reg(PotionWater, itemID, PotionMundane)
		reg(PotionAwkward, itemID, to)
	}
	start(item("minecraft:breeze_rod"), PotionWindCharged)
	start(item("minecraft:slime_block"), PotionOozing)
	start(item("minecraft:stone"), PotionInfested)
	start(item("minecraft:cobweb"), PotionWeaving)
	reg(PotionAwkward, item("minecraft:golden_carrot"), PotionNightVision)
	reg(PotionNightVision, item("minecraft:redstone"), PotionLongNightVision)
	reg(PotionNightVision, item("minecraft:fermented_spider_eye"), PotionInvisibility)
	reg(PotionLongNightVision, item("minecraft:fermented_spider_eye"), PotionLongInvisibility)
	reg(PotionInvisibility, item("minecraft:redstone"), PotionLongInvisibility)
	start(item("minecraft:magma_cream"), PotionFireResistance)
	reg(PotionFireResistance, item("minecraft:redstone"), PotionLongFireResistance)
	start(item("minecraft:rabbit_foot"), PotionLeaping)
	reg(PotionLeaping, item("minecraft:redstone"), PotionLongLeaping)
	reg(PotionLeaping, item("minecraft:glowstone_dust"), PotionStrongLeaping)
	reg(PotionLeaping, item("minecraft:fermented_spider_eye"), PotionSlowness)
	reg(PotionLongLeaping, item("minecraft:fermented_spider_eye"), PotionLongSlowness)
	reg(PotionSlowness, item("minecraft:redstone"), PotionLongSlowness)
	reg(PotionSlowness, item("minecraft:glowstone_dust"), PotionStrongSlowness)
	reg(PotionAwkward, item("minecraft:turtle_helmet"), PotionTurtleMaster)
	reg(PotionTurtleMaster, item("minecraft:redstone"), PotionLongTurtleMaster)
	reg(PotionTurtleMaster, item("minecraft:glowstone_dust"), PotionStrongTurtleMaster)
	reg(PotionSwiftness, item("minecraft:fermented_spider_eye"), PotionSlowness)
	reg(PotionLongSwiftness, item("minecraft:fermented_spider_eye"), PotionLongSlowness)
	start(item("minecraft:sugar"), PotionSwiftness)
	reg(PotionSwiftness, item("minecraft:redstone"), PotionLongSwiftness)
	reg(PotionSwiftness, item("minecraft:glowstone_dust"), PotionStrongSwiftness)
	reg(PotionAwkward, item("minecraft:pufferfish"), PotionWaterBreathing)
	reg(PotionWaterBreathing, item("minecraft:redstone"), PotionLongWaterBreathing)
	start(item("minecraft:glistering_melon_slice"), PotionHealing)
	reg(PotionHealing, item("minecraft:glowstone_dust"), PotionStrongHealing)
	reg(PotionHealing, item("minecraft:fermented_spider_eye"), PotionHarming)
	reg(PotionStrongHealing, item("minecraft:fermented_spider_eye"), PotionStrongHarming)
	reg(PotionHarming, item("minecraft:glowstone_dust"), PotionStrongHarming)
	reg(PotionPoison, item("minecraft:fermented_spider_eye"), PotionHarming)
	reg(PotionLongPoison, item("minecraft:fermented_spider_eye"), PotionHarming)
	reg(PotionStrongPoison, item("minecraft:fermented_spider_eye"), PotionStrongHarming)
	start(item("minecraft:spider_eye"), PotionPoison)
	reg(PotionPoison, item("minecraft:redstone"), PotionLongPoison)
	reg(PotionPoison, item("minecraft:glowstone_dust"), PotionStrongPoison)
	start(item("minecraft:ghast_tear"), PotionRegeneration)
	reg(PotionRegeneration, item("minecraft:redstone"), PotionLongRegeneration)
	reg(PotionRegeneration, item("minecraft:glowstone_dust"), PotionStrongRegeneration)
	start(item("minecraft:blaze_powder"), PotionStrength)
	reg(PotionStrength, item("minecraft:redstone"), PotionLongStrength)
	reg(PotionStrength, item("minecraft:glowstone_dust"), PotionStrongStrength)
	reg(PotionWater, item("minecraft:fermented_spider_eye"), PotionWeakness)
	reg(PotionWeakness, item("minecraft:redstone"), PotionLongWeakness)
	reg(PotionAwkward, item("minecraft:phantom_membrane"), PotionSlowFalling)
	reg(PotionSlowFalling, item("minecraft:redstone"), PotionLongSlowFalling)

	tables := &brewingTables{
		containerItems: [3]int32{-1, -1, -1},
	}

	// 容器配方（addContainerRecipe）：药水物品 + 材料 → 另一药水物品。
	potionItem := item("minecraft:potion")
	splashItem := item("minecraft:splash_potion")
	lingeringItem := item("minecraft:lingering_potion")
	containerRecipe := func(from, itemID, to int32) {
		if from < 0 || itemID < 0 || to < 0 {
			return
		}
		ensureIng(itemID)
		tables.containerMixes[tables.containerMixCount] = brewingContainerMix{from: from, ing: itemID, to: to}
		tables.containerMixCount++
	}
	containerRecipe(potionItem, item("minecraft:gunpowder"), splashItem)
	containerRecipe(splashItem, item("minecraft:dragon_breath"), lingeringItem)
	// 容器（addContainer：isContainer 判定）。
	tables.containerItems = [3]int32{potionItem, splashItem, lingeringItem}

	// 构建密集材料槽位表与二维药水配方表（单一连续 backing slice）。
	tables.ingredients = make(map[int32]struct{}, len(ingSlot))
	tables.potionMixes = make(map[uint64]int32, len(mixes))
	if maxItemID >= 0 {
		tables.ingSlotByItem = make([]uint8, int(maxItemID)+1)
		for id, slot := range ingSlot {
			tables.ingSlotByItem[id] = slot
			tables.ingredients[id] = struct{}{}
		}
	}
	numSlots := len(ingSlot)
	if numSlots > 0 {
		flat := make([]uint8, brewingPotionCount*numSlots)
		tables.r1601PotionMixFlat = flat
		tables.r1601PotionMixStride = numSlots
		for p := 0; p < brewingPotionCount; p++ {
			tables.potionMixTable[p] = flat[p*numSlots : (p+1)*numSlots]
		}
		for _, m := range mixes {
			tables.potionMixes[uint64(uint32(m.from))<<32|uint64(uint32(m.itemID))] = m.to
			if m.from >= 0 && m.from < brewingPotionCount {
				tables.potionMixTable[m.from][ingSlot[m.itemID]-1] = uint8(m.to + 1)
			}
		}
	}
	return tables
})

// BrewingIsIngredient 报告物品是否可用作酿造材料
// （原版 PotionBrewing.isIngredient：药水材料或容器材料）。
func BrewingIsIngredient(itemID int32) bool {
	if itemID < 0 {
		return false
	}
	tables := brewingTableData()
	return uint(itemID) < uint(len(tables.ingSlotByItem)) && tables.ingSlotByItem[itemID] != 0
}

// BrewingIsContainerItem 报告物品是否是药水容器
// （原版 PotionBrewing.isContainer：potion/splash_potion/lingering_potion）。
func BrewingIsContainerItem(itemID int32) bool {
	if itemID < 0 {
		return false
	}
	c := brewingTableData().containerItems
	return itemID == c[0] || itemID == c[1] || itemID == c[2]
}

// BrewingContainerMix 查找容器配方：输入瓶子物品 + 材料 → 目标瓶子物品
// （药水种类保留）。未命中返回 (0, false)。
func BrewingContainerMix(inputItem, ingredientItem int32) (int32, bool) {
	if inputItem < 0 || ingredientItem < 0 {
		return 0, false
	}
	tables := brewingTableData()
	if tables.containerMixCount == 2 {
		m0 := tables.containerMixes[0]
		if m0.from == inputItem && m0.ing == ingredientItem {
			return m0.to, true
		}
		m1 := tables.containerMixes[1]
		if m1.from == inputItem && m1.ing == ingredientItem {
			return m1.to, true
		}
		return 0, false
	}
	for i := 0; i < tables.containerMixCount; i++ {
		m := tables.containerMixes[i]
		if m.from == inputItem && m.ing == ingredientItem {
			return m.to, true
		}
	}
	return 0, false
}

// BrewingPotionMix 查找药水配方：输入药水 + 材料 → 目标药水。
// 未命中返回 (0, false)。
func BrewingPotionMix(inputPotion, ingredientItem int32) (int32, bool) {
	if uint(inputPotion) >= brewingPotionCount || ingredientItem < 0 {
		return 0, false
	}
	tables := brewingTableData()
	if uint(ingredientItem) >= uint(len(tables.ingSlotByItem)) {
		return 0, false
	}
	slot := tables.ingSlotByItem[ingredientItem]
	if slot == 0 {
		return 0, false
	}
	to := tables.r1601PotionMixFlat[int(inputPotion)*tables.r1601PotionMixStride+int(slot-1)]
	if to == 0 {
		return 0, false
	}
	return int32(to - 1), true
}

// BrewingHasMix 报告（瓶子物品 + 药水 + 材料）是否存在任一种酿造配方
// （原版 PotionBrewing.hasMix，材料顺序）。
func BrewingHasMix(inputItem, inputPotion, ingredientItem int32) bool {
	if ingredientItem < 0 {
		return false
	}
	tables := brewingTableData()
	if uint(ingredientItem) >= uint(len(tables.ingSlotByItem)) {
		return false
	}
	slot := tables.ingSlotByItem[ingredientItem]
	if slot == 0 {
		return false
	}
	if tables.containerMixCount == 2 {
		m0 := tables.containerMixes[0]
		if m0.from == inputItem && m0.ing == ingredientItem {
			return true
		}
		m1 := tables.containerMixes[1]
		if m1.from == inputItem && m1.ing == ingredientItem {
			return true
		}
	} else {
		for i := 0; i < tables.containerMixCount; i++ {
			m := tables.containerMixes[i]
			if m.from == inputItem && m.ing == ingredientItem {
				return true
			}
		}
	}
	if uint(inputPotion) >= brewingPotionCount {
		return false
	}
	return tables.r1601PotionMixFlat[int(inputPotion)*tables.r1601PotionMixStride+int(slot-1)] != 0
}
