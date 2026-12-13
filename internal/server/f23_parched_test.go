//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f23ParchedTestServer 启动一台手动 tick 的测试服务器，并把世界时间固定
// 在夜晚，避免亡灵在白天被阳光点燃干扰断言。
func f23ParchedTestServer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	instance.worldAge.Store(worldNightStart)
	if !instance.arrowsEnabled {
		t.Fatal("arrows disabled: registry data missing")
	}
	return instance, findSession(t, instance, name)
}

// TestF23ParchedRangedAttackAndDamage 验证 Parched 在射程内以普通箭射击，
// 箭伤害为 2；同时核对反编译 Parched.createAttributes 的 16 点最大生命。
// 射程外不生成箭矢。
func TestF23ParchedRangedAttackAndDamage(t *testing.T) {
	t.Run("in range", func(t *testing.T) {
		instance, _ := f23ParchedTestServer(t, "F23ParRange")
		spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
		clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
			int(math.Floor(spawnZ)), 1, 8)

		parched := instance.addMob(world.DimensionOverworld, mobParched, spawnX, spawnY, spawnZ+6)
		if parched == nil {
			t.Fatal("Parched 生成失败")
		}
		instance.entityMu.Lock()
		health := parched.Health
		parched.ShootCooldown = 0
		instance.entityMu.Unlock()
		if health != 16 || mobKinds[mobParched].health != 16 {
			t.Fatalf("Parched 最大生命 = %v/%v, want 16/16",
				health, mobKinds[mobParched].health)
		}

		instance.tick()

		instance.entityMu.Lock()
		count := len(instance.arrows)
		var (
			damage        float32
			weaknessTicks int32
			shooterID     int32
		)
		for _, arrow := range instance.arrows {
			damage = arrow.Damage
			weaknessTicks = arrow.WeaknessTicks
			shooterID = arrow.ShooterMobID
		}
		instance.entityMu.Unlock()
		if count != 1 {
			t.Fatalf("Parched 射出的箭 = %d, want 1", count)
		}
		if damage != skeletonArrowDamage {
			t.Fatalf("Parched 箭伤害 = %v, want %v", damage, skeletonArrowDamage)
		}
		if weaknessTicks != parchedArrowWeaknessTicks {
			t.Fatalf("Parched 箭 WeaknessTicks = %d, want %d",
				weaknessTicks, parchedArrowWeaknessTicks)
		}
		if shooterID != parched.ID {
			t.Fatalf("Parched 箭射手 = %d, want %d", shooterID, parched.ID)
		}
	})

	t.Run("out of range", func(t *testing.T) {
		instance, _ := f23ParchedTestServer(t, "F23ParchedFar")
		spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
		clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
			int(math.Floor(spawnZ)), 1, 20)

		// RangedBowAttackGoal 的攻击半径是 15 格：16 格外不射击。
		parched := instance.addMob(world.DimensionOverworld, mobParched, spawnX, spawnY, spawnZ+16)
		if parched == nil {
			t.Fatal("Parched 生成失败")
		}
		instance.entityMu.Lock()
		parched.ShootCooldown = 0
		instance.entityMu.Unlock()

		instance.tick()

		instance.entityMu.Lock()
		count := len(instance.arrows)
		instance.entityMu.Unlock()
		if count != 0 {
			t.Fatalf("射程外的 Parched 射出了 %d 支箭, want 0", count)
		}
	})
}

// TestF23ParchedShootCooldownByDifficulty 验证 Parched 的射击间隔：
// 普通难度 70 tick，困难难度 50 tick（Parched.getAttackInterval /
// getHardAttackInterval）。
func TestF23ParchedShootCooldownByDifficulty(t *testing.T) {
	cases := []struct {
		name       string
		difficulty config.Difficulty
		want       int
	}{
		{"normal", config.DifficultyNormal, parchedShootCooldownNormal},
		{"hard", config.DifficultyHard, parchedShootCooldownHard},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance, _ := f23ParchedTestServer(t, map[string]string{"normal": "F23PCnormal", "hard": "F23PChard"}[tc.name])
			instance.difficulty.Store(uint32(tc.difficulty))
			spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
			clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
				int(math.Floor(spawnZ)), 1, 8)

			parched := instance.addMob(world.DimensionOverworld, mobParched, spawnX, spawnY, spawnZ+6)
			if parched == nil {
				t.Fatal("Parched 生成失败")
			}
			instance.entityMu.Lock()
			parched.ShootCooldown = 0
			instance.entityMu.Unlock()

			instance.tick()

			instance.entityMu.Lock()
			cooldown := parched.ShootCooldown
			arrows := len(instance.arrows)
			instance.entityMu.Unlock()
			if arrows != 1 {
				t.Fatalf("Parched 射出的箭 = %d, want 1", arrows)
			}
			if cooldown != tc.want {
				t.Fatalf("%s 难度下 Parched 射击冷却 = %d, want %d",
					tc.name, cooldown, tc.want)
			}
		})
	}
}

