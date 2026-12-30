//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f46AITestServer 启动一台手动 tick 的测试服务器，并在出生点前方清出一段
// 平坦走廊（halfWidth=1、长度 length），返回连接供击退等数据包断言使用。
func f46AITestServer(t *testing.T, name string, length int) (*Server, net.Conn, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.MaxMobs = 64
	instance, conn := joinServer(t, cfg, name)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	// 自然恢复会持续回血，让伤害断言不确定。
	instance.rules.naturalRegeneration.Store(false)
	player := findSession(t, instance, name)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, length)
	return instance, conn, player, px, py, pz
}

// f46AIMobPosition 在 entityMu 下读取生物的水平坐标。
func f46AIMobPosition(instance *Server, m *mob) (float64, float64) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.X, m.Z
}

// f46AIMobHealth 在 entityMu 下读取生物生命值。
func f46AIMobHealth(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// f46AIEvokerFangCount 在 entityMu 下读取待结算的尖牙数量。
func f46AIEvokerFangCount(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return len(instance.evokerFangs)
}

// ---------------------------------------------------------------------------
// 1. 女巫自饮：饮用期间的速度惩罚
// ---------------------------------------------------------------------------

// TestF46AIWitchDrinkSpeedPenalty 验证饮用期间移动速度倍率为 0。
// 原版依据：daj.d_()（Witch.aiStep）开始饮用时给自己加 "Drinking speed penalty"
// 修饰符（MOVEMENT_SPEED 的 -0.25 加法修正），女巫基础移动速度正好 0.25，
// 因此饮用期间速度为 0（女巫喝药时原地不动）。gmcs 用倍率 0 表示。
func TestF46AIWitchDrinkSpeedPenalty(t *testing.T) {
	if got := witchDrinkSpeedScale(nil); got != 1 {
		t.Fatalf("nil 生物移动倍率 = %v, want 1", got)
	}
	witch := &mob{Kind: mobWitch}
	if got := witchDrinkSpeedScale(witch); got != 1 {
		t.Fatalf("未饮用女巫移动倍率 = %v, want 1", got)
	}
	witch.WitchDrinkTicks = witchDrinkTicks
	if got := witchDrinkSpeedScale(witch); got != 0 {
		t.Fatalf("饮用中女巫移动倍率 = %v, want 0", got)
	}
	other := &mob{Kind: mobPillager, WitchDrinkTicks: witchDrinkTicks}
	if got := witchDrinkSpeedScale(other); got != 1 {
		t.Fatalf("非女巫生物移动倍率 = %v, want 1", got)
	}
}

// TestF46AIWitchDrinkStopsRetreat 验证饮用期间不移动：目标贴身（<3 格）时
// 女巫本应后退，饮用期间必须原地不动，饮用结束后恢复后退。
func TestF46AIWitchDrinkStopsRetreat(t *testing.T) {
	instance, _, player, px, py, pz := f46AITestServer(t, "F46AIWitchDrink", 8)
	player.setPlayerPosition(px, py, pz, 0, 0)
	witch := instance.addMob(world.DimensionOverworld, mobWitch, px, py, pz+2)
	if witch == nil {
		t.Fatal("生成女巫失败")
	}
	startX, startZ := f46AIMobPosition(instance, witch)
	retreated := false
	for i := 0; i < 20 && !retreated; i++ {
		instance.tick()
		x, z := f46AIMobPosition(instance, witch)
		retreated = math.Hypot(x-startX, z-startZ) > 0.05
	}
	if !retreated {
		t.Fatal("女巫没有在目标贴身时后退（对照组失败）")
	}
	// 饮用期间（33 tick）不移动；WitchPotionID 为 0 表示不结算任何效果，
	// 只保留饮用姿态。
	instance.entityMu.Lock()
	witch.WitchDrinkTicks = witchDrinkTicks
	witch.WitchPotionID = 0
	beforeX, beforeZ := witch.X, witch.Z
	instance.entityMu.Unlock()
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	afterX, afterZ := f46AIMobPosition(instance, witch)
	if distance := math.Hypot(afterX-beforeX, afterZ-beforeZ); distance > 1e-9 {
		t.Fatalf("饮用期间女巫移动了 %v 格，want 0（原版 Drinking speed penalty）", distance)
	}
	// 饮用结束后恢复移动。
	instance.entityMu.Lock()
	witch.WitchDrinkTicks = 0
	instance.entityMu.Unlock()
	resumedX, resumedZ := f46AIMobPosition(instance, witch)
	resumed := false
	for i := 0; i < 20 && !resumed; i++ {
		instance.tick()
		x, z := f46AIMobPosition(instance, witch)
		resumed = math.Hypot(x-resumedX, z-resumedZ) > 0.05
	}
	if !resumed {
		t.Fatal("饮用结束后女巫没有恢复后退")
	}
}

// ---------------------------------------------------------------------------
// 2. 末影人自发放置携带方块
// ---------------------------------------------------------------------------

// TestF46AIEndermanLeaveCanSurvive 验证原版 BlockState.canSurvive 近似：花类
// 携带方块（BushBlock）要求下方是 #minecraft:dirt（含耕地）/菌岩/灵魂土，
// 普通完整方块（土/沙/砾石等）的 canSurvive 恒为 true。
func TestF46AIEndermanLeaveCanSurvive(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	dandelion, ok := registry.BlockStateIDs["minecraft:dandelion"]
	if !ok {
		t.Fatal("缺少蒲公英方块状态")
	}
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		t.Fatal("缺少泥土方块状态")
	}
	placeBlockAt(t, instance, 9, groundY, 9, "minecraft:dirt")
	m := &mob{
		ID: 1, Kind: mobEnderman, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 1), Z: 8.5,
	}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	m.CarriedBlock = dandelion
	if instance.endermanCanPlaceCarried(w, m, 8, groundY+1, 8, nil) {
		t.Fatal("蒲公英放在石头之上不应通过 canSurvive")
	}
	if !instance.endermanCanPlaceCarried(w, m, 9, groundY+1, 9, nil) {
		t.Fatal("蒲公英放在泥土之上应通过 canSurvive")
	}
	// 完整方块不受 canSurvive 限制：石头作为支撑即可。
	m.CarriedBlock = dirt
	if !instance.endermanCanPlaceCarried(w, m, 8, groundY+1, 8, nil) {
		t.Fatal("泥土块应允许放在石头之上")
	}
}

