//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f29 批次特殊生物 AI 残差测试：
//   - 监守者声波穿墙命中（原版 SonicBoom 不要求视线）；
//   - 旋风人贴脸跳跃不跳进实心方块（原版 LongJump 先选可站立落点）；
//   - 唤魔者召唤法术固定生成 3 只恼鬼（原版 EvokerSummonSpell）；
//   - 劫掠兽咆哮命中范围内所有玩家（原版 Ravager#roar 的 4 格半径近似）；
//   - 末影龙栖息结束后进入 40 tick 起飞阶段（原版 DragonPhase.TAKEOFF）。
//
// 原版依据与近似都写在对应实现位置的注释中；本文件只锁定可观察行为。

// f29AITestServer 启动一台手动 tick 的测试服务器，返回首个玩家连接与出生点。
func f29AITestServer(t *testing.T, name string) (*Server, *session, net.Conn, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	return instance, player, conn, px, py, pz
}

// f29AIFlatArea 以 (baseX, floorY, baseZ) 为中心铺石质地面并清空上方空气，
// 让玩家/生物的落点与碰撞判定确定，避免自然地形干扰。
func f29AIFlatArea(instance *Server, baseX, floorY, baseZ, radius, height int) {
	w := instance.testWorld()
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			w.SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= height; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
}

// TestF29AIWardenSonicBoomThroughWall 验证监守者声波在视线被方块完全遮挡时
// 仍能发射并命中。原版 Warden 的 SonicBoom 是穿墙的声波攻击，不要求
// hasLineOfSight；旧实现复用了近战/射击的 attackPathClear，导致隔墙不发声波。
func TestF29AIWardenSonicBoomThroughWall(t *testing.T) {
	instance, player, _, px, py, pz := f29AITestServer(t, "F29WardenWall")
	instance.rules.naturalRegeneration.Store(false)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	f29AIFlatArea(instance, baseX, floorY, baseZ, 12, 8)

	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+10)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	// 在玩家与监守者之间竖起 4 格高的石墙，彻底遮断视线。
	// attackPathClear 只在 35%/70% 处取样，墙体需要盖住这两个采样列。
	w := instance.testWorld()
	for _, wallZ := range []int{
		int(math.Floor(pz + 10*0.35)),
		int(math.Floor(pz + 10*0.7)),
	} {
		for dy := 0; dy < 4; dy++ {
			if !w.SetBlock(baseX, floorY+1+dy, wallZ, world.StoneBlock) {
				t.Fatal("放置遮挡墙失败")
			}
		}
	}
	if attackPathClear(w, px, py+mobEyeHeight, pz, px, py+mobEyeHeight, pz+10) {
		t.Fatal("测试墙体没有遮断视线")
	}
	// 普通索敌要求视线；隔墙时用受击记录保持目标（对应原版监守者靠振动
	// 锁定玩家），以便覆盖“有目标 + 无视线”时的声波分支。
	instance.entityMu.Lock()
	warden.HurtByName = player.name
	warden.HurtByTicks = 10000
	instance.entityMu.Unlock()

	warden.ShootCooldown = 0 // 视为已完成蓄力，下一 tick 直接发射。
	instance.tick()

	health, _, _ := player.healthStatus()
	if health != maxPlayerHealth-wardenSonicBoomDamage {
		t.Fatalf("隔墙声波命中后生命 = %v, want %v", health, maxPlayerHealth-wardenSonicBoomDamage)
	}
	if !player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("隔墙声波命中没有施加黑暗")
	}
}

// TestF29AIBreezeLeapAvoidsSolidBlock 验证旋风人贴脸跳跃不会跳进实心方块。
// 原版 Breeze 的 LongJump 会选择不会被方块阻挡的跳跃落点；gmcs 只做最小
// 近似（拒绝与碰撞盒重叠的落点，被挡住时原地向上跳），避免旧实现直接平移
// 1.5 格穿墙。
func TestF29AIBreezeLeapAvoidsSolidBlock(t *testing.T) {
	instance, player, _, px, py, pz := f29AITestServer(t, "F29BreezeWall")
	instance.worldAge.Store(worldNightStart)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	f29AIFlatArea(instance, baseX, floorY, baseZ, 8, 10)

	groundY := float64(floorY + 1)
	player.setPlayerPosition(float64(baseX)+0.5, groundY, float64(baseZ)+0.5, 0, 0)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze,
		float64(baseX)+2.5, groundY, float64(baseZ)+0.5)
	if breeze == nil {
		t.Fatal("生成旋风人失败")
	}

	// 跳跃目标为 x = baseX+4.0（水平远离 1.5 格）；在该列放 3 格高墙。
	w := instance.testWorld()
	for dy := 0; dy < 3; dy++ {
		if !w.SetBlock(baseX+4, floorY+1+dy, baseZ, world.StoneBlock) {
			t.Fatal("放置跳跃障碍失败")
		}
	}

	startX, startZ := breeze.X, breeze.Z
	instance.tick()
	instance.entityMu.Lock()
	endX, endY, endZ := breeze.X, breeze.Y, breeze.Z
	leapCooldown := breeze.LeapCooldown
	instance.entityMu.Unlock()

	if math.Abs(endY-(groundY+1.5)) > 1e-6 {
		t.Fatalf("跳跃高度 = %v, want %v", endY, groundY+1.5)
	}
	if leapCooldown != 40 {
		t.Fatalf("跳跃冷却 = %d, want 40", leapCooldown)
	}
	// 旧实现会把 X 推到 baseX+4.0（身体与墙重叠），碰撞检查会失败；
	// 新实现被挡住时保持水平位置，只保留向上跳。
	if w.Collides(mobBox(endX, endY, endZ)) {
		t.Fatalf("旋风人跳跃落点与方块碰撞: (%v, %v) -> (%v, %v)",
			startX, startZ, endX, endZ)
	}
}

