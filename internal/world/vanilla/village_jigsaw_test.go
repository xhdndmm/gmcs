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
// 测试数据关闭含水层（aquifers_enabled=false），对应官方同样设置下的
// StructureStart NBT（192 个片段）；含水层开关会通过水位高度改变部分连接。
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
	if len(start.pieces) != 192 {
		t.Fatalf("village pieces=%d, want 192", len(start.pieces))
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
		{"minecraft:village/plains/streets/crossroad_06", [3]int{-2181, 62, 1161}, rotateClockwise90},
		{"minecraft:village/plains/houses/plains_medium_house_1", [3]int{-2156, 71, 1174}, rotateClockwise90},
		{"minecraft:village/plains/streets/crossroad_06", [3]int{-2147, 70, 1170}, rotateClockwise90},
		{"minecraft:village/plains/streets/crossroad_06", [3]int{-2188, 67, 1170}, rotateClockwise90},
		{"minecraft:village/plains/terminators/terminator_01", [3]int{-2176, 70, 1178}, rotateNone},
		{"minecraft:village/plains/streets/crossroad_05", [3]int{-2174, 69, 1182}, rotateNone},
		{"minecraft:village/plains/terminators/terminator_01", [3]int{-2168, 70, 1180}, rotate180},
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
	if got := start.pieces[18].size; got != [3]int{11, 8, 13} {
		t.Fatalf("medium house size=%v, want [11 8 13]", got)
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
		{-2162, 72, 1176}: "minecraft:hay_block",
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

// TestCoastalVillageTerrainAndBeard 固定配置种子 2214052144662435339 的
// 海岸村庄（起点 -34,21）。该村庄在海洋/河谷上展开，旧实现有两处问题：
//  1. terrain_matching 连接点只用 Density>0 查询高度，忽略海平面水体，
//     使街道/房屋逐级沉到水下；
//  2. 邻区地物预取生成的 prepared 快照与 region 地物重放的 plain 基础层
//     会覆盖 Beardifier 抬升后的地形，导致已抬升的村庄再次被水淹没。
//
// 这里同时锁定官方 134 个片段布局、水面高度下的街道 Y 与 Beardifier 后的陆地。
func TestCoastalVillageTerrainAndBeard(t *testing.T) {
	data, err := loadFrom(dataFiles, DataFileName)
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 2214052144662435339)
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
	start := runtime.cachedStart(2214052144662435339, setIndex, -34, 21, biomes, router)
	if start == nil {
		t.Fatal("coastal village start missing")
	}
	if len(start.pieces) != 134 {
		t.Fatalf("coastal village pieces=%d, want 134", len(start.pieces))
	}
	if got := start.pieces[0].origin; got != [3]int{-544, 62, 328} {
		t.Fatalf("coastal village start origin=%v, want [-544 62 328]", got)
	}
	// 街道片段应按 WATER_SURFACE_WG 水位投影到 y=62 附近，而不是海床高度。
	if got := start.pieces[20]; got.templateName != "minecraft:village/plains/streets/straight_04" ||
		got.origin[1] < 60 || got.origin[1] > 63 {
		t.Fatalf("coastal street piece=%s origin=%v, want straight_04 near y=62", got.templateName, got.origin)
	}

	router.SetFeaturesEnabled(false)
	router.SetStructuresEnabled(true)
	chunk, err := router.GenerateChunk(-34, 21)
	if err != nil {
		t.Fatal(err)
	}
	// Beardifier 应把海床/水面抬升成村庄陆地，而不是留下水淹方块。
	if got := chunk.BlockAt(-532, 62, 347).Name; got != "minecraft:grass_block" {
		t.Fatalf("bearded village terrain (-532,62,347)=%s, want minecraft:grass_block", got)
	}
	// terrain_matching 街道按列贴合水面高度：y=62 放路面，y=63 不应再漂一层。
	chunk19, err := router.GenerateChunk(-34, 19)
	if err != nil {
		t.Fatal(err)
	}
	if got := chunk19.BlockAt(-541, 62, 319).Name; got != "minecraft:dirt_path" {
		t.Fatalf("terrain_matching path (-541,62,319)=%s, want minecraft:dirt_path", got)
	}
	if got := chunk19.BlockAt(-541, 63, 319).Name; got != "minecraft:air" {
		t.Fatalf("terrain_matching path moved to y=63: %s", got)
	}
}
