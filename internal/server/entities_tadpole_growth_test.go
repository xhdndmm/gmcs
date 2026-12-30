//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 蝌蚪成长测试：TadpoleAge 达到 mobTadpoleGrowTicks 后蝌蚪被移除，
// 原位置生成按群系选择变体的青蛙（原版 Tadpole.ageUp）。

// TestTadpoleGrowsIntoFrog 验证成长后蝌蚪消失、青蛙出现在原位置，且
// 自定义名与成年状态被保留。
func TestTadpoleGrowsIntoFrog(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleGrow")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
	if tadpole == nil {
		t.Fatal("生成蝌蚪失败")
	}
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
	tadpole.CustomName = "Grow"
	tadpole.CustomNameVisible = true
	tadpoleID := tadpole.ID
	instance.entityMu.Unlock()

	before := tadpoleTestMobIDs(instance)
	instance.tick()

	if still := tadpoleTestMob(instance, tadpoleID); still != nil {
		t.Fatal("成长后的蝌蚪仍在生物表中")
	}
	instance.entityMu.Lock()
	for _, tracker := range instance.entityTrack {
		if tracker.ids.has(tadpoleID) {
			instance.entityMu.Unlock()
			t.Fatal("成长后的蝌蚪仍留在实体跟踪集中")
		}
	}
	instance.entityMu.Unlock()
	frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog)
	if frog == nil {
		t.Fatal("蝌蚪未长成青蛙")
	}
	if frog.X != x || frog.Y != y || frog.Z != z {
		t.Fatalf("青蛙位置 = (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
			frog.X, frog.Y, frog.Z, x, y, z)
	}
	if frog.CustomName != "Grow" || !frog.CustomNameVisible {
		t.Fatalf("自定义名 = %q (visible=%v), want \"Grow\" (visible=true)",
			frog.CustomName, frog.CustomNameVisible)
	}
	if frog.Baby {
		t.Fatal("蝌蚪成长生成的青蛙是幼年，want 成年")
	}
}

// TestTadpoleGrowthVariantByBiome 验证青蛙变体取蝌蚪所在位置的群系：
// desert → warm、snowy_plains → cold、plains → temperate。
func TestTadpoleGrowthVariantByBiome(t *testing.T) {
	cases := []struct {
		name    string
		suffix  string
		biome   string
		variant uint8
	}{
		{"temperate", "T", "minecraft:plains", frogVariantTemperate},
		{"warm", "W", "minecraft:desert", frogVariantWarm},
		{"cold", "C", "minecraft:snowy_plains", frogVariantCold},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			instance := newTadpoleGrowthTestServer(t, "Tadpole"+tc.suffix)
			x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
			setTestBiome(t, instance.testWorld(), int(x), int(z), uint16(frogBiomeID(t, tc.biome)))
			tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
			if tadpole == nil {
				t.Fatal("生成蝌蚪失败")
			}
			instance.entityMu.Lock()
			tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
			instance.entityMu.Unlock()

			before := tadpoleTestMobIDs(instance)
			instance.tick()

			frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog)
			if frog == nil {
				t.Fatal("蝌蚪未长成青蛙")
			}
			if frog.FrogVariant != tc.variant {
				t.Fatalf("群系 %s 的青蛙变体 = %d, want %d", tc.biome, frog.FrogVariant, tc.variant)
			}
		})
	}
}

// TestTadpoleGrowthIgnoresOtherMobs 验证成长计时只作用于蝌蚪：其他生物
// 即使 TadpoleAge 达到阈值也不会被转化。
func TestTadpoleGrowthIgnoresOtherMobs(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleOther")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	cod := instance.addMob(world.DimensionOverworld, mobCod, x+1, y, z)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x+2, y, z)
	if cod == nil || frog == nil {
		t.Fatal("生成对照生物失败")
	}
	instance.entityMu.Lock()
	cod.TadpoleAge = mobTadpoleGrowTicks
	frog.TadpoleAge = mobTadpoleGrowTicks
	codID, frogID := cod.ID, frog.ID
	instance.entityMu.Unlock()

	instance.tick()

	if tadpoleTestMob(instance, codID) == nil {
		t.Fatal("鳕鱼被成长计时移除")
	}
	if tadpoleTestMob(instance, frogID) == nil {
		t.Fatal("成年青蛙被成长计时替换")
	}
	instance.entityMu.Lock()
	codAge, frogAge := cod.TadpoleAge, frog.TadpoleAge
	instance.entityMu.Unlock()
	if codAge != mobTadpoleGrowTicks || frogAge != mobTadpoleGrowTicks {
		t.Fatalf("非蝌蚪的 TadpoleAge 被推进 = (%d, %d), want (%d, %d)",
			codAge, frogAge, mobTadpoleGrowTicks, mobTadpoleGrowTicks)
	}
}

