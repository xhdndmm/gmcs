//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"sync"
)

// 1.21.11（协议 774）登录阶段插件通道包 ID 与 Velocity Modern Forwarding 常量。
const (
	// LoginPacketIDCustomQuery 是 Login Plugin Request（clientbound，官方名 custom_query）。
	LoginPacketIDCustomQuery = 0x04
	// LoginServerboundPacketIDCustomQueryAnswer 是 Login Plugin Response（serverbound，官方名 custom_query_answer）。
	LoginServerboundPacketIDCustomQueryAnswer = 0x02

	// VelocityForwardingChannel 是 Velocity 现代转发通道标识符。
	VelocityForwardingChannel = "velocity:player_info"
	// VelocityForwardingMinVersion / MaxVersion 为支持的现代转发协议版本范围（v1–v4）。
	VelocityForwardingMinVersion = 1
	VelocityForwardingMaxVersion = 4
)

// LoginPluginResponse 表示客户端/代理对 Login Plugin Request 的响应。
type LoginPluginResponse struct {
	MessageID  int32
	Successful bool
	Data       []byte
}

// VelocityPlayerInfo 表示经过 HMAC-SHA256 校验后的 Velocity 玩家转发信息。
type VelocityPlayerInfo struct {
	Version    int32
	Address    string
	UUID       [16]byte
	Name       string
	Properties []GameProfileProperty
}

var r1801SHA256Pool = sync.Pool{
	New: func() any { return sha256.New() },
}

func r1801VelocityHMACSHA256(secret string, body []byte, out *[sha256.Size]byte) {
	var key [sha256.BlockSize]byte
	h := r1801SHA256Pool.Get().(hash.Hash)
	if len(secret) > sha256.BlockSize {
		h.Reset()
		_, _ = io.WriteString(h, secret)
		sum := h.Sum(out[:0])
		copy(key[:], sum)
	} else {
		copy(key[:], secret)
	}
	var pad [sha256.BlockSize]byte
	for i, b := range key {
		pad[i] = b ^ 0x36
	}
	h.Reset()
	_, _ = h.Write(pad[:])
	_, _ = h.Write(body)
	var innerSum [sha256.Size]byte
	h.Sum(innerSum[:0])

	for i, b := range key {
		pad[i] = b ^ 0x5c
	}
	h.Reset()
	_, _ = h.Write(pad[:])
	_, _ = h.Write(innerSum[:])
	h.Sum(out[:0])
	h.Reset()
	r1801SHA256Pool.Put(h)
}

// EncodeLoginPluginRequest 编码 Login Plugin Request（0x04）数据包。
func EncodeLoginPluginRequest(messageID int32, channel string, data []byte) []byte {
	size := 1 + varIntLen(messageID) + varIntLen(int32(len(channel))) + len(channel) + len(data)
	packet := make([]byte, size)
	packet[0] = LoginPacketIDCustomQuery
	pos := r1801PutVarInt(packet, 1, messageID)
	pos = r1801PutString(packet, pos, channel)
	copy(packet[pos:], data)
	return packet
}

// ParseLoginPluginResponse 解析 Login Plugin Response（0x02）数据包。
func ParseLoginPluginResponse(packet []byte) (LoginPluginResponse, error) {
	var resp LoginPluginResponse
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != LoginServerboundPacketIDCustomQueryAnswer {
		return resp, fmt.Errorf("invalid login plugin response packet id")
	}
	msgID, size, err := DecodeVarInt(packet[offset:])
	if err != nil {
		return resp, fmt.Errorf("read login plugin response message id: %w", err)
	}
	offset += size
	if offset >= len(packet) {
		return resp, fmt.Errorf("truncated login plugin response")
	}
	switch packet[offset] {
	case 0x00:
		resp.Successful = false
		if offset+1 != len(packet) {
			return resp, fmt.Errorf("unexpected trailing bytes in unsuccessful login plugin response")
		}
	case 0x01:
		payloadLen := len(packet) - (offset + 1)
		if payloadLen > 1<<20 {
			return resp, fmt.Errorf("login plugin response payload too large")
		}
		resp.Successful = true
		if payloadLen > 0 {
			data := make([]byte, payloadLen)
			copy(data, packet[offset+1:])
			resp.Data = data
		}
	default:
		return resp, fmt.Errorf("invalid login plugin response boolean %d", packet[offset])
	}
	resp.MessageID = msgID
	return resp, nil
}

