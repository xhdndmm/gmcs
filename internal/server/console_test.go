//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/config"
)

func TestExecuteConsoleCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.MaxPlayers = 7
	cfg.WorldSeed = 123456789
	instance := &Server{config: cfg, players: make(map[[16]byte]*session)}

	if output, stop := instance.ExecuteConsoleCommand("help"); stop || !strings.Contains(output, "save-all") {
		t.Fatalf("help = %q, stop=%v", output, stop)
	}
	if output, stop := instance.ExecuteConsoleCommand("/list"); stop || !strings.Contains(output, "0/7") {
		t.Fatalf("list = %q, stop=%v", output, stop)
	}
	if output, stop := instance.ExecuteConsoleCommand("seed"); stop || !strings.Contains(output, "123456789") {
		t.Fatalf("seed = %q, stop=%v", output, stop)
	}
	if output, stop := instance.ExecuteConsoleCommand(`say hello "server console"`); stop || !strings.Contains(output, "server console") {
		t.Fatalf("say = %q, stop=%v", output, stop)
	}
	if output, stop := instance.ExecuteConsoleCommand("stop"); !stop || !strings.Contains(output, "停止") {
		t.Fatalf("stop = %q, stop=%v", output, stop)
	}
	if output, stop := instance.ExecuteConsoleCommand("definitely-unknown"); stop || !strings.Contains(output, "未知控制台命令") {
		t.Fatalf("unknown = %q, stop=%v", output, stop)
	}
}

func TestExecuteConsoleSaveAll(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance := &Server{config: cfg, players: make(map[[16]byte]*session)}
	output, stop := instance.ExecuteConsoleCommand("save-all")
	if stop {
		t.Fatal("save-all must not stop server")
	}
	if !strings.Contains(output, "已保存全部世界") {
		t.Fatalf("save-all = %q", output)
	}
}
