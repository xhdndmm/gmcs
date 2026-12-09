//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
)

func TestRandomCommand(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/random value 5 5")
	if !bytes.Contains(buf.Bytes(), []byte("5")) {
		t.Fatalf("random value output = %q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/random roll 1")
	if !bytes.Contains(buf.Bytes(), []byte("1")) {
		t.Fatalf("random roll output = %q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/random value 10 1")
	if !bytes.Contains(buf.Bytes(), []byte("无效")) {
		t.Fatalf("invalid random range output = %q", buf.Bytes())
	}
}
