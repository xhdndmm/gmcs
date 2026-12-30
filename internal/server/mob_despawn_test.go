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

func TestMobRemoveWhenFarAwayPolicy(t *testing.T) {
	tests := []struct {
		name string
		mob  mob
		want bool
	}{
		{name: "zombie", mob: mob{Kind: mobZombie}, want: true},
		{name: "fish", mob: mob{Kind: mobCod}, want: true},
		{name: "axolotl", mob: mob{Kind: mobAxolotl}, want: true},
		{name: "baby axolotl", mob: mob{Kind: mobAxolotl, Baby: true}, want: false},
		{name: "cow", mob: mob{Kind: mobCow}, want: false},
		{name: "villager", mob: mob{Kind: mobVillager}, want: false},
		{name: "iron golem", mob: mob{Kind: mobIronGolem}, want: false},
		{name: "shulker", mob: mob{Kind: mobShulker}, want: false},
		{name: "warden", mob: mob{Kind: mobWarden}, want: false},
		{name: "wither", mob: mob{Kind: mobWither}, want: false},
		{name: "young cat", mob: mob{Kind: mobCat, TicksLived: mobFelineDespawnAge}, want: false},
		{name: "adult untamed cat", mob: mob{Kind: mobCat, TicksLived: mobFelineDespawnAge + 1}, want: true},
		{name: "tamed cat", mob: mob{Kind: mobCat, TicksLived: mobFelineDespawnAge + 1, Tamed: true}, want: false},
		{name: "young ocelot", mob: mob{Kind: mobOcelot, TicksLived: mobFelineDespawnAge}, want: false},
		{name: "trusting ocelot", mob: mob{Kind: mobOcelot, TicksLived: mobFelineDespawnAge + 1, Tamed: true}, want: false},
		{name: "adult untamed ocelot", mob: mob{Kind: mobOcelot, TicksLived: mobFelineDespawnAge + 1}, want: true},
		{name: "named zombie", mob: mob{Kind: mobZombie, CustomName: "Persistence"}, want: false},
		{name: "persistence required zombie", mob: mob{Kind: mobZombie, PersistenceRequired: true}, want: false},
		{name: "tamed wolf", mob: mob{Kind: mobWolf, Tamed: true}, want: false},
		{name: "leashed zombie", mob: mob{Kind: mobZombie, LeashHolder: [16]byte{1}}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mobRemoveWhenFarAway(&test.mob); got != test.want {
				t.Fatalf("mobRemoveWhenFarAway() = %v, want %v", got, test.want)
			}
		})
	}
	if got := mobDespawnDistance(&mob{Kind: mobCod}); got != mobWaterAmbientRange {
		t.Fatalf("water ambient despawn distance = %v, want %v", got, mobWaterAmbientRange)
	}
	if got := mobDespawnDistance(&mob{Kind: mobZombie}); got != mobDespawnRange {
		t.Fatalf("monster despawn distance = %v, want %v", got, mobDespawnRange)
	}
}

func TestMobDespawnDistanceAndPersistence(t *testing.T) {
	newFixture := func(t *testing.T, kind mobKind, customName string) (*Server, *mob, *session) {
		t.Helper()
		cfg := config.Default()
		cfg.WorldDir = t.TempDir()
		cfg.SpawnMonsters = false
		instance, err := newServer(cfg, testGenerator{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := instance.worldFor(world.DimensionOverworld).Close(); err != nil {
				t.Errorf("close world: %v", err)
			}
		})
		spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
		player := &session{server: instance, entityID: instance.entityIDs.Add(1), health: maxPlayerHealth}
		player.pose.Store(&playerPose{
			dim: world.DimensionOverworld,
			x:   spawnX,
			y:   spawnY,
			z:   spawnZ,
		})
		entity := &mob{
			ID:         instance.entityIDs.Add(1),
			Kind:       kind,
			CustomName: customName,
			Dim:        world.DimensionOverworld,
			X:          spawnX + 130,
			Y:          spawnY,
			Z:          spawnZ,
			Health:     mobKinds[kind].health,
		}
		instance.entityMu.Lock()
		instance.mobs[entity.ID] = entity
		instance.entityMu.Unlock()
		return instance, entity, player
	}

	t.Run("monster beyond 128", func(t *testing.T) {
		instance, entity, player := newFixture(t, mobZombie, "")
		instance.tickMobs([]*session{player})
		instance.entityMu.Lock()
		_, exists := instance.mobs[entity.ID]
		instance.entityMu.Unlock()
		if exists {
			t.Fatal("monster remained beyond the 128-block despawn distance")
		}
	})

	t.Run("monster inside 128", func(t *testing.T) {
		instance, entity, player := newFixture(t, mobZombie, "")
		entity.X -= 20
		instance.tickMobs([]*session{player})
		instance.entityMu.Lock()
		_, exists := instance.mobs[entity.ID]
		instance.entityMu.Unlock()
		if !exists {
			t.Fatal("monster despawned inside the 128-block despawn distance")
		}
	})

	t.Run("named monster beyond 128", func(t *testing.T) {
		instance, entity, player := newFixture(t, mobZombie, "Persistent")
		instance.tickMobs([]*session{player})
		instance.entityMu.Lock()
		_, exists := instance.mobs[entity.ID]
		instance.entityMu.Unlock()
		if !exists {
			t.Fatal("named monster despawned")
		}
		if entity.NoActionTime != 0 {
			t.Fatalf("named monster NoActionTime = %d, want 0", entity.NoActionTime)
		}
	})

	t.Run("animal beyond 128", func(t *testing.T) {
		instance, entity, player := newFixture(t, mobCow, "")
		instance.tickMobs([]*session{player})
		instance.entityMu.Lock()
		_, exists := instance.mobs[entity.ID]
		instance.entityMu.Unlock()
		if !exists {
			t.Fatal("animal despawned beyond the 128-block range")
		}
	})

	t.Run("water ambient beyond 64", func(t *testing.T) {
		instance, entity, player := newFixture(t, mobCod, "")
		entity.X -= 60
		instance.tickMobs([]*session{player})
		instance.entityMu.Lock()
		_, exists := instance.mobs[entity.ID]
		instance.entityMu.Unlock()
		if exists {
			t.Fatal("water ambient mob remained beyond the 64-block despawn distance")
		}
	})
}

