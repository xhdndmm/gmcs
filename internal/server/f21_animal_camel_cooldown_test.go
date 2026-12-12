//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestF21AnimalCamelDashCooldownPersistence 验证骆驼冲刺冷却随 entities.json
// 往返，并在读档时限幅到原版 0–55 tick；冲刺动画状态本身不持久化。
func TestF21AnimalCamelDashCooldownPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	active := first.addMob(world.DimensionOverworld, mobCamel, x+1, y, z+1)
	clamped := first.addMob(world.DimensionOverworld, mobCamel, x+2, y, z+1)
	negative := first.addMob(world.DimensionOverworld, mobCamel, x+3, y, z+1)
	if active == nil || clamped == nil || negative == nil {
		t.Fatal("生成持久化测试骆驼失败")
	}
	first.entityMu.Lock()
	active.Baby = false
	active.PersistenceRequired = true
	active.CamelDashCooldown = 37
	active.CamelDashing = true
	clamped.Baby = false
	clamped.PersistenceRequired = true
	clamped.CamelDashCooldown = 999
	negative.Baby = false
	negative.PersistenceRequired = true
	negative.CamelDashCooldown = -5
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	type restoredCamel struct {
		cooldown int
		dashing  bool
	}
	find := func(wantX float64) restoredCamel {
		second.entityMu.Lock()
		defer second.entityMu.Unlock()
		for _, m := range second.mobs {
			if m.Kind == mobCamel && m.PersistenceRequired && math.Abs(m.X-wantX) <= 0.01 {
				return restoredCamel{cooldown: m.CamelDashCooldown, dashing: m.CamelDashing}
			}
		}
		return restoredCamel{cooldown: -1}
	}

	gotActive := find(x + 1)
	if gotActive.cooldown != 37 {
		t.Fatalf("恢复的骆驼冲刺冷却 = %d, want 37", gotActive.cooldown)
	}
	if gotActive.dashing {
		t.Fatal("冲刺动画状态不应随 entities.json 恢复")
	}
	if gotClamped := find(x + 2); gotClamped.cooldown != camelDashCooldownTicks {
		t.Fatalf("超上限冷却恢复 = %d, want %d", gotClamped.cooldown, camelDashCooldownTicks)
	}
	if gotNegative := find(x + 3); gotNegative.cooldown != 0 {
		t.Fatalf("负冷却恢复 = %d, want 0", gotNegative.cooldown)
	}
}
