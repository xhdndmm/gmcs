//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4.2.1：Ravager Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内目标时，若视线畅通且处于 2.2–8 格
//     则按 200 tick 冷却咆哮：对范围内全部可攻击玩家排队 roar pendingAttack，
//     对范围内非灾厄活体经 damageMobFrom 追加环境包（灾厄/自身免疫）；
//     否则走通用近战/寻路。
//   - IDLE（priority 1）：无目标游荡。
//
// 咆哮伤害/击退标记与 performMobAttack 既有处理保持一致。

func init() {
	registerBrainMob(mobRavager, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        ravagerFightTick,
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

func ravagerFightTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	if clear && ctx.senses.nearestDistance > ravagerRoarMinRange &&
		ctx.senses.nearestDistance <= ravagerRoarRange {
		if m.RoarCooldown > 0 {
			m.RoarCooldown--
		}
		if m.RoarCooldown <= 0 {
			m.RoarCooldown = ravagerRoarCooldownTicks
			m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
			for _, target := range ctx.players {
				if target == nil || !target.canBeAttacked() || target.dimensionID() != m.Dim {
					continue
				}
				tx, ty, tz, _, _ := target.playerPosition()
				roarDistance := math.Hypot(tx-m.X, tz-m.Z)
				if roarDistance <= ravagerRoarMinRange || roarDistance > ravagerRoarRange ||
					math.Abs(ty-m.Y) > 4 {
					continue
				}
				ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
					mobID: m.ID, dim: m.Dim, player: target, damage: ravagerRoarDamage,
					name: "Ravager", kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m, roar: true,
				})
			}
			for _, other := range ctx.s.mobs {
				if other == m || !ravagerRoarAffectsMob(other) || other.Dim != m.Dim {
					continue
				}
				roarDistance := math.Hypot(other.X-m.X, other.Z-m.Z)
				if roarDistance <= ravagerRoarMinRange || roarDistance > ravagerRoarRange ||
					math.Abs(other.Y-m.Y) > 4 {
					continue
				}
				var env mobEnvironment
				if ctx.s.damageMobFrom(m, other, ravagerRoarDamage, ctx.s.mobAttackDamageTypeID, &env) {
					ctx.queueEnv(env)
				}
			}
		}
		finishBrainAction(ctx, false, false)
		return
	}
	brainMeleeFightTick(ctx)
}
