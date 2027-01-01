//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 标题/副标题/动作栏与标题动画包（1.21.11 协议 774）。
const (
	// PlayPacketIDClearTitles 是 Clear Titles（官方名 minecraft:clear_titles）。
	PlayPacketIDClearTitles = 0x0E
	// PlayPacketIDSetActionBarText 是 Set Action Bar Text。
	PlayPacketIDSetActionBarText = 0x55
	// PlayPacketIDSetSubtitleText 是 Set Subtitle Text。
	PlayPacketIDSetSubtitleText = 0x6E
	// PlayPacketIDSetTitleText 是 Set Title Text。
	PlayPacketIDSetTitleText = 0x70
	// PlayPacketIDSetTitlesAnimation 是 Set Titles Animation。
	PlayPacketIDSetTitlesAnimation = 0x71
)

// EncodeClearTitles 编码 Clear Titles 包。resetTimes 对应原版
// ClientboundClearTitlesPacket.resetTimes：/title reset 为 true（同时把
// 标题动画时间恢复默认），/title clear 为 false。
func EncodeClearTitles(resetTimes bool) []byte {
	var b byte
	if resetTimes {
		b = 1
	}
	return []byte{PlayPacketIDClearTitles, b}
}

// EncodeSetTitleText 编码标题组件（componentNBT 为网络 NBT 组件）。
func EncodeSetTitleText(componentNBT []byte) []byte {
	packet := make([]byte, 0, varIntLen(PlayPacketIDSetTitleText)+len(componentNBT))
	packet = AppendVarInt(packet, int32(PlayPacketIDSetTitleText))
	return append(packet, componentNBT...)
}

// EncodeSetSubtitleText 编码副标题组件。
func EncodeSetSubtitleText(componentNBT []byte) []byte {
	packet := make([]byte, 0, varIntLen(PlayPacketIDSetSubtitleText)+len(componentNBT))
	packet = AppendVarInt(packet, int32(PlayPacketIDSetSubtitleText))
	return append(packet, componentNBT...)
}

// EncodeSetActionBarText 编码动作栏组件。
func EncodeSetActionBarText(componentNBT []byte) []byte {
	packet := make([]byte, 0, varIntLen(PlayPacketIDSetActionBarText)+len(componentNBT))
	packet = AppendVarInt(packet, int32(PlayPacketIDSetActionBarText))
	return append(packet, componentNBT...)
}

// EncodeSetTitlesAnimation 编码标题淡入/停留/淡出（tick）。
func EncodeSetTitlesAnimation(fadeIn, stay, fadeOut int32) []byte {
	packet := make([]byte, 0, varIntLen(PlayPacketIDSetTitlesAnimation)+12)
	packet = AppendVarInt(packet, int32(PlayPacketIDSetTitlesAnimation))
	packet = AppendInt32(packet, fadeIn)
	packet = AppendInt32(packet, stay)
	packet = AppendInt32(packet, fadeOut)
	return packet
}
