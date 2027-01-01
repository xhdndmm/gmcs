//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4：青蛙 / 蝌蚪 Brain/Activity 迁移。
//
// Frog:
//   - HUNT（priority 0）：舌头已激活时推进 ShootTongue 状态机；无目标后退出。
//   - IDLE（priority 1）：空闲时执行原有 tickFrogEat 冷却/即时吞食与
//     startFrogTongue 目标锁定；没有舌头接管时保留 panic 逃跑与游荡。
//
// Tadpole:
//   - IDLE（priority 0）：保留原版水生游动、受击 panic 加速与尾部结算。
//
// 舌头的目标/计时/冷却继续使用 mob 上已有的 FrogTongueState/Ticks/
// TargetID/FrogEatCooldown 字段（每生物 memory，不分配 map）。

func init() {
	registerBrainMob(mobFrog, &brainSpec{
		memory: func(m *mob) aiBrainMemory {
			if m == nil {
				return aiBrainMemory{}
			}
			return aiBrainMemory{
				state:    uint32(m.FrogTongueState),
				timer:    int32(m.FrogTongueTicks),
				targetID: m.FrogTongueTargetID,
				cooldown: int32(m.FrogEatCooldown),
			}
		},
		activities: []brainActivitySpec{
			{
				activity:    brainActivityHunt,
				priority:    0,
				canUse:      frogHuntCanUse,
				canContinue: frogHuntCanUse,
				tick:        frogHuntTick,
				stop:        frogHuntStop,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      frogIdleCanUse,
				canContinue: frogIdleCanContinue,
				tick:        frogIdleTick,
			},
		},
	})
	registerBrainMob(mobTadpole, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityIdle,
				priority:    0,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        tadpoleIdleTick,
			},
		},
	})
}

func alwaysTrueBrain(*aiContext) bool { return true }

func frogHuntCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.FrogTongueState != frogTongueIdle
}

func frogHuntTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	// 进入 HUNT 时舌头状态非 idle；tickFrogTongue 会推进 approach/catch/eat。
	handled := ctx.s.tickFrogTongue(m, ctx.w, ctx.stats,
		&ctx.q.froglightDrops, &ctx.q.removals, &ctx.q.ageUps,
		&ctx.q.moves, &ctx.q.insides, &ctx.q.heads)
	if handled {
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
	}
}

func frogHuntStop(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	// 正常退出时舌头状态已经回到 idle；若因异常/外部状态切换仍在动画中，
	// 清理目标与姿态元数据。
	if ctx.m.FrogTongueState != frogTongueIdle || ctx.m.FrogTongueTargetID != 0 {
		ctx.s.stopFrogTongue(ctx.m, &ctx.q.ageUps)
	}
}

func frogIdleCanUse(*aiContext) bool      { return true }
func frogIdleCanContinue(*aiContext) bool { return true }

func frogIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	// 保留原版空闲舌头逻辑：推进吞食冷却/3 格即时吞食，并在无冷却时尝试
	// 通过 startFrogTongue 锁定 10 格内的史莱姆/岩浆怪。
	if ctx.s.tickFrogTongue(m, ctx.w, ctx.stats,
		&ctx.q.froglightDrops, &ctx.q.removals, &ctx.q.ageUps,
		&ctx.q.moves, &ctx.q.insides, &ctx.q.heads) {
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
	panicked := false
	if m.PanicTicks > 0 {
		// 原版被动生物 PanicGoal：100 tick 内远离攻击者，速度 ×1.25。
		panicked = true
		m.PanicTicks--
		attemptedMove = true
		moved = ctx.s.fleeMob(ctx.w, m, ctx.stats.walkSpeed*mobPanicSpeed)
	}
	followingParent := false
	if !panicked && m.Baby {
		if parent := ctx.s.findParentLocked(m); parent != nil {
			if distance := math.Hypot(parent.X-m.X, parent.Z-m.Z); distance > 3 {
				attemptedMove = true
				moved = ctx.navigateCore(parent.X, parent.Y, parent.Z, ctx.stats.walkSpeed)
				followingParent = true
			}
		}
	}
	if !panicked && !followingParent {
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

func tadpoleIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	swimSpeed := ctx.stats.walkSpeed
	if m.PanicTicks > 0 {
		m.PanicTicks--
		swimSpeed *= mobPanicSpeed
	}
	attemptedMove := true
	moved := ctx.navigateCore(0, 0, 0, swimSpeed)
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
