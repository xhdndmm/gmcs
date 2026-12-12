//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 僵尸增援测试：1.21.11 Zombie.hurtServer 只在困难难度、且
// level.isSpawningMonsters() 为真时，按 spawn_reinforcements 属性概率
// 在 7–40 格内生成同类增援。

// TestZombieReinforcementSpawnsNearbyZombie 验证命中概率分支生成增援。
// 属性概率固定为 1，避免依赖随机种子；普通难度由
// TestAIProbZombieReinforcementOnlyOnHard 覆盖。
func TestZombieReinforcementSpawnsNearbyZombie(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = true
	instance, _ := joinServer(t, cfg, "ZombieHelp")
	player := findSession(t, instance, "ZombieHelp")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+2, y, z)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.difficulty.Store(uint32(config.DifficultyHard))
	instance.entityMu.Lock()
	zombie.Health = 200
	zombie.ReinforcementChance = 1
	instance.entityMu.Unlock()
	player.setPlayerPosition(float64(x)+0.5, y, float64(z)+0.5, 90, 0)
	if count := countMobsOfKind(instance, mobZombie); count != 1 {
		t.Fatalf("初始僵尸数量 = %d, want 1", count)
	}

	instance.handleAttack(player, zombie.ID)

	if count := countMobsOfKind(instance, mobZombie); count != 2 {
		instance.entityMu.Lock()
		hp, cooldown := zombie.Health, zombie.HurtCooldown
		instance.entityMu.Unlock()
		t.Fatalf("增援后僵尸数量 = %d, want 2 (原僵尸生命 %v 冷却 %d)", count, hp, cooldown)
	}
}
