//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
)

// decodeFallingBlockAddEntity 解析落方块的 Add Entity 包（速度为零，因此
// LpVec3 只占 1 字节），返回实体 ID、实体类型与 object data。
func decodeFallingBlockAddEntity(t *testing.T, packet []byte) (id, typeID, objectData int32) {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDAddEntity {
		t.Fatalf("packet ID = %#x (err=%v), want %#x", packetID, err, protocol.PlayPacketIDAddEntity)
	}
	var tail int
	if id, tail, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("decode entity ID: %v", err)
	}
	offset += tail
	offset += 16 // UUID
	if typeID, tail, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("decode entity type: %v", err)
	}
	offset += tail
	offset += 24 // x/y/z float64
	if offset >= len(packet) || packet[offset] != 0x00 {
		t.Fatalf("zero velocity LpVec3 = % x", packet[offset:])
	}
	offset++    // LpVec3（全零）
	offset += 3 // pitch/yaw/head yaw
	if objectData, tail, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("decode object data: %v", err)
	}
	offset += tail
	if offset != len(packet) {
		t.Fatalf("Add Entity has %d trailing bytes", len(packet)-offset)
	}
	return id, typeID, objectData
}

// TestFallingBlockAddPacketsUseObjectData 验证落方块的方块状态通过 Add Entity
// 的 object data 字段下发，且不再发送原版不存在的元数据索引 9（1.21.11
// FallingBlockEntity 只有 Entity 的 0–7 与 DATA_START_POS=8）。
func TestFallingBlockAddPacketsUseObjectData(t *testing.T) {
	const state = 0x4321
	f := fallingBlock{
		ID: 17, UUID: [16]byte{1, 2, 3}, Dim: 0,
		X: 8.5, Y: 80, Z: -3.5, State: state,
	}
	packets := fallingBlockAddPackets(f, 99)
	if len(packets) != 1 {
		t.Fatalf("falling block packets = %d, want 1（只允许 Add Entity）", len(packets))
	}
	id, typeID, objectData := decodeFallingBlockAddEntity(t, packets[0])
	if id != f.ID || typeID != 99 {
		t.Fatalf("Add Entity id=%d type=%d, want id=%d type=99", id, typeID, f.ID)
	}
	if objectData != state {
		t.Fatalf("Add Entity object data = %d, want state %d", objectData, state)
	}
}

// TestFallingBlockAddPacketsMissingType 验证缺少实体类型时不发送任何包。
func TestFallingBlockAddPacketsMissingType(t *testing.T) {
	if packets := fallingBlockAddPackets(fallingBlock{ID: 1, State: 2}, 0); packets != nil {
		t.Fatalf("packets = %d, want nil", len(packets))
	}
}
