//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestSpawnQuotaVanillaCategoryChunkDensityAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SpawnDensity")
	defer conn.Close()

	const x, z = 8, 8
	dim := world.DimensionOverworld

	// 1. WATER_CREATURE (squid, cap 4) 与 WATER_AMBIENT (cod, cap 8) 同区块独立计数
	squidCap := vanillaMobPerChunkDensityCap(vanillaMobWaterCreature)
	for i := 0; i < squidCap; i++ {
		if instance.addMob(dim, mobSquid, float64(x)+0.5, 60, float64(z)+0.5) == nil {
			t.Fatalf("addMob squid #%d failed", i)
		}
	}
	if !instance.vanillaMobChunkDensityExceeded(dim, x, z, vanillaMobWaterCreature) {
		t.Fatal("WATER_CREATURE 达到单区块密度上限后未判定超限")
	}
	if m := instance.spawnNaturalMob(dim, mobSquid, float64(x)+0.5, 60, float64(z)+0.5); m != nil {
		t.Fatal("WATER_CREATURE 单区块已满，spawnNaturalMob 仍生成了鱿鱼")
	}
	// 同区块的 WATER_AMBIENT (cod) 仍应可生成（只要总 mobCategoryWater 未满）
	if instance.vanillaMobChunkDensityExceeded(dim, x, z, vanillaMobWaterAmbient) {
		t.Fatal("WATER_CREATURE 不应挤占 WATER_AMBIENT 的原版单区块密度")
	}
	if m := instance.spawnNaturalMob(dim, mobCod, float64(x)+0.5, 60, float64(z)+0.5); m == nil {
		t.Fatal("同区块 WATER_AMBIENT 应允许自然生成")
	}

	// 2. 持久化（已命名）生物不计入自然刷怪配额与单区块密度上限
	const cx, cz = 24, 8 // 区块 (1, 0)
	monsterCap := mobPerChunkDensityCap(mobCategoryMonster)
	for i := 0; i < monsterCap; i++ {
		m := instance.addMob(dim, mobZombie, float64(cx)+0.5, 64, float64(cz)+0.5)
		if m == nil {
			t.Fatalf("addMob named zombie #%d failed", i)
		}
		instance.entityMu.Lock()
		m.CustomName = "Keeper"
		instance.entityMu.Unlock()
	}
	if instance.mobChunkDensityExceeded(dim, cx, cz, mobCategoryMonster) {
		t.Fatal("已命名持久化生物不应计入单区块密度上限")
	}
	if counts := instance.countMobsForSpawn(dim); counts.vanilla[vanillaMobMonster] != 0 {
		t.Fatalf("已命名持久化怪物不应计入自然 mobcap：got %d, want 0", counts.vanilla[vanillaMobMonster])
	}
	if m := instance.spawnNaturalMob(dim, mobZombie, float64(cx)+0.5, 64, float64(cz)+0.5); m == nil {
		t.Fatal("仅存在持久化怪物时，自然刷怪应仍可生成")
	}
}

func TestSpawnQuotaVanillaCategoryTimers(t *testing.T) {
	s := &Server{}
	var counts [vanillaMobCategoryTotal]int
	for tick := 0; tick < mobCreatureSpawnInterval; tick++ {
		for _, cat := range s.vanillaMobSpawnDueCategories() {
			counts[cat]++
		}
	}
	if counts[vanillaMobMonster] != mobCreatureSpawnInterval {
		t.Fatalf("MONSTER 400 tick 到期次数 = %d, want %d", counts[vanillaMobMonster], mobCreatureSpawnInterval)
	}
	if counts[vanillaMobCreature] != 1 {
		t.Fatalf("CREATURE 400 tick 到期次数 = %d, want 1", counts[vanillaMobCreature])
	}
	wantOther := mobCreatureSpawnInterval / spawnCheckInterval
	for _, cat := range []vanillaMobCategory{
		vanillaMobAmbient, vanillaMobAxolotls,
		vanillaMobUndergroundWaterCreature, vanillaMobWaterCreature, vanillaMobWaterAmbient,
	} {
		if counts[cat] != wantOther {
			t.Fatalf("category %d 到期次数 = %d, want %d", cat, counts[cat], wantOther)
		}
	}
	if counts[vanillaMobMisc] != 0 {
		t.Fatalf("MISC 不应参与自然刷怪计时：got %d", counts[vanillaMobMisc])
	}
}

func TestSpawnQuotaPeacefulCleanupBeyondSimulationDistance(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Difficulty = "peaceful"
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PeacefulFar")
	defer conn.Close()

	player := findSession(t, instance, "PeacefulFar")
	px, py, pz, _, _ := player.playerPosition()
	farX := px + instance.mobSimulationDistance() + 16
	farZombie := instance.addMob(player.dimensionID(), mobZombie, farX, py, pz)
	nearCow := instance.addMob(player.dimensionID(), mobCow, px+6, py, pz)
	if farZombie == nil || nearCow == nil {
		t.Fatal("生成测试生物失败")
	}

	instance.tickMobs([]*session{player})

	instance.entityMu.Lock()
	_, zombieAlive := instance.mobs[farZombie.ID]
	_, cowAlive := instance.mobs[nearCow.ID]
	instance.entityMu.Unlock()
	if zombieAlive {
		t.Fatal("和平难度应立即清除超出模拟距离的敌对生物")
	}
	if !cowAlive {
		t.Fatal("和平难度不应误删被动生物")
	}
}
