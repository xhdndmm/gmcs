//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 6.2：洞穴敌对 Silverfish / Endermite Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内有玩家目标时复用通用近战/寻路。
//   - IDLE（priority 1）：无目标时游荡；Silverfish 保留每 tick 一次
//     nextRandom()%100 的藏身判定，命中并经 silverfishCanHide 后可钻进
//     infested 方块（移除实体），随机消费顺序与 legacy 一致。
//
// Silverfish 受击唤醒计时仍由共享 pre-AI 的 tickSilverfishWake 维护。

func init() {
	registerBrainMob(mobSilverfish, &brainSpec{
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
				tick:        silverfishIdleTick,
			},
		},
	})
	registerBrainMob(mobEndermite, &brainSpec{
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

func silverfishIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if ctx.w != nil && isFiniteFloat64(m.X) && isFiniteFloat64(m.Y) && isFiniteFloat64(m.Z) &&
		ctx.random()%100 == 0 && ctx.s.silverfishCanHide(ctx.w, m) {
		ctx.q.removals = append(ctx.q.removals, m.ID)
		return
	}
	brainWanderTick(ctx)
}
