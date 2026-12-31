package world

import (
	"testing"
)

func openBenchWorldR4(b *testing.B, chunkRadius int) (*World, uint16) {
	b.Helper()
	w, err := Open(b.TempDir(), &FlatGenerator{})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })

	// Populate chunks in [-chunkRadius..chunkRadius].
	for cx := -chunkRadius; cx <= chunkRadius; cx++ {
		for cz := -chunkRadius; cz <= chunkRadius; cz++ {
			c, err := w.Chunk(cx, cz)
			if err != nil {
				b.Fatalf("Chunk(%d,%d): %v", cx, cz, err)
			}
			// Place a few target blocks (hoppers/markers) in some sections.
			if (cx+cz)&1 == 0 {
				c.SetBlockState(3, 64, 5, 2500)
				c.SetBlockState(11, 64, 9, 2500)
			}
			// Add a mixed palette section with 8-bit width.
			if cx == 0 && cz == 0 {
				for i := 0; i < 60; i++ {
					c.SetBlockState(i&15, 70+(i>>4), (i>>2)&15, uint16(1000+i))
				}
				c.SetBlockState(7, 71, 7, 2500)
			}
		}
	}
	return w, 2500
}

func BenchmarkR4BlockStatePositions(b *testing.B) {
	w, target := openBenchWorldR4(b, 3) // 7x7 = 49 chunks
	match := func(s uint16) bool { return s == target }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := w.BlockStatePositions(match)
		if len(res) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkR4BlockStatePositionsInRadius(b *testing.B) {
	w, target := openBenchWorldR4(b, 3)
	match := func(s uint16) bool { return s == target }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := w.BlockStatePositionsInRadius(0, 0, 24, match)
		if len(res) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkR4ChunkBlockStatePositions(b *testing.B) {
	w, target := openBenchWorldR4(b, 2)
	match := func(s uint16) bool { return s == target }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := w.ChunkBlockStatePositions(0, 0, match)
		if len(res) != 3 {
			b.Fatalf("got %d matches, want 3", len(res))
		}
	}
}

func BenchmarkR4ChunkBlockStatePositionsDirect16(b *testing.B) {
	w, err := Open(b.TempDir(), &FlatGenerator{})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer func() { _ = w.Close() }()
	c, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatalf("Chunk: %v", err)
	}
	// Force 16-bit direct mode by inserting > 256 distinct states.
	const target = uint16(9999)
	for i := 0; i < 300; i++ {
		c.SetBlockState(i&15, 80+(i>>8), (i>>4)&15, uint16(3000+i))
	}
	c.SetBlockState(5, 80, 5, target)
	c.SetBlockState(12, 81, 3, target)
	match := func(s uint16) bool { return s == target }

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := w.ChunkBlockStatePositions(0, 0, match)
		if len(res) != 2 {
			b.Fatalf("got %d matches, want 2", len(res))
		}
	}
}

func BenchmarkR4ChunkBlockStatePositionsUniform(b *testing.B) {
	w, err := Open(b.TempDir(), &FlatGenerator{})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer func() { _ = w.Close() }()
	c, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatalf("Chunk: %v", err)
	}
	si, _ := SectionIndex(96)
	const target = uint16(42)
	c.sections[si] = &section{
		storage: sectionStorage{bits: 0, uniform: target},
		nonAir:  SectionVolume,
	}
	match := func(s uint16) bool { return s == target }

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := w.ChunkBlockStatePositions(0, 0, match)
		if len(res) != SectionVolume {
			b.Fatalf("got %d matches, want %d", len(res), SectionVolume)
		}
	}
}

func BenchmarkR4BlockBoxNoLoad(b *testing.B) {
	w, _ := openBenchWorldR4(b, 1)
	var buf [8 * 8 * 8]uint16
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.BlockBoxNoLoad(-2, 60, -2, 8, 8, 8, buf[:])
	}
}

func BenchmarkR4BlockAtNoLoad(b *testing.B) {
	w, _ := openBenchWorldR4(b, 1)
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink += w.BlockAtNoLoad(i&15, 64, (i>>4)&15)
	}
	_ = sink
}

func BenchmarkR4BlockAt(b *testing.B) {
	w, _ := openBenchWorldR4(b, 1)
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink += w.BlockAt(i&15, 64, (i>>4)&15)
	}
	_ = sink
}

func BenchmarkR4SetBlockLoaded(b *testing.B) {
	w, _ := openBenchWorldR4(b, 1)
	// Toggle between two blocks with same light properties (no light BFS).
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state := uint16(1)
		if i&1 == 0 {
			state = 2
		}
		w.SetBlockLoaded(3, 64, 5, state)
	}
}

func BenchmarkR4PrefetchCached(b *testing.B) {
	w, _ := openBenchWorldR4(b, 2)
	positions := make([]ChunkPos, 0, 25)
	for cx := -2; cx <= 2; cx++ {
		for cz := -2; cz <= 2; cz++ {
			positions = append(positions, ChunkPos{X: cx, Z: cz})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Prefetch(positions)
	}
}
