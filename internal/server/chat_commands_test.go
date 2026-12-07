//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func sendCommandLine(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	command := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommand)
	command = appendTestString(command, line)
	if err := protocol.WritePacketWithCompression(conn, command, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

func expectPlayerChat(t *testing.T, conn net.Conn, content string) playerChatPacket {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("未收到内容 %q 的 Player Chat", content)
		}
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B {
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id != protocol.PlayPacketIDPlayerChat {
			continue
		}
		chat := parsePlayerChatPacket(t, payload)
		if chat.content == content {
			return chat
		}
	}
}

// TestMeAndMsgCommands 验证 /me 的 emote 广播与 /msg 的收发双向 Player Chat。
func TestMeAndMsgCommands(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部一致，供 joinAt 计算区块数
	instance, connA := joinServer(t, cfg, "Sender")
	sender := findSession(t, instance, "Sender")
	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "Target")
	defer connB.Close()

	sendCommandLine(t, connA, "/me waves")
	meA := expectPlayerChat(t, connA, "waves")
	meB := expectPlayerChat(t, connB, "waves")
	if meA.sender != sender.uuid || meB.sender != sender.uuid {
		t.Fatalf("/me sender UUID 不匹配: A=%x B=%x want=%x", meA.sender, meB.sender, sender.uuid)
	}

	sendCommandLine(t, connA, "/msg Target hello there")
	incoming := expectPlayerChat(t, connB, "hello there")
	outgoing := expectPlayerChat(t, connA, "hello there")
	if incoming.sender != sender.uuid || outgoing.sender != sender.uuid {
		t.Fatalf("/msg sender UUID 不匹配")
	}

	// /tell 与 /w 是别名。
	sendCommandLine(t, connA, "/tell Target via tell")
	_ = expectPlayerChat(t, connB, "via tell")
	_ = expectPlayerChat(t, connA, "via tell")
	sendCommandLine(t, connA, "/w Target via w")
	_ = expectPlayerChat(t, connB, "via w")
	_ = expectPlayerChat(t, connA, "via w")

	// 未知目标返回系统聊天错误，不产生 Player Chat。
	sendCommandLine(t, connA, "/msg Missing nobody")
	expectSystemChat(t, connA, "找不到玩家")
}
