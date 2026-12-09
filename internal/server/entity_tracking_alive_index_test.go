//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func TestTrackedAliveIndexLowHighAndReset(t *testing.T) {
	var index trackedAliveIndex

	index.set(world.DimensionOverworld, 0, 1.25, -2.5)
	pos, ok := index.get(world.DimensionOverworld, 0)
	if !ok || pos.x != 1.25 || pos.z != -2.5 {
		t.Fatalf("low-ID lookup = (%+v, %v), want (1.25, -2.5, true)", pos, ok)
	}
	if _, ok := index.get(world.DimensionNether, 0); ok {
		t.Fatal("low-ID lookup ignored dimension")
	}
	if len(index.low) != trackedAliveInitialSlots {
		t.Fatalf("initial low-ID slots = %d, want %d", len(index.low), trackedAliveInitialSlots)
	}

	index.set(world.DimensionOverworld, 5000, 5.5, 6.5)
	pos, ok = index.get(world.DimensionOverworld, 5000)
	if !ok || pos.x != 5.5 || pos.z != 6.5 {
		t.Fatalf("grown low-ID lookup = (%+v, %v), want (5.5, 6.5, true)", pos, ok)
	}
	if len(index.low) < 5001 || len(index.low) >= trackedIDBitsetSize {
		t.Fatalf("grown low-ID slots = %d", len(index.low))
	}

	highID := int32(trackedIDBitsetSize + 7)
	index.set(world.DimensionEnd, highID, 10.5, 20.5)
	pos, ok = index.get(world.DimensionEnd, highID)
	if !ok || pos.x != 10.5 || pos.z != 20.5 {
		t.Fatalf("high-ID lookup = (%+v, %v), want (10.5, 20.5, true)", pos, ok)
	}

	index.reset()
	if _, ok := index.get(world.DimensionOverworld, 0); ok {
		t.Fatal("reset retained low-ID entry")
	}
	if _, ok := index.get(world.DimensionEnd, highID); ok {
		t.Fatal("reset retained high-ID entry")
	}

	index.set(world.DimensionNether, 1, 3.75, 4.75)
	pos, ok = index.get(world.DimensionNether, 1)
	if !ok || pos.x != 3.75 || pos.z != 4.75 {
		t.Fatalf("lookup after reset = (%+v, %v), want (3.75, 4.75, true)", pos, ok)
	}
}
