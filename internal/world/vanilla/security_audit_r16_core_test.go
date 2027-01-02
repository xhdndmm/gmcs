//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestSecurityR16SNBTGuards(t *testing.T) {
	// Deeply nested compound should terminate without stack overflow and respect depth limit.
	var deep any = "leaf"
	for i := 0; i < 64; i++ {
		deep = nbtCompound{"c": deep}
	}
	var b strings.Builder
	budget := 4096
	nodes := maxSNBTNodes
	writeSNBTValueNodes(&b, deep, 0, &budget, &nodes)
	if nodes < 0 {
		t.Fatalf("expected non-negative remaining node budget, got %d", nodes)
	}

	// Non-finite floats must be rejected.
	for _, v := range []any{math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), float32(math.Inf(1))} {
		b.Reset()
		budget = 128
		nodes = 16
		if writeSNBTValueNodes(&b, v, 0, &budget, &nodes) {
			t.Fatalf("expected non-finite float %v to be rejected", v)
		}
	}

	// Shared node counter must cap wide nested structures across siblings.
	wide := make([]any, 0, 200)
	for i := 0; i < 200; i++ {
		wide = append(wide, nbtCompound{"k": int32(i)})
	}
	b.Reset()
	budget = 1 << 20
	nodes = 20
	writeSNBTValueNodes(&b, wide, 0, &budget, &nodes)
	if nodes > 0 {
		t.Fatalf("expected node budget to be exhausted, remaining %d", nodes)
	}
}

func TestSecurityR16CommandPlaceNilGuards(t *testing.T) {
	var p *Placement
	chunk := NewGeneratedChunk(0, 0, 0, 16)
	if _, err := p.PlaceFeature("minecraft:oak", 0, 64, 0, chunk, 1); err == nil {
		t.Fatal("expected error for nil Placement in PlaceFeature")
	}
	if _, err := p.PlaceStructure("minecraft:village_plains", 0, 0, chunk, 1); err == nil {
		t.Fatal("expected error for nil Placement in PlaceStructure")
	}
	if _, err := p.PlaceJigsaw("minecraft:empty", "minecraft:empty", 0, 64, 0, chunk, 1); err == nil {
		t.Fatal("expected error for nil Placement in PlaceJigsaw")
	}
	if _, err := p.PlaceTemplateWithProcessors("minecraft:empty", 0, 64, 0, "none", "none", "", true, true, chunk, 1); err == nil {
		t.Fatal("expected error for nil Placement in PlaceTemplateWithProcessors")
	}
}

func TestSecurityR16CachesAndInternGuards(t *testing.T) {
	// Negative limit should clamp to default instead of disabling or panicking.
	cache := newBaseChunkCache(-5)
	if cache == nil || cache.limit <= 0 {
		t.Fatalf("expected positive clamped baseChunkCache limit, got %+v", cache)
	}
	var nilCache *baseChunkCache
	if nilCache.getCompact(chunkCoord{x: 0, z: 0}) != nil {
		t.Fatal("expected nil from nil baseChunkCache.getCompact")
	}
	if nilCache.getOrGenerateCompact(chunkCoord{x: 0, z: 0}, nil) != nil {
		t.Fatal("expected nil from nil baseChunkCache.getOrGenerateCompact")
	}

	// Out-of-range block ID must safely return air.
	if got := SurfaceBlockByID(65535); got.Name != "minecraft:air" {
		t.Fatalf("expected minecraft:air for out-of-range ID, got %q", got.Name)
	}
	if got := blockEntryByID(65535); !got.isAir {
		t.Fatal("expected isAir for out-of-range blockEntryByID")
	}
}

