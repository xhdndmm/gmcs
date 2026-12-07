//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestPlaySoundCommand 验证 /playsound 解析已注册声音并向目标发送
// Sound Effect；未知声音返回系统聊天错误。
func TestPlaySoundCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"SoundAdmin"}
	_, conn := joinServer(t, cfg, "SoundAdmin")

	sendCommandLine(t, conn, "/playsound minecraft:block.note_block.bell 0.8 1.2")
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	if len(payload) == 0 {
		t.Fatal("空 Sound Effect 包")
	}
	sendCommandLine(t, conn, "/playsound minecraft:not_a_real_sound")
	expectSystemChat(t, conn, "未知声音")
}
