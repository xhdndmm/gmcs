//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestExecutePositionedOverHeightmap 验证 /execute positioned over 支持原版
// 高度图选择（world_surface/ocean_floor/motion_blocking_no_leaves）。
func TestExecutePositionedOverHeightmap(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	w := instance.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	// 在 (5,80,5) 放一块石头，高于平坦地面 y=64。
	stone := registry.BlockStateIDs["minecraft:stone"]
	if !w.SetBlock(5, 80, 5, stone) {
		t.Fatal("SetBlock stone failed")
	}
	instance.handleCommand(player, "/execute positioned over world_surface 5 5 run setblock ~ ~ ~ minecraft:dirt")
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	if got := w.BlockAt(5, 81, 5); got != dirt {
		t.Fatalf("positioned over world_surface 放置位置 state=%d, want dirt at y=81", got)
	}
	// 树叶方块不应作为 motion_blocking_no_leaves 高度图。
	leaves := registry.BlockStateIDs["minecraft:oak_leaves"]
	if !w.SetBlock(7, 82, 7, leaves) {
		t.Fatal("SetBlock leaves failed")
	}
	// world_surface 仍包含树叶 -> 高度 83；no_leaves 回落到下方地面/更低方块。
	instance.handleCommand(player, "/execute positioned over world_surface 7 7 run setblock ~ ~ ~ minecraft:dirt")
	if got := w.BlockAt(7, 83, 7); got != dirt {
		t.Fatalf("world_surface over leaves 应放在 y=83, state=%d", got)
	}
	instance.handleCommand(player, "/execute positioned over motion_blocking_no_leaves 7 7 run setblock ~ ~ ~ minecraft:sand")
	sand := registry.BlockStateIDs["minecraft:sand"]
	found := false
	for y := 65; y <= 84; y++ {
		if w.BlockAt(7, y, 7) == sand {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("motion_blocking_no_leaves 应跳过树叶在下方放置沙")
	}
	_ = world.AirBlock
}