// TestF46AIEndermanPlacementBlockedByEntity 验证实体碰撞检查：目标格被玩家
// 或生物碰撞盒占据时不允许放置（原版放置前要求位置不被实体占据）。
func TestF46AIEndermanPlacementBlockedByEntity(t *testing.T) {
	instance, _, player, px, py, pz := f46AITestServer(t, "F46AIEnderClear", 8)
	shulker := instance.addMob(world.DimensionOverworld, mobShulker, px+3, py, pz)
	if shulker == nil {
		t.Fatal("生成潜影贝失败")
	}
	enderman := &mob{ID: 1, Kind: mobEnderman, Dim: world.DimensionOverworld, X: px, Y: py, Z: pz}
	playerX, playerY, playerZ := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	shulkerX, shulkerY, shulkerZ := int(math.Floor(shulker.X)), int(math.Floor(shulker.Y)), int(math.Floor(shulker.Z))
	instance.entityMu.Lock()
	blockedByPlayer := instance.endermanPlacementClear(enderman, playerX, playerY, playerZ, []*session{player})
	blockedByMob := instance.endermanPlacementClear(enderman, shulkerX, shulkerY, shulkerZ, []*session{player})
	free := instance.endermanPlacementClear(enderman, playerX, playerY, playerZ+4, []*session{player})
	instance.entityMu.Unlock()
	if blockedByPlayer {
		t.Fatal("玩家占据的格子不应判定为空")
	}
	if blockedByMob {
		t.Fatal("潜影贝占据的格子不应判定为空")
	}
	if !free {
		t.Fatal("空旷格子应判定为空")
	}
}

