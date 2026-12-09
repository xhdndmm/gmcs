// [https://github.com/xhdndmm/gmcs]
// MIT License
// Copyright (c) 2026 喜欢电脑的猫咪
package vanilla

import (
	"encoding/json"
	"testing"
)

// TestVillageJigsawMatchesVanilla 固定 1.21.11、seed=4321、plains village
// 起点 (-136,73) 的官方 JigsawLayout。基准来自官方 StructureStart NBT，
// 覆盖随机流、候选遍历、地形高度投影、包围盒扩展和 placement priority。
func TestVillageJigsawMatchesVanilla(t *testing.T) {
	data, err := loadFrom(dataFiles, DataFileName)
	if err != nil {
		t.Fatal(err)
	}
	var noiseSettings map[string]any
	if err := json.Unmarshal(data.NoiseSettings["minecraft:overworld"], &noiseSettings); err != nil {
		t.Fatal(err)
	}
	noiseSettings["aquifers_enabled"] = false
	data.NoiseSettings["minecraft:overworld"], err = json.Marshal(noiseSettings)
	if err != nil {
		t.Fatal(err)
	}
	// 参考世界关闭了群系地物，保持结构高度图与方块输出只受地形/结构影响。
	data.BiomeCarvers = nil

	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for index, set := range runtime.sets {
		for _, entry := range set.Structures {
			if entry.Name == "minecraft:village_plains" {
				setIndex = index
				break
			}
		}
		if setIndex >= 0 {
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("village_plains structure set missing")
	}

	start := runtime.buildStart(4321, setIndex, -136, 73, biomes, router)
	if start == nil {
		t.Fatal("village start missing")
	}
	if len(start.pieces) != 174 {
		t.Fatalf("village pieces=%d, want 174", len(start.pieces))
	}

	prefix := []struct {
		template string
		position [3]int
		rotation templateRotation
	}{
		{"minecraft:village/plains/town_centers/plains_fountain_01", [3]int{-2176, 71, 1168}, rotateNone},
		{"minecraft:village/plains/villagers/unemployed", [3]int{-2174, 72, 1169}, rotateNone},
		{"minecraft:village/common/iron_golem", [3]int{-2176, 72, 1174}, rotateClockwise90},
		{"minecraft:village/plains/streets/crossroad_03", [3]int{-2180, 70, 1167}, rotateCounterClockwise90},
		{"minecraft:village/plains/streets/straight_02", [3]int{-2152, 70, 1171}, rotateClockwise90},
		{"minecraft:village/plains/streets/straight_03", [3]int{-2177, 71, 1171}, rotateClockwise90},
		{"minecraft:village/plains/villagers/nitwit", [3]int{-2169, 72, 1175}, rotateNone},
		{"minecraft:village/common/animals/cat_jellie", [3]int{-2175, 72, 1170}, rotateNone},
		{"minecraft:village/common/animals/cat_ragdoll", [3]int{-2174, 72, 1175}, rotate180},
		{"minecraft:village/plains/villagers/unemployed", [3]int{-2169, 72, 1170}, rotate180},
		{"minecraft:village/plains/streets/crossroad_06", [3]int{-2170, 70, 1177}, rotateClockwise90},
		{"minecraft:village/plains/streets/crossroad_05", [3]int{-2160, 72, 1158}, rotate180},
		{"minecraft:village/plains/houses/plains_small_farm_1", [3]int{-2174, 73, 1160}, rotate180},
		{"", [3]int{-2167, 73, 1164}, rotateNone},
		{"minecraft:village/plains/streets/crossroad_04", [3]int{-2170, 69, 1172}, rotate180},
		{"", [3]int{-2169, 73, 1159}, rotate180},
		{"minecraft:village/plains/streets/crossroad_05", [3]int{-2174, 72, 1151}, rotateCounterClockwise90},
		{"minecraft:village/plains/streets/corner_01", [3]int{-2151, 70, 1179}, rotateCounterClockwise90},
		{"minecraft:village/plains/houses/plains_animal_pen_3", [3]int{-2155, 71, 1174}, rotateClockwise90},
		{"minecraft:village/plains/streets/straight_04", [3]int{-2188, 67, 1171}, rotateClockwise90},
		{"minecraft:village/plains/streets/crossroad_06", [3]int{-2174, 69, 1186}, rotateCounterClockwise90},
		{"minecraft:village/plains/terminators/terminator_02", [3]int{-2175, 70, 1179}, rotateNone},
		{"minecraft:village/plains/terminators/terminator_02", [3]int{-2169, 70, 1179}, rotate180},
		{"", [3]int{-2172, 71, 1179}, rotateClockwise90},
	}
	for index, want := range prefix {
		got := start.pieces[index]
		if got.templateName != want.template || got.position != want.position || got.rotation != want.rotation {
			t.Fatalf("piece %d: got template=%q pos=%v rotation=%d; want template=%q pos=%v rotation=%d",
				index, got.templateName, got.position, got.rotation,
				want.template, want.position, want.rotation)
		}
	}
	// 这个房屋曾把闭区间跨度误当成方块数量而多扩展一层。
	if got := start.pieces[18].size; got != [3]int{11, 6, 8} {
		t.Fatalf("animal pen size=%v, want [11 6 8]", got)
	}
	// street 模板原始高度为 2；官方 expansion hack 把它扩展到 14。
	if got := start.pieces[3].size; got != [3]int{16, 14, 16} {
		t.Fatalf("crossroad_03 size=%v, want [16 14 16]", got)
	}
}

// TestVillageFeaturePoolExecutesVanillaFeatures 验证关闭群系地物时，村庄自己的
// FeaturePoolElement 仍会按结构随机流执行。oak 四格和两格 hay 坐标来自
// villageclean2 官方区块；该测试不宣称整个 FeaturePool 已逐方块完成。
func TestVillageFeaturePoolExecutesVanillaFeatures(t *testing.T) {
	data, err := loadFrom(dataFiles, DataFileName)
	if err != nil {
		t.Fatal(err)
	}
	var noiseSettings map[string]any
	if err := json.Unmarshal(data.NoiseSettings["minecraft:overworld"], &noiseSettings); err != nil {
		t.Fatal(err)
	}
	noiseSettings["ore_veins_enabled"] = false
	data.NoiseSettings["minecraft:overworld"], err = json.Marshal(noiseSettings)
	if err != nil {
		t.Fatal(err)
	}
	data.BiomeCarvers = nil
	data.BiomeFeatures = nil

	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	router.SetFeaturesEnabled(false)
	router.SetStructuresEnabled(true)
	chunk, err := router.GenerateChunk(-136, 73)
	if err != nil {
		t.Fatal(err)
	}

	want := map[[3]int]string{
		{-2161, 72, 1176}: "minecraft:hay_block",
		{-2161, 73, 1176}: "minecraft:hay_block",
		{-2165, 72, 1175}: "minecraft:oak_log",
		{-2165, 73, 1175}: "minecraft:oak_log",
		{-2165, 74, 1175}: "minecraft:oak_log",
		{-2165, 75, 1175}: "minecraft:oak_log",
	}
	for pos, name := range want {
		if got := chunk.BlockAt(pos[0], pos[1], pos[2]).Name; got != name {
			t.Errorf("(%d,%d,%d)=%s, want %s", pos[0], pos[1], pos[2], got, name)
		}
	}
}
