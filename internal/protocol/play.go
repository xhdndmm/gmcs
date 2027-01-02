//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"gmcs/internal/registry"
)

// 1.21.11（协议 774）Play 阶段的包 ID（仅列出当前实现使用的部分）。
const (
	PlayPacketIDDisconnect = 0x20 // clientbound
	// PlayPacketIDTransfer 是 Transfer（要求客户端连接另一台服务器）。
	PlayPacketIDTransfer    = 0x7F // clientbound
	PlayPacketIDCooldown    = 0x16 // clientbound
	PlayPacketIDGameEvent   = 0x26 // clientbound
	PlayPacketIDKeepAlive   = 0x2B // clientbound
	PlayPacketIDChunkData   = 0x2C // clientbound
	PlayPacketIDLightUpdate = 0x2F // clientbound
	PlayPacketIDLogin       = 0x30 // clientbound
	// PlayPacketIDPlayerAbilities 是 Player Abilities（飞行/无敌/创造等能力标志）。
	PlayPacketIDPlayerAbilities      = 0x3E // clientbound
	PlayPacketIDPlayerChat           = 0x3F // clientbound
	PlayPacketIDPlayerInfoRemove     = 0x43 // clientbound
	PlayPacketIDPlayerInfoUpdate     = 0x44 // clientbound
	PlayPacketIDSynchronizePlayerPos = 0x46 // clientbound
	PlayPacketIDBlockUpdate          = 0x08 // clientbound
	// PlayPacketIDChangeDifficulty 是 Change Difficulty（难度 + 锁定标志）。
	PlayPacketIDChangeDifficulty = 0x0A // clientbound
	// PlayPacketIDBlockChangedAck 是 Block Changed Ack（回应玩家动作序号）。
	PlayPacketIDBlockChangedAck = 0x04 // clientbound
	// PlayPacketIDBlockDestruction 是 Block Destruction（方块破坏进度动画）。
	PlayPacketIDBlockDestruction = 0x05 // clientbound
	// PlayPacketIDBlockAction 是 Block Action（方块动画，如箱子开合）。
	PlayPacketIDBlockAction    = 0x07 // clientbound
	PlayPacketIDRemoveEntities = 0x4B // clientbound
	// PlayPacketIDWorldEvent 是 World Event（方块/世界事件，如酿造完成音效与粒子）。
	PlayPacketIDWorldEvent = 0x2D // clientbound
	// PlayPacketIDForgetLevelChunk 是 Forget Level Chunk（卸载客户端区块缓存）。
	PlayPacketIDForgetLevelChunk   = 0x25 // clientbound
	PlayPacketIDSetCenterChunk     = 0x5C // clientbound
	PlayPacketIDSetDefaultSpawn    = 0x5F // clientbound
	PlayPacketIDSetPlayerInventory = 0x6A // clientbound
	// PlayPacketIDSelectAdvancementsTab 是 Select Advancements Tab（客户端选中进度页签，1.21.11 ID=83）。
	PlayPacketIDSelectAdvancementsTab = 0x53 // clientbound
	// PlayPacketIDSetHeldSlot 是 Set Held Slot（切换选中的快捷栏槽位）。
	PlayPacketIDSetHeldSlot = 0x67 // clientbound
	// PlayPacketIDStartConfiguration 是 Start Configuration（通知客户端切回配置阶段，1.21.11 ID=116）。
	PlayPacketIDStartConfiguration = 0x74 // clientbound
	// PlayPacketIDUpdateTime 是 Update Time（世界时间）。
	PlayPacketIDUpdateTime = 0x6F // clientbound
	// PlayPacketIDUpdateAttributes 是 Update Attributes（实体属性基础值与修饰符）。
	PlayPacketIDUpdateAttributes = 0x81 // clientbound
	// PlayPacketIDSetExperience 是 Set Experience（经验条）。
	PlayPacketIDSetExperience = 0x65 // clientbound
	PlayPacketIDSystemChat    = 0x77 // clientbound
	// PlayPacketIDChunkBatchFinished 是 Chunk Batch Finished（批次结束）。
	PlayPacketIDChunkBatchFinished = 0x0B // clientbound
	// PlayPacketIDChunkBatchStart 是 Chunk Batch Start（批次开始）。
	PlayPacketIDChunkBatchStart = 0x0C // clientbound
	// PlayPacketIDCollect 是 Pickup Item（拾取物品动画）。
	PlayPacketIDCollect = 0x7A // clientbound

	PlayServerboundPacketIDConfirmTeleportation = 0x00
	PlayServerboundPacketIDChatMessage          = 0x08
	// PlayServerboundPacketIDChatSessionUpdate 是 Chat Session Update（聊天会话公钥）。
	PlayServerboundPacketIDChatSessionUpdate      = 0x09
	PlayServerboundPacketIDChunkBatchReceived     = 0x0A
	PlayServerboundPacketIDClientCommand          = 0x0B
	PlayServerboundPacketIDClientTickEnd          = 0x0C
	PlayServerboundPacketIDClientInformation      = 0x0D
	PlayServerboundPacketIDKeepAlive              = 0x1B
	PlayServerboundPacketIDPlayerPosition         = 0x1D
	PlayServerboundPacketIDPlayerPositionRotation = 0x1E
	PlayServerboundPacketIDPlayerRotation         = 0x1F
	PlayServerboundPacketIDPlayerMovementFlags    = 0x20
	PlayServerboundPacketIDPlayerAction           = 0x28
	PlayServerboundPacketIDPlayerInput            = 0x2A
	PlayServerboundPacketIDPlayerLoaded           = 0x2B
	PlayServerboundPacketIDSetCarriedItem         = 0x34
	PlayServerboundPacketIDSetCreativeSlot        = 0x37
	PlayServerboundPacketIDSwingArm               = 0x3C
	PlayServerboundPacketIDUseItemOn              = 0x3F
	// PlayServerboundPacketIDUseItem 是 Use Item（使用物品，如进食）。
	PlayServerboundPacketIDUseItem = 0x40
)

