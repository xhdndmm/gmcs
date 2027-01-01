//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newOptR803BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := New(cfg)
	if err != nil {
		b.Fatalf("New server failed: %v", err)
	}
	w := instance.worldFor(world.DimensionOverworld)
	if w == nil {
		b.Fatal("overworld is nil")
	}
	return instance, w
}

func BenchmarkOptR803_ResetAIContext(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	stats := mobKinds[mobSkeleton]
	m := &mob{ID: 1, Kind: mobSkeleton, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	var targets []mobTargetPlayer
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = instance.resetAIContext(m, w, targets, stats)
	}
}

func BenchmarkOptR803_SkeletonTarget(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	stats := mobKinds[mobSkeleton]
	m := &mob{ID: 1, Kind: mobSkeleton, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := instance.resetAIContext(m, w, nil, stats)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = resolveSkeletonTarget(ctx)
	}
}

func BenchmarkOptR803_SpiderTargetDay(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	instance.worldAge.Store(6000)
	stats := mobKinds[mobSpider]
	m := &mob{ID: 1, Kind: mobSpider, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := instance.resetAIContext(m, w, nil, stats)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = resolveSpiderTarget(ctx)
	}
}

func BenchmarkOptR803_CreeperTarget(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	stats := mobKinds[mobCreeper]
	m := &mob{ID: 1, Kind: mobCreeper, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := instance.resetAIContext(m, w, nil, stats)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = resolveCreeperTarget(ctx)
	}
}

func BenchmarkOptR803_EndermanCanSurvive(b *testing.B) {
	poppy, _ := registry.BlockStateIDs["minecraft:poppy"]
	dirt, _ := registry.BlockStateIDs["minecraft:dirt"]
	stone, _ := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = endermanCarriedCanSurvive(poppy, dirt)
		_ = endermanCarriedCanSurvive(stone, dirt)
	}
}

func BenchmarkOptR803_EndermanLeaveBlockSkip(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	m := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = instance.endermanLeaveBlockStep(w, m, uint64(i+1), nil)
	}
}

func BenchmarkOptR803_BreezeCanLongJump(b *testing.B) {
	_, w := newOptR803BenchServer(b)
	m := &mob{ID: 1, Kind: mobBreeze, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	stone, _ := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 63, 0, stone)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = breezeCanLongJump(w, m)
	}
}

func BenchmarkOptR803_DragonOrbitStep(b *testing.B) {
	instance, _ := newOptR803BenchServer(b)
	d := &dragonEntity{
		Dim: world.DimensionEnd,
		X:   60, Y: 75, Z: 0,
		Brain: dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
	}
	d.ensureDragonNodes(nil)
	instance.dragonCrystals = []*endCrystal{
		{Dim: world.DimensionEnd, Dead: false},
		{Dim: world.DimensionEnd, Dead: false},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		instance.advanceDragonOrbitLocked(d)
	}
}

func BenchmarkOptR803_WardenIdleSniffFinish(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	stats := mobKinds[mobWarden]
	p := &session{name: "Steve"}
	targets := []mobTargetPlayer{
		{player: p, dim: world.DimensionOverworld, x: 2, y: 64, z: 2, attackable: true},
		{player: p, dim: world.DimensionOverworld, x: 10, y: 64, z: 10, attackable: true},
	}
	m := &mob{ID: 1, Kind: mobWarden, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, WardenPose: wardenPoseSniffing}
	ctx := instance.resetAIContext(m, w, targets, stats)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.WardenSniffTicks = 1
		wardenIdleTick(ctx)
	}
}

func BenchmarkOptR803_ZombieEggBreakNoEgg(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	m := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	var state zombieTurtleEggBreakState
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = instance.zombieTurtleEggBreakStepLocked(w, m, &state)
	}
}

func BenchmarkOptR803_FrogIdleTick(b *testing.B) {
	instance, w := newOptR803BenchServer(b)
	stats := mobKinds[mobFrog]
	m := &mob{ID: 1, Kind: mobFrog, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, FrogEatCooldown: 100}
	ctx := instance.resetAIContext(m, w, nil, stats)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.FrogEatCooldown = 100
		ctx.q.moves = ctx.q.moves[:0]
		ctx.q.heads = ctx.q.heads[:0]
		ctx.q.insides = ctx.q.insides[:0]
		frogIdleTick(ctx)
	}
}
