//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Phase 3.3b：中立陆生生物（熊猫/北极熊/山羊/狼）的 Goal/Selector 迁移。
// 目标选择复刻 legacy 的 retained/attacker/中立/主人保护覆盖顺序；行为
// 复刻默认近战（含山羊冲撞）、无目标游荡与公共尾部。

var (
	neutralTargetGoal = &goalNeutralTarget{}
	neutralMeleeCore  = &goalNeutralMeleeCore{}
	goatCoreGoal      = &goalGoatCore{}
	wolfCoreGoal      = &goalWolfCore{}
	beeCoreGoal       = &goalBeeCore{}
	ironGolemTarget   = &goalIronGolemTarget{}
	ironGolemCore     = &goalIronGolemCore{}
	snowGolemTarget   = &goalSnowGolemTarget{}
	snowGolemCore     = &goalSnowGolemCore{}
	llamaCoreGoal     = &goalLlamaCore{}
)

func init() {
	registerGoalMob(mobPanda, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobPolarBear, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobGoat, []aiGoal{goatCoreGoal}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobWolf, []aiGoal{wolfCoreGoal}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobEnderman, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobBee, []aiGoal{beeCoreGoal}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobIronGolem, []aiGoal{ironGolemCore}, []aiGoal{ironGolemTarget})
	registerGoalMob(mobSnowGolem, []aiGoal{snowGolemCore}, []aiGoal{snowGolemTarget})
	registerGoalMob(mobLlama, []aiGoal{llamaCoreGoal}, []aiGoal{neutralTargetGoal})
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

type goalBeeCore struct{}

func (*goalBeeCore) Priority() int               { return 0 }
func (*goalBeeCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalBeeCore) CanUse(*aiContext) bool      { return true }
func (*goalBeeCore) CanContinue(*aiContext) bool { return true }
func (*goalBeeCore) Stop(*aiContext)             {}
func (g *goalBeeCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalBeeCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalBeeCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	m := ctx.m
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		inRange := ctx.playerTargetDistance <= 2.2 && math.Abs(py-m.Y) <= 2 &&
			!(m.Kind == mobBee && m.BeeStung)
		if inRange && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = inRange
		if inRange && m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldown
			if m.Kind == mobBee {
				m.beeSting()
			}
			ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
				mobID: m.ID, dim: m.Dim, player: ctx.playerTarget, damage: ctx.stats.damage,
				name: ctx.stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
			})
		} else if !inRange {
			attemptedMove = true
			moved = ctx.s.moveFlyingMobToward(m, px, py+1, pz, ctx.stats.walkSpeed)
		}
	} else {
		passiveResetDoor(ctx)
		if m.Kind == mobBee && ctx.s.tickBee(ctx.w, m) {
			attemptedMove = true
			moved = true
		} else {
			m.Yaw += 2
		}
	}
	passiveTail(ctx, attemptedMove, moved)
}

