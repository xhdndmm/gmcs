//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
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

// piglinHunts 报告该生物是否参与狩猎：普通猪灵与猪灵蛮兵都会攻击疣猪兽；
// 幼年个体由调用方检查 Baby。
func piglinHunts(kind mobKind) bool {
	return kind == mobPiglin || kind == mobPiglinBrute
}

// nearestPiglinHuntPreyLocked 返回猪灵当前狩猎目标或 followRange 内最近的
// 疣猪兽。原版 StartHuntingHoglin：成年、未发怒、HUNTED_RECENTLY 缺失且
// 附近没有刚狩猎过的成年猪灵时才开始新狩猎；已锁定目标的猪灵继续追击。
// 开始狩猎时向 8 格内成年猪灵广播同一目标并写入狩猎冷却。
// 调用方必须持有 entityMu。
func (s *Server) nearestPiglinHuntPreyLocked(source *mob) *mob {
	if s == nil || source == nil || source.Dead || source.Baby || !piglinHunts(source.Kind) || source.Angry ||
		!isFiniteFloat64(source.X) || !isFiniteFloat64(source.Z) {
		return nil
	}
	if source.PiglinHuntTargetID != 0 {
		if target := s.mobs[source.PiglinHuntTargetID]; target != nil && !target.Dead &&
			target.Kind == mobHoglin && target.Dim == source.Dim &&
			s.mobQueryStillPresentLocked(target) {
			dx, dz := target.X-source.X, target.Z-source.Z
			follow := sourceFollowRange(source)
			if dx*dx+dz*dz <= follow*follow {
				return target
			}
		}
		source.PiglinHuntTargetID = 0
	}
	if source.PiglinHuntCooldown > 0 {
		return nil
	}
	idx := s.ensureMobQueryIndexLocked()
	// 附近成年猪灵仍处于 HUNTED_RECENTLY 时不同时开始新狩猎。
	if idx != nil && int(mobPiglin) < len(idx.kindBuckets) {
		for _, other := range idx.kindBuckets[mobPiglin] {
			if other == nil || other == source || other.Dead || other.Kind != mobPiglin ||
				other.Baby || other.Dim != source.Dim || other.PiglinHuntCooldown <= 0 ||
				!s.mobQueryStillPresentLocked(other) {
				continue
			}
			dx, dz := other.X-source.X, other.Z-source.Z
			if dx*dx+dz*dz <= 100 {
				return nil
			}
		}
	} else {
		for _, other := range s.mobs {
			if other == nil || other == source || other.Dead || other.Kind != mobPiglin ||
				other.Baby || other.Dim != source.Dim || other.PiglinHuntCooldown <= 0 {
				continue
			}
			dx, dz := other.X-source.X, other.Z-source.Z
			if dx*dx+dz*dz <= 100 {
				return nil
			}
		}
	}
	var fallbackBuf [16]*mob
	var candidates []*mob
	if idx != nil && int(mobHoglin) < len(idx.kindBuckets) {
		candidates = idx.kindBuckets[mobHoglin]
	} else {
		candidates = fallbackBuf[:0]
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
	if best != nil {
		source.PiglinHuntTargetID = best.ID
		cooldown := 600 + int(s.nextInt(1801))
		source.PiglinHuntCooldown = cooldown
		// broadcastAngerTarget：8 格内成年猪灵共享目标与狩猎冷却。
		if idx != nil && int(mobPiglin) < len(idx.kindBuckets) {
			for _, other := range idx.kindBuckets[mobPiglin] {
				if other == nil || other == source || other.Dead || other.Kind != mobPiglin ||
					other.Baby || other.Dim != source.Dim || !s.mobQueryStillPresentLocked(other) {
					continue
				}
				dx, dz := other.X-source.X, other.Z-source.Z
				if dx*dx+dz*dz <= 64 {
					other.PiglinHuntTargetID = best.ID
					other.PiglinHuntCooldown = 600 + int(s.nextInt(1801))
				}
			}
		} else {
			for _, other := range s.mobs {
				if other == nil || other == source || other.Dead || other.Kind != mobPiglin ||
					other.Baby || other.Dim != source.Dim {
					continue
				}
				dx, dz := other.X-source.X, other.Z-source.Z
				if dx*dx+dz*dz <= 64 {
					other.PiglinHuntTargetID = best.ID
					other.PiglinHuntCooldown = 600 + int(s.nextInt(1801))
				}
			}
		}
	}
	return best
}

// tickPiglinBabyRide 处理幼年猪灵骑乘幼年疣猪兽：原版 PiglinAi
// babySometimesRideBabyHoglin 以 10–40 秒间隔选中 NEAREST_VISIBLE_BABY_HOGLIN
// 并保持 10–30 秒 RIDE_TARGET。这里用追随/贴附近似座位；骑乘中位置随
// 疣猪兽移动，返回 handled=true 表示本 tick 不再执行普通游荡。
func (s *Server) tickPiglinBabyRide(w *world.World, m *mob) (handled, moved bool) {
	if s == nil || m == nil || m.Kind != mobPiglin || !m.Baby || m.Dead {
		return false, false
	}
	if m.PiglinRideCooldown > 0 {
		m.PiglinRideCooldown--
	}
	if m.PiglinRideTicks > 0 {
		hoglin := s.mobs[m.PiglinRideHoglinID]
		if hoglin == nil || hoglin.Dead || hoglin.Kind != mobHoglin || hoglin.Dim != m.Dim ||
			!isFiniteFloat64(hoglin.X) || !isFiniteFloat64(hoglin.Y) || !isFiniteFloat64(hoglin.Z) {
			m.PiglinRideTicks = 0
			m.PiglinRideHoglinID = 0
			return false, false
		}
		m.PiglinRideTicks--
		nx, ny, nz := hoglin.X, hoglin.Y+1.2, hoglin.Z
		changed := math.Abs(m.X-nx) > 1e-4 || math.Abs(m.Y-ny) > 1e-4 || math.Abs(m.Z-nz) > 1e-4
		if changed {
			m.X, m.Y, m.Z = nx, ny, nz
			m.Yaw = hoglin.Yaw
		}
		if m.PiglinRideTicks == 0 {
			m.PiglinRideHoglinID = 0
			m.PiglinRideCooldown = 400 + int(s.nextInt(1201))
		}
		return true, changed
	}
	if m.PiglinRideCooldown > 0 || w == nil || !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Z) {
		return false, false
	}
	idx := s.ensureMobQueryIndexLocked()
	var fallbackBuf [16]*mob
	var candidates []*mob
	if idx != nil && int(mobHoglin) < len(idx.kindBuckets) {
		candidates = idx.kindBuckets[mobHoglin]
	} else {
		candidates = fallbackBuf[:0]
		for _, candidate := range s.mobs {
			if candidate != nil && candidate.Kind == mobHoglin {
				candidates = append(candidates, candidate)
			}
		}
	}
	var target *mob
	bestSq := 8.0 * 8.0
	for _, candidate := range candidates {
		if candidate == nil || candidate.Dead || !candidate.Baby || candidate.Dim != m.Dim ||
			!isFiniteFloat64(candidate.X) || !isFiniteFloat64(candidate.Y) || !isFiniteFloat64(candidate.Z) ||
			!s.mobQueryStillPresentLocked(candidate) {
			continue
		}
		dx, dz := candidate.X-m.X, candidate.Z-m.Z
		if d := dx*dx + dz*dz; d < bestSq {
			bestSq, target = d, candidate
		}
	}
	if target == nil {
		m.PiglinRideCooldown = 200
		return false, false
	}
	if math.Hypot(target.X-m.X, target.Z-m.Z) <= 1.5 {
		m.PiglinRideHoglinID = target.ID
		m.PiglinRideTicks = 200 + int(s.nextInt(401))
		m.X, m.Y, m.Z = target.X, target.Y+1.2, target.Z
		return true, true
	}
	return true, s.navigateMob(w, m, target.X, target.Y, target.Z, 0.055*1.1)
}

