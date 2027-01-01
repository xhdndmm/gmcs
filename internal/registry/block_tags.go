//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "sync"

// blockIDByStateTable 返回状态 ID → blockStateNameRanges 下标的稠密映射表。
// 超出范围的状态返回 false；供 BlockTagContains 与 BlockHardness 共用。
var blockIDByStateTable = sync.OnceValue(func() []uint16 {
	table := make([]uint16, BlockLightStateCount)
	for blockID, r := range blockStateNameRanges {
		id := uint16(blockID)
		end := int(r.End)
		if end >= len(table) {
			end = len(table) - 1
		}
		for s := int(r.Start); s <= end; s++ {
			table[s] = id
		}
	}
	return table
})

// blockTagBitsetWords 足以容纳全部 blockStateNameRanges（1166 个方块，向上取 64 的倍数）。
const blockTagBitsetWords = 20

// blockTagBitsets 是“方块标签名 → 方块 ID 位图”的查询索引（首次使用时构建）。
var blockTagBitsets = sync.OnceValue(func() map[string][blockTagBitsetWords]uint64 {
	blockTags := allTags["minecraft:block"]
	if len(blockStateNameRanges) > blockTagBitsetWords*64 {
		return nil
	}
	nameToIDs := make(map[string][]uint16, len(blockStateNameRanges))
	for blockID, r := range blockStateNameRanges {
		nameToIDs[r.Name] = append(nameToIDs[r.Name], uint16(blockID))
	}
	sets := make(map[string][blockTagBitsetWords]uint64, len(blockTags))
	for _, tag := range blockTags {
		var bits [blockTagBitsetWords]uint64
		for _, id := range tag.entries {
			if id < 0 || int(id) >= len(blockStateNameRanges) {
				continue
			}
			for _, blockID := range nameToIDs[blockStateNameRanges[id].Name] {
				bits[blockID>>6] |= 1 << (blockID & 63)
			}
		}
		sets[tag.name] = bits
	}
	return sets
})

// BlockTagContains 报告方块状态 state 所属的方块是否属于方块标签 tagName
// （如 "minecraft:infiniburn_overworld"、"minecraft:soul_fire_base_blocks"）。
//
// 生成数据（data_generated.go 的 allTags）中的方块标签值是方块注册表 ID；
// blockStateNameRanges 按方块注册顺序排列，其下标即方块注册表 ID，
// 因此可把标签值换算成方块名后按名字匹配。未收录的标签名返回 false。
func BlockTagContains(tagName string, state uint16) bool {
	if int(state) >= BlockLightStateCount {
		return false
	}
	if bitsets := blockTagBitsets(); bitsets != nil {
		bits, ok := bitsets[tagName]
		if !ok {
			return false
		}
		blockID := blockIDByStateTable()[state]
		return bits[blockID>>6]&(1<<(blockID&63)) != 0
	}
	name, ok := BlockNameByState(state)
	if !ok {
		return false
	}
	_, ok = blockTagNameSets()[tagName][name]
	return ok
}

// BlockNameInTag 直接按注册名判断方块标签成员，避免地物热路径反复做
// 方块名 -> 状态 ID -> 方块名的转换。
func BlockNameInTag(tagName, blockName string) bool {
	_, ok := blockTagNameSets()[tagName][blockName]
	return ok
}

// blockTagNameSets 是“方块标签名 → 方块名集合”的查询索引（首次使用时构建）。
var blockTagNameSets = sync.OnceValue(func() map[string]map[string]struct{} {
	blockTags := allTags["minecraft:block"]
	sets := make(map[string]map[string]struct{}, len(blockTags))
	for _, tag := range blockTags {
		names := make(map[string]struct{}, len(tag.entries))
		for _, id := range tag.entries {
			if id < 0 || int(id) >= len(blockStateNameRanges) {
				continue
			}
			names[blockStateNameRanges[id].Name] = struct{}{}
		}
		sets[tag.name] = names
	}
	return sets
})