// LoginPlayData 是 Login (play) 数据包的内容。
type LoginPlayData struct {
	EntityID            int32
	Hardcore            bool
	DimensionNames      []string
	MaxPlayers          int32
	ViewDistance        int32
	SimulationDistance  int32
	ReducedDebugInfo    bool
	EnableRespawnScreen bool
	LimitedCrafting     bool
	Spawn               SpawnInfo
	EnforcesSecureChat  bool
}

// SpawnInfo 是 Login 与 Respawn 包共用的世界状态（SpawnInfo）。
type SpawnInfo struct {
	DimensionTypeID  int32
	DimensionName    string
	HashedSeed       int64
	GameMode         uint8
	PreviousGameMode uint8 // 0xFF 表示未定义
	Debug            bool
	Flat             bool
	HasDeathLocation bool
	DeathDimension   string
	DeathPosition    [3]int
	PortalCooldown   int32
	SeaLevel         int32
}

// appendSpawnInfo 追加 SpawnInfo 字段。
func appendSpawnInfo(packet []byte, spawn SpawnInfo) []byte {
	packet = AppendVarInt(packet, spawn.DimensionTypeID)
	packet = appendString(packet, spawn.DimensionName)
	packet = AppendInt64(packet, spawn.HashedSeed)
	packet = append(packet, spawn.GameMode)
	packet = append(packet, spawn.PreviousGameMode)
	packet = AppendBool(packet, spawn.Debug)
	packet = AppendBool(packet, spawn.Flat)
	packet = AppendBool(packet, spawn.HasDeathLocation)
	if spawn.HasDeathLocation {
		packet = appendString(packet, spawn.DeathDimension)
		packet = AppendInt64(packet, PackPosition(spawn.DeathPosition[0], spawn.DeathPosition[1], spawn.DeathPosition[2]))
	}
	packet = AppendVarInt(packet, spawn.PortalCooldown)
	return AppendVarInt(packet, spawn.SeaLevel)
}

func r2101SpawnInfoSize(spawn SpawnInfo) int {
	size := varIntLen(spawn.DimensionTypeID) +
		varIntLen(int32(len(spawn.DimensionName))) + len(spawn.DimensionName) +
		8 + 1 + 1 + 1 + 1 + 1 +
		varIntLen(spawn.PortalCooldown) +
		varIntLen(spawn.SeaLevel)
	if spawn.HasDeathLocation {
		size += varIntLen(int32(len(spawn.DeathDimension))) + len(spawn.DeathDimension) + 8
	}
	return size
}

// EncodeLoginPlay 编码 Login (play) 包。
func EncodeLoginPlay(play LoginPlayData) []byte {
	capHint := 1 + 4 + 1 + varIntLen(int32(len(play.DimensionNames))) +
		varIntLen(play.MaxPlayers) + varIntLen(play.ViewDistance) + varIntLen(play.SimulationDistance) +
		3 + r2101SpawnInfoSize(play.Spawn) + 1
	for _, name := range play.DimensionNames {
		capHint += varIntLen(int32(len(name))) + len(name)
	}
	packet := make([]byte, 0, capHint)
	packet = append(packet, PlayPacketIDLogin)
	packet = AppendInt32(packet, play.EntityID)
	packet = AppendBool(packet, play.Hardcore)
	packet = AppendVarInt(packet, int32(len(play.DimensionNames)))
	for _, name := range play.DimensionNames {
		packet = appendString(packet, name)
	}
	packet = AppendVarInt(packet, play.MaxPlayers)
	packet = AppendVarInt(packet, play.ViewDistance)
	packet = AppendVarInt(packet, play.SimulationDistance)
	packet = AppendBool(packet, play.ReducedDebugInfo)
	packet = AppendBool(packet, play.EnableRespawnScreen)
	packet = AppendBool(packet, play.LimitedCrafting)
	packet = appendSpawnInfo(packet, play.Spawn)
	packet = AppendBool(packet, play.EnforcesSecureChat)
	return packet
}

// EncodePlayerAbilities 编码 Player Abilities 包。flags 位：
// 0x01 invulnerable、0x02 flying、0x04 allow flying、0x08 creative。
// 与 1.21.11 ClientboundPlayerAbilitiesPacket 的字段顺序一致。
func EncodePlayerAbilities(flags uint8, flyingSpeed, walkingSpeed float32) []byte {
	packet := make([]byte, 10)
	packet[0] = PlayPacketIDPlayerAbilities
	packet[1] = flags
	binary.BigEndian.PutUint32(packet[2:], math.Float32bits(flyingSpeed))
	binary.BigEndian.PutUint32(packet[6:], math.Float32bits(walkingSpeed))
	return packet
}

// EncodeGameEvent 编码 Game Event 包（13 = 开始等待区块）。
func EncodeGameEvent(event uint8, value float32) []byte {
	packet := make([]byte, 6)
	packet[0] = PlayPacketIDGameEvent
	packet[1] = event
	binary.BigEndian.PutUint32(packet[2:], math.Float32bits(value))
	return packet
}

// PackPosition 将方块坐标打包为协议的 Position 类型（x 26 位、z 26 位、y 12 位）。
func PackPosition(x, y, z int) int64 {
	return int64(x&0x3FFFFFF)<<38 | int64(z&0x3FFFFFF)<<12 | int64(y&0xFFF)
}

// EncodeBlockChangedAck 编码 Block Changed Ack 包（回应玩家动作的 sequence）。
func EncodeBlockChangedAck(sequence int32) []byte {
	if sequence >= 0 && sequence < 128 {
		return []byte{PlayPacketIDBlockChangedAck, byte(sequence)}
	}
	packet := make([]byte, 1+varIntLen(sequence))
	packet[0] = PlayPacketIDBlockChangedAck
	putVarIntAt(packet, 1, sequence)
	return packet
}

