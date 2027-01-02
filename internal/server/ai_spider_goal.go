//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 2.6：蜘蛛家族（mobSpider / mobCaveSpider）Goal/Selector 迁移。
// 普通蜘蛛白天未被激怒时保持中立；夜间/受击或洞穴蜘蛛主动索敌；追击时
// 先尝试贴墙攀爬，再退回地表寻路；近战抬手/冷却与 legacy 一致。

var (
	spiderTargetGoal = &goalSpiderTarget{}
	spiderCoreGoal   = &goalSpiderCore{}
)

func init() {
	goals := []aiGoal{spiderCoreGoal}
	targets := []aiGoal{spiderTargetGoal}
	for _, kind := range []mobKind{mobSpider, mobCaveSpider} {
		registerGoalMob(kind, goals, targets)
	}
}

type goalSpiderTarget struct{}

func (*goalSpiderTarget) Priority() int    { return 0 }
func (*goalSpiderTarget) Flags() goalFlags { return goalTarget }

func resolveSpiderTarget(ctx *aiContext) (*session, float64) {
	if ctx == nil || ctx.m == nil {
		return nil, 0
	}
	m, stats := ctx.m, ctx.stats
	if stats.passive || (mobNeutralUntilProvoked(m.Kind) && !m.Angry) {
		return nil, 0
	}
	// 普通蜘蛛白天（非夜晚）且未被激怒时保持中立；洞穴蜘蛛不适用。
	if m.Kind == mobSpider && !m.Angry && ctx.s != nil && !ctx.s.isNight() {
		return nil, 0
	}
	return selectAITargetPlayer(ctx, nil)
}

func (g *goalSpiderTarget) apply(ctx *aiContext) {
	player, distance := resolveSpiderTarget(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
}

func (*goalSpiderTarget) CanUse(ctx *aiContext) bool {
	player, _ := resolveSpiderTarget(ctx)
	return player != nil
}
func (g *goalSpiderTarget) CanContinue(ctx *aiContext) bool { return g.CanUse(ctx) }
func (g *goalSpiderTarget) Start(ctx *aiContext)            { g.apply(ctx) }
func (g *goalSpiderTarget) Tick(ctx *aiContext)             { g.apply(ctx) }
func (*goalSpiderTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget = nil
	ctx.playerTargetDistance = 0
}

type goalSpiderCore struct{}

func (*goalSpiderCore) Priority() int               { return 0 }
func (*goalSpiderCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalSpiderCore) CanUse(*aiContext) bool      { return true }
func (*goalSpiderCore) CanContinue(*aiContext) bool { return true }
func (*goalSpiderCore) Stop(*aiContext)             {}

func (g *goalSpiderCore) Start(ctx *aiContext) { g.step(ctx) }
func (g *goalSpiderCore) Tick(ctx *aiContext)  { g.step(ctx) }

func (g *goalSpiderCore) step(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead || ctx.m.NoAI {
		return
	}
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	if ctx.playerTarget != nil {
		m.TargetName = ctx.playerTarget.name
	} else {
		m.TargetName = ""
	}
	attemptedMove := false
	moved := false
	if ctx.playerTarget != nil && !ctx.playerTarget.isDead() &&
		isFiniteFloat64(ctx.playerTargetDistance) && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			return
		}
		inAttack := ctx.playerTargetDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
		clear := inAttack && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = clear
		if clear && m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			ctx.attackPlayer(ctx.playerTarget, ctx.stats.damage)
		} else if !clear {
			attemptedMove = true
			moved = spiderChase(ctx, px, py, pz)
		}
	} else {
		if m.Sitting {
			m.WanderTicks = 0
		} else {
			followingParent := false
			if m.Baby {
				if parent := ctx.s.findParentLocked(m); parent != nil && !parent.Dead &&
					isFiniteFloat64(parent.X) && isFiniteFloat64(parent.Y) && isFiniteFloat64(parent.Z) {
					if distance := math.Hypot(parent.X-m.X, parent.Z-m.Z); isFiniteFloat64(distance) && distance > 3 {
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
				if isFiniteFloat64(m.WanderX) && isFiniteFloat64(m.WanderZ) {
					attemptedMove = true
					moved = ctx.navigateCore(m.WanderX, m.Y, m.WanderZ, mobWanderSpeed)
				}
			}
		}
	}
	ctx.attemptedMove = attemptedMove
	ctx.moved = moved
	// legacy tickMobs 在后置阶段调用 tickEndermanLeaveBlockLocked 时，其参数
	// s.nextRandom() 会先求值，因此每只生物每 tick 都消耗一次随机数。
	// Goal 路径在公共尾部之前接管，这里保留蜘蛛相同的随机流消费，避免与
	// 同帧其它生物的 RNG 顺序发生漂移。
	_ = ctx.s.nextRandom()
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

// spiderChase 先朝目标方向探测贴墙攀爬（避免 navigateMob 先把蜘蛛吸附回
// 地面导致已开始的攀爬断开），失败后再恢复原朝向走地表 A*。
func spiderChase(ctx *aiContext, x, y, z float64) bool {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead {
		return false
	}
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return false
	}
	m := ctx.m
	oldYaw := m.Yaw
	if dx, dz := x-m.X, z-m.Z; dx != 0 || dz != 0 {
		if yaw := float32(math.Atan2(-dx, dz) * 180 / math.Pi); isFiniteFloat32(yaw) {
			m.Yaw = yaw
		}
	}
	if ctx.s.spiderClimbStep(ctx.w, m) {
		return true
	}
	m.Yaw = oldYaw
	return ctx.navigateCore(x, y, z, ctx.stats.walkSpeed)
}
