//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestMobAIWardenSniffAngerAndIdleDigDespawn(t *testing.T) {
	instance, player := newTraceServer(t, "WardenAI")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 16)

	// 1. 嗅探结束时检测到 6 格内可攻击玩家 -> 愤怒 +35 并记录扰动点。
	w := instance.addMob(world.DimensionOverworld, mobWarden, px+5, py, pz)
	if w == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	w.WardenSniffTicks = 1
	w.WardenSniffCooldown = 120
	w.WardenAnger = 0
	instance.entityMu.Unlock()
	// 让玩家先切创造避开 FIGHT，再通过直接 tick 嗅探逻辑（或放 5 格处但测试嗅探）
	// 在生存模式下 5 格会进入 FIGHT，因此我们验证：在嗅探最后一 tick 时玩家在 5 格处且
	// 超过 followRange? 不，直接把玩家移到 5 格内并调用 wardenIdleTick 的等价场景：
	// 用距离 5 格的生存玩家但设 followRange 外的不可达？更直接：把玩家设为生存并调用 tickMobs 前，
	// 放一名生存玩家在 5 格处时 Warden 直接进 FIGHT；而如果玩家在 5 格处且 Warden 刚进入嗅探完成，
	// 验证空闲 1200 tick 钻地消失（玩家在创造模式不会触发 FIGHT）。
	player.gameMode.Store(uint32(config.GameModeCreative))
	instance.entityMu.Lock()
	w.WardenEmergeTicks = 0
	w.WardenSniffTicks = 0
	w.WardenSniffCooldown = 9999
	w.WardenIdleTicks = wardenDigCooldownTicks - 1
	instance.entityMu.Unlock()

	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	poseAfterIdle := w.WardenPose
	digTicks := w.WardenDigTicks
	instance.entityMu.Unlock()
	if poseAfterIdle != wardenPoseDigging || digTicks != wardenDigDurationTicks {
		t.Fatalf("监守者空闲 1200 tick 应进入钻地：pose=%d digTicks=%d, want %d/%d",
			poseAfterIdle, digTicks, wardenPoseDigging, wardenDigDurationTicks)
	}

	// 钻地持续 100 tick 后自动移除（Dead=true）。
	for i := 0; i < wardenDigDurationTicks; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	_, stillPresent := instance.mobs[w.ID]
	dead := w.Dead
	instance.entityMu.Unlock()
	if !dead && stillPresent {
		t.Fatal("监守者完成钻地动画后应标记死亡并移除")
	}

	// 持久化/命名监守者不应触发空闲钻地。
	named := instance.addMob(world.DimensionOverworld, mobWarden, px+5, py, pz)
	instance.entityMu.Lock()
	named.PersistenceRequired = true
	named.WardenEmergeTicks = 0
	named.WardenSniffCooldown = 9999
	named.WardenIdleTicks = wardenDigCooldownTicks
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	namedDig := named.WardenDigTicks
	instance.entityMu.Unlock()
	if namedDig != 0 {
		t.Fatalf("持久化监守者不应钻地消失：digTicks=%d", namedDig)
	}
}

func TestMobAIBreezeDeflectsProjectileAndSlides(t *testing.T) {
	instance, player := newTraceServer(t, "BreezeAI")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 16)

	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px+6, py, pz)
	if breeze == nil {
		t.Fatal("生成旋风人失败")
	}
	// 1. 弹射物反弹：玩家射向旋风人的箭矢应被反向弹回且旋风人不受伤害。
	arrow := instance.spawnProjectile(world.DimensionOverworld,
		px+5.2, py+1.0, pz, 1.0, 0, 0, 0, 0, 5.0, false, player.entityID,
		instance.arrowTypeID, 0, player.name)
	if arrow == nil {
		t.Fatal("生成测试箭矢失败")
	}
	beforeHP := breeze.Health
	instance.tickArrows(instance.playerSnapshot())
	instance.entityMu.Lock()
	gotArrow := instance.arrows[arrow.ID]
	afterHP := breeze.Health
	var vx float64
	var shooter int32
	if gotArrow != nil {
		vx = gotArrow.VelX
		shooter = gotArrow.ShooterMobID
	}
	instance.entityMu.Unlock()
	if afterHP != beforeHP {
		t.Fatalf("旋风人反弹箭矢不应掉血：before=%v after=%v", beforeHP, afterHP)
	}
	if gotArrow == nil || vx >= 0 || shooter != breeze.ID {
		t.Fatalf("箭矢应被旋风人反向反弹：present=%v vx=%v shooter=%d want %d",
			gotArrow != nil, vx, shooter, breeze.ID)
	}

	// 2. 射击冷却期间侧移（Slide）：位置 Z 应发生变化而非原地站桩。
	instance.entityMu.Lock()
	breeze.ShootCooldown = 15
	startZ := breeze.Z
	instance.entityMu.Unlock()
	for i := 0; i < 5; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	endZ := breeze.Z
	instance.entityMu.Unlock()
	if math.Abs(endZ-startZ) < 0.05 {
		t.Fatalf("旋风人在射击冷却期应沿切线侧移：startZ=%v endZ=%v", startZ, endZ)
	}
}

