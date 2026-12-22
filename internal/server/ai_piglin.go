//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 猪灵狩猎。
//
// 原版依据（1.21.11）：普通 Piglin 的 HUNTING 活动会以 Hoglin 为目标
// （PiglinAi.initHuntActivity 的 MeleeAttack + SetWalkTargetFromAttack
// TargetIfTargetOutOfReach）；成年猪灵在空闲时也会主动攻击附近的疣猪兽，
// 幼年猪灵不参与狩猎。gmcs 原先只有猪灵拾取金锭的以物易物路径（见
// mob_ai.go/piglin_barter.go），没有狩猎 AI。这里补上最小的追击/近战：
//   - 只处理 mobPiglin，幼年个体跳过；
//   - 目标为同维度 followRange 内最近的 mobHoglin；
//   - 若可攻击玩家更近，交回原有玩家目标分支；未激怒的猪灵不会因穿金装
//     玩家而放弃狩猎（金装只影响猪灵对玩家的索敌）。
//
// 近似：PiglinBrute 的目标集合与普通 Piglin 不同，本文件不扩展它的狩猎
// 行为；不实现猪灵群体围猎、猪灵幼崽骑乘疣猪兽与疣猪兽反击。以物易物仍由
// 原有 tickPiglinBarterPickupLocked 处理，与本文件互不影响。

// piglinHunts 报告该生物是否参与狩猎。只覆盖普通猪灵；幼年个体由调用方
// 检查 Baby。
func piglinHunts(kind mobKind) bool {
	return kind == mobPiglin
}

// nearestPiglinHuntPreyLocked 返回猪灵 followRange 内最近的疣猪兽。
// 调用方必须持有 entityMu。
func (s *Server) nearestPiglinHuntPreyLocked(source *mob) *mob {
	if source == nil || source.Dead || source.Baby || !piglinHunts(source.Kind) {
		return nil
	}
	idx := s.ensureMobQueryIndexLocked()
	var candidates []*mob
	if idx != nil && int(mobHoglin) < len(idx.kindBuckets) {
		candidates = idx.kindBuckets[mobHoglin]
	} else {
		for _, candidate := range s.mobs {
			if candidate != nil && candidate.Kind == mobHoglin {
				candidates = append(candidates, candidate)
			}
		}
	}
	follow := sourceFollowRange(source)
	bestDistanceSq := follow * follow
	var best *mob
	for _, candidate := range candidates {
		if candidate == source || candidate.Dead || candidate.Dim != source.Dim ||
			candidate.Kind != mobHoglin || !s.mobQueryStillPresentLocked(candidate) {
			continue
		}
		dx, dz := candidate.X-source.X, candidate.Z-source.Z
		distanceSq := dx*dx + dz*dz
		if distanceSq <= bestDistanceSq {
			best, bestDistanceSq = candidate, distanceSq
		}
	}
	return best
}

// tickPiglinHunt 结算猪灵对疣猪兽的一次追击或近战。handled=true 表示本 tick
// 已消费该生物；moved 表示产生了位移。调用方必须持有 entityMu。
func (s *Server) tickPiglinHunt(w *world.World, m *mob, stats mobStats,
	targets []mobTargetPlayer, envs *[]mobEnvironment) (handled, moved bool) {
	if w == nil || m == nil || m.Dead || m.Baby || !piglinHunts(m.Kind) {
		return false, false
	}
	prey := s.nearestPiglinHuntPreyLocked(m)
	if prey == nil {
		return false, false
	}
	preyDistance := math.Hypot(prey.X-m.X, prey.Z-m.Z)
	// 玩家目标优先：只有在玩家确实更近、且猪灵没有因金装忽略该玩家时，
	// 才把本 tick 交回通用玩家分支。
	for i := range targets {
		target := &targets[i]
		if !target.attackable || target.dim != m.Dim || target.player == nil ||
			mobIgnoresPlayer(m, target.player) {
			continue
		}
		if math.Hypot(target.x-m.X, target.z-m.Z) < preyDistance {
			return false, false
		}
	}
	tx, ty, tz := prey.X, prey.Y, prey.Z
	if preyDistance <= mobAttackRange && math.Abs(ty-m.Y) < mobAttackVerticalRange &&
		attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldown
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			var env mobEnvironment
			s.damageMobFrom(m, prey, stats.damage, s.mobAttackDamageTypeID, &env)
			*envs = append(*envs, env)
		}
		return true, false
	}
	return true, s.navigateMob(w, m, tx, ty, tz, stats.walkSpeed)
}
