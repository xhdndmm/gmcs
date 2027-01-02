//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"gmcs/internal/protocol"
)

const (
	// serverIconFileName 是服务器图标文件名。gmcs 的服务器数据（players.json、
	// 管理名单等）都存放在 WorldDir 下，因此图标也从该目录读取；原版默认放在
	// 服务器根目录的 server-icon.png。
	serverIconFileName = "server-icon.png"
	// serverIconSize 是原版服务器图标要求的宽高（像素），非 64×64 的图标会被忽略。
	serverIconSize = 64
	// maxServerIconBytes 限制读取的图标文件大小。64×64 PNG 即使带额外数据块也
	// 远小于 1 MiB；上限同时保证 base64 后的 favicon 不会单独撑爆状态包。
	maxServerIconBytes = 1 << 20
	// statusMaxFrameBytes 是原版客户端帧长度 VarInt（3 字节）能表示的最大值。
	// gmcs 的 protocol.MaxPacketSize（2<<20）比该值大 1，状态响应按更严格的
	// 客户端上限截断，避免边界值需要 4 字节帧长度。
	statusMaxFrameBytes = 1<<21 - 1
	// statusMaxJSONBytes 是状态 JSON 的最大长度：帧上限减去包 ID 与字符串
	// 长度 VarInt 的最坏开销（4 字节）。
	statusMaxJSONBytes = statusMaxFrameBytes - 4
)

// statusVersion 是状态响应中的版本信息。
type statusVersion struct {
	Name     string `json:"name"`
	Protocol int32  `json:"protocol"`
}

// statusPlayer 是玩家样本中的单个玩家（客户端服务器列表悬浮提示）。
type statusPlayer struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// statusPlayers 是状态响应中的在线人数信息。Sample 为空时省略（与原版一致）。
type statusPlayers struct {
	Max    int            `json:"max"`
	Online int            `json:"online"`
	Sample []statusPlayer `json:"sample,omitempty"`
}

// statusDescription 是状态响应中的 MOTD（文本组件）。
type statusDescription struct {
	Text string `json:"text"`
}

// statusResponse 是 Server List Ping 的完整状态响应。
type statusResponse struct {
	Version     statusVersion     `json:"version"`
	Players     statusPlayers     `json:"players"`
	Description statusDescription `json:"description"`
	// Favicon 是 data:image/png;base64,... 形式的服务器图标；无合法图标时省略。
	Favicon string `json:"favicon,omitempty"`
	// EnforcesSecureChat = true 时客户端把服务器标记为“强制安全档案”
	// （去掉服务器列表的“未验证”警告）；正版模式且未关闭强制安全档案时为 true。
	EnforcesSecureChat bool `json:"enforcesSecureChat"`
	// PreviewsChat 在 1.21.11 已无实际功能，原版状态响应恒为 false。
	PreviewsChat bool `json:"previewsChat"`
}

type r1803RawStatusPlayer struct {
	name string
	uuid [16]byte
}

func (s *Server) r1803StatusSnapshot() (maxPlayers int, motd string, sample []statusPlayer, online int) {
	var rawBuf [maxStatusPlayerSample]r1803RawStatusPlayer
	n := 0
	s.mu.Lock()
	maxPlayers = s.config.MaxPlayers
	motd = s.config.MOTD
	online = len(s.players)
	for _, player := range s.players {
		if player == nil {
			continue
		}
		if n >= maxStatusPlayerSample {
			break
		}
		rawBuf[n] = r1803RawStatusPlayer{name: player.name, uuid: player.uuid}
		n++
	}
	s.mu.Unlock()
	if n == 0 {
		return maxPlayers, motd, nil, online
	}
	sample = make([]statusPlayer, n)
	for i := 0; i < n; i++ {
		sample[i] = statusPlayer{Name: rawBuf[i].name, ID: statusPlayerID(rawBuf[i].uuid)}
	}
	if n > 1 {
		sort.Slice(sample, func(i, j int) bool {
			if sample[i].Name != sample[j].Name {
				return sample[i].Name < sample[j].Name
			}
			return sample[i].ID < sample[j].ID
		})
	}
	return maxPlayers, motd, sample, online
}

