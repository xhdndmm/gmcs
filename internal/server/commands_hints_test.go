//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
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
