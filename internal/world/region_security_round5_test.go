//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"strings"
	"testing"
)

func TestSecurityRound5ChunkPayloadPlayerHeadAndLongCustomNameNoPanic(t *testing.T) {
	w, err := OpenDimension(t.TempDir(), FlatGenerator{}, DimensionOverworld)
	if err != nil {
		t.Fatalf("OpenDimension: %v", err)
	}
	defer func() { _ = w.Close() }()

	w.SetBlock(1, 64, 1, 1)
	c, ok := w.ChunkAt(ChunkPos{X: 0, Z: 0})
	if !ok || c == nil {
		t.Fatal("chunk (0,0) not loaded")
	}

	props := make([]BlockEntityProfileProperty, 4)
	for i := range props {
		props[i] = BlockEntityProfileProperty{
			Name:      "textures",
			Value:     strings.Repeat("A", 32000),
			Signature: strings.Repeat("B", 1024),
		}
	}
	c.SetBlockEntity(1, 64, 1, BlockEntity{
		TypeID:            1,
		ProfileName:       "SkullOwner",
		ProfileUUID:       [16]byte{1, 2, 3, 4},
		ProfileProperties: props,
		Items: []ContainerItem{{
			ItemID:     1,
			Count:      64,
			Damage:     123456,
			RepairCost: 999999,
			CustomName: strings.Repeat("N", 20000),
		}},
	})

	payload := encodeChunkPayloadInto(c, nil)
	if len(payload) == 0 {
		t.Fatal("expected non-empty encoded chunk payload")
	}
}