// buildStatusResponse 构造状态响应。协议号 0（或异常负值）回退到服务器实际
// 实现的协议号，避免状态列表把兼容客户端标记为不兼容；版本名为空时回退到
// 默认名称。
func (s *Server) buildStatusResponse() statusResponse {
	versionName := s.config.VersionName
	if versionName == "" {
		versionName = "gmcs-" + minecraftVersion
	}
	protocolVersion := s.config.ProtocolVersion
	if protocolVersion <= 0 {
		protocolVersion = supportedProtocolVersion
	}
	maxPlayers, motd, sample, online := s.r1803StatusSnapshot()
	return statusResponse{
		Version:            statusVersion{Name: versionName, Protocol: protocolVersion},
		Players:            statusPlayers{Max: maxPlayers, Online: online, Sample: sample},
		Description:        statusDescription{Text: motd},
		Favicon:            loadServerFavicon(s.config.WorldDir),
		EnforcesSecureChat: s.secureProfileEnforced(),
		PreviewsChat:       false,
	}
}

const maxStatusPlayerSample = 64

// statusPlayerSample 返回在线玩家样本与在线人数。样本用于客户端服务器列表
// 的悬浮提示；map 遍历顺序不稳定，按名称（再按 UUID）排序以保证相同在线
// 集合产生稳定的 JSON。
func (s *Server) statusPlayerSample() ([]statusPlayer, int) {
	_, _, sample, online := s.r1803StatusSnapshot()
	return sample, online
}

const statusHexDigits = "0123456789abcdef"

// statusPlayerID 返回带连字符的 UUID 字符串，格式与原版 Player Info 一致。
func statusPlayerID(uuid [16]byte) string {
	var buf [36]byte
	j := 0
	for i := range 16 {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			buf[j] = '-'
			j++
		}
		b := uuid[i]
		buf[j] = statusHexDigits[b>>4]
		buf[j+1] = statusHexDigits[b&0x0f]
		j += 2
	}
	return string(buf[:])
}

// loadServerFavicon 读取并校验 WorldDir/server-icon.png，返回状态响应使用的
// data URI。文件缺失、超过大小上限、不是 PNG 或尺寸不是 64×64 时返回空
// 字符串（状态响应省略 favicon）。状态查询频率很低，这里不做缓存，避免
// 图标更新后必须重启服务器。
type cachedFavicon struct {
	modTime time.Time
	size    int64
	uri     string
}

var (
	faviconCacheMu sync.RWMutex
	faviconCache   = make(map[string]cachedFavicon)
)

