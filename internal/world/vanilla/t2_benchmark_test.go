//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

// BenchmarkTemplateRuleProcessor 衡量 RuleProcessor 对模板方块逐格匹配
// 输入/位置谓词并应用 block_entity_modifier 的单次成本。
func BenchmarkTemplateRuleProcessor(b *testing.B) {
	blocks := make([]templateBlock, 64)
	for i := range blocks {
		blocks[i] = templateBlock{
			Pos:   [3]int{i % 8, i / 8, 0},
			State: 0,
			NBT:   nbtCompound{"id": "minecraft:chest"},
		}
	}
	template := &structureTemplate{
		Size:    [3]int{8, 8, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:chest"}},
		Blocks:  blocks,
	}
	list := `{"processors":[{"processor_type":"minecraft:rule","rules":[{` +
		`"input_predicate":{"predicate_type":"minecraft:block_match","block":"minecraft:chest"},` +
		`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"output_state":"minecraft:chest",` +
		`"block_entity_modifier":{"type":"minecraft:append_loot","loot_table":"minecraft:chests/simple_dungeon"}` +
		`}]}]}`
	runtime := &structureRuntime{data: &structureData{
		ProcessorLists: map[string]json.RawMessage{"minecraft:coverage": json.RawMessage(list)},
	}}
	processed := runtime.applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
	worldAt := func(int, int, int) SurfaceBlock { return SurfaceBlock{Name: "minecraft:air"} }
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		limits := make(map[int]int, len(processed.rules))
		for _, block := range processed.Blocks {
			_, _ = applyTemplateRulesWithNBTAt(processed, SurfaceBlock{Name: "minecraft:chest"},
				nbtCompound{"id": "minecraft:chest"}, worldAt, block.Pos[0], block.Pos[1], block.Pos[2], limits, [3]int{})
		}
	}
}

// BenchmarkGravityHeightmapQuery 衡量 GravityProcessor 在 16×16 区块列上
// 查询高度图的成本。
func BenchmarkGravityHeightmapQuery(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:stone"})
			chunk.SetBlock(x, 66, z, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				_, _ = chunk.HeightmapY(x, z, "MOTION_BLOCKING_NO_LEAVES")
			}
		}
	}
}
