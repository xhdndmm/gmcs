//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// writeCookieResponseForTest 发送 Cookie Response（配置/Play 阶段共用布局）。
func writeCookieResponseForTest(t *testing.T, conn net.Conn, packetID int32, key string, present bool, payload []byte) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, packetID)
	packet = protocol.AppendString(packet, key)
	packet = protocol.AppendBool(packet, present)
	if present {
		packet = protocol.AppendVarInt(packet, int32(len(payload)))
		packet = append(packet, payload...)
	}
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// readCookieRequestKey 读取服务端的 Cookie Request 并返回 key。
func readCookieRequestKey(t *testing.T, conn net.Conn) string {
	t.Helper()
	var payload []byte
	for {
		id, candidate := readCompressedPacket(t, conn)
		if id == protocol.PlayPacketIDCookieRequest {
			payload = candidate
			break
		}
	}
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	start := offset
	length, offset, err := protocol.DecodeVarInt(payload[start:])
	if err != nil || length < 0 || len(payload)-start-offset < int(length) {
		t.Fatalf("Cookie Request key 长度 = %d (err=%v)", length, err)
	}
	return string(payload[start+offset : start+offset+int(length)])
}

// requestCookieForTest 通过服务器 API 发送 Cookie Request 并返回客户端看到的 key。
func requestCookieForTest(t *testing.T, instance *Server, conn net.Conn, name, key string) string {
	t.Helper()
	if err := instance.RequestCookie(name, key); err != nil {
		t.Fatalf("RequestCookie(%q): %v", key, err)
	}
	if got := readCookieRequestKey(t, conn); got != key {
		t.Fatalf("Cookie Request key = %q, want %q", got, key)
	}
	return key
}

// TestCookieResponseStoresPayload 验证 Cookie Response 的合法负载、空负载与
// 缺失负载（清除）都会保存到会话状态。
func TestCookieResponseStoresPayload(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "CookieUser")
	_ = findSession(t, instance, "CookieUser")

	// 合法非空 payload。
	key := requestCookieForTest(t, instance, conn, "CookieUser", "gmcs:token")
	payload := []byte{0x01, 0x02, 0x03}
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, key, true, payload)
	waitFor(t, func() bool {
		got, ok := instance.Cookie("CookieUser", key)
		return ok && bytes.Equal(got, payload)
	}, "cookie payload 未保存")

	// 存在但为空的字节数组：ok=true 且长度为 0。
	emptyKey := requestCookieForTest(t, instance, conn, "CookieUser", "gmcs:empty")
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, emptyKey, true, nil)
	waitFor(t, func() bool {
		got, ok := instance.Cookie("CookieUser", emptyKey)
		return ok && len(got) == 0
	}, "空 cookie 未保存")

	// 缺失负载：清除已有 cookie，并保持“不存在”。
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, key, false, nil)
	waitFor(t, func() bool {
		_, ok := instance.Cookie("CookieUser", key)
		return !ok
	}, "缺失负载未清除 cookie")
	if err := instance.RequestCookie("CookieUser", key); err != nil {
		t.Fatal(err)
	}
	readCookieRequestKey(t, conn)
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, key, false, nil)
	time.Sleep(50 * time.Millisecond)
	if _, ok := instance.Cookie("CookieUser", key); ok {
		t.Fatal("缺失负载不应创建空 cookie")
	}
}

// TestCookieResponseIgnoresUnknownAndOversized 验证未请求 key 与超长 payload
// 被丢弃，且会话仍能处理后续 Cookie Response。
func TestCookieResponseIgnoresUnknownAndOversized(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "CookieGuard")
	_ = findSession(t, instance, "CookieGuard")

	// 未请求的 key：丢弃，不写入会话。
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, "gmcs:unknown", true, []byte{1})
	time.Sleep(50 * time.Millisecond)
	if _, ok := instance.Cookie("CookieGuard", "gmcs:unknown"); ok {
		t.Fatal("未知 key 不应保存")
	}

	// 超长 payload：解析失败；同一 key 的后续合法响应仍能保存。
	key := requestCookieForTest(t, instance, conn, "CookieGuard", "gmcs:big")
	oversized := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDCookieResponse)
	oversized = protocol.AppendString(oversized, key)
	oversized = protocol.AppendBool(oversized, true)
	oversized = protocol.AppendVarInt(oversized, protocol.MaxCookiePayloadSize+1)
	oversized = append(oversized, make([]byte, protocol.MaxCookiePayloadSize+1)...)
	if err := protocol.WritePacketWithCompression(conn, oversized, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, key, true, []byte{7})
	waitFor(t, func() bool {
		got, ok := instance.Cookie("CookieGuard", key)
		return ok && len(got) == 1 && got[0] == 7
	}, "超长包丢弃后合法响应未被保存")

	// 非法 key 同样不会入库。
	writeCookieResponseForTest(t, conn, protocol.PlayServerboundPacketIDCookieResponse, "Bad Key!", true, []byte{9})
	time.Sleep(50 * time.Millisecond)
	if _, ok := instance.Cookie("CookieGuard", "Bad Key!"); ok {
		t.Fatal("非法 key 不应保存")
	}
}
