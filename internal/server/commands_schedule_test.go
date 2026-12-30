//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"
)

// advanceScheduleTick 推进一个可观测的游戏刻：与实际 tickFrame 一致，先
// 增加 worldAge 再执行函数生命周期。测试使用轻量 Server（没有完整世界
// 循环），因此不调用完整的 tickFrame。
func advanceScheduleTick(t *testing.T, instance *Server, buffer *bytes.Buffer) string {
	t.Helper()
	buffer.Reset()
	instance.worldAge.Add(1)
	instance.tickFunctions()
	return sessionOutputText(t, buffer.Bytes())
}

// runScheduleCommand 执行一条命令并返回本次写入会话缓冲的文本。
func runScheduleCommand(t *testing.T, instance *Server, player *session, buffer *bytes.Buffer, command string) string {
	t.Helper()
	buffer.Reset()
	instance.handleCommand(player, command)
	return sessionOutputText(t, buffer.Bytes())
}

// TestScheduleFunctionExecutesAfterDelay 验证计划函数在到期刻执行且只执行一次。
func TestScheduleFunctionExecutesAfterDelay(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/mark.mcfunction": "say scheduled mark\n",
	})
	if output := runScheduleCommand(t, instance, player, buffer, "/schedule function test:mark 3"); !strings.Contains(output, "已安排") {
		t.Fatalf("schedule output = %q", output)
	}
	for tick := 1; tick <= 2; tick++ {
		if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "scheduled mark") {
			t.Fatalf("tick %d executed the function early: %q", tick, output)
		}
	}
	if output := advanceScheduleTick(t, instance, buffer); !strings.Contains(output, "[Server] scheduled mark") {
		t.Fatalf("scheduled function did not run at the due tick: %q", output)
	}
	if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "scheduled mark") {
		t.Fatalf("scheduled function ran more than once: %q", output)
	}
}

// TestScheduleClearPreventsExecution 验证 /schedule clear 移除同一目标的全部条目。
func TestScheduleClearPreventsExecution(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/mark.mcfunction": "say scheduled mark\n",
	})
	runScheduleCommand(t, instance, player, buffer, "/schedule function test:mark 2")
	runScheduleCommand(t, instance, player, buffer, "/schedule function test:mark 5 append")
	if output := runScheduleCommand(t, instance, player, buffer, "/schedule clear test:mark"); !strings.Contains(output, "已清除 2") {
		t.Fatalf("clear output = %q", output)
	}
	for tick := 0; tick < 8; tick++ {
		if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "scheduled mark") {
			t.Fatalf("cleared function ran on tick %d: %q", tick+1, output)
		}
	}
}

// TestScheduleTimeParsing 验证时间后缀、非正数与溢出处理。
func TestScheduleTimeParsing(t *testing.T) {
	cases := []struct {
		text    string
		want    int64
		wantErr bool
	}{
		{"1", 1, false},
		{"20t", 20, false},
		{"1s", 20, false},
		{"2d", 48000, false},
		{"+3t", 3, false},
		{" 5 ", 5, false},
		{"3T", 3, false},
		{"0", 0, true},
		{"-1", 0, true},
		{"", 0, true},
		{"s", 0, true},
		{"1.5s", 0, true},
		{"1x", 0, true},
		{"9223372036854775808", 0, true},
		{"9223372036854775807s", 0, true},
	}
	for _, c := range cases {
		got, err := parseScheduleTime(c.text)
		if c.wantErr {
			if err == nil {
				t.Fatalf("parseScheduleTime(%q) = %d, want error", c.text, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("parseScheduleTime(%q) = %d, %v; want %d", c.text, got, err, c.want)
		}
	}

	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction": "say hello\n",
	})
	for _, command := range []string{
		"/schedule function test:hello 0",
		"/schedule function test:hello 1.5s",
		"/schedule function test:hello 9223372036854775807s",
	} {
		if output := runScheduleCommand(t, instance, player, buffer, command); !strings.Contains(output, "时间无效") {
			t.Fatalf("%s output = %q, want 时间无效", command, output)
		}
	}
	instance.scheduledMu.Lock()
	pending := len(instance.scheduledFunctions)
	instance.scheduledMu.Unlock()
	if pending != 0 {
		t.Fatalf("invalid times scheduled %d entries", pending)
	}
}

// TestFunctionLoadTagRunsOnce 验证 #minecraft:load 只在首个 tick 执行一次。
func TestFunctionLoadTagRunsOnce(t *testing.T) {
	instance, _, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/on_load.mcfunction":  "say load ran\n",
		"pack/data/minecraft/tags/function/load.json": `{"values":["test:on_load"]}`,
	})
	first := advanceScheduleTick(t, instance, buffer)
	if !strings.Contains(first, "[Server] load ran") {
		t.Fatalf("first tick output = %q, want load tag execution", first)
	}
	for tick := 2; tick <= 3; tick++ {
		if output := advanceScheduleTick(t, instance, buffer); strings.Contains(output, "load ran") {
			t.Fatalf("#minecraft:load ran again on tick %d: %q", tick, output)
		}
	}
}

// TestFunctionTickTagRunsEachTick 验证 #minecraft:tick 每个 tick 都执行。
func TestFunctionTickTagRunsEachTick(t *testing.T) {
	instance, _, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/on_tick.mcfunction":  "say tick ran\n",
		"pack/data/minecraft/tags/function/tick.json": `{"values":["test:on_tick"]}`,
	})
	for tick := 1; tick <= 3; tick++ {
		if output := advanceScheduleTick(t, instance, buffer); !strings.Contains(output, "[Server] tick ran") {
			t.Fatalf("tick %d output = %q, want tick tag execution", tick, output)
		}
	}
}

// TestScheduleUnknownFunction 验证未知函数/标签在调度时即报错且不留下条目。
func TestScheduleUnknownFunction(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	if output := runScheduleCommand(t, instance, player, buffer, "/schedule function test:missing 5"); !strings.Contains(output, "未知函数：") {
		t.Fatalf("unknown function output = %q", output)
	}
	if output := runScheduleCommand(t, instance, player, buffer, "/schedule function #test:missing 5"); !strings.Contains(output, "未知函数标签：") {
		t.Fatalf("unknown tag output = %q", output)
	}
	instance.scheduledMu.Lock()
	pending := len(instance.scheduledFunctions)
	instance.scheduledMu.Unlock()
	if pending != 0 {
		t.Fatalf("unknown targets scheduled %d entries", pending)
	}
}

// TestScheduleUsageErrors 验证参数数量与目标形状错误。
func TestScheduleUsageErrors(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/hello.mcfunction": "say hello\n",
	})
	cases := []struct {
		command string
		want    string
	}{
		{"/schedule", "用法"},
		{"/schedule function", "用法"},
		{"/schedule function test:hello", "用法"},
		{"/schedule function test:hello 1 extra", "用法"},
		{"/schedule clear", "用法"},
		{"/schedule clear test:hello extra", "用法"},
		{"/schedule nope test:hello 1", "用法"},
		{"/schedule clear #", "目标无效"},
		{"/schedule clear test:", "目标无效"},
		{"/schedule function :path 1", "目标无效"},
	}
	for _, c := range cases {
		if output := runScheduleCommand(t, instance, player, buffer, c.command); !strings.Contains(output, c.want) {
			t.Fatalf("%s output = %q, want contains %q", c.command, output, c.want)
		}
	}
}
