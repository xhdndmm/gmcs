//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestEncodeMountScreenOpen 验证 Mount Screen Open（0x28）的字段顺序：
// VarInt 包 ID、VarInt 窗口 ID、VarInt 库存列数、int32 实体 ID，且无尾部字节。
func TestEncodeMountScreenOpen(t *testing.T) {
	packet := EncodeMountScreenOpen(7, 5, 9001)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDMountScreenOpen {
		t.Fatalf("packet id = %#x (err=%v), want %#x", packetID, err, PlayPacketIDMountScreenOpen)
	}
	windowID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || windowID != 7 {
		t.Fatalf("window id = %d (err=%v), want 7", windowID, err)
	}
	columns, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || columns != 5 {
		t.Fatalf("inventory columns = %d (err=%v), want 5", columns, err)
	}
	entityID, offset, err := DecodeInt32(packet, offset)
	if err != nil || entityID != 9001 {
		t.Fatalf("entity id = %d (err=%v), want 9001", entityID, err)
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes = %d, want 0", len(packet)-offset)
	}
}
