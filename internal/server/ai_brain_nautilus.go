//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 5.2：Nautilus / ZombieNautilus Brain/Activity 迁移。
//
//   - Nautilus：CORE 活动复用 aquaticIdleTick 的水生游动/panic/尾部；
//     鞍具/骑乘、冲刺物理、骑手 Breath 效果与陆地窒息继续由共享 pre-AI
//     （tickNautilusDash / tickNautilusRiderEffect / tickNautilusLandAir）
//     维护；交互/驯服/食物标签在 mob_interact.go。
//   - ZombieNautilus：CORE 活动调用既有 tickF23ZNautilusHostile（ChargeAttack
//     目标选择/0.5 格冲刺/80 tick 冷却/击退标记），命中时按 legacy 语义只
//     排队移动并递减冷却；无目标时回落 aquaticIdleTick。
//     只攻击 #minecraft:nautilus_hostiles 且受击反击，不主动追普通玩家。

func init() {
	registerBrainMob(mobNautilus, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityCore,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        nautilusCoreTick,
			},
		},
	})
	registerBrainMob(mobZombieNautilus, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityCore,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        zombieNautilusCoreTick,
			},
		},
	})
}

const r2004NautilusHomeDistSqMargin = 255.9999

// nautilusEnforceSaddleHome 限制上鞍后的鹦鹉螺/僵尸鹦鹉螺在 16 格半径内游荡：
// 超出 16 格时朝上鞍点回游一步。
func nautilusEnforceSaddleHome(ctx *aiContext) bool {
	if ctx == nil || ctx.m == nil || ctx.m.Dead {
		return false
	}
	m := ctx.m
	if !m.Saddle || !m.SaddleHomeSet || m.Passenger != nil {
		return false
	}
	if !isFiniteFloat64(m.SaddleHomeX) || !isFiniteFloat64(m.SaddleHomeZ) ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Z) {
		return false
	}
	dx := m.SaddleHomeX - m.X
	dz := m.SaddleHomeZ - m.Z
	if dx*dx+dz*dz <= r2004NautilusHomeDistSqMargin {
		return false
	}
	dist := math.Hypot(dx, dz)
	if !isFiniteFloat64(dist) || dist <= 16 {
		return false
	}
	step := ctx.stats.walkSpeed
	if !isFiniteFloat64(step) || step <= 0 {
		step = 0.08
	}
	if step > dist {
		step = dist
	}
	m.X += dx / dist * step
	m.Z += dz / dist * step
	if yaw := float32(math.Atan2(-dx, dz) * 180 / math.Pi); isFiniteFloat32(yaw) {
		m.Yaw = yaw
	}
	ctx.attemptedMove = true
	ctx.moved = true
	aquaticFinishStep(ctx, true, true)
	return true
}

func nautilusCoreTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	if ctx == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	if nautilusEnforceSaddleHome(ctx) {
		return
	}
	aquaticIdleTick(ctx)
}

func zombieNautilusCoreTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	handled, moved := ctx.s.tickF23ZNautilusHostile(ctx.w, m, ctx.stats, ctx.targets,
		&ctx.q.attacks, &ctx.q.envs)
	if !handled {
		if !nautilusEnforceSaddleHome(ctx) {
			aquaticIdleTick(ctx)
		}
		return
	}
	if moved {
		ctx.moved = true
		ctx.queueMove()
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
}
