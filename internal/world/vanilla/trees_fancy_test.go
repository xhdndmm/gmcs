//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestFancyFoliageSquareHalfOffsets 校验 1.21.11
// FancyFoliagePlacer.shouldSkipLocation 的绝对坐标半格平方规则。
func TestFancyFoliageSquareHalfOffsets(t *testing.T) {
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
	if got := chunk.BlockAt(9, 70, 9).Name; got == "minecraft:oak_leaves" {
		t.Fatalf("fancy foliage corner (9,70,9) = %s, want air", got)
	}
	if got := chunk.BlockAt(7, 70, 7).Name; got == "minecraft:oak_leaves" {
		t.Fatalf("fancy foliage negative corner (7,70,7) = %s, want air", got)
	}
	if got := chunk.BlockAt(9, 70, 8).Name; got != "minecraft:oak_leaves" {
		t.Fatalf("fancy foliage edge (9,70,8) = %s, want oak_leaves", got)
	}
}
