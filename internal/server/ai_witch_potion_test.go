//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// aiWitchRequireAttackPotion 断言女巫远程攻击药水选择结果，避免每个用例
// 重复样板。
func aiWitchRequireAttackPotion(t *testing.T, target aiWitchAttackTarget, weaknessRoll int, want int32) {
	t.Helper()
	if got := aiWitchAttackPotion(target, weaknessRoll); got != want {
		t.Fatalf("aiWitchAttackPotion(%+v, roll=%d) = %d, want %d", target, weaknessRoll, got, want)
	}
}

// TestAIWitchAttackPotionNoEffectsHarming 验证目标无效果且生命低于 8 时
// 回落到伤害药水（原版 performRangedAttack 的默认 dns.A）。
func TestAIWitchAttackPotionNoEffectsHarming(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 6, distance: 6}, 100, registryPotionHarming)
}

// TestAIWitchAttackPotionPoisonForHealthyTarget 验证生命 >=8 且未中毒时选择
// 中毒药水（dns.C）。
func TestAIWitchAttackPotionPoisonForHealthyTarget(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 8, distance: 6}, 100, aiWitchPotionPoison)
}

// TestAIWitchAttackPotionLowHealthHarming 验证生命低于 8 时不再选择中毒，
// 中距离且无其它分支条件时回落到伤害药水。
func TestAIWitchAttackPotionLowHealthHarming(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7.99, distance: 6}, 100, registryPotionHarming)
}

// TestAIWitchAttackPotionPoisonAlreadyApplied 验证已中毒的目标不会重复中毒，
// 中距离下回落到伤害药水。
func TestAIWitchAttackPotionPoisonAlreadyApplied(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{
		health: 12, distance: 6, hasPoison: true,
	}, 100, registryPotionHarming)
}

// TestAIWitchAttackPotionSlownessAtRange 验证水平距离 >=8 且目标未缓慢时
// 优先选择缓慢药水（dns.q），包括现有射程上限 10 格。
func TestAIWitchAttackPotionSlownessAtRange(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 6, distance: 8}, 100, aiWitchPotionSlowness)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 12, distance: 10}, 100, aiWitchPotionSlowness)
}

// TestAIWitchAttackPotionSlownessAlreadyApplied 验证已缓慢的目标在远距离
// 不再重复选择缓慢；生命 >=8 时继续走中毒分支。
func TestAIWitchAttackPotionSlownessAlreadyApplied(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{
		health: 12, distance: 9, hasSlowness: true,
	}, 100, aiWitchPotionPoison)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{
		health: 7.99, distance: 9, hasSlowness: true,
	}, 100, registryPotionHarming)
}

// TestAIWitchAttackPotionWeaknessClose 验证水平距离 <=3、生命低于 8、未虚弱
// 且 nextInt(100)<25 时选择虚弱药水（dns.L）；随机数未命中或已有虚弱时
// 回落到伤害药水。
func TestAIWitchAttackPotionWeaknessClose(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 3}, 24, aiWitchPotionWeakness)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 3}, 25, registryPotionHarming)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{
		health: 7, distance: 3, hasWeakness: true,
	}, 0, registryPotionHarming)
	// 生命 >=8 时中毒分支先于虚弱分支，即使贴身也选中毒。
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 12, distance: 3}, 0, aiWitchPotionPoison)
}

// TestAIWitchAttackPotionDistanceBoundaries 验证 8 格/3 格边界与分支优先级。
func TestAIWitchAttackPotionDistanceBoundaries(t *testing.T) {
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 7.99}, 100, registryPotionHarming)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 8}, 100, aiWitchPotionSlowness)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 3.01}, 0, registryPotionHarming)
	aiWitchRequireAttackPotion(t, aiWitchAttackTarget{health: 7, distance: 3}, 0, aiWitchPotionWeakness)
}
