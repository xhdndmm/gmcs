//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestStagedIPRateLimiterAndBoundedMemory(t *testing.T) {
	rl := newStagedRateLimiter()
	rl.handshake.configure(3, 1)
	rl.login.configure(2, 1)
	t0 := time.Unix(1_700_000_000, 0)

	// Stage 1: 突发 3 次放行，第 4 次拒绝，1 秒后补回 1 个令牌。
	for i := 0; i < 3; i++ {
		if !rl.AllowHandshake("203.0.113.10", t0) {
			t.Fatalf("handshake #%d should be allowed", i+1)
		}
	}
	if rl.AllowHandshake("203.0.113.10", t0) {
		t.Fatalf("4th handshake in same instant should be rejected")
	}
	if !rl.AllowHandshake("203.0.113.10", t0.Add(time.Second)) {
		t.Fatalf("handshake after 1s refill should be allowed")
	}
	if got := rl.rejectedHandshakes.Load(); got != 1 {
		t.Fatalf("rejectedHandshakes = %d, want 1", got)
	}

	// Stage 2: 登录阶段独立桶，突发 2 次放行，第 3 次拒绝。
	if !rl.AllowLogin("203.0.113.10", t0) || !rl.AllowLogin("203.0.113.10", t0) {
		t.Fatalf("first 2 logins should be allowed")
	}
	if rl.AllowLogin("203.0.113.10", t0) {
		t.Fatalf("3rd login in same instant should be rejected")
	}
	if got := rl.rejectedLogins.Load(); got != 1 {
		t.Fatalf("rejectedLogins = %d, want 1", got)
	}

	// 伪造大量独立源 IP 洪泛：桶表条目数必须严格有界（不超过 maxTrackedRateLimitIPs）。
	for i := 0; i < maxTrackedRateLimitIPs+2000; i++ {
		rl.AllowHandshake(fmt.Sprintf("198.51.%d.%d", (i>>8)&0xff, i&0xff), t0)
	}
	if n := rl.handshake.trackedCount(); n > maxTrackedRateLimitIPs {
		t.Fatalf("tracked IP count %d exceeds cap %d", n, maxTrackedRateLimitIPs)
	}
}

func TestConnectionRateLimitConfigWiring(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ConnectionRateLimit.Enabled = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	defer srv.closeWorlds()
	now := time.Unix(1_700_000_000, 0)
	for i := 0; i < 200; i++ {
		if !srv.rateLimiter.AllowHandshake("203.0.113.9", now) {
			t.Fatalf("禁用连接限流后第 %d 次握手仍被拒绝", i+1)
		}
		if !srv.rateLimiter.AllowLogin("203.0.113.9", now) {
			t.Fatalf("禁用连接限流后第 %d 次登录仍被拒绝", i+1)
		}
	}

	cfg2 := config.Default()
	cfg2.WorldDir = t.TempDir()
	cfg2.SpawnMonsters = false
	cfg2.ConnectionRateLimit.LoginBurst = 2
	cfg2.ConnectionRateLimit.LoginPerSec = 1
	cfg2.ConnectionRateLimit.MaxPreAuthPerIP = 2
	srv2, err := newServer(cfg2, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	defer srv2.closeWorlds()
	if !srv2.rateLimiter.AllowLogin("203.0.113.9", now) || !srv2.rateLimiter.AllowLogin("203.0.113.9", now) {
		t.Fatal("配置的登录突发 2 应允许前两次")
	}
	if srv2.rateLimiter.AllowLogin("203.0.113.9", now) {
		t.Fatal("配置的登录突发 2 应拒绝第三次")
	}
	l1 := srv2.acquirePreAuth("203.0.113.9")
	l2 := srv2.acquirePreAuth("203.0.113.9")
	if l1 == nil || l2 == nil {
		t.Fatal("配置的预认证上限 2 应允许前两个连接")
	}
	if l3 := srv2.acquirePreAuth("203.0.113.9"); l3 != nil {
		t.Fatal("配置的预认证上限 2 应拒绝第三个连接")
	}
	l1.release()
	l2.release()
}

func TestServerSoakBaseline(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	defer srv.closeWorlds()

	// 配置 3 个独立区域与一批生物、掉落物。
	srv.forceLoadMu.Lock()
	srv.forceLoaded = map[world.Dimension]map[world.ChunkPos]struct{}{
		world.DimensionOverworld: {
			{X: 0, Z: 0}:  {},
			{X: 16, Z: 0}: {},
			{X: 32, Z: 0}: {},
		},
	}
	srv.forceLoadMu.Unlock()

	for i := 0; i < 12; i++ {
		srv.addMob(world.DimensionOverworld, mobCow, float64(i*4)+0.5, 65, 0.5)
	}
	if dirt, err := item.FromName("minecraft:dirt", 1); err == nil {
		for i := 0; i < 6; i++ {
			srv.spawnItem(world.DimensionOverworld, dirt, float64(i*3)+0.5, 65, 2.5, 0, 0, 0, 0)
		}
	}

	// 记录基线协程数与速率限制指标导出。
	srv.tick()
	baseGoroutines := runtime.NumGoroutine()

	var crossTasks atomic.Int64
	const soakTicks = 120
	for i := 0; i < soakTicks; i++ {
		if i%10 == 0 {
			srv.RouteRegionTask(RegionTask{
				Kind:        RegionTaskBlockUpdate,
				TargetDim:   world.DimensionOverworld,
				TargetChunk: world.ChunkPos{X: 16, Z: 0},
				Run: func(_ *TickRegion) {
					crossTasks.Add(1)
				},
			})
		}
		srv.tick()
	}

	snap := srv.MetricsSnapshot()
	if snap.Ticks < soakTicks+1 {
		t.Fatalf("ticks = %d, want >= %d", snap.Ticks, soakTicks+1)
	}
	if snap.ActiveRegions != 3 {
		t.Fatalf("active regions = %d, want 3", snap.ActiveRegions)
	}
	if snap.RegionDroppedTasks != 0 {
		t.Fatalf("dropped region tasks = %d, want 0", snap.RegionDroppedTasks)
	}
	if crossTasks.Load() != soakTicks/10 {
		t.Fatalf("executed cross-region tasks = %d, want %d", crossTasks.Load(), soakTicks/10)
	}
	if afterGo := runtime.NumGoroutine(); afterGo > baseGoroutines+16 {
		t.Fatalf("goroutine leak suspected: before=%d after=%d", baseGoroutines, afterGo)
	}
	prom := srv.RenderPrometheusMetrics()
	if !strings.Contains(prom, `gmcs_rate_limited_connections_total{stage="handshake"}`) {
		t.Fatalf("prometheus output missing rate limit metric")
	}
}
