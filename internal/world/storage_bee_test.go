//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestBlockEntityBeesRoundTrip 验证蜂箱蜜蜂列表随区块负载持久化。
func TestBlockEntityBeesRoundTrip(t *testing.T) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	y := FlatGroundLevel + 1
	chunk.SetBlockEntity(3, y, 4, BlockEntity{
		TypeID: 1,
		Bees: []BeeEntry{
			{TicksInHive: 12, MinTicksInHive: 600},
			{TicksInHive: 598, MinTicksInHive: 600},
		},
	})
	decoded, err := decodeChunkPayload(encodeChunkPayload(chunk))
	if err != nil {
		t.Fatal(err)
	}
	entity, ok := decoded.BlockEntityAt(3, y, 4)
	if !ok {
		t.Fatal("蜜蜂方块实体未恢复")
	}
	if len(entity.Bees) != 2 {
		t.Fatalf("蜜蜂数量 = %d, want 2", len(entity.Bees))
	}
	if entity.Bees[0].TicksInHive != 12 || entity.Bees[1].TicksInHive != 598 ||
		entity.Bees[0].MinTicksInHive != 600 || entity.Bees[1].MinTicksInHive != 600 {
		t.Fatalf("蜜蜂数据 = %+v", entity.Bees)
	}
}
