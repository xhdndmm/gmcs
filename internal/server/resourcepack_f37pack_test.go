//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// f37PackTestUUID 是测试资源包的固定 UUID。
var f37PackTestUUID = [16]byte{
	0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88,
	0x99, 0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF, 0x00,
}

// f37PackPushFields 是测试解析出的 Resource Pack Push 字段。
type f37PackPushFields struct {
	uuid      [16]byte
	url       string
	hash      string
	required  bool
	hasPrompt bool
	prompt    string
}

// f37PackParsePush 按 1.21.11 布局解析 Resource Pack Push，用于逐字段断言。
func f37PackParsePush(t *testing.T, packet []byte) f37PackPushFields {
	t.Helper()
	var fields f37PackPushFields
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != configPacketIDResourcePackPush {
		t.Fatalf("packet id = %#x, err = %v, want %#x", packetID, err, configPacketIDResourcePackPush)
	}
	if len(packet)-offset < 16 {
		t.Fatalf("truncated UUID at offset %d", offset)
	}
	copy(fields.uuid[:], packet[offset:offset+16])
	offset += 16
	fields.url, offset = readTestString(t, packet, offset)
	fields.hash, offset = readTestString(t, packet, offset)
	fields.required, offset, err = protocol.DecodeBool(packet, offset)
	if err != nil {
		t.Fatalf("decode required flag: %v", err)
	}
	fields.hasPrompt, offset, err = protocol.DecodeBool(packet, offset)
	if err != nil {
		t.Fatalf("decode prompt flag: %v", err)
	}
	if fields.hasPrompt {
		// 网络 NBT String Tag：0x08 + u16 长度 + UTF-8 内容。
		if len(packet)-offset < 3 || packet[offset] != 0x08 {
			t.Fatalf("prompt is not an NBT string tag at offset %d", offset)
		}
		length := int(binary.BigEndian.Uint16(packet[offset+1 : offset+3]))
		offset += 3
		if len(packet)-offset < length {
			t.Fatalf("truncated prompt: need %d bytes at offset %d", length, offset)
		}
		fields.prompt = string(packet[offset : offset+length])
		offset += length
	}
	if offset != len(packet) {
		t.Fatalf("trailing %d bytes in resource pack push", len(packet)-offset)
	}
	return fields
}

// f37PackTestServer 构造只用于配置阶段测试的服务器：注册表标签为空，
// 资源包按需设置。runConfiguration 只读取这些字段，不触碰世界。
func f37PackTestServer(t *testing.T, pack *ResourcePack) *Server {
	t.Helper()
	tagsPacket, err := protocol.CompressPacketFrame(protocol.EncodeUpdateTags(nil), compressionThreshold)
	if err != nil {
		t.Fatalf("compress empty tags: %v", err)
	}
	instance := &Server{tagsPacket: tagsPacket}
	if pack != nil {
		if err := instance.SetResourcePack(pack); err != nil {
			t.Fatalf("SetResourcePack: %v", err)
		}
	}
	return instance
}

// f37PackTestResponse 编码 Serverbound Resource Pack 响应。
func f37PackTestResponse(uuid [16]byte, status resourcePackStatus) []byte {
	packet := protocol.AppendVarInt(nil, configServerboundPacketIDResourcePackResponse)
	packet = append(packet, uuid[:]...)
	return protocol.AppendVarInt(packet, int32(status))
}

// f37PackTestKnownPacks 编码客户端的 Known Packs 选择响应（仅含原版 core）。
func f37PackTestKnownPacks() []byte {
	packet := protocol.AppendVarInt(nil, protocol.ConfigServerboundPacketIDKnownPacks)
	packet = protocol.AppendVarInt(packet, 1)
	packet = protocol.AppendString(packet, corePack.Namespace)
	packet = protocol.AppendString(packet, corePack.ID)
	return protocol.AppendString(packet, corePack.Version)
}

// f37PackRunConfiguration 启动一次真实 net.Pipe 配置阶段，返回会话结果通道。
func f37PackRunConfiguration(t *testing.T, pack *ResourcePack) (net.Conn, <-chan bool) {
	t.Helper()
	instance := f37PackTestServer(t, pack)
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})
	sess := newSession(instance, serverConn, supportedProtocolVersion)
	result := make(chan bool, 1)
	go func() {
		result <- sess.runConfiguration()
	}()
	return clientConn, result
}

