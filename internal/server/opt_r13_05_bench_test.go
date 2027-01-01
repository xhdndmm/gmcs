//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR1305_PiglinBarterRoll(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := s.rollPiglinBarter(); !ok {
			b.Fatal("rollPiglinBarter failed")
		}
	}
}

func BenchmarkOptR1305_WitherBreakTargets(b *testing.B) {
	w := &world.World{}
	s := &Server{}
	m := &mob{Kind: mobWither, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	// Warm the table before timing.
	_ = r1305WitherBreakableStates()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.witherBreakTargets(w, m)
	}
}

func BenchmarkOptR1305_FoxPounceIndexed(b *testing.B) {
	w := &world.World{}
	s := &Server{mobs: make(map[int32]*mob, 128)}
	fox := &mob{ID: 1, Kind: mobFox, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s.mobs[1] = fox
	for i := int32(2); i <= 128; i++ {
		kind := mobZombie
		if i == 128 {
			kind = mobChicken
		}
		s.mobs[i] = &mob{ID: i, Kind: kind, Dim: world.DimensionOverworld, X: 50, Y: 64, Z: 50}
	}
	var moves []pendingMove
	var envs []mobEnvironment
	s.entityMu.Lock()
	s.tickScratch.mobQuery.reset()
	_ = s.ensureMobQueryIndexLocked()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		moves = moves[:0]
		envs = envs[:0]
		s.tickFoxPounce(w, fox, &moves, &envs)
	}
	s.tickScratch.mobQuery.deactivate()
	s.entityMu.Unlock()
}

func BenchmarkOptR1305_TraderLlamaFollow(b *testing.B) {
	w := &world.World{}
	s := &Server{mobs: make(map[int32]*mob, 32)}
	llama := &mob{ID: 1, Kind: mobTraderLlama, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	trader := &mob{ID: 2, Kind: mobWanderingTrader, Dim: world.DimensionOverworld, X: 25, Y: 64, Z: 25}
	s.mobs[1] = llama
	s.mobs[2] = trader
	var moves []pendingMove
	var links []pendingPacket
	s.entityMu.Lock()
	s.tickScratch.mobQuery.reset()
	_ = s.ensureMobQueryIndexLocked()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		moves = moves[:0]
		links = links[:0]
		s.tickTraderLlamaFollow(w, llama, &moves, &links)
	}
	s.tickScratch.mobQuery.deactivate()
	s.entityMu.Unlock()
}

func BenchmarkOptR1305_VillagerDynamicEnchantedBook(b *testing.B) {
	trade := villagerTrade{
		buy: "minecraft:emerald", buyCount: 10,
		sell: "minecraft:enchanted_book", sellCount: 1,
		maxUses: 12, xp: 1, priceMultiplier: 0.2,
		dynamic: "enchanted_book",
	}
	_ = r1305EnchantingTableEntries()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := buildVillagerOfferWithServer(trade, nil, nil); !ok {
			b.Fatal("buildVillagerOfferWithServer failed")
		}
	}
}

func BenchmarkOptR1305_DragonExitPortalStageIDs(b *testing.B) {
	_, _ = r1305EndPortalStateID()
	_, _ = r1305DragonEggStateID()
	_, _ = r1305EndGatewayStateID()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1305EndPortalStateID()
		_, _ = r1305DragonEggStateID()
		_, _ = r1305EndGatewayStateID()
	}
}
