//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestF46SpawnChunkDensityCap 验证 per-chunk 密度上限：同一区块内同类生物达到
// mobPerChunkDensityCap 后自然刷怪被拒绝，相邻区块与其它类别不受影响。
func TestF46SpawnChunkDensityCap(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "Density")

	const x, z = 8, 8 // 区块 (0, 0)
	limit := mobPerChunkDensityCap(mobCategoryMonster)
	if limit <= 0 {
		t.Fatalf("怪物单区块密度上限 = %d, want > 0", limit)
	}
	for i := 0; i < limit; i++ {
		if instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+0.5, 64, float64(z)+0.5) == nil {
			t.Fatalf("第 %d 次 addMob 失败（僵尸未注册？）", i)
		}
	}
	if !instance.mobChunkDensityExceeded(world.DimensionOverworld, x, z, mobCategoryMonster) {
		t.Fatal("达到单区块密度上限后未判定为超限")
	}
	if m := instance.spawnNaturalMob(world.DimensionOverworld, mobZombie, float64(x)+0.5, 64, float64(z)+0.5); m != nil {
		t.Fatal("单区块密度上限已满，spawnNaturalMob 仍生成了生物")
	}
	// 相邻区块 (1, 0) 的同类生物计数独立。
	if m := instance.spawnNaturalMob(world.DimensionOverworld, mobZombie, float64(x)+16+0.5, 64, float64(z)+0.5); m == nil {
		t.Fatal("相邻区块被同一区块的密度上限误伤")
	}
	// 其它类别（被动生物）使用独立计数。
	if instance.mobChunkDensityExceeded(world.DimensionOverworld, x, z, mobCategoryCreature) {
		t.Fatal("敌对生物被算进了被动生物的单区块密度")
	}
	// 其它维度使用独立计数。
	if instance.mobChunkDensityExceeded(world.DimensionNether, x, z, mobCategoryMonster) {
		t.Fatal("主世界生物被算进了下界的单区块密度")
	}
}

// TestF46SpawnCategoryTimerIndependence 验证类别独立刷怪计时：被动动物按原版
// ServerChunkCache.tickChunks 的 400 tick 周期，其余类别按 gmcs 的
// spawnCheckInterval 限流，两类计时器互不影响。
func TestF46SpawnCategoryTimerIndependence(t *testing.T) {
	if got := mobCategorySpawnInterval(mobCategoryCreature); got != mobCreatureSpawnInterval {
		t.Fatalf("被动动物刷怪周期 = %d tick, want %d", got, mobCreatureSpawnInterval)
	}
	if got := mobCategorySpawnInterval(mobCategoryMonster); got != spawnCheckInterval {
		t.Fatalf("怪物刷怪周期 = %d tick, want %d", got, spawnCheckInterval)
	}

	instance := &Server{}
	monsterDue, creatureDue, waterDue := 0, 0, 0
	for tick := 0; tick < mobCreatureSpawnInterval; tick++ {
		for _, category := range instance.mobSpawnDueCategories() {
			switch category {
			case mobCategoryMonster:
				monsterDue++
			case mobCategoryCreature:
				creatureDue++
			case mobCategoryWater:
				waterDue++
			}
		}
	}
	if want := mobCreatureSpawnInterval / spawnCheckInterval; monsterDue != want {
		t.Fatalf("400 tick 内怪物到期次数 = %d, want %d", monsterDue, want)
	}
	if waterDue != mobCreatureSpawnInterval/spawnCheckInterval {
		t.Fatalf("400 tick 内水生生物到期次数 = %d, want %d", waterDue, mobCreatureSpawnInterval/spawnCheckInterval)
	}
	if creatureDue != 1 {
		t.Fatalf("400 tick 内被动动物到期次数 = %d, want 1", creatureDue)
	}
	// 不足 400 tick 时被动动物不参与尝试：被动刷怪不再每 100 tick 挤占一次。
	for tick := 0; tick < mobCreatureSpawnInterval-1; tick++ {
		for _, category := range instance.mobSpawnDueCategories() {
			if category == mobCategoryCreature {
				t.Fatalf("第 %d tick 被动动物提前到期", tick+1)
			}
		}
	}
}

