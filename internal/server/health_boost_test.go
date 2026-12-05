//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// TestHealthBoostRaisesMaxAndClampsOnExpiry 验证生命提升每级 +4 最大生命，
// 治疗不会超过提高后的上限，效果结束后/手动移除时生命夹回上限。
func TestHealthBoostRaisesMaxAndClampsOnExpiry(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Boosted")
	player := findSession(t, instance, "Boosted")

	if got := player.maxHealth(); got != maxPlayerHealth {
		t.Fatalf("base max health = %v, want %v", got, maxPlayerHealth)
	}
	player.applyEffect(registry.MobEffectHealthBoost, 2, 0, false)
	if got := player.maxHealth(); got != maxPlayerHealth+4 {
		t.Fatalf("health boost max = %v, want %v", got, maxPlayerHealth+4)
	}
	player.healImmediate(100)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth+4 {
		t.Fatalf("healed health = %v, want %v", health, maxPlayerHealth+4)
	}
	for i := 0; i < 2; i++ {
		player.tickEffects()
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("health after expiry = %v, want %v", health, maxPlayerHealth)
	}

	// 更高等级提供 +12 最大生命；手动移除后同样夹回基础上限。
	player.applyEffect(registry.MobEffectHealthBoost, 100, 2, false)
	if got := player.maxHealth(); got != maxPlayerHealth+12 {
		t.Fatalf("amplifier 2 max health = %v, want %v", got, maxPlayerHealth+12)
	}
	player.healImmediate(100)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth+12 {
		t.Fatalf("boosted health = %v, want %v", health, maxPlayerHealth+12)
	}
	player.removeEffect(registry.MobEffectHealthBoost)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("health after removal = %v, want %v", health, maxPlayerHealth)
	}
}

// TestHungerTickWithHealthBoostDoesNotDeadlock 回归 applyHungerTick 持有
// stateMu 时调用公开 maxHealth() 导致的自我死锁。
func TestHungerTickWithHealthBoostDoesNotDeadlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "HungryBoosted")
	player := findSession(t, instance, "HungryBoosted")
	player.applyEffect(registry.MobEffectHealthBoost, 100, 0, false)
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	// 饱食度为 0 时走 FoodData.tick 的慢速恢复分支（每 80 tick +1）。
	player.saturation = 0
	player.foodTimer = playerSlowRegenInterval - 1
	player.stateMu.Unlock()
	status := player.applyHungerTick()
	if !status.changed || status.health != maxPlayerHealth+1 {
		t.Fatalf("hunger tick status = %+v, want health %v", status, maxPlayerHealth+1)
	}
}
