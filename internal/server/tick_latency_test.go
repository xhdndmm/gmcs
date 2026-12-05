//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sort"
	"testing"
	"time"

	"gmcs/internal/config"
)

// TestTickLatencyPercentiles 记录空世界 tick 的 P50/P95/P99，并提供宽松上限
// 防止 CI 上出现数量级回退。真实性能基线由 scripts/bench-baseline.sh 记录。
func TestTickLatencyPercentiles(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	const samples = 100
	values := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		start := time.Now()
		instance.tick()
		values = append(values, time.Since(start))
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	p := func(percent int) time.Duration { return values[(len(values)-1)*percent/100] }
	p50, p95, p99 := p(50), p(95), p(99)
	t.Logf("empty tick latency: P50=%s P95=%s P99=%s", p50, p95, p99)
	if p99 > time.Second {
		t.Fatalf("empty tick P99 = %s, suspect a large regression", p99)
	}
}
