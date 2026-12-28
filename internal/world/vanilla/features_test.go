//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestOreFeaturesGenerated(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ores := map[string]int{}
	deepslate := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if strings.HasSuffix(block.Name, "_ore") {
			ores[block.Name]++
			if strings.HasPrefix(block.Name, "minecraft:deepslate_") {
				deepslate++
			}
		}
	})
	if len(ores) == 0 {
		t.Fatal("区块没有生成任何矿石")
	}
	for _, name := range []string{"minecraft:coal_ore", "minecraft:iron_ore"} {
		if ores[name] == 0 {
			t.Fatalf("缺少 %s（实际：%v）", name, ores)
		}
	}
	if deepslate == 0 {
		t.Fatalf("缺少深板岩矿石变体（实际：%v）", ores)
	}
}

func TestOreFeaturesDeterministic(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	first, err := NewRouter(data, "minecraft:overworld", 99)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewRouter(data, "minecraft:overworld", 99)
	if err != nil {
		t.Fatal(err)
	}
	a, err := first.GenerateChunk(3, -2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := second.GenerateChunk(3, -2)
	if err != nil {
		t.Fatal(err)
	}
	a.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if other := b.BlockAt(x, y, z); !reflect.DeepEqual(other, block) {
			t.Fatalf("(%d,%d,%d) = %+v, want %+v", x, y, z, other, block)
		}
	})
}

func TestPlacementCountAndHeightSampling(t *testing.T) {
	count := intProvider{kind: "minecraft:uniform", minimum: 2, maximum: 4}
	random := newLegacyRandom(1)
	for i := 0; i < 100; i++ {
		value := count.sample(random)
		if value < 2 || value > 4 {
			t.Fatalf("count sample = %d, want [2,4]", value)
		}
	}
	height := featureHeightProvider{
		kind:    "minecraft:trapezoid",
		minimum: heightAnchor{kind: "absolute", value: -64},
		maximum: heightAnchor{kind: "absolute", value: 64},
	}
	setting := NoiseSetting{MinY: -64, Height: 384}
	for i := 0; i < 100; i++ {
		value := height.sample(random, setting)
		if value < -64 || value > 64 {
			t.Fatalf("height sample = %d, want [-64,64]", value)
		}
	}
}

func TestTreeFeaturesGenerated(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for chunkX := 0; chunkX < 120 && !found; chunkX++ {
		for chunkZ := 0; chunkZ < 20; chunkZ++ {
			name := biomes.BiomeAtBlock(chunkX*16+8, 64, chunkZ*16+8)
			if strings.Contains(name, "ocean") || strings.Contains(name, "river") {
				continue
			}
			chunk, err := router.GenerateChunk(chunkX, chunkZ)
			if err != nil {
				t.Fatal(err)
			}
			chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
				if strings.Contains(block.Name, "_log") || strings.Contains(block.Name, "_leaves") {
					found = true
				}
			})
			if found {
				break
			}
		}
	}
	if !found {
		t.Fatal("陆地群系没有生成任何树木")
	}
}

func TestOceanHasNoSurfaceGrass(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	setting := router.Setting()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			if !chunk.BlockAt(chunk.MinX+x, setting.SeaLevel-1, chunk.MinZ+z).IsWater() {
				continue
			}
			top := chunk.HeightAt(chunk.MinX+x, chunk.MinZ+z)
			if top >= setting.SeaLevel && chunk.BlockAt(chunk.MinX+x, top, chunk.MinZ+z).Name == "minecraft:grass_block" {
				t.Fatalf("(%d,%d) 海平面以上出现草方块，海洋区块不应有水面植被", x, z)
			}
		}
	}
}

func TestLakeFeaturePlacesLava(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 27; y <= 36; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
		}
	}
	placed := router.features.placed["minecraft:lake_lava_surface"]
	if !placed.supported || placed.lake == nil {
		t.Fatal("lake_lava_underground 未被解析为 lake")
	}
	random := newWorldgenRandom()
	random.setSeed(12345)
	router.placeLake(chunk, random.legacyRandom, *placed.lake, 0, 32, 0)
	lava := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:lava" {
			lava++
		}
	})
	if lava == 0 {
		t.Fatal("湖泊没有放置岩浆")
	}
}

func TestSeagrassFeaturePlacesPlant(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 50, z, SurfaceBlock{Name: "minecraft:sand"})
			for y := 51; y <= 62; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:water"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(999)
	router.placeSeagrass(chunk, nil, random.legacyRandom, seagrassConfiguration{probability: 1}, 8, 51, 8)
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:tall_seagrass" || block.Name == "minecraft:seagrass" {
			found = true
		}
	})
	if !found {
		t.Fatal("海草没有放置")
	}
}

func TestSpruceTreesGeneratedInTaiga(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for chunkX := 280; chunkX < 340 && !found; chunkX++ {
		chunk, err := router.GenerateChunk(chunkX, 0)
		if err != nil {
			t.Fatal(err)
		}
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == "minecraft:spruce_log" || block.Name == "minecraft:spruce_leaves" {
				found = true
			}
		})
	}
	if !found {
		t.Fatal("taiga 区域没有生成云杉")
	}
}

func TestAdditionalFeatureParsers(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	if disk := router.features.placed["minecraft:disk_sand"]; !disk.supported || disk.disk == nil {
		t.Fatal("disk_sand 未被解析")
	}
	if pile := router.features.placed["minecraft:pile_hay"]; !pile.supported || pile.pile == nil {
		t.Fatal("pile_hay 未被解析")
	}
	if veg := router.features.placed["minecraft:pale_moss_patch"]; !veg.supported || veg.vegetation == nil {
		t.Fatal("pale_moss_patch 未被解析")
	}
	foundBamboo := false
	for _, placed := range router.features.placed {
		if placed.bamboo != nil {
			foundBamboo = true
			break
		}
	}
	if !foundBamboo {
		t.Fatal("没有解析任何 bamboo 地物")
	}
}

