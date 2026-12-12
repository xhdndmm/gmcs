//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// mustSurfaceSystem 构造 overworld 的地表系统。
func mustSurfaceSystem(t *testing.T, router *Router, chunkX, chunkZ int) *SurfaceSystem {
	t.Helper()
	system, err := NewSurfaceSystem(router.NewChunkSampler(chunkX, chunkZ))
	if err != nil {
		t.Fatalf("构造地表系统失败：%v", err)
	}
	if system == nil {
		t.Fatalf("overworld 应当有 surface_rule")
	}
	return system
}

// TestOverworldSurfaceRuleParses 校验 overworld 的 surface_rule 能被完整解析，
// 且规则树里出现的类型全部被实现（未实现的类型会让解析直接失败）。
func TestOverworldSurfaceRuleParses(t *testing.T) {
	router := mustRouter(t, 1)
	mustSurfaceSystem(t, router, 0, 0)

	data, err := Load()
	if err != nil {
		t.Fatalf("加载数据失败：%v", err)
	}
	setting, err := data.NoiseSetting("minecraft:overworld")
	if err != nil {
		t.Fatalf("读取噪声设置失败：%v", err)
	}
	var raw struct {
		SurfaceRule json.RawMessage `json:"surface_rule"`
	}
	if err := json.Unmarshal(setting.Raw, &raw); err != nil {
		t.Fatalf("解析噪声设置失败：%v", err)
	}

	found := map[string]int{}
	var walk func(node json.RawMessage)
	walk = func(node json.RawMessage) {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(node, &object); err != nil {
			return
		}
		if kind, _, problems := surfaceNodeHeader("surface_rule", node); len(problems) == 0 {
			found[kind]++
		}
		for _, value := range object {
			var nested json.RawMessage
			if err := json.Unmarshal(value, &nested); err == nil && len(nested) > 0 && nested[0] == '{' {
				walk(nested)
				continue
			}
			var list []json.RawMessage
			if err := json.Unmarshal(value, &list); err == nil {
				for _, entry := range list {
					if len(entry) > 0 && entry[0] == '{' {
						walk(entry)
					}
				}
			}
		}
	}
	walk(raw.SurfaceRule)

	expected := []string{
		"above_preliminary_surface", "bandlands", "biome", "block", "condition",
		"hole", "noise_threshold", "not", "sequence", "steep", "stone_depth",
		"temperature", "vertical_gradient", "water", "y_above",
	}
	for _, kind := range expected {
		if found[kind] == 0 {
			t.Errorf("规则树里没有出现 %s（数据或遍历有问题）", kind)
		}
		if _, ok := surfaceRuleSchemas[kind]; ok {
			continue
		}
		if _, ok := surfaceConditionSchemas[kind]; ok {
			continue
		}
		t.Errorf("类型 %s 既不是已实现的规则也不是已实现的条件", kind)
	}
}

// TestGenerateChunkTerrainLayers 校验陆地区块的垂直分层：
// 顶部草方块、其下泥土、再下石头/深板岩，底部基岩。
func TestGenerateChunkTerrainLayers(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk, err := router.GenerateChunk(62, 62)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}

	grass := 0
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			top := chunk.HeightAt(chunk.MinX+x, chunk.MinZ+z)
			topBlock := chunk.BlockAt(chunk.MinX+x, top, chunk.MinZ+z)
			if topBlock.Name == "minecraft:grass_block" {
				grass++
				if below := chunk.BlockAt(chunk.MinX+x, top-1, chunk.MinZ+z); below.Name != "minecraft:dirt" {
					t.Fatalf("(%d,%d) 草方块下面是 %s，want dirt", x, z, below)
				}
			}
			if bottom := chunk.BlockAt(chunk.MinX+x, chunk.MinY, chunk.MinZ+z); bottom.Name != "minecraft:bedrock" {
				t.Fatalf("(%d,%d) 最底部是 %s，want bedrock", x, z, bottom)
			}
		}
	}
	if grass < 16 {
		t.Fatalf("草方块只有 %d 个，区块 (62,62) 应当是陆地", grass)
	}
}

func TestCaveAndVoidAirAreAir(t *testing.T) {
	for _, name := range []string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
		if !(SurfaceBlock{Name: name}).IsAir() {
			t.Errorf("%s.IsAir() = false, want true", name)
		}
	}
	for _, name := range []string{"minecraft:stone", "minecraft:water"} {
		if (SurfaceBlock{Name: name}).IsAir() {
			t.Errorf("%s.IsAir() = true, want false", name)
		}
	}
}