// EncodeBlockDestruction 编码 Block Destruction（方块破坏进度动画）包。
// progress 为 0–10 的破坏阶段；-1 表示移除动画（原版 destroyBlockProgress）。
func EncodeBlockDestruction(entityID int32, x, y, z int, progress int8) []byte {
	packet := make([]byte, 10+varIntLen(entityID))
	packet[0] = PlayPacketIDBlockDestruction
	pos := putVarIntAt(packet, 1, entityID)
	binary.BigEndian.PutUint64(packet[pos:], uint64(PackPosition(x, y, z)))
	packet[pos+8] = byte(progress)
	return packet
}

// EncodeSetDefaultSpawnPosition 编码 Set Default Spawn Position 包。
func EncodeSetDefaultSpawnPosition(dimension string, x, y, z int, yaw, pitch float32) []byte {
	size := 17 + varIntLen(int32(len(dimension))) + len(dimension)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDSetDefaultSpawn
	pos := putVarIntAt(packet, 1, int32(len(dimension)))
	pos += copy(packet[pos:], dimension)
	binary.BigEndian.PutUint64(packet[pos:], uint64(PackPosition(x, y, z)))
	binary.BigEndian.PutUint32(packet[pos+8:], math.Float32bits(yaw))
	binary.BigEndian.PutUint32(packet[pos+12:], math.Float32bits(pitch))
	return packet
}

// EncodeSynchronizePlayerPosition 编码 Synchronize Player Position 包。
// 所有轴均为绝对坐标，flags 为 0。
func EncodeSynchronizePlayerPosition(teleportID int32, x, y, z, dx, dy, dz float64, yaw, pitch float32) []byte {
	packet := make([]byte, 61+varIntLen(teleportID))
	packet[0] = PlayPacketIDSynchronizePlayerPos
	pos := putVarIntAt(packet, 1, teleportID)
	binary.BigEndian.PutUint64(packet[pos:], math.Float64bits(x))
	binary.BigEndian.PutUint64(packet[pos+8:], math.Float64bits(y))
	binary.BigEndian.PutUint64(packet[pos+16:], math.Float64bits(z))
	binary.BigEndian.PutUint64(packet[pos+24:], math.Float64bits(dx))
	binary.BigEndian.PutUint64(packet[pos+32:], math.Float64bits(dy))
	binary.BigEndian.PutUint64(packet[pos+40:], math.Float64bits(dz))
	binary.BigEndian.PutUint32(packet[pos+48:], math.Float32bits(yaw))
	binary.BigEndian.PutUint32(packet[pos+52:], math.Float32bits(pitch))
	// Teleport Flags (4 bytes) already zeroed
	return packet
}

// EncodeSetCenterChunk 编码 Set Center Chunk（区块缓存中心）包。
func EncodeSetCenterChunk(x, z int32) []byte {
	if uint32(x) <= 0x7f && uint32(z) <= 0x7f {
		return []byte{PlayPacketIDSetCenterChunk, byte(x), byte(z)}
	}
	packet := make([]byte, 1+varIntLen(x)+varIntLen(z))
	packet[0] = PlayPacketIDSetCenterChunk
	pos := putVarIntAt(packet, 1, x)
	putVarIntAt(packet, pos, z)
	return packet
}

// EncodeForgetLevelChunk 编码 Forget Level Chunk 包（卸载客户端区块缓存）。
// 注意字段顺序为 Z、X（与 Set Center Chunk 的 X、Z 相反）。
func EncodeForgetLevelChunk(x, z int32) []byte {
	uz, ux := uint32(z), uint32(x)
	return []byte{
		PlayPacketIDForgetLevelChunk,
		byte(uz >> 24), byte(uz >> 16), byte(uz >> 8), byte(uz),
		byte(ux >> 24), byte(ux >> 16), byte(ux >> 8), byte(ux),
	}
}

// EncodeKeepAlivePlay 编码 Play 阶段的 Keep Alive 包。
func EncodeKeepAlivePlay(id int64) []byte {
	u := uint64(id)
	return []byte{
		PlayPacketIDKeepAlive,
		byte(u >> 56), byte(u >> 48), byte(u >> 40), byte(u >> 32),
		byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u),
	}
}

// EncodePlayerInfoAddPlayer 编码 Player Info Update 包，包含 Add Player 与
// Update Listed 动作；properties 是玩家档案属性（正版模式下会话服务器返回的
// 皮肤纹理等；签名一并携带，客户端据此校验并加载皮肤）。
func EncodePlayerInfoAddPlayer(uuid [16]byte, username string, properties []GameProfileProperty) []byte {
	const (
		actionAddPlayer    = 0x01
		actionUpdateListed = 0x08
	)
	capHint := 1 + 1 + 1 + 16 + varIntLen(int32(len(username))) + len(username) + varIntLen(int32(len(properties))) + 1
	for _, property := range properties {
		capHint += varIntLen(int32(len(property.Name))) + len(property.Name) +
			varIntLen(int32(len(property.Value))) + len(property.Value) + 1
		if property.Signed {
			capHint += varIntLen(int32(len(property.Signature))) + len(property.Signature)
		}
	}
	packet := make([]byte, 0, capHint)
	packet = append(packet, PlayPacketIDPlayerInfoUpdate, actionAddPlayer|actionUpdateListed, 1) // 玩家数量 = 1
	packet = append(packet, uuid[:]...)
	packet = appendString(packet, username)
	packet = AppendVarInt(packet, int32(len(properties)))
	for _, property := range properties {
		packet = appendString(packet, property.Name)
		packet = appendString(packet, property.Value)
		if property.Signed {
			packet = append(packet, 0x01)
			packet = appendString(packet, property.Signature)
		} else {
			packet = append(packet, 0x00)
		}
	}
	return AppendBool(packet, true) // Listed
}

// EncodeSystemChat 编码 System Chat Message 包；内容为只含文本的 NBT String Tag。
func EncodeSystemChat(text string) []byte {
	packet := AppendVarInt(make([]byte, 0, 5+len(text)), int32(PlayPacketIDSystemChat))
	packet = AppendNBTString(packet, text)
	return AppendBool(packet, false)
}

