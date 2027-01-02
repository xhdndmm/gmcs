package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR2206FurnaceLitLookup(b *testing.B) {
	furnaceState, _ := registry.BlockStateIDs["minecraft:furnace"]
	stoneState, _ := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = furnaceLitOf(furnaceState)
		sink = furnaceLitOf(stoneState)
	}
	_ = sink
}

func BenchmarkR2206IsWaterBlockState(b *testing.B) {
	waterState, _ := registry.BlockStateIDs["minecraft:water"]
	stoneState, _ := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = isWaterBlockState(waterState)
		sink = isWaterBlockState(stoneState)
	}
	_ = sink
}

func BenchmarkR2206OrientPlacementPlain(b *testing.B) {
	stoneState, _ := registry.BlockStateIDs["minecraft:stone"]
	use := protocol.UseItemOn{Direction: 1, CursorY: 1.0}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		st, _, _ := orientPlacement("minecraft:stone", stoneState, 0, 0, use)
		sink = st
	}
	_ = sink
}

func BenchmarkR2206OrientPlacementStairs(b *testing.B) {
	stairsState, _ := registry.BlockStateIDs["minecraft:oak_stairs"]
	use := protocol.UseItemOn{Direction: 2, CursorY: 0.25}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		st, _, _ := orientPlacement("minecraft:oak_stairs", stairsState, 90, 0, use)
		sink = st
	}
	_ = sink
}

func BenchmarkR2206ReplaceableForPlacement(b *testing.B) {
	waterState, _ := registry.BlockStateIDs["minecraft:water"]
	stoneState, _ := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = replaceableForPlacement(world.AirBlock)
		sink = replaceableForPlacement(waterState)
		sink = replaceableForPlacement(stoneState)
	}
	_ = sink
}

func BenchmarkR2206ReplaceableClickedBlock(b *testing.B) {
	snowState, _ := registry.BlockStateIDs["minecraft:snow"]
	stoneState, _ := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = replaceableClickedBlock(snowState, "minecraft:stone")
		sink = replaceableClickedBlock(stoneState, "minecraft:stone")
	}
	_ = sink
}

func BenchmarkR2206ChiseledBookshelfState(b *testing.B) {
	bsState, ok := registry.BlockStateIDs[chiseledBookshelfName]
	if !ok {
		b.Skip("chiseled_bookshelf not in registry")
	}
	var slots [chiseledBookshelfSlots]item.Stack
	slots[0] = item.Stack{ItemID: 1, Count: 1}
	slots[3] = item.Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		st, _ := chiseledBookshelfState(bsState, &slots)
		sink = st
	}
	_ = sink
}

func BenchmarkR2206SlotEncodeStackBuf(b *testing.B) {
	stack := item.Stack{ItemID: 1, Count: 64}
	var slotBuf [64]byte
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		encoded := stack.AppendSlot(slotBuf[:0])
		sink = len(encoded)
	}
	_ = sink
}
