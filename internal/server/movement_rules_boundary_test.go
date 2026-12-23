//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newMovementBoundaryPlayer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	player := &session{server: instance, name: name}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld})
	if _, err := instance.testWorld().Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	return instance, player
}

// TestMovementHoverRejectedAndExemptions 验证悬停式飞行在连续静默包后被
// 拒绝，而正常跳跃弧、水、蛛网、细雪、漂浮、缓降、鞘翅与骑乘等豁免不误伤。
func TestMovementHoverRejectedAndExemptions(t *testing.T) {
	instance, player := newMovementBoundaryPlayer(t, "Hover")
	w := instance.testWorld()
	x, y, z := 8.5, 100.0, 8.5
	player.setPlayerPosition(x, y, z, 0, 0)

	// 正常跳跃弧（含弧顶近零位移）全部接受。
	prevY := y
	for _, dy := range []float64{0.42, 0.7532, 1.001336, 1.166109, 1.249187, 1.252223} {
		if !player.acceptRise(w, x, prevY, x, y+dy, z) {
			t.Fatalf("正常跳跃弧 dy=%v 被拒绝", dy)
		}
		prevY = y + dy
	}
	player.setPlayerPosition(x, y+1.252223, z, 0, 0)
	// 持续同一高度悬停：第 hoverMaxTicks+1 次被拒绝。
	startY := y + 1.252223
	player.airHoverTicks = 0
	for i := 0; i < hoverMaxTicks; i++ {
		if !player.acceptRise(w, x, startY, x, startY, z) {
			t.Fatalf("悬停第 %d 次过早拒绝", i+1)
		}
	}
	if player.acceptRise(w, x, startY, x, startY, z) {
		t.Fatal("持续悬停超过上限仍被接受")
	}

	// 豁免：水、蛛网、细雪、漂浮、缓降、鞘翅都能持续停留而不触发悬停上限。
	reset := func() {
		player.airHoverTicks = 0
		player.airRise = 0
		player.slimeBounceRise = 0
	}
	assertHoverExempt := func(label string) {
		t.Helper()
		reset()
		for i := 0; i < hoverMaxTicks+5; i++ {
			if !player.acceptRise(w, x, startY, x, startY, z) {
				t.Fatalf("%s 悬停豁免被拒绝（第 %d 次）", label, i+1)
			}
		}
		reset()
	}
	// 水
	water := world.WaterBlock
	w.SetBlock(8, 101, 8, water)
	assertHoverExempt("水中")
	w.SetBlock(8, 101, 8, world.AirBlock)
	// 蛛网
	cobweb := registry.BlockStateIDs["minecraft:cobweb"]
	w.SetBlock(8, 101, 8, cobweb)
	assertHoverExempt("蛛网")
	w.SetBlock(8, 101, 8, world.AirBlock)
	// 细雪
	powder := registry.BlockStateIDs["minecraft:powder_snow"]
	w.SetBlock(8, 101, 8, powder)
	assertHoverExempt("细雪")
	w.SetBlock(8, 101, 8, world.AirBlock)
	// 漂浮
	player.applyEffect(registry.MobEffectLevitation, 200, 0, false)
	assertHoverExempt("漂浮")
	player.clearEffects()
	// 缓降
	player.applyEffect(registry.MobEffectSlowFalling, 200, 0, false)
	assertHoverExempt("缓降")
	player.clearEffects()
	// 鞘翅
	player.elytraGliding.Store(true)
	assertHoverExempt("鞘翅")
	player.elytraGliding.Store(false)
	// 骑乘（handleMove 直接忽略位置包）：mountedVehicle 非 0 时 acceptMove
	// 也有豁免，不会因骑乘发包被加速/悬停校验误伤。
	player.mountedVehicle.Store(12345)
	if !player.acceptMove(x+2, startY, z, time.Now()) {
		t.Fatal("骑乘状态移动不应被加速校验拒绝")
	}
	player.mountedVehicle.Store(0)
}

