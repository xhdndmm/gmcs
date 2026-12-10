//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/registry"
)

// movementSpeedMultiplierFor 构造一个只带指定 movement_speed 基础值的
// 会话乘数，便于对属性换算做表驱动断言。
func movementSpeedMultiplierFor(base float64) float64 {
	player := &session{}
	player.setAttributeBase(attrMovementSpeed, base)
	return player.movementSpeedMultiplier()
}

// TestMovementSpeedAttributeDefaultMultiplier 验证未设置属性时乘数保持 1：
// 默认基础值 0.1 与换算基准相同，接入属性不改变原有行为。
func TestMovementSpeedAttributeDefaultMultiplier(t *testing.T) {
	if got := (&session{}).movementSpeedMultiplier(); got != 1 {
		t.Fatalf("默认 movement_speed 乘数 = %v, want 1", got)
	}
}

// TestMovementSpeedAttributeBaseScaling 验证属性值相对默认 0.1 线性缩放：
// 0.2 -> 2 倍、0.05 -> 0.5 倍。
func TestMovementSpeedAttributeBaseScaling(t *testing.T) {
	for _, tc := range []struct{ base, want float64 }{
		{0.1, 1},
		{0.2, 2},
		{0.05, 0.5},
	} {
		if got := movementSpeedMultiplierFor(tc.base); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("movement_speed 基础值 %v 的乘数 = %v, want %v", tc.base, got, tc.want)
		}
	}
}

// TestMovementSpeedAttributeMultiplyBaseComposes 验证 +50% MULTIPLY_BASE
// 修饰符作用在属性值上：0.1 × (1 + 0.5) = 0.15 -> 1.5 倍。
func TestMovementSpeedAttributeMultiplyBaseComposes(t *testing.T) {
	player := &session{}
	if err := player.addAttributeModifier(attrMovementSpeed, attributeModifier{
		ID: "test_boost", Amount: 0.5, Operation: attributeMultiplyBase,
	}); err != nil {
		t.Fatal(err)
	}
	if got := player.movementSpeedMultiplier(); math.Abs(got-1.5) > 1e-9 {
		t.Fatalf("+50%% multiply_base 乘数 = %v, want 1.5", got)
	}
}

// TestMovementSpeedAttributeNonPositiveUsesFloor 验证 0 与负属性值不会让
// 乘数变成 0 或负数：直接使用 1% 下限（与效果叠加后的下限一致）。
func TestMovementSpeedAttributeNonPositiveUsesFloor(t *testing.T) {
	for _, base := range []float64{0, -1} {
		if got := movementSpeedMultiplierFor(base); math.Abs(got-0.01) > 1e-9 {
			t.Fatalf("movement_speed 基础值 %v 的乘数 = %v, want 0.01", base, got)
		}
	}
}

// TestMovementSpeedAttributeComposesWithEffectsAndSneak 验证属性乘数与
// 速度/缓慢效果、潜行速度按同一顺序叠乘。
func TestMovementSpeedAttributeComposesWithEffectsAndSneak(t *testing.T) {
	// 0.2 属性（2 倍）× 速度 II（1.4）= 2.8。
	sped := &session{}
	sped.setAttributeBase(attrMovementSpeed, 0.2)
	sped.applyEffect(registry.MobEffectSpeed, 200, 1, false)
	if got := sped.movementSpeedMultiplier(); math.Abs(got-2.8) > 1e-9 {
		t.Fatalf("0.2 属性 + 速度 II 乘数 = %v, want 2.8", got)
	}

	// 0.05 属性（0.5 倍）× 缓慢 IV（0.4）= 0.2。
	slowed := &session{}
	slowed.setAttributeBase(attrMovementSpeed, 0.05)
	slowed.applyEffect(registry.MobEffectSlowness, 200, 3, false)
	if got := slowed.movementSpeedMultiplier(); math.Abs(got-0.2) > 1e-9 {
		t.Fatalf("0.05 属性 + 缓慢 IV 乘数 = %v, want 0.2", got)
	}

	// 0.2 属性（2 倍）× 地面潜行（0.3）= 0.6；腾空时潜行速度不参与 = 2。
	sneaking := &session{}
	sneaking.setAttributeBase(attrMovementSpeed, 0.2)
	sneaking.sneaking = true
	if got := sneaking.movementSpeedMultiplier(); math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("0.2 属性 + 潜行乘数 = %v, want 0.6", got)
	}
	sneaking.airborne.Store(true)
	if got := sneaking.movementSpeedMultiplier(); math.Abs(got-2) > 1e-9 {
		t.Fatalf("0.2 属性 + 腾空潜行乘数 = %v, want 2", got)
	}
}

// TestMovementSpeedAttributeMoveBudget 验证 acceptMove 的逐 tick 速度预算
// 使用属性：默认 0.1 放行 10 格、0.2 放行 20 格、0 属性回落到 1% 下限。
func TestMovementSpeedAttributeMoveBudget(t *testing.T) {
	now := time.Now()
	move := func(base, distance float64) bool {
		player := &session{}
		player.setAttributeBase(attrMovementSpeed, base)
		player.setPlayerPosition(0, 64, 0, 0, 0)
		return player.acceptMove(distance, 64, 0, now)
	}
	if move(0.1, 10.5) {
		t.Fatal("默认属性下 10.5 格/tick 应超出预算（10 格）")
	}
	if !move(0.2, 15) {
		t.Fatal("0.2 属性下 15 格/tick 应在预算内（20 格）")
	}
	if move(0, 0.5) {
		t.Fatal("0 属性下 0.5 格/tick 应超出 1% 预算（0.1 格）")
	}
}
