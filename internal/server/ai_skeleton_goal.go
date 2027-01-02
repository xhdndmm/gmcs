//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 2.4：骷髅家族（mobSkeleton / mobStray / mobBogged / mobWitherSkeleton）
// 的 Goal/Selector 迁移。弓骷髅使用远程射击与侧向走位，凋灵骷髅使用近战；
// 目标选择、无目标游荡、卡住侧移、看向玩家及移动同步顺序与 legacy 一致。

var (
	skeletonTargetGoal = &goalSkeletonTarget{}
	skeletonCoreGoal   = &goalSkeletonCore{}
)

func init() {
	goals := []aiGoal{skeletonCoreGoal}
	targets := []aiGoal{skeletonTargetGoal}
	for _, kind := range []mobKind{mobSkeleton, mobStray, mobBogged, mobWitherSkeleton} {
		registerGoalMob(kind, goals, targets)
	}
}

type goalSkeletonTarget struct{}

func (*goalSkeletonTarget) Priority() int    { return 0 }
func (*goalSkeletonTarget) Flags() goalFlags { return goalTarget }

// resolveSkeletonTarget 按 legacy 顺序计算玩家目标：
// 最近可见玩家；followRange 内的保留目标（TargetName）与 HurtByName 攻击者
// 依次覆盖；中立/被动生物未激怒时清空目标。
func resolveSkeletonTarget(ctx *aiContext) (*session, float64) {
	if ctx == nil || ctx.m == nil {
		return nil, 0
	}
	m, stats := ctx.m, ctx.stats
	if stats.passive || (mobNeutralUntilProvoked(m.Kind) && !m.Angry) {
		return nil, 0
	}
	return selectAITargetPlayer(ctx, nil)
}

func (g *goalSkeletonTarget) apply(ctx *aiContext) {
	player, distance := resolveSkeletonTarget(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
}

func (*goalSkeletonTarget) CanUse(ctx *aiContext) bool {
	player, _ := resolveSkeletonTarget(ctx)
	return player != nil
}

func (g *goalSkeletonTarget) CanContinue(ctx *aiContext) bool { return g.CanUse(ctx) }
func (g *goalSkeletonTarget) Start(ctx *aiContext)            { g.apply(ctx) }
func (g *goalSkeletonTarget) Tick(ctx *aiContext)             { g.apply(ctx) }

func (*goalSkeletonTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget = nil
	ctx.playerTargetDistance = 0
}

type goalSkeletonCore struct{}

func (*goalSkeletonCore) Priority() int               { return 0 }
func (*goalSkeletonCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalSkeletonCore) CanUse(*aiContext) bool      { return true }
func (*goalSkeletonCore) CanContinue(*aiContext) bool { return true }
func (*goalSkeletonCore) Stop(*aiContext)             {}

// Start 与 Tick 执行同一套每 tick 行为：Goal 首次启动的那一 tick 不额外
// Tick，骷髅必须当帧立刻处理目标/移动才能与 legacy 轨迹一致。
func (g *goalSkeletonCore) Start(ctx *aiContext) { g.step(ctx) }
func (g *goalSkeletonCore) Tick(ctx *aiContext)  { g.step(ctx) }

func (g *goalSkeletonCore) step(ctx *aiContext) {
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
		if skeletonBowKind(m.Kind) {
			clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
			switch {
			case clear && ctx.playerTargetDistance >= skeletonMinRange && ctx.playerTargetDistance <= skeletonMaxRange:
				if yaw := float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi); isFiniteFloat32(yaw) {
					m.Yaw = yaw
				}
				if m.ShootCooldown > 0 {
					m.ShootCooldown--
				}
				if m.ShootCooldown <= 0 {
					m.ShootCooldown = skeletonShootCooldown
					ctx.shootArrow(pendingArrow{
						player: ctx.playerTarget,
						x:      m.X, y: m.Y + mobEyeHeight, z: m.Z,
						targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
						potionID: strayArrowPotion(m.Kind), poisonTicks: strayArrowPoisonTicks(m.Kind),
						weaknessTicks: parchedArrowWeaknessTicksFor(m.Kind),
					})
				}
				// Phase 2.4：接线既有侧向走位 helper；不能离开当前站立面。
				if strafeX, strafeZ := skeletonStrafeStep(m, px, pz, ctx.stats.walkSpeed*mobMovementMultiplier(m)); strafeX != 0 || strafeZ != 0 {
					nx, nz := m.X+strafeX, m.Z+strafeZ
					if isFiniteFloat64(nx) && isFiniteFloat64(nz) && ctx.s.insideBorder(nx, nz) {
						if gy, ok := ctx.s.mobGroundY(ctx.w, m, int(math.Floor(nx)), int(math.Floor(nz)), m.Y); ok && isFiniteFloat64(gy) && math.Abs(gy-m.Y) <= 0.5 {
							m.X, m.Y, m.Z = nx, gy, nz
							moved = true
						}
					}
				}
			case clear && ctx.playerTargetDistance < skeletonMinRange:
				attemptedMove = true
				moved = ctx.moveAwayCore(px, pz, ctx.stats.walkSpeed)
			default:
				attemptedMove = true
				moved = ctx.navigateCore(px, py, pz, ctx.stats.walkSpeed)
			}
		} else {
			// 凋灵骷髅：近战分支（与 legacy default 一致）。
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
				moved = ctx.navigateCore(px, py, pz, ctx.stats.walkSpeed)
			}
		}
	} else {
		// 无有效玩家目标：legacy 无目标分支（游荡；骷髅非被动/非坐下）。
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
	// legacy 公共尾部：卡住侧移、冷却递减、看向玩家、位置/朝向同步。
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
