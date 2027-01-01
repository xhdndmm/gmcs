//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 本文件实现 1.21.11（协议 774）Play 阶段中“客户端状态调整”类 clientbound 包：
// 世界边界（中心/插值尺寸/尺寸/警告延迟/警告距离）、相机、区块缓存半径、
// 模拟距离、打开书本与 Ping。字段顺序与官方 StreamCodec 一致。

// 1.21.11（协议 774）Play 阶段客户端状态包的包 ID。
const (
	// PlayPacketIDOpenBook 是 Open Book（官方名 minecraft:open_book）。
	PlayPacketIDOpenBook = 0x38
	// PlayPacketIDPing 是 Ping（官方名 minecraft:ping），负载为定长 int32，
	// 与 Pong Response（0x3C，int64）不是同一个包。
	PlayPacketIDPing = 0x3B
	// PlayPacketIDSetBorderCenter 是 Set Border Center（官方名
	// minecraft:set_border_center）。
	PlayPacketIDSetBorderCenter = 0x56
	// PlayPacketIDSetBorderLerpSize 是 Set Border Lerp Size（官方名
	// minecraft:set_border_lerp_size）。
	PlayPacketIDSetBorderLerpSize = 0x57
	// PlayPacketIDSetBorderSize 是 Set Border Size（官方名
	// minecraft:set_border_size）。
	PlayPacketIDSetBorderSize = 0x58
	// PlayPacketIDSetBorderWarningDelay 是 Set Border Warning Delay（官方名
	// minecraft:set_border_warning_delay）。
	PlayPacketIDSetBorderWarningDelay = 0x59
	// PlayPacketIDSetBorderWarningDistance 是 Set Border Warning Distance（官方名
	// minecraft:set_border_warning_distance）。
	PlayPacketIDSetBorderWarningDistance = 0x5A
	// PlayPacketIDSetCamera 是 Set Camera（官方名 minecraft:set_camera）。
	PlayPacketIDSetCamera = 0x5B
	// PlayPacketIDSetChunkCacheRadius 是 Set Chunk Cache Radius（官方名
	// minecraft:set_chunk_cache_radius）。
	PlayPacketIDSetChunkCacheRadius = 0x5D
	// PlayPacketIDSetSimulationDistance 是 Set Simulation Distance（官方名
	// minecraft:set_simulation_distance）。
	PlayPacketIDSetSimulationDistance = 0x6D
)

// EncodeOpenBook 编码 Open Book 包：hand 是 InteractionHand 的枚举序号
// （0 主手、1 副手），使用 VarInt 编码。
func EncodeOpenBook(hand int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(hand))
	packet = AppendVarInt(packet, PlayPacketIDOpenBook)
	return AppendVarInt(packet, hand)
}

// EncodePing 编码 Play 阶段的 Ping 包：id 为定长 int32（不是 VarInt），
// 客户端收到后以 serverbound pong（int32 原样回声）响应。
func EncodePing(id int32) []byte {
	packet := make([]byte, 0, 5)
	packet = AppendVarInt(packet, PlayPacketIDPing)
	return AppendInt32(packet, id)
}

// EncodeSetBorderCenter 编码 Set Border Center 包：x、z 均为定长 double。
func EncodeSetBorderCenter(x, z float64) []byte {
	packet := make([]byte, 0, 17)
	packet = AppendVarInt(packet, PlayPacketIDSetBorderCenter)
	packet = AppendFloat64(packet, x)
	return AppendFloat64(packet, z)
}

// EncodeSetBorderLerpSize 编码 Set Border Lerp Size 包：oldSize/newSize 为
// 定长 double，lerpTime 是 VarLong（毫秒，0 表示立即生效）。
func EncodeSetBorderLerpSize(oldSize, newSize float64, lerpTime int64) []byte {
	packet := make([]byte, 0, 17+varLongLen(lerpTime))
	packet = AppendVarInt(packet, PlayPacketIDSetBorderLerpSize)
	packet = AppendFloat64(packet, oldSize)
	packet = AppendFloat64(packet, newSize)
	return appendF39S2CVarLong(packet, lerpTime)
}

// EncodeSetBorderSize 编码 Set Border Size 包：单个定长 double。
func EncodeSetBorderSize(size float64) []byte {
	packet := make([]byte, 0, 9)
	packet = AppendVarInt(packet, PlayPacketIDSetBorderSize)
	return AppendFloat64(packet, size)
}

// EncodeSetBorderWarningDelay 编码 Set Border Warning Delay 包：
// 警告开始的剩余时间（tick），使用 VarInt。
func EncodeSetBorderWarningDelay(delay int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(delay))
	packet = AppendVarInt(packet, PlayPacketIDSetBorderWarningDelay)
	return AppendVarInt(packet, delay)
}

// EncodeSetBorderWarningDistance 编码 Set Border Warning Distance 包：
// 距离边界多少方块开始出现警告染色，使用 VarInt。
func EncodeSetBorderWarningDistance(distance int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(distance))
	packet = AppendVarInt(packet, PlayPacketIDSetBorderWarningDistance)
	return AppendVarInt(packet, distance)
}

// EncodeSetCamera 编码 Set Camera 包：entityID 是客户端视角跟随的实体，
// 使用 VarInt；传玩家自身实体 ID 可恢复第一人称视角。
func EncodeSetCamera(entityID int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(entityID))
	packet = AppendVarInt(packet, PlayPacketIDSetCamera)
	return AppendVarInt(packet, entityID)
}

// EncodeSetChunkCacheRadius 编码 Set Chunk Cache Radius 包：客户端区块缓存
// 半径（区块数），使用 VarInt。
func EncodeSetChunkCacheRadius(radius int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(radius))
	packet = AppendVarInt(packet, PlayPacketIDSetChunkCacheRadius)
	return AppendVarInt(packet, radius)
}

// EncodeSetSimulationDistance 编码 Set Simulation Distance 包：客户端本地
// 实体/方块刻模拟距离（区块数），使用 VarInt。
func EncodeSetSimulationDistance(distance int32) []byte {
	packet := make([]byte, 0, 1+varIntLen(distance))
	packet = AppendVarInt(packet, PlayPacketIDSetSimulationDistance)
	return AppendVarInt(packet, distance)
}

// varLongLen 返回 int64 的 VarLong 编码字节数（负数固定为 10 字节）。
func varLongLen(value int64) int {
	encoded := uint64(value)
	n := 1
	for encoded > 0x7f {
		n++
		encoded >>= 7
	}
	return n
}

// appendF39S2CVarLong 追加 VarLong 编码：与 VarInt 相同的 7 位分组，但按 uint64
// 处理，使负值固定占 10 字节（原版 FriendlyByteBuf.writeVarLong 的补码语义）。
func appendF39S2CVarLong(dst []byte, value int64) []byte {
	encoded := uint64(value)
	for encoded > 0x7f {
		dst = append(dst, byte(encoded&0x7f)|0x80)
		encoded >>= 7
	}
	return append(dst, byte(encoded&0x7f))
}
