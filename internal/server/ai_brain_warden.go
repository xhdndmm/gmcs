//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/registry"

// Phase 4.2.1：Warden Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内目标时累计愤怒/施加黑暗、声波射程内
//     蓄力 34 tick 并发射声波（周期 100 tick）；否则按通用近战/寻路接近。
//   - IDLE（priority 1）：无目标时游荡（保留愤怒衰减 prehook/状态）。
//
// 声波经 aiQueues.sonicBooms 解锁后结算；Warden 的振动/愤怒伤害记忆与
// Boss 血条/事件保持既有独立路径。

func init() {
	registerBrainMob(mobWarden, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      wardenFightCanUse,
				canContinue: wardenFightCanUse,
				tick:        wardenFightTick,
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

func wardenBrainTarget(ctx *aiContext) (*session, float64) {
	if ctx == nil || ctx.senses.nearest != nil && ctx.senses.nearestDistance <= ctx.stats.followRange {
		return ctx.senses.nearest, ctx.senses.nearestDistance
	}
	if ctx.senses.attackerPlayer != nil && ctx.senses.attackerDistance <= ctx.stats.followRange {
		return ctx.senses.attackerPlayer, ctx.senses.attackerDistance
	}
	if ctx.senses.retained != nil && ctx.senses.retainedDistance <= ctx.stats.followRange {
		return ctx.senses.retained, ctx.senses.retainedDistance
	}
	if ctx.senses.nearest != nil {
		return ctx.senses.nearest, ctx.senses.nearestDistance
	}
	return nil, 0
}

func wardenFightCanUse(ctx *aiContext) bool {
	target, _ := wardenBrainTarget(ctx)
	return target != nil
}

func wardenFightTick(ctx *aiContext) {
	m := ctx.m
	nearest, nearestDistance := wardenBrainTarget(ctx)
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	if nearestDistance <= 16 {
		m.WardenAnger = wardenSetAnger(m.WardenAnger + wardenAngerGainNearby)
		if wardenAngerLevelFor(m.WardenAnger) == wardenAngerAngry {
			if m.WardenDarknessCooldown > 0 {
				m.WardenDarknessCooldown--
			} else {
				m.WardenDarknessCooldown = 200
				if packet := nearest.applyEffect(registry.MobEffectDarkness, 200, 0, false); packet != nil {
					nearest.tryWrite(packet)
				}
			}
		}
	} else if m.WardenAnger > 0 && ctx.s.worldAge.Load()%wardenAngerDecayInterval == 0 {
		m.WardenAnger = wardenDecayAnger(m.WardenAnger)
	}
	if wardenSonicBoomInRange(nearestDistance, py-m.Y) {
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = wardenSonicBoomCycleTicks
			ctx.q.sonicBooms = append(ctx.q.sonicBooms, pendingSonicBoom{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: px, y: py, z: pz,
				damage: wardenSonicBoomDamage, name: "a sonic boom",
				damageTypeID: wardenSonicBoomDamageTypeID(ctx.s.magicDamageTypeID),
				darkness:     true, knockback: true,
				srcX: m.X, srcY: m.Y, srcZ: m.Z,
			})
		}
		finishBrainAction(ctx, false, false)
		return
	}
	brainMeleeFightTick(ctx)
}
