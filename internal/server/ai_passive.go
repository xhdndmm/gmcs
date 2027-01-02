//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 3：被动/中立生物（Goal/Selector）。
//
// 繁殖（LoveTicks/BreedCooldown）仍在 tickMobs 的共享前置逻辑中执行，迁移后
// 仍会先于本文件的 Goal 运行。本文件接管 legacy 无目标分支与公共尾部：
// panic、幼年跟随、随机游荡、坐下/跳跃暂停、卡住侧移、看向玩家与同步。
//
// Phase 3.1：通用被动陆生动物。
// Phase 3.2：被动特殊状态（狐狸睡眠/嗅探兽/犰狳/村民日程）、水生被动
// （仅海龟；鱼群/河豚保留 Phase 6.1 Brain）、飞行被动（蝙蝠/快乐恶魂）、
// 流浪商人与商队羊驼。

var (
	passiveCoreGoal   = &goalPassiveCore{}
	aquaticCoreGoal   = &goalAquaticCore{}
	foxCoreGoal       = &goalFoxCore{}
	snifferCoreGoal   = &goalSnifferCore{}
	armadilloCoreGoal = &goalArmadilloCore{}
	villagerCoreGoal  = &goalVillagerCore{}
	batCoreGoal       = &goalBatCore{}
	flyingHoverGoal   = &goalFlyingHover{}
	catCoreGoal       = &goalCatCore{}
	ocelotCoreGoal    = &goalOcelotCore{}
	parrotCoreGoal    = &goalParrotCore{}

	passiveLandKinds = []mobKind{
		mobCow, mobPig, mobSheep, mobChicken, mobMooshroom,
		mobHorse, mobDonkey, mobMule, mobSkeletonHorse, mobZombieHorse, mobCamel,
		mobCamelHusk, mobStrider, mobRabbit, mobWanderingTrader, mobTraderLlama,
	}
	// 普通鱼群与河豚已在 Phase 6.1 迁移到 Brain/Activity（ai_brain_fish.go），
	// 此处仅保留由 Goal 驱动的海龟，避免同一 mobKind 重复注册。
	aquaticPassiveKinds = []mobKind{
		mobTurtle,
	}
)

func init() {
	for _, kind := range passiveLandKinds {
		registerGoalMob(kind, []aiGoal{passiveCoreGoal}, nil)
	}
	for _, kind := range aquaticPassiveKinds {
		registerGoalMob(kind, []aiGoal{aquaticCoreGoal}, nil)
	}
	registerGoalMob(mobFox, []aiGoal{foxCoreGoal}, nil)
	registerGoalMob(mobSniffer, []aiGoal{snifferCoreGoal}, nil)
	registerGoalMob(mobArmadillo, []aiGoal{armadilloCoreGoal}, nil)
	registerGoalMob(mobVillager, []aiGoal{villagerCoreGoal}, nil)
	registerGoalMob(mobBat, []aiGoal{batCoreGoal}, nil)
	registerGoalMob(mobHappyGhast, []aiGoal{flyingHoverGoal}, nil)
	registerGoalMob(mobCat, []aiGoal{catCoreGoal}, nil)
	registerGoalMob(mobOcelot, []aiGoal{ocelotCoreGoal}, nil)
	registerGoalMob(mobParrot, []aiGoal{parrotCoreGoal}, nil)
}

// ---------------------------------------------------------------------------
// 公共步骤：legacy 无目标分支的公共部分按原顺序拆成三个 helper。
// ---------------------------------------------------------------------------

func passiveResetDoor(ctx *aiContext) {
	if packets := ctx.s.resetZombieDoorBreakLocked(ctx.m); len(packets) > 0 {
		ctx.q.doorBreakPackets = append(ctx.q.doorBreakPackets, packets...)
	}
}

func passivePanicStep(ctx *aiContext) (attemptedMove, moved bool) {
	m := ctx.m
	m.PanicTicks--
	return true, ctx.s.fleeMob(ctx.w, m, ctx.stats.walkSpeed*mobPanicSpeed)
}

