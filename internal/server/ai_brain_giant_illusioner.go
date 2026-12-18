//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 4.2.1：Giant / Illusioner Brain/Activity 迁移。
//
// 两者在 gmcs 既有实现中没有专属技能状态机，均走通用敌对近战：
//   - FIGHT：followRange 内近战/寻路；
//   - IDLE：无目标游荡。
// Illusioner 的 Raider prey pre-AI（村民/铁傀儡/流浪商人）保持；
// 原版幻术师的失明/隐身/镜像分身等专属法术未在 gmcs 实现，保留为已知近似。

func init() {
	for _, kind := range []mobKind{mobGiant, mobIllusioner} {
		registerBrainMob(kind, &brainSpec{
			activities: []brainActivitySpec{
				{
					activity:    brainActivityFight,
					priority:    0,
					canUse:      brainMeleeTargetInRange,
					canContinue: brainMeleeTargetInRange,
					tick:        brainMeleeFightTick,
				},
				{
					activity:    brainActivityIdle,
					priority:    1,
					canUse:      alwaysTrueBrain,
					canContinue: alwaysTrueBrain,
					tick:        brainWanderTick,
				},
			},
		})
	}
}
