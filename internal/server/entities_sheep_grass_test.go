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

// 剪毛后的羊吃草测试：脚下草方块变泥土，Sheared 清零并进入冷却。

// TestShearedSheepEatsGrass 验证吃草重新长毛。
func TestShearedSheepEatsGrass(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SheepGrass")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	grass, ok := registry.BlockStateIDs["minecraft:grass_block"]
	if !ok || !instance.testWorld().SetBlock(int(x), int(y)-1, int(z), grass) {
		t.Fatal("无法放置草方块")
	}
	sheep := instance.addMob(world.DimensionOverworld, mobSheep, x, y, z)
	if sheep == nil {
		t.Fatal("生成羊失败")
	}
	instance.entityMu.Lock()
	sheep.Sheared = true
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	sheared := sheep.Sheared
	cooldown := sheep.SheepEatCooldown
	instance.entityMu.Unlock()
	if sheared {
		t.Fatal("羊吃草后仍标记为剪毛")
	}
	if cooldown != 1000 {
		t.Fatalf("吃草冷却 = %d, want 1000", cooldown)
	}
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(int(x), int(y)-1, int(z))); name != "minecraft:dirt" {
		t.Fatalf("吃草后方块 = %s, want dirt", name)
	}
}
