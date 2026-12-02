//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"testing"
)

// TestChunkPacketContainsBeeNBT 验证区块数据包的方块实体 NBT 包含
// bees/entity_data/minecraft:bee 与原版字段名。
func TestChunkPacketContainsBeeNBT(t *testing.T) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	y := FlatGroundLevel + 1
	chunk.SetBlockEntity(1, y, 1, BlockEntity{
		TypeID: 1,
		Bees:   []BeeEntry{{TicksInHive: 5, MinTicksInHive: 600}},
	})
	packet := AppendChunkDataPacket(nil, chunk)
	for _, fragment := range [][]byte{
		[]byte("bees"),
		[]byte("entity_data"),
		[]byte("minecraft:bee"),
		[]byte("ticks_in_hive"),
		[]byte("min_ticks_in_hive"),
	} {
		if !bytes.Contains(packet, fragment) {
			t.Fatalf("区块数据包缺少 %q", fragment)
		}
	}
}