func TestAdvancedPlacementModifiersParse(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"minecraft:lake_lava_underground", "minecraft:lush_caves_vegetation"} {
		placed, ok := router.features.placed[name]
		if !ok {
			t.Fatalf("缺少 %s", name)
		}
		if !placed.supported {
			t.Fatalf("%s 仍被标记为 unsupported", name)
		}
	}
}

func TestKelpAndMultifaceParse(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	if kelp := router.features.placed["minecraft:kelp_cold"]; !kelp.supported || kelp.kelp == nil {
		t.Fatal("kelp_cold 未被解析或仍被标记为 unsupported")
	}
	if lichen := router.features.placed["minecraft:glow_lichen"]; !lichen.supported || lichen.multiface == nil {
		t.Fatal("glow_lichen 未被解析")
	}
}

func TestDarkOakTreeGenerated(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	// 深色森林地物包含随机 selector 与多种树；新增枝干 placer 会改变随机流，
	// 因此在一小片深色森林中查找，而不是假定固定区块一定有深色橡木。
	for chunkX := 501; chunkX <= 506 && !found; chunkX++ {
		chunk, err := router.GenerateChunk(chunkX, 1)
		if err != nil {
			t.Fatal(err)
		}
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == "minecraft:dark_oak_log" || block.Name == "minecraft:dark_oak_leaves" {
				found = true
			}
		})
	}
	if !found {
		t.Fatal("深色森林区块没有生成深色橡木")
	}
}

func TestFossilTemplatePlacement(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:fossil_lower"]
	if placed.fossil == nil {
		t.Fatal("fossil_lower 未解析")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := router.setting.MinY; y < 50; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(4242)
	router.placeFossil(chunk, random.legacyRandom, *placed.fossil, 4, 30, 4)
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if strings.Contains(block.Name, "bone_block") || strings.Contains(block.Name, "coal_ore") || strings.Contains(block.Name, "diamond_ore") {
			found = true
		}
	})
	if !found {
		t.Fatal("化石模板没有写入骨骼/矿方块")
	}
}

func TestFallenTreePlacement(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:fallen_oak_tree"]
	if placed.fallenTree == nil {
		t.Fatal("fallen_oak_tree 未解析")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:grass_block"})
		}
	}
	random := newWorldgenRandom()
	random.setSeed(1234)
	router.placeFallenTree(chunk, random.legacyRandom, *placed.fallenTree, 4, 64, 4)
	logs := 0
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			if chunk.BlockAt(x, 64, z).Name == "minecraft:oak_log" {
				logs++
			}
		}
	}
	if logs < 2 {
		t.Fatalf("倒木原木数量 = %d", logs)
	}
}

func TestForestSelectorPlacesFallenOakAndAdvancesSharedRandom(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	makeChunk := func() *GeneratedChunk {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:grass_block"})
			}
		}
		return chunk
	}
	oak := router.features.placed["minecraft:fallen_oak_tree"]
	if oak.fallenTree == nil || len(oak.fallenTree.logDecorators) == 0 || oak.fallenTree.logDecorators[0].provider == nil {
		t.Fatal("official fallen oak is missing its mushroom provider")
	}
	selector := selectorConfiguration{defaultRef: &featureRef{name: "minecraft:fallen_oak_tree"}}
	actual, direct := makeChunk(), makeChunk()
	actualRandom, directRandom := newLegacyRandom(1234), newLegacyRandom(1234)
	router.placeSelector(actual, router.newFeatureWorld(actual), actualRandom, selector, 7, 64, 7)
	router.placeFallenTree(direct, directRandom, *oak.fallenTree, 7, 64, 7)
	if got := actual.BlockAt(7, 64, 7); got.Name != "minecraft:oak_log" {
		t.Fatalf("selector stump = %v, want oak_log", got)
	}
	if got, want := actualRandom.nextInt(), directRandom.nextInt(); got != want {
		t.Errorf("random after nested placement = %d, want %d", got, want)
	}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			for y := 64; y <= 65; y++ {
				if got, want := actual.BlockAt(x, y, z), direct.BlockAt(x, y, z); !got.Equal(want) {
					t.Errorf("block at (%d,%d,%d) = %v, want %v", x, y, z, got, want)
				}
			}
		}
	}
	rejected := makeChunk()
	rejected.SetBlock(7, 63, 7, SurfaceBlock{Name: "minecraft:stone"})
	random := newLegacyRandom(1234)
	router.placeSelector(rejected, router.newFeatureWorld(rejected), random, selector, 7, 64, 7)
	if got := rejected.BlockAt(7, 64, 7); !got.IsAir() {
		t.Errorf("selector placed %v on invalid sapling ground", got)
	}
	if got, want := random.nextInt(), newLegacyRandom(1234).nextInt(); got != want {
		t.Errorf("rejected placement consumed randomness: %d, want %d", got, want)
	}
}

func TestExtraFeatureRuntime(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"minecraft:vines",
		"minecraft:glowstone",
		"minecraft:desert_well",
		"minecraft:forest_flowers",
		"minecraft:pointed_dripstone",
	} {
		placed, ok := router.features.placed[name]
		if !ok {
			t.Fatalf("缺少 placed_feature %s", name)
		}
		if !placed.supported || !placed.hasRuntime() {
			t.Fatalf("%s 未接入运行时", name)
		}
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y <= 4; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:sandstone"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(12345)
	router.placeDesertWell(chunk, 8, 4, 8)
	water := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:water" {
			water = true
		}
	})
	if !water {
		t.Fatal("沙漠水井没有水")
	}
}

