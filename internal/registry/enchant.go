//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

// 附魔系统的运行时查询辅助；数据来自 enchants_generated.go（由 genregistries 生成）。
//
// 附魔注册表 ID 等于数据包文件路径的字典序下标（与客户端内置注册表一致）。

var (
	enchantmentIndexMap             map[string]int32
	enchantmentCurseTable           []bool
	inEnchantingTableTable          []bool
	r1505EnchantSupportedSets       []tagIDSet
	r1505EnchantPrimarySets         []tagIDSet
	r1505EnchantExclusiveMasks      []uint64
	r1505EnchantPowerProviderSet    tagIDSet
	r1505EnchantPowerTransmitterSet tagIDSet
)

func init() {
	n := len(EnchantmentNames)
	enchantmentIndexMap = make(map[string]int32, n)
	for id, name := range EnchantmentNames {
		enchantmentIndexMap[name] = int32(id)
	}
	enchantmentCurseTable = make([]bool, n)
	for _, tag := range allTags["minecraft:enchantment"] {
		if tag.name != "minecraft:curse" {
			continue
		}
		for _, id := range tag.entries {
			if id >= 0 && int(id) < len(enchantmentCurseTable) {
				enchantmentCurseTable[id] = true
			}
		}
	}
	inEnchantingTableTable = make([]bool, n)
	for _, id := range EnchantmentsInEnchantingTable {
		if id >= 0 && int(id) < len(inEnchantingTableTable) {
			inEnchantingTableTable[id] = true
		}
	}
	r1505EnchantSupportedSets = make([]tagIDSet, len(EnchantmentSupportedItems))
	for i, items := range EnchantmentSupportedItems {
		r1505EnchantSupportedSets[i] = newTagIDSet(items)
	}
	r1505EnchantPrimarySets = make([]tagIDSet, len(EnchantmentPrimaryItems))
	for i, items := range EnchantmentPrimaryItems {
		r1505EnchantPrimarySets[i] = newTagIDSet(items)
	}
	if n <= 64 {
		masks := make([]uint64, len(EnchantmentExclusive))
		for i, excl := range EnchantmentExclusive {
			var m uint64
			for _, other := range excl {
				if other >= 0 && other < 64 {
					m |= 1 << uint(other)
				}
			}
			masks[i] = m
		}
		r1505EnchantExclusiveMasks = masks
	}
	r1505EnchantPowerProviderSet = newTagIDSet(EnchantmentPowerProviders)
	r1505EnchantPowerTransmitterSet = newTagIDSet(EnchantmentPowerTransmitters)
}

