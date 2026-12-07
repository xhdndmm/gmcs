//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFloorTorchDropsWhenSupportRemoved 验证地面火把在支撑方块被移除后
// 立即消失并掉落自身。
func TestFloorTorchDropsWhenSupportRemoved(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TorchSupport")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+3, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch := registry.BlockStateIDs["minecraft:torch"]
	if !w.SetBlock(x, y, z, stone) || !w.SetBlock(x, y+1, z, torch) {
		t.Fatal("无法放置测试方块")
	}
	w.SetBlock(x, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y, z, int32(world.AirBlock))
	if got := w.BlockAt(x, y+1, z); got != world.AirBlock {
		t.Fatalf("失去支撑的火把未移除：state=%d", got)
	}
	torchItem, err := registry.ItemID("minecraft:torch")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	found := false
	for _, entity := range instance.items {
		if entity.Stack.ItemID == torchItem && entity.Stack.Count > 0 {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("火把未掉落")
	}
}

// TestFloorTorchKeepsSupport 确保支撑仍在时不会误删火把。
func TestFloorTorchKeepsSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TorchKeep")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px), int(py)+3, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch := registry.BlockStateIDs["minecraft:torch"]
	w.SetBlock(x, y, z, stone)
	w.SetBlock(x, y+1, z, torch)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y+1, z, int32(torch))
	if got := w.BlockAt(x, y+1, z); got != torch {
		t.Fatalf("有支撑的火把被误删：state=%d", got)
	}
}

// TestAttachedBlocksDropWithSupport 覆盖墙式火把、梯子、拉杆、按钮、
// 墙式告示牌、铁轨和压力板在支撑被移除后的掉落。
func TestAttachedBlocksDropWithSupport(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AttachedDrop")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(px), int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	west := horizontalFacingIndex("west")
	east := horizontalFacingIndex("east")
	cases := []struct {
		name   string
		state  uint16
		offset [3]int
	}{
		{"wall_torch", registry.PlacementWallTorches["minecraft:wall_torch"][west], [3]int{1, 0, 0}},
		{"ladder", registry.PlacementLadders["minecraft:ladder"][west], [3]int{1, 0, 0}},
		{"lever", registry.PlacementFaceAttached["minecraft:lever"][1][west], [3]int{1, 0, 0}},
		{"oak_button", registry.PlacementFaceAttached["minecraft:oak_button"][1][west], [3]int{1, 0, 0}},
		{"oak_wall_sign", registry.PlacementWallSigns["minecraft:oak_wall_sign"][east], [3]int{1, 0, 0}},
		{"rail", registry.BlockStateIDs["minecraft:rail"], [3]int{0, 1, 0}},
		{"stone_pressure_plate", registry.BlockStateIDs["minecraft:stone_pressure_plate"], [3]int{0, 1, 0}},
	}
	for i, tc := range cases {
		x := baseX + i*3
		sx, sy, sz := x, baseY, baseZ
		ax, ay, az := sx+tc.offset[0], sy+tc.offset[1], sz+tc.offset[2]
		if !w.SetBlock(sx, sy, sz, stone) || !w.SetBlock(ax, ay, az, tc.state) {
			t.Fatalf("%s: 放置测试方块失败", tc.name)
		}
		w.SetBlock(sx, sy, sz, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, sx, sy, sz, int32(world.AirBlock))
		if got := w.BlockAt(ax, ay, az); got != world.AirBlock {
			t.Fatalf("%s: 失去支撑后未移除，state=%d", tc.name, got)
		}
	}
}
