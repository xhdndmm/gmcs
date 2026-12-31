//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func p3PosePacketInEnvs(envs []mobEnvironment, want []byte) bool {
	for _, env := range envs {
		for _, packet := range env.packets {
			if bytes.Equal(packet, want) {
				return true
			}
		}
	}
	return false
}

func TestP3BreezePoseAndWindChargeSpread(t *testing.T) {
	instance, player := joinP1Server(t, "P3Breeze")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobBreeze, px+6, py, pz)
	if m == nil {
		t.Fatal("failed to spawn breeze")
	}
	instance.entityMu.Lock()
	m.LeapCooldown = 0
	m.ShootCooldown = 30
	instance.entityMu.Unlock()
	stats := mobKinds[mobBreeze]
	step := func() *aiContext {
		ctx := instance.resetAIContext(m, w, nil, stats)
		ctx.senses.nearest = player
		ctx.senses.nearestDistance = 20
		breezeFightTick(ctx)
		return ctx
	}
	instance.entityMu.Lock()
	ctx := step()
	instance.entityMu.Unlock()
	if m.BreezePose != breezePoseInhaling {
		t.Fatalf("breeze charge pose = %d, want INHALING", m.BreezePose)
	}
	wantInhale := protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, breezePoseInhaling)
	if !p3PosePacketInEnvs(ctx.q.envs, wantInhale) {
		t.Fatal("breeze inhale pose packet was not emitted")
	}
	instance.entityMu.Lock()
	for i := 0; i < breezeLongJumpInhaleTicks; i++ {
		step()
	}
	instance.entityMu.Unlock()
	if m.BreezePose != breezePoseLongJumping {
		t.Fatalf("breeze jump pose = %d, want LONG_JUMPING", m.BreezePose)
	}
	// 射击阶段：目标 10 格视线通畅，风弹携带散布参数。
	m.BreezeJumpTicks = 0
	m.BreezeJumpCharge = 0
	m.BreezePose = breezePoseStanding
	m.ShootCooldown = 0
	player.setPlayerPosition(float64(int(px))+10.5, py, float64(int(pz))+0.5, 0, 0)
	instance.entityMu.Lock()
	ctx = instance.resetAIContext(m, w, nil, stats)
	ctx.senses.nearest = player
	ctx.senses.nearestDistance = 10
	breezeFightTick(ctx)
	instance.entityMu.Unlock()
	if len(ctx.q.arrows) != 1 || ctx.q.arrows[0].spread != breezeWindChargeSpread {
		t.Fatalf("breeze wind charge spread = %+v", ctx.q.arrows)
	}
}

func TestP3PillagerCrossbowChargeAndRetreat(t *testing.T) {
	instance, player := joinP1Server(t, "P3Pillager")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 16)
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobPillager, px+8.5, py, pz+0.5)
	if m == nil {
		t.Fatal("failed to spawn pillager")
	}
	stats := mobKinds[mobPillager]
	instance.entityMu.Lock()
	m.ShootCooldown = 0
	m.PillagerCharge = 0
	instance.entityMu.Unlock()
	step := func(distance float64) *aiContext {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		ctx := instance.resetAIContext(m, w, nil, stats)
		ctx.senses.nearest = player
		ctx.senses.nearestDistance = distance
		pillagerFightTick(ctx)
		return ctx
	}
	for i := 1; i < pillagerCrossbowChargeTicks; i++ {
		ctx := step(8)
		if len(ctx.q.arrows) != 0 {
			t.Fatalf("arrow fired before crossbow charge completed at tick %d", i)
		}
	}
	ctx := step(8)
	if len(ctx.q.arrows) != 1 {
		t.Fatalf("arrow fired at charge completion = %d, want 1", len(ctx.q.arrows))
	}
	instance.entityMu.Lock()
	cooldown := m.ShootCooldown
	startX := m.X
	instance.entityMu.Unlock()
	if cooldown != pillagerCrossbowReloadTicks {
		t.Fatalf("pillager reload cooldown = %d, want %d", cooldown, pillagerCrossbowReloadTicks)
	}
	// 冷却期间贴脸目标时后退拉开距离。
	ctx = step(skeletonMinRange + 1)
	instance.entityMu.Lock()
	endX := m.X
	instance.entityMu.Unlock()
	_ = ctx
	if math.Abs(endX-px) <= math.Abs(startX-px)-0.01 {
		t.Fatalf("pillager did not retreat during reload: x %v -> %v", startX, endX)
	}
}

