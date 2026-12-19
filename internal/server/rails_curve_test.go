//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestF26RailCurveInterpolationArc 验证弯轨使用半径 0.5 的四分之一圆弧
// 插值：进入边中点出发的矿车落点严格在圆弧上、速度方向为切线、速率不变，
// 并且方向由进入边决定（反向进入会沿原方向退出圆弧）。
func TestF26RailCurveInterpolationArc(t *testing.T) {
	const baseY = 64
	const blockX, blockZ = 10, 10
	// south_east 圆心在方块东南角 (11, 11)，圆弧从南边中点 (10.5,11)
	// 到东边中点 (11,10.5)。
	rail := railInfo{baseY: baseY, shape: "south_east"}
	v := &vehicle{
		Kind: vehicleMinecart, X: blockX + 0.5, Y: baseY + minecartRailHeight, Z: blockZ + 0.999,
		VelX: 0, VelZ: -0.2, // 从南边进入，向 -Z（北）行进
	}
	applyRailVelocity(v, rail)
	const radius = 0.5
	dx, dz := v.X-11, v.Z-11
	r := math.Hypot(dx, dz)
	if math.Abs(r-radius) > 0.002 {
		t.Fatalf("弯轨落点半径 = %v, want %v（落点 %v,%v）", r, radius, v.X, v.Z)
	}
	// 沿圆弧从南边到东边扫过 Δθ=2×0.2=0.4。
	theta0 := math.Atan2(blockZ+0.999-11, blockX+0.5-11)
	wantTheta := theta0 + 0.4
	wantX := 11 + radius*math.Cos(wantTheta)
	wantZ := 11 + radius*math.Sin(wantTheta)
	if math.Abs(v.X-wantX) > 1e-9 || math.Abs(v.Z-wantZ) > 1e-9 {
		t.Fatalf("弯轨落点 = (%v,%v), want (%v,%v)", v.X, v.Z, wantX, wantZ)
	}
	speed := math.Hypot(v.VelX, v.VelZ)
	if math.Abs(speed-0.2) > 1e-9 {
		t.Fatalf("弯轨速率 = %v, want 0.2", speed)
	}
	// 切线沿 θ 增大方向：(-sinθ, cosθ)。
	wantVX, wantVZ := -math.Sin(wantTheta)*0.2, math.Cos(wantTheta)*0.2
	if math.Abs(v.VelX-wantVX) > 1e-9 || math.Abs(v.VelZ-wantVZ) > 1e-9 {
		t.Fatalf("弯轨切线速度 = (%v,%v), want (%v,%v)", v.VelX, v.VelZ, wantVX, wantVZ)
	}

	// 从东边中点向西进入（-X）：应从圆弧另一端进入，最终转向南边 +Z。
	v = &vehicle{
		Kind: vehicleMinecart, X: 10.999, Y: baseY + minecartRailHeight, Z: blockZ + 0.5,
		VelX: -0.2, VelZ: 0,
	}
	applyRailVelocity(v, rail)
	dx, dz = v.X-11, v.Z-11
	if math.Abs(math.Hypot(dx, dz)-radius) > 0.002 {
		t.Fatalf("反向进入弯轨落点不在圆弧上: %v,%v", v.X, v.Z)
	}
	// 行进方向是 θ 减小：切线 = -(-sinθ, cosθ)，在南侧应有 +Z 分量。
	if v.VelZ <= 0 {
		t.Fatalf("从东边向西进入弯轨后应转向南（+Z），got vx=%v vz=%v", v.VelX, v.VelZ)
	}
	if math.Abs(math.Hypot(v.VelX, v.VelZ)-0.2) > 1e-9 {
		t.Fatalf("反向进入弯轨速率 = %v, want 0.2", math.Hypot(v.VelX, v.VelZ))
	}

	// 相反方向（从南边向南退出）不应对已经在端点向外的矿车做 90° 转向。
	v = &vehicle{
		Kind: vehicleMinecart, X: blockX + 0.5, Y: baseY + minecartRailHeight, Z: blockZ + 0.999,
		VelX: 0, VelZ: 0.2,
	}
	applyRailVelocity(v, rail)
	if math.Abs(v.VelX) > 1e-9 || v.VelZ <= 0 {
		t.Fatalf("向南离开弯轨端点的矿车被错误转向: vx=%v vz=%v", v.VelX, v.VelZ)
	}
}

// TestF26RailCurveAllShapes 验证四种弯轨在相同进入方向下都能保持速率并
// 产生沿圆弧切线方向的合法速度（无零速度/对角线漂移）。
func TestF26RailCurveAllShapes(t *testing.T) {
	cases := []struct {
		shape string
		// start 是相对方块（0..1）位于圆弧起点（Z 边中点）的位置与向内的速度。
		startX, startZ float64
		velX, velZ     float64
	}{
		{"south_east", 0.5, 0.999, 0, -0.1},
		{"north_east", 0.5, 0.001, 0, 0.1},
		{"south_west", 0.5, 0.999, 0, -0.1},
		{"north_west", 0.5, 0.001, 0, 0.1},
	}
	for _, tc := range cases {
		t.Run(tc.shape, func(t *testing.T) {
			v := &vehicle{
				Kind: vehicleMinecart, X: 5 + tc.startX, Y: 64 + minecartRailHeight, Z: 5 + tc.startZ,
				VelX: tc.velX, VelZ: tc.velZ,
			}
			applyRailVelocity(v, railInfo{baseY: 64, shape: tc.shape})
			speed := math.Hypot(v.VelX, v.VelZ)
			if math.Abs(speed-0.1) > 1e-9 {
				t.Fatalf("%s 速率变化: %v, want 0.1", tc.shape, speed)
			}
			if v.VelX == 0 && v.VelZ == 0 {
				t.Fatalf("%s 速度归零", tc.shape)
			}
			// 落点必须在半径 0.5 的圆弧上。
			zs, xs, _ := railCurveAxes(tc.shape)
			cx, cz := 5.0, 5.0
			if xs > 0 {
				cx = 6
			}
			if zs > 0 {
				cz = 6
			}
			if r := math.Hypot(v.X-cx, v.Z-cz); math.Abs(r-0.5) > 0.002 {
				t.Fatalf("%s 落点半径 = %v, want 0.5", tc.shape, r)
			}
		})
	}
}

// TestF26RailCrossPriority 验证四向交叉道优先保持南北直轨（原版
// RailBlock.getRailShape 的直轨优先语义），不会退化成弯轨。
func TestF26RailCrossPriority(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "RailCross")
	defer conn.Close()
	w := instance.testWorld()
	x, y, z := 20, 80, 20
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 0; dy <= 1; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	for _, p := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		if !w.SetBlock(x+p[0], y, z+p[1], railTestState(t, "north_south")) {
			t.Fatalf("设置交叉铁轨失败 %v", p)
		}
	}
	if got := desiredRailShape(w, x, y, z); got != "north_south" {
		t.Fatalf("四向交叉 shape=%q, want north_south", got)
	}
	// 仅东西向：east_west。
	w.SetBlock(x, y, z-1, world.AirBlock)
	w.SetBlock(x, y, z+1, world.AirBlock)
	if got := desiredRailShape(w, x, y, z); got != "east_west" {
		t.Fatalf("东西直轨 shape=%q, want east_west", got)
	}
}
