//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/md5"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"gmcs/internal/protocol"
)

var (
	r1201ErrRPURLEmpty        = errors.New("resource pack URL must not be empty")
	r1201ErrRPURLInvalid      = errors.New("resource pack URL must use http or https with a valid host")
	r1201ErrRPHashLength      = errors.New("resource pack hash must be a 40-character hex SHA-1")
	r1201ErrRPHashInvalid     = errors.New("resource pack hash must be valid hex")
	r1201ErrRPInvalidPacket   = errors.New("invalid resource pack response packet")
	r1201ErrRPTruncatedPacket = errors.New("truncated resource pack response")
	r1201ErrRPTrailingData    = errors.New("trailing data in resource pack response")
)

// 1.21.11（协议 774）Configuration 阶段的资源包包 ID。
const (
	configPacketIDResourcePackPush                = 0x09 // clientbound
	configServerboundPacketIDResourcePackResponse = 0x06
	configPacketIDDisconnect                      = 0x02 // clientbound
)

const (
	// resourcePackMaxURLBytes 是协议字符串的长度上限（按字节保守校验）。
	resourcePackMaxURLBytes = 32767
	// resourcePackMaxHashLength 是客户端校验用 SHA-1 十六进制摘要的长度。
	resourcePackMaxHashLength = 40
	// resourcePackMaxPromptBytes 是网络 NBT String Tag 的长度上限（u16 前缀）。
	resourcePackMaxPromptBytes = 0xFFFF
	// requiredResourcePackDisconnectKey 与原版强制资源包被拒绝时的踢出消息一致。
	requiredResourcePackDisconnectKey = "multiplayer.requiredTexturePrompt.disconnect"
)

// ResourcePack 是配置阶段推送给客户端的资源包。
type ResourcePack struct {
	// UUID 是资源包标识；零值时按原版回退规则使用 UUID.nameUUIDFromBytes(URL)。
	UUID [16]byte
	// URL 是资源包下载地址。
	URL string
	// Hash 是客户端缓存校验用的 SHA-1 十六进制字符串；空表示不校验。
	Hash string
	// Required 对应推送包的 forced 标志：客户端拒绝时断开连接。
	Required bool
	// Prompt 是下载界面的提示文本；空表示不发送 prompt。
	Prompt string
	// PackMetaJSON 可选提供资源包的 pack.mcmeta 原文；非空时在 SetResourcePack
	// 校验其声明的格式版本兼容 1.21.11 资源包（75.0）。
	PackMetaJSON []byte
}

// ValidateResourcePackMeta 解析并校验 pack.mcmeta 是否兼容 1.21.11 资源包格式（75.0）。
func ValidateResourcePackMeta(raw []byte) (PackMeta, error) {
	meta, err := ParsePackMeta(raw)
	if err != nil {
		return PackMeta{}, fmt.Errorf("invalid resource pack pack.mcmeta: %w", err)
	}
	if !meta.IsCompatibleResourcePack() {
		return meta, fmt.Errorf("resource pack format is incompatible with 1.21.11 (%d.%d)",
			ResourcePackFormatMajor, ResourcePackFormatMinor)
	}
	return meta, nil
}

// resourcePackPush 是预编码的 Resource Pack Push 及协商所需字段。
type resourcePackPush struct {
	packet   []byte
	uuid     [16]byte
	required bool
}

// resourcePackStatus 是 Serverbound Resource Pack 的 Action 枚举序号。
type resourcePackStatus int32

const (
	resourcePackStatusSuccessfullyLoaded resourcePackStatus = iota
	resourcePackStatusDeclined
	resourcePackStatusFailedDownload
	resourcePackStatusAccepted
	resourcePackStatusDownloaded
	resourcePackStatusInvalidURL
	resourcePackStatusFailedReload
	resourcePackStatusDiscarded
)

// resourcePackResponse 是客户端对一次推送的响应。
type resourcePackResponse struct {
	UUID   [16]byte
	Status resourcePackStatus
}

// terminal 报告该状态是否结束一次资源包推送（原版 Action.isTerminal：
// ACCEPTED/DOWNLOADED 只是下载进度，仍需等待终态）。
func (status resourcePackStatus) terminal() bool {
	switch status {
	case resourcePackStatusAccepted, resourcePackStatusDownloaded:
		return false
	default:
		return true
	}
}

// resourcePackDecision 是处理一个客户端响应后的动作。
type resourcePackDecision uint8

const (
	// resourcePackWait 表示继续等待（下载进度或不属于本次推送的 UUID）。
	resourcePackWait resourcePackDecision = iota
	// resourcePackContinue 表示资源包配置完成，可以继续发送 Finish Configuration。
	resourcePackContinue
	// resourcePackDisconnect 表示强制资源包被拒绝，必须断开连接。
	resourcePackDisconnect
)

// resourcePackPending 跟踪一次已推送资源包的响应。
type resourcePackPending struct {
	uuid     [16]byte
	required bool
}

// handle 把响应映射为等待/继续/断开：只接受本次推送 UUID 的响应；
// ACCEPTED/DOWNLOADED 继续等待；仅 REQUIRED 包被 DECLINED 时断开
// （与原版 ServerCommonPacketListenerImpl 一致，其余失败状态继续配置）。
func (p resourcePackPending) handle(response resourcePackResponse) resourcePackDecision {
	if response.UUID != p.uuid {
		return resourcePackWait
	}
	if !response.Status.terminal() {
		return resourcePackWait
	}
	if response.Status == resourcePackStatusDeclined && p.required {
		return resourcePackDisconnect
	}
	return resourcePackContinue
}

