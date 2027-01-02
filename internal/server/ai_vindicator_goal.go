//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"
)

var r1904MobRaiderKindTable = sync.OnceValue(func() [mobKindCount]bool {
	var table [mobKindCount]bool
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		table[kind] = mobRaiderKind(kind)
	}
	return table
})

func r1904EqualFoldJohnny(s string) bool {
	if len(s) != 6 {
		return false
	}
	if s == "Johnny" || s == "johnny" {
		return true
	}
	return strings.EqualFold(s, "Johnny")
}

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
	// 原版 Johnny 命名卫道士：主动攻击附近除灾厄村民外的任意活体生物。
	if prey := ctx.s.johnnyPreyLocked(m); prey != nil {
		px, py, pz := prey.X, prey.Y, prey.Z
		preyDistance := math.Hypot(px-m.X, pz-m.Z)
		playerCloser := ctx.playerTarget != nil && ctx.playerTargetDistance <= ctx.stats.followRange &&
			ctx.playerTargetDistance < preyDistance
		if !playerCloser {
			if preyDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange &&
				attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
				if m.AttackCooldown > 0 {
					m.AttackCooldown--
				}
				if m.AttackCooldown <= 0 {
					m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					var env mobEnvironment
					if ctx.s.damageMobFrom(m, prey, ctx.stats.damage, ctx.s.mobAttackDamageTypeID, &env) {
						ctx.queueEnv(env)
					}
				}
			} else {
				attemptedMove = true
				moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
			}
			passiveTail(ctx, attemptedMove, moved)
			return
		}
	}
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
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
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

func isJohnnyVindicator(m *mob) bool {
	return m != nil && m.Kind == mobVindicator && r1904EqualFoldJohnny(m.CustomName)
}

// johnnyPreyLocked 返回 Johnny 卫道士 followRange 内最近的非灾厄活体生物。
// 同距离选较小实体 ID，避免 map 遍历顺序造成抖动。
func (s *Server) johnnyPreyLocked(m *mob) *mob {
	if !isJohnnyVindicator(m) || m.Dead {
		return nil
	}
	var best *mob
	bestDistance := ctxFollowRange(m)
	bestDistSq := bestDistance * bestDistance
	raiderTable := r1904MobRaiderKindTable()
	mx, mz, mDim := m.X, m.Z, m.Dim
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != mDim {
			continue
		}
		if int(other.Kind) < len(raiderTable) && raiderTable[other.Kind] {
			continue
		}
		dx, dz := other.X-mx, other.Z-mz
		if math.Abs(dx) > bestDistance || math.Abs(dz) > bestDistance {
			continue
		}
		distSq := dx*dx + dz*dz
		if distSq > bestDistSq {
			continue
		}
		if best == nil || distSq < bestDistSq || (distSq == bestDistSq && other.ID < best.ID) {
			best, bestDistSq = other, distSq
			bestDistance = math.Sqrt(distSq)
		}
	}
	return best
}

func ctxFollowRange(m *mob) float64 {
	if m == nil || int(m.Kind) >= len(mobKinds) {
		return 0
	}
	return mobKinds[m.Kind].followRange
}
