//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
)

func TestWaypointListAndModifyCommand(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "wp")

	if _, ok := commandByName("waypoint"); !ok {
		t.Fatal("waypoint 命令未注册")
	}

	// 1. /waypoint list 返回当前维度在线路径点数量。
	instance.handleCommand(player, "/execute store result score Builder wp run waypoint list")
	if got := instance.scoreboardScore("Builder", "wp"); got != 1 {
		t.Fatalf("waypoint list count = %d, want 1", got)
	}

	// 2. modify color <named>
	res := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s color gold")
	if !res.success {
		t.Fatalf("waypoint modify color gold 应成功")
	}
	cfg, ok := instance.waypointIconFor(player.uuid)
	if !ok || !cfg.HasColor || cfg.Color != 0xFFAA00 {
		t.Fatalf("gold 颜色 = %+v, ok=%v, want #FFAA00", cfg, ok)
	}

	// 3. modify color hex <RRGGBB>
	res = instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s color hex 12ab34")
	if !res.success {
		t.Fatalf("waypoint modify color hex 应成功")
	}
	cfg, _ = instance.waypointIconFor(player.uuid)
	if !cfg.HasColor || cfg.Color != 0x12AB34 {
		t.Fatalf("hex 颜色 = %+v, want #12AB34", cfg)
	}

	// 非法 hex 失败
	if bad := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s color hex ZZZZZZ"); bad.success {
		t.Fatalf("非法 hex 颜色应失败")
	}

	// 4. modify style set / reset
	res = instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s style set bowtie")
	if !res.success {
		t.Fatalf("waypoint modify style set 应成功")
	}
	cfg, _ = instance.waypointIconFor(player.uuid)
	if cfg.Style != "minecraft:bowtie" {
		t.Fatalf("style = %q, want minecraft:bowtie", cfg.Style)
	}

	// 5. color reset + style reset 清理配置项。
	if r := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s color reset"); !r.success {
		t.Fatalf("color reset 应成功")
	}
	if r := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/waypoint modify @s style reset"); !r.success {
		t.Fatalf("style reset 应成功")
	}
	if _, ok := instance.waypointIconFor(player.uuid); ok {
		t.Fatalf("全部重置后不应残留路径点自定义配置")
	}
}
