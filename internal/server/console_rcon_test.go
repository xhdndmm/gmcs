//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestRCONConfigValidation(t *testing.T) {
	cfg := config.Default()
	cfg.RCONEnabled = true
	cfg.RCONPassword = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when rcon_enabled=true without rcon_password")
	}
	cfg.RCONPassword = "secret"
	cfg.RCONAddress = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error when rcon_enabled=true without rcon_address")
	}
	cfg.RCONAddress = "127.0.0.1:25575"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestRCONAuthCommandFragmentationAndStop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WorldSeed = 987654321
	cfg.MaxPlayers = 12
	cfg.SpawnMonsters = false
	cfg.RCONEnabled = true
	cfg.RCONPassword = "test-rcon-password"

	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- instance.ServeRCON(ctx, ln)
	}()
	defer func() {
		cancel()
		_ = ln.Close()
		<-done
	}()

	// 1. 错误密码应返回 ID=-1 并断开连接。
	badConn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer badConn.Close()
	if err := writeRCONPacket(badConn, rconPacket{ID: 1, Type: rconTypeAuth, Payload: "wrong"}); err != nil {
		t.Fatal(err)
	}
	resp, err := readRCONPacket(badConn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != -1 || resp.Type != rconTypeAuthResponse {
		t.Fatalf("bad auth response = %+v, want ID=-1 Type=%d", resp, rconTypeAuthResponse)
	}

	// 2. 未认证直接执行命令应返回 ID=-1。
	unauthConn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer unauthConn.Close()
	if err := writeRCONPacket(unauthConn, rconPacket{ID: 2, Type: rconTypeExecCommand, Payload: "seed"}); err != nil {
		t.Fatal(err)
	}
	resp, err = readRCONPacket(unauthConn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != -1 {
		t.Fatalf("unauthenticated exec response = %+v, want ID=-1", resp)
	}

	// 3. 正确认证后可执行命令并返回控制台输出。
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := writeRCONPacket(conn, rconPacket{ID: 10, Type: rconTypeAuth, Payload: cfg.RCONPassword}); err != nil {
		t.Fatal(err)
	}
	resp, err = readRCONPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != 10 || resp.Type != rconTypeAuthResponse {
		t.Fatalf("auth response = %+v, want ID=10 Type=%d", resp, rconTypeAuthResponse)
	}

	if err := writeRCONPacket(conn, rconPacket{ID: 11, Type: rconTypeExecCommand, Payload: "seed"}); err != nil {
		t.Fatal(err)
	}
	resp, err = readRCONPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != 11 || resp.Type != rconTypeResponse || !strings.Contains(resp.Payload, "987654321") {
		t.Fatalf("seed response = %+v", resp)
	}

	if err := writeRCONPacket(conn, rconPacket{ID: 12, Type: rconTypeExecCommand, Payload: "list"}); err != nil {
		t.Fatal(err)
	}
	resp, err = readRCONPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != 12 || !strings.Contains(resp.Payload, "0/12") {
		t.Fatalf("list response = %+v", resp)
	}

	// 4. 长输出分片 helper 不截断 UTF-8 字符。
	longText := strings.Repeat("测", 2000) // 6000 bytes > 4096
	chunks := splitRCONPayload(longText, rconMaxResponsePayload)
	if len(chunks) != 2 {
		t.Fatalf("splitRCONPayload len = %d, want 2", len(chunks))
	}
	if strings.Join(chunks, "") != longText {
		t.Fatal("splitRCONPayload corrupted UTF-8 payload")
	}

	// 5. RCON 执行 stop 应触发 requestStop 关闭 stopCh。
	if err := writeRCONPacket(conn, rconPacket{ID: 13, Type: rconTypeExecCommand, Payload: "stop"}); err != nil {
		t.Fatal(err)
	}
	resp, err = readRCONPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != 13 || !strings.Contains(resp.Payload, "停止") {
		t.Fatalf("stop response = %+v", resp)
	}
	select {
	case <-instance.stopCh:
	case <-time.After(2 * time.Second):
		t.Fatal("RCON stop did not close stopCh")
	}
}
