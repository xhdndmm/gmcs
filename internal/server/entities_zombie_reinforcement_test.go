//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 僵尸增援测试：命中未死亡僵尸时按 5% 概率在附近生成一只普通僵尸。

// TestZombieReinforcementSpawnsNearbyZombie 验证命中概率分支生成增援。
func TestZombieReinforcementSpawnsNearbyZombie(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ZombieHelp")
	player := findSession(t, instance, "ZombieHelp")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+2, y, z)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 200
	instance.entityMu.Unlock()
	player.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 90, 0)
	if count := countMobsOfKind(instance, mobZombie); count != 1 {
		t.Fatalf("初始僵尸数量 = %d, want 1", count)
	}

	// 找到第一个使增援概率命中的种子；handleAttack 在此之前不消耗随机数。
	seed := uint64(0)
	for candidate := uint64(1); candidate < 10000; candidate++ {
		instance.randState.Store(candidate)
		// 荆棘掷骰先消耗一次随机数，增援判定是第二次。
		instance.nextRandom()
		if instance.nextRandom()%100 < 5 {
			seed = candidate
			break
		}
	}
	if seed == 0 {
		t.Fatal("找不到增援命中的随机种子")
	}
	instance.randState.Store(seed)
	instance.handleAttack(player, zombie.ID)

	if count := countMobsOfKind(instance, mobZombie); count != 2 {
		instance.entityMu.Lock()
		hp, cooldown := zombie.Health, zombie.HurtCooldown
		instance.entityMu.Unlock()
		t.Fatalf("增援后僵尸数量 = %d, want 2 (原僵尸生命 %v 冷却 %d)", count, hp, cooldown)
	}
}
