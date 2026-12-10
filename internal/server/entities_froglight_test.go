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

// 青蛙吞食小史莱姆测试：目标被移除，原位置变成对应群系的蛙明灯。

// TestFrogEatsSmallSlimeForFroglight 验证普通史莱姆被吞食并生成蛙明灯。
func TestFrogEatsSmallSlimeForFroglight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogEat")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+2, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 1
	instance.entityMu.Unlock()
	instance.tick()
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(int(x)+2, int(y), int(z)))
	if !ok || name != "minecraft:ochre_froglight" {
		t.Fatalf("青蛙捕食后方块 = %s (ok=%v), want ochre_froglight", name, ok)
	}
	if countMobsOfKind(instance, mobSlime) != 0 {
		t.Fatal("被吞食的史莱姆仍在生物表中")
	}
}

// TestFrogIgnoresLargeSlime 验证大史莱姆不会被吞食。
func TestFrogIgnoresLargeSlime(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogBig")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+2, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 2
	instance.entityMu.Unlock()
	instance.tick()
	if countMobsOfKind(instance, mobSlime) != 1 {
		t.Fatal("大史莱姆被青蛙吞食")
	}
}
