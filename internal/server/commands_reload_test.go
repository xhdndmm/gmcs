//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
)

// runReloadCommand 执行一条命令并返回本次写入会话缓冲的文本。
func runReloadCommand(t *testing.T, instance *Server, player *session, buffer *bytes.Buffer, command string) string {
	t.Helper()
	buffer.Reset()
	instance.handleCommand(player, command)
	return sessionOutputText(t, buffer.Bytes())
}

// TestReloadCommandAddsFunction 验证 /reload 重新扫描数据包后，
// 新增函数立即可用，原有函数仍然可用。
func TestReloadCommandAddsFunction(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction": "say hello\n",
	})
	if output := runReloadCommand(t, instance, player, buffer, "/function test:hello"); !strings.Contains(output, "[Server] hello") {
		t.Fatalf("initial function output = %q", output)
	}

	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/late.mcfunction": "say late\n",
	})
	if output := runReloadCommand(t, instance, player, buffer, "/function test:late"); !strings.Contains(output, "未知函数：test:late") {
		t.Fatalf("new function should be unknown before reload: %q", output)
	}
	if output := runReloadCommand(t, instance, player, buffer, "/reload"); !strings.Contains(output, "Reloaded data packs") {
		t.Fatalf("reload output = %q", output)
	}
	if output := runReloadCommand(t, instance, player, buffer, "/function test:late"); !strings.Contains(output, "[Server] late") {
		t.Fatalf("new function output after reload = %q", output)
	}
	if output := runReloadCommand(t, instance, player, buffer, "/function test:hello"); !strings.Contains(output, "[Server] hello") {
		t.Fatalf("old function output after reload = %q", output)
	}
}

// TestReloadCommandFailureKeepsRegistry 验证数据包损坏时 /reload 报错，
// 并保留重载前的函数注册表。
func TestReloadCommandFailureKeepsRegistry(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction": "say hello\n",
	})
	if output := runReloadCommand(t, instance, player, buffer, "/function test:hello"); !strings.Contains(output, "[Server] hello") {
		t.Fatalf("initial function output = %q", output)
	}

	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/tags/function/broken.json": `{"values":`,
	})
	if output := runReloadCommand(t, instance, player, buffer, "/reload"); !strings.Contains(output, "重新加载数据包失败") {
		t.Fatalf("failed reload should report an error: %q", output)
	}
	if output := runReloadCommand(t, instance, player, buffer, "/function test:hello"); !strings.Contains(output, "[Server] hello") {
		t.Fatalf("previous registry was lost after a failed reload: %q", output)
	}
}

// TestReloadRunsLoadTagAgain 验证成功重载后 #minecraft:load 会再次执行，
// 而 /reload 不会立即执行 #minecraft:tick。
func TestReloadRunsLoadTagAgain(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/load_mark.mcfunction": "say load mark\n",
		"pack/data/test/function/tick_mark.mcfunction": "say tick mark\n",
		"pack/data/test/tags/function/load.json":       `{"values":["test:load_mark"]}`,
		"pack/data/test/tags/function/tick.json":       `{"values":["test:tick_mark"]}`,
	})
	if output := advanceScheduleTick(t, instance, buffer); !strings.Contains(output, "[Server] load mark") || !strings.Contains(output, "[Server] tick mark") {
		t.Fatalf("first tick output = %q", output)
	}
	if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "[Server] load mark") || !strings.Contains(output, "[Server] tick mark") {
		t.Fatalf("load tag should run once, tick tag every tick: %q", output)
	}
	if output := runReloadCommand(t, instance, player, buffer, "/reload"); !strings.Contains(output, "Reloaded data packs") || strings.Contains(output, "[Server] tick mark") {
		t.Fatalf("reload output should not execute #minecraft:tick: %q", output)
	}
	if output := advanceScheduleTick(t, instance, buffer); !strings.Contains(output, "[Server] load mark") {
		t.Fatalf("load tag did not rerun after reload: %q", output)
	}
	if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "[Server] load mark") {
		t.Fatalf("load tag reran more than once: %q", output)
	}
}

// TestReloadCommandPermission 验证 /reload 的等级、节点、命令树与拒绝路径。
func TestReloadCommandPermission(t *testing.T) {
	spec, ok := commandByName("reload")
	if !ok || spec.Level != 2 || spec.Node != "gmcs.command.reload" {
		t.Fatalf("reload command spec = %#v, ok = %v", spec, ok)
	}

	instance, player, buffer := newFunctionCommandTest(t)
	names := make([]string, 0, len(commands))
	for _, command := range instance.serverCommands(player) {
		names = append(names, command.Name)
	}
	if !strings.Contains(","+strings.Join(names, ",")+",", ",reload,") {
		t.Fatalf("admin command tree should list reload: %q", names)
	}

	guest := &session{server: instance, writer: buffer, name: "Guest"}
	if instance.canUseCommand(guest, spec) {
		t.Fatal("guest should not use /reload")
	}
	buffer.Reset()
	instance.handleCommand(guest, "/reload")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "你没有权限") {
		t.Fatalf("guest /reload output = %q", output)
	}

	cfg := config.Default()
	cfg.Permissions = map[string]config.StringList{"Alice": {"gmcs.command.reload"}}
	nodes := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	if !nodes.canUseCommand(&session{name: "Alice"}, spec) {
		t.Fatal("gmcs.command.reload node should allow /reload")
	}
}
