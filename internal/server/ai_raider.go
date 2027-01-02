//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/world"
)

// 袭击者对村民/流浪商人/铁傀儡的主动攻击。
//
// 原版依据（1.21.11）：
//   - Raider 相关实体（Pillager/Vindicator/Evoker/Ravager/Illusioner）的
//     目标集合包含 AbstractVillager 与 IronGolem；具体 Goal 列表随子类略有
//     差异，gmcs 统一按近战追击近似；
//   - Raider 的村庄袭击也会把村民和铁傀儡作为目标，铁傀儡则用
//     DefendVillageTargetGoal 反击（gmcs 已在 entity.go 实现后者）。
//
// gmcs 的通用 tickMobs 原本只让灾厄村民追玩家，村民/铁傀儡不会被袭击者
// 攻击。这里在玩家目标分支之前补一次近战追击：目标为同维度最近的村民、
// 流浪商人或铁傀儡，距离在 followRange 内；如果可攻击玩家更近，则交回原有
// 玩家目标分支。攻击复用 mobAttackRange/攻击冷却与 damageMobFrom，不实现
// 原版的弩/斧/尖牙等不同攻击方式（近似为统一近战）。
//
// Witch 虽然在 #minecraft:raiders 中，但其远程 AI 主要面向玩家；本实现不
// 扩展 Witch 的村民/铁傀儡目标（具体目标 Goal 未逐条核对）。
//
// 该行为对所有灾厄村民生效，不要求处于 raidState；袭击波次中的成员自然
// 复用同一路径。

// 劫掠兽咆哮（原版 Ravager.roar，server-1.21.11）：
//
//	this.level().getEntitiesOfClass(LivingEntity.class,
//	    this.getBoundingBox().inflate(4.0), e -> !(e instanceof Raider))
//	→ hurt(mobAttack(this), 6.0F)，存活者再 push(dx/d²*4, 0.2, dz/d²*4)，
//	  其中 d² = max(dx²+dz², 0.001)
//
// 因此咆哮对除灾厄村民（含女巫与劫掠兽自身）以外的所有活体造成 6 点伤害
// 并沿远离方向击退。gmcs 沿用既有的 2.2–8 格环形近似触发半径（2.2 是近战
// 距离，8 格略大于原版 4 格包围盒）与 200 tick 冷却。
const ravagerRoarDamage float32 = 6

const (
	ravagerRoarRange         = 4.0
	ravagerRoarKnockback     = 4.0
	ravagerRoarKnockbackRise = 0.2
)

var r1905RaiderPreyMask = sync.OnceValue(func() [256]bool {
	var mask [256]bool
	mask[mobVillager] = true
	mask[mobWanderingTrader] = true
	mask[mobIronGolem] = true
	return mask
})

// ravagerRoarAffectsMob 报告生物是否会受到劫掠兽咆哮的伤害：原版谓词是
// `!(entity instanceof Raider)`，即灾厄村民（掠夺者/卫道士/唤魔者/幻术师/
// 劫掠兽/女巫）免疫；玩家不是 Raider，因此仍然会被咆哮伤害。
func ravagerRoarAffectsMob(m *mob) bool {
	return m != nil && !m.Dead && !mobRaiderKind(m.Kind)
}

// raiderPreyKind 报告该生物是否会被灾厄村民主动攻击。
func raiderPreyKind(kind mobKind) bool {
	mask := r1905RaiderPreyMask()
	return mask[kind]
}

