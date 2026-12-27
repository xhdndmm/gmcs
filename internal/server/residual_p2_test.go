//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSugarCaneWaterMustBeAdjacentToSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, groundY, z := 8, hopperTestPad(t, instance, 8, 8, 6), 8
	dirt, _ := registry.BlockStateIDs["minecraft:dirt"]
	cane, _ := registry.BlockStateIDs["minecraft:sugar_cane"]
	water, _ := fluidSourceState(waterBlockName)
	y := groundY + 1
	w.SetBlock(x, y, z, dirt)
	w.SetBlock(x, y+1, z, cane)
	// 水在甘蔗同层不算，必须在支撑方块同层（y）。
	w.SetBlock(x+1, y+1, z, water)
	if sugarCaneCanSurvive(w, x, y+1, z) {
		t.Fatal("sugar cane accepted water only beside the cane layer")
	}
	w.SetBlock(x+1, y+1, z, world.AirBlock)
	w.SetBlock(x+1, y, z, water)
	if !sugarCaneCanSurvive(w, x, y+1, z) {
		t.Fatal("sugar cane rejected water beside its support block")
	}
	// 移除支撑同层水源后，甘蔗应因方块更新掉落。
	w.SetBlock(x+1, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("sugar cane survived water removal at support layer: %d", got)
	}
	// waterlogged 支撑邻格同样满足水分要求。
	slab, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": "bottom", "waterlogged": "true",
	})
	if !ok {
		t.Fatal("oak_slab waterlogged state missing")
	}
	w.SetBlock(x+1, y, z, slab)
	if !sugarCaneCanSurvive(w, x, y+1, z) {
		t.Fatal("sugar cane rejected waterlogged neighbor beside support")
	}
}

func TestScaffoldingBottomAndSturdySupport(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, z := 8, 8
	// 地面支撑：distance=0, bottom=false。
	state, ok := scaffoldingPlacementState(w, x, groundY+1, z)
	if !ok {
		t.Fatal("ground scaffolding state missing")
	}
	_, props, _ := registry.StateProps(state)
	if props["distance"] != "0" || props["bottom"] != "false" {
		t.Fatalf("ground scaffold distance/bottom = %s/%s, want 0/false", props["distance"], props["bottom"])
	}
	w.SetBlock(x, groundY+1, z, state)
	// 侧面悬空接出：distance=1, 下方不是脚手架 => bottom=true。
	w.SetBlock(x+1, groundY, z, world.AirBlock)
	side, ok := scaffoldingPlacementState(w, x+1, groundY+1, z)
	if !ok {
		t.Fatal("side scaffolding state missing")
	}
	_, props, _ = registry.StateProps(side)
	if props["distance"] != "1" || props["bottom"] != "true" {
		t.Fatalf("side scaffold distance/bottom = %s/%s, want 1/true", props["distance"], props["bottom"])
	}
	w.SetBlock(x+1, groundY+1, z, side)
	// 下方是脚手架：沿用下方 distance 且 bottom=false。
	upper, ok := scaffoldingPlacementState(w, x, groundY+2, z)
	if !ok {
		t.Fatal("upper scaffolding state missing")
	}
	_, props, _ = registry.StateProps(upper)
	if props["distance"] != "0" || props["bottom"] != "false" {
		t.Fatalf("stacked scaffold distance/bottom = %s/%s, want 0/false", props["distance"], props["bottom"])
	}
	// 顶半砖的坚固顶面可作为 distance=0 支撑（旧实现只接受完整立方碰撞盒）。
	topSlab, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": "top", "waterlogged": "false",
	})
	if !ok {
		t.Fatal("oak_slab top state missing")
	}
	sx, sz := x+2, z
	for dy := 1; dy <= 3; dy++ {
		w.SetBlock(sx, groundY+dy, sz, world.AirBlock)
	}
	w.SetBlock(sx, groundY+1, sz, topSlab)
	aboveSlab, ok := scaffoldingPlacementState(w, sx, groundY+2, sz)
	if !ok {
		t.Fatal("slab-supported scaffolding state missing")
	}
	_, props, _ = registry.StateProps(aboveSlab)
	if props["distance"] != "0" {
		t.Fatalf("top-slab supported scaffold distance = %s, want 0", props["distance"])
	}
	// waterlogged 只在目标格是水源时成立，流动水不算。
	flowing, ok := fluidFlowingState(waterBlockName, 7)
	if !ok {
		t.Fatal("flowing water state missing")
	}
	wx, wz := x+3, z
	w.SetBlock(wx, groundY+1, wz, world.AirBlock)
	w.SetBlock(wx, groundY+2, wz, flowing)
	wetState, ok := scaffoldingPlacementState(w, wx, groundY+2, wz)
	if !ok {
		t.Fatal("flowing-water scaffolding state missing")
	}
	_, props, _ = registry.StateProps(wetState)
	if props["waterlogged"] != "false" {
		t.Fatalf("flowing water scaffold waterlogged = %s, want false", props["waterlogged"])
	}
}

