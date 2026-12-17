//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f47 批次补全的 AI 残差测试：
//   - 女巫自饮/远程虚弱随机数使用原版 nextFloat 语义（24-bit）；
//   - 蜜蜂/鹦鹉/蝙蝠飞行遵守方块碰撞，卡角时单轴步进；
//   - 野生/非坐下鹦鹉与清醒蝙蝠有三维空中游荡，不再原地只转朝向。

// TestF47AIWitchSelfPotionUsesFloatRoll 验证自饮药水的四次随机判定使用
// [0,1) 浮点 random.nextFloat()：找到一组前三次未命中阈值、第四次 <0.5 的
// 随机种子，女巫应选择迅捷药水。
func TestF47AIWitchSelfPotionUsesFloatRoll(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	var seed uint64
	found := false
	for candidate := uint64(0); candidate < 50000; candidate++ {
		instance.randState.Store(candidate)
		r1 := instance.nextRandomFloat24()
		r2 := instance.nextRandomFloat24()
		r3 := instance.nextRandomFloat24()
		r4 := instance.nextRandomFloat24()
		if r1 >= 0.15 && r2 >= 0.15 && r3 >= 0.05 && r4 < 0.5 {
			seed, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatal("未找到符合条件的随机种子")
	}
	m := &mob{
		ID: 1, Kind: mobWitch, Dim: world.DimensionOverworld,
		X: 8.5, Y: 80, Z: 8.5, Health: mobKinds[mobWitch].health,
	}
	instance.randState.Store(seed)
	instance.entityMu.Lock()
	got := instance.witchSelfPotionChoiceLocked(m, nil, 200)
	after := instance.randState.Load()
	instance.entityMu.Unlock()
	if got != registry.PotionSwiftness+1 {
		t.Fatalf("自饮药水 = %d, want 迅捷 %d", got, registry.PotionSwiftness+1)
	}
	// 四次 nextRandom 调用后 randState 应到达同一个确定状态。
	instance.randState.Store(seed)
	for i := 0; i < 4; i++ {
		instance.nextRandomFloat24()
	}
	if want := instance.randState.Load(); after != want {
		t.Fatalf("自饮判定消耗的随机次数不符: randState=%d want=%d", after, want)
	}
}

// TestF47AIWitchWeaknessFloatBoundary 验证远程虚弱判定使用 nextFloat()<0.25
// 的浮点边界，而不是等价但粒度不同的 nextInt(100)<25。
func TestF47AIWitchWeaknessFloatBoundary(t *testing.T) {
	target := aiWitchAttackTarget{health: 7, distance: 3}
	if got := aiWitchAttackPotion(target, 0.2499); got != aiWitchPotionWeakness {
		t.Fatalf("roll=0.2499 药水 = %d, want 虚弱 %d", got, aiWitchPotionWeakness)
	}
	if got := aiWitchAttackPotion(target, 0.25); got != registryPotionHarming {
		t.Fatalf("roll=0.25 药水 = %d, want 伤害 %d", got, registryPotionHarming)
	}
}

// f47ClearFlightArea 在 (cx, cz) 周围铺石地面并把上方 height 格清成空气。
func f47ClearFlightArea(t *testing.T, instance *Server, cx, cz, radius, height int) int {
	t.Helper()
	w := instance.testWorld()
	groundY := int(math.Floor(float64(w.SurfaceY(cx, cz)) + 1))
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if !w.SetBlock(cx+dx, groundY-1, cz+dz, world.StoneBlock) {
				t.Fatalf("铺设地面失败: (%d,%d)", cx+dx, cz+dz)
			}
			for dy := 0; dy <= height; dy++ {
				if !w.SetBlock(cx+dx, groundY+dy, cz+dz, world.AirBlock) {
					t.Fatalf("清空空气失败: (%d,%d,%d)", cx+dx, groundY+dy, cz+dz)
				}
			}
		}
	}
	return groundY
}

