package world

import (
	"testing"

	"gmcs/internal/registry"
)

func r1402BuildTestWorld(b *testing.B) (*World, *Chunk) {
	b.Helper()
	w, err := Open(b.TempDir(), nil)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	c := NewChunk(0, 0)
	for lx := 0; lx < SectionSize; lx++ {
		for lz := 0; lz < SectionSize; lz++ {
			for y := 0; y < 60; y++ {
				if y == 59 {
					c.SetBlockState(lx, y, lz, GrassBlock)
				} else if y >= 56 {
					c.SetBlockState(lx, y, lz, DirtBlock)
				} else if y == 0 {
					c.SetBlockState(lx, y, lz, BedrockBlock)
				} else {
					c.SetBlockState(lx, y, lz, StoneBlock)
				}
			}
			// A small cave cavity for light propagation and 3D pathfinding.
			if lx >= 4 && lx <= 11 && lz >= 4 && lz <= 11 {
				for y := 45; y <= 50; y++ {
					c.SetBlockState(lx, y, lz, AirBlock)
				}
			}
		}
	}
	// Place a few torches and water blocks.
	c.SetBlockState(8, 45, 8, TorchBlock)
	c.SetBlockState(5, 45, 5, GlowstoneBlock)
	for lx := 1; lx <= 3; lx++ {
		for lz := 1; lz <= 3; lz++ {
			c.SetBlockState(lx, 59, lz, WaterBlock)
		}
	}
	w.mu.Lock()
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	w.mu.Unlock()
	return w, c
}

func BenchmarkOptR1402SectionAt(b *testing.B) {
	_, c := r1402BuildTestWorld(b)
	sec := c.sections[(58-WorldMinY)>>4]
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink ^= sec.storage.at(i & (SectionVolume - 1))
	}
	_ = sink
}

func BenchmarkOptR1402ChunkGetBlockState(b *testing.B) {
	_, c := r1402BuildTestWorld(b)
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink ^= c.getBlockStateLocked(i&15, 45+(i&15), (i>>4)&15)
	}
	_ = sink
}

func BenchmarkOptR1402ChunkCopyColumn(b *testing.B) {
	_, c := r1402BuildTestWorld(b)
	var buf [32]uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.CopyColumn(i&15, 40, 71, (i>>4)&15, buf[:])
	}
}

func BenchmarkOptR1402ComputeLocalLight(b *testing.B) {
	_, c := r1402BuildTestWorld(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.computeLocalLight()
	}
}

func BenchmarkOptR1402LightUpdate(b *testing.B) {
	w, c := r1402BuildTestWorld(b)
	c.EnsureLight()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			w.updateLight(8, 45, 8, TorchBlock, AirBlock)
		} else {
			w.updateLight(8, 45, 8, AirBlock, TorchBlock)
		}
	}
}

func BenchmarkOptR1402SurfaceBelow(b *testing.B) {
	w, _ := r1402BuildTestWorld(b)
	box := Box{MinX: 6.2, MinY: 60.0, MinZ: 6.2, MaxX: 6.8, MaxY: 61.8, MaxZ: 6.8}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.SurfaceBelow(box, 0.5)
	}
}

func BenchmarkOptR1402CollectLoadedFluids(b *testing.B) {
	w, _ := r1402BuildTestWorld(b)
	var dst [16]FluidSample
	want := registry.StateKindWater
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.CollectLoadedFluids(0, 56, 0, 6, 62, 6, want, dst[:])
	}
}

func BenchmarkOptR1402FindPath(b *testing.B) {
	grid := func(x, z int) (int, bool) {
		if x < 0 || x >= 32 || z < 0 || z >= 32 {
			return 0, false
		}
		if x == 16 && z >= 4 && z <= 24 {
			return 0, false
		}
		return 64, true
	}
	limits := DefaultPathLimits()
	from := PathNode{X: 2, Y: 64, Z: 16}
	goal := PathNode{X: 28, Y: 64, Z: 16}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FindPath(grid, from, goal, limits)
	}
}

func BenchmarkOptR1402FindPath3D(b *testing.B) {
	grid := func(x, y, z int) bool {
		if x < 0 || x >= 24 || y < 0 || y >= 16 || z < 0 || z >= 24 {
			return false
		}
		if x == 12 && z >= 3 && z <= 18 && y < 12 {
			return false
		}
		return true
	}
	limits := DefaultPath3DLimits()
	from := PathNode{X: 2, Y: 4, Z: 10}
	goal := PathNode{X: 20, Y: 4, Z: 10}
	var dst []PathNode
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = FindPath3DInto(grid, from, goal, limits, dst[:0])
	}
}

func BenchmarkOptR1402StorageEncodeDecode(b *testing.B) {
	_, c := r1402BuildTestWorld(b)
	c.EnsureLight()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		payload := encodeChunkPayload(c)
		if _, err := decodeChunkPayload(payload); err != nil {
			b.Fatalf("decodeChunkPayload: %v", err)
		}
	}
}
