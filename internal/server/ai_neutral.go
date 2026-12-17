//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// Phase 3.3b：中立陆生生物（熊猫/北极熊/山羊/狼）的 Goal/Selector 迁移。
// 目标选择复刻 legacy 的 retained/attacker/中立/主人保护覆盖顺序；行为
// 复刻默认近战（含山羊冲撞）、无目标游荡与公共尾部。

var (
	neutralTargetGoal = &goalNeutralTarget{}
	neutralMeleeCore  = &goalNeutralMeleeCore{}
	goatCoreGoal      = &goalGoatCore{}
	wolfCoreGoal      = &goalWolfCore{}
)

func init() {
	registerGoalMob(mobPanda, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobPolarBear, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobGoat, []aiGoal{goatCoreGoal}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobWolf, []aiGoal{wolfCoreGoal}, []aiGoal{neutralTargetGoal})
}

// resolveNeutralTargets 按 legacy 顺序解析玩家目标。
func resolveNeutralTargets(ctx *aiContext) (*session, float64) {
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
	neutral := mobNeutralUntilProvoked(m.Kind) && !m.Angry
	if m.Kind == mobPanda && pandaVariant(m) == pandaGeneAggressive {
		neutral = false
	}
	if stats.passive || neutral {
		nearest = nil
		nearestDistance = 0
	}
	if m.Kind == mobEnderman && !m.Angry {
		if nearest != nil && playerLooksAtMob(nearest, m) {
			m.Angry = true
		} else {
			nearest = nil
			nearestDistance = 0
		}
	}
	if ctx.senses.ownerAttacker != nil && ctx.senses.ownerAttackerDistance <= stats.followRange {
		nearest = ctx.senses.ownerAttacker
		nearestDistance = ctx.senses.ownerAttackerDistance
		m.Angry = true
	} else if ctx.senses.ownerTarget != nil && ctx.senses.ownerTargetDistance <= stats.followRange {
		nearest = ctx.senses.ownerTarget
		nearestDistance = ctx.senses.ownerTargetDistance
		m.Angry = true
	}
	return nearest, nearestDistance
}

func ensureNeutralTargets(ctx *aiContext) {
	if ctx == nil || ctx.targetsResolved {
		return
	}
	player, distance := resolveNeutralTargets(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
	ctx.targetsResolved = true
}

type goalNeutralTarget struct{}

func (*goalNeutralTarget) Priority() int    { return 0 }
func (*goalNeutralTarget) Flags() goalFlags { return goalTarget }

func (g *goalNeutralTarget) apply(ctx *aiContext) { ensureNeutralTargets(ctx) }

func (g *goalNeutralTarget) CanUse(ctx *aiContext) bool {
	ensureNeutralTargets(ctx)
	return ctx != nil && ctx.playerTarget != nil
}

func (g *goalNeutralTarget) CanContinue(ctx *aiContext) bool {
	return g.CanUse(ctx)
}

func (g *goalNeutralTarget) Start(ctx *aiContext) { g.apply(ctx) }
func (g *goalNeutralTarget) Tick(ctx *aiContext)  { g.apply(ctx) }

func (g *goalNeutralTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget = nil
	ctx.playerTargetDistance = 0
}

func neutralSetTargetName(ctx *aiContext) {
	if ctx.playerTarget != nil {
		ctx.m.TargetName = ctx.playerTarget.name
	} else {
		ctx.m.TargetName = ""
	}
}

// neutralMeleeStep 复刻 legacy default 近战分支（含山羊冲撞）。
// attemptedMove/moved 保留调用者（驯服狼跟随主人）的初值。
func neutralMeleeStep(ctx *aiContext, px, py, pz, nearestDistance float64,
	attemptedMove, moved bool, goat bool) (bool, bool) {
	m := ctx.m
	stats := ctx.stats
	moveSpeed := stats.walkSpeed
	damage := stats.damage
	ramHit := false
	if goat {
		ramClear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		ram := goatRamStep(ctx.w, m, nearestDistance, py, ramClear)
		if ram.started {
			ctx.q.ageUps = append(ctx.q.ageUps, goatRamEvent(m, protocol.EntityEventGoatRamStart))
		} else if ram.stopped {
			ctx.q.ageUps = append(ctx.q.ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
		}
		if m.Ramming {
			if m.RamChargeTicks >= goatRamPrepareTicks {
				if m.RamChargeTicks == goatRamPrepareTicks {
					if packet, ok := goatRamSound(m, "minecraft:entity.goat.prepare_ram"); ok {
						ctx.q.ageUps = append(ctx.q.ageUps, packet)
					}
				}
				moveSpeed *= goatRamSpeedMultiplier
				damage *= goatRamDamageMultiplier
				ramHit = true
			} else {
				moveSpeed *= goatRamPrepareSpeedMultiplier
			}
		}
	}
	inAttack := nearestDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
	clear := inAttack && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	if m.Ramming && m.RamChargeTicks < goatRamPrepareTicks {
		clear = false
	}
	if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = clear
	if clear && m.AttackCooldown <= 0 {
		m.AttackCooldown = mobAttackCooldown
		if ramHit {
			m.RamCooldown = ctx.s.goatRamCooldownTicks()
			m.Ramming = false
			m.RamChargeTicks = 0
			ctx.q.ageUps = append(ctx.q.ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
			if packet, ok := goatRamSound(m, "minecraft:entity.goat.ram_impact"); ok {
				ctx.q.ageUps = append(ctx.q.ageUps, packet)
			}
		}
		ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
			mobID: m.ID, dim: m.Dim, player: ctx.playerTarget, damage: damage, ram: ramHit,
			name: stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
		})
	} else if !clear {
		attemptedMove = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, moveSpeed)
	}
	return attemptedMove, moved
}

