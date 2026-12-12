//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
	"sort"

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
	nbt = appendNamedByte(nbt, "facing", directionData3d(facing))
	nbt = appendNamedFloat(nbt, "progress", progress)
	nbt = appendNamedByte(nbt, "extending", boolByte(extending))
	nbt = appendNamedByte(nbt, "source", boolByte(source))
	nbt = append(nbt, 0x00) // 根 End

	packet := AppendVarInt(nil, int32(PlayPacketIDBlockEntityData))
	packet = AppendInt64(packet, PackPosition(x, y, z))
	packet = AppendVarInt(packet, movingPistonBlockEntityType())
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