// TestF23ParchedArrowAppliesWeakness 验证带 WeaknessTicks 的 Parched 箭
// 命中玩家后施加 30 秒（600 tick）Weakness I。
func TestF23ParchedArrowAppliesWeakness(t *testing.T) {
	instance, player := f23ParchedTestServer(t, "F23ParWeak")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
		int(math.Floor(spawnZ)), 1, 4)

	arrow := instance.spawnArrow(world.DimensionOverworld,
		spawnX, spawnY+playerEyeHeight, spawnZ+3,
		0, 0, -3, skeletonArrowDamage, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow 返回 nil")
	}
	instance.entityMu.Lock()
	arrow.WeaknessTicks = parchedArrowWeaknessTicks
	instance.entityMu.Unlock()

	instance.tick()

	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("Parched 箭未命中玩家：health = %v, want < %v", health, maxPlayerHealth)
	}
	player.stateMu.Lock()
	weakness := player.effects[registry.MobEffectWeakness]
	player.stateMu.Unlock()
	if !weakness.active || weakness.amplifier != 0 || weakness.duration != parchedArrowWeaknessTicks {
		t.Fatalf("玩家 Weakness = {active %v, 等级 %d, 时长 %d}, want {true, 0, %d}",
			weakness.active, weakness.amplifier, weakness.duration, parchedArrowWeaknessTicks)
	}
}

// TestF23ParchedWeaknessImmunity 验证 Parched.canBeAffected 对 Weakness
// 返回 false：同样的虚弱箭命中猪会施加 Weakness，命中 Parched 则被忽略。
func TestF23ParchedWeaknessImmunity(t *testing.T) {
	cases := []struct {
		name   string
		kind   mobKind
		immune bool
	}{
		{"pig", mobPig, false},
		{"parched", mobParched, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance, _ := f23ParchedTestServer(t, map[string]string{"pig": "F23PImmunePig", "parched": "F23PImmuneP"}[tc.name])
			spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
			clearCorridor(instance, int(math.Floor(spawnX)), int(math.Floor(spawnY))-1,
				int(math.Floor(spawnZ)), 1, 4)

			target := instance.addMob(world.DimensionOverworld, tc.kind, spawnX, spawnY, spawnZ+2)
			if target == nil {
				t.Fatal("目标生物生成失败")
			}
			instance.entityMu.Lock()
			target.NoAI = true
			healthBefore := target.Health
			instance.entityMu.Unlock()

			arrow := instance.spawnArrow(world.DimensionOverworld,
				spawnX, spawnY+0.8, spawnZ,
				0, 0, 3, skeletonArrowDamage, 0, 0, false, 0)
			if arrow == nil {
				t.Fatal("spawnArrow 返回 nil")
			}
			instance.entityMu.Lock()
			arrow.WeaknessTicks = parchedArrowWeaknessTicks
			instance.entityMu.Unlock()

			instance.tick()

			instance.entityMu.Lock()
			weakness := target.Effects[registry.MobEffectWeakness]
			healthAfter := target.Health
			instance.entityMu.Unlock()
			if healthAfter >= healthBefore {
				t.Fatalf("虚弱箭未命中 %s：health = %v, want < %v",
					mobKinds[tc.kind].name, healthAfter, healthBefore)
			}
			if tc.immune {
				if weakness.active {
					t.Fatalf("Parched 不应受到 Weakness，实际 = {等级 %d, 时长 %d}",
						weakness.amplifier, weakness.duration)
				}
				// 虚弱药箭走 PotionID 路径时同样应被 canBeAffected 拦截。
				instance.entityMu.Lock()
				target.HurtCooldown = 0
				instance.entityMu.Unlock()
				potionArrow := instance.spawnArrow(world.DimensionOverworld,
					spawnX, spawnY+0.8, spawnZ,
					0, 0, 3, skeletonArrowDamage, 0, 0, false, registry.PotionWeakness+1)
				if potionArrow == nil {
					t.Fatal("spawnArrow 返回 nil")
				}
				instance.tick()
				instance.entityMu.Lock()
				weakness = target.Effects[registry.MobEffectWeakness]
				potionHealth := target.Health
				instance.entityMu.Unlock()
				if potionHealth >= healthAfter {
					t.Fatalf("虚弱药箭未命中 Parched：health = %v, want < %v",
						potionHealth, healthAfter)
				}
				if weakness.active {
					t.Fatalf("Parched 不应受到虚弱药箭的 Weakness，实际 = {等级 %d, 时长 %d}",
						weakness.amplifier, weakness.duration)
				}
				return
			}
			if !weakness.active || weakness.amplifier != 0 || weakness.duration != parchedArrowWeaknessTicks {
				t.Fatalf("%s Weakness = {active %v, 等级 %d, 时长 %d}, want {true, 0, %d}",
					mobKinds[tc.kind].name, weakness.active, weakness.amplifier,
					weakness.duration, parchedArrowWeaknessTicks)
			}
		})
	}
}

// TestF23ParchedWeaknessTippedArrowDrop 验证玩家击杀 Parched 时按
// entities/parched.json 掉落 0–1 支 Weakness 药箭（抢夺上限 1）。
func TestF23ParchedWeaknessTippedArrowDrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	instance.entityMu.Lock()
	clear(instance.items)
	instance.entityMu.Unlock()
	for i := 0; i < 200; i++ {
		instance.dropMobLoot(mobParched, world.DimensionOverworld, 0.5, 64, 0.5, 0, false, true)
	}

	instance.entityMu.Lock()
	found := false
	for _, drop := range instance.items {
		name, ok := registry.ItemName(drop.Stack.ItemID)
		if !ok || name != "minecraft:tipped_arrow" {
			continue
		}
		if drop.Stack.PotionID == registry.PotionWeakness+1 && drop.Stack.Count >= 1 {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("玩家击杀 Parched 后没有掉落 Weakness 药箭")
	}
}
