//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// PlayPacketIDTrackedWaypoint 是 1.21.11 ClientboundTrackedWaypointPacket 的 Play 阶段包 ID
// （minecraft:waypoint = 136 = 0x88）。
const PlayPacketIDTrackedWaypoint byte = 0x88

// WaypointOperation 对应 ClientboundTrackedWaypointPacket.Operation。
type WaypointOperation int32

const (
	WaypointOpTrack   WaypointOperation = 0
	WaypointOpUntrack WaypointOperation = 1
	WaypointOpUpdate  WaypointOperation = 2
)

// WaypointType 对应 TrackedWaypoint.Type。
type WaypointType int32

const (
	WaypointTypeEmpty   WaypointType = 0
	WaypointTypeVec3i   WaypointType = 1
	WaypointTypeChunk   WaypointType = 2
	WaypointTypeAzimuth WaypointType = 3
)

// WaypointIcon 对应原版 Waypoint.Icon（样式资源键 + 可选 24-bit RGB 颜色）。
type WaypointIcon struct {
	Style    string // 空字符串按 minecraft:default 编码
	HasColor bool
	Color    int32 // 24-bit 0xRRGGBB
}

// TrackedWaypoint 表示定位条中的一个路径点条目。
type TrackedWaypoint struct {
	UUID    [16]byte
	UseName bool
	Name    string
	Icon    WaypointIcon
	Type    WaypointType
	X, Y, Z int32
	ChunkX  int32
	ChunkZ  int32
	Azimuth float32
}

// EncodeTrackedWaypoint 编码 1.21.11 ClientboundTrackedWaypointPacket（0x88）。
func EncodeTrackedWaypoint(op WaypointOperation, wp TrackedWaypoint) []byte {
	style := wp.Icon.Style
	if style == "" {
		style = "minecraft:default"
	}
	size := 2 + varIntLen(int32(op)) + 1
	if wp.UseName {
		size += varIntLen(int32(len(wp.Name))) + len(wp.Name)
	} else {
		size += len(wp.UUID)
	}
	size += varIntLen(int32(len(style))) + len(style) + 1
	if wp.Icon.HasColor {
		size += 3
	}
	size += varIntLen(int32(wp.Type))
	switch wp.Type {
	case WaypointTypeVec3i:
		size += varIntLen(wp.X) + varIntLen(wp.Y) + varIntLen(wp.Z)
	case WaypointTypeChunk:
		size += varIntLen(wp.ChunkX) + varIntLen(wp.ChunkZ)
	case WaypointTypeAzimuth:
		size += 4
	}

	packet := AppendVarInt(make([]byte, 0, size), int32(PlayPacketIDTrackedWaypoint))
	packet = AppendVarInt(packet, int32(op))
	// Either<UUID, String>: true = left(UUID), false = right(String)
	if wp.UseName {
		packet = AppendBool(packet, false)
		packet = AppendString(packet, wp.Name)
	} else {
		packet = AppendBool(packet, true)
		packet = append(packet, wp.UUID[:]...)
	}
	packet = AppendString(packet, style)
	packet = AppendBool(packet, wp.Icon.HasColor)
	if wp.Icon.HasColor {
		packet = append(packet,
			byte((wp.Icon.Color>>16)&0xFF),
			byte((wp.Icon.Color>>8)&0xFF),
			byte(wp.Icon.Color&0xFF),
		)
	}
	packet = AppendVarInt(packet, int32(wp.Type))
	switch wp.Type {
	case WaypointTypeVec3i:
		packet = AppendVarInt(packet, wp.X)
		packet = AppendVarInt(packet, wp.Y)
		packet = AppendVarInt(packet, wp.Z)
	case WaypointTypeChunk:
		packet = AppendVarInt(packet, wp.ChunkX)
		packet = AppendVarInt(packet, wp.ChunkZ)
	case WaypointTypeAzimuth:
		packet = binary.BigEndian.AppendUint32(packet, math.Float32bits(wp.Azimuth))
	}
	return packet
}

// DecodeTrackedWaypoint 解码 1.21.11 ClientboundTrackedWaypointPacket（0x88）。
func DecodeTrackedWaypoint(packet []byte) (WaypointOperation, TrackedWaypoint, error) {
	var wp TrackedWaypoint
	pos := 0

	id, n, err := DecodeVarInt(packet[pos:])
	if err != nil {
		return 0, wp, err
	}
	pos += n
	if id != int32(PlayPacketIDTrackedWaypoint) {
		return 0, wp, fmt.Errorf("unexpected packet id 0x%02x", id)
	}
	opRaw, n, err := DecodeVarInt(packet[pos:])
	if err != nil {
		return 0, wp, err
	}
	pos += n
	if pos >= len(packet) {
		return 0, wp, fmt.Errorf("waypoint packet truncated at bool")
	}
	isUUID := packet[pos] != 0
	pos++
	if isUUID {
		if pos+16 > len(packet) {
			return 0, wp, fmt.Errorf("waypoint uuid truncated")
		}
		copy(wp.UUID[:], packet[pos:pos+16])
		pos += 16
	} else {
		wp.UseName = true
		l, n, err := DecodeVarInt(packet[pos:])
		if err != nil {
			return 0, wp, err
		}
		pos += n
		if l < 0 || pos+int(l) > len(packet) {
			return 0, wp, fmt.Errorf("waypoint string length %d out of range", l)
		}
		wp.Name = string(packet[pos : pos+int(l)])
		pos += int(l)
	}
	styleLen, n, err := DecodeVarInt(packet[pos:])
	if err != nil {
		return 0, wp, err
	}
	pos += n
	if styleLen < 0 || pos+int(styleLen) > len(packet) {
		return 0, wp, fmt.Errorf("waypoint string length %d out of range", styleLen)
	}
	wp.Icon.Style = string(packet[pos : pos+int(styleLen)])
	pos += int(styleLen)
	if pos >= len(packet) {
		return 0, wp, fmt.Errorf("waypoint packet truncated at bool")
	}
	wp.Icon.HasColor = packet[pos] != 0
	pos++
	if wp.Icon.HasColor {
		if pos+3 > len(packet) {
			return 0, wp, fmt.Errorf("waypoint color truncated")
		}
		wp.Icon.Color = int32(packet[pos])<<16 | int32(packet[pos+1])<<8 | int32(packet[pos+2])
		pos += 3
	}
	typeRaw, n, err := DecodeVarInt(packet[pos:])
	if err != nil {
		return 0, wp, err
	}
	pos += n
	wp.Type = WaypointType(typeRaw)
	switch wp.Type {
	case WaypointTypeEmpty:
	case WaypointTypeVec3i:
		if wp.X, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
		pos += n
		if wp.Y, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
		pos += n
		if wp.Z, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
	case WaypointTypeChunk:
		if wp.ChunkX, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
		pos += n
		if wp.ChunkZ, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
	case WaypointTypeAzimuth:
		if pos+4 > len(packet) {
			return 0, wp, fmt.Errorf("waypoint azimuth truncated")
		}
		wp.Azimuth = math.Float32frombits(binary.BigEndian.Uint32(packet[pos : pos+4]))
	default:
		return 0, wp, fmt.Errorf("unknown waypoint type %d", typeRaw)
	}
	return WaypointOperation(opRaw), wp, nil
}