func loadServerFavicon(worldDir string) string {
	if worldDir == "" {
		return ""
	}
	path := filepath.Join(worldDir, serverIconFileName)
	linfo, err := os.Lstat(path)
	if err != nil || !linfo.Mode().IsRegular() || linfo.Size() == 0 || linfo.Size() > maxServerIconBytes {
		faviconCacheMu.Lock()
		delete(faviconCache, path)
		faviconCacheMu.Unlock()
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		faviconCacheMu.Lock()
		delete(faviconCache, path)
		faviconCacheMu.Unlock()
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(linfo, info) || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxServerIconBytes {
		faviconCacheMu.Lock()
		delete(faviconCache, path)
		faviconCacheMu.Unlock()
		return ""
	}
	faviconCacheMu.RLock()
	if cached, ok := faviconCache[path]; ok && cached.modTime.Equal(info.ModTime()) && cached.size == info.Size() {
		faviconCacheMu.RUnlock()
		return cached.uri
	}
	faviconCacheMu.RUnlock()

	data, err := io.ReadAll(io.LimitReader(f, maxServerIconBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxServerIconBytes {
		return ""
	}
	// 先只读 IHDR 校验尺寸，避免为超大尺寸 PNG 分配图像内存；再完整解码
	// 一次，确保数据块没有截断/损坏。
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != serverIconSize || config.Height != serverIconSize {
		return ""
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return ""
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	faviconCacheMu.Lock()
	if len(faviconCache) >= 64 {
		clear(faviconCache)
	}
	faviconCache[path] = cachedFavicon{modTime: info.ModTime(), size: info.Size(), uri: uri}
	faviconCacheMu.Unlock()
	return uri
}

func (s *Server) serverIdleHibernateSeconds() int {
	s.msmpSettingsMu.RLock()
	secs := s.config.IdleHibernateSeconds
	s.msmpSettingsMu.RUnlock()
	return secs
}

// statusJSON 把状态响应编码为 JSON。
func (s *Server) statusJSON() ([]byte, error) {
	return encodeStatusJSON(s.buildStatusResponse())
}

func appendJSONString(dst []byte, s string) ([]byte, error) {
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x80 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			safe = false
			break
		}
	}
	if safe {
		dst = append(dst, '"')
		dst = append(dst, s...)
		return append(dst, '"'), nil
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return append(dst, encoded...), nil
}

func marshalStatusJSON(status statusResponse) ([]byte, error) {
	est := 160 + len(status.Version.Name) + len(status.Description.Text) + len(status.Favicon) + len(status.Players.Sample)*80
	out := make([]byte, 0, est)
	out = append(out, `{"version":{"name":`...)
	var err error
	if out, err = appendJSONString(out, status.Version.Name); err != nil {
		return nil, err
	}
	out = append(out, `,"protocol":`...)
	out = strconv.AppendInt(out, int64(status.Version.Protocol), 10)
	out = append(out, `},"players":{"max":`...)
	out = strconv.AppendInt(out, int64(status.Players.Max), 10)
	out = append(out, `,"online":`...)
	out = strconv.AppendInt(out, int64(status.Players.Online), 10)
	if len(status.Players.Sample) > 0 {
		out = append(out, `,"sample":[`...)
		for i, p := range status.Players.Sample {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, `{"name":`...)
			if out, err = appendJSONString(out, p.Name); err != nil {
				return nil, err
			}
			out = append(out, `,"id":`...)
			if out, err = appendJSONString(out, p.ID); err != nil {
				return nil, err
			}
			out = append(out, '}')
		}
		out = append(out, ']')
	}
	out = append(out, `},"description":{"text":`...)
	if out, err = appendJSONString(out, status.Description.Text); err != nil {
		return nil, err
	}
	out = append(out, '}')
	if status.Favicon != "" {
		out = append(out, `,"favicon":`...)
		if out, err = appendJSONString(out, status.Favicon); err != nil {
			return nil, err
		}
	}
	if status.EnforcesSecureChat {
		out = append(out, `,"enforcesSecureChat":true,"previewsChat":`...)
	} else {
		out = append(out, `,"enforcesSecureChat":false,"previewsChat":`...)
	}
	if status.PreviewsChat {
		out = append(out, "true}"...)
	} else {
		out = append(out, "false}"...)
	}
	return out, nil
}

// encodeStatusJSON 编码状态 JSON，并在超过协议帧上限时按“玩家样本 →
// favicon”的顺序丢弃可选信息。版本、人数与 MOTD 必须保留；仅它们就超限时
// 返回错误（调用方放弃本次响应），而不是写出非法长度的数据包。
func encodeStatusJSON(status statusResponse) ([]byte, error) {
	encoded, err := marshalStatusJSON(status)
	if err != nil {
		return nil, fmt.Errorf("编码状态响应：%w", err)
	}
	if len(encoded) <= statusMaxJSONBytes {
		return encoded, nil
	}
	status.Players.Sample = nil
	encoded, err = marshalStatusJSON(status)
	if err != nil {
		return nil, fmt.Errorf("编码状态响应：%w", err)
	}
	if len(encoded) <= statusMaxJSONBytes {
		return encoded, nil
	}
	status.Favicon = ""
	encoded, err = marshalStatusJSON(status)
	if err != nil {
		return nil, fmt.Errorf("编码状态响应：%w", err)
	}
	if len(encoded) > statusMaxJSONBytes {
		return nil, fmt.Errorf("状态响应长度 %d 超过上限 %d", len(encoded), statusMaxJSONBytes)
	}
	return encoded, nil
}

// encodeStatusResponse 编码 Status Response 包（包 ID 0 + JSON 字符串）。
func encodeStatusResponse(status []byte) ([]byte, error) {
	if len(status) > statusMaxJSONBytes {
		return nil, fmt.Errorf("状态响应长度 %d 超过上限 %d", len(status), statusMaxJSONBytes)
	}
	packet := make([]byte, 0, 4+len(status))
	packet = protocol.AppendVarInt(packet, 0)
	packet = protocol.AppendVarInt(packet, int32(len(status)))
	return append(packet, status...), nil
}

const maxStatusRequestPacketBytes = 64

type statusByteReader struct{ r io.Reader }

func (b statusByteReader) ReadByte() (byte, error) {
	var one [1]byte
	if _, err := io.ReadFull(b.r, one[:]); err != nil {
		return 0, err
	}
	return one[0], nil
}

// readStatusPacketLimited 读取长度受限的未压缩状态阶段数据包，防止预认证 2 MiB 分配。
func readStatusPacketLimited(r io.Reader, maxLen int) ([]byte, error) {
	length, err := protocol.ReadVarInt(statusByteReader{r: r})
	if err != nil {
		return nil, err
	}
	if length <= 0 || int(length) > maxLen {
		return nil, fmt.Errorf("status packet length %d out of range [1, %d]", length, maxLen)
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// handleStatus 处理 Status 阶段：Status Request → Status Response →
// Ping Request → Pong Response。握手包中的客户端协议号不参与状态响应：
// 服务器始终返回自身协议号，由客户端据此显示版本不匹配提示。
func (s *Server) handleStatus(conn net.Conn) {
	request, err := readStatusPacketLimited(conn, maxStatusRequestPacketBytes)
	if err != nil {
		return
	}
	requestID, requestSize, err := protocol.DecodeVarInt(request)
	if err != nil || requestID != 0 || requestSize != len(request) {
		return
	}

	status, err := s.statusJSON()
	if err != nil {
		return
	}
	response, err := encodeStatusResponse(status)
	if err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
	if err := protocol.WritePacket(conn, response); err != nil {
		return
	}

	ping, err := readStatusPacketLimited(conn, maxStatusRequestPacketBytes)
	if err != nil {
		return
	}
	pingID, pingIDSize, err := protocol.DecodeVarInt(ping)
	if err != nil || pingID != 1 || len(ping)-pingIDSize != 8 {
		return
	}
	var pong [9]byte
	pong[0] = 1
	copy(pong[1:], ping[pingIDSize:])
	_ = conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
	_ = protocol.WritePacket(conn, pong[:])
}

// rejectUnsupportedProtocol 在登录阶段向协议不匹配的客户端发送原版风格的
// Login Disconnect 提示后断开；状态查询（NextState=1）不走这里，仍正常返回
// 状态响应，由客户端显示“Incompatible version”提示。
func (s *Server) rejectUnsupportedProtocol(conn net.Conn, clientVersion int32) {
	slog.Info("rejecting client with unsupported protocol version",
		"remote", conn.RemoteAddr(), "protocol", clientVersion, "supported", supportedProtocolVersion)
	_ = conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
	_ = protocol.WritePacket(conn, protocol.EncodeLoginDisconnect(statusProtocolMismatchMessage()))
}

const r1803ProtocolMismatchMsg = "Incompatible client! Please use " + minecraftVersion

// statusProtocolMismatchMessage 返回登录阶段协议不匹配提示，文案与原版
// multiplayer.disconnect.incompatible 一致。
func statusProtocolMismatchMessage() string {
	return r1803ProtocolMismatchMsg
}

// DecodeStatusResponse 解析 Status Response 包，返回其中的 JSON 字符串。
func DecodeStatusResponse(packet []byte) (string, error) {
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != 0 {
		return "", fmt.Errorf("invalid status response packet ID")
	}
	length, offset, err := decodeLength(packet, offset)
	if err != nil || length < 0 || int(length) != len(packet)-offset {
		return "", fmt.Errorf("invalid status response string length")
	}
	return string(packet[offset:]), nil
}

func decodeLength(packet []byte, offset int) (int32, int, error) {
	if offset < 0 || offset > len(packet) {
		return 0, offset, fmt.Errorf("invalid status response offset")
	}
	length, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, offset, err
	}
	return length, offset + size, nil
}

func (s *Server) serverMOTD() string {
	s.mu.Lock()
	motd := s.config.MOTD
	s.mu.Unlock()
	return motd
}

func (s *Server) serverMaxPlayers() int {
	s.mu.Lock()
	maxP := s.config.MaxPlayers
	s.mu.Unlock()
	return maxP
}
