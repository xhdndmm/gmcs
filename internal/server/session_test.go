//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"os"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// appendTestString 手工构造带 VarInt 长度前缀的字符串。
func appendTestString(dst []byte, value string) []byte {
	dst = protocol.AppendVarInt(dst, int32(len(value)))
	return append(dst, value...)
}

// readCompressedPacket 读取一个压缩格式的数据包并返回其包 ID。
func readCompressedPacket(t *testing.T, conn net.Conn) (int32, []byte) {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
	if err != nil {
		t.Fatalf("read packet: %v", err)
	}
	packetID, _, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("decode packet ID: %v", err)
	}
	return packetID, packet
}

// replyKeepAlive 在测试读取循环中回复服务器的 Keep Alive。
func replyKeepAlive(t *testing.T, conn net.Conn, payload []byte) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	reply := protocol.AppendVarInt(nil, 0x1B)
	reply = protocol.AppendInt64(reply, int64(binary.BigEndian.Uint64(payload[offset:])))
	if err := protocol.WritePacketWithCompression(conn, reply, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// playPacketTimeout 是等待 Play 阶段数据包的上限。race 模式会显著放慢
// 真实区块生成（主世界/下界首次生成可达十余秒），5 秒会产生与逻辑无关的
// 超时；CI 全量并行/race 下维度首次生成（含精确结构与地物）实测可超过
// 60 秒，留出 180 秒；正常模式下只有真正缺失的数据包才会等满该上限。
const playPacketTimeout = 180 * time.Second

// expectPlayPacket 读取数据包直到收到指定 ID 的包（期间自动回复 Keep Alive）。
func expectPlayPacket(t *testing.T, conn net.Conn, want int32) []byte {
	t.Helper()
	deadline := time.Now().Add(playPacketTimeout)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("did not receive play packet %#x", want)
		}
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B {
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id == want {
			return payload
		}
	}
}

// expectPlayPacketObserved 与 expectPlayPacket 相同，但把读到的每个包
// （包括被跳过的）交给 observer。用于在加入流程中收集特定数据包。
func expectPlayPacketObserved(t *testing.T, conn net.Conn, want int32, observer func(id int32, payload []byte)) []byte {
	t.Helper()
	deadline := time.Now().Add(playPacketTimeout)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("did not receive play packet %#x", want)
		}
		id, payload := readCompressedPacket(t, conn)
		if observer != nil {
			observer(id, payload)
		}
		if id == 0x2B {
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id == want {
			return payload
		}
	}
}

// expectSystemChat 读取数据包直到收到包含指定文本的 System Chat。
func expectSystemChat(t *testing.T, conn net.Conn, contains string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("did not receive system chat containing %q", contains)
		}
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B {
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id == 0x77 && bytes.Contains(payload, []byte(contains)) {
			return
		}
	}
}

