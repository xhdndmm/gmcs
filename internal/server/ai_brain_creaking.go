//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 6.4：Creaking Brain/Activity 迁移。
//
// 单一 CORE Activity 负责：
//   - 心脏绑定校验（失效/超距立即移除）；
//   - CreakingHurtTicks / CreakingHeartCrackTicks 递减；
//   - 注视冻结/激活（tickCreakingGazeLocked）：不可行动时直接结束本 tick，
//     不执行移动/攻击/尾部，保持原 pre-AI `continue` 语义；
//   - 可行动时写入 Brain：followRange 内有目标走通用近战（冷却 40 tick），
//     否则游荡；
//   - 攻击经 aiQueues.attacks，移动/朝向经 finishBrainAction 队列。
//
// NoAI 鸣骇者仍由 tickMobs 的兼容前置分支执行绑定/裂纹/注视，保持既有
// NoAI 测试与心脏方块联动行为。

func init() {
	registerBrainMob(mobCreaking, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityCore,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        creakingCoreTick,
			},
		},
	})
}

func creakingCoreTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	ctx.s.tickCreakingHeartBindingLocked(m)
	if m.Dead {
		return
	}
	if m.CreakingHurtTicks > 0 {
		m.CreakingHurtTicks--
	}
	if m.CreakingHeartCrackTicks > 0 {
		m.CreakingHeartCrackTicks--
	}
	if !ctx.s.tickCreakingGazeLocked(m, ctx.targets) {
		return
	}
	if brainMeleeTargetInRange(ctx) {
		brainMeleeFightTick(ctx)
		return
	}
	brainWanderTick(ctx)
}
