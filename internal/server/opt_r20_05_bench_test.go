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

func r2005NewBenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.closeWorlds() })
	w := s.worldFor(world.DimensionOverworld)
	return s, w
}

func BenchmarkR2005ZombieTurtleEggScan(b *testing.B) {
	s, w := r2005NewBenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := -2; x <= 2; x++ {
		for z := -2; z <= 2; z++ {
			w.SetBlock(x, 63, z, stone)
		}
	}
	m := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = s.zombieTurtleEggToBreakLocked(w, m)
	}
}

func BenchmarkR2005TargetSightRay(b *testing.B) {
	_, w := r2005NewBenchServer(b)
	// Ensure chunks along the ray are loaded.
	for x := 0; x <= 20; x += 4 {
		_, _ = w.Chunk(x>>4, 0)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !aiTargetSightSegmentClear(w, 0.5, 66.6, 0.5, 20.5, 66.6, 12.5) {
			b.Fatal("expected clear ray")
		}
	}
}

func BenchmarkR2005SkeletonStrafeStep(b *testing.B) {
	m := &mob{ID: 7, Kind: mobSkeleton, X: 0, Y: 64, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = skeletonStrafeStep(m, 8.0, 6.0, 0.125)
	}
}

func BenchmarkR2005SpiderClimbStep(b *testing.B) {
	s, w := r2005NewBenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 64, 0, stone)
	m := &mob{ID: 2, Kind: mobSpider, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 1.5, Yaw: 45}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.spiderClimbStep(w, m)
	}
}

func BenchmarkR2005CreeperAvoidFeline(b *testing.B) {
	s, _ := r2005NewBenchServer(b)
	s.mobs = make(map[int32]*mob, 16)
	src := &mob{ID: 1, Kind: mobCreeper, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s.mobs[1] = src
	s.mobs[2] = &mob{ID: 2, Kind: mobCat, Dim: world.DimensionOverworld, X: 4, Y: 64, Z: 3}
	for id := int32(3); id <= 16; id++ {
		s.mobs[id] = &mob{ID: id, Kind: mobZombie, Dim: world.DimensionOverworld, X: float64(id), Y: 64, Z: 0}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.nearestCreeperFelineLocked(src)
	}
}

func BenchmarkR2005MobBoxHasWaterDry(b *testing.B) {
	_, w := r2005NewBenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 63, 0, stone)
	box := mobBox(0.5, 64, 0.5)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if mobBoxHasWater(w, box) {
			b.Fatal("expected dry box")
		}
	}
}

func BenchmarkR2005MobBoxHasWaterWet(b *testing.B) {
	_, w := r2005NewBenchServer(b)
	water, ok := registry.BlockStateWithProps("minecraft:water", map[string]string{"level": "0"})
	if !ok {
		b.Fatal("missing water state")
	}
	for y := 64; y <= 65; y++ {
		w.SetBlock(0, y, 0, water)
		w.SetBlock(1, y, 0, water)
	}
	box := mobBox(0.8, 64, 0.5)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !mobBoxHasWater(w, box) {
			b.Fatal("expected wet box")
		}
	}
}
