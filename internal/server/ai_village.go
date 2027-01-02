//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 村民 gossip 与村庄铁傀儡生成。
//
// 原版 1.21.11 的村庄机制由 POI、Brain 记忆与 GossipContainer 共同驱动：
// 村民被玩家/生物攻击时写入负面声望，村庄在足够多“最近睡过觉”的村民
// 同意、且附近没有已检测到的铁傀儡时生成铁傀儡；每个村民最多保存
// MAX_GOSSIP_TOPICS 条 gossip 并按天衰减。gmcs 没有 POI 索引与村庄边界，
// 这里实现可观察的简化版：
//   - 每个村民只保存最近一次攻击者的名字/类型名与一个负面声望值，
//     受击后 1200 tick 没有再次受击就清空（原版 gossip 会向附近村民传播，
//     本实现不传播）；
//   - 受击只标记“下次 tick 重新检查生成条件”，实际生成在 tickMobs 的
//     实体锁外完成，避免在伤害路径里生成实体；
//   - 简化条件：同维度 10 格 AABB 内至少 5 个村民、范围内至少有一张床
//     与一个工作站、16 格内没有存活铁傀儡；原版的 lastSlept 记忆与
//     GolemSensor 的 600 tick 检测记忆不单独建模；
//   - 生成成功后该村民进入 600 tick 冷却，避免连续受击刷出大量铁傀儡。
//
// 这些常量都是近似值，未与官方服务端逐 tick 对拍；gossip/冷却只保存在
// 内存中，不写入 entities.json。
const (
	// villagerGossipPerHit 是每次玩家/生物攻击写入的负面声望点数。
	villagerGossipPerHit = 5
	// villagerGossipFloor 是简化声望的下限（原版 GOSSIP 值有上下界）。
	villagerGossipFloor = -100
	// villagerGossipTicks 是单条 gossip 的记忆窗口（原版 GOSSIP_COOLDOWN
	// 为 1200 tick）。
	villagerGossipTicks = 1200
	// villageGolemMinVillagers 对应原版
	// HOW_MANY_VILLAGERS_NEED_TO_AGREE_TO_SPAWN_A_GOLEM = 5。
	villageGolemMinVillagers = 5
	// villageGolemVillageRange 对应原版 spawnGolemIfNeeded 的
	// AABB.inflate(10, 10, 10)；床/工作站也按同一范围检查。
	villageGolemVillageRange = 10.0
	// villageGolemDetectRange 对应 GolemSensor 的检测范围量级（16 格）。
	villageGolemDetectRange = 16.0
	// villageGolemSpawnCooldownTicks 是同一村民两次触发之间的冷却。
	villageGolemSpawnCooldownTicks = 600
	// villageGolemSpawnAttempts 是寻找可站立生成点的随机尝试次数。
	villageGolemSpawnAttempts = 12
)

// pendingVillageGolemSpawn 是一次待生成的村庄铁傀儡。锁内只记录位置，
// tickMobs 解锁后再调用 addMobSpawn（它会重新获取 entityMu）。
type pendingVillageGolemSpawn struct {
	dim     world.Dimension
	x, y, z float64
}

// tickVillagerGossipLocked 推进单个村民的 gossip 衰减，并在受击标记仍在
// 时重新检查村庄铁傀儡生成条件。返回待生成的位置（没有生成时 ok=false）。
// 调用方必须持有 entityMu。
func (s *Server) tickVillagerGossipLocked(m *mob) (pendingVillageGolemSpawn, bool) {
	if s == nil || m == nil || m.Kind != mobVillager || m.Dead {
		return pendingVillageGolemSpawn{}, false
	}
	if m.VillageGolemCooldown > 0 {
		m.VillageGolemCooldown--
	}
	s.tickVillagerGossipStateLocked(m)
	if !m.VillageGolemSpawnPending {
		return pendingVillageGolemSpawn{}, false
	}
	m.VillageGolemSpawnPending = false
	if m.VillageGolemCooldown > 0 {
		return pendingVillageGolemSpawn{}, false
	}
	spawn, ok := s.villageGolemSpawnLocked(m)
	if !ok {
		return pendingVillageGolemSpawn{}, false
	}
	m.VillageGolemCooldown = villageGolemSpawnCooldownTicks
	return spawn, true
}

