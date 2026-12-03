//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// mobAttackEffect 是一次近战命中附加的状态效果。
type mobAttackEffect struct {
	id        int32
	duration  int32
	amplifier int32
}

// difficultySpecialMultiplier 对应原版 Difficulty.getSpecialMultiplier：
// 简单 0.75、普通 1.0、困难 1.5（和平难度不会生成这些生物）。
func difficultySpecialMultiplier(difficulty uint8) float64 {
	switch config.Difficulty(difficulty) {
	case config.DifficultyEasy:
		return 0.75
	case config.DifficultyHard:
		return 1.5
	default:
		return 1.0
	}
}

// mobAttackEffectFor 返回生物命中玩家时附加的效果。
// 对照 1.21.11 反编译：Husk.doHurtTarget 对 LivingEntity 施加
// 140 × getSpecialMultiplier() tick 的饥饿效果。
func mobAttackEffectFor(kind mobKind, difficulty uint8) (mobAttackEffect, bool) {
	switch kind {
	case mobHusk:
		return mobAttackEffect{
			id:       registry.MobEffectHunger,
			duration: int32(140 * difficultySpecialMultiplier(difficulty)),
		}, true
	default:
		return mobAttackEffect{}, false
	}
}
