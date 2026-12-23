//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

func TestGravityProcessorHeightmapTypes(t *testing.T) {
	world := staticTemplateWorld{
		[3]int{0, 64, 0}: {Name: "minecraft:stone"},
		[3]int{0, 66, 0}: {Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
		[3]int{0, 68, 0}: {Name: "minecraft:oak_leaves", Properties: map[string]string{"persistent": "false"}},
	}
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:stone"}},
		Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
	}
	cases := []struct {
		heightmap string
		wantY     int
	}{
		{"WORLD_SURFACE", 68},
		{"WORLD_SURFACE_WG", 68},
		{"MOTION_BLOCKING", 68},
		{"MOTION_BLOCKING_NO_LEAVES", 66},
		{"OCEAN_FLOOR", 64},
		{"OCEAN_FLOOR_WG", 64},
	}
	for _, tc := range cases {
		list := `{"processors":[{"processor_type":"minecraft:gravity","heightmap":"` + tc.heightmap + `","offset":0}]}`
		processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		placeTemplateWithWorld(chunk, world, processed, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
		if got := chunk.BlockAt(0, tc.wantY, 0).Name; got != "minecraft:stone" {
			chunk.Release()
			t.Fatalf("heightmap %s 落地 y=%d 方块 = %s, want minecraft:stone", tc.heightmap, tc.wantY, got)
		}
		chunk.Release()
	}
}

func TestGeneratedChunkHeightmapQuery(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	chunk.SetBlock(1, 60, 1, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(1, 63, 1, SurfaceBlock{Name: "minecraft:water"})
	chunk.SetBlock(1, 65, 1, SurfaceBlock{Name: "minecraft:oak_leaves"})
	for heightmap, want := range map[string]int{
		"WORLD_SURFACE":             65,
		"MOTION_BLOCKING":           65,
		"MOTION_BLOCKING_NO_LEAVES": 63,
		"OCEAN_FLOOR":               60,
	} {
		got, ok := chunk.HeightmapY(1, 1, heightmap)
		if !ok || got != want {
			t.Fatalf("HeightmapY(%s) = %d/%v, want %d/true", heightmap, got, ok, want)
		}
	}
	if _, ok := chunk.HeightmapY(1, 1, "UNKNOWN"); ok {
		t.Fatal("未知高度图类型应返回 false")
	}
}

// TestPlaceTemplateProcessorCapturesBlockEntityClear 验证 clear 修改器在放置
// 阶段记录清空标记，而不是继续保留模板 NBT 或静默忽略。
func TestPlaceTemplateProcessorCapturesBlockEntityClear(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:chest"}},
		Blocks: []templateBlock{{
			Pos: [3]int{0, 0, 0}, State: 0,
			NBT: nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/simple_dungeon"},
		}},
	}
	list := `{"processors":[{"processor_type":"minecraft:rule","rules":[{` +
		`"input_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
		`"output_state":"minecraft:chest",` +
		`"block_entity_modifier":{"type":"minecraft:clear"}}]}]}`
	processed := coverageProcessorRuntime(t, list).applyProcessorList(template, "minecraft:coverage", newLegacyRandom(1))
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	captured := make(map[[3]int]GeneratedBlockEntity)
	cleared := make(map[[3]int]struct{})
	chunk.captureEntities = captured
	chunk.captureClearedEntities = cleared
	placeTemplateWithSettingsMirror(chunk, chunk, processed, 0, 0, 0, rotateNone, false, false,
		newLegacyRandom(2), nil, "rigid", [3]int{}, true, nil)
	if len(captured) != 0 {
		t.Fatalf("clear 修改器仍写入了方块实体: %+v", captured)
	}
	if _, ok := cleared[[3]int{0, 0, 0}]; !ok {
		t.Fatalf("clear 修改器未记录清空标记: %+v", cleared)
	}
}

// TestMultiPaletteProcessorAppliesToSelectedPalette 验证多调色板先按种子选定
// 后再应用 processor_list，处理器结果不会在放置阶段被另一调色板覆盖。
func TestMultiPaletteProcessorAppliesToSelectedPalette(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:stone"}},
		Palettes: [][]SurfaceBlock{
			{{Name: "minecraft:stone"}},
			{{Name: "minecraft:gold_block"}},
		},
		Blocks: []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
	}
	runtime := coverageProcessorRuntime(t, `{"processors":[{"processor_type":"minecraft:rule","rules":[{`+
		`"input_predicate":{"predicate_type":"minecraft:always_true"},`+
		`"location_predicate":{"predicate_type":"minecraft:always_true"},`+
		`"output_state":"minecraft:emerald_block"}]}]}`)
	for seed := int64(0); seed < 32; seed++ {
		choice := newFeatureRandom(seed)
		idx := choice.nextIntBounded(len(template.Palettes))
		copyTemplate := *template
		copyTemplate.Palette = append([]SurfaceBlock(nil), template.Palettes[idx]...)
		copyTemplate.Palettes = nil
		copyTemplate.paletteRoll = len(template.Palettes)
		processed := runtime.applyProcessorList(&copyTemplate, "minecraft:coverage", newFeatureRandom(seed))
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		placeTemplateWithWorld(chunk, nil, processed, 0, 64, 0, rotateNone, false, newFeatureRandom(seed))
		got := chunk.BlockAt(0, 64, 0).Name
		chunk.Release()
		if got != "minecraft:emerald_block" {
			t.Fatalf("seed %d（选中调色板 %d）处理器结果被覆盖为 %s", seed, idx, got)
		}
	}
}
