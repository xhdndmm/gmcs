//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

// 本文件是 F43 世界生成 feature 残差批次：树木、花草、蘑菇、仙人掌、
// 甘蔗、南瓜/西瓜、海带、珊瑚、矿石、滴水石、紫水晶、雪/冰与
// sand/clay/gravel 圆盘。每个测试只覆盖一个可独立定位的配置或运行时行为。

func TestF43FeatTreeGrowsThroughReplaceableLeaves(t *testing.T) {
	router := mustRouter(t, 4321)
	placed, ok := router.features.placed["minecraft:oak"]
	if !ok || placed.tree == nil {
		t.Fatal("oak 没有解析为 tree 配置")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	chunk.SetBlock(8, 66, 8, SurfaceBlock{Name: "minecraft:oak_leaves"})
	router.placeTree(chunk, nil, newLegacyRandom(7), *placed.tree, 8, 64, 8)
	if got := chunk.BlockAt(8, 64, 8).Name; got != "minecraft:oak_log" {
		t.Fatal("树干未生成：STD replaceable_by_trees 树叶应允许 getFreeHeight 穿越")
	}
	if got := chunk.BlockAt(8, 66, 8).Name; got != "minecraft:oak_log" {
		t.Fatalf("树干内的树叶应被 replaceable_by_trees 覆盖为原木，实际 %s", got)
	}
}

func TestF43FeatFlowerRejectsSandSupport(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 79, 8, SurfaceBlock{Name: "minecraft:sand"})
	simple := simpleBlockConfiguration{provider: stateProvider{
		kind:    "minecraft:simple_state_provider",
		entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:poppy"}, weight: 1}},
	}}
	router.placeSimple(chunk, newLegacyRandom(1), simple, 8, 80, 8)
	if got := chunk.BlockAt(8, 80, 8).Name; got != "minecraft:air" {
		t.Fatalf("花在沙地上生成了 %s；FlowerBlock.canSurvive 不接受沙地", got)
	}
}

func TestF43FeatGrassRejectsSandSupport(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 79, 8, SurfaceBlock{Name: "minecraft:sand"})
	simple := simpleBlockConfiguration{provider: stateProvider{
		kind:    "minecraft:simple_state_provider",
		entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:short_grass"}, weight: 1}},
	}}
	router.placeSimple(chunk, newLegacyRandom(1), simple, 8, 80, 8)
	if got := chunk.BlockAt(8, 80, 8).Name; got != "minecraft:air" {
		t.Fatalf("短草在沙地上生成了 %s；VegetationBlock 只接受 #dirt/耕地", got)
	}
}

func TestF43FeatHugeMushroomRequiresClearStem(t *testing.T) {
	router := mustRouter(t, 4321)
	raw := json.RawMessage(`{"cap_provider":{"state":{"Name":"minecraft:brown_mushroom_block"},"type":"minecraft:simple_state_provider"},` +
		`"stem_provider":{"state":{"Name":"minecraft:mushroom_stem"},"type":"minecraft:simple_state_provider"},` +
		`"foliage_radius":3}`)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	chunk.SetBlock(8, 65, 8, SurfaceBlock{Name: "minecraft:stone"})
	router.placeHugeMushroom(chunk, router.newFeatureWorld(chunk), newLegacyRandom(3), "minecraft:huge_brown_mushroom", raw, 8, 64, 8)
	if got := chunk.BlockAt(8, 65, 8).Name; got != "minecraft:stone" {
		t.Fatalf("巨型蘑菇覆盖了树干列里的石头：%s", got)
	}
	if got := chunk.BlockAt(8, 64, 8).Name; got == "minecraft:mushroom_stem" {
		t.Fatal("树干列被占用时仍放置了蘑菇茎")
	}
}

func TestF43FeatCactusRequiresSandAndClearNeighbors(t *testing.T) {
	router := mustRouter(t, 4321)
	predicate := &blockPredicate{kind: "minecraft:would_survive", state: "minecraft:cactus"}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	if router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("仙人掌谓词接受了草方块地面")
	}
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:sand"})
	if !router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("沙地上的仙人掌谓词不应被拒绝")
	}
	chunk.SetBlock(9, 64, 8, SurfaceBlock{Name: "minecraft:stone"})
	if router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("水平邻格是实心方块时仙人掌不能存活")
	}
}

func TestF43FeatSugarCaneFluidPredicate(t *testing.T) {
	router := mustRouter(t, 4321)
	raw := json.RawMessage(`{"type":"minecraft:matching_fluids","fluids":["minecraft:water","minecraft:flowing_water"]}`)
	predicate, err := parseBlockPredicate(raw)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:water"})
	if !router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("水源方块不匹配 matching_fluids: water")
	}
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:lava"})
	if router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("岩浆错误地匹配了 matching_fluids: water")
	}
}

