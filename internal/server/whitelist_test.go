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

// TestWhitelistLoginRejected 验证开启白名单后，未列入玩家在登录阶段收到
// Login Disconnect（0x00），而不是进入 Configuration/Play。
func TestWhitelistLoginRejected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	instance.whitelistMu.Lock()
	instance.whitelistEnabled = true
	instance.whitelistPlayers = map[string]struct{}{"allowed": {}}
	instance.whitelistMu.Unlock()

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
	login = appendTestString(login, "Rejected")
	uuid := protocol.OfflineUUID("Rejected")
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
	if !bytes.Contains(packet[offset:], []byte("white-listed")) {
		t.Fatalf("disconnect reason = %x", packet[offset:])
	}
}