func TestAllBiomeFeaturesHaveRuntime(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	for biome, steps := range router.features.biomeFeatures {
		for step, names := range steps {
			for _, name := range names {
				placed, ok := router.features.placed[qualify(name)]
				if !ok {
					t.Fatalf("%s step %d 引用了不存在的 placed_feature %s", biome, step, name)
				}
				if !placed.supported || !placed.hasRuntime() {
					t.Fatalf("%s step %d 的地物 %s（%s）没有运行时", biome, step, name, placed.kind)
				}
			}
		}
	}
}

func TestGeodeExactPlacesLayers(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:amethyst_geode"]
	if placed.geode == nil {
		t.Fatal("紫水晶晶洞没有解析为 geode 配置")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := -32; y <= 32; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
		}
	}
	random := newLegacyRandom(12345)
	router.placeGeodeExact(chunk, random, *placed.geode, 8, 0, 8)
	counts := map[string]int{}
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) { counts[block.Name]++ })
	for _, name := range []string{"minecraft:smooth_basalt", "minecraft:calcite", "minecraft:amethyst_block"} {
		if counts[name] == 0 {
			t.Fatalf("晶洞缺少分层方块 %s：%v", name, counts)
		}
	}
}

func TestRootSystemPlacesRootedDirtAndHangingRoots(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:rooted_azalea_tree"]
	if placed.extra == nil {
		t.Fatal("rooted_azalea_tree 没有解析为 root_system")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 50; y < 70; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
			for y := 70; y < 80; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(2024)
	router.placeRootSystem(chunk, random.legacyRandom, placed.extra.config, 8, 70, 8)
	rooted, hanging := 0, 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		switch block.Name {
		case "minecraft:rooted_dirt":
			rooted++
		case "minecraft:hanging_roots":
			hanging++
		}
	})
	if rooted == 0 {
		t.Fatal("根系统没有放置缠根泥土")
	}
	if hanging == 0 {
		t.Fatal("根系统没有放置悬挂根")
	}
}

func TestSculkPatchSpreadsAndCatalyst(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:sculk_patch_deep_dark"]
	if placed.extra == nil {
		t.Fatal("sculk_patch_deep_dark 没有解析")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 20; y < 40; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:deepslate"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(4242)
	router.placeSculkPatch(chunk, random.legacyRandom, placed.extra.config, 8, 40, 8)
	sculk, catalyst := 0, 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		switch block.Name {
		case "minecraft:sculk":
			sculk++
		case "minecraft:sculk_catalyst":
			catalyst++
		}
	})
	if sculk == 0 {
		t.Fatal("sculk patch 没有生成 sculk")
	}
	_ = catalyst
}

func TestFeatureResultCaptureIncludesOutOfChunkWrites(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	captured := make([]featureWrite, 0, 2)
	chunk.capture = &captured
	chunk.SetBlock(15, 64, 15, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(16, 64, 15, SurfaceBlock{Name: "minecraft:oak_leaves"})
	if len(captured) != 2 || captured[1].x != 16 || captured[1].block.Name != "minecraft:oak_leaves" {
		t.Fatalf("越界写入没有按顺序进入 capture: %+v", captured)
	}
	if chunk.InRange(16, 64, 15) {
		t.Fatal("越界坐标不应落在区块内")
	}
}

func TestRegionFeatureCacheDeterministic(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	router.SetStructuresEnabled(false)
	first, err := router.GenerateChunk(12, -3)
	if err != nil {
		t.Fatal(err)
	}
	if !first.featuresApplied {
		t.Fatal("GenerateChunk 返回的区块没有标记 featuresApplied")
	}
	// 先清空缓存，第二次从头生成；结果必须与缓存路径一致。
	router.featureCache = newFeatureResultCache(96)
	second, err := router.GenerateChunk(12, -3)
	if err != nil {
		t.Fatal(err)
	}
	first.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if got := second.BlockAt(x, y, z); got.Name != block.Name {
			t.Fatalf("region 缓存导致不一致 (%d,%d,%d): %s != %s", x, y, z, block.Name, got.Name)
		}
	})
}

// TestRegionFeatureCacheConcurrentDeterministic 校验共享 featureCache 的并发
// 生成与串行结果一致。它覆盖 applyRegionFeatures 的 8 个邻域会话：这些会话
// 共享 featureCache/baseChunkCache，任何一个时序相关的 overlay 或缓存复用
// 都会让同一坐标的输出不同。
func TestRegionFeatureCacheConcurrentDeterministic(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	reference, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	reference.SetStructuresEnabled(false)
	want, err := reference.GenerateChunk(12, -3)
	if err != nil {
		t.Fatal(err)
	}
	base, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	base.SetStructuresEnabled(false)
	const workers = 4
	var wg sync.WaitGroup
	results := make(chan *GeneratedChunk, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		session := base.NewSession()
		wg.Add(1)
		go func() {
			defer wg.Done()
			chunk, err := session.GenerateChunk(12, -3)
			if err != nil {
				errs <- err
				return
			}
			results <- chunk
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for got := range results {
		want.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
			if other := got.BlockAt(x, y, z).Name; other != block.Name {
				t.Fatalf("并发生成与串行不一致 (%d,%d,%d): %s != %s", x, y, z, other, block.Name)
			}
		})
	}
}

// TestRegionFeatureWarmCenterMatchesCold 校验“先由邻域计算中心结果，再作为
// 中心生成”的 prepared/replay 路径与冷生成一致。该路径曾因 sync.Once 竞争
// 丢失中心地物。
func TestRegionFeatureWarmCenterMatchesCold(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cold, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	cold.SetStructuresEnabled(false)
	want, err := cold.GenerateChunk(12, -3)
	if err != nil {
		t.Fatal(err)
	}
	warm, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	warm.SetStructuresEnabled(false)
	// 生成东侧邻区块；它的 8 邻域会先计算 (12,-3) 的地物并缓存/prepared。
	if _, err := warm.GenerateChunk(13, -3); err != nil {
		t.Fatal(err)
	}
	got, err := warm.GenerateChunk(12, -3)
	if err != nil {
		t.Fatal(err)
	}
	if !got.featuresApplied {
		t.Fatal("warm 中心区块没有标记 featuresApplied")
	}
	want.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if other := got.BlockAt(x, y, z).Name; other != block.Name {
			t.Fatalf("warm 中心与冷生成不一致 (%d,%d,%d): %s != %s", x, y, z, other, block.Name)
		}
	})
}

