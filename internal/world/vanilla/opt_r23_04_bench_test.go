package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkR2304ApplyRulesNoMatch(b *testing.B) {
	palette := []SurfaceBlock{
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:grass_block"},
		{Name: "minecraft:sandstone"},
		{Name: "minecraft:air"},
		{Name: "minecraft:oak_log"},
		{Name: "minecraft:glass"},
		{Name: "minecraft:spruce_planks"},
	}
	baseBlocks := make([]templateBlock, 512)
	for i := range baseBlocks {
		baseBlocks[i] = templateBlock{
			Pos:   [3]int{i % 8, (i / 8) % 8, i / 64},
			State: i % len(palette),
		}
	}
	rules := []encodedRule{
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:tag_match",
				Tag:           "#minecraft:base_stone_overworld",
				Probability:   0.5,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cobblestone"}`),
		},
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:block_match",
				Block:         "minecraft:stone_bricks",
				Probability:   0.3,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cracked_stone_bricks"}`),
		},
	}
	tpl := &structureTemplate{
		Palette: make([]SurfaceBlock, len(palette), len(palette)+4),
		Blocks:  make([]templateBlock, len(baseBlocks)),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tpl.Palette = append(tpl.Palette[:0], palette...)
		copy(tpl.Blocks, baseBlocks)
		rng := newLegacyRandom(int64(i) + 1)
		applyRules(tpl, rules, rng, 0)
	}
}

func BenchmarkR2304ApplyRulesMatch(b *testing.B) {
	palette := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:cobblestone"},
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:cracked_stone_bricks"},
		{Name: "minecraft:mossy_stone_bricks"},
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:grass_block"},
		{Name: "minecraft:sandstone"},
		{Name: "minecraft:air"},
	}
	baseBlocks := make([]templateBlock, 512)
	for i := range baseBlocks {
		baseBlocks[i] = templateBlock{
			Pos:   [3]int{i % 8, (i / 8) % 8, i / 64},
			State: i % len(palette),
		}
	}
	rules := []encodedRule{
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:tag_match",
				Tag:           "#minecraft:base_stone_overworld",
				Probability:   0.5,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cobblestone"}`),
		},
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:block_match",
				Block:         "minecraft:stone_bricks",
				Probability:   0.3,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cracked_stone_bricks"}`),
		},
	}
	tpl := &structureTemplate{
		Palette: make([]SurfaceBlock, len(palette), len(palette)+4),
		Blocks:  make([]templateBlock, len(baseBlocks)),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tpl.Palette = append(tpl.Palette[:0], palette...)
		copy(tpl.Blocks, baseBlocks)
		rng := newLegacyRandom(int64(i) + 1)
		applyRules(tpl, rules, rng, 0)
	}
}

func BenchmarkR2304ProcessorMatches(b *testing.B) {
	blocks := map[string]struct{}{
		"#minecraft:base_stone_overworld": {},
		"#minecraft:logs":                 {},
		"#minecraft:leaves":               {},
		"#minecraft:dirt":                 {},
		"minecraft:water":                 {},
	}
	names := []string{
		"minecraft:oak_planks",
		"minecraft:stone",
		"minecraft:oak_log",
		"minecraft:grass_block",
		"minecraft:sand",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if processorMatches(blocks, names[i%len(names)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2304SpringMatches(b *testing.B) {
	cfg := springConfiguration{
		validBlocks: map[string]struct{}{
			"#minecraft:base_stone_overworld": {},
			"#minecraft:base_stone_nether":    {},
			"minecraft:packed_ice":            {},
			"minecraft:snow_block":            {},
		},
	}
	blocks := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:netherrack"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:sand"},
		{Name: "minecraft:air"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if cfg.matches(blocks[i%len(blocks)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2304IsLeafBlock(b *testing.B) {
	names := []string{
		"minecraft:oak_leaves",
		"minecraft:spruce_leaves",
		"minecraft:azalea_leaves",
		"minecraft:flowering_azalea_leaves",
		"minecraft:stone",
		"minecraft:dirt",
		"minecraft:oak_log",
		"minecraft:air",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if isLeafBlock(names[i%len(names)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2304IsLogSurfaceName(b *testing.B) {
	names := []string{
		"minecraft:oak_log",
		"minecraft:spruce_wood",
		"minecraft:crimson_stem",
		"minecraft:warped_hyphae",
		"minecraft:stone",
		"minecraft:dirt",
		"minecraft:oak_leaves",
		"minecraft:air",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if isLogSurfaceName(names[i%len(names)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2304VegetationReplaceable(b *testing.B) {
	r := &Router{}
	blocks := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:grass_block"},
		{Name: "minecraft:deepslate"},
		{Name: "minecraft:oak_planks"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if r.vegetationReplaceable("#minecraft:base_stone_overworld", blocks[i%len(blocks)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2304IsInlineStepStructure(b *testing.B) {
	entries := []chunkStructureEntry{
		{step: 4, definition: structureDefinition{TerrainAdaptation: "minecraft:none"}},
		{step: 4, definition: structureDefinition{TerrainAdaptation: "none"}},
		{step: 4, definition: structureDefinition{TerrainAdaptation: ""}},
		{step: 4, definition: structureDefinition{TerrainAdaptation: "beard_thin"}},
		{step: 7, definition: structureDefinition{TerrainAdaptation: "minecraft:beard_box"}},
		{step: 2, definition: structureDefinition{TerrainAdaptation: "minecraft:none"}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if isInlineStepStructure(entries[i%len(entries)]) {
			hit++
		}
	}
	_ = hit
}
