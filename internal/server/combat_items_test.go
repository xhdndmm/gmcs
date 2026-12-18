//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestBowFiresArrow 验证弓的蓄力/释放流程：消耗箭、生成箭矢并命中生物。
func TestBowFiresArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "Archer")
	player := findSession(t, instance, "Archer")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, int(spawnY)-1, baseZ, 1, 8)
	// 朝 +Z 方向射击（yaw 0）。
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)

	sendUseItem(t, conn)
	time.Sleep(1100 * time.Millisecond) // 满蓄力
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "弓没有生成箭矢")
	arrowSlot := findArrowSlot(player)
	if arrowSlot < 0 || player.inventory.Get(arrowSlot).Count != 15 {
		t.Fatalf("发射后箭数量 = %d（槽 %d）, want 15", player.inventory.Get(arrowSlot).Count, arrowSlot)
	}

	// 在箭的飞行路径上放置僵尸（+3 格），推进一帧应命中并扣除 6 点（满蓄力）。
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+3)
	for i := 0; i < 4; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	health := zombie.Health
	instances := len(instance.arrows)
	instance.entityMu.Unlock()
	if health >= mobKinds[mobZombie].health {
		t.Fatalf("箭矢没有命中生物：health=%v", health)
	}
	if instances != 0 {
		t.Fatalf("命中后仍存在 %d 支箭", instances)
	}
}

// TestBowRequiresArrow 验证没有箭时不会发射。
func TestBowRequiresArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1"}
	instance, conn := joinServer(t, cfg, "NoArrows")

	sendUseItem(t, conn)
	time.Sleep(1100 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	time.Sleep(100 * time.Millisecond)
	instance.entityMu.Lock()
	count := len(instance.arrows)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("没有箭却生成了 %d 支箭", count)
	}
}

// TestBowInfinityKeepsArrow 验证无限附魔不消耗箭。
func TestBowInfinityKeepsArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "Infinity")
	player := findSession(t, instance, "Infinity")
	infinityID, ok := registry.EnchantmentID("minecraft:infinity")
	if !ok {
		t.Fatal("缺少无限附魔")
	}
	bow := item.Stack{ItemID: mustItemID(t, "minecraft:bow"), Count: 1}.WithEnchantment(infinityID, 1)
	player.inventory.Set(0, bow)

	sendUseItem(t, conn)
	time.Sleep(1100 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "无限附魔没有发射箭矢")
	arrowSlot := findArrowSlot(player)
	if arrowSlot < 0 || player.inventory.Get(arrowSlot).Count != 16 {
		t.Fatalf("无限附魔消耗了箭：槽 %d count=%d", arrowSlot, player.inventory.Get(arrowSlot).Count)
	}
}

// TestShieldBlocksFrontDamage 验证盾牌格挡正面伤害并损耗耐久，背后伤害不受影响。
func TestShieldBlocksFrontDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:shield*1"}
	instance, conn := joinServer(t, cfg, "Blocker")
	player := findSession(t, instance, "Blocker")
	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px, py, pz, 0, 0)

	sendUseItem(t, conn)
	waitFor(t, player.blocking.Load, "盾牌未进入格挡状态")

	front := [3]float64{px, py, pz + 3}
	if !instance.damagePlayer(player, 5, "Zombie", 0, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("格挡伤害未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("正面格挡后生命 = %v, want %v", health, maxPlayerHealth)
	}
	shield := player.inventory.Get(0)
	if shield.Damage != 6 {
		t.Fatalf("盾牌耐久损耗 = %d, want 6", shield.Damage)
	}

	// 背后攻击不被格挡。
	back := [3]float64{px, py, pz - 3}
	if !instance.damagePlayer(player, 5, "Zombie", 0, instance.mobAttackDamageTypeID, &back) {
		t.Fatal("背后伤害未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-5 {
		t.Fatalf("背后受伤后生命 = %v, want %v", health, maxPlayerHealth-5)
	}
}

// TestShieldDoesNotBlockBypassingDamage 验证 bypasses_shield 伤害不被格挡。
func TestShieldDoesNotBlockBypassingDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:shield*1"}
	instance, conn := joinServer(t, cfg, "Voided")
	player := findSession(t, instance, "Voided")
	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px, py, pz, 0, 0)
	sendUseItem(t, conn)
	waitFor(t, player.blocking.Load, "盾牌未进入格挡状态")

	bypassID, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:out_of_world")
	if !ok {
		t.Fatal("缺少 out_of_world 伤害类型")
	}
	front := [3]float64{px, py, pz + 3}
	if !instance.damagePlayer(player, 5, "void", 0, bypassID, &front) {
		t.Fatal("穿透盾牌伤害未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-5 {
		t.Fatalf("穿透盾牌伤害后生命 = %v, want %v", health, maxPlayerHealth-5)
	}
	if got := player.inventory.Get(0).Damage; got != 0 {
		t.Fatalf("穿透盾牌伤害不应损耗盾牌：%d", got)
	}
}

