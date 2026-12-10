//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"math/bits"
	"testing"

	"gmcs/internal/protocol"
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
	verifyChunkPacketBlockEntitiesAndLight(t, packet, 1)
}

// TestChunkPacketBlockEntitiesNamelessNBT 回归测试：1.20.2+ 网络 NBT 根
// Compound 必须无名（0x0A 后直接跟子标签或 0x00），否则客户端解码
// clientbound/minecraft:level_chunk_with_light 时会因多余字节错位并抛出
// DecoderException。同时验证蜂箱 bees 列表内的 entity_data 复合体不重复写 0x0A。
func TestChunkPacketBlockEntitiesNamelessNBT(t *testing.T) {
	cases := []struct {
		name     string
		entities []struct {
			x, y, z int
			entity  BlockEntity
		}
	}{
		{
			name: "empty_container",
			entities: []struct {
				x, y, z int
				entity  BlockEntity
			}{
				{x: 2, y: FlatGroundLevel + 1, z: 3, entity: BlockEntity{
					TypeID: 1,
					Items:  []ContainerItem{{ItemID: 1, Count: 1}},
				}},
			},
		},
		{
			name: "spawner",
			entities: []struct {
				x, y, z int
				entity  BlockEntity
			}{
				{x: 4, y: FlatGroundLevel + 1, z: 5, entity: BlockEntity{
					TypeID:          9,
					SpawnerEntity:   "minecraft:zombie",
					SpawnerDelay:    20,
					SpawnerMinDelay: 200,
					SpawnerMaxDelay: 800,
				}},
			},
		},
		{
			name: "sign",
			entities: []struct {
				x, y, z int
				entity  BlockEntity
			}{
				{x: 6, y: FlatGroundLevel + 1, z: 7, entity: BlockEntity{
					TypeID:    7,
					FrontText: [4]string{"hello", "world", "", ""},
				}},
			},
		},
		{
			name: "beehive_multi_bees",
			entities: []struct {
				x, y, z int
				entity  BlockEntity
			}{
				{x: 8, y: FlatGroundLevel + 1, z: 9, entity: BlockEntity{
					TypeID: 34,
					Bees: []BeeEntry{
						{TicksInHive: 5, MinTicksInHive: 600},
						{TicksInHive: 120, MinTicksInHive: 2400},
					},
				}},
			},
		},
		{
			name: "mixed_all",
			entities: []struct {
				x, y, z int
				entity  BlockEntity
			}{
				{x: 1, y: FlatGroundLevel + 1, z: 1, entity: BlockEntity{
					TypeID:    1,
					LootTable: "minecraft:chests/simple_dungeon",
				}},
				{x: 2, y: FlatGroundLevel + 1, z: 2, entity: BlockEntity{
					TypeID:          9,
					SpawnerEntity:   "minecraft:skeleton",
					SpawnerDelay:    10,
					SpawnerMinDelay: 200,
					SpawnerMaxDelay: 800,
				}},
				{x: 3, y: FlatGroundLevel + 1, z: 3, entity: BlockEntity{
					TypeID:    7,
					FrontText: [4]string{"line1", "", "", ""},
					BackText:  [4]string{"", "back2", "", ""},
				}},
				{x: 4, y: FlatGroundLevel + 1, z: 4, entity: BlockEntity{
					TypeID: 34,
					Bees:   []BeeEntry{{TicksInHive: 1, MinTicksInHive: 600}},
				}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chunk := FlatGenerator{}.GenerateChunk(0, 0)
			for _, item := range tc.entities {
				chunk.SetBlockEntity(item.x, item.y, item.z, item.entity)
			}
			packet := EncodeChunkDataPacket(chunk)
			verifyChunkPacketBlockEntitiesAndLight(t, packet, len(tc.entities))
		})
	}
}

func verifyChunkPacketBlockEntitiesAndLight(t *testing.T, packet []byte, wantCount int) {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDChunkData {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	_, offset, err = protocol.DecodeInt32(packet, offset)
	if err != nil {
		t.Fatalf("decode X: %v", err)
	}
	_, offset, err = protocol.DecodeInt32(packet, offset)
	if err != nil {
		t.Fatalf("decode Z: %v", err)
	}
	offset = skipHeightmaps(t, packet, offset)

	dataLength, offset := decodeTestVarInt(t, packet, offset)
	if dataLength <= 0 || offset+int(dataLength) > len(packet) {
		t.Fatalf("invalid chunk data length %d", dataLength)
	}
	offset += int(dataLength)

	count, offset := decodeTestVarInt(t, packet, offset)
	if int(count) != wantCount {
		t.Fatalf("block entity count = %d, want %d", count, wantCount)
	}
	for i := 0; i < int(count); i++ {
		if offset+3 > len(packet) {
			t.Fatalf("block entity %d header truncated", i)
		}
		offset += 3                                     // packedXZ (u8) + y (i16)
		_, offset = decodeTestVarInt(t, packet, offset) // typeID
		nextOffset, err := protocol.SkipNBT(packet, offset)
		if err != nil {
			t.Fatalf("block entity %d invalid network NBT at offset %d: %v", i, offset, err)
		}
		offset = nextOffset
	}

	// 验证紧随其后的 Light Data 完整对齐到包尾。
	skyCount := countLightMaskBits(t, packet, &offset)
	blockCount := countLightMaskBits(t, packet, &offset)
	_ = countLightMaskBits(t, packet, &offset) // empty sky mask
	_ = countLightMaskBits(t, packet, &offset) // empty block mask

	skyArrays, offset := decodeTestVarInt(t, packet, offset)
	if int(skyArrays) != skyCount {
		t.Fatalf("sky light array count = %d, want %d (offset=%d)", skyArrays, skyCount, offset)
	}
	for i := 0; i < int(skyArrays); i++ {
		n, next := decodeTestVarInt(t, packet, offset)
		if n != lightValuesPerSection || next+int(n) > len(packet) {
			t.Fatalf("sky light array %d invalid len %d", i, n)
		}
		offset = next + int(n)
	}
	blockArrays, offset := decodeTestVarInt(t, packet, offset)
	if int(blockArrays) != blockCount {
		t.Fatalf("block light array count = %d, want %d (offset=%d)", blockArrays, blockCount, offset)
	}
	for i := 0; i < int(blockArrays); i++ {
		n, next := decodeTestVarInt(t, packet, offset)
		if n != lightValuesPerSection || next+int(n) > len(packet) {
			t.Fatalf("block light array %d invalid len %d", i, n)
		}
		offset = next + int(n)
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes after chunk packet: offset=%d len=%d", offset, len(packet))
	}
}

func countLightMaskBits(t *testing.T, packet []byte, offset *int) int {
	t.Helper()
	longs, next := decodeTestVarInt(t, packet, *offset)
	*offset = next
	total := 0
	for i := 0; i < int(longs); i++ {
		val, nextPos, err := protocol.DecodeInt64(packet, *offset)
		if err != nil {
			t.Fatalf("decode light mask long %d: %v", i, err)
		}
		*offset = nextPos
		total += bits.OnesCount64(uint64(val))
	}
	return total
}
