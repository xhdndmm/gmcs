//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 6.2：Phantom Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 32 内目标进入 2.2 格/垂直 2 格时
//     抬手近战；否则三维飞行接近，并在 20 格内周期性进入 30 tick 俯冲
//     （速度 ×1.5，冷却 100 tick）。
//   - IDLE（priority 1）：无目标时保持原 flying 分支 Yaw+=2 盘旋。
//
// 俯冲计时/冷却保存在 mob 字段，不分配 per-mob map；攻击经 pendingAttack。

func init() {
	registerBrainMob(mobPhantom, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityPanic,
				priority:    0,
				canUse:      phantomPanicCanUse,
				canContinue: phantomPanicCanUse,
				tick:        phantomPanicTick,
			},
			{
				activity:    brainActivityFight,
				priority:    1,
				canUse:      phantomFightCanUse,
				canContinue: phantomFightCanUse,
				tick:        phantomFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    2,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        phantomIdleTick,
			},
		},
	})
}

func phantomFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func phantomFightTick(ctx *aiContext) {
	m := ctx.m
	if m.PhantomSwoopCooldown > 0 {
		m.PhantomSwoopCooldown--
	}
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	inRange := ctx.senses.nearestDistance <= 2.2 && math.Abs(py-m.Y) <= 2
	if inRange && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = inRange
	attempted, moved := false, false
	if inRange && m.AttackCooldown <= 0 {
		m.AttackCooldown = mobAttackCooldown
		m.PhantomSwoopTicks = 0
		ctx.attackPlayer(nearest, ctx.stats.damage)
	} else if !inRange {
		attempted = true
		if m.PhantomSwoopTicks <= 0 && m.PhantomSwoopCooldown <= 0 &&
			ctx.senses.nearestDistance <= 20 {
			m.PhantomSwoopTicks = 30
			m.PhantomSwoopCooldown = 100
		}
		speed := ctx.stats.walkSpeed
		if m.PhantomSwoopTicks > 0 {
			m.PhantomSwoopTicks--
			speed *= 1.5
		}
		moved = ctx.s.moveFlyingMobTowardWorld(ctx.w, m, px, py+1, pz, speed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func phantomIdleTick(ctx *aiContext) {
	m := ctx.m
	if m.PhantomSwoopCooldown > 0 {
		m.PhantomSwoopCooldown--
	}
	m.PhantomSwoopTicks = 0
	m.Yaw += 2
	finishBrainAction(ctx, false, false)
}

func phantomPanicCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.PanicTicks > 0
}

func phantomPanicTick(ctx *aiContext) {
	m := ctx.m
	m.PanicTicks--
	dx, dz := m.X-m.PanicX, m.Z-m.PanicZ
	if math.Hypot(dx, dz) < 1e-3 {
		dx, dz = 0, 1
	}
	targetX := m.X + dx*4
	targetZ := m.Z + dz*4
	moved := ctx.s.moveFlyingMobTowardWorld(ctx.w, m, targetX, m.Y+2, targetZ,
		ctx.stats.walkSpeed*mobPanicSpeed)
	finishBrainAction(ctx, true, moved)
}
