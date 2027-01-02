package world

import (
	"testing"

	"gmcs/internal/registry"
)

func r2102NewCollisionTestWorld() *World {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	stone, err := registry.BlockStateID("minecraft:stone")
	if err != nil || stone == AirBlock {
		stone = 1
	}
	water, err := registry.BlockStateID("minecraft:water")
	if err != nil || water == AirBlock {
		water = 9
	}
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			ch := NewChunk(cx, cz)
			for ly := 0; ly < 16; ly++ {
				for lz := 0; lz < 16; lz++ {
					for lx := 0; lx < 16; lx++ {
						if ly < 8 {
							ch.SetBlockState(lx, ly, lz, stone)
						} else if ly == 8 && (lx+lz)%4 == 0 {
							ch.SetBlockState(lx, ly, lz, stone)
						} else if ly == 9 && (lx&1) == 0 && (lz&1) == 0 {
							ch.SetBlockState(lx, ly, lz, water)
						}
					}
				}
			}
			w.chunks[ChunkPos{X: cx, Z: cz}] = ch
		}
	}
	return w
}

func BenchmarkR2102Collides(b *testing.B) {
	w := r2102NewCollisionTestWorld()
	box := Box{MinX: 1.2, MinY: 8.1, MinZ: 1.2, MaxX: 1.8, MaxY: 9.9, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = w.Collides(box)
	}
	_ = sink
}

func BenchmarkR2102ClipMove(b *testing.B) {
	w := r2102NewCollisionTestWorld()
	box := Box{MinX: 1.2, MinY: 8.2, MinZ: 1.2, MaxX: 1.8, MaxY: 10.0, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		sink += w.ClipMove(box, 1, -0.5)
	}
	_ = sink
}

func BenchmarkR2102SurfaceBelow(b *testing.B) {
	w := r2102NewCollisionTestWorld()
	box := Box{MinX: 1.2, MinY: 9.0, MinZ: 1.2, MaxX: 1.8, MaxY: 10.8, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		y, _, _ := w.SurfaceBelow(box, 1.5)
		sink += y
	}
	_ = sink
}

func BenchmarkR2102CollectLoadedFluids(b *testing.B) {
	w := r2102NewCollisionTestWorld()
	var buf [32]FluidSample
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		n, _ := w.CollectLoadedFluids(-2, 0, -2, 3, 12, 3, registry.StateKindWater|registry.StateKindLava, buf[:])
		sink += n
	}
	_ = sink
}

func BenchmarkR2102HasLoadedFluid(b *testing.B) {
	w := r2102NewCollisionTestWorld()
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = w.HasLoadedFluid(-2, 0, -2, 3, 12, 3, registry.StateKindWater|registry.StateKindLava)
	}
	_ = sink
}
