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

// TestVillagerGossipSpawnsIronGolem 验证村民被生物攻击后记录负面声望，
// 并在村庄条件满足时于下一 tick 生成铁傀儡。
func TestVillagerGossipSpawnsIronGolem(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	flattenTestArea(instance, 8, groundY+1, 8, 12)
	// 简化村庄：5 个村民 + 一张床 + 一个工作站，都在 10 格 AABB 内。
	placeBlockAt(t, instance, 6, groundY+1, 8, "minecraft:red_bed")
	placeBlockAt(t, instance, 10, groundY+1, 8, "minecraft:composter")
	positions := [][2]float64{
		{7.5, 7.5}, {8.5, 7.5}, {9.5, 7.5}, {7.5, 9.5}, {8.5, 9.5},
	}
	villagers := make([]*mob, 0, len(positions))
	for _, pos := range positions {
		villager := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager,
			pos[0], float64(groundY+1), pos[1], 0, false, func(m *mob) {
				m.NoAI = true
				m.Baby = false
				m.AgeTicks = 0
			})
		if villager == nil {
			t.Fatal("生成村民失败")
		}
		villagers = append(villagers, villager)
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 13.5, float64(groundY+1), 8.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}

	instance.entityMu.Lock()
	var env mobEnvironment
	hit := instance.damageMobFrom(zombie, villagers[0], 1, instance.mobAttackDamageTypeID, &env)
	reputation := villagers[0].VillagerGossipReputation
	gossipName := villagers[0].VillagerGossipName
	pending := villagers[0].VillageGolemSpawnPending
	instance.entityMu.Unlock()
	if !hit {
		t.Fatal("僵尸攻击村民未生效")
	}
	if reputation >= 0 {
		t.Fatalf("受击后村民负面声望 = %d, want < 0", reputation)
	}
	if gossipName != mobKinds[mobZombie].name {
		t.Fatalf("gossip 攻击者 = %q, want %q", gossipName, mobKinds[mobZombie].name)
	}
	if !pending {
		t.Fatal("受击后应标记下一次 tick 检查铁傀儡生成")
	}

	instance.tickMobs(nil)
	if got := striderHoglinFoxCountKind(instance, mobIronGolem); got != 1 {
		t.Fatalf("村庄条件满足时铁傀儡数量 = %d, want 1", got)
	}
	// 同一村民进入冷却，连续 tick 不应刷出第二只铁傀儡。
	instance.tickMobs(nil)
	if got := striderHoglinFoxCountKind(instance, mobIronGolem); got != 1 {
		t.Fatalf("冷却期间铁傀儡数量 = %d, want 1", got)
	}
}

// TestVillagerGossipRequiresVillageConditions 验证缺少足够村民或床/工作站
// 时不会生成铁傀儡。
func TestVillagerGossipRequiresVillageConditions(t *testing.T) {
	cases := []struct {
		name        string
		villagers   int
		bed         bool
		workstation bool
	}{
		{"tooFewVillagers", 2, true, true},
		{"noBedOrWorkstation", 5, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			if !instance.mobsEnabled {
				t.Skip("生物系统未启用")
			}
			groundY := hopperTestPad(t, instance, 8, 8, 8)
			flattenTestArea(instance, 8, groundY+1, 8, 12)
			if tc.bed {
				placeBlockAt(t, instance, 6, groundY+1, 8, "minecraft:red_bed")
			}
			if tc.workstation {
				placeBlockAt(t, instance, 10, groundY+1, 8, "minecraft:composter")
			}
			villagers := make([]*mob, 0, tc.villagers)
			for i := 0; i < tc.villagers; i++ {
				villager := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager,
					7.5+float64(i%3), float64(groundY+1), 7.5+float64(i/3), 0, false,
					func(m *mob) { m.NoAI = true; m.Baby = false; m.AgeTicks = 0 })
				if villager == nil {
					t.Fatal("生成村民失败")
				}
				villagers = append(villagers, villager)
			}
			zombie := instance.addMob(world.DimensionOverworld, mobZombie, 13.5, float64(groundY+1), 8.5)
			if zombie == nil {
				t.Fatal("生成僵尸失败")
			}
			instance.entityMu.Lock()
			var env mobEnvironment
			instance.damageMobFrom(zombie, villagers[0], 1, instance.mobAttackDamageTypeID, &env)
			instance.entityMu.Unlock()
			instance.tickMobs(nil)
			if got := striderHoglinFoxCountKind(instance, mobIronGolem); got != 0 {
				t.Fatalf("村庄条件不满足时铁傀儡数量 = %d, want 0", got)
			}
		})
	}
}

// TestPlayerAttackRecordsVillagerGossip 验证玩家近战路径同样写入负面声望。
func TestPlayerAttackRecordsVillagerGossip(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "VillagerGossip")
	player := findSession(t, instance, "VillagerGossip")
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	flattenTestArea(instance, baseX, baseY, baseZ, 6)
	player.setPlayerPosition(float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5, 0, 0)
	villager := instance.addMobSpawnConfigured(world.DimensionOverworld, mobVillager,
		float64(baseX)+2.0, float64(baseY), float64(baseZ)+0.5, 0, false, func(m *mob) {
			m.NoAI = true
			m.Baby = false
			m.AgeTicks = 0
		})
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	instance.handleAttack(player, villager.ID)
	instance.entityMu.Lock()
	reputation := villager.VillagerGossipReputation
	gossipName := villager.VillagerGossipName
	instance.entityMu.Unlock()
	if reputation >= 0 {
		t.Fatalf("玩家攻击后村民负面声望 = %d, want < 0", reputation)
	}
	if gossipName != player.name {
		t.Fatalf("gossip 攻击者 = %q, want %q", gossipName, player.name)
	}
}
