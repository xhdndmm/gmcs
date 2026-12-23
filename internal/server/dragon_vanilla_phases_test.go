//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/world"
)

// 本文件逐条固定 1.21.11 反编译 EnderDragon / Dragon*Phase 的阶段规则：
//   - STRAFE_PLAYER：瞄准角 <10° 且蓄力 >=5 tick 发射火球后回 HOLDING_PATTERN；
//   - CHARGING_PLAYER：脱靶恢复计数 CHARGE_RECOVERY_TIME=10（含同 tick 双递增）；
//   - SITTING_SCANNING：有目标 25 tick 后转 SITTING_ATTACKING，无目标 100 tick 后起飞；
//   - SITTING_ATTACKING：咆哮 40 tick 后转 SITTING_FLAMING；
//   - SITTING_FLAMING：第 10 tick 生成 radius=5/duration=200 的龙息云，200 tick 结束，
//     第 4 次吐息后转 TAKEOFF，否则回 SITTING_SCANNING；
//   - LANDING：到达传送门中心 1 格内转 SITTING_SCANNING；
//   - TAKEOFF：离传送门中心平方距离 >=100 后回 HOLDING_PATTERN；
//   - 栖息阶段累计受伤 >25% 最大生命强制 TAKEOFF。

func newVanillaPhaseTestDragon(seed uint64) (*Server, *dragonEntity, *session, []*session) {
	instance := &Server{dragonTypeID: 1}
	instance.randState.Store(seed)
	player := &session{
		writer: &discardWriter{}, server: instance,
		health: maxPlayerHealth, food: maxPlayerFood,
	}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 70, z: 0})
	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 0, Y: 70, Z: 0, Health: dragonMaxHealth, PerchY: 70,
		Brain: dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon
	players := []*session{player}
	return instance, dragon, player, players
}

func stepVanillaPhase(instance *Server, dragon *dragonEntity, players []*session) dragonTickActions {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return instance.tickDragonPhaseLocked(dragon, players)
}

func TestDragonVanillaStrafePlayerPhaseSequence(t *testing.T) {
	instance, dragon, player, players := newVanillaPhaseTestDragon(1)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 20, y: 70, z: 0})
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	dragon.Yaw = 90 // heading +X，正对玩家
	dragon.StrafeAttackTarget = player
	dragon.StrafePlayer = player
	dragon.Phase = dragonPhaseStrafePlayer
	dragon.PhaseTarget = dragonPathPoint{X: 20, Y: 70, Z: 0}
	dragon.PhaseTargetValid = true
	// 非 done 路径，避免本 tick 重新绕圈覆盖目标。
	dragon.Path = dragonPathState{Points: []dragonPathPoint{{X: 0, Y: 70, Z: 0}}, Next: 0, Valid: true}
	dragon.Path.Points[0].YDraw = false

	for tick := 1; tick <= dragonStrafeFireballCharge; tick++ {
		actions := stepVanillaPhase(instance, dragon, players)
		if tick < dragonStrafeFireballCharge {
			if actions.fireball {
				t.Fatalf("第 %d tick 过早发射火球", tick)
			}
			if dragon.Phase != dragonPhaseStrafePlayer {
				t.Fatalf("第 %d tick 阶段 = %s, want STRAFE_PLAYER", tick, dragon.Phase)
			}
			continue
		}
		if !actions.fireball {
			t.Fatalf("第 %d tick 未发射龙火球", tick)
		}
		if actions.fireballTarget.X != 20 || actions.fireballTarget.Y != 70 || actions.fireballTarget.Z != 0 {
			t.Fatalf("火球目标 = %+v, want 玩家位置 (20,70,0)", actions.fireballTarget)
		}
		if dragon.Phase != dragonPhaseHoldingPattern {
			t.Fatalf("发射火球后阶段 = %s, want HOLDING_PATTERN", dragon.Phase)
		}
		if dragon.StrafeFireballCharge != 0 {
			t.Fatalf("发射后 fireballCharge = %d, want 0", dragon.StrafeFireballCharge)
		}
	}
}

