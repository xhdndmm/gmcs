package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkR1409HopperTargetPool(b *testing.B) {
	hopper := &hopperState{}
	hopper.slots[0] = item.Stack{ItemID: 1, Count: 16}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := r1409AcquireHopperTarget(nil, hopper)
		t.close()
	}
}

func BenchmarkR1409FurnaceTargetPool(b *testing.B) {
	furnace := &furnaceState{}
	furnace.slots[0] = item.Stack{ItemID: 1, Count: 8}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := r1409AcquireFurnaceTarget(nil, furnace)
		t.close()
	}
}

func BenchmarkR1409BrewingTargetPool(b *testing.B) {
	brewing := &brewingState{}
	brewing.slots[0] = item.Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := r1409AcquireBrewingTarget(nil, brewing)
		t.close()
	}
}

func BenchmarkR1409HopperProtectedBucket(b *testing.B) {
	bucketID, _ := registry.ItemID("minecraft:bucket")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = hopperProtectedBucket(bucketID)
		_ = hopperProtectedBucket(1)
	}
}

func BenchmarkR1409FurnaceStateWithLit(b *testing.B) {
	base, ok := registry.BlockStateIDs["minecraft:furnace"]
	if !ok {
		b.Skip("minecraft:furnace not in registry")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = furnaceStateWithLit(base, i&1 == 0)
	}
}

func BenchmarkR1409CraftGridWithWorking(b *testing.B) {
	backing := craftSlotBacking{state: newCraftingState(3)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = backing.gridWithWorking(nil)
	}
}
