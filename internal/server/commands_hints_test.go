//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/protocol/oracle"
)

func newHintTestServer(t *testing.T) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.Ops = []string{"Op"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	instance.players = make(map[[16]byte]*session)
	alice := &session{name: "Alice"}
	instance.players[[16]byte{1}] = alice
	op := &session{name: "Op"}
	return instance, op
}

// TestCommandSuggestionsMultiArgument 验证多参数补全与替换区间。
func TestCommandSuggestionsMultiArgument(t *testing.T) {
	instance, op := newHintTestServer(t)
	cases := []struct {
		text   string
		want   string
		start  int
		length int
	}{
		{"/gamemode creative Al", "Alice", len("/gamemode creative "), 2},
		{"/give diamond 1 Al", "Alice", len("/give diamond 1 "), 2},
		{"/kill Al", "Alice", len("/kill "), 2},
		{"/help ga", "gamemode", len("/help "), 2},
	}
	for _, c := range cases {
		matches, start, length := instance.commandSuggestions(op, c.text)
		found := false
		for _, match := range matches {
			if match == c.want {
				found = true
				break
			}
		}
		if !found || start != c.start || length != c.length {
			t.Fatalf("%q = %v [%d,%d), want contains %q [%d,%d)", c.text, matches, start, length, c.want, c.start, c.length)
		}
	}
}

// TestCommandSuggestionsExtended 验证 loot/advancement/recipe/summon 的新候选。
func TestCommandSuggestionsExtended(t *testing.T) {
	instance, op := newHintTestServer(t)
	op.server = instance
	cases := []struct {
		text string
		want string
	}{
		{"/loot ", "insert"},
		{"/loot ", "replace"},
		{"/loot replace ", "entity"},
		{"/advancement ", "grant"},
		{"/advancement grant ", "Alice"},
		{"/recipe ", "take"},
		{"/summon ", "item_frame"},
		{"/summon ", "end_crystal"},
		{"/summon ", "tnt"},
		{"/summon ", "oak_boat"},
	}
	for _, c := range cases {
		matches, _, _ := instance.commandSuggestions(op, c.text)
		found := false
		for _, match := range matches {
			if match == c.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%q suggestions = %v, want contains %q", c.text, matches, c.want)
		}
	}
}

// TestHelpCommandHint 验证 /help <command> 返回用法，未知命令给出近似提示。
func TestHelpCommandHint(t *testing.T) {
	instance, op := newHintTestServer(t)
	op.server = instance
	var buf bytes.Buffer
	setSessionWriter(op, &buf)
	instance.handleCommand(op, "/help gamemode")
	if output := sessionOutputText(t, buf.Bytes()); !strings.Contains(output, "/gamemode <模式>") {
		t.Fatalf("/help gamemode output = %q", output)
	}
	buf.Reset()
	instance.handleCommand(op, "/gamerul")
	if output := sessionOutputText(t, buf.Bytes()); !strings.Contains(output, "你是不是想输入 /gamerule") {
		t.Fatalf("unknown command hint = %q", output)
	}
}

// TestServerCommandTree 验证服务器声明包含多参数树且可编码。
func TestServerCommandTree(t *testing.T) {
	instance, op := newHintTestServer(t)
	defs := instance.serverCommands(op)
	var gamemode *protocol.CommandDef
	for i := range defs {
		if defs[i].Name == "gamemode" {
			gamemode = &defs[i]
			break
		}
	}
	if gamemode == nil || len(gamemode.Args) != 1 || len(gamemode.Args[0].Children) != 1 {
		t.Fatalf("gamemode 命令树 = %+v", gamemode)
	}
	if packet := protocol.EncodeDeclareCommands(defs); len(packet) < 16 {
		t.Fatalf("Declare Commands 包长度 = %d", len(packet))
	}
}

// TestServerCommandTreeExtended 验证新增子命令树与多层参数覆盖。
func TestServerCommandTreeExtended(t *testing.T) {
	instance, op := newHintTestServer(t)
	defs := instance.serverCommands(op)
	byName := make(map[string]*protocol.CommandDef, len(defs))
	for i := range defs {
		byName[defs[i].Name] = &defs[i]
	}
	hasChild := func(arg protocol.CommandArg, name string) bool {
		for _, child := range arg.Children {
			if child.Name == name {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"loot", "function", "advancement", "recipe", "spawnpoint", "setworldspawn", "difficulty", "tellraw", "say"} {
		def := byName[name]
		if def == nil || len(def.Args) == 0 {
			t.Fatalf("command %q missing structured args: %+v", name, def)
		}
	}
	loot := byName["loot"]
	for _, sub := range []string{"give", "spawn", "insert", "replace"} {
		found := false
		for _, arg := range loot.Args {
			if arg.Name == sub {
				found = true
			}
		}
		if !found {
			t.Fatalf("loot tree missing %q: %+v", sub, loot.Args)
		}
	}
	execute := byName["execute"]
	for _, sub := range []string{"as", "at", "positioned", "rotated", "align", "anchored", "facing", "in", "if", "unless", "store", "run"} {
		found := false
		for _, arg := range execute.Args {
			if arg.Name == sub {
				found = true
			}
		}
		if !found {
			t.Fatalf("execute tree missing %q", sub)
		}
	}
	var store protocol.CommandArg
	for _, arg := range execute.Args {
		if arg.Name == "store" {
			store = arg
		}
	}
	if !hasChild(store, "result") || !hasChild(store, "success") {
		t.Fatalf("execute store tree = %+v", store)
	}
}

// TestServerCommandTreeOracle 把服务器实际声明给管理员的完整命令树交给
// 1.21.11 官方客户端 StreamCodec 解码，校验所有 parser ID 与属性负载
// （整数/浮点/双精度/时间/布尔/实体/坐标/物品等）都能被客户端接受。
// 默认跳过；设置 GMCS_ORACLE=1 且提供客户端 jar 后运行。
func TestServerCommandTreeOracle(t *testing.T) {
	if os.Getenv("GMCS_ORACLE") == "" {
		t.Skip("set GMCS_ORACLE=1 to run the official client decoder oracle")
	}
	if !oracle.Available() {
		t.Skip("packet oracle unavailable: need GMCS_CLIENT_JAR and GMCS_MINECRAFT_LIBS")
	}
	instance, op := newHintTestServer(t)
	op.server = instance
	packet := protocol.EncodeDeclareCommands(instance.serverCommands(op))
	results, err := oracle.CheckBatch([]oracle.Case{{Stage: "play", Packet: packet}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !results[0].OK || results[0].Remaining != 0 {
		t.Fatalf("official client rejected server command tree: %+v", results)
	}
}
