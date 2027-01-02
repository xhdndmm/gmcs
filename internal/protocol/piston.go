//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
	"slices"

	"gmcs/internal/registry"
)

// PlayPacketIDBlockEntityData 是 Block Entity Data（clientbound，0x06）。
const PlayPacketIDBlockEntityData = 0x06

// movingPistonBlockEntityType 返回 minecraft:block_entity_type 注册表中
// minecraft:piston 的静态 ID（1.21.11 为 11）。移动活塞的方块实体类型是
// BlockEntityType.PISTON，而不是方块注册表里的 minecraft:moving_piston。
func movingPistonBlockEntityType() int32 {
	id, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:piston")
	if !ok {
		return 0
	}
	return id
}

// directionData3d 把水平/竖直朝向换算为原版 Direction 的 3D data 值
// （down 0、up 1、north 2、south 3、west 4、east 5），用于
// PistonMovingBlockEntity 的 facing 字段（Codec.BYTE）。
func directionData3d(facing string) byte {
	switch facing {
	case "up":
		return 1
	case "north":
		return 2
	case "south":
		return 3
	case "west":
		return 4
	case "east":
		return 5
	default: // down
		return 0
	}
}

// EncodeMovingPistonBlockEntity 编码 PistonMovingBlockEntity 的
// Block Entity Data 包。1.21.11 的线格式为：
//
//	Block Position: 8 字节打包 Position（不是 3 个 int32）
//	Block Entity Type: VarInt（minecraft:block_entity_type 注册表 ID）
//	NBT: 无名根 Compound（网络 NBT）
//
// NBT 内容与 PistonMovingBlockEntity.saveAdditional 一致：blockState
// （Name/Properties）、facing（byte）、progress、extending、source。
// progress=0 表示动画起点；客户端根据服务端后续方块更新完成落地。
func EncodeMovingPistonBlockEntity(x, y, z int, facing, blockName string, props map[string]string, progress float32, extending, source bool) []byte {
	blockEntityType := movingPistonBlockEntityType()
	size := 1 + 8 + varIntLen(blockEntityType) + 73 + len(blockName)
	var stackKeys [8]string
	var keys []string
	if len(props) > 0 {
		if len(props) <= len(stackKeys) {
			keys = stackKeys[:0]
		} else {
			keys = make([]string, 0, len(props))
		}
		size += 14 // Properties compound header (13) + end (1)
		for key, val := range props {
			keys = append(keys, key)
			size += 5 + len(key) + len(val)
		}
		slices.Sort(keys)
	}

	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDBlockEntityData)
	packet = AppendInt64(packet, PackPosition(x, y, z))
	packet = AppendVarInt(packet, blockEntityType)

	packet = append(packet, 0x0A) // 网络 NBT 根 Compound（无名）
	packet = appendNamedCompound(packet, "blockState")
	packet = appendNamedString(packet, "Name", blockName)
	if len(keys) > 0 {
		packet = appendNamedCompound(packet, "Properties")
		for _, key := range keys {
			packet = appendNamedString(packet, key, props[key])
		}
		packet = append(packet, 0x00) // Properties End
	}
	packet = append(packet, 0x00) // blockState End
	packet = appendNamedByte(packet, "facing", directionData3d(facing))
	packet = appendNamedFloat(packet, "progress", progress)
	packet = appendNamedByte(packet, "extending", boolByte(extending))
	packet = appendNamedByte(packet, "source", boolByte(source))
	return append(packet, 0x00) // 根 End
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
	if len(value) > math.MaxUint16 {
		value = value[:math.MaxUint16]
	}
	dst = append(dst, 0x08)
	dst = appendNBTName(dst, name)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(value)))
	return append(dst, value...)
}

func appendNamedFloat(dst []byte, name string, value float32) []byte {
	dst = append(dst, 0x05)
	dst = appendNBTName(dst, name)
	return binary.BigEndian.AppendUint32(dst, math.Float32bits(sanitizeFiniteFloat32(value)))
}

func appendNamedByte(dst []byte, name string, value byte) []byte {
	dst = append(dst, 0x01)
	dst = appendNBTName(dst, name)
	return append(dst, value)
}

func appendNBTName(dst []byte, name string) []byte {
	if len(name) > math.MaxUint16 {
		name = name[:math.MaxUint16]
	}
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(name)))
	return append(dst, name...)
}
