//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"testing"

	"gmcs/internal/config"
)

func newTestHeadlessServer(t testing.TB, seed uint64) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := NewHeadless(cfg, seed)
	if err != nil {
		t.Fatalf("NewHeadless: %v", err)
	}
	return srv
}

func TestHeadlessDeterministicReplay(t *testing.T) {
	const seed uint64 = 0xCAFEBABE12345678
	srvA := newTestHeadlessServer(t, seed)
	srvB := newTestHeadlessServer(t, seed)

	if got := srvA.Step(0); got != 0 {
		t.Fatalf("Step(0) = %d, want 0", got)
	}
	if got := srvA.Step(-5); got != 0 {
		t.Fatalf("Step(-5) = %d, want 0", got)
	}

	const ticks = 200
	if got := srvA.Step(ticks); got != ticks {
		t.Fatalf("srvA.Step(%d) = %d", ticks, got)
	}
	if got := srvB.Step(ticks); got != ticks {
		t.Fatalf("srvB.Step(%d) = %d", ticks, got)
	}

	if srvA.GameTick() != ticks || srvB.GameTick() != ticks {
		t.Fatalf("GameTick mismatch: A=%d B=%d want=%d", srvA.GameTick(), srvB.GameTick(), ticks)
	}
	if srvA.WorldAge() != srvB.WorldAge() {
		t.Fatalf("WorldAge mismatch: A=%d B=%d", srvA.WorldAge(), srvB.WorldAge())
	}
	hashA := srvA.DeterministicStateHash()
	hashB := srvB.DeterministicStateHash()
	if hashA != hashB {
		t.Fatalf("DeterministicStateHash mismatch for identical seed: A=%x B=%x", hashA, hashB)
	}

	// Different seed must diverge
	srvC := newTestHeadlessServer(t, seed+1)
	srvC.Step(ticks)
	if hashC := srvC.DeterministicStateHash(); hashC == hashA {
		t.Fatalf("expected different seed to produce different state hash, got identical %x", hashC)
	}
}

func TestHeadlessStepUntilAndConcurrentIsolation(t *testing.T) {
	const instances = 4
	const targetTick = 120
	var wg sync.WaitGroup
	hashes := make([]uint64, instances)

	for i := 0; i < instances; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			srv := newTestHeadlessServer(t, 424242)
			ran := srv.StepUntil(500, func() bool {
				return srv.GameTick() >= targetTick
			})
			if ran != targetTick {
				t.Errorf("instance %d StepUntil ran=%d, want %d", idx, ran, targetTick)
			}
			hashes[idx] = srv.DeterministicStateHash()
		}(i)
	}
	wg.Wait()

	for i := 1; i < instances; i++ {
		if hashes[i] != hashes[0] {
			t.Fatalf("concurrent isolated instance %d hash=%x != instance 0 hash=%x", i, hashes[i], hashes[0])
		}
	}
}

func BenchmarkHeadlessStep1000(b *testing.B) {
	srv := newTestHeadlessServer(b, 2026)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.Step(1000)
	}
}
