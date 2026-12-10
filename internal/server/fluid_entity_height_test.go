//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 玩家/生物的“是否在水中”判定与 fluidHeightForBox 一致：碰撞盒与流体顶面
// 相交（盒底低于水面）才算浸入，而不是“盒所在方块是水”。修复前
// feetInWater/mobBoxHasWater/environmentInBox 只看方块，导致悬在 1/9 高
// 流动水上方或站在水面顶面的实体被当作在水中（游泳姿态、水中减速、熄火）。

// fluidSurfaceTestServer 返回出生点附近干净的测试世界：石头地板在
// floorY-1，floorY 及以上为空气，便于放置指定高度的流体。
func fluidSurfaceTestServer(t *testing.T, name string) (*Server, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	baseX, floorY, baseZ := fluidBase(t, instance)
	return instance, instance.testWorld(), baseX, floorY, baseZ
}

// TestFeetInWaterUsesFluidSurfaceTop 校验玩家脚部判定按流体顶面：
// 1/9 高流动水上方的脚不算浸入；水面顶面上的脚不算浸入；水面之下的脚算。
func TestFeetInWaterUsesFluidSurfaceTop(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FeetSurface")
	x, z := float64(baseX)+0.5, float64(baseZ)+0.5

	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, thin) {
		t.Fatal("无法设置流动水")
	}
	// 水面 = floorY + 1/9；脚底 0.5 高于水面，不应算浸入。
	if feetInWater(w, x, float64(floorY)+0.5, z) {
		t.Fatal("悬在 1/9 高流动水上方的脚被误判为在水中")
	}
	// 脚底 0.05 低于水面，算浸入。
	if !feetInWater(w, x, float64(floorY)+0.05, z) {
		t.Fatal("浸在流动水中的脚未被判定为在水中")
	}

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法设置水源")
	}
	// 站在水面顶面（8/9）上：相交高度恰为 0，不算浸入。
	surfaceY := float64(floorY) + 8.0/9.0
	if feetInWater(w, x, surfaceY, z) {
		t.Fatal("站在水面顶面上的脚被误判为在水中")
	}
	// 脚在水面之下算浸入。
	if !feetInWater(w, x, float64(floorY)+0.5, z) {
		t.Fatal("浸在水源中的脚未被判定为在水中")
	}
}

// TestPlayerAboveShallowWaterKeepsLandMoveSpeed 校验水中减速（深海探索者的
// 接入点 waterSpeedFactorAt/acceptMove）按流体顶面判定：悬在 1/9 高流动水
// 上方仍按陆地速度接受位移，脚真正浸入后才套用水中缩放。
func TestPlayerAboveShallowWaterKeepsLandMoveSpeed(t *testing.T) {
	instance, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "ShallowMove")
	player := findSession(t, instance, "ShallowMove")

	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, thin) {
		t.Fatal("无法设置流动水")
	}
	x, z := float64(baseX)+0.5, float64(baseZ)+0.5
	now := time.Now()

	// 水面 = floorY + 1/9；脚底在 0.5，高于水面。
	player.setPlayerPosition(x, float64(floorY)+0.5, z, 0, 0)
	if factor, ok := player.waterSpeedFactorAt(x, float64(floorY)+0.5, z); ok || factor != 0 {
		t.Fatalf("浅水上方的 waterSpeedFactorAt = %v/%v, want 未命中", factor, ok)
	}
	if !player.acceptMove(x+6, float64(floorY)+0.5, z, now) {
		t.Fatal("悬在 1/9 高流动水上方的 6 格/tick 位移应按陆地速度接受")
	}

	// 脚底 0.05 低于水面：进入水中减速分支，6 格/tick 被拒。
	player.setPlayerPosition(x, float64(floorY)+0.05, z, 0, 0)
	if _, ok := player.waterSpeedFactorAt(x, float64(floorY)+0.05, z); !ok {
		t.Fatal("脚浸在流动水中时 waterSpeedFactorAt 未命中")
	}
	if player.acceptMove(x+6, float64(floorY)+0.05, z, now) {
		t.Fatal("脚浸在水中时 6 格/tick 位移应被水中速度拒绝")
	}
}

