//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/world"
)

// TestFunctionMacroSubstitution 验证 $(name) 占位符替换、多个占位符与
// 数字/布尔值转字符串。
func TestFunctionMacroSubstitution(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/greet.mcfunction": "$say $(greeting), $(name)!\n",
		"pack/data/test/function/count.mcfunction": "$say count=$(count) enabled=$(enabled)\n",
	})
	run := func(command string) string {
		buffer.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, buffer.Bytes())
	}
	if output := run(`/function test:greet {"greeting":"hello world","name":"Steve"}`); !strings.Contains(output, "[Server] hello world, Steve!") {
		t.Fatalf("macro substitution output unexpected: %q", output)
	}
	if output := run(`/function test:count {"count":42,"enabled":true}`); !strings.Contains(output, "[Server] count=42 enabled=1") {
		t.Fatalf("macro number/bool conversion output unexpected: %q", output)
	}
}

// TestFunctionMacroMissingArgument 验证缺少占位符参数时只报错且不执行任何行。
func TestFunctionMacroMissingArgument(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/missing.mcfunction": "$say executed $(message)\n",
		"pack/data/test/function/partial.mcfunction": "$say first\n$say $(missing)\n",
	})
	run := func(command string) string {
		buffer.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, buffer.Bytes())
	}
	// 完全不提供参数对象。
	output := run("/function test:missing")
	if !strings.Contains(output, "缺少宏参数：message") || strings.Contains(output, "executed") {
		t.Fatalf("missing macro args output unexpected: %q", output)
	}
	// 提供了参数对象但缺少占位符对应的键。
	output = run(`/function test:missing {"other":"x"}`)
	if !strings.Contains(output, "缺少宏参数：message") || strings.Contains(output, "executed") {
		t.Fatalf("missing macro key output unexpected: %q", output)
	}
	// 后面的行缺少参数时，前面的合法宏行也不能执行。
	output = run("/function test:partial")
	if !strings.Contains(output, "缺少宏参数：missing") || strings.Contains(output, "first") {
		t.Fatalf("partial macro output unexpected: %q", output)
	}
}

// TestFunctionMacroIgnoresPlainLines 验证宏函数中不以 '$' 开头的行被忽略。
func TestFunctionMacroIgnoresPlainLines(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/mixed.mcfunction": "say ignored line\n$say $(message)\n",
	})
	buffer.Reset()
	instance.handleCommand(player, `/function test:mixed {"message":"macro only"}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "[Server] macro only") || strings.Contains(output, "ignored line") {
		t.Fatalf("mixed macro output unexpected: %q", output)
	}
}

// TestFunctionNonMacroIgnoresArguments 验证非宏函数忽略传入的参数对象。
func TestFunctionNonMacroIgnoresArguments(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/plain.mcfunction": "say plain output\n",
	})
	buffer.Reset()
	instance.handleCommand(player, `/function test:plain {"unused":"value"}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "[Server] plain output") || strings.Contains(output, "宏参数") {
		t.Fatalf("non-macro with args output unexpected: %q", output)
	}
}

// TestFunctionMacroInvalidArguments 验证非法 JSON、非对象参数、嵌套值与 null 被拒绝。
func TestFunctionMacroInvalidArguments(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/macro.mcfunction": "$say value=$(value)\n",
	})
	run := func(command string) string {
		buffer.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, buffer.Bytes())
	}
	if output := run(`/function test:macro {"value":}`); !strings.Contains(output, "宏参数必须是合法的 JSON 对象") || strings.Contains(output, "value=") {
		t.Fatalf("invalid JSON output unexpected: %q", output)
	}
	if output := run(`/function test:macro {"value":1} junk`); !strings.Contains(output, "对象后存在多余内容") {
		t.Fatalf("trailing content output unexpected: %q", output)
	}
	if output := run("/function test:macro 42"); !strings.Contains(output, "宏参数必须是 JSON 对象") {
		t.Fatalf("non-object args output unexpected: %q", output)
	}
	if output := run(`/function test:macro {"value":{"nested":"x"}}`); !strings.Contains(output, "不支持嵌套值") {
		t.Fatalf("nested value output unexpected: %q", output)
	}
	if output := run(`/function test:macro {"value":null}`); !strings.Contains(output, "不支持 null") {
		t.Fatalf("null value output unexpected: %q", output)
	}
}

