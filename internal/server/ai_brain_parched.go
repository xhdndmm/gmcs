//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"math"
)

// Phase 5.3：Parched Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 24 内有玩家目标时沿用
//     RangedBowAttackGoal 行为：0–15 格且视线畅通站定射击，冷却按难度
//     70/50 tick；视线受阻或超出 15 格时 navigateMob 接近。
//   - IDLE（priority 1）：无目标随机游荡。
//
// Parched 箭矢伤害 2 并携带 Weakness 600 tick（parchedArrowWeaknessTicks）；
// 弱点免疫仍由 mob_fire.go / canBeAffected 处理，箭矢经 aiQueues.arrows 排队。

func init() {
	registerBrainMob(mobParched, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      parchedFightCanUse,
				canContinue: parchedFightCanUse,
				tick:        parchedFightTick,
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

func parchedFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearest.gameModeID() != uint8(config.GameModeSpectator) &&
		isFiniteFloat64(ctx.senses.nearestDistance) && isFiniteFloat64(ctx.stats.followRange) &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func parchedFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	attempted, moved := false, false
	if ctx.senses.nearestDistance <= 15 && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = parchedShootCooldown(ctx.s.difficultyID())
			var potionID, poisonTicks, weaknessTicks int32
			if m.Kind == mobParched {
				weaknessTicks = parchedArrowWeaknessTicks
			} else {
				potionID = strayArrowPotion(m.Kind)
				poisonTicks = strayArrowPoisonTicks(m.Kind)
				weaknessTicks = parchedArrowWeaknessTicksFor(m.Kind)
			}
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
				potionID: potionID, poisonTicks: poisonTicks,
				weaknessTicks: weaknessTicks,
			})
		}
	} else {
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}