// passiveDefaultStep 复刻 legacy default 分支：女巫饮用速度/坐下/幼年跟随/
// 随机游荡。调用方负责 panic 判断。
func passiveDefaultStep(ctx *aiContext) (attemptedMove, moved bool) {
	m, stats := ctx.m, ctx.stats
	if witchDrinkSpeedScale(m) == 0 {
		// 女巫自饮期间移动速度为 0；被动种类不会走到这里，保留分支以
		// 防未来复用 core。
		m.WanderTicks = 0
		return false, false
	}
	if m.Sitting || (m.Kind == mobRabbit && m.PandaHopVelocity != 0) ||
		(m.Kind == mobPanda &&
			(m.PandaFlags&(pandaFlagSitting|pandaFlagOnBack) != 0 || m.PandaHopVelocity != 0)) {
		// 坐下/仰卧/跳跃期间不驱动 AI 水平移动，避免与垂直同步冲突。
		m.WanderTicks = 0
		return false, false
	}
	if m.Baby {
		if parent := ctx.s.findParentLocked(m); parent != nil {
			dx, dz := parent.X-m.X, parent.Z-m.Z
			if dx*dx+dz*dz > 9 {
				return true, ctx.s.navigateMob(ctx.w, m, parent.X, parent.Y, parent.Z, stats.walkSpeed)
			}
		}
	}
	m.WanderTicks--
	if m.WanderTicks <= 0 {
		m.WanderTicks = 40 + int(ctx.random()%80)
		angle := float64(ctx.random()%6283185) / 1000000
		m.WanderX = m.X + math.Cos(angle)*6
		m.WanderZ = m.Z + math.Sin(angle)*6
	}
	wanderSpeed := mobWanderSpeed
	if m.Kind == mobStrider && m.StriderCold {
		wanderSpeed *= striderColdSpeedMultiplier
	}
	return true, ctx.s.navigateMob(ctx.w, m, m.WanderX, m.Y, m.WanderZ, wanderSpeed)
}

// passiveTail 复刻 legacy AI 之后的公共尾部。所有迁移 Goal 都必须调用它，
// 包括末影人 teleport/carry/leave（leave 在 kind 判断前消耗一次 RNG）。
func passiveTail(ctx *aiContext, attemptedMove, moved bool) {
	m, stats := ctx.m, ctx.stats

	if env, teleported := ctx.s.tickEndermanTeleport(m); teleported {
		ctx.queueEnv(env)
		moved = true
	}
	if env, picked := ctx.s.tickEndermanCarry(ctx.w, m, &ctx.q.endermanCarryChanges); picked {
		ctx.queueEnv(env)
	}
	if place, placed := ctx.s.tickEndermanLeaveBlockLocked(ctx.w, m, ctx.players); placed {
		ctx.q.endermanBlockPlaces = append(ctx.q.endermanBlockPlaces, place)
	}

	// 兔子跳跃与熊猫共用垂直跳跃字段（legacy 在 AI 之后、卡住判定之前）。
	if m.Kind == mobRabbit && ctx.s.tickRabbitHop(m, moved) {
		moved = true
	}

	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attemptedMove && !stats.aquatic {
		m.StuckTicks++
		if m.StuckTicks >= mobStuckTicks {
			m.StuckTicks = 0
			moved = ctx.sideStepCore()
		}
	}

	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	rotated := false
	if !moved && !ctx.fluidMoved && !(m.Kind == mobBat && m.BatResting) {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if moved || ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}

	ctx.attemptedMove = attemptedMove
	ctx.moved = moved
}

// ---------------------------------------------------------------------------
// 各类 Goal：Priority 0、Flags move|look|jump；Start/Tick 同帧执行。
// ---------------------------------------------------------------------------

type goalPassiveCore struct{}

