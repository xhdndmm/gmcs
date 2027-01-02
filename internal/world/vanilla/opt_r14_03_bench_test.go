//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

func BenchmarkOptR1403GenerateBaseChunkOverworld(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	if warm, _, err := router.generateBaseChunk(0, 0); err != nil {
		b.Fatal(err)
	} else {
		warm.Release()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk, _, err := router.generateBaseChunk(i&7, (i>>3)&7)
		if err != nil {
			b.Fatal(err)
		}
		chunk.Release()
	}
}

func BenchmarkOptR1403GenerateBaseChunkNether(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		b.Fatal(err)
	}
	if warm, _, err := router.generateBaseChunk(0, 0); err != nil {
		b.Fatal(err)
	} else {
		warm.Release()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk, _, err := router.generateBaseChunk(i&7, (i>>3)&7)
		if err != nil {
			b.Fatal(err)
		}
		chunk.Release()
	}
}

func BenchmarkOptR1403NoiseImproved(b *testing.B) {
	r := NewXoroshiro(4321)
	n := NewImprovedNoise(r)
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&63) * 0.137
		y := float64((i>>6)&31) * 0.271
		z := float64((i>>11)&63) * 0.193
		sink += n.Noise(x, y, z)
	}
	if sink == -1e30 {
		b.Fatal(sink)
	}
}

func BenchmarkOptR1403BiomeColumn(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	source, err := router.Biomes()
	if err != nil {
		b.Fatal(err)
	}
	nodes := source.climateNodes()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		qx := (i & 15) * 4
		qz := ((i >> 4) & 15) * 4
		hint := -1
		for qy := -16; qy <= 79; qy++ {
			target := source.sample(nodes, qx, qy, qz)
			hint = source.tree.queryWithHint(&target, hint)
		}
		if hint < 0 {
			b.Fatal(hint)
		}
	}
}

func BenchmarkOptR1403AquiferCompute(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	sampler := router.NewChunkSampler(0, 0)
	aq := newAquifer(sampler)
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		x := i & 15
		z := (i >> 4) & 15
		for y := -60; y < 80; y += 2 {
			kind, def := aq.ComputeSubstance(x, y, z, -0.2)
			if def {
				sink++
			}
			sink += int(kind)
		}
	}
	if sink < 0 {
		b.Fatal(sink)
	}
}

func BenchmarkOptR1403BeardifierOffset(b *testing.B) {
	rigids := []beardRigid{
		{box: beardBox{MinX: 0, MinY: 60, MinZ: 0, MaxX: 10, MaxY: 70, MaxZ: 10}, terrainAdjustment: "minecraft:beard_thin", groundLevelDelta: 1},
		{box: beardBox{MinX: 12, MinY: 58, MinZ: -4, MaxX: 20, MaxY: 68, MaxZ: 6}, terrainAdjustment: "minecraft:beard_box", groundLevelDelta: 2},
		{box: beardBox{MinX: -8, MinY: 55, MinZ: 4, MaxX: 2, MaxY: 65, MaxZ: 14}, terrainAdjustment: "minecraft:bury", groundLevelDelta: 0},
	}
	pieces := []beardBox{
		{MinX: 4, MinY: 62, MinZ: 4, MaxX: 6, MaxY: 64, MaxZ: 6},
	}
	beard := NewBeardifier(rigids, pieces)
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := (i & 31) - 8
		y := 56 + ((i >> 5) & 15)
		z := ((i >> 9) & 31) - 8
		sink += beard.Offset(x, y, z)
	}
	if sink == -1e30 {
		b.Fatal(sink)
	}
}
