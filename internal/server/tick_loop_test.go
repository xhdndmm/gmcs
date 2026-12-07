//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"testing"
	"time"

	"gmcs/internal/config"
)

// TestAdvanceTickDeadline 验证固定步长与过载重置规则。
func TestAdvanceTickDeadline(t *testing.T) {
	base := time.Unix(0, 0)
	interval := 50 * time.Millisecond
	maxLag := 2 * time.Second
	if got := advanceTickDeadline(base.Add(20*time.Millisecond), base, interval, maxLag); !got.Equal(base.Add(interval)) {
		t.Fatalf("正常追帧目标 = %v, want %v", got, base.Add(interval))
	}
	if got := advanceTickDeadline(base.Add(3*time.Second), base, interval, maxLag); !got.Equal(base.Add(3*time.Second + interval)) {
		t.Fatalf("过载重置目标 = %v, want %v", got, base.Add(3*time.Second+interval))
	}
	if got := advanceTickDeadline(base, base, 0, maxLag); !got.Equal(base) {
		t.Fatalf("零间隔目标 = %v, want now", got)
	}
}

// TestTickLoopRunsAtConfiguredRate 验证 tickLoop 按配置间隔驱动 tick 并能在
// ctx 取消后退出（不依赖 time.Ticker 的丢帧行为）。
func TestTickLoopRunsAtConfiguredRate(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	instance.tickInterval = 5 * time.Millisecond
	instance.chunkUnloadInterval = time.Hour
	instance.playerAutosaveInterval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		instance.tickLoop(ctx)
		close(done)
	}()
	time.Sleep(120 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("tickLoop 未在 ctx 取消后退出")
	}
	if ticks := instance.metrics.ticks.Load(); ticks < 5 {
		t.Fatalf("120 ms 内只运行了 %d 帧", ticks)
	}
}
