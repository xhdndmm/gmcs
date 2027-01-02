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

const r1801DefaultWaypointStyle = "minecraft:default"

// EncodeTrackedWaypoint 编码 1.21.11 ClientboundTrackedWaypointPacket（0x88）。
func EncodeTrackedWaypoint(op WaypointOperation, wp TrackedWaypoint) []byte {
	style := wp.Icon.Style
	if style == "" {
		style = r1801DefaultWaypointStyle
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

	packet := make([]byte, size)
	pos := r1801PutVarInt(packet, 0, int32(PlayPacketIDTrackedWaypoint))
	pos = r1801PutVarInt(packet, pos, int32(op))
	// Either<UUID, String>: true = left(UUID), false = right(String)
	if wp.UseName {
		packet[pos] = 0x00
		pos++
		pos = r1801PutString(packet, pos, wp.Name)
	} else {
		packet[pos] = 0x01
		pos++
		pos += copy(packet[pos:], wp.UUID[:])
	}
	pos = r1801PutString(packet, pos, style)
	if wp.Icon.HasColor {
		packet[pos] = 0x01
		packet[pos+1] = byte((wp.Icon.Color >> 16) & 0xFF)
		packet[pos+2] = byte((wp.Icon.Color >> 8) & 0xFF)
		packet[pos+3] = byte(wp.Icon.Color & 0xFF)
		pos += 4
	} else {
		packet[pos] = 0x00
		pos++
	}
	pos = r1801PutVarInt(packet, pos, int32(wp.Type))
	switch wp.Type {
	case WaypointTypeVec3i:
		pos = r1801PutVarInt(packet, pos, wp.X)
		pos = r1801PutVarInt(packet, pos, wp.Y)
		r1801PutVarInt(packet, pos, wp.Z)
	case WaypointTypeChunk:
		pos = r1801PutVarInt(packet, pos, wp.ChunkX)
		r1801PutVarInt(packet, pos, wp.ChunkZ)
	case WaypointTypeAzimuth:
		binary.BigEndian.PutUint32(packet[pos:pos+4], math.Float32bits(sanitizeFiniteFloat32(wp.Azimuth)))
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
	if opRaw < int32(WaypointOpTrack) || opRaw > int32(WaypointOpUpdate) {
		return 0, wp, fmt.Errorf("unknown waypoint operation %d", opRaw)
	}
	if pos >= len(packet) {
		return 0, wp, fmt.Errorf("waypoint packet truncated at bool")
	}
	if packet[pos] > 1 {
		return 0, wp, fmt.Errorf("invalid waypoint bool byte %d", packet[pos])
	}
	isUUID := packet[pos] == 1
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
	styleBytes := packet[pos : pos+int(styleLen)]
	if int(styleLen) == len(r1801DefaultWaypointStyle) && string(styleBytes) == r1801DefaultWaypointStyle {
		wp.Icon.Style = r1801DefaultWaypointStyle
	} else {
		wp.Icon.Style = string(styleBytes)
	}
	pos += int(styleLen)
	if pos >= len(packet) {
		return 0, wp, fmt.Errorf("waypoint packet truncated at bool")
	}
	if packet[pos] > 1 {
		return 0, wp, fmt.Errorf("invalid waypoint color flag %d", packet[pos])
	}
	wp.Icon.HasColor = packet[pos] == 1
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
		pos += n
	case WaypointTypeChunk:
		if wp.ChunkX, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
		pos += n
		if wp.ChunkZ, n, err = DecodeVarInt(packet[pos:]); err != nil {
			return 0, wp, err
		}
		pos += n
	case WaypointTypeAzimuth:
		if pos+4 > len(packet) {
			return 0, wp, fmt.Errorf("waypoint azimuth truncated")
		}
		wp.Azimuth = math.Float32frombits(binary.BigEndian.Uint32(packet[pos : pos+4]))
		if math.IsNaN(float64(wp.Azimuth)) || math.IsInf(float64(wp.Azimuth), 0) {
			return 0, wp, fmt.Errorf("non-finite waypoint azimuth")
		}
		pos += 4
	default:
		return 0, wp, fmt.Errorf("unknown waypoint type %d", typeRaw)
	}
	if pos != len(packet) {
		return 0, wp, fmt.Errorf("waypoint packet has %d trailing bytes", len(packet)-pos)
	}
	return WaypointOperation(opRaw), wp, nil
}