// villageGolemSpawnLocked 检查简化村庄条件并选择一个可站立的生成点。
// 调用方必须持有 entityMu。
func (s *Server) villageGolemSpawnLocked(v *mob) (pendingVillageGolemSpawn, bool) {
	if s == nil || v == nil || v.Dead || v.Kind != mobVillager {
		return pendingVillageGolemSpawn{}, false
	}
	w := s.worldFor(v.Dim)
	if w == nil {
		return pendingVillageGolemSpawn{}, false
	}
	idx := s.ensureMobQueryIndexLocked()
	villagers := 0
	if idx != nil && int(mobVillager) < len(idx.kindBuckets) {
		for _, other := range idx.kindBuckets[mobVillager] {
			if other == nil || other.Dead || other.Kind != mobVillager || other.Dim != v.Dim ||
				!s.mobQueryStillPresentLocked(other) {
				continue
			}
			if mobWithinVillageBox(v, other, villageGolemVillageRange) {
				villagers++
				if villagers >= villageGolemMinVillagers {
					break
				}
			}
		}
	} else {
		for _, other := range s.mobs {
			if other == nil || other.Dead || other.Kind != mobVillager || other.Dim != v.Dim {
				continue
			}
			if mobWithinVillageBox(v, other, villageGolemVillageRange) {
				villagers++
				if villagers >= villageGolemMinVillagers {
					break
				}
			}
		}
	}
	if villagers < villageGolemMinVillagers {
		return pendingVillageGolemSpawn{}, false
	}
	const detectRangeSq = villageGolemDetectRange * villageGolemDetectRange
	if idx != nil && int(mobIronGolem) < len(idx.kindBuckets) {
		for _, other := range idx.kindBuckets[mobIronGolem] {
			if other == nil || other.Dead || other.Kind != mobIronGolem || other.Dim != v.Dim ||
				!s.mobQueryStillPresentLocked(other) {
				continue
			}
			dx, dz := other.X-v.X, other.Z-v.Z
			if dx*dx+dz*dz <= detectRangeSq {
				return pendingVillageGolemSpawn{}, false
			}
		}
	} else {
		for _, other := range s.mobs {
			if other == nil || other.Dead || other.Kind != mobIronGolem || other.Dim != v.Dim {
				continue
			}
			dx, dz := other.X-v.X, other.Z-v.Z
			if dx*dx+dz*dz <= detectRangeSq {
				return pendingVillageGolemSpawn{}, false
			}
		}
	}
	if !s.villageHasBedAndWorkstationLocked(w, v) {
		return pendingVillageGolemSpawn{}, false
	}
	for attempt := 0; attempt < villageGolemSpawnAttempts; attempt++ {
		x := v.X + float64(s.nextInt(2*int(villageGolemVillageRange)+1)-int(villageGolemVillageRange))
		z := v.Z + float64(s.nextInt(2*int(villageGolemVillageRange)+1)-int(villageGolemVillageRange))
		if !s.insideBorder(x, z) {
			continue
		}
		groundY, ok := s.mobGroundY(w, v, int(math.Floor(x)), int(math.Floor(z)), v.Y)
		if !ok || math.Abs(groundY-v.Y) > 4 {
			continue
		}
		if w.Collides(mobBox(x, groundY, z)) {
			continue
		}
		return pendingVillageGolemSpawn{dim: v.Dim, x: x, y: groundY, z: z}, true
	}
	return pendingVillageGolemSpawn{}, false
}

// villageHasBedAndWorkstationLocked 在村民周围 10 格 AABB 内查找床与工作站。
// 调用方必须持有 entityMu。
func (s *Server) villageHasBedAndWorkstationLocked(w *world.World, v *mob) bool {
	if s == nil || w == nil || v == nil {
		return false
	}
	flags := getAIStateFlags()
	flagsLen := len(flags)
	centerX := int(math.Floor(v.X))
	centerY := int(math.Floor(v.Y))
	centerZ := int(math.Floor(v.Z))
	const limit = int(villageGolemVillageRange)
	var column [2*limit + 1]uint16
	hasBed, hasWorkstation := false, false
	for dx := -limit; dx <= limit; dx++ {
		bx := centerX + dx
		for dz := -limit; dz <= limit; dz++ {
			n := w.LoadedColumn(bx, centerY-limit, centerY+limit, centerZ+dz, column[:])
			for i := 0; i < n; i++ {
				state := column[i]
				if state == world.AirBlock || int(state) >= flagsLen {
					continue
				}
				f := flags[state]
				if f&aiStateFlagBed != 0 {
					hasBed = true
				}
				if f&aiStateFlagWorkstation != 0 {
					hasWorkstation = true
				}
				if hasBed && hasWorkstation {
					return true
				}
			}
		}
	}
	return false
}