func TestP3RavagerChargeStartsAndMoves(t *testing.T) {
	instance, player := joinP1Server(t, "P3RavagerCharge")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 20)
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobRavager, px+10.5, py, pz+0.5)
	if m == nil {
		t.Fatal("failed to spawn ravager")
	}
	stats := mobKinds[mobRavager]
	instance.entityMu.Lock()
	m.ravagerState().ChargeTicks = 0
	m.ravagerState().ChargeCooldown = 0
	m.AttackCooldown = 0
	ctx := instance.resetAIContext(m, w, nil, stats)
	ctx.senses.nearest = player
	ctx.senses.nearestDistance = 10
	ravagerFightTick(ctx)
	started := m.ravagerState().ChargeTicks
	startX := m.X
	instance.entityMu.Unlock()
	if started != ravagerChargeTicks {
		t.Fatalf("ravager charge ticks = %d, want %d", started, ravagerChargeTicks)
	}
	for i := 0; i < ravagerChargeTicks; i++ {
		instance.entityMu.Lock()
		ctx = instance.resetAIContext(m, w, nil, stats)
		ctx.senses.nearest = player
		ctx.senses.nearestDistance = math.Hypot(px-m.X, pz-m.Z)
		ravagerFightTick(ctx)
		instance.entityMu.Unlock()
	}
	instance.entityMu.Lock()
	endX, cooldown, ticks := m.X, m.ravagerState().ChargeCooldown, m.ravagerState().ChargeTicks
	instance.entityMu.Unlock()
	if math.Abs(endX-px) >= math.Abs(startX-px) {
		t.Fatalf("ravager charge did not approach target: x %v -> %v (target %v)", startX, endX, px)
	}
	if ticks != 0 || cooldown != ravagerChargeCooldown {
		t.Fatalf("ravager charge end state ticks=%d cooldown=%d", ticks, cooldown)
	}
}

func TestP3MobPath3DCostsAndOpenables(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const x, y, z = 4, 64, 4
	if !w.SetBlock(x, y, z, world.WaterBlock) {
		t.Fatal("set water")
	}
	if !w.SetBlock(x+2, y, z, registry.BlockStateIDs["minecraft:soul_sand"]) {
		t.Fatal("set soul sand")
	}
	terrain := instance.mobPathTerrainCost3D(w)
	if terrain == nil || terrain(x, y, z) < 7.9 || terrain(x+2, y, z) != 0.5 {
		t.Fatalf("terrain costs = %v / %v, want 8 / 0.5", terrain(x, y, z), terrain(x+2, y, z))
	}
	doorLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	doorUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	doorOpen := registry.PlacementDoorsOpen["minecraft:oak_door"][0][0][0]
	w.SetBlock(x, y, z+3, doorLower)
	w.SetBlock(x, y+1, z+3, doorUpper)
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld, X: float64(x) + 0.5, Y: float64(y), Z: float64(z+3) + 0.5}
	zombie := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: float64(x) + 0.5, Y: float64(y), Z: float64(z+3) + 0.5}
	villagerOpen := instance.mobPathOpenable3D(w, villager)
	if villagerOpen == nil || !villagerOpen(x, y, z+3) {
		t.Fatal("closed villager door should be marked openable")
	}
	if zombieOpen := instance.mobPathOpenable3D(w, zombie); zombieOpen != nil {
		t.Fatal("zombie should not open doors")
	}
	w.SetBlock(x, y, z+3, doorOpen)
	if villagerOpen(x, y, z+3) {
		t.Fatal("open door should not require open cost")
	}
	// 栅栏门：关闭需要开门代价，打开后不需要。
	gateClosed := registry.PlacementFenceGates["minecraft:oak_fence_gate"][0][0]
	gateOpen := registry.PlacementFenceGatesOpen["minecraft:oak_fence_gate"][0][0]
	w.SetBlock(x, y, z+4, gateClosed)
	if !villagerOpen(x, y, z+4) {
		t.Fatal("closed fence gate should be marked openable")
	}
	w.SetBlock(x, y, z+4, gateOpen)
	if villagerOpen(x, y, z+4) {
		t.Fatal("open fence gate should not require open cost")
	}
}

