//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"gmcs/internal/config"
)

// TestVersionCommand 验证 /version 无需权限、输出服务端名称/版本/协议号，
// 并出现在命令树、帮助与命令名补全中。
func TestVersionCommand(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	instance.players = make(map[[16]byte]*session)
	var buffer bytes.Buffer
	guest := &session{server: instance, writer: &buffer, name: "Guest"}

	instance.handleCommand(guest, "/version")
	output := sessionOutputText(t, buffer.Bytes())
	for _, want := range []string{cfg.VersionName, minecraftVersion, fmt.Sprint(cfg.ProtocolVersion)} {
		if !strings.Contains(output, want) {
			t.Fatalf("/version output = %q, want %q", output, want)
		}
	}
	if strings.Contains(output, "没有权限") {
		t.Fatalf("/version should not require permission: %q", output)
	}

	spec, ok := commandByName("version")
	if !ok || spec.Level != 0 || spec.Node != "" {
		t.Fatalf("version command spec = %#v, ok = %v", spec, ok)
	}
	names := make([]string, 0)
	for _, command := range instance.serverCommands(guest) {
		names = append(names, command.Name)
	}
	if !strings.Contains(","+strings.Join(names, ",")+",", ",version,") {
		t.Fatalf("guest command tree = %v, want version", names)
	}
	matches, start, length := instance.commandSuggestions(guest, "/vers")
	if len(matches) != 1 || matches[0] != "/version" || start != 0 || length != len("/vers") {
		t.Fatalf("/vers suggestions = %v [%d,%d)", matches, start, length)
	}
	if help := instance.helpText(guest); !strings.Contains(help, "/version") {
		t.Fatalf("help text = %q, want /version", help)
	}
}