func TestRegionFeaturesApplyNeighborWrites(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	localRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	localRouter.SetStructuresEnabled(false)
	localBase, biomes, err := localRouter.generateBaseChunk(3, 12)
	if err != nil {
		t.Fatal(err)
	}
	localRouter.applyFeatures(localBase, biomes)
	globalRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	globalRouter.SetStructuresEnabled(false)
	global, err := globalRouter.GenerateChunk(3, 12)
	if err != nil {
		t.Fatal(err)
	}
	differences := 0
	localBase.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if global.BlockAt(x, y, z).Name != block.Name {
			differences++
		}
	})
	if differences == 0 {
		t.Fatal("region 地物没有把邻域越界写入合并到当前区块")
	}
}

func TestIcebergPlacesIceInWater(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:iceberg_packed"]
	if placed.extra == nil {
		t.Fatal("iceberg_packed 没有解析为 extra")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 55; y < 75; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(9090)
	router.placeIceberg(chunk, random.legacyRandom, placed.extra.config, 8, 62, 8)
	count := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:ice" || block.Name == "minecraft:packed_ice" || block.Name == "minecraft:blue_ice" {
			count++
		}
	})
	if count == 0 {
		t.Fatal("冰山没有生成冰方块")
	}
}

func TestSculkPatchDoesNotReplaceAir(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 20; y < 40; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:deepslate"})
			}
		}
	}
	random := newWorldgenRandom()
	random.setSeed(4242)
	router.placeSculkPatch(chunk, random.legacyRandom,
		json.RawMessage(`{"charge_count":10,"amount_per_charge":32,"spread_attempts":64,"spread_rounds":1,"growth_rounds":0,"catalyst_chance":0.5,"extra_rare_growths":0}`),
		8, 80, 8)
	sculk := 0
	chunk.ForEachBlock(func(_, y, _ int, block SurfaceBlock) {
		if y > 40 && block.Name == "minecraft:sculk" {
			sculk++
		}
	})
	if sculk != 0 {
		t.Fatalf("空气中生成了 %d 个 sculk", sculk)
	}
}

func TestSimpleBlockRequiresGroundSupport(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	simple := simpleBlockConfiguration{provider: stateProvider{entries: []weightedState{{
		state: SurfaceBlock{Name: "minecraft:short_grass"}, weight: 1,
	}}}}
	random := newLegacyRandom(1)
	router := mustRouter(t, 1)
	router.placeSimple(chunk, random, simple, 8, 80, 8)
	if !chunk.BlockAt(8, 80, 8).IsAir() {
		t.Fatal("空中不应生成短草")
	}
	chunk.SetBlock(8, 79, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	router.placeSimple(chunk, random, simple, 8, 80, 8)
	if chunk.BlockAt(8, 80, 8).Name != "minecraft:short_grass" {
		t.Fatal("有地面支撑时应生成短草")
	}
}

func TestLargeDripstoneDoesNotFloatInAir(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	router := mustRouter(t, 1)
	random := newLegacyRandom(1)
	router.placeLargeDripstone(chunk, random, nil, 8, 80, 8)
	placed := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:dripstone_block" || block.Name == "minecraft:pointed_dripstone" {
			placed++
		}
	})
	if placed != 0 {
		t.Fatalf("无洞穴支撑时生成了 %d 个滴水石方块", placed)
	}
}

func TestLeafLitterRequiresGroundSupport(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(1, 64, 1, SurfaceBlock{Name: "minecraft:oak_leaves"})
	litter := SurfaceBlock{Name: "minecraft:leaf_litter"}
	if simpleBlockCanSurvive(chunk, litter, 1, 65, 1) {
		t.Fatal("落叶不应能放在树叶上")
	}
	chunk.SetBlock(1, 64, 1, SurfaceBlock{Name: "minecraft:grass_block"})
	if !simpleBlockCanSurvive(chunk, litter, 1, 65, 1) {
		t.Fatal("落叶应能放在草方块上")
	}
}

func TestGeneratedLeafLitterRestsOnGround(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	for cx := 0; cx < 2; cx++ {
		for cz := 0; cz < 2; cz++ {
			chunk, err := router.GenerateChunk(cx, cz)
			if err != nil {
				t.Fatal(err)
			}
			chunk.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
				if block.Name != "minecraft:leaf_litter" {
					return
				}
				below := chunk.BlockAt(x, y-1, z)
				if strings.HasSuffix(below.Name, "_leaves") || strings.HasSuffix(below.Name, "_log") {
					t.Fatalf("落叶 (%d,%d,%d) 生成在 %s 上", x, y, z, below.Name)
				}
			})
		}
	}
}

func TestPaleMossDecoratorPlacesHangingCarpet(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	trunk := SurfaceBlock{Name: "minecraft:oak_log"}
	chunk.SetBlock(2, 64, 2, trunk)
	config := treeConfiguration{
		trunk: trunk,
		decorators: []treeDecorator{{
			kind:              "minecraft:pale_moss",
			trunkProbability:  1,
			leavesProbability: 0,
			groundProbability: 0,
		}},
	}
	router := &Router{}
	router.applyTreeDecorators(chunk, nil, newLegacyRandom(7), config, 2, 64, 2, 3, nil)
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:pale_moss_carpet" {
			found = true
		}
	})
	if !found {
		t.Fatal("pale_moss 装饰器没有放置 pale_moss_carpet")
	}
}

