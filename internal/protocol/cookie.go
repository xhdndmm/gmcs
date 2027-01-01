//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"fmt"
	"strings"
)

// 1.21.11（协议 774）Cookie Request / Cookie Response 的包 ID。
//
// 官方类：ClientboundCookieRequestPacket（clientbound）与
// ServerboundCookieResponsePacket（serverbound）。配置阶段与 Play 阶段
// 复用同一套字段布局，仅包 ID 不同；两个阶段都可能发送 Cookie Request。
const (
	// ConfigPacketIDCookieRequest 是配置阶段的 Cookie Request（clientbound）。
	ConfigPacketIDCookieRequest = 0x00
	// PlayPacketIDCookieRequest 是 Play 阶段的 Cookie Request（clientbound）。
	PlayPacketIDCookieRequest = 0x15
	// ConfigServerboundPacketIDCookieResponse 是配置阶段的 Cookie Response（serverbound）。
	ConfigServerboundPacketIDCookieResponse = 0x01
	// PlayServerboundPacketIDCookieResponse 是 Play 阶段的 Cookie Response（serverbound）。
	PlayServerboundPacketIDCookieResponse = 0x14
)

const (
	// MaxIdentifierLength 是原版 Identifier 字符串的字符上限（FriendlyByteBuf.readUtf
	// 对资源位置使用 32767）。
	MaxIdentifierLength = 32767
	// MaxCookiePayloadSize 是 Cookie 负载的字节上限（原版 5120）。
	MaxCookiePayloadSize = 5120
)

// ValidIdentifier 报告 value 是否符合原版 Identifier（资源位置）语法：
// 省略命名空间时按 minecraft 处理；命名空间只允许 [a-z0-9._-]，
// 路径只允许 [a-z0-9/._-] 且不能为空。Identifier.STREAM_CODEC 读取的
// 是带 VarInt 长度前缀的协议字符串，因此这里同时限制长度。
func ValidIdentifier(value string) bool {
	if value == "" || len(value) > MaxIdentifierLength {
		return false
	}
	namespace, path := "minecraft", value
	if index := strings.IndexByte(value, ':'); index >= 0 {
		namespace, path = value[:index], value[index+1:]
	}
	if namespace == "" || path == "" {
		return false
	}
	for i := 0; i < len(namespace); i++ {
		if !validIdentifierNamespaceByte(namespace[i]) {
			return false
		}
	}
	for i := 0; i < len(path); i++ {
		if !validIdentifierPathByte(path[i]) {
			return false
		}
	}
	return true
}

func validIdentifierNamespaceByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

func validIdentifierPathByte(c byte) bool {
	return validIdentifierNamespaceByte(c) || c == '/'
}

// EncodeCookieRequest 编码 Play 阶段的 Cookie Request 包：
// 单个 Identifier（key）。客户端收到后应以 Cookie Response 返回同名 cookie。
func EncodeCookieRequest(key string) []byte {
	return encodeCookieRequest(PlayPacketIDCookieRequest, key)
}

// EncodeConfigurationCookieRequest 编码配置阶段的 Cookie Request 包。
// 字段布局与 Play 阶段相同，仅包 ID 不同。
func EncodeConfigurationCookieRequest(key string) []byte {
	return encodeCookieRequest(ConfigPacketIDCookieRequest, key)
}

func encodeCookieRequest(packetID int32, key string) []byte {
	size := varIntLen(packetID) + varIntLen(int32(len(key))) + len(key)
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, packetID)
	return AppendString(packet, key)
}

// CookieResponse 是 Cookie Response（serverbound）的解析结果。
//
// HasPayload 区分“没有 cookie”（客户端返回 null）与“负载为空字节数组”：
// 原版负载使用 Prefixed Optional<byte[]>（bool + VarInt 长度 + 字节）。
type CookieResponse struct {
	Key        string
	Payload    []byte
	HasPayload bool
}

// ParseCookieResponse 解析配置阶段或 Play 阶段的 Cookie Response 包：
// key（Identifier）、optional payload（bool，true 时 VarInt 长度 + 字节，
// 长度上限 5120）。尾部多余字节视为格式错误。
func ParseCookieResponse(packet []byte) (CookieResponse, error) {
	var response CookieResponse
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil ||
		(packetID != ConfigServerboundPacketIDCookieResponse && packetID != PlayServerboundPacketIDCookieResponse) {
		return response, fmt.Errorf("invalid cookie response packet")
	}
	if response.Key, offset, err = readStringAt(packet, offset); err != nil {
		return response, fmt.Errorf("cookie response key: %w", err)
	}
	if !ValidIdentifier(response.Key) {
		return response, fmt.Errorf("invalid cookie key %q", response.Key)
	}
	if offset >= len(packet) {
		return response, fmt.Errorf("cookie response missing payload flag")
	}
	switch packet[offset] {
	case 0:
		offset++
	case 1:
		offset++
		length, next, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return response, fmt.Errorf("cookie response payload length: %w", err)
		}
		if length < 0 || length > MaxCookiePayloadSize {
			return response, fmt.Errorf("invalid cookie payload length %d", length)
		}
		offset = next
		if len(packet)-offset < int(length) {
			return response, fmt.Errorf("truncated cookie payload: %d bytes, want %d", len(packet)-offset, length)
		}
		response.HasPayload = true
		if length > 0 {
			response.Payload = make([]byte, int(length))
			copy(response.Payload, packet[offset:offset+int(length)])
		}
		offset += int(length)
	default:
		return response, fmt.Errorf("invalid cookie payload flag %#x", packet[offset])
	}
	if offset != len(packet) {
		return response, fmt.Errorf("cookie response packet has %d trailing bytes", len(packet)-offset)
	}
	return response, nil
}
