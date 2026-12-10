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

// 滴水石锥石笋尖摔落伤害的回归测试。
//
// 原版行为（1.21.11 PointedDripstoneBlock.fallOn，反编译类 efq）：
//   - 只有 vertical_direction=up 且 thickness=tip 的 pointed_dripstone 走
//     causeFallDamage(fallDistance + 2.5, 2.0F, stalagmite)；
//   - LivingEntity.calculateFallDamage 为
//     floor((fallDistance + 1e-6 - safeFallDistance) × multiplier)，玩家
//     safeFallDistance=3.0，因此石笋尖从 1 格完整落差开始受伤，普通方块是 3 格；
//   - 朝下的滴水石锥与其他 thickness 走 super.fallOn 的普通摔落。
//
// gmcs 的方块形状表把 pointed_dripstone 当无碰撞装饰方块，所以石笋尖在
// SurfaceBelow 中不可见；updateFallState 用原版 SHAPE_TIP_UP 顶面（11/16）
// 作为虚拟支撑面，测试也按这个高度构造落点。

// resetPointedDripstoneTestHealth 把玩家生命恢复到满值并清除受伤无敌帧，
// 避免连续落地断言互相抑制。
func resetPointedDripstoneTestHealth(player *session) {
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.dead.Store(false)
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()
}

// pointedDripstoneLandingDamage 把玩家脚底所在方块 (x, blockY, z) 设为 state，
// 让玩家从落点上方 drop 格落下，返回本次落地实际扣除的生命值。石笋尖按
// 原版 SHAPE_TIP_UP 顶面（blockY+11/16）落地；其他方块落到 blockY 顶面
// （下方支撑面的顶面）。
func pointedDripstoneLandingDamage(t *testing.T, instance *Server, player *session, x, z float64, blockY int, drop float64, state uint16) float32 {
	t.Helper()
	w := instance.testWorld()
	if !w.SetBlock(int(math.Floor(x)), blockY, int(math.Floor(z)), state) {
		t.Fatal("无法设置落点方块")
	}
	landY := float64(blockY)
	if isStalagmiteTip(state) {
		landY += stalagmiteTipHeight
	}
	resetPointedDripstoneTestHealth(player)
	player.resetFallState()
	startY := landY + drop
	player.setPlayerPosition(x, startY, z, 0, 0)
	player.updateFallState(w, x, startY, z)
	player.setPlayerPosition(x, landY, z, 0, 0)
	player.updateFallState(w, x, landY, z)
	health, _, _ := player.healthStatus()
	return maxPlayerHealth - health
}

// TestPointedDripstoneStalagmiteFallDamage 验证玩家落在石笋尖上时按原版
// 加成公式结算摔落伤害，其他滴水石锥状态与普通地面不受影响。
func TestPointedDripstoneStalagmiteFallDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "StalagmiteFall")
	defer conn.Close()
	player := findSession(t, instance, "StalagmiteFall")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	processBarrier(t, conn)

	// 出生点地面方块在 surfaceY，玩家的脚底方块是地面上方一格的 blockY。
	surfaceY := int(math.Floor(y)) - 1
	blockY := surfaceY + 1
	airState, ok := registry.BlockStateIDs["minecraft:air"]
	if !ok {
		t.Fatal("缺少 minecraft:air 状态")
	}
	tipUp := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, false)
	tipDown := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	// thickness 枚举序号：0=tip_merge、1=tip、2=frustum、3=middle、4=base。
	const dripstoneThicknessBase = 4
	baseUp := dripstoneStateForTest(t, dripstoneThicknessBase, false, false)
	land := func(drop float64, state uint16) float32 {
		return pointedDripstoneLandingDamage(t, instance, player, x, z, blockY, drop, state)
	}

	t.Run("石笋尖按原版加成结算", func(t *testing.T) {
		// floor((5 + 2.5 + 1e-6 - 3.0) × 2.0) = 9；同样 5 格的普通地面只有 2 点。
		if damage := land(5, tipUp); damage != 9 {
			t.Fatalf("石笋尖 5 格落下伤害 = %v, want 9", damage)
		}
	})

	t.Run("朝下的滴水石锥不加成", func(t *testing.T) {
		if damage := land(5, tipDown); damage != 2 {
			t.Fatalf("朝下滴水石锥 5 格落下伤害 = %v, want 2（普通摔落）", damage)
		}
	})

	t.Run("非tip厚度的滴水石锥不加成", func(t *testing.T) {
		if damage := land(5, baseUp); damage != 2 {
			t.Fatalf("base 厚度滴水石锥 5 格落下伤害 = %v, want 2（普通摔落）", damage)
		}
	})

	t.Run("石笋尖1格落差阈值", func(t *testing.T) {
		// floor((0.75 + 2.5 + 1e-6 - 3.0) × 2.0) = floor(0.500002) = 0。
		if damage := land(0.75, tipUp); damage != 0 {
			t.Fatalf("石笋尖 0.75 格落下伤害 = %v, want 0", damage)
		}
		// floor((1 + 2.5 + 1e-6 - 3.0) × 2.0) = floor(1.000002) = 1。
		if damage := land(1, tipUp); damage != 1 {
			t.Fatalf("石笋尖 1 格落下伤害 = %v, want 1", damage)
		}
	})

	t.Run("未落在石笋尖上按普通摔落结算", func(t *testing.T) {
		if damage := land(5, airState); damage != 2 {
			t.Fatalf("落在普通地面 5 格伤害 = %v, want 2", damage)
		}
	})
}
