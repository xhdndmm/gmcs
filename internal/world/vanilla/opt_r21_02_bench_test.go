package vanilla

import (
	"testing"
)

func r2102NewOverworldRouter(b *testing.B) *Router {
	b.Helper()
	data, err := Load()
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 12345)
	if err != nil {
		b.Fatalf("NewRouter failed: %v", err)
	}
	return router
}

func BenchmarkR2102AquiferComputeSubstance(b *testing.B) {
	router := r2102NewOverworldRouter(b)
	sampler := router.NewChunkSampler(0, 0)
	aq := sampler.Aquifer()
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		x := i & 15
		z := (i >> 4) & 15
		y := ((i >> 8) & 63) - 48
		k, _ := aq.ComputeSubstance(x, y, z, -0.5)
		sink ^= uint8(k)
	}
	_ = sink
}

func BenchmarkR2102BiomeAt(b *testing.B) {
	router := r2102NewOverworldRouter(b)
	biomes, err := router.Biomes()
	if err != nil {
		b.Fatalf("Biomes failed: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		qx := (i & 31) - 16
		qy := ((i >> 5) & 15) - 8
		qz := ((i >> 9) & 31) - 16
		sink += len(biomes.BiomeAt(qx, qy, qz))
	}
	_ = sink
}

func BenchmarkR2102CarveChunk(b *testing.B) {
	router := r2102NewOverworldRouter(b)
	biomes, err := router.Biomes()
	if err != nil {
		b.Fatalf("Biomes failed: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cx := i & 7
		cz := (i >> 3) & 7
		chunk, _, err := router.generateBaseChunkWithBeard(cx, cz, nil)
		if err != nil {
			b.Fatalf("generateBaseChunkWithBeard failed: %v", err)
		}
		chunk.Release()
	}
	_ = biomes
}