// TestOfflineLoginAndPlayFlow 模拟 1.21.11 客户端完成
// 登录 → 配置 → 进入世界 的完整流程。
func TestOfflineLoginAndPlayFlow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ViewDistance = 2 // 测试用小视距，减少区块生成量
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	// 保留 Keep Alive 路径，但间隔不能过短：完整 -race 测试套件中
	// 客户端可能被调度延迟超过 50ms，导致服务器把正常客户端误判为超时。
	instance.keepAliveInterval = time.Second
	instance.playerAutosaveInterval = time.Hour // 避免周期保存干扰本测试的时序
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()

	conn, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}

	// 握手（next state = 2，登录）
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, cfg.ProtocolVersion)
	handshake = appendTestString(handshake, "localhost")
	handshake = append(handshake, 0x63, 0xdd)
	handshake = protocol.AppendVarInt(handshake, 2)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}

	// Login Start（离线模式客户端仍携带 UUID 字段）
	uuid := protocol.OfflineUUID("TestPlayer")
	loginStart := protocol.AppendVarInt(nil, 0)
	loginStart = appendTestString(loginStart, "TestPlayer")
	loginStart = append(loginStart, uuid[:]...)
	if err := protocol.WritePacket(conn, loginStart); err != nil {
		t.Fatal(err)
	}

	// Set Compression
	setCompression, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	setCompressionID, offset, err := protocol.DecodeVarInt(setCompression)
	if err != nil || setCompressionID != 3 {
		t.Fatalf("expected set compression, got %#x (err=%v)", setCompressionID, err)
	}
	threshold, _, err := protocol.DecodeVarInt(setCompression[offset:])
	if err != nil || threshold != compressionThreshold {
		t.Fatalf("unexpected compression threshold %d (err=%v)", threshold, err)
	}

	// Login Success：应为二进制 UUID + 用户名 + 属性数量。
	loginSuccessID, loginSuccess := readCompressedPacket(t, conn)
	if loginSuccessID != 2 {
		t.Fatalf("expected login success, got %#x", loginSuccessID)
	}
	_, offset, err = protocol.DecodeVarInt(loginSuccess)
	if err != nil || len(loginSuccess)-offset < len(uuid) || string(loginSuccess[offset:offset+len(uuid)]) != string(uuid[:]) {
		t.Fatal("login success UUID mismatch")
	}

	// Login Acknowledged
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 3), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// 配置阶段：Brand → Feature Flags → Known Packs
	for _, want := range []int32{0x01, 0x0C, 0x0E} {
		id, _ := readCompressedPacket(t, conn)
		if id != want {
			t.Fatalf("expected configuration packet %#x, got %#x", want, id)
		}
	}

	// Known Packs 响应
	knownPacks := protocol.AppendVarInt(nil, 0x07)
	knownPacks = protocol.AppendVarInt(knownPacks, 1)
	knownPacks = appendTestString(knownPacks, "minecraft")
	knownPacks = appendTestString(knownPacks, "core")
	knownPacks = appendTestString(knownPacks, "1.21.11")
	if err := protocol.WritePacketWithCompression(conn, knownPacks, compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// Registry Data ×N（全部同步注册表）→ Update Tags → Finish Configuration
	for i := range registry.Synchronized() {
		id, _ := readCompressedPacket(t, conn)
		if id != 0x07 {
			t.Fatalf("expected registry data #%d, got %#x", i, id)
		}
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x0D {
		t.Fatalf("expected update tags, got %#x", id)
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x03 {
		t.Fatalf("expected finish configuration, got %#x", id)
	}

	// Acknowledge Finish Configuration
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 0x03), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// Play 阶段初始包：
	// Login → Entity Event（权限等级）→ Change Difficulty → Set Default Spawn →
	// Game Event → Set Center Chunk →
	// Chunk Batch Start → [视距内区块 ×N] → Chunk Batch Finished →
	// Synchronize Player Position → Player Info → System Chat → Declare Commands →
	// Update Recipes → Recipe Book Add → Recipe Book Settings →
	// Container Set Content（窗口 0 物品栏）→ Set Held Slot → Update Health
	for _, want := range []int32{0x30, protocol.PlayPacketIDEntityEvent, protocol.PlayPacketIDChangeDifficulty, 0x5F, 0x26, 0x5C, 0x0C} {
		id, _ := readCompressedPacket(t, conn)
		if id != want {
			t.Fatalf("expected play packet %#x, got %#x", want, id)
		}
	}
	chunkCount := (2*cfg.ViewDistance + 1) * (2*cfg.ViewDistance + 1)
	for i := 0; i < chunkCount; i++ {
		id, _ := readCompressedPacket(t, conn)
		if id != 0x2C {
			t.Fatalf("expected chunk data #%d, got %#x", i, id)
		}
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x0B {
		t.Fatalf("expected chunk batch finished, got %#x", id)
	}
	for _, want := range []int32{0x46, 0x44, 0x77, 0x10, 0x83, 0x48, 0x4A, 0x12, 0x67, 0x66} {
		id, _ := readCompressedPacket(t, conn)
		if id != want {
			t.Fatalf("expected play packet %#x, got %#x", want, id)
		}
	}

	// Confirm Teleportation 与 Client Information
	confirm := protocol.AppendVarInt(nil, 0x00)
	confirm = protocol.AppendVarInt(confirm, 1)
	if err := protocol.WritePacketWithCompression(conn, confirm, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	clientInfo := protocol.AppendVarInt(nil, 0x0D)
	clientInfo = appendTestString(clientInfo, "en_US")
	clientInfo = append(clientInfo, 10)
	clientInfo = protocol.AppendVarInt(clientInfo, 0)
	clientInfo = protocol.AppendBool(clientInfo, true)
	clientInfo = append(clientInfo, 0x7F)
	clientInfo = protocol.AppendVarInt(clientInfo, 1)
	clientInfo = protocol.AppendBool(clientInfo, false)
	clientInfo = protocol.AppendBool(clientInfo, true)
	clientInfo = protocol.AppendVarInt(clientInfo, 0)
	if err := protocol.WritePacketWithCompression(conn, clientInfo, compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// 聊天消息：服务器应广播回 Player Chat 包（0x3F），内容包含消息文本。
	// 包格式与真实客户端一致（消息、时间戳、盐、无签名、确认窗口、校验和）。
	chat := protocol.AppendVarInt(nil, 0x08)
	chat = appendTestString(chat, "hello world")
	chat = protocol.AppendInt64(chat, 0)        // timestamp
	chat = protocol.AppendInt64(chat, 0)        // salt
	chat = append(chat, 0x00)                   // 无签名
	chat = protocol.AppendVarInt(chat, 0)       // offset
	chat = append(chat, 0x00, 0x00, 0x00, 0x00) // acknowledged + checksum
	if err := protocol.WritePacketWithCompression(conn, chat, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	chatDeadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(chatDeadline) {
			t.Fatal("did not receive player chat broadcast")
		}
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B {
			// Keep Alive 可能穿插其中，先回复再继续等待。
			_, offset, err := protocol.DecodeVarInt(payload)
			if err != nil {
				t.Fatal(err)
			}
			reply := protocol.AppendVarInt(nil, 0x1B)
			reply = protocol.AppendInt64(reply, int64(binary.BigEndian.Uint64(payload[offset:])))
			if err := protocol.WritePacketWithCompression(conn, reply, compressionThreshold); err != nil {
				t.Fatal(err)
			}
			continue
		}
		// 进入世界后的同步包可能因 Tick/竞态检测调度在聊天广播前后穿插，
		// 例如 Update Time、Set Experience、Game Event、Set Equipment、状态效果等。
		// 这里只等待聊天广播；其他包留给后面的命令/保活断言处理。
		if id != 0x3F {
			continue
		}
		if !bytes.Contains(payload, []byte("hello world")) {
			t.Fatalf("chat payload missing message: % x", payload)
		}
		break
	}

	// 命令：/help 与 /list 应返回 System Chat，/spawn 应触发传送包。
	sendCommand := func(command string) {
		payload := protocol.AppendVarInt(nil, 0x06)
		payload = appendTestString(payload, command)
		if err := protocol.WritePacketWithCompression(conn, payload, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
	sendCommand("/help")
	expectSystemChat(t, conn, "/help")
	sendCommand("/list")
	expectSystemChat(t, conn, "TestPlayer")
	sendCommand("/spawn")
	expectPlayPacket(t, conn, 0x46)

	// 等待并响应一个 Keep Alive，确认会话保持活跃。
	deadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("did not receive keep alive from server")
		}
		id, packet := readCompressedPacket(t, conn)
		if id != 0x2B {
			continue
		}
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || len(packet)-offset != 8 {
			t.Fatal("malformed keep alive packet")
		}
		keepAliveID := binary.BigEndian.Uint64(packet[offset:])
		reply := protocol.AppendVarInt(nil, 0x1B)
		reply = protocol.AppendInt64(reply, int64(keepAliveID))
		if err := protocol.WritePacketWithCompression(conn, reply, compressionThreshold); err != nil {
			t.Fatal(err)
		}
		break
	}

	// 服务器关闭后应正常退出。
	cancel()
	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("Serve() after cancellation: %v", err)
		}
	case <-time.After(testShutdownWait()):
		t.Fatal("Serve() did not stop after context cancellation")
	}

	// 关闭时应把世界（出生区块）保存到磁盘。
	entries, err := os.ReadDir(cfg.WorldDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("expected world files to be saved on shutdown")
	}
}