// TestTadpoleGrowthTimerBoundary 验证成长阈值的边界语义：还差 2 tick 时
// 不成长、计时被重置后重新累计，达到阈值的那一 tick 才转化成青蛙。
func TestTadpoleGrowthTimerBoundary(t *testing.T) {
	instance := newTadpoleGrowthTestServer(t, "TadpoleTimer")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	tadpole := instance.addMob(world.DimensionOverworld, mobTadpole, x, y, z)
	if tadpole == nil {
		t.Fatal("生成蝌蚪失败")
	}
	tadpoleID := tadpole.ID

	// 还差 2 tick：第一 tick 后仍是蝌蚪，计时推进到阈值 -1。
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 2
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) == nil {
		t.Fatal("未到成长阈值的蝌蚪被提前转化")
	}
	instance.entityMu.Lock()
	age := tadpole.TadpoleAge
	instance.entityMu.Unlock()
	if age != mobTadpoleGrowTicks-1 {
		t.Fatalf("成长计时 = %d, want %d", age, mobTadpoleGrowTicks-1)
	}

	// 重置计时后重新累计：归零后的下一 tick 仍不应成长。
	instance.entityMu.Lock()
	tadpole.TadpoleAge = 0
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) == nil {
		t.Fatal("计时重置后的蝌蚪在下一 tick 就成长")
	}
	instance.entityMu.Lock()
	age = tadpole.TadpoleAge
	instance.entityMu.Unlock()
	if age != 1 {
		t.Fatalf("重置后的成长计时 = %d, want 1", age)
	}

	// 阈值前最后一 tick：本次 tick 达到 mobTadpoleGrowTicks 并转化。
	before := tadpoleTestMobIDs(instance)
	instance.entityMu.Lock()
	tadpole.TadpoleAge = mobTadpoleGrowTicks - 1
	instance.entityMu.Unlock()
	instance.tick()
	if tadpoleTestMob(instance, tadpoleID) != nil {
		t.Fatal("达到成长阈值的蝌蚪仍留在生物表中")
	}
	if frog := tadpoleTestSingleNewMob(t, instance, before, mobFrog); frog == nil {
		t.Fatal("达到成长阈值的蝌蚪未长成青蛙")
	}
}

// newTadpoleGrowthTestServer 建立关闭怪物生成、使用临时世界目录的测试
// 服务器（蝌蚪成长只依赖 mob 状态与群系，不需要真实客户端交互）。
func newTadpoleGrowthTestServer(t *testing.T, name string) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance
}

// tadpoleTestMobIDs 返回当前全部生物 ID 的快照，用于识别 tick 后新生成
// 的生物（自然生成的其他生物不会干扰断言）。
func tadpoleTestMobIDs(instance *Server) map[int32]bool {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	ids := make(map[int32]bool, len(instance.mobs))
	for id := range instance.mobs {
		ids[id] = true
	}
	return ids
}

// tadpoleTestMob 返回指定 ID 的生物，不存在时返回 nil。
func tadpoleTestMob(instance *Server, id int32) *mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return instance.mobs[id]
}

// tadpoleTestSingleNewMob 返回 before 快照之后新出现的指定种类生物；
// 出现多只时判定测试失败。
func tadpoleTestSingleNewMob(t *testing.T, instance *Server, before map[int32]bool, kind mobKind) *mob {
	t.Helper()
	var found *mob
	instance.entityMu.Lock()
	for id, m := range instance.mobs {
		if before[id] || m == nil || m.Kind != kind {
			continue
		}
		if found != nil {
			instance.entityMu.Unlock()
			t.Fatalf("tick 后新增了多只 %s", mobKinds[kind].name)
		}
		found = m
	}
	instance.entityMu.Unlock()
	return found
}