func TestCanyonVerticalRadiusProgress(t *testing.T) {
	// 原版 CanyonWorldCarver.updateVerticalRadius：
	// factor = verticalRadiusDefaultFactor + verticalRadiusCenterFactor * f，
	// f = 1 - |0.5 - step/length| * 2。
	// 取 center=1、default=0 时，两端 f=0，中点 f=1。
	definition := carverDefinition{shape: canyonShape{verticalRadiusCenterFactor: 1}}
	start := canyonVerticalRadius(definition, newLegacyRandom(1), 1, 100, 0)
	middle := canyonVerticalRadius(definition, newLegacyRandom(1), 1, 100, 50)
	secondHalf := canyonVerticalRadius(definition, newLegacyRandom(1), 1, 100, 51)
	end := canyonVerticalRadius(definition, newLegacyRandom(1), 1, 100, 100)
	// 原版 f 使用 floor 分段：前半段 factor=1，后半段 factor=3；每次还乘
	// [0.75,1.0) 抖动，因此两端不是 0。
	if start < 0.75 || start >= 1 {
		t.Fatalf("canyon vertical radius start = %v, want [0.75,1)", start)
	}
	if end < 2.25 || end >= 3 {
		t.Fatalf("canyon vertical radius end = %v, want [2.25,3)", end)
	}
	if middle < 0.75 || middle >= 1 {
		t.Fatalf("canyon vertical radius middle = %v, want [0.75,1)", middle)
	}
	if secondHalf < 2.25 || secondHalf >= 3 || secondHalf <= middle {
		t.Fatalf("canyon vertical radius step51 = %v, want [2.25,3) and > middle %v", secondHalf, middle)
	}
}

func TestCarveEllipsoidUsesBlockCenters(t *testing.T) {
	setting := NoiseSetting{MinY: 0, Height: 32, SeaLevel: 0, DefaultFluid: "minecraft:water"}
	chunk := NewGeneratedChunk(0, 0, setting.MinY, setting.Height)
	chunk.SetBlock(8, 10, 8, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(8, 11, 8, SurfaceBlock{Name: "minecraft:stone"})
	context := &carvingContext{
		router:  &Router{setting: setting, carverReplaceables: map[string]struct{}{"minecraft:stone": {}}},
		chunk:   chunk,
		aquifer: &Aquifer{setting: setting, picker: newAquiferFluidPicker(0, fluidWater), disabled: true},
		mask:    make([]bool, len(chunk.blocks)),
	}
	context.carveEllipsoid(8.5, 10.5, 8.5, 1, 0.4, 1, carverDefinition{lavaLevel: heightAnchor{kind: "absolute", value: 0}}, false,
		func(nx, ny, nz float64, _ int) bool { return nx*nx+ny*ny+nz*nz >= 1 })
	// 原版 WorldCarver.carveEllipsoid 的纵向归一化使用 (blockY - 0.5 - centerY)，
	// 因此 centerY=10.5 时被雕刻的中心方块是 y=11。
	if got := chunk.BlockAt(8, 11, 8).Name; got != "minecraft:air" {
		t.Fatalf("center block = %s, want air", got)
	}
	if got := chunk.BlockAt(8, 10, 8).Name; got != "minecraft:stone" {
		t.Fatalf("block below center = %s, want stone", got)
	}
}

// TestGenerateChunkOcean 校验海洋区块：海平面处是水、没有草方块、海底不是空气。
func TestGenerateChunkOcean(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	setting := router.Setting()
	water := 0
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			top := chunk.HeightAt(chunk.MinX+x, chunk.MinZ+z)
			// 结构/洞穴地物可能在海平面以上放置固体；这里检查海平面处
			// 仍然是水，而不是要求 WORLD_SURFACE 高度低于海平面。
			if !chunk.BlockAt(chunk.MinX+x, setting.SeaLevel-1, chunk.MinZ+z).IsWater() {
				continue
			}
			floor := chunk.BlockAt(chunk.MinX+x, top, chunk.MinZ+z)
			if floor.IsAir() {
				t.Fatalf("(%d,%d) 海底是空气", x, z)
			}
			if floor.Name == "minecraft:grass_block" {
				t.Fatalf("(%d,%d) 水下出现草方块", x, z)
			}
			if chunk.BlockAt(chunk.MinX+x, setting.SeaLevel-1, chunk.MinZ+z).IsWater() {
				water++
			}
		}
	}
	if water == 0 {
		t.Fatalf("海洋区块在海平面以下没有水")
	}
}

func TestGenerateChunkCarvesPositiveDensityBlocks(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	sampler := router.NewChunkSampler(0, 0)
	carvedAir := 0
	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			for y := chunk.MinY; y < chunk.MinY+chunk.Height; y++ {
				if sampler.Density(x, y, z) > 0 && chunk.BlockAt(x, y, z).IsAir() {
					carvedAir++
				}
			}
		}
	}
	if carvedAir == 0 {
		t.Fatal("没有正密度方块被雕刻为空气，overworld cave carver 可能未执行")
	}
}

