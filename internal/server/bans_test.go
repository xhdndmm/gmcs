//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestBanCommandAndPersistence(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/ban Alice cheating")
	if !instance.isBanned("alice") {
		t.Fatal("ban 未写入名单")
	}
	buf.Reset()
	instance.handleCommand(player, "/banlist")
	if text := sessionOutputText(t, buf.Bytes()); !strings.Contains(text, "alice") || !strings.Contains(text, "cheating") {
		t.Fatalf("banlist 输出 = %q", text)
	}
	if reason := instance.banReason("ALICE"); reason != "cheating" {
		t.Fatalf("ban reason = %q, want cheating", reason)
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	if !second.isBanned("ALICE") || second.banReason("ALICE") != "cheating" {
		t.Fatal("封禁名单/原因未持久化")
	}
	instance.handleCommand(player, "/pardon Alice")
	if instance.isBanned("alice") {
		t.Fatal("pardon 未移除名单")
	}
}

// TestBanLoginRejected 验证封禁玩家在登录阶段收到 Login Disconnect。
func TestBanLoginRejected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	instance.banMu.Lock()
	instance.bannedPlayers = map[string]string{"banned": "test reason"}
	instance.banMu.Unlock()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	defer func() {
		cancel()
		select {
		case err := <-serveResult:
			if err != nil {
				t.Errorf("Serve() after cancellation: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("Serve() did not stop")
		}
	}()
	conn, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, cfg.ProtocolVersion)
	handshake = appendTestString(handshake, "localhost")
	handshake = append(handshake, 0x63, 0xDD)
	handshake = protocol.AppendVarInt(handshake, 2)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}
	login := protocol.AppendVarInt(nil, 0)
	login = appendTestString(login, "Banned")
	uuid := protocol.OfflineUUID("Banned")
	login = append(login, uuid[:]...)
	if err := protocol.WritePacket(conn, login); err != nil {
		t.Fatal(err)
	}
	packet, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.LoginPacketIDDisconnect {
		t.Fatalf("login response = %#x, err=%v, want disconnect", id, err)
	}
	if _, err := protocol.SkipNBT(packet, offset); err != nil {
		t.Fatalf("disconnect reason NBT: %v", err)
	}
	if !bytes.Contains(packet[offset:], []byte("banned")) || !bytes.Contains(packet[offset:], []byte("test reason")) {
		t.Fatalf("disconnect reason = %x", packet[offset:])
	}
}

// TestKickReason 验证 /kick 的可选原因进入断开包与广播。
func TestKickReason(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Admin"}
	_, adminConn := joinServer(t, cfg, "Admin")
	addr := adminConn.RemoteAddr().String()
	guestConn := joinAt(t, cfg, addr, "Guest")
	sendChatCommand(t, adminConn, "/kick Guest Spam")
	disconnect := expectPlayPacket(t, guestConn, protocol.PlayPacketIDDisconnect)
	if !bytes.Contains(disconnect, []byte("Spam")) {
		t.Fatalf("kick reason missing from disconnect: %x", disconnect)
	}
}