// EncodeSystemChatComponent 编码带任意文本组件 NBT 的 System Chat；
// overlay=true 表示显示在动作栏。
func EncodeSystemChatComponent(component []byte, overlay bool) []byte {
	packet := AppendVarInt(make([]byte, 0, 2+len(component)), int32(PlayPacketIDSystemChat))
	packet = append(packet, component...)
	return AppendBool(packet, overlay)
}

// EncodePlayDisconnect 编码 Play 阶段的 Disconnect 包。
func EncodePlayDisconnect(reason string) []byte {
	packet := AppendVarInt(make([]byte, 0, 4+len(reason)), int32(PlayPacketIDDisconnect))
	return AppendNBTString(packet, reason)
}

// EncodeTransfer 编码 Transfer 包：host 是目标服务器地址（协议字符串），
// port 是 VarInt 端口。客户端收到后断开当前连接并连接目标服务器。
func EncodeTransfer(host string, port int32) []byte {
	size := 1 + varIntLen(int32(len(host))) + len(host) + varIntLen(port)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDTransfer)
	packet = AppendString(packet, host)
	return AppendVarInt(packet, port)
}

// EncodePlayDisconnectTranslatable 编码 Play 阶段的 Disconnect 包，
// reason 为翻译键（如 chat.disabled.chain_broken），与原版踢出组件一致。
func EncodePlayDisconnectTranslatable(key string) []byte {
	packet := make([]byte, 0, 28+len(key))
	packet = append(packet, PlayPacketIDDisconnect)
	return AppendNBTTranslatable(packet, key)
}

// EncodeChunkBatchStart 编码 Chunk Batch Start 包（空负载）。
// 客户端用它测量批次耗时，并向服务器回报期望的每 tick 区块数。
func EncodeChunkBatchStart() []byte {
	return []byte{PlayPacketIDChunkBatchStart}
}

// EncodeChunkBatchFinished 编码 Chunk Batch Finished 包（批次中的区块数量）。
func EncodeChunkBatchFinished(batchSize int32) []byte {
	if batchSize >= 0 && batchSize < 128 {
		return []byte{PlayPacketIDChunkBatchFinished, byte(batchSize)}
	}
	packet := make([]byte, 0, 1+varIntLen(batchSize))
	packet = append(packet, PlayPacketIDChunkBatchFinished)
	return AppendVarInt(packet, batchSize)
}

// EncodeCollect 编码 Pickup Item 包（拾取动画）：collectedID 为被拾取的
// 掉落物实体，collectorID 为拾取者，count 为拾取数量。
func EncodeCollect(collectedID, collectorID, count int32) []byte {
	if collectedID >= 0 && collectedID < 128 && collectorID >= 0 && collectorID < 128 && count >= 0 && count < 128 {
		return []byte{PlayPacketIDCollect, byte(collectedID), byte(collectorID), byte(count)}
	}
	size := 1 + varIntLen(collectedID) + varIntLen(collectorID) + varIntLen(count)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDCollect)
	packet = AppendVarInt(packet, collectedID)
	packet = AppendVarInt(packet, collectorID)
	return AppendVarInt(packet, count)
}

// ParseChunkBatchReceived 解析 Chunk Batch Received 包，返回客户端期望的
// 每 tick 区块数（f32）。非法值（负数/NaN）返回错误。
func ParseChunkBatchReceived(packet []byte) (float32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDChunkBatchReceived {
		return 0, fmt.Errorf("invalid chunk batch received packet")
	}
	value, _, err := DecodeFloat32(packet, offset)
	if err != nil {
		return 0, err
	}
	if !isFinite32(value) || value < 0 {
		return 0, fmt.Errorf("invalid chunks per tick %v", value)
	}
	return value, nil
}

// ParsePlayKeepAlive 解析 Keep Alive（serverbound）包。
func ParsePlayKeepAlive(packet []byte) (int64, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDKeepAlive {
		return 0, fmt.Errorf("invalid keep alive packet")
	}
	value, _, err := DecodeInt64(packet, offset)
	if err != nil {
		return 0, err
	}
	return value, nil
}

// ParseConfirmTeleportation 解析 Confirm Teleportation 包，返回 teleport ID。
func ParseConfirmTeleportation(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDConfirmTeleportation {
		return 0, fmt.Errorf("invalid confirm teleportation packet")
	}
	teleportID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, err
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("confirm teleportation packet has %d trailing bytes", len(packet)-offset)
	}
	return teleportID, nil
}

// ParsePlayClientCommand 解析 Client Status 包，返回 action ID。
func ParsePlayClientCommand(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDClientCommand {
		return 0, fmt.Errorf("invalid client command packet")
	}
	action, _, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, err
	}
	return action, nil
}

// PlayerChatData 是 Player Chat 包的内容。
// 布局（对照 1.21.11 ClientboundPlayerChatPacket）：
//
//	VarInt globalIndex
//	UUID sender
//	VarInt index
//	bool + 256 字节（可选 MessageSignature）
//	String content、Instant(millis) timestamp、long salt、LastSeenMessages.Packed
//	bool + Component（可选 unsignedContent）
//	FilterMask（当前总是 0 = pass_through）
//	ChatType.Bound：holder + networkName + 可选 networkTargetName
//
// 未签名消息（离线服务器/离线玩家）以“无签名 + unsignedContent = 原文”发送，
// 与原版离线服务器一致；签名消息则转发客户端签名与确认窗口，
// 使其他客户端能够验证消息链（安全聊天）。
type PlayerChatData struct {
	// GlobalIndex 是服务器发给该客户端第几条聊天（每个连接独立计数）。
	GlobalIndex int32
	// SenderUUID 是发送者 UUID。
	SenderUUID [16]byte
	// SenderIndex 是发送者会话内的消息序号（SignedMessageLink.index）。
	SenderIndex int32
	// Signature 是 256 字节消息签名；nil 表示无签名。
	Signature []byte
	// Message 是消息纯文本内容。
	Message string
	// Timestamp 是 Unix 毫秒时间戳。
	Timestamp int64
	// Salt 是签名盐。
	Salt int64
	// LastSeen 是发送者确认过的消息签名列表（按顺序）。
	// gmcs 不与客户端共享签名索引缓存，因此总是发送完整签名
	// （原版 MessageSignature.Packed 的 id = -1 形式）。
	LastSeen [][]byte
	// DisplayName 是发送者显示名（聊天栏中 <名字> 部分）。
	DisplayName string
	// ChatTypeID 是 chat_type 注册表 ID（0 = minecraft:chat）；
	// 编码时写 id+1 的 Holder 引用。命令生成的 emote/msg 使用不同 ID。
	ChatTypeID int32
	// TargetName 是 msg_command_outgoing 的 target 显示名；空表示无。
	TargetName string
}

