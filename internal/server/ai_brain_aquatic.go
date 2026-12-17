//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 4：水域/两栖 Brain/Activity 迁移：Axolotl / Squid / GlowSquid / Dolphin。
//
// Axolotl:
//   - PLAY_DEAD（priority 0）：装死期间停止移动/逃跑/寻路与看向目标，仅
//     递减受击/攻击冷却（原 AxolotlMoveControl/AxolotlLookControl 不 tick）。
//   - IDLE（priority 1）：保留水生游动与 Panic 加速。
//
// Squid / GlowSquid / Dolphin:
//   - IDLE（priority 0）：保留原 stats.aquatic 三维游动、panic 加速与尾部结算；
//     Dolphin 的恩惠/换气 pre-AI 逻辑仍在共享前置阶段运行。

func init() {
	registerBrainMob(mobAxolotl, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityPlayDead,
				priority:    0,
				canUse:      axolotlPlayDeadCanUse,
				canContinue: axolotlPlayDeadCanUse,
				tick:        axolotlPlayDeadTick,
			},
			{activity: brainActivityIdle, priority: 1, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: aquaticIdleTick},
		},
	})
	for _, kind := range []mobKind{mobSquid, mobGlowSquid, mobDolphin} {
		registerBrainMob(kind, &brainSpec{
			activities: []brainActivitySpec{
				{activity: brainActivityIdle, priority: 0, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: aquaticIdleTick},
			},
		})
	}
}

func axolotlPlayDeadCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.Kind == mobAxolotl && ctx.m.AxolotlPlayingDead
}

func axolotlPlayDeadTick(ctx *aiContext) {
	m := ctx.m
	m.PanicTicks = 0
	m.WanderTicks = 0
	m.Path = nil
	m.PathStep = 0
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
}

func aquaticIdleTick(ctx *aiContext) {
	m := ctx.m
	swimSpeed := ctx.stats.walkSpeed
	if m.PanicTicks > 0 {
		m.PanicTicks--
		swimSpeed *= mobPanicSpeed
	}
	attemptedMove := true
	moved := ctx.s.swimMob(ctx.w, m, swimSpeed)
	ctx.attemptedMove = attemptedMove
	ctx.moved = moved
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attemptedMove && !ctx.stats.aquatic {
		m.StuckTicks++
		if m.StuckTicks >= mobStuckTicks {
			m.StuckTicks = 0
			moved = ctx.sideStepCore()
			ctx.moved = moved
		}
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	rotated := false
	if !moved && !ctx.fluidMoved {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if moved || ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}
}