// TestF46AIEndermanLeaveWiring 验证放置目标已接入 tickMobs 的随机源：反复
// 调用 tickEndermanLeaveBlockLocked（1/2000 概率门）直到放置成功，并检查
// 世界方块与携带状态。
func TestF46AIEndermanLeaveWiring(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.mobGriefing.Store(true)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	m := &mob{
		ID: 3, Kind: mobEnderman, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 1), Z: 8.5, CarriedBlock: world.StoneBlock,
	}
	var place pendingEndermanBlockPlace
	placed := false
	instance.entityMu.Lock()
	for i := 0; i < 100_000; i++ {
		if place, placed = instance.tickEndermanLeaveBlockLocked(w, m, nil); placed {
			break
		}
	}
	carried := m.CarriedBlock
	instance.entityMu.Unlock()
	if !placed {
		t.Fatal("10 万次 1/2000 判定内没有放置携带方块")
	}
	if carried != 0 {
		t.Fatalf("放置后携带状态 = %d, want 0", carried)
	}
	if got := w.BlockAtNoLoad(place.x, place.y, place.z); got != world.StoneBlock {
		t.Fatalf("放置位置方块 = %d, want stone %d", got, world.StoneBlock)
	}
	instance.applyEndermanBlockPlace(place)
}

// ---------------------------------------------------------------------------
// 3. 唤魔者尖牙布局与恼鬼数量上限
// ---------------------------------------------------------------------------

// TestF46AIEvokerFangLayoutNear 验证近距（distanceToSqr<9）的 5+8 环形布局：
// 内环 5 颗半径 1.5、相邻角 0.4π、warmupDelay 0；外环 8 颗半径 2.5、相邻角
// 2π/8 且整体偏移 2π/5、warmupDelay 3（原版 EvokerAttackSpellGoal）。
func TestF46AIEvokerFangLayoutNear(t *testing.T) {
	const base = 0.25
	placements := evokerFangLayout(base, 8.99)
	if len(placements) != evokerFangRingCount+evokerFangOuterCount {
		t.Fatalf("近距尖牙数量 = %d, want %d",
			len(placements), evokerFangRingCount+evokerFangOuterCount)
	}
	for i := 0; i < evokerFangRingCount; i++ {
		p := placements[i]
		wantAngle := base + float64(i)*0.4*math.Pi
		if math.Abs(p.radius-1.5) > 1e-9 || p.delay != 0 || math.Abs(p.angle-wantAngle) > 1e-9 {
			t.Fatalf("第 %d 颗内环尖牙 = %+v, want 半径 1.5 / 角度 %v / delay 0", i, p, wantAngle)
		}
	}
	for k := 0; k < evokerFangOuterCount; k++ {
		p := placements[evokerFangRingCount+k]
		wantAngle := base + float64(k)*(2*math.Pi/8) + 2*math.Pi/5
		if math.Abs(p.radius-2.5) > 1e-9 || p.delay != 3 || math.Abs(p.angle-wantAngle) > 1e-9 {
			t.Fatalf("第 %d 颗外环尖牙 = %+v, want 半径 2.5 / 角度 %v / delay 3", k, p, wantAngle)
		}
	}
}

// TestF46AIEvokerFangLayoutFar 验证远程布局：沿目标方向 16 颗，第 l 颗距离
// 1.25*(l+1)、warmupDelay l；距离平方恰好 9 时走远程分支（原版 `< 9.0`）。
func TestF46AIEvokerFangLayoutFar(t *testing.T) {
	const base = -1.5
	placements := evokerFangLayout(base, 9)
	if len(placements) != evokerFangLineCount {
		t.Fatalf("远程尖牙数量 = %d, want %d", len(placements), evokerFangLineCount)
	}
	for l := 0; l < evokerFangLineCount; l++ {
		p := placements[l]
		wantRadius := 1.25 * float64(l+1)
		if math.Abs(p.radius-wantRadius) > 1e-9 || p.delay != l || math.Abs(p.angle-base) > 1e-12 {
			t.Fatalf("第 %d 颗远程尖牙 = %+v, want 半径 %v / delay %d / 角度 %v",
				l, p, wantRadius, l, base)
		}
	}
}

