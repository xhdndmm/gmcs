//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 鞘翅完整滑翔（P2-11）测试组。模型与原版依据见 player_physics.go 的
// elytraFallFlyingStep / elytraFireworkBoost / applyElytraWallCrash 与
// session.go 的 updateFallState：全部取自 1.21.11 服务端反编译结果
// （LivingEntity.updateFallFlyingMovement / handleFallFlyingCollisions、
// FireworkRocketEntity.tick），不是逐 tick 与真实客户端对拍的结论。

// TestF46ElytraTrajectoryMatchesVanillaIteration 用逐个字面量核对原版
// updateFallFlyingMovement 的迭代结果（推导见每个用例注释），并验证滑翔
// 爬升不再被“悬空上升”飞行检测回拉。
func TestF46ElytraTrajectoryMatchesVanillaIteration(t *testing.T) {
	const epsilon = 1e-9
	cases := []struct {
		name       string
		yaw, pitch float32
		start      elytraVelocity
		wantX      float64
		wantY      float64
		wantZ      float64
	}{
		{
			// 平飞：y = (0 + 0.08×(-1+0.75)) + 俯冲项 0.002，再 ×0.98；
			// z = 1 + 0.002，水平对齐后 ×0.99。
			name: "level", yaw: 0, pitch: 0,
			start: elytraVelocity{z: 1},
			wantX: 0, wantY: -0.01764, wantZ: 0.991782,
		},
		{
			// 45° 俯冲：重力项 0.08×(-1+0.75×0.5) = -0.05，
			// 俯冲项 d = -0.05×-0.1×0.5 = 0.0025，垂直 -0.0475、水平 1.0025；
			// 水平对齐后 z = 1.00225，末端 ×0.99 / ×0.98。
			name: "dive45", yaw: 0, pitch: 45,
			start: elytraVelocity{z: 1},
			wantX: 0, wantY: -0.04655, wantZ: 0.9922275,
		},
		{
			// 30° 抬头：重力项 0.08×(-1+0.75×0.75) = -0.035，
			// 俯冲项 0.002625，升力 lift = 1×sin30×0.04 = 0.02（×3.2 = 0.064），
			// 水平对齐后 z = 0.9843625，末端 ×0.99 / ×0.98。
			name: "climb30", yaw: 0, pitch: -30,
			start: elytraVelocity{z: 1},
			wantX: 0, wantY: 0.0309925, wantZ: 0.974518875,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := elytraFallFlyingStep(tc.start, tc.yaw, tc.pitch, playerGravity)
			if math.Abs(got.x-tc.wantX) > epsilon || math.Abs(got.y-tc.wantY) > epsilon || math.Abs(got.z-tc.wantZ) > epsilon {
				t.Fatalf("一步迭代 = (%v,%v,%v), want (%v,%v,%v)",
					got.x, got.y, got.z, tc.wantX, tc.wantY, tc.wantZ)
			}
		})
	}

	// 滑翔爬升不属于普通悬空上升：原版服务端不做该校验，滑翔高度由滑翔模型
	// 决定，若不豁免会把真实滑翔（尤其烟花爬升）判成飞行并回拉。
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 38, 38, 24)
	w := instance.testWorld()
	top := float64(floor + 1)
	glider := newOfflineTestSession(t, instance, "F46ElytraRise", 88, nil)
	glider.setPlayerPosition(38.5, top, 38.5, 0, 0)
	glider.elytraGliding.Store(true)
	if !glider.acceptRise(w, 38.5, top, 38.5, top+20, 38.5) {
		t.Fatal("滑翔爬升被悬空上升检测判成飞行")
	}
	glider.elytraGliding.Store(false)
	glider.airRise = 0
	if glider.acceptRise(w, 38.5, top, 38.5, top+20, 38.5) {
		t.Fatal("非滑翔状态下 20 格上升应判成飞行")
	}
}