// TestAxeDisablesShield 验证斧头破盾后 5 秒内盾牌不能格挡。
func TestAxeDisablesShield(t *testing.T) {
	for _, name := range []string{"minecraft:wooden_axe", "minecraft:netherite_axe"} {
		if !isAxeItemName(name) {
			t.Fatalf("%s 应识别为斧头", name)
		}
	}
	if isAxeItemName("minecraft:sword") {
		t.Fatal("剑不应识别为斧头")
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:shield*1"}
	instance, conn := joinServer(t, cfg, "ShieldBroken")
	defer conn.Close()
	player := findSession(t, instance, "ShieldBroken")
	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px, py, pz, 0, 0)
	sendUseItem(t, conn)
	waitFor(t, player.blocking.Load, "盾牌未进入格挡状态")

	player.disableShield()
	if player.blocking.Load() {
		t.Fatal("破盾后应立即取消格挡")
	}
	// 模拟客户端仍在格挡：禁用期内伤害必须穿透。
	player.blocking.Store(true)
	front := [3]float64{px, py, pz + 3}
	if !instance.damagePlayer(player, 5, "Axe", 0, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("破盾期间伤害未生效")
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-5 {
		t.Fatalf("破盾期间生命 = %v, want %v", health, maxPlayerHealth-5)
	}
}

// TestCanBlockDamage 验证盾牌方向判定与斧头禁用窗口，且不产生耐久损耗。
func TestCanBlockDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:shield*1"}
	instance, conn := joinServer(t, cfg, "ShieldCheck")
	defer conn.Close()
	player := findSession(t, instance, "ShieldCheck")
	px, py, pz, _, _ := player.playerPosition()
	player.setPlayerPosition(px, py, pz, 0, 0)
	sendUseItem(t, conn)
	waitFor(t, player.blocking.Load, "盾牌未进入格挡状态")

	front := [3]float64{px, py, pz + 3}
	back := [3]float64{px, py, pz - 3}
	if !player.canBlockDamage(5, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("正面应可格挡")
	}
	if player.canBlockDamage(5, instance.mobAttackDamageTypeID, &back) {
		t.Fatal("背后不应可格挡")
	}
	if got := player.inventory.Get(0).Damage; got != 0 {
		t.Fatalf("canBlockDamage 不应损耗盾牌：%d", got)
	}
	player.disableShield()
	player.blocking.Store(true)
	if player.canBlockDamage(5, instance.mobAttackDamageTypeID, &front) {
		t.Fatal("破盾禁用期内不应可格挡")
	}
}

// TestSweepingEdgeHitsNearbyMob 验证横扫之刃对主目标附近生物造成伤害，
// 且不重复伤害主目标。
func TestSweepingEdgeHitsNearbyMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := spawnX, spawnY, spawnZ
	mainTarget := instance.addMob(world.DimensionOverworld, mobZombie, x, y, z)
	other := instance.addMob(world.DimensionOverworld, mobZombie, x+0.6, y, z)
	if mainTarget == nil || other == nil {
		t.Fatal("无法生成测试生物")
	}
	sword, err := item.FromName("minecraft:iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	sweeping, ok := registry.EnchantmentID("minecraft:sweeping_edge")
	if !ok {
		t.Fatal("缺少横扫之刃附魔")
	}
	sword.Enchantments = []item.EnchantmentEntry{{ID: sweeping, Level: 2}}
	player := &session{server: instance, name: "Sweeper"}
	player.inventory.Set(item.SlotHotbarStart, sword)
	instance.applySweepAttack(player, sword, world.DimensionOverworld, mainTarget.ID,
		mainTarget.X, mainTarget.Y, mainTarget.Z, x-2, z,
		playerMeleeDamage(player), 1.0, false)

	instance.entityMu.Lock()
	otherHealth := other.Health
	mainHealth := mainTarget.Health
	instance.entityMu.Unlock()
	if otherHealth >= mobKinds[mobZombie].health {
		t.Fatalf("横扫未伤害附近生物：health=%v", otherHealth)
	}
	if mainHealth != mobKinds[mobZombie].health {
		t.Fatalf("横扫不应重复伤害主目标：health=%v", mainHealth)
	}
}

