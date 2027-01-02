//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1808_BlockSoundForState(b *testing.B) {
	srv := &Server{}
	st, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		st = 1
	}
	_, _ = srv.r1308BlockSoundForState(st)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = srv.r1308BlockSoundForState(st)
	}
}

func BenchmarkR1808_IsSignalFireState(b *testing.B) {
	st, ok := registry.BlockStateIDs["minecraft:campfire"]
	if !ok {
		st = 1
	}
	_ = r1308IsSignalFireState(st)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1308IsSignalFireState(st)
	}
}

func BenchmarkR1808_FoodConsumeProfileFor(b *testing.B) {
	id, err := registry.ItemID("minecraft:apple")
	if err != nil {
		id = 1
	}
	_, _ = foodConsumeProfileFor(id)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = foodConsumeProfileFor(id)
	}
}

func BenchmarkR1808_HeadStateWithPowered(b *testing.B) {
	st, ok := registry.BlockStateIDs["minecraft:player_head"]
	if !ok {
		st = 1
	}
	_, _ = headStateWithPowered(st, true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = headStateWithPowered(st, i&1 == 0)
	}
}

func BenchmarkR1808_IsHeadBlockState(b *testing.B) {
	st, ok := registry.BlockStateIDs["minecraft:zombie_wall_head"]
	if !ok {
		st = 1
	}
	_ = isHeadBlockState(st)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isHeadBlockState(st)
	}
}

func BenchmarkR1808_WindowBlockRanges(b *testing.B) {
	r := r1808WindowBlockRanges().craftingTable
	st := r.start
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = st >= r.start && st <= r.end
	}
}

func BenchmarkR1808_ValidateOpenWindowNoWindow(b *testing.B) {
	srv := &Server{}
	sess := &session{server: srv}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sess.validateOpenWindow()
	}
}

func BenchmarkR1808_AdvanceDriedGhastProgress(b *testing.B) {
	srv := &Server{
		driedGhasts: map[containerKey]*driedGhastProgress{
			{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}: {},
		},
	}
	key := containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = srv.r1808AdvanceDriedGhastProgress(key, 1)
	}
}

func BenchmarkR1808_FrameDropStack(b *testing.B) {
	_ = r1808ItemFrameTable()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1808FrameDropStack(i&1 == 0)
	}
}

func BenchmarkR1808_SpecialBookDisplays(b *testing.B) {
	itemID := func(name string) int32 {
		id, err := registry.ItemID(name)
		if err != nil {
			return 0
		}
		return id
	}
	_ = specialBookDisplays(itemID)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = specialBookDisplays(itemID)
	}
}
