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
