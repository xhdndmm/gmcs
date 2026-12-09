//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "fmt"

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

// MoveVehicle 是载具位置/朝向数据包的内容。
type MoveVehicle struct {
	X, Y, Z    float64
	Yaw, Pitch float32
	OnGround   bool
}

// EncodeMoveVehicle 编码客户端同步载具位置的 Move Vehicle 包。
func EncodeMoveVehicle(x, y, z float64, yaw, pitch float32, onGround bool) []byte {
	packet := AppendVarInt(nil, int32(PlayPacketIDMoveVehicle))
	packet = AppendFloat64(packet, x)
	packet = AppendFloat64(packet, y)
	packet = AppendFloat64(packet, z)
	packet = AppendFloat32(packet, yaw)
	packet = AppendFloat32(packet, pitch)
	return AppendBool(packet, onGround)
}

// ParseMoveVehicle 解析服务端收到的 Move Vehicle 包。
func ParseMoveVehicle(packet []byte) (MoveVehicle, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDMoveVehicle {
		return MoveVehicle{}, fmt.Errorf("invalid move vehicle packet")
	}
	var result MoveVehicle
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
	return result, nil
}

// EncodeSetPassengers 编码 Set Passengers：vehicleID 为载具实体 ID，
// passengers 的先后顺序即乘客座位顺序。
func EncodeSetPassengers(vehicleID int32, passengers []int32) []byte {
	packet := AppendVarInt(nil, int32(PlayPacketIDSetPassengers))
	packet = AppendVarInt(packet, vehicleID)
	packet = AppendVarInt(packet, int32(len(passengers)))
	for _, passenger := range passengers {
		packet = AppendVarInt(packet, passenger)
	}
	return packet
}

// ParsePaddleBoat 解析 Paddle Boat：entity ID + 左右桨状态。
func ParsePaddleBoat(packet []byte) (entityID int32, left, right bool, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPaddleBoat {
		return 0, false, false, fmt.Errorf("invalid paddle boat packet")
	}
	if entityID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, false, false, err
	}
	if left, offset, err = DecodeBool(packet, offset); err != nil {
		return 0, false, false, err
	}
	if right, offset, err = DecodeBool(packet, offset); err != nil {
		return 0, false, false, err
	}
	if offset != len(packet) {
		return 0, false, false, fmt.Errorf("paddle boat packet has %d trailing bytes", len(packet)-offset)
	}
	return entityID, left, right, nil
}