// nearestRaiderPreyLocked 返回灾厄村民 followRange 内最近的村民/商人/铁傀儡。
// 调用方必须持有 entityMu。
func (s *Server) nearestRaiderPreyLocked(source *mob) *mob {
	if s == nil || source == nil || source.Dead || !mobRaiderKind(source.Kind) || source.Kind == mobWitch {
		return nil
	}
	sx, sz, sDim := source.X, source.Z, source.Dim
	if !isFiniteFloat64(sx) || !isFiniteFloat64(sz) {
		return nil
	}
	idx := s.ensureMobQueryIndexLocked()
	var candidates []*mob
	var stackBuf [32]*mob
	if idx != nil {
		candidates = idx.raiderPrey
	} else {
		candidates = stackBuf[:0]
		for _, candidate := range s.mobs {
			if candidate != nil && raiderPreyKind(candidate.Kind) {
				candidates = append(candidates, candidate)
			}
		}
	}
	follow := sourceFollowRange(source)
	if !isFiniteFloat64(follow) || follow < 0 {
		return nil
	}
	bestDistanceSq := follow * follow
	var best *mob
	for _, candidate := range candidates {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != sDim ||
			!raiderPreyKind(candidate.Kind) || !s.mobQueryStillPresentLocked(candidate) {
			continue
		}
		cx, cz := candidate.X, candidate.Z
		if !isFiniteFloat64(cx) || !isFiniteFloat64(cz) {
			continue
		}
		dx, dz := cx-sx, cz-sz
		if dx > follow || dx < -follow || dz > follow || dz < -follow {
			continue
		}
		distanceSq := dx*dx + dz*dz
		if isFiniteFloat64(distanceSq) && distanceSq <= bestDistanceSq {
			best, bestDistanceSq = candidate, distanceSq
		}
	}
	return best
}

// tickRaiderPrey 结算灾厄村民对村民/商人/铁傀儡的一次追击或近战。返回
// handled=true 表示本 tick 已消费该生物，调用方应跳过玩家目标分支；
// moved 表示产生了位移。调用方必须持有 entityMu。
func (s *Server) tickRaiderPrey(w *world.World, m *mob, stats mobStats,
	targets []mobTargetPlayer, envs *[]mobEnvironment) (handled, moved bool) {
	if s == nil || w == nil || m == nil || m.Dead || m.Baby || !mobRaiderKind(m.Kind) || m.Kind == mobWitch {
		return false, false
	}
	mx, my, mz, mDim := m.X, m.Y, m.Z, m.Dim
	if !isFiniteFloat64(mx) || !isFiniteFloat64(my) || !isFiniteFloat64(mz) {
		return false, false
	}
	prey := s.nearestRaiderPreyLocked(m)
	if prey == nil {
		return false, false
	}
	tx, ty, tz := prey.X, prey.Y, prey.Z
	if !isFiniteFloat64(tx) || !isFiniteFloat64(ty) || !isFiniteFloat64(tz) {
		return false, false
	}
	// 玩家更近时保留原有玩家索敌优先级（与原版多目标 Goal 的优先级近似）；
	// 猪灵的金装例外不适用于 Raider，这里只需比较可攻击玩家距离。
	preyDistance := math.Hypot(tx-mx, tz-mz)
	if !isFiniteFloat64(preyDistance) {
		return false, false
	}
	for i := range targets {
		target := &targets[i]
		if !target.attackable || target.dim != mDim {
			continue
		}
		if !isFiniteFloat64(target.x) || !isFiniteFloat64(target.z) {
			continue
		}
		tdx, tdz := target.x-mx, target.z-mz
		if tdx >= preyDistance || tdx <= -preyDistance || tdz >= preyDistance || tdz <= -preyDistance {
			continue
		}
		if math.Hypot(tdx, tdz) < preyDistance {
			return false, false
		}
	}
	if preyDistance <= mobAttackRange && math.Abs(ty-my) < mobAttackVerticalRange &&
		attackPathClear(w, mx, my+mobEyeHeight, mz, tx, ty+mobEyeHeight, tz) {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			m.Yaw = float32(math.Atan2(-(tx-mx), tz-mz) * 180 / math.Pi)
			var env mobEnvironment
			s.damageMobFrom(m, prey, stats.damage, s.mobAttackDamageTypeID, &env)
			if envs != nil {
				*envs = append(*envs, env)
			}
		}
		return true, false
	}
	return true, s.navigateMob(w, m, tx, ty, tz, stats.walkSpeed)
}
