//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestPhase5ParchedBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobParched]
	if spec.brain == nil || len(spec.brain.activities) != 2 ||
		spec.brain.activities[0].activity != brainActivityFight ||
		spec.brain.activities[1].activity != brainActivityIdle {
		t.Fatalf("Parched Brain 注册异常: %+v", spec.brain)
	}
}

func TestPhase5ParchedBrainFights(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase5Parched")
	defer conn.Close()
	player := findSession(t, instance, "Phase5Parched")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	m := instance.addMob(world.DimensionOverworld, mobParched, px+8, py, pz)
	if m == nil {
		t.Fatal("生成干尸失败")
	}
	instance.entityMu.Lock()
	m.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := m.AI.brainActivity
	cd := m.ShootCooldown
	instance.entityMu.Unlock()
	if act != brainActivityFight || cd == 0 {
		t.Fatalf("Parched FIGHT 状态异常: act=%v cooldown=%d", act, cd)
	}
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = m.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("Parched 无目标 Activity = %v, want idle", act)
	}
}

func TestPhase5SpearGoalDistanceTargetLostCooldown(t *testing.T) {
	instance := &Server{mobs: map[int32]*mob{}}
	spearID := mustItemID(t, "minecraft:golden_spear")
	owner := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 200, Z: 0}
	owner.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: spearID, Count: 1}
	instance.mobs[owner.ID] = owner
	w := newHopperTestServer(t).testWorld()
	for x := -1; x <= 6; x++ {
		for y := 198; y <= 204; y++ {
			w.SetBlock(x, y, 0, world.AirBlock)
		}
	}
	ctx := &aiContext{s: instance, m: owner, w: w, stats: mobKinds[mobZombie]}
	goal := &goalSpearUse{}
	// 4.0 格内可命中。
	targetSession := &session{name: "SpearTarget"}
	targetSession.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 4, y: 200, z: 0})
	ctx.targets = []mobTargetPlayer{{player: targetSession, dim: world.DimensionOverworld, x: 4, y: 200, z: 0, attackable: true}}
	instance.senseMob(ctx)
	if !goal.CanUse(ctx) {
		t.Fatal("4 格长矛目标应命中 CanUse")
	}
	goal.Tick(ctx)
	if owner.AttackCooldown <= 0 || len(ctx.q.attacks) != 1 {
		t.Fatalf("长矛 Goal 未产生攻击: cooldown=%d attacks=%d", owner.AttackCooldown, len(ctx.q.attacks))
	}
	// 冷却期间不重复产生攻击。
	goal.Tick(ctx)
	if len(ctx.q.attacks) != 1 {
		t.Fatalf("冷却期间重复攻击: %d", len(ctx.q.attacks))
	}
	// 目标丢失：CanUse=false。
	ctx.targets = nil
	instance.senseMob(ctx)
	if goal.CanUse(ctx) {
		t.Fatal("目标丢失后 CanUse 应为 false")
	}
	// 超过 4.5 格：不命中且尝试接近（attacks 不增加）。
	owner.AttackCooldown = 0
	targetSession.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5, y: 200, z: 0})
	ctx.targets = []mobTargetPlayer{{player: targetSession, dim: world.DimensionOverworld, x: 5, y: 200, z: 0, attackable: true}}
	instance.senseMob(ctx)
	before := len(ctx.q.attacks)
	goal.Tick(ctx)
	if len(ctx.q.attacks) != before {
		t.Fatal("超过长矛距离不应攻击")
	}
}

func TestPhase5PlayerSpearReachCooldownRiding(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase5Spear")
	defer conn.Close()
	player := findSession(t, instance, "Phase5Spear")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	player.setPlayerPosition(px, py, pz, 270, 0) // yaw 270 -> +X
	spearID := mustItemID(t, "minecraft:golden_spear")
	m := instance.addMob(world.DimensionOverworld, mobZombie, px+4, py, pz)
	instance.entityMu.Lock()
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: spearID, Count: 1})
	m.NoAI = true
	m.Health = 20
	instance.entityMu.Unlock()
	instance.handleUseItemRotation(player, 0, 270, 0)
	instance.entityMu.Lock()
	if !player.spearCharging {
		instance.entityMu.Unlock()
		t.Fatal("玩家使用长矛未进入蓄力状态")
	}
	player.spearStart = time.Now().Add(-2 * time.Second)
	instance.entityMu.Unlock()
	instance.releaseUseItem(player)
	instance.entityMu.Lock()
	if m.Health >= 20 {
		instance.entityMu.Unlock()
		t.Fatalf("长矛 4 格目标未受伤: health=%v", m.Health)
	}
	cdUntil := player.spearCooldownUntil
	m.Health = 20
	m.HurtCooldown = 0
	instance.entityMu.Unlock()
	// 冷却中不造成伤害。
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: spearID, Count: 1})
	instance.handleUseItemRotation(player, 0, 270, 0)
	instance.entityMu.Lock()
	player.spearStart = time.Now().Add(-2 * time.Second)
	m.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.releaseUseItem(player)
	instance.entityMu.Lock()
	if m.Health != 20 {
		instance.entityMu.Unlock()
		t.Fatalf("长矛冷却中仍造成伤害: health=%v", m.Health)
	}
	// 冷却结束后，骑乘状态可正常命中。
	player.spearCooldownUntil = cdUntil.Add(-2 * time.Second)
	player.mountedVehicle.Store(99)
	m.HurtCooldown = 0
	instance.entityMu.Unlock()
	player.cancelUseItem()
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: spearID, Count: 1})
	instance.handleUseItemRotation(player, 0, 270, 0)
	instance.entityMu.Lock()
	player.spearStart = time.Now().Add(-2 * time.Second)
	m.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.releaseUseItem(player)
	instance.entityMu.Lock()
	if m.Health >= 20 {
		instance.entityMu.Unlock()
		t.Fatalf("骑乘状态长矛未命中: health=%v", m.Health)
	}
	instance.entityMu.Unlock()
}