// EncodePlayerChatMessage 编码 Player Chat 包。
func EncodePlayerChatMessage(chat PlayerChatData) []byte {
	chatTypeID := chat.ChatTypeID
	if chatTypeID == 0 {
		chatTypeID = registry.ChatTypeChatID
	}
	capHint := 1 + varIntLen(chat.GlobalIndex) + 16 + varIntLen(chat.SenderIndex) + 1 +
		varIntLen(int32(len(chat.Message))) + len(chat.Message) + 8 + 8 +
		varIntLen(int32(len(chat.LastSeen))) + 1 + 3 + len(chat.Message) + 1 +
		varIntLen(chatTypeID+1) + 3 + len(chat.DisplayName) + 1
	if len(chat.Signature) == MaxChatSignatureLength {
		capHint += MaxChatSignatureLength
	}
	for _, signature := range chat.LastSeen {
		if len(signature) == MaxChatSignatureLength {
			capHint += 1 + MaxChatSignatureLength
		}
	}
	if chat.TargetName != "" {
		capHint += 3 + len(chat.TargetName)
	}
	packet := make([]byte, 0, capHint)
	packet = append(packet, PlayPacketIDPlayerChat)
	packet = AppendVarInt(packet, chat.GlobalIndex)
	packet = append(packet, chat.SenderUUID[:]...)
	packet = AppendVarInt(packet, chat.SenderIndex)
	if len(chat.Signature) == MaxChatSignatureLength {
		packet = append(packet, 0x01)
		packet = append(packet, chat.Signature...)
	} else {
		packet = append(packet, 0x00) // 无消息签名
	}
	packet = appendString(packet, chat.Message)
	packet = AppendInt64(packet, chat.Timestamp)
	packet = AppendInt64(packet, chat.Salt)
	// LastSeenMessages.Packed：集合大小 + 每条 MessageSignature.Packed。
	packet = AppendVarInt(packet, int32(len(chat.LastSeen)))
	for _, signature := range chat.LastSeen {
		if len(signature) != MaxChatSignatureLength {
			continue
		}
		packet = append(packet, 0) // id = -1（完整签名）
		packet = append(packet, signature...)
	}
	// unsignedChatContent：Some(消息文本组件)。
	packet = append(packet, 0x01)
	packet = AppendNBTString(packet, chat.Message)
	packet = append(packet, 0) // filterType = 0（原样通过，无 mask）
	// type：chat_type 注册表引用（Holder 编码为 id + 1）。
	packet = AppendVarInt(packet, chatTypeID+1)
	packet = AppendNBTString(packet, chat.DisplayName) // networkName
	if chat.TargetName == "" {
		packet = append(packet, 0x00) // networkTargetName：无
	} else {
		packet = append(packet, 0x01)
		packet = AppendNBTString(packet, chat.TargetName)
	}
	return packet
}

// EncodePlayerInfoRemove 编码 Player Info Remove 包（从玩家列表移除条目）。
func EncodePlayerInfoRemove(uuids [][16]byte) []byte {
	size := 1 + varIntLen(int32(len(uuids))) + 16*len(uuids)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDPlayerInfoRemove)
	packet = AppendVarInt(packet, int32(len(uuids)))
	for _, uuid := range uuids {
		packet = append(packet, uuid[:]...)
	}
	return packet
}

// EncodeSetPlayerInventory 编码 Set Player Inventory 包（更新玩家物品栏单个槽位）。
// slot 编号：0–8 快捷栏、9–35 主背包、36–39 盔甲、40 副手。
// slotData 是已编码的 Slot 数据（见 item.Stack.AppendSlot）。
func EncodeSetPlayerInventory(slot int32, slotData []byte) []byte {
	packet := make([]byte, 0, 1+varIntLen(slot)+len(slotData))
	packet = append(packet, PlayPacketIDSetPlayerInventory)
	packet = AppendVarInt(packet, slot)
	return append(packet, slotData...)
}

// EncodeSetHeldSlot 编码 Set Held Slot 包（切换客户端选中的快捷栏槽位，0–8）。
func EncodeSetHeldSlot(slot int32) []byte {
	if slot >= 0 && slot < 128 {
		return []byte{PlayPacketIDSetHeldSlot, byte(slot)}
	}
	packet := make([]byte, 0, 1+varIntLen(slot))
	packet = append(packet, PlayPacketIDSetHeldSlot)
	return AppendVarInt(packet, slot)
}

// EncodeSelectAdvancementsTab 编码 Select Advancements Tab（0x53）：
// tabID 非空时写入 true + Identifier，空字符串时写入 false（清除选中页签）。
func EncodeSelectAdvancementsTab(tabID string) []byte {
	if tabID == "" {
		return []byte{PlayPacketIDSelectAdvancementsTab, 0}
	}
	packet := make([]byte, 0, 2+varIntLen(int32(len(tabID)))+len(tabID))
	packet = append(packet, PlayPacketIDSelectAdvancementsTab, 1)
	return AppendString(packet, tabID)
}

// EncodeStartConfiguration 编码 Start Configuration（0x74）：空负载，
// 通知客户端进入重配置流程并回送 Configuration Acknowledged（0x0F）。
func EncodeStartConfiguration() []byte {
	return []byte{PlayPacketIDStartConfiguration}
}

// UnpackPosition 解包协议的 Position 类型（与 PackPosition 互逆）。
func UnpackPosition(value int64) (x, y, z int) {
	return int(value >> 38), int(value << 52 >> 52), int(value << 26 >> 38)
}

