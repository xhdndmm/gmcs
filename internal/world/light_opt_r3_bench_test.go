//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func BenchmarkComputeLocalLightVanilla(b *testing.B) {
	generator, err := NewGenerator(DimensionOverworld, 4321)
	if err != nil {
		b.Fatal(err)
	}
	const numChunks = 16
	chunks := make([]*Chunk, numChunks)
	for i := 0; i < numChunks; i++ {
		chunks[i] = generator.GenerateChunk(i%4, i/4)
	}
	b.ReportAllocs()
	b.ResetTimer()
	i := 0
	for b.Loop() {
		c := chunks[i%numChunks]
		c.computeLocalLight()
		i++
	}
}

func BenchmarkComputeLocalLightOverhangAndGlowstone(b *testing.B) {
	chunk := NewChunk(0, 0)
	// Stone floor + roof with hole + glowstone inside to trigger both sky spread and block BFS
	for x := 0; x < SectionSize; x++ {
		for z := 0; z < SectionSize; z++ {
			for y := 0; y < 60; y++ {
				chunk.SetBlockState(x, y, z, StoneBlock)
			}
			if x < 12 || z < 12 {
				chunk.SetBlockState(x, 72, z, StoneBlock)
			}
		}
	}
	chunk.SetBlockState(4, 65, 4, GlowstoneBlock)
	chunk.SetBlockState(11, 63, 11, GlowstoneBlock)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		chunk.computeLocalLight()
	}
}

func BenchmarkSeedChunkBoundaryLight(b *testing.B) {
	instance, err := Open(b.TempDir(), FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer instance.Close()
	c0, err := instance.Chunk(0, 0)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := instance.Chunk(1, 0); err != nil {
		b.Fatal(err)
	}
	if _, err := instance.Chunk(-1, 0); err != nil {
		b.Fatal(err)
	}
	if _, err := instance.Chunk(0, 1); err != nil {
		b.Fatal(err)
	}
	if _, err := instance.Chunk(0, -1); err != nil {
		b.Fatal(err)
	}
	c0.SetBlockState(15, 65, 8, GlowstoneBlock)
	c0.SetBlockState(0, 65, 8, GlowstoneBlock)
	c0.computeLocalLight()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		instance.seedChunkBoundaryLight(c0)
	}
}