// TestF47AIFlyingMobFlightAvoidsWall 验证蜜蜂、鹦鹉、蝙蝠使用带碰撞校验的
// 三维空中路径时不会穿墙：即使直线目标在墙后，逐 tick 飞行也不进入实心方块。
func TestF47AIFlyingMobFlightAvoidsWall(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind mobKind
	}{
		{"蜜蜂", mobBee},
		{"鹦鹉", mobParrot},
		{"蝙蝠", mobBat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			if !instance.mobsEnabled {
				t.Skip("生物系统未启用")
			}
			groundY := f47ClearFlightArea(t, instance, 8, 8, 10, 6)
			w := instance.testWorld()
			// 在 x=10 处立一道 4 格高、横跨 z=4..12 的墙；目标在墙后 x=14。
			for z := 4; z <= 12; z++ {
				for dy := 0; dy < 4; dy++ {
					if !w.SetBlock(10, groundY+dy, z, world.StoneBlock) {
						t.Fatalf("放置墙体失败 (%d,%d)", groundY+dy, z)
					}
				}
			}
			feetY := float64(groundY + 1)
			m := instance.addMob(world.DimensionOverworld, tc.kind, 8.5, feetY, 8.5)
			if m == nil {
				t.Fatalf("生成 %s 失败", tc.name)
			}
			instance.entityMu.Lock()
			m.NoAI = false
			m.Sitting = false
			m.Passenger = nil
			if tc.kind == mobBee {
				m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ = 14.5, feetY, 8.5
				m.BeeCooldown = 0
			} else {
				m.WanderX, m.WanderY, m.WanderZ = 14.5, feetY, 8.5
				m.WanderTicks = 100
			}
			startX, startZ := m.X, m.Z
			moved := false
			instance.entityMu.Unlock()
			for i := 0; i < 80; i++ {
				instance.entityMu.Lock()
				var ok bool
				if tc.kind == mobBee {
					ok = instance.tickBee(w, m)
				} else {
					ok = instance.tickFlyingMobWander(w, m, mobKinds[tc.kind].walkSpeed)
				}
				x, y, z := m.X, m.Y, m.Z
				instance.entityMu.Unlock()
				if ok {
					moved = true
				}
				if !instance.mobFlyingNodeClear(w, int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)), tc.kind) {
					t.Fatalf("%s 第 %d tick 飞入实心方块: (%.2f, %.2f, %.2f)", tc.name, i, x, y, z)
				}
			}
			if !moved || (math.Abs(m.X-startX) < 0.1 && math.Abs(m.Z-startZ) < 0.1) {
				t.Fatalf("%s 在 80 tick 内没有产生受碰撞约束的位移", tc.name)
			}
		})
	}
}

// TestF47AISittingParrotAndRestingBatStayStill 验证坐下的鹦鹉与倒挂的蝙蝠
// 不会进入空中游荡逻辑。
func TestF47AISittingParrotAndRestingBatStayStill(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := f47ClearFlightArea(t, instance, 8, 8, 6, 4)
	w := instance.testWorld()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, 8.5, float64(groundY+2), 8.5)
	bat := instance.addMob(world.DimensionOverworld, mobBat, 9.5, float64(groundY+2), 8.5)
	if parrot == nil || bat == nil {
		t.Fatal("生成鹦鹉/蝙蝠失败")
	}
	instance.entityMu.Lock()
	parrot.Sitting = true
	bat.BatResting = true
	px, py, pz := parrot.X, parrot.Y, parrot.Z
	bx, by, bz := bat.X, bat.Y, bat.Z
	parrotMoved := instance.tickFlyingMobWander(w, parrot, mobKinds[mobParrot].walkSpeed)
	batMoved := instance.tickFlyingMobWander(w, bat, mobKinds[mobBat].walkSpeed)
	parrotSame := parrot.X == px && parrot.Y == py && parrot.Z == pz
	batSame := bat.X == bx && bat.Y == by && bat.Z == bz
	instance.entityMu.Unlock()
	if parrotMoved || !parrotSame {
		t.Fatal("坐下的鹦鹉不应游荡")
	}
	if batMoved || !batSame {
		t.Fatal("倒挂的蝙蝠不应游荡")
	}
}

// TestF47AIFlyingPathVerticalStep 验证三维路径节点位于正上方/正下方
// （dx=dz=0）时仍能沿 Y 轴推进，而不是因为水平分量为 0 卡住并反复重算路径。
func TestF47AIFlyingPathVerticalStep(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := f47ClearFlightArea(t, instance, 8, 8, 4, 5)
	w := instance.testWorld()
	m := instance.addMob(world.DimensionOverworld, mobPhantom, 8.5, float64(groundY+1), 8.5)
	if m == nil {
		t.Fatal("生成幻翼失败")
	}
	instance.entityMu.Lock()
	m.Path = []world.PathNode{{X: 8, Y: groundY + 3, Z: 8}}
	m.PathStep = 0
	m.Path3D = true
	beforeY := m.Y
	moved := instance.followFlyingPath(w, m, 0.1)
	afterY := m.Y
	instance.entityMu.Unlock()
	if !moved || afterY <= beforeY {
		t.Fatalf("垂直路径未推进 Y: moved=%v Y %.3f -> %.3f", moved, beforeY, afterY)
	}
}
