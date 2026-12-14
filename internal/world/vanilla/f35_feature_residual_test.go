//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"reflect"
	"testing"
)

// f35FeatGeodeBudNames 是晶洞 inner_placements 里的四种紫水晶芽/晶簇。
var f35FeatGeodeBudNames = map[string]bool{
	"minecraft:small_amethyst_bud":  true,
	"minecraft:medium_amethyst_bud": true,
	"minecraft:large_amethyst_bud":  true,
	"minecraft:amethyst_cluster":    true,
}

func f35FeatFacingDelta(facing string) (int, int, int) {
	switch facing {
	case "up":
		return 0, 1, 0
	case "down":
		return 0, -1, 0
	case "north":
		return 0, 0, -1
	case "south":
		return 0, 0, 1
	case "west":
		return -1, 0, 0
	default:
		return 1, 0, 0
	}
}

// TestF35FeatGeodeInnerPlacementsFaceIntoCavity 回归 1.21.11 GeodeFeature：
// inner_placements 放在内层方块相邻的空气/水源格上，facing 指向空腔。
// 旧实现把芽放在内层方块本身、facing 指向相邻实心方块，芽会嵌在石壁里。
func TestF35FeatGeodeInnerPlacementsFaceIntoCavity(t *testing.T) {
	router := mustRouter(t, 4321)
	placed := router.features.placed["minecraft:amethyst_geode"]
	if placed.geode == nil {
		t.Fatal("amethyst_geode 没有解析为 geode 配置")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := -32; y <= 32; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
		}
	}
	router.placeGeodeExact(chunk, newLegacyRandom(12345), *placed.geode, 8, 0, 8)

	buds := 0
	chunk.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if !f35FeatGeodeBudNames[block.Name] {
			return
		}
		buds++
		dx, dy, dz := f35FeatFacingDelta(block.Properties["facing"])
		neighbor := chunk.BlockAt(x+dx, y+dy, z+dz)
		if surfaceBlockFullCollision(neighbor) {
			t.Errorf("%s(%d,%d,%d) 朝向 %s 的邻格是 %s，芽应朝向空腔",
				block.Name, x, y, z, block.Properties["facing"], neighbor.Name)
		}
	})
	if buds == 0 {
		t.Fatal("晶洞没有生成任何紫水晶芽/晶簇")
	}
}

// TestF35FeatGeodeWallDistanceMax 校验 geode 使用 IntProvider.max() 而不是
// 只在 uniform 上有效的 maximum 字段；常量/加权 provider 的 maximum 为 0。
func TestF35FeatGeodeWallDistanceMax(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{`6`, 6},
		{`{"type":"minecraft:uniform","min_inclusive":4,"max_inclusive":6}`, 6},
		{`{"type":"minecraft:weighted_list","distribution":[{"data":2,"weight":1},{"data":9,"weight":3}]}`, 9},
	}
	for _, testCase := range cases {
		provider, err := parseIntProvider(json.RawMessage(testCase.raw))
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", testCase.raw, err)
		}
		if got := provider.max(); got != testCase.want {
			t.Fatalf("%s 的 max() = %d，want %d", testCase.raw, got, testCase.want)
		}
	}
}

// f35FeatSculkConfig 是 sculk_patch 的最小配置，便于单测催化剂/稀有生长。
func f35FeatSculkConfig(catalyst float64, rare int) json.RawMessage {
	return json.RawMessage(`{"charge_count":1,"amount_per_charge":1,"spread_attempts":1,` +
		`"growth_rounds":0,"spread_rounds":0,"catalyst_chance":` +
		f35FeatJSONNumber(catalyst) + `,"extra_rare_growths":` + f35FeatJSONNumber(float64(rare)) + `}`)
}

func f35FeatJSONNumber(value float64) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func f35FeatSculkCaveChunk(ceiling bool) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	deepslate := SurfaceBlock{Name: "minecraft:deepslate"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := -64; y <= 63; y++ {
				chunk.SetBlock(x, y, z, deepslate)
			}
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:air"})
			if ceiling {
				chunk.SetBlock(x, 65, z, deepslate)
			}
		}
	}
	return chunk
}

