//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkR2203IntProviderSample(b *testing.B) {
	uniform := intProvider{kind: "minecraft:uniform", minimum: 1, maximum: 12}
	biased := intProvider{kind: "minecraft:biased_to_bottom", minimum: 0, maximum: 16}
	weighted := intProvider{
		kind: "minecraft:weighted_list",
		entries: []weightedInt{
			{value: 2, weight: 3},
			{value: 3, weight: 5},
			{value: 4, weight: 2},
		},
	}
	rng := newLegacyRandom(42)
	sink := 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += uniform.sample(rng)
		sink += biased.sample(rng)
		sink += weighted.sample(rng)
	}
	if sink == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2203DualNoiseProvider(b *testing.B) {
	noise := NewNormalNoiseLegacySource(newLegacyRandom(1), -4, []float64{1, 1})
	slow := NewNormalNoiseLegacySource(newLegacyRandom(2), -6, []float64{1})
	p := stateProvider{
		kind:       "minecraft:dual_noise_provider",
		noise:      noise,
		noiseScale: 0.25,
		slowNoise:  slow,
		slowScale:  0.125,
		varietyMin: 2,
		varietyMax: 4,
		entries: []weightedState{
			{state: SurfaceBlock{Name: "minecraft:dandelion"}, weight: 1},
			{state: SurfaceBlock{Name: "minecraft:poppy"}, weight: 1},
			{state: SurfaceBlock{Name: "minecraft:cornflower"}, weight: 1},
			{state: SurfaceBlock{Name: "minecraft:azure_bluet"}, weight: 1},
		},
	}
	rng := newLegacyRandom(99)
	var last SurfaceBlock
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		last = p.sampleAt(rng, i&63, 64, (i>>6)&63)
	}
	if last.Name == "" {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2203DensityAllInCell(b *testing.B) {
	noises := NewNoiseRegistry(nil, 12345)
	eval := NewEvaluator(noises)
	node := &Node{
		Type: "cache_all_in_cell",
		Kind: nodeCacheAllInCell,
		Children: []*Node{
			{
				Type: "add",
				Kind: nodeAdd,
				Children: []*Node{
					{Type: "y_clamped_gradient", Kind: nodeYClampedGradient, FromY: -64, ToY: 320, FromValue: 1, ToValue: -1},
					{Type: "constant", Kind: nodeConstant, Value: 0.25},
				},
			},
		},
	}
	sum := 0.0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eval.ResetInterpolationCache()
		for y := 0; y < 8; y++ {
			for x := 0; x < 4; x++ {
				for z := 0; z < 4; z++ {
					sum += eval.Evaluate(node, Context{X: x, Y: y, Z: z})
				}
			}
		}
	}
	if sum == -1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2203DensityFindTopSurface(b *testing.B) {
	noises := NewNoiseRegistry(nil, 12345)
	eval := NewEvaluator(noises)
	node := &Node{
		Type:       "find_top_surface",
		Kind:       nodeFindTopSurface,
		CellHeight: 8,
		LowerBound: -64,
		Children: []*Node{
			{Type: "y_clamped_gradient", Kind: nodeYClampedGradient, FromY: -64, ToY: 128, FromValue: 1, ToValue: -1},
			{Type: "constant", Kind: nodeConstant, Value: 200},
		},
	}
	sum := 0.0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum += eval.Evaluate(node, Context{X: i & 15, Y: 0, Z: (i >> 4) & 15})
	}
	if sum == -1e300 {
		b.Fatal("unreachable")
	}
}

func r2203MakeNetherChunk() *GeneratedChunk {
	c := NewGeneratedChunk(0, 0, 0, 128)
	nID := internBlock(SurfaceBlock{Name: "minecraft:netherrack"})
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y < 20; y++ {
				c.SetBlockID(x, y, z, nID)
			}
			for y := 90; y < 128; y++ {
				c.SetBlockID(x, y, z, nID)
			}
		}
	}
	return c
}

func BenchmarkR2203NetherGlowstoneBlob(b *testing.B) {
	router := &Router{seed: 42}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		chunk := r2203MakeNetherChunk()
		rng := newLegacyRandom(int64(i + 1))
		b.StartTimer()
		router.placeGlowstoneBlobInWorld(chunk, nil, rng, 8, 89, 8)
	}
}

func BenchmarkR2203NetherWeepingVines(b *testing.B) {
	router := &Router{seed: 42}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		chunk := r2203MakeNetherChunk()
		rng := newLegacyRandom(int64(i + 1))
		b.StartTimer()
		router.placeWeepingVinesInWorld(chunk, nil, rng, 8, 89, 8)
	}
}

func BenchmarkR2203NetherReplaceBlobs(b *testing.B) {
	router := &Router{seed: 42}
	raw := json.RawMessage(`{"radius":{"type":"minecraft:uniform","min_inclusive":3,"max_inclusive":5},"state":{"Name":"minecraft:blackstone"},"target":{"Name":"minecraft:netherrack"}}`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		chunk := r2203MakeNetherChunk()
		rng := newLegacyRandom(int64(i + 1))
		b.StartTimer()
		router.placeNetherrackBlobsInWorld(chunk, nil, rng, raw, 8, 15, 8)
	}
}

func BenchmarkR2203GeodePlace(b *testing.B) {
	router := &Router{seed: 777}
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	cfg := geodeConfiguration{
		filling:          stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:air"}, weight: 1}}},
		inner:            stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:amethyst_block"}, weight: 1}}},
		alternate:        stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:budding_amethyst"}, weight: 1}}},
		middle:           stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:calcite"}, weight: 1}}},
		outer:            stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:smooth_basalt"}, weight: 1}}},
		placements:       []SurfaceBlock{{Name: "minecraft:amethyst_cluster", Properties: map[string]string{"facing": "up", "waterlogged": "false"}}},
		cannotReplace:    "#minecraft:features_cannot_replace",
		invalid:          "#minecraft:geode_invalid_blocks",
		layers:           [4]float64{1.7, 2.2, 3.2, 4.2},
		crackChance:      0.95,
		crackSize:        2.0,
		crackOffset:      2,
		outerDistance:    intProvider{kind: "minecraft:uniform", minimum: 4, maximum: 6},
		distribution:     intProvider{kind: "minecraft:uniform", minimum: 3, maximum: 4},
		pointOffset:      intProvider{kind: "minecraft:uniform", minimum: 1, maximum: 2},
		minOffset:        -6,
		maxOffset:        6,
		noiseScale:       0.05,
		invalidLimit:     1,
		alternateChance:  0.083,
		placementChance:  0.35,
		requireAlternate: true,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		chunk := NewGeneratedChunk(0, 0, -64, 128)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := 0; y < 32; y++ {
					chunk.SetBlockID(x, y, z, stoneID)
				}
			}
		}
		rng := newLegacyRandom(int64(i + 1))
		b.StartTimer()
		router.placeGeodeExactWithView(chunk, chunk, rng, cfg, 6, 12, 6)
	}
}

func BenchmarkR2203SpecialBlockBuilder(b *testing.B) {
	stone := SurfaceBlock{Name: "minecraft:stone_bricks"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var builder specialBlockBuilder
		builder.fill(0, 0, 0, 7, 5, 7, stone)
		builder.fill(1, 1, 1, 6, 4, 6, airState)
		p := builder.piece("bench_room", [3]int{0, 0, 0})
		if len(p.blocks) == 0 {
			b.Fatal("empty piece")
		}
	}
}
