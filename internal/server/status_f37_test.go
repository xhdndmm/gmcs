//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// f37PingSample 是状态响应中 players.sample 的单个条目。
type f37PingSample struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// f37PingStatus 是测试用的状态响应反序列化结构。
type f37PingStatus struct {
	Version struct {
		Name     string `json:"name"`
		Protocol int32  `json:"protocol"`
	} `json:"version"`
	Players struct {
		Max    int             `json:"max"`
		Online int             `json:"online"`
		Sample []f37PingSample `json:"sample"`
	} `json:"players"`
	Description struct {
		Text string `json:"text"`
	} `json:"description"`
	Favicon            string `json:"favicon"`
	EnforcesSecureChat bool   `json:"enforcesSecureChat"`
	PreviewsChat       bool   `json:"previewsChat"`
}

// f37PingTestServer 构造只包含状态处理所需字段的最小 Server；不打开世界，
// 避免状态单元测试依赖地形生成。
func f37PingTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.VersionName = "gmcs-f37"
	cfg.MOTD = "f37 ping"
	return &Server{
		config:  cfg,
		clients: make(chan struct{}, 1),
		conns:   make(map[net.Conn]struct{}),
		preAuth: make(map[string]int),
		players: make(map[[16]byte]*session),
	}
}

// f37PingDecodeStatus 解析并校验状态 JSON。
func f37PingDecodeStatus(t *testing.T, data []byte) f37PingStatus {
	t.Helper()
	if !json.Valid(data) {
		t.Fatalf("状态响应不是合法 JSON: %s", data)
	}
	var status f37PingStatus
	if err := json.Unmarshal(data, &status); err != nil {
		t.Fatalf("解析状态响应: %v", err)
	}
	return status
}

// f37PingServeClient 在内存连接上启动 serveClient，返回客户端端与退出信号。
func f37PingServeClient(t *testing.T, instance *Server) (net.Conn, <-chan struct{}) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	instance.wg.Add(1)
	instance.clients <- struct{}{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		instance.serveClient(serverConn)
	}()
	t.Cleanup(func() { _ = clientConn.Close() })
	return clientConn, done
}

// f37PingWaitDone 等待 serveClient 退出，避免测试挂起时静默泄漏 goroutine。
func f37PingWaitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("serveClient 未在超时内退出")
	}
}

// f37PingWriteHandshake 发送 Handshake 包。
func f37PingWriteHandshake(t *testing.T, conn net.Conn, protocolVersion, nextState int32) {
	t.Helper()
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, protocolVersion)
	handshake = protocol.AppendVarInt(handshake, int32(len("localhost")))
	handshake = append(handshake, "localhost"...)
	handshake = append(handshake, 0x63, 0xdd)
	handshake = protocol.AppendVarInt(handshake, nextState)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}
}

// f37PingDecodeNBTString 解析 Login Disconnect 中的 NBT String 文本组件。
func f37PingDecodeNBTString(t *testing.T, payload []byte) string {
	t.Helper()
	if len(payload) < 3 || payload[0] != 0x08 {
		t.Fatalf("期待 NBT 字符串组件，实际为 % x", payload)
	}
	length := int(binary.BigEndian.Uint16(payload[1:3]))
	if 3+length > len(payload) {
		t.Fatalf("NBT 字符串长度 %d 越界", length)
	}
	return string(payload[3 : 3+length])
}

