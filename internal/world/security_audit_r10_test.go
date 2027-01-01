//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"
	"testing"

	"gmcs/internal/registry"
)

func TestSecurityR10SpanExceedsOverflowFree(t *testing.T) {
	if !spanExceeds(math.MinInt, math.MaxInt, 128) {
		t.Fatal("expected full int range to exceed limit")
	}
	if !spanExceeds(-10, math.MaxInt, 128) {
		t.Fatal("expected negative-to-max span to exceed limit")
	}
	if spanExceeds(10, 5, 128) {
		t.Fatal("expected inverted range to return false")
	}
	if spanExceeds(0, 128, 128) {
		t.Fatal("expected exact limit span to return false")
	}
	if !spanExceeds(0, 129, 128) {
		t.Fatal("expected limit+1 span to return true")
	}
}

func TestSecurityR10CollisionNilAndExtremeCoords(t *testing.T) {
	var nilWorld *World
	box := Box{MinX: 0, MinY: 64, MinZ: 0, MaxX: 1, MaxY: 65, MaxZ: 1}

	if nilWorld.Collides(box) {
		t.Fatal("expected nil world Collides to return false")
	}
	if got := nilWorld.ClipMove(box, 0, 1); got != 0 {
		t.Fatalf("expected nil world ClipMove to return 0, got %v", got)
	}
	if _, _, ok := nilWorld.SurfaceBelow(box, 1); ok {
		t.Fatal("expected nil world SurfaceBelow to return false")
	}
	var buf [4]uint16
	if _, ok := nilWorld.collisionColumn(buf[:], 0, 64, 65, 0); ok {
		t.Fatal("expected nil world collisionColumn to return false")
	}

	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	nanBox := Box{MinX: math.NaN(), MinY: 64, MinZ: 0, MaxX: 1, MaxY: 65, MaxZ: 1}
	if w.Collides(nanBox) {
		t.Fatal("expected NaN box Collides to return false")
	}
	if got := w.ClipMove(box, 1, math.Inf(-1)); got != 0 {
		t.Fatalf("expected Inf ClipMove to return 0, got %v", got)
	}

	// Extreme integer coordinates must not overflow or panic in fluid scans.
	var samples [4]FluidSample
	const wantFluid = registry.StateKind(1)
	if n, extra := w.CollectLoadedFluids(math.MaxInt-10, 64, 0, math.MaxInt, 65, 1, wantFluid, samples[:]); n != 0 || len(extra) != 0 {
		t.Fatalf("expected extreme CollectLoadedFluids to return empty, got (%d, %d)", n, len(extra))
	}
	if w.HasLoadedFluid(math.MaxInt-10, 64, 0, math.MaxInt, 65, 1, wantFluid) {
		t.Fatal("expected extreme HasLoadedFluid to return false")
	}
}

func TestSecurityR10SectionIndexRangeBounds(t *testing.T) {
	s1, s2, ok := sectionIndexRange(WorldMinY-100, WorldMinY+WorldHeight+100)
	if !ok || s1 != 0 || s2 != SectionCount-1 {
		t.Fatalf("expected clamped [0, %d], got (%d, %d, %v)", SectionCount-1, s1, s2, ok)
	}
	if _, _, ok := sectionIndexRange(100, 50); ok {
		t.Fatal("expected inverted section range to return ok=false")
	}
}

func TestSecurityR10MalformedSectionStorageNoPanic(t *testing.T) {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	chunk := &Chunk{}
	// Intentionally malformed section: bits=4, empty data, empty palette.
	sec := &section{
		storage: sectionStorage{
			bits:    4,
			data:    nil,
			palette: nil,
		},
	}
	chunk.sections[0] = sec
	w.chunks[ChunkPos{X: 0, Z: 0}] = chunk

	box := Box{MinX: 0, MinY: float64(WorldMinY), MinZ: 0, MaxX: 1, MaxY: float64(WorldMinY + 2), MaxZ: 1}
	_ = w.Collides(box)
	_ = w.ClipMove(box, 1, -1)
	_, _, _ = w.SurfaceBelow(box, 1)
	_ = w.HasLoadedFluid(0, WorldMinY, 0, 1, WorldMinY+2, 1, registry.StateKind(1))
}