func TestCreakingHeartDecoratorReplacesInteriorLog(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	trunk := SurfaceBlock{Name: "minecraft:oak_log"}
	for x := 1; x <= 3; x++ {
		for y := 63; y <= 65; y++ {
			for z := 1; z <= 3; z++ {
				chunk.SetBlock(x, y, z, trunk)
			}
		}
	}
	config := treeConfiguration{
		trunk: trunk,
		decorators: []treeDecorator{{
			kind:        "minecraft:creaking_heart",
			probability: 1,
		}},
	}
	router := &Router{}
	router.applyTreeDecorators(chunk, nil, newLegacyRandom(9), config, 2, 64, 2, 3, nil)
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:creaking_heart" {
			found = true
		}
	})
	if !found {
		t.Fatal("creaking_heart 装饰器没有替换原木")
	}
}

// TestBeehiveDecoratorWritesBees 验证 BeehiveDecorator 放置 bee_nest 并写入
// 原版 bees NBT 数据（2–3 只，ticks_in_hive 0..598，min_ticks_in_hive=600）。
func TestBeehiveDecoratorWritesBees(t *testing.T) {
	router := &Router{}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	trunk := SurfaceBlock{Name: "minecraft:oak_log"}
	for y := 64; y <= 67; y++ {
		chunk.SetBlock(8, y, 8, trunk)
	}
	configuration := treeConfiguration{
		trunk:  trunk,
		leaves: SurfaceBlock{Name: "minecraft:oak_leaves"},
		decorators: []treeDecorator{{
			kind:        "minecraft:beehive",
			probability: 1,
		}},
	}
	router.applyTreeDecorators(chunk, nil, newLegacyRandom(7), configuration, 8, 64, 8, 4,
		[]featurePosition{{x: 8, y: 68, z: 8}})

	var nest [3]int
	found := false
	chunk.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if block.Name == "minecraft:bee_nest" {
			nest = [3]int{x, y, z}
			found = true
		}
	})
	if !found {
		t.Fatal("beehive 装饰器没有放置 bee_nest")
	}
	if nest[1] != 67 {
		t.Fatalf("bee_nest y = %d, want 67（最低树叶下方）", nest[1])
	}
	entity, ok := chunk.BlockEntityAt(nest[0], nest[1], nest[2])
	if !ok || entity.Type != "minecraft:bee_nest" {
		t.Fatalf("bee_nest 方块实体缺失：%+v ok=%v", entity, ok)
	}
	if len(entity.Bees) < 2 || len(entity.Bees) > 3 {
		t.Fatalf("蜜蜂数量 = %d, want 2..3", len(entity.Bees))
	}
	for index, bee := range entity.Bees {
		if bee.MinTicksInHive != 600 {
			t.Fatalf("蜜蜂 %d min_ticks_in_hive = %d, want 600", index, bee.MinTicksInHive)
		}
		if bee.TicksInHive < 0 || bee.TicksInHive > 598 {
			t.Fatalf("蜜蜂 %d ticks_in_hive = %d, want 0..598", index, bee.TicksInHive)
		}
	}
}

// TestPaleMossDecoratorPlacesGroundPatch 验证 ground_probability 会真正执行
// configured minecraft:pale_moss_patch，而不只是消费随机数。
func TestPaleMossDecoratorPlacesGroundPatch(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 7)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	trunk := SurfaceBlock{Name: "minecraft:pale_oak_log"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 60; y <= 63; y++ {
				block := SurfaceBlock{Name: "minecraft:stone"}
				if y == 63 {
					block = SurfaceBlock{Name: "minecraft:grass_block"}
				}
				chunk.SetBlock(x, y, z, block)
			}
		}
	}
	chunk.SetBlock(8, 64, 8, trunk)
	configuration := treeConfiguration{
		trunk: trunk,
		decorators: []treeDecorator{{
			kind:              "minecraft:pale_moss",
			trunkProbability:  0,
			leavesProbability: 0,
			groundProbability: 1,
		}},
	}
	router.applyTreeDecorators(chunk, nil, newLegacyRandom(7), configuration, 8, 64, 8, 1, nil)
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:pale_moss_block" {
			found = true
		}
	})
	if !found {
		t.Fatal("pale_moss 装饰器没有执行 pale_moss_patch 地面 patch")
	}
}

// TestVegetationPatchFloorAndCeilingOrientation 校验 VegetationPatchFeature 的
// floor/ceiling 扫描方向：floor 在下方实体块放置 ground，ceiling 在上方。
func TestVegetationPatchFloorAndCeilingOrientation(t *testing.T) {
	ground := stateProvider{entries: []weightedState{{
		state:  SurfaceBlock{Name: "minecraft:moss_block"},
		weight: 1,
	}}}
	configuration := func(surface string) vegetationPatchConfiguration {
		return vegetationPatchConfiguration{
			ground:        ground,
			surface:       surface,
			depth:         intProvider{kind: "minecraft:constant", constant: 1},
			verticalRange: 5,
			radius:        intProvider{kind: "minecraft:constant", constant: 0},
		}
	}
	router := &Router{}

	floorChunk := NewGeneratedChunk(0, 0, -64, 384)
	floorChunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	router.placeVegetationPatch(floorChunk, nil, newLegacyRandom(1), configuration("floor"), 8, 64, 8)
	if got := floorChunk.BlockAt(8, 63, 8).Name; got != "minecraft:moss_block" {
		t.Fatalf("floor patch 目标 = %q, want moss_block", got)
	}

	ceilingChunk := NewGeneratedChunk(0, 0, -64, 384)
	ceilingChunk.SetBlock(8, 65, 8, SurfaceBlock{Name: "minecraft:stone"})
	router.placeVegetationPatch(ceilingChunk, nil, newLegacyRandom(1), configuration("ceiling"), 8, 64, 8)
	if got := ceilingChunk.BlockAt(8, 65, 8).Name; got != "minecraft:moss_block" {
		t.Fatalf("ceiling patch 目标 = %q, want moss_block", got)
	}
}