// TestF35FeatSculkCatalystNeedsSupportAbove 回归 SculkPatchFeature：
// catalyst 要求 origin.above() 的上表面可支撑，并使用 nextFloat()<=chance。
// 旧实现检查 origin.below()，地下洞穴里会在悬空位置放催化剂。
func TestF35FeatSculkCatalystNeedsSupportAbove(t *testing.T) {
	router := mustRouter(t, 4321)
	withCeiling := f35FeatSculkCaveChunk(true)
	router.placeSculkPatch(withCeiling, newLegacyRandom(11), f35FeatSculkConfig(1, 0), 8, 64, 8)
	if got := withCeiling.BlockAt(8, 64, 8).Name; got != "minecraft:sculk_catalyst" {
		t.Fatalf("上方有实心方块时催化剂 = %s，want minecraft:sculk_catalyst", got)
	}

	openSky := f35FeatSculkCaveChunk(false)
	router.placeSculkPatch(openSky, newLegacyRandom(11), f35FeatSculkConfig(1, 0), 8, 64, 8)
	if got := openSky.BlockAt(8, 64, 8).Name; got != "minecraft:air" {
		t.Fatalf("上方是空气时不应放催化剂，got %s", got)
	}
}

// TestF35FeatSculkRareGrowthNeedsFullSupport 校验 extra_rare_growths 的下方
// 支撑使用 isFaceSturdy/整块碰撞形状；半砖虽然有碰撞，但不是合法落点。
func TestF35FeatSculkRareGrowthNeedsFullSupport(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	slab := SurfaceBlock{Name: "minecraft:oak_slab", Properties: map[string]string{
		"type": "bottom", "waterlogged": "false",
	}}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 63, z, slab)
			for y := 64; y <= 70; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:sculk"})
	router.placeSculkPatch(chunk, newLegacyRandom(19), f35FeatSculkConfig(0, 8), 8, 64, 8)
	shriekers := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:sculk_shrieker" {
			shriekers++
		}
	})
	if shriekers != 0 {
		t.Fatalf("半砖支撑上生成了 %d 个 sculk_shrieker", shriekers)
	}
}

// TestF35FeatSculkCanSpreadFromCalibratedSensor 回归 canSpreadFrom：
// calibrated_sculk_sensor 也是 SculkBehaviour 方块。
func TestF35FeatSculkCanSpreadFromCalibratedSensor(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: "minecraft:calibrated_sculk_sensor"})
	if !router.sculkCanSpreadFrom(chunk, 8, 64, 8) {
		t.Fatal("calibrated_sculk_sensor 应能作为 sculk 扩散源")
	}
}

// f35FeatSpringTestConfig 返回与 spring_nether_closed 同形的泉水配置。
func f35FeatSpringTestConfig(rockCount, holeCount int) springConfiguration {
	return springConfiguration{
		state:         SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"falling": "true"}},
		requiresBelow: true,
		rockCount:     rockCount,
		holeCount:     holeCount,
		validBlocks:   map[string]struct{}{"minecraft:stone": {}},
	}
}

// TestF35FeatSpringRequiresBlockAbove 回归 SpringFeature：上方方块必须是
// valid_blocks；旧实现检查 below 并把 above 计入 rock/hole，泉水会错位一格。
func TestF35FeatSpringRequiresBlockAbove(t *testing.T) {
	router := mustRouter(t, 4321)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	build := func(aboveStone bool) *GeneratedChunk {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := -64; y <= 90; y++ {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
				}
			}
		}
		chunk.SetBlock(8, 9, 8, stone)
		chunk.SetBlock(7, 10, 8, stone)
		chunk.SetBlock(9, 10, 8, stone)
		chunk.SetBlock(8, 10, 7, stone)
		chunk.SetBlock(8, 10, 9, stone)
		if aboveStone {
			chunk.SetBlock(8, 11, 8, stone)
		}
		return chunk
	}

	open := build(false)
	router.placeSpring(open, f35FeatSpringTestConfig(4, 1), 8, 10, 8)
	if got := open.BlockAt(8, 10, 8).Name; got != "minecraft:air" {
		t.Fatalf("上方是空气时不应生成泉水，got %s", got)
	}

	supported := build(true)
	router.placeSpring(supported, f35FeatSpringTestConfig(5, 0), 8, 10, 8)
	if got := supported.BlockAt(8, 10, 8).Name; got != "minecraft:water" {
		t.Fatalf("上方/下方/四周都有石头时应生成水泉，got %s", got)
	}
}