// TestF46AIEvokerFangSpawnLayoutCounts 验证唤魔者实际生成的尖牙数量：3 格内
// 13 颗（5+8 环），否则 16 颗，且全部在完整生命周期（warmup + 22 tick 激活）
// 内结算移除。
func TestF46AIEvokerFangSpawnLayoutCounts(t *testing.T) {
	cases := []struct {
		name     string
		distance float64
		want     int
	}{
		{"F46AIEvokerNear", 2.5, evokerFangRingCount + evokerFangOuterCount},
		{"F46AIEvokerFar", 6, evokerFangLineCount},
	}
	for _, tc := range cases {
		instance, _, player, px, py, pz := f46AITestServer(t, tc.name, 10)
		player.setPlayerPosition(px, py, pz, 180, 0)
		evoker := instance.addMob(world.DimensionOverworld, mobEvoker, px, py, pz+tc.distance)
		if evoker == nil {
			t.Fatal("生成唤魔者失败")
		}
		instance.entityMu.Lock()
		evoker.ShootCooldown = 0
		instance.entityMu.Unlock()
		instance.tick()
		if got := f46AIEvokerFangCount(instance); got != tc.want {
			t.Fatalf("%s: 尖牙数量 = %d, want %d", tc.name, got, tc.want)
		}
		// 避免测试期间唤魔者再次施放产生新一波尖牙；等待最晚 delay=15
		// 的尖牙完成 warmup + 22 tick 激活生命周期（共 38 tick）。
		instance.entityMu.Lock()
		evoker.ShootCooldown = 100000
		instance.entityMu.Unlock()
		for i := 0; i < 40; i++ {
			instance.tick()
		}
		if got := f46AIEvokerFangCount(instance); got != 0 {
			t.Fatalf("%s: 尖牙没有全部结算: %d", tc.name, got)
		}
	}
}

// TestF46AIEvokerVexCap 验证原版恼鬼数量上限：16 格内已有 8 只恼鬼时唤魔者
// 不再召唤（Evoker 的召唤法术判定 inflate(16.0) 内的 Vex 数量 < 8）。
func TestF46AIEvokerVexCap(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	evoker := instance.addMob(world.DimensionOverworld, mobEvoker, 8.5, float64(groundY+1), 8.5)
	if evoker == nil {
		t.Fatal("生成唤魔者失败")
	}
	for i := 0; i < evokerVexCap-1; i++ {
		if instance.addMob(world.DimensionOverworld, mobVex, 9.5, float64(groundY+1), 9.5) == nil {
			t.Fatal("生成恼鬼失败")
		}
	}
	instance.entityMu.Lock()
	allowedBelowCap := instance.evokerCanSummonVexLocked(evoker)
	instance.entityMu.Unlock()
	if !allowedBelowCap {
		t.Fatalf("%d 只恼鬼时仍应允许召唤", evokerVexCap-1)
	}
	if instance.addMob(world.DimensionOverworld, mobVex, 7.5, float64(groundY+1), 7.5) == nil {
		t.Fatal("生成第 8 只恼鬼失败")
	}
	instance.entityMu.Lock()
	allowedAtCap := instance.evokerCanSummonVexLocked(evoker)
	instance.entityMu.Unlock()
	if allowedAtCap {
		t.Fatalf("%d 只恼鬼时不应再召唤", evokerVexCap)
	}
	// 超出 16 格的恼鬼不计入上限。
	instance.entityMu.Lock()
	for _, other := range instance.mobs {
		if other != nil && other.Kind == mobVex {
			other.X = evoker.X + evokerVexCapRadius + 1
			break
		}
	}
	allowedAfterMove := instance.evokerCanSummonVexLocked(evoker)
	instance.entityMu.Unlock()
	if !allowedAfterMove {
		t.Fatal("16 格之外的恼鬼不应计入数量上限")
	}
}

