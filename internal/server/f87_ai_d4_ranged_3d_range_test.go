//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/world"
)

// TestD4SnowGolemLlamaRangedUses3DDistance 验证雪傀儡/羊驼的 RangedAttackGoal
// 使用 3D 距离判定射程：水平在射程内但垂直超出 3D 射程时不发射，改为接近。
func TestD4SnowGolemLlamaRangedUses3DDistance(t *testing.T) {
	instance, _, _ := newExecuteTestServer(t)
	player := &session{server: instance, writer: &bytes.Buffer{}, name: "HighTarget", health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	// 雪傀儡水平距离 9 格（<=10），垂直高度 9 格 -> 3D ≈ 12.7 > 10。
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 9.5, y: 80, z: 0.5})
	m := &mob{ID: 1, Kind: mobSnowGolem, Dim: world.DimensionOverworld, X: 0.5, Y: 71, Z: 0.5}
	ctx := &aiContext{s: instance, m: m, w: instance.testWorld()}
	ctx.stats = mobStats{walkSpeed: 0.05, followRange: 16}
	attempted, moved := neutralRangedAttackGoalStep(ctx, player, 9.5, 80, 0.5, 9.0, &neutralRangedAttackSpec{
		maxRange: snowGolemRangedRange, interval: snowGolemRangedInterval,
		fallbackCooldown: snowGolemRangedInterval, typeID: 1, speed: 0.8, damage: 1,
	})
	if len(ctx.q.arrows) != 0 {
		t.Fatalf("3D 超射程仍发射了雪球: %d", len(ctx.q.arrows))
	}
	if !attempted {
		t.Fatalf("3D 超射程应尝试接近目标: attempted=%v moved=%v", attempted, moved)
	}
	// 拉近到同一水平/垂直附近后应正常射击。
	ctx.q.arrows = nil
	m.ShootCooldown = 0
	ctx2 := &aiContext{s: instance, m: m, w: instance.testWorld()}
	ctx2.stats = ctx.stats
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5.5, y: 71, z: 0.5})
	_, _ = neutralRangedAttackGoalStep(ctx2, player, 5.5, 71, 0.5, 5.0, &neutralRangedAttackSpec{
		maxRange: snowGolemRangedRange, interval: snowGolemRangedInterval,
		fallbackCooldown: snowGolemRangedInterval, typeID: 1, speed: 0.8, damage: 1,
	})
	if len(ctx2.q.arrows) != 1 {
		t.Fatalf("3D 射程内应发射 1 发雪球: %d", len(ctx2.q.arrows))
	}
}
