//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/server"
	"gmcs/internal/world"
)

func TestIsLoopbackAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:6060", "[::1]:6060", "localhost:6060"} {
		if !isLoopbackAddress(addr) {
			t.Fatalf("%q 应判定为回环地址", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:6060", ":6060", "192.0.2.1:6060", "example.com:6060", "bad"} {
		if isLoopbackAddress(addr) {
			t.Fatalf("%q 不应判定为回环地址", addr)
		}
	}
}

func TestPprofRequiresLoopback(t *testing.T) {
	// 这里只验证地址判定；实际监听前由 run 拒绝非回环地址。
	if !isLoopbackAddress("127.0.0.1:6060") || !isLoopbackAddress("localhost:6060") {
		t.Fatal("loopback addresses should be accepted")
	}
	if isLoopbackAddress("0.0.0.0:6060") || isLoopbackAddress(":6060") {
		t.Fatal("wildcard addresses must be rejected")
	}
}

func TestChooseMemoryMode(t *testing.T) {
	tests := []struct {
		name     string
		free     uint64
		detected bool
		wantMode string
		wantMiB  int
	}{
		{name: "detection failed", free: 8 << 30, detected: false, wantMode: memoryModeLow, wantMiB: memoryLowLimitMiB},
		{name: "below 2g", free: (2 << 30) - 1, detected: true, wantMode: memoryModeLow, wantMiB: memoryLowLimitMiB},
		{name: "exactly 2g", free: 2 << 30, detected: true, wantMode: memoryModeMid, wantMiB: memoryMidLimitMiB},
		{name: "4g", free: 4 << 30, detected: true, wantMode: memoryModeMid, wantMiB: 2048},
		{name: "7g", free: 7 << 30, detected: true, wantMode: memoryModeMid, wantMiB: memoryMidMaxMiB},
		{name: "8g", free: 8 << 30, detected: true, wantMode: memoryModeHigh, wantMiB: memoryHighLimitMiB},
		{name: "16g", free: 16 << 30, detected: true, wantMode: memoryModeHigh, wantMiB: memoryHighMaxMiB},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mode, limit := chooseMemoryMode(test.free, test.detected)
			if mode != test.wantMode || limit != test.wantMiB {
				t.Fatalf("chooseMemoryMode = (%s,%d), want (%s,%d)", mode, limit, test.wantMode, test.wantMiB)
			}
		})
	}
}

func TestMemoryModeLimits(t *testing.T) {
	if memoryLowLimitMiB >= 500 {
		t.Fatalf("low memory limit = %d MiB, want <500", memoryLowLimitMiB)
	}
	if memoryHighLimitMiB < 4096 || memoryHighMaxMiB > 8192 {
		t.Fatalf("high memory limits = %d..%d MiB, want 4096..8192", memoryHighLimitMiB, memoryHighMaxMiB)
	}
	if memoryMidLimitMiB < memoryLowLimitMiB || memoryMidLimitMiB > memoryMidMaxMiB {
		t.Fatalf("mid memory limit = %d MiB, want %d..%d", memoryMidLimitMiB, memoryLowLimitMiB, memoryMidMaxMiB)
	}
	if level := performanceLevelForMode(memoryModeLow); level != world.PerformanceLow {
		t.Fatalf("low mode level = %v", level)
	}
	if level := performanceLevelForMode(memoryModeMid); level != world.PerformanceMid {
		t.Fatalf("mid mode level = %v", level)
	}
	if level := performanceLevelForMode(memoryModeHigh); level != world.PerformanceHigh {
		t.Fatalf("high mode level = %v", level)
	}
}

func TestResolveMemoryModeExplicitOverride(t *testing.T) {
	cfg := config.Default()
	if mode, limit := resolveMemoryMode(cfg, 16<<30, true); mode != memoryModeHigh || limit != memoryHighMaxMiB {
		t.Fatalf("auto on large host = (%s,%d)", mode, limit)
	}
	cfg.MemoryMode = "low"
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeLow || limit != memoryLowLimitMiB {
		t.Fatalf("forced low = (%s,%d)", mode, limit)
	}
	cfg.MemoryMode = "mid"
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeMid || limit != memoryMidLimitMiB {
		t.Fatalf("forced mid = (%s,%d)", mode, limit)
	}
	cfg.MemoryMode = "high"
	cfg.MemoryLimitMiB = 768
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeHigh || limit != 768 {
		t.Fatalf("forced high explicit limit = (%s,%d), want (high,768)", mode, limit)
	}
	cfg.MemoryMode = "auto"
	cfg.MemoryLimitMiB = 400
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeLow || limit != 400 {
		t.Fatalf("auto with small explicit limit = (%s,%d), want (low,400)", mode, limit)
	}
	cfg.MemoryLimitMiB = 0
	if mode, limit := resolveMemoryMode(cfg, 16<<30, true); mode != memoryModeHigh || limit != memoryHighMaxMiB {
		t.Fatalf("auto without explicit limit = (%s,%d)", mode, limit)
	}
}

// TestDiagnosticMetricsHandler 验证 /debug/metrics 返回 MetricsSnapshot JSON，
// 且未提供 metrics 时不注册该端点。
func TestDiagnosticMetricsHandler(t *testing.T) {
	mux := diagnosticMux(func() server.MetricsSnapshot {
		return server.MetricsSnapshot{Ticks: 7, Players: 2, LoadedChunks: 42, TickP99Nanos: 1234}
	})
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/debug/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var snapshot server.MetricsSnapshot
	if err := json.Unmarshal(recorder.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode metrics: %v", err)
	}
	if snapshot.Ticks != 7 || snapshot.Players != 2 || snapshot.LoadedChunks != 42 || snapshot.TickP99Nanos != 1234 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	// nil provider：/debug/metrics 不应存在。
	recorder = httptest.NewRecorder()
	diagnosticMux(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/debug/metrics", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("nil metrics status = %d, want 404", recorder.Code)
	}
}

// TestChooseMemoryModeLowAdaptive 验证低档软上限随可用内存自适应：
// 0.5 GiB 环境约 200 MiB，1–2 GiB 封顶 400 MiB。
func TestChooseMemoryModeLowAdaptive(t *testing.T) {
	cases := []struct {
		free    uint64
		wantMiB int
	}{
		{free: 300 << 20, wantMiB: memoryLowFloorMiB},
		{free: 400 << 20, wantMiB: 200},
		{free: 600 << 20, wantMiB: 300},
		{free: 1 << 30, wantMiB: 400},
		{free: (2 << 30) - 1, wantMiB: 400},
	}
	for _, test := range cases {
		mode, limit := chooseMemoryMode(test.free, true)
		if mode != memoryModeLow || limit != test.wantMiB {
			t.Fatalf("free=%dMiB chooseMemoryMode = (%s,%d), want (low,%d)",
				test.free>>20, mode, limit, test.wantMiB)
		}
	}
}