// ---------------------------------------------------------------------------
// 4. 劫掠兽咆哮
// ---------------------------------------------------------------------------

// TestF46AIRavagerRoarAffectsNonRaiderOnly 验证咆哮的目标集合：原版谓词是
// `!(entity instanceof Raider)`，灾厄村民（含女巫与劫掠兽自身）免疫。
func TestF46AIRavagerRoarAffectsNonRaiderOnly(t *testing.T) {
	for _, kind := range []mobKind{mobCow, mobZombie, mobEnderman, mobIronGolem, mobPig} {
		if !ravagerRoarAffectsMob(&mob{Kind: kind}) {
			t.Fatalf("%s 应受咆哮伤害", mobKinds[kind].name)
		}
	}
	for _, kind := range []mobKind{mobPillager, mobVindicator, mobEvoker, mobIllusioner, mobRavager, mobWitch} {
		if ravagerRoarAffectsMob(&mob{Kind: kind}) {
			t.Fatalf("%s 属于灾厄村民，不应受咆哮伤害", mobKinds[kind].name)
		}
	}
	if ravagerRoarAffectsMob(nil) {
		t.Fatal("nil 生物不应受咆哮伤害")
	}
	if ravagerRoarAffectsMob(&mob{Kind: mobCow, Dead: true}) {
		t.Fatal("已死亡生物不应受咆哮伤害")
	}
}

// TestF46AIRavagerRoarDamagesCowNotVindicator 验证咆哮对非灾厄活体造成固定
// 6 点伤害：附近的牛掉 6 点生命，同为灾厄村民的卫道士免疫。
func TestF46AIRavagerRoarDamagesCowNotVindicator(t *testing.T) {
	instance, _, player, px, py, pz := f46AITestServer(t, "F46AIRavagerRoar", 10)
	player.setPlayerPosition(px, py, pz, 180, 0)
	// 加宽走廊，让两侧的生物站在平整地面上（避免卡在方块里）。
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 4, 10)
	ravager := instance.addMob(world.DimensionOverworld, mobRavager, px, py, pz+5)
	cow := instance.addMob(world.DimensionOverworld, mobCow, px+3, py, pz+5)
	vindicator := instance.addMob(world.DimensionOverworld, mobVindicator, px-3, py, pz+5)
	if ravager == nil || cow == nil || vindicator == nil {
		t.Fatal("生成测试生物失败")
	}
	instance.entityMu.Lock()
	ravager.ravagerState().RoarTick = ravagerRoarTriggerTick + 1
	instance.entityMu.Unlock()
	instance.tick()
	if got, want := f46AIMobHealth(instance, cow), mobKinds[mobCow].health-ravagerRoarDamage; got != want {
		t.Fatalf("咆哮后牛的生命 = %v, want %v（固定 6 点伤害）", got, want)
	}
	if got := f46AIMobHealth(instance, vindicator); got != mobKinds[mobVindicator].health {
		t.Fatalf("卫道士生命 = %v, want %v（灾厄村民免疫咆哮）",
			got, mobKinds[mobVindicator].health)
	}
}

// TestF46AIRavagerRoarPlayerKnockback 验证咆哮对玩家的伤害与击退：原版
// push(dx/d²*4, 0.2, dz/d²*4)，且不发送近战挥击动画。
func TestF46AIRavagerRoarPlayerKnockback(t *testing.T) {
	instance, conn, player, px, py, pz := f46AITestServer(t, "F46AIRavKnock", 6)
	ravager := instance.addMob(world.DimensionOverworld, mobRavager, px, py, pz+1)
	if ravager == nil {
		t.Fatal("生成劫掠兽失败")
	}
	instance.performMobAttack(pendingAttack{
		mobID: ravager.ID, dim: world.DimensionOverworld, player: player,
		damage: ravagerRoarDamage, name: "Ravager", kind: mobRavager,
		x: px, y: py, z: pz + 1, source: ravager, roar: true,
	})
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-ravagerRoarDamage {
		t.Fatalf("咆哮后生命 = %v, want %v", health, float32(maxPlayerHealth)-ravagerRoarDamage)
	}
	entityID, velocity := decodeBreezeTestVelocity(t,
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityVelocity))
	if entityID != player.entityID {
		t.Fatalf("击退包实体 = %d, want 玩家 %d", entityID, player.entityID)
	}
	// 玩家在劫掠兽正南 1 格：d² = 1，击退 = (0, 0.2, -4)。
	if math.Abs(velocity[0]) > 1e-6 ||
		math.Abs(velocity[1]-ravagerRoarKnockbackRise) > 1e-3 ||
		math.Abs(velocity[2]+ravagerRoarKnockback) > 1e-3 {
		t.Fatalf("咆哮击退 = %v, want (0, 0.2, -4)", velocity)
	}
}