// defaultResourcePackUUID 复刻原版 DedicatedServerProperties 在缺省
// resource-pack-id 时的 Java UUID.nameUUIDFromBytes(URL.getBytes(UTF_8))。
func defaultResourcePackUUID(url string) [16]byte {
	sum := md5.Sum([]byte(url))
	sum[6] = (sum[6] & 0x0f) | 0x30
	sum[8] = (sum[8] & 0x3f) | 0x80
	return sum
}

// SetResourcePack 设置配置阶段推送给客户端的资源包；传 nil 关闭推送。
// 资源包在客户端加入的配置阶段发送一次，已有会话不受影响。
func (s *Server) SetResourcePack(pack *ResourcePack) error {
	if pack == nil {
		s.resourcePack.Store(nil)
		return nil
	}
	if pack.URL == "" {
		return r1201ErrRPURLEmpty
	}
	if len(pack.URL) > resourcePackMaxURLBytes {
		return fmt.Errorf("resource pack URL exceeds %d bytes", resourcePackMaxURLBytes)
	}
	parsedURL, err := url.Parse(pack.URL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return r1201ErrRPURLInvalid
	}
	if parsedURL.User != nil {
		return fmt.Errorf("resource pack URL must not contain credentials")
	}
	if hasControlChar(pack.URL) {
		return fmt.Errorf("resource pack URL must not contain control characters")
	}
	if len(pack.Hash) > resourcePackMaxHashLength {
		return fmt.Errorf("resource pack hash exceeds %d characters", resourcePackMaxHashLength)
	}
	if pack.Hash != "" {
		if len(pack.Hash) != 40 {
			return r1201ErrRPHashLength
		}
		for i := 0; i < 40; i++ {
			if !r1903RPHexTable[pack.Hash[i]] {
				return r1201ErrRPHashInvalid
			}
		}
	}
	if len(pack.Prompt) > resourcePackMaxPromptBytes {
		return fmt.Errorf("resource pack prompt exceeds %d bytes", resourcePackMaxPromptBytes)
	}
	if hasControlChar(pack.Prompt) {
		return fmt.Errorf("resource pack prompt must not contain control characters")
	}
	if len(pack.PackMetaJSON) > 0 {
		if _, err := ValidateResourcePackMeta(pack.PackMetaJSON); err != nil {
			return err
		}
	}
	uuid := pack.UUID
	if uuid == ([16]byte{}) {
		uuid = defaultResourcePackUUID(pack.URL)
	}
	s.resourcePack.Store(&resourcePackPush{
		packet:   encodeResourcePackPush(uuid, pack.URL, pack.Hash, pack.Required, pack.Prompt),
		uuid:     uuid,
		required: pack.Required,
	})
	return nil
}

// encodeResourcePackPush 编码配置阶段的 Resource Pack Push。
// 字段顺序：UUID、URL、Hash、required、Optional prompt（bool + 网络 NBT 文本组件）。
func encodeResourcePackPush(uuid [16]byte, url, hash string, required bool, prompt string) []byte {
	capHint := 1 + 16 + 5 + len(url) + 5 + len(hash) + 2
	if prompt != "" {
		capHint += 3 + len(prompt)
	}
	packet := make([]byte, 0, capHint)
	packet = protocol.AppendVarInt(packet, configPacketIDResourcePackPush)
	packet = append(packet, uuid[:]...)
	packet = protocol.AppendString(packet, url)
	packet = protocol.AppendString(packet, hash)
	packet = protocol.AppendBool(packet, required)
	if prompt == "" {
		return protocol.AppendBool(packet, false)
	}
	packet = protocol.AppendBool(packet, true)
	return protocol.AppendNBTString(packet, prompt)
}

// parseResourcePackResponse 解析 Serverbound Resource Pack。
func parseResourcePackResponse(packet []byte) (resourcePackResponse, error) {
	var response resourcePackResponse
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != configServerboundPacketIDResourcePackResponse {
		return response, r1201ErrRPInvalidPacket
	}
	if len(packet)-offset < 17 {
		return response, r1201ErrRPTruncatedPacket
	}
	copy(response.UUID[:], packet[offset:offset+16])
	offset += 16
	status, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return response, fmt.Errorf("read resource pack status: %w", err)
	}
	offset += size
	if status < int32(resourcePackStatusSuccessfullyLoaded) || status > int32(resourcePackStatusDiscarded) {
		return response, fmt.Errorf("invalid resource pack status %d", status)
	}
	if offset != len(packet) {
		return response, r1201ErrRPTrailingData
	}
	response.Status = resourcePackStatus(status)
	return response, nil
}

var (
	cachedReqRPDisconnectOnce sync.Once
	cachedReqRPDisconnectPkt  []byte
)

// encodeConfigurationDisconnectTranslatable 编码配置阶段的踢出包。
// 与原版一致使用翻译键，由客户端按本地语言显示原因。
func encodeConfigurationDisconnectTranslatable(key string) []byte {
	if key == requiredResourcePackDisconnectKey {
		cachedReqRPDisconnectOnce.Do(func() {
			packet := make([]byte, 0, 16+len(key))
			packet = protocol.AppendVarInt(packet, configPacketIDDisconnect)
			cachedReqRPDisconnectPkt = protocol.AppendNBTTranslatable(packet, key)
		})
		return cachedReqRPDisconnectPkt
	}
	packet := make([]byte, 0, 16+len(key))
	packet = protocol.AppendVarInt(packet, configPacketIDDisconnect)
	return protocol.AppendNBTTranslatable(packet, key)
}

var r1903RPHexTable = [256]bool{
	'0': true, '1': true, '2': true, '3': true, '4': true,
	'5': true, '6': true, '7': true, '8': true, '9': true,
	'a': true, 'b': true, 'c': true, 'd': true, 'e': true, 'f': true,
	'A': true, 'B': true, 'C': true, 'D': true, 'E': true, 'F': true,
}

func hasControlChar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}
