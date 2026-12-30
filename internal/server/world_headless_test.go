//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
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

func TestHeadlessMemorySnapshotDeterministicReset(t *testing.T) {
	srv := newTestHeadlessServer(t, 0x13579BDF)
	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatalf("load chunk (0,0): %v", err)
	}
	origBlock := w.BlockAt(2, 80, 2)

	// Capture snapshot at tick 10
	srv.Step(10)
	snap := srv.SaveSnapshot()
	baseHash := srv.DeterministicStateHash()

	// Episode 1: mutate block and advance 100 ticks
	if !w.SetBlock(2, 80, 2, world.DiamondOreBlock) {
		t.Fatalf("SetBlock returned false")
	}
	if got := w.BlockAt(2, 80, 2); got != world.DiamondOreBlock {
		t.Fatalf("expected DiamondOreBlock after SetBlock, got %d", got)
	}
	srv.Step(100)
	ep1Hash := srv.DeterministicStateHash()

	// Restore snapshot -> only modified chunk restored, state matches baseHash
	restoredChunks, err := srv.RestoreSnapshot(snap)
	if err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if restoredChunks == 0 {
		t.Fatalf("expected at least 1 modified chunk restored")
	}
	if got := w.BlockAt(2, 80, 2); got != origBlock {
		t.Fatalf("block after RestoreSnapshot = %d, want %d", got, origBlock)
	}
	if gotHash := srv.DeterministicStateHash(); gotHash != baseHash {
		t.Fatalf("hash after RestoreSnapshot = %x, want %x", gotHash, baseHash)
	}

	// Episode 2: repeat exact same mutation + 100 ticks -> bit-for-bit identical hash
	if !w.SetBlock(2, 80, 2, world.DiamondOreBlock) {
		t.Fatalf("SetBlock ep2 returned false")
	}
	srv.Step(100)
	ep2Hash := srv.DeterministicStateHash()
	if ep2Hash != ep1Hash {
		t.Fatalf("ep2 hash = %x, want ep1 hash %x", ep2Hash, ep1Hash)
	}

	// Nil snapshot must error
	if _, err := srv.RestoreSnapshot(nil); err == nil {
		t.Fatalf("RestoreSnapshot(nil) succeeded, want error")
	}
}

func BenchmarkHeadlessRestoreSnapshot(b *testing.B) {
	srv := newTestHeadlessServer(b, 2026)
	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		b.Fatalf("load chunk: %v", err)
	}
	snap := srv.SaveSnapshot()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.SetBlock(2, 80, 2, world.StoneBlock)
		if _, err := srv.RestoreSnapshot(snap); err != nil {
			b.Fatalf("RestoreSnapshot: %v", err)
		}
	}
}
