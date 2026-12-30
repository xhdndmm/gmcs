//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// Phase 6.2 / 阶段 D2：Phantom Brain/Activity。
//
// 盘旋与俯冲路径点对照原版 Phantom.PhantomAttackStrategyGoal、
// PhantomCircleAroundAnchorGoal、PhantomSweepAttackGoal：
//   - 无目标或在 CIRCLE 阶段时，在目标上方/出生点锚点周围以 5–15 格半径、
//     -4..5 高度偏移、每 tick 15° 的步进盘旋；高度/半径/角度按原版 tick
//     延迟概率刷新。
//   - 有目标时 AttackStrategy 先进入 CIRCLE，经过 initial sweep 延迟后切到
//     SWOOP；俯冲结束后等待约 80–110 tick 再进入下一次俯冲。
//   - 俯冲阶段把 moveTargetPoint 设为玩家位置，进入现有近战窗口后攻击并将
//     阶段切回 CIRCLE。
//   - 日光燃烧与受击 PANIC 逃跑由 pre-AI/更高优先级 PANIC 活动保留。

const (
	phantomAttackPhaseCircle uint8 = iota
	phantomAttackPhaseSwoop

	phantomFlagAnchorSet   uint8 = 1 << 0
	phantomFlagOrbitActive uint8 = 1 << 1

	// 原版目标距离/高度/角度更新常量与 adjustedTickDelay 半速率。
	phantomOrbitMinDistance   = 5.0
	phantomOrbitMaxDistance   = 15.0
	phantomOrbitMinHeight     = -4.0
	phantomOrbitHeightRange   = 9.0
	phantomOrbitAngleStepDeg  = 15.0
	phantomOrbitHeightDelay   = 175 // adjustedTickDelay(350)
	phantomOrbitDistanceDelay = 125 // adjustedTickDelay(250)
	phantomOrbitAngleDelay    = 225 // adjustedTickDelay(450)

	// 原版 AttackStrategy：初始 10/2=5 tick；后续 (8+randInt(4))*20/2。
	phantomInitialSweepTicks = 5
	phantomSweepTicksBase    = 8
	phantomSweepTicksRand    = 4
	phantomSweepTicksScale   = 10

	phantomAnchorAboveTargetMin  = 20
	phantomAnchorAboveTargetRand = 20
	phantomAnchorStopMin         = 10
	phantomAnchorStopRand        = 20
)

func init() {
	registerBrainMob(mobPhantom, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityPanic,
				priority:    0,
				canUse:      phantomPanicCanUse,
				canContinue: phantomPanicCanUse,
				tick:        phantomPanicTick,
			},
			{
				activity:    brainActivityFight,
				priority:    1,
				canUse:      phantomFightCanUse,
				canContinue: phantomFightCanUse,
				start:       phantomFightStart,
				tick:        phantomFightTick,
				stop:        phantomFightStop,
			},
			{
				activity:    brainActivityIdle,
				priority:    2,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        phantomIdleTick,
			},
		},
	})
}

func phantomFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func phantomFightStart(ctx *aiContext) {
	m := ctx.m
	if m == nil {
		return
	}
	phantomEnsureAnchor(ctx)
	m.PhantomNextSweepTicks = phantomInitialSweepTicks
	m.PhantomAttackPhase = phantomAttackPhaseCircle
	if nearest := ctx.senses.nearest; nearest != nil {
		phantomSetAnchorAboveTarget(ctx, nearest)
	}
}

func phantomFightStop(ctx *aiContext) {
	m := ctx.m
	if m == nil {
		return
	}
	if m.PhantomAttackPhase == phantomAttackPhaseSwoop {
		m.PhantomAttackPhase = phantomAttackPhaseCircle
		m.PhantomFlags &^= phantomFlagOrbitActive
	}
	if m.PhantomFlags&phantomFlagAnchorSet == 0 {
		return
	}
	roll := ctx.nextInt(phantomAnchorStopRand)
	if ctx.w == nil {
		return
	}
	if gy, ok := ctx.w.GroundYLoaded(int(m.PhantomAnchorX), int(m.PhantomAnchorZ)); ok {
		m.PhantomAnchorY = int32(int(gy) + phantomAnchorStopMin + roll)
	}
}

func phantomFightTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	if m.PhantomAttackPhase == phantomAttackPhaseSwoop {
		phantomSweepTick(ctx, nearest)
		return
	}
	if m.PhantomNextSweepTicks > 0 {
		m.PhantomNextSweepTicks--
	}
	if m.PhantomNextSweepTicks <= 0 {
		m.PhantomAttackPhase = phantomAttackPhaseSwoop
		phantomSetAnchorAboveTarget(ctx, nearest)
		m.PhantomNextSweepTicks = int32((phantomSweepTicksBase + ctx.nextInt(phantomSweepTicksRand)) * phantomSweepTicksScale)
		m.PhantomFlags &^= phantomFlagOrbitActive
		m.WasInRange = false
	}
	if m.PhantomAttackPhase == phantomAttackPhaseSwoop {
		phantomSweepTick(ctx, nearest)
		return
	}
	phantomCircleTick(ctx)
}

func phantomSweepTick(ctx *aiContext, nearest *session) {
	m := ctx.m
	px, py, pz, _, _ := nearest.playerPosition()
	m.PhantomTargetX, m.PhantomTargetY, m.PhantomTargetZ = px, py+1, pz
	inRange := ctx.senses.nearestDistance <= 2.2 && math.Abs(py-m.Y) <= 2
	if inRange {
		if !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = true
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			ctx.attackPlayer(nearest, ctx.stats.damage)
			m.PhantomAttackPhase = phantomAttackPhaseCircle
			m.PhantomFlags &^= phantomFlagOrbitActive
		}
		finishBrainAction(ctx, false, false)
		return
	}
	m.WasInRange = false
	moved := ctx.s.moveFlyingMobTowardWorld(ctx.w, m, px, py+1, pz, ctx.stats.walkSpeed)
	finishBrainAction(ctx, true, moved)
}