func TestDragonVanillaStrafeAngleGate(t *testing.T) {
	instance, dragon, player, players := newVanillaPhaseTestDragon(2)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 20, y: 70, z: 0})
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	dragon.Yaw = 180 // 背对玩家，夹角 >10°
	dragon.StrafeAttackTarget = player
	dragon.StrafePlayer = player
	dragon.Phase = dragonPhaseStrafePlayer
	dragon.PhaseTarget = dragonPathPoint{X: 0, Y: 70, Z: 20} // 目标垂直于玩家方向，避免 30 tick 内转向对准
	dragon.PhaseTargetValid = true
	dragon.Path = dragonPathState{Points: []dragonPathPoint{{X: 0, Y: 70, Z: 0}}, Next: 0, Valid: true}
	for i := 0; i < 30; i++ {
		actions := stepVanillaPhase(instance, dragon, players)
		if actions.fireball {
			t.Fatalf("背对目标 30 tick 内不应发射火球（第 %d tick）", i+1)
		}
	}
	if dragon.StrafeFireballCharge < dragonStrafeFireballCharge {
		t.Fatalf("未瞄准时蓄力被错误清零: %d", dragon.StrafeFireballCharge)
	}
}

func TestDragonVanillaChargingRecoveryTicks(t *testing.T) {
	instance, dragon, _, players := newVanillaPhaseTestDragon(3)
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	dragon.ChargeTarget = dragonPathPoint{X: 0, Y: 70, Z: 0}
	dragon.ChargeTargetValid = true
	dragon.Phase = dragonPhaseHoldingPattern
	instance.setDragonPhaseLocked(dragon, dragonPhaseChargingPlayer)
	if dragon.Phase != dragonPhaseChargingPlayer || !dragon.PhaseTargetValid {
		t.Fatal("进入 CHARGING_PLAYER 失败")
	}
	ticks := 0
	for dragon.Phase == dragonPhaseChargingPlayer && ticks < 20 {
		stepVanillaPhase(instance, dragon, players)
		ticks++
	}
	// offCourse 在到达目标后的恢复计数包含同 tick 的 recovered++ 与 offCourse++：
	// timeSinceCharge 序列 1,3,5,7,9,11，第 7 tick 检测 recovered=11>=10。
	if dragon.Phase != dragonPhaseHoldingPattern || ticks != 7 {
		t.Fatalf("冲锋恢复 = %d tick 后 %s, want 7 tick 后 HOLDING_PATTERN", ticks, dragon.Phase)
	}
}

