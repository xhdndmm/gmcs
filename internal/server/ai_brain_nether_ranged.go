//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"math"
)

// Phase 6.2：下界远程敌对 Blaze / Ghast Brain/Activity 迁移。
//
//   - Blaze：FIGHT（followRange 24）在 4–24 格视线畅通时发射小火球，
//     贴脸 <4 格后退，否则地面寻路接近；IDLE 地面游荡。
//   - Ghast：FIGHT（followRange 32）在 8–32 格视线畅通时发射带爆炸的大火球，
//     否则使用三维飞行避障接近；IDLE 保持原 flying 分支的缓慢盘旋转向。
//
// 投射物经 aiQueues.arrows 在解锁后生成；移动/冷却/看向同步由
// finishBrainAction 统一收尾。

func init() {
	registerBrainMob(mobBlaze, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainRangedTargetInRange,
				canContinue: brainRangedTargetInRange,
				tick:        blazeFightTick,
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
	registerBrainMob(mobGhast, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainRangedTargetInRange,
				canContinue: brainRangedTargetInRange,
				tick:        ghastFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        ghastIdleTick,
			},
		},
	})
}

func brainRangedTargetInRange(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearest.gameModeID() != uint8(config.GameModeSpectator) &&
		isFiniteFloat64(ctx.senses.nearestDistance) && isFiniteFloat64(ctx.stats.followRange) &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func blazeFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	mx, my, mz := m.X, m.Y, m.Z
	eyeY := my + mobEyeHeight
	px, py, pz, _, _ := nearest.playerPosition()
	nearestDist := ctx.senses.nearestDistance
	stats := ctx.stats
	clear := nearestDist <= 24 && attackPathClear(ctx.w, mx, eyeY, mz, px, py+mobEyeHeight, pz)
	attempted, moved := false, false
	switch {
	case clear && nearestDist >= 4:
		m.Yaw = float32(math.Atan2(-(px-mx), pz-mz) * 180 / math.Pi)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: mx, y: eyeY, z: mz,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
				typeID: ctx.s.smallFireballTypeID, speed: 0.7, name: "a fireball",
				flame: true, noDrop: true,
			})
		}
	case clear && nearestDist < 4:
		attempted = true
		moved = ctx.s.moveMobAway(ctx.w, m, px, pz, stats.walkSpeed)
	default:
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func ghastFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	mx, my, mz := m.X, m.Y, m.Z
	eyeY := my + mobEyeHeight
	px, py, pz, _, _ := nearest.playerPosition()
	nearestDist := ctx.senses.nearestDistance
	stats := ctx.stats
	attempted, moved := false, false
	if nearestDist >= 8 && nearestDist <= 32 && attackPathClear(ctx.w, mx, eyeY, mz, px, py+mobEyeHeight, pz) {
		m.Yaw = float32(math.Atan2(-(px-mx), pz-mz) * 180 / math.Pi)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: mx, y: eyeY, z: mz,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
				typeID: ctx.s.largeFireballTypeID, speed: 0.4, name: "a fireball",
				flame: true, noDrop: true, explode: true,
			})
		}
	} else {
		attempted = true
		moved = ctx.s.moveFlyingMobTowardWorld(ctx.w, m, px, py+1, pz, stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func ghastIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	if !isFiniteFloat32(ctx.m.Yaw) {
		ctx.m.Yaw = 0
	}
	ctx.m.Yaw += 2
	finishBrainAction(ctx, false, false)
}
