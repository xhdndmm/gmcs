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
//   - Set Player Movement Flags / Status Only（Play 0x20）
//   - Spectate / Teleport to Entity（Play 0x3D）
//   - 带签名 Chat Command 的确认窗口（Play 0x07）
//
// 包 ID 取自 1.21.11 官方数据生成器报告 packets.json 的
// configuration.serverbound / play.serverbound（与 gmcs 现有包 ID 表一致）。
// 字段布局与语义来自 1.21.11 服务端反编译：
// ServerboundSelectBundleItemPacket、ServerboundChatAckPacket、
// ServerboundCustomPayloadPacket / BrandPayload、ServerboundPingRequestPacket、
// ServerboundPlayerAbilitiesPacket、ServerboundMovePlayerPacket$StatusOnly、
// ServerboundTeleportToEntityPacket、ServerboundChatCommandSignedPacket
// （ArgumentSignatures + LastSeenMessages$Update）及对应 handle* 方法。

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
	// PlayServerboundPacketIDSpectate 是 Spectate（原版
	// ServerboundTeleportToEntityPacket，Play 0x3D）。
	PlayServerboundPacketIDSpectate = 0x3D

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
	if len(brand) > MaxCustomPayloadSize {
		return "", fmt.Errorf("client brand too long: %d bytes", len(brand))
	}
	return brand, nil
}

// ParseChatAck 解析 Chat Ack（Acknowledge Message）包：单个 VarInt 偏移。
// 偏移范围由聊天确认窗口校验器判断（原版 LastSeenMessagesValidator.applyOffset），
// 协议层只负责读出完整的 int 值。
func ParseChatAck(packet []byte) (int32, error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDChatAck && packet[1] < 0x80 {
		return int32(packet[1]), nil
	}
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
	if len(packet) == 3 && packet[0] == PlayServerboundPacketIDBundleItemSelected && packet[1] < 0x80 && packet[2] < 0x80 {
		return int32(packet[1]), int32(packet[2]), nil
	}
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
	if len(packet) == 9 && packet[0] == PlayServerboundPacketIDPingRequest {
		v, _, _ := DecodeInt64(packet, 1)
		return v, nil
	}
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
	u := uint64(value)
	return []byte{
		PlayPacketIDPongResponse,
		byte(u >> 56), byte(u >> 48), byte(u >> 40), byte(u >> 32),
		byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u),
	}
}

