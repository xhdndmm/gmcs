//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
	"sort"
)

// PlayPacketIDBlockEntityData 是 Block Entity Data（clientbound，0x06）。
const PlayPacketIDBlockEntityData = 0x06

// movingPistonBlockEntityType 是 minecraft:block_entity_type 中
// minecraft:moving_piston 的静态 ID（官方 registries 报告）。
const movingPistonBlockEntityType = 156

// EncodeMovingPistonBlockEntity 编码 PistonMovingBlockEntity 的
// Block Entity Data 包。NBT 结构与 1.21.11 PistonMovingBlockEntity.saveAdditional
// 一致：blockState（Name/Properties）、progress、extending、source。
// progress=0 表示动画起点；客户端根据服务端后续方块更新完成落地。
func EncodeMovingPistonBlockEntity(x, y, z int, blockName string, props map[string]string, progress float32, extending, source bool) []byte {
	nbt := []byte{0x0A} // 网络 NBT 根 Compound（无名）

	nbt = appendNamedCompound(nbt, "blockState")
	nbt = appendNamedString(nbt, "Name", blockName)
	if len(props) > 0 {
		keys := make([]string, 0, len(props))
		for key := range props {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		nbt = appendNamedCompound(nbt, "Properties")
		for _, key := range keys {
			nbt = appendNamedString(nbt, key, props[key])
		}
		nbt = append(nbt, 0x00) // Properties End
	}
	nbt = append(nbt, 0x00) // blockState End
	nbt = appendNamedFloat(nbt, "progress", progress)
	nbt = appendNamedByte(nbt, "extending", boolByte(extending))
	nbt = appendNamedByte(nbt, "source", boolByte(source))
	nbt = append(nbt, 0x00) // 根 End

	packet := AppendVarInt(nil, int32(PlayPacketIDBlockEntityData))
	packet = appendInt32BE(packet, int32(x))
	packet = appendInt32BE(packet, int32(y))
	packet = appendInt32BE(packet, int32(z))
	packet = AppendVarInt(packet, movingPistonBlockEntityType)
	packet = append(packet, nbt...)
	return packet
}

func boolByte(value bool) byte {
	if value {
		return 1
	}
	return 0
}

func appendNamedCompound(dst []byte, name string) []byte {
	dst = append(dst, 0x0A)
	return appendNBTName(dst, name)
}

func appendNamedString(dst []byte, name, value string) []byte {
	dst = append(dst, 0x08)
	dst = appendNBTName(dst, name)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(value)))
	return append(dst, value...)
}

func appendNamedFloat(dst []byte, name string, value float32) []byte {
	dst = append(dst, 0x05)
	dst = appendNBTName(dst, name)
	return binary.BigEndian.AppendUint32(dst, math.Float32bits(value))
}

func appendNamedByte(dst []byte, name string, value byte) []byte {
	dst = append(dst, 0x01)
	dst = appendNBTName(dst, name)
	return append(dst, value)
}

func appendNBTName(dst []byte, name string) []byte {
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(name)))
	return append(dst, name...)
}

func appendInt32BE(dst []byte, value int32) []byte {
	return binary.BigEndian.AppendUint32(dst, uint32(value))
}
