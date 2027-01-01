package world

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"math"
	"testing"
)

func TestSecurityR6DecodeBlockEntitiesBounds(t *testing.T) {
	chunk := NewChunk(0, 0)
	const storageVer uint16 = 15

	// Negative or out-of-bounds offset must error cleanly without panic.
	if _, err := decodeBlockEntities([]byte{1, 2, 3}, -1, chunk, storageVer); err == nil {
		t.Fatal("expected error for negative offset")
	}
	if _, err := decodeBlockEntities([]byte{1, 2, 3}, 3, chunk, storageVer); err == nil {
		t.Fatal("expected error for offset at len(payload)")
	}

	// Huge declared count with tiny payload must be rejected immediately.
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buf[:], 1_000_000)
	payload := append(buf[:n], 0, 0, 0)
	if _, err := decodeBlockEntities(payload, 0, chunk, storageVer); err == nil {
		t.Fatal("expected error for oversized block entity count")
	}
}

func TestSecurityR6ZlibDecompressIntoLimits(t *testing.T) {
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write([]byte("hello")); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}

	if _, err := zlibDecompressInto(compressed.Bytes(), nil, 0); err == nil {
		t.Fatal("expected error for limit == 0")
	}
	if _, err := zlibDecompressInto(compressed.Bytes(), nil, -5); err == nil {
		t.Fatal("expected error for negative limit")
	}
	out, err := zlibDecompressInto(compressed.Bytes(), nil, math.MaxInt)
	if err != nil {
		t.Fatalf("unexpected error for math.MaxInt limit: %v", err)
	}
	if string(out) != "hello" {
		t.Fatalf("got %q, want %q", string(out), "hello")
	}
}

func TestSecurityR6RemoveBlockEntityOutOfRangeY(t *testing.T) {
	chunk := NewChunk(0, 0)
	// Must not panic or mis-index for out-of-range Y coordinates.
	chunk.RemoveBlockEntity(0, WorldMinY-1, 0)
	chunk.RemoveBlockEntity(0, WorldMinY+WorldHeight, 0)
	chunk.RemoveBlockEntity(0, math.MinInt, 0)
	chunk.RemoveBlockEntity(0, math.MaxInt, 0)
}

func TestSecurityR6ChunkBoundsAndOverflow(t *testing.T) {
	chunk := NewChunk(0, 0)

	// CopyColumn with extreme signed Y span must clamp to len(dst) instead of overflowing signed y2-y1+1.
	dst := make([]uint16, 4)
	if got := chunk.CopyColumn(0, math.MinInt, math.MaxInt, 0, dst); got != len(dst) {
		t.Fatalf("CopyColumn extreme span returned %d, want %d", got, len(dst))
	}

	// SampleSectionStates with nil coords or OOB local coords must not panic.
	if got := chunk.SampleSectionStates(0, nil); got != [3]uint16{} {
		t.Fatalf("SampleSectionStates(nil) = %v, want zero", got)
	}
	oob := [3][3]int{{-1, 0, 0}, {0, SectionSize, 0}, {0, 0, 999}}
	_ = chunk.SampleSectionStates(0, &oob)

	// ColumnBiome with negative or >= SectionSize coords must return BiomePlains without panic.
	if got := chunk.ColumnBiome(-1, 0); got != BiomePlains {
		t.Fatalf("ColumnBiome(-1, 0) = %d, want BiomePlains", got)
	}
	if got := chunk.ColumnBiome(0, SectionSize); got != BiomePlains {
		t.Fatalf("ColumnBiome(0, 16) = %d, want BiomePlains", got)
	}
}

func TestSecurityR6LightNilAndTruncatedGuards(t *testing.T) {
	var nilWorld *World
	if u := nilWorld.prepareLightUpdate(0, 0, 0, 0, 0); u != nil {
		t.Fatal("expected nil updater for nil world")
	}

	w := &World{
		chunks: make(map[ChunkPos]*Chunk),
	}
	if u := w.prepareLightUpdate(0, WorldMinY-10, 0, 0, 0); u != nil {
		t.Fatal("expected nil updater for out-of-range Y")
	}

	// Truncated light slices must not panic during boundary seeding.
	c := NewChunk(0, 0)
	nb := NewChunk(1, 0)
	c.light = &chunkLight{sky: make([]byte, 4), block: make([]byte, 4)}
	nb.light = &chunkLight{sky: make([]byte, 4), block: make([]byte, 4)}
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	w.chunks[ChunkPos{X: 1, Z: 0}] = nb
	w.seedChunkBoundaryLight(c)
}

func TestSecurityR6PathfindOverflowAndNonFiniteCosts(t *testing.T) {
	if got := manhattanDistance(math.MinInt, 0, math.MaxInt, 0); got < 0 {
		t.Fatalf("manhattanDistance overflowed to negative: %d", got)
	}
	h := pathHeuristic(PathNode{X: math.MinInt, Y: math.MinInt, Z: math.MinInt}, PathNode{X: math.MaxInt, Y: math.MaxInt, Z: math.MaxInt})
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 {
		t.Fatalf("pathHeuristic returned invalid value: %v", h)
	}

	// Nil grid must return nil cleanly.
	if got := FindPathWithCosts(nil, nil, nil, PathNode{}, PathNode{X: 1}, PathLimits{MaxNodes: math.MaxInt, MaxRange: math.MaxInt}); got != nil {
		t.Fatalf("expected nil path for nil grid, got %v", got)
	}

	// NaN/Inf terrainCost and OpenableCost must not poison A* or panic.
	grid := func(x, z int) (int, bool) { return 0, true }
	badCost := func(x, z int) float64 {
		if x == 1 {
			return math.NaN()
		}
		if x == 2 {
			return math.Inf(1)
		}
		return 0
	}
	path := FindPathWithCosts(grid, nil, badCost, PathNode{X: 0, Y: 0, Z: 0}, PathNode{X: 3, Y: 0, Z: 0}, PathLimits{
		MaxNodes:     math.MaxInt,
		MaxRange:     math.MaxInt,
		MaxStepUp:    1,
		MaxFall:      3,
		OpenableCost: math.NaN(),
	})
	if len(path) == 0 {
		t.Fatal("expected valid path despite NaN/Inf cost inputs")
	}
}
