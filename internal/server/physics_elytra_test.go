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

// TestPhysicsElytraPitchAcceleration 验证俯仰加速的符号与单调性：
// 俯冲让垂直速度更负、水平速度更大；抬头让垂直速度增大、水平速度减小。
func TestPhysicsElytraPitchAcceleration(t *testing.T) {
	diveX, diveY, diveZ := elytraGlideStep(0, 0, 45)
	levelX, levelY, levelZ := elytraGlideStep(0, 0, 0)
	climbX, climbY, climbZ := elytraGlideStep(0, 0, -45)
	if !(diveY < levelY && levelY < climbY) {
		t.Fatalf("垂直速度未随俯仰单调变化: dive=%v level=%v climb=%v", diveY, levelY, climbY)
	}
	diveHorizontal := math.Hypot(diveX, diveZ)
	levelHorizontal := math.Hypot(levelX, levelZ)
	climbHorizontal := math.Hypot(climbX, climbZ)
	if !(diveHorizontal > levelHorizontal && levelHorizontal > climbHorizontal) {
		t.Fatalf("水平速度未随俯仰单调变化: dive=%v level=%v climb=%v",
			diveHorizontal, levelHorizontal, climbHorizontal)
	}
	if _, upY, _ := elytraGlideStep(0, 0, -90); upY <= 0 {
		t.Fatalf("垂直抬头应从静止产生上升趋势，got dy=%v", upY)
	}
	if _, flatY, _ := elytraGlideStep(0, 0, 0); flatY >= 0 {
		t.Fatalf("平飞应缓慢下降，got dy=%v", flatY)
	}
}

// TestPhysicsElytraYawDirection 验证水平位移方向由 yaw 决定，且同俯仰角下
// 各 yaw 的水平速率一致。
func TestPhysicsElytraYawDirection(t *testing.T) {
	const epsilon = 1e-9
	cases := []struct {
		name         string
		yaw          float32
		wantXNonZero bool
		wantXSign    float64
		wantZNonZero bool
		wantZSign    float64
	}{
		{name: "south", yaw: 0, wantZNonZero: true, wantZSign: 1},
		{name: "west", yaw: 90, wantXNonZero: true, wantXSign: -1},
		{name: "north", yaw: 180, wantZNonZero: true, wantZSign: -1},
		{name: "east", yaw: -90, wantXNonZero: true, wantXSign: 1},
	}
	baseSpeed := -1.0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dx, dy, dz := elytraGlideStep(0, tc.yaw, 20)
			if dy >= 0 {
				t.Fatalf("20° 俯冲应下降，got dy=%v", dy)
			}
			if tc.wantXNonZero {
				if dx*tc.wantXSign <= 0 {
					t.Fatalf("yaw=%v 的 dx 方向错误: %v", tc.yaw, dx)
				}
				if math.Abs(dz) > epsilon {
					t.Fatalf("yaw=%v 的 dz 应为 0，got %v", tc.yaw, dz)
				}
			} else {
				if dz*tc.wantZSign <= 0 {
					t.Fatalf("yaw=%v 的 dz 方向错误: %v", tc.yaw, dz)
				}
				if math.Abs(dx) > epsilon {
					t.Fatalf("yaw=%v 的 dx 应为 0，got %v", tc.yaw, dx)
				}
			}
			speed := math.Hypot(dx, dz)
			if baseSpeed < 0 {
				baseSpeed = speed
			} else if math.Abs(speed-baseSpeed) > epsilon {
				t.Fatalf("同俯仰角下水平速率不一致: %v vs %v", speed, baseSpeed)
			}
		})
	}
}

