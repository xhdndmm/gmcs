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

// TestDragonDeathAnimationXPAndPortalStages 验证 200 tick 死亡动画、逐 tick
// 上升、首次击杀 12000 经验分段发放、WIN_GAME/移除时机以及出口传送门、
// 龙蛋、折跃门按阶段逐 tick 生成。
func TestDragonDeathAnimationXPAndPortalStages(t *testing.T) {
	instance := newHopperTestServer(t)
	end := instance.worldFor(world.DimensionEnd)
	if end == nil {
		t.Fatal("末地世界不可用")
	}
	t.Cleanup(func() { _ = end.Close() })
	instance.xpOrbsEnabled = true
	instance.xpOrbTypeID = 1
	instance.xpOrbs = make(map[int32]*xpOrb)
	instance.randState.Store(11)
	portalY, ok := endExitPortalY(end)
	if !ok {
		t.Fatal("无法确定末地中心高度")
	}
	portalState, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		t.Fatal("缺少末地传送门方块")
	}
	eggState, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	if !ok {
		t.Fatal("缺少龙蛋方块")
	}
	bedrock := world.BedrockBlock
	gatewayState, ok := registry.BlockStateIDs["minecraft:end_gateway"]
	if !ok {
		t.Fatal("缺少折跃门方块")
	}

	dragon := &dragonEntity{
		ID: 9, UUID: [16]byte{9}, Dim: world.DimensionEnd,
		X: 1, Y: 70, Z: 1, Health: dragonMaxHealth,
		PerchY: float64(portalY) + dragonPerchHoverAboveExitPortal,
		Phase:  dragonPhaseHoldingPattern,
	}
	dragon.ensureDragonNodes(nil)
	instance.dragon = dragon

	player, buf := f20DragonJoinedPlayer(instance, world.DimensionEnd, 0, 70, 0)
	players := []*session{player}

	instance.damageDragon(player, dragon, dragonMaxHealth)
	if !dragon.Dead || dragon.DeathTicks != 0 || dragon.DeathFirstKill != true || dragon.DeathXP != 12000 {
		t.Fatalf("死亡起始状态异常: dead=%v ticks=%d first=%v xp=%d",
			dragon.Dead, dragon.DeathTicks, dragon.DeathFirstKill, dragon.DeathXP)
	}
	if got := end.BlockAt(0, portalY, 0); got == portalState {
		t.Fatal("死亡动画开始前不应立即生成出口传送门")
	}

	yStart := dragon.Y
	for tick := 1; tick <= 200; tick++ {
		buf.Reset()
		instance.tickDragon(players)
		if dragon.DeathTicks != tick {
			t.Fatalf("death tick = %d, want %d", dragon.DeathTicks, tick)
		}
		if math.Abs(dragon.Y-(yStart+0.1*float64(tick))) > 1e-6 {
			t.Fatalf("第 %d tick 死亡高度 = %v, want %v", tick, dragon.Y, yStart+0.1*float64(tick))
		}
		payload := buf.Bytes()
		wantWin := protocol.EncodeGameEvent(gameEventWinGame, 0)
		if tick < 200 && bytes.Contains(payload, wantWin) {
			t.Fatalf("第 %d tick 过早发送 WIN_GAME", tick)
		}
		if tick == 1 {
			if !bytes.Contains(payload, protocol.EncodeEntityEvent(dragon.ID, protocol.EntityEventDeath)) {
				t.Fatal("死亡第 1 tick 缺少 EntityEventDeath")
			}
			wantEvent := protocol.EncodeWorldEvent(1028, int(math.Floor(dragon.X)), int(math.Floor(dragon.Y)), int(math.Floor(dragon.Z)), 0, true)
			if !bytes.Contains(payload, wantEvent) {
				t.Fatal("死亡第 1 tick 缺少全局 LevelEvent 1028")
			}
		}
		if tick < 155 && dragon.DeathXPAwarded != 0 {
			t.Fatalf("第 %d tick 过早发放经验: %d", tick, dragon.DeathXPAwarded)
		}
		if tick == 155 && dragon.DeathXPAwarded != 960 {
			t.Fatalf("第 155 tick 经验 = %d, want 960", dragon.DeathXPAwarded)
		}
		if tick < 200 && end.BlockAt(0, portalY, 0) == portalState {
			t.Fatalf("第 %d tick 死亡动画未结束就生成传送门", tick)
		}
		if tick == 200 {
			if !dragon.DeathFinished || dragon.DeathXPAwarded != 12000 {
				t.Fatalf("死亡完成状态异常: finished=%v xp=%d", dragon.DeathFinished, dragon.DeathXPAwarded)
			}
			if !bytes.Contains(payload, wantWin) {
				t.Fatal("第 200 tick 缺少 WIN_GAME")
			}
			if !bytes.Contains(payload, protocol.EncodeEntityDestroy([]int32{dragon.ID})) {
				t.Fatal("第 200 tick 缺少实体移除")
			}
			if len(instance.xpOrbs) == 0 {
				t.Fatal("死亡结束未生成经验球")
			}
		}
	}

	// 第 200 tick 结束后逐 tick 构建：1 基座 -> 2 传送门 -> 3 龙蛋 -> 4 折跃门。
	instance.tickDragon(players)
	if got := end.BlockAt(0, portalY-1, 0); got != bedrock {
		t.Fatalf("阶段1中心基座 = %d, want bedrock", got)
	}
	if got := end.BlockAt(0, portalY, 0); got == portalState {
		t.Fatal("阶段1不应已有传送门核心")
	}
	instance.tickDragon(players)
	if got := end.BlockAt(0, portalY, 0); got != portalState {
		t.Fatalf("阶段2传送门核心 = %d, want %d", got, portalState)
	}
	if got := end.BlockAt(0, portalY+1, 0); got == eggState {
		t.Fatal("阶段2不应已有龙蛋")
	}
	instance.tickDragon(players)
	if got := end.BlockAt(0, portalY+1, 0); got != eggState {
		t.Fatalf("阶段3龙蛋 = %d, want %d", got, eggState)
	}
	instance.tickDragon(players)
	gatewayCount := 0
	for i := 0; i < 20; i++ {
		angle := 2 * math.Pi * float64(i) / 20
		gx := int(math.Round(math.Cos(angle) * 96))
		gz := int(math.Round(math.Sin(angle) * 96))
		for y := 60; y <= 75; y++ {
			if end.BlockAt(gx, y, gz) == gatewayState {
				gatewayCount++
				break
			}
		}
	}
	if gatewayCount != 20 {
		t.Fatalf("阶段4折跃门数 = %d, want 20", gatewayCount)
	}

	// 后续击杀只掉 500 经验且不生成第二个龙蛋。
	second := &dragonEntity{
		ID: 10, UUID: [16]byte{10}, Dim: world.DimensionEnd,
		X: 2, Y: 70, Z: 2, Health: dragonMaxHealth,
		PerchY: float64(portalY) + dragonPerchHoverAboveExitPortal,
		Phase:  dragonPhaseHoldingPattern,
	}
	second.ensureDragonNodes(nil)
	instance.dragon = second
	instance.damageDragon(player, second, dragonMaxHealth)
	if second.DeathFirstKill || second.DeathXP != 500 {
		t.Fatalf("后续击杀死亡参数异常: first=%v xp=%d", second.DeathFirstKill, second.DeathXP)
	}
	for i := 0; i < dragonDeathAnimationTicks; i++ {
		instance.tickDragon(players)
	}
	if second.DeathXPAwarded != 500 {
		t.Fatalf("后续击杀经验 = %d, want 500", second.DeathXPAwarded)
	}
	// 移除旧龙蛋后再次完成击杀，不应再生成龙蛋。
	end.SetBlock(0, portalY+1, 0, world.AirBlock)
	for i := 0; i < 5; i++ {
		instance.tickDragon(players)
	}
	if got := end.BlockAt(0, portalY+1, 0); got == eggState {
		t.Fatal("后续击杀不应重新生成龙蛋")
	}
}

