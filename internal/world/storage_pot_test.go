//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestDecoratedPotBlockEntityRoundTrip 验证装饰罐图案随区块负载持久化。
func TestDecoratedPotBlockEntityRoundTrip(t *testing.T) {
	chunk := NewChunk(0, 0)
	const x, y, z = 3, WorldMinY + 40, 5
	want := [4]int32{101, 102, 103, 104}
	chunk.SetBlockEntity(x, y, z, BlockEntity{
		TypeID:         42,
		PotDecorations: want,
	})
	decoded, err := decodeChunkPayload(encodeChunkPayload(chunk))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.BlockEntityAt(x, y, z)
	if !ok {
		t.Fatal("decorated pot block entity missing after round trip")
	}
	if got.PotDecorations != want {
		t.Fatalf("pot decorations = %v, want %v", got.PotDecorations, want)
	}
}
