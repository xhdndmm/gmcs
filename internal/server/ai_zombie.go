//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
)

// Phase 2.3：僵尸家族（mobZombie / mobHusk / mobDrowned / mobZombieVillager）
// 的 Goal/Selector 迁移。行为与 legacy tickMobs 分支保持等价，迁移前录制的
// zombie_wall / zombie_door trace golden 必须保持不变。

var (
	zombieTargetGoal = &goalZombieTarget{}
	zombieCoreGoal   = &goalZombieCore{}
)

func init() {
	goals := []aiGoal{zombieCoreGoal}
	targets := []aiGoal{zombieTargetGoal}
	for _, kind := range []mobKind{mobZombie, mobHusk, mobDrowned, mobZombieVillager} {
		registerGoalMob(kind, goals, targets)
	}
}

// goalZombieTarget 负责选择玩家目标与僵尸猎物目标（村民/流浪商人/傀儡）。
// 它把结果写入 aiContext，行为 Goal 按 legacy 顺序优先处理猎物。
type goalZombieTarget struct{}

func (*goalZombieTarget) Priority() int    { return 0 }
func (*goalZombieTarget) Flags() goalFlags { return goalTarget }

// resolveZombieTargets 按 legacy 顺序计算当前目标：
//   - nearest 可见玩家（nearestPlayer/nearest 来自 senseMob）；
//   - retained（TargetName）与 attackerPlayer（HurtByName）在 followRange 内覆盖；
//   - 中立生物未激怒时清空玩家目标；
//   - 僵尸家族成年个体选择更近的村民/傀儡猎物（玩家更近则保留玩家目标）。
func resolveZombieTargets(ctx *aiContext) (*session, float64, *mob) {
	if ctx == nil || ctx.m == nil ||
		!isFiniteFloat64(ctx.m.X) || !isFiniteFloat64(ctx.m.Y) || !isFiniteFloat64(ctx.m.Z) {
		return nil, 0, nil
	}
	m, stats := ctx.m, ctx.stats
	var nearest *session
	var nearestDistance float64
	if !stats.passive && !(mobNeutralUntilProvoked(m.Kind) && !m.Angry) {
		nearest, nearestDistance = selectAITargetPlayer(ctx, nil)
	}
	var prey *mob
	switch {
	case ctx.s == nil:
		// 单元测试可只构造上下文验证目标规则。
	case zombieFamily(m.Kind) && !m.Baby:
		if candidate := ctx.s.nearestZombiePreyLocked(m); candidate != nil &&
			isFiniteFloat64(candidate.X) && isFiniteFloat64(candidate.Y) && isFiniteFloat64(candidate.Z) {
			preyDistance := math.Hypot(candidate.X-m.X, candidate.Z-m.Z)
			closerPlayer := false
			// 与 legacy tickZombiePrey 一致：任意可攻击且同维度的玩家比猎物更近时，
			// 让位给玩家目标分支。
			for i := range ctx.targets {
				target := &ctx.targets[i]
				if !target.attackable || target.dim != m.Dim ||
					!isFiniteFloat64(target.x) || !isFiniteFloat64(target.z) {
					continue
				}
				dx, dz := target.x-m.X, target.z-m.Z
				if math.Abs(dx) >= preyDistance || math.Abs(dz) >= preyDistance {
					continue
				}
				if math.Hypot(dx, dz) < preyDistance {
					closerPlayer = true
					break
				}
			}
			if !closerPlayer {
				prey = candidate
			}
		}
	}
	return nearest, nearestDistance, prey
}

func ensureZombieTargets(ctx *aiContext) {
	if ctx == nil || ctx.targetsResolved {
		return
	}
	player, distance, prey := resolveZombieTargets(ctx)
	ctx.playerTarget = player
	ctx.playerTargetDistance = distance
	ctx.mobPrey = prey
	ctx.targetsResolved = true
}

func (g *goalZombieTarget) apply(ctx *aiContext) { ensureZombieTargets(ctx) }