// mobWithinVillageBox 报告 a 是否位于 b 周围 range 格的立方 AABB 内
// （原版 Village.spawnGolemIfNeeded 使用 inflate(10,10,10)）。
func mobWithinVillageBox(a, b *mob, rangeBlocks float64) bool {
	if a == nil || b == nil || rangeBlocks < 0 ||
		!isFiniteFloat64(a.X) || !isFiniteFloat64(a.Y) || !isFiniteFloat64(a.Z) ||
		!isFiniteFloat64(b.X) || !isFiniteFloat64(b.Y) || !isFiniteFloat64(b.Z) {
		return false
	}
	return math.Abs(a.X-b.X) <= rangeBlocks &&
		math.Abs(a.Y-b.Y) <= rangeBlocks &&
		math.Abs(a.Z-b.Z) <= rangeBlocks
}

// 村民工作/休息日程（原版 VillagerSchedules.WORK 的可观察近似）。
//
// 1.21.11 的村民由 Brain 的 Schedule 驱动：WORK 日程在 2000 tick 进入工作
// 活动、9000 tick 进入集会、12000 tick 进入休息；工作活动会走向已认领的
// 工作站，休息活动会回到床。gmcs 没有 Brain/POI 索引，因此只实现日程中
// 最容易被观察到的两个移动目标：
//   - 2000–8999 tick：有工作站的村民走向 JobSite；
//   - 12000–23999 tick：走向 16 格内最近的床；
//   - 其它时段交回普通游荡（对应集会和空闲活动）。
//
// 已知近似：不建模工作站/床的占用、集会点、村民之间的交谈与睡觉姿态；
// 找不到床时原地等待并每 100 tick 重新扫描（原版会持续搜索 POI）。床和
// 工作站的坐标只保存在内存中，不写入 entities.json。
const (
	// villagerWorkStart/villagerWorkEnd 对应 WORK 日程的 2000–9000 tick。
	villagerWorkStart = 2000
	villagerWorkEnd   = 9000
	// villagerRestStart 对应 REST 日程起点 12000 tick。
	villagerRestStart = 12000
	// villagerScheduleBedRange/villagerScheduleBedHeight 是床扫描范围
	// （水平 16 格、垂直 ±4 格），避免每 tick 对全村庄做 POI 搜索。
	villagerScheduleBedRange  = 16
	villagerScheduleBedHeight = 4
	// villagerScheduleArriveRange 是到达工作站/床后停止寻路的水平距离。
	villagerScheduleArriveRange = 2.0
	// villagerScheduleRetryTicks 是找不到床时的重新扫描间隔。
	villagerScheduleRetryTicks = 100
)

// villagerSchedulePhase 是简化日程的当前时段。
type villagerSchedulePhase uint8

const (
	villagerScheduleIdle villagerSchedulePhase = iota
	villagerScheduleWork
	villagerScheduleRest
)

// villagerSchedulePhaseFor 把世界时间映射到日程时段。worldAge 可能超过一天，
// 因此先按 24000 tick 归一化。
func villagerSchedulePhaseFor(dayTime int64) villagerSchedulePhase {
	dayTime %= worldDayLength
	if dayTime < 0 {
		dayTime += worldDayLength
	}
	switch {
	case dayTime >= villagerWorkStart && dayTime < villagerWorkEnd:
		return villagerScheduleWork
	case dayTime >= villagerRestStart:
		return villagerScheduleRest
	default:
		return villagerScheduleIdle
	}
}

