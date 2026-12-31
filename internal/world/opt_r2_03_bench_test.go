package world

import (
	"testing"

	"gmcs/internal/registry"
)

func buildBenchWorld(b *testing.B) *World {
	b.Helper()
	w, err := Open(b.TempDir(), FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { ReleaseRegionHandlesUnder(w.dir) })
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			baseX, baseZ := cx*16, cz*16
			for x := 0; x < 16; x++ {
				for z := 0; z < 16; z++ {
					if (x+z)%7 == 0 {
						w.SetBlock(baseX+x, 64, baseZ+z, StoneBlock)
					}
					if (x*3+z)%11 == 0 {
						w.SetBlock(baseX+x, 63, baseZ+z, WaterBlock)
					}
				}
			}
		}
	}
	return w
}

func BenchmarkCollidesTerrain(b *testing.B) {
	w := buildBenchWorld(b)
	box := Box{MinX: 1.2, MinY: 64.0, MinZ: 1.2, MaxX: 1.8, MaxY: 65.8, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = w.Collides(box)
	}
}

func BenchmarkClipMoveTerrain(b *testing.B) {
	w := buildBenchWorld(b)
	box := Box{MinX: 1.2, MinY: 64.0, MinZ: 1.2, MaxX: 1.8, MaxY: 65.8, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = w.ClipMove(box, 1, -0.5)
	}
}

func BenchmarkSurfaceBelow(b *testing.B) {
	w := buildBenchWorld(b)
	box := Box{MinX: 1.2, MinY: 64.5, MinZ: 1.2, MaxX: 1.8, MaxY: 66.3, MaxZ: 1.8}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, _, _ = w.SurfaceBelow(box, 1.0)
	}
}

func BenchmarkHasLoadedFluid(b *testing.B) {
	w := buildBenchWorld(b)
	mask := registry.StateKindWater
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = w.HasLoadedFluid(-2, 60, -2, 6, 66, 6, mask)
	}
}

func BenchmarkAppendPackedIndices(b *testing.B) {
	var st sectionStorage
	st.bits = 2
	st.palette = []uint16{AirBlock, StoneBlock, DirtBlock, GrassBlock}
	st.data = make([]uint64, SectionVolume*2/64)
	for i := 0; i < SectionVolume; i++ {
		st.setWord(i, i&3)
	}
	dst := make([]byte, 0, 4096)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		dst = appendPackedIndices(dst[:0], &st, 4)
	}
	benchSink = dst
}

func BenchmarkAppendBiomesMulti(b *testing.B) {
	var grid [16]uint16
	for i := range grid {
		grid[i] = uint16(i % 4)
	}
	dst := make([]byte, 0, 128)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		dst = appendBiomes(dst[:0], grid)
	}
	benchSink = dst
}
