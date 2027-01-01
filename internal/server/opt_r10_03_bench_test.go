//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func openBenchWorld(b *testing.B) *world.World {
	b.Helper()
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatalf("open bench world: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	return w
}

func BenchmarkOptR1003_ShulkerUnsupportedAir(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	m := &mob{Kind: mobShulker, X: 0.5, Y: 64, Z: 0.5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.shulkerUnsupported(w, m)
	}
}

func BenchmarkOptR1003_StriderInWarmBlockAir(b *testing.B) {
	w := openBenchWorld(b)
	m := &mob{Kind: mobStrider, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = striderInWarmBlock(w, m)
	}
}

func BenchmarkOptR1003_PiglinBarterEntryForRoll(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = piglinBarterEntryForRoll(i % piglinBarterTotalWeight)
	}
}

func BenchmarkOptR1003_StoredVillagerGossipsBelowThreshold(b *testing.B) {
	var g gossipContainer
	e := g.getOrCreate("player-1")
	e.values[gossipMajorPositive] = 0
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = storedVillagerGossips(&g)
	}
}

func BenchmarkOptR1003_StoredVillagerGossips(b *testing.B) {
	var g gossipContainer
	for _, name := range []string{"charlie", "alice", "bob", "dave"} {
		e := g.getOrCreate(name)
		e.values[gossipTrading] = 10
		e.values[gossipMinorPositive] = 5
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = storedVillagerGossips(&g)
	}
}

func BenchmarkOptR1003_DolphinGraceIdleNoTargets(b *testing.B) {
	s := &Server{}
	m := &mob{Kind: mobDolphin, Dim: world.DimensionOverworld}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.dolphinGracePlayersLocked(m, nil)
	}
}

func BenchmarkOptR1003_WitherBreakTargetsAir(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	m := &mob{Kind: mobWither, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.witherBreakTargets(w, m)
	}
}

func BenchmarkOptR1003_IronGolemRepair(b *testing.B) {
	m := &mob{ID: 42, Kind: mobIronGolem, Health: 50}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.Health = 50
		_, _ = repairIronGolem(m, 100)
	}
}

func BenchmarkOptR1003_FoxPounceFarPrey(b *testing.B) {
	w := openBenchWorld(b)
	fox := &mob{ID: 1, Kind: mobFox, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s := &Server{mobs: make(map[int32]*mob, 17)}
	s.mobs[1] = fox
	for i := int32(2); i <= 17; i++ {
		s.mobs[i] = &mob{ID: i, Kind: mobChicken, Dim: world.DimensionOverworld, X: float64(i) * 10, Y: 64, Z: float64(i) * 10}
	}
	var moves []pendingMove
	var envs []mobEnvironment
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		moves = moves[:0]
		envs = envs[:0]
		s.tickFoxPounce(w, fox, &moves, &envs)
	}
}
