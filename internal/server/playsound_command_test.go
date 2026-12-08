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

// TestPlaySoundSourcePosition 验证官方参数顺序：source 分类、绝对坐标、
// volume/pitch/min_volume；坐标按协议量化到 1/8 方块。
func TestPlaySoundSourcePosition(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"SoundPos"}
	_, conn := joinServer(t, cfg, "SoundPos")
	sendCommandLine(t, conn, "/playsound minecraft:block.note_block.bell weather @a 1 64 2 0.8 1.2 0.1")
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	offset := 0
	if _, n, err := protocol.DecodeVarInt(payload); err != nil {
		t.Fatal(err)
	} else {
		offset += n
	}
	if _, n, err := protocol.DecodeVarInt(payload[offset:]); err != nil {
		t.Fatalf("sound holder: %v", err)
	} else {
		offset += n
	}
	category, n, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil || category != protocol.SoundCategoryWeather {
		t.Fatalf("category = %d, err=%v, want weather", category, err)
	}
	offset += n
	for i, want := range []int32{8, 512, 16} {
		got, next, err := protocol.DecodeInt32(payload, offset)
		if err != nil || got != want {
			t.Fatalf("coord[%d] = %d, err=%v, want %d", i, got, err, want)
		}
		offset = next
	}
	volume, next, err := protocol.DecodeFloat32(payload, offset)
	if err != nil || volume != 0.8 {
		t.Fatalf("volume = %v, err=%v", volume, err)
	}
	offset = next
	pitch, _, err := protocol.DecodeFloat32(payload, offset)
	if err != nil || pitch != 1.2 {
		t.Fatalf("pitch = %v, err=%v", pitch, err)
	}
}
