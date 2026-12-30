//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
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

// TestWhitelistUUIDPersistenceAndRenameMatch 验证 whitelist.json 持久化 UUID，
// 重启后可按 UUID 放行改名玩家，并兼容读取旧版 players 数组与原版顶层数组格式。
func TestWhitelistUUIDPersistenceAndRenameMatch(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	onlineUUID := [16]byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x47, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x01}
	instance.mu.Lock()
	if instance.players == nil {
		instance.players = make(map[[16]byte]*session)
	}
	instance.players[onlineUUID] = &session{uuid: onlineUUID, name: "OriginalName"}
	instance.mu.Unlock()

	instance.handleCommand(player, "/whitelist add OriginalName")
	instance.handleCommand(player, "/whitelist on")

	raw, err := os.ReadFile(filepath.Join(instance.config.WorldDir, whitelistFileName))
	if err != nil {
		t.Fatalf("读取 whitelist.json: %v", err)
	}
	var disk diskWhitelist
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatalf("解析 whitelist.json: %v", err)
	}
	if !disk.Enabled || len(disk.Entries) != 1 {
		t.Fatalf("diskWhitelist = %+v", disk)
	}
	wantUUID := vanillaPlayerDatUUIDString(onlineUUID)
	if disk.Entries[0].UUID != wantUUID || disk.Entries[0].Name != "OriginalName" {
		t.Fatalf("entry = %+v, want uuid=%s name=OriginalName", disk.Entries[0], wantUUID)
	}

	// 重启后，玩家即使改名，只要 UUID 匹配仍应通过白名单校验。
	second, err := newServer(instance.config, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	if !second.isWhitelistedPlayer(onlineUUID, "RenamedPlayer") {
		t.Fatal("按 UUID 校验改名玩家未通过白名单")
	}
	if second.isWhitelistedPlayer(protocol.OfflineUUID("Stranger"), "Stranger") {
		t.Fatal("未列入白名单的陌生玩家被错误放行")
	}

	// 兼容旧版 gmcs 纯名称格式。
	legacy := []byte(`{"enabled":true,"players":["LegacyUser"]}`)
	if err := os.WriteFile(second.whitelistPath(), legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := second.loadWhitelist(); err != nil {
		t.Fatalf("loadWhitelist(legacy): %v", err)
	}
	if !second.isWhitelisted("legacyuser") || second.isWhitelisted("Other") {
		t.Fatal("旧版 players 数组兼容加载失败")
	}

	// 兼容原版顶层数组格式。
	vanillaUUID := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0x11, 0x22, 0x43, 0x44, 0x85, 0x66, 0x77, 0x88, 0x99, 0x00, 0x11, 0x22}
	vanillaRaw := []byte(`[{"uuid":"` + vanillaPlayerDatUUIDString(vanillaUUID) + `","name":"VanillaPlayer"}]`)
	if err := os.WriteFile(second.whitelistPath(), vanillaRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := second.loadWhitelist(); err != nil {
		t.Fatalf("loadWhitelist(vanilla array): %v", err)
	}
	if !second.isWhitelistedPlayer(vanillaUUID, "AnythingElse") {
		t.Fatal("原版顶层数组格式按 UUID 匹配失败")
	}
}
