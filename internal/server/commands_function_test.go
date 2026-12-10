//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
)

// newFunctionCommandTest 构造最小服务器与一名管理员会话（离线）。
func newFunctionCommandTest(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"FunctionAdmin"}
	instance := &Server{config: cfg}
	instance.players = make(map[[16]byte]*session)
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "FunctionAdmin"}
	instance.players[player.uuid] = player
	return instance, player, &buffer
}

// writeFunctionFiles 在 <root>/datapacks 下写入测试数据包文件
// （key 为相对 datapacks 的路径）。
func writeFunctionFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, "datapacks", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestParseFunctionFile 验证 BOM、CRLF、注释、空行与前导 '/' 的处理。
func TestParseFunctionFile(t *testing.T) {
	data := []byte("\xef\xbb\xbf# 注释\r\n\r\n/say hello\r\n   # 缩进注释\r\n  say   spaced  \r\nscoreboard players set @s obj 1\r\n")
	lines, err := parseFunctionFile(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"say hello", "say   spaced", "scoreboard players set @s obj 1"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %#v, want %#v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines[%d] = %q, want %q", i, lines[i], want[i])
		}
	}

	// 空文件与只有注释/空行的文件合法，返回空切片。
	for _, content := range []string{"", "\r\n# only comment\n   \n"} {
		lines, err := parseFunctionFile([]byte(content))
		if err != nil {
			t.Fatalf("parse %q: %v", content, err)
		}
		if len(lines) != 0 {
			t.Fatalf("parse %q = %#v, want empty", content, lines)
		}
	}

	// 非法 UTF-8 文本报错。
	if _, err := parseFunctionFile([]byte{0xff, 0xfe}); err == nil {
		t.Fatal("invalid UTF-8 should be rejected")
	}
}

// TestLoadFunctionDatapack 验证函数文件、嵌套目录、标签与循环标签的加载。
func TestLoadFunctionDatapack(t *testing.T) {
	root := t.TempDir()
	writeFunctionFiles(t, root, map[string]string{
		"pack/data/test/function/hello.mcfunction":      "/say hello from function\n",
		"pack/data/test/function/sub/nested.mcfunction": "say nested\n",
		"pack/data/test/tags/function/greeting.json":    `{"values":["test:hello","#test:extra"]}`,
		"pack/data/test/tags/function/extra.json":       `{"values":["test:sub/nested"]}`,
		"pack/data/test/tags/function/cycle_a.json":     `{"values":["#test:cycle_b"]}`,
		"pack/data/test/tags/function/cycle_b.json":     `{"values":["#test:cycle_a","test:hello"]}`,
	})
	instance := &Server{}
	if err := instance.loadFunctionDatapack(root); err != nil {
		t.Fatal(err)
	}
	if lines, ok := instance.functionLines("test:hello"); !ok || len(lines) != 1 || lines[0] != "say hello from function" {
		t.Fatalf("test:hello = %#v ok=%v", lines, ok)
	}
	if lines, ok := instance.functionLines("test:sub/nested"); !ok || len(lines) != 1 || lines[0] != "say nested" {
		t.Fatalf("test:sub/nested = %#v ok=%v", lines, ok)
	}
	if lines, ok := instance.functionTagLines("test:greeting"); !ok || len(lines) != 2 {
		t.Fatalf("test:greeting = %#v ok=%v", lines, ok)
	}
	// 循环标签不递归展开，但仍包含环外的函数引用。
	if lines, ok := instance.functionTagLines("test:cycle_a"); !ok || len(lines) != 1 || lines[0] != "say hello from function" {
		t.Fatalf("test:cycle_a = %#v ok=%v", lines, ok)
	}
	if _, ok := instance.functionLines("test:missing"); ok {
		t.Fatal("missing function should not be registered")
	}
}

// TestFunctionCommandExecutes 验证 /function 执行单函数与嵌套函数。
func TestFunctionCommandExecutes(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction": "/say hello from function\n",
		"pack/data/test/function/outer.mcfunction": "function test:hello\n",
	})
	run := func(command string) string {
		buffer.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, buffer.Bytes())
	}
	if output := run("/function test:hello"); !strings.Contains(output, "[Server] hello from function") {
		t.Fatalf("function output unexpected: %q", output)
	}
	if output := run("/function test:outer"); !strings.Contains(output, "[Server] hello from function") {
		t.Fatalf("nested function output unexpected: %q", output)
	}
}

// TestFunctionTagCommandExecutesMultiple 验证 /function #tag 执行标签内全部函数。
func TestFunctionTagCommandExecutesMultiple(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction":      "say hello from function\n",
		"pack/data/test/function/sub/nested.mcfunction": "say nested\n",
		"pack/data/test/tags/function/greeting.json":    `{"values":["test:hello","test:sub/nested"]}`,
	})
	buffer.Reset()
	instance.handleCommand(player, "/function #test:greeting")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "[Server] hello from function") || !strings.Contains(output, "[Server] nested") {
		t.Fatalf("tag function output unexpected: %q", output)
	}
}

// TestFunctionCommandUnknown 验证未知函数/标签与缺失数据包目录的错误提示。
func TestFunctionCommandUnknown(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	buffer.Reset()
	instance.handleCommand(player, "/function test:missing")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知函数：test:missing") {
		t.Fatalf("unknown function output unexpected: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/function #test:missing")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知函数标签：#test:missing") {
		t.Fatalf("unknown tag output unexpected: %q", output)
	}
}

// TestFunctionCommandRecursionGuard 验证自递归函数在深度上限处停止。
func TestFunctionCommandRecursionGuard(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/recurse.mcfunction": "function test:recurse\n",
	})
	buffer.Reset()
	instance.handleCommand(player, "/function test:recurse")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "递归深度超过限制") {
		t.Fatalf("recursion guard output unexpected: %q", output)
	}
	if count := strings.Count(output, "递归深度超过限制"); count != 1 {
		t.Fatalf("recursion guard fired %d times, want 1: %q", count, output)
	}
}