// TestF46ElytraFireworkBoostAcceleratesAlongLook 验证滑翔烟花推进：
// 原版公式 v += look×0.1 + (look×1.5-v)×0.5，以及滑翔中使用烟花会消耗物品、
// 下发加速后的速度并在火箭寿命内由服务端补算继续加速。
func TestF46ElytraFireworkBoostAcceleratesAlongLook(t *testing.T) {
	// 纯公式：沿 +Z 视线把 0.5 格/tick 推到 0.5+0.1+(1.5-0.5)×0.5 = 1.1。
	boosted := elytraFireworkBoost(elytraVelocity{z: 0.5}, elytraVelocity{z: 1})
	if math.Abs(boosted.x) > 1e-12 || math.Abs(boosted.y) > 1e-12 || math.Abs(boosted.z-1.1) > 1e-12 {
		t.Fatalf("一次烟花加速 = (%v,%v,%v), want (0,0,1.1)", boosted.x, boosted.y, boosted.z)
	}
	// 反复施加收敛到固定点 look×1.7（v' = v×0.5 + look×0.85）。
	velocity := elytraVelocity{z: 1.1}
	for i := 0; i < 200; i++ {
		velocity = elytraFireworkBoost(velocity, elytraVelocity{z: 1})
	}
	if velocity.z <= 1.6 || velocity.z > 1.7+1e-9 {
		t.Fatalf("烟花加速未收敛到固定点 look×1.7: %v", velocity.z)
	}

	// 使用路径：滑翔中使用烟花消耗物品、生成挂载火箭实体、下发加速速度。
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	w := instance.testWorld()
	top := float64(floor + 1)
	var buf bytes.Buffer
	player := newGlideTestSession(t, instance, "F46ElytraRocket", 89, &buf)
	player.setPlayerPosition(40.5, top+15, 40.5, 0, 0)
	player.elytraGliding.Store(true)
	rocket, err := item.FromName("minecraft:firework_rocket", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), rocket)
	instance.handleUseItem(player, 0)
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 0 {
		t.Fatalf("滑翔烟花未消耗物品: count = %d", got)
	}
	instance.entityMu.Lock()
	attached := false
	for _, a := range instance.arrows {
		if a.Firework {
			if a.FireworkAttachedPlayerID != player.entityID {
				instance.entityMu.Unlock()
				t.Fatalf("挂载火箭关联玩家 = %d, want %d", a.FireworkAttachedPlayerID, player.entityID)
			}
			attached = true
		}
	}
	instance.entityMu.Unlock()
	if !attached {
		t.Fatal("滑翔烟花未生成挂载火箭实体")
	}
	lookX, lookY, lookZ := elytraLookVector(0, 0)
	want := elytraFireworkBoost(elytraVelocity{}, elytraVelocity{x: lookX, y: lookY, z: lookZ})
	if !bytes.Contains(buf.Bytes(), protocol.EncodeEntityVelocity(player.entityID, want.x, want.y, want.z)) {
		t.Fatal("滑翔烟花未下发加速后的速度")
	}
	if ticks := player.elytraRocketTicks; ticks <= 0 || ticks > 20 {
		t.Fatalf("烟花加速剩余 tick = %d, want 1..20（原版寿命 10×(flight+1)）", ticks)
	}

	// 火箭寿命内由服务端滑翔补算逐 tick 继续加速：同样初速下 5 tick 后
	// 带烟花的速度应明显高于不带烟花的对照。
	run := func(withRocket bool, uuidByte byte) elytraVelocity {
		glider := newGlideTestSession(t, instance, "F46ElytraRocketRun", uuidByte, nil)
		glider.setPlayerPosition(40.5, top+15, 40.5, 0, 0)
		glider.elytraGliding.Store(true)
		glider.verticalVelocity = 0
		glider.horizontalVelocityX = 0
		glider.horizontalVelocityZ = 0.5
		if withRocket {
			glider.elytraRocketTicks = 12
		}
		for i := 0; i < 5; i++ {
			instance.tickElytraGlide(glider, w, 40.5, top+15, 40.5, 0, 0)
		}
		glider.physicsMu.Lock()
		defer glider.physicsMu.Unlock()
		return elytraVelocity{x: glider.horizontalVelocityX, y: glider.verticalVelocity, z: glider.horizontalVelocityZ}
	}
	boostedRun := run(true, 98)
	plainRun := run(false, 99)
	boostedSpeed := math.Hypot(boostedRun.x, boostedRun.z)
	plainSpeed := math.Hypot(plainRun.x, plainRun.z)
	if boostedSpeed <= plainSpeed+0.5 {
		t.Fatalf("烟花推进未加速滑翔: boosted=%v plain=%v", boostedSpeed, plainSpeed)
	}
	// 5 tick 后带烟花 z ≈ 1.64、无烟花 z ≈ 0.50（见推导）。
	if boostedSpeed > 1.7+1e-9 {
		t.Fatalf("烟花推进超过原版固定点速度 look×1.7: %v", boostedSpeed)
	}
}

// newGlideTestSession 创建穿鞘翅的离线会话（wearingElytra 依赖读循环维护的
// 装备快照，测试里刷新一次）。writer 为 nil 时丢弃写入。
func newGlideTestSession(t *testing.T, instance *Server, name string, uuidByte byte, writer io.Writer) *session {
	t.Helper()
	player := newOfflineTestSession(t, instance, name, uuidByte, writer)
	elytra, err := item.FromName("minecraft:elytra", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotChest, elytra)
	player.refreshEquipmentSnapshot()
	return player
}

