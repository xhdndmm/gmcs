package vanilla

import "testing"

// TestBlobFoliageRadius1UsesAllCorners 回归单树对拍得到的半径 1 树冠规则：
// 半径 1 层的四个角分别消费随机数（顶层常见十字），半径 2 层仍只跳过
// 正方向角点，负方向角点始终放置。
func TestBlobFoliageRadius1UsesAllCorners(t *testing.T) {
	leaves := SurfaceBlock{Name: "minecraft:oak_leaves"}
	configuration := treeConfiguration{
		leaves:        leaves,
		foliageRadius: intProvider{kind: "constant", constant: 2},
		foliageOffset: intProvider{kind: "constant", constant: 0},
		foliageHeight: 3,
		foliageType:   "minecraft:blob_foliage_placer",
	}
	sawMissingCorner := false
	sawAllCorners := false
	for seed := int64(0); seed < 100; seed++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		router := &Router{setting: NoiseSetting{MinY: -64, Height: 384}}
		var positions []featurePosition
		router.placeBlobFoliage(chunk, nil, newLegacyRandom(seed), configuration, 8, 64, 8, 6, 3, 2, &positions)
		if got := chunk.BlockAt(8, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: center leaf = %s, want %s", seed, got, leaves.Name)
		}
		// 半径 2 层（y=68）的负方向角点不走随机短路，必须放置。
		if got := chunk.BlockAt(6, 68, 6).Name; got != leaves.Name {
			t.Fatalf("seed %d: radius2 negative corner = %s, want %s", seed, got, leaves.Name)
		}
		// dy==0 的顶层半径 1 行四角固定跳过，只留下十字。
		for _, pos := range [][2]int{{7, 7}, {7, 9}, {9, 7}, {9, 9}} {
			if got := chunk.BlockAt(pos[0], 70, pos[1]).Name; got == leaves.Name {
				t.Fatalf("seed %d: top corner (%d,70,%d) = %s, want air", seed, pos[0], pos[1], got)
			}
		}
		// 下一层（dy=-1）四角分别随机，覆盖“有缺失”和“四角齐全”两种结果。
		corners := 0
		for _, pos := range [][2]int{{7, 7}, {7, 9}, {9, 7}, {9, 9}} {
			if chunk.BlockAt(pos[0], 69, pos[1]).Name == leaves.Name {
				corners++
			}
		}
		if corners < 4 {
			sawMissingCorner = true
		}
		if corners == 4 {
			sawAllCorners = true
		}
	}
	if !sawMissingCorner {
		t.Fatal("半径 1 层的负方向角点从未被随机跳过")
	}
	if !sawAllCorners {
		t.Fatal("半径 1 层从未出现四角全部放置的随机结果")
	}
}
