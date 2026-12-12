//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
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

// recordVillagerGossipLocked 记录一次对村民的攻击并标记下次 tick 检查
// 铁傀儡生成条件。attack 是攻击者玩家名或生物类型名；空字符串（环境伤害）
// 不写入 gossip。调用方必须持有 entityMu。
func (s *Server) recordVillagerGossipLocked(m *mob, attacker string) {
	if s == nil || m == nil || m.Kind != mobVillager || m.Dead || attacker == "" {
		return
	}
	m.VillagerGossipName = attacker
	m.VillagerGossipReputation -= villagerGossipPerHit
	if m.VillagerGossipReputation < villagerGossipFloor {
		m.VillagerGossipReputation = villagerGossipFloor
	}
	m.VillagerGossipTicks = villagerGossipTicks
	m.VillageGolemSpawnPending = true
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
	if m.VillagerGossipTicks > 0 {
		m.VillagerGossipTicks--
		if m.VillagerGossipTicks == 0 {
			m.VillagerGossipName = ""
			m.VillagerGossipReputation = 0
		}
	}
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
	if v == nil || v.Dead || v.Kind != mobVillager {
		return pendingVillageGolemSpawn{}, false
	}
	w := s.worldFor(v.Dim)
	if w == nil {
		return pendingVillageGolemSpawn{}, false
	}
	villagers := 0
	for _, other := range s.mobs {
		if other == nil || other.Dead || other.Kind != mobVillager || other.Dim != v.Dim {
			continue
		}
		if mobWithinVillageBox(v, other, villageGolemVillageRange) {
			villagers++
		}
	}
	if villagers < villageGolemMinVillagers {
		return pendingVillageGolemSpawn{}, false
	}
	for _, other := range s.mobs {
		if other == nil || other.Dead || other.Kind != mobIronGolem || other.Dim != v.Dim {
			continue
		}
		if math.Hypot(other.X-v.X, other.Z-v.Z) <= villageGolemDetectRange {
			return pendingVillageGolemSpawn{}, false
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
	if w == nil || v == nil {
		return false
	}
	centerX := int(math.Floor(v.X))
	centerY := int(math.Floor(v.Y))
	centerZ := int(math.Floor(v.Z))
	limit := int(villageGolemVillageRange)
	hasBed, hasWorkstation := false, false
	for dx := -limit; dx <= limit; dx++ {
		for dy := -limit; dy <= limit; dy++ {
			for dz := -limit; dz <= limit; dz++ {
				state := w.BlockAtNoLoad(centerX+dx, centerY+dy, centerZ+dz)
				if state == world.AirBlock {
					continue
				}
				name, ok := s.blockNameOf(state)
				if !ok {
					continue
				}
				if _, ok := registry.PlacementBeds[name]; ok {
					hasBed = true
				}
				if _, ok := jobSiteProfession(name); ok {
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
	if a == nil || b == nil {
		return false
	}
	return math.Abs(a.X-b.X) <= rangeBlocks &&
		math.Abs(a.Y-b.Y) <= rangeBlocks &&
		math.Abs(a.Z-b.Z) <= rangeBlocks
}
