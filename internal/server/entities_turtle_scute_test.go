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

// 小海龟成年掉鳞甲测试：AgeTicks 归零时生成 1 个 turtle_scute。

// TestBabyTurtleDropsScuteOnGrowth 验证成长掉鳞甲。
func TestBabyTurtleDropsScuteOnGrowth(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TurtleScute")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	turtle := instance.addBabyMob(world.DimensionOverworld, mobTurtle, x, y, z)
	if turtle == nil {
		t.Fatal("生成小海龟失败")
	}
	instance.entityMu.Lock()
	turtle.AgeTicks = 1
	instance.entityMu.Unlock()
	instance.tick()
	scuteID, err := registry.ItemID("minecraft:turtle_scute")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	count := int32(0)
	for _, dropped := range instance.items {
		if dropped.Stack.ItemID == scuteID {
			count += dropped.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("鳞甲掉落 = %d, want 1", count)
	}
	if turtle.Baby {
		t.Fatal("小海龟未成长")
	}
}
