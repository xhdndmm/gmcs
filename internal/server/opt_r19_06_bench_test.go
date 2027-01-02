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

func BenchmarkR1906PlayerWearsGoldArmor(b *testing.B) {
	p := &session{}
	helmetID, err := registry.ItemID("minecraft:golden_helmet")
	if err == nil {
		p.inventory.Set(item.SlotHead, item.Stack{ItemID: helmetID, Count: 1})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = playerWearsGoldArmor(p)
	}
}

func BenchmarkR1906PlayerStateMetadataPackets(b *testing.B) {
	p := &session{entityID: 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = playerStateMetadataPackets(p)
	}
}

func BenchmarkR1906TickShulkerBulletsEmpty(b *testing.B) {
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickShulkerBullets()
	}
}

func BenchmarkR1906TickOminousItemSpawnersEmpty(b *testing.B) {
	s := &Server{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickOminousItemSpawners(nil)
	}
}

func BenchmarkR1906ThrownItemIDCache(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1906SnowballItemID()
		_, _ = r1906EggItemID()
		_, _ = r1906ExperienceBottleItemID()
	}
}

func BenchmarkR1906FireChargeCandleStateLookup(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:candle", map[string]string{
		"candles":     "1",
		"lit":         "false",
		"waterlogged": "false",
	})
	if !ok {
		b.Skip("minecraft:candle state unavailable")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1906FireChargeItemID()
		_, _ = r1906FireChargeSoundID()
		_ = state
	}
}

func BenchmarkR1906AlertPiglinGroup(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 64),
	}
	source := &mob{ID: 1, Kind: mobPiglin, Dim: world.DimensionOverworld, X: 0, Z: 0}
	s.mobs[1] = source
	for i := int32(2); i <= 64; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobPiglin,
			Dim:  world.DimensionOverworld,
			X:    float64(i % 16),
			Z:    float64(i / 4),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.alertPiglinGroupToAttackerLocked(source, mobPiglin, "Steve")
	}
}