// ParsePlayerAbilities 解析 Serverbound Player Abilities：唯一的 flags 字节。
// 原版 ServerboundPlayerAbilitiesPacket 只定义 FLAG_FLYING = 0x02，其余位
// 读入后丢弃；服务端按 flying && mayfly 结算（见 ServerGamePacketListenerImpl
// .handlePlayerAbilities）。
func ParsePlayerAbilities(packet []byte) (flying bool, err error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDPlayerAbilities {
		return packet[1]&0x02 != 0, nil
	}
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

// PlayerMovementFlags 是 1.21.11 移动包末尾 flags 字节的位定义。
// 原版 ServerboundMovePlayerPacket.MovementFlags 是 u8 bitflags：
// bit0 = onGround，bit1 = hasHorizontalCollision；0x1D–0x1F 与 0x20 共用同一布局。
type PlayerMovementFlags struct {
	// OnGround 对应原版 MovementFlags.onGround。
	OnGround bool
	// HorizontalCollision 对应原版 MovementFlags.hasHorizontalCollision。
	HorizontalCollision bool
}

// ParsePlayerMovementFlags 解析 Set Player Movement Flags / Status Only（0x20）。
// 该包只含一个 flags 字节：原版 ServerboundMovePlayerPacket$StatusOnly 在玩家
// 没有位移/转向但仍需更新着地或水平碰撞状态时发送，服务端
// handleMovePlayer 把它写入 ServerPlayer（Entity.setOnGroundWithMovement）。
func ParsePlayerMovementFlags(packet []byte) (PlayerMovementFlags, error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDPlayerMovementFlags {
		raw := packet[1]
		return PlayerMovementFlags{
			OnGround:            raw&0x01 != 0,
			HorizontalCollision: raw&0x02 != 0,
		}, nil
	}
	var flags PlayerMovementFlags
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerMovementFlags {
		return flags, fmt.Errorf("invalid player movement flags packet")
	}
	if len(packet)-offset != 1 {
		return flags, fmt.Errorf("player movement flags payload size %d, want 1", len(packet)-offset)
	}
	raw := packet[offset]
	flags.OnGround = raw&0x01 != 0
	flags.HorizontalCollision = raw&0x02 != 0
	return flags, nil
}

// ParseSpectate 解析 Spectate（原版 ServerboundTeleportToEntityPacket，0x3D）：
// 目标实体的 UUID。原版 handleTeleportToEntityPacket 只在玩家处于旁观模式时
// 按 UUID 在已加载实体中查找目标并传送，找不到则静默忽略。
func ParseSpectate(packet []byte) (target [16]byte, err error) {
	if len(packet) == 17 && packet[0] == PlayServerboundPacketIDSpectate {
		copy(target[:], packet[1:17])
		return target, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSpectate {
		return target, fmt.Errorf("invalid spectate packet")
	}
	if len(packet)-offset != 16 {
		return target, fmt.Errorf("spectate target size %d, want 16", len(packet)-offset)
	}
	copy(target[:], packet[offset:])
	return target, nil
}

// MaxSignedChatCommandArgumentSignatures 是原版 ArgumentSignatures 解码时的
// 列表上限；每个参数签名固定 256 字节。
const MaxSignedChatCommandArgumentSignatures = 8

// signedChatCommandArgumentNameBytes 是参数名长度上限的字节近似值：
// 原版 ArgumentSignatures.Entry 使用 readUtf(16)（16 个 UTF-16 code unit），
// 这里按每 code unit 最多 4 字节的上界拒绝明显超长的名称，避免无界分配。
const signedChatCommandArgumentNameBytes = 16 * 4

// SignedChatCommandArgument 是带签名命令的一个参数签名。
type SignedChatCommandArgument struct {
	// Name 是 Brigadier 参数名（原版 readUtf(16)）。
	Name string
	// Signature 是 256 字节参数签名（MessageSignature）。
	Signature []byte
}

// SignedChatCommand 是 Serverbound Chat Command Signed（0x07）的解析结果。
// 布局对照 1.21.11 ServerboundChatCommandSignedPacket：
//
//	String command、Instant timestamp（i64）、long salt、
//	ArgumentSignatures（VarInt count + 每个 name/256 字节签名）、
//	LastSeenMessages.Update（VarInt offset + 3 字节 acknowledged + i8 checksum）。
type SignedChatCommand struct {
	// Command 是命令文本（与无签名变体一致，客户端通常保留前导 '/'）。
	Command string
	// Timestamp 是 Unix 毫秒时间戳。
	Timestamp int64
	// Salt 是签名盐。
	Salt int64
	// ArgumentSignatures 是客户端为命令参数提交的签名。
	ArgumentSignatures []SignedChatCommandArgument
	// LastSeenOffset 是消息确认窗口偏移（原版 LastSeenMessages.Update.offset）。
	LastSeenOffset int32
	// LastSeenAcknowledged 是 3 字节确认位图（小端位序）。
	LastSeenAcknowledged [3]byte
	// LastSeenChecksum 是确认窗口校验和（原版 Update.checksum）。
	LastSeenChecksum uint8
}

// ParseSignedChatCommand 解析带签名的 Chat Command（0x07）。
//
// 完整读出命令文本、时间戳、盐、参数签名列表与 LastSeenMessages.Update，
// 供上层落地确认窗口并逐项校验命令参数签名。
// 命令文本上限与无签名变体一致（maxChatCommandLength）。
func ParseSignedChatCommand(packet []byte) (SignedChatCommand, error) {
	var command SignedChatCommand
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDChatCommandSigned {
		return command, fmt.Errorf("invalid signed chat command packet")
	}
	if command.Command, offset, err = readStringAt(packet, offset); err != nil {
		return command, fmt.Errorf("signed chat command text: %w", err)
	}
	if len(command.Command) == 0 || len(command.Command) > maxChatCommandLength {
		return command, fmt.Errorf("signed chat command length %d out of range", len(command.Command))
	}
	if command.Timestamp, offset, err = DecodeInt64(packet, offset); err != nil {
		return command, fmt.Errorf("signed chat command timestamp: %w", err)
	}
	if command.Salt, offset, err = DecodeInt64(packet, offset); err != nil {
		return command, fmt.Errorf("signed chat command salt: %w", err)
	}
	count, after, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return command, fmt.Errorf("signed chat command signature count: %w", err)
	}
	offset = after
	if count < 0 || count > MaxSignedChatCommandArgumentSignatures {
		return command, fmt.Errorf("signed chat command has %d argument signatures", count)
	}
	if count > 0 {
		command.ArgumentSignatures = make([]SignedChatCommandArgument, 0, count)
		sigBacking := make([]byte, int(count)*MaxChatSignatureLength)
		sigOffset := 0
		for i := int32(0); i < count; i++ {
			var argument SignedChatCommandArgument
			if argument.Name, offset, err = readStringAt(packet, offset); err != nil {
				return command, fmt.Errorf("signed chat command argument %d name: %w", i, err)
			}
			if len(argument.Name) > signedChatCommandArgumentNameBytes {
				return command, fmt.Errorf("signed chat command argument %d name too long", i)
			}
			if len(packet)-offset < MaxChatSignatureLength {
				return command, fmt.Errorf("signed chat command argument %d signature truncated", i)
			}
			sig := sigBacking[sigOffset : sigOffset+MaxChatSignatureLength : sigOffset+MaxChatSignatureLength]
			copy(sig, packet[offset:offset+MaxChatSignatureLength])
			argument.Signature = sig
			sigOffset += MaxChatSignatureLength
			offset += MaxChatSignatureLength
			command.ArgumentSignatures = append(command.ArgumentSignatures, argument)
		}
	}
	if command.LastSeenOffset, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return command, fmt.Errorf("signed chat command last seen offset: %w", err)
	}
	if len(packet)-offset < 4 {
		return command, fmt.Errorf("signed chat command last seen update truncated")
	}
	copy(command.LastSeenAcknowledged[:], packet[offset:offset+3])
	command.LastSeenChecksum = packet[offset+3]
	offset += 4
	if offset != len(packet) {
		return command, fmt.Errorf("signed chat command has %d trailing bytes", len(packet)-offset)
	}
	return command, nil
}