// findVillagerBedLocked 在村民周围查找最近的床方块。调用方必须持有 entityMu。
func (s *Server) findVillagerBedLocked(w *world.World, v *mob) ([3]int, bool) {
	if s == nil || w == nil || v == nil {
		return [3]int{}, false
	}
	flags := getAIStateFlags()
	flagsLen := len(flags)
	centerX := int(math.Floor(v.X))
	centerY := int(math.Floor(v.Y))
	centerZ := int(math.Floor(v.Z))
	bestDistSq := math.MaxInt
	var best [3]int
	var column [2*villagerScheduleBedHeight + 1]uint16
	for dx := -villagerScheduleBedRange; dx <= villagerScheduleBedRange; dx++ {
		dxSq := dx * dx
		if dxSq >= bestDistSq {
			continue
		}
		x := centerX + dx
		for dz := -villagerScheduleBedRange; dz <= villagerScheduleBedRange; dz++ {
			horizSq := dxSq + dz*dz
			if horizSq >= bestDistSq {
				continue
			}
			z := centerZ + dz
			n := w.LoadedColumn(x, centerY-villagerScheduleBedHeight, centerY+villagerScheduleBedHeight, z, column[:])
			for i := 0; i < n; i++ {
				state := column[i]
				if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagBed == 0 {
					continue
				}
				dy := i - villagerScheduleBedHeight
				distSq := horizSq + dy*dy
				if distSq < bestDistSq {
					bestDistSq = distSq
					best = [3]int{x, centerY + dy, z}
				}
			}
		}
	}
	return best, bestDistSq != math.MaxInt
}

// villagerBedAt 报告坐标处是否仍是床；用于目标失效后重新扫描。
func (s *Server) villagerBedAt(w *world.World, pos [3]int) bool {
	if s == nil || w == nil {
		return false
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	return state != world.AirBlock && aiStateFlagOf(state)&aiStateFlagBed != 0
}

// tickVillagerSchedule 推进村民工作日/休息日目标移动。handled=false 表示
// 当前时段不接管移动（继续普通游荡）；handled=true 时 moved 表示本 tick
// 是否产生了位移。调用方必须持有 entityMu。
func (s *Server) tickVillagerSchedule(w *world.World, m *mob, stats mobStats) (handled, moved bool) {
	if s == nil || w == nil || m == nil || m.Kind != mobVillager || m.Dead || m.Baby {
		return false, false
	}
	phase := villagerSchedulePhaseFor(s.worldAge.Load())
	if m.VillagerSchedulePhase != uint8(phase) {
		m.VillagerSchedulePhase = uint8(phase)
		m.VillagerScheduleTargetSet = false
		m.VillagerScheduleCooldown = 0
		m.clearPath()
		m.PathStep = 0
		m.WanderTicks = 0
	}
	if m.VillagerScheduleCooldown > 0 {
		m.VillagerScheduleCooldown--
	}
	switch phase {
	case villagerScheduleWork:
		m.VillagerSleeping = false
		if !m.HasJobSite {
			// 无业/无工作站村民在 WORK 日程中不会走向工作站，交给游荡。
			return false, false
		}
		if !m.VillagerScheduleTargetSet || m.VillagerScheduleTarget != m.JobSite {
			m.VillagerScheduleTarget = m.JobSite
			m.VillagerScheduleTargetSet = true
		}
	case villagerScheduleRest:
		if !m.VillagerScheduleTargetSet {
			if m.VillagerScheduleCooldown > 0 {
				// 上次扫描没有找到床：原地等待下一次扫描，避免夜间游荡。
				return true, false
			}
			bed, ok := s.findVillagerBedLocked(w, m)
			if !ok {
				m.VillagerSleeping = false
				m.VillagerScheduleCooldown = villagerScheduleRetryTicks
				return true, false
			}
			m.VillagerScheduleTarget = bed
			m.VillagerScheduleTargetSet = true
		}
	default:
		m.VillagerSleeping = false
		m.VillagerScheduleTargetSet = false
		return false, false
	}
	target := m.VillagerScheduleTarget
	targetX := float64(target[0]) + 0.5
	targetZ := float64(target[2]) + 0.5
	if math.Hypot(targetX-m.X, targetZ-m.Z) <= villagerScheduleArriveRange {
		m.clearPath()
		m.PathStep = 0
		m.WanderTicks = 0
		if phase == villagerScheduleRest && !s.villagerBedAt(w, target) {
			m.VillagerSleeping = false
			m.VillagerScheduleTargetSet = false
			m.VillagerScheduleCooldown = villagerScheduleRetryTicks
		} else if phase == villagerScheduleRest {
			m.VillagerSleeping = true
		}
		return true, false
	}
	m.VillagerSleeping = false
	return true, s.navigateMob(w, m, targetX, m.Y, targetZ, stats.walkSpeed)
}