// TestMobAndWanderingTraderAndParrotShoulderPersistence 验证流浪商人冷却/寿命、
// 蝌蚪成长计时、豹猫信任、蝙蝠倒挂状态及鹦鹉肩乘状态的保存与重载往返。
func TestMobAndWanderingTraderAndParrotShoulderPersistence(t *testing.T) {
	worldDir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false

	srv1, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	trader := srv1.addMob(world.DimensionOverworld, mobWanderingTrader, 10.5, 65, 10.5)
	srv1.worldAge.Store(12345)
	srv1.wanderingTrader = wanderingTraderSpawner{
		started:       true,
		nextSpawnTick: 36000,
		activeID:      trader.ID,
		activeUUID:    srv1.mobHexUUID(trader.ID),
		activeSince:   12000,
	}
	tadpole := srv1.addMob(world.DimensionOverworld, mobTadpole, 12.5, 65, 10.5)
	ocelot := srv1.addMob(world.DimensionOverworld, mobOcelot, 14.5, 65, 10.5)
	bat := srv1.addMob(world.DimensionOverworld, mobBat, 16.5, 70, 10.5)
	srv1.entityMu.Lock()
	tadpole.TadpoleAge = 18500
	ocelot.Trusting = true
	bat.BatResting = true
	srv1.entityMu.Unlock()

	var pUUID [16]byte
	pUUID[0] = 0xAA
	pUUID[15] = 0x01
	restoreShoulderParrots(pUUID, &shoulderParrotRecord{
		UUID:       "00112233445566778899aabbccddeeff",
		Health:     5.5,
		CustomName: "Polly",
	}, nil)
	leftRec, rightRec := snapshotShoulderParrots(pUUID)
	if leftRec == nil || rightRec != nil || leftRec.CustomName != "Polly" || leftRec.Health != 5.5 {
		t.Fatalf("肩乘快照不匹配: left=%+v right=%+v", leftRec, rightRec)
	}
	restoreShoulderParrots(pUUID, nil, nil)
	restoreShoulderParrots(pUUID, leftRec, rightRec)
	leftAfter, _ := snapshotShoulderParrots(pUUID)
	if leftAfter == nil || leftAfter.CustomName != "Polly" || leftAfter.Health != 5.5 {
		t.Fatalf("肩乘恢复不匹配: %+v", leftAfter)
	}
	restoreShoulderParrots(pUUID, nil, nil)

	if err := srv1.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState: %v", err)
	}
	if err := srv1.saveEntities(); err != nil {
		t.Fatalf("saveEntities: %v", err)
	}
	srv1.testWorld().Close()

	srv2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.testWorld().Close()
	if err := srv2.loadEntitiesFor(world.DimensionOverworld); err != nil {
		t.Fatalf("loadEntities: %v", err)
	}
	if err := srv2.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState: %v", err)
	}

	if !srv2.wanderingTrader.started || srv2.wanderingTrader.nextSpawnTick != 36000 ||
		srv2.wanderingTrader.activeSince != 12000 || srv2.wanderingTrader.activeID == 0 {
		t.Fatalf("流浪商人状态未正确恢复: %+v", srv2.wanderingTrader)
	}
	var gotTadpoleAge int
	var gotTrusting, gotBatResting bool
	srv2.entityMu.Lock()
	for _, m := range srv2.mobs {
		switch m.Kind {
		case mobTadpole:
			gotTadpoleAge = m.TadpoleAge
		case mobOcelot:
			gotTrusting = m.Trusting
		case mobBat:
			gotBatResting = m.BatResting
		}
	}
	srv2.entityMu.Unlock()
	if gotTadpoleAge != 18500 || !gotTrusting || !gotBatResting {
		t.Fatalf("生物持久化字段恢复不匹配: tadpoleAge=%d trusting=%v batResting=%v",
			gotTadpoleAge, gotTrusting, gotBatResting)
	}
}
