//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ParsePlayerPosition 解析 Player Position（0x1D）包的坐标与着地标志。
// 着地标志来自末尾 flags 字节的 bit 0x01，用于跟踪下落与摔落伤害。
func ParsePlayerPosition(packet []byte) (x, y, z float64, onGround bool, err error) {
	if len(packet) == 26 && packet[0] == PlayServerboundPacketIDPlayerPosition {
		_ = packet[25]
		x = math.Float64frombits(binary.BigEndian.Uint64(packet[1:9]))
		y = math.Float64frombits(binary.BigEndian.Uint64(packet[9:17]))
		z = math.Float64frombits(binary.BigEndian.Uint64(packet[17:25]))
		if !isFinite(x) || !isFinite(y) || !isFinite(z) {
			return 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
		}
		return x, y, z, packet[25]&0x01 != 0, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerPosition {
		return 0, 0, 0, false, fmt.Errorf("invalid player position packet")
	}
	if len(packet)-offset < 25 {
		return 0, 0, 0, false, fmt.Errorf("truncated player position packet")
	}
	x, offset, _ = DecodeFloat64(packet, offset)
	y, offset, _ = DecodeFloat64(packet, offset)
	z, offset, _ = DecodeFloat64(packet, offset)
	flags := packet[offset]
	if offset+1 != len(packet) {
		return 0, 0, 0, false, fmt.Errorf("player position packet has %d trailing bytes", len(packet)-offset-1)
	}
	if !isFinite(x) || !isFinite(y) || !isFinite(z) {
		return 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return x, y, z, flags&0x01 != 0, nil
}

// ParsePlayerPositionRotation 解析 Player Position and Rotation（0x1E）包。
func ParsePlayerPositionRotation(packet []byte) (x, y, z float64, yaw, pitch float32, onGround bool, err error) {
	if len(packet) == 34 && packet[0] == PlayServerboundPacketIDPlayerPositionRotation {
		_ = packet[33]
		x = math.Float64frombits(binary.BigEndian.Uint64(packet[1:9]))
		y = math.Float64frombits(binary.BigEndian.Uint64(packet[9:17]))
		z = math.Float64frombits(binary.BigEndian.Uint64(packet[17:25]))
		yaw = math.Float32frombits(binary.BigEndian.Uint32(packet[25:29]))
		pitch = math.Float32frombits(binary.BigEndian.Uint32(packet[29:33]))
		if !isFinite(x) || !isFinite(y) || !isFinite(z) || !isFinite32(yaw) || !isFinite32(pitch) {
			return 0, 0, 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
		}
		return x, y, z, yaw, pitch, packet[33]&0x01 != 0, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerPositionRotation {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("invalid player position rotation packet")
	}
	if len(packet)-offset < 33 {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("truncated player position rotation packet")
	}
	x, offset, _ = DecodeFloat64(packet, offset)
	y, offset, _ = DecodeFloat64(packet, offset)
	z, offset, _ = DecodeFloat64(packet, offset)
	yaw, offset, _ = DecodeFloat32(packet, offset)
	pitch, offset, _ = DecodeFloat32(packet, offset)
	flags := packet[offset]
	if offset+1 != len(packet) {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("player position rotation packet has %d trailing bytes", len(packet)-offset-1)
	}
	if !isFinite(x) || !isFinite(y) || !isFinite(z) || !isFinite32(yaw) || !isFinite32(pitch) {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return x, y, z, yaw, pitch, flags&0x01 != 0, nil
}

// ParsePlayerRotation 解析 Player Rotation（0x1F）包：yaw/pitch 与末尾 flags 字节。
// flags 的 bit 0x01 是着地标志（与位置包同义），供挖掘速度等按原版 Player.onGround
// 判定的路径使用；缺少该字节即视为截断包。bit 0x02（水平碰撞）原版只用在客户端
// 预测里，服务端不采信，读到后不使用。
func ParsePlayerRotation(packet []byte) (yaw, pitch float32, onGround bool, err error) {
	if len(packet) == 10 && packet[0] == PlayServerboundPacketIDPlayerRotation {
		_ = packet[9]
		yaw = math.Float32frombits(binary.BigEndian.Uint32(packet[1:5]))
		pitch = math.Float32frombits(binary.BigEndian.Uint32(packet[5:9]))
		if !isFinite32(yaw) || !isFinite32(pitch) {
			return 0, 0, false, fmt.Errorf("non-finite coordinate")
		}
		return yaw, pitch, packet[9]&0x01 != 0, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerRotation {
		return 0, 0, false, fmt.Errorf("invalid player rotation packet")
	}
	if len(packet)-offset < 9 {
		return 0, 0, false, fmt.Errorf("truncated player rotation packet")
	}
	yaw, offset, _ = DecodeFloat32(packet, offset)
	pitch, offset, _ = DecodeFloat32(packet, offset)
	flags := packet[offset]
	if offset+1 != len(packet) {
		return 0, 0, false, fmt.Errorf("player rotation packet has %d trailing bytes", len(packet)-offset-1)
	}
	if !isFinite32(yaw) || !isFinite32(pitch) {
		return 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return yaw, pitch, flags&0x01 != 0, nil
}

// isFinite 报告 float64 是否为有限值（非 NaN/Inf），单次位运算避免多次分支。
func isFinite(v float64) bool {
	return math.Float64bits(v)&0x7FF0000000000000 != 0x7FF0000000000000
}

// isFinite32 报告 float32 是否为有限值（非 NaN/Inf），单次位运算避免转 float64。
func isFinite32(v float32) bool {
	return math.Float32bits(v)&0x7F800000 != 0x7F800000
}
