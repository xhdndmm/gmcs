package vanilla

import (
	"testing"
)

func BenchmarkR2303AquiferComputeSubstance(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("Load: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatalf("NewRouter: %v", err)
	}
	sampler := router.NewChunkSampler(0, 0)
	aquifer := sampler.Aquifer()
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		for y := -60; y <= 60; y += 2 {
			for z := 0; z < 16; z += 2 {
				for x := 0; x < 16; x += 2 {
					kind, def := aquifer.ComputeSubstance(x, y, z, -0.05)
					if def {
						sink++
					} else {
						sink += int(kind)
					}
				}
			}
		}
	}
	_ = sink
}

func BenchmarkR2303BiomeTreeQuery(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("Load: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatalf("NewRouter: %v", err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		b.Fatalf("Biomes: %v", err)
	}
	targets := make([]climateTarget, 0, 256)
	nodes := biomes.climateNodes()
	for qx := -8; qx < 8; qx++ {
		for qz := -8; qz < 8; qz++ {
			targets = append(targets, biomes.sample(nodes, qx*4, 16, qz*4))
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		t := &targets[i&255]
		sink += biomes.tree.queryWithHint(t, -1)
	}
	_ = sink
}

func BenchmarkR2303CarveChunk(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("Load: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatalf("NewRouter: %v", err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		b.Fatalf("Biomes: %v", err)
	}
	sampler := router.NewChunkSampler(0, 0)
	base := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	for i := range base.blocks {
		base.blocks[i] = stoneID
	}
	for i := range base.heights {
		base.heights[i] = 64
		base.oceanHeights[i] = 64
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := base.cloneTerrain()
		if err := router.carveChunk(c, sampler, biomes); err != nil {
			b.Fatalf("carveChunk: %v", err)
		}
		c.Release()
	}
}

func BenchmarkR2303ChunkGenBase(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("Load: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatalf("NewRouter: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cx := i % 4
		cz := (i / 4) % 4
		chunk, _, err := router.generateBaseChunkWithBeard(cx, cz, nil)
		if err != nil {
			b.Fatalf("generateBaseChunkWithBeard: %v", err)
		}
		chunk.Release()
	}
}

func BenchmarkR2303FeatureReplay(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	dirtID := internBlock(SurfaceBlock{Name: "minecraft:dirt"})
	airID := blockIDAir
	writes := make([]compactFeatureWrite, 0, 12000)
	for y := 0; y < 64; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x += 2 {
				id := stoneID
				if (x+y+z)&3 == 0 {
					id = dirtID
				} else if (x+y+z)&7 == 1 {
					id = airID
				}
				writes = append(writes, compactFeatureWrite{
					x: int32(x), y: int32(y), z: int32(z), blockID: id,
				})
			}
		}
	}
	res := &featureResult{writes: writes}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		replayCompactWrites(chunk, res)
	}
}

// replayCompactWrites delegates to the production replayFeatureWrites helper in feature_region.go.
func replayCompactWrites(chunk *GeneratedChunk, res *featureResult) {
	replayFeatureWrites(chunk, res.writes)
}
