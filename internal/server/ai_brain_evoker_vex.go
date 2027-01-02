//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4.2.1：Evoker / Vex Brain/Activity 迁移。
//
//   - Evoker：FIGHT 在 2–12 格视线畅通时按 60 tick 冷却生成尖牙（缺少
//     尖牙实体时退回即时 magic 伤害），召唤冷却 200 tick、16 格内已有 >=8
//     只恼鬼时不召唤，否则生成 3 只 Vex；否则寻路接近。IDLE 游荡。
//   - Vex：FIGHT 复用原飞行近战（2.2 格/垂直 2 格抬手与攻击），否则三维
//     飞行接近；IDLE 保持 Yaw+=2 盘旋。寿命 LifeTicks 由既有 pre-AI 维护。
//
// 尖牙/召唤/声波/投射物均通过 aiQueues 解锁后结算。

func init() {
	registerBrainMob(mobEvoker, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        evokerFightTick,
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
	registerBrainMob(mobVex, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        vexFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        vexIdleTick,
			},
		},
	})
}

func evokerFightTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	mx, my, mz := m.X, m.Y, m.Z
	nearestDist := ctx.senses.nearestDistance
	px, py, pz, _, _ := nearest.playerPosition()
	if !isFiniteFloat64(mx) || !isFiniteFloat64(my) || !isFiniteFloat64(mz) ||
		!isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(nearestDist) {
		finishBrainAction(ctx, false, false)
		return
	}
	clear := attackPathClear(ctx.w, mx, my+mobEyeHeight, mz, px, py+mobEyeHeight, pz)
	attempted, moved := false, false
	if clear && nearestDist >= 2 && nearestDist <= 12 {
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			if ctx.s.evokerFangTypeID == 0 {
				ctx.q.sonicBooms = append(ctx.q.sonicBooms, pendingSonicBoom{
					mobID: m.ID, dim: m.Dim, player: nearest,
					x: px, y: py, z: pz, damage: evokerFangDamage, name: "Evoker Fangs",
					damageTypeID: ctx.s.magicDamageTypeID,
				})
			} else {
				ctx.q.fangs = append(ctx.q.fangs, pendingEvokerFang{
					dim: m.Dim, x: mx, y: my, z: mz, target: nearest,
					ownerID: m.ID, ownerName: mobKinds[m.Kind].name,
				})
			}
		}
		if m.SummonCooldown > 0 {
			m.SummonCooldown--
		}
		if m.SummonCooldown <= 0 {
			m.SummonCooldown = 200
			if ctx.s.evokerCanSummonVexLocked(m) {
				dim := m.Dim
				queuedVex := 0
				for i := range ctx.q.summons {
					if ctx.q.summons[i].kind == mobVex && ctx.q.summons[i].dim == dim {
						queuedVex++
						if queuedVex >= evokerVexCap {
							break
						}
					}
				}
				toSummon := evokerSummonVexCount
				if remaining := evokerVexCap - queuedVex; toSummon > remaining {
					toSummon = remaining
				}
				for i := 0; i < toSummon; i++ {
					ctx.q.summons = append(ctx.q.summons, pendingSummon{
						dim: dim, x: mx, y: my, z: mz, kind: mobVex,
					})
				}
			}
		}
	} else {
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func vexFightTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	mx, my, mz := m.X, m.Y, m.Z
	nearestDist := ctx.senses.nearestDistance
	px, py, pz, _, _ := nearest.playerPosition()
	if !isFiniteFloat64(mx) || !isFiniteFloat64(my) || !isFiniteFloat64(mz) ||
		!isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(nearestDist) {
		finishBrainAction(ctx, false, false)
		return
	}
	inRange := nearestDist <= 2.2 && math.Abs(py-my) <= 2
	if inRange && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = inRange
	attempted, moved := false, false
	if inRange && m.AttackCooldown <= 0 {
		m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
		ctx.attackPlayer(nearest, ctx.stats.damage)
	} else if !inRange {
		attempted = true
		moved = ctx.s.moveFlyingMobToward(m, px, py+1, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func vexIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	if !isFiniteFloat32(ctx.m.Yaw) {
		ctx.m.Yaw = 0
	}
	ctx.m.Yaw += 2
	finishBrainAction(ctx, false, false)
}