// MarshalVelocityPlayerInfo 按 Velocity Modern Forwarding 格式编码并签名载荷。
func MarshalVelocityPlayerInfo(info VelocityPlayerInfo, secret string) []byte {
	version := info.Version
	if version == 0 {
		version = VelocityForwardingMinVersion
	}
	bodyLen := varIntLen(version) +
		varIntLen(int32(len(info.Address))) + len(info.Address) +
		len(info.UUID) +
		varIntLen(int32(len(info.Name))) + len(info.Name) +
		varIntLen(int32(len(info.Properties)))
	for i := range info.Properties {
		prop := &info.Properties[i]
		bodyLen += varIntLen(int32(len(prop.Name))) + len(prop.Name)
		bodyLen += varIntLen(int32(len(prop.Value))) + len(prop.Value)
		bodyLen++
		if prop.Signed {
			bodyLen += varIntLen(int32(len(prop.Signature))) + len(prop.Signature)
		}
	}
	out := make([]byte, sha256.Size+bodyLen)
	pos := r1801PutVarInt(out, sha256.Size, version)
	pos = r1801PutString(out, pos, info.Address)
	pos += copy(out[pos:], info.UUID[:])
	pos = r1801PutString(out, pos, info.Name)
	pos = r1801PutVarInt(out, pos, int32(len(info.Properties)))
	for i := range info.Properties {
		prop := &info.Properties[i]
		pos = r1801PutString(out, pos, prop.Name)
		pos = r1801PutString(out, pos, prop.Value)
		if prop.Signed {
			out[pos] = 0x01
			pos++
			pos = r1801PutString(out, pos, prop.Signature)
		} else {
			out[pos] = 0x00
			pos++
		}
	}
	var sigBuf [sha256.Size]byte
	r1801VelocityHMACSHA256(secret, out[sha256.Size:], &sigBuf)
	copy(out[:sha256.Size], sigBuf[:])
	return out
}

// ParseVelocityPlayerInfo 校验 HMAC-SHA256 签名并解析 Velocity Modern Forwarding 载荷。
// 兼容 v1–v4（v2+ 末尾可选公钥字段允许安全忽略）。
func ParseVelocityPlayerInfo(payload []byte, secret string) (VelocityPlayerInfo, error) {
	var info VelocityPlayerInfo
	if secret == "" {
		return info, fmt.Errorf("velocity forwarding secret is empty")
	}
	if len(payload) <= sha256.Size {
		return info, fmt.Errorf("velocity forwarding payload too short (%d bytes)", len(payload))
	}
	gotSig := payload[:sha256.Size]
	body := payload[sha256.Size:]
	var expected [sha256.Size]byte
	r1801VelocityHMACSHA256(secret, body, &expected)
	if !hmac.Equal(gotSig, expected[:]) {
		return info, fmt.Errorf("velocity forwarding HMAC-SHA256 verification failed")
	}

	offset := 0
	version, size, err := DecodeVarInt(body[offset:])
	if err != nil {
		return info, fmt.Errorf("read velocity forwarding version: %w", err)
	}
	offset += size
	if version < VelocityForwardingMinVersion || version > VelocityForwardingMaxVersion {
		return info, fmt.Errorf("unsupported velocity forwarding version %d", version)
	}
	info.Version = version

	address, offset, err := readStringAt(body, offset)
	if err != nil {
		return info, fmt.Errorf("read velocity forwarded address: %w", err)
	}
	info.Address = address

	if len(body)-offset < len(info.UUID) {
		return info, fmt.Errorf("truncated velocity forwarded UUID")
	}
	copy(info.UUID[:], body[offset:offset+len(info.UUID)])
	offset += len(info.UUID)

	name, offset, err := readStringAt(body, offset)
	if err != nil {
		return info, fmt.Errorf("read velocity forwarded username: %w", err)
	}
	info.Name = name

	propCount, size, err := DecodeVarInt(body[offset:])
	if err != nil {
		return info, fmt.Errorf("read velocity property count: %w", err)
	}
	offset += size
	if propCount < 0 || propCount > 64 {
		return info, fmt.Errorf("invalid velocity property count %d", propCount)
	}
	if propCount > 0 {
		info.Properties = make([]GameProfileProperty, 0, propCount)
		for i := int32(0); i < propCount; i++ {
			propName, next, err := readStringAt(body, offset)
			if err != nil {
				return info, fmt.Errorf("read velocity property name: %w", err)
			}
			offset = next
			propVal, next, err := readStringAt(body, offset)
			if err != nil {
				return info, fmt.Errorf("read velocity property value: %w", err)
			}
			offset = next
			if offset >= len(body) {
				return info, fmt.Errorf("truncated velocity property signature flag")
			}
			var prop GameProfileProperty
			prop.Name = propName
			prop.Value = propVal
			switch body[offset] {
			case 0x00:
				offset++
			case 0x01:
				offset++
				sig, next, err := readStringAt(body, offset)
				if err != nil {
					return info, fmt.Errorf("read velocity property signature: %w", err)
				}
				offset = next
				prop.Signed = true
				prop.Signature = sig
			default:
				return info, fmt.Errorf("invalid velocity property signature flag %d", body[offset])
			}
			info.Properties = append(info.Properties, prop)
		}
	}
	return info, nil
}
