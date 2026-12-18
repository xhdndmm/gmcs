//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4.2.1：Breeze Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内目标时保留原版近似：贴脸 <3 格
//     向上 1.5 格跳跃后撤（拒绝落入实心方块），15 格风弹冷却 30 tick；
//     视线受阻或超程滑行接近。
//   - IDLE（priority 1）：无目标地面游荡。
//
// 风弹经 aiQueues.arrows 排队；跳跃冷却/位置写回 mob 字段。

func init() {
	registerBrainMob(mobBreeze, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        breezeFightTick,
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

func breezeFightTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	if m.ShootCooldown > 0 {
		m.ShootCooldown--
	}
	if ctx.senses.nearestDistance < breezeShootMinRange && m.LeapCooldown <= 0 {
		m.LeapCooldown = 40
		dx, dz := m.X-px, m.Z-pz
		if distance := math.Hypot(dx, dz); distance > 1e-3 && ctx.w != nil {
			targetX := m.X + dx/distance*1.5
			targetZ := m.Z + dz/distance*1.5
			if ctx.s.insideBorder(targetX, targetZ) &&
				!ctx.w.Collides(mobBox(targetX, m.Y+1.5, targetZ)) {
				m.X, m.Z = targetX, targetZ
			}
		}
		m.Y += 1.5
		m.Yaw = float32(math.Atan2(-(m.X-px), m.Z-pz) * 180 / math.Pi)
		finishBrainAction(ctx, true, true)
		return
	}
	if m.LeapCooldown > 0 {
		m.LeapCooldown--
	}
	clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	attempted, moved := false, false
	switch {
	case clear && ctx.senses.nearestDistance <= breezeShootRange:
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = breezeShootCooldown
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
				typeID: ctx.s.breezeWindChargeTypeID, speed: breezeWindChargeSpeed,
				name: "a wind charge", noDrop: true, windCharge: true,
			})
		}
	case ctx.senses.nearestDistance < breezeShootMinRange:
		attempted = true
		moved = ctx.s.moveMobAway(ctx.w, m, px, pz, ctx.stats.walkSpeed)
	default:
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}
