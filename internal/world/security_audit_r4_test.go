package world

import (
	"math"
	"testing"
)

func TestSecurityR4DenseChunkScanCount(t *testing.T) {
	if n, ok := denseChunkScanCount(0, 0, 0, 0); !ok || n != 1 {
		t.Fatalf("1x1 = (%d, %v), want (1, true)", n, ok)
	}
	if n, ok := denseChunkScanCount(0, 31, 0, 31); !ok || n != maxDenseChunkScan {
		t.Fatalf("32x32 = (%d, %v), want (%d, true)", n, ok, maxDenseChunkScan)
	}
	if _, ok := denseChunkScanCount(0, 32, 0, 31); ok {
		t.Fatal("33x32 should fall back to sparse scan")
	}
	if _, ok := denseChunkScanCount(math.MinInt>>4, math.MaxInt>>4, 0, 0); ok {
		t.Fatal("extreme X range should fall back to sparse scan without overflow")
	}
	if _, ok := denseChunkScanCount(0, 0, math.MinInt>>4, math.MaxInt>>4); ok {
		t.Fatal("extreme Z range should fall back to sparse scan without overflow")
	}
}

func TestSecurityR4SparseFallbackCollectAndScan(t *testing.T) {
	const testState uint16 = 42
	chunk := NewChunk(0, 0)
	chunk.SetBlockState(1, 10, 2, testState)

	outside := NewChunk(100, 100)
	outside.SetBlockState(0, 10, 0, testState)

	w := &World{
		chunks: map[ChunkPos]*Chunk{
			{X: 0, Z: 0}:     chunk,
			{X: 100, Z: 100}: outside,
		},
	}

	var table [65536]uint8
	table[testState] = 1
	var dst [4]MatchedBlock
	// Bounding box spans > maxDenseChunkScan chunks and excludes (100, 100).
	n, extra := w.CollectLoadedByTable(-10000, 0, -10000, 1000, 20, 1000, &table, dst[:])
	if n != 1 || len(extra) != 0 {
		t.Fatalf("CollectLoadedByTable got n=%d extra=%d, want n=1 extra=0", n, len(extra))
	}
	if dst[0].X != 1 || dst[0].Y != 10 || dst[0].Z != 2 || dst[0].State != testState {
		t.Fatalf("CollectLoadedByTable got %+v, want (1,10,2,%d)", dst[0], testState)
	}

	var visited []MatchedBlock
	w.ScanLoadedBox(-10000, 0, -10000, 1000, 20, 1000,
		func(s uint16) bool { return s == testState },
		func(x, y, z int, state uint16) {
			visited = append(visited, MatchedBlock{X: x, Y: y, Z: z, State: state})
		},
	)
	if len(visited) != 1 || visited[0] != dst[0] {
		t.Fatalf("ScanLoadedBox got %+v, want [%+v]", visited, dst[0])
	}

	// Extreme overflow-adjacent box should still work without panicking or OOM.
	visited = visited[:0]
	w.ScanLoadedBox(math.MinInt/2, 0, math.MinInt/2, math.MaxInt/2, 20, math.MaxInt/2,
		func(s uint16) bool { return s == testState },
		func(x, y, z int, state uint16) {
			visited = append(visited, MatchedBlock{X: x, Y: y, Z: z, State: state})
		},
	)
	if len(visited) != 2 {
		t.Fatalf("extreme ScanLoadedBox got %d matches, want 2", len(visited))
	}
}