// TestPhysicsElytraSpeedCaps 验证长时间俯冲/抬头都不会无限加速：
// 垂直速度收敛到上限，异常输入速度也不能突破水平上限。
func TestPhysicsElytraSpeedCaps(t *testing.T) {
	vy := 0.0
	for i := 0; i < 200; i++ {
		_, dy, _ := elytraGlideStep(vy, 0, 90)
		if dy < -elytraMaxFall-1e-9 {
			t.Fatalf("俯冲垂直速度超过下限: %v", dy)
		}
		vy = dy
	}
	if math.Abs(vy+elytraMaxFall) > 1e-9 {
		t.Fatalf("俯冲垂直速度未收敛到 %v: %v", -elytraMaxFall, vy)
	}

	vy = 0
	for i := 0; i < 200; i++ {
		_, dy, _ := elytraGlideStep(vy, 0, -90)
		if dy > elytraMaxRise+1e-9 {
			t.Fatalf("抬头垂直速度超过上限: %v", dy)
		}
		if dy < 0 {
			t.Fatalf("垂直抬头不应继续下落: %v", dy)
		}
		vy = dy
	}
	if math.Abs(vy-elytraMaxRise) > 1e-9 {
		t.Fatalf("抬头垂直速度未收敛到 %v: %v", elytraMaxRise, vy)
	}

	for _, pitch := range []float32{-90, -45, 0, 45, 90} {
		dx, _, dz := elytraGlideStep(-100, 37, pitch)
		if speed := math.Hypot(dx, dz); speed > elytraMaxHorizontalSpeed+1e-9 {
			t.Fatalf("pitch=%v 水平速度超过上限: %v", pitch, speed)
		}
	}
}

// TestPhysicsElytraGlideAdvancesAlongLook 端到端验证 tickPlayerGravity 的
// 滑翔补算：俯冲沿视线前进并加速下落，抬头下落更少/上升，偏航决定水平方向。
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

	// runGlide 从同一位置/静止垂直速度开始，手动推进 tickPlayerGravity。
	// updateFallState 在滑翔时会清掉 airborne，这里每轮重新标记腾空以模拟
	// 客户端持续滑翔；服务器自身的 gliding 标志保持为 true。
	runGlide := func(yaw, pitch float32, ticks int) (x, y, z, vy float64) {
		player.setPlayerPosition(startX, startY, startZ, yaw, pitch)
		player.airborne.Store(true)
		player.elytraGliding.Store(true)
		player.physicsMu.Lock()
		player.verticalVelocity = 0
		player.lastPhysicsMove = time.Time{}
		player.physicsMu.Unlock()
		runTicks(instance, ticks)
		x, y, z, _, _ = player.playerPosition()
		player.physicsMu.Lock()
		vy = player.verticalVelocity
		player.physicsMu.Unlock()
		return x, y, z, vy
	}

	diveX, diveY, diveZ, diveVY := runGlide(0, 45, 3)
	if diveY >= startY-0.5 {
		t.Fatalf("俯冲未明显下降: start=%v y=%v", startY, diveY)
	}
	if diveZ <= startZ+0.5 {
		t.Fatalf("俯冲未沿视线(+Z)前进: start=%v z=%v", startZ, diveZ)
	}
	if math.Abs(diveX-startX) > 1e-9 {
		t.Fatalf("yaw=0 不应产生 X 位移: start=%v x=%v", startX, diveX)
	}
	if diveVY >= 0 {
		t.Fatalf("俯冲垂直速度应为负: %v", diveVY)
	}
	if diveVY < -elytraMaxFall-1e-9 {
		t.Fatalf("俯冲垂直速度超过上限: %v", diveVY)
	}

	_, climbY, climbZ, climbVY := runGlide(0, -45, 3)
	if climbY <= diveY {
		t.Fatalf("抬头应比俯冲下落更少/上升: diveY=%v climbY=%v", diveY, climbY)
	}
	if climbVY <= diveVY {
		t.Fatalf("抬头垂直速度应更大: dive=%v climb=%v", diveVY, climbVY)
	}
	if climbVY > elytraMaxRise+1e-9 {
		t.Fatalf("抬头垂直速度无限上升: %v", climbVY)
	}
	if climbZ-startZ >= diveZ-startZ {
		t.Fatalf("抬头水平前进应少于俯冲: dive=%v climb=%v",
			diveZ-startZ, climbZ-startZ)
	}

	westX, _, westZ, _ := runGlide(90, 0, 2)
	if westX >= startX-0.5 {
		t.Fatalf("yaw=90 应沿 -X 前进: start=%v x=%v", startX, westX)
	}
	if math.Abs(westZ-startZ) > 1e-6 {
		t.Fatalf("yaw=90 不应产生 Z 位移: start=%v z=%v", startZ, westZ)
	}
}
