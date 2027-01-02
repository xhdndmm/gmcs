//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// Map Item Data（1.21.11 clientbound 0x31）编码。
//
// 字段（官方 ClientboundMapItemDataPacket）：
//
//	mapId      VarInt
//	scale      i8
//	locked     bool
//	icons      可选：bool present + VarInt count + 每项 MapIcon
//	colorPatch 可选：首字节 width；0 表示不存在；否则 width、height、
//	           startX、startY（各 i8）+ VarInt 长度 + 颜色字节。
//
// MapIcon：VarInt type + i8 x + i8 z + i8 direction + 可选文本组件。
// 颜色按行优先（x 变化最快）写入 width×height 个值；gmcs 的地图维护
// 128×128 的当前缩放级别像素。
const (
	// PlayPacketIDMapItemData 是 Map Item Data（官方名 minecraft:map_item_data）。
	PlayPacketIDMapItemData = 0x31
)

// MapIcon 是地图上的一个图标（玩家标记、旗帜等）。
type MapIcon struct {
	Type      int32
	X, Z      int8
	Direction int8
	// DisplayName 是可选的网络 NBT 文本组件；nil 表示不显示名称。
	DisplayName []byte
}

// MapPatch 是一次颜色补丁。
type MapPatch struct {
	Columns, Rows byte
	X, Z          byte
	Colors        []byte
}

// EncodeMapItemData 编码地图更新。icons 为 nil 时不发送图标数组；
// patch 为 nil 时不发送颜色补丁。
func EncodeMapItemData(mapID int32, scale int8, locked bool, icons []MapIcon, patch *MapPatch) []byte {
	size := varIntLen(PlayPacketIDMapItemData) + varIntLen(mapID) + 2
	if icons == nil {
		size++
	} else {
		size += 1 + varIntLen(int32(len(icons)))
		for _, icon := range icons {
			size += varIntLen(icon.Type) + 4
			if icon.DisplayName != nil {
				size += len(icon.DisplayName)
			}
		}
	}
	if patch == nil {
		size++
	} else {
		size += 4 + varIntLen(int32(len(patch.Colors))) + len(patch.Colors)
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDMapItemData))
	packet = AppendVarInt(packet, mapID)
	packet = append(packet, byte(scale))
	packet = AppendBool(packet, locked)
	if icons == nil {
		packet = AppendBool(packet, false)
	} else {
		packet = AppendBool(packet, true)
		packet = AppendVarInt(packet, int32(len(icons)))
		for _, icon := range icons {
			packet = AppendVarInt(packet, icon.Type)
			packet = append(packet, byte(icon.X), byte(icon.Z), byte(icon.Direction))
			if icon.DisplayName == nil {
				packet = AppendBool(packet, false)
			} else {
				packet = AppendBool(packet, true)
				packet = append(packet, icon.DisplayName...)
			}
		}
	}
	if patch == nil || patch.Columns == 0 || patch.Rows == 0 || len(patch.Colors) != int(patch.Columns)*int(patch.Rows) {
		// 颜色补丁的 Optional 没有独立 present 布尔：首个 width 字节为 0
		// 表示不存在（官方 fmw$c codec）。
		return append(packet, 0)
	}
	// 字段顺序是 width、height、startX、startY；随后是带 VarInt 长度前缀
	// 的颜色数组。
	packet = append(packet, patch.Columns, patch.Rows, patch.X, patch.Z)
	packet = AppendVarInt(packet, int32(len(patch.Colors)))
	return append(packet, patch.Colors...)
}