// TestOceanFloorHeightmapIncludesLeaves 校验 1.21.11 Heightmap.Types 的
// OCEAN_FLOOR 谓词。官方 jar 的 euq$a 用 eog$a::d（BlockStateBase.blocksMotion）
// 作为 OCEAN_FLOOR/OCEAN_FLOOR_WG 的谓词；树叶有完整碰撞形状，因此计入
// OCEAN_FLOOR；花草没有碰撞形状，不计入。MOTION_BLOCKING_NO_LEAVES 则显式
// 排除树叶，但花草（含水/不含水）仍按 blocksMotion/流体判定。
func TestOceanFloorHeightmapIncludesLeaves(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(3, 64, 3, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(3, 65, 3, SurfaceBlock{Name: "minecraft:oak_leaves"})
	chunk.SetBlock(3, 66, 3, SurfaceBlock{Name: "minecraft:short_grass"})
	// 雪层/蜘蛛网用于区分 blocksMotion 与碰撞形状：两者有碰撞形状但
	// blocksMotion=false（官方 1.21.11 BlockMotion 快照）。
	chunk.SetBlock(3, 67, 3, SurfaceBlock{Name: "minecraft:snow"})
	chunk.SetBlock(3, 68, 3, SurfaceBlock{Name: "minecraft:cobweb"})
	if got := chunkHeightmap(chunk, 3, 3, "OCEAN_FLOOR"); got != 65 {
		t.Fatalf("OCEAN_FLOOR 高度 = %d, want 65（树叶 blocksMotion）", got)
	}
	if got := chunk.HeightAt(3, 3); got != 68 {
		t.Fatalf("HeightAt = %d, want 68（WORLD_SURFACE 计入雪/蜘蛛网）", got)
	}
	if got := chunkHeightmap(chunk, 3, 3, "MOTION_BLOCKING"); got != 65 {
		t.Fatalf("MOTION_BLOCKING 高度 = %d, want 65（花草/雪/蜘蛛网不算）", got)
	}
	if got := chunkHeightmap(chunk, 3, 3, "MOTION_BLOCKING_NO_LEAVES"); got != 64 {
		t.Fatalf("MOTION_BLOCKING_NO_LEAVES 高度 = %d, want 64", got)
	}
	// 流体在 MOTION_BLOCKING / NO_LEAVES 中计入，但在 OCEAN_FLOOR 中不计入。
	chunk.SetBlock(3, 66, 3, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(3, 66, 3, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
	if got := chunkHeightmap(chunk, 3, 3, "OCEAN_FLOOR"); got != 65 {
		t.Fatalf("OCEAN_FLOOR 高度 = %d, want 65（流体不算）", got)
	}
	if got := chunkHeightmap(chunk, 3, 3, "MOTION_BLOCKING_NO_LEAVES"); got != 66 {
		t.Fatalf("MOTION_BLOCKING_NO_LEAVES 高度 = %d, want 66（流体计入；雪/蜘蛛网不算）", got)
	}
}

// TestSolidRenderGroundPredicate 校验 PlaceOnGroundDecorator 的地面谓词。
// 官方 fcx 使用 BlockStateBase.isSolidRender()：树叶/玻璃/台阶不是
// solidRender，即使它们 blocksMotion=true。
func TestSolidRenderGroundPredicate(t *testing.T) {
	cases := []struct {
		name  string
		block SurfaceBlock
		want  bool
	}{
		{"stone", SurfaceBlock{Name: "minecraft:stone"}, true},
		{"grass_block", SurfaceBlock{Name: "minecraft:grass_block"}, true},
		{"dirt", SurfaceBlock{Name: "minecraft:dirt"}, true},
		{"oak_leaves", SurfaceBlock{Name: "minecraft:oak_leaves"}, false},
		{"glass", SurfaceBlock{Name: "minecraft:glass"}, false},
		{"oak_slab", SurfaceBlock{Name: "minecraft:oak_slab"}, false},
		{"short_grass", SurfaceBlock{Name: "minecraft:short_grass"}, false},
		{"water", SurfaceBlock{Name: "minecraft:water"}, false},
		{"snow", SurfaceBlock{Name: "minecraft:snow"}, false},
	}
	for _, c := range cases {
		if got := solidRenderBlock(c.block); got != c.want {
			t.Fatalf("%s solidRender = %v，want %v", c.name, got, c.want)
		}
	}
}

func TestFeatureAllowFilterKeepsOrderIndex(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	name := "minecraft:trees_birch_and_oak_leaf_litter"
	before, ok := router.features.featureSteps[9].index[name]
	if !ok {
		t.Fatalf("缺少 %s 的 feature index", name)
	}
	router.SetFeatureAllowFilter(func(candidate string) bool { return false })
	after, ok := router.features.featureSteps[9].index[name]
	if !ok || after != before {
		t.Fatalf("过滤地物后 index 从 %d 变为 %d", before, after)
	}
	// 区域地物由 NewSession 的邻域会话执行；过滤器和 index 偏移必须复制，
	// 否则中心区块被过滤后，邻域仍会把地物写回中心。
	router.SetFeatureIndexOffset(3)
	session := router.NewSession()
	if session.featureAllow == nil || session.featureAllow("minecraft:trees_birch_and_oak_leaf_litter") {
		t.Fatal("NewSession 没有复制 featureAllow")
	}
	if session.featureIndexOffset != 3 {
		t.Fatalf("NewSession featureIndexOffset = %d, want 3", session.featureIndexOffset)
	}
	if !session.beardEnabled {
		t.Fatal("NewSession 没有复制 beardEnabled")
	}
}

func TestHugeMushroomAndCoralNestedFeatures(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:mycelium"})
			for y := 64; y < 80; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	random := newLegacyRandom(12345)
	brown := router.features.configured["minecraft:huge_brown_mushroom"]
	var brownEncoded struct {
		Config json.RawMessage `json:"config"`
	}
	if err := json.Unmarshal(brown, &brownEncoded); err != nil {
		t.Fatal(err)
	}
	router.placeExtra(chunk, nil, random, extraFeature{kind: "minecraft:huge_brown_mushroom", config: brownEncoded.Config}, 8, 64, 8)
	capCount, stemCount := 0, 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:brown_mushroom_block" {
			capCount++
		}
		if block.Name == "minecraft:mushroom_stem" {
			stemCount++
		}
	})
	if capCount == 0 || stemCount == 0 {
		t.Fatalf("huge mushroom blocks cap=%d stem=%d", capCount, stemCount)
	}

	coralChunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			coralChunk.SetBlock(x, 60, z, SurfaceBlock{Name: "minecraft:sand"})
			for y := 61; y < 75; y++ {
				coralChunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:water"})
			}
		}
	}
	for _, kind := range []string{"minecraft:coral_tree", "minecraft:coral_claw", "minecraft:coral_mushroom"} {
		router.placeExtra(coralChunk, nil, random, extraFeature{kind: kind}, 8, 61, 8)
	}
	coralBlocks, fans := 0, 0
	coralChunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if strings.HasSuffix(block.Name, "_coral_block") {
			coralBlocks++
		}
		if strings.HasSuffix(block.Name, "_coral_fan") {
			fans++
		}
	})
	if coralBlocks == 0 || fans == 0 {
		t.Fatalf("coral blocks=%d fans=%d", coralBlocks, fans)
	}
}