// f35FeatOreTestConfig 返回以石头为目标的矿脉配置。
func f35FeatOreTestConfig(discard float32) oreConfiguration {
	return oreConfiguration{
		size:    8,
		discard: discard,
		targets: []oreTarget{{
			state: SurfaceBlock{Name: "minecraft:diamond_ore"},
			tag:   "#minecraft:stone_ore_replaceables",
		}},
	}
}

func f35FeatSolidStoneChunk() *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := -64; y < 320; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
		}
	}
	return chunk
}

// TestF35FeatOreTargetPlaceAllowed 逐条对齐 1.21.11 OreFeature.canPlaceOre
// （反编译 eys.a(eoh, Function, bgr, fak, fak$a, is$a) 及其两个重载）：
//
//	discard <= 0  → 直接允许，不消耗随机数
//	discard >= 1  → 只有当前位置不是空气才允许，不消耗随机数
//	0 < discard < 1 → **无条件**消耗一次 nextFloat；抽到的值 >= discard 时允许，
//	                  否则只在当前位置不是空气时允许
//
// 旧实现按“六邻域是否有空气”决定是否抽随机数，并且用邻域暴露代替方块自身
// 是否为空气，导致 ore_coal_buried / ore_gold_buried / ore_diamond_* /
// ore_lapis_buried 的随机流从矿脉中间开始错位。
func TestF35FeatOreTargetPlaceAllowed(t *testing.T) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	caveAir := SurfaceBlock{Name: "minecraft:cave_air"}
	water := SurfaceBlock{Name: "minecraft:water"}
	draw := func(seed int64) *legacyRandom { return newFeatureRandom(seed) }
	peekFloat := func(seed int64) float32 { return draw(seed).nextFloat() }

	cases := []struct {
		name    string
		discard float32
		current SurfaceBlock
		want    bool
		consume bool
	}{
		{name: "discard=0 stone", discard: 0, current: stone, want: true},
		{name: "discard=0 air", discard: 0, current: air, want: true},
		{name: "discard=1 stone", discard: 1, current: stone, want: true},
		{name: "discard=1 air", discard: 1, current: air, want: false},
		{name: "discard=1 cave_air", discard: 1, current: caveAir, want: false},
		{name: "discard=1 water", discard: 1, current: water, want: true},
	}
	for _, tc := range cases {
		random := draw(4242)
		got := oreTargetPlaceAllowed(random, tc.discard, tc.current)
		if got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}

	// 0 < discard < 1：无论当前方块是什么都消耗一次 nextFloat。
	for _, current := range []SurfaceBlock{stone, air, water} {
		seed := int64(9091)
		// allowed = (nextFloat() >= discard) || !current.isAir()
		expected := peekFloat(seed) >= 0.5 || !current.IsAir()
		random := draw(seed)
		got := oreTargetPlaceAllowed(random, 0.5, current)
		if got != expected {
			t.Fatalf("discard=0.5 current=%s: got %v want %v", current.Name, got, expected)
		}
		// 消耗进度必须与“恰好一次 nextFloat”一致。
		reference := draw(seed)
		reference.nextFloat()
		if *random.xoroshiro != *reference.xoroshiro {
			t.Fatalf("discard=0.5 current=%s 未按官方语义消耗一次 nextFloat", current.Name)
		}
	}

	// discard >= 1 与 discard <= 0 都不应消耗随机数。
	for _, discard := range []float32{0, 1} {
		random := draw(777)
		oreTargetPlaceAllowed(random, discard, stone)
		reference := draw(777)
		if *random.xoroshiro != *reference.xoroshiro {
			t.Fatalf("discard=%v 不应消耗随机数", discard)
		}
	}
}