// MarshalSignedChatCommand 编码带签名的 Chat Command（0x07）包。
func MarshalSignedChatCommand(command SignedChatCommand) ([]byte, error) {
	if len(command.Command) == 0 || len(command.Command) > maxChatCommandLength {
		return nil, fmt.Errorf("signed chat command length %d out of range", len(command.Command))
	}
	if len(command.ArgumentSignatures) > MaxSignedChatCommandArgumentSignatures {
		return nil, fmt.Errorf("signed chat command has %d argument signatures", len(command.ArgumentSignatures))
	}
	size := varIntSize(PlayServerboundPacketIDChatCommandSigned) +
		varIntSize(int32(len(command.Command))) + len(command.Command) +
		8 + 8 +
		varIntSize(int32(len(command.ArgumentSignatures))) +
		varIntSize(command.LastSeenOffset) + 3 + 1
	for i, arg := range command.ArgumentSignatures {
		if len(arg.Name) > signedChatCommandArgumentNameBytes {
			return nil, fmt.Errorf("signed chat command argument %d name too long", i)
		}
		if len(arg.Signature) != MaxChatSignatureLength {
			return nil, fmt.Errorf("signed chat command argument %d signature length %d", i, len(arg.Signature))
		}
		size += varIntSize(int32(len(arg.Name))) + len(arg.Name) + MaxChatSignatureLength
	}
	packet := make([]byte, size)
	off := r1501PutVarInt(packet, 0, PlayServerboundPacketIDChatCommandSigned)
	off = r1501PutString(packet, off, command.Command)
	ts := uint64(command.Timestamp)
	packet[off] = byte(ts >> 56)
	packet[off+1] = byte(ts >> 48)
	packet[off+2] = byte(ts >> 40)
	packet[off+3] = byte(ts >> 32)
	packet[off+4] = byte(ts >> 24)
	packet[off+5] = byte(ts >> 16)
	packet[off+6] = byte(ts >> 8)
	packet[off+7] = byte(ts)
	off += 8
	salt := uint64(command.Salt)
	packet[off] = byte(salt >> 56)
	packet[off+1] = byte(salt >> 48)
	packet[off+2] = byte(salt >> 40)
	packet[off+3] = byte(salt >> 32)
	packet[off+4] = byte(salt >> 24)
	packet[off+5] = byte(salt >> 16)
	packet[off+6] = byte(salt >> 8)
	packet[off+7] = byte(salt)
	off += 8
	off = r1501PutVarInt(packet, off, int32(len(command.ArgumentSignatures)))
	for _, arg := range command.ArgumentSignatures {
		off = r1501PutString(packet, off, arg.Name)
		off += copy(packet[off:], arg.Signature)
	}
	off = r1501PutVarInt(packet, off, command.LastSeenOffset)
	packet[off] = command.LastSeenAcknowledged[0]
	packet[off+1] = command.LastSeenAcknowledged[1]
	packet[off+2] = command.LastSeenAcknowledged[2]
	packet[off+3] = command.LastSeenChecksum
	return packet, nil
}
