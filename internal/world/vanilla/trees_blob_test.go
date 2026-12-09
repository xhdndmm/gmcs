package vanilla

import "testing"

// TestBlobFoliageSkipsOnlyPositiveCorner 回归 1.21.11
// BlobFoliagePlacer.shouldSkipLocation：
//
//	dx == radius && dz == radius && (random.nextInt(2) == 0 || dy == 0)
//
// 因此只有正方向角点参与随机短路；其余角点必须放置。顶层的 dy == 0，
// 正方向角点固定跳过。半径 2 层的负方向角点也应放置。
func TestBlobFoliageSkipsOnlyPositiveCorner(t *testing.T) {
	leaves := SurfaceBlock{Name: "minecraft:oak_leaves"}
	configuration := treeConfiguration{
		leaves:        leaves,
		foliageRadius: intProvider{kind: "constant", constant: 2},
		foliageOffset: intProvider{kind: "constant", constant: 0},
		foliageHeight: 3,
		foliageType:   "minecraft:blob_foliage_placer",
	}
	sawMissingPositiveCorner := false
	sawPresentPositiveCorner := false
	for seed := int64(0); seed < 100; seed++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		router := &Router{setting: NoiseSetting{MinY: -64, Height: 384}}
		var positions []featurePosition
		router.placeBlobFoliage(chunk, nil, newLegacyRandom(seed), configuration, 8, 64, 8, 6, 3, 2, &positions)
		if got := chunk.BlockAt(8, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: center leaf = %s, want %s", seed, got, leaves.Name)
		}
		// 顶层 dy=0：正方向角点固定跳过，其余三个角点必须放置。
		for _, pos := range [][2]int{{7, 7}, {7, 9}, {9, 7}} {
			if got := chunk.BlockAt(pos[0], 70, pos[1]).Name; got != leaves.Name {
				t.Fatalf("seed %d: non-positive top corner (%d,70,%d) = %s, want %s", seed, pos[0], pos[1], got, leaves.Name)
			}
		}
		if got := chunk.BlockAt(9, 70, 9).Name; got == leaves.Name {
			t.Fatalf("seed %d: positive top corner (9,70,9) = %s, want air", seed, got)
		}
		// 半径 2 层（y=68）的负方向角点不参与随机短路。
		if got := chunk.BlockAt(6, 68, 6).Name; got != leaves.Name {
			t.Fatalf("seed %d: radius2 negative corner = %s, want %s", seed, got, leaves.Name)
		}
		// dy=-1 的半径 1 行：只有正方向角点随机跳过，覆盖两种结果。
		if got := chunk.BlockAt(7, 69, 7).Name; got != leaves.Name {
			t.Fatalf("seed %d: negative lower corner = %s, want %s", seed, got, leaves.Name)
		}
		if chunk.BlockAt(9, 69, 9).Name == leaves.Name {
			sawPresentPositiveCorner = true
		} else {
			sawMissingPositiveCorner = true
		}
	}
	if !sawMissingPositiveCorner {
		t.Fatal("正方向角点从未被随机跳过")
	}
	if !sawPresentPositiveCorner {
		t.Fatal("正方向角点从未出现随机放置结果")
	}
}
