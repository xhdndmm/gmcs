package world

import (
	"testing"
)

func r2008BuildMixedChunk(cx, cz int) *Chunk {
	c := NewChunk(cx, cz)
	// Fill underground with stone + deepslate + ores
	for y := WorldMinY; y < 0; y++ {
		for z := 0; z < SectionSize; z++ {
			for x := 0; x < SectionSize; x++ {
				state := DeepslateBlock
				if (x+y+z)%19 == 0 {
					state = DeepslateIronOreBlock
				} else if (x*3+y*7+z*11)%53 == 0 {
					state = DeepslateDiamondOre
				}
				c.setBlockStateDirect(x, y, z, state)
			}
		}
	}
	for y := 0; y < 60; y++ {
		for z := 0; z < SectionSize; z++ {
			for x := 0; x < SectionSize; x++ {
				state := StoneBlock
				if y >= 57 {
					state = DirtBlock
				}
				if y == 59 {
					state = GrassBlock
				}
				if (x+z)%7 == 0 && y == 50 {
					state = AirBlock
				}
				c.setBlockStateDirect(x, y, z, state)
			}
		}
	}
	// Open a small cave room at y=40..44 with a few torches
	for y := 40; y <= 44; y++ {
		for z := 3; z <= 12; z++ {
			for x := 3; x <= 12; x++ {
				c.setBlockStateDirect(x, y, z, AirBlock)
			}
		}
	}
	c.setBlockStateDirect(5, 40, 5, TorchBlock)
	c.setBlockStateDirect(10, 40, 10, TorchBlock)
	c.setBlockStateDirect(7, 44, 7, GlowstoneBlock)
	// Add a sparse canopy above ground
	for z := 4; z <= 10; z++ {
		for x := 4; x <= 10; x++ {
			if (x+z)%2 == 0 {
				c.setBlockStateDirect(x, 65, z, OakLeavesBlock)
			}
		}
	}
	// Add varied biomes
	var grid [16]uint16
	for i := range grid {
		grid[i] = uint16(i % 5)
	}
	c.biomes = grid
	return c
}

func BenchmarkR2008LocalLightCompute(b *testing.B) {
	c := r2008BuildMixedChunk(0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.computeLocalLight()
	}
}

func BenchmarkR2008LightPropagateRemove(b *testing.B) {
	w := &World{
		dimension: DimensionOverworld,
		chunks:    make(map[ChunkPos]*Chunk),
		dirty:     make(map[ChunkPos]struct{}),
	}
	for cz := -1; cz <= 1; cz++ {
		for cx := -1; cx <= 1; cx++ {
			c := r2008BuildMixedChunk(cx, cz)
			c.EnsureLight()
			w.chunks[ChunkPos{X: cx, Z: cz}] = c
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.updateLight(8, 41, 8, AirBlock, TorchBlock)
		w.updateLight(8, 41, 8, TorchBlock, AirBlock)
	}
}

func BenchmarkR2008ComputeColumn(b *testing.B) {
	c := r2008BuildMixedChunk(0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := i & 15
		z := (i >> 4) & 15
		c.mu.Lock()
		if c.heights != nil {
			idx := (z << 4) | x
			c.heights.top[idx] = 0
			c.heights.solid[idx] = 0
		}
		_ = c.columnLocked(x, z)
		c.mu.Unlock()
	}
}

func BenchmarkR2008AppendBiomes(b *testing.B) {
	var grid [16]uint16
	for i := range grid {
		grid[i] = uint16(i % 6)
	}
	var buf [64]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = appendBiomes(buf[:0], grid)
	}
}

func BenchmarkR2008CollectLoadedByTable(b *testing.B) {
	w := &World{
		dimension: DimensionOverworld,
		chunks:    make(map[ChunkPos]*Chunk),
		dirty:     make(map[ChunkPos]struct{}),
	}
	for cz := 0; cz < 2; cz++ {
		for cx := 0; cx < 2; cx++ {
			c := r2008BuildMixedChunk(cx, cz)
			w.chunks[ChunkPos{X: cx, Z: cz}] = c
		}
	}
	var table [65536]uint8
	table[TorchBlock] = 1
	table[GlowstoneBlock] = 1
	table[DeepslateDiamondOre] = 1
	var dst [128]MatchedBlock
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = w.CollectLoadedByTable(0, -64, 0, 31, 80, 31, &table, dst[:])
	}
}

func BenchmarkR2008ScanFlaggedBlocks(b *testing.B) {
	c := r2008BuildMixedChunk(0, 0)
	flags := make([]uint16, 65536)
	flags[TorchBlock] = 1
	flags[GlowstoneBlock] = 2
	flags[OakLeavesBlock] = 4
	flags[DeepslateDiamondOre] = 8
	sectionsOut := make([][2]int, 0, 32)
	blocksOut := make([]FlaggedBlock, 0, 128)
	pos := ChunkPos{X: 0, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sectionsOut, blocksOut = c.ScanFlaggedBlocks(pos, flags, 4, 1|2|8, 0, sectionsOut[:0], blocksOut[:0])
	}
}

func BenchmarkR2008EncodeChunkPayload(b *testing.B) {
	c := r2008BuildMixedChunk(0, 0)
	c.EnsureLight()
	dst := make([]byte, 0, 128*1024)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = encodeChunkPayloadInto(c, dst[:0])
	}
}
