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
	if ctx == nil || ctx.m == nil {
		return
	}
	ps := phantomEnsureAnchor(ctx)
	if ps == nil {
		return
	}
	ps.NextSweepTicks = phantomInitialSweepTicks
	ps.AttackPhase = phantomAttackPhaseCircle
	if nearest := ctx.senses.nearest; nearest != nil {
		phantomSetAnchorAboveTarget(ctx, nearest)
	}
}

func phantomFightStop(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if m.phantom == nil {
		return
	}
	ps := m.phantom
	if ps.AttackPhase == phantomAttackPhaseSwoop {
		ps.AttackPhase = phantomAttackPhaseCircle
		ps.Flags &^= phantomFlagOrbitActive
	}
	if ps.Flags&phantomFlagAnchorSet == 0 {
		return
	}
	roll := ctx.nextInt(phantomAnchorStopRand)
	if ctx.w == nil {
		return
	}
	if gy, ok := ctx.w.GroundYLoaded(int(ps.AnchorX), int(ps.AnchorZ)); ok {
		ps.AnchorY = int32(int(gy) + phantomAnchorStopMin + roll)
	}
}

func phantomFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	ps := m.phantomState()
	if ps.AttackPhase == phantomAttackPhaseSwoop {
		phantomSweepTick(ctx, nearest)
		return
	}
	if ps.NextSweepTicks > 0 {
		ps.NextSweepTicks--
	}
	if ps.NextSweepTicks <= 0 {
		ps.AttackPhase = phantomAttackPhaseSwoop
		phantomSetAnchorAboveTarget(ctx, nearest)
		ps.NextSweepTicks = int32((phantomSweepTicksBase + ctx.nextInt(phantomSweepTicksRand)) * phantomSweepTicksScale)
		ps.Flags &^= phantomFlagOrbitActive
		m.WasInRange = false
		phantomSweepTick(ctx, nearest)
		return
	}
	phantomCircleTick(ctx)
}

func phantomSweepTick(ctx *aiContext, nearest *session) {
	if ctx == nil || ctx.m == nil || nearest == nil {
		return
	}
	m := ctx.m
	ps := m.phantomState()
	px, py, pz, _, _ := nearest.playerPosition()
	ps.TargetX, ps.TargetY, ps.TargetZ = px, py+1, pz
	inRange := ctx.senses.nearestDistance <= 2.2 && math.Abs(py-m.Y) <= 2
	if inRange {
		if !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = true
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			ctx.attackPlayer(nearest, ctx.stats.damage)
			ps.AttackPhase = phantomAttackPhaseCircle
			ps.Flags &^= phantomFlagOrbitActive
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
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	ps := m.phantomState()
	if ps.Flags&phantomFlagOrbitActive == 0 {
		phantomCircleStart(ctx)
	}
	if ctx.nextInt(phantomOrbitHeightDelay) == 0 {
		ps.Height = phantomOrbitMinHeight + ctx.randomFloat()*phantomOrbitHeightRange
	}
	if ctx.nextInt(phantomOrbitDistanceDelay) == 0 {
		ps.Distance++
		if ps.Distance > phantomOrbitMaxDistance {
			ps.Distance = phantomOrbitMinDistance
			ps.Clockwise = -ps.Clockwise
		}
	}
	if ctx.nextInt(phantomOrbitAngleDelay) == 0 {
		ps.Angle = ctx.randomFloat() * 2 * math.Pi
		phantomSelectNext(ctx)
	}
	if phantomTouchingTarget(m) {
		phantomSelectNext(ctx)
	}
	if ctx.w != nil {
		bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
		if ps.TargetY < m.Y && !ctx.s.isAirState(ctx.w.BlockAtNoLoad(bx, by-1, bz)) {
			if ps.Height < 1 {
				ps.Height = 1
			}
			phantomSelectNext(ctx)
		}
		if ps.TargetY > m.Y && !ctx.s.isAirState(ctx.w.BlockAtNoLoad(bx, by+1, bz)) {
			if ps.Height > -1 {
				ps.Height = -1
			}
			phantomSelectNext(ctx)
		}
	}
	moved := ctx.s.moveFlyingMobTowardWorld(ctx.w, m,
		ps.TargetX, ps.TargetY, ps.TargetZ, ctx.stats.walkSpeed)
	finishBrainAction(ctx, true, moved)
}

func phantomCircleStart(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	ps := m.phantomState()
	ps.Distance = phantomOrbitMinDistance + ctx.randomFloat()*(phantomOrbitMaxDistance-phantomOrbitMinDistance)
	ps.Height = phantomOrbitMinHeight + ctx.randomFloat()*phantomOrbitHeightRange
	if ctx.random()&1 != 0 {
		ps.Clockwise = 1
	} else {
		ps.Clockwise = -1
	}
	phantomEnsureAnchor(ctx)
	ps.Flags |= phantomFlagOrbitActive
	phantomSelectNext(ctx)
}

func phantomEnsureAnchor(ctx *aiContext) *mobPhantomState {
	if ctx == nil || ctx.m == nil {
		return nil
	}
	m := ctx.m
	ps := m.phantomState()
	if ps.Flags&phantomFlagAnchorSet != 0 {
		return ps
	}
	ps.AnchorX = int32(math.Floor(m.X))
	ps.AnchorY = int32(math.Floor(m.Y)) + 5
	ps.AnchorZ = int32(math.Floor(m.Z))
	ps.Flags |= phantomFlagAnchorSet
	return ps
}

func phantomSetAnchorAboveTarget(ctx *aiContext, nearest *session) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if nearest == nil || m.phantom == nil || m.phantom.Flags&phantomFlagAnchorSet == 0 {
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	ax := int32(math.Floor(px))
	ay := int(math.Floor(py)) + phantomAnchorAboveTargetMin + ctx.nextInt(phantomAnchorAboveTargetRand)
	az := int32(math.Floor(pz))
	if ay < world.SeaLevel {
		ay = world.SeaLevel + 1
	}
	m.phantom.AnchorX, m.phantom.AnchorY, m.phantom.AnchorZ = ax, int32(ay), az
}

func phantomSelectNext(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	ps := phantomEnsureAnchor(ctx)
	if ps == nil {
		return
	}
	ps.Angle += ps.Clockwise * phantomOrbitAngleStepDeg * float32(math.Pi/180.0)
	ps.TargetX = float64(ps.AnchorX) + float64(ps.Distance)*float64(math.Cos(float64(ps.Angle)))
	ps.TargetY = float64(ps.AnchorY) - 4 + float64(ps.Height)
	ps.TargetZ = float64(ps.AnchorZ) + float64(ps.Distance)*float64(math.Sin(float64(ps.Angle)))
}

func phantomTouchingTarget(m *mob) bool {
	if m == nil || m.phantom == nil {
		return false
	}
	ps := m.phantom
	dx, dy, dz := ps.TargetX-m.X, ps.TargetY-m.Y, ps.TargetZ-m.Z
	return dx*dx+dy*dy+dz*dz < 4
}

func phantomPanicCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.PanicTicks > 0
}

func phantomPanicTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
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
