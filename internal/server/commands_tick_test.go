//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"testing"
	"time"
)

func TestTickCommandFreezeAndQuery(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.tickInterval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		instance.tickLoop(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()
	// 等待后台循环至少执行一帧，并让冻结命令前已在执行的一帧结算完。
	waitForTicks(t, instance, 0, time.Second)
	instance.handleCommand(player, "/tick freeze")
	time.Sleep(100 * time.Millisecond)
	before := instance.metrics.ticks.Load()
	time.Sleep(60 * time.Millisecond)
	if after := instance.metrics.ticks.Load(); after != before {
		t.Fatalf("frozen tick loop advanced %d -> %d", before, after)
	}
	buf.Reset()
	instance.handleCommand(player, "/tick query")
	if text := sessionOutputText(t, buf.Bytes()); text == "" {
		t.Fatal("tick query produced no output")
	}
	instance.handleCommand(player, "/tick unfreeze")
	// CI race runner 上后台帧可能被调度延迟，不能用固定 40ms 断言。
	waitForTicks(t, instance, before, 3*time.Second)
}

// waitForTicks 等待服务器 tick 计数超过 above；超时则测试失败。
func waitForTicks(t *testing.T, instance *Server, above int64, timeout time.Duration) int64 {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		ticks := instance.metrics.ticks.Load()
		if ticks > above {
			return ticks
		}
		if time.Now().After(deadline) {
			t.Fatalf("tick loop did not advance above %d within %v (current %d)", above, timeout, ticks)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTickCommandStepAndRate(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/tick step 3")
	if !instance.tickFrozen.Load() || instance.tickSteps.Load() != 3 {
		t.Fatal("tick step did not queue frozen steps")
	}
	buf.Reset()
	instance.handleCommand(player, "/tick rate 10")
	if got := instance.currentTickInterval(); got != 100*time.Millisecond {
		t.Fatalf("tick rate interval = %v, want 100ms", got)
	}
	instance.handleCommand(player, "/tick rate 0")
	if got := instance.currentTickInterval(); got != 100*time.Millisecond {
		t.Fatalf("invalid rate changed interval: %v", got)
	}
}
