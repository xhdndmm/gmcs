//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1705CampfireStateOps(b *testing.B) {
	lit, ok := registry.BlockStateIDs["minecraft:campfire"]
	if !ok {
		b.Skip("missing minecraft:campfire")
	}
	soul, _ := registry.BlockStateIDs["minecraft:soul_campfire"]
	states := [4]uint16{world.AirBlock, lit, soul, 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		_ = isCampfireState(st)
		_ = campfireLitOf(st)
		_, _ = standingCampfireDamageState(st)
		_, _ = standingCauldronsState(st)
	}
}

func BenchmarkR1705CopperStateOps(b *testing.B) {
	bar, ok := registry.BlockStateIDs["minecraft:copper_bars"]
	if !ok {
		b.Skip("missing minecraft:copper_bars")
	}
	lantern, _ := registry.BlockStateIDs["minecraft:copper_lantern"]
	torch, _ := registry.BlockStateIDs[copperWallTorchName]
	states := [4]uint16{world.AirBlock, bar, lantern, torch}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		_, _ = copperBarsStateOf(st)
		_, _ = copperLanternStateOf(st)
		_, _ = copperWallTorchFacingOf(st)
	}
}

func BenchmarkR1705DripstoneSturdyTopFace(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("missing minecraft:stone")
	}
	states := [4]uint16{world.AirBlock, stone, 1, 2}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sturdyTopFace(states[i&3])
	}
}

func BenchmarkR1705SupportDropLookups(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("missing minecraft:stone")
	}
	torch, _ := registry.BlockStateIDs["minecraft:torch"]
	t := r1705SupportDropTables()
	states := [4]uint16{world.AirBlock, stone, torch, 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		_ = vineSupport(st)
		_, _, _, _ = r1705DecodeAttachOffset(t.attachedOffset[st])
	}
}

func BenchmarkR1705VineStateMask(b *testing.B) {
	vine, ok := registry.BlockStateIDs[vineBlockName]
	if !ok {
		b.Skip("missing minecraft:vine")
	}
	states := [4]uint16{world.AirBlock, vine, vine + 1, 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = vineStateMask(states[i&3])
	}
}

func BenchmarkR1705TreeHelpers(b *testing.B) {
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		b.Skip("missing minecraft:dirt")
	}
	leaves, _ := registry.BlockStateIDs["minecraft:oak_leaves"]
	states := [4]uint16{world.AirBlock, dirt, leaves, 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		_ = growthReplaceable(st)
		_ = saplingSoil(st)
		_, _ = saplingTreeSpecFor(saplingOakBlockName)
	}
}

func BenchmarkR1705TreeSmallBlocksStack(b *testing.B) {
	spec, ok := saplingTreeSpecFor(saplingOakBlockName)
	if !ok {
		b.Skip("missing oak sapling spec")
	}
	var buf [128]growthBlock
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1705AppendSmallTreeBlocks(buf[:0], spec.kind, 5, spec.log, spec.leaves)
	}
}

func BenchmarkR1705WeatherSkyBlockBits(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("missing minecraft:stone")
	}
	skyBits := r1705SkyBlockBits()
	states := [4]uint16{world.AirBlock, stone, 1, 2}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		_ = skyBits[st>>6]&(1<<(st&63)) != 0
	}
}

func BenchmarkR1705LightningRodLookup(b *testing.B) {
	rod, ok := registry.BlockStateIDs["minecraft:lightning_rod"]
	if !ok {
		b.Skip("missing minecraft:lightning_rod")
	}
	states := [4]uint16{world.AirBlock, rod, 1, 2}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isLightningRodState(states[i&3])
	}
}