// f37PackReadPacket 读取服务端发出的一个压缩帧并设置测试超时。
func f37PackReadPacket(t *testing.T, conn net.Conn) []byte {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
	if err != nil {
		t.Fatalf("read configuration packet: %v", err)
	}
	return packet
}

// f37PackWritePacket 按压缩帧格式发送一个客户端数据包。
func f37PackWritePacket(t *testing.T, conn net.Conn, packet []byte) {
	t.Helper()
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatalf("write configuration packet: %v", err)
	}
}

// f37PackRequirePacketID 断言数据包 ID。
func f37PackRequirePacketID(t *testing.T, packet []byte, want int32) int {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != want {
		t.Fatalf("packet id = %#x (err=%v), want %#x", packetID, err, want)
	}
	return offset
}

// f37PackAwaitResult 等待配置阶段结果。
func f37PackAwaitResult(t *testing.T, result <-chan bool) bool {
	t.Helper()
	select {
	case ok := <-result:
		return ok
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for runConfiguration")
		return false
	}
}

// f37PackStartConfiguration 读取初始三个包并返回客户端连接：
// runConfiguration 先发 Brand、功能开关与 Known Packs。
func f37PackStartConfiguration(t *testing.T) (net.Conn, <-chan bool) {
	t.Helper()
	conn, result := f37PackRunConfiguration(t, nil)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDPluginMessage)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDFeatureFlags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDKnownPacks)
	return conn, result
}

// TestF37PackPushEncoding 验证 Resource Pack Push 的字段顺序、forced 与 prompt。
func TestF37PackPushEncoding(t *testing.T) {
	t.Run("without prompt", func(t *testing.T) {
		packet := encodeResourcePackPush(f37PackTestUUID, "https://example.com/pack.zip", strings.Repeat("a", 40), false, "")
		fields := f37PackParsePush(t, packet)
		if fields.uuid != f37PackTestUUID {
			t.Fatalf("uuid = % x, want % x", fields.uuid, f37PackTestUUID)
		}
		if fields.url != "https://example.com/pack.zip" || fields.hash != strings.Repeat("a", 40) {
			t.Fatalf("url/hash = %q/%q", fields.url, fields.hash)
		}
		if fields.required {
			t.Fatal("required = true, want false")
		}
		if fields.hasPrompt || fields.prompt != "" {
			t.Fatalf("prompt = %q (present=%v), want absent", fields.prompt, fields.hasPrompt)
		}
	})

	t.Run("with prompt and forced", func(t *testing.T) {
		packet := encodeResourcePackPush(f37PackTestUUID, "https://example.com/pack.zip", "", true, "欢迎使用资源包")
		fields := f37PackParsePush(t, packet)
		if !fields.required {
			t.Fatal("required = false, want true")
		}
		if !fields.hasPrompt || fields.prompt != "欢迎使用资源包" {
			t.Fatalf("prompt = %q (present=%v)", fields.prompt, fields.hasPrompt)
		}
	})
}

// TestF37PackResponseParsing 验证客户端的 UUID + Action 解析与长度限制。
func TestF37PackResponseParsing(t *testing.T) {
	for status := resourcePackStatusSuccessfullyLoaded; status <= resourcePackStatusDiscarded; status++ {
		packet := f37PackTestResponse(f37PackTestUUID, status)
		response, err := parseResourcePackResponse(packet)
		if err != nil {
			t.Fatalf("status %d: %v", status, err)
		}
		if response.UUID != f37PackTestUUID || response.Status != status {
			t.Fatalf("response = %+v, want uuid % x status %d", response, f37PackTestUUID, status)
		}
	}

	tests := []struct {
		name   string
		packet []byte
	}{
		{name: "empty", packet: nil},
		{name: "wrong packet id", packet: protocol.AppendVarInt(nil, 0x05)},
		{name: "truncated uuid", packet: f37PackTestResponse(f37PackTestUUID, resourcePackStatusAccepted)[:12]},
		{name: "missing status", packet: f37PackTestResponse(f37PackTestUUID, resourcePackStatusAccepted)[:17]},
		{name: "unknown status", packet: f37PackTestResponse(f37PackTestUUID, resourcePackStatus(8))},
		{name: "trailing data", packet: append(f37PackTestResponse(f37PackTestUUID, resourcePackStatusAccepted), 0x00)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseResourcePackResponse(test.packet); err == nil {
				t.Fatal("expected parse error")
			}
		})
	}
}

