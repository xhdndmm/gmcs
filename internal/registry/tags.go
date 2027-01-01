//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "sync"

// 静态注册表标签的查询辅助（伤害类型、实体类型、物品）。
//
// 这些标签的值是客户端内置注册表的 protocol_id（见 data_generated.go 的
// allTags），与 StaticEntryID 使用同一套 ID。标签集合在首次使用时建立，
// 之后为 O(1) 查询；标签规模很小（伤害类型 50 项、实体类型 150 项左右）。

// tagIDSet 是紧凑的位图集合，替代 map[int32]struct{} 消除内层哈希查找与内存开销。
type tagIDSet struct {
	words []uint64
	maxID int32
}

func newTagIDSet(entries []int32) tagIDSet {
	if len(entries) == 0 {
		return tagIDSet{maxID: -1}
	}
	var maxID int32 = -1
	for _, id := range entries {
		if id > maxID {
			maxID = id
		}
	}
	if maxID < 0 {
		return tagIDSet{maxID: -1}
	}
	words := make([]uint64, int(maxID>>6)+1)
	for _, id := range entries {
		if id >= 0 {
			words[id>>6] |= 1 << (uint(id) & 63)
		}
	}
	return tagIDSet{words: words, maxID: maxID}
}

func (s tagIDSet) contains(id int32) bool {
	if id < 0 || id > s.maxID {
		return false
	}
	return (s.words[id>>6] & (1 << (uint(id) & 63))) != 0
}

// damageTypeTagSets 是“伤害类型标签名 → 伤害类型 ID 位图集合”。
var damageTypeTagSets = sync.OnceValue(func() map[string]tagIDSet {
	return buildTagSets("minecraft:damage_type")
})

// entityTypeTagSets 是“实体类型标签名 → 实体类型 ID 位图集合”。
var entityTypeTagSets = sync.OnceValue(func() map[string]tagIDSet {
	return buildTagSets("minecraft:entity_type")
})

// worldgenBiomeTagSets 是“worldgen 群系标签名 → 群系 ID 位图集合”。
// 结构放置的 has_structure/* 过滤使用它。
var worldgenBiomeTagSets = sync.OnceValue(func() map[string]tagIDSet {
	return buildTagSets("minecraft:worldgen/biome")
})

// itemTagSets 是“物品标签名 → 物品 ID 位图集合”。
var itemTagSets = sync.OnceValue(func() map[string]tagIDSet {
	return buildTagSets("minecraft:item")
})

// blockTagSets 是“方块标签名 → 方块 ID 位图集合”。
var blockTagSets = sync.OnceValue(func() map[string]tagIDSet {
	return buildTagSets("minecraft:block")
})

// syncTagEntriesIndex 是“注册表名 → 标签名 → 条目切片”的惰性索引，
// 替代 SyncTagEntries 的线性扫描。
var syncTagEntriesIndex = sync.OnceValue(func() map[string]map[string][]int32 {
	idx := make(map[string]map[string][]int32, len(allTags))
	for regName, tags := range allTags {
		m := make(map[string][]int32, len(tags))
		for _, tag := range tags {
			m[tag.name] = tag.entries
		}
		idx[regName] = m
	}
	return idx
})

func buildTagSets(registryName string) map[string]tagIDSet {
	tags := allTags[registryName]
	sets := make(map[string]tagIDSet, len(tags))
	for _, tag := range tags {
		sets[tag.name] = newTagIDSet(tag.entries)
	}
	return sets
}

// DamageTypeInTag 报告伤害类型是否属于指定标签
// （如 minecraft:bypasses_armor、minecraft:is_fall、minecraft:is_explosion）。
func DamageTypeInTag(tagName string, damageTypeID int32) bool {
	set, ok := damageTypeTagSets()[tagName]
	return ok && set.contains(damageTypeID)
}

// EntityTypeInTag 报告实体类型是否属于指定标签
// （如 minecraft:sensitive_to_smite、minecraft:sensitive_to_bane_of_arthropods）。
func EntityTypeInTag(tagName string, entityTypeID int32) bool {
	set, ok := entityTypeTagSets()[tagName]
	return ok && set.contains(entityTypeID)
}

// WorldgenBiomeInTag 报告 worldgen 群系 ID 是否属于指定群系标签。
func WorldgenBiomeInTag(tagName string, biomeID int32) bool {
	set, ok := worldgenBiomeTagSets()[tagName]
	return ok && set.contains(biomeID)
}

// ItemInTag 报告物品是否属于指定物品标签（如 minecraft:enchantable/armor）。
func ItemInTag(tagName string, itemID int32) bool {
	set, ok := itemTagSets()[tagName]
	return ok && set.contains(itemID)
}

// BlockInTag 报告方块是否属于指定方块标签（如 minecraft:can_glide_through）。
func BlockInTag(tagName string, blockID int32) bool {
	set, ok := blockTagSets()[tagName]
	return ok && set.contains(blockID)
}

// SyncTagEntries 返回同步注册表标签的条目 ID 列表（标签不存在时返回 nil）。
// 用于旗帜图案这类以标签表达“可用图案集合”的数据。
func SyncTagEntries(registryName, tagName string) []int32 {
	if reg, ok := syncTagEntriesIndex()[registryName]; ok {
		return reg[tagName]
	}
	return nil
}