// TestStatusEffectAttackCooldownTargetSelectionAndDespawnEdgeCases 验证：
// 1. 急迫/挖掘疲劳修正近战攻击冷却，失明/黑暗收缩目标选择探测半径；
// 2. 反弃用细项：猫/豹猫 2400 tick 年龄阈值、巡逻队成员/队长例外、猪灵幼年/交易与猪灵蛮兵、僵尸村民治愈/交易持久化。
func TestStatusEffectAttackCooldownTargetSelectionAndDespawnEdgeCases(t *testing.T) {
	// 1) 状态效果对攻击冷却与索敌距离的影响
	m := &mob{Kind: mobZombie}
	if got := mobAttackCooldownFor(m, mobAttackCooldown); got != mobAttackCooldown {
		t.Fatalf("base attack cooldown = %d, want %d", got, mobAttackCooldown)
	}
	m.Effects[registry.MobEffectHaste] = mobEffectInstance{active: true, amplifier: 1, duration: 100}
	if got := mobAttackCooldownFor(m, mobAttackCooldown); got >= mobAttackCooldown {
		t.Fatalf("haste II should shorten attack cooldown, got %d", got)
	}
	m.Effects[registry.MobEffectHaste] = mobEffectInstance{}
	m.Effects[registry.MobEffectMiningFatigue] = mobEffectInstance{active: true, amplifier: 1, duration: 100}
	if got := mobAttackCooldownFor(m, mobAttackCooldown); got <= mobAttackCooldown {
		t.Fatalf("mining fatigue II should lengthen attack cooldown, got %d", got)
	}
	if got := mobTargetFollowRange(m, 16.0); got != 16.0 {
		t.Fatalf("base follow range = %.1f, want 16.0", got)
	}
	m.Effects[registry.MobEffectDarkness] = mobEffectInstance{active: true, duration: 100}
	if got := mobTargetFollowRange(m, 16.0); got != 8.0 {
		t.Fatalf("darkness follow range = %.1f, want 8.0", got)
	}
	m.Effects[registry.MobEffectBlindness] = mobEffectInstance{active: true, duration: 100}
	if got := mobTargetFollowRange(m, 16.0); got != 4.0 {
		t.Fatalf("blindness follow range = %.1f, want 4.0", got)
	}

	// 2) 反弃用细项
	cases := []struct {
		name string
		mob  mob
		want bool
	}{
		{name: "patrol member pillager", mob: mob{Kind: mobPillager, PatrolMember: true}, want: false},
		{name: "patrol captain pillager", mob: mob{Kind: mobPillager, RaidCaptain: true}, want: false},
		{name: "regular pillager", mob: mob{Kind: mobPillager}, want: true},
		{name: "piglin brute persistent", mob: mob{Kind: mobPiglinBrute}, want: false},
		{name: "baby piglin persistent", mob: mob{Kind: mobPiglin, Baby: true}, want: false},
		{name: "bartering piglin persistent", mob: mob{Kind: mobPiglin, PiglinBarterTicks: 40}, want: false},
		{name: "adult idle piglin despawns", mob: mob{Kind: mobPiglin}, want: true},
		{name: "traded zombie villager persistent", mob: mob{Kind: mobZombieVillager, TradeXP: 10}, want: false},
		{name: "curing zombie villager persistent", mob: mob{Kind: mobZombieVillager, CureTicks: 100}, want: false},
		{name: "untraded zombie villager despawns", mob: mob{Kind: mobZombieVillager}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mobRemoveWhenFarAway(&tc.mob); got != tc.want {
				t.Fatalf("mobRemoveWhenFarAway(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}
