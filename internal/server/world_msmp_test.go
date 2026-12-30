//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
)

func writeMaskedClientWSFrame(w io.Writer, opcode byte, payload []byte) error {
	var hdr [10]byte
	hdr[0] = 0x80 | (opcode & 0x0F)
	n := len(payload)
	var hdrLen int
	switch {
	case n < 126:
		hdr[1] = 0x80 | byte(n)
		hdrLen = 2
	case n <= 0xFFFF:
		hdr[1] = 0x80 | 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		hdrLen = 4
	default:
		hdr[1] = 0x80 | 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		hdrLen = 10
	}
	if _, err := w.Write(hdr[:hdrLen]); err != nil {
		return err
	}
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	if _, err := w.Write(mask[:]); err != nil {
		return err
	}
	masked := make([]byte, len(payload))
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	_, err := w.Write(masked)
	return err
}

func TestMSMPAuthHTTPAndWebSocketLifecycle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ManagementServerEnabled = true
	cfg.ManagementServerAddress = "127.0.0.1:0"
	cfg.ManagementServerSecret = "super-secret-token-42"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("cfg.Validate: %v", err)
	}

	// 缺少密钥时配置校验应拒绝。
	badCfg := cfg
	badCfg.ManagementServerSecret = ""
	if err := badCfg.Validate(); err == nil {
		t.Fatalf("expected validation error when management_server_secret is empty")
	}

	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.serveMSMPListener(ctx, ln)
	addr := ln.Addr().String()
	endpoint := "http://" + addr + "/"

	// 1. 无效 Bearer Token 返回 401
	reqUnauth, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"minecraft:server/status"}`))
	reqUnauth.Header.Set("Authorization", "Bearer wrong-token")
	respUnauth, err := http.DefaultClient.Do(reqUnauth)
	if err != nil {
		t.Fatalf("unauth request failed: %v", err)
	}
	_ = respUnauth.Body.Close()
	if respUnauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", respUnauth.StatusCode)
	}

	// 2. 建立 RFC 6455 WebSocket 连接，订阅通知并调用 rpc.discover + ping/pong
	wsConn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer wsConn.Close()
	wsKey := "dGhlIHNhbXBsZSBub25jZQ=="
	upgradeReq := "GET / HTTP/1.1\r\n" +
		"Host: " + addr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + wsKey + "\r\n" +
		"Authorization: Bearer " + cfg.ManagementServerSecret + "\r\n\r\n"
	if _, err := wsConn.Write([]byte(upgradeReq)); err != nil {
		t.Fatalf("ws upgrade write: %v", err)
	}
	br := bufio.NewReader(wsConn)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		t.Fatalf("ws handshake status = %q, err=%v", statusLine, err)
	}
	var gotAccept string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("ws header read: %v", err)
		}
		if line == "\r\n" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "sec-websocket-accept:") {
			gotAccept = strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
		}
	}
	// RFC 6455 §1.3 标准校验向量
	if gotAccept != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("Sec-WebSocket-Accept = %q, want RFC 6455 test vector", gotAccept)
	}

	// Ping -> Pong
	if err := writeMaskedClientWSFrame(wsConn, 0x9, []byte("hi")); err != nil {
		t.Fatalf("ws ping write: %v", err)
	}
	op, pongPayload, err := readWSFrame(br)
	if err != nil || op != 0xA || string(pongPayload) != "hi" {
		t.Fatalf("ws pong = (op=%d, payload=%q, err=%v)", op, string(pongPayload), err)
	}

	// WebSocket rpc.discover
	discoverReq := `{"jsonrpc":"2.0","id":10,"method":"rpc.discover"}`
	if err := writeMaskedClientWSFrame(wsConn, 0x1, []byte(discoverReq)); err != nil {
		t.Fatalf("ws discover write: %v", err)
	}
	op, discoverRespRaw, err := readWSFrame(br)
	if err != nil || op != 0x1 {
		t.Fatalf("ws discover read = (op=%d, err=%v)", op, err)
	}
	var discoverResp struct {
		Result struct {
			OpenRPC string `json:"openrpc"`
			Methods []any  `json:"methods"`
		} `json:"result"`
	}
	if err := json.Unmarshal(discoverRespRaw, &discoverResp); err != nil {
		t.Fatalf("unmarshal discover: %v", err)
	}
	if discoverResp.Result.OpenRPC != msmpOpenRPCVersion || len(discoverResp.Result.Methods) < 20 {
		t.Fatalf("discover = %+v", discoverResp.Result)
	}

	// 3. 通过 HTTP POST 调用 allowlist / bans / ip_bans / operators / gamerules / serversettings
	callHTTP := func(body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+cfg.ManagementServerSecret)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("HTTP POST %s: %v", body, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("HTTP status = %d for %s", resp.StatusCode, body)
		}
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if out["error"] != nil {
			t.Fatalf("unexpected RPC error: %v", out["error"])
		}
		return out
	}

	// Allowlist add -> 同时应在 WebSocket 客户端收到 minecraft:notification/allowlist/added
	callHTTP(`{"jsonrpc":"2.0","id":1,"method":"minecraft:allowlist/add","params":{"add":[{"name":"Alice"}]}}`)
	if !srv.isWhitelisted("Alice") {
		t.Fatalf("expected Alice to be whitelisted")
	}
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	op, noteRaw, err := readWSFrame(br)
	if err != nil || op != 0x1 || !strings.Contains(string(noteRaw), "minecraft:notification/allowlist/added") {
		t.Fatalf("expected allowlist notification on WS, got op=%d raw=%q err=%v", op, string(noteRaw), err)
	}

	// Bans / IP bans / Operators
	callHTTP(`{"jsonrpc":"2.0","id":2,"method":"minecraft:bans/add","params":{"add":[{"player":{"name":"Griefer"},"reason":"tnt"}]}}`)
	if !srv.isBanned("Griefer") {
		t.Fatalf("expected Griefer to be banned")
	}
	// 消费 bans/added 通知
	_, _, _ = readWSFrame(br)

	callHTTP(`{"jsonrpc":"2.0","id":3,"method":"minecraft:ip_bans/add","params":{"add":[{"ip":"10.0.0.9","reason":"spam"}]}}`)
	if !srv.isIPBanned("10.0.0.9") {
		t.Fatalf("expected 10.0.0.9 to be IP banned")
	}
	_, _, _ = readWSFrame(br)

	callHTTP(`{"jsonrpc":"2.0","id":4,"method":"minecraft:operators/add","params":{"add":[{"player":{"name":"Admin"},"permissionLevel":4}]}}`)
	opsResp := callHTTP(`{"jsonrpc":"2.0","id":5,"method":"minecraft:operators"}`)
	if len(opsResp["result"].([]any)) != 1 {
		t.Fatalf("operators result = %v", opsResp["result"])
	}
	_, _, _ = readWSFrame(br)

	// Gamerules update + notification
	grResp := callHTTP(`{"jsonrpc":"2.0","id":6,"method":"minecraft:gamerules/update","params":{"key":"minecraft:keep_inventory","value":true}}`)
	grResult := grResp["result"].(map[string]any)
	if grResult["value"] != true {
		t.Fatalf("gamerule update result = %v", grResult)
	}
	op, grNote, err := readWSFrame(br)
	if err != nil || op != 0x1 || !strings.Contains(string(grNote), "minecraft:notification/gamerules/updated") {
		t.Fatalf("expected gamerule notification, got op=%d raw=%q err=%v", op, string(grNote), err)
	}

	// Server settings
	callHTTP(`{"jsonrpc":"2.0","id":7,"method":"minecraft:serversettings/use_allowlist/set","params":{"use":true}}`)
	callHTTP(`{"jsonrpc":"2.0","id":8,"method":"minecraft:serversettings/motd/set","params":{"message":"Managed MOTD"}}`)
	callHTTP(`{"jsonrpc":"2.0","id":9,"method":"minecraft:serversettings/difficulty/set","params":{"difficulty":"hard"}}`)
	motdResp := callHTTP(`{"jsonrpc":"2.0","id":10,"method":"minecraft:serversettings/motd"}`)
	if motdResp["result"] != "Managed MOTD" {
		t.Fatalf("motd = %v, want Managed MOTD", motdResp["result"])
	}
	diffResp := callHTTP(`{"jsonrpc":"2.0","id":11,"method":"minecraft:serversettings/difficulty"}`)
	if diffResp["result"] != "hard" {
		t.Fatalf("difficulty = %v, want hard", diffResp["result"])
	}
}
