//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"fmt"
	"math"
)

// ParsePlayerPosition 解析 Player Position（0x1D）包的坐标与着地标志。
// 着地标志来自末尾 flags 字节的 bit 0x01，用于跟踪下落与摔落伤害。
func ParsePlayerPosition(packet []byte) (x, y, z float64, onGround bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerPosition {
		return 0, 0, 0, false, fmt.Errorf("invalid player position packet")
	}
	if x, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, false, err
	}
	if y, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, false, err
	}
	if z, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, false, err
	}
	if offset >= len(packet) {
		return 0, 0, 0, false, fmt.Errorf("truncated player position packet")
	}
	flags := packet[offset]
	if !isFinite(x) || !isFinite(y) || !isFinite(z) {
		return 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return x, y, z, flags&0x01 != 0, nil
}

// ParsePlayerPositionRotation 解析 Player Position and Rotation（0x1E）包。
func ParsePlayerPositionRotation(packet []byte) (x, y, z float64, yaw, pitch float32, onGround bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerPositionRotation {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("invalid player position rotation packet")
	}
	if x, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, 0, 0, false, err
	}
	if y, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, 0, 0, false, err
	}
	if z, offset, err = DecodeFloat64(packet, offset); err != nil {
		return 0, 0, 0, 0, 0, false, err
	}
	if yaw, offset, err = DecodeFloat32(packet, offset); err != nil {
		return 0, 0, 0, 0, 0, false, err
	}
	if pitch, offset, err = DecodeFloat32(packet, offset); err != nil {
		return 0, 0, 0, 0, 0, false, err
	}
	if offset >= len(packet) {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("truncated player position rotation packet")
	}
	flags := packet[offset]
	if !isFinite(x) || !isFinite(y) || !isFinite(z) || !isFinite(float64(yaw)) || !isFinite(float64(pitch)) {
		return 0, 0, 0, 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return x, y, z, yaw, pitch, flags&0x01 != 0, nil
}

// ParsePlayerRotation 解析 Player Rotation（0x1F）包：yaw/pitch 与末尾 flags 字节。
// flags 的 bit 0x01 是着地标志（与位置包同义），供挖掘速度等按原版 Player.onGround
// 判定的路径使用；缺少该字节即视为截断包。bit 0x02（水平碰撞）原版只用在客户端
// 预测里，服务端不采信，读到后不使用。
func ParsePlayerRotation(packet []byte) (yaw, pitch float32, onGround bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlayerRotation {
		return 0, 0, false, fmt.Errorf("invalid player rotation packet")
	}
	if yaw, offset, err = DecodeFloat32(packet, offset); err != nil {
		return 0, 0, false, err
	}
	if pitch, offset, err = DecodeFloat32(packet, offset); err != nil {
		return 0, 0, false, err
	}
	if offset >= len(packet) {
		return 0, 0, false, fmt.Errorf("truncated player rotation packet")
	}
	flags := packet[offset]
	if !isFinite(float64(yaw)) || !isFinite(float64(pitch)) {
		return 0, 0, false, fmt.Errorf("non-finite coordinate")
	}
	return yaw, pitch, flags&0x01 != 0, nil
}

// isFinite 报告浮点坐标是否为有限值（非 NaN/Inf），避免变参切片逃逸。
func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
