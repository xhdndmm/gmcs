package vanilla

import "testing"

// TestFancyFoliageRoundedCorners 校验 FancyFoliagePlacer 的 Mth.floor 角点规则：
// radius=2 时 (dx,dz)=(1,1) 应放置树叶；旧实现直接用 (dx+0.5)^2 会误跳过。
func TestFancyFoliageRoundedCorners(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 60; y < 80; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	configuration := treeConfiguration{
		leaves:        SurfaceBlock{Name: "minecraft:oak_leaves"},
		foliageHeight: 2,
	}
	leaves := make([]featurePosition, 0)
	attachment := treeAttachment{x: 8, y: 70, z: 8}
	random := newLegacyRandom(1)
	router := &Router{}
	router.placeFancyFoliage(chunk, nil, random, configuration, attachment, 2, 2, &leaves)
	if got := chunk.BlockAt(9, 70, 9).Name; got != "minecraft:oak_leaves" {
		t.Fatalf("fancy foliage corner (9,70,9) = %s, want oak_leaves", got)
	}
}
