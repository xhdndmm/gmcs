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

// TestChargedCreeperDropsHead 验证充能苦力怕炸死生物时额外掉落对应头颅，
// 且一次爆炸最多掉落一个头颅（原版 Creeper.killedEntity）。
func TestChargedCreeperDropsHead(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	w := instance.testWorld()
	const bx, by, bz = 8, 64, 8
	const x, y, z = float64(bx) + 0.5, float64(by), float64(bz) + 0.5
	// 清空爆心附近，避免方块破坏产生额外掉落干扰断言。
	for dx := -2; dx <= 2; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -2; dz <= 2; dz++ {
				w.SetBlock(bx+dx, by+dy, bz+dz, world.AirBlock)
			}
		}
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, x, y, z)
	second := instance.addMob(world.DimensionOverworld, mobZombie, x+0.2, y, z)
	if zombie == nil || second == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 1
	second.Health = 1
	instance.entityMu.Unlock()
	instance.damageMobsInExplosion(world.DimensionOverworld, x, y, z, 4, 10, true)

	instance.entityMu.Lock()
	headCount := 0
	for _, drop := range instance.items {
		if name, ok := registry.ItemName(drop.Stack.ItemID); ok && name == "minecraft:zombie_head" {
			headCount++
		}
	}
	instance.entityMu.Unlock()
	if headCount != 1 {
		t.Fatalf("充能苦力怕头颅掉落 = %d, want 1", headCount)
	}

	// 普通苦力怕爆炸不应掉落头颅。
	zombie = instance.addMob(world.DimensionOverworld, mobZombie, x, y, z)
	if zombie == nil {
		t.Fatal("生成第二只僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 1
	instance.entityMu.Unlock()
	instance.damageMobsInExplosion(world.DimensionOverworld, x, y, z, 4, 10, false)
	instance.entityMu.Lock()
	headCount = 0
	for _, drop := range instance.items {
		if name, ok := registry.ItemName(drop.Stack.ItemID); ok && name == "minecraft:zombie_head" {
			headCount++
		}
	}
	instance.entityMu.Unlock()
	if headCount != 1 {
		t.Fatalf("普通苦力怕不应新增头颅，当前 = %d", headCount)
	}
}

// TestExplosionDropsBlocks 验证爆炸销毁方块时会按概率掉落方块物品。
// 使用 power=1 使 1/power 掉落概率为 1，避免随机测试。
func TestExplosionDropsBlocks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoomDrops")
	defer instance.testWorld().Close()
	w := instance.testWorld()
	const x, y, z = 8, 30, 8
	if !w.SetBlock(x, y, z, world.StoneBlock) {
		t.Fatal("failed to place stone")
	}
	instance.explode(world.DimensionOverworld, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, "TNT", false)
	instance.entityMu.Lock()
	items := len(instance.items)
	instance.entityMu.Unlock()
	if items == 0 {
		t.Fatal("explosion should drop the destroyed stone block")
	}
}