// tickPiglinHunt 结算猪灵对疣猪兽的一次追击或近战。handled=true 表示本 tick
// 已消费该生物；moved 表示产生了位移。调用方必须持有 entityMu。
func (s *Server) tickPiglinHunt(w *world.World, m *mob, stats mobStats,
	targets []mobTargetPlayer, envs *[]mobEnvironment) (handled, moved bool) {
	if s == nil {
		return false, false
	}
	if m != nil && m.Kind == mobPiglin && m.PiglinHuntCooldown > 0 {
		m.PiglinHuntCooldown--
	}
	if w == nil || m == nil || m.Dead || m.Baby || !piglinHunts(m.Kind) ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false, false
	}
	prey := s.nearestPiglinHuntPreyLocked(m)
	if prey == nil || !isFiniteFloat64(prey.X) || !isFiniteFloat64(prey.Y) || !isFiniteFloat64(prey.Z) {
		return false, false
	}
	preyDistance := math.Hypot(prey.X-m.X, prey.Z-m.Z)
	// 玩家目标优先：只有在玩家确实更近、且猪灵没有因金装忽略该玩家时，
	// 才把本 tick 交回通用玩家分支。
	for i := range targets {
		target := &targets[i]
		if !target.attackable || target.dim != m.Dim || target.player == nil ||
			target.player.gameModeID() == uint8(config.GameModeSpectator) ||
			!isFiniteFloat64(target.x) || !isFiniteFloat64(target.z) ||
			mobIgnoresPlayer(m, target.player) {
			continue
		}
		dx, dz := target.x-m.X, target.z-m.Z
		if math.Abs(dx) >= preyDistance || math.Abs(dz) >= preyDistance {
			continue
		}
		if math.Hypot(dx, dz) < preyDistance {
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
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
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

// piglinRepellentBlock 报告方块是否为猪灵排斥源（灵魂火/灵魂火把/灵魂灯笼/灵魂营火）。
func piglinRepellentBlock(name string) bool {
	switch name {
	case "minecraft:soul_fire", "minecraft:soul_torch", "minecraft:soul_wall_torch",
		"minecraft:soul_lantern", "minecraft:soul_campfire":
		return true
	}
	return false
}

// nearestPiglinRepellent 扫描猪灵周围 8×4×8 格内最近的灵魂火系排斥方块。
func (s *Server) nearestPiglinRepellent(w *world.World, m *mob) (float64, float64, bool) {
	if s == nil || w == nil || m == nil ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return 0, 0, false
	}
	flags := getAIStateFlags()
	flagsLen := len(flags)
	cx, cy, cz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	bestSq := 65
	bestX, bestZ := 0.0, 0.0
	found := false
	var column [5]uint16
	for dx := -8; dx <= 8; dx++ {
		dxSq := dx * dx
		if dxSq >= bestSq {
			continue
		}
		bx := cx + dx
		for dz := -8; dz <= 8; dz++ {
			dSq := dxSq + dz*dz
			if dSq > 64 || dSq >= bestSq {
				continue
			}
			bz := cz + dz
			n := w.LoadedColumn(bx, cy-2, cy+2, bz, column[:])
			for i := 0; i < n; i++ {
				state := column[i]
				if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagPiglinRepellent == 0 {
					continue
				}
				bestSq = dSq
				bestX = float64(bx) + 0.5
				bestZ = float64(bz) + 0.5
				found = true
				break
			}
		}
	}
	return bestX, bestZ, found
}