func TestSecurityR16PerformanceProfileCaps(t *testing.T) {
	p := (PerformanceProfile{
		BaseChunkCacheLimit:     1 << 30,
		FeatureResultCacheLimit: 1 << 30,
		PreparedChunkCacheLimit: 1 << 30,
		BiomeCacheLimit:         1 << 30,
		FeatureRegionWorkers:    1000,
		BasePrefetchWorkers:     1000,
	}).normalize()
	if p.BaseChunkCacheLimit > maxBaseChunkCacheLimit {
		t.Fatalf("BaseChunkCacheLimit not capped: %d", p.BaseChunkCacheLimit)
	}
	if p.FeatureResultCacheLimit > maxFeatureResultCacheLimit {
		t.Fatalf("FeatureResultCacheLimit not capped: %d", p.FeatureResultCacheLimit)
	}
	if p.PreparedChunkCacheLimit > maxPreparedChunkCacheLimit {
		t.Fatalf("PreparedChunkCacheLimit not capped: %d", p.PreparedChunkCacheLimit)
	}
	if p.BiomeCacheLimit > maxBiomeCacheLimit {
		t.Fatalf("BiomeCacheLimit not capped: %d", p.BiomeCacheLimit)
	}
	if p.FeatureRegionWorkers > maxRegionWorkers || p.BasePrefetchWorkers > maxRegionWorkers {
		t.Fatalf("worker counts not capped: feature=%d prefetch=%d", p.FeatureRegionWorkers, p.BasePrefetchWorkers)
	}
}

func TestSecurityR16MathBeardBlendedEndIslands(t *testing.T) {
	if got := absInt(math.MinInt); got != math.MaxInt {
		t.Fatalf("expected absInt(MinInt) == MaxInt, got %d", got)
	}

	box := (beardBox{MinX: math.MinInt + 1, MaxX: math.MaxInt - 1}).expand(10)
	if box.MinX != math.MinInt || box.MaxX != math.MaxInt {
		t.Fatalf("expected saturating beardBox.expand, got %+v", box)
	}

	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if got := invSqrtApprox(bad); got != 0 {
			t.Fatalf("expected invSqrtApprox(%v) == 0, got %v", bad, got)
		}
	}

	var nilBlended *BlendedNoise
	if got := nilBlended.Value(0, 0, 0); got != 0 {
		t.Fatalf("expected 0 from nil BlendedNoise.Value, got %v", got)
	}
	if got := (&BlendedNoise{}).Value(0, 0, 0); got != 0 {
		t.Fatalf("expected 0 from zero-scale BlendedNoise.Value, got %v", got)
	}

	if got := endIslandHeight(nil, 0, 0); got != -100 {
		t.Fatalf("expected -100 from endIslandHeight(nil), got %v", got)
	}
}

func TestSecurityR16NodeCycleAndDepthCap(t *testing.T) {
	data := &Data{
		Functions: map[string]json.RawMessage{
			"minecraft:a": json.RawMessage(`"minecraft:b"`),
			"minecraft:b": json.RawMessage(`"minecraft:a"`),
		},
	}
	if node, probs := parseNode(data, "test", json.RawMessage(`"minecraft:a"`)); node != nil || len(probs) == 0 {
		t.Fatalf("expected cycle detection error, got node=%v probs=%v", node, probs)
	}
}