// ensureIronGolemTargets 复刻 legacy pre-hook 铁傀儡敌对生物目标 + 通用
// 中立玩家目标。
func ensureIronGolemTargets(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.targetsResolved {
		return
	}
	player, distance := resolveNeutralTargets(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
	ctx.mobPrey = nil
	if ctx.s != nil {
		ctx.mobPrey = ctx.s.ironGolemTargetLocked(ctx.m)
	}
	ctx.targetsResolved = true
}

type goalIronGolemTarget struct{}

func (*goalIronGolemTarget) Priority() int               { return 0 }
func (*goalIronGolemTarget) Flags() goalFlags            { return goalTarget }
func (*goalIronGolemTarget) CanUse(*aiContext) bool      { return true }
func (*goalIronGolemTarget) CanContinue(*aiContext) bool { return true }
func (g *goalIronGolemTarget) Start(ctx *aiContext)      { ensureIronGolemTargets(ctx) }
func (g *goalIronGolemTarget) Tick(ctx *aiContext)       { ensureIronGolemTargets(ctx) }
func (g *goalIronGolemTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget, ctx.playerTargetDistance, ctx.mobPrey = nil, 0, nil
}

type goalIronGolemCore struct{}

func (*goalIronGolemCore) Priority() int               { return 0 }
func (*goalIronGolemCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalIronGolemCore) CanUse(*aiContext) bool      { return true }
func (*goalIronGolemCore) CanContinue(*aiContext) bool { return true }
func (*goalIronGolemCore) Stop(*aiContext)             {}
func (g *goalIronGolemCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalIronGolemCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalIronGolemCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureIronGolemTargets(ctx)
	m := ctx.m
	if prey := ctx.mobPrey; prey != nil {
		tx, ty, tz := prey.X, prey.Y, prey.Z
		distance := math.Hypot(tx-m.X, tz-m.Z)
		if distance <= 2.2 && math.Abs(ty-m.Y) <= 2 {
			if m.AttackCooldown > 0 {
				m.AttackCooldown--
			}
			if m.AttackCooldown <= 0 &&
				attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
				m.AttackCooldown = mobAttackCooldown
				m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
				var env mobEnvironment
				ctx.s.damageMobFrom(m, prey, ctx.stats.damage, ctx.s.mobAttackDamageTypeID, &env)
				ctx.queueEnv(env)
			}
		} else {
			ctx.s.navigateMob(ctx.w, m, tx, ty, tz, ctx.stats.walkSpeed)
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		return
	}
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		attemptedMove, moved = neutralMeleeStep(ctx, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved, false)
	} else {
		passiveResetDoor(ctx)
		if handled, patrolMoved := ctx.s.tickIronGolemPatrol(ctx.w, m, ctx.stats); handled {
			moved = patrolMoved
		} else {
			attemptedMove, moved = passiveDefaultStep(ctx)
		}
	}
	passiveTail(ctx, attemptedMove, moved)
}