func TestP3MobPath3DCostModesIntegrated(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	villager := &mob{Kind: mobVillager, Dim: world.DimensionOverworld}
	const x, y, z = 4, 64, 4
	if !w.SetBlock(x, y, z, world.WaterBlock) {
		t.Fatal("set water")
	}
	soulSand := registry.BlockStateIDs["minecraft:soul_sand"]
	if !w.SetBlock(x+2, y, z, soulSand) {
		t.Fatal("set soul sand")
	}
	for _, mode := range []mobPathMode{mobPathModeWater, mobPathModeFlying, mobPathModeAllay} {
		cost := instance.mobPath3DCostForMode(w, villager, mode)
		if cost == nil || cost.Terrain == nil || cost.Openable != nil {
			t.Fatalf("mode %d cost = %+v, want terrain only", mode, cost)
		}
		// 水生/飞行/Allay 共享原版 PathType.WATER=8，且都不套用地面灵魂沙 malus。
		if got := cost.Terrain(x, y, z); got != 8 {
			t.Fatalf("mode %d water cost = %v, want 8", mode, got)
		}
		wantSoul := 0.0
		if mode == mobPathModeAllay {
			// Allay 对紧贴实心方块/地面的节点有 0.25 开阔空气偏好代价。
			wantSoul = 0.25
		}
		if got := cost.Terrain(x+2, y, z); got != wantSoul {
			t.Fatalf("mode %d soul sand cost = %v, want %v", mode, got, wantSoul)
		}
		if got := cost.Terrain(x, y+4, z); got != 0 {
			t.Fatalf("mode %d air cost = %v, want 0", mode, got)
		}
	}
	ground := instance.mobPath3DCostForMode(w, villager, mobPathModeGround3D)
	if ground == nil || ground.Terrain == nil || ground.Openable == nil || ground.OpenableCost <= 0 {
		t.Fatalf("ground 3D cost = %+v, want terrain+openable", ground)
	}
	if ground.Terrain(x+2, y, z) != 0.5 {
		t.Fatalf("ground soul sand cost = %v, want 0.5", ground.Terrain(x+2, y, z))
	}
	if water := instance.mobPathWaterCost3D(w); water == nil {
		t.Fatal("water cost function is nil")
	} else if water(x, y, z) != 8 {
		t.Fatalf("water cost = %v, want 8", water(x, y, z))
	}
	if flight := instance.mobPathFlightCost3D(w); flight == nil || flight(x, y, z) != 8 || flight(x, y+4, z) != 0 {
		t.Fatalf("flight cost function mismatch")
	}
}

func TestP3WardenPoseTransitions(t *testing.T) {
	instance, _ := joinP1Server(t, "P3Warden")
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobWarden, 8.5, 70, 8.5)
	if m == nil {
		t.Fatal("failed to spawn warden")
	}
	instance.entityMu.Lock()
	m.WardenEmergeTicks = 1
	ctx := instance.resetAIContext(m, w, nil, mobKinds[mobWarden])
	wardenIdleTick(ctx)
	instance.entityMu.Unlock()
	if m.WardenPose != wardenPoseEmerging {
		t.Fatalf("warden emerge pose = %d, want EMERGING", m.WardenPose)
	}
	want := protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, wardenPoseEmerging)
	if !p3PosePacketInEnvs(ctx.q.envs, want) {
		t.Fatal("warden emerge pose packet was not emitted")
	}
	instance.entityMu.Lock()
	m.WardenEmergeTicks = 0
	m.WardenSniffCooldown = 0
	ctx = instance.resetAIContext(m, w, nil, mobKinds[mobWarden])
	wardenIdleTick(ctx)
	instance.entityMu.Unlock()
	if m.WardenPose != wardenPoseSniffing {
		t.Fatalf("warden sniff pose = %d, want SNIFFING", m.WardenPose)
	}
}
