//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/registry"
)

func addExecuteStoreObjective(t *testing.T, instance *Server, player *session, name string) {
	t.Helper()
	instance.handleCommand(player, "/scoreboard objectives add "+name+" dummy")
	instance.scoreboardMu.Lock()
	_, exists := instance.objectives[name]
	instance.scoreboardMu.Unlock()
	if !exists {
		t.Fatalf("objective %s was not created", name)
	}
}

func TestExecuteStoreResultAndSuccessScore(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.config.WorldSeed = 987654321
	addExecuteStoreObjective(t, instance, player, "execstore")
	buffer.Reset()

	instance.handleCommand(player, "/execute store result score Builder execstore run seed")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 987654321 {
		t.Fatalf("store result = %d, want world seed 987654321", got)
	}
	if !strings.Contains(buffer.String(), "世界种子") {
		t.Fatalf("run feedback missing: %q", buffer.String())
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute store success score Builder execstore run seed")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 1 {
		t.Fatalf("store success = %d, want 1", got)
	}
	if !strings.Contains(buffer.String(), "世界种子") {
		t.Fatalf("run feedback missing: %q", buffer.String())
	}

	// 字面量记分持有者（原版常见的假玩家用法）。
	instance.handleCommand(player, "/execute store result score #result execstore run seed")
	if got := instance.scoreboardScore("#result", "execstore"); got != 987654321 {
		t.Fatalf("store result for fake holder = %d, want world seed", got)
	}

	// store 可以包裹其它 execute 子命令。
	instance.handleCommand(player, "/execute store success score Builder execstore positioned 5 100 7 run setblock ~ ~ ~ minecraft:stone")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 1 {
		t.Fatalf("store success after positioned = %d, want 1", got)
	}
	if got := instance.testWorld().BlockAt(5, 100, 7); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatalf("positioned store block = %d, want stone", got)
	}
}

func TestExecuteStoreConditionAndFailureCounts(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	addExecuteStoreObjective(t, instance, player, "execstore")
	instance.handleCommand(player, "/setblock 5 100 7 minecraft:stone")
	buffer.Reset()

	instance.handleCommand(player, "/execute store success score Builder execstore if block 5 100 7 minecraft:stone")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 1 {
		t.Fatalf("matching condition = %d, want 1", got)
	}

	instance.handleCommand(player, "/execute store success score Builder execstore if block 5 100 8 minecraft:stone")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 0 {
		t.Fatalf("failing condition = %d, want 0", got)
	}

	before := instance.testWorld().BlockAt(5, 100, 9)
	buffer.Reset()
	instance.handleCommand(player, "/execute store result score Builder execstore if block 5 100 8 minecraft:stone run setblock 5 100 9 minecraft:stone")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 0 {
		t.Fatalf("failing condition before run = %d, want 0", got)
	}
	if got := instance.testWorld().BlockAt(5, 100, 9); got != before {
		t.Fatalf("run executed despite failing condition: block = %d, want %d", got, before)
	}
}

func TestExecuteStoreUnknownCommandStoresZero(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	addExecuteStoreObjective(t, instance, player, "execstore")
	buffer.Reset()

	instance.handleCommand(player, "/execute store success score Builder execstore run gmcs-no-such-command")
	if got := instance.scoreboardScore("Builder", "execstore"); got != 0 {
		t.Fatalf("unknown command = %d, want 0", got)
	}
	if !strings.Contains(buffer.String(), "未知命令") {
		t.Fatalf("unknown command feedback missing: %q", buffer.String())
	}
}

func TestExecuteStoreInvalidTargets(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	addExecuteStoreObjective(t, instance, player, "execstore")
	cases := []struct {
		command string
		want    string
	}{
		{"/execute store result score Builder missing run say hi", "未知记分项"},
		{"/execute store result bossbar gmcs:test value run say hi", "Boss 条不存在"},
		{"/execute store result storage gmcs:test k int 1 run say hi", "只支持 score、block、entity 或 bossbar"},
		{"/execute store success score @a execstore run say hi", "字面量"},
		{"/execute store value score Builder execstore run say hi", "result 或 success"},
		{"/execute store result score Builder execstore", "用法"},
		{"/execute store result score Builder execstore store success score Builder execstore run say hi", "只能指定一个目标"},
	}
	for _, tc := range cases {
		buffer.Reset()
		instance.handleCommand(player, tc.command)
		if !strings.Contains(buffer.String(), tc.want) {
			t.Fatalf("%q feedback = %q, want substring %q", tc.command, buffer.String(), tc.want)
		}
	}
	if got := instance.scoreboardScore("Builder", "execstore"); got != 0 {
		t.Fatalf("invalid store targets changed score to %d, want 0", got)
	}
}
