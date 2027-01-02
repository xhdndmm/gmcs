package server

import (
	"context"
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR2204StalagmiteTipCheck(b *testing.B) {
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		if isStalagmiteTip(uint16(i & 0x3fff)) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2204SoulSpeedLUT(b *testing.B) {
	lut := r2204SoulSpeedBlockLUT()
	b.ResetTimer()
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		if lut[uint16(i&0x3fff)] {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2204EnvBedRule(b *testing.B) {
	s := &Server{}
	s.ensureEnvironmentAttributesLoaded()
	b.ResetTimer()
	b.ReportAllocs()
	var explodes bool
	for i := 0; i < b.N; i++ {
		rule := s.envBedRule(world.DimensionNether)
		explodes = rule.Explodes
	}
	_ = explodes
}

func BenchmarkR2204EnvWaterEvaporates(b *testing.B) {
	s := &Server{}
	s.ensureEnvironmentAttributesLoaded()
	s.ensureTimelinesLoaded()
	b.ResetTimer()
	b.ReportAllocs()
	var v bool
	for i := 0; i < b.N; i++ {
		v = s.envWaterEvaporates(world.DimensionOverworld)
	}
	_ = v
}

func BenchmarkR2204RegionReconcileEmptyToPopulated(b *testing.B) {
	active := map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0}, {X: 1, Z: 0}, {X: 20, Z: 20}, {X: 21, Z: 20},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sched := NewRegionScheduler(1, 2)
		_ = sched.Reconcile(active)
	}
}

func BenchmarkR2204RegionTickAllSteady(b *testing.B) {
	sched := NewRegionScheduler(1, 2)
	active := map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0}, {X: 1, Z: 0}, {X: 20, Z: 20}, {X: 21, Z: 20},
		},
	}
	sched.Reconcile(active)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sched.TickAll(ctx, runRegionInboundTasks)
	}
}

func BenchmarkR2204ChunkWindowHoles(b *testing.B) {
	sent := make(map[world.ChunkPos]struct{}, 64)
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			sent[world.ChunkPos{X: dx, Z: dz}] = struct{}{}
		}
	}
	center := world.ChunkPos{X: 0, Z: 0}
	b.ResetTimer()
	b.ReportAllocs()
	var total int
	for i := 0; i < b.N; i++ {
		total += chunkWindowHoles(center, 3, sent)
	}
	_ = total
}

func BenchmarkR2204ForceloadCheck(b *testing.B) {
	s := &Server{
		forceLoaded: map[world.Dimension]map[world.ChunkPos]struct{}{
			world.DimensionOverworld: {
				{X: 0, Z: 0}: {},
			},
		},
	}
	pos := world.ChunkPos{X: 0, Z: 0}
	b.ResetTimer()
	b.ReportAllocs()
	var ok bool
	for i := 0; i < b.N; i++ {
		ok = s.forceLoadedChunk(world.DimensionOverworld, pos)
	}
	_ = ok
}