// TestDragonAttackPartRaycastDamageAndWingKnockback 验证精确部位射线选择、
// 非头颈伤害缩放以及双翼击退向量公式。
func TestDragonAttackPartRaycastDamageAndWingKnockback(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, X: 0, Y: 70, Z: 0, Health: dragonMaxHealth, Yaw: 180,
		Phase: dragonPhaseHoldingPattern,
	}
	dragon.Parts = dragonPartsState{
		Head:  dragonVec3{X: 0, Y: 90, Z: -6},
		Neck:  dragonVec3{X: 0, Y: 90, Z: -4},
		Body:  dragonVec3{X: 0, Y: 90, Z: 0},
		WingL: dragonVec3{X: 4.5, Y: 92, Z: 0},
		WingR: dragonVec3{X: -4.5, Y: 92, Z: 0},
		Tail1: dragonVec3{X: 0, Y: 90, Z: 8},
		Tail2: dragonVec3{X: 0, Y: 90, Z: 12},
		Tail3: dragonVec3{X: 0, Y: 90, Z: 16},
	}
	newPlayer := func(x, y, z float64, pitch float32) *session {
		p := &session{writer: &discardWriter{}, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
		p.joined.Store(true)
		p.pose.Store(&playerPose{dim: world.DimensionEnd, x: x, y: y, z: z, yaw: 180, pitch: pitch})
		return p
	}
	// 头在 -Z 方向；yaw=180 时视线朝 -Z。正对头部命中 head 全额伤害。
	headPlayer := newPlayer(0, 89, -7, 0)
	headPlayer.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 89, z: -7, yaw: 0, pitch: 0})
	if part, ok := dragonAttackPart(headPlayer, dragon); !ok || part != "head" {
		t.Fatalf("头部射线 = %q/%v, want head/true", part, ok)
	}
	if got := dragonPartDamage("head", 10); got != 10 {
		t.Fatalf("头部伤害缩放 = %v, want 10", got)
	}
	if got := dragonPartDamage("neck", 10); got != 10 {
		t.Fatalf("颈部伤害缩放 = %v, want 10", got)
	}
	// 身体：10/4 + min(10,1) = 3.5。
	if got := dragonPartDamage("body", 10); got != 3.5 {
		t.Fatalf("身体伤害缩放 = %v, want 3.5", got)
	}
	// 将尾段放到玩家正前方（Z=-12），玩家站在 Z=-15 朝 +Z（yaw=0），
	// 射线在交互距离内先命中尾段。
	dragon.Parts.Tail3 = dragonVec3{X: 0, Y: 90, Z: -12}
	tailPlayer := newPlayer(0, 89, -15, 0)
	tailPlayer.pose.Store(&playerPose{dim: world.DimensionEnd, x: 0, y: 89, z: -15, yaw: 0, pitch: 0})
	part, ok := dragonAttackPart(tailPlayer, dragon)
	if !ok || part != "tail" {
		t.Fatalf("尾部射线 = %q/%v, want tail/true", part, ok)
	}
	if got := dragonPartDamage(part, 10); got != 3.5 {
		t.Fatalf("尾部伤害缩放 = %v, want 3.5", got)
	}
	// 双翼击退：d2=1 -> 向量 (4,0.2,0)；d2<0.1 时按 0.1 归一化。
	body := dragonMakeBox(dragonVec3{X: 0, Y: 70, Z: 0}, 5, 3)
	vx, vy, vz := dragonWingKnockback(1, 0, body)
	if math.Abs(vx-4) > 1e-9 || vy != 0.2 || math.Abs(vz) > 1e-9 {
		t.Fatalf("双翼击退 = (%v,%v,%v), want (4,0.2,0)", vx, vy, vz)
	}
	vx, vy, vz = dragonWingKnockback(0.01, 0, body)
	if math.Abs(vx-0.4) > 1e-9 || vy != 0.2 || math.Abs(vz) > 1e-9 {
		t.Fatalf("近距离双翼击退 = (%v,%v,%v), want (0.4,0.2,0)", vx, vy, vz)
	}
}

