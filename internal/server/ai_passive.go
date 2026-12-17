//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 3：通用被动陆生动物（panic / follow parent / random stroll / look）。
// 繁殖（LoveTicks/BreedCooldown）仍在 tickMobs 的共享前置逻辑中执行，迁移后
// 仍会先于本 Goal 运行；本文件只接管 legacy 的被动分支与公共尾部。
//
// 只注册没有额外行为分支的被动陆生种类；飞行/水生/村民/宠物/狐狸/熊猫/
// 兔子跳跃等特殊种类保持 legacy，后续按家族迁移。

var (
	passiveCoreGoal  = &goalPassiveCore{}
	passiveLandKinds = []mobKind{
		mobCow, mobPig, mobSheep, mobChicken, mobMooshroom,
		mobHorse, mobDonkey, mobMule, mobSkeletonHorse, mobZombieHorse, mobCamel,
		mobStrider, mobRabbit,
	}
)

func init() {
	goals := []aiGoal{passiveCoreGoal}
	for _, kind := range passiveLandKinds {
		registerGoalMob(kind, goals, nil)
	}
}

// goalPassiveCore 复刻 tickMobs 中 stats.passive 的 legacy 分支与公共尾部：
//   - PanicTicks > 0：按 mobPanicSpeed 逃跑；
//   - 否则：幼年跟随 8 格内成年同类；否则随机游荡（WanderTicks/WanderX/Z）；
//   - 公共尾部：卡住侧移、冷却递减、看向玩家、位置/朝向同步。
type goalPassiveCore struct{}

func (*goalPassiveCore) Priority() int    { return 0 }
func (*goalPassiveCore) Flags() goalFlags { return goalMove | goalLook | goalJump }

func (*goalPassiveCore) CanUse(*aiContext) bool      { return true }
func (*goalPassiveCore) CanContinue(*aiContext) bool { return true }
func (*goalPassiveCore) Stop(*aiContext)             {}

// Start 与 Tick 执行同一套每 tick 行为：Goal 首次启动的那一 tick 不会额外
// Tick，必须当帧立即完成 legacy 的移动/同步语义。
func (g *goalPassiveCore) Start(ctx *aiContext) { g.step(ctx) }
func (g *goalPassiveCore) Tick(ctx *aiContext)  { g.step(ctx) }

func (g *goalPassiveCore) step(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.w == nil || ctx.m.Dead || ctx.m.NoAI {
		return
	}
	m, stats := ctx.m, ctx.stats
	// 被动生物在 legacy 目标选择后会把 nearest 清空并写 TargetName=""。
	m.TargetName = ""

	attemptedMove := false
	moved := false

	if stats.passive && m.PanicTicks > 0 {
		// 受击逃跑（原版 PanicGoal）：受伤后 mobPanicTicks 内远离攻击者。
		m.PanicTicks--
		attemptedMove = true
		moved = ctx.s.fleeMob(ctx.w, m, stats.walkSpeed*mobPanicSpeed)
	} else {
		// legacy 无目标分支（tickMobs 的 switch else）对被动陆生生物：
		// 先清僵尸破门进度（被动种类通常为空），再处理坐下/跳跃/跟随/游荡。
		if packets := ctx.s.resetZombieDoorBreakLocked(m); len(packets) > 0 {
			ctx.q.doorBreakPackets = append(ctx.q.doorBreakPackets, packets...)
		}
		switch {
		case witchDrinkSpeedScale(m) == 0:
			// 女巫自饮期间移动速度为 0；被动种类不会走到这里，保留分支以
			// 防未来复用 core。
			m.WanderTicks = 0
		case m.Sitting || (m.Kind == mobRabbit && m.PandaHopVelocity != 0) ||
			(m.Kind == mobPanda &&
				(m.PandaFlags&(pandaFlagSitting|pandaFlagOnBack) != 0 || m.PandaHopVelocity != 0)):
			// 坐下/仰卧/跳跃期间不驱动 AI 水平移动，避免与垂直同步冲突。
			m.WanderTicks = 0
		default:
			followingParent := false
			if m.Baby {
				if parent := ctx.s.findParentLocked(m); parent != nil {
					if distance := math.Hypot(parent.X-m.X, parent.Z-m.Z); distance > 3 {
						attemptedMove = true
						moved = ctx.s.navigateMob(ctx.w, m, parent.X, parent.Y, parent.Z, stats.walkSpeed)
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
				wanderSpeed := mobWanderSpeed
				if m.Kind == mobStrider && m.StriderCold {
					wanderSpeed *= striderColdSpeedMultiplier
				}
				moved = ctx.s.navigateMob(ctx.w, m, m.WanderX, m.Y, m.WanderZ, wanderSpeed)
			}
		}
	}

	// legacy 尾部（对所有 kind 都调用）：末影人传送/拾取/放置。放置函数
	// 在 kind 判断前消耗一次 nextRandom，必须保留以维持全局 RNG 顺序。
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