func (g *goalZombieTarget) CanUse(ctx *aiContext) bool {
	ensureZombieTargets(ctx)
	return ctx != nil && (ctx.playerTarget != nil || ctx.mobPrey != nil)
}

func (g *goalZombieTarget) CanContinue(ctx *aiContext) bool {
	return g.CanUse(ctx)
}

func (g *goalZombieTarget) Start(ctx *aiContext) { g.apply(ctx) }
func (g *goalZombieTarget) Tick(ctx *aiContext)  { g.apply(ctx) }

func (g *goalZombieTarget) Stop(ctx *aiContext) {
	if ctx == nil {
		return
	}
	ctx.playerTarget = nil
	ctx.playerTargetDistance = 0
	ctx.mobPrey = nil
}

// goalZombieCore 是僵尸家族的统一行为 Goal：猎物→玩家→游荡，以及
// legacy 的冷却递减、卡住侧移、看向玩家与移动同步顺序。
type goalZombieCore struct{}

func (*goalZombieCore) Priority() int { return 0 }
func (*goalZombieCore) Flags() goalFlags {
	return goalMove | goalLook | goalJump
}

func (*goalZombieCore) CanUse(*aiContext) bool      { return true }
func (*goalZombieCore) CanContinue(*aiContext) bool { return true }
func (*goalZombieCore) Stop(*aiContext)             {}

// Start 与 Tick 执行同一套每 tick 行为：Goal 首次启动的那一 tick 不额外
// Tick，僵尸必须当帧立刻处理目标/移动才能与 legacy 轨迹一致。
func (g *goalZombieCore) Start(ctx *aiContext) { g.step(ctx) }
func (g *goalZombieCore) Tick(ctx *aiContext)  { g.step(ctx) }