func ensureSnowGolemTargets(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.targetsResolved {
		return
	}
	player, distance := resolveNeutralTargets(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
	ctx.mobPrey = nil
	if ctx.s != nil {
		ctx.mobPrey = ctx.s.nearestHostileMobLocked(ctx.m)
	}
	ctx.targetsResolved = true
}

type goalSnowGolemTarget struct{}

func (*goalSnowGolemTarget) Priority() int               { return 0 }
func (*goalSnowGolemTarget) Flags() goalFlags            { return goalTarget }
func (*goalSnowGolemTarget) CanUse(*aiContext) bool      { return true }
func (*goalSnowGolemTarget) CanContinue(*aiContext) bool { return true }
func (g *goalSnowGolemTarget) Start(ctx *aiContext)      { ensureSnowGolemTargets(ctx) }
func (g *goalSnowGolemTarget) Tick(ctx *aiContext)       { ensureSnowGolemTargets(ctx) }
func (g *goalSnowGolemTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget, ctx.playerTargetDistance, ctx.mobPrey = nil, 0, nil
}

type goalSnowGolemCore struct{}

func (*goalSnowGolemCore) Priority() int               { return 0 }
func (*goalSnowGolemCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalSnowGolemCore) CanUse(*aiContext) bool      { return true }
func (*goalSnowGolemCore) CanContinue(*aiContext) bool { return true }
func (*goalSnowGolemCore) Stop(*aiContext)             {}
func (g *goalSnowGolemCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalSnowGolemCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalSnowGolemCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureSnowGolemTargets(ctx)
	m := ctx.m
	if prey := ctx.mobPrey; prey != nil {
		tx, ty, tz := prey.X, prey.Y, prey.Z
		distance := math.Hypot(tx-m.X, tz-m.Z)
		if distance >= 2 && distance <= 12 &&
			attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
			if m.ShootCooldown > 0 {
				m.ShootCooldown--
			}
			if m.ShootCooldown <= 0 {
				m.ShootCooldown = skeletonShootCooldown
				ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
					mobID: m.ID, dim: m.Dim,
					x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
					targetX: tx, targetY: ty + 1.0, targetZ: tz, damage: 1,
					typeID: ctx.s.snowballTypeID, speed: 0.8, name: "a snowball", noDrop: true,
				})
			}
		} else if distance < 2 {
			ctx.s.moveMobAway(ctx.w, m, tx, tz, ctx.stats.walkSpeed)
		} else {
			ctx.s.navigateMob(ctx.w, m, tx, ty, tz, ctx.stats.walkSpeed)
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		return
	}
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		if clear && ctx.playerTargetDistance >= 2 && ctx.playerTargetDistance <= 12 {
			if m.ShootCooldown > 0 {
				m.ShootCooldown--
			}
			if m.ShootCooldown <= 0 {
				m.ShootCooldown = skeletonShootCooldown
				ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
					mobID: m.ID, dim: m.Dim, player: ctx.playerTarget,
					x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
					targetX: px, targetY: py + 1.0, targetZ: pz, damage: 1,
					typeID: ctx.s.snowballTypeID, speed: 0.8, name: "a snowball", noDrop: true,
				})
			}
		} else {
			attemptedMove, moved = neutralRangedFallthroughStep(ctx, ctx.playerTarget, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved)
		}
	} else {
		passiveResetDoor(ctx)
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalLlamaCore struct{}

func (*goalLlamaCore) Priority() int               { return 0 }
func (*goalLlamaCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalLlamaCore) CanUse(*aiContext) bool      { return true }
func (*goalLlamaCore) CanContinue(*aiContext) bool { return true }
func (*goalLlamaCore) Stop(*aiContext)             {}
func (g *goalLlamaCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalLlamaCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalLlamaCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	m := ctx.m
	neutralSetTargetName(ctx)
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		if clear && ctx.playerTargetDistance >= 2 && ctx.playerTargetDistance <= 12 {
			if m.ShootCooldown > 0 {
				m.ShootCooldown--
			}
			if m.ShootCooldown <= 0 {
				m.ShootCooldown = skeletonShootCooldown
				ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
					mobID: m.ID, dim: m.Dim, player: ctx.playerTarget,
					x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
					targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
					typeID: ctx.s.llamaSpitTypeID, speed: 0.7, name: "a llama spit", noDrop: true,
				})
			}
		} else {
			attemptedMove, moved = neutralRangedFallthroughStep(ctx, ctx.playerTarget, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved)
		}
	} else {
		passiveResetDoor(ctx)
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

// neutralRangedFallthroughStep 复刻 legacy 的 switch fallthrough：羊驼/雪傀儡
// 未命中 2–12 格远程条件时会继续执行 WARDEN 与 VEX/BEE 分支。这是 legacy
// 现状（迁移前 trace 覆盖），原样保留以避免行为漂移；后续应作为独立
// bugfix 修正并重新基线。
func neutralRangedFallthroughStep(ctx *aiContext, target *session, px, py, pz, nearestDistance float64,
	attemptedMove, moved bool) (bool, bool) {
	m := ctx.m
	if nearestDistance <= 16 {
		m.WardenAnger = wardenSetAnger(m.WardenAnger + wardenAngerGainNearby)
		if wardenAngerLevelFor(m.WardenAnger) == wardenAngerAngry {
			if m.WardenDarknessCooldown > 0 {
				m.WardenDarknessCooldown--
			} else {
				m.WardenDarknessCooldown = 200
				if packet := target.applyEffect(registry.MobEffectDarkness, 200, 0, false); packet != nil {
					target.tryWrite(packet)
				}
			}
		}
	} else if m.WardenAnger > 0 && ctx.s.worldAge.Load()%wardenAngerDecayInterval == 0 {
		m.WardenAnger = wardenDecayAnger(m.WardenAnger)
	}
	if wardenSonicBoomInRange(nearestDistance, py-m.Y) {
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = wardenSonicBoomCycleTicks
			ctx.q.sonicBooms = append(ctx.q.sonicBooms, pendingSonicBoom{
				mobID: m.ID, dim: m.Dim, player: target,
				x: px, y: py, z: pz,
				damage: wardenSonicBoomDamage, name: "a sonic boom",
				damageTypeID: wardenSonicBoomDamageTypeID(ctx.s.magicDamageTypeID),
				darkness:     true,
			})
		}
		return attemptedMove, moved
	}
	inRange := nearestDistance <= 2.2 && math.Abs(py-m.Y) <= 2 &&
		!(m.Kind == mobBee && m.BeeStung)
	if inRange && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
		m.AttackCooldown = mobAttackWindupTicks
	}
	m.WasInRange = inRange
	if inRange && m.AttackCooldown <= 0 {
		m.AttackCooldown = mobAttackCooldown
		if m.Kind == mobBee {
			m.beeSting()
		}
		ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
			mobID: m.ID, dim: m.Dim, player: target, damage: ctx.stats.damage,
			name: ctx.stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
		})
	} else if !inRange {
		attemptedMove = true
		moved = ctx.s.moveFlyingMobToward(m, px, py+1, pz, ctx.stats.walkSpeed)
	}
	return attemptedMove, moved
}