// TestF46ElytraWallCrashUsesLostHorizontalSpeed 验证撞墙伤害按原版
// handleFallFlyingCollisions 的“碰撞前水平速度 - 碰撞后水平速度”结算：
// 正面被墙完全挡住时按全部损失速度结算，沿墙滑动时只有被挡住的那个分量
// 计入损失，因此伤害明显更小（旧实现按期望速度全额结算）。
func TestF46ElytraWallCrashUsesLostHorizontalSpeed(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	w := instance.testWorld()
	top := float64(floor + 1)
	// 朝 +Z 的整面墙（横向覆盖足够宽，避免斜向滑翔从墙侧绕过）。
	for x := 36; x <= 44; x++ {
		for y := floor + 1; y <= floor+4; y++ {
			w.SetBlock(x, y, 41, world.StoneBlock)
		}
	}
	const startX, startZ = 40.5, 40.5
	startY := top + 10

	crasher := newGlideTestSession(t, instance, "F46ElytraCrash", 91, nil)
	crasher.setPlayerPosition(startX, startY, startZ, 0, 0)
	crasher.elytraGliding.Store(true)
	crasher.horizontalVelocityX = 0
	crasher.verticalVelocity = 0
	crasher.horizontalVelocityZ = 1.5
	// 正面撞墙：期望水平速度（滑翔模型一步迭代结果）被墙截断。
	intended := elytraFallFlyingStep(elytraVelocity{z: 1.5}, 0, 0, playerGravity)
	instance.tickElytraGlide(crasher, w, startX, startY, startZ, 0, 0)
	afterX, _, afterZ, _, _ := crasher.playerPosition()
	movedHead := math.Hypot(afterX-startX, afterZ-startZ)
	lostHead := math.Hypot(intended.x, intended.z) - movedHead
	if lostHead <= 0 {
		t.Fatalf("正面撞墙未损失水平速度: intended=%v moved=%v",
			math.Hypot(intended.x, intended.z), movedHead)
	}
	headHealth, _, _ := crasher.healthStatus()
	if lostHead*elytraWallCrashDamageScale <= elytraWallCrashDamageBase {
		// 损失速度不足以越过 3 点基础减免时按原版不结算伤害。
		if headHealth != float32(maxPlayerHealth) {
			t.Fatalf("小于阈值的撞墙生命 = %v, want %d（损失速度 %v）", headHealth, maxPlayerHealth, lostHead)
		}
	} else if headHealth >= float32(maxPlayerHealth) {
		t.Fatalf("正面撞墙未结算伤害：生命 = %v，损失速度 %v", headHealth, lostHead)
	}

	// 45° 斜向滑翔：同样水平速率，但只有 +Z 分量被挡，沿 -X 继续前进，
	// 损失速度更小 → 伤害更小。
	slider := newGlideTestSession(t, instance, "F46ElytraSlide", 92, nil)
	slider.setPlayerPosition(startX, startY, startZ, 45, 0)
	slider.elytraGliding.Store(true)
	lookX, _, lookZ := elytraLookVector(45, 0)
	slider.horizontalVelocityX = lookX * 1.5
	slider.verticalVelocity = 0
	slider.horizontalVelocityZ = lookZ * 1.5
	intendedSlide := elytraFallFlyingStep(elytraVelocity{x: lookX * 1.5, z: lookZ * 1.5}, 45, 0, playerGravity)
	if math.Abs(math.Hypot(intendedSlide.x, intendedSlide.z)-math.Hypot(intended.x, intended.z)) > 1e-9 {
		t.Fatalf("两个用例的期望水平速率不一致: %v vs %v",
			math.Hypot(intendedSlide.x, intendedSlide.z), math.Hypot(intended.x, intended.z))
	}
	instance.tickElytraGlide(slider, w, startX, startY, startZ, 45, 0)
	slideX, _, slideZ, _, _ := slider.playerPosition()
	movedSlide := math.Hypot(slideX-startX, slideZ-startZ)
	lostSlide := math.Hypot(intendedSlide.x, intendedSlide.z) - movedSlide
	slideHealth, _, _ := slider.healthStatus()
	if lostSlide <= 0 {
		t.Fatalf("斜向撞墙未损失水平速度: intended=%v moved=%v",
			math.Hypot(intendedSlide.x, intendedSlide.z), movedSlide)
	}
	// 速度很小时浮点误差会淹没比较；只有正面损失越过 3 点伤害阈值时才
	// 要求斜向损失更小并结算伤害。
	if lostHead*elytraWallCrashDamageScale > elytraWallCrashDamageBase {
		if lostSlide >= lostHead {
			t.Fatalf("沿墙滑动的损失速度应小于正面撞墙: slide=%v head=%v", lostSlide, lostHead)
		}
		if slideHealth >= maxPlayerHealth {
			t.Fatalf("斜向撞墙仍应结算伤害: health = %v", slideHealth)
		}
	}
	if lostHead*elytraWallCrashDamageScale > elytraWallCrashDamageBase && slideHealth <= headHealth {
		t.Fatalf("沿墙滑动的伤害应小于正面撞墙: slide=%v head=%v", slideHealth, headHealth)
	}
}

