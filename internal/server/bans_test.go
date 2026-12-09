//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"
)

func TestBanCommandAndPersistence(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/ban Alice cheating")
	if !instance.isBanned("alice") {
		t.Fatal("ban 未写入名单")
	}
	buf.Reset()
	instance.handleCommand(player, "/banlist")
	if text := sessionOutputText(t, buf.Bytes()); !strings.Contains(text, "alice") {
		t.Fatalf("banlist 输出 = %q", text)
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	if !second.isBanned("ALICE") {
		t.Fatal("封禁名单未持久化")
	}
	instance.handleCommand(player, "/pardon Alice")
	if instance.isBanned("alice") {
		t.Fatal("pardon 未移除名单")
	}
}