func TestDragonVanillaSittingScanAttackFlameTakeoffTicks(t *testing.T) {
	instance, dragon, player, players := newVanillaPhaseTestDragon(4)
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	dragon.Yaw = 90
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 5, y: 70, z: 0})
	dragon.Phase = dragonPhaseHoldingPattern
	instance.setDragonPhaseLocked(dragon, dragonPhaseSittingScanning)

	// 1..25 tick：扫描到目标但未超过 SCAN_ATTACK_DELAY(25)。
	for tick := 1; tick <= dragonScanAttackDelay; tick++ {
		stepVanillaPhase(instance, dragon, players)
		if dragon.Phase != dragonPhaseSittingScanning {
			t.Fatalf("扫描第 %d tick 过早进入 %s", tick, dragon.Phase)
		}
	}
	stepVanillaPhase(instance, dragon, players) // tick 26
	if dragon.Phase != dragonPhaseSittingAttacking {
		t.Fatalf("扫描第 26 tick 阶段 = %s, want SITTING_ATTACKING", dragon.Phase)
	}
	// 进入新阶段同 tick 补跑一次 doServerTick：AttackingTicks 从 1 开始。
	if dragon.AttackingTicks != 1 {
		t.Fatalf("转入咆哮同 tick AttackingTicks = %d, want 1", dragon.AttackingTicks)
	}
	for i := 0; i < dragonRoarTicks; i++ { // 再 40 tick
		stepVanillaPhase(instance, dragon, players)
	}
	if dragon.Phase != dragonPhaseSittingFlaming {
		t.Fatalf("咆哮 %d tick 后阶段 = %s, want SITTING_FLAMING", dragonRoarTicks+1, dragon.Phase)
	}
	if dragon.FlameCount != 1 || dragon.FlameTicks != 1 {
		t.Fatalf("首次吐息 begin 状态 = count:%d ticks:%d, want 1/1", dragon.FlameCount, dragon.FlameTicks)
	}
	// 第 10 tick 生成龙息云。
	for dragon.FlameTicks < dragonFlameWarmup {
		stepVanillaPhase(instance, dragon, players)
	}
	if len(dragon.BreathClouds) != 1 {
		t.Fatalf("WARMUP_TIME 龙息云数量 = %d, want 1", len(dragon.BreathClouds))
	}
	cloud := dragon.BreathClouds[0]
	if cloud.radius != 5 || cloud.remaining != 200 || cloud.ownerID != dragon.ID {
		t.Fatalf("栖息龙息云 = radius:%v remaining:%d owner:%d, want 5/200/%d",
			cloud.radius, cloud.remaining, cloud.ownerID, dragon.ID)
	}
	// 200 tick 结束：FlameCount=1 < 4 → 回到 SITTING_SCANNING（并补跑一次扫描）。
	for dragon.Phase == dragonPhaseSittingFlaming {
		stepVanillaPhase(instance, dragon, players)
	}
	if dragon.Phase != dragonPhaseSittingScanning {
		t.Fatalf("首轮吐息结束阶段 = %s, want SITTING_SCANNING", dragon.Phase)
	}
	if dragon.ScanningTime != 1 {
		t.Fatalf("切回扫描同 tick ScanningTime = %d, want 1", dragon.ScanningTime)
	}
	if dragon.FlameCloudID != 0 || len(dragon.BreathClouds) != 0 {
		t.Fatalf("结束吐息未清除龙息云: id=%d clouds=%d", dragon.FlameCloudID, len(dragon.BreathClouds))
	}

	// 第 4 次吐息结束转 TAKEOFF。
	dragon.Phase = dragonPhaseSittingFlaming
	dragon.FlameCount = dragonFlameAttacks - 1
	dragon.FlameTicks = dragonFlameTicks - 1
	instance.setDragonPhaseLocked(dragon, dragonPhaseSittingScanning)
	instance.setDragonPhaseLocked(dragon, dragonPhaseSittingFlaming) // FlameCount=4, FlameTicks=0
	dragon.FlameTicks = dragonFlameTicks - 1
	stepVanillaPhase(instance, dragon, players)
	if dragon.Phase != dragonPhaseTakeoff {
		t.Fatalf("第 4 次吐息结束阶段 = %s, want TAKEOFF", dragon.Phase)
	}
}

