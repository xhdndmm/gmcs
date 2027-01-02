//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1704BubbleColumnRanges(b *testing.B) {
	bubbleID := registry.BlockStateIDs[bubbleColumnBlockName]
	magmaID := registry.BlockStateIDs["minecraft:magma_block"]
	ranges := r1704BubbleRanges()
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = r1704IsBubbleColumnState(ranges, bubbleID) && !r1704IsMagmaBlockState(ranges, bubbleID) && r1704IsMagmaBlockState(ranges, magmaID)
	}
	_ = sink
}

func BenchmarkR1704PlateTableLookup(b *testing.B) {
	oakID := registry.BlockStateIDs["minecraft:oak_pressure_plate"]
	stoneID := world.StoneBlock
	tbl := r1704PlateTable()
	var sink uint8
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := tbl[oakID]
		if e.valid {
			sink += e.signal
		}
		if tbl[stoneID].valid {
			sink++
		}
	}
	_ = sink
}

func BenchmarkR1704RailTableLookup(b *testing.B) {
	railID := registry.BlockStateIDs["minecraft:rail"]
	detID := registry.BlockStateIDs["minecraft:detector_rail"]
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = isRailState(railID) && isRailState(detID) && !isRailState(world.StoneBlock)
		if _, ok := railStateShape(railID); ok {
			sink = !sink
		}
	}
	_ = sink
}

func BenchmarkR1704OpenableTableLookup(b *testing.B) {
	var gateID, doorID, trapID uint16
	for _, t := range registry.PlacementFenceGates {
		gateID = t[0][0]
		break
	}
	for _, t := range registry.PlacementDoors {
		doorID = t[0][0][0]
		break
	}
	for _, t := range registry.PlacementTrapdoors {
		trapID = t[0][0]
		break
	}
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = isFenceGateState(gateID) && isDoorState(doorID) && isTrapdoorState(trapID) && !isDoorState(world.StoneBlock)
	}
	_ = sink
}

func BenchmarkR1704TargetBoxEntry(b *testing.B) {
	var sink float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if t, ok := r1704SegmentBoxEntryDelta(0.1, 0.5, 0.5, 1.5, 0.1, 0.0, 0.5, 0.0, 0.0, 1.5, 1.0, 1.0); ok {
			sink += t
		}
	}
	_ = sink
}

func BenchmarkR1704TripwireDirLookup(b *testing.B) {
	tb := tripwireTables()
	wireID := registry.BlockStateIDs[tripwireName]
	var sink uint8
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if bits, ok := tb.wireBitsOf(wireID); ok {
			sink ^= bits
		}
		for _, d := range r1704TripwireDirs {
			sink += uint8(d.dx + d.dz + 2)
		}
	}
	_ = sink
}

func BenchmarkR1704TntStateCheck(b *testing.B) {
	tntID := tntBlockState()
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = isTntBlockState(tntID) && !isTntBlockState(world.StoneBlock)
	}
	_ = sink
}
