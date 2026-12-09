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
	time.Sleep(40 * time.Millisecond)
	instance.handleCommand(player, "/tick freeze")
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
	time.Sleep(40 * time.Millisecond)
	if after := instance.metrics.ticks.Load(); after <= before {
		t.Fatalf("unfreeze did not resume ticks: %d -> %d", before, after)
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