func (g *goalZombieCore) step(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead || ctx.m.NoAI {
		return
	}
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	// legacy 在目标覆盖后按当前玩家目标写入 TargetName；僵尸猎物分支也保留
	// 玩家目标名（若存在）。
	if ctx.playerTarget != nil && ctx.playerTarget.isJoined() &&
		!ctx.playerTarget.isDead() &&
		ctx.playerTarget.gameModeID() != uint8(config.GameModeSpectator) {
		m.TargetName = ctx.playerTarget.name
	} else {
		ctx.playerTarget = nil
		m.TargetName = ""
	}
	// 1) 僵尸猎物（村民/流浪商人/傀儡）：legacy tickZombiePrey 会在命中后
	// 提前 continue，只递减 HurtCooldown，不执行普通尾部的冷却/看向/卡住逻辑。
	// 海龟蛋破坏（Phase 2.3 遗留 helper）：靠近蛋块时推进 240 tick 破坏进度；
	// 进度期间原地作业，不执行普通目标行为。
	isAdultZombie := zombieFamily(m.Kind) && !m.Baby
	if isAdultZombie {
		preEgg := ctx.eggReady && m.X == ctx.eggX && m.Y == ctx.eggY && m.Z == ctx.eggZ
		packets, broken := ctx.s.zombieTurtleEggBreakStepWithPrecomputed(ctx.w, m, &m.ZombieEggBreak,
			preEgg, ctx.eggPos, ctx.eggState, ctx.eggFound)
		if len(packets) > 0 {
			ctx.q.ageUps = append(ctx.q.ageUps, packets...)
		}
		if broken != nil {
			ctx.q.zombieEggBreaks = append(ctx.q.zombieEggBreaks, *broken)
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			return
		}
		if m.ZombieEggBreak.Ticks > 0 {
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			return
		}
	}
	if isAdultZombie && ctx.mobPrey != nil {
		ctx.tickZombiePreyTarget()
		return
	}
	attemptedMove := false
	moved := false
	// 2) 玩家目标：僵尸家族只有 Drowned 持三叉戟时走远程分支；其余近战。
	if ctx.playerTarget != nil && isFiniteFloat64(ctx.playerTargetDistance) &&
		ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			ctx.playerTarget = nil
		} else if m.Kind == mobDrowned && r1804HoldsTrident(m) && ctx.s.tridentTypeID != 0 {
			clear := attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
			switch {
			case clear && ctx.playerTargetDistance >= 3 && ctx.playerTargetDistance <= 10:
				m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
				if m.ShootCooldown > 0 {
					m.ShootCooldown--
				}
				if m.ShootCooldown <= 0 {
					m.ShootCooldown = skeletonShootCooldown
					ctx.shootArrow(pendingArrow{
						player: ctx.playerTarget,
						x:      m.X, y: m.Y + mobEyeHeight, z: m.Z,
						targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
						typeID: ctx.s.tridentTypeID, itemID: tridentItemID(),
						speed: 1.5, name: "a trident",
					})
				}
			case clear && ctx.playerTargetDistance < 3:
				attemptedMove = true
				moved = ctx.moveAwayCore(px, pz, ctx.stats.walkSpeed)
			default:
				attemptedMove = true
				moved = ctx.navigateCore(px, py, pz, ctx.stats.walkSpeed)
			}
		} else {
			// 默认近战分支（legacy default）；Drowned 无三叉戟分支不破门。
			allowDoorBreak := zombieFamily(m.Kind) && m.Kind != mobDrowned
			inAttack := ctx.playerTargetDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
			clear := inAttack && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
			if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
				m.AttackCooldown = mobAttackWindupTicks
			}
			m.WasInRange = clear
			if clear && m.AttackCooldown <= 0 {
				m.AttackCooldown = mobAttackCooldown
				ctx.attackPlayer(ctx.playerTarget, ctx.stats.damage)
			} else if !clear {
				attemptedMove = true
				if allowDoorBreak && ctx.playerTargetDistance <= 5 {
					packets, broken := ctx.s.zombieDoorBreakStepLocked(ctx.w, m, px, pz)
					if len(packets) > 0 {
						ctx.q.doorBreakPackets = append(ctx.q.doorBreakPackets, packets...)
					}
					if broken != nil {
						ctx.q.zombieDoorBreaks = append(ctx.q.zombieDoorBreaks, *broken)
					}
				}
				moved = ctx.navigateCore(px, py, pz, ctx.stats.walkSpeed)
			}
		}
	} else {
		// 3) 无玩家目标：先清除破门进度，再走 legacy 幼年跟随/游荡。
		if packets := ctx.s.resetZombieDoorBreakLocked(m); len(packets) > 0 {
			ctx.q.doorBreakPackets = append(ctx.q.doorBreakPackets, packets...)
		}
		if m.Sitting {
			m.WanderTicks = 0
		} else {
			followingParent := false
			if m.Baby {
				if parent := ctx.s.findParentLocked(m); parent != nil &&
					isFiniteFloat64(parent.X) && isFiniteFloat64(parent.Y) && isFiniteFloat64(parent.Z) {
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
	// 4) legacy 公共尾部：卡住侧移、冷却递减、看向玩家、位置/朝向同步。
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

// tickZombiePreyTarget 复刻 legacy tickZombiePrey：近战攻击猎物或寻路接近，
// 完成后只递减 HurtCooldown 并提前返回。
// 调用方已经持有 entityMu。
func (c *aiContext) tickZombiePreyTarget() {
	if c == nil || c.s == nil || c.m == nil || c.w == nil || c.mobPrey == nil || c.mobPrey.Dead {
		return
	}
	m, prey := c.m, c.mobPrey
	tx, ty, tz := prey.X, prey.Y, prey.Z
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) ||
		!isFiniteFloat64(tx) || !isFiniteFloat64(ty) || !isFiniteFloat64(tz) {
		return
	}
	distance := math.Hypot(tx-m.X, tz-m.Z)
	if distance <= mobAttackRange && math.Abs(ty-m.Y) < mobAttackVerticalRange &&
		attackPathClear(c.w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldown
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			var env mobEnvironment
			c.s.damageMobFrom(m, prey, c.stats.damage, c.s.mobAttackDamageTypeID, &env)
			c.queueEnv(env)
		}
	} else if c.s.navigateMob(c.w, m, tx, ty, tz, c.stats.walkSpeed) {
		c.moved = true
		c.queueMove()
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
}
