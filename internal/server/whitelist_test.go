//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"
)

func TestWhitelistCommandAndPersistence(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/whitelist add Alice")
	instance.handleCommand(player, "/whitelist on")
	if !instance.isWhitelisted("alice") || instance.isWhitelisted("Bob") {
		t.Fatal("白名单匹配错误")
	}
	buf.Reset()
	instance.handleCommand(player, "/whitelist list")
	if text := sessionOutputText(t, buf.Bytes()); !strings.Contains(text, "alice") {
		t.Fatalf("whitelist list 输出 = %q", text)
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	if !second.isWhitelisted("ALICE") || second.isWhitelisted("Bob") {
		t.Fatal("白名单未持久化")
	}
}