// TestCrossbowFiresArrow 验证弩原版两段式使用流程：第一次使用蓄力并在释放
// 时装填（消耗 1 支箭写入 charged_projectiles，不立即发射）；第二次使用才
// 发射已装填的弹射物。
func TestCrossbowFiresArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:crossbow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "Crossbow")
	player := findSession(t, instance, "Crossbow")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)

	sendUseItem(t, conn)
	time.Sleep(1300 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	slot := player.selectedHotbarSlot()
	waitFor(t, func() bool {
		loaded, ok := player.inventory.Get(slot).ChargedProjectiles()
		return ok && len(loaded) == 1
	}, "crossbow did not load")
	instance.entityMu.Lock()
	beforeFire := len(instance.arrows)
	instance.entityMu.Unlock()
	if beforeFire != 0 {
		t.Fatalf("装填阶段不应发射投射物：arrows=%d", beforeFire)
	}
	arrowSlot := findArrowSlot(player)
	if arrowSlot < 0 || player.inventory.Get(arrowSlot).Count != 15 {
		t.Fatalf("装载消耗箭后数量 = %d, want 15", player.inventory.Get(arrowSlot).Count)
	}

	sendUseItem(t, conn)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "crossbow did not fire")
	if got := player.inventory.Get(arrowSlot).Count; got != 15 {
		t.Fatalf("发射阶段不应再次消耗箭：count=%d, want 15", got)
	}
	if loaded, ok := player.inventory.Get(slot).ChargedProjectiles(); !ok || len(loaded) != 0 {
		t.Fatalf("发射后 charged_projectiles 未清空：ok=%v loaded=%d", ok, len(loaded))
	}
}

// TestPlayerThrowsTrident 验证玩家蓄力后投掷三叉戟并消耗物品。
func TestPlayerThrowsTrident(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:trident*1"}
	instance, conn := joinServer(t, cfg, "TridentThrower")
	if instance.tridentTypeID == 0 {
		t.Skip("trident entity type missing")
	}
	player := findSession(t, instance, "TridentThrower")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	sendUseItem(t, conn)
	time.Sleep(1100 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "trident was not thrown")
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		projectile = a
		break
	}
	instance.entityMu.Unlock()
	if projectile == nil || projectile.TypeID != instance.tridentTypeID || projectile.ItemID != tridentItemID() {
		t.Fatalf("trident projectile = %+v", projectile)
	}
	if stack := player.inventory.Get(player.selectedHotbarSlot()); !stack.IsEmpty() {
		t.Fatalf("trident not consumed: %+v", stack)
	}
}

// TestCrossbowPiercingHitsMultipleMobs 验证穿透箭可连续命中多个生物。
func TestCrossbowPiercingHitsMultipleMobs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Piercer")
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Piercer")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, int(spawnY)-1, baseZ, 1, 10)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	first := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+3)
	second := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+5)
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight-0.1, spawnZ,
		0, 0, 3, 4, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow failed")
	}
	instance.entityMu.Lock()
	arrow.Piercing = 2
	instance.entityMu.Unlock()
	for i := 0; i < 4; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	firstHealth, secondHealth := first.Health, second.Health
	remaining := len(instance.arrows)
	instance.entityMu.Unlock()
	if firstHealth >= mobKinds[mobZombie].health || secondHealth >= mobKinds[mobZombie].health {
		t.Fatalf("piercing did not hit both: %v, %v", firstHealth, secondHealth)
	}
	if remaining != 0 {
		t.Fatalf("piercing arrow remained after 2 hits: %d", remaining)
	}
}

// TestBowFiresArrowWithMovementDuringDraw 模拟真实客户端的拉弓包序：Use Item
// → 拉弓期间穿插移动与旋转更新（真实客户端每 tick 上报）→ Player Action
// 释放。服务端不应因拉弓期间的移动/旋转包取消蓄力。历史问题“生存模式
// 射不出箭”用该序列复现服务端侧流程。
func TestBowFiresArrowWithMovementDuringDraw(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "MovingArcher")
	player := findSession(t, instance, "MovingArcher")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, int(spawnY)-1, baseZ, 1, 8)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)

	sendUseItem(t, conn)
	// 拉弓期间像真实客户端一样上报位置与视角变化。
	for i := 0; i < 5; i++ {
		sendPlayerPosition(t, conn, spawnX, spawnY, spawnZ, true)
		sendPlayerRotation(t, conn, float32(i), 10, true)
		time.Sleep(150 * time.Millisecond)
	}
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "拉弓期间的移动/旋转包不应取消蓄力")
}
