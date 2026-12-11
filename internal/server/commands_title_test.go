//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestTitleCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Teller"}
	_, conn := joinServer(t, cfg, "Teller")

	cases := []struct {
		name string
		cmd  string
		id   int32
	}{
		{"title", `/title @s title {"text":"Hello"}`, protocol.PlayPacketIDSetTitleText},
		{"subtitle", `/title @s subtitle {"text":"Sub"}`, protocol.PlayPacketIDSetSubtitleText},
		{"actionbar", `/title @s actionbar {"text":"Bar"}`, protocol.PlayPacketIDSetActionBarText},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sendCommandLine(t, conn, c.cmd)
			payload := expectPlayPacket(t, conn, c.id)
			_, offset, err := protocol.DecodeVarInt(payload)
			if err != nil {
				t.Fatal(err)
			}
			if offset >= len(payload) {
				t.Fatalf("%s 缺少组件", c.name)
			}
			if _, err := protocol.SkipNBT(payload, offset); err != nil {
				t.Fatalf("%s 组件 NBT 无效: %v", c.name, err)
			}
		})
	}

	sendCommandLine(t, conn, "/title @s times 10 70 20")
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSetTitlesAnimation)
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []int32{10, 70, 20} {
		if offset+4 > len(payload) {
			t.Fatal("times 负载不足")
		}
		if got := int32(binary.BigEndian.Uint32(payload[offset : offset+4])); got != want {
			t.Fatalf("times = %d, want %d", got, want)
		}
		offset += 4
	}

	// 超出 int32 的 tick 必须被拒绝，不能发生截断后发送动画包。
	sendCommandLine(t, conn, "/title @s times 2147483648 0 0")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)

	sendCommandLine(t, conn, "/title @s clear")
	expectPlayPacket(t, conn, protocol.PlayPacketIDClearTitles)
}
