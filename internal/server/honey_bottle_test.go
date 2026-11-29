//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// TestHoneyBottleClearsPoisonAndReturnsBottle 验证蜂蜜瓶：
// 恢复饥饿值、清除中毒效果，并把物品替换为玻璃瓶。
func TestHoneyBottleClearsPoisonAndReturnsBottle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:honey_bottle"}
	instance, conn := joinServer(t, cfg, "HoneyDrinker")
	player := findSession(t, instance, "HoneyDrinker")
	// 先停止读循环，避免测试直接驱动 completeEating 与 updateEating 并发。
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, player.uuid)

	player.stateMu.Lock()
	player.food = 10
	player.saturation = 0
	player.stateMu.Unlock()
	player.applyEffect(registry.MobEffectPoison, 200, 0, false)

	player.eating = true
	player.eatingSlot = 0
	player.eatingItemID = mustItemID(t, "minecraft:honey_bottle")
	player.eatDeadline = time.Now().Add(-time.Second)
	player.completeEating()

	_, food, _ := player.healthStatus()
	if food <= 10 {
		t.Fatalf("蜂蜜瓶未恢复饥饿值：food=%d", food)
	}
	player.stateMu.Lock()
	poisoned := player.effects[registry.MobEffectPoison].active
	player.stateMu.Unlock()
	if poisoned {
		t.Fatal("蜂蜜瓶未清除中毒效果")
	}
	glass := mustItemID(t, "minecraft:glass_bottle")
	if stack := player.inventory.Get(0); stack.ItemID != glass || stack.Count != 1 {
		t.Fatalf("饮用后物品 = %+v, want 玻璃瓶×1", stack)
	}
}
