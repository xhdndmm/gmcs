//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestOpCommandAndPersistence(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/op Alice 2")
	if got := instance.opLevel("alice"); got != 2 {
		t.Fatalf("opLevel(Alice) = %d, want 2", got)
	}
	instance.handleCommand(player, "/deop Alice")
	if got := instance.opLevel("Alice"); got != 0 {
		t.Fatalf("opLevel(Alice) after deop = %d, want 0", got)
	}
	instance.handleCommand(player, "/op Bob 3")
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	if got := second.opLevel("bob"); got != 3 {
		t.Fatalf("persisted opLevel(Bob) = %d, want 3", got)
	}
	if got := second.opLevel("BossAdmin"); got != 4 {
		t.Fatalf("persisted opLevel(BossAdmin) = %d, want 4", got)
	}
	// /deop 必须持久化为空/减少后的名单，不能重启后从 gmcs.json 复活。
	instance.handleCommand(player, "/deop Bob")
	third, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer third.closeWorlds()
	if got := third.opLevel("Bob"); got != 0 {
		t.Fatalf("deop not persisted: opLevel(Bob) = %d", got)
	}
}

func TestConsoleOpDeopRecovery(t *testing.T) {
	instance, _, _ := newBossBarCommandTest(t)
	if output, stop := instance.ExecuteConsoleCommand("op ConsoleAdmin 3"); stop || output == "" {
		t.Fatalf("console op output=%q stop=%v", output, stop)
	}
	if got := instance.opLevel("ConsoleAdmin"); got != 3 {
		t.Fatalf("console opLevel = %d, want 3", got)
	}
	if output, stop := instance.ExecuteConsoleCommand("deop ConsoleAdmin"); stop || output == "" {
		t.Fatalf("console deop output=%q stop=%v", output, stop)
	}
	if got := instance.opLevel("ConsoleAdmin"); got != 0 {
		t.Fatalf("console deopLevel = %d, want 0", got)
	}
}
