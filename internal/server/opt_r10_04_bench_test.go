//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR1004_BambooAge(b *testing.B) {
	base := registry.BlockStateIDs[bambooBlockName]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = bambooAge(base)
		_, _ = bambooAge(world.AirBlock)
	}
}

func BenchmarkOptR1004_SeaPickleInfo(b *testing.B) {
	st, ok := seaPickleState(2, true)
	if !ok {
		b.Fatal("sea_pickle state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = seaPickleInfo(st)
		_, _, _ = seaPickleInfo(world.AirBlock)
	}
}

func BenchmarkOptR1004_ConcreteStateLookup(b *testing.B) {
	powder := registry.BlockStateIDs["minecraft:white_concrete_powder"]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = concreteStateForPowderState(powder)
		_, _ = concreteStateForPowderState(world.AirBlock)
	}
}

func BenchmarkOptR1004_CopperBulbCheck(b *testing.B) {
	bulb := registry.BlockStateIDs["minecraft:copper_bulb"]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isCopperBulbState(bulb)
		_ = isCopperBulbState(world.AirBlock)
	}
}

func BenchmarkOptR1004_CandleBlockNameOf(b *testing.B) {
	candle := registry.BlockStateIDs["minecraft:candle"]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = candleBlockNameOf(candle)
		_ = candleBlockNameOf(world.AirBlock)
	}
}

func BenchmarkOptR1004_EndCrystalBaseCheck(b *testing.B) {
	obsidian := registry.BlockStateIDs["minecraft:obsidian"]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isEndCrystalBaseState(obsidian)
		_ = isEndCrystalBaseState(world.AirBlock)
	}
}

func BenchmarkOptR1004_SpongeAbsorbDry(b *testing.B) {
	s := &Server{}
	w, err := world.Open(b.TempDir(), testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.absorbSpongeWater(world.DimensionOverworld, w, 0, 64, 0)
	}
}
