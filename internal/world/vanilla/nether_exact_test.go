//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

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
// 空气/水/岩浆算空层（岩浆块不算），基岩不算地面，MOTION_BLOCKING 决定起始高度。
func TestCountOnEveryLayerTreatsLavaAsEmpty(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	chunk.SetBlock(8, 3, 8, SurfaceBlock{Name: "minecraft:bedrock"})
	chunk.SetBlock(8, 5, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	chunk.SetBlock(8, 6, 8, SurfaceBlock{Name: "minecraft:lava"})
	chunk.SetBlock(8, 7, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	if got := countOnEveryLayerY(chunk, nil, 8, 8, 0); got != 8 {
		t.Fatalf("第 0 层 y = %d, want 8（最上方可站立地面）", got)
	}
	if got := countOnEveryLayerY(chunk, nil, 8, 8, 1); got != 6 {
		t.Fatalf("第 1 层 y = %d, want 6（岩浆视为空层）", got)
	}
	// 岩浆块在官方 CountOnEveryLayerPlacement 中不是空层，不能把它当成层间空隙。
	chunk.SetBlock(8, 6, 8, SurfaceBlock{Name: "minecraft:magma_block"})
	if got := countOnEveryLayerY(chunk, nil, 8, 8, 1); got != math.MinInt {
		t.Fatalf("第 1 层 y = %d, want 无此层（岩浆块不视为空层）", got)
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

// TestGlowstoneRequiresCeilingSupport 回归 GlowstoneFeature：
// 起点上方必须是下界岩/玄武岩/黑石（从天花板向下生长），而不是下方。
func TestGlowstoneRequiresCeilingSupport(t *testing.T) {
	makeChunk := func(above int) *GeneratedChunk {
		chunk := NewGeneratedChunk(0, 0, 0, 128)
		chunk.SetBlock(8, 20, 8, SurfaceBlock{Name: "minecraft:air"})
		chunk.SetBlock(8, 20+above, 8, SurfaceBlock{Name: "minecraft:netherrack"})
		return chunk
	}
	// 支撑在上方：可以生成；支撑在下方：不应生成。
	up := makeChunk(1)
	r := &Router{}
	r.placeGlowstoneBlobInWorld(up, nil, newLegacyRandom(1), 8, 20, 8)
	if up.BlockAt(8, 20, 8).Name != "minecraft:glowstone" {
		t.Fatal("上方有下界岩时起点应生成萤石")
	}
	down := makeChunk(-1)
	r.placeGlowstoneBlobInWorld(down, nil, newLegacyRandom(1), 8, 20, 8)
	if down.BlockAt(8, 20, 8).Name == "minecraft:glowstone" {
		t.Fatal("仅下方有下界岩时不应生成萤石")
	}
}

// TestSimpleNetherPlantsNeedSupport 回归 patch_crimson_roots 等 simple_block：
// 根须/菌索不能悬空或长在玄武岩/黑石上。
func TestSimpleNetherPlantsNeedSupport(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	chunk.SetBlock(8, 20, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(8, 19, 8, SurfaceBlock{Name: "minecraft:basalt"})
	if simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:crimson_roots"}, 8, 20, 8) {
		t.Fatal("crimson_roots 不应长在玄武岩上")
	}
	chunk.SetBlock(8, 19, 8, SurfaceBlock{Name: "minecraft:soul_soil"})
	if !simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:crimson_roots"}, 8, 20, 8) {
		t.Fatal("crimson_roots 应可长在灵魂土上")
	}
}

// TestNetherMushroomSurvivalOnBedrockAndLight 回归 1.21.11 MushroomBlock.canSurvive：
//  1. 下界顶层基岩（y=127 -> y=128）满足 isSolidRender，应允许红/棕蘑菇存活；
//  2. 曼哈顿 1 跳发光 >= 14 或经由透光方块 2 跳发光 >= 15（如熔岩/火，光照 >= 13）
//     时，非 #mushroom_grow_block 上的蘑菇不能存活；
//  3. 3 跳外（光照 <= 12）或下方为 #mushroom_grow_block（菌岩）时仍应存活。
func TestNetherMushroomSurvivalOnBedrockAndLight(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 256)
	chunk.SetBlock(8, 127, 8, SurfaceBlock{Name: "minecraft:bedrock"})
	chunk.SetBlock(8, 128, 8, SurfaceBlock{Name: "minecraft:air"})
	if !simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:red_mushroom"}, 8, 128, 8) {
		t.Fatal("下界基岩顶层 y=128 应允许 red_mushroom 存活")
	}

	// 1 跳相邻火（发光 15 -> 目标格光照 14 >= 13）：不应存活。
	chunk.SetBlock(8, 66, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	chunk.SetBlock(8, 67, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(8, 67, 7, SurfaceBlock{Name: "minecraft:fire"})
	if simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:brown_mushroom"}, 8, 67, 8) {
		t.Fatal("相邻 fire（光照 14 >= 13）位置不应允许 brown_mushroom 存活")
	}

	// 2 跳对角下方熔岩（经由空气 (7,67,8)，发光 15 -> 目标格光照 13 >= 13）：不应存活。
	chunk.SetBlock(8, 67, 7, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(7, 67, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(7, 66, 8, SurfaceBlock{Name: "minecraft:lava"})
	if simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:red_mushroom"}, 8, 67, 8) {
		t.Fatal("2 跳熔岩（光照 13 >= 13）位置不应允许 red_mushroom 存活")
	}

	// 遮挡 2 跳路径后（(7,67,8) 变为不透光下界岩）：应恢复存活。
	chunk.SetBlock(7, 67, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	if !simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:red_mushroom"}, 8, 67, 8) {
		t.Fatal("2 跳熔岩被不透光方块遮挡后应允许 red_mushroom 存活")
	}

	// #minecraft:mushroom_grow_block（菌岩）无视亮度限制。
	chunk.SetBlock(7, 67, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(8, 66, 8, SurfaceBlock{Name: "minecraft:crimson_nylium"})
	if !simpleBlockCanSurviveAt(chunk, nil, SurfaceBlock{Name: "minecraft:red_mushroom"}, 8, 67, 8) {
		t.Fatal("crimson_nylium 属于 #mushroom_grow_block，应无视光照允许存活")
	}
}