// TestF35FeatOreDiscardKeepsSolidVein 确认 discard=0.5/1 在实心石头里不会
// 丢弃任何矿脉方块（官方语义：空气才可能被丢弃）。
func TestF35FeatOreDiscardKeepsSolidVein(t *testing.T) {
	router := mustRouter(t, 4321)
	run := func(discard float32) []featureWrite {
		chunk := f35FeatSolidStoneChunk()
		writes := make([]featureWrite, 0, 512)
		chunk.capture = &writes
		world := router.newFeatureWorld(chunk)
		router.placeOre(world, newLegacyRandom(777), f35FeatOreTestConfig(discard), 8, 20, 8)
		return writes
	}
	baseline := run(0)
	for _, discard := range []float32{0.5, 1} {
		writes := run(discard)
		if len(writes) != len(baseline) {
			t.Fatalf("discard=%v 在实心石头里改变了写入数量：%d vs %d", discard, len(writes), len(baseline))
		}
		for i := range baseline {
			if !reflect.DeepEqual(baseline[i], writes[i]) {
				t.Fatalf("discard=%v 第 %d 次写入不同：%+v vs %+v", discard, i, baseline[i], writes[i])
			}
		}
	}
}

// TestF35FeatOreDiscardOnAirExposure 校验 discard 只丢弃“矿脉位置本身是空气”
// 的方块：全空气地形里 discard=1 一个都不放，实心石头那一格保留。
func TestF35FeatOreDiscardOnAirExposure(t *testing.T) {
	router := mustRouter(t, 4321)
	build := func() *GeneratedChunk {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := -64; y < 320; y++ {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
				}
			}
		}
		chunk.SetBlock(8, 20, 8, SurfaceBlock{Name: "minecraft:stone"})
		return chunk
	}
	count := func(discard float32) int {
		chunk := build()
		world := router.newFeatureWorld(chunk)
		router.placeOre(world, newLegacyRandom(91), f35FeatOreTestConfig(discard), 8, 20, 8)
		total := 0
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == "minecraft:diamond_ore" {
				total++
			}
		})
		return total
	}
	if got := count(0); got == 0 {
		t.Fatal("discard=0 时暴露的矿石应被放置")
	}
	if got := count(1); got != 1 {
		t.Fatalf("discard=1 时只应保留矿脉位置本身不是空气的方块，got %d", got)
	}
}

// TestF35FeatTreeRejectsBottomBoundary 回归 TreeFeature：origin.y 不能落在
// 世界底部一格（getMinY()+1 是允许的最低树干起点）。
func TestF35FeatTreeRejectsBottomBoundary(t *testing.T) {
	router := mustRouter(t, 4321)
	placed, ok := router.features.placed["minecraft:acacia"]
	if !ok || placed.tree == nil {
		t.Fatal("acacia 没有解析为 tree 配置")
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	writes := make([]featureWrite, 0, 64)
	chunk.capture = &writes
	router.placeTree(chunk, nil, newLegacyRandom(5), *placed.tree, 8, chunk.MinY, 8)
	if len(writes) != 0 {
		t.Fatalf("世界底部一格不应生成树，got %d 次写入", len(writes))
	}
}

// TestF35FeatGeodeUsesRegionWorld 回归晶洞在 WorldGenRegion 内读写：
// 采样点落在中心区块外时不能把邻区当成空气而放弃整座晶洞，越界写入也
// 必须记录到 capture 供邻区块合并。
func TestF35FeatGeodeUsesRegionWorld(t *testing.T) {
	router := mustRouter(t, 4321)
	router.SetStructuresEnabled(false)
	router.SetFeatureAllowFilter(func(name string) bool { return name == "minecraft:amethyst_geode" })
	countGeode := func(chunk *GeneratedChunk) int {
		n := 0
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			switch block.Name {
			case "minecraft:smooth_basalt", "minecraft:calcite", "minecraft:amethyst_block":
				n++
			}
		})
		return n
	}
	center, err := router.GenerateChunk(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := countGeode(center); n == 0 {
		t.Fatal("区块 (1,0) 的晶洞被丢弃：中心区块外采样点被当成空气")
	}
	cross, err := router.GenerateChunk(6, 1)
	if err != nil {
		t.Fatal(err)
	}
	if n := countGeode(cross); n == 0 {
		t.Fatal("区块 (6,1) 未合并邻区 (6,0) 晶洞的越界写入")
	}
}
