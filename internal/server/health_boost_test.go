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
