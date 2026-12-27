//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"strings"
	"testing"
)

// f32WorldgenContains 判断字符串切片是否包含目标。
func f32WorldgenContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// f32WorldgenFeatureWorldWithNeighbor 构造一个只含中心区块与东侧邻区块的
// featureWorld，用于验证树放置器是否按原版 WorldGenRegion 读取邻区块。
func f32WorldgenFeatureWorldWithNeighbor(t *testing.T, source, neighbor *GeneratedChunk) *featureWorld {
	t.Helper()
	world := &featureWorld{
		source:  source,
		overlay: make(map[biomeKey]uint16),
	}
	world.chunks[1][1] = source
	world.chunks[2][1] = neighbor
	return world
}

// TestF32WorldgenXoroshiroNextIntBetweenInclusive 校验
// Xoroshiro.NextIntBetween 与原版 RandomSource.nextInt(origin, bound) 一致：
// 1.21.11 bgr.a(origin,bound) 是 nextInt(bound-origin+1)+origin（闭区间）。
// 恶地粘土带的 spread 使用 [9,15]、fill 使用 [6,15]；半开区间会少一个
// 取值并改变后续随机流。
func TestF32WorldgenXoroshiroNextIntBetweenInclusive(t *testing.T) {
	for _, seed := range []int64{1, 42, 4321} {
		gotRandom := NewXoroshiro(seed)
		wantRandom := NewXoroshiro(seed)
		for step := 0; step < 64; step++ {
			got := gotRandom.NextIntBetween(9, 15)
			want := 9 + wantRandom.NextInt(15-9+1)
			if got != want {
				t.Fatalf("seed=%d step=%d: NextIntBetween(9,15)=%d, want %d", seed, step, got, want)
			}
		}
	}
	seen := make(map[int]bool)
	for seed := int64(0); seed < 4096; seed++ {
		seen[NewXoroshiro(seed).NextIntBetween(9, 15)] = true
	}
	if !seen[9] || !seen[15] {
		t.Fatalf("闭区间 [9,15] 的两端没有都取到：%v", seen)
	}
	for value := range seen {
		if value < 9 || value > 15 {
			t.Fatalf("NextIntBetween(9,15) 取到了区间外的 %d", value)
		}
	}
}

// f32WorldgenCanyonDefinition 构造只依赖常量 provider 的峡谷定义，便于
// 单独校验半径公式而不受配置数据影响。
func f32WorldgenCanyonDefinition(horizontalFactor float32) carverDefinition {
	return carverDefinition{
		shape: canyonShape{
			horizontalRadiusFactor:      floatProvider{kind: "constant", constant: horizontalFactor},
			verticalRadiusDefaultFactor: 2,
			verticalRadiusCenterFactor:  1,
		},
	}
}

// TestF32WorldgenCanyonVerticalRadiusUsesUnscaledBase 锁定
// CanyonWorldCarver.doCarve/updateVerticalRadius 的两条原版依据：
//  1. 垂直半径基数用未乘 horizontal_radius_factor 的 radius 乘 yScale；
//     垂直半径不应随水平因子放大；
//  2. 垂直分段因子用 Mth.floor(0.5 - step/length)，前半段为 1、后半段
//     为 3，不是 1..3 的线性斜坡。
func TestF32WorldgenCanyonVerticalRadiusUsesUnscaledBase(t *testing.T) {
	const (
		radius = 2.0
		yScale = 3.0
		length = 100
	)
	for _, step := range []int{0, 50, 51, 75, 99} {
		narrowRandom := newLegacyRandom(9090)
		horizontal, vertical := canyonTunnelRadii(f32WorldgenCanyonDefinition(1), narrowRandom, radius, yScale, length, step)
		if horizontal != radius*1 {
			t.Fatalf("step=%d: 水平半径=%g, want %g", step, horizontal, radius*1)
		}
		wideRandom := newLegacyRandom(9090)
		wideHorizontal, wideVertical := canyonTunnelRadii(f32WorldgenCanyonDefinition(4), wideRandom, radius, yScale, length, step)
		if wideHorizontal != radius*4 {
			t.Fatalf("step=%d: 水平半径=%g, want %g", step, wideHorizontal, radius*4)
		}
		if vertical != wideVertical {
			t.Fatalf("step=%d: 垂直半径随 horizontal_radius_factor 变化：%g vs %g", step, vertical, wideVertical)
		}
		probe := newLegacyRandom(9090)
		jitter := float32(0.75) + probe.nextFloat()*0.25
		progress := float32(1) - float32(math.Floor(float64(float32(0.5)-float32(step)/float32(length))))*2
		factor := float32(2) + float32(1)*progress
		want := radius * yScale * float64(factor*jitter)
		if math.Abs(vertical-want) > 1e-12 {
			t.Fatalf("step=%d: 垂直半径=%g, want %g（progress=%g）", step, vertical, want, progress)
		}
	}
}

