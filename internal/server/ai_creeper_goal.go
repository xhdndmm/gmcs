//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 2.5：苦力怕（mobCreeper）Goal/Selector 迁移。
// 目标选择、猫/豹猫躲避、3 格内开始膨胀、3–7 格保持、>7 格或失去视线
// 逐 tick 衰减、30 tick 引信爆炸，以及破土/音乐唱片等副作用队列均保持
// 与 legacy 路径等价（侧向走位/爆炸后移除去由 pending 队列在锁外结算）。

var (
	creeperTargetGoal = &goalCreeperTarget{}
	creeperCoreGoal   = &goalCreeperCore{}
)

func init() {
	registerGoalMob(mobCreeper, []aiGoal{creeperCoreGoal}, []aiGoal{creeperTargetGoal})
}

type goalCreeperTarget struct{}

func (*goalCreeperTarget) Priority() int    { return 0 }
func (*goalCreeperTarget) Flags() goalFlags { return goalTarget }

func resolveCreeperTarget(ctx *aiContext) (*session, float64) {
	if ctx == nil || ctx.m == nil {
		return nil, 0
	}
	m, stats := ctx.m, ctx.stats
	nearest := ctx.senses.nearest
	nearestDistance := ctx.senses.nearestDistance
	if ctx.senses.retained != nil && ctx.senses.retainedDistance <= stats.followRange {
		nearest = ctx.senses.retained
		nearestDistance = ctx.senses.retainedDistance
	}
	if ctx.senses.attackerPlayer != nil && ctx.senses.attackerDistance <= stats.followRange {
		nearest = ctx.senses.attackerPlayer
		nearestDistance = ctx.senses.attackerDistance
	}
	if stats.passive || (mobNeutralUntilProvoked(m.Kind) && !m.Angry) {
		nearest = nil
		nearestDistance = 0
	}
	return nearest, nearestDistance
}

func (g *goalCreeperTarget) apply(ctx *aiContext) {
	player, distance := resolveCreeperTarget(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
}

func (*goalCreeperTarget) CanUse(ctx *aiContext) bool {
	player, _ := resolveCreeperTarget(ctx)
	return player != nil
}
func (g *goalCreeperTarget) CanContinue(ctx *aiContext) bool { return g.CanUse(ctx) }
func (g *goalCreeperTarget) Start(ctx *aiContext)            { g.apply(ctx) }
func (g *goalCreeperTarget) Tick(ctx *aiContext)             { g.apply(ctx) }
func (*goalCreeperTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget = nil
	ctx.playerTargetDistance = 0
}

type goalCreeperCore struct{}

func (*goalCreeperCore) Priority() int               { return 0 }
func (*goalCreeperCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalCreeperCore) CanUse(*aiContext) bool      { return true }
func (*goalCreeperCore) CanContinue(*aiContext) bool { return true }
func (*goalCreeperCore) Stop(*aiContext)             {}

func (g *goalCreeperCore) Start(ctx *aiContext) { g.step(ctx) }
func (g *goalCreeperCore) Tick(ctx *aiContext)  { g.step(ctx) }

func (g *goalCreeperCore) step(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead || ctx.m.NoAI {
		return
	}
	m := ctx.m
	if ctx.playerTarget != nil {
		m.TargetName = ctx.playerTarget.name
	} else {
		m.TargetName = ""
	}
	// 原版苦力怕躲避猫/豹猫：未点燃时 6 格内发现猫/豹猫先远离；已点燃保持
	// 引信。legacy 在此分支提前返回，只同步移动并递减冷却。
	if moved, handled := ctx.s.tickCreeperAvoidCats(ctx.w, m, ctx.stats); handled {
		if moved {
			ctx.queueMove()
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		return
	}
	attemptedMove := false
	moved := false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		hasSight := math.Abs(py-m.Y) < 3 &&
			attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		previousSwell := m.Fuse
		swell, primed, exploded := creeperSwellStep(m, ctx.playerTargetDistance, hasSight)
		if primed {
			ctx.q.priming = append(ctx.q.priming, pendingPriming{
				mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
			})
		}
		if exploded {
			delete(ctx.s.mobs, m.ID)
			ctx.q.removals = append(ctx.q.removals, m.ID)
			ctx.q.explosions = append(ctx.q.explosions, pendingExplosion{
				mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z,
				charged: m.Charged,
			})
			return
		}
		// 正在膨胀或保持膨胀时站定；未进入膨胀/正在衰减时继续接近目标。
		if swell <= previousSwell {
			attemptedMove = true
			moved = ctx.navigateCore(px, py, pz, ctx.stats.walkSpeed)
		}
	} else {
		if m.Sitting {
			m.WanderTicks = 0
		} else {
			followingParent := false
			if m.Baby {
				if parent := ctx.s.findParentLocked(m); parent != nil {
					if distance := math.Hypot(parent.X-m.X, parent.Z-m.Z); distance > 3 {
						attemptedMove = true
						moved = ctx.navigateCore(parent.X, parent.Y, parent.Z, ctx.stats.walkSpeed)
						followingParent = true
					}
				}
			}
			if !followingParent {
				m.WanderTicks--
				if m.WanderTicks <= 0 {
					m.WanderTicks = 40 + int(ctx.random()%80)
					angle := float64(ctx.random()%6283185) / 1000000
					m.WanderX = m.X + math.Cos(angle)*6
					m.WanderZ = m.Z + math.Sin(angle)*6
				}
				attemptedMove = true
				moved = ctx.navigateCore(m.WanderX, m.Y, m.WanderZ, mobWanderSpeed)
			}
		}
	}
	ctx.attemptedMove = attemptedMove
	ctx.moved = moved
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attemptedMove && !ctx.stats.aquatic {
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