// ---------------------------------------------------------------------------
// 5. 监守者 AngerLevel 分档与 setAnger/衰减边界
// ---------------------------------------------------------------------------

// TestF46AIWardenAngerLevelTiers 验证三项分档的 39/79 边界：anger<=39 为
// CALM、40–79 为 AGITATED、>=80 为 ANGRY（原版 AngerLevelManager）。
func TestF46AIWardenAngerLevelTiers(t *testing.T) {
	cases := []struct {
		anger int
		want  wardenAngerLevel
	}{
		{-1, wardenAngerCalm}, {0, wardenAngerCalm}, {1, wardenAngerCalm}, {39, wardenAngerCalm},
		{40, wardenAngerAgitated}, {60, wardenAngerAgitated}, {79, wardenAngerAgitated},
		{80, wardenAngerAngry}, {81, wardenAngerAngry}, {150, wardenAngerAngry},
	}
	for _, tc := range cases {
		if got := wardenAngerLevelFor(tc.anger); got != tc.want {
			t.Fatalf("wardenAngerLevelFor(%d) = %v, want %v", tc.anger, got, tc.want)
		}
	}
}

// TestF46AIWardenSetAngerAndDecayBounds 验证 setAnger 的 [0,150] 夹取与衰减
// 边界（每次减 1、不低于 0）。
func TestF46AIWardenSetAngerAndDecayBounds(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{-100, 0}, {-1, 0}, {0, 0}, {39, 39}, {80, 80}, {150, 150}, {151, 150}, {1000, 150},
	} {
		if got := wardenSetAnger(tc.in); got != tc.want {
			t.Fatalf("wardenSetAnger(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct{ in, want int }{
		{-5, 0}, {0, 0}, {1, 0}, {40, 39}, {80, 79}, {150, 149},
	} {
		if got := wardenDecayAnger(tc.in); got != tc.want {
			t.Fatalf("wardenDecayAnger(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
	if wardenMaxAnger != 150 {
		t.Fatalf("wardenMaxAnger = %d, want 150", wardenMaxAnger)
	}
}

// TestF46AIWardenDarknessOnlyWhenAngry 验证只有 ANGRY 档才施加黑暗：
// anger 0（CALM）不加，anger 79（下一 tick 81，ANGRY）立刻施加。
func TestF46AIWardenDarknessOnlyWhenAngry(t *testing.T) {
	cases := []struct {
		name  string
		anger int
		want  bool
	}{
		{"F46AIWardenCalm", 0, false},
		{"F46AIWardenAngry", 79, true},
	}
	for _, tc := range cases {
		instance, _, player, px, py, pz := f46AITestServer(t, tc.name, 8)
		player.setPlayerPosition(px, py, pz, 180, 0)
		warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+5)
		if warden == nil {
			t.Fatal("生成监守者失败")
		}
		instance.entityMu.Lock()
		warden.WardenAnger = tc.anger
		warden.WardenDarknessCooldown = 0
		instance.entityMu.Unlock()
		instance.tick()
		if got := player.hasEffect(registry.MobEffectDarkness); got != tc.want {
			t.Fatalf("%s: 愤怒 %d 时黑暗效果 = %v, want %v", tc.name, tc.anger, got, tc.want)
		}
	}
}
