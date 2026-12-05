//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func TestEncodeMovingPistonBlockEntity(t *testing.T) {
	packet := EncodeMovingPistonBlockEntity(12, 64, -3, "minecraft:piston_head", map[string]string{
		"facing": "east", "short": "false", "type": "sticky",
	}, 0.5, true, true)
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDBlockEntityData {
		t.Fatalf("packet id = %d, err = %v", id, err)
	}
	if offset+12 > len(packet) {
		t.Fatal("truncated block entity header")
	}
	// x/y/z 是 3 个大端 int32，随后是 VarInt block entity type 与 NBT。
	offset += 12
	typeID, next, err := DecodeVarInt(packet[offset:])
	if err != nil || typeID != movingPistonBlockEntityType {
		t.Fatalf("block entity type = %d, err = %v", typeID, err)
	}
	offset += next
	if packet[offset] != 0x0A {
		t.Fatalf("NBT root tag = %#x, want compound", packet[offset])
	}
	end, err := SkipNBT(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if end != len(packet) {
		t.Fatalf("NBT end = %d, packet len = %d", end, len(packet))
	}
}
