//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 5.2：Nautilus / ZombieNautilus Brain/Activity 迁移。
//
//   - Nautilus：CORE 活动复用 aquaticIdleTick 的水生游动/panic/尾部；
//     鞍具/骑乘、冲刺物理、骑手 Breath 效果与陆地窒息继续由共享 pre-AI
//     （tickNautilusDash / tickNautilusRiderEffect / tickNautilusLandAir）
//     维护；交互/驯服/食物标签在 mob_interact.go。
//   - ZombieNautilus：CORE 活动调用既有 tickF23ZNautilusHostile（ChargeAttack
//     目标选择/0.5 格冲刺/80 tick 冷却/击退标记），命中时按 legacy 语义只
//     排队移动并递减冷却；无目标时回落 aquaticIdleTick。
//     只攻击 #minecraft:nautilus_hostiles 且受击反击，不主动追普通玩家。

func init() {
	registerBrainMob(mobNautilus, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityCore,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        nautilusCoreTick,
			},
		},
	})
	registerBrainMob(mobZombieNautilus, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityCore,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        zombieNautilusCoreTick,
			},
		},
	})
}

func nautilusCoreTick(ctx *aiContext) {
	aquaticIdleTick(ctx)
}

func zombieNautilusCoreTick(ctx *aiContext) {
	m := ctx.m
	handled, moved := ctx.s.tickF23ZNautilusHostile(ctx.w, m, ctx.stats, ctx.targets,
		&ctx.q.attacks, &ctx.q.envs)
	if !handled {
		aquaticIdleTick(ctx)
		return
	}
	if moved {
		ctx.moved = true
		ctx.queueMove()
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
}
