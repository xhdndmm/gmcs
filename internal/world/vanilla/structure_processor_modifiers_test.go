//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strings"
	"testing"
)

// TestRuleBlockEntityModifierVariants 验证 ProcessorRule.block_entity_modifier
// 的四种原版类型（passthrough/clear/append_static/append_loot）及 JSON codec：
//   - append_static 合并 data 到模板已有 NBT；
//   - append_loot 设置 LootTable 与 LootTableSeed（消耗一次随机流）；
//   - clear 清空 NBT；passthrough 保持不变。
func TestRuleBlockEntityModifierVariants(t *testing.T) {
	baseNBT := nbtCompound{
		"id":            "minecraft:chest",
		"CustomName":    `"Old"`,
		"LootTable":     "minecraft:chests/old",
		"LootTableSeed": int64(7),
	}
	chest := SurfaceBlock{Name: "minecraft:chest"}

	apply := func(t *testing.T, modifierJSON string) (SurfaceBlock, nbtCompound) {
		t.Helper()
		processorList := `{"processors":[{"processor_type":"minecraft:rule","rules":[{` +
			`"input_predicate":{"predicate_type":"minecraft:always_true"},` +
			`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
			`"output_state":"minecraft:chest",` +
			`"block_entity_modifier":` + modifierJSON + `}]}]}`
		processed := coverageProcessorRuntime(t, processorList).
			applyProcessorList(coverageProcessorTemplate(), "minecraft:coverage", newLegacyRandom(1))
		if len(processed.rules) != 1 {
			t.Fatalf("rule 数 = %d, want 1", len(processed.rules))
		}
		rule := processed.rules[0]
		if rule.Output == nil || rule.Output.Name != "minecraft:chest" {
			t.Fatalf("output = %+v, want minecraft:chest（支持字符串 output_state）", rule.Output)
		}
		state, nbt := applyTemplateRulesWithNBTAt(processed, chest, cloneNBT(baseNBT),
			coverageAirWorld, 0, 0, 0, map[int]int{}, [3]int{})
		if state.Name != "minecraft:chest" {
			t.Fatalf("state = %s, want minecraft:chest", state.Name)
		}
		return state, nbt
	}

	t.Run("passthrough", func(t *testing.T) {
		_, nbt := apply(t, `{"type":"minecraft:passthrough"}`)
		if nbt["CustomName"] != `"Old"` || nbt["LootTable"] != "minecraft:chests/old" {
			t.Fatalf("passthrough NBT = %+v", nbt)
		}
	})

	t.Run("clear", func(t *testing.T) {
		_, nbt := apply(t, `{"type":"minecraft:clear"}`)
		if nbt != nil {
			t.Fatalf("clear NBT = %+v, want nil", nbt)
		}
	})

	t.Run("append_static", func(t *testing.T) {
		_, nbt := apply(t, `{"type":"minecraft:append_static","data":`+
			`{"CustomName":"New","Lock":"key","CustomNumber":42,"CustomDouble":1.5}}`)
		if nbt["CustomName"] != "New" || nbt["Lock"] != "key" {
			t.Fatalf("append_static 字段 = %+v", nbt)
		}
		if nbt["LootTable"] != "minecraft:chests/old" {
			t.Fatalf("append_static 不应删除已有 LootTable: %+v", nbt)
		}
		if got, ok := nbt["CustomNumber"].(int32); !ok || got != 42 {
			t.Fatalf("append_static 整数类型 = %#v, want int32(42)", nbt["CustomNumber"])
		}
		if got, ok := nbt["CustomDouble"].(float64); !ok || got != 1.5 {
			t.Fatalf("append_static 小数类型 = %#v, want float64(1.5)", nbt["CustomDouble"])
		}
	})

	t.Run("append_loot", func(t *testing.T) {
		_, nbt := apply(t, `{"type":"minecraft:append_loot","loot_table":"minecraft:chests/igloo_chest"}`)
		if got := nbt["LootTable"]; got != "minecraft:chests/igloo_chest" {
			t.Fatalf("append_loot LootTable = %#v", got)
		}
		seed, ok := nbt["LootTableSeed"].(int64)
		if !ok || seed == 7 {
			t.Fatalf("append_loot LootTableSeed = %#v, want 新随机 long", nbt["LootTableSeed"])
		}
		if nbt["CustomName"] != `"Old"` {
			t.Fatalf("append_loot 不应删除已有字段: %+v", nbt)
		}
	})
}

func cloneNBT(source nbtCompound) nbtCompound {
	if source == nil {
		return nil
	}
	out := make(nbtCompound, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

// TestRuleProcessorCappedProtectedAndNBTCombination 验证 processor_list 中
// protected_blocks + capped(rule + append_loot) 组合：
//   - protected_blocks 不删除模板方块，只在放置时保护命中的世界已有方块；
//   - capped 限制规则只改写 limit 个方块；
//   - append_loot 随规则改写的方块写入 LootTable，未命中/超限方块不写。
func TestRuleProcessorCappedProtectedAndNBTCombination(t *testing.T) {
	world := staticTemplateWorld{
		[3]int{0, 0, 0}: {Name: "minecraft:stone"},
	}
	template := &structureTemplate{
		Size: [3]int{3, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:gold_block"},
			{Name: "minecraft:stone"},
			{Name: "minecraft:stone"},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0}, // 模板 gold，但世界已有 stone 被保护
			{Pos: [3]int{1, 0, 0}, State: 1, NBT: nbtCompound{"id": "minecraft:chest"}},
		},
	}
	processorList := `{"processors":[` +
		`{"processor_type":"minecraft:protected_blocks","value":"minecraft:stone"},` +
		`{"processor_type":"minecraft:capped","limit":1,"delegate":` +
		`{"processor_type":"minecraft:rule","rules":[{` +
		`"input_predicate":{"predicate_type":"minecraft:block_match","block":"minecraft:stone"},` +
		`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"output_state":"minecraft:chest",` +
		`"block_entity_modifier":{"type":"minecraft:append_loot","loot_table":"minecraft:chests/simple_dungeon"}` +
		`}]}}]}`
	processed := coverageProcessorRuntime(t, processorList).
		applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
	if got := strings.Join(coverageBlockNames(processed), ","); got != "minecraft:gold_block,minecraft:stone" {
		t.Fatalf("protected_blocks 不应删除模板方块: %s", got)
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	placeTemplateWithWorld(chunk, world, processed, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	if got := chunk.BlockAt(0, 0, 0).Name; got != "minecraft:air" {
		t.Fatalf("受保护的世界方块不应写入模板方块，得到 %s（期望跳过保持 air）", got)
	}
	if got := world.BlockAt(0, 0, 0).Name; got != "minecraft:stone" {
		t.Fatalf("世界受保护方块被修改为 %s", got)
	}
	if got := chunk.BlockAt(1, 0, 0).Name; got != "minecraft:chest" {
		t.Fatalf("rule 改写方块 = %s, want minecraft:chest", got)
	}
	if _, ok := chunk.BlockEntityAt(1, 0, 0); !ok {
		t.Fatal("append_loot 未生成方块实体")
	}
}

// TestRuleBlockEntityModifierPlacementIntegration 验证规则改写后的 NBT 进入
// 生成阶段方块实体（LootTable/CustomName 不丢失），capped 第二个方块不重复写。
func TestRuleBlockEntityModifierPlacementIntegration(t *testing.T) {
	template := &structureTemplate{
		Size: [3]int{2, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:chest"},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0},
			{Pos: [3]int{1, 0, 0}, State: 0},
		},
	}
	processorList := `{"processors":[{"processor_type":"minecraft:capped","limit":1,"delegate":` +
		`{"processor_type":"minecraft:rule","rules":[{` +
		`"input_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"output_state":"minecraft:chest",` +
		`"block_entity_modifier":{"type":"minecraft:append_loot","loot_table":"minecraft:chests/igloo_chest"}` +
		`}]}}]}`
	processed := coverageProcessorRuntime(t, processorList).
		applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	placeTemplateWithWorld(chunk, chunk, processed, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	first, ok := chunk.BlockEntityAt(0, 0, 0)
	if !ok || first.LootTable != "minecraft:chests/igloo_chest" {
		t.Fatalf("第一个方块实体 LootTable = %q ok=%v", first.LootTable, ok)
	}
	if _, ok := chunk.BlockEntityAt(1, 0, 0); ok {
		t.Fatal("capped limit=1 不应改写第二个方块/生成方块实体")
	}
}

func TestStructureProcessorExtraTypesAndBareArray(t *testing.T) {
	t.Run("bare_array_rule", func(t *testing.T) {
		list := `[{"processor_type":"minecraft:rule","rules":[` +
			`{"input_predicate":{"predicate_type":"minecraft:always_true"},` +
			`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
			`"output_state":"minecraft:emerald_block"}]}]`
		processed := coverageProcessorRuntime(t, list).
			applyProcessorList(coverageProcessorTemplate(), "minecraft:coverage", newLegacyRandom(1))
		if len(processed.rules) != 1 || processed.rules[0].Output == nil ||
			processed.rules[0].Output.Name != "minecraft:emerald_block" {
			t.Fatalf("裸数组 processor_list 解析失败: %+v", processed.rules)
		}
	})
	t.Run("block_age", func(t *testing.T) {
		template := &structureTemplate{
			Size:    [3]int{1, 1, 1},
			Palette: []SurfaceBlock{{Name: "minecraft:stone_bricks"}},
			Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
		}
		list := `{"processors":[{"processor_type":"minecraft:block_age","mossiness":1.0}]}`
		processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
		if got := coverageBlockNames(processed)[0]; got != "minecraft:mossy_stone_bricks" {
			t.Fatalf("block_age mossiness=1 => %s, want minecraft:mossy_stone_bricks", got)
		}
	})
	t.Run("blackstone_replace", func(t *testing.T) {
		template := &structureTemplate{
			Size:    [3]int{1, 1, 1},
			Palette: []SurfaceBlock{{Name: "minecraft:stone_bricks"}},
			Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
		}
		list := `{"processors":[{"processor_type":"minecraft:blackstone_replace"}]}`
		processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
		if got := coverageBlockNames(processed)[0]; got != "minecraft:polished_blackstone_bricks" {
			t.Fatalf("blackstone_replace => %s", got)
		}
	})
	t.Run("jigsaw_replacement", func(t *testing.T) {
		template := &structureTemplate{
			Size:    [3]int{1, 1, 1},
			Palette: []SurfaceBlock{{Name: "minecraft:jigsaw"}},
			Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0, NBT: nbtCompound{"final_state": "minecraft:oak_planks"}}},
		}
		list := `{"processors":[{"processor_type":"minecraft:jigsaw_replacement"}]}`
		processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
		if got := coverageBlockNames(processed)[0]; got != "minecraft:oak_planks" {
			t.Fatalf("jigsaw_replacement => %s", got)
		}
	})
	t.Run("lava_submerged_block", func(t *testing.T) {
		template := &structureTemplate{
			Size:    [3]int{1, 1, 1},
			Palette: []SurfaceBlock{{Name: "minecraft:stone"}},
			Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
		}
		list := `{"processors":[{"processor_type":"minecraft:lava_submerged_block"}]}`
		processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
		world := staticTemplateWorld{[3]int{0, 0, 0}: {Name: "minecraft:lava"}}
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		defer chunk.Release()
		placeTemplateWithWorld(chunk, world, processed, 0, 0, 0, rotateNone, false, newLegacyRandom(1))
		if got := chunk.BlockAt(0, 0, 0).Name; got != "minecraft:obsidian" {
			t.Fatalf("lava_submerged_block => %s, want minecraft:obsidian", got)
		}
	})
	t.Run("nop", func(t *testing.T) {
		processed := coverageProcessorRuntime(t, `{"processors":[{"processor_type":"minecraft:nop"}]}`).
			applyProcessorList(coverageProcessorTemplate(), "minecraft:coverage", newLegacyRandom(1))
		if got := strings.Join(coverageBlockNames(processed), ","); got != "minecraft:stone,minecraft:dirt" {
			t.Fatalf("nop 修改了模板: %s", got)
		}
	})
}