func phantomIdleTick(ctx *aiContext) {
	phantomCircleTick(ctx)
}

func phantomCircleTick(ctx *aiContext) {
	m := ctx.m
	if m == nil {
		return
	}
	if m.PhantomFlags&phantomFlagOrbitActive == 0 {
		phantomCircleStart(ctx)
	}
	if ctx.nextInt(phantomOrbitHeightDelay) == 0 {
		m.PhantomHeight = phantomOrbitMinHeight + ctx.randomFloat()*phantomOrbitHeightRange
	}
	if ctx.nextInt(phantomOrbitDistanceDelay) == 0 {
		m.PhantomDistance++
		if m.PhantomDistance > phantomOrbitMaxDistance {
			m.PhantomDistance = phantomOrbitMinDistance
			m.PhantomClockwise = -m.PhantomClockwise
		}
	}
	if ctx.nextInt(phantomOrbitAngleDelay) == 0 {
		m.PhantomAngle = ctx.randomFloat() * 2 * math.Pi
		phantomSelectNext(ctx)
	}
	if phantomTouchingTarget(m) {
		phantomSelectNext(ctx)
	}
	if ctx.w != nil {
		bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
		if m.PhantomTargetY < m.Y && !ctx.s.isAirState(ctx.w.BlockAtNoLoad(bx, by-1, bz)) {
			if m.PhantomHeight < 1 {
				m.PhantomHeight = 1
			}
			phantomSelectNext(ctx)
		}
		if m.PhantomTargetY > m.Y && !ctx.s.isAirState(ctx.w.BlockAtNoLoad(bx, by+1, bz)) {
			if m.PhantomHeight > -1 {
				m.PhantomHeight = -1
			}
			phantomSelectNext(ctx)
		}
	}
	moved := ctx.s.moveFlyingMobTowardWorld(ctx.w, m,
		m.PhantomTargetX, m.PhantomTargetY, m.PhantomTargetZ, ctx.stats.walkSpeed)
	finishBrainAction(ctx, true, moved)
}

func phantomCircleStart(ctx *aiContext) {
	m := ctx.m
	m.PhantomDistance = phantomOrbitMinDistance + ctx.randomFloat()*(phantomOrbitMaxDistance-phantomOrbitMinDistance)
	m.PhantomHeight = phantomOrbitMinHeight + ctx.randomFloat()*phantomOrbitHeightRange
	if ctx.random()&1 != 0 {
		m.PhantomClockwise = 1
	} else {
		m.PhantomClockwise = -1
	}
	phantomEnsureAnchor(ctx)
	m.PhantomFlags |= phantomFlagOrbitActive
	phantomSelectNext(ctx)
}

func phantomEnsureAnchor(ctx *aiContext) {
	m := ctx.m
	if m == nil || m.PhantomFlags&phantomFlagAnchorSet != 0 {
		return
	}
	m.PhantomAnchorX = int32(math.Floor(m.X))
	m.PhantomAnchorY = int32(math.Floor(m.Y)) + 5
	m.PhantomAnchorZ = int32(math.Floor(m.Z))
	m.PhantomFlags |= phantomFlagAnchorSet
}

func phantomSetAnchorAboveTarget(ctx *aiContext, nearest *session) {
	m := ctx.m
	if m == nil || nearest == nil || m.PhantomFlags&phantomFlagAnchorSet == 0 {
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	ax := int32(math.Floor(px))
	ay := int(math.Floor(py)) + phantomAnchorAboveTargetMin + ctx.nextInt(phantomAnchorAboveTargetRand)
	az := int32(math.Floor(pz))
	if ay < world.SeaLevel {
		ay = world.SeaLevel + 1
	}
	m.PhantomAnchorX, m.PhantomAnchorY, m.PhantomAnchorZ = ax, int32(ay), az
}

func phantomSelectNext(ctx *aiContext) {
	m := ctx.m
	if m == nil {
		return
	}
	phantomEnsureAnchor(ctx)
	m.PhantomAngle += m.PhantomClockwise * phantomOrbitAngleStepDeg * float32(math.Pi/180.0)
	m.PhantomTargetX = float64(m.PhantomAnchorX) + float64(m.PhantomDistance)*float64(math.Cos(float64(m.PhantomAngle)))
	m.PhantomTargetY = float64(m.PhantomAnchorY) - 4 + float64(m.PhantomHeight)
	m.PhantomTargetZ = float64(m.PhantomAnchorZ) + float64(m.PhantomDistance)*float64(math.Sin(float64(m.PhantomAngle)))
}

func phantomTouchingTarget(m *mob) bool {
	dx, dy, dz := m.PhantomTargetX-m.X, m.PhantomTargetY-m.Y, m.PhantomTargetZ-m.Z
	return dx*dx+dy*dy+dz*dz < 4
}

func phantomPanicCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.PanicTicks > 0
}

func phantomPanicTick(ctx *aiContext) {
	m := ctx.m
	m.PanicTicks--
	dx, dz := m.X-m.PanicX, m.Z-m.PanicZ
	if math.Hypot(dx, dz) < 1e-3 {
		dx, dz = 0, 1
	}
	targetX := m.X + dx*4
	targetZ := m.Z + dz*4
	moved := ctx.s.moveFlyingMobTowardWorld(ctx.w, m, targetX, m.Y+2, targetZ,
		ctx.stats.walkSpeed*mobPanicSpeed)
	finishBrainAction(ctx, true, moved)
}
