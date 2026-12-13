//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestChangeGameModePacketNetwork 验证 F3+F4 的 Change Game Mode 包（0x04）
// 经网络进入服务端后切换游戏模式并发送 Game Event。
func TestChangeGameModePacketNetwork(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, conn := joinServer(t, cfg, "Admin")
	player := findSession(t, instance, "Admin")

	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChangeGameMode)
	packet = protocol.AppendVarInt(packet, int32(config.GameModeCreative))
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent)
	abilities := expectPlayPacket(t, conn, protocol.PlayPacketIDPlayerAbilities)
	abilityID, abilityOffset, err := protocol.DecodeVarInt(abilities)
	if err != nil || abilityID != protocol.PlayPacketIDPlayerAbilities ||
		abilityOffset >= len(abilities) || abilities[abilityOffset] != 0x0F ||
		len(abilities)-abilityOffset != 9 {
		t.Fatalf("creative abilities packet = % x (id=%#x err=%v), want flags 0x0F + 2 floats", abilities, abilityID, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for player.gameModeID() != uint8(config.GameModeCreative) {
		if time.Now().After(deadline) {
			t.Fatalf("游戏模式 = %d, want creative", player.gameModeID())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestChangeGameModePacketPermission 验证无 /gamemode 权限的玩家不能通过
// F3+F4 包切换模式。
func TestChangeGameModePacketPermission(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Guest")
	player := findSession(t, instance, "Guest")

	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChangeGameMode)
	packet = protocol.AppendVarInt(packet, int32(config.GameModeCreative))
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectSystemChat(t, conn, "需要权限等级 2")
	if player.gameModeID() != uint8(config.GameModeSurvival) {
		t.Fatalf("无权限玩家模式 = %d, want survival", player.gameModeID())
	}
}
