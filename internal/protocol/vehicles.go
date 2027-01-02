//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// 载具相关数据包（1.21.11 protocol 774）。
//
// clientbound: Move Vehicle 0x37、Set Passengers 0x69
// serverbound: Move Vehicle 0x21、Paddle Boat 0x22
const (
	PlayPacketIDMoveVehicle   = 0x37 // clientbound
	PlayPacketIDSetPassengers = 0x69 // clientbound

	PlayServerboundPacketIDMoveVehicle = 0x21
	PlayServerboundPacketIDPaddleBoat  = 0x22
)

const (
	maxVehicleHorizontalCoord = 3.0e7
	maxVehicleVerticalCoord   = 2.0e7
)

// MoveVehicle 是载具位置/朝向数据包的内容。
type MoveVehicle struct {
	X, Y, Z    float64
	Yaw, Pitch float32
	OnGround   bool
}

// EncodeMoveVehicle 编码客户端同步载具位置的 Move Vehicle 包。
// 1.21.11 ClientboundMoveVehiclePacket 只有 Vec3（3×float64）+ yRot/xRot
// （各 float32）：着地标志只存在于 Serverbound Move Vehicle，多写一个字节
// 会让客户端把尾部字节当成下一个包，导致解码失败。
func EncodeMoveVehicle(x, y, z float64, yaw, pitch float32) []byte {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		x = 0
	}
	if math.IsNaN(y) || math.IsInf(y, 0) {
		y = 0
	}
	if math.IsNaN(z) || math.IsInf(z, 0) {
		z = 0
	}
	if math.IsNaN(float64(yaw)) || math.IsInf(float64(yaw), 0) {
		yaw = 0
	}
	if math.IsNaN(float64(pitch)) || math.IsInf(float64(pitch), 0) {
		pitch = 0
	}
	packet := make([]byte, 33)
	packet[0] = PlayPacketIDMoveVehicle
	binary.BigEndian.PutUint64(packet[1:], math.Float64bits(x))
	binary.BigEndian.PutUint64(packet[9:], math.Float64bits(y))
	binary.BigEndian.PutUint64(packet[17:], math.Float64bits(z))
	binary.BigEndian.PutUint32(packet[25:], math.Float32bits(yaw))
	binary.BigEndian.PutUint32(packet[29:], math.Float32bits(pitch))
	return packet
}

// ParseMoveVehicle 解析服务端收到的 Move Vehicle 包。
func ParseMoveVehicle(packet []byte) (MoveVehicle, error) {
	var result MoveVehicle
	var offset int
	if len(packet) == 34 && packet[0] == PlayServerboundPacketIDMoveVehicle {
		result.X = math.Float64frombits(binary.BigEndian.Uint64(packet[1:]))
		result.Y = math.Float64frombits(binary.BigEndian.Uint64(packet[9:]))
		result.Z = math.Float64frombits(binary.BigEndian.Uint64(packet[17:]))
		result.Yaw = math.Float32frombits(binary.BigEndian.Uint32(packet[25:]))
		result.Pitch = math.Float32frombits(binary.BigEndian.Uint32(packet[29:]))
		result.OnGround = packet[33] != 0
	} else {
		packetID, next, err := DecodeVarInt(packet)
		if err != nil || packetID != PlayServerboundPacketIDMoveVehicle {
			return MoveVehicle{}, fmt.Errorf("invalid move vehicle packet")
		}
		offset = next
		if result.X, offset, err = DecodeFloat64(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if result.Y, offset, err = DecodeFloat64(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if result.Z, offset, err = DecodeFloat64(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if result.Yaw, offset, err = DecodeFloat32(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if result.Pitch, offset, err = DecodeFloat32(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if result.OnGround, offset, err = DecodeBool(packet, offset); err != nil {
			return MoveVehicle{}, err
		}
		if offset != len(packet) {
			return MoveVehicle{}, fmt.Errorf("move vehicle packet has %d trailing bytes", len(packet)-offset)
		}
	}
	if math.IsNaN(result.X) || math.IsInf(result.X, 0) ||
		math.IsNaN(result.Y) || math.IsInf(result.Y, 0) ||
		math.IsNaN(result.Z) || math.IsInf(result.Z, 0) ||
		math.IsNaN(float64(result.Yaw)) || math.IsInf(float64(result.Yaw), 0) ||
		math.IsNaN(float64(result.Pitch)) || math.IsInf(float64(result.Pitch), 0) {
		return MoveVehicle{}, fmt.Errorf("move vehicle packet has non-finite coordinates or rotation")
	}
	if math.Abs(result.X) > maxVehicleHorizontalCoord || math.Abs(result.Z) > maxVehicleHorizontalCoord ||
		math.Abs(result.Y) > maxVehicleVerticalCoord {
		return MoveVehicle{}, fmt.Errorf("move vehicle packet coordinates out of bounds")
	}
	return result, nil
}

// EncodeSetPassengers 编码 Set Passengers：vehicleID 为载具实体 ID，
// passengers 的先后顺序即乘客座位顺序。
func EncodeSetPassengers(vehicleID int32, passengers []int32) []byte {
	size := 1 + varIntLen(vehicleID) + varIntLen(int32(len(passengers)))
	for _, passenger := range passengers {
		size += varIntLen(passenger)
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDSetPassengers
	off := r1501PutVarInt(packet, 1, vehicleID)
	off = r1501PutVarInt(packet, off, int32(len(passengers)))
	for _, passenger := range passengers {
		off = r1501PutVarInt(packet, off, passenger)
	}
	return packet
}

// ParsePaddleBoat 解析 Paddle Boat：只有左右桨两个布尔。
// 1.21.11 ServerboundPaddleBoatPacket 不带 entity ID（原版按“当前骑乘的
// 载具”定位船），多读一个 VarInt 会把左桨布尔当成 entity ID 导致解码失败。
func ParsePaddleBoat(packet []byte) (left, right bool, err error) {
	if len(packet) == 3 && packet[0] == PlayServerboundPacketIDPaddleBoat {
		return packet[1] != 0, packet[2] != 0, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPaddleBoat {
		return false, false, fmt.Errorf("invalid paddle boat packet")
	}
	if left, offset, err = DecodeBool(packet, offset); err != nil {
		return false, false, err
	}
	if right, offset, err = DecodeBool(packet, offset); err != nil {
		return false, false, err
	}
	if offset != len(packet) {
		return false, false, fmt.Errorf("paddle boat packet has %d trailing bytes", len(packet)-offset)
	}
	return left, right, nil
}
