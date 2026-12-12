//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestEncodeMovingPistonBlockEntity 严格按 1.21.11 的
// clientbound/minecraft:block_entity_data 线格式解码：
//
//	Position（8 字节打包 long）+ VarInt block_entity_type + 网络 NBT。
//
// 活塞移动方块实体的类型是 minecraft:block_entity_type 注册表的
// minecraft:piston，而不是方块注册表的 minecraft:moving_piston。
func TestEncodeMovingPistonBlockEntity(t *testing.T) {
	packet := EncodeMovingPistonBlockEntity(12, 64, -3, "east", "minecraft:piston_head", map[string]string{
		"facing": "east", "short": "false", "type": "sticky",
	}, 0.5, true, true)
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDBlockEntityData {
		t.Fatalf("packet id = %d, err = %v", id, err)
	}
	if offset+8 > len(packet) {
		t.Fatal("truncated block position")
	}
	packed := int64(uint64(packet[offset])<<56 | uint64(packet[offset+1])<<48 |
		uint64(packet[offset+2])<<40 | uint64(packet[offset+3])<<32 |
		uint64(packet[offset+4])<<24 | uint64(packet[offset+5])<<16 |
		uint64(packet[offset+6])<<8 | uint64(packet[offset+7]))
	x, y, z := UnpackPosition(packed)
	if x != 12 || y != 64 || z != -3 {
		t.Fatalf("packed position = (%d, %d, %d), want (12, 64, -3)", x, y, z)
	}
	offset += 8
	typeID, next, err := DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("block entity type: %v", err)
	}
	wantType := movingPistonBlockEntityType()
	if wantType == 0 {
		t.Fatal("缺少 minecraft:block_entity_type 的 minecraft:piston 条目")
	}
	if typeID != wantType {
		t.Fatalf("block entity type = %d, want %d", typeID, wantType)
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
	// NBT 必须包含客户端渲染方向的 facing（Byte）字段。
	nbt := packet[offset:]
	if !containsSubslice(nbt, []byte("facing")) {
		t.Fatalf("NBT 缺少 facing 字段：%v", nbt)
	}
}

// containsSubslice 报告 haystack 中是否包含 needle。
func containsSubslice(haystack, needle []byte) bool {
	if len(needle) == 0 || len(haystack) < len(needle) {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
