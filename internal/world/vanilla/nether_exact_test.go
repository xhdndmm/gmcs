//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestBasaltColumnsPlaceOnLava 回归 BasaltColumnsFeature.canPlace：
// 海平面以下的岩浆与空气都可以作为柱体起点（不能误判为玄武岩）。
func TestBasaltColumnsPlaceOnLava(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	chunk.SetBlock(8, 20, 8, SurfaceBlock{Name: "minecraft:lava"})
	chunk.SetBlock(8, 33, 8, SurfaceBlock{Name: "minecraft:lava"})
	world := &featureWorld{router: &Router{}, source: chunk}
	chunk.blocks[chunk.index(8, 19, 8)] = internBlock(SurfaceBlock{Name: "minecraft:netherrack"})
	if !basaltColumnCanPlaceAt(chunk, world, 32, 8, 20, 8) {
		t.Fatal("海平面以下的岩浆应允许放置玄武岩柱")
	}
	if basaltColumnCanPlaceAt(chunk, world, 32, 8, 33, 8) {
		t.Fatal("海平面以上的岩浆不应允许放置玄武岩柱")
	}
	chunk.SetBlock(8, 20, 8, SurfaceBlock{Name: "minecraft:basalt"})
	if basaltColumnCanPlaceAt(chunk, world, 32, 8, 20, 8) {
		t.Fatal("玄武岩方块本身不再是合法放置起点")
	}
}

// TestCountOnEveryLayerTreatsLavaAsEmpty 回归 CountOnEveryLayerPlacement：
// 岩浆/岩浆块/空气都算空层，基岩不算地面，MOTION_BLOCKING 决定起始高度。
func TestCountOnEveryLayerTreatsLavaAsEmpty(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	chunk.SetBlock(8, 3, 8, SurfaceBlock{Name: "minecraft:bedrock"})
	chunk.SetBlock(8, 5, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	chunk.SetBlock(8, 6, 8, SurfaceBlock{Name: "minecraft:lava"})
	chunk.SetBlock(8, 7, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	if got := countOnEveryLayerY(chunk, 8, 8, 0); got != 8 {
		t.Fatalf("第 0 层 y = %d, want 8（最上方可站立地面）", got)
	}
	if got := countOnEveryLayerY(chunk, 8, 8, 1); got != 6 {
		t.Fatalf("第 1 层 y = %d, want 6（岩浆视为空层）", got)
	}
}

// TestDeltaCannotPlaceListExcludesMagmaAndSoulSand 回归 DeltaFeature 的
// CANNOT_PLACE_ON 列表：岩浆块/灵魂沙允许被 delta 改写，而基岩不允许。
func TestDeltaCannotPlaceListExcludesMagmaAndSoulSand(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 64)
	for x := 0; x < 4; x++ {
		for z := 0; z < 4; z++ {
			chunk.SetBlock(x, 10, z, SurfaceBlock{Name: "minecraft:netherrack"})
			chunk.SetBlock(x, 11, z, SurfaceBlock{Name: "minecraft:netherrack"})
		}
	}
	chunk.SetBlock(1, 11, 1, SurfaceBlock{Name: "minecraft:magma_block"})
	chunk.SetBlock(2, 11, 1, SurfaceBlock{Name: "minecraft:soul_sand"})
	chunk.SetBlock(1, 11, 2, SurfaceBlock{Name: "minecraft:bedrock"})
	chunk.SetBlock(0, 11, 0, SurfaceBlock{Name: "minecraft:air"})
	// 让目标格上方为空气、其余邻面非空气。
	chunk.SetBlock(1, 12, 1, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(2, 12, 1, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(1, 12, 2, SurfaceBlock{Name: "minecraft:air"})
	world := &featureWorld{router: &Router{}, source: chunk}
	if !deltaCanPlaceInWorld(chunk, world, 1, 11, 1, "minecraft:lava") {
		t.Fatal("岩浆块应允许被 delta 替换")
	}
	if !deltaCanPlaceInWorld(chunk, world, 2, 11, 1, "minecraft:lava") {
		t.Fatal("灵魂沙应允许被 delta 替换")
	}
	if deltaCanPlaceInWorld(chunk, world, 1, 11, 2, "minecraft:lava") {
		t.Fatal("基岩不应允许被 delta 替换")
	}
}