// TestF46SpawnSimulationDistanceFilter 验证模拟距离过滤：原版只为玩家模拟
// 距离内的区块挑选生成位置，并要求与玩家距离大于 24 格。
func TestF46SpawnSimulationDistanceFilter(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "SimRange")
	player := findSession(t, instance, "SimRange")
	players := []*session{player}
	dim := player.dimensionID()
	px, _, pz, _, _ := player.playerPosition()
	limit := instance.mobSimulationDistance()

	if !instance.withinMobSpawnDistance(dim, px+mobMinSpawnDistance+1, pz, players) {
		t.Fatal("模拟距离内、且超过 24 格的生成点被错误拒绝")
	}
	if instance.withinMobSpawnDistance(dim, px+mobMinSpawnDistance-8, pz, players) {
		t.Fatal("距玩家 16 格（小于原版 24 格）的生成点未被过滤")
	}
	if instance.withinMobSpawnDistance(dim, px+limit+8, pz, players) {
		t.Fatalf("超出模拟距离 %.0f 格的生成点未被过滤", limit)
	}
	// 该维度没有玩家时不允许刷怪。
	if instance.withinMobSpawnDistance(world.DimensionNether, px, pz, players) {
		t.Fatal("没有玩家的维度仍然通过了模拟距离过滤")
	}
}

// TestF46SpawnVanillaMobCap 验证原版每类 mobcap 近似：
// cap = maxInstancesPerChunk * spawnableChunkCount / 289。
func TestF46SpawnVanillaMobCap(t *testing.T) {
	if got := vanillaMobCategoryCap(70, 289, 1000); got != 70 {
		t.Fatalf("怪物 mobcap = %d, want 70", got)
	}
	if got := vanillaMobCategoryCap(10, 289, 1000); got != 10 {
		t.Fatalf("被动动物 mobcap = %d, want 10", got)
	}
	if got := vanillaMobCategoryCap(20, 578, 1000); got != 40 {
		t.Fatalf("水生环境生物 mobcap = %d, want 40", got)
	}
	// 原版整数除法在区块很少时得到 0；gmcs 保底 1。
	if got := vanillaMobCategoryCap(10, 25, 1000); got != 1 {
		t.Fatalf("小范围被动动物 mobcap = %d, want 1", got)
	}
	// 上限受服务端 MaxMobs 截断；MISC 的 -1 表示不参与自然生成配额。
	if got := vanillaMobCategoryCap(70, 289, 8); got != 8 {
		t.Fatalf("被 MaxMobs 截断的 mobcap = %d, want 8", got)
	}
	if got := vanillaMobCategoryCap(-1, 289, 1000); got != 0 {
		t.Fatalf("MISC mobcap = %d, want 0", got)
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "MobCap")
	player := findSession(t, instance, "MobCap")
	players := instance.playerSnapshot()
	dim := player.dimensionID()
	// joinServer 使用视距 2 → 模拟距离 32 格 → 5×5 = 25 个可刷怪区块。
	if got := instance.spawnableMobChunkCount(dim, players); got != 25 {
		t.Fatalf("可刷怪区块数 = %d, want 25", got)
	}
	monsterCap := vanillaMobCategoryCap(
		vanillaMobCategoryMaxInstances[vanillaMobMonster],
		instance.spawnableMobChunkCount(dim, players), instance.config.MaxMobs)
	if monsterCap < 1 || monsterCap > instance.config.MaxMobs {
		t.Fatalf("怪物 mobcap = %d, 超出 [1, %d]", monsterCap, instance.config.MaxMobs)
	}
	for i := 0; i < monsterCap; i++ {
		if instance.addMob(dim, mobZombie, float64(i)*16+0.5, 64, 0.5) == nil {
			t.Fatalf("第 %d 次 addMob 失败（僵尸未注册？）", i)
		}
	}
	counts := instance.countMobsForSpawn(dim)
	if instance.naturalSpawnAllowed(dim, mobZombie, counts, players) {
		t.Fatalf("怪物数量已达 mobcap %d，naturalSpawnAllowed 仍允许刷怪", monsterCap)
	}
	// 其它类别不被怪物占用同一配额。
	if !instance.naturalSpawnAllowed(dim, mobPig, counts, players) {
		t.Fatal("怪物数量占满了被动动物的 mobcap")
	}
	// mobcap 按维度独立统计：主世界已有怪物，下界的同类计数仍为 0。
	netherCounts := instance.countMobsForSpawn(world.DimensionNether)
	if netherCounts.vanilla[vanillaMobMonster] != 0 || counts.vanilla[vanillaMobMonster] == 0 {
		t.Fatalf("mobcap 计数未按维度隔离：主世界=%d 下界=%d",
			counts.vanilla[vanillaMobMonster], netherCounts.vanilla[vanillaMobMonster])
	}
}
