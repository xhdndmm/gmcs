//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// TestPhysicsElytraLookVector 验证 yaw/pitch 到视线向量的换算约定：
// yaw=0 指向 +Z、yaw=90 指向 -X，pitch>0 向下看（与原版一致）。
func TestPhysicsElytraLookVector(t *testing.T) {
	const epsilon = 1e-9
	cases := []struct {
		name       string
		yaw, pitch float32
		wantX      float64
		wantY      float64
		wantZ      float64
	}{
		{name: "south", yaw: 0, pitch: 0, wantX: 0, wantY: 0, wantZ: 1},
		{name: "west", yaw: 90, pitch: 0, wantX: -1, wantY: 0, wantZ: 0},
		{name: "north", yaw: 180, pitch: 0, wantX: 0, wantY: 0, wantZ: -1},
		{name: "down30", yaw: 0, pitch: 30, wantX: 0, wantY: -0.5, wantZ: math.Cos(math.Pi / 6)},
		{name: "up30", yaw: 0, pitch: -30, wantX: 0, wantY: 0.5, wantZ: math.Cos(math.Pi / 6)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x, y, z := elytraLookVector(tc.yaw, tc.pitch)
			if math.Abs(x-tc.wantX) > epsilon || math.Abs(y-tc.wantY) > epsilon || math.Abs(z-tc.wantZ) > epsilon {
				t.Fatalf("look(%v,%v) = (%v,%v,%v), want (%v,%v,%v)",
					tc.yaw, tc.pitch, x, y, z, tc.wantX, tc.wantY, tc.wantZ)
			}
			if norm := math.Sqrt(x*x + y*y + z*z); math.Abs(norm-1) > epsilon {
				t.Fatalf("look(%v,%v) 不是单位向量: norm=%v", tc.yaw, tc.pitch, norm)
			}
		})
	}
}

// TestPhysicsElytraPitchAcceleration 验证原版俯仰项的方向与单调性（模型见
// player_physics.go 的 elytraFallFlyingStep）：从同样的“向前 1 格/tick”
// 滑翔速度出发，俯冲让垂直分量下降更快、水平速度更大，抬头把水平速度
// 换成上升；没有水平速度时抬头不产生升力（原版升力乘 horizSpeed）。
func TestPhysicsElytraPitchAcceleration(t *testing.T) {
	start := elytraVelocity{z: 1}
	dive := elytraFallFlyingStep(start, 0, 45, playerGravity)
	level := elytraFallFlyingStep(start, 0, 0, playerGravity)
	climb := elytraFallFlyingStep(start, 0, -45, playerGravity)
	if !(dive.y < level.y && level.y < climb.y) {
		t.Fatalf("垂直速度未随俯仰单调变化: dive=%v level=%v climb=%v", dive.y, level.y, climb.y)
	}
	if !(dive.z > level.z && level.z > climb.z) {
		t.Fatalf("水平速度未随俯仰单调变化: dive=%v level=%v climb=%v", dive.z, level.z, climb.z)
	}
	if climb.y <= 0 {
		t.Fatalf("有前进速度时抬头应上升，got dy=%v", climb.y)
	}
	if level.y >= 0 {
		t.Fatalf("平飞应缓慢下降，got dy=%v", level.y)
	}
	if still := elytraFallFlyingStep(elytraVelocity{}, 0, -45, playerGravity); still.y >= 0 {
		t.Fatalf("没有水平速度时抬头不应产生升力，got dy=%v", still.y)
	}
}

// TestPhysicsElytraYawDirection 验证水平速度方向由 yaw 决定：以沿视线方向的
// 前进速度起步时，一步迭代后水平分量仍沿该 yaw，另一轴无侧向泄漏，且同
// 俯仰角下各 yaw 的水平速率一致。
func TestPhysicsElytraYawDirection(t *testing.T) {
	const epsilon = 1e-12
	cases := []struct {
		name         string
		yaw          float32
		wantXSign    float64
		wantZSign    float64
		crossAxisIsX bool
	}{
		{name: "south", yaw: 0, wantZSign: 1, crossAxisIsX: true},
		{name: "west", yaw: 90, wantXSign: -1, crossAxisIsX: false},
		{name: "north", yaw: 180, wantZSign: -1, crossAxisIsX: true},
		{name: "east", yaw: -90, wantXSign: 1, crossAxisIsX: false},
	}
	baseSpeed := -1.0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookX, lookY, lookZ := elytraLookVector(tc.yaw, 20)
			step := elytraFallFlyingStep(elytraVelocity{
				x: lookX * 0.5, y: lookY * 0.5, z: lookZ * 0.5,
			}, tc.yaw, 20, playerGravity)
			if step.y >= 0 {
				t.Fatalf("20° 俯冲应下降，got dy=%v", step.y)
			}
			if tc.wantXSign != 0 && step.x*tc.wantXSign <= 0 {
				t.Fatalf("yaw=%v 的 dx 方向错误: %v", tc.yaw, step.x)
			}
			if tc.wantZSign != 0 && step.z*tc.wantZSign <= 0 {
				t.Fatalf("yaw=%v 的 dz 方向错误: %v", tc.yaw, step.z)
			}
			cross := step.z
			if tc.crossAxisIsX {
				cross = step.x
			}
			if math.Abs(cross) > epsilon {
				t.Fatalf("yaw=%v 出现侧向速度: dx=%v dz=%v", tc.yaw, step.x, step.z)
			}
			speed := math.Hypot(step.x, step.z)
			if baseSpeed < 0 {
				baseSpeed = speed
			} else if math.Abs(speed-baseSpeed) > 1e-9 {
				t.Fatalf("同俯仰角下水平速率不一致: %v vs %v", speed, baseSpeed)
			}
		})
	}
}

