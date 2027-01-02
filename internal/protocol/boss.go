//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "math"

// Boss Event（1.21.11 clientbound 0x09）编码。
//
// 字段（官方 ClientboundBossEventPacket）：
//
//	UUID       16 字节
//	action     VarInt（0 add / 1 remove / 2 update health / 3 update title /
//	                    4 update style / 5 update properties）
//	add        title（网络 NBT 文本组件）、health（f32）、color（VarInt）、
//	           overlay（VarInt）、flags（u8）
//	update health  f32
//	update title   title（网络 NBT 文本组件）
//	update style   color（VarInt）、overlay（VarInt）
//
// 原版文本组件使用 ComponentSerialization.STREAM_CODEC（网络 NBT），
// 与 System Chat / Player Combat Kill 一致。
const (
	// PlayPacketIDBossEvent 是 Boss Event（官方名 minecraft:boss_event）。
	PlayPacketIDBossEvent = 0x09

	BossBarActionAdd        = 0
	BossBarActionRemove     = 1
	BossBarActionHealth     = 2
	BossBarActionTitle      = 3
	BossBarActionStyle      = 4
	BossBarActionProperties = 5

	// BossBarColorPink/Blue/Red/Green/Yellow/Purple/White 是协议枚举顺序。
	BossBarColorPink   = 0
	BossBarColorBlue   = 1
	BossBarColorRed    = 2
	BossBarColorGreen  = 3
	BossBarColorYellow = 4
	BossBarColorPurple = 5
	BossBarColorWhite  = 6

	// BossBarOverlayProgress/Notched6/Notched10/Notched12/Notched20。
	BossBarOverlayProgress  = 0
	BossBarOverlayNotched6  = 1
	BossBarOverlayNotched10 = 2
	BossBarOverlayNotched12 = 3
	BossBarOverlayNotched20 = 4

	// BossBarFlagDarkenSky/PlayBossMusic/CreateWorldFog 是 flags 位。
	BossBarFlagDarkenSky      = 1 << 0
	BossBarFlagPlayBossMusic  = 1 << 1
	BossBarFlagCreateWorldFog = 1 << 2
)

func appendBossBarUUID(packet []byte, uuid [16]byte) []byte {
	return append(packet, uuid[:]...)
}

// EncodeBossBarAdd 编码添加 Boss 条目的包。
// titleNBT 必须是完整编码的网络 NBT 文本组件（例如 AppendNBTString/
// AppendNBTTranslatable 的返回值）。
func EncodeBossBarAdd(uuid [16]byte, titleNBT []byte, health float32, color, overlay int32, flags uint8) []byte {
	size := 23 + len(titleNBT) + varIntLen(color) + varIntLen(overlay)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionAdd)
	packet = append(packet, titleNBT...)
	packet = AppendFloat32(packet, clampBossBarHealth(health))
	packet = AppendVarInt(packet, color)
	packet = AppendVarInt(packet, overlay)
	return append(packet, flags)
}

// EncodeBossBarAddString 编码添加条目，标题使用纯文本 NBT String。
func EncodeBossBarAddString(uuid [16]byte, title string, health float32, color, overlay int32, flags uint8) []byte {
	if len(title) > 0xFFFF {
		title = truncateUTF8(title, 0xFFFF)
	}
	size := 23 + 3 + len(title) + varIntLen(color) + varIntLen(overlay)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionAdd)
	packet = AppendNBTString(packet, title)
	packet = AppendFloat32(packet, clampBossBarHealth(health))
	packet = AppendVarInt(packet, color)
	packet = AppendVarInt(packet, overlay)
	return append(packet, flags)
}

// EncodeBossBarAddTranslatable 编码添加条目，标题使用 translate 组件。
func EncodeBossBarAddTranslatable(uuid [16]byte, key string, health float32, color, overlay int32, flags uint8) []byte {
	if len(key) > 0xFFFF {
		key = truncateUTF8(key, 0xFFFF)
	}
	size := 23 + 16 + len(key) + varIntLen(color) + varIntLen(overlay)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionAdd)
	packet = AppendNBTTranslatable(packet, key)
	packet = AppendFloat32(packet, clampBossBarHealth(health))
	packet = AppendVarInt(packet, color)
	packet = AppendVarInt(packet, overlay)
	return append(packet, flags)
}

// EncodeBossBarRemove 编码移除条目。
func EncodeBossBarRemove(uuid [16]byte) []byte {
	packet := make([]byte, 0, 18)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	return append(packet, BossBarActionRemove)
}

// EncodeBossBarHealth 编码更新生命值（0..1）。
func EncodeBossBarHealth(uuid [16]byte, health float32) []byte {
	packet := make([]byte, 0, 22)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionHealth)
	return AppendFloat32(packet, clampBossBarHealth(health))
}

// EncodeBossBarTitle 编码更新标题（titleNBT 为完整网络 NBT 组件）。
func EncodeBossBarTitle(uuid [16]byte, titleNBT []byte) []byte {
	packet := make([]byte, 0, 18+len(titleNBT))
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionTitle)
	return append(packet, titleNBT...)
}

// EncodeBossBarStyle 编码更新颜色与分段样式。
func EncodeBossBarStyle(uuid [16]byte, color, overlay int32) []byte {
	packet := make([]byte, 0, 18+varIntLen(color)+varIntLen(overlay))
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionStyle)
	packet = AppendVarInt(packet, color)
	return AppendVarInt(packet, overlay)
}

// EncodeBossBarProperties 编码更新 flags。
func EncodeBossBarProperties(uuid [16]byte, flags uint8) []byte {
	packet := make([]byte, 0, 19)
	packet = append(packet, PlayPacketIDBossEvent)
	packet = appendBossBarUUID(packet, uuid)
	packet = append(packet, BossBarActionProperties)
	return append(packet, flags)
}

func clampBossBarHealth(value float32) float32 {
	if math.IsNaN(float64(value)) || value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}
