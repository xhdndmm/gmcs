//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestStopCommandSignalsServe(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/stop")
	select {
	case <-instance.stopCh:
	default:
		t.Fatal("/stop 未关闭 stopCh")
	}
}

// TestStopChannelStopsServe 验证 /stop 的 stop channel 会取消后台循环、
// 等待循环退出后从 Serve 返回，而不是在关闭世界后继续 tick。
func TestStopChannelStopsServe(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(context.Background(), listener) }()
	// 给 Serve 一点时间启动后台循环，然后模拟 /stop。
	time.Sleep(20 * time.Millisecond)
	instance.requestStop()
	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("Serve() returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve() did not stop after requestStop")
	}
}