// TestGenerateChunkDeterministic 校验同种子同区块两次生成完全一致。
func TestGenerateChunkDeterministic(t *testing.T) {
	router := mustRouter(t, 98765)
	first, err := router.GenerateChunk(-3, 7)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	second, err := router.GenerateChunk(-3, 7)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	for x := first.MinX; x < first.MinX+16; x++ {
		for z := first.MinZ; z < first.MinZ+16; z++ {
			for y := first.MinY; y < first.MinY+first.Height; y++ {
				a := first.BlockAt(x, y, z)
				b := second.BlockAt(x, y, z)
				if a.Name != b.Name || len(a.Properties) != len(b.Properties) {
					t.Fatalf("(%d,%d,%d) 两次生成不同：%v vs %v", x, y, z, a, b)
				}
				for key, value := range a.Properties {
					if b.Properties[key] != value {
						t.Fatalf("(%d,%d,%d) 两次生成属性不同：%v vs %v", x, y, z, a, b)
					}
				}
			}
		}
	}
}

// TestBiomeSourceMatchesTerrain 校验群系源与地形一致：
// 陆地区块的地表群系不是海洋，海洋区块的地表群系是海洋类群系。
func TestBiomeSourceMatchesTerrain(t *testing.T) {
	router := mustRouter(t, 4321)
	biomes, err := NewBiomeSource(router)
	if err != nil {
		t.Fatalf("构造群系源失败：%v", err)
	}
	land := biomes.BiomeAtBlock(62*16+8, 0, 62*16+8)
	ocean := biomes.BiomeAtBlock(8, 0, 8)
	t.Logf("land biome (y=0)=%s ocean biome (y=0)=%s", land, ocean)

	// 地表规则按"表层高度"取群系，因此这里也用生成后的地表高度采样。
	landChunk, err := router.GenerateChunk(62, 62)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	oceanChunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	land = biomes.BiomeAtBlock(62*16+8, landChunk.HeightAt(62*16+8, 62*16+8)+1, 62*16+8)
	ocean = biomes.BiomeAtBlock(8, oceanChunk.HeightAt(8, 8)+1, 8)
	t.Logf("land biome (surface)=%s ocean biome (surface)=%s", land, ocean)

	if !strings.Contains(land, "plains") && !strings.Contains(land, "forest") &&
		!strings.Contains(land, "hills") && !strings.Contains(land, "meadow") &&
		!strings.Contains(land, "taiga") && !strings.Contains(land, "grove") &&
		!strings.Contains(land, "peaks") && !strings.Contains(land, "savanna") &&
		!strings.Contains(land, "jungle") && !strings.Contains(land, "swamp") &&
		!strings.Contains(land, "badlands") && !strings.Contains(land, "beach") &&
		!strings.Contains(land, "birch") && !strings.Contains(land, "cherry") &&
		!strings.Contains(land, "windswept") && !strings.Contains(land, "mushroom") {
		t.Fatalf("陆地区块的群系是 %s（不像陆地群系）", land)
	}
	if !strings.Contains(ocean, "ocean") && !strings.Contains(ocean, "river") &&
		!strings.Contains(ocean, "beach") && !strings.Contains(ocean, "swamp") {
		t.Fatalf("海洋区块的群系是 %s（不像水域群系）", ocean)
	}
	if again := biomes.BiomeAtBlock(62*16+8, 0, 62*16+8); again != land {
		t.Fatalf("群系采样不稳定：%s vs %s", land, again)
	}
}

// TestBiomeSourceCoversAllBiomes 校验参数表里的群系都能被采到名字（数据完整）。
func TestBiomeSourceCoversAllBiomes(t *testing.T) {
	router := mustRouter(t, 4321)
	biomes, err := NewBiomeSource(router)
	if err != nil {
		t.Fatalf("构造群系源失败：%v", err)
	}
	seen := map[string]bool{}
	for x := -4096; x <= 4096; x += 128 {
		for z := -4096; z <= 4096; z += 128 {
			seen[biomes.BiomeAtBlock(x, 0, z)] = true
		}
	}
	if len(seen) < 10 {
		t.Fatalf("采样到的群系只有 %d 种，参数表可能没生效", len(seen))
	}
	for name := range seen {
		if _, ok := biomes.climates[name]; !ok {
			t.Fatalf("群系 %s 没有气候数据", name)
		}
	}
}

// BenchmarkGenerateChunkWarm 度量 3×3 邻域地物缓存已构建后的单区块成本。
func BenchmarkGenerateChunkWarm(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("加载数据失败：%v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatalf("构造路由表失败：%v", err)
	}
	// 预热中心区块与 8 个邻域地物结果。
	for i := 0; i < 2; i++ {
		if _, err := router.GenerateChunk(62, 62); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := router.GenerateChunk(62, 62); err != nil {
			b.Fatalf("生成失败：%v", err)
		}
	}
}

