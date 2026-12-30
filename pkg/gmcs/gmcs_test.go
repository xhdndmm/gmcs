//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package gmcs_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"gmcs/pkg/gmcs"
)

func TestSDKHeadlessLifecycleAndWorldView(t *testing.T) {
	cfg := gmcs.DefaultConfig()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false

	srv, err := gmcs.NewHeadless(cfg, 2026)
	if err != nil {
		t.Fatalf("gmcs.NewHeadless: %v", err)
	}

	stone, err := gmcs.BlockStateByName("minecraft:stone")
	if err != nil {
		t.Fatalf("BlockStateByName: %v", err)
	}
	if name := gmcs.BlockNameByState(stone); name != "minecraft:stone" {
		t.Fatalf("BlockNameByState = %q, want minecraft:stone", name)
	}

	w := srv.World(gmcs.DimensionOverworld)
	if w.Dimension() != gmcs.DimensionOverworld {
		t.Fatalf("unexpected dimension: %v", w.Dimension())
	}
	snap := srv.SaveMemorySnapshot()

	if !w.SetBlock(1, 80, 1, stone) {
		t.Fatalf("SetBlock returned false")
	}
	if got := w.BlockAt(1, 80, 1); got != stone {
		t.Fatalf("BlockAt = %d, want %d", got, stone)
	}
	if ran := srv.Step(20); ran != 20 || srv.GameTick() != 20 {
		t.Fatalf("Step(20) = %d, GameTick = %d", ran, srv.GameTick())
	}
	if _, err := srv.RestoreMemorySnapshot(snap); err != nil {
		t.Fatalf("RestoreMemorySnapshot: %v", err)
	}
	if srv.GameTick() != 0 {
		t.Fatalf("expected GameTick=0 after RestoreMemorySnapshot, got %d", srv.GameTick())
	}
}

func TestSDKEventBusCommandsAndScheduler(t *testing.T) {
	bus := gmcs.NewEventBus()
	bus.OnBlockBreak(func(e *gmcs.BlockBreakEvent) {
		if e.PlayerName == "guest" {
			e.Cancel()
		}
	})

	ev := gmcs.BlockBreakEvent{PlayerName: "guest", Dimension: gmcs.DimensionOverworld, X: 1, Y: 64, Z: 1}
	if allowed := bus.EmitBlockBreak(&ev); allowed || !ev.Cancelled() {
		t.Fatalf("expected guest block break to be cancelled")
	}

	// Zero-allocation verification on hot-path event dispatch
	evAdmin := gmcs.BlockBreakEvent{PlayerName: "admin"}
	allocs := testing.AllocsPerRun(100, func() {
		evAdmin.Cancellable = gmcs.Cancellable{}
		_ = bus.EmitBlockBreak(&evAdmin)
	})
	if allocs != 0 {
		t.Fatalf("EmitBlockBreak allocs = %v, want 0", allocs)
	}

	// Custom commands
	cmds := gmcs.NewCommandRegistry()
	cmds.Register("/ping", func(sender string, args []string) string {
		return "pong:" + sender
	})
	if out, ok := cmds.Dispatch("Alice", "/PING"); !ok || out != "pong:Alice" {
		t.Fatalf("Dispatch = (%q, %v), want (pong:Alice, true)", out, ok)
	}

	// Tick scheduler
	sched := gmcs.NewScheduler()
	fired := 0
	sched.EveryTicks(2, 2, func(int64) { fired++ })
	for tick := int64(1); tick <= 6; tick++ {
		sched.Tick(tick)
	}
	if fired != 3 {
		t.Fatalf("scheduler fired %d times, want 3", fired)
	}
}

// TestSDKPublicAPISurfaceGuard 作为公开 API 兼容守卫，在编译期锁定关键导出签名。
func TestSDKPublicAPISurfaceGuard(t *testing.T) {
	var (
		_ func(gmcs.Config) (*gmcs.Server, error)           = gmcs.New
		_ func(gmcs.Config, uint64) (*gmcs.Server, error)   = gmcs.NewHeadless
		_ func() gmcs.Config                                = gmcs.DefaultConfig
		_ func(string) (gmcs.BlockState, error)             = gmcs.BlockStateByName
		_ func(gmcs.BlockState) string                      = gmcs.BlockNameByState
		_ func(*gmcs.Server, context.Context) error         = (*gmcs.Server).ListenAndServe
		_ func(*gmcs.Server, string) (string, bool)         = (*gmcs.Server).ExecuteCommand
		_ func(*gmcs.Server, int) int                       = (*gmcs.Server).Step
		_ func(*gmcs.Server) *gmcs.MemorySnapshot           = (*gmcs.Server).SaveMemorySnapshot
		_ func(*gmcs.Server) (int, error)                   = (*gmcs.Server).Hibernate
		_ func(*gmcs.Server) (bool, time.Duration, error)   = (*gmcs.Server).Wake
		_ func(*gmcs.Server) http.Handler                   = (*gmcs.Server).AgentHTTPHandler
		_ func(*gmcs.Server, gmcs.Dimension) gmcs.WorldView = (*gmcs.Server).World
	)
}
