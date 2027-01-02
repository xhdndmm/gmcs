//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
)

func buildBenchChunk() *Chunk {
	c := NewChunk(0, 0)
	for x := 0; x < SectionSize; x++ {
		for z := 0; z < SectionSize; z++ {
			c.setBlockStateDirect(x, -64, z, BedrockBlock)
			for y := -63; y < 60; y++ {
				c.setBlockStateDirect(x, y, z, StoneBlock)
			}
			for y := 60; y < 63; y++ {
				c.setBlockStateDirect(x, y, z, DirtBlock)
			}
			c.setBlockStateDirect(x, 63, z, GrassBlock)
			if (x+z)%5 == 0 {
				c.setBlockStateDirect(x, 64, z, ShortGrassBlock)
			}
			if x == 8 && z == 8 {
				c.setBlockStateDirect(x, 64, z, TorchBlock)
			}
		}
	}
	// Carve a small cave under the surface for light propagation.
	for x := 4; x < 12; x++ {
		for z := 4; z < 12; z++ {
			for y := 48; y < 52; y++ {
				c.setBlockStateDirect(x, y, z, AirBlock)
			}
		}
	}
	c.setBlockStateDirect(7, 48, 7, TorchBlock)
	return c
}

func BenchmarkR2202LightComputeLocal(b *testing.B) {
	base := buildBenchChunk()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := &Chunk{X: base.X, Z: base.Z, dim: base.dim, biomes: base.biomes, sections: base.sections}
		c.computeLocalLight()
	}
}

func BenchmarkR2202LightUniformEmitter(b *testing.B) {
	base := buildBenchChunk()
	sec := &section{nonAir: SectionVolume}
	sec.storage.bits = 0
	sec.storage.uniform = GlowstoneBlock
	base.sections[6] = sec
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := &Chunk{X: base.X, Z: base.Z, dim: base.dim, biomes: base.biomes, sections: base.sections}
		c.computeLocalLight()
	}
}

func BenchmarkR2202LightPropagateAndRemove(b *testing.B) {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	c := buildBenchChunk()
	c.EnsureLight()
	w.mu.Lock()
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	w.mu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Place and remove a torch inside the carved cave.
		c.SetBlockState(8, 49, 8, TorchBlock)
		w.updateLight(8, 49, 8, AirBlock, TorchBlock)
		c.SetBlockState(8, 49, 8, AirBlock)
		w.updateLight(8, 49, 8, TorchBlock, AirBlock)
	}
}

func BenchmarkR2202SectionReadWrite(b *testing.B) {
	states := []uint16{AirBlock, StoneBlock, DirtBlock, GrassBlock, SandBlock, WaterBlock, OakLogBlock, OakLeavesBlock}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var s section
		for y := 0; y < 16; y++ {
			for z := 0; z < 16; z++ {
				for x := 0; x < 16; x++ {
					idx := blockIndex(x, y, z)
					s.setBlock(idx, states[(x+y+z)&7])
				}
			}
		}
		var sum uint16
		for idx := 0; idx < SectionVolume; idx++ {
			sum += s.blockState(idx)
		}
		_ = sum
	}
}

func BenchmarkR2202ChunkEncodePacket(b *testing.B) {
	c := buildBenchChunk()
	c.EnsureLight()
	buf := make([]byte, 0, chunkDataPacketCapacity)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf = AppendChunkDataPacket(buf[:0], c)
	}
	if len(buf) == 0 {
		b.Fatal("empty packet")
	}
}

func BenchmarkR2202Pathfind2D(b *testing.B) {
	grid := func(x, z int) (int, bool) {
		if x < -32 || x > 32 || z < -32 || z > 32 {
			return 0, false
		}
		// Wall with a gap at z=12.
		if x == 10 && z >= -5 && z <= 11 {
			return 0, false
		}
		return 64 + ((x + z) & 1), true
	}
	openable := func(x, z int) bool {
		return x == 10 && z == 12
	}
	terrainCost := func(x, z int) float64 {
		if x > 4 && x < 8 && z > 2 && z < 8 {
			return 4.0
		}
		return 0
	}
	limits := DefaultPathLimits()
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 22, Y: 64, Z: 6}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		path := FindPathWithCosts(grid, openable, terrainCost, from, goal, limits)
		if path == nil {
			b.Fatal("expected path")
		}
	}
}

type bench3DGrid struct{}

func (bench3DGrid) Passable(x, y, z int) bool {
	if x < -20 || x > 20 || y < 0 || y > 20 || z < -20 || z > 20 {
		return false
	}
	if x == 6 && y >= 2 && y <= 10 && z >= -6 && z <= 6 {
		return false
	}
	return true
}

func BenchmarkR2202Pathfind3D(b *testing.B) {
	var g bench3DGrid
	limits := DefaultPath3DLimits()
	from := PathNode{X: 0, Y: 5, Z: 0}
	goal := PathNode{X: 14, Y: 8, Z: 4}
	dst := make([]PathNode, 0, 64)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		path := FindPath3DCheckerInto(g, from, goal, limits, dst[:0])
		if path == nil {
			b.Fatal("expected path")
		}
		dst = path
	}
}

func BenchmarkR2202StorageCodecRoundtrip(b *testing.B) {
	c := buildBenchChunk()
	c.EnsureLight()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		compressed, err := encodeCompressedChunkPayload(c)
		if err != nil {
			b.Fatal(err)
		}
		decoded, err := zlibDecompress(compressed, maxChunkPayload)
		if err != nil {
			b.Fatal(err)
		}
		if len(decoded) == 0 {
			b.Fatal("empty decoded payload")
		}
	}
}