func TestDragonVanillaSittingScanningNoTargetTakeoffAndCharge(t *testing.T) {
	// 无 20 格内目标、150 格内有可见玩家：100 tick 后 TAKEOFF 并立即 CHARGING_PLAYER。
	instance, dragon, player, players := newVanillaPhaseTestDragon(5)
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: 80, y: 70, z: 0})
	dragon.Phase = dragonPhaseHoldingPattern
	instance.setDragonPhaseLocked(dragon, dragonPhaseSittingScanning)
	for tick := 1; tick <= dragonScanningIdleTicks; tick++ {
		stepVanillaPhase(instance, dragon, players)
	}
	if dragon.Phase != dragonPhaseChargingPlayer {
		t.Fatalf("扫描 %d tick 后阶段 = %s, want CHARGING_PLAYER", dragonScanningIdleTicks, dragon.Phase)
	}
	if !dragon.ChargeTargetValid {
		t.Fatal("转入冲锋未记录目标")
	}
	if dragon.ChargeTarget.X != 80 || dragon.ChargeTarget.Y != 70 || dragon.ChargeTarget.Z != 0 {
		t.Fatalf("冲锋目标 = %+v, want 玩家位置", dragon.ChargeTarget)
	}

	// 无任何 150 格内目标：100 tick 后 TAKEOFF。
	instance2, dragon2, player2, players2 := newVanillaPhaseTestDragon(6)
	player2.pose.Store(&playerPose{dim: world.DimensionEnd, x: 400, y: 70, z: 0})
	dragon2.Phase = dragonPhaseHoldingPattern
	instance2.setDragonPhaseLocked(dragon2, dragonPhaseSittingScanning)
	for tick := 1; tick <= dragonScanningIdleTicks; tick++ {
		stepVanillaPhase(instance2, dragon2, players2)
	}
	if dragon2.Phase != dragonPhaseTakeoff {
		t.Fatalf("无目标扫描 %d tick 后阶段 = %s, want TAKEOFF", dragonScanningIdleTicks, dragon2.Phase)
	}
}

func TestDragonVanillaLandingTakeoffDistanceAndSittingDamage(t *testing.T) {
	// LANDING：传送门中心 1 格内 → SITTING_SCANNING。
	instance, dragon, _, players := newVanillaPhaseTestDragon(7)
	dragon.X, dragon.Y, dragon.Z = 0.5, 70, 0.5
	dragon.Phase = dragonPhaseHoldingPattern
	instance.setDragonPhaseLocked(dragon, dragonPhaseLanding)
	stepVanillaPhase(instance, dragon, players)
	if dragon.Phase != dragonPhaseSittingScanning {
		t.Fatalf("LANDING 到达后阶段 = %s, want SITTING_SCANNING", dragon.Phase)
	}
	if dragon.ScanningTime != 1 {
		t.Fatalf("LANDING→扫描同 tick ScanningTime = %d, want 1", dragon.ScanningTime)
	}

	// TAKEOFF：首 tick 取目标，离传送门中心平方距离 >=100 后回 HOLDING_PATTERN。
	instance2, dragon2, _, players2 := newVanillaPhaseTestDragon(8)
	dragon2.X, dragon2.Y, dragon2.Z = 20, 70, 0
	dragon2.Phase = dragonPhaseHoldingPattern
	instance2.setDragonPhaseLocked(dragon2, dragonPhaseTakeoff)
	stepVanillaPhase(instance2, dragon2, players2)
	if dragon2.Phase != dragonPhaseTakeoff || dragon2.FirstTakeoffTick {
		t.Fatalf("TAKEOFF 首 tick 状态异常: phase=%s first=%v", dragon2.Phase, dragon2.FirstTakeoffTick)
	}
	stepVanillaPhase(instance2, dragon2, players2)
	if dragon2.Phase != dragonPhaseHoldingPattern {
		t.Fatalf("远离传送门后阶段 = %s, want HOLDING_PATTERN", dragon2.Phase)
	}

	// 栖息受伤 >25% 最大生命强制起飞。
	instance3, dragon3, player3, _ := newVanillaPhaseTestDragon(9)
	dragon3.Phase = dragonPhaseSittingScanning
	dragon3.Health = dragonMaxHealth
	instance3.damageDragon(player3, dragon3, 49)
	if dragon3.Phase != dragonPhaseSittingScanning {
		t.Fatalf("受伤 49 不应强制起飞: %s", dragon3.Phase)
	}
	instance3.damageDragon(player3, dragon3, 2)
	if dragon3.Phase != dragonPhaseTakeoff {
		t.Fatalf("栖息累计受伤 >25%% 后阶段 = %s, want TAKEOFF", dragon3.Phase)
	}
}

