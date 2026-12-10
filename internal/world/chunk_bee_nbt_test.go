//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"encoding/binary"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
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

// readChunkVarInt 读取协议 VarInt（本测试的字段均为非负）。
func readChunkVarInt(t *testing.T, packet []byte, offset *int) int {
	t.Helper()
	value, size := binary.Uvarint(packet[*offset:])
	if size <= 0 {
		t.Fatalf("offset %d 处 VarInt 无效", *offset)
	}
	*offset += size
	return int(value)
}

// decodeChunkLightTail 严格解析 Light Data 直到包尾，返回结束偏移。
func decodeChunkLightTail(t *testing.T, packet []byte, offset int) int {
	t.Helper()
	// 4 个 BitSet：sky/block 掩码与空掩码（本编码器每个 count=1）。
	for i := 0; i < 4; i++ {
		count := readChunkVarInt(t, packet, &offset)
		if count < 0 || offset+count*8 > len(packet) {
			t.Fatalf("Light BitSet %d 越界：count=%d offset=%d", i, count, offset)
		}
		offset += count * 8
	}
	// 天空光数组与方块光数组。
	for i := 0; i < 2; i++ {
		count := readChunkVarInt(t, packet, &offset)
		if count < 0 {
			t.Fatalf("Light 数组数量无效：%d", count)
		}
		for j := 0; j < count; j++ {
			length := readChunkVarInt(t, packet, &offset)
			if length < 0 || offset+length > len(packet) {
				t.Fatalf("Light 数组 %d/%d 越界：len=%d offset=%d", i, j, length, offset)
			}
			offset += length
		}
	}
	return offset
}

