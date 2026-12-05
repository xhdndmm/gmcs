package vanilla

import "testing"

// TestBlobFoliageCornersAreDeterministic 验证 BlobFoliagePlacer 不消耗随机数
// 决定四角；原版 shouldSkipLocation 是确定性规则，随机角点会改变树冠并让
// 后续树木的随机流偏移。
func TestBlobFoliageCornersAreDeterministic(t *testing.T) {
	leaves := SurfaceBlock{Name: "minecraft:oak_leaves"}
	configuration := treeConfiguration{
		leaves:        leaves,
		foliageRadius: intProvider{kind: "constant", constant: 2},
		foliageOffset: intProvider{kind: "constant", constant: 0},
		foliageHeight: 3,
		foliageType:   "minecraft:blob_foliage_placer",
	}
	for seed := int64(0); seed < 50; seed++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		router := &Router{setting: NoiseSetting{MinY: -64, Height: 384}}
		var positions []featurePosition
		router.placeBlobFoliage(chunk, newLegacyRandom(seed), configuration, 8, 64, 8, 6, &positions)
		if got := chunk.BlockAt(9, 70, 9).Name; got != "minecraft:air" {
			t.Fatalf("seed %d: blob corner = %s, want air", seed, got)
		}
		if got := chunk.BlockAt(8, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: center leaf = %s, want %s", seed, got, leaves.Name)
		}
	}
}