// TestFunctionTagRejectsMacroArguments 验证函数标签拒绝宏参数且不执行标签内容。
func TestFunctionTagRejectsMacroArguments(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/tagbody.mcfunction": "say tag executed\n",
		"pack/data/test/tags/function/greeting.json": `{"values":["test:tagbody"]}`,
	})
	buffer.Reset()
	instance.handleCommand(player, `/function #test:greeting {"a":"b"}`)
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "函数标签不支持宏参数：#test:greeting") || strings.Contains(output, "tag executed") {
		t.Fatalf("tag macro args output unexpected: %q", output)
	}
	// 不带参数时标签行为保持不变。
	buffer.Reset()
	instance.handleCommand(player, "/function #test:greeting")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "[Server] tag executed") {
		t.Fatalf("tag without args output unexpected: %q", output)
	}
}

// TestFunctionNestedMacroCall 验证普通函数内可以带 JSON 参数调用宏函数。
func TestFunctionNestedMacroCall(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/greet.mcfunction": "$say $(greeting), $(name)!\n",
		"pack/data/test/function/outer.mcfunction": "function test:greet {\"greeting\":\"hi\",\"name\":\"Alex\"}\n",
	})
	buffer.Reset()
	instance.handleCommand(player, "/function test:outer")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "[Server] hi, Alex!") {
		t.Fatalf("nested macro call output unexpected: %q", output)
	}
}

// TestFunctionMacroWithStorageBlockEntity 验证 /function <id> with storage|block|entity 宏参数展开。
func TestFunctionMacroWithStorageBlockEntity(t *testing.T) {
	instance, player, buffer := newFunctionCommandTest(t)
	w, err := world.Open(instance.config.WorldDir, world.FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	instance.worlds = map[world.Dimension]*world.World{world.DimensionOverworld: w}
	instance.publishWorldsCacheLocked()
	player.joined.Store(true)
	player.health = 20
	player.food = 20

	writeFunctionFiles(t, instance.config.WorldDir, map[string]string{
		"pack/data/test/function/say_kv.mcfunction":     "$say $(k)=$(v)\n",
		"pack/data/test/function/say_entity.mcfunction": "$say hp=$(Health) food=$(FoodLevel)\n",
		"pack/data/test/function/say_block.mcfunction":  "$say loot=$(LootTable)\n",
	})

	// 1. with storage (root & nested path)
	instance.handleCommand(player, `/data merge storage test:cfg {k:"hello",v:42,sub:{k:"nested",v:true}}`)
	buffer.Reset()
	instance.handleCommand(player, "/function test:say_kv with storage test:cfg")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "[Server] hello=42") {
		t.Fatalf("with storage root output unexpected: %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, "/function test:say_kv with storage test:cfg sub")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "[Server] nested=1") {
		t.Fatalf("with storage path output unexpected: %q", out)
	}

	// 2. with entity
	buffer.Reset()
	instance.handleCommand(player, "/function test:say_entity with entity @s")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "hp=20") || !strings.Contains(out, "food=20") {
		t.Fatalf("with entity output unexpected: %q", out)
	}

	// 3. with block (place a chest block entity at 0, 5, 0)
	if err := w.SetBlockEntity(0, 5, 0, world.BlockEntity{
		TypeID:    0,
		LootTable: "minecraft:chests/simple_dungeon",
	}); err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	instance.handleCommand(player, "/function test:say_block with block 0 5 0")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "loot=minecraft:chests/simple_dungeon") {
		t.Fatalf("with block output unexpected: %q", out)
	}

	// 4. missing storage path returns clean error without executing
	buffer.Reset()
	instance.handleCommand(player, "/function test:say_kv with storage test:cfg missing")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未找到路径") {
		t.Fatalf("missing storage path output unexpected: %q", out)
	}
}
