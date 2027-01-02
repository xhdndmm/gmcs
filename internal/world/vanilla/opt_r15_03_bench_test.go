package vanilla

import (
	"testing"
)

func BenchmarkR1503ImprovedNoise(b *testing.B) {
	rng := NewXoroshiro(12345)
	noise := NewImprovedNoise(rng)
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255)*0.125 + 1.5
		y := float64((i>>4)&63)*0.25 + 0.3
		z := float64((i>>8)&255)*0.125 - 2.7
		sum += noise.Noise(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503ImprovedNoiseSmeared(b *testing.B) {
	rng := NewXoroshiro(12345)
	noise := NewImprovedNoise(rng)
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255)*0.125 + 1.5
		y := float64((i>>4)&63)*0.25 + 0.3
		z := float64((i>>8)&255)*0.125 - 2.7
		sum += noise.NoiseSmeared(x, y, z, 0.0625, 0.5)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503NormalNoise(b *testing.B) {
	rng := NewXoroshiro(11111)
	nn := NewNormalNoiseLegacy(rng, -7, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1})
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255) + 0.5
		y := float64((i>>4)&63) + 0.25
		z := float64((i>>8)&255) - 0.5
		sum += nn.Value(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503SimplexValue2D(b *testing.B) {
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&1023) * 0.125
		z := float64((i>>6)&1023) * 0.125
		sum += biomeFrozenTemperatureNoise.Value(x, z, true)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503SimplexValue3D(b *testing.B) {
	rng := newLegacyRandom(3456)
	s := newBiomeSimplexNoise(rng)
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255) * 0.125
		y := float64((i>>4)&63) * 0.125
		z := float64((i>>8)&255) * 0.125
		sum += s.Value3D(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503BeardifierOffset(b *testing.B) {
	rigids := []beardRigid{
		{
			box:               beardBox{MinX: 0, MinY: 60, MinZ: 0, MaxX: 10, MaxY: 70, MaxZ: 10},
			terrainAdjustment: "minecraft:beard_thin",
			groundLevelDelta:  0,
		},
		{
			box:               beardBox{MinX: 4, MinY: 58, MinZ: 4, MaxX: 14, MaxY: 68, MaxZ: 14},
			terrainAdjustment: "minecraft:beard_box",
			groundLevelDelta:  1,
		},
		{
			box:               beardBox{MinX: -8, MinY: 55, MinZ: -8, MaxX: 2, MaxY: 65, MaxZ: 2},
			terrainAdjustment: "minecraft:bury",
			groundLevelDelta:  2,
		},
	}
	pieces := []beardBox{
		{MinX: 2, MinY: 60, MinZ: 2, MaxX: 8, MaxY: 66, MaxZ: 8},
	}
	beard := NewBeardifier(rigids, pieces)
	var sum float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := (i & 31) - 10
		y := 55 + ((i >> 5) & 15)
		z := ((i >> 9) & 31) - 10
		sum += beard.Offset(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503BaseChunkCacheGet(b *testing.B) {
	cache := newBaseChunkCache(baseChunkCacheLimit)
	for cx := 0; cx < 16; cx++ {
		chunk := &GeneratedChunk{
			ChunkX:  cx,
			ChunkZ:  0,
			MinX:    cx * 16,
			MinZ:    0,
			MinY:    -64,
			Height:  16,
			blocks:  make([]uint16, 16*256),
			heights: [256]int{},
		}
		cache.put(chunkCoord{x: cx, z: 0}, chunk)
	}
	b.ResetTimer()
	var nonNil int
	for i := 0; i < b.N; i++ {
		if cache.getCompact(chunkCoord{x: i & 15, z: 0}) != nil {
			nonNil++
		}
	}
	if nonNil == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1503BuildSurface(b *testing.B) {
	rng := NewXoroshiro(42)
	reg := &NoiseRegistry{
		factory: rng.ForkPositional(),
	}
	nn := NewNormalNoiseLegacy(NewXoroshiro(1), -6, []float64{1, 1, 1})
	setting := NoiseSetting{
		Name:         "test",
		MinY:         -64,
		Height:       128,
		SeaLevel:     0,
		DefaultBlock: "minecraft:stone",
	}
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	grassID := internBlock(SurfaceBlock{Name: "minecraft:grass_block"})
	dirtID := internBlock(SurfaceBlock{Name: "minecraft:dirt"})
	bedrockID := internBlock(SurfaceBlock{Name: "minecraft:bedrock"})
	rule := sequenceRule{
		rules: []surfaceRule{
			conditionRule{
				condition: verticalGradientCondition{
					randomName: "minecraft:bedrock_floor",
					trueAt:     verticalAnchor{aboveBottom: r1503IntPtr(0)},
					falseAt:    verticalAnchor{aboveBottom: r1503IntPtr(5)},
				},
				then: blockRule{stateID: bedrockID, hasID: true},
			},
			conditionRule{
				condition: abovePreliminarySurfaceCondition{},
				then: sequenceRule{
					rules: []surfaceRule{
						conditionRule{
							condition: stoneDepthCondition{offset: 0, addSurfaceDepth: false, secondaryDepthRange: 0, ceiling: false},
							then:      blockRule{stateID: grassID, hasID: true},
						},
						conditionRule{
							condition: stoneDepthCondition{offset: 0, addSurfaceDepth: true, secondaryDepthRange: 0, ceiling: false},
							then:      blockRule{stateID: dirtID, hasID: true},
						},
					},
				},
			},
		},
	}
	sys := &SurfaceSystem{
		setting:               setting,
		defaultBlock:          "minecraft:stone",
		defaultBlockID:        stoneID,
		seaLevel:              0,
		positional:            reg.factory,
		noiseSurface:          nn,
		noiseSurfaceSecondary: nn,
		noiseClayBandsOffset:  nn,
		rule:                  rule,
		compiledRule:          compileSurfaceProgram(rule, setting, reg),
		preliminary:           func(x, z int) int { return 0 },
	}
	zeroNode := &Node{Kind: nodeConstant, Value: 0}
	biomes := &BiomeSource{
		router:       &Router{evaluator: NewEvaluator(reg)},
		points:       []biomeParameterPoint{{biome: "minecraft:plains"}},
		tree:         newBiomeTree([]biomeParameterPoint{{biome: "minecraft:plains"}}),
		cache:        make(map[biomeKey]uint16),
		climate:      [6]*Node{zeroNode, zeroNode, zeroNode, zeroNode, zeroNode, zeroNode},
		climateReady: true,
	}
	blocks := make([]uint16, 128*256)
	var heights [256]int
	for i := range heights {
		heights[i] = 16
	}
	for y := 0; y <= 16-(-64); y++ {
		for col := 0; col < 256; col++ {
			blocks[y*256+col] = stoneID
		}
	}
	workBlocks := make([]uint16, len(blocks))
	chunk := &GeneratedChunk{
		ChunkX:  0,
		ChunkZ:  0,
		MinX:    0,
		MinZ:    0,
		MinY:    -64,
		Height:  128,
		blocks:  workBlocks,
		heights: heights,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(workBlocks, blocks)
		sys.BuildSurface(chunk, biomes)
	}
}

func BenchmarkR1503FuzzyBiomeAt(b *testing.B) {
	bs := &BiomeSource{
		fuzzySeed: fuzzyBiomeSeed(12345),
	}
	bs.fuzzyQX, bs.fuzzyQY, bs.fuzzyQZ = 0, 0, 0
	bs.fuzzyCellValid = true
	bs.fuzzyUniform = false
	bs.fuzzyBiomes = [8]string{
		"minecraft:plains", "minecraft:forest", "minecraft:desert", "minecraft:taiga",
		"minecraft:plains", "minecraft:forest", "minecraft:meadow", "minecraft:birch_forest",
	}
	var last string
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := 2 + (i & 3)
		y := 2 + ((i >> 2) & 3)
		z := 2 + ((i >> 4) & 3)
		last = bs.FuzzyBiomeAt(x, y, z)
	}
	if last == "unreachable" {
		b.Fatal("unreachable")
	}
}

func r1503IntPtr(v int) *int { return &v }
