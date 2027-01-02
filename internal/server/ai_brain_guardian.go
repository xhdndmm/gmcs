//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/config"

// Phase 4.2.2：Guardian / ElderGuardian Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：有可攻击玩家时，若视线畅通且在 20 格内则按
//     原冷却发射守卫者光束（远古守卫者附带挖掘疲劳）；否则在水中游动。
//   - IDLE（priority 1）：无目标时复用 aquaticIdleTick 的水生游动/尾部。
//
// 原 legacy `case mobGuardian, mobElderGuardian` 存在落空 fallthrough 到
// Wither 分支的风险，迁移后按守卫者自身行为独立处理，不再进入凋灵逻辑。

func init() {
	registerBrainMob(mobGuardian, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      guardianFightCanUse,
				canContinue: guardianFightCanUse,
				tick:        guardianFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        aquaticIdleTick,
			},
		},
	})
	registerBrainMob(mobElderGuardian, mobAISpecs[mobGuardian].brain)
}

func guardianFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearest.gameModeID() != uint8(config.GameModeSpectator) &&
		isFiniteFloat64(ctx.senses.nearestDistance) && isFiniteFloat64(ctx.stats.followRange) &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func guardianFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	px, py, pz, _, _ := nearest.playerPosition()
	moved := false
	if ctx.senses.nearestDistance <= 20 && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			beamDamage := float32(8)
			miningFatigue := true
			if m.Kind == mobGuardian {
				beamDamage = 4
				miningFatigue = false
			}
			ctx.q.sonicBooms = append(ctx.q.sonicBooms, pendingSonicBoom{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: px, y: py, z: pz, damage: beamDamage, name: "a guardian beam",
				damageTypeID: ctx.s.magicDamageTypeID, miningFatigue: miningFatigue,
			})
		}
	} else {
		ctx.attemptedMove = true
		moved = ctx.s.swimMob(ctx.w, m, ctx.stats.walkSpeed)
		ctx.moved = moved
	}
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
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