// EncodeChangeDifficulty 编码 Change Difficulty 包：
// difficulty 为原版 Difficulty 枚举序号（Peaceful=0/Easy=1/Normal=2/Hard=3），
// locked 表示客户端不能通过界面修改难度。
func EncodeChangeDifficulty(difficulty uint8, locked bool) []byte {
	l := byte(0)
	if locked {
		l = 1
	}
	return []byte{PlayPacketIDChangeDifficulty, difficulty, l}
}

// EncodeBlockUpdate 编码 Block Update 包（单个方块状态变更）。
func EncodeBlockUpdate(x, y, z int, state int32) []byte {
	packet := make([]byte, 9+varIntLen(state))
	packet[0] = PlayPacketIDBlockUpdate
	binary.BigEndian.PutUint64(packet[1:], uint64(PackPosition(x, y, z)))
	putVarIntAt(packet, 9, state)
	return packet
}

// EncodeUpdateTime 编码 Update Time 包：age 是世界存在的时间（tick），
// time 是当前时刻（0–23999），tickDayTime 表示客户端应推进时间。
func EncodeUpdateTime(age, time int64, tickDayTime bool) []byte {
	packet := make([]byte, 18)
	packet[0] = PlayPacketIDUpdateTime
	binary.BigEndian.PutUint64(packet[1:], uint64(age))
	binary.BigEndian.PutUint64(packet[9:], uint64(time))
	if tickDayTime {
		packet[17] = 1
	}
	return packet
}

// EncodeSetCooldown 编码 Set Cooldown（cooldown group Identifier + 持续 tick）。
func EncodeSetCooldown(group string, ticks int32) []byte {
	size := 1 + varIntLen(int32(len(group))) + len(group) + varIntLen(ticks)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDCooldown
	pos := putVarIntAt(packet, 1, int32(len(group)))
	pos += copy(packet[pos:], group)
	putVarIntAt(packet, pos, ticks)
	return packet
}

// EncodeSetExperience 编码 Set Experience 包（经验条、等级与总经验）。
func EncodeSetExperience(bar float32, level, total int32) []byte {
	packet := make([]byte, 5+varIntLen(level)+varIntLen(total))
	packet[0] = PlayPacketIDSetExperience
	binary.BigEndian.PutUint32(packet[1:], math.Float32bits(bar))
	pos := putVarIntAt(packet, 5, level)
	putVarIntAt(packet, pos, total)
	return packet
}

// EncodeBlockAction 编码 Block Action 包（方块动画与事件，如箱子开合）。
// blockID 是方块注册表 ID（不是方块状态 ID）。
func EncodeBlockAction(x, y, z int, paramA, paramB uint8, blockID int32) []byte {
	packet := make([]byte, 11+varIntLen(blockID))
	packet[0] = PlayPacketIDBlockAction
	binary.BigEndian.PutUint64(packet[1:], uint64(PackPosition(x, y, z)))
	packet[9] = paramA
	packet[10] = paramB
	putVarIntAt(packet, 11, blockID)
	return packet
}

// WorldEventBrewingStandBrew 是酿造完成的世界事件（音效与粒子）。
const WorldEventBrewingStandBrew = 1035

// EncodeWorldEvent 编码 World Event 包（effectID、位置、数据与全局标志）。
func EncodeWorldEvent(effectID int32, x, y, z int, data int32, global bool) []byte {
	packet := make([]byte, 18)
	packet[0] = PlayPacketIDWorldEvent
	binary.BigEndian.PutUint32(packet[1:], uint32(effectID))
	binary.BigEndian.PutUint64(packet[5:], uint64(PackPosition(x, y, z)))
	binary.BigEndian.PutUint32(packet[13:], uint32(data))
	if global {
		packet[17] = 1
	}
	return packet
}

// ParsePlayerInput 解析 Player Input 包，返回原始输入位标志。
// 位定义（低位在前）：0 前进、1 后退、2 左、3 右、4 跳跃、5 潜行、6 冲刺。
func ParsePlayerInput(packet []byte) (uint8, error) {
	packetID, offset, err := r2301ReadVarIntAt(packet, 0)
	if err != nil || packetID != PlayServerboundPacketIDPlayerInput {
		return 0, fmt.Errorf("invalid player input packet")
	}
	if len(packet) <= offset {
		return 0, fmt.Errorf("player input packet missing flags")
	}
	return packet[offset], nil
}

// PlayerInputJump 是 Player Input 位标志中的跳跃/起跳位。
const PlayerInputJump = 1 << 4

// PlayerInputShift 是 Player Input 位标志中的潜行位。
const PlayerInputShift = 1 << 5

// PlayerInputSprint 是 Player Input 位标志中的疾跑位。
const PlayerInputSprint = 1 << 6

// EncodeRemoveEntities 编码 Remove Entities 包（实体 ID 列表）。
func EncodeRemoveEntities(ids []int32) []byte {
	size := 1 + varIntLen(int32(len(ids)))
	for _, id := range ids {
		if uint32(id) <= 0x7f {
			size++
		} else {
			size += varIntLen(id)
		}
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDRemoveEntities
	pos := putVarIntAt(packet, 1, int32(len(ids)))
	for _, id := range ids {
		pos = putVarIntAt(packet, pos, id)
	}
	return packet
}

// PlayerAction 是 Player Action（block_dig）包的解析结果。
type PlayerAction struct {
	Status   int32
	X, Y, Z  int
	Face     int8
	Sequence int32
}

// ParsePlayerAction 解析 Player Action（block_dig）包。
func ParsePlayerAction(packet []byte) (PlayerAction, error) {
	var action PlayerAction
	packetID, offset, err := r2301ReadVarIntAt(packet, 0)
	if err != nil || packetID != PlayServerboundPacketIDPlayerAction {
		return action, fmt.Errorf("invalid player action packet")
	}
	if action.Status, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return action, err
	}
	if offset+8 > len(packet) {
		return action, fmt.Errorf("truncated int64")
	}
	position := int64(binary.BigEndian.Uint64(packet[offset:]))
	offset += 8
	action.X, action.Y, action.Z = UnpackPosition(position)
	if len(packet) <= offset {
		return action, fmt.Errorf("player action packet missing face")
	}
	action.Face = int8(packet[offset])
	offset++
	action.Sequence, _, err = r2301ReadVarIntAt(packet, offset)
	return action, err
}

