package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1405BlockStateWithProps(b *testing.B) {
	props := map[string]string{"moisture": "7"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := registry.BlockStateWithProps("minecraft:farmland", props); !ok {
			b.Fatal("expected farmland state")
		}
	}
}

func BenchmarkR1405BlockStateWithPropsParallel(b *testing.B) {
	props := map[string]string{"moisture": "7"}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, ok := registry.BlockStateWithProps("minecraft:farmland", props); !ok {
				b.Fatal("expected farmland state")
			}
		}
	})
}

func BenchmarkR1405BlockStateAge(b *testing.B) {
	wheat, err := registry.BlockStateID("minecraft:wheat")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = registry.BlockStateAge(wheat)
	}
}

func BenchmarkR1405ContainsItem(b *testing.B) {
	items := registry.SmithingBaseItems()
	if len(items) == 0 {
		b.Fatal("expected smithing base items")
	}
	target := items[len(items)/2]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !registry.ContainsItem(items, target) {
			b.Fatal("expected item present")
		}
	}
}

func BenchmarkR1405RegionReconcileUnchanged(b *testing.B) {
	sched := NewRegionScheduler(1, 2)
	active := map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0}, {X: 1, Z: 0}, {X: 0, Z: 1},
			{X: 10, Z: 10}, {X: 11, Z: 10},
			{X: -20, Z: -20},
		},
	}
	sched.Reconcile(active)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sched.Reconcile(active)
	}
}

func BenchmarkR1405TickRegionsEmpty(b *testing.B) {
	sched := NewRegionScheduler(1, 2)
	sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0},
			{X: 10, Z: 10},
			{X: 20, Z: 20},
		},
	})
	srv := &Server{regionScheduler: sched}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.r1405TickRegionsIfEmpty()
	}
}

func BenchmarkR1405ElytraFallFlyingStep(b *testing.B) {
	v := elytraVelocity{x: 0.5, y: -0.2, z: 0.8}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v = elytraFallFlyingStep(v, 30, -10, playerGravity)
	}
	_ = v
}
