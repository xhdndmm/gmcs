//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR1307_CopperBulbState(b *testing.B) {
	st, _ := registry.BlockStateIDs["minecraft:copper_bulb"]
	air := uint16(world.AirBlock)
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = isCopperBulbState(st)
		sink = sink && isCopperBulbState(air)
	}
	_ = sink
}

func BenchmarkOptR1307_ConcreteStateForPowder(b *testing.B) {
	st, _ := registry.BlockStateIDs["minecraft:white_concrete_powder"]
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next, _ := concreteStateForPowderState(st)
		sink = next
	}
	_ = sink
}

func BenchmarkOptR1307_CopperTableLookup(b *testing.B) {
	st, _ := registry.BlockStateIDs["minecraft:exposed_copper"]
	t := r1307CopperTable()
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if t.ok && st >= t.minState && st <= t.maxState {
			e := t.entries[st-t.minState]
			if e.valid {
				sink = e.scrapeTarget
			}
		}
	}
	_ = sink
}

func BenchmarkOptR1307_ApplyBlockEntityNBTFields(b *testing.B) {
	root := mcnbt.Compound{
		"BurnTime": int16(120),
		"CookTime": int16(45),
		"Command":  "/say hi",
	}
	var entity world.BlockEntity
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entity = world.BlockEntity{}
		applyBlockEntityNBTFields(&entity, root)
	}
	_ = entity
}

func BenchmarkOptR1307_ShelfStateDecodeAndEncode(b *testing.B) {
	st, _ := shelfState("minecraft:oak_shelf", "north", "unconnected", false, false)
	var slots [shelfSlots]item.Stack
	var sink []byte
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		info, ok := shelfStateOf(st)
		if ok {
			_ = info.facingOrd
		}
		sink = encodeShelfBlockEntityData(1, [3]int{1, 64, 1}, &slots)
	}
	_ = sink
}

func BenchmarkOptR1307_EnderChestSnapshot(b *testing.B) {
	var ec enderChestStorage
	var dst [enderChestSlots]item.Stack
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ec.r1307Snapshot(&dst)
	}
	_ = dst
}

func BenchmarkOptR1307_NoteBlockInstrumentID(b *testing.B) {
	st, _ := registry.BlockStateIDs["minecraft:oak_planks"]
	var sink uint8
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = noteBlockInstrumentID(st)
	}
	_ = sink
}
