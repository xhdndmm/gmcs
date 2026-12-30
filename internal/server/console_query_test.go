//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strconv"
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestQueryConfigValidation(t *testing.T) {
	cfg := config.Default()
	cfg.QueryEnabled = true
	cfg.QueryAddress = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when query_enabled=true without query_address")
	}
	cfg.QueryAddress = ":25565"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestGameSpy4QueryHandshakeBasicAndFullStat(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ListenAddress = "127.0.0.1:25566"
	cfg.MOTD = "Query Test Server"
	cfg.VersionName = "gmcs-1.21.11"
	cfg.MaxPlayers = 42
	cfg.SpawnMonsters = false
	cfg.QueryEnabled = true

	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()

	// 放入两名在线玩家以验证 numplayers 与 Full Stat 玩家列表。
	var p1ID, p2ID [16]byte
	p1ID[15] = 1
	p2ID[15] = 2
	instance.mu.Lock()
	instance.players[p1ID] = &session{server: instance, name: "Bob"}
	instance.players[p2ID] = &session{server: instance, name: "Alice"}
	instance.mu.Unlock()

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- instance.ServeQuery(ctx, pc)
	}()
	defer func() {
		cancel()
		_ = pc.Close()
		<-done
	}()

	client, err := net.DialTimeout("udp", pc.LocalAddr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	sessionID := []byte{0x01, 0x02, 0x03, 0x04}

	// 1. Handshake 请求
	handshakeReq := append([]byte{queryMagic0, queryMagic1, queryTypeHandshake}, sessionID...)
	if _, err := client.Write(handshakeReq); err != nil {
		t.Fatal(err)
	}
	resp := make([]byte, 2048)
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := client.Read(resp)
	if err != nil {
		t.Fatal(err)
	}
	if n < 7 || resp[0] != queryTypeHandshake || !bytes.Equal(resp[1:5], sessionID) || resp[n-1] != 0 {
		t.Fatalf("unexpected handshake response: %x", resp[:n])
	}
	token, err := strconv.ParseInt(string(resp[5:n-1]), 10, 32)
	if err != nil {
		t.Fatalf("invalid challenge token %q: %v", string(resp[5:n-1]), err)
	}

	// 2. 无效 token 的 Stat 请求应被静默忽略。
	badReq := append([]byte{queryMagic0, queryMagic1, queryTypeStat}, sessionID...)
	badReq = binary.BigEndian.AppendUint32(badReq, uint32(token+1))
	if _, err := client.Write(badReq); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if n, err := client.Read(resp); err == nil {
		t.Fatalf("expected no reply for invalid token, got %d bytes", n)
	}

	// 3. Basic Stat 请求
	basicReq := append([]byte{queryMagic0, queryMagic1, queryTypeStat}, sessionID...)
	basicReq = binary.BigEndian.AppendUint32(basicReq, uint32(token))
	if _, err := client.Write(basicReq); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err = client.Read(resp)
	if err != nil {
		t.Fatal(err)
	}
	if resp[0] != queryTypeStat || !bytes.Equal(resp[1:5], sessionID) {
		t.Fatalf("unexpected basic stat header: %x", resp[:5])
	}
	cursor := resp[5:n]
	readCStr := func() string {
		idx := bytes.IndexByte(cursor, 0)
		if idx < 0 {
			t.Fatalf("missing null terminator in %x", cursor)
		}
		val := string(cursor[:idx])
		cursor = cursor[idx+1:]
		return val
	}
	if got := readCStr(); got != "Query Test Server" {
		t.Fatalf("basic motd = %q", got)
	}
	if got := readCStr(); got != "SMP" {
		t.Fatalf("basic gametype = %q", got)
	}
	_ = readCStr() // map name
	if got := readCStr(); got != "2" {
		t.Fatalf("basic numplayers = %q, want 2", got)
	}
	if got := readCStr(); got != "42" {
		t.Fatalf("basic maxplayers = %q, want 42", got)
	}
	if len(cursor) < 3 {
		t.Fatalf("truncated basic stat tail: %x", cursor)
	}
	hostPort := binary.LittleEndian.Uint16(cursor[:2])
	cursor = cursor[2:]
	if hostPort != 25566 {
		t.Fatalf("basic hostport = %d, want 25566", hostPort)
	}
	if got := readCStr(); got != "127.0.0.1" {
		t.Fatalf("basic hostip = %q, want 127.0.0.1", got)
	}

	// 4. Full Stat 请求（追加 4 字节 padding）
	fullReq := append(append([]byte(nil), basicReq...), 0, 0, 0, 0)
	if _, err := client.Write(fullReq); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err = client.Read(resp)
	if err != nil {
		t.Fatal(err)
	}
	if resp[0] != queryTypeStat || !bytes.Equal(resp[1:5], sessionID) {
		t.Fatalf("unexpected full stat header: %x", resp[:5])
	}
	splitHeader := []byte{'s', 'p', 'l', 'i', 't', 'n', 'u', 'm', 0x00, 0x80, 0x00}
	if !bytes.HasPrefix(resp[5:n], splitHeader) {
		t.Fatalf("missing splitnum header: %x", resp[5:min(n, 20)])
	}
	cursor = resp[5+len(splitHeader) : n]
	kv := make(map[string]string)
	for len(cursor) > 0 && cursor[0] != 0 {
		k := readCStr()
		v := readCStr()
		kv[k] = v
	}
	if len(cursor) == 0 || cursor[0] != 0 {
		t.Fatal("missing KV section terminator")
	}
	cursor = cursor[1:]
	if kv["hostname"] != "Query Test Server" || kv["gametype"] != "SMP" || kv["game_id"] != "MINECRAFT" ||
		kv["version"] != "gmcs-1.21.11" || kv["numplayers"] != "2" || kv["maxplayers"] != "42" ||
		kv["hostport"] != "25566" || kv["hostip"] != "127.0.0.1" {
		t.Fatalf("unexpected full stat kv: %+v", kv)
	}
	playerHeader := []byte{0x01, 'p', 'l', 'a', 'y', 'e', 'r', '_', 0x00, 0x00}
	if !bytes.HasPrefix(cursor, playerHeader) {
		t.Fatalf("missing player header: %x", cursor)
	}
	cursor = cursor[len(playerHeader):]
	var players []string
	for len(cursor) > 0 && cursor[0] != 0 {
		players = append(players, readCStr())
	}
	if len(players) != 2 || players[0] != "Alice" || players[1] != "Bob" {
		t.Fatalf("full stat players = %v, want [Alice Bob]", players)
	}
}
