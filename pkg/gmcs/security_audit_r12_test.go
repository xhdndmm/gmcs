package gmcs

import (
	"context"
	"math"
	"sync"
	"testing"
)

func TestSecurityR12EventBusNilAndReentrancy(t *testing.T) {
	var nilBus *EventBus
	nilBus.OnPlayerJoin(nil)
	nilBus.EmitPlayerJoin(nil)
	if nilBus.EmitPlayerChat(nil) {
		t.Fatal("expected false for nil bus EmitPlayerChat")
	}

	var nilCancel *Cancellable
	nilCancel.Cancel()
	if nilCancel.Cancelled() {
		t.Fatal("expected false for nil Cancellable")
	}

	bus := NewEventBus()
	// Registering nil handlers must be ignored.
	bus.OnPlayerJoin(nil)
	bus.OnPlayerQuit(nil)
	bus.OnPlayerChat(nil)
	bus.OnPlayerMove(nil)
	bus.OnBlockBreak(nil)
	bus.OnBlockPlace(nil)
	bus.OnEntityDamage(nil)
	bus.OnChunkLoad(nil)
	bus.OnChunkUnload(nil)

	// Re-entrant registration inside a handler must not deadlock.
	called := 0
	bus.OnPlayerJoin(func(e *PlayerJoinEvent) {
		called++
		bus.OnPlayerJoin(func(e2 *PlayerJoinEvent) {
			called++
		})
	})
	bus.EmitPlayerJoin(&PlayerJoinEvent{PlayerName: "Steve"})
	if called != 1 {
		t.Fatalf("expected initial emit to call 1 handler, got %d", called)
	}

	// Concurrent register + emit under -race.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				bus.OnPlayerChat(func(e *PlayerChatEvent) {
					if e.Message == "cancel" {
						e.Cancel()
					}
				})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				bus.EmitPlayerChat(&PlayerChatEvent{Message: "ok"})
			}
		}()
	}
	wg.Wait()
}

func TestSecurityR12SchedulerAndCommandsNilGuards(t *testing.T) {
	var nilReg *CommandRegistry
	nilReg.Register("test", func(string, []string) string { return "ok" })
	if _, ok := nilReg.Dispatch("console", "/test"); ok {
		t.Fatal("expected false for nil CommandRegistry dispatch")
	}

	var nilSched *Scheduler
	nilSched.AfterTicks(1, nil)
	nilSched.EveryTicks(1, 1, nil)
	nilSched.Tick(1)

	sched := NewScheduler()
	hits := 0
	sched.EveryTicks(math.MaxInt64-1, 10, func(int64) { hits++ })
	sched.Tick(math.MaxInt64 - 1)
	if hits != 1 {
		t.Fatalf("expected 1 hit at MaxInt64-1, got %d", hits)
	}
}

func TestSecurityR12ServerWrapperNilGuards(t *testing.T) {
	var s *Server
	if s.Events() != nil || s.Commands() != nil || s.Scheduler() != nil {
		t.Fatal("expected nil accessors for nil Server")
	}
	if err := s.ListenAndServe(context.Background()); err == nil {
		t.Fatal("expected error for nil Server ListenAndServe")
	}
	if err := s.Serve(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil Server Serve")
	}
	if _, ok := s.ExecuteCommand("help"); ok {
		t.Fatal("expected false for nil Server ExecuteCommand")
	}
	if s.Step(5) != 0 || s.StepUntil(5, nil) != 0 {
		t.Fatal("expected 0 steps for nil Server")
	}
	if s.GameTick() != 0 || s.WorldAge() != 0 || s.DeterministicStateHash() != 0 {
		t.Fatal("expected zero telemetry for nil Server")
	}
	if s.SaveMemorySnapshot() != nil || s.IsHibernating() || s.PrometheusMetrics() != "" {
		t.Fatal("expected zero values for nil Server")
	}
	if s.AgentHTTPHandler() != nil || s.AgentHTTPHandlerWithSecret("x") != nil {
		t.Fatal("expected nil handlers for nil Server")
	}
	if _, err := s.RestoreMemorySnapshot(nil); err == nil {
		t.Fatal("expected error for nil Server RestoreMemorySnapshot")
	}
	if _, err := s.CreateDiskSnapshot(); err == nil {
		t.Fatal("expected error for nil Server CreateDiskSnapshot")
	}
	if _, err := s.ListDiskSnapshots(); err == nil {
		t.Fatal("expected error for nil Server ListDiskSnapshots")
	}
	if err := s.RestoreDiskSnapshot("snap"); err == nil {
		t.Fatal("expected error for nil Server RestoreDiskSnapshot")
	}
	if _, err := s.Hibernate(); err == nil {
		t.Fatal("expected error for nil Server Hibernate")
	}
	if _, _, err := s.Wake(); err == nil {
		t.Fatal("expected error for nil Server Wake")
	}
	wv := s.World(DimensionOverworld)
	if wv.BlockAt(0, 64, 0) != 0 || wv.SetBlock(0, 64, 0, 1) || wv.LoadedChunks() != 0 {
		t.Fatal("expected empty WorldView for nil Server")
	}
}