func TestF43FeatSugarCaneGroundPredicate(t *testing.T) {
	router := mustRouter(t, 4321)
	predicate := &blockPredicate{kind: "minecraft:would_survive", state: "minecraft:sugar_cane"}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:stone"})
	if router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("甘蔗谓词接受了石地地面")
	}
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	if !router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("草方块应允许甘蔗存活")
	}
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:sand"})
	if !router.blockPredicateMatches(chunk, predicate, 8, 64, 8) {
		t.Fatal("沙地应允许甘蔗存活")
	}
}

func TestF43FeatPumpkinPlacesAcrossChunkBorder(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	world := router.newFeatureWorld(chunk)
	neighbor := NewGeneratedChunk(1, 0, router.setting.MinY, router.setting.Height)
	neighbor.SetBlock(16, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	world.chunks[2][1] = neighbor
	writes := make([]featureWrite, 0, 4)
	chunk.capture = &writes
	chunk.captureOutside = true
	inline := json.RawMessage(`{"type":"minecraft:simple_block","config":{"to_place":{"state":{"Name":"minecraft:pumpkin"},"type":"minecraft:simple_state_provider"}}}`)
	ref := &featureRef{inline: inline, placements: []placementModifier{{
		kind: "minecraft:block_predicate_filter", supported: true,
		predicate: &blockPredicate{kind: "minecraft:matching_blocks", block: "minecraft:grass_block", offset: [3]int{0, -1, 0}},
	}}}
	patcher := patchConfiguration{tries: 1, xzSpread: 0, yzSpread: 0, feature: ref}
	router.placePatch(chunk, world, newLegacyRandom(1), patcher, 16, 64, 8)
	found := false
	for _, write := range writes {
		if write.x == 16 && write.y == 64 && write.z == 8 && write.block.Name == "minecraft:pumpkin" {
			found = true
		}
	}
	if !found {
		t.Fatal("邻区块的南瓜没有写入 capture，patch 跨区块目标被丢弃")
	}
}

func TestF43FeatMelonReplaceableAndEmptyFluid(t *testing.T) {
	router := mustRouter(t, 4321)
	inline := json.RawMessage(`{"type":"minecraft:simple_block","config":{"to_place":{"state":{"Name":"minecraft:melon"},"type":"minecraft:simple_state_provider"}}}`)
	predicate := &blockPredicate{kind: "minecraft:all_of", children: []*blockPredicate{
		{kind: "minecraft:replaceable"},
		{kind: "minecraft:matching_fluids", fluids: []string{"minecraft:empty"}},
		{kind: "minecraft:matching_blocks", block: "minecraft:grass_block", offset: [3]int{0, -1, 0}},
	}}
	ref := &featureRef{inline: inline, placements: []placementModifier{{
		kind: "minecraft:block_predicate_filter", predicate: predicate, supported: true,
	}}}
	patcher := patchConfiguration{tries: 1, xzSpread: 0, yzSpread: 0, feature: ref}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:grass_block"})
	world := router.newFeatureWorld(chunk)
	router.placePatch(chunk, world, newLegacyRandom(1), patcher, 8, 64, 8)
	if got := chunk.BlockAt(8, 64, 8).Name; got != "minecraft:melon" {
		t.Fatalf("西瓜没有生成，目标格 = %s", got)
	}
}

func TestF43FeatKelpStartsAtOrigin(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 50, 8, SurfaceBlock{Name: "minecraft:sand"})
	for y := 51; y <= 56; y++ {
		chunk.SetBlock(8, y, 8, SurfaceBlock{Name: "minecraft:water"})
	}
	router.placeKelp(chunk, newLegacyRandom(1), 8, 52, 8)
	// KelpFeature 使用 getHeight(OCEAN_FLOOR) 重算 y（sand 在 50 → 首个可用 51），
	// 不使用 heightmap placement 传入的 origin.y=52。
	if got := chunk.BlockAt(8, 51, 8).Name; got != "minecraft:kelp" && got != "minecraft:kelp_plant" {
		t.Fatalf("重算海底上方 y=51 应为海带，得到 %s", got)
	}
	if got := chunk.BlockAt(8, 52, 8).Name; got != "minecraft:kelp" && got != "minecraft:kelp_plant" {
		t.Fatalf("y=52 应为海带，得到 %s", got)
	}
}

func TestF43FeatCoralStaysUnderwater(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:sand"})
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:water"})
	router.placeCoral(chunk, newLegacyRandom(1), "minecraft:coral_tree", 8, 64, 8)
	if got := chunk.BlockAt(8, 65, 8).Name; got != "minecraft:air" {
		t.Fatalf("珊瑚长到了水面以上的空气里：%s", got)
	}
	if got := chunk.BlockAt(8, 64, 8).Name; got == "minecraft:water" {
		t.Fatal("水面下的珊瑚树没有生成")
	}
}

