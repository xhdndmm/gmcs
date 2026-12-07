//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"testing"

	"gmcs/internal/config"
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
		{name: "exactly 2g", free: 2 << 30, detected: true, wantMode: memoryModeHigh, wantMiB: memoryHighLimitMiB},
		{name: "above 2g", free: 16 << 30, detected: true, wantMode: memoryModeHigh, wantMiB: memoryHighLimitMiB},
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
	if memoryHighLimitMiB >= 4096 {
		t.Fatalf("high memory limit = %d MiB, want <4096", memoryHighLimitMiB)
	}
}

func TestResolveMemoryModeExplicitOverride(t *testing.T) {
	cfg := config.Default()
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeHigh || limit != memoryHighLimitMiB {
		t.Fatalf("auto on large host = (%s,%d)", mode, limit)
	}
	cfg.MemoryMode = "low"
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeLow || limit != memoryLowLimitMiB {
		t.Fatalf("forced low = (%s,%d)", mode, limit)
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
	if mode, limit := resolveMemoryMode(cfg, 8<<30, true); mode != memoryModeHigh || limit != memoryHighLimitMiB {
		t.Fatalf("auto without explicit limit = (%s,%d)", mode, limit)
	}
}