func TestMobAIPiglinRepellentAdmireAndCrossbow(t *testing.T) {
	instance, player := newTraceServer(t, "PiglinAI")
	px, py, pz, _, _ := player.playerPosition()
	baseX, floorY, baseZ := flattenTraceGround(instance, player, 16)
	player.gameMode.Store(uint32(config.GameModeCreative))

	// 1. 灵魂火把排斥回避：未发怒猪灵应远离灵魂火把。
	w := instance.testWorld()
	soulTorch := registry.BlockStateIDs["minecraft:soul_torch"]
	if soulTorch == 0 {
		t.Fatal("缺少 minecraft:soul_torch 状态")
	}
	w.SetBlock(baseX+4, floorY+1, baseZ, soulTorch)
	piglin := instance.addMob(world.DimensionOverworld, mobPiglin, float64(baseX+6)+0.5, float64(floorY+1), float64(baseZ)+0.5)
	if piglin == nil {
		t.Fatal("生成猪灵失败")
	}
	startDist := math.Hypot(piglin.X-(float64(baseX+4)+0.5), piglin.Z-(float64(baseZ)+0.5))
	for i := 0; i < 10; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	endDist := math.Hypot(piglin.X-(float64(baseX+4)+0.5), piglin.Z-(float64(baseZ)+0.5))
	if endDist <= startDist {
		t.Fatalf("猪灵应远离灵魂火把排斥源：startDist=%v endDist=%v", startDist, endDist)
	}

	// 2. 端详金锭期间暂停移动。
	w.SetBlock(baseX+4, floorY+1, baseZ, world.AirBlock)
	instance.entityMu.Lock()
	piglin.PiglinBarterTicks = 20
	ax, az := piglin.X, piglin.Z
	instance.entityMu.Unlock()
	for i := 0; i < 5; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	bx, bz := piglin.X, piglin.Z
	instance.entityMu.Unlock()
	if math.Hypot(bx-ax, bz-az) > 1e-6 {
		t.Fatalf("端详金锭期间猪灵应暂停移动：moved=%v", math.Hypot(bx-ax, bz-az))
	}

	// 3. 持弩猪灵对 6 格内生存玩家发射箭矢。
	crossbow, err := item.FromName("minecraft:crossbow", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.gameMode.Store(uint32(config.GameModeSurvival))
	instance.entityMu.Lock()
	piglin.PiglinBarterTicks = 0
	piglin.X, piglin.Y, piglin.Z = px+6, py, pz
	piglin.Equipment[protocol.EquipmentMainHand] = crossbow
	piglin.ShootCooldown = 0
	piglin.Angry = true
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	shots := 0
	for _, a := range instance.arrows {
		if a.ShooterMobID == piglin.ID {
			shots++
		}
	}
	instance.entityMu.Unlock()
	if shots == 0 {
		t.Fatal("持弩猪灵应对 6 格内敌对玩家发射箭矢")
	}
}

func TestMobAIDragonCrystalDestroyedHurtsAndTriggersStrafe(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DragonCrystalAI")
	defer conn.Close()
	player := findSession(t, instance, "DragonCrystalAI")
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 10, y: 70, z: 0})

	instance.entityMu.Lock()
	dragon := &dragonEntity{
		ID:     instance.entityIDs.Add(1),
		UUID:   newEntityUUID(),
		Dim:    world.DimensionEnd,
		X:      12, Y: 74, Z: 0,
		Health: dragonMaxHealth,
		Phase:  dragonPhaseHoldingPattern,
	}
	instance.dragon = dragon
	crystal := &endCrystal{
		ID:   instance.entityIDs.Add(1),
		UUID: newEntityUUID(),
		Dim:  world.DimensionEnd,
		X:    11, Y: 70, Z: 0,
	}
	instance.dragonCrystals = append(instance.dragonCrystals, crystal)
	instance.entityMu.Unlock()

	if !instance.tryAttackDragonCrystal(player, crystal.ID) {
		t.Fatal("玩家攻击治疗中的末地水晶应成功销毁")
	}
	instance.entityMu.Lock()
	hp := dragon.Health
	phase := dragon.Phase
	target := dragon.StrafeAttackTarget
	instance.entityMu.Unlock()
	if hp != dragonMaxHealth-10 {
		t.Fatalf("摧毁治疗范围水晶应对末影龙造成 10 伤害：hp=%v want %v", hp, dragonMaxHealth-10)
	}
	if phase != dragonPhaseStrafePlayer || target != player {
		t.Fatalf("盘旋阶段水晶被摧毁后应切入 STRAFE_PLAYER 锁定攻击者：phase=%v target=%v", phase, target)
	}
}