// TestPlayerOnWaterSurfaceDoesNotSwim 校验站在水面顶面不会进入游泳姿态：
// 修复前 feetInWater 看方块，水面顶面仍被当作水中而“全身浮起”。
func TestPlayerOnWaterSurfaceDoesNotSwim(t *testing.T) {
	instance, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "SurfacePose")
	player := findSession(t, instance, "SurfacePose")

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法设置水源")
	}
	x, z := float64(baseX)+0.5, float64(baseZ)+0.5

	player.setPlayerPosition(x, float64(floorY)+8.0/9.0, z, 0, 0)
	instance.refreshPlayerPose(player)
	if got := byte(player.poseState.Load() - 1); got != playerPoseStanding {
		t.Fatalf("站在水面顶面的姿态 = %d, want standing", got)
	}

	player.setPlayerPosition(x, float64(floorY)+0.5, z, 0, 0)
	instance.refreshPlayerPose(player)
	if got := byte(player.poseState.Load() - 1); got != playerPoseSwimming {
		t.Fatalf("浸入水中的姿态 = %d, want swimming", got)
	}
}

// TestMobBoxWaterUsesFluidSurfaceTop 校验生物碰撞盒的水判定同样按流体顶面：
// 1/9 高流动水上方与水面顶面上的生物盒不算在水中，浸入水面之下才算。
func TestMobBoxWaterUsesFluidSurfaceTop(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "MobSurface")
	x, z := float64(baseX)+0.5, float64(baseZ)+0.5

	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, thin) {
		t.Fatal("无法设置流动水")
	}
	if mobBoxHasWater(w, mobBox(x, float64(floorY)+0.5, z)) {
		t.Fatal("悬在 1/9 高流动水上方的生物盒被误判为在水中")
	}
	if !mobBoxHasWater(w, mobBox(x, float64(floorY)+0.05, z)) {
		t.Fatal("浸在流动水中的生物盒未被判定为在水中")
	}

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法设置水源")
	}
	if mobBoxHasWater(w, mobBox(x, float64(floorY)+8.0/9.0, z)) {
		t.Fatal("站在水面顶面的生物盒被误判为在水中")
	}
	if !mobBoxHasWater(w, mobBox(x, float64(floorY)+0.5, z)) {
		t.Fatal("浸在水源中的生物盒未被判定为在水中")
	}
}

// TestEnvironmentWaterUsesFluidSurfaceTop 校验环境盒的水判定（熄火/水流
// 推动的入口）按流体顶面：站在 1/9 高流动水上方或水面顶面时不熄火，
// 脚真正浸入后才算在水里。
func TestEnvironmentWaterUsesFluidSurfaceTop(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "EnvSurface")
	x, z := float64(baseX)+0.5, float64(baseZ)+0.5

	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, thin) {
		t.Fatal("无法设置流动水")
	}
	if environmentInBox(w, playerBox(x, float64(floorY)+0.5, z)).water {
		t.Fatal("悬在 1/9 高流动水上方的碰撞盒被误判为在水中")
	}
	if !environmentInBox(w, playerBox(x, float64(floorY)+0.05, z)).water {
		t.Fatal("浸在流动水中的碰撞盒未被判定为在水中")
	}

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法设置水源")
	}
	if environmentInBox(w, playerBox(x, float64(floorY)+8.0/9.0, z)).water {
		t.Fatal("站在水面顶面的碰撞盒被误判为在水中")
	}
	if !environmentInBox(w, playerBox(x, float64(floorY)+0.5, z)).water {
		t.Fatal("浸在水源中的碰撞盒未被判定为在水中")
	}
}