// TestDragonBreathCloudDamagesMobsAndPotionHarm 验证龙息云对非玩家实体按
// 20 tick 施加 Instant Damage（普通生物掉血，亡灵反转治疗）。
func TestDragonBreathCloudDamagesMobsAndPotionHarm(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0, y: 70, z: 0,
		radius:    dragonBreathCloudRadius,
		remaining: dragonBreathCloudWaitTicks + dragonBreathCloudDuration,
		ownerID:   9,
	}}}
	instance.dragon = dragon
	zombieTypeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:zombie")
	if !ok {
		t.Fatal("缺少僵尸实体类型")
	}
	pig := &mob{ID: 20, Kind: mobPig, Dim: world.DimensionEnd, X: 1, Y: 70, Z: 0, Health: 10}
	zombie := &mob{ID: 21, Kind: mobZombie, TypeID: zombieTypeID, Dim: world.DimensionEnd, X: -1, Y: 70, Z: 0, Health: 10}
	outside := &mob{ID: 22, Kind: mobPig, Dim: world.DimensionEnd, X: 9, Y: 70, Z: 0, Health: 10}
	instance.mobs = map[int32]*mob{pig.ID: pig, zombie.ID: zombie, outside.ID: outside}
	instance.xpOrbs = make(map[int32]*xpOrb)
	for i := 0; i < dragonBreathCloudWaitTicks-1; i++ {
		instance.tickDragonBreath(nil)
	}
	if pig.Health != 10 || zombie.Health != 10 {
		t.Fatalf("waitTime 内不应伤害生物: pig=%v zombie=%v", pig.Health, zombie.Health)
	}
	instance.tickDragonBreath(nil)
	if pig.Health != 4 {
		t.Fatalf("猪生命 = %v, want 4（6 点龙息）", pig.Health)
	}
	if zombie.Health != 16 {
		t.Fatalf("僵尸生命 = %v, want 16（Instant Damage 对亡灵治疗 6）", zombie.Health)
	}
	if outside.Health != 10 {
		t.Fatalf("云外生物生命 = %v, want 10", outside.Health)
	}
}
