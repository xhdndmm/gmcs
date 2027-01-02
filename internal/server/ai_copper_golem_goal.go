//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 5.5：CopperGolem Goal/Selector 迁移。
//
//   - goalCopperGolemCore 接管无目标/空闲 AI：调用既有 tickCopperGolem
//     取物/投递状态机（铜箱子源、掉落物拾取、投递队列），handled 时按
//     legacy 语义 attemptedMove=true 并跳过普通游荡；未 handled 时保留
//     panic/默认游荡（passivePanicStep/passiveDefaultStep）。
//   - 氧化/雕像转化 pre-AI、交互（剪刀/斧/蜜蜡）、装备槽、铜箱事务和
//     铜傀儡携带物掉落保持既有逻辑；所有事务经 aiQueues.copper* 解锁后结算。
//   - mobMannequin 为静态 Avatar 实体，不注册 Goal/Brain，仅补回归检查。

type goalCopperGolemCore struct{}

func (*goalCopperGolemCore) Priority() int               { return 0 }
func (*goalCopperGolemCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalCopperGolemCore) CanUse(*aiContext) bool      { return true }
func (*goalCopperGolemCore) CanContinue(*aiContext) bool { return true }
func (*goalCopperGolemCore) Stop(*aiContext)             {}
func (g *goalCopperGolemCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalCopperGolemCore) Tick(ctx *aiContext)       { g.step(ctx) }

func init() {
	registerGoalMob(mobCopperGolem, []aiGoal{&goalCopperGolemCore{}}, nil)
}

func (g *goalCopperGolemCore) step(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	if !passiveStepGuard(ctx) || ctx.s == nil || ctx.w == nil {
		return
	}
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	m.TargetName = ""
	passiveResetDoor(ctx)
	handled, moved := ctx.s.tickCopperGolemWithScans(ctx.w, m,
		&ctx.q.copperPickups, &ctx.q.copperSources, &ctx.q.copperDeliveries, &ctx.q.copperScans, &ctx.q.envs)
	attempted := false
	if handled {
		attempted = true
	} else if ctx.stats.passive && m.PanicTicks > 0 {
		attempted, moved = passivePanicStep(ctx)
	} else {
		attempted, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attempted, moved)
}
