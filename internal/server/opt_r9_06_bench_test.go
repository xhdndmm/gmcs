//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR906_NoteBlockInstrument(b *testing.B) {
	s := &Server{}
	stone := registry.BlockStateIDs["minecraft:stone"]
	oak := registry.BlockStateIDs["minecraft:oak_planks"]
	states := [4]uint16{world.AirBlock, stone, oak, registry.BlockStateIDs["minecraft:note_block"]}
	b.ReportAllocs()
	b.ResetTimer()
	var sink string
	for i := 0; i < b.N; i++ {
		sink = s.noteBlockInstrument(states[i&3])
	}
	_ = sink
}

func BenchmarkOptR906_IsNoteBlockState(b *testing.B) {
	note := registry.BlockStateIDs["minecraft:note_block"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := [4]uint16{world.AirBlock, stone, note, note + 1}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = isNoteBlockState(states[i&3])
	}
	_ = sink
}

func BenchmarkOptR906_ShelfStateOf(b *testing.B) {
	shelf, ok := shelfState("minecraft:oak_shelf", "north", "center", true, false)
	if !ok {
		b.Fatal("failed to resolve oak_shelf state")
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := [4]uint16{world.AirBlock, stone, shelf, shelf}
	b.ReportAllocs()
	b.ResetTimer()
	var sink shelfStateInfo
	for i := 0; i < b.N; i++ {
		sink, _ = shelfStateOf(states[i&3])
	}
	_ = sink
}

func BenchmarkOptR906_EncodeShelfBlockEntityData(b *testing.B) {
	diamond, err := item.FromName("minecraft:diamond", 12)
	if err != nil {
		b.Fatal(err)
	}
	var slots [shelfSlots]item.Stack
	slots[0] = diamond
	slots[2] = diamond
	typeID := shelfBlockEntity().typeID
	pos := [3]int{10, 64, -20}
	b.ReportAllocs()
	b.ResetTimer()
	var sink []byte
	for i := 0; i < b.N; i++ {
		sink = encodeShelfBlockEntityData(typeID, pos, &slots)
	}
	_ = sink
}

func BenchmarkOptR906_BrushDustedOf(b *testing.B) {
	sand, ok := brushDustedState("minecraft:suspicious_sand", 2)
	if !ok {
		b.Fatal("failed to resolve suspicious_sand state")
	}
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := [4]uint16{world.AirBlock, stone, sand, sand}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		sink, _ = brushDustedOf(states[i&3])
	}
	_ = sink
}

func BenchmarkOptR906_HeadBlockLookup(b *testing.B) {
	wallHead, ok := headBlockState("minecraft:skeleton_wall_skull", 0, "north", true)
	if !ok {
		b.Fatal("failed to resolve skeleton_wall_skull state")
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = isHeadBlockState(wallHead)
		_, _ = headStateWithPowered(wallHead, i&1 == 0)
		_, _ = headStateIsPowered(wallHead)
		_, _ = wallHeadFacingOf(wallHead)
	}
	_ = sink
}

func BenchmarkOptR906_OpenableSoundGroupOf(b *testing.B) {
	names := [4]string{
		"minecraft:oak_door",
		"minecraft:iron_door",
		"minecraft:waxed_oxidized_copper_door",
		"minecraft:cherry_trapdoor",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		sink = openableSoundGroupOf(names[i&3])
	}
	_ = sink
}

func BenchmarkOptR906_TickOminousItemSpawnersEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickOminousItemSpawners(nil)
	}
}

func BenchmarkOptR906_IsOperatorBlockEntityType(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = isOperatorBlockEntityType(int32(i & 31))
	}
	_ = sink
}
