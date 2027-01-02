//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
)

// finishBrainAction 统一收尾 Brain 动作：卡住侧移、受伤/攻击冷却、看向玩家
// 与移动/朝向同步，顺序与 legacy tickMobs 尾部一致。
func finishBrainAction(ctx *aiContext, attempted, moved bool) {
	if ctx == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	ctx.attemptedMove = attempted
	ctx.moved = moved
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attempted && !ctx.stats.aquatic {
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
	if ctx.s != nil && !moved && !ctx.fluidMoved {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if moved || ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}
}

func brainMeleeTargetInRange(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && !ctx.m.Dead && ctx.senses.nearest != nil &&
		!ctx.senses.nearest.isDead() &&
		ctx.senses.nearest.gameModeID() != uint8(config.GameModeSpectator) &&
		isFiniteFloat64(ctx.senses.nearestDistance) && isFiniteFloat64(ctx.stats.followRange) &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

// brainMeleeFightTick 是通用近战 FIGHT 活动：抬手/冷却/伤害与寻路接近。
func brainMeleeFightTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil || nearest.isDead() || nearest.gameModeID() == uint8(config.GameModeSpectator) {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) ||
		!isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(ctx.senses.nearestDistance) {
		finishBrainAction(ctx, false, false)
		return
	}
	inAttack := ctx.senses.nearestDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
	clear := inAttack && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = clear
	attempted, moved := false, false
	if clear && m.AttackCooldown <= 0 {
		if m.Kind == mobCreaking {
			// CreakingAi 的 MeleeAttack 冷却为 ATTACK_INTERVAL=40。
			m.AttackCooldown = creakingAttackIntervalTicks
		} else {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
		}
		if isFiniteFloat32(ctx.stats.damage) && ctx.stats.damage > 0 {
			ctx.attackPlayer(nearest, ctx.stats.damage)
		}
		if m.Kind == mobRavager {
			m.ravagerState().AttackTick = ravagerAttackDurationTicks
		}
	} else if !clear {
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

// brainWanderTick 是通用无目标游荡活动（非被动敌对使用）。
func brainWanderTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	m.WanderTicks--
	if m.WanderTicks <= 0 || !isFiniteFloat64(m.WanderX) || !isFiniteFloat64(m.WanderZ) {
		m.WanderTicks = 40 + int(ctx.random()%80)
		angle := float64(ctx.random()%6283185) / 1000000
		sin, cos := math.Sincos(angle)
		m.WanderX = m.X + cos*6
		m.WanderZ = m.Z + sin*6
	}
	moved := ctx.s.navigateMob(ctx.w, m, m.WanderX, m.Y, m.WanderZ, mobWanderSpeed)
	finishBrainAction(ctx, true, moved)
}
