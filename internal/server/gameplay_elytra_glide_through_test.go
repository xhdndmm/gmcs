//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestCanGlideThroughBlockTagAndElytraVines(t *testing.T) {
	// 1. 验证 #minecraft:can_glide_through 包含原版 1.21.11 全部 7 种藤蔓方块，不含梯子/脚手架。
	glideBlocks := []string{
		"minecraft:vine",
		"minecraft:twisting_vines",
		"minecraft:twisting_vines_plant",
		"minecraft:weeping_vines",
		"minecraft:weeping_vines_plant",
		"minecraft:cave_vines",
		"minecraft:cave_vines_plant",
	}
	for _, name := range glideBlocks {
		blockID, ok := registry.StaticEntryID("minecraft:block", name)
		if !ok {
			t.Fatalf("missing block %s", name)
		}
		if !registry.BlockInTag("minecraft:can_glide_through", blockID) {
			t.Errorf("%s should be in #minecraft:can_glide_through", name)
		}
		stateID, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("missing block state %s", name)
		}
		if !canGlideThroughBlock(uint16(stateID)) {
			t.Errorf("canGlideThroughBlock(%s) = false, want true", name)
		}
	}

	for _, nonGlide := range []string{"minecraft:ladder", "minecraft:scaffolding", "minecraft:stone"} {
		stateID := registry.BlockStateIDs[nonGlide]
		if canGlideThroughBlock(uint16(stateID)) {
			t.Errorf("canGlideThroughBlock(%s) = true, want false", nonGlide)
		}
	}

	// 2. 验证滑翔状态下穿过藤蔓不会被 feetOnClimbableForPhysics 阻断，而梯子仍会阻断。
	s := newHopperTestServer(t)
	w := s.worldFor(world.DimensionOverworld)
	floor := hopperTestPad(t, s, 4, 4, 8)
	y := floor + 2
	w.SetBlock(4, y, 4, uint16(registry.BlockStateIDs["minecraft:vine"]))
	if feetOnClimbableForPhysics(w, 4.5, float64(y), 4.5, true) {
		t.Fatal("gliding player should pass through vine (#can_glide_through)")
	}
	if !feetOnClimbableForPhysics(w, 4.5, float64(y), 4.5, false) {
		t.Fatal("non-gliding player should still treat vine as climbable")
	}

	w.SetBlock(4, y, 4, uint16(registry.BlockStateIDs["minecraft:ladder"]))
	if !feetOnClimbableForPhysics(w, 4.5, float64(y), 4.5, true) {
		t.Fatal("gliding player should still be stopped by ladder")
	}
}