// TestF46ElytraGlideFallImmunityAndLandingCancel 验证摔落免疫与落地取消：
// 滑翔期间不累计普通摔落距离（原版把 fallDistance 压在 1 格以内），落地/落水/
// 细雪都会取消滑翔，且这些路径不结算滑翔撞击伤害。
func TestF46ElytraGlideFallImmunityAndLandingCancel(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	w := instance.testWorld()
	top := float64(floor + 1)

	glider := newGlideTestSession(t, instance, "F46ElytraImmune", 93, nil)
	glider.setPlayerPosition(40.5, top+20, 40.5, 0, 0)
	glider.elytraGliding.Store(true)
	glider.airborne.Store(true)
	glider.fallStartY = top + 20
	glider.updateFallState(w, 40.5, top+20, 40.5)
	if glider.fallStartY != top+20 {
		t.Fatalf("滑翔中下落起点 = %v, want %v", glider.fallStartY, top+20)
	}
	if glider.airborne.Load() {
		t.Fatal("滑翔中不应按普通腾空累计下落")
	}
	// 落地：取消滑翔但不结算摔落伤害。
	glider.updateFallState(w, 40.5, top, 40.5)
	if glider.elytraGliding.Load() {
		t.Fatal("落地后未取消滑翔")
	}
	if glider.airborne.Load() {
		t.Fatal("落地后仍处于腾空状态")
	}
	if health, _, _ := glider.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("滑翔落地后生命 = %v, want %v（滑翔免疫摔落）", health, maxPlayerHealth)
	}
	if glider.elytraRocketTicks != 0 {
		t.Fatalf("落地后烟花加速剩余 tick = %d, want 0", glider.elytraRocketTicks)
	}

	// 落水取消滑翔，且不结算撞击伤害。
	placeBlockAt(t, instance, 41, floor+1, 40, "minecraft:water")
	water := newGlideTestSession(t, instance, "F46ElytraWater", 94, nil)
	water.setPlayerPosition(41.5, top, 40.5, 0, 0)
	water.elytraGliding.Store(true)
	water.updateFallState(w, 41.5, top, 40.5)
	if water.elytraGliding.Load() {
		t.Fatal("落水后未取消滑翔")
	}
	if health, _, _ := water.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("落水后生命 = %v, want %v", health, maxPlayerHealth)
	}

	// 细雪取消滑翔（原版 canGlide 在细雪中返回 false）。
	placeBlockAt(t, instance, 40, floor+1, 42, "minecraft:powder_snow")
	snow := newGlideTestSession(t, instance, "F46ElytraSnow", 95, nil)
	snow.setPlayerPosition(40.5, top, 42.5, 0, 0)
	snow.elytraGliding.Store(true)
	snow.updateFallState(w, 40.5, top, 42.5)
	if snow.elytraGliding.Load() {
		t.Fatal("细雪中未取消滑翔")
	}
}

// TestF46ElytraStackedPlayerLandingAbsorbsFall 验证实体堆叠摔落减免：落到另一个
// 玩家（实体堆叠的任意一层）顶面时按原版实体碰撞处理，不再累计摔落并在该
// 高度重置下落起点，因此同样 20 格落差落到玩家头顶不掉血，直接落地仍掉 17 点。
func TestF46ElytraStackedPlayerLandingAbsorbsFall(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	w := instance.testWorld()
	top := float64(floor + 1)
	base := newOfflineTestSession(t, instance, "F46ElytraStackBase", 96, nil)
	base.setPlayerPosition(40.5, top, 40.5, 0, 0)
	upper := newOfflineTestSession(t, instance, "F46ElytraStackTop", 97, nil)
	upper.setPlayerPosition(40.5, top+20, 40.5, 0, 0)

	// 从 20 格高处落到下面玩家的头顶：不结算摔落伤害，并结束下落。
	headTop := playerBox(40.5, top, 40.5).MaxY
	upper.updateFallState(w, 40.5, top+20, 40.5)
	upper.updateFallState(w, 40.5, headTop, 40.5)
	if health, _, _ := upper.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("落在玩家头顶后生命 = %v, want %v", health, maxPlayerHealth)
	}
	if upper.airborne.Load() {
		t.Fatal("落在玩家头顶后仍处于下落状态")
	}

	// 同样的 20 格落差直接落到地面：摔落伤害仍然结算。
	upper.resetFallState()
	upper.updateFallState(w, 40.5, top+20, 40.5)
	upper.updateFallState(w, 40.5, top, 40.5)
	if health, _, _ := upper.healthStatus(); health != maxPlayerHealth-17 {
		t.Fatalf("普通落地后生命 = %v, want %v", health, maxPlayerHealth-17)
	}
}
