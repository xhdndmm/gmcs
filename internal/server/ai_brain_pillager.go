//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4.2.1：Pillager Brain/Activity 迁移。
//
//   - FIGHT：followRange 内目标时保留原弩箭分支：clear 且距离在
//     skeletonMinRange..skeletonMaxRange 时面向目标、60 tick 冷却发箭；
//     clear 且贴脸后退；否则寻路接近。
//   - IDLE：无目标游荡。
//
// 箭矢经 aiQueues.arrows 排队；Raider 对村民/铁傀儡目标仍由 pre-AI
// tickRaiderPrey 处理。

func init() {
	registerBrainMob(mobPillager, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        pillagerFightTick,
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

func pillagerFightTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	attempted, moved := false, false
	switch {
	case clear && ctx.senses.nearestDistance >= skeletonMinRange && ctx.senses.nearestDistance <= skeletonMaxRange:
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
			})
		}
	case clear && ctx.senses.nearestDistance < skeletonMinRange:
		attempted = true
		moved = ctx.s.moveMobAway(ctx.w, m, px, pz, ctx.stats.walkSpeed)
	default:
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}