// BenchmarkGenerateChunk 度量完整区块生成（密度 + 含水层 + 地表规则）的耗时。
func BenchmarkGenerateChunk(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("加载数据失败：%v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatalf("构造路由表失败：%v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := router.GenerateChunk(62, 62); err != nil {
			b.Fatalf("生成失败：%v", err)
		}
	}
}

func TestOreVeinsAddGraniteAndTuff(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk, err := router.GenerateChunk(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	granite, tuff := 0, 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		switch block.Name {
		case "minecraft:granite":
			granite++
		case "minecraft:tuff":
			tuff++
		}
	})
	if granite == 0 || tuff == 0 {
		t.Fatalf("矿脉没有生成预期岩石：granite=%d tuff=%d", granite, tuff)
	}
}

func TestSetBlockAirLowersHeightmap(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(3, 64, 5, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(3, 65, 5, SurfaceBlock{Name: "minecraft:short_grass"})
	if got := chunk.HeightAt(3, 5); got != 65 {
		t.Fatalf("HeightAt = %d, want 65", got)
	}
	chunk.SetBlock(3, 65, 5, SurfaceBlock{Name: "minecraft:air"})
	if got := chunk.HeightAt(3, 5); got != 64 {
		t.Fatalf("清空顶部方块后 HeightAt = %d, want 64", got)
	}
	chunk.SetBlock(3, 64, 5, SurfaceBlock{Name: "minecraft:air"})
	if got := chunk.HeightAt(3, 5); got != chunk.MinY-1 {
		t.Fatalf("清空整列后 HeightAt = %d, want %d", got, chunk.MinY-1)
	}
}

func TestOceanFloorHeightmapTracksFluids(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(1, 60, 2, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(1, 61, 2, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
	chunk.SetBlock(1, 62, 2, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
	if got := chunk.OceanFloorHeight(1, 2); got != 60 {
		t.Fatalf("ocean floor = %d, want 60", got)
	}
	chunk.SetBlock(1, 60, 2, SurfaceBlock{Name: "minecraft:air"})
	if got := chunk.OceanFloorHeight(1, 2); got != chunk.MinY-1 {
		t.Fatalf("after removing floor = %d, want %d", got, chunk.MinY-1)
	}
}

// TestAquiferSurfaceDepthMatchesOfficial 回归 euc$c.b 的 bestSurface 语义：
// preliminary_surface_level 的原始值用于 computeSurfaceLevel 的深度计算，
// 不能把 +8 后的值重复作为 bestSurface。此前的偏差会让含水层液面整体偏移，
// 在官方区块 (0,3) 的 (15,5,55)/(15,-10,55) 产生 air/water/deepslate 差异。
func TestAquiferSurfaceDepthMatchesOfficial(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("加载数据失败：%v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatalf("构造 Router 失败：%v", err)
	}
	// 官方参考世界关闭矿脉，避免矿脉改写断言位置。
	router.setting.OreVeinsEnabled = false
	chunk, err := router.GenerateChunk(0, 3)
	if err != nil {
		t.Fatalf("生成区块失败：%v", err)
	}
	cases := []struct {
		x, y, z int
		want    string
	}{
		{15, 5, 55, "minecraft:water"},
		{15, -5, 55, "minecraft:water"},
		{15, -10, 55, "minecraft:deepslate"},
	}
	for _, c := range cases {
		if got := chunk.BlockAt(c.x, c.y, c.z).Name; got != c.want {
			t.Errorf("(%d,%d,%d) = %s, want %s", c.x, c.y, c.z, got, c.want)
		}
	}
}

// TestBaseChunkCacheSingleFlight 验证并发请求同一基础地形只生成一次。
func TestBaseChunkCacheSingleFlight(t *testing.T) {
	cache := newBaseChunkCache(8)
	key := chunkCoord{x: 3, z: 4}
	var generates atomic.Int32
	var wg sync.WaitGroup
	results := make(chan *GeneratedChunk, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- cache.getOrGenerate(key, func() *GeneratedChunk {
				generates.Add(1)
				return NewGeneratedChunk(3, 4, -64, 384)
			})
		}()
	}
	wg.Wait()
	close(results)
	if got := generates.Load(); got != 1 {
		t.Fatalf("generate calls = %d, want 1", got)
	}
	var first *GeneratedChunk
	for chunk := range results {
		if chunk == nil {
			t.Fatal("nil base chunk")
		}
		if first == nil {
			first = chunk
		} else if chunk != first {
			t.Fatal("concurrent callers received different chunks")
		}
	}
}
