//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR905_SaplingTreeSpecFor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = saplingTreeSpecFor(saplingOakBlockName)
		_, _ = saplingTreeSpecFor(saplingSpruceBlockName)
		_, _ = saplingTreeSpecFor(saplingDarkOakBlockName)
	}
}

func BenchmarkOptR905_MegaTreeBlocks(b *testing.B) {
	spec, ok := saplingTreeSpecFor(saplingOakBlockName)
	if !ok {
		b.Skip("oak sapling spec unavailable")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = megaOakBlocks(12, spec.log, spec.leaves)
	}
}

func BenchmarkOptR905_LeafStateFlags(b *testing.B) {
	leaf := registry.BlockStateIDs["minecraft:oak_leaves"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isNaturalLeafState(world.AirBlock)
		_ = isNaturalLeafState(leaf)
	}
}

func BenchmarkOptR905_MegaMushroomSpecFor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = megaMushroomSpecFor(mushroomRedBlockName)
		_, _ = megaMushroomSpecFor(mushroomBrownBlockName)
	}
}

func BenchmarkOptR905_TurtleEggStateInfo(b *testing.B) {
	state, ok := turtleEggState(3, 1)
	if !ok {
		b.Skip("turtle egg state unavailable")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = turtleEggStateInfo(state)
	}
}

func BenchmarkOptR905_ChorusIsState(b *testing.B) {
	flower := registry.BlockStateIDs[chorusFlowerName]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isChorusState(world.AirBlock)
		_ = isChorusState(flower)
	}
}

func BenchmarkOptR905_SugarCaneState(b *testing.B) {
	cane := registry.BlockStateIDs[sugarCaneBlockName]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isSugarCaneState(world.AirBlock)
		_ = isSugarCaneState(cane)
	}
}

func BenchmarkOptR905_KelpAge(b *testing.B) {
	st, ok := kelpStateWithAge(12)
	if !ok {
		b.Skip("kelp state unavailable")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = kelpAge(st)
	}
}

func BenchmarkOptR905_CactusAge(b *testing.B) {
	st, ok := cactusStateWithAge(7)
	if !ok {
		b.Skip("cactus state unavailable")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = cactusAge(st)
	}
}

func BenchmarkOptR905_GlowLichenStateForFace(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = glowLichenStateForFace("down")
		_, _ = glowLichenStateForFace("north")
	}
}

func BenchmarkOptR905_CopperScrapeName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = copperScrapeName("minecraft:oxidized_copper")
		_, _ = copperScrapeName("minecraft:exposed_cut_copper")
	}
}

func BenchmarkOptR905_MovingPistonBlockState(b *testing.B) {
	var s Server
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.movingPistonBlockState("north", false)
		_ = s.movingPistonBlockState("up", true)
	}
}

func BenchmarkOptR905_MergeFarmSimBoxes(b *testing.B) {
	src := []farmSimBox{
		{dim: world.DimensionOverworld, minCX: 10, maxCX: 18, minCZ: 10, maxCZ: 18},
		{dim: world.DimensionOverworld, minCX: 0, maxCX: 8, minCZ: 0, maxCZ: 8},
		{dim: world.DimensionOverworld, minCX: 5, maxCX: 13, minCZ: 4, maxCZ: 12},
		{dim: world.DimensionNether, minCX: -4, maxCX: 4, minCZ: -4, maxCZ: 4},
	}
	buf := make([]farmSimBox, len(src))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		copy(buf, src)
		_ = mergeFarmSimBoxes(buf)
	}
}