// TestF32WorldgenTreeCrossChunkReadsNeighbor 校验 fancy/随机散布树叶放置器
// 在跨区块候选位置读取 3×3 邻域，而不是只看中心区块。原版树放置器在
// WorldGenRegion 上执行 isFree/validTreePos 判断；只读中心区块会把邻区块
// 的实心方块当成空气，产生本应被拒绝的跨区块树枝/树叶。
func TestF32WorldgenTreeCrossChunkReadsNeighbor(t *testing.T) {
	source := NewGeneratedChunk(0, 0, -64, 384)
	neighbor := NewGeneratedChunk(1, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	neighbor.SetBlock(16, 64, 0, stone)
	world := f32WorldgenFeatureWorldWithNeighbor(t, source, neighbor)

	configuration := treeConfiguration{trunk: SurfaceBlock{Name: "minecraft:oak_log"}}
	random := newLegacyRandom(1)
	var router Router
	if !world.BlockAt(16, 64, 0).Equal(stone) {
		t.Fatal("测试邻区块没有写入实心方块")
	}
	if world.chunks[2][1].BlockAt(16, 64, 0).Equal(SurfaceBlock{Name: "minecraft:air"}) {
		t.Fatal("featureWorld 没有读到邻区块实心方块")
	}
	if router.fancyLimb(source, world, configuration, random, [3]int{15, 64, 0}, [3]int{17, 64, 0}, false) {
		t.Fatal("fancyLimb 穿过了邻区块的实心方块；非放置分支仍在读中心区块")
	}

	leaves := make([]featurePosition, 0, 1)
	router.placeRandomSpreadFoliage(source, world, random, configuration,
		treeAttachment{x: 16, y: 64, z: 0}, 1, 1, &leaves)
	if len(leaves) != 0 {
		t.Fatal("random spread foliage 把邻区块实心方块位置当成了可替换空气")
	}

	neighbor.SetBlock(16, 64, 0, SurfaceBlock{Name: "minecraft:air"})
	leaves = leaves[:0]
	router.placeRandomSpreadFoliage(source, world, random, configuration,
		treeAttachment{x: 16, y: 64, z: 0}, 1, 1, &leaves)
	if len(leaves) != 1 {
		t.Fatalf("邻区块改为空气后 random spread foliage 没有放置树叶：%d", len(leaves))
	}
}

// TestF32WorldgenShipwreckBeachedTemplateSelection 校验官方 structure JSON
// 的 is_beached 被解析并参与沉船生成：搁浅使用 11 个 beached 模板 +
// WORLD_SURFACE_WG，水下沉船使用 20 个模板 + OCEAN_FLOOR_WG；片段不再
// 消耗额外的 mirror 随机数。
func TestF32WorldgenShipwreckBeachedTemplateSelection(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	underwater := runtime.defs["minecraft:shipwreck"]
	if underwater.IsBeached {
		t.Fatal("minecraft:shipwreck 的 is_beached 应为 false")
	}
	beached := runtime.defs["minecraft:shipwreck_beached"]
	if !beached.IsBeached {
		t.Fatal("minecraft:shipwreck_beached 的 is_beached 应为 true")
	}
	cases := []struct {
		name      string
		def       structureDefinition
		templates []string
		heightmap string
	}{
		{"underwater", underwater, shipwreckUnderwaterTemplates, "OCEAN_FLOOR_WG"},
		{"beached", beached, shipwreckBeachedTemplates, "WORLD_SURFACE_WG"},
	}
	for _, tc := range cases {
		start := runtime.buildShipwreckWithDefinition(tc.def, 4321, 0, 0, router)
		if start == nil || len(start.pieces) != 1 || start.pieces[0].template == nil {
			t.Fatalf("%s 沉船没有生成模板片段", tc.name)
		}
		piece := start.pieces[0]
		if !f32WorldgenContains(tc.templates, piece.templateName) {
			t.Fatalf("%s 沉船模板 %q 不在官方模板数组里", tc.name, piece.templateName)
		}
		if piece.mirror {
			t.Fatalf("%s 沉船片段被镜像；原版 ShipwreckPiece 只有 Rotation", tc.name)
		}
		wantY := runtime.projectStartHeight(router, tc.heightmap, 8, 8)
		if piece.origin[1] != wantY {
			t.Fatalf("%s 沉船 y=%d, want %d（%s 投影）", tc.name, piece.origin[1], wantY, tc.heightmap)
		}
	}
}

// TestF32WorldgenOceanRuinBiomeTempTemplates 校验官方 structure JSON 的
// biome_temp/large_probability 被解析并参与海底废墟生成：warm 只有一个
// warm 模板片段，cold 用同下标的 brick/cracked/mossy 三个模板片段；
// large_probability 选择 big_* 模板族。
func TestF32WorldgenOceanRuinBiomeTempTemplates(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	warm := runtime.defs["minecraft:ocean_ruin_warm"]
	cold := runtime.defs["minecraft:ocean_ruin_cold"]
	if warm.BiomeTemp != "warm" || cold.BiomeTemp != "cold" {
		t.Fatalf("海底废墟 biome_temp 解析失败：warm=%q cold=%q", warm.BiomeTemp, cold.BiomeTemp)
	}
	if math.Abs(float64(warm.LargeProbability)-0.3) > 1e-6 ||
		math.Abs(float64(warm.ClusterProbability)-0.9) > 1e-6 {
		t.Fatalf("海底废墟概率解析失败：large=%v cluster=%v", warm.LargeProbability, warm.ClusterProbability)
	}

	largeWarm := warm
	largeWarm.LargeProbability = 1
	start := runtime.buildOceanRuinWithDefinition(largeWarm, 4321, 0, 0, router)
	if start == nil {
		t.Fatal("warm large 海底废墟没有生成")
	}
	if len(start.pieces) < 1 {
		t.Fatalf("warm large 海底废墟片段数=%v, want >=1", len(start.pieces))
	}
	if !strings.HasPrefix(start.pieces[0].templateName, "minecraft:underwater_ruin/big_warm_") {
		t.Fatalf("warm large 模板=%q, want big_warm_*", start.pieces[0].templateName)
	}

	smallWarm := warm
	// 用 -1 强制 small 分支；官方数据范围是 [0,1]，这里只为避免
	// nextFloat()==0 恰好命中 <= 0 的概率边界。
	smallWarm.LargeProbability = -1
	start = runtime.buildOceanRuinWithDefinition(smallWarm, 4321, 0, 0, router)
	if start == nil {
		t.Fatal("warm small 海底废墟没有生成")
	}
	if len(start.pieces) < 1 {
		t.Fatalf("warm small 海底废墟片段数=%v, want >=1", len(start.pieces))
	}
	if !strings.HasPrefix(start.pieces[0].templateName, "minecraft:underwater_ruin/warm_") {
		t.Fatalf("warm small 模板=%q, want warm_*", start.pieces[0].templateName)
	}

	largeCold := cold
	largeCold.LargeProbability = 1
	start = runtime.buildOceanRuinWithDefinition(largeCold, 4321, 0, 0, router)
	if start == nil {
		t.Fatal("cold large 海底废墟没有生成")
	}
	if len(start.pieces) < 3 {
		t.Fatalf("cold large 海底废墟片段数=%v, want >=3", len(start.pieces))
	}
	coldPrefixes := []string{"big_brick_", "big_cracked_", "big_mossy_"}
	for index, piece := range start.pieces[:3] {
		if !strings.Contains(piece.templateName, "minecraft:underwater_ruin/"+coldPrefixes[index]) {
			t.Fatalf("cold large 片段 %d 模板=%q, want %s*", index, piece.templateName, coldPrefixes[index])
		}
		if piece.origin != start.pieces[0].origin || piece.rotation != start.pieces[0].rotation {
			t.Fatalf("cold 片段 %d 没有使用同一起点/旋转：%+v vs %+v", index, piece.origin, start.pieces[0].origin)
		}
	}

	smallCold := cold
	smallCold.LargeProbability = -1
	start = runtime.buildOceanRuinWithDefinition(smallCold, 4321, 0, 0, router)
	if start == nil {
		t.Fatal("cold small 海底废墟没有生成")
	}
	if len(start.pieces) != 3 {
		t.Fatalf("cold small 海底废墟片段数=%v, want 3", len(start.pieces))
	}
	coldSmallPrefixes := []string{"brick_", "cracked_", "mossy_"}
	for index, piece := range start.pieces {
		if !strings.Contains(piece.templateName, "minecraft:underwater_ruin/"+coldSmallPrefixes[index]) {
			t.Fatalf("cold small 片段 %d 模板=%q, want %s*", index, piece.templateName, coldSmallPrefixes[index])
		}
	}
}
