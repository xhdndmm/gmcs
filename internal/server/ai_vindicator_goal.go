//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 6.3：Vindicator Goal/Selector 迁移。
//
//   - 单一 goalVindicatorCore（priority 0）接管行为：
//     * followRange 内有玩家目标时按 legacy 默认近战：抬手/冷却/伤害、
//       视线受阻或超出范围时 navigateMob 接近；
//     * 无目标时复用 passiveDefaultStep 的随机游荡/幼年跟随/坐下分支；
//     * 统一调用 passiveTail 保持末影人尾部 RNG、冷却、look 与同步顺序。
//   - 对村民/流浪商人/铁傀儡的主动追击仍由共享 pre-AI `tickRaiderPrey` 处理
//     （在 Goal 挂接点之前；命中时提前 continue），不重复实现。
//   - 持斧命中盾牌时在 pendingAttack 上携带 disablesShield，由
//     performMobAttack 在扣血前调用 disableShield()。

type goalVindicatorCore struct{}

func (*goalVindicatorCore) Priority() int               { return 0 }
func (*goalVindicatorCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalVindicatorCore) CanUse(*aiContext) bool      { return true }
func (*goalVindicatorCore) CanContinue(*aiContext) bool { return true }
func (*goalVindicatorCore) Stop(*aiContext)             {}
func (g *goalVindicatorCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalVindicatorCore) Tick(ctx *aiContext)       { g.step(ctx) }

func init() {
	registerGoalMob(mobVindicator, []aiGoal{&goalVindicatorCore{}}, nil)
}

func (g *goalVindicatorCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) {
		return
	}
	m := ctx.m
	passiveResetDoor(ctx)
	attemptedMove, moved := false, false
	nearest := ctx.senses.nearest
	if nearest != nil && ctx.senses.nearestDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := nearest.playerPosition()
		inAttack := ctx.senses.nearestDistance <= mobAttackRange &&
			math.Abs(py-m.Y) < mobAttackVerticalRange
		clear := inAttack && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z,
			px, py+mobEyeHeight, pz)
		if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = clear
		if clear && m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldown
			ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
				mobID: m.ID, dim: m.Dim, player: nearest, damage: ctx.stats.damage,
				name: ctx.stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z,
				source: m, disablesShield: true,
			})
		} else if !clear {
			attemptedMove = true
			moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
		}
	} else {
		m.WasInRange = false
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}