type goalNeutralMeleeCore struct{}

func (*goalNeutralMeleeCore) Priority() int               { return 0 }
func (*goalNeutralMeleeCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalNeutralMeleeCore) CanUse(*aiContext) bool      { return true }
func (*goalNeutralMeleeCore) CanContinue(*aiContext) bool { return true }
func (*goalNeutralMeleeCore) Stop(*aiContext)             {}
func (g *goalNeutralMeleeCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalNeutralMeleeCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalNeutralMeleeCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		attemptedMove, moved = neutralMeleeStep(ctx, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved, false)
	} else {
		passiveResetDoor(ctx)
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalGoatCore struct{}

func (*goalGoatCore) Priority() int               { return 0 }
func (*goalGoatCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalGoatCore) CanUse(*aiContext) bool      { return true }
func (*goalGoatCore) CanContinue(*aiContext) bool { return true }
func (*goalGoatCore) Stop(*aiContext)             {}
func (g *goalGoatCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalGoatCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalGoatCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	m := ctx.m
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		attemptedMove, moved = neutralMeleeStep(ctx, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved, true)
	} else {
		passiveResetDoor(ctx)
		if m.Ramming {
			ctx.q.ageUps = append(ctx.q.ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
		}
		m.Ramming = false
		m.RamChargeTicks = 0
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalWolfCore struct{}

func (*goalWolfCore) Priority() int               { return 0 }
func (*goalWolfCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalWolfCore) CanUse(*aiContext) bool      { return true }
func (*goalWolfCore) CanContinue(*aiContext) bool { return true }
func (*goalWolfCore) Stop(*aiContext)             {}
func (g *goalWolfCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalWolfCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalWolfCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	m := ctx.m
	if m.Tamed && ctx.senses.ownerPlayer != nil {
		if handled, wolfMoved := ctx.s.tickWolfDefense(ctx.w, m, ctx.senses.ownerPlayer, ctx.stats, &ctx.q.envs); handled {
			if wolfMoved {
				ctx.queueMove()
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			return
		}
	}
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if m.Tamed && !m.Sitting && ctx.senses.ownerPlayer != nil &&
		isTamableMob(m.Kind) && m.Kind != mobZombieNautilus {
		ox, _, oz, _, _ := ctx.senses.ownerPlayer.playerPosition()
		if math.Hypot(ox-m.X, oz-m.Z) > 3 {
			attemptedMove = true
			moved = ctx.s.navigateMob(ctx.w, m, ox, m.Y, oz, ctx.stats.walkSpeed)
		}
	}
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		attemptedMove, moved = neutralMeleeStep(ctx, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved, false)
	} else {
		passiveResetDoor(ctx)
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}
