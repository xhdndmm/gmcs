package vanilla

import "testing"

// TestBlobFoliageSkipsOnlyPositiveCorners 验证 BlobFoliagePlacer 只对正方向
// 角点调用随机数；负方向角点不会短路到 nextInt，必须始终放置。
func TestBlobFoliageSkipsOnlyPositiveCorners(t *testing.T) {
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
		router.placeBlobFoliage(chunk, nil, newLegacyRandom(seed), configuration, 8, 64, 8, 6, 3, 2, &positions)
		if got := chunk.BlockAt(7, 70, 7).Name; got != leaves.Name {
			t.Fatalf("seed %d: negative corner = %s, want %s", seed, got, leaves.Name)
		}
		if got := chunk.BlockAt(8, 70, 8).Name; got != leaves.Name {
			t.Fatalf("seed %d: center leaf = %s, want %s", seed, got, leaves.Name)
		}
	}
}