// TestF37PackStatusDecisions 验证终态、下载进度、UUID 匹配与 forced 拒绝策略。
func TestF37PackStatusDecisions(t *testing.T) {
	tests := []struct {
		name     string
		status   resourcePackStatus
		required bool
		uuid     [16]byte
		want     resourcePackDecision
	}{
		{name: "accepted waits", status: resourcePackStatusAccepted, required: true, uuid: f37PackTestUUID, want: resourcePackWait},
		{name: "downloaded waits", status: resourcePackStatusDownloaded, required: true, uuid: f37PackTestUUID, want: resourcePackWait},
		{name: "loaded continues", status: resourcePackStatusSuccessfullyLoaded, required: true, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "forced declined disconnects", status: resourcePackStatusDeclined, required: true, uuid: f37PackTestUUID, want: resourcePackDisconnect},
		{name: "optional declined continues", status: resourcePackStatusDeclined, required: false, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "failed download continues", status: resourcePackStatusFailedDownload, required: true, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "invalid url continues", status: resourcePackStatusInvalidURL, required: true, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "failed reload continues", status: resourcePackStatusFailedReload, required: true, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "discarded continues", status: resourcePackStatusDiscarded, required: true, uuid: f37PackTestUUID, want: resourcePackContinue},
		{name: "other uuid waits", status: resourcePackStatusDeclined, required: true, uuid: [16]byte{0xFF}, want: resourcePackWait},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pending := resourcePackPending{uuid: f37PackTestUUID, required: test.required}
			response := resourcePackResponse{UUID: test.uuid, Status: test.status}
			if got := pending.handle(response); got != test.want {
				t.Fatalf("decision = %d, want %d", got, test.want)
			}
		})
	}
}

// TestF37PackDefaultUUID 验证与原版 UUID.nameUUIDFromBytes(URL) 一致。
func TestF37PackDefaultUUID(t *testing.T) {
	want := [16]byte{
		0x50, 0x22, 0x7F, 0xE1, 0x89, 0xD1, 0x39, 0x3B,
		0x88, 0x84, 0x7D, 0x48, 0x7E, 0x29, 0xFA, 0x5A,
	}
	if got := defaultResourcePackUUID("https://example.com/pack.zip"); got != want {
		t.Fatalf("default uuid = % x, want % x", got, want)
	}
}

// TestF37PackSetResourcePack 验证配置校验、UUID 回退与清除。
func TestF37PackSetResourcePack(t *testing.T) {
	instance := &Server{}
	if err := instance.SetResourcePack(nil); err != nil {
		t.Fatalf("clear empty server: %v", err)
	}
	if instance.resourcePack.Load() != nil {
		t.Fatal("resource pack should be nil")
	}
	if err := instance.SetResourcePack(&ResourcePack{}); err == nil {
		t.Fatal("empty URL should fail")
	}
	if err := instance.SetResourcePack(&ResourcePack{URL: "https://example.com", Hash: strings.Repeat("a", 41)}); err == nil {
		t.Fatal("41-character hash should fail")
	}
	if err := instance.SetResourcePack(&ResourcePack{URL: "https://example.com", Prompt: strings.Repeat("a", resourcePackMaxPromptBytes+1)}); err == nil {
		t.Fatal("oversized prompt should fail")
	}
	if err := instance.SetResourcePack(&ResourcePack{URL: strings.Repeat("a", resourcePackMaxURLBytes+1)}); err == nil {
		t.Fatal("oversized URL should fail")
	}

	pack := &ResourcePack{URL: "https://example.com/pack.zip", Required: true}
	if err := instance.SetResourcePack(pack); err != nil {
		t.Fatalf("set valid pack: %v", err)
	}
	push := instance.resourcePack.Load()
	if push == nil {
		t.Fatal("resource pack not stored")
	}
	if push.uuid != defaultResourcePackUUID(pack.URL) {
		t.Fatalf("uuid = % x, want derived % x", push.uuid, defaultResourcePackUUID(pack.URL))
	}
	if !push.required {
		t.Fatal("required flag not stored")
	}
	if err := instance.SetResourcePack(nil); err != nil {
		t.Fatalf("clear pack: %v", err)
	}
	if instance.resourcePack.Load() != nil {
		t.Fatal("resource pack should be cleared")
	}
}

