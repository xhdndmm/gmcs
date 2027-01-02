//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Phase 4.2.3：Wither Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：有 followRange 内目标时按阶段破坏周围方块、
//     半血（phase>=1）召唤一次 3 只凋灵骷髅、缩短头颅冷却并发射凋灵头颅；
//     目标不在射击窗口时寻路接近/近战。
//   - IDLE（priority 1）：无目标时原地/地面游荡，保留原有冷却递减。
//
// 阶段减伤仍由 mobDamageMultiplier 实现，Boss 血条仍由 bossBarSnapshot
// 统一同步；方块破坏经 aiQueues.witherBreaks 在解锁后结算。

func init() {
	registerBrainMob(mobWither, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      witherFightCanUse,
				canContinue: witherFightCanUse,
				tick:        witherFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        witherIdleTick,
			},
		},
	})
}

func witherFightCanUse(ctx *aiContext) bool {
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead || ctx.senses.nearest == nil {
		return false
	}
	if !isFiniteFloat64(ctx.senses.nearestDistance) || !isFiniteFloat64(ctx.stats.followRange) ||
		!isFiniteFloat64(ctx.m.X) || !isFiniteFloat64(ctx.m.Y) || !isFiniteFloat64(ctx.m.Z) {
		return false
	}
	return ctx.senses.nearestDistance <= ctx.stats.followRange
}

var r1805WitherBreakableBitset = sync.OnceValue(func() *r1805BlockStateBitset {
	bs := new(r1805BlockStateBitset)
	for id := uint16(0); int(id) < registry.BlockWaterloggedStateCount; id++ {
		if id == world.AirBlock {
			continue
		}
		name, ok := registry.BlockNameByState(id)
		if !ok || explosionResistantBlocks[name] {
			continue
		}
		bs.set(id)
	}
	return bs
})

func r1303AppendWitherBreakTargets(dst []pendingWitherBreak, w *world.World, m *mob) []pendingWitherBreak {
	if w == nil || m == nil || m.Dead {
		return dst
	}
	breakable := r1805WitherBreakableBitset()
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	mDim := m.Dim
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 2; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				x, y, z := bx+dx, by+dy, bz+dz
				if y <= world.WorldMinY || y >= world.WorldMinY+world.WorldHeight {
					continue
				}
				state := w.BlockAtNoLoad(x, y, z)
				if !breakable.has(state) {
					continue
				}
				dst = append(dst, pendingWitherBreak{dim: mDim, x: x, y: y, z: z})
			}
		}
	}
	return dst
}

func witherFightTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead || ctx.senses.nearest == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	px, py, pz, _, _ := nearest.playerPosition()
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) ||
		!isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(ctx.senses.nearestDistance) {
		witherFinishFight(ctx, false)
		return
	}
	if m.WitherBreakTicks <= 0 {
		ctx.q.witherBreaks = r1303AppendWitherBreakTargets(ctx.q.witherBreaks, ctx.w, m)
		m.WitherBreakTicks = 20
	} else {
		m.WitherBreakTicks--
	}
	phase := witherPhase(m.Health)
	if phase >= 1 && !m.WitherSummoned {
		m.WitherSummoned = true
		for i := 0; i < 3; i++ {
			ctx.q.summons = append(ctx.q.summons, pendingSummon{
				dim: m.Dim, x: m.X + float64(i-1), y: m.Y, z: m.Z,
				kind: mobWitherSkeleton,
			})
		}
	}
	cooldown := skeletonShootCooldown
	if phase >= 1 {
		cooldown = 30
	}
	if phase >= 2 {
		cooldown = 20
	}
	nearestDist := ctx.senses.nearestDistance
	inAttack := nearestDist <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
	inRanged := nearestDist >= 4 && nearestDist <= 30
	clear := (inRanged || inAttack) && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	if clear && inRanged {
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = cooldown
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: 8,
				typeID: ctx.s.witherSkullTypeID, speed: 0.6, name: "a wither skull",
				noDrop: true, witherSkull: true,
			})
		}
		witherFinishFight(ctx, false)
		return
	}
	// 目标过近/视线受阻：地面接近并在近战距离攻击。
	meleeClear := inAttack && clear
	if !meleeClear {
		if !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = false
		ctx.attemptedMove = true
		ctx.moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
		witherFinishFight(ctx, ctx.moved)
		return
	}
	if !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = true
	if m.AttackCooldown <= 0 {
		m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
		ctx.attackPlayer(nearest, ctx.stats.damage)
	}
	witherFinishFight(ctx, false)
}

func witherFinishFight(ctx *aiContext, moved bool) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if ctx.attemptedMove && !ctx.stats.aquatic {
		m.StuckTicks++
		if m.StuckTicks >= mobStuckTicks {
			m.StuckTicks = 0
			moved = ctx.sideStepCore()
			ctx.moved = moved
		}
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

func witherIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	if m.WitherBreakTicks > 0 {
		m.WitherBreakTicks--
	}
	m.WanderTicks--
	if m.WanderTicks <= 0 || !isFiniteFloat64(m.WanderX) || !isFiniteFloat64(m.WanderZ) {
		m.WanderTicks = 40 + int(ctx.random()%80)
		angle := float64(ctx.random()%6283185) / 1000000
		m.WanderX = m.X + math.Cos(angle)*6
		m.WanderZ = m.Z + math.Sin(angle)*6
	}
	ctx.attemptedMove = true
	ctx.moved = ctx.s.navigateMob(ctx.w, m, m.WanderX, m.Y, m.WanderZ, mobWanderSpeed)
	witherFinishFight(ctx, ctx.moved)
}