// TestChunkPacketBlockEntitiesNamelessNBT 验证 1.20.2+ 网络 NBT 的匿名根
// TAG_Compound、蜂箱 entity_data 不重复写 0x0A，并用 protocol.SkipNBT 完整
// 解码 level_chunk_with_light 的方块实体段，确认 Light Data 严格对齐到包尾。
func TestChunkPacketBlockEntitiesNamelessNBT(t *testing.T) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	y := FlatGroundLevel + 1
	typeID := func(name string) int32 {
		t.Helper()
		id, ok := registry.StaticEntryID("minecraft:block_entity_type", name)
		if !ok {
			t.Fatalf("缺少方块实体类型 %s", name)
		}
		return id
	}
	// 普通容器：槽位内容不通过区块包发送，NBT 是空匿名 compound。
	chunk.SetBlockEntity(1, y, 1, BlockEntity{
		TypeID: typeID("minecraft:chest"),
		Items:  []ContainerItem{{ItemID: 1, Count: 1}},
	})
	// 空复合体：未知类型且无字段，必须编码成 0x0A 0x00。
	chunk.SetBlockEntity(5, y, 5, BlockEntity{
		TypeID:    0,
		LootTable: "minecraft:chests/simple_dungeon", // 保留实体但 NBT 不写该字段
	})
	// 刷怪笼。
	chunk.SetBlockEntity(2, y, 2, BlockEntity{
		TypeID:          typeID("minecraft:mob_spawner"),
		SpawnerEntity:   "minecraft:zombie",
		SpawnerDelay:    10,
		SpawnerMinDelay: 200,
		SpawnerMaxDelay: 800,
	})
	// 告示牌。
	chunk.SetBlockEntity(3, y, 3, BlockEntity{
		TypeID:    typeID("minecraft:sign"),
		FrontText: [4]string{"line 1", "line 2", "", ""},
		BackText:  [4]string{"back", "", "", ""},
	})
	// 多蜜蜂蜂箱。
	chunk.SetBlockEntity(4, y, 4, BlockEntity{
		TypeID: typeID("minecraft:beehive"),
		Bees: []BeeEntry{
			{TicksInHive: 5, MinTicksInHive: 600},
			{TicksInHive: 7, MinTicksInHive: 600},
			{TicksInHive: 9, MinTicksInHive: 600},
		},
	})

	packet := AppendChunkDataPacket(nil, chunk)
	offset := 0
	if got := readChunkVarInt(t, packet, &offset); got != int(protocol.PlayPacketIDChunkData) {
		t.Fatalf("packet id = %#x, want %#x", got, protocol.PlayPacketIDChunkData)
	}
	offset += 4 + 4 // chunk X/Z（i32）
	heightmaps := readChunkVarInt(t, packet, &offset)
	for i := 0; i < heightmaps; i++ {
		_ = readChunkVarInt(t, packet, &offset) // heightmap type
		longs := readChunkVarInt(t, packet, &offset)
		if longs < 0 || offset+longs*8 > len(packet) {
			t.Fatalf("heightmap 越界：longs=%d offset=%d", longs, offset)
		}
		offset += longs * 8
	}
	sectionBytes := readChunkVarInt(t, packet, &offset)
	if sectionBytes < 0 || offset+sectionBytes > len(packet) {
		t.Fatalf("section data 越界：len=%d offset=%d", sectionBytes, offset)
	}
	offset += sectionBytes

	blockEntities := readChunkVarInt(t, packet, &offset)
	if blockEntities != 5 {
		t.Fatalf("block entity count = %d, want 5", blockEntities)
	}
	rawNBT := make(map[[2]int][]byte, blockEntities)
	for i := 0; i < blockEntities; i++ {
		if offset+3 > len(packet) {
			t.Fatalf("方块实体 %d 头部越界", i)
		}
		xz := packet[offset]
		offset++
		_ = int16(uint16(packet[offset])<<8 | uint16(packet[offset+1]))
		offset += 2
		_ = readChunkVarInt(t, packet, &offset) // type id
		start := offset
		end, err := protocol.SkipNBT(packet, offset)
		if err != nil {
			t.Fatalf("方块实体 %d NBT 解码失败（offset=%d）：%v", i, offset, err)
		}
		rawNBT[[2]int{int(xz >> 4), int(xz & 0x0F)}] = packet[start:end]
		offset = end
	}
	if offset > len(packet) {
		t.Fatalf("方块实体段越界：offset=%d packet=%d", offset, len(packet))
	}

	// 普通容器不通过区块包发送槽位内容，因此是空 compound：0x0A 0x00。
	for _, key := range [][2]int{{1, 1}, {5, 5}} {
		if got := rawNBT[key]; !bytes.Equal(got, []byte{0x0A, 0x00}) {
			t.Fatalf("空 compound %v = %x, want 0a00", key, got)
		}
	}
	// 匿名根：0x0A 后直接是子标签（0x08 id），不能是含空名的 0x0A 0x00 0x00。
	for _, key := range [][2]int{{2, 2}, {3, 3}, {4, 4}} {
		nbt := rawNBT[key]
		if len(nbt) < 2 || nbt[0] != 0x0A {
			t.Fatalf("实体 %v 根不是 TAG_Compound：%x", key, nbt)
		}
		if nbt[1] != 0x08 {
			t.Fatalf("实体 %v 根的第一个子标签应为 0x08 id，实际 %x", key, nbt[:2])
		}
	}
	for _, key := range [][2]int{{2, 2}, {3, 3}, {4, 4}} {
		for _, fragment := range [][]byte{[]byte("id"), []byte("minecraft:")} {
			if !bytes.Contains(rawNBT[key], fragment) {
				t.Fatalf("实体 %v NBT 缺少 %q：%x", key, fragment, rawNBT[key])
			}
		}
	}
	bee := rawNBT[[2]int{4, 4}]
	if bytes.Count(bee, []byte("entity_data")) != 3 {
		t.Fatalf("蜂箱 entity_data 数量 = %d, want 3：%x", bytes.Count(bee, []byte("entity_data")), bee)
	}
	name := []byte("entity_data")
	index := bytes.Index(bee, name)
	if index < 0 || index+len(name) >= len(bee) || bee[index+len(name)] != 0x08 {
		t.Fatalf("entity_data 名字后应为 0x08（id TAG_String），实际 %x", bee[index+len(name):])
	}

	lightEnd := decodeChunkLightTail(t, packet, offset)
	if lightEnd != len(packet) {
		t.Fatalf("Light Data 未对齐到包尾：end=%d packet=%d", lightEnd, len(packet))
	}
}