// sortedContains 在升序 int32 列表中二分查找。
func sortedContains(list []int32, value int32) bool {
	low, high := 0, len(list)-1
	for low <= high {
		mid := low + (high-low)/2
		if list[mid] == value {
			return true
		}
		if list[mid] < value {
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return false
}

// EnchantmentName 返回附魔的注册名。
func EnchantmentName(id int32) (string, bool) {
	if id < 0 || int(id) >= len(EnchantmentNames) {
		return "", false
	}
	return EnchantmentNames[id], true
}

// EnchantmentID 返回附魔注册名对应的 ID。
func EnchantmentID(name string) (int32, bool) {
	id, ok := enchantmentIndexMap[name]
	return id, ok
}

// EnchantmentSupported 报告附魔是否可作用于物品（supported_items 已展开为物品 ID）。
func EnchantmentSupported(enchantID, itemID int32) bool {
	if enchantID < 0 || int(enchantID) >= len(r1505EnchantSupportedSets) {
		return false
	}
	return r1505EnchantSupportedSets[enchantID].contains(itemID)
}

// EnchantmentTableApplicable 报告附魔台是否可向物品提供该附魔
// （原版 Enchantment 字节码：supported_items 含物品，且 primary_items
// 存在时必须同时命中 primary_items；普通书由调用方另行放行）。
// 铁砧/命令等路径只用 EnchantmentSupported（不带 primary 限制）。
func EnchantmentTableApplicable(enchantID, itemID int32) bool {
	if !EnchantmentSupported(enchantID, itemID) {
		return false
	}
	if enchantID < 0 || int(enchantID) >= len(r1505EnchantPrimarySets) {
		return true
	}
	primary := r1505EnchantPrimarySets[enchantID]
	if primary.maxID < 0 {
		return true
	}
	return primary.contains(itemID)
}

// EnchantmentCompatible 报告两个附魔是否可以共存（原版 Enchantment.areCompatible：
// 相同附魔不兼容；任一方的 exclusive_set 包含对方则不兼容）。
func EnchantmentCompatible(a, b int32) bool {
	if a == b {
		return false
	}
	if r1505EnchantExclusiveMasks != nil {
		if a >= 0 && int(a) < len(r1505EnchantExclusiveMasks) && b >= 0 && b < 64 && r1505EnchantExclusiveMasks[a]&(1<<uint(b)) != 0 {
			return false
		}
		if b >= 0 && int(b) < len(r1505EnchantExclusiveMasks) && a >= 0 && a < 64 && r1505EnchantExclusiveMasks[b]&(1<<uint(a)) != 0 {
			return false
		}
		return true
	}
	if a >= 0 && int(a) < len(EnchantmentExclusive) && sortedContains(EnchantmentExclusive[a], b) {
		return false
	}
	if b >= 0 && int(b) < len(EnchantmentExclusive) && sortedContains(EnchantmentExclusive[b], a) {
		return false
	}
	return true
}

// EnchantmentIsCurse 报告附魔是否属于 #minecraft:curse 标签（绑定诅咒/消失诅咒）。
func EnchantmentIsCurse(enchantID int32) bool {
	if enchantID < 0 || int(enchantID) >= len(enchantmentCurseTable) {
		return false
	}
	return enchantmentCurseTable[enchantID]
}

// InEnchantingTable 报告附魔是否出现在附魔台的可选集合（in_enchanting_table 标签）。
func InEnchantingTable(enchantID int32) bool {
	if enchantID < 0 || int(enchantID) >= len(inEnchantingTableTable) {
		return false
	}
	return inEnchantingTableTable[enchantID]
}

// EnchantmentMaxLevel 返回附魔的最大等级。
func EnchantmentMaxLevel(id int32) (int32, bool) {
	if id < 0 || int(id) >= len(EnchantmentMaxLevels) {
		return 0, false
	}
	return EnchantmentMaxLevels[id], true
}

// EnchantmentWeight 返回附魔的随机权重。
func EnchantmentWeight(id int32) (int32, bool) {
	if id < 0 || int(id) >= len(EnchantmentWeights) {
		return 0, false
	}
	return EnchantmentWeights[id], true
}

// EnchantmentAnvilCost 返回附魔的铁砧惩罚系数。
func EnchantmentAnvilCost(id int32) (int32, bool) {
	if id < 0 || int(id) >= len(EnchantmentAnvilCosts) {
		return 0, false
	}
	return EnchantmentAnvilCosts[id], true
}

// EnchantmentCostRange 返回附魔在指定等级（1 起）的成本区间
// （min_cost / max_cost 的 linear 展开）。
func EnchantmentCostRange(id, level int32) (minCost, maxCost int32, ok bool) {
	if id < 0 || int(id) >= len(EnchantmentMinCosts) || int(id) >= len(EnchantmentMaxCosts) {
		return 0, 0, false
	}
	if level < 1 || int(level) > len(EnchantmentMinCosts[id]) || int(level) > len(EnchantmentMaxCosts[id]) {
		return 0, 0, false
	}
	return EnchantmentMinCosts[id][level-1], EnchantmentMaxCosts[id][level-1], true
}

// EnchantableValue 返回物品的附魔能力值（minecraft:enchantable 组件）；
// 未列出的物品不可在附魔台附魔。
func EnchantableValue(itemID int32) (int32, bool) {
	if itemID < 0 || int(itemID) >= len(enchantableByItemID) {
		return 0, false
	}
	entry := enchantableByItemID[itemID]
	return entry.value, entry.ok
}

// EnchantmentPowerProvider 报告方块是否提供附魔能量（书架）。
func EnchantmentPowerProvider(blockID int32) bool {
	return r1505EnchantPowerProviderSet.contains(blockID)
}

// EnchantmentPowerTransmitter 报告方块是否传播附魔能量（#replaceable 等）。
func EnchantmentPowerTransmitter(blockID int32) bool {
	return r1505EnchantPowerTransmitterSet.contains(blockID)
}