// TestF29AIEvokerSummonsThreeVexes 验证唤魔者召唤法术生成 3 只恼鬼。
// 原版 EvokerSummonSpell.castSpell 固定循环 3 次；旧实现只生成 2 只。
func TestF29AIEvokerSummonsThreeVexes(t *testing.T) {
	instance, _, _, px, py, pz := f29AITestServer(t, "F29EvokerSummon")
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	f29AIFlatArea(instance, baseX, floorY, baseZ, 8, 8)

	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+5)
	if evoker == nil {
		t.Fatal("生成唤魔者失败")
	}
	instance.tick()

	instance.entityMu.Lock()
	summoned := 0
	for _, m := range instance.mobs {
		if m.Kind != mobVex {
			continue
		}
		summoned++
		if math.Hypot(m.X-evoker.X, m.Z-evoker.Z) > 1e-6 || math.Abs(m.Y-evoker.Y) > 1e-6 {
			instance.entityMu.Unlock()
			t.Fatalf("恼鬼未生成在唤魔者位置: (%v, %v, %v)", m.X, m.Y, m.Z)
		}
		if m.LifeTicks <= 0 {
			instance.entityMu.Unlock()
			t.Fatalf("恼鬼寿命 = %d, want > 0", m.LifeTicks)
		}
	}
	instance.entityMu.Unlock()
	if summoned != 3 {
		t.Fatalf("召唤恼鬼数量 = %d, want 3（原版 EvokerSummonSpell）", summoned)
	}
	if evokerSummonVexCount != 3 {
		t.Fatalf("evokerSummonVexCount = %d, want 3", evokerSummonVexCount)
	}
}

// TestF29AIRavagerRoarHitsAllNearbyPlayers 验证劫掠兽咆哮对半径内所有玩家
// 结算伤害，而不是只伤害最近目标。原版 Ravager#roar 遍历自身 4 格内的
// 非灾厄村民活体；gmcs 用 2.2–8 格水平距离近似该半径，只结算玩家。
func TestF29AIRavagerRoarHitsAllNearbyPlayers(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F29RavagerA")
	instance.worldAge.Store(worldNightStart)
	instance.rules.naturalRegeneration.Store(false)
	playerA := findSession(t, instance, "F29RavagerA")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	floorY := int(math.Floor(py)) - 1
	f29AIFlatArea(instance, baseX, floorY, baseZ, 12, 8)

	// 第二个玩家只需出现在 tickMobs 的玩家快照中；用离线会话避免额外
	// 网络握手在慢机器上触发 30 秒读超时。
	playerB := newEntityTestSession(t, instance, "F29RavagerB", 2)
	playerB.uuid = [16]byte{0xF2, 0x9B}
	playerB.health = maxPlayerHealth
	playerB.food = maxPlayerFood
	playerB.joined.Store(true)
	f20AllayTestRegisterPlayer(t, instance, playerB)
	groundY := float64(floorY + 1)
	playerA.setPlayerPosition(float64(baseX)+0.5, groundY, float64(baseZ)+0.5, 0, 0)
	playerB.setPlayerPosition(float64(baseX)+0.5, groundY, float64(baseZ)+2.5, 0, 0)

	// 劫掠兽距 A 4 格、距 B 约 4.47 格，两者都在咆哮范围内；
	// A 是最近目标，旧实现只会伤害 A。
	ravager := instance.addMob(world.DimensionOverworld, mobRavager,
		float64(baseX)+4.5, groundY, float64(baseZ)+0.5)
	if ravager == nil {
		t.Fatal("生成劫掠兽失败")
	}
	ravager.RavagerRoarTick = ravagerRoarTriggerTick + 1
	instance.tick()

	healthA, _, _ := playerA.healthStatus()
	healthB, _, _ := playerB.healthStatus()
	if healthA != maxPlayerHealth-6 {
		t.Fatalf("咆哮对最近玩家伤害 = %v, want %v", maxPlayerHealth-healthA, 6)
	}
	if healthB != maxPlayerHealth-6 {
		t.Fatalf("咆哮对范围内第二个玩家伤害 = %v, want %v", maxPlayerHealth-healthB, 6)
	}
}