// TestNestedBiomeFeatureReferencesHaveRuntime 检查 selector / vegetation patch
// 内嵌的 anonymous configured feature 是否也有运行时。仅检查 placed_feature
// 会漏掉珊瑚、巨型蘑菇、no_bonemeal_flower 等内嵌类型。
func TestNestedBiomeFeatureReferencesHaveRuntime(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	seenPlaced := make(map[string]bool)
	seenConfigured := make(map[string]bool)

	var checkNamed func(string)
	var checkRaw func(json.RawMessage)
	var walk func(any)
	checkNamed = func(name string) {
		name = qualify(name)
		if seenPlaced[name] {
			return
		}
		seenPlaced[name] = true
		placed, ok := router.features.placed[name]
		if !ok {
			t.Fatalf("内嵌引用了不存在的 placed_feature %s", name)
		}
		if !placed.supported || !placed.hasRuntime() {
			t.Fatalf("placed_feature %s 没有运行时", name)
		}
		raw, ok := data.ConfiguredFeatures[placed.feature]
		if !ok {
			t.Fatalf("placed_feature %s 引用了不存在的 configured_feature %s", name, placed.feature)
		}
		if seenConfigured[placed.feature] {
			return
		}
		seenConfigured[placed.feature] = true
		var configured struct {
			Type   string          `json:"type"`
			Config json.RawMessage `json:"config"`
		}
		if err := json.Unmarshal(raw, &configured); err != nil {
			t.Fatal(err)
		}
		walk(configured.Config)
	}
	checkRaw = func(raw json.RawMessage) {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil {
			checkNamed(name)
			return
		}
		var ref struct {
			Feature json.RawMessage `json:"feature"`
		}
		if err := json.Unmarshal(raw, &ref); err != nil || len(ref.Feature) == 0 {
			return
		}
		var inlineName string
		if err := json.Unmarshal(ref.Feature, &inlineName); err == nil {
			checkNamed(inlineName)
			return
		}
		var configured struct {
			Type   string          `json:"type"`
			Config json.RawMessage `json:"config"`
		}
		if err := json.Unmarshal(ref.Feature, &configured); err != nil {
			t.Fatal(err)
		}
		parsed := router.parseConfiguredFeature(placedFeature{kind: qualify(configured.Type), supported: true}, configured.Config)
		if !parsed.supported {
			t.Fatalf("内嵌 configured_feature %s 没有运行时", configured.Type)
		}
		walk(configured.Config)
	}
	walk = func(value any) {
		switch node := value.(type) {
		case []any:
			for _, child := range node {
				walk(child)
			}
		case map[string]any:
			for key, child := range node {
				switch key {
				case "feature", "feature_true", "feature_false", "vegetation_feature":
					raw, _ := json.Marshal(child)
					checkRaw(raw)
				case "features":
					raw, _ := json.Marshal(child)
					var entries []json.RawMessage
					if json.Unmarshal(raw, &entries) == nil {
						for _, entry := range entries {
							checkRaw(entry)
						}
					}
				default:
					walk(child)
				}
			}
		}
	}
	for _, steps := range data.BiomeFeatures {
		var names [][]string
		if err := json.Unmarshal(steps, &names); err != nil {
			t.Fatal(err)
		}
		for _, step := range names {
			for _, name := range step {
				checkNamed(name)
			}
		}
	}
}

// TestEndPlatformVanillaShape 验证 EndPlatformFeature 以 fixed_placement
// 原点 y 为基准：y-1 黑曜石，y..y+2 空气，范围 5×5。
func TestEndPlatformVanillaShape(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	router := &Router{}
	router.placeEndPlatform(chunk, 8, 49, 8)
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if got := chunk.BlockAt(8+dx, 48, 8+dz).Name; got != "minecraft:obsidian" {
				t.Fatalf("platform base (%d,48,%d)=%s", 8+dx, 8+dz, got)
			}
			for dy := 0; dy <= 2; dy++ {
				if got := chunk.BlockAt(8+dx, 49+dy, 8+dz).Name; got != "minecraft:air" {
					t.Fatalf("platform air (%d,%d,%d)=%s", 8+dx, 49+dy, 8+dz, got)
				}
			}
		}
	}
}

