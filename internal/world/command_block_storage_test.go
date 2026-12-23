//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func TestCommandBlockBlockEntityStorageRoundTrip(t *testing.T) {
	chunk := NewChunk(0, 0)
	chunk.SetBlockEntity(3, 64, 4, BlockEntity{
		TypeID:              23,
		Command:             "setblock 8 70 4 minecraft:stone",
		SuccessCount:        3,
		TrackOutput:         true,
		CommandBlockPowered: true,
		CommandBlockAuto:    true,
	})
	decoded, err := decodeChunkPayload(encodeChunkPayload(chunk))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.BlockEntityAt(3, 64, 4)
	if !ok {
		t.Fatal("命令方块实体未恢复")
	}
	if got.Command != "setblock 8 70 4 minecraft:stone" || got.SuccessCount != 3 ||
		!got.TrackOutput || !got.CommandBlockPowered || !got.CommandBlockAuto {
		t.Fatalf("命令方块字段往返不一致: %+v", got)
	}
	empty := NewChunk(0, 0)
	empty.SetBlockEntity(1, 64, 1, BlockEntity{TypeID: 23})
	if _, ok := empty.BlockEntityAt(1, 64, 1); !ok {
		t.Fatal("空命令方块实体不应被 Empty 剪枝")
	}
}