// f37PingPNG 生成指定尺寸的合法 PNG，用于 favicon 尺寸校验。
func f37PingPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0x40, A: 0xff})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// TestF37PingProtocolVersionAndName 验证状态响应回显配置的版本名，并在协议号
// 为 0（配置允许但客户端无法据此匹配）时回退到实际实现的协议号。
func TestF37PingProtocolVersionAndName(t *testing.T) {
	instance := f37PingTestServer(t)
	instance.config.VersionName = "gmcs-测试"
	instance.config.ProtocolVersion = 0
	instance.config.MaxPlayers = 17
	instance.config.MOTD = "协议版本与名称"

	data, err := instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status := f37PingDecodeStatus(t, data)
	if status.Version.Name != "gmcs-测试" {
		t.Fatalf("version.name = %q, want %q", status.Version.Name, "gmcs-测试")
	}
	if status.Version.Protocol != supportedProtocolVersion {
		t.Fatalf("协议号 0 应回退为 %d，实际 %d", supportedProtocolVersion, status.Version.Protocol)
	}
	if status.Players.Max != 17 {
		t.Fatalf("players.max = %d, want 17", status.Players.Max)
	}
	if status.Description.Text != "协议版本与名称" {
		t.Fatalf("description.text = %q", status.Description.Text)
	}

	// 显式配置的协议号（例如供代理/展示覆盖）保持不变。
	instance.config.ProtocolVersion = 765
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status = f37PingDecodeStatus(t, data)
	if status.Version.Protocol != 765 {
		t.Fatalf("显式协议号 = %d, want 765", status.Version.Protocol)
	}

	// 空版本名回退到默认名称，避免服务器列表显示空版本。
	instance.config.VersionName = ""
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status = f37PingDecodeStatus(t, data)
	if status.Version.Name != "gmcs-"+minecraftVersion {
		t.Fatalf("空版本名回退为 %q, want %q", status.Version.Name, "gmcs-"+minecraftVersion)
	}
}

// TestF37PingPlayerSampleAndOnlineCount 验证 players.sample 覆盖全部在线玩家、
// 使用带连字符的 UUID，并与 players.online 一致；无人在线时省略 sample。
func TestF37PingPlayerSampleAndOnlineCount(t *testing.T) {
	instance := f37PingTestServer(t)
	instance.config.MaxPlayers = 42
	alice := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	bob := [16]byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f}
	instance.players[alice] = &session{name: "Alice", uuid: alice}
	instance.players[bob] = &session{name: "Bob", uuid: bob}

	data, err := instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status := f37PingDecodeStatus(t, data)
	if status.Players.Online != 2 || status.Players.Max != 42 {
		t.Fatalf("players = %+v, want online 2 max 42", status.Players)
	}
	if len(status.Players.Sample) != 2 {
		t.Fatalf("sample 长度 = %d, want 2", len(status.Players.Sample))
	}
	if status.Players.Sample[0].Name != "Alice" || status.Players.Sample[0].ID != "01020304-0506-0708-090a-0b0c0d0e0f10" {
		t.Fatalf("sample[0] = %+v", status.Players.Sample[0])
	}
	if status.Players.Sample[1].Name != "Bob" || status.Players.Sample[1].ID != "10111213-1415-1617-1819-1a1b1c1d1e1f" {
		t.Fatalf("sample[1] = %+v", status.Players.Sample[1])
	}
	if !bytes.Contains(data, []byte(`"sample"`)) {
		t.Fatal("有在线玩家时 JSON 应包含 sample 字段")
	}

	// 无人在线时 sample 省略（协议允许可选样本）。
	empty := f37PingTestServer(t)
	emptyData, err := empty.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	emptyStatus := f37PingDecodeStatus(t, emptyData)
	if emptyStatus.Players.Online != 0 {
		t.Fatalf("空服务器 online = %d, want 0", emptyStatus.Players.Online)
	}
	if bytes.Contains(emptyData, []byte(`"sample"`)) {
		t.Fatalf("无人在线时不应包含 sample: %s", emptyData)
	}
}

