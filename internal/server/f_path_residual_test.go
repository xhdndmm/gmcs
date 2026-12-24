//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFPathEmptyCollisionPlantsHeadroomAndTerrainMalus 验证地表/三维寻路对
// 特殊方块的原版规则：
//   - 高草等空碰撞植物不阻挡身体，脚部仍落在地面；
//   - 栅栏占据脚部且顶面非满格，不能站立/穿过；
//   - 身体按生物高度检查头顶净空；
//   - 3D 地面代价检查支撑格，灵魂沙/灵魂土/岩浆块不再因支撑格在 y-1 而漏算。
func TestFPathEmptyCollisionPlantsHeadroomAndTerrainMalus(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	x, z := f32PathPadX, f32PathPadZ
	feet := groundY + 1
	zombie := &mob{Kind: mobZombie, Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(feet), Z: float64(z) + 0.5}

	placeBlockAt(t, instance, x, feet, z, "minecraft:short_grass")
	if got, ok := instance.mobPathGrid(w, zombie)(x, z); !ok || got != feet {
		t.Fatalf("高草列网格 foot = (%d, %v), want (%d, true)", got, ok, feet)
	}
	if !instance.mobGround3DPassable(w, mobZombie, x, feet, z) {
		t.Fatal("空碰撞高草不应阻挡 3D 身体净空")
	}

	placeBlockAt(t, instance, x, feet, z, "minecraft:oak_fence")
	if got, ok := instance.mobPathGrid(w, zombie)(x, z); ok {
		t.Fatalf("栅栏列不应可行走，foot = %d", got)
	}
	if instance.mobGround3DPassable(w, mobZombie, x, feet, z) {
		t.Fatal("栅栏应阻挡三维脚部格")
	}

	placeBlockAt(t, instance, x, feet, z, "minecraft:air")
	placeBlockAt(t, instance, x, feet+1, z, "minecraft:stone")
	if instance.mobGround3DPassable(w, mobZombie, x, feet, z) {
		t.Fatal("头顶被石头封住时 3D 节点不应通行")
	}
	placeBlockAt(t, instance, x, feet+1, z, "minecraft:air")

	placeBlockAt(t, instance, x, groundY, z, "minecraft:soul_sand")
	terrain3D := instance.mobPathTerrainCost3D(w)
	if got := terrain3D(x, feet, z); got != 0.5 {
		t.Fatalf("三维支撑格灵魂沙代价 = %v, want 0.5", got)
	}
	terrainSurface := instance.mobPathTerrainCost(w)
	if got := terrainSurface(x, z); got != 0.5 {
		t.Fatalf("地表支撑格灵魂沙代价 = %v, want 0.5", got)
	}
	placeBlockAt(t, instance, x, groundY, z, "minecraft:stone")
	placeBlockAt(t, instance, x, feet, z, "minecraft:sweet_berry_bush")
	if got := terrain3D(x, feet, z); got != 8 {
		t.Fatalf("三维甜浆果丛代价 = %v, want 8", got)
	}
	if got := terrainSurface(x, z); got != 8 {
		t.Fatalf("地表甜浆果丛代价 = %v, want 8", got)
	}
	if _, ok := registry.BlockStateIDs["minecraft:sweet_berry_bush"]; !ok {
		t.Fatal("sweet_berry_bush 状态缺失")
	}
}
