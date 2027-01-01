//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"
	"testing"
)

func TestSecurityR7Path3DOverflowNilGridAndCosts(t *testing.T) {
	if got := FindPath3D(nil, PathNode{}, PathNode{X: 1}, DefaultPath3DLimits()); got != nil {
		t.Fatalf("expected nil for nil grid, got %v", got)
	}
	if got := FindPath3DWithCosts(nil, nil, PathNode{}, PathNode{X: 1}, DefaultPath3DLimits()); got != nil {
		t.Fatalf("expected nil for nil grid with costs, got %v", got)
	}

	// Signed overflow in Chebyshev distance must not bypass MaxRange.
	if d := path3DChebyshev(PathNode{X: math.MinInt}, PathNode{X: math.MaxInt}); d == 0 || d <= 48 {
		t.Fatalf("expected huge uint64 Chebyshev distance, got %d", d)
	}
	alwaysOpen := func(x, y, z int) bool { return true }
	if got := FindPath3D(alwaysOpen, PathNode{X: math.MinInt32}, PathNode{X: math.MaxInt32}, DefaultPath3DLimits()); got != nil {
		t.Fatalf("expected nil for out-of-range coordinates, got %v", got)
	}
	if got := FindPath3D(alwaysOpen, PathNode{X: math.MinInt}, PathNode{X: math.MaxInt}, DefaultPath3DLimits()); got != nil {
		t.Fatalf("expected nil for int64-extreme coordinates, got %v", got)
	}

	// Huge MaxNodes/MaxRange must be capped without panic or OOM.
	hugeLimits := Path3DLimits{MaxNodes: math.MaxInt / 2, MaxRange: math.MaxInt / 2, AllowVertical: true}
	if got := FindPath3D(alwaysOpen, PathNode{0, 0, 0}, PathNode{2, 0, 0}, hugeLimits); got == nil {
		t.Fatal("expected valid short path with capped limits")
	}

	// NaN and +Inf terrain/openable/jump costs must not poison A* scores.
	cost := &Path3DCost{
		Terrain:      func(x, y, z int) float64 { return math.Inf(1) },
		Openable:     func(x, y, z int) bool { return true },
		OpenableCost: math.NaN(),
		JumpCost:     math.Inf(1),
	}
	if got := FindPath3DWithCosts(alwaysOpen, cost, PathNode{0, 0, 0}, PathNode{2, 0, 0}, DefaultPath3DLimits()); got == nil {
		t.Fatal("expected valid path when non-finite costs are ignored")
	}
}

func TestSecurityR7SectionStorageBounds(t *testing.T) {
	var st sectionStorage
	if got := st.at(-1); got != AirBlock {
		t.Fatalf("expected AirBlock for negative index, got %d", got)
	}
	if got := st.at(SectionVolume); got != AirBlock {
		t.Fatalf("expected AirBlock for OOB index, got %d", got)
	}
	corrupt := sectionStorage{bits: 1, palette: []uint16{0}, data: nil}
	if got := corrupt.at(0); got != AirBlock {
		t.Fatalf("expected AirBlock for empty data, got %d", got)
	}
	if _, ok := corrupt.uniformState(); !ok {
		t.Fatal("expected empty data uniformState to return safely")
	}
	corruptIdx := sectionStorage{bits: 1, palette: []uint16{0}, data: make([]uint64, SectionVolume/64)}
	corruptIdx.data[0] = 1
	if got := corruptIdx.at(0); got != AirBlock {
		t.Fatalf("expected AirBlock for OOB palette index, got %d", got)
	}
	if _, ok := corruptIdx.uniformState(); ok {
		t.Fatal("expected uniformState to reject OOB palette index")
	}
}

func TestSecurityR7StorageScanRegionOverflowAndReadStoredNameBounds(t *testing.T) {
	header := make([]byte, regionHeaderSize)
	// fileSize large enough that uint32((fileSize + 4095) / 4096) would wrap to 0.
	if _, _, err := scanRegionUsedInto(header, int64(1)<<44, nil); err == nil {
		t.Fatal("expected error for oversized region fileSize that would truncate uint32")
	}
	if _, _, err := scanRegionUsedInto(header, math.MaxInt64, nil); err == nil {
		t.Fatal("expected error for MaxInt64 region fileSize")
	}
	if _, _, err := readStoredName([]byte{0x01, 'a'}, -1, "test"); err == nil {
		t.Fatal("expected error for negative offset in readStoredName")
	}
	if _, _, err := readStoredName([]byte{0x01, 'a'}, 99, "test"); err == nil {
		t.Fatal("expected error for OOB offset in readStoredName")
	}
}