// f29AIDragonEndPlayer 构造一个位于末地的已加入测试玩家（只用于 tickDragon
// 的玩家快照；写入 bytes.Buffer 丢弃广播数据包）。
func f29AIDragonEndPlayer(instance *Server, x, y, z float64) *session {
	player := &session{
		writer: &bytes.Buffer{}, server: instance,
		health: maxPlayerHealth, food: maxPlayerFood,
	}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: x, y: y, z: z})
	return player
}

// TestF29AIDragonTakeoffPhase 验证末影龙栖息结束后先进入 40 tick 起飞阶段：
// 从栖息高度线性爬升到环绕基准高度，期间不进入环绕/俯冲/火球分支，结束后
// 恢复盘旋。原版 EnderDragon 的 DragonPhase.TAKEOFF 约 40 tick；gmcs
// 用线性爬升近似其路径点运动。
func TestF29AIDragonTakeoffPhase(t *testing.T) {
	if dragonTakeoffTicks != 40 {
		t.Fatalf("dragonTakeoffTicks = %d, want 40", dragonTakeoffTicks)
	}
	instance := &Server{dragonTypeID: 1}
	dragon := &dragonEntity{
		ID: 9, Dim: world.DimensionEnd, Health: dragonMaxHealth,
		PerchY: 70, PerchTicks: 1,
	}
	instance.dragon = dragon
	players := []*session{f29AIDragonEndPlayer(instance, 0, 70, 0)}

	// 栖息最后一 tick：进入起飞阶段，位置仍在栖息高度。
	instance.tickDragon(players)
	instance.entityMu.Lock()
	perchTicks := dragon.PerchTicks
	takeoffTicks := dragon.TakeoffTicks
	startY := dragon.Y
	instance.entityMu.Unlock()
	if perchTicks != 0 {
		t.Fatalf("栖息 tick = %d, want 0", perchTicks)
	}
	if takeoffTicks != dragonTakeoffTicks {
		t.Fatalf("起飞 tick = %d, want %d", takeoffTicks, dragonTakeoffTicks)
	}
	if math.Abs(startY-70) > 1e-6 {
		t.Fatalf("起飞起点 Y = %v, want 70", startY)
	}

	// 起飞一半：线性爬升到栖息高度与环绕基准高度的中点。
	for i := 0; i < dragonTakeoffTicks/2; i++ {
		instance.tickDragon(players)
	}
	instance.entityMu.Lock()
	halfTicks := dragon.TakeoffTicks
	halfY := dragon.Y
	instance.entityMu.Unlock()
	if halfTicks != dragonTakeoffTicks/2 {
		t.Fatalf("起飞一半剩余 tick = %d, want %d", halfTicks, dragonTakeoffTicks/2)
	}
	wantHalfY := 70 + (float64(dragonOrbitBaseY)-70)/2
	if math.Abs(halfY-wantHalfY) > 1e-6 {
		t.Fatalf("起飞一半 Y = %v, want %v", halfY, wantHalfY)
	}

	// 起飞结束：到达环绕基准高度，仍未进入环绕；下一 tick 才恢复盘旋。
	for i := 0; i < dragonTakeoffTicks/2; i++ {
		instance.tickDragon(players)
	}
	instance.entityMu.Lock()
	endedTicks := dragon.TakeoffTicks
	endY := dragon.Y
	orbitTicks := dragon.OrbitTicks
	instance.entityMu.Unlock()
	if endedTicks != 0 || orbitTicks != 0 {
		t.Fatalf("起飞结束状态 = (takeoff %d, orbit %d), want (0, 0)", endedTicks, orbitTicks)
	}
	if math.Abs(endY-float64(dragonOrbitBaseY)) > 1e-6 {
		t.Fatalf("起飞结束 Y = %v, want %d", endY, dragonOrbitBaseY)
	}

	instance.tickDragon(players)
	instance.entityMu.Lock()
	orbitTicks = dragon.OrbitTicks
	instance.entityMu.Unlock()
	if orbitTicks != 1 {
		t.Fatalf("起飞后盘旋 tick = %d, want 1", orbitTicks)
	}
}