func (*goalPassiveCore) Priority() int               { return 0 }
func (*goalPassiveCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalPassiveCore) CanUse(*aiContext) bool      { return true }
func (*goalPassiveCore) CanContinue(*aiContext) bool { return true }
func (*goalPassiveCore) Stop(*aiContext)             {}
func (g *goalPassiveCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalPassiveCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalPassiveCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	if ctx.stats.passive && m.PanicTicks > 0 {
		attemptedMove, moved = passivePanicStep(ctx)
	} else {
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalAquaticCore struct{}

func (*goalAquaticCore) Priority() int               { return 0 }
func (*goalAquaticCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalAquaticCore) CanUse(*aiContext) bool      { return true }
func (*goalAquaticCore) CanContinue(*aiContext) bool { return true }
func (*goalAquaticCore) Stop(*aiContext)             {}
func (g *goalAquaticCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalAquaticCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalAquaticCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	swimSpeed := ctx.stats.walkSpeed
	if m.PanicTicks > 0 {
		m.PanicTicks--
		swimSpeed *= mobPanicSpeed
	}
	passiveTail(ctx, true, ctx.s.swimMob(ctx.w, m, swimSpeed))
}

type goalFoxCore struct{}

func (*goalFoxCore) Priority() int               { return 0 }
func (*goalFoxCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalFoxCore) CanUse(*aiContext) bool      { return true }
func (*goalFoxCore) CanContinue(*aiContext) bool { return true }
func (*goalFoxCore) Stop(*aiContext)             {}
func (g *goalFoxCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalFoxCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalFoxCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	switch {
	case m.Kind == mobFox && m.FoxSleeping:
		m.WanderTicks = 0
	case ctx.stats.passive && m.PanicTicks > 0:
		attemptedMove, moved = passivePanicStep(ctx)
	default:
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalSnifferCore struct{}

func (*goalSnifferCore) Priority() int               { return 0 }
func (*goalSnifferCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalSnifferCore) CanUse(*aiContext) bool      { return true }
func (*goalSnifferCore) CanContinue(*aiContext) bool { return true }
func (*goalSnifferCore) Stop(*aiContext)             {}
func (g *goalSnifferCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalSnifferCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalSnifferCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	if m.Kind == mobSniffer && ctx.s.tickSniffer(ctx.w, m, &ctx.q.snifferDigs) {
		// 嗅探/挖掘动画期间原地不动。
	} else if ctx.stats.passive && m.PanicTicks > 0 {
		attemptedMove, moved = passivePanicStep(ctx)
	} else {
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalArmadilloCore struct{}

func (*goalArmadilloCore) Priority() int               { return 0 }
func (*goalArmadilloCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalArmadilloCore) CanUse(*aiContext) bool      { return true }
func (*goalArmadilloCore) CanContinue(*aiContext) bool { return true }
func (*goalArmadilloCore) Stop(*aiContext)             {}
func (g *goalArmadilloCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalArmadilloCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalArmadilloCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	switch {
	case m.Kind == mobArmadillo && m.ArmadilloState != armadilloIdle:
		// 蜷缩/窥视/展开动画期间停止游荡与逃跑，但 PanicTicks 仍递减。
		if m.PanicTicks > 0 {
			m.PanicTicks--
		}
		m.WanderTicks = 0
	case ctx.stats.passive && m.PanicTicks > 0:
		attemptedMove, moved = passivePanicStep(ctx)
	default:
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalVillagerCore struct{}

func (*goalVillagerCore) Priority() int               { return 0 }
func (*goalVillagerCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalVillagerCore) CanUse(*aiContext) bool      { return true }
func (*goalVillagerCore) CanContinue(*aiContext) bool { return true }
func (*goalVillagerCore) Stop(*aiContext)             {}
func (g *goalVillagerCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalVillagerCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalVillagerCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	handled := false
	if m.Kind == mobVillager && m.PanicTicks == 0 {
		handled, moved = ctx.s.tickVillagerSchedule(ctx.w, m, ctx.stats)
	}
	if !handled {
		if ctx.stats.passive && m.PanicTicks > 0 {
			attemptedMove, moved = passivePanicStep(ctx)
		} else {
			attemptedMove, moved = passiveDefaultStep(ctx)
		}
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalBatCore struct{}

func (*goalBatCore) Priority() int               { return 0 }
func (*goalBatCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalBatCore) CanUse(*aiContext) bool      { return true }
func (*goalBatCore) CanContinue(*aiContext) bool { return true }
func (*goalBatCore) Stop(*aiContext)             {}
func (g *goalBatCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalBatCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalBatCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	var batPackets [][]byte
	if ctx.s.tickBat(m, ctx.w, ctx.senses.nearestPlayerDistanceSq, &batPackets) {
		ctx.queueMove()
	}
	if len(batPackets) > 0 {
		ctx.queueEnv(mobEnvironment{
			dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z, packets: batPackets,
		})
	}
	if !m.BatResting {
		m.Yaw += 2
	}
	passiveTail(ctx, false, false)
}

type goalFlyingHover struct{}

func (*goalFlyingHover) Priority() int               { return 0 }
func (*goalFlyingHover) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalFlyingHover) CanUse(*aiContext) bool      { return true }
func (*goalFlyingHover) CanContinue(*aiContext) bool { return true }
func (*goalFlyingHover) Stop(*aiContext)             {}
func (g *goalFlyingHover) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalFlyingHover) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalFlyingHover) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	passiveResetDoor(ctx)
	m.Yaw += 2
	passiveTail(ctx, false, false)
}

type goalCatCore struct{}

func (*goalCatCore) Priority() int               { return 0 }
func (*goalCatCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalCatCore) CanUse(*aiContext) bool      { return true }
func (*goalCatCore) CanContinue(*aiContext) bool { return true }
func (*goalCatCore) Stop(*aiContext)             {}
func (g *goalCatCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalCatCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalCatCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	attemptedMove, moved := false, false
	if m.Tamed && !m.Sitting && ctx.senses.ownerPlayer != nil &&
		ctx.senses.ownerPlayer.isJoined() && !ctx.senses.ownerPlayer.isDead() &&
		ctx.senses.ownerPlayer.dimensionID() == m.Dim &&
		m.Kind < mobKindCount && r1804TamableNotZombieNautilus()[m.Kind] {
		ox, _, oz, _, _ := ctx.senses.ownerPlayer.playerPosition()
		dx, dz := ox-m.X, oz-m.Z
		if dx*dx+dz*dz > 9 {
			attemptedMove = true
			moved = ctx.s.navigateMob(ctx.w, m, ox, m.Y, oz, ctx.stats.walkSpeed)
		}
	}
	passiveResetDoor(ctx)
	if ctx.stats.passive && m.PanicTicks > 0 {
		attemptedMove, moved = passivePanicStep(ctx)
	} else {
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalOcelotCore struct{}

func (*goalOcelotCore) Priority() int               { return 0 }
func (*goalOcelotCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalOcelotCore) CanUse(*aiContext) bool      { return true }
func (*goalOcelotCore) CanContinue(*aiContext) bool { return true }
func (*goalOcelotCore) Stop(*aiContext)             {}
func (g *goalOcelotCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalOcelotCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalOcelotCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	attemptedMove, moved := false, false
	if m.Tamed && !m.Sitting && ctx.senses.ownerPlayer != nil &&
		ctx.senses.ownerPlayer.isJoined() && !ctx.senses.ownerPlayer.isDead() &&
		ctx.senses.ownerPlayer.dimensionID() == m.Dim &&
		m.Kind < mobKindCount && r1804TamableNotZombieNautilus()[m.Kind] {
		ox, _, oz, _, _ := ctx.senses.ownerPlayer.playerPosition()
		dx, dz := ox-m.X, oz-m.Z
		if dx*dx+dz*dz > 9 {
			attemptedMove = true
			moved = ctx.s.navigateMob(ctx.w, m, ox, m.Y, oz, ctx.stats.walkSpeed)
		}
	}
	if handled, avoidMoved := ctx.s.tickOcelotAvoid(ctx.w, m, ctx.targets, ctx.stats); handled {
		if avoidMoved {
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
	passiveResetDoor(ctx)
	if ctx.stats.passive && m.PanicTicks > 0 {
		attemptedMove, moved = passivePanicStep(ctx)
	} else {
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

type goalParrotCore struct{}

func (*goalParrotCore) Priority() int               { return 0 }
func (*goalParrotCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalParrotCore) CanUse(*aiContext) bool      { return true }
func (*goalParrotCore) CanContinue(*aiContext) bool { return true }
func (*goalParrotCore) Stop(*aiContext)             {}
func (g *goalParrotCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalParrotCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalParrotCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	m.TargetName = ""
	if m.ParrotShoulderCooldown > 0 {
		m.ParrotShoulderCooldown--
	}
	attemptedMove, moved := false, false
	if m.Tamed && !m.Sitting && ctx.senses.ownerPlayer != nil &&
		ctx.senses.ownerPlayer.isJoined() && !ctx.senses.ownerPlayer.isDead() &&
		ctx.senses.ownerPlayer.dimensionID() == m.Dim &&
		m.Kind < mobKindCount && r1804TamableNotZombieNautilus()[m.Kind] {
		owner := ctx.senses.ownerPlayer
		ox, oy, oz, _, _ := owner.playerPosition()
		dx, dz := ox-m.X, oz-m.Z
		distSq := dx*dx + dz*dz
		// LandOnOwnersShoulderGoal：未坐下、无乘客/拴绳且冷却归零的已驯服鹦鹉
		// 贴近主人时自然落肩；主人暂不可承载（满肩/潜行/水中/空中）时进入 20 tick 重试冷却。
		if m.ParrotShoulderCooldown <= 0 && m.Passenger == nil && m.LeashHolder == ([16]byte{}) &&
			math.Abs(oy-m.Y) <= 2.5 {
			if ownerCanAcceptShoulderParrot(owner) {
				if distSq <= 1.5*1.5 {
					ctx.q.shoulderMounts = append(ctx.q.shoulderMounts, pendingShoulderMount{
						mobID: m.ID, owner: owner,
					})
					m.ParrotShoulderCooldown = parrotShoulderRetryCooldown
					passiveResetDoor(ctx)
					passiveTail(ctx, attemptedMove, moved)
					return
				}
				if distSq <= 12*12 {
					attemptedMove = true
					moved = ctx.s.navigateMob(ctx.w, m, ox, oy+1.0, oz, ctx.stats.walkSpeed)
				}
			} else if distSq <= 2.5*2.5 {
				m.ParrotShoulderCooldown = parrotShoulderRetryCooldown
			}
		}
		if !attemptedMove && distSq > 9 {
			attemptedMove = true
			moved = ctx.s.navigateMob(ctx.w, m, ox, m.Y, oz, ctx.stats.walkSpeed)
		}
	}
	passiveResetDoor(ctx)
	// 鹦鹉没有独立游荡，legacy 飞行分支对非蝙蝠/蜜蜂直接缓慢盘旋。
	m.Yaw += 2
	passiveTail(ctx, attemptedMove, moved)
}

func passiveStepGuard(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.w != nil && !ctx.m.Dead && !ctx.m.NoAI
}