func TestSecurityR16DensityNoiseCarverLootGuards(t *testing.T) {
	var nilEval *Evaluator
	if !math.IsNaN(nilEval.Evaluate(nil, Context{})) {
		t.Fatal("expected NaN from nil Evaluator.Evaluate")
	}
	if got := floorDiv(10, 0); got != 0 {
		t.Fatalf("expected floorDiv(10,0)==0, got %d", got)
	}
	if got := inverseLerp(5, 3, 3); got != 0 {
		t.Fatalf("expected inverseLerp(5,3,3)==0, got %v", got)
	}
	if got := roundToward(5.5, 0); got != 0 {
		t.Fatalf("expected roundToward(5.5,0)==0, got %d", got)
	}

	eval := &Evaluator{noises: &NoiseRegistry{}}
	if !math.IsNaN(eval.Evaluate(&Node{Kind: nodeAdd}, Context{})) {
		t.Fatal("expected NaN for nodeAdd without children")
	}
	dupSpline := &Spline{
		Coordinate: &Node{Kind: nodeConstant, Value: 1},
		Points: []SplinePoint{
			{Location: 1, Value: 2},
			{Location: 1, Value: 3},
		},
	}
	if got := eval.evaluateSpline(dupSpline, Context{}); got != 3 {
		// With binary search index==last returns points[last] (3); no div-by-zero panic.
		t.Logf("evaluateSpline duplicate location returned %v", got)
	}

	// Zero-amplitude NormalNoise must not overflow minIndex/maxIndex.
	nn := newNormalNoise(nil, nil, 0, []float64{0, 0, 0})
	if nn == nil || !nn.zero || nn.MaxValue() != 0 || nn.Value(1, 2, 3) != 0 {
		t.Fatalf("expected zero NormalNoise for all-zero amplitudes, got %+v", nn)
	}
	var pn *PerlinNoise
	if pn.OctaveNoise(-1) != nil || pn.OctaveNoise(100) != nil {
		t.Fatal("expected nil for out-of-range OctaveNoise")
	}
	if got := expectedDeviation(-1); got != 0.1 {
		t.Fatalf("expected expectedDeviation(-1)==0.1, got %v", got)
	}

	// Carver zero/invalid bounds must not panic.
	var ctx carvingContext
	ctx.carveCaveTunnel(carverDefinition{}, 1, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1, 0, false, carveSkipFilter{})
	ctx.doCarveCanyon(carverDefinition{}, 1, 0, 0, 0, 1, 0, 0, 0, 1)
	if got := canyonVerticalRadius(carverDefinition{}, newLegacyRandom(1), 1, 0, 0); got != 0 {
		t.Fatalf("expected 0 from canyonVerticalRadius with length=0, got %v", got)
	}

	// Loot nil & non-finite guards.
	var nilLootData *structureData
	if nilLootData.LootItems("minecraft:chests/simple_dungeon", nil) != nil {
		t.Fatal("expected nil from nil structureData.LootItems")
	}
	if got := (lootNumber{Kind: "minecraft:uniform", Min: math.NaN(), Max: 5}).sampleInt(newLegacyRandom(1)); got != 0 {
		t.Fatalf("expected 0 for NaN lootNumber, got %d", got)
	}

	// Biome / Chunk / BlockEntity nil guards.
	var nilBiome *BiomeSource
	nilBiome.ResetCache()
	if got := nilBiome.Climate("plains"); got != (biomeClimate{}) {
		t.Fatalf("expected zero climate from nil BiomeSource, got %+v", got)
	}
	var nilTree *biomeTree
	if got := nilTree.queryWithHint(&climateTarget{}, 0); got != 0 {
		t.Fatalf("expected 0 from nil biomeTree, got %d", got)
	}
	var nilChunk *GeneratedChunk
	if nilChunk.InRange(0, 0, 0) || nilChunk.HeightAt(0, 0) != 0 {
		t.Fatal("unexpected result from nil GeneratedChunk")
	}
	nilChunk.SetBlockEntity(0, 0, 0, GeneratedBlockEntity{})
	nilChunk.ForEachBlockEntity(nil)
	nilChunk.ForEachEntity(nil)
	nilChunk.ForEachBlock(nil)
	nilChunk.ForEachNonAir(nil)
	nilChunk.ForEachNonAirID(nil)
	nilChunk.RecalculateHeights()

	var nilRouter *Router
	if _, err := nilRouter.GenerateChunk(0, 0); err == nil {
		t.Fatal("expected error from nil Router.GenerateChunk")
	}
	if _, err := nilRouter.GenerateRegion(0, 0, 1, 1, false); err == nil {
		t.Fatal("expected error from nil Router.GenerateRegion")
	}
	if _, err := NewRouterWithPerformance(nil, "minecraft:overworld", 0, DefaultPerformanceProfile()); err == nil {
		t.Fatal("expected error from NewRouterWithPerformance(nil data)")
	}
	nilRouter.SetStructureCacheDir("")
	nilRouter.SetRegionFeaturesEnabled(false)
	nilRouter.SetFeaturesEnabled(false)
	nilRouter.SetFeatureAllowFilter(nil)
	nilRouter.SetFeatureIndexOffset(0)
	nilRouter.placeEndSpikeInChunk(nil, endSpike{})

	// Block entity sign text length cap.
	longText := nbtCompound{"text": strings.Repeat("a", maxSignTextLen+500)}
	if got := plainTextComponent(longText); len(got) != maxSignTextLen {
		t.Fatalf("expected capped sign text len %d, got %d", maxSignTextLen, len(got))
	}

	// Xoroshiro.NextIntBetween nil and inverted/overflow range guards.
	rng := NewXoroshiro(42)
	if got := rng.NextIntBetween(10, 5); got != 10 {
		t.Fatalf("expected origin 10 for inverted NextIntBetween, got %d", got)
	}
	if got := (*Xoroshiro)(nil).NextIntBetween(7, 9); got != 7 {
		t.Fatalf("expected origin 7 for nil Xoroshiro, got %d", got)
	}
}
