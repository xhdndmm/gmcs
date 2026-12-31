//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"
)

func TestStopwatchCommandAndExecuteCondition(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "sw")

	now := time.Unix(1_700_000_000, 0)
	instance.stopwatchNow = func() time.Time { return now }

	if _, ok := commandByName("stopwatch"); !ok {
		t.Fatal("stopwatch 命令未注册")
	}

	// 1. 创建秒表并验证重复创建失败。
	res := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/stopwatch create demo:race")
	if !res.success {
		t.Fatalf("stopwatch create 应成功，got %+v", res)
	}
	dup := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/stopwatch create demo:race")
	if dup.success {
		t.Fatalf("重复创建同名秒表应失败")
	}

	// 2. 推进 2.5 秒并验证 query（默认 scale=1 -> 2，scale=10 -> 25）。
	now = now.Add(2500 * time.Millisecond)
	instance.handleCommand(player, "/execute store result score Builder sw run stopwatch query demo:race")
	if got := instance.scoreboardScore("Builder", "sw"); got != 2 {
		t.Fatalf("stopwatch query (scale=1) = %d, want 2", got)
	}
	instance.handleCommand(player, "/execute store result score Builder sw run stopwatch query demo:race 10")
	if got := instance.scoreboardScore("Builder", "sw"); got != 25 {
		t.Fatalf("stopwatch query (scale=10) = %d, want 25", got)
	}

	// 3. execute if/unless stopwatch 浮点范围比较。
	instance.handleCommand(player, "/execute if stopwatch demo:race 2.0..3.0 run scoreboard players set Builder sw 101")
	if got := instance.scoreboardScore("Builder", "sw"); got != 101 {
		t.Fatalf("execute if stopwatch 2.0..3.0 未命中，score = %d", got)
	}
	instance.handleCommand(player, "/execute if stopwatch demo:race 3.0.. run scoreboard players set Builder sw 102")
	if got := instance.scoreboardScore("Builder", "sw"); got != 101 {
		t.Fatalf("execute if stopwatch 3.0.. 不应命中，score = %d", got)
	}
	instance.handleCommand(player, "/execute unless stopwatch demo:race ..2.0 run scoreboard players set Builder sw 103")
	if got := instance.scoreboardScore("Builder", "sw"); got != 103 {
		t.Fatalf("execute unless stopwatch ..2.0 应命中，score = %d", got)
	}

	// 4. restart 重置计时为 0。
	if r := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/stopwatch restart demo:race"); !r.success {
		t.Fatalf("stopwatch restart 应成功")
	}
	instance.handleCommand(player, "/execute if stopwatch demo:race ..0.1 run scoreboard players set Builder sw 104")
	if got := instance.scoreboardScore("Builder", "sw"); got != 104 {
		t.Fatalf("restart 后 stopwatch 应命中 ..0.1，score = %d", got)
	}

	// 5. remove 移除后 query 失败且 unless stopwatch 命中。
	if r := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/stopwatch remove demo:race"); !r.success {
		t.Fatalf("stopwatch remove 应成功")
	}
	if q := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/stopwatch query demo:race"); q.success {
		t.Fatalf("remove 后 query 应失败")
	}
	instance.handleCommand(player, "/execute unless stopwatch demo:race 0..10 run scoreboard players set Builder sw 105")
	if got := instance.scoreboardScore("Builder", "sw"); got != 105 {
		t.Fatalf("remove 后 unless stopwatch 应命中，score = %d", got)
	}
}
