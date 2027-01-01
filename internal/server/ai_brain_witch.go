//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
)

// Phase 6.3：Witch Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 16 内有玩家目标时保留 legacy
//     远程/后退逻辑：饮用期间移动倍率为 0；3–10 格视线畅通发射喷溅药水
//     （距离 <=3 时按原版顺序掷 nextInt(100) 决定虚弱），<3 格后退，否则
//     寻路接近。
//   - IDLE（priority 1）：无目标且非饮用时随机游荡，饮用期间原地不动。
//
// 自饮药水状态机 `tickWitchDrinking` 仍在共享 pre-AI 运行，以保留 NoAI
// 女巫也会饮用/结束饮用的既有行为与 24-bit nextFloat 消费顺序；Brain 只
// 接管远程/后退/游荡与公共尾部。

var (
	witchSplashPotionOnce sync.Once
	witchSplashPotionID   int32
)

func witchCachedSplashPotionItemID() int32 {
	witchSplashPotionOnce.Do(func() {
		witchSplashPotionID = splashPotionItemID()
	})
	return witchSplashPotionID
}

func init() {
	registerBrainMob(mobWitch, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      witchFightCanUse,
				canContinue: witchFightCanUse,
				tick:        witchFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        witchIdleTick,
			},
		},
	})
}

func witchFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func witchFightTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	stats := ctx.stats
	px, py, pz, _, _ := nearest.playerPosition()
	walkSpeed := stats.walkSpeed * witchDrinkSpeedScale(m)
	nearestDist := ctx.senses.nearestDistance
	needClear := nearestDist <= 10 && (nearestDist >= 3 || walkSpeed > 0)
	clear := needClear && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	attempted, moved := false, false
	if clear && nearestDist >= 3 && nearestDist <= 10 {
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = skeletonShootCooldown
			// 自饮期间不投掷，但 RangedAttackGoal 仍重置冷却。
			if m.WitchDrinkTicks == 0 {
				targetHealth, _, _ := nearest.healthStatus()
				dx, dy, dz := px-m.X, py+1.0-(m.Y+mobEyeHeight), pz-m.Z
				distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if distance > 1e-3 {
					const speed = 0.5
					target := aiWitchAttackTarget{
						health: targetHealth, distance: nearestDist,
						hasPoison:   nearest.hasEffect(registry.MobEffectPoison),
						hasSlowness: nearest.hasEffect(registry.MobEffectSlowness),
						hasWeakness: nearest.hasEffect(registry.MobEffectWeakness),
					}
					weaknessRoll := 1.0
					if target.distance <= 3 && !target.hasWeakness &&
						(target.health < 8 || target.hasPoison) {
						weaknessRoll = ctx.s.nextRandomFloat24()
					}
					ctx.q.potions = append(ctx.q.potions, pendingPotion{
						dim: m.Dim, x: m.X + dx/distance, y: m.Y + mobEyeHeight, z: m.Z + dz/distance,
						vx: dx / distance * speed, vy: dy / distance * speed, vz: dz / distance * speed,
						potionID: aiWitchAttackPotion(target, weaknessRoll), itemID: witchCachedSplashPotionItemID(),
					})
				}
			}
		}
	} else if walkSpeed > 0 && clear && nearestDist < 3 {
		attempted = true
		moved = ctx.s.moveMobAway(ctx.w, m, px, pz, walkSpeed)
	} else if walkSpeed > 0 {
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

func witchIdleTick(ctx *aiContext) {
	if witchDrinkSpeedScale(ctx.m) == 0 {
		ctx.m.WanderTicks = 0
		finishBrainAction(ctx, false, false)
		return
	}
	brainWanderTick(ctx)
}