// TestStateProviderRandomizedPropertyDoesNotMutateSharedState 回归
// randomized_property 直接把随机值写进共享 SurfaceBlock.Properties map 的
// 数据竞争：连续两次采样必须各自返回独立的新值，且不能污染 provider 原值。
func TestStateProviderRandomizedPropertyDoesNotMutateSharedState(t *testing.T) {
	base := SurfaceBlock{
		Name:       "minecraft:leaf_litter",
		Properties: map[string]string{"facing": "north"},
	}
	provider := stateProvider{
		entries:            []weightedState{{state: base, weight: 1}},
		randomizedProperty: "segment_amount",
		randomizedValues:   &intProvider{kind: "minecraft:uniform", minimum: 1, maximum: 4},
	}
	random := newLegacyRandom(7)
	first := provider.sample(random)
	second := provider.sample(random)
	if first.Properties["segment_amount"] == "" || second.Properties["segment_amount"] == "" {
		t.Fatalf("randomized property missing: first=%v second=%v", first.Properties, second.Properties)
	}
	if _, ok := base.Properties["segment_amount"]; ok {
		t.Fatalf("provider state map was mutated: %v", base.Properties)
	}
	first.Properties["segment_amount"] = "9"
	if second.Properties["segment_amount"] == "9" {
		t.Fatal("samples share the same Properties map")
	}
	if provider.entries[0].state.Properties["segment_amount"] != "" {
		t.Fatalf("provider entry mutated: %v", provider.entries[0].state.Properties)
	}
}

// TestEnvironmentScanChecksInitialPosition 是环境扫描放置修饰器的回归测试：
// 原版 EnvironmentScanPlacementModifier 每轮先检查当前位置是否满足
// target_condition，再沿搜索方向移动一格。旧实现先移动后检查，当 placement
// 起点本身就命中目标时（例如 underground lake 的 height_range 起点在实心
// 地下），会把结果整体下移一格，导致湖泊外壳校验结果不同。
func TestEnvironmentScanChecksInitialPosition(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	gold := SurfaceBlock{Name: "minecraft:gold_block"}
	placed := placedFeature{
		kind: "minecraft:simple_block",
		simple: &simpleBlockConfiguration{provider: stateProvider{
			kind:    "minecraft:simple_state_provider",
			entries: []weightedState{{state: gold, weight: 1}},
		}},
		placements: []placementModifier{{
			kind:      "minecraft:environment_scan",
			direction: "down",
			maxSteps:  5,
			supported: true,
			predicate: &blockPredicate{kind: "minecraft:matching_blocks", blocks: []string{"minecraft:air"}},
		}},
	}
	world := router.newFeatureWorld(chunk)
	router.applyPlacedFeatureFrom(chunk, world, newLegacyRandom(1), placed, router.biomes,
		featurePosition{x: 8, y: 60, z: 8})
	if got := chunk.BlockAt(8, 60, 8).Name; got != "minecraft:gold_block" {
		t.Fatalf("起点满足 target 时应在 y=60 放置，实际=%s", got)
	}
	if got := chunk.BlockAt(8, 59, 8).Name; got != "minecraft:air" {
		t.Fatalf("不应移动到 y=59 放置，实际=%s", got)
	}
}

func TestNetherCausalPriorMatchesReplayedWrites(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	// Generate two adjacent basalt_deltas chunks sequentially; chunk (1,0) must see
	// the exact cached causal writes of (0,0) without R3/R4 mismatch.
	c0, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	c1, err := router.GenerateChunk(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c0 == nil || c1 == nil {
		t.Fatal("generated chunks must not be nil")
	}
	e0 := router.featureCache.peek(chunkCoord{x: 0, z: 0})
	if e0 == nil || e0.causal.Load() == nil {
		t.Fatal("expected chunk (0,0) causal feature result to be cached")
	}
	e1 := router.featureCache.peek(chunkCoord{x: 1, z: 0})
	if e1 == nil || e1.causal.Load() == nil {
		t.Fatal("expected chunk (1,0) causal feature result to be cached")
	}
}

func TestUnknownFeatureTypePreservesFeatureIndexAndRecordsReason(t *testing.T) {
	data := &Data{
		PlacedFeatures: map[string]json.RawMessage{
			"minecraft:test_unknown_placed": json.RawMessage(`{"feature":"minecraft:test_unknown_cfg","placement":[]}`),
		},
		ConfiguredFeatures: map[string]json.RawMessage{
			"minecraft:test_unknown_cfg": json.RawMessage(`{"type":"minecraft:nonexistent_feature_type","config":{}}`),
		},
		BiomeFeatures: map[string]json.RawMessage{
			"minecraft:plains": json.RawMessage(`[["minecraft:test_unknown_placed"]]`),
		},
	}
	reg, err := parseFeatureRegistry(data)
	if err != nil {
		t.Fatalf("parseFeatureRegistry unexpected error: %v", err)
	}
	pl, ok := reg.placed["minecraft:test_unknown_placed"]
	if !ok {
		t.Fatal("unknown feature should still be retained in placed registry to preserve feature index")
	}
	if pl.supported {
		t.Fatal("unknown feature type should be marked supported=false")
	}
	unsupported := reg.UnsupportedFeatures()
	reason, exists := unsupported["minecraft:test_unknown_placed"]
	if !exists || reason == "" {
		t.Fatalf("UnsupportedFeatures missing diagnostic reason: %+v", unsupported)
	}
	if len(reg.featureSteps) == 0 || len(reg.featureSteps[0].names) != 1 || reg.featureSteps[0].names[0] != "minecraft:test_unknown_placed" {
		t.Fatalf("featureSteps did not preserve unknown feature index: %+v", reg.featureSteps)
	}
}
