package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func r1407NewBenchServer(b *testing.B) *Server {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if w := s.worldFor(world.DimensionOverworld); w != nil {
			w.Close()
		}
	})
	return s
}

func BenchmarkR1407MobPathBodyPassable(b *testing.B) {
	s := r1407NewBenchServer(b)
	states := []uint16{world.AirBlock, 1, 2, 3, 4}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = s.mobPathBodyPassable(states[i%len(states)], false)
	}
	_ = sink
}

func BenchmarkR1407TickMobEffectsEmpty(b *testing.B) {
	s := r1407NewBenchServer(b)
	m := &mob{ID: 1, Kind: mobZombie, Health: 20}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.tickMobEffects(m)
	}
}

func BenchmarkR1407AIWorkerCount(b *testing.B) {
	var pool aiWorkerPool
	pool.setMaxWorkers(4)
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		sink = pool.workerCount()
	}
	_ = sink
}

func BenchmarkR1407HoglinRepellentAt(b *testing.B) {
	s := r1407NewBenchServer(b)
	w := s.worldFor(world.DimensionOverworld)
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = s.hoglinRepellentAt(w, 0, 64, 0)
	}
	_ = sink
}