func TestDragonVanillaLandingApproachPathEndsInLanding(t *testing.T) {
	instance, dragon, player, players := newVanillaPhaseTestDragon(10)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 70, z: 0})
	nodes := dragonNodesFor(nil)
	dragon.Nodes = nodes
	dragon.NodesReady = true
	dragon.X = float64(nodes[12].X)
	dragon.Y = float64(nodes[12].Y)
	dragon.Z = float64(nodes[12].Z)
	dragon.Phase = dragonPhaseHoldingPattern
	instance.setDragonPhaseLocked(dragon, dragonPhaseLandingApproach)
	stepVanillaPhase(instance, dragon, players)
	if dragon.Phase != dragonPhaseLanding {
		t.Fatalf("LANDING_APPROACH 路径完成当 tick 阶段 = %s, want LANDING", dragon.Phase)
	}
}

func TestDragonVanillaHoldingPatternRandomChoices(t *testing.T) {
	// 选一个固定种子，使下一次 nextInt(crystals+3)==0：路径完成的盘旋应进入 LANDING_APPROACH。
	instance, dragon, _, players := newVanillaPhaseTestDragon(0)
	instance.dragonCrystals = make([]*endCrystal, 10)
	for i := range instance.dragonCrystals {
		instance.dragonCrystals[i] = &endCrystal{ID: int32(100 + i), Dim: world.DimensionEnd, X: float64(i), Y: 76, Z: 0}
	}
	seed := uint64(1)
	for ; seed < 10000; seed++ {
		instance.randState.Store(seed)
		if instance.nextInt(10+3) == 0 {
			break
		}
	}
	instance.randState.Store(seed)
	dragon.X, dragon.Y, dragon.Z = 0, 70, 0
	dragon.Phase = dragonPhaseHoldingPattern
	dragon.Path = dragonPathState{Points: []dragonPathPoint{{X: 0, Y: 73, Z: 0}}, Next: 1, Valid: true}
	dragon.PhaseTarget = dragonPathPoint{X: 0, Y: 73, Z: 0}
	dragon.PhaseTargetValid = false // offCourse 强制触发 findNewTarget
	stepVanillaPhase(instance, dragon, players)
	if dragon.Phase != dragonPhaseLandingApproach && dragon.Phase != dragonPhaseLanding {
		t.Fatalf("随机命中 landing_approach 时阶段 = %s, want LANDING_APPROACH/LANDING", dragon.Phase)
	}

	// 选种子：crystals+3 非 0，但 nearby 检查命中 → STRAFE_PLAYER 并记录目标。
	instance2, dragon2, player2, players2 := newVanillaPhaseTestDragon(0)
	instance2.dragonCrystals = instance.dragonCrystals
	player2.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0.5, y: 70, z: 0.5})
	seed2 := uint64(1)
	for ; seed2 < 20000; seed2++ {
		instance2.randState.Store(seed2)
		if instance2.nextInt(10+3) != 0 && instance2.nextInt(2) == 0 {
			break
		}
	}
	instance2.randState.Store(seed2)
	dragon2.X, dragon2.Y, dragon2.Z = 60, 73, 0
	dragon2.Phase = dragonPhaseHoldingPattern
	dragon2.Path = dragonPathState{Points: []dragonPathPoint{{X: 0, Y: 73, Z: 0}}, Next: 1, Valid: true}
	dragon2.PhaseTargetValid = false
	stepVanillaPhase(instance2, dragon2, players2)
	if dragon2.Phase != dragonPhaseStrafePlayer {
		t.Fatalf("随机命中 strafe_player 时阶段 = %s, want STRAFE_PLAYER", dragon2.Phase)
	}
	if dragon2.StrafeAttackTarget != player2 {
		t.Fatal("STRAFE_PLAYER 未记录目标玩家")
	}
}

// 防止编译器误删阶段公式测试中的数学依赖。
var _ = bytes.MinRead
var _ = math.Abs
