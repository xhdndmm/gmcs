//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func TestBlockEntityPlayerProfileRoundTrip(t *testing.T) {
	chunk := NewChunk(0, 0)
	var uuid [16]byte
	uuid[0], uuid[7] = 0xAA, 0xBB
	entity := BlockEntity{
		TypeID:      16, // minecraft:skull
		ProfileName: "HeadOwner", ProfileUUID: uuid,
		ProfileProperties: []BlockEntityProfileProperty{
			{Name: "textures", Value: "skin-value", Signature: "sig"},
		},
	}
	chunk.SetBlockEntity(3, FlatGroundLevel+1, 4, entity)
	decoded, err := decodeChunkPayload(encodeChunkPayload(chunk))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.BlockEntityAt(3, FlatGroundLevel+1, 4)
	if !ok {
		t.Fatal("profile block entity missing after round trip")
	}
	if got.ProfileName != entity.ProfileName || got.ProfileUUID != uuid ||
		len(got.ProfileProperties) != 1 || got.ProfileProperties[0] != entity.ProfileProperties[0] {
		t.Fatalf("profile block entity = %+v, want %+v", got, entity)
	}
}