// TestF37PingFavicon 验证 64×64 PNG 被编码为 favicon data URI；缺失、尺寸
// 不符、内容损坏或超过大小上限时省略 favicon。
func TestF37PingFavicon(t *testing.T) {
	instance := f37PingTestServer(t)
	iconPath := filepath.Join(instance.config.WorldDir, serverIconFileName)

	// 文件缺失：不产生 favicon 字段。
	data, err := instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if status := f37PingDecodeStatus(t, data); status.Favicon != "" {
		t.Fatalf("无图标时 favicon = %q", status.Favicon)
	}

	// 合法 64×64 PNG。
	icon := f37PingPNG(t, serverIconSize, serverIconSize)
	if err := os.WriteFile(iconPath, icon, 0o644); err != nil {
		t.Fatal(err)
	}
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status := f37PingDecodeStatus(t, data)
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(status.Favicon, prefix) {
		t.Fatalf("favicon 前缀错误: %q", status.Favicon)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(status.Favicon, prefix))
	if err != nil {
		t.Fatalf("favicon base64: %v", err)
	}
	if !bytes.Equal(decoded, icon) {
		t.Fatal("favicon 解码内容与源文件不一致")
	}

	// 尺寸不符：忽略。
	if err := os.WriteFile(iconPath, f37PingPNG(t, 32, 32), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if status := f37PingDecodeStatus(t, data); status.Favicon != "" {
		t.Fatalf("32×32 图标不应被接受: %q", status.Favicon)
	}

	// 非 PNG 内容：忽略。
	if err := os.WriteFile(iconPath, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if status := f37PingDecodeStatus(t, data); status.Favicon != "" {
		t.Fatalf("损坏图标不应被接受: %q", status.Favicon)
	}

	// 超过大小上限：忽略，避免把超大文件读入状态响应。
	if err := os.WriteFile(iconPath, bytes.Repeat([]byte{0}, maxServerIconBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if status := f37PingDecodeStatus(t, data); status.Favicon != "" {
		t.Fatalf("超限图标不应被接受: %q", status.Favicon)
	}
}

// TestF37PingProtocolMismatchHint 验证登录阶段协议不匹配时发送原版风格的
// Login Disconnect 提示，而不是静默关闭连接。
func TestF37PingProtocolMismatchHint(t *testing.T) {
	instance := f37PingTestServer(t)
	conn, done := f37PingServeClient(t, instance)
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	f37PingWriteHandshake(t, conn, 765, 2)

	packet, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != 0 {
		t.Fatalf("期待 Login Disconnect (ID 0)，实际 ID=%d err=%v", packetID, err)
	}
	reason := f37PingDecodeNBTString(t, packet[offset:])
	want := "Incompatible client! Please use " + minecraftVersion
	if reason != want {
		t.Fatalf("协议不匹配提示 = %q, want %q", reason, want)
	}
	f37PingWaitDone(t, done)
}

// TestF37PingStatusHandshakeMismatchStillServed 验证握手协议号不匹配时状态
// 查询仍正常返回服务器协议号与 pong，由客户端显示版本不兼容提示。
func TestF37PingStatusHandshakeMismatchStillServed(t *testing.T) {
	instance := f37PingTestServer(t)
	conn, done := f37PingServeClient(t, instance)
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	f37PingWriteHandshake(t, conn, 765, 1)
	if err := protocol.WritePacket(conn, []byte{0}); err != nil {
		t.Fatal(err)
	}
	packet, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	statusJSON, err := DecodeStatusResponse(packet)
	if err != nil {
		t.Fatal(err)
	}
	status := f37PingDecodeStatus(t, []byte(statusJSON))
	if status.Version.Protocol != supportedProtocolVersion {
		t.Fatalf("状态协议号 = %d, want %d", status.Version.Protocol, supportedProtocolVersion)
	}

	ping := protocol.AppendVarInt(nil, 1)
	var payload [8]byte
	binary.BigEndian.PutUint64(payload[:], 0x0102030405060708)
	ping = append(ping, payload[:]...)
	if err := protocol.WritePacket(conn, ping); err != nil {
		t.Fatal(err)
	}
	pong, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	pongID, pongIDSize, err := protocol.DecodeVarInt(pong)
	if err != nil || pongID != 1 || len(pong)-pongIDSize != len(payload) ||
		binary.BigEndian.Uint64(pong[pongIDSize:]) != binary.BigEndian.Uint64(payload[:]) {
		t.Fatalf("pong 不匹配: % x (err=%v)", pong, err)
	}
	f37PingWaitDone(t, done)
}

// TestF37PingStatusJSONEscapingAndBounds 验证 MOTD/版本名中的控制字符、引号、
// HTML 字符与非 UTF-8 字节产生合法 JSON；多字节长度前缀可往返；超过协议
// 帧上限的状态被拒绝。
func TestF37PingStatusJSONEscapingAndBounds(t *testing.T) {
	instance := f37PingTestServer(t)
	motd := "第一行\n第二行\t\"引号\"\\ <b>&\x00结尾"
	versionName := "gmcs-\"f37\"\\"
	instance.config.MOTD = motd
	instance.config.VersionName = versionName

	data, err := instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte{0}) || bytes.Contains(data, []byte("\n")) {
		t.Fatalf("JSON 中不应出现原始 NUL/换行: %q", data)
	}
	status := f37PingDecodeStatus(t, data)
	if status.Description.Text != motd {
		t.Fatalf("MOTD 往返 = %q, want %q", status.Description.Text, motd)
	}
	if status.Version.Name != versionName {
		t.Fatalf("版本名往返 = %q, want %q", status.Version.Name, versionName)
	}

	// 非法 UTF-8 由 encoding/json 替换为 U+FFFD，响应仍是合法 JSON。
	instance.config.MOTD = string([]byte{0xff, 0xfe, 'A'})
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	status = f37PingDecodeStatus(t, data)
	if status.Description.Text != "\uFFFD\uFFFDA" {
		t.Fatalf("非法 UTF-8 替换结果 = %q", status.Description.Text)
	}

	// 300 字节 MOTD 使字符串长度 VarInt 超过 1 字节；编码/解析必须往返一致。
	instance.config.MOTD = strings.Repeat("边", 100)
	data, err = instance.statusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) <= 127 {
		t.Fatalf("测试 JSON 长度 %d 不足以覆盖多字节 VarInt", len(data))
	}
	packet, err := encodeStatusResponse(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeStatusResponse(packet)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(data) {
		t.Fatal("状态 JSON 往返不一致")
	}
	_, idSize, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	length, lengthSize, err := protocol.DecodeVarInt(packet[idSize:])
	if err != nil || int(length) != len(data) || lengthSize < 2 {
		t.Fatalf("状态字符串长度编码 = %d (size %d, err %v), want %d", length, lengthSize, err, len(data))
	}

	// 仅版本/MOTD 就超过协议帧上限时返回错误，而不是写出非法数据包。
	instance.config.MOTD = strings.Repeat("x", protocol.MaxPacketSize)
	if _, err := instance.statusJSON(); err == nil {
		t.Fatal("超过协议帧上限的状态响应应返回错误")
	}
	if _, err := encodeStatusResponse(make([]byte, statusMaxJSONBytes+1)); err == nil {
		t.Fatal("超过上限的状态 JSON 应被 encodeStatusResponse 拒绝")
	}

	// 样本本身超限时丢弃可选 sample，但保留在线人数与其余必选字段。
	oversizedSample := statusResponse{
		Version:     statusVersion{Name: "gmcs", Protocol: supportedProtocolVersion},
		Players:     statusPlayers{Max: 50000, Online: 50000, Sample: make([]statusPlayer, 50000)},
		Description: statusDescription{Text: "sample bound"},
	}
	for index := range oversizedSample.Players.Sample {
		oversizedSample.Players.Sample[index] = statusPlayer{
			Name: "abcdefghijklmnop",
			ID:   "00000000-0000-0000-0000-000000000000",
		}
	}
	dropped, err := encodeStatusJSON(oversizedSample)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(dropped, []byte(`"sample"`)) {
		t.Fatalf("样本超限时应丢弃 sample: %s", dropped)
	}
	droppedStatus := f37PingDecodeStatus(t, dropped)
	if droppedStatus.Players.Online != 50000 || droppedStatus.Description.Text != "sample bound" {
		t.Fatalf("丢弃样本后状态 = %+v", droppedStatus.Players)
	}

	// favicon 是最后丢弃的可选字段；超大图标不应阻止状态响应。
	overSizedFavicon := statusResponse{
		Version: statusVersion{Name: "gmcs", Protocol: supportedProtocolVersion},
		Favicon: "data:image/png;base64," + strings.Repeat("A", statusMaxJSONBytes),
	}
	withoutFavicon, err := encodeStatusJSON(overSizedFavicon)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(withoutFavicon, []byte(`"favicon"`)) {
		t.Fatalf("favicon 超限时应被丢弃: %s", withoutFavicon)
	}
}
