//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 4.2.1：Piglin 家族 Goal/Selector 迁移。
//
//   - Piglin / PiglinBrute / Hoglin / Zoglin / ZombifiedPiglin 注册
//     neutralTargetGoal + 行为 Goal；
//   - Piglin：先执行既有 tickPiglinHunt（成年猪灵狩猎疣猪兽，副作用经
//     ctx.q.envs 解锁后结算），再按 neutralMeleeStep 近战/寻路或
//     passiveDefaultStep 游荡；中性/金甲过滤由 resolveNeutralTargets 与
//     senseMob 处理；群体愤怒/以物易物/僵尸化 pre-AI 保留；
//   - Hoglin：主世界 15 秒转化与排斥方块回避 pre-AI 保留；
//   - Zoglin：活体猎物 pre-AI 保留（命中时 continue），其余近战/游荡；
//   - ZombifiedPiglin：中立+群体仇恨；PiglinBrute：敌对近战。

var piglinCoreGoal = &goalPiglinCore{}

type goalPiglinCore struct{}

func (*goalPiglinCore) Priority() int               { return 0 }
func (*goalPiglinCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalPiglinCore) CanUse(*aiContext) bool      { return true }
func (*goalPiglinCore) CanContinue(*aiContext) bool { return true }
func (*goalPiglinCore) Stop(*aiContext)             {}
func (g *goalPiglinCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalPiglinCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalPiglinCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	ensureNeutralTargets(ctx)
	neutralSetTargetName(ctx)
	m := ctx.m
	if m.Kind == mobPiglin && m.Baby {
		if handled, moved := ctx.s.tickPiglinBabyRide(ctx.w, m); handled {
			if moved {
				ctx.moved = true
				ctx.queueMove()
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			return
		}
	}
	if handled, moved := ctx.s.tickPiglinHunt(ctx.w, m, ctx.stats, ctx.targets, &ctx.q.envs); handled {
		if moved {
			ctx.moved = true
			ctx.queueMove()
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		return
	}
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

func init() {
	for _, kind := range []mobKind{mobPiglinBrute, mobHoglin, mobZoglin, mobZombifiedPiglin} {
		registerGoalMob(kind, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	}
	registerGoalMob(mobPiglin, []aiGoal{piglinCoreGoal}, []aiGoal{neutralTargetGoal})
}
