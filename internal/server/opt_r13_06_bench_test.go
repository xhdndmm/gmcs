//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR1306_SaplingTreeBlocks(b *testing.B) {
	spec, ok := saplingTreeSpecFor(saplingOakBlockName)
	if !ok {
		b.Fatal("oak sapling spec missing")
	}
	var buf [192]growthBlock
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1306AppendSaplingTreeBlocks(buf[:0], spec.kind, 5, spec.log, spec.leaves)
	}
}

func BenchmarkOptR1306_MegaOakTreeBlocks(b *testing.B) {
	spec, ok := saplingTreeSpecFor(saplingOakBlockName)
	if !ok {
		b.Fatal("oak sapling spec missing")
	}
	var buf [512]growthBlock
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1306AppendSaplingMegaTreeBlocks(buf[:0], spec.kind, 11, spec.log, spec.leaves)
	}
}

func BenchmarkOptR1306_LeafStateFlags(b *testing.B) {
	oakLog := registry.BlockStateIDs["minecraft:oak_log"]
	oakLeaves := registry.BlockStateIDs["minecraft:oak_leaves"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	sand := registry.BlockStateIDs["minecraft:sand"]
	table := leafStateFlagsTable()
	b.ReportAllocs()
	var acc uint8
	for i := 0; i < b.N; i++ {
		acc |= r1306FlagsOf(table, oakLog)
		acc |= r1306FlagsOf(table, oakLeaves)
		acc |= r1306FlagsOf(table, dirt)
		acc |= r1306FlagsOf(table, sand)
	}
	_ = acc
}

func BenchmarkOptR1306_DecayLeavesAround(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	oakLog := registry.BlockStateIDs["minecraft:oak_log"]
	oakLeaves := registry.BlockStateIDs["minecraft:oak_leaves"]
	x, y, z := 8, 80, 8
	w.SetBlock(x, y, z, oakLog)
	w.SetBlock(x, y+1, z, oakLog)
	w.SetBlock(x, y+2, z, oakLeaves)
	w.SetBlock(x+1, y+2, z, oakLeaves)
	w.SetBlock(x-1, y+2, z, oakLeaves)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.decayLeavesAround(world.DimensionOverworld, w, x, y, z, oakLog)
	}
}

func BenchmarkOptR1306_ChorusPlantState(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	m := chorusMetaCached()
	if !m.hasPlant {
		b.Fatal("chorus plant missing")
	}
	x, y, z := 10, 80, 10
	w.SetBlock(x, y+1, z, m.plantRange.Start)
	pos := [3]int{x, y, z}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.r1306ChorusPlantState(w, m, pos)
	}
}