// TestF37PackConfigurationPush 验证配置阶段在注册表后推送资源包，
// 客户端回报终态后继续 Finish Configuration 并返回成功。
func TestF37PackConfigurationPush(t *testing.T) {
	pack := &ResourcePack{
		UUID:     f37PackTestUUID,
		URL:      "https://example.com/pack.zip",
		Hash:     strings.Repeat("a", 40),
		Required: true,
		Prompt:   "请接受资源包",
	}
	conn, result := f37PackRunConfiguration(t, pack)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDPluginMessage)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDFeatureFlags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDKnownPacks)

	f37PackWritePacket(t, conn, f37PackTestKnownPacks())
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDTags)

	fields := f37PackParsePush(t, f37PackReadPacket(t, conn))
	if fields.uuid != pack.UUID || fields.url != pack.URL || fields.hash != pack.Hash {
		t.Fatalf("push fields = %+v, want uuid/url/hash % x/%q/%q", fields, pack.UUID, pack.URL, pack.Hash)
	}
	if !fields.required || !fields.hasPrompt || fields.prompt != pack.Prompt {
		t.Fatalf("push required/prompt = %v/%q, want true/%q", fields.required, fields.prompt, pack.Prompt)
	}

	// ACCEPTED 与 DOWNLOADED 不是终态，客户端继续下载后发送 SUCCESSFULLY_LOADED。
	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusAccepted))
	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusDownloaded))
	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusSuccessfullyLoaded))

	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDFinishConfiguration)
	ack := protocol.AppendVarInt(nil, protocol.ConfigPacketIDFinishConfiguration)
	f37PackWritePacket(t, conn, ack)
	if ok := f37PackAwaitResult(t, result); !ok {
		t.Fatal("runConfiguration returned false after successful pack load")
	}
}

// TestF37PackForcedDeclineDisconnects 验证 forced 包被 DECLINED 时发送
// 原版翻译键踢出消息并结束配置。
func TestF37PackForcedDeclineDisconnects(t *testing.T) {
	pack := &ResourcePack{UUID: f37PackTestUUID, URL: "https://example.com/pack.zip", Required: true}
	conn, result := f37PackRunConfiguration(t, pack)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)

	f37PackWritePacket(t, conn, f37PackTestKnownPacks())
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDTags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), configPacketIDResourcePackPush)
	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusDeclined))

	disconnect := f37PackReadPacket(t, conn)
	f37PackRequirePacketID(t, disconnect, configPacketIDDisconnect)
	want := protocol.AppendNBTTranslatable(nil, requiredResourcePackDisconnectKey)
	if !bytes.Equal(disconnect[1:], want) {
		t.Fatalf("disconnect payload = % x, want % x", disconnect[1:], want)
	}
	if ok := f37PackAwaitResult(t, result); ok {
		t.Fatal("runConfiguration returned true after forced pack rejection")
	}
}

// TestF37PackOptionalDeclineContinues 验证非 forced 包被 DECLINED 后仍继续配置。
func TestF37PackOptionalDeclineContinues(t *testing.T) {
	pack := &ResourcePack{UUID: f37PackTestUUID, URL: "https://example.com/pack.zip"}
	conn, result := f37PackRunConfiguration(t, pack)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)

	f37PackWritePacket(t, conn, f37PackTestKnownPacks())
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDTags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), configPacketIDResourcePackPush)
	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusDeclined))

	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDFinishConfiguration)
	ack := protocol.AppendVarInt(nil, protocol.ConfigPacketIDFinishConfiguration)
	f37PackWritePacket(t, conn, ack)
	if ok := f37PackAwaitResult(t, result); !ok {
		t.Fatal("runConfiguration returned false after optional pack rejection")
	}
}

// TestF37PackNoPushWithoutPack 验证未配置资源包时配置阶段不发送 push。
func TestF37PackNoPushWithoutPack(t *testing.T) {
	conn, result := f37PackStartConfiguration(t)
	f37PackWritePacket(t, conn, f37PackTestKnownPacks())
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDTags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDFinishConfiguration)
	ack := protocol.AppendVarInt(nil, protocol.ConfigPacketIDFinishConfiguration)
	f37PackWritePacket(t, conn, ack)
	if ok := f37PackAwaitResult(t, result); !ok {
		t.Fatal("runConfiguration returned false without a resource pack")
	}
}