// TestMovementContinuousAccelerationAccumulates 验证小幅连续超速会累计并
// 在超过预算后拒绝，而正常步行/疾跑被接受。
func TestMovementContinuousAccelerationAccumulates(t *testing.T) {
	_, player := newMovementBoundaryPlayer(t, "Accel")
	now := time.Now()
	player.setPlayerPosition(0, 64, 0, 0, 0)
	player.lastMoveTime = now

	// 正常步行 0.2/tick 与疾跑 0.28/tick 连续 30 tick 均接受。
	for i := 1; i <= 30; i++ {
		at := now.Add(time.Duration(i) * 50 * time.Millisecond)
		if !player.acceptMove(float64(i)*0.2, 64, 0, at) {
			t.Fatalf("正常步行第 %d tick 被拒绝", i)
		}
		player.setPlayerPosition(float64(i)*0.2, 64, 0, 0, 0)
		player.lastMoveTime = at
	}
	player.setPlayerPosition(0, 64, 0, 0, 0)
	player.lastMoveTime = now
	player.moveSpeedStreak, player.moveExcessBudget = 0, 0
	player.sprinting = true
	for i := 1; i <= 30; i++ {
		at := now.Add(time.Duration(i) * 50 * time.Millisecond)
		if !player.acceptMove(float64(i)*0.28, 64, 0, at) {
			t.Fatalf("正常疾跑第 %d tick 被拒绝", i)
		}
		player.setPlayerPosition(float64(i)*0.28, 64, 0, 0, 0)
		player.lastMoveTime = at
	}

	// 连续小幅加速（每 tick +0.1，0.5→1.5）必须最终被拒绝。
	player.setPlayerPosition(0, 64, 0, 0, 0)
	player.lastMoveTime = now
	player.sprinting = false
	player.moveSpeedStreak, player.moveExcessBudget = 0, 0
	rejected := false
	x := 0.0
	for i := 1; i <= 15; i++ {
		speed := 0.4 + 0.1*float64(i)
		at := now.Add(time.Duration(i) * 50 * time.Millisecond)
		if !player.acceptMove(x+speed, 64, 0, at) {
			rejected = true
			break
		}
		x += speed
		player.setPlayerPosition(x, 64, 0, 0, 0)
		player.lastMoveTime = at
	}
	if !rejected {
		t.Fatal("连续小幅加速未被累计校验拒绝")
	}
}

// TestMovementUsingItemSlowdown 验证拉弓/使用物品时移动速度乘 20%：
// movementSpeedMultiplier 反映该倍率，原本可接受的速度在使用物品期间被拒。
func TestMovementUsingItemSlowdown(t *testing.T) {
	_, player := newMovementBoundaryPlayer(t, "BowMove")
	base := player.movementSpeedMultiplier()
	player.bowCharging = true
	got := player.movementSpeedMultiplier()
	if math.Abs(got-base*playerUsingItemSpeedMultiplier) > 1e-9 {
		t.Fatalf("拉弓移动倍率 = %v, want %v", got, base*0.2)
	}
	player.bowCharging = false
	now := time.Now()
	player.setPlayerPosition(0, 64, 0, 0, 0)
	player.lastMoveTime = now
	// 无拉弓时 3 格单包在旧上限内接受；拉弓后 allowed=10*0.2=2，3 格被拒。
	if !player.acceptMove(3, 64, 0, now.Add(50*time.Millisecond)) {
		t.Fatal("未拉弓时 3 格移动不应被拒绝")
	}
	player.setPlayerPosition(0, 64, 0, 0, 0)
	player.lastMoveTime = now
	player.bowCharging = true
	if player.acceptMove(3, 64, 0, now.Add(50*time.Millisecond)) {
		t.Fatal("拉弓期间 3 格移动应被速度限制拒绝")
	}
	player.bowCharging = false

	// 进食/格挡/望远镜/刷子/收纳袋/弩/三叉戟等使用物品状态同样减速。
	// 逐个通过公开状态字段/方法验证倍率。
	player.useMu.Lock()
	player.eating = true
	player.useMu.Unlock()
	if mul := player.movementSpeedMultiplier(); math.Abs(mul-base*0.2) > 1e-9 {
		t.Fatalf("进食移动倍率 = %v, want %v", mul, base*0.2)
	}
	player.useMu.Lock()
	player.eating = false
	player.useMu.Unlock()
	player.blocking.Store(true)
	if mul := player.movementSpeedMultiplier(); math.Abs(mul-base*0.2) > 1e-9 {
		t.Fatalf("盾牌格挡移动倍率 = %v, want %v", mul, base*0.2)
	}
	player.blocking.Store(false)
}
