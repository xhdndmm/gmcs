//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "sync"

var blockHardnessByBlockID = sync.OnceValue(func() []blockHardness {
	table := make([]blockHardness, len(blockStateNameRanges))
	for blockID, r := range blockStateNameRanges {
		if values, ok := blockHardnessValues[r.Name]; ok {
			table[blockID] = values
		}
	}
	return table
})

// BlockHardness 返回方块的硬度（原版 destroyTime）与是否要求正确工具。
// 未收录的方块与不可识别状态返回 0, false；-1 表示不可破坏。
func BlockHardness(state uint16) (hardness float32, requiresCorrectTool bool) {
	if int(state) >= BlockLightStateCount {
		return 0, false
	}
	blockID := blockIDByStateTable()[state]
	values := blockHardnessByBlockID()[blockID]
	return values.hardness, values.requires
}