// TestF37PackMismatchedUUIDWaits 验证非本次推送 UUID 的终态响应被忽略，
// 直到收到匹配 UUID 的响应才结束资源包任务。
func TestF37PackMismatchedUUIDWaits(t *testing.T) {
	pack := &ResourcePack{UUID: f37PackTestUUID, URL: "https://example.com/pack.zip", Required: true}
	conn, result := f37PackRunConfiguration(t, pack)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)
	_ = f37PackReadPacket(t, conn)

	f37PackWritePacket(t, conn, f37PackTestKnownPacks())
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), protocol.ConfigPacketIDTags)
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), configPacketIDResourcePackPush)

	f37PackWritePacket(t, conn, f37PackTestResponse([16]byte{0xFF}, resourcePackStatusDeclined))
	// 不匹配的拒绝不应触发断开或 Finish；服务端应继续等待。
	_ = conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold); err == nil {
		t.Fatalf("unexpected packet after mismatched uuid: % x", packet)
	}

	f37PackWritePacket(t, conn, f37PackTestResponse(pack.UUID, resourcePackStatusDeclined))
	f37PackRequirePacketID(t, f37PackReadPacket(t, conn), configPacketIDDisconnect)
	if ok := f37PackAwaitResult(t, result); ok {
		t.Fatal("runConfiguration returned true after forced pack rejection")
	}
}

// TestF37PackFormat75NegotiationAndCloudTimeSync 验证：
// 1. 资源包 75.0 pack.mcmeta 格式校验与配置推送兼容；
// 2. 云层运动依赖的单调 gameTicks 在 doDaylightCycle=false 时仍每 20 tick 全服连续同步，且 tickDayTime=false。
func TestF37PackFormat75NegotiationAndCloudTimeSync(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	// 1) 资源包 75.0 协商校验
	compat75 := []byte(`{"pack":{"description":"1.21.11 pack","min_format":[75,0],"max_format":[75,0]}}`)
	if err := instance.SetResourcePack(&ResourcePack{
		URL:          "https://example.invalid/pack-75.zip",
		Required:     true,
		PackMetaJSON: compat75,
	}); err != nil {
		t.Fatalf("expected 75.0 resource pack to be accepted, got %v", err)
	}
	incompat76 := []byte(`{"pack":{"description":"future pack","min_format":[76,0],"max_format":[76,0]}}`)
	if err := instance.SetResourcePack(&ResourcePack{
		URL:          "https://example.invalid/pack-76.zip",
		PackMetaJSON: incompat76,
	}); err == nil {
		t.Fatal("expected incompatible 76.0 resource pack to be rejected")
	}
	legacyBad := []byte(`{"pack":{"description":"legacy 75","pack_format":75}}`)
	if _, err := ValidateResourcePackMeta(legacyBad); err == nil {
		t.Fatal("expected legacy pack_format > 64 without min/max_format to be rejected")
	}

	// 2) 云层全服同步：暂停昼夜循环时 gameTicks 仍单调递增并每 20 tick 全服广播，tickDayTime=false
	instance.rules.doDaylightCycle.Store(false)
	instance.worldAge.Store(6000)
	var bufA, bufB bytes.Buffer
	pA := &session{server: instance, writer: &bufA, name: "CloudA", entityID: 301, uuid: [16]byte{11}}
	pB := &session{server: instance, writer: &bufB, name: "CloudB", entityID: 302, uuid: [16]byte{12}}
	pA.joined.Store(true)
	pB.joined.Store(true)
	players := []*session{pA, pB}
	for i := 0; i < worldTimeBroadcastInterval; i++ {
		instance.gameTicks.Add(1)
		instance.tickWorldTime(players)
	}
	if got := instance.gameTicks.Load(); got != worldTimeBroadcastInterval {
		t.Fatalf("gameTicks = %d, want %d", got, worldTimeBroadcastInterval)
	}
	if got := instance.worldAge.Load(); got != 6000 {
		t.Fatalf("worldAge should stay frozen when doDaylightCycle=false, got %d", got)
	}
	if bufA.Len() == 0 || bufB.Len() == 0 {
		t.Fatalf("both players should receive periodic cloud/time sync packet: lenA=%d lenB=%d", bufA.Len(), bufB.Len())
	}
	pkt := instance.updateTimePacket()
	want := protocol.EncodeUpdateTime(worldTimeBroadcastInterval, 6000, false)
	if !bytes.Equal(pkt, want) {
		t.Fatalf("updateTimePacket mismatch: got %x, want %x", pkt, want)
	}
}
