//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestBlobFoliageSkipsOnlyPositiveCorner 回归 1.21.11
// BlobFoliagePlacer.shouldSkipLocation：
//
//	FoliagePlacer 先把 |dx|/|dz| 取绝对值再传入 shouldSkipLocation，
//	因此四个方向角点等价；顶层 dy==0 固定跳过，其余层每个角点各消费一次
//	nextInt(2) 决定是否跳过。非角点不消费随机数且必须放置。
func TestBlobFoliageSkipsOnlyPositiveCorner(t *testing.T) {
	leaves := SurfaceBlock{Name: "minecraft:oak_leaves"}
	configuration := treeConfiguration{
		leaves:        leaves,
		foliageRadius: intProvider{kind: "constant", constant: 2},
		foliageOffset: intProvider{kind: "constant", constant: 0},
		foliageHeight: 3,
		foliageType:   "minecraft:blob_foliage_placer",
	}
	sawMissingCorner := false
	sawPresentCorner := false
	for seed := int64(0); seed < 100; seed++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		router := &Router{setting: NoiseSetting{MinY: -64, Height: 384}}
		var positions []featurePosition
		router.placeBlobFoliage(chunk, nil, newLegacyRandom(seed), configuration, 8, 64, 8, 6, 3, 2, &positions)
		if got := chunk.BlockAt(8, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: center leaf = %s, want %s", seed, got, leaves.Name)
		}
		// 顶层 dy==0：四个角点都取绝对值后触发固定跳过。
		for _, pos := range [][2]int{{7, 7}, {7, 9}, {9, 7}, {9, 9}} {
			if got := chunk.BlockAt(pos[0], 70, pos[1]).Name; got == leaves.Name {
				t.Fatalf("seed %d: top corner (%d,70,%d) = %s, want air", seed, pos[0], pos[1], got)
			}
		}
		// 顶层非角点仍放置。
		if got := chunk.BlockAt(7, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: top edge leaf = %s, want %s", seed, got, leaves.Name)
		}
		// 半径 2 层（y=68）角点同样四向等价地参与随机跳过，非角点必须放置。
		if got := chunk.BlockAt(7, 68, 6).Name; got != leaves.Name {
			t.Fatalf("seed %d: radius2 edge leaf = %s, want %s", seed, got, leaves.Name)
		}
		if chunk.BlockAt(6, 68, 6).Name == leaves.Name {
			sawPresentCorner = true
		} else {
			sawMissingCorner = true
		}
		// dy=-1 的半径 1 行四个角点也各消费随机数，覆盖两种结果。
		if chunk.BlockAt(7, 69, 7).Name == leaves.Name {
			sawPresentCorner = true
		} else {
			sawMissingCorner = true
		}
	}
	if !sawMissingCorner || !sawPresentCorner {
		t.Fatalf("corner randomized skip outcomes: missing=%v present=%v, want both", sawMissingCorner, sawPresentCorner)
	}
}