func TestFallingSandAndDragonEggPassThroughWater(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state uint16
	}{
		{"sand", world.SandBlock},
		{"dragon_egg", registry.BlockStateIDs["minecraft:dragon_egg"]},
	} {
		if tc.state == 0 {
			t.Fatalf("%s state missing", tc.name)
		}
		instance := newHopperTestServer(t)
		w := instance.testWorld()
		groundY := hopperTestPad(t, instance, 8, 8, 8)
		x, z := 8, 8
		water, _ := fluidSourceState(waterBlockName)
		w.SetBlock(x, groundY+1, z, water)
		for dy := 2; dy <= 4; dy++ {
			w.SetBlock(x, groundY+dy, z, world.AirBlock)
		}
		startY := groundY + 4
		w.SetBlock(x, startY, z, tc.state)
		if !instance.tryStartFallingAt(w, world.DimensionOverworld, x, startY, z) {
			t.Fatalf("%s did not start falling over water", tc.name)
		}
		for i := 0; i < 200; i++ {
			instance.tickFallingBlocks()
			if w.BlockAt(x, groundY+1, z) == tc.state {
				break
			}
		}
		if got := w.BlockAt(x, groundY+1, z); got != tc.state {
			t.Fatalf("%s did not fall through water to bottom: got %d", tc.name, got)
		}
	}
}

func TestFallingConcreteDoesNotHardenOnLava(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	x, z := 8, 8
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("lava source state missing")
	}
	powder, ok := registry.BlockStateIDs["minecraft:orange_concrete_powder"]
	if !ok {
		t.Fatal("orange concrete powder state missing")
	}
	w.SetBlock(x, groundY+1, z, lava)
	for dy := 2; dy <= 4; dy++ {
		w.SetBlock(x, groundY+dy, z, world.AirBlock)
	}
	startY := groundY + 4
	w.SetBlock(x, startY, z, powder)
	if !instance.tryStartFallingAt(w, world.DimensionOverworld, x, startY, z) {
		t.Fatal("powder did not start falling")
	}
	for i := 0; i < 200; i++ {
		instance.tickFallingBlocks()
	}
	if got := w.BlockAt(x, groundY+1, z); got != powder {
		name, _ := registry.BlockNameByState(got)
		t.Fatalf("concrete powder over lava = %s (%d), want powder", name, got)
	}
}

func TestFluidTickContinuesSpreadAfterLevelUpdate(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	x, y, z := 8, groundY+1, 8
	clear := func(cx, cz int) {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				w.SetBlock(cx+dx, y, cz+dz, world.AirBlock)
			}
		}
	}
	clear(x, z)
	source, _ := fluidSourceState(waterBlockName)
	stale, _ := fluidFlowingState(waterBlockName, 1) // 过期弱水流，应重算为 amount 7
	w.SetBlock(x-1, y, z, source)
	w.SetBlock(x, y, z, stale)
	instance.tickFluid(w, world.DimensionOverworld, [3]int{x, y, z}, stale)
	got := w.BlockAt(x, y, z)
	info, ok := fluidInfoOf(got)
	if !ok || info.name != waterBlockName || info.amount != 7 {
		t.Fatalf("recalculated water = %+v ok=%v, want amount 7", info, ok)
	}
	// 原版在状态更新后同一 tick 继续 spread；旧实现直接 return，邻格要晚一格。
	if side := w.BlockAt(x+1, y, z); side == world.AirBlock {
		t.Fatal("fluid did not spread sideways in the same tick after level update")
	}
}
