//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestBanIPCommandAndPersistence(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/ban-ip 192.0.2.10 spam")
	if !instance.isIPBanned("192.0.2.10") || instance.ipBanReason("192.0.2.10") != "spam" {
		t.Fatal("ban-ip 未写入")
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if !second.isIPBanned("192.0.2.10") {
		second.closeWorlds()
		t.Fatal("IP 封禁未持久化")
	}
	second.closeWorlds()
	instance.handleCommand(player, "/pardon-ip 192.0.2.10")
	if instance.isIPBanned("192.0.2.10") {
		t.Fatal("pardon-ip 未移除")
	}
	third, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer third.closeWorlds()
	if third.isIPBanned("192.0.2.10") {
		t.Fatal("IP 解封未持久化")
	}
}

// TestBanIPLoginRejected 验证 IP 封禁在登录阶段发送 Login Disconnect。
func TestBanIPLoginRejected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	instance.banIPMu.Lock()
	instance.bannedIPs = map[string]string{"127.0.0.1": "test"}
	instance.banIPMu.Unlock()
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
	login = appendTestString(login, "IPBanned")
	uuid := protocol.OfflineUUID("IPBanned")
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
	if !bytes.Contains(packet[offset:], []byte("IP is banned")) {
		t.Fatalf("disconnect reason = %x", packet[offset:])
	}
}
