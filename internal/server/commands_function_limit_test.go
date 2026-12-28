//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFunctionDefaultCommandChainLengthAllowsSmallFunction 验证默认
// maxCommandChainLength（65536）不会阻止小型函数完整执行。
func TestFunctionDefaultCommandChainLengthAllowsSmallFunction(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	instance.rules.reset()
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/three.mcfunction": "say one\nsay two\nsay three\n",
	})
	if value, ok := instance.rules.get("minecraft:max_command_sequence_length"); !ok || value != "65536" {
		t.Fatalf("default maxCommandChainLength = %q ok=%v, want 65536", value, ok)
	}
	buffer.Reset()
	instance.handleCommand(player, "/function test:three")
	output := sessionOutputText(t, buffer.Bytes())
	for _, want := range []string{"[Server] one", "[Server] two", "[Server] three"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output %q missing %q", output, want)
		}
	}
	if strings.Contains(output, "命令链长度超过限制") {
		t.Fatalf("default limit reported unexpectedly: %q", output)
	}
}

// TestFunctionMaxCommandChainLengthStopsAfterLimit 验证规则设为 1 时
// 只执行第一条命令，并且只报告一次超限。
func TestFunctionMaxCommandChainLengthStopsAfterLimit(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	instance.rules.reset()
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/limited.mcfunction": "say one\nsay two\nsay three\n",
	})
	instance.handleCommand(player, "/gamerule minecraft:max_command_sequence_length 1")
	if got := instance.rules.maxCommandChainLength.Load(); got != 1 {
		t.Fatalf("maxCommandChainLength = %d, want 1", got)
	}
	buffer.Reset()
	instance.handleCommand(player, "/function test:limited")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "[Server] one") {
		t.Fatalf("output %q missing the first command", output)
	}
	for _, unwanted := range []string{"[Server] two", "[Server] three"} {
		if strings.Contains(output, unwanted) {
			t.Fatalf("output %q unexpectedly contains %q", output, unwanted)
		}
	}
	if count := strings.Count(output, "命令链长度超过限制（1）"); count != 1 {
		t.Fatalf("limit report fired %d times, want 1: %q", count, output)
	}
}

// TestFunctionMaxCommandChainLengthSharedByNestedCalls 验证嵌套函数与
// 调用方共享同一命令链预算，而不是各自重置。
func TestFunctionMaxCommandChainLengthSharedByNestedCalls(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	instance.rules.reset()
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/outer.mcfunction": "function test:inner\nsay outer-after\n",
		"pack/data/test/function/inner.mcfunction": "say inner-one\nsay inner-two\n",
	})
	instance.handleCommand(player, "/gamerule minecraft:max_command_sequence_length 3")
	buffer.Reset()
	instance.handleCommand(player, "/function test:outer")
	output := sessionOutputText(t, buffer.Bytes())
	for _, want := range []string{"[Server] inner-one", "[Server] inner-two"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output %q missing %q", output, want)
		}
	}
	if strings.Contains(output, "[Server] outer-after") {
		t.Fatalf("nested call reset the budget: %q", output)
	}
	if count := strings.Count(output, "命令链长度超过限制（3）"); count != 1 {
		t.Fatalf("limit report fired %d times, want 1: %q", count, output)
	}
}

// TestGameRuleMaxCommandChainLengthPersistence 验证规则可通过 /gamerule
// 设置与查询，并持久化到 level.json。
func TestGameRuleMaxCommandChainLengthPersistence(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	instance.rules.reset()
	instance.handleCommand(player, "/gamerule minecraft:max_command_sequence_length 7")
	buffer.Reset()
	instance.handleCommand(player, "/gamerule minecraft:max_command_sequence_length")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "minecraft:max_command_sequence_length = 7") {
		t.Fatalf("query output unexpected: %q", output)
	}
	content, err := os.ReadFile(filepath.Join(instance.config.WorldDir, levelFileName))
	if err != nil {
		t.Fatal(err)
	}
	var state levelState
	if err := json.Unmarshal(content, &state); err != nil {
		t.Fatal(err)
	}
	loaded := &Server{config: instance.config}
	loaded.rules.reset()
	if err := loaded.loadLevelState(); err != nil {
		t.Fatal(err)
	}
	if got := loaded.rules.maxCommandChainLength.Load(); got != 7 {
		t.Fatalf("restored maxCommandChainLength = %d, want 7", got)
	}
}