// TestPhysicsElytraSpeedCaps 验证长时间俯冲会收敛到原版终端速度附近
// （垂直终端速度 = gravity/(1-0.98) ≈ 3.92 格/tick），并且异常上报速度会被
// clampElytraVelocity 限制在 elytraMaxSpeed 内。
func TestPhysicsElytraSpeedCaps(t *testing.T) {
	velocity := elytraVelocity{}
	for i := 0; i < 400; i++ {
		velocity = elytraFallFlyingStep(velocity, 0, 89, playerGravity)
	}
	if velocity.y > -3.5 || velocity.y < -4.0 {
		t.Fatalf("俯冲垂直速度未收敛到原版终端速度区间 [-4.0,-3.5]: %v", velocity.y)
	}
	clamped := clampElytraVelocity(elytraVelocity{x: 100, y: -100, z: -0.5})
	if clamped.x != elytraMaxSpeed || clamped.y != -elytraMaxSpeed || clamped.z != -0.5 {
		t.Fatalf("速度上界未生效: %+v", clamped)
	}
}

// TestPhysicsElytraGlideAdvancesAlongLook 端到端验证 tickPlayerGravity 的
// 滑翔补算：沿视线方向前进并因俯冲加速、抬头把水平速度换成上升、偏航决定
// 水平方向。
func TestPhysicsElytraGlideAdvancesAlongLook(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "GlideLook")
	defer conn.Close()
	player := findSession(t, instance, "GlideLook")
	elytra, err := item.FromName("minecraft:elytra", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotChest, elytra)
	// 先发一个包让读循环刷新装备快照。
	sendPlayerInput(t, conn, 0)
	waitFor(t, func() bool { return player.wearingElytra() }, "装备快照未刷新")

	startX, _, startZ := instance.spawnPositionFor(world.DimensionOverworld)
	const startY = 100.0 // testGenerator 地形顶面为 64，100 是空气。

	// runGlide 从同一位置/给定初速度开始，手动推进 tickPlayerGravity。
	// updateFallState 在滑翔时会清掉 airborne，这里每轮重新标记腾空以模拟
	// 客户端持续滑翔；服务器自身的 gliding 标志保持为 true。
	runGlide := func(yaw, pitch float32, seed elytraVelocity, ticks int) (x, y, z float64, v elytraVelocity) {
		player.setPlayerPosition(startX, startY, startZ, yaw, pitch)
		player.airborne.Store(true)
		player.elytraGliding.Store(true)
		player.physicsMu.Lock()
		player.verticalVelocity = seed.y
		player.horizontalVelocityX = seed.x
		player.horizontalVelocityZ = seed.z
		player.elytraRocketTicks = 0
		player.lastPhysicsMove = time.Time{}
		player.physicsMu.Unlock()
		runTicks(instance, ticks)
		x, y, z, _, _ = player.playerPosition()
		player.physicsMu.Lock()
		v = elytraVelocity{
			x: player.horizontalVelocityX,
			y: player.verticalVelocity,
			z: player.horizontalVelocityZ,
		}
		player.physicsMu.Unlock()
		return x, y, z, v
	}

	const ticks = 10
	seed := elytraVelocity{z: 0.6}
	diveX, diveY, diveZ, diveV := runGlide(0, 45, seed, ticks)
	if diveY >= startY-1 {
		t.Fatalf("俯冲未明显下降: start=%v y=%v", startY, diveY)
	}
	if diveZ <= startZ+2 {
		t.Fatalf("俯冲未沿视线(+Z)前进: start=%v z=%v", startZ, diveZ)
	}
	if math.Abs(diveX-startX) > 1e-9 {
		t.Fatalf("yaw=0 不应产生 X 位移: start=%v x=%v", startX, diveX)
	}
	if diveV.y >= 0 {
		t.Fatalf("俯冲垂直速度应为负: %v", diveV.y)
	}
	if speed := math.Hypot(diveV.x, diveV.z); speed <= math.Hypot(seed.x, seed.z) {
		t.Fatalf("俯冲未积累水平速度: %v -> %v", math.Hypot(seed.x, seed.z), speed)
	}

	_, climbY, climbZ, climbV := runGlide(0, -45, seed, ticks)
	if climbY <= diveY {
		t.Fatalf("抬头应比俯冲下落更少/上升: diveY=%v climbY=%v", diveY, climbY)
	}
	if climbV.y <= diveV.y {
		t.Fatalf("抬头垂直速度应更大: dive=%v climb=%v", diveV.y, climbV.y)
	}
	if climbZ-startZ >= diveZ-startZ {
		t.Fatalf("抬头水平前进应少于俯冲: dive=%v climb=%v", diveZ-startZ, climbZ-startZ)
	}

	westX, _, westZ, _ := runGlide(90, 0, elytraVelocity{x: -0.6}, ticks)
	if westX >= startX-2 {
		t.Fatalf("yaw=90 应沿 -X 前进: start=%v x=%v", startX, westX)
	}
	if math.Abs(westZ-startZ) > 1e-6 {
		t.Fatalf("yaw=90 不应产生 Z 位移: start=%v z=%v", startZ, westZ)
	}
}