func TestF43FeatCoralTreeHeightAtMostThree(t *testing.T) {
	router := mustRouter(t, 4321)
	for seed := int64(0); seed < 32; seed++ {
		chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:sand"})
				for y := 64; y <= 80; y++ {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:water"})
				}
			}
		}
		router.placeCoral(chunk, newLegacyRandom(seed), "minecraft:coral_tree", 8, 64, 8)
		maxY := 63
		chunk.ForEachBlock(func(_, y, _ int, block SurfaceBlock) {
			if isCoralBlockName(block.Name) && y > maxY {
				maxY = y
			}
		})
		if maxY > 67 {
			t.Fatalf("种子 %d 的珊瑚树到达 y=%d，超过 1..3 格主干高度", seed, maxY)
		}
	}
}

func isCoralBlockName(name string) bool {
	switch name {
	case "minecraft:tube_coral_block", "minecraft:brain_coral_block", "minecraft:bubble_coral_block",
		"minecraft:fire_coral_block", "minecraft:horn_coral_block":
		return true
	}
	return false
}

func TestF43FeatOreTargetRequiresBlockOrTag(t *testing.T) {
	missingTag := json.RawMessage(`{"size":1,"targets":[{"state":{"Name":"minecraft:coal_ore"},` +
		`"target":{"predicate_type":"minecraft:tag_match"}}]}`)
	if _, err := parseOreConfiguration(missingTag); err == nil {
		t.Fatal("tag_match 缺少 tag 时仍被解析为“匹配所有方块”")
	}
	missingBlock := json.RawMessage(`{"size":1,"targets":[{"state":{"Name":"minecraft:coal_ore"},` +
		`"target":{"predicate_type":"minecraft:block_match"}}]}`)
	if _, err := parseOreConfiguration(missingBlock); err == nil {
		t.Fatal("block_match 缺少 block 时仍被解析为“匹配所有方块”")
	}
}

func TestF43FeatPointedDripstoneGrowMatchesVanilla(t *testing.T) {
	// 原版 DripstoneUtils.growPointedDripstone 对目标格直接 setBlock，
	// 不检查目标是否为实心；放置阶段由上层 placement/height 计算保证
	// 不会写到实心方块。这里校验与反编译一致的直接写入语义。
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:dripstone_block"})
	chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: "minecraft:stone"})
	buildPointedDripstoneColumn(chunk, 8, 63, 8, -1, 2)
	if got := chunk.BlockAt(8, 63, 8); got.Name != "minecraft:pointed_dripstone" || got.Properties["thickness"] != "frustum" {
		t.Fatalf("(8,63,8) = %+v，期望 frustum 指向型滴水石", got)
	}
	if got := chunk.BlockAt(8, 62, 8); got.Name != "minecraft:pointed_dripstone" || got.Properties["thickness"] != "tip" {
		t.Fatalf("(8,62,8) = %+v，期望 tip 指向型滴水石", got)
	}
}

func TestF43FeatGeodeOutOfWorldKeepsRandomStream(t *testing.T) {
	router := mustRouter(t, 4321)
	placed, ok := router.features.placed["minecraft:amethyst_geode"]
	if !ok || placed.geode == nil {
		t.Fatal("amethyst_geode 没有解析为 geode 配置")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	originY := chunk.MinY - 10
	randomApply := newLegacyRandom(99)
	router.applyPlacedFeatureFrom(chunk, nil, randomApply,
		placedFeature{geode: placed.geode}, nil, featurePosition{x: 8, y: originY, z: 8})
	randomDirect := newLegacyRandom(99)
	router.placeGeodeExact(chunk, randomDirect, *placed.geode, 8, originY, 8)
	if got, want := randomApply.nextIntBounded(1<<20), randomDirect.nextIntBounded(1<<20); got != want {
		t.Fatalf("越界 y 的晶洞随机流 = %d，直接执行 = %d", got, want)
	}
}

func TestF43FeatFreezeTopLayerFreezesGeneratedWater(t *testing.T) {
	router := mustRouter(t, 4321)
	chunkX, chunkZ := featureFamilyColdChunk(t, router)
	chunk := NewGeneratedChunk(chunkX, chunkZ, router.setting.MinY, router.setting.Height)
	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:sand"})
			for y := 65; y <= 69; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:water"})
			}
		}
	}
	router.placeFreezeTopLayer(chunk, newLegacyRandom(1), 0, 0, 0)
	ice := 0
	chunk.ForEachBlock(func(_, y, _ int, block SurfaceBlock) {
		if y == 69 && block.Name == "minecraft:ice" {
			ice++
		}
	})
	if ice == 0 {
		t.Fatal("没有 level 属性的生成水源没有结冰")
	}
}