// UseItemOn 是 Use Item On（block_place）包的解析结果。
type UseItemOn struct {
	Hand                      int32
	X, Y, Z                   int
	Direction                 int32
	CursorX, CursorY, CursorZ float32
	InsideBlock               bool
	Sequence                  int32
}

// ParseUseItemOn 解析 Use Item On（block_place）包。
func ParseUseItemOn(packet []byte) (UseItemOn, error) {
	var use UseItemOn
	packetID, offset, err := r2301ReadVarIntAt(packet, 0)
	if err != nil || packetID != PlayServerboundPacketIDUseItemOn {
		return use, fmt.Errorf("invalid use item on packet")
	}
	if use.Hand, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return use, err
	}
	if use.Hand != 0 && use.Hand != 1 {
		return use, fmt.Errorf("invalid hand %d", use.Hand)
	}
	if offset+8 > len(packet) {
		return use, fmt.Errorf("truncated int64")
	}
	position := int64(binary.BigEndian.Uint64(packet[offset:]))
	offset += 8
	use.X, use.Y, use.Z = UnpackPosition(position)
	if use.Direction, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return use, err
	}
	if offset+14 > len(packet) {
		if use.CursorX, offset, err = DecodeFloat32(packet, offset); err != nil {
			return use, err
		}
		if use.CursorY, offset, err = DecodeFloat32(packet, offset); err != nil {
			return use, err
		}
		if use.CursorZ, offset, err = DecodeFloat32(packet, offset); err != nil {
			return use, err
		}
		if !isFinite32(use.CursorX) || !isFinite32(use.CursorY) || !isFinite32(use.CursorZ) {
			return use, fmt.Errorf("use item on has non-finite cursor position")
		}
		if use.InsideBlock, offset, err = DecodeBool(packet, offset); err != nil {
			return use, err
		}
		if _, offset, err = DecodeBool(packet, offset); err != nil { // worldBorderHit
			return use, err
		}
	} else {
		use.CursorX = math.Float32frombits(binary.BigEndian.Uint32(packet[offset:]))
		use.CursorY = math.Float32frombits(binary.BigEndian.Uint32(packet[offset+4:]))
		use.CursorZ = math.Float32frombits(binary.BigEndian.Uint32(packet[offset+8:]))
		if !isFinite32(use.CursorX) || !isFinite32(use.CursorY) || !isFinite32(use.CursorZ) {
			return use, fmt.Errorf("use item on has non-finite cursor position")
		}
		if packet[offset+12] > 1 {
			return use, fmt.Errorf("invalid bool byte %d", packet[offset+12])
		}
		use.InsideBlock = packet[offset+12] == 1
		if packet[offset+13] > 1 {
			return use, fmt.Errorf("invalid bool byte %d", packet[offset+13])
		}
		offset += 14
	}
	if use.Sequence, _, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return use, err
	}
	return use, nil
}

// UseItem 是 Use Item（使用物品，如进食/弓/盾牌）包的解析结果。
// Hand 为 0（主手）或 1（副手）。
type UseItem struct {
	Hand     int32
	Sequence int32
	Yaw      float32
	Pitch    float32
}

// ParseUseItem 解析 Use Item（serverbound 0x40）包：
// hand（VarInt）、sequence（VarInt）、rotation（两个 float32）。
func ParseUseItem(packet []byte) (UseItem, error) {
	var use UseItem
	packetID, offset, err := r2301ReadVarIntAt(packet, 0)
	if err != nil || packetID != PlayServerboundPacketIDUseItem {
		return use, fmt.Errorf("invalid use item packet")
	}
	if use.Hand, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return use, err
	}
	if use.Hand != 0 && use.Hand != 1 {
		return use, fmt.Errorf("invalid hand %d", use.Hand)
	}
	if use.Sequence, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return use, err
	}
	if offset+8 > len(packet) {
		return use, fmt.Errorf("truncated use item rotation")
	}
	use.Yaw = math.Float32frombits(binary.BigEndian.Uint32(packet[offset:]))
	use.Pitch = math.Float32frombits(binary.BigEndian.Uint32(packet[offset+4:]))
	if !isFinite32(use.Yaw) || !isFinite32(use.Pitch) {
		return use, fmt.Errorf("use item has non-finite rotation")
	}
	return use, nil
}

// ParseSetCarriedItem 解析 Set Carried Item（切换快捷栏槽位）包。
// 槽位越界时返回错误。
func ParseSetCarriedItem(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSetCarriedItem {
		return 0, fmt.Errorf("invalid set carried item packet")
	}
	slot, _, err := DecodeInt16(packet, offset)
	if err != nil {
		return 0, err
	}
	if slot < 0 || slot > 8 {
		return 0, fmt.Errorf("carried slot %d out of range", slot)
	}
	return int32(slot), nil
}

// errUnsupportedComponents 表示物品携带当前无法安全解析的数据组件。
var errUnsupportedComponents = errors.New("item with unsupported data components")

// CreativeSlot 是 Set Creative Mode Slot 中解析出的物品堆栈。
// Components 保存所有能解析的数据组件原始负载（含 damage、custom_name、
// enchantments、trim 等带专用字段的组件）；服务端通过 item.Stack 的
// 专用字段或原始负载原样回发。组件 ID 本身未知（decodeComponentPayload
// 没有长度规则）时返回 errUnsupportedComponents，不能猜测负载长度。
type CreativeSlot struct {
	Slot     int
	ItemID   int32
	Count    int32
	PotionID int32 // 1-based 药水 ID（0 表示没有 potion_contents 覆盖）
	// Components 保存所有已解析组件的原始负载（含 potion_contents），
	// 供 item.Stack 原样保存并转发给其他客户端。
	Components []RawComponent
}

