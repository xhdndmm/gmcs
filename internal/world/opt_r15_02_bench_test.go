package world

import (
	"testing"
)

type r1502BenchGenerator struct{}

func (r1502BenchGenerator) GenerateChunk(cx, cz int) *Chunk {
	c := NewChunk(cx, cz)
	for lx := 0; lx < SectionSize; lx++ {
		for lz := 0; lz < SectionSize; lz++ {
			c.SetBlockState(lx, 60, lz, 1)
			c.SetBlockState(lx, 61, lz, 1)
			c.SetBlockState(lx, 62, lz, 2)
			c.SetBlockState(lx, 63, lz, 3)
		}
	}
	return c
}

func (r1502BenchGenerator) SurfaceY(x, z int) int { return 63 }

func (r1502BenchGenerator) Dimension() Dimension { return DimensionOverworld }

func BenchmarkR1502SurfacePathFeet(b *testing.B) {
	w, err := Open(b.TempDir(), r1502BenchGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	if _, err := w.Chunk(0, 0); err != nil {
		b.Fatal(err)
	}
	// Warm heightmap cache.
	_, _ = w.ColumnAt(4, 4)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := i & 15
		z := (i >> 4) & 15
		_, _ = surfacePathFeet(w, x, z, false)
	}
}

func BenchmarkR1502FindPath3D(b *testing.B) {
	grid := func(x, y, z int) bool {
		return y >= 0 && y <= 16 && x >= -32 && x <= 32 && z >= -32 && z <= 32
	}
	from := PathNode{X: 0, Y: 4, Z: 0}
	goal := PathNode{X: 16, Y: 8, Z: 12}
	limits := DefaultPath3DLimits()
	var dst []PathNode
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = FindPath3DInto(grid, from, goal, limits, dst)
	}
}

func BenchmarkR1502BlockEntityAtEmpty(b *testing.B) {
	c := NewChunk(0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = c.BlockEntityAt(i&15, 64, (i>>4)&15)
	}
}

func BenchmarkR1502ReadBlockEntityItemsEmpty(b *testing.B) {
	c := NewChunk(0, 0)
	var dst [27]ContainerItem
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = c.ReadBlockEntityItems(i&15, 64, (i>>4)&15, dst[:])
	}
}

func BenchmarkR1502BlockBoxNoLoad(b *testing.B) {
	w, err := Open(b.TempDir(), r1502BenchGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	c, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatal(err)
	}
	for y := 48; y < 64; y++ {
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				c.SetBlockState(x, y, z, uint16(1+((x+y+z)&3)))
			}
		}
	}
	dst := make([]uint16, 16*16*16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.BlockBoxNoLoad(0, 48, 0, 16, 16, 16, dst)
	}
}

func BenchmarkR1502BlockStatePositionsInRadius(b *testing.B) {
	w, err := Open(b.TempDir(), r1502BenchGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	for cx := -4; cx <= 4; cx++ {
		for cz := -4; cz <= 4; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatal(err)
			}
		}
	}
	match := func(st uint16) bool { return st == 9999 }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.BlockStatePositionsInRadius(8, 8, 8, match)
	}
}

func BenchmarkR1502CollectLoadedByTableUniform(b *testing.B) {
	w, err := Open(b.TempDir(), r1502BenchGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	c, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatal(err)
	}
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			for z := 0; z < 16; z++ {
				c.SetBlockState(x, y, z, 1)
			}
		}
	}
	var table [65536]uint8
	table[1] = 1
	dst := make([]MatchedBlock, 4096)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = w.CollectLoadedByTable(0, 0, 0, 15, 15, 15, &table, dst)
	}
}

func BenchmarkR1502DecodeCompactSection1Bit(b *testing.B) {
	c := NewChunk(0, 0)
	for i := 0; i < SectionVolume; i++ {
		if i&1 == 0 {
			c.SetBlockState(i&15, (i>>8)&15, (i>>4)&15, 1)
		}
	}
	payload := encodeChunkPayload(c)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := decodeChunkPayload(payload); err != nil {
			b.Fatal(err)
		}
	}
}