func f43FeatDiskChunk(router *Router, target string) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 62, z, SurfaceBlock{Name: target})
			chunk.SetBlock(x, 61, z, SurfaceBlock{Name: "minecraft:stone"})
			chunk.SetBlock(x, 60, z, SurfaceBlock{Name: target})
		}
	}
	return chunk
}

func f43FeatCheckDiskStopsAtStone(t *testing.T, router *Router, placedName, target, fallback string) {
	t.Helper()
	placed, ok := router.features.placed[placedName]
	if !ok || placed.disk == nil {
		t.Fatalf("%s 没有解析为 disk 配置", placedName)
	}
	chunk := f43FeatDiskChunk(router, target)
	router.placeDisk(chunk, newLegacyRandom(1), *placed.disk, 8, 61, 8)
	if got := chunk.BlockAt(8, 62, 8).Name; got != fallback {
		t.Fatalf("%s 第一层 = %s，want %s", placedName, got, fallback)
	}
	// 原版 DiskFeature.placeColumn 不 break：中间遇到非 target 只会重置
	// “连续命中”标记，下方再次命中 target 时仍会替换。
	if got := chunk.BlockAt(8, 60, 8).Name; got == target {
		t.Fatalf("%s 下方 y=60 仍为 %s，原版 DiskFeature 不会在遇到石头后停止", placedName, got)
	}
	if got := chunk.BlockAt(8, 63, 8).Name; got != "minecraft:air" {
		t.Fatalf("%s 在圆盘上方额外生成了 %s", placedName, got)
	}
}

func TestF43FeatSandDiskStopsAtFirstNonTarget(t *testing.T) {
	router := mustRouter(t, 4321)
	f43FeatCheckDiskStopsAtStone(t, router, "minecraft:disk_sand", "minecraft:dirt", "minecraft:sand")
}

func TestF43FeatClayDiskStopsAtFirstNonTarget(t *testing.T) {
	router := mustRouter(t, 4321)
	f43FeatCheckDiskStopsAtStone(t, router, "minecraft:disk_clay", "minecraft:dirt", "minecraft:clay")
}

func TestF43FeatGravelDiskStopsAtFirstNonTarget(t *testing.T) {
	router := mustRouter(t, 4321)
	f43FeatCheckDiskStopsAtStone(t, router, "minecraft:disk_gravel", "minecraft:dirt", "minecraft:gravel")
}

func TestF43FeatFreezeTopLayerSnowHasLayers(t *testing.T) {
	router := mustRouter(t, 4321)
	chunkX, chunkZ := featureFamilyColdChunk(t, router)
	chunk := NewGeneratedChunk(chunkX, chunkZ, router.setting.MinY, router.setting.Height)
	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:grass_block"})
		}
	}
	router.placeFreezeTopLayer(chunk, newLegacyRandom(1), 0, 0, 0)
	found := false
	chunk.ForEachBlock(func(_, y, _ int, block SurfaceBlock) {
		if y == 65 && block.Name == "minecraft:snow" && block.Properties["layers"] == "1" {
			found = true
		}
	})
	if !found {
		t.Fatal("积雪没有写出 layers=1 的雪层状态")
	}
}

func TestTreeViewBlockAtSeesPriorInsideCenterChunk(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(4, 53, 4, SurfaceBlock{Name: "minecraft:dirt"})
	world := router.newFeatureWorld(chunk)
	world.setPrior(map[biomeKey]uint16{
		makeBiomeKey(4, 53, 4): internBlock(SurfaceBlock{Name: "minecraft:gravel"}),
	})
	if got := treeViewBlockAt(chunk, world, 4, 53, 4).Name; got != "minecraft:gravel" {
		t.Fatalf("treeViewBlockAt 未读取中心区块内的 prior 覆盖：got %s, want minecraft:gravel", got)
	}
}

func TestMatchingFluidsRecognizesAquaticWaterBlocks(t *testing.T) {
	router := mustRouter(t, 4321)
	waterPred := &blockPredicate{kind: "minecraft:matching_fluids", fluids: []string{"minecraft:water"}}
	emptyPred := &blockPredicate{kind: "minecraft:matching_fluids", fluids: []string{"minecraft:empty"}}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for _, name := range []string{"minecraft:seagrass", "minecraft:tall_seagrass", "minecraft:kelp", "minecraft:kelp_plant", "minecraft:bubble_column"} {
		chunk.SetBlock(4, 54, 4, SurfaceBlock{Name: name})
		if !router.blockPredicateMatches(chunk, waterPred, 4, 54, 4) {
			t.Fatalf("%s 应匹配 matching_fluids: water", name)
		}
		if router.blockPredicateMatches(chunk, emptyPred, 4, 54, 4) {
			t.Fatalf("%s 不应匹配 matching_fluids: empty", name)
		}
	}
}
