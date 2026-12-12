//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "fmt"

// 本文件补 1.21.11（协议 774）serverbound/网络协议残差：
//
//   - Bundle Item Selected（Play 0x02）
//   - Chat Ack / Acknowledge Message（Play 0x05）
//   - Custom Payload / Plugin Message（Configuration 0x02、Play 0x15）
//   - Ping Request（Play 0x25）与对应的 Clientbound Pong Response（0x3C）
//   - Player Abilities（Play 0x27）
//
// 包 ID 取自 1.21.11 官方数据生成器报告 packets.json 的
// configuration.serverbound / play.serverbound（与 gmcs 现有包 ID 表一致）。
// 字段布局与语义来自 1.21.11 服务端反编译：
// ServerboundSelectBundleItemPacket、ServerboundChatAckPacket、
// ServerboundCustomPayloadPacket / BrandPayload、ServerboundPingRequestPacket、
// ServerboundPlayerAbilitiesPacket 及对应 handle* 方法。

const (
	// ConfigServerboundPacketIDPluginMessage 是配置阶段的 Custom Payload（0x02）。
	ConfigServerboundPacketIDPluginMessage = 0x02
	// PlayServerboundPacketIDBundleItemSelected 是收纳袋条目选择（0x02）。
	PlayServerboundPacketIDBundleItemSelected = 0x02
	// PlayServerboundPacketIDChatAck 是聊天消息确认（0x05）。
	PlayServerboundPacketIDChatAck = 0x05
	// PlayServerboundPacketIDCustomPayload 是 Play 阶段的 Custom Payload（0x15）。
	PlayServerboundPacketIDCustomPayload = 0x15
	// PlayServerboundPacketIDPingRequest 是 Ping Request（0x25）。
	PlayServerboundPacketIDPingRequest = 0x25
	// PlayServerboundPacketIDPlayerAbilities 是 Serverbound Player Abilities（0x27）。
	PlayServerboundPacketIDPlayerAbilities = 0x27

	// PlayPacketIDPongResponse 是 Ping Request 的响应（clientbound 0x3C）。
	PlayPacketIDPongResponse = 0x3C
)

// MaxCustomPayloadSize 是 Custom Payload 字节负载上限。原版
// ServerboundCustomPayloadPacket 的 MAX_PAYLOAD_SIZE = Short.MAX_VALUE。
const MaxCustomPayloadSize = 32767

// CustomPayload 是 Custom Payload（Plugin Message）包的解析结果。
//
// Data 直接引用输入 packet 的子切片，调用方不得在数据包缓冲区复用后保留它；
// 需要跨调用保存时必须自行复制。brand 字符串由 ParseClientBrand 转成 string
// 时已经复制。
type CustomPayload struct {
	// Channel 是 Identifier 通道名（例如 minecraft:brand）。
	Channel string
	// Data 是通道负载（不含通道名）。
	Data []byte
}

// ParseCustomPayload 解析配置阶段或 Play 阶段的 Custom Payload 包：
// Identifier 通道 + 剩余字节负载。通道名按原版 Identifier 语法校验，
// 负载上限 MaxCustomPayloadSize。两个阶段只差包 ID。
func ParseCustomPayload(packet []byte) (CustomPayload, error) {
	var payload CustomPayload
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil ||
		(packetID != ConfigServerboundPacketIDPluginMessage && packetID != PlayServerboundPacketIDCustomPayload) {
		return payload, fmt.Errorf("invalid custom payload packet")
	}
	if payload.Channel, offset, err = readStringAt(packet, offset); err != nil {
		return payload, fmt.Errorf("custom payload channel: %w", err)
	}
	if len(payload.Channel) > MaxIdentifierLength || !ValidIdentifier(payload.Channel) {
		return payload, fmt.Errorf("invalid custom payload channel %q", payload.Channel)
	}
	if len(packet)-offset > MaxCustomPayloadSize {
		return payload, fmt.Errorf("custom payload too large: %d bytes", len(packet)-offset)
	}
	payload.Data = packet[offset:]
	return payload, nil
}

// ParseClientBrand 解析 minecraft:brand 通道的负载：单个协议字符串。
// 原版 BrandPayload 使用 FriendlyByteBuf.readUtf(32767) 读取品牌名，
// 因此尾部不允许有多余字节。
func ParseClientBrand(data []byte) (string, error) {
	brand, offset, err := readStringAt(data, 0)
	if err != nil {
		return "", fmt.Errorf("client brand: %w", err)
	}
	if offset != len(data) {
		return "", fmt.Errorf("client brand has %d trailing bytes", len(data)-offset)
	}
	return brand, nil
}

// ParseChatAck 解析 Chat Ack（Acknowledge Message）包：单个 VarInt 偏移。
// 偏移范围由聊天确认窗口校验器判断（原版 LastSeenMessagesValidator.applyOffset），
// 协议层只负责读出完整的 int 值。
func ParseChatAck(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDChatAck {
		return 0, fmt.Errorf("invalid chat ack packet")
	}
	value, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, fmt.Errorf("chat ack offset: %w", err)
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("chat ack has %d trailing bytes", len(packet)-offset)
	}
	return value, nil
}

// ParseSelectBundleItem 解析 Bundle Item Selected 包：窗口槽位 ID 与
// bundle_contents 列表下标两个 VarInt。原版构造器同样只读取两个 VarInt，
// 下标合法性由容器菜单的 setSelectedBundleItemIndex 结算。
func ParseSelectBundleItem(packet []byte) (slot, index int32, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDBundleItemSelected {
		return 0, 0, fmt.Errorf("invalid select bundle item packet")
	}
	if slot, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, fmt.Errorf("bundle slot: %w", err)
	}
	if index, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, fmt.Errorf("bundle item index: %w", err)
	}
	if offset != len(packet) {
		return 0, 0, fmt.Errorf("select bundle item has %d trailing bytes", len(packet)-offset)
	}
	return slot, index, nil
}

// ParsePingRequest 解析 Ping Request 包：单个 int64 时间戳，服务端必须把
// 同一个值放进 Pong Response 原样回送（原版 handlePingRequest）。
func ParsePingRequest(packet []byte) (int64, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPingRequest {
		return 0, fmt.Errorf("invalid ping request packet")
	}
	value, offset, err := DecodeInt64(packet, offset)
	if err != nil {
		return 0, fmt.Errorf("ping request value: %w", err)
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("ping request has %d trailing bytes", len(packet)-offset)
	}
	return value, nil
}

// EncodePongResponse 编码 Clientbound Pong Response：int64 原样回声。
func EncodePongResponse(value int64) []byte {
	packet := AppendVarInt(nil, int32(PlayPacketIDPongResponse))
	return AppendInt64(packet, value)
}

// ParsePlayerAbilities 解析 Serverbound Player Abilities：唯一的 flags 字节。
// 原版 ServerboundPlayerAbilitiesPacket 只定义 FLAG_FLYING = 0x02，其余位
// 读入后丢弃；服务端按 flying && mayfly 结算（见 ServerGamePacketListenerImpl
// .handlePlayerAbilities）。
func ParsePlayerAbilities(packet []byte) (flying bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerAbilities {
		return false, fmt.Errorf("invalid player abilities packet")
	}
	if len(packet) <= offset {
		return false, fmt.Errorf("player abilities missing flags")
	}
	flying = packet[offset]&0x02 != 0
	offset++
	if offset != len(packet) {
		return false, fmt.Errorf("player abilities has %d trailing bytes", len(packet)-offset)
	}
	return flying, nil
}