// potionContentsComponentID 是 minecraft:potion_contents 的 data component ID。
const potionContentsComponentID = 49

// ParseSetCreativeSlot 解析 Set Creative Mode Slot 包。
// 返回槽位、物品 ID、数量与可保留的组件；数量为 0 表示清空槽位。
func ParseSetCreativeSlot(packet []byte) (CreativeSlot, error) {
	var result CreativeSlot
	packetID, offset, err := r2301ReadVarIntAt(packet, 0)
	if err != nil || packetID != PlayServerboundPacketIDSetCreativeSlot {
		return result, fmt.Errorf("invalid set creative slot packet")
	}
	rawSlot, offset, err := DecodeInt16(packet, offset)
	if err != nil {
		return result, err
	}
	result.Slot = int(rawSlot)
	if result.Count, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return result, err
	}
	if result.Count <= 0 {
		return result, nil
	}
	if result.ItemID, offset, err = r2301ReadVarIntAt(packet, offset); err != nil {
		return result, err
	}
	added, offset, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return result, err
	}
	if added < 0 || added > maxComponentListSize {
		return result, fmt.Errorf("invalid creative slot component count %d", added)
	}
	// 1.21.11 的 DataComponentPatch 顺序为：添加数量、移除数量、添加的组件、
	// 移除的组件 ID（与 item.Stack.AppendSlot 及官方抓包负载一致）。
	removed, offset, err := r2301ReadVarIntAt(packet, offset)
	if err != nil {
		return result, err
	}
	if removed != 0 {
		return result, errUnsupportedComponents
	}
	type r1401Span struct {
		id         int32
		start, end int
	}
	var spanStack [16]r1401Span
	var spans []r1401Span
	if added > 0 {
		capHint := int(added)
		if rem := len(packet) - offset; capHint > rem {
			capHint = rem
		}
		if capHint > 64 {
			capHint = 64
		}
		if capHint <= len(spanStack) {
			spans = spanStack[:0]
		} else {
			spans = make([]r1401Span, 0, capHint)
		}
	}
	totalBytes := 0
	for i := int32(0); i < added; i++ {
		componentID, next, err := r2301ReadVarIntAt(packet, offset)
		if err != nil {
			return result, err
		}
		offset = next
		start := offset
		var end int
		if componentID == potionContentsComponentID {
			var potionID int32
			potionID, end, err = decodePotionContents(packet, offset)
			if err != nil {
				return result, err
			}
			result.PotionID = potionID
		} else {
			end, err = decodeComponentPayload(packet, offset, componentID)
			if err != nil {
				return result, err
			}
		}
		offset = end
		totalBytes += end - start
		spans = append(spans, r1401Span{id: componentID, start: start, end: end})
	}
	if len(spans) > 0 {
		result.Components = make([]RawComponent, len(spans))
		var backing []byte
		if totalBytes > 0 {
			backing = make([]byte, totalBytes)
		}
		pos := 0
		for i, sp := range spans {
			n := sp.end - sp.start
			var data []byte
			if n > 0 {
				data = backing[pos : pos+n : pos+n]
				copy(data, packet[sp.start:sp.end])
				pos += n
			} else {
				data = []byte{}
			}
			result.Components[i] = RawComponent{ID: sp.id, Data: data}
		}
	}
	return result, nil
}

// decodePotionContents 解析 PotionContents.STREAM_CODEC 的负载。
// 只支持“无 customColor、无 customEffects、无 customName”的普通药水；
// 包含这些字段时返回不支持，而不是静默丢弃。
func decodePotionContents(packet []byte, offset int) (potionID int32, next int, err error) {
	if offset < 0 || offset >= len(packet) {
		return 0, offset, fmt.Errorf("truncated potion contents")
	}
	present := packet[offset]
	offset++
	if present > 1 {
		return 0, offset, fmt.Errorf("invalid potion optional flag")
	}
	if present == 1 {
		rawID, after, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return 0, offset, err
		}
		if rawID < 0 || rawID == math.MaxInt32 {
			return 0, offset, fmt.Errorf("potion id %d out of range", rawID)
		}
		offset = after
		potionID = rawID + 1
	}
	if offset >= len(packet) {
		return 0, offset, fmt.Errorf("truncated potion color flag")
	}
	if packet[offset] != 0 {
		return 0, offset, errUnsupportedComponents // customColor
	}
	offset++
	count, after, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, offset, err
	}
	offset = after
	if count != 0 {
		return 0, offset, errUnsupportedComponents // customEffects
	}
	if offset >= len(packet) {
		return 0, offset, fmt.Errorf("truncated potion name flag")
	}
	if packet[offset] != 0 {
		return 0, offset, errUnsupportedComponents // customName
	}
	return potionID, offset + 1, nil
}

// ParseSwingArm 解析 Swing Arm（挥手）包，返回 InteractionHand（0 主手、1 副手）。
// 其他值在原版解码阶段即失败，因此这里一并拒绝。
func ParseSwingArm(packet []byte) (hand int, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSwingArm {
		return 0, fmt.Errorf("invalid swing arm packet")
	}
	rawHand, _, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, err
	}
	if rawHand != 0 && rawHand != 1 {
		return 0, fmt.Errorf("invalid swing hand %d", rawHand)
	}
	return int(rawHand), nil
}

// MaxChatMessageLength 是聊天消息的最大字符数（与 1.21.11 一致）。
const MaxChatMessageLength = 256

// ParseChatMessage 解析 Serverbound Chat Message 包中的消息文本。
// 时间戳、签名、消息确认等字段当前不需要，不予解析。
func ParseChatMessage(packet []byte) (string, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDChatMessage {
		return "", fmt.Errorf("invalid chat message packet")
	}
	message, _, err := readStringAt(packet, offset)
	if err != nil {
		return "", err
	}
	if len(message) > MaxChatMessageLength {
		return "", fmt.Errorf("chat message too long: %d", len(message))
	}
	return message, nil
}
