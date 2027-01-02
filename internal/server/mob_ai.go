//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// zombieFamily 报告该生物是否属于原版 Zombie 家族。原版 Zombie.hurtServer
// 在困难难度下按 spawn_reinforcements 属性概率呼叫同类增援；这里保留
// gmcs 既有的 16 格群体仇恨近似，并在下面实现可观察的增援生成与破门。
var zombieFamilyTable = [mobKindCount]bool{
	mobZombie:         true,
	mobHusk:           true,
	mobDrowned:        true,
	mobZombieVillager: true,
}

func zombieFamily(kind mobKind) bool {
	return kind < mobKindCount && zombieFamilyTable[kind]
}

// alertZombieGroupLocked 让 16 格内的僵尸家族记住攻击者并加入追击。
// 调用方必须持有 entityMu。
func (s *Server) alertZombieGroupLocked(source *mob, attacker string) {
	if source == nil || attacker == "" || !zombieFamily(source.Kind) {
		return
	}
	for _, other := range s.mobs {
		if other == nil || other == source || other.Dead || other.Dim != source.Dim || !zombieFamily(other.Kind) {
			continue
		}
		dx, dz := other.X-source.X, other.Z-source.Z
		distSq := dx*dx + dz*dz
		if distSq > 16*16 {
			continue
		}
		// 原版僵尸增援按难度概率触发；2 格内保证，远处 50% 近似。
		if distSq > 2*2 && s.nextRandom()%2 != 0 {
			continue
		}
		other.HurtByName = attacker
		other.HurtByTicks = 200
		other.Angry = true
	}
}

// alertZombieGroupWithReinforcementLocked 在群体仇恨之外追加一次
// Zombie.hurtServer 增援判定，返回锁外待生成的请求。
// 调用方必须持有 entityMu。
func (s *Server) alertZombieGroupWithReinforcementLocked(source *mob, attacker string) []zombieReinforcement {
	s.alertZombieGroupLocked(source, attacker)
	return s.zombieReinforcementLocked(source, attacker)
}

// 僵尸增援常量来自 1.21.11 Zombie.java 反编译常量：
//   - REINFORCEMENT_ATTEMPTS = 50；
//   - REINFORCEMENT_RANGE_MIN = 7、REINFORCEMENT_RANGE_MAX = 40；
//   - ZOMBIE_REINFORCEMENT_CALLEE_CHARGE = -0.05（每次呼叫后新僵尸的
//     spawn_reinforcements 属性减 0.05）。
//
// gmcs 额外限制单只僵尸最多呼叫 3 次、附近同类最多 16 只，避免概率链
// 在极端随机下无限扩张（原版没有这两个硬上限，属于近似保护）。
const (
	zombieReinforcementAttempts          = 50
	zombieReinforcementRangeMin          = 7
	zombieReinforcementRangeMax          = 40
	zombieReinforcementCalleeCharge      = 0.05
	zombieReinforcementMaxCallsPerSource = 3
	zombieReinforcementMaxNearby         = 16
	zombieReinforcementNearbyRange       = 64.0
)

// zombieReinforcement 是一次在 entityMu 解锁后执行的增援生成请求。
type zombieReinforcement struct {
	dim      world.Dimension
	kind     mobKind
	x, y, z  float64
	attacker string
	// chance 是新僵尸的 spawn_reinforcements 属性（0–0.05，已扣
	// ZOMBIE_REINFORCEMENT_CALLEE_CHARGE）。
	chance float64
}

// zombieReinforcementLocked 按 Zombie.hurtServer 的规则判定是否呼叫增援：
// 目标存在、困难难度、level.isSpawningMonsters()、随机数小于
// spawn_reinforcements 属性、50 次 7–40 格随机落点检查。成功时扣减呼叫者
// 属性并返回一个待生成请求。调用方必须持有 entityMu。
func (s *Server) zombieReinforcementLocked(source *mob, attacker string) []zombieReinforcement {
	if source == nil || attacker == "" {
		return nil
	}
	// 注意：不检查 source.Dead。伤害结算成功（damageMob 返回 true）时
	// 目标此前必然活着；箭矢可能在本 tick 击杀僵尸，但原版
	// Zombie.hurtServer 在 super.hurtServer 成功后仍会掷增援，因此不能用
	// Dead 丢掉致死命中的增援。
	// Zombie.hurtServer 只在 Difficulty.HARD 触发（1.21.11 反编译确认）。
	if s.difficultyID() != uint8(config.DifficultyHard) || !s.mobsEnabled ||
		!s.config.SpawnMonsters || s.config.MaxMobs <= 0 || !s.rules.doMobSpawning.Load() {
		return nil
	}
	if source.ReinforcementChance <= 0 || source.ReinforcementCalls >= zombieReinforcementMaxCallsPerSource {
		return nil
	}
	if len(s.mobs) >= s.config.MaxMobs || s.zombieReinforcementNearbyLocked(source) >= zombieReinforcementMaxNearby {
		return nil
	}
	if s.nextRandomFloat24() >= source.ReinforcementChance {
		return nil
	}
	w := s.worldFor(source.Dim)
	if w == nil {
		return nil
	}
	x, y, z, ok := s.zombieReinforcementSpawnPointLocked(source, w)
	if !ok {
		return nil
	}
	// Zombie.summonReinforcements：呼叫者与新僵尸各叠加一次
	// reinforcement_caller_charge / reinforcement_callee_charge（-0.05）。
	source.ReinforcementCalls++
	source.ReinforcementChance = max(0, source.ReinforcementChance-zombieReinforcementCalleeCharge)
	chance := max(0, s.nextRandomFloat24()*0.1-zombieReinforcementCalleeCharge)
	return []zombieReinforcement{{
		dim: source.Dim, kind: source.Kind, x: x, y: y, z: z,
		attacker: attacker, chance: chance,
	}}
}

// zombieReinforcementNearbyLocked 统计 source 周围 64 格内同维度的僵尸家族
// 数量，用于 gmcs 的增援硬上限。调用方必须持有 entityMu。
func (s *Server) zombieReinforcementNearbyLocked(source *mob) int {
	count := 0
	const rangeSq = zombieReinforcementNearbyRange * zombieReinforcementNearbyRange
	for _, other := range s.mobs {
		if other == nil || other.Dead || other.Dim != source.Dim || !zombieFamily(other.Kind) {
			continue
		}
		dx, dz := other.X-source.X, other.Z-source.Z
		if dx*dx+dz*dz <= rangeSq {
			count++
		}
	}
	return count
}

// zombieReinforcementSpawnPointLocked 执行原版 50 次落点采样：x/y/z 每个轴
// 取 7–40 格距离再乘以 -1/0/1 的随机符号；候选点要求区块已加载、没有
// 7 格内玩家、并能找到可站立地面（gmcs 用 mobGroundY 向下吸附近似原版的
// spawn position 检查）。调用方必须持有 entityMu。
func (s *Server) zombieReinforcementSpawnPointLocked(source *mob, w *world.World) (float64, float64, float64, bool) {
	if source == nil || w == nil ||
		math.IsNaN(source.X) || math.IsInf(source.X, 0) ||
		math.IsNaN(source.Y) || math.IsInf(source.Y, 0) ||
		math.IsNaN(source.Z) || math.IsInf(source.Z, 0) {
		return 0, 0, 0, false
	}
	baseX := int(math.Floor(source.X))
	baseY := int(math.Floor(source.Y))
	baseZ := int(math.Floor(source.Z))
	players := s.playerSnapshot()
	const rangeSpan = zombieReinforcementRangeMax - zombieReinforcementRangeMin + 1
	probe := mob{Kind: source.Kind, Dim: source.Dim}
	for attempt := 0; attempt < zombieReinforcementAttempts; attempt++ {
		ox := (zombieReinforcementRangeMin + s.nextInt(rangeSpan)) * (s.nextInt(3) - 1)
		oy := (zombieReinforcementRangeMin + s.nextInt(rangeSpan)) * (s.nextInt(3) - 1)
		oz := (zombieReinforcementRangeMin + s.nextInt(rangeSpan)) * (s.nextInt(3) - 1)
		x := baseX + ox
		y := baseY + oy
		z := baseZ + oz
		fx, fy, fz := float64(x)+0.5, float64(y), float64(z)+0.5
		if !s.insideBorder(fx, fz) || !w.ChunkLoaded(x, z) {
			continue
		}
		if r2105ZombieReinforcementNearPlayer(players, source.Dim, fx, fy, fz) {
			continue
		}
		probe.X, probe.Y, probe.Z = fx, fy, fz
		groundY, ok := s.mobGroundY(w, &probe, x, z, fy)
		if !ok {
			continue
		}
		return fx, groundY, fz, true
	}
	return 0, 0, 0, false
}

// zombieReinforcementNearPlayerLocked 报告候选点 7 格内是否有玩家；对应原版
// ServerLevel.isCloseToPlayer(pos, 7.0)。调用方必须持有 entityMu。
func (s *Server) zombieReinforcementNearPlayerLocked(dim world.Dimension, x, y, z float64) bool {
	return r2105ZombieReinforcementNearPlayer(s.playerSnapshot(), dim, x, y, z)
}

func r2105ZombieReinforcementNearPlayer(players []*session, dim world.Dimension, x, y, z float64) bool {
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != dim {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if dx*dx+dz*dz < 7*7 && math.Abs(py-y) < 7 {
			return true
		}
	}
	return false
}

// spawnZombieReinforcements 在 entityMu 解锁后生成已排队的增援僵尸；
// addMobSpawnConfigured 会重新获取 entityMu，因此不能持锁调用。
func (s *Server) spawnZombieReinforcements(reinforcements []zombieReinforcement) {
	for _, reinforcement := range reinforcements {
		s.addMobSpawnConfigured(reinforcement.dim, reinforcement.kind,
			reinforcement.x, reinforcement.y, reinforcement.z, 0, false, func(m *mob) {
				m.ReinforcementChance = reinforcement.chance
				m.HurtByName = reinforcement.attacker
				m.HurtByTicks = 200
				m.Angry = true
			})
	}
}

// 僵尸破门常量来自 1.21.11 BreakDoorGoal 反编译：maxBreakingTime = 240
// tick，进度按 0–10 广播；DoorInteractGoal 要求目标门距离生物不超过
// 2.25（平方，约 1.5 格）。gmcs 不建模「只有 canBreakDoors 的僵尸才
// 破门」的生成概率，困难难度下僵尸家族都可以破门（近似）。
const (
	zombieDoorBreakTicks = 240
	zombieDoorBreakReach = 1.5
)

// pendingZombieDoorBreak 是一次在 entityMu 解锁后执行的木门移除。
type pendingZombieDoorBreak struct {
	dim     world.Dimension
	mobID   int32
	x, y, z int
	state   uint16
}

// zombieDoorBreakStepLocked 推进僵尸的 BreakDoorGoal：只在困难难度、
// mobGriefing 开启、目标与相邻关闭木门之间时累计 240 tick。每 20 tick
// 广播原版 1019（僵尸敲木门）世界事件，进度变化时广播 Block Destruction；
// 到期返回待移除的木门，由调用方在锁外广播方块更新。
// 调用方必须持有 entityMu。
func (s *Server) zombieDoorBreakStepLocked(w *world.World, m *mob, targetX, targetZ float64) ([]pendingPacket, *pendingZombieDoorBreak) {
	if m == nil || w == nil || !zombieFamily(m.Kind) || s.difficultyID() != uint8(config.DifficultyHard) ||
		!s.rules.mobGriefing.Load() {
		return s.resetZombieDoorBreakLocked(m), nil
	}
	pos, state, _, ok := s.zombieDoorToBreakLocked(w, m, targetX, targetZ)
	if !ok {
		return s.resetZombieDoorBreakLocked(m), nil
	}
	var packets []pendingPacket
	if m.BreakDoorTicks > 0 && m.BreakDoorPos != pos {
		packets = append(packets, s.resetZombieDoorBreakLocked(m)...)
	}
	if m.BreakDoorTicks == 0 {
		m.BreakDoorPos = pos
		m.BreakDoorProgress = -1
	}
	m.BreakDoorTicks++
	if m.BreakDoorTicks%20 == 0 {
		// BreakDoorGoal.tick：每 20 tick 播放一次敲门世界事件 1019。
		packets = append(packets, pendingPacket{
			dim: m.Dim, x: float64(pos[0]) + 0.5, z: float64(pos[2]) + 0.5,
			packet: protocol.EncodeWorldEvent(1019, pos[0], pos[1], pos[2], 0, false),
		})
	}
	progress := int8(m.BreakDoorTicks * 10 / zombieDoorBreakTicks)
	if progress != m.BreakDoorProgress {
		m.BreakDoorProgress = progress
		packets = append(packets, pendingPacket{
			dim: m.Dim, x: float64(pos[0]) + 0.5, z: float64(pos[2]) + 0.5,
			packet: protocol.EncodeBlockDestruction(m.ID, pos[0], pos[1], pos[2], progress),
		})
	}
	if m.BreakDoorTicks < zombieDoorBreakTicks {
		return packets, nil
	}
	broken := &pendingZombieDoorBreak{
		dim: m.Dim, mobID: m.ID, x: pos[0], y: pos[1], z: pos[2], state: state,
	}
	m.BreakDoorTicks = 0
	m.BreakDoorPos = [3]int{}
	m.BreakDoorProgress = -1
	return packets, broken
}

// resetZombieDoorBreakLocked 清除正在播放的破坏进度并返回移除动画包。
// 调用方必须持有 entityMu。
func (s *Server) resetZombieDoorBreakLocked(m *mob) []pendingPacket {
	if m == nil || m.BreakDoorTicks == 0 {
		return nil
	}
	pos := m.BreakDoorPos
	m.BreakDoorTicks = 0
	m.BreakDoorPos = [3]int{}
	m.BreakDoorProgress = -1
	return []pendingPacket{{
		dim: m.Dim, x: float64(pos[0]) + 0.5, z: float64(pos[2]) + 0.5,
		packet: protocol.EncodeBlockDestruction(m.ID, pos[0], pos[1], pos[2], -1),
	}}
}

// zombieDoorToBreakLocked 寻找僵尸与目标之间、距离不超过 BreakDoorGoal
// 2.25（平方）的关闭木门；铁门与已打开的门不参与。
// 调用方必须持有 entityMu。
func (s *Server) zombieDoorToBreakLocked(w *world.World, m *mob, targetX, targetZ float64) ([3]int, uint16, string, bool) {
	if w == nil || m == nil {
		return [3]int{}, 0, "", false
	}
	vx, vz := targetX-m.X, targetZ-m.Z
	lenSq := vx*vx + vz*vz
	if math.IsNaN(lenSq) || math.IsInf(lenSq, 0) || lenSq < 1e-6 {
		return [3]int{}, 0, "", false
	}
	length := math.Sqrt(lenSq)
	baseX := int(math.Floor(m.X))
	baseZ := int(math.Floor(m.Z))
	var reader aiChunkReader
	reader.reset(w)
	myFloor := int(math.Floor(m.Y))
	lowY := myFloor - 3
	highY := myFloor + 2
	flags := getAIStateFlags()
	flagsLen := len(flags)
	var colBuf [6]uint16
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			bx, bz := baseX+dx, baseZ+dz
			pos, state, name, ok := s.r2105MobDoorAtWithReader(&reader, bx, bz, lowY, highY, flags, flagsLen, &colBuf)
			if !ok || isIronDoorName(name) || doorIsOpenState(name, state) {
				continue
			}
			wx, wz := float64(pos[0])+0.5-m.X, float64(pos[2])+0.5-m.Z
			if wx*wx+wz*wz > zombieDoorBreakReach*zombieDoorBreakReach {
				continue
			}
			// 门必须夹在生物与目标之间：投影在 0..length 内，垂直距离
			// 不超过 0.8 格，且目标在门后至少 0.5 格。
			dot := wx*vx + wz*vz
			if dot <= 0 || dot >= lenSq {
				continue
			}
			projection := dot / length
			if projection <= 0 || projection >= length || length < projection+0.5 {
				continue
			}
			if math.Abs(wx*vz-wz*vx) > 0.8*length {
				continue
			}
			if math.Abs(float64(pos[1])-m.Y) > 1 {
				continue
			}
			return pos, state, name, true
		}
	}
	return [3]int{}, 0, "", false
}

func (s *Server) r2105MobDoorAtWithReader(r *aiChunkReader, x, z, lowY, highY int, flags []uint8, flagsLen int, colBuf *[6]uint16) ([3]int, uint16, string, bool) {
	n := r.loadedColumn(x, lowY, highY, z, colBuf[:])
	if n == 0 {
		return [3]int{}, 0, "", false
	}
	for y := highY; y >= highY-4 && y >= world.WorldMinY; y-- {
		idx := y - lowY
		if idx < 0 || idx >= n {
			continue
		}
		state := colBuf[idx]
		if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
			continue
		}
		name, ok := s.blockNameOf(state)
		if !ok || !isDoorState(state) {
			continue
		}
		half, _ := doorHalfOf(name, state)
		if half == 1 {
			y--
			if y < world.WorldMinY {
				return [3]int{}, 0, "", false
			}
			bidx := y - lowY
			if bidx < 0 || bidx >= n {
				return [3]int{}, 0, "", false
			}
			state = colBuf[bidx]
			if state == world.AirBlock || int(state) >= flagsLen || flags[state]&aiStateFlagDoor == 0 {
				return [3]int{}, 0, "", false
			}
		}
		if name, ok = s.blockNameOf(state); !ok || !isDoorState(state) {
			return [3]int{}, 0, "", false
		}
		return [3]int{x, y, z}, state, name, true
	}
	return [3]int{}, 0, "", false
}

// applyZombieDoorBreak 在 entityMu 解锁后移除门的两半并广播方块更新。
// 原版 BreakDoorGoal 完成时把门直接置为空气（不掉落），并发送破坏粒子。
func (s *Server) applyZombieDoorBreak(broken pendingZombieDoorBreak) {
	w := s.worldFor(broken.dim)
	if w == nil {
		return
	}
	s.broadcastBlockDestruction(broken.dim, broken.mobID, broken.x, broken.y, broken.z, -1)
	current := w.BlockAtNoLoad(broken.x, broken.y, broken.z)
	name, ok := s.blockNameOf(current)
	if !ok || current != broken.state || isIronDoorName(name) || doorIsOpenState(name, current) {
		return
	}
	s.broadcastWorldEvent(broken.dim, [3]int{broken.x, broken.y, broken.z}, worldEventBlockBreak, int32(current))
	if s.removeBlockAndBroadcast(broken.dim, w, broken.x, broken.y, broken.z, current) {
		s.removeDoorPair(w, broken.dim, broken.x, broken.y, broken.z, current)
	}
}

// nearestHostileMobNearLocked 查找 (cx,cz) 附近的敌对生物，供驯服狼
// 保护主人使用。调用方必须持有 entityMu。
func (s *Server) nearestHostileMobNearLocked(source *mob, cx, cz, radius float64) *mob {
	var best *mob
	maxRange := min(radius, sourceFollowRange(source))
	bestDistSq := maxRange * maxRange
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != source.Dim {
			continue
		}
		if mobKinds[candidate.Kind].passive {
			continue
		}
		switch candidate.Kind {
		case mobCreeper, mobIronGolem, mobSnowGolem, mobWolf:
			continue
		}
		dx, dz := candidate.X-cx, candidate.Z-cz
		distSq := dx*dx + dz*dz
		if distSq <= bestDistSq {
			best, bestDistSq = candidate, distSq
		}
	}
	return best
}

// tickWolfDefense 处理驯服狼的主人保护。返回 true 表示本 tick 已处理目标，
// 调用方跳过普通玩家索敌。调用方必须持有 entityMu。
func (s *Server) tickWolfDefense(w *world.World, m *mob, owner *session, stats mobStats, envs *[]mobEnvironment) (bool, bool) {
	if w == nil || m == nil || owner == nil || !owner.isJoined() || owner.isDead() || owner.dimensionID() != m.Dim {
		return false, false
	}
	ox, _, oz, _, _ := owner.playerPosition()
	var target *mob
	followSq := stats.followRange * stats.followRange
	worldAge := s.worldAge.Load()
	// 1) 主人最近被某个生物攻击：优先反击该生物（200 tick 仇恨窗口）。
	if id := owner.lastHurtEntityID.Load(); id != 0 && worldAge-owner.lastHurtAt.Load() <= 200 {
		if attacker := s.mobs[id]; attacker != nil && !attacker.Dead &&
			attacker.Dim == m.Dim && attacker != m {
			dx, dz := attacker.X-m.X, attacker.Z-m.Z
			if dx*dx+dz*dz <= followSq {
				target = attacker
			}
		}
	}
	// 2) 主人最近攻击的生物目标（OwnerHurtTargetGoal）。
	if target == nil {
		if id := owner.lastAttackEntityID.Load(); id != 0 && worldAge-owner.lastAttackAt.Load() <= 200 {
			if attacked := s.mobs[id]; attacked != nil && !attacked.Dead && attacked.Dim == m.Dim {
				dx, dz := attacked.X-m.X, attacked.Z-m.Z
				if dx*dx+dz*dz <= followSq {
					target = attacked
				}
			}
		}
	}
	// 3) 否则保护主人附近的敌对生物。
	if target == nil {
		target = s.nearestHostileMobNearLocked(m, ox, oz, 10)
	}
	if target == nil {
		return false, false
	}
	tx, ty, tz := target.X, target.Y, target.Z
	dx, dz := tx-m.X, tz-m.Z
	if dx*dx+dz*dz <= 2.2*2.2 && math.Abs(ty-m.Y) <= 2 {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 && attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
			m.AttackCooldown = mobAttackCooldown
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			var env mobEnvironment
			s.damageMobFrom(m, target, stats.damage, s.mobAttackDamageTypeID, &env)
			*envs = append(*envs, env)
		}
	} else if s.navigateMob(w, m, tx, ty, tz, stats.walkSpeed) {
		return true, true
	}
	return true, false
}

// goatRamTransition 描述一次 goatRamStep 引起的冲撞状态迁移，供调用方广播
// 低头动画（原版实体事件 58 开始 / 59 结束）。
//   - started：本 tick 从“未冲撞”进入冲撞（客户端应开始低头动画）；
//   - stopped：本 tick 从“冲撞中”退出（条件失效，客户端应结束动画）。
//
// 命中结束的迁移由调用方在结算伤害时自行广播，因为那时冷却才被写入。
type goatRamTransition struct {
	started bool
	stopped bool
}

// goatRamStep 更新山羊这一 tick 的冲撞（Ram）状态，并返回本次的状态迁移。
//
// 1.21.11 的山羊用 brain 任务 PrepareRamTask + RamImpactTask 驱动：先走到选定
// 的起冲点，到达后广播实体事件 58 开始低头动画，蓄力 goatRamPrepareTicks
// （原版 20 tick）后按固定方向以 goatRamSpeedMultiplier 冲刺，命中后广播
// 实体事件 59 并写入随机冷却。gmcs 不建模起冲点寻路，只保留可观察的两段：
// 目标在 3–8 格、视线畅通、山羊站在可站立地面且不在水中时进入冲撞（蓄力
// 阶段 goatRamPrepareSpeedMultiplier、冲刺阶段 goatRamSpeedMultiplier，见
// tickMobs 的山羊分支），命中后由调用方写入冷却。条件失效时退出冲撞，
// 下次重新从 3–8 格开始。
func goatRamStep(w *world.World, m *mob, distance, targetY float64, clear bool) goatRamTransition {
	if m == nil || math.IsNaN(distance) || math.IsInf(distance, 0) || math.IsNaN(targetY) || math.IsInf(targetY, 0) {
		return goatRamTransition{}
	}
	var transition goatRamTransition
	if m.RamCooldown > 0 || !clear || distance > goatRamMaxRange ||
		math.Abs(targetY-m.Y) >= mobAttackVerticalRange || !mobOnStandableGround(w, m) ||
		(m.Ramming && m.RamChargeTicks >= goatRamPrepareTicks+goatRamMaxChargeTicks) {
		transition.stopped = m.Ramming
		m.Ramming = false
		m.RamChargeTicks = 0
		return transition
	}
	if !m.Ramming {
		if distance < goatRamMinRange {
			// 已经贴身：交给普通近战，不启动新的冲撞。
			return transition
		}
		m.Ramming = true
		transition.started = true
	}
	m.RamChargeTicks++
	return transition
}

func goatRamPrepareSoundName(m *mob) string {
	if m != nil && m.GoatScreaming {
		return "minecraft:entity.goat.screaming.prepare_ram"
	}
	return "minecraft:entity.goat.prepare_ram"
}

func goatRamImpactSoundName(m *mob) string {
	if m != nil && m.GoatScreaming {
		return "minecraft:entity.goat.screaming.ram_impact"
	}
	return "minecraft:entity.goat.ram_impact"
}

// goatRamEvent 生成一次山羊冲撞动画的 Entity Event 包（58 开始低头 /
// 59 结束）。
func goatRamEvent(m *mob, status uint8) pendingPacket {
	return pendingPacket{dim: m.Dim, x: m.X, z: m.Z, packet: protocol.EncodeEntityEvent(m.ID, status)}
}

// goatRamSound 生成一次山羊冲撞音效包（实体音效，音量与音高为 1）；
// 注册表缺失该音效时返回 false。
var (
	mobAISoundCacheOnce      sync.Once
	parrotImitationSoundIDs  [mobKindCount]int32
	wolfShakeSoundID         int32
	wolfShakeSoundOK         bool
	goatPrepareRamSoundID    int32
	goatPrepareRamSoundOK    bool
	goatScreamPrepRamSoundID int32
	goatScreamPrepRamSoundOK bool
	goatImpactRamSoundID     int32
	goatImpactRamSoundOK     bool
	goatScreamImpRamSoundID  int32
	goatScreamImpRamSoundOK  bool
	witchDrinkSoundID        int32
	witchDrinkSoundOK        bool
	catPhantomHissSoundID    int32
	catPhantomHissSoundOK    bool
	frogTongueSoundID        int32
	frogTongueSoundOK        bool
	frogEatSoundID           int32
	frogEatSoundOK           bool
	goldIngotItemID          int32
	goldIngotItemOK          bool
)

func initMobAISoundCache() {
	mobAISoundCacheOnce.Do(func() {
		const namePrefix = "minecraft:"
		for kind := mobKind(0); kind < mobKindCount; kind++ {
			parrotImitationSoundIDs[kind] = -1
			name := mobKinds[kind].name
			if len(name) <= len(namePrefix) || name[:len(namePrefix)] != namePrefix {
				continue
			}
			if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.parrot.imitate."+name[len(namePrefix):]); ok {
				parrotImitationSoundIDs[kind] = id
			}
		}
		wolfShakeSoundID, wolfShakeSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.wolf.shake")
		goatPrepareRamSoundID, goatPrepareRamSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.goat.prepare_ram")
		goatScreamPrepRamSoundID, goatScreamPrepRamSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.goat.screaming.prepare_ram")
		goatImpactRamSoundID, goatImpactRamSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.goat.ram_impact")
		goatScreamImpRamSoundID, goatScreamImpRamSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.goat.screaming.ram_impact")
		witchDrinkSoundID, witchDrinkSoundOK = registry.StaticEntryID("minecraft:sound_event", witchDrinkSoundName)
		catPhantomHissSoundID, catPhantomHissSoundOK = registry.StaticEntryID("minecraft:sound_event", catPhantomHissSoundName)
		frogTongueSoundID, frogTongueSoundOK = registry.StaticEntryID("minecraft:sound_event", frogTongueSoundName)
		frogEatSoundID, frogEatSoundOK = registry.StaticEntryID("minecraft:sound_event", frogEatSoundName)
		if id, err := registry.ItemID("minecraft:gold_ingot"); err == nil {
			goldIngotItemID = id
			goldIngotItemOK = true
		}
	})
}

func lookupGoatRamSoundID(name string) (int32, bool) {
	initMobAISoundCache()
	switch name {
	case "minecraft:entity.goat.prepare_ram":
		return goatPrepareRamSoundID, goatPrepareRamSoundOK
	case "minecraft:entity.goat.screaming.prepare_ram":
		return goatScreamPrepRamSoundID, goatScreamPrepRamSoundOK
	case "minecraft:entity.goat.ram_impact":
		return goatImpactRamSoundID, goatImpactRamSoundOK
	case "minecraft:entity.goat.screaming.ram_impact":
		return goatScreamImpRamSoundID, goatScreamImpRamSoundOK
	default:
		return registry.StaticEntryID("minecraft:sound_event", name)
	}
}

func goatRamSound(m *mob, name string) (pendingPacket, bool) {
	soundID, ok := lookupGoatRamSoundID(name)
	if !ok {
		return pendingPacket{}, false
	}
	return pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0),
	}, true
}

// goatRamCooldownTicks 返回一次冲撞命中后的冷却 tick 数。原版 GoatAi 用
// UniformInt(600, 6000)（10 秒–5 分钟）随机决定；gmcs 的 mob 未建模
// “screaming” 山羊（原版另用 UniformInt(100, 300)），因此只取普通区间。
// 调用方必须持有 entityMu（s.nextRandom 依赖该锁的串行性）。
func (s *Server) goatRamCooldownTicks() int {
	span := uint64(goatRamCooldownTicks - goatRamCooldownMinTicks + 1)
	return goatRamCooldownMinTicks + int(s.nextRandom()%span)
}

func (s *Server) goatRamCooldownTicksFor(m *mob) int {
	if m != nil && m.GoatScreaming {
		span := uint64(goatScreamingRamCooldownMaxTicks - goatScreamingRamCooldownMinTicks + 1)
		return goatScreamingRamCooldownMinTicks + int(s.nextRandom()%span)
	}
	return s.goatRamCooldownTicks()
}

// 鹦鹉模仿的近似参数（原版 Parrot 的模仿音效由附近敌对生物触发，并对
// 同一只鹦鹉限频）。mobParrotImitateRange 是参与挑选的敌对生物最大水平
// 距离；mobParrotImitateCooldownTicks 是成功模仿后的冷却；
// mobParrotImitateRetryTicks 是附近没有可模仿生物时的重试间隔，避免每 tick
// 扫描全部生物。
const (
	mobParrotImitateRange         = 20.0
	mobParrotImitateCooldownTicks = 100
	mobParrotImitateRetryTicks    = 20
)

// parrotImitationSoundLocked 挑选距离鹦鹉最近的、拥有对应
// entity.parrot.imitate.<mob> 音效的敌对生物，并返回音效注册表 ID。
// 调用方必须持有 entityMu（遍历 s.mobs）。
func (s *Server) parrotImitationSoundLocked(m *mob) (int32, bool) {
	initMobAISoundCache()
	bestDistSq := mobParrotImitateRange * mobParrotImitateRange
	bestID := int32(0)
	bestFound := false
	mdim, mx, mz := m.Dim, m.X, m.Z
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == m || candidate.Dead || candidate.Dim != mdim {
			continue
		}
		if candidate.Kind >= mobKindCount {
			continue
		}
		stats := mobKinds[candidate.Kind]
		if stats.passive && candidate.Kind != mobZombieHorse && candidate.Kind != mobCamelHusk {
			continue
		}
		soundID := parrotImitationSoundIDs[candidate.Kind]
		if soundID < 0 {
			continue
		}
		dx, dz := candidate.X-mx, candidate.Z-mz
		distSq := dx*dx + dz*dz
		if distSq > bestDistSq {
			continue
		}
		bestDistSq, bestID, bestFound = distSq, soundID, true
	}
	return bestID, bestFound
}

// tickParrotImitationLocked 推进鹦鹉的模仿行为：坐下的鹦鹉不模仿
// （上肩时鹦鹉实体已从世界移除，无需额外判断）；成功触发后写入冷却。
// 调用方必须持有 entityMu。
func (s *Server) tickParrotImitationLocked(m *mob) (mobEnvironment, bool) {
	if m == nil || m.Kind != mobParrot {
		return mobEnvironment{}, false
	}
	if m.ParrotImitateCooldown > 0 {
		m.ParrotImitateCooldown--
		return mobEnvironment{}, false
	}
	if m.Sitting {
		return mobEnvironment{}, false
	}
	soundID, ok := s.parrotImitationSoundLocked(m)
	if !ok {
		m.ParrotImitateCooldown = mobParrotImitateRetryTicks
		return mobEnvironment{}, false
	}
	m.ParrotImitateCooldown = mobParrotImitateCooldownTicks
	return mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeEntitySoundEffect(
			soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0)},
	}, true
}

// mobWolfShakeCooldownTicks 是一次抖水后的冷却 tick（原版狼抖水后不会
// 立刻重复播放）。
const mobWolfShakeCooldownTicks = 40

// tickWolfShakeLocked 推进狼的湿身/抖水状态：进入水体时标记为湿身，
// 离开水体并站在陆地后播放 entity.wolf.shake 并清除湿身状态。抖水不改动
// 战斗/移动路径。调用方必须持有 entityMu。
func (s *Server) tickWolfShakeLocked(w *world.World, m *mob) (mobEnvironment, bool) {
	if m == nil || w == nil || m.Kind != mobWolf {
		return mobEnvironment{}, false
	}
	if m.WolfShakeCooldown > 0 {
		m.WolfShakeCooldown--
		return mobEnvironment{}, false
	}
	if mobBoxHasWater(w, mobBox(m.X, m.Y, m.Z)) || s.entityInRain(m.Dim, m.X, m.Y, m.Z, m.Y+0.85) {
		m.WolfWet = true
		return mobEnvironment{}, false
	}
	if !m.WolfWet || !mobOnStandableGround(w, m) {
		return mobEnvironment{}, false
	}
	initMobAISoundCache()
	if !wolfShakeSoundOK {
		return mobEnvironment{}, false
	}
	soundID := wolfShakeSoundID
	m.WolfWet = false
	m.WolfShakeCooldown = mobWolfShakeCooldownTicks
	return mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeEntitySoundEffect(
			soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0)},
	}, true
}

// mobOcelotAvoidRange 是未信任豹猫开始躲避玩家的水平距离（原版
// AvoidEntityGoal 的 8 格近似）。
const mobOcelotAvoidRange = 8.0

// tickOcelotAvoid 让未信任的豹猫远离最近的玩家；返回 moved 表示本 tick
// 实际移动过，handled 表示该生物本 tick 的 AI 已由本函数接管。信任状态
// 由喂食建立（见 handleInteract），信任后返回 handled=false，回到普通游荡。
// 调用方必须持有 entityMu。
func (s *Server) tickOcelotAvoid(w *world.World, m *mob, targets []mobTargetPlayer, stats mobStats) (moved, handled bool) {
	if w == nil || m == nil || m.Kind != mobOcelot || m.Tamed || m.Trusting || m.Sitting {
		return false, false
	}
	bestDistSq := mobOcelotAvoidRange * mobOcelotAvoidRange
	var threat *mobTargetPlayer
	for i := range targets {
		target := &targets[i]
		if target.player == nil || target.dim != m.Dim {
			continue
		}
		dx, dz := target.x-m.X, target.z-m.Z
		distSq := dx*dx + dz*dz
		if distSq <= bestDistSq {
			bestDistSq, threat = distSq, target
		}
	}
	if threat == nil {
		return false, false
	}
	return s.moveMobAway(w, m, threat.x, threat.z, stats.walkSpeed*mobPanicSpeed), true
}

// mobCategoryClass 是自然生成的类别配额；数值稳定用于测试/日志。
type mobCategoryClass uint8

const (
	mobCategoryMonster mobCategoryClass = iota
	mobCategoryCreature
	mobCategoryWater
	mobCategoryFlying
	mobCategoryCount
)

// vanillaMobCategory 对应 1.21.11 MobCategory，顺序与官方枚举一致。
// 它与 mobStats.passive 不同：passive 只描述当前 AI 是否主动敌对，
// MobCategory 决定和平难度清理、生成配额与反弃用规则。
type vanillaMobCategory uint8

const (
	vanillaMobMonster vanillaMobCategory = iota
	vanillaMobCreature
	vanillaMobAmbient
	vanillaMobAxolotls
	vanillaMobUndergroundWaterCreature
	vanillaMobWaterCreature
	vanillaMobWaterAmbient
	vanillaMobMisc
)

// mobVanillaCategories 来自官方 1.21.11 EntityType 注册表。零值保持
// MONSTER，因此列表只展开非怪物类别。
var mobVanillaCategories = [mobKindCount]vanillaMobCategory{
	mobCow:             vanillaMobCreature,
	mobPig:             vanillaMobCreature,
	mobSheep:           vanillaMobCreature,
	mobCod:             vanillaMobWaterAmbient,
	mobSalmon:          vanillaMobWaterAmbient,
	mobTropicalFish:    vanillaMobWaterAmbient,
	mobSquid:           vanillaMobWaterCreature,
	mobChicken:         vanillaMobCreature,
	mobRabbit:          vanillaMobCreature,
	mobIronGolem:       vanillaMobMisc,
	mobSnowGolem:       vanillaMobMisc,
	mobBee:             vanillaMobCreature,
	mobFox:             vanillaMobCreature,
	mobGoat:            vanillaMobCreature,
	mobLlama:           vanillaMobCreature,
	mobDolphin:         vanillaMobWaterCreature,
	mobPanda:           vanillaMobCreature,
	mobPolarBear:       vanillaMobCreature,
	mobWolf:            vanillaMobCreature,
	mobVillager:        vanillaMobMisc,
	mobWanderingTrader: vanillaMobCreature,
	mobCat:             vanillaMobCreature,
	mobOcelot:          vanillaMobCreature,
	mobParrot:          vanillaMobCreature,
	mobBat:             vanillaMobAmbient,
	mobHorse:           vanillaMobCreature,
	mobDonkey:          vanillaMobCreature,
	mobMule:            vanillaMobCreature,
	mobSkeletonHorse:   vanillaMobCreature,
	mobCamel:           vanillaMobCreature,
	mobAllay:           vanillaMobCreature,
	mobAxolotl:         vanillaMobAxolotls,
	mobFrog:            vanillaMobCreature,
	mobTadpole:         vanillaMobCreature,
	mobTurtle:          vanillaMobCreature,
	mobPufferfish:      vanillaMobWaterAmbient,
	mobMooshroom:       vanillaMobCreature,
	mobSniffer:         vanillaMobCreature,
	mobArmadillo:       vanillaMobCreature,
	mobTraderLlama:     vanillaMobCreature,
	mobArmorStand:      vanillaMobMisc,
	mobStrider:         vanillaMobCreature,
	mobGlowSquid:       vanillaMobUndergroundWaterCreature,
	mobHappyGhast:      vanillaMobCreature,
	mobCopperGolem:     vanillaMobMisc,
	mobNautilus:        vanillaMobWaterCreature,
	mobMannequin:       vanillaMobMisc,
}

func mobVanillaCategoryOf(kind mobKind) vanillaMobCategory {
	if kind >= mobKindCount {
		return vanillaMobMonster
	}
	return mobVanillaCategories[kind]
}

// mobCategoryOf 把官方 MobCategory 映射到当前实现的生成配额桶。
func mobCategoryOf(kind mobKind) mobCategoryClass {
	if kind >= mobKindCount {
		return mobCategoryMonster
	}
	// 飞行生物继续使用独立配额桶，这是 gmcs 的自定义限流策略，
	// 不改变官方 MobCategory 与和平难度/反弃用判定。
	if mobKinds[kind].flying {
		return mobCategoryFlying
	}
	switch mobVanillaCategoryOf(kind) {
	case vanillaMobMonster:
		return mobCategoryMonster
	case vanillaMobWaterAmbient, vanillaMobWaterCreature,
		vanillaMobUndergroundWaterCreature, vanillaMobAxolotls:
		return mobCategoryWater
	case vanillaMobAmbient:
		return mobCategoryFlying
	default:
		return mobCategoryCreature
	}
}

// mobCategoryCap 返回某一类别的上限。总上限仍由 MaxMobs 控制；这里按
// 原版“类别独立上限”的近似给敌对/被动/水生/飞行分配比例，避免单一类别
// 占满全部配额。
func mobCategoryCap(maxMobs int, category mobCategoryClass) int {
	if maxMobs <= 0 {
		return 0
	}
	switch category {
	case mobCategoryCreature:
		return max(1, maxMobs/2)
	case mobCategoryWater:
		return max(1, maxMobs/3)
	case mobCategoryFlying:
		return max(1, maxMobs/4)
	default:
		return max(1, maxMobs*3/4)
	}
}

// mobSimulationDistance 返回生物的模拟距离（方块）。客户端视距是区块数；
// 原版模拟距离通常小于视距，gmcs 用视距换算并至少保留 64 格，兼容小视距测试。
func (s *Server) mobSimulationDistance() float64 {
	distance := float64(s.config.ViewDistance * 16)
	if distance < 32 {
		distance = 32
	}
	return distance
}

// alertPolarBearParentsLocked 让被攻击幼崽附近的成年北极熊保护幼崽。
// 原版 AdultPolarBear 会在幼崽受击时攻击攻击者；这里用 16 格同步仇恨近似。
func (s *Server) alertPolarBearParentsLocked(baby *mob, attacker string) {
	if baby == nil || attacker == "" || baby.Kind != mobPolarBear || !baby.Baby {
		return
	}
	for _, other := range s.mobs {
		if other == nil || other == baby || other.Dead || other.Kind != mobPolarBear || other.Dim != baby.Dim || other.Baby {
			continue
		}
		dx, dz := other.X-baby.X, other.Z-baby.Z
		if dx*dx+dz*dz <= 16*16 {
			other.Angry = true
			other.HurtByName = attacker
			other.HurtByTicks = 200
		}
	}
}

// isZombiePrey 报告僵尸家族会主动攻击的非玩家生物。原版 Zombie 会攻击
// 村民、流浪商人、铁傀儡与雪傀儡；这里不包含其他僵尸，避免同类内耗。
var zombiePreyTable = [mobKindCount]bool{
	mobVillager:        true,
	mobWanderingTrader: true,
	mobIronGolem:       true,
	mobSnowGolem:       true,
}

func isZombiePrey(kind mobKind) bool {
	return kind < mobKindCount && zombiePreyTable[kind]
}

// nearestZombiePreyLocked 查找僵尸附近最近的村民/傀儡目标。调用方必须
// 持有 entityMu。
func (s *Server) nearestZombiePreyLocked(source *mob) *mob {
	idx := s.ensureMobQueryIndexLocked()
	var candidates []*mob
	if idx != nil {
		candidates = idx.zombiePrey
	} else {
		for _, candidate := range s.mobs {
			if candidate != nil && isZombiePrey(candidate.Kind) {
				candidates = append(candidates, candidate)
			}
		}
	}
	var best *mob
	bestDistanceSq := math.MaxFloat64
	follow := sourceFollowRange(source)
	followSq := follow * follow
	for _, candidate := range candidates {
		if candidate == source || candidate.Dead || candidate.Dim != source.Dim ||
			!isZombiePrey(candidate.Kind) {
			continue
		}
		dx, dz := candidate.X-source.X, candidate.Z-source.Z
		distanceSq := dx*dx + dz*dz
		if distanceSq <= followSq && distanceSq < bestDistanceSq && s.mobQueryStillPresentLocked(candidate) {
			best, bestDistanceSq = candidate, distanceSq
		}
	}
	return best
}

// f23ZNautilusInWater 报告僵尸鹦鹉螺是否位于水体中。原版
// NautilusAi.findNearestValidAttackTarget 只在 isInWater() 为真时搜索
// #minecraft:nautilus_hostiles；受击反击不要求在水中。
func (s *Server) f23ZNautilusInWater(m *mob) bool {
	if m == nil {
		return false
	}
	w := s.worldFor(m.Dim)
	return w != nil && s.waterBodyAt(w, m.X, m.Y, m.Z)
}

// f23ZNautilusWithinTargetRange 判断目标是否在 ZombieNautilusAi 的
// MAX_TARGET_DETECTION_DISTANCE=11 格内（原版使用三维 distanceToSqr）。
func f23ZNautilusWithinTargetRange(m *mob, x, y, z float64) bool {
	dx, dy, dz := x-m.X, y-m.Y, z-m.Z
	return dx*dx+dy*dy+dz*dz <= f23ZNautilusTargetRange*f23ZNautilusTargetRange
}

// f23ZNautilusHostileTargetLocked 选择僵尸鹦鹉螺当前应攻击的目标。
// 依据 1.21.11 NautilusAi.findNearestValidAttackTarget / setAngerTarget：
//   - 驯服的鹦鹉螺不攻击（ChargeAttack.checkExtraStartConditions 的
//     TamableAnimal.isTame() 检查）；
//   - ANGRY_AT（400 tick）优先：最近攻击自己的生物或玩家；
//   - 未受击时只在水中搜索 #minecraft:nautilus_hostiles 中最近且可见
//     的目标（数据包当前只有 minecraft:pufferfish）；
//   - ZombieNautilus 不会主动把附近的普通玩家/其他生物当作目标。
//
// 调用方必须持有 entityMu。targets 是 tickMobs 构建的同维度玩家快照。
func (s *Server) f23ZNautilusHostileTargetLocked(m *mob, targets []mobTargetPlayer) (*mob, *mobTargetPlayer) {
	if s == nil || m == nil || m.Kind != mobZombieNautilus || m.Dead || m.Tamed {
		return nil, nil
	}
	// setAngerTarget 把攻击者写入 ANGRY_AT 并持续 400 tick；gmcs 的
	// HurtByMobTicks/HurtByTicks 是同类仇恨窗口（玩家近战为 400 tick，
	// 其它伤害源沿用 200 tick 的通用窗口）。
	if m.HurtByMobTicks > 0 && m.HurtByMobID != 0 {
		attacker := s.mobs[m.HurtByMobID]
		if attacker != nil && attacker != m && !attacker.Dead && attacker.Dim == m.Dim &&
			f23ZNautilusWithinTargetRange(m, attacker.X, attacker.Y, attacker.Z) {
			return attacker, nil
		}
	}
	if m.HurtByName != "" && m.HurtByTicks > 0 {
		for i := range targets {
			target := &targets[i]
			if !target.attackable || target.player == nil || target.player.name != m.HurtByName ||
				target.dim != m.Dim || !f23ZNautilusWithinTargetRange(m, target.x, target.y, target.z) {
				continue
			}
			return nil, target
		}
	}
	// 原版搜索只在水中进行；受击反击已在上面返回，因此陆地上的僵尸
	// 鹦鹉螺不会主动寻找河豚。
	if !s.f23ZNautilusInWater(m) {
		return nil, nil
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return nil, nil
	}
	var best *mob
	bestDistSq := f23ZNautilusTargetRange * f23ZNautilusTargetRange
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == m || candidate.Dead || candidate.Dim != m.Dim {
			continue
		}
		if !registry.EntityTypeInTag("minecraft:nautilus_hostiles", candidate.TypeID) {
			continue
		}
		dx, dy, dz := candidate.X-m.X, candidate.Y-m.Y, candidate.Z-m.Z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq > bestDistSq {
			continue
		}
		if !attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z,
			candidate.X, candidate.Y+mobEyeHeight, candidate.Z) {
			continue
		}
		best, bestDistSq = candidate, distSq
	}
	return best, nil
}

// f23ZNautilusChargeStep 让僵尸鹦鹉螺以 ChargeAttack 的速度向目标推进。
// 原版 ChargeAttack.start 把 deltaMovement 设为目标方向 × 0.5 ×
// MOVEMENT_SPEED；gmcs 在水体内直接做 0.5 格/tick 的三维位移，离开水体
// 时退回普通地表寻路。
func (s *Server) f23ZNautilusChargeStep(w *world.World, m *mob, tx, ty, tz float64) bool {
	if w == nil || m == nil {
		return false
	}
	dx, dy, dz := tx-m.X, ty-m.Y, tz-m.Z
	distSq := dx*dx + dy*dy + dz*dz
	if math.IsNaN(distSq) || math.IsInf(distSq, 0) || distSq < 1e-6 {
		return false
	}
	distance := math.Sqrt(distSq)
	step := math.Min(f23ZNautilusChargeSpeed, distance)
	nx := m.X + dx/distance*step
	ny := m.Y + dy/distance*step
	nz := m.Z + dz/distance*step
	if s.waterBodyAt(w, m.X, m.Y, m.Z) && s.waterBodyAt(w, nx, ny, nz) {
		m.X, m.Y, m.Z = nx, ny, nz
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		return true
	}
	return s.navigateMob(w, m, tx, ty, tz, f23ZNautilusChargeSpeed)
}

// tickF23ZNautilusHostile 结算僵尸鹦鹉螺一次 ChargeAttack：2.2 格内按
// 80 tick 间隔造成 3 点近战伤害并施加 2.0 强度的击退；否则以 0.5 格/tick
// 冲向目标。返回 handled 表示本 tick 已接管该生物的 AI，moved 表示产生了
// 位置变化。调用方必须持有 entityMu。
func (s *Server) tickF23ZNautilusHostile(w *world.World, m *mob, stats mobStats,
	targets []mobTargetPlayer, attacks *[]pendingAttack, envs *[]mobEnvironment) (handled, moved bool) {
	if w == nil {
		return false, false
	}
	prey, playerTarget := s.f23ZNautilusHostileTargetLocked(m, targets)
	if prey == nil && playerTarget == nil {
		return false, false
	}
	var tx, ty, tz float64
	if prey != nil {
		tx, ty, tz = prey.X, prey.Y, prey.Z
	} else {
		tx, ty, tz = playerTarget.x, playerTarget.y, playerTarget.z
	}
	dx, dz := tx-m.X, tz-m.Z
	if dx*dx+dz*dz <= mobAttackRange*mobAttackRange && math.Abs(ty-m.Y) < mobAttackVerticalRange &&
		attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
		m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = f23ZNautilusAttackCooldown
			if prey != nil {
				var env mobEnvironment
				s.damageMobFrom(m, prey, stats.damage, s.mobAttackDamageTypeID, &env)
				if !prey.Dead {
					if packet := s.knockbackMob(prey, m.X, m.Z, f23ZNautilusKnockback); packet != nil {
						env.packets = append(env.packets, packet)
					}
				}
				*envs = append(*envs, env)
			} else {
				*attacks = append(*attacks, pendingAttack{
					mobID: m.ID, dim: m.Dim, player: playerTarget.player,
					damage: stats.damage, name: stats.name, kind: m.Kind,
					x: m.X, y: m.Y, z: m.Z, source: m, f23ZNautilusCharge: true,
				})
			}
		}
		return true, false
	}
	return true, s.f23ZNautilusChargeStep(w, m, tx, ty, tz)
}

// 疣猪兽 / 僵尸疣猪兽 / 狐狸行为常量。
const (
	// hoglinZoglinConversionTicks 是疣猪兽在主世界停留多久后转化为僵尸
	// 疣猪兽（原版 Hoglin 的 15 秒 = 300 tick）。
	hoglinZoglinConversionTicks = 15 * 20
	// hoglinConversionSound 是转化时广播的音效（原版
	// SoundEvents.HOGLIN_CONVERTED_TO_ZOMBIFIED）；静态注册表缺项时静默跳过。
	hoglinConversionSound = "minecraft:entity.hoglin.converted_to_zombified"
	// hoglinRepellentRadius 是疣猪兽探测 #minecraft:hoglin_repellents
	// 方块（诡异菌）的水平半径，垂直范围为脚部上下各 1 格。
	hoglinRepellentRadius = 4
	// foxPoseStanding/foxPoseSleeping 是 Entity Pose 元数据（索引 6）的
	// 枚举序号：Pose.STANDING = 0、Pose.SLEEPING = 2。
	foxPoseStanding = 0
	foxPoseSleeping = 2
	// foxSleepIdleTicks 是狐狸连续静止多久后进入睡眠。原版狐狸白天会在
	// 阴凉处睡觉；gmcs 用“白天 + 站在地面 + 连续静止”近似，阈值取 2 秒。
	foxSleepIdleTicks = 40
	// foxSleepWakeRadius 是玩家靠近唤醒狐狸的水平半径。
	foxSleepWakeRadius = 8.0
)

// hoglinRepellentAt 报告 (x,y,z) 是否是疣猪兽排斥方块。原版
// #minecraft:hoglin_repellents 包含诡异菌及其盆栽变体。
var r1407HoglinRepellentStates = sync.OnceValue(func() [2]uint16 {
	var out [2]uint16
	if id, ok := registry.BlockStateIDs["minecraft:warped_fungus"]; ok {
		out[0] = id
	}
	if id, ok := registry.BlockStateIDs["minecraft:potted_warped_fungus"]; ok {
		out[1] = id
	}
	return out
})

func (s *Server) hoglinRepellentAt(w *world.World, x, y, z int) bool {
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return false
	}
	repellents := r1407HoglinRepellentStates()
	return (repellents[0] != 0 && state == repellents[0]) ||
		(repellents[1] != 0 && state == repellents[1])
}

// tickHoglinRepellent 让疣猪兽远离附近的诡异菌（原版 Hoglin 对
// #minecraft:hoglin_repellents 的 AvoidBlockGoal 近似：不做寻路，直接朝
// 排斥方块的反方向走一步）。返回是否移动。调用方必须持有 entityMu。
func (s *Server) tickHoglinRepellent(w *world.World, m *mob, stats mobStats) bool {
	if w == nil || m.Kind != mobHoglin {
		return false
	}
	repellents := r1407HoglinRepellentStates()
	r0, r1 := repellents[0], repellents[1]
	if r0 == 0 && r1 == 0 {
		return false
	}
	blockX, blockY, blockZ := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	var reader aiChunkReader
	reader.reset(w)
	var col [3]uint16
	bestI := 3
	bestX, bestZ := 0, 0
	y0, y1 := blockY-1, blockY+1
	for dx := -hoglinRepellentRadius; dx <= hoglinRepellentRadius && bestI > 0; dx++ {
		bx := blockX + dx
		for dz := -hoglinRepellentRadius; dz <= hoglinRepellentRadius; dz++ {
			bz := blockZ + dz
			n := reader.loadedColumn(bx, y0, y1, bz, col[:])
			if n > bestI {
				n = bestI
			}
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock {
					continue
				}
				if (r0 != 0 && state == r0) || (r1 != 0 && state == r1) {
					bestI = i
					bestX = bx
					bestZ = bz
					break
				}
			}
			if bestI == 0 {
				break
			}
		}
	}
	if bestI >= 3 {
		return false
	}
	return s.moveMobAway(w, m, float64(bestX)+0.5, float64(bestZ)+0.5, stats.walkSpeed)
}

// zoglinPreyLocked 查找僵尸疣猪兽附近最近的活体生物。原版 Zoglin 的
// NearestAttackableTargetGoal 会攻击除苦力怕与同类之外的活体生物；玩家
// 目标由 tickMobs 的通用近战分支处理。调用方必须持有 entityMu。
func (s *Server) zoglinPreyLocked(source *mob) *mob {
	if source == nil {
		return nil
	}
	var best *mob
	follow := sourceFollowRange(source)
	bestDistSq := follow * follow
	sdim, sx, sz := source.Dim, source.X, source.Z
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != sdim {
			continue
		}
		switch candidate.Kind {
		case mobZoglin, mobCreeper:
			continue
		}
		dx, dz := candidate.X-sx, candidate.Z-sz
		distSq := dx*dx + dz*dz
		if distSq <= bestDistSq {
			best, bestDistSq = candidate, distSq
		}
	}
	return best
}

// tickZoglinPrey 结算僵尸疣猪兽对生物目标的一次近战追击，复用与驯服狼
// 相同的近战路径：2.2 格内攻击（受攻击冷却与视线限制），否则寻路接近。
// 返回 handled/moved。调用方必须持有 entityMu。
func (s *Server) tickZoglinPrey(w *world.World, m *mob, prey *mob, stats mobStats, envs *[]mobEnvironment) (handled, moved bool) {
	if prey == nil {
		return false, false
	}
	tx, ty, tz := prey.X, prey.Y, prey.Z
	dx, dz := tx-m.X, tz-m.Z
	if dx*dx+dz*dz <= 2.2*2.2 && math.Abs(ty-m.Y) <= 2 {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 && attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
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

// foxSleepPosePacket 返回狐狸睡觉姿态的 Set Entity Data 包（Pose.SLEEPING
// 或回到 Pose.STANDING）。
func foxSleepPosePacket(id int32, sleeping bool) []byte {
	pose := int32(foxPoseStanding)
	if sleeping {
		pose = foxPoseSleeping
	}
	return protocol.EncodeEntityMetadataPose(id, protocol.EntityMetadataPoseIndex, pose)
}

// tickFoxSleep 近似原版狐狸白天睡觉（Fox 的睡觉目标）：白天、站在地面、
// 连续静止 foxSleepIdleTicks 且附近没有玩家时进入 Pose.SLEEPING；夜晚、
// 玩家靠近、离开地面或受伤（见 damageMobFrom）时醒来。姿态变化只在切换
// 时广播，迟到观察者由 mobMetadataPackets 补发。调用方必须持有 entityMu。
func (s *Server) tickFoxSleep(w *world.World, m *mob, playerNear bool, envs *[]mobEnvironment) {
	if m == nil || m.Kind != mobFox || m.Dead {
		return
	}
	if m.FoxSleeping {
		if s.isNight() || playerNear || !mobOnStandableGround(w, m) {
			m.FoxSleeping = false
			m.FoxIdleTicks = 0
			*envs = append(*envs, mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{foxSleepPosePacket(m.ID, false)},
			})
		}
		return
	}
	if w == nil || s.isNight() || playerNear || !mobOnStandableGround(w, m) {
		m.FoxIdleTicks = 0
		m.FoxRestX, m.FoxRestZ = m.X, m.Z
		return
	}
	// 与上次采样位置比较判断是否静止（阈值 0.05 格，与 moveMobToward 的
	// 最小步长一致）。navigateMob 直接写 m.X/m.Z，因此能观察到上一 tick 的
	// 实际位移。
	dx, dz := m.X-m.FoxRestX, m.Z-m.FoxRestZ
	if dx*dx+dz*dz > 0.05*0.05 {
		m.FoxIdleTicks = 0
	} else {
		m.FoxIdleTicks++
	}
	m.FoxRestX, m.FoxRestZ = m.X, m.Z
	if m.FoxIdleTicks < foxSleepIdleTicks {
		return
	}
	m.FoxSleeping = true
	*envs = append(*envs, mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{foxSleepPosePacket(m.ID, true)},
	})
}

// mobBodyHeight 返回寻路所需的近似身体高度（脚部往上占用的方块数）。
var mobBodyHeightTable = func() [mobKindCount]uint8 {
	var t [mobKindCount]uint8
	for i := range t {
		t[i] = 2
	}
	t[mobEnderman] = 3
	t[mobWarden] = 3
	t[mobGhast] = 3
	return t
}()

func mobBodyHeight(kind mobKind) int {
	if kind >= mobKindCount {
		return 2
	}
	return int(mobBodyHeightTable[kind])
}

// mobBodyWidth 返回寻路碰撞盒宽度（方块数，至少 1）。恶魂体积远大于
// 普通生物；路径网格需要检查相邻列，避免擦墙。
func mobBodyWidth(kind mobKind) int {
	if kind == mobGhast {
		return 3
	}
	return 1
}

// mobNodeClear 检查以 (x,y,z) 为中心的碰撞盒是否全部为空气。
func (s *Server) mobNodeClear(w *world.World, x, y, z int, kind mobKind) bool {
	if w == nil {
		return false
	}
	height := mobBodyHeight(kind)
	if height <= 0 {
		return true
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y + height - 1); !ok {
		return false
	}
	width := mobBodyWidth(kind)
	half := width / 2
	var colBuf [8]uint16
	for dx := -half; dx <= half; dx++ {
		bx := x + dx
		cx := bx >> 4
		for dz := -half; dz <= half; dz++ {
			bz := z + dz
			chunk := w.LoadedChunk(cx, bz>>4)
			if chunk == nil {
				continue
			}
			if height <= len(colBuf) {
				n := chunk.CopyColumn(bx&15, y, y+height-1, bz&15, colBuf[:height])
				for i := 0; i < n; i++ {
					if !s.isAirState(colBuf[i]) {
						return false
					}
				}
				continue
			}
			for dy := 0; dy < height; dy++ {
				if !s.isAirState(w.BlockAtNoLoad(bx, y+dy, bz)) {
					return false
				}
			}
		}
	}
	return true
}

// 原版 Axolotl.TOTAL_PLAYDEAD_TIME（1.21.11 Axolotl.cv = 200）。
const axolotlPlayDeadDurationTicks = 200

// Axolotl.hurtServer 的装死触发：仅成年、在水中、伤害非致命、伤害源带
// 实体，并且 1/3 概率命中；第二次 1/3 抽样小于伤害量或受伤前生命值已
// 低于最大值一半。gmcs 在 tickMobs 中用生命值下降还原这次结算。
func (s *Server) axolotlShouldPlayDead(m *mob, damage, healthBefore float32) bool {
	if m == nil || m.Kind != mobAxolotl || m.Baby || m.AxolotlPlayingDead || healthBefore <= 0 {
		return false
	}
	if m.HurtByName == "" && m.HurtByMobID == 0 {
		return false
	}
	w := s.worldFor(m.Dim)
	if w == nil || !mobBoxHasWater(w, mobBox(m.X, m.Y, m.Z)) {
		return false
	}
	stats := mobKinds[mobAxolotl]
	if damage >= healthBefore {
		return false
	}
	if s.nextRandom()%3 != 0 {
		return false
	}
	lowHealth := healthBefore/stats.health < 0.5
	if float32(s.nextRandom()%3) >= damage && !lowHealth {
		return false
	}
	return true
}

// tryEnterAxolotlPlayDead 在满足 Axolotl.hurtServer 条件时进入装死，并返回
// 需要广播的 DATA_PLAYING_DEAD=true 包；未进入时返回 nil。
func (s *Server) tryEnterAxolotlPlayDead(m *mob, damage, healthBefore float32) []byte {
	if !s.axolotlShouldPlayDead(m, damage, healthBefore) {
		return nil
	}
	m.AxolotlPlayingDead = true
	m.AxolotlPlayDeadTicks = axolotlPlayDeadDurationTicks
	m.PanicTicks = 0
	m.WanderTicks = 0
	m.clearPath()
	m.PathStep = 0
	m.TargetName = ""
	return protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataAxolotlPlayingDeadIndex, true)
}

// tickAxolotlPlayDead 推进装死状态。进入/恢复只在状态变化时发送
// DATA_PLAYING_DEAD（索引 18，BOOLEAN），不逐 tick 广播。
//
// 调用方必须持有 entityMu。
func (s *Server) tickAxolotlPlayDead(m *mob, packets *[]pendingPacket) {
	if m == nil || m.Kind != mobAxolotl {
		return
	}
	if m.PrevHealth <= 0 {
		m.PrevHealth = m.Health
		return
	}
	entered := false
	if !m.Dead && m.Health < m.PrevHealth {
		if packet := s.tryEnterAxolotlPlayDead(m, m.PrevHealth-m.Health, m.PrevHealth); packet != nil {
			*packets = append(*packets, pendingPacket{dim: m.Dim, x: m.X, z: m.Z, packet: packet})
			entered = true
		}
	}
	m.PrevHealth = m.Health
	if entered || !m.AxolotlPlayingDead {
		return
	}
	if m.AxolotlPlayDeadTicks > 0 {
		m.AxolotlPlayDeadTicks--
	}
	if m.AxolotlPlayDeadTicks == 0 {
		m.AxolotlPlayingDead = false
		*packets = append(*packets, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataAxolotlPlayingDeadIndex, false),
		})
	}
}

// 原版 ShootTongue 常量（1.21.11 ShootTongue）：目标索敌 10 格、舌头
// 命中判定 1.75 格、捕捉动画 6 tick、整套动画 10 tick、目标选择超时 100 tick。
const (
	frogTongueTargetRange  = 10.0
	frogTongueHitRange     = 1.75
	frogTongueCatchTicks   = 6
	frogTongueTotalTicks   = 10
	frogTongueGoalTimeout  = 100
	frogTongueEatCooldown  = 100
	frogTongueTargetSpeed  = 2.0
	frogTongueSoundName    = "minecraft:entity.frog.tongue"
	frogEatSoundName       = "minecraft:entity.frog.eat"
	frogTonguePoseUsing    = 9 // Pose.USING_TONGUE
	frogTonguePoseStanding = 0 // Pose.STANDING
)

type frogTongueState uint8

const (
	frogTongueIdle frogTongueState = iota
	frogTongueApproach
	frogTongueCatch
	frogTongueEat
)

// tickFrogTongue 推进青蛙舌头攻击。返回 true 表示它接管了本 tick 的移动，
// 调用方应跳过普通 AI。空闲时先走原有 tickFrogEat（保留 3 格内即时吞食
// 与蛙明灯逻辑）；没有即时吞食时，按 ShootTongue 的 10 格索敌与 1.75 格
// 舌头命中范围锁定 Size==1 的史莱姆/岩浆怪。
//
// 调用方必须持有 entityMu。
func (s *Server) tickFrogTongue(m *mob, w *world.World, stats mobStats,
	drops *[]pendingFroglight, removals *[]int32, packets *[]pendingPacket,
	moves *[]pendingMove, insides *[]insideCheck, heads *[]pendingMove) bool {
	if m == nil || m.Kind != mobFrog {
		return false
	}
	if m.FrogTongueState == frogTongueIdle {
		s.tickFrogEat(m, drops, removals)
		if m.FrogEatCooldown > 0 {
			return false
		}
		return s.startFrogTongue(m, w, packets)
	}
	target := s.mobs[m.FrogTongueTargetID]
	if target == nil || target.Dead || target.Dim != m.Dim {
		s.stopFrogTongue(m, packets)
		return true
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	distSq := dx*dx + dy*dy + dz*dz
	switch m.FrogTongueState {
	case frogTongueApproach:
		if m.FrogTongueTicks >= frogTongueGoalTimeout || distSq > frogTongueTargetRange*frogTongueTargetRange {
			s.stopFrogTongue(m, packets)
			m.FrogEatCooldown = frogTongueEatCooldown
			return true
		}
		if distSq < frogTongueHitRange*frogTongueHitRange {
			m.FrogTongueState = frogTongueCatch
			m.FrogTongueTicks = 0
			s.playFrogTongueSound(m, frogTongueSoundName, packets)
			*packets = append(*packets, pendingPacket{
				dim: m.Dim, x: m.X, z: m.Z,
				packet: protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, frogTonguePoseUsing),
			})
			return true
		}
		m.FrogTongueTicks++
		if s.navigateMob(w, m, target.X, target.Y, target.Z, stats.walkSpeed*frogTongueTargetSpeed) {
			appendMobMove(m, w, moves, insides, heads)
		}
	case frogTongueCatch:
		m.FrogTongueTicks++
		if m.FrogTongueTicks >= frogTongueCatchTicks {
			m.FrogTongueState = frogTongueEat
			s.playFrogTongueSound(m, frogEatSoundName, packets)
			// 原有 froglight.go 的吞食/蛙明灯逻辑保持不变，只在舌头命中后调用。
			s.tickFrogEat(m, drops, removals)
		}
	case frogTongueEat:
		m.FrogTongueTicks++
		if m.FrogTongueTicks >= frogTongueTotalTicks {
			s.stopFrogTongue(m, packets)
		}
	}
	return true
}

// startFrogTongue 按 FrogAttackablesSensor/ShootTongue 的条件选取目标：
// minecraft:frog_food 标签中的史莱姆/岩浆怪（Frog.canEat 额外排除 Size!=1），
// 10 格内、视线可达。
//
// 调用方必须持有 entityMu。
func (s *Server) startFrogTongue(m *mob, w *world.World, packets *[]pendingPacket) bool {
	if w == nil {
		return false
	}
	var target *mob
	idx := s.ensureMobQueryIndexLocked()
	var candidates []*mob
	if idx != nil {
		candidates = idx.frogPrey
	}
	if idx == nil {
		// tick 之外直接调用（测试）：退回全表扫描。
		for _, other := range s.mobs {
			if other != nil && (other.Kind == mobSlime || other.Kind == mobMagmaCube) {
				candidates = append(candidates, other)
			}
		}
	}
	bestSq := frogTongueTargetRange * frogTongueTargetRange
	for _, other := range candidates {
		if other == nil || other == m || other.Dead || other.Dim != m.Dim || other.Size != 1 ||
			(other.Kind != mobSlime && other.Kind != mobMagmaCube) {
			continue
		}
		dx, dy, dz := other.X-m.X, other.Y-m.Y, other.Z-m.Z
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq > bestSq || !s.mobQueryStillPresentLocked(other) {
			continue
		}
		if !attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, other.X, other.Y+0.5, other.Z) {
			continue
		}
		bestSq, target = distanceSq, other
	}
	if target == nil {
		return false
	}
	m.FrogTongueState = frogTongueApproach
	m.FrogTongueTicks = 0
	m.FrogTongueTargetID = target.ID
	targetID := target.ID
	*packets = append(*packets, pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntityMetadataOptionalInt(m.ID, protocol.EntityMetadataFrogTongueTargetIndex, &targetID),
	})
	return true
}

// stopFrogTongue 清除舌头目标并恢复站立姿态；只在实际有目标/姿态时发包。
// 调用方必须持有 entityMu。
func (s *Server) stopFrogTongue(m *mob, packets *[]pendingPacket) {
	if m.FrogTongueTargetID != 0 {
		m.FrogTongueTargetID = 0
		*packets = append(*packets, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntityMetadataOptionalInt(m.ID, protocol.EntityMetadataFrogTongueTargetIndex, nil),
		})
	}
	if m.FrogTongueState == frogTongueCatch || m.FrogTongueState == frogTongueEat {
		*packets = append(*packets, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, frogTonguePoseStanding),
		})
	}
	m.FrogTongueState = frogTongueIdle
	m.FrogTongueTicks = 0
}

// playFrogTongueSound 播放 ShootTongue 验证过的 neutral 音效（音量 2、音调 1）。
func (s *Server) playFrogTongueSound(m *mob, name string, packets *[]pendingPacket) {
	initMobAISoundCache()
	var soundID int32
	var ok bool
	switch name {
	case frogTongueSoundName:
		soundID, ok = frogTongueSoundID, frogTongueSoundOK
	case frogEatSoundName:
		soundID, ok = frogEatSoundID, frogEatSoundOK
	default:
		soundID, ok = registry.StaticEntryID("minecraft:sound_event", name)
	}
	if !ok {
		return
	}
	*packets = append(*packets, pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, m.ID, 2, 1, 0),
	})
}

// 原版 daj.d_()（Witch.aiStep）自饮药水的常量（1.21.11）：
// 药水的 use duration 为 32 tick，daj 用 `if (this.f-- <= 0)` 结算，因此从
// 开始饮用算起第 33 个 aiStep 生效；getLastDamageSource() 只在最近 40 tick
// 内有效（chl.fb()：`gameTime - lastDamageStamp > 40` 返回 null）。
const (
	witchDrinkTicks            = 33
	witchFireDamageMemoryTicks = 40
	// daj.DATA_USING_ITEM 的元数据索引：ckg 8 + chl 7 + chn 1 + dfi 1 之后
	// 为 17（protocol 包暂无该常量）。
	witchUsingItemMetadataIndex  = 17
	witchWaterBreathingChancePct = 15 // daj：nextFloat() < 0.15
	witchFireResistanceChancePct = 15 // daj：nextFloat() < 0.15
	witchHealingChancePct        = 5  // daj：nextFloat() < 0.05
	witchSwiftnessChancePct      = 50 // daj：nextFloat() < 0.5
	// witchSwiftnessMinDistanceSq 对应原版 `target.distanceToSqr(this) > 121.0D`
	// （11 格）；distanceToSqr 包含 Y 轴。
	witchSwiftnessMinDistanceSq = 121.0
	witchDrinkSoundName         = "minecraft:entity.witch.drink"
)

// 女巫远程攻击（原版 daj.a(chl,float)，Witch.performRangedAttack）使用的
// potion_contents 编码。registry 中的药水 id 从 0 开始，物品组件/网络使用
// 1-based 编码，因此统一 +1（与 potions.go 的 registryPotionHarming 一致）。
const (
	aiWitchPotionSlowness = registry.PotionSlowness + 1
	aiWitchPotionPoison   = registry.PotionPoison + 1
	aiWitchPotionWeakness = registry.PotionWeakness + 1
)

// aiWitchAttackTarget 是女巫远程攻击选择药水所需的目标状态快照。distance
// 是原版 performRangedAttack 使用的水平距离 sqrt(dx²+dz²)，不是包含 Y 的
// 三维距离；gmcs 用索敌时的水平距离近似（未叠加目标 delta movement）。
type aiWitchAttackTarget struct {
	health      float32
	distance    float64
	hasPoison   bool
	hasSlowness bool
	hasWeakness bool
}

// aiWitchAttackPotion 按 1.21.11 daj.a(chl,float)（Witch.performRangedAttack）
// 的字节码分支顺序选择喷溅药水：
//
//  1. 默认 HARMING（dns.A）；
//  2. 目标 instanceof Raider 时：目标生命 <=4 用 HEALING（dns.y），否则
//     REGENERATION（dns.F），并清空当前目标；gmcs 女巫只把玩家作为远程目标，
//     玩家不满足 Raider 分支，因此这里不建模；
//  3. 水平距离 >=8 且目标没有缓慢 -> SLOWNESS（dns.q）；
//  4. 目标生命 >=8 且目标没有中毒 -> POISON（dns.C）；
//  5. 水平距离 <=3、目标没有虚弱且 nextFloat() <0.25 -> WEAKNESS（dns.L）；
//  6. 其余 HARMING。
//
// 注意：原版没有“不死生物 -> healing”分支（healing 只用于生命 <=4 的袭击者
// 队友），因此这里也不做不死生物特判。weaknessRoll 是调用方按原版短路顺序
// 只在进入虚弱分支时消耗的 nextFloat()，与 0.25 比较。
func aiWitchAttackPotion(target aiWitchAttackTarget, weaknessRoll float64) int32 {
	if target.distance >= 8 && !target.hasSlowness {
		return aiWitchPotionSlowness
	}
	if target.health >= 8 && !target.hasPoison {
		return aiWitchPotionPoison
	}
	if target.distance <= 3 && !target.hasWeakness && weaknessRoll < 0.25 {
		return aiWitchPotionWeakness
	}
	return registryPotionHarming
}

// witchEyeInWater 对应原版 Entity.isEyeInFluid(FluidTags.WATER)：要求眼位
// 所在方块的流体覆盖到眼睛高度（不是“身体在水中”），gmcs 用眼位方块是水近似。
func witchEyeInWater(w *world.World, m *mob) bool {
	if w == nil || m == nil {
		return false
	}
	eyeY := int(math.Floor(m.Y + mobEyeHeight))
	if _, ok := world.SectionIndex(eyeY); !ok {
		return false
	}
	return isWaterState(w.BlockAtNoLoad(
		int(math.Floor(m.X)), eyeY, int(math.Floor(m.Z))))
}

// witchSelfPotionChoiceLocked 按原版 daj.d_() 的分支顺序选择要自饮的药水；
// 返回 0 表示本 tick 不饮用。随机数消耗顺序也与原版一致：每个分支先掷一次
// nextFloat()，未命中阈值才用 && 短路继续掷下一分支。
//
// 分支 4（原版 nextFloat()<0.5、有目标、无速度效果且
// target.distanceToSqr(this)>121 时喝迅捷 dns.n）由 targetDistanceSq 传入：
// <0 表示没有目标。该随机数即使在无目标时也会照原版短路顺序消耗（先掷
// nextFloat() 再判目标），保证后续随机序列与原版一致。
// 调用方必须持有 entityMu。
func (s *Server) witchSelfPotionChoiceLocked(m *mob, w *world.World, targetDistanceSq float64) int32 {
	if s.nextRandomFloat24() < float64(witchWaterBreathingChancePct)/100 && witchEyeInWater(w, m) &&
		!m.Effects[registry.MobEffectWaterBreathing].active {
		return registry.PotionWaterBreathing + 1
	}
	if s.nextRandomFloat24() < float64(witchFireResistanceChancePct)/100 &&
		(m.FireTicks > 0 || m.WitchFireHurtTicks > 0) &&
		!m.Effects[registry.MobEffectFireResistance].active {
		return registry.PotionFireResistance + 1
	}
	if s.nextRandomFloat24() < float64(witchHealingChancePct)/100 && m.Health < mobKinds[m.Kind].health {
		return registry.PotionHealing + 1
	}
	if s.nextRandomFloat24() < float64(witchSwiftnessChancePct)/100 && targetDistanceSq > witchSwiftnessMinDistanceSq &&
		!m.Effects[registry.MobEffectSpeed].active {
		return registry.PotionSwiftness + 1
	}
	return 0
}

// witchDrinkSpeedScale 返回女巫当前 tick 的移动速度倍率（原版 daj.d_()）。
//
// 原版女巫开始饮用时用 addTransientModifier 给自己加 "Drinking speed penalty"
// 修饰符：MOVEMENT_SPEED 的 -0.25 加法修正；Witch.createAttributes 的
// MOVEMENT_SPEED 基础值正好是 0.25，所以饮用期间移动速度归零（女巫喝药时
// 原地不动），饮用结束移除修饰符后恢复。gmcs 的 walkSpeed 是每 tick 位移
// 近似值，无法直接叠加属性修饰符，因此用倍率 0 表示“本 tick 不移动”
// （调用方据此跳过移动调用，避免以 0 速度进入 A* 寻路）。
func witchDrinkSpeedScale(m *mob) float64 {
	if m == nil || m.Kind != mobWitch || m.WitchDrinkTicks <= 0 {
		return 1
	}
	return 0
}

// tickWitchDrinking 推进女巫自饮药水（原版 daj.d_() 的饮用部分）。
// 饮用期间不再选择新药水；倒计时归零时把药水效果施加到自己身上（瞬间治疗
// 立即结算，持续效果经 Update Mob Effect 广播），并清除 drinking 元数据。
// 原版同时给主手换上药水物品、并在饮用期间施加 -0.25 攻击力修正；gmcs 女巫
// 没有近战路径，故只同步 DATA_USING_ITEM（元数据 17）与饮用音效。
// targetDistanceSq 是本 tick 玩家目标的 distanceToSqr（<0 表示无目标），
// 供第 4 分支的迅捷药水判定使用。调用方必须持有 entityMu。
func (s *Server) tickWitchDrinking(w *world.World, m *mob, targetDistanceSq float64, packets *[]pendingPacket) {
	if m == nil || m.Kind != mobWitch || m.Dead {
		return
	}
	if m.WitchFireHurtTicks > 0 {
		m.WitchFireHurtTicks--
	}
	if m.WitchDrinkTicks > 0 {
		m.WitchDrinkTicks--
		if m.WitchDrinkTicks > 0 {
			return
		}
		potionID := m.WitchPotionID
		m.WitchPotionID = 0
		if potionID > 0 {
			var env mobEnvironment
			s.applyPotionToMobLocked(m, potionID, &env)
			for _, packet := range env.packets {
				*packets = append(*packets, pendingPacket{dim: m.Dim, x: m.X, z: m.Z, packet: packet})
			}
		}
		*packets = append(*packets, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntityMetadataBool(m.ID, witchUsingItemMetadataIndex, false),
		})
		return
	}
	potionID := s.witchSelfPotionChoiceLocked(m, w, targetDistanceSq)
	if potionID == 0 {
		return
	}
	m.WitchPotionID = potionID
	m.WitchDrinkTicks = witchDrinkTicks
	*packets = append(*packets, pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntityMetadataBool(m.ID, witchUsingItemMetadataIndex, true),
	})
	initMobAISoundCache()
	if witchDrinkSoundOK {
		// 原版音量 1、音高 0.8 + random.nextFloat() * 0.4，声源 HOSTILE。
		pitch := 0.8 + float32(s.nextInt(1000))/2500
		*packets = append(*packets, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntitySoundEffect(witchDrinkSoundID, protocol.SoundCategoryHostile,
				m.ID, 1, pitch, 0),
		})
	}
}

// 猫对幻翼的嘶嘶与躲避常量。
// 原版依据：Cat 会在附近出现幻翼时播放 entity.cat.hiss，并通过
// AvoidEntityGoal 远离幻翼；gmcs 没有 Goal 系统，用 16 格检测 +
// 60 tick 冷却 + 复用受击逃跑（PanicTicks/PanicX/PanicZ）近似。
// 半径与冷却都是近似值：原版 AvoidEntityGoal 按碰撞盒 inflate(16) 判定，
// 冷却在 gmcs 中用于避免每 tick 重复播放音效。
const (
	catPhantomHissRange         = 16.0
	catPhantomHissCooldownTicks = 60
	catPhantomHissSoundName     = "minecraft:entity.cat.hiss"
)

// tickCatPhantomHiss 让猫对 16 格内最近的幻翼发出嘶嘶声并开始逃跑。
// 返回的环境只在真正触发时带一个 neutral 音效包；调用方在解锁后广播。
// 冷却期间不再扫描/发包，但仍递减冷却。调用方必须持有 entityMu。
func (s *Server) tickCatPhantomHiss(m *mob) (mobEnvironment, bool) {
	if m == nil || m.Kind != mobCat || m.Dead {
		return mobEnvironment{}, false
	}
	if m.CatHissCooldown > 0 {
		m.CatHissCooldown--
		return mobEnvironment{}, false
	}
	var nearest *mob
	bestSq := catPhantomHissRange * catPhantomHissRange
	if idx := s.ensureMobQueryIndexLocked(); idx != nil && int(mobPhantom) < len(idx.kindBuckets) {
		for _, other := range idx.kindBuckets[mobPhantom] {
			if other == nil || other == m || other.Dead || other.Dim != m.Dim || other.Kind != mobPhantom ||
				!s.mobQueryStillPresentLocked(other) {
				continue
			}
			dx, dy, dz := other.X-m.X, other.Y-m.Y, other.Z-m.Z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq > bestSq {
				continue
			}
			bestSq, nearest = distSq, other
		}
	} else {
		for _, other := range s.mobs {
			if other == nil || other == m || other.Dead || other.Dim != m.Dim || other.Kind != mobPhantom {
				continue
			}
			dx, dy, dz := other.X-m.X, other.Y-m.Y, other.Z-m.Z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq > bestSq {
				continue
			}
			bestSq, nearest = distSq, other
		}
	}
	if nearest == nil {
		return mobEnvironment{}, false
	}
	m.CatHissCooldown = catPhantomHissCooldownTicks
	// 复用受击逃跑：PanicGoal 会让猫沿远离 PanicX/PanicZ 的方向移动。
	m.PanicTicks = mobPanicTicks
	m.PanicX, m.PanicZ = nearest.X, nearest.Z
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	initMobAISoundCache()
	if catPhantomHissSoundOK {
		env.packets = append(env.packets, protocol.EncodeEntitySoundEffect(
			catPhantomHissSoundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
	}
	return env, len(env.packets) > 0
}

// rabbitHopChance 是兔子在着地移动状态下开始一次跳跃的每 tick 概率倒数。
// 原版兔子由客户端 HopGoal/跳跃控制驱动，服务端用“移动中约每 10 tick
// 一跳”近似，产生可见的连续小跳。
const rabbitHopChance = 10

// tickMobHop 推进一次跳跃的垂直运动（原版 LivingEntity 跳跃初速 + travel
// 重力/阻力）。熊猫的喷嚏惊吓跳跃与兔子跳跃共用。返回 true 表示 Y 已变化。
// 调用方必须持有 entityMu。
func (s *Server) tickMobHop(m *mob) bool {
	if m == nil || m.PandaHopVelocity == 0 {
		return false
	}
	if math.IsNaN(m.PandaHopVelocity) || math.IsInf(m.PandaHopVelocity, 0) || math.IsNaN(m.Y) || math.IsInf(m.Y, 0) {
		m.PandaHopVelocity = 0
		return false
	}
	m.Y += m.PandaHopVelocity
	m.PandaHopVelocity = (m.PandaHopVelocity - mobJumpGravity) * mobJumpDrag
	if m.PandaHopVelocity <= 0 && m.Y <= m.PandaHopGroundY {
		m.Y = m.PandaHopGroundY
		m.PandaHopVelocity = 0
	}
	return true
}

// startRabbitHop 让兔子从当前高度起跳。调用方必须持有 entityMu。
func startRabbitHop(m *mob) {
	m.PandaHopGroundY = m.Y
	m.PandaHopVelocity = mobJumpVelocity
}

// tickRabbitHop 推进兔子跳跃：空中继续弹道；PandaHopVelocity==0 视为着地
// （gmcs 生物没有通用重力/落地判定，与熊猫跳跃一致），此时若本 tick 在移动
// 则按 rabbitHopChance 概率起跳。返回 true 表示本 tick 的 Y 需要同步给
// 客户端。调用方必须持有 entityMu。
func (s *Server) tickRabbitHop(m *mob, moving bool) bool {
	if m.PandaHopVelocity != 0 {
		return s.tickMobHop(m)
	}
	if !moving || s.nextInt(rabbitHopChance) != 0 {
		return false
	}
	startRabbitHop(m)
	return s.tickMobHop(m)
}

// 猪灵丢弃物交易（原版 PiglinAi.pickUpItem + AdmireItemTime）：成年猪灵
// 拾取地上 1 个金锭后进入 120 tick 欣赏阶段，倒计时结束后再按
// piglin_bartering 表抛出结果。拾取延迟（ItemEntity.PickupDelayTicks）不
// 阻止猪灵。
const (
	piglinBarterPickupRange         = 4.0
	piglinBarterPickupVerticalRange = 2.0
	piglinBarterAdmireTicks         = 120
)

// pendingPiglinBarter 是一次猪灵丢弃物交易的结果：packet 同步被消耗/减
// 堆叠的金锭实体，stack 是解锁后生成的战利品。
type pendingPiglinBarter struct {
	packet pendingPacket
	dim    world.Dimension
	x      float64
	y      float64
	z      float64
	stack  item.Stack
}

// tickPiglinBarterPickupLocked 检查成年猪灵附近是否有掉落的金锭；命中时
// 消耗 1 个并按原版掉落表掷出战利品。只处理 mobPiglin（猪灵蛮兵不交易），
// 幼年猪灵不拾取。调用方必须持有 entityMu；返回 true 时已修改 s.items，
// packet/stack 需由调用方在解锁后广播/生成。
func (s *Server) tickPiglinBarterPickupLocked(m *mob) (pendingPiglinBarter, bool) {
	if m == nil || m.Kind != mobPiglin || m.Baby || m.Dead {
		return pendingPiglinBarter{}, false
	}
	if m.PiglinBarterTicks > 0 {
		m.PiglinBarterTicks--
		if m.PiglinBarterTicks > 0 {
			return pendingPiglinBarter{}, false
		}
		stack := m.PiglinBarterResult
		m.PiglinBarterResult = item.Empty()
		return pendingPiglinBarter{dim: m.Dim, x: m.X, y: m.Y, z: m.Z, stack: stack}, !stack.IsEmpty()
	}
	if !s.itemsEnabled || len(s.items) == 0 {
		return pendingPiglinBarter{}, false
	}
	initMobAISoundCache()
	if !goldIngotItemOK {
		return pendingPiglinBarter{}, false
	}
	goldIngot := goldIngotItemID
	mdim, mx, my, mz := m.Dim, m.X, m.Y, m.Z
	for id, e := range s.items {
		if e == nil || e.Dim != mdim || e.Stack.IsEmpty() {
			continue
		}
		if math.Abs(e.X-mx) > piglinBarterPickupRange ||
			math.Abs(e.Z-mz) > piglinBarterPickupRange ||
			math.Abs(e.Y-my) > piglinBarterPickupVerticalRange {
			continue
		}
		isIngot := e.Stack.ItemID == goldIngot
		if !isIngot && !isPiglinLovedItem(e.Stack) {
			continue
		}
		var reward item.Stack
		if isIngot {
			rolled, ok := s.rollPiglinBarter()
			if !ok {
				// 注册表缺条目时不吞掉金锭，下一 tick 再试。
				return pendingPiglinBarter{}, false
			}
			reward = rolled
		} else {
			// 非金锭的猪灵喜爱物品（如金长矛）只触发端详吸引，不产生以物易物奖励。
			reward = item.Empty()
		}
		var packet []byte
		if e.Stack.Count > 1 {
			e.Stack.Count--
			packet = protocol.EncodeEntityMetadataItem(id, e.Stack.AppendSlot(nil))
		} else {
			delete(s.items, id)
			packet = protocol.EncodeEntityDestroy([]int32{id})
		}
		m.PiglinBarterTicks = piglinBarterAdmireTicks
		m.PiglinBarterResult = reward
		return pendingPiglinBarter{
			packet: pendingPacket{dim: mdim, packet: packet, x: e.X, z: e.Z},
			dim:    mdim, x: mx, y: my, z: mz,
		}, true
	}
	return pendingPiglinBarter{}, false
}

// isPiglinLovedItem 报告物品是否在 #minecraft:piglin_loved 标签内
// （1.21.11 包含 minecraft:golden_spear，用于猪灵吸引 / Oh Shiny 判定）。
func isPiglinLovedItem(stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	return registry.ItemInTag("minecraft:piglin_loved", stack.ItemID)
}

// batSpawnLightThreshold 返回 1.21.11 蝙蝠自然生成的最大光照阈值。
// 1.21.11 移除了 10/20–11/03 万圣节高刷期（旧版阈值放宽至 6），全年统一为 3。
func batSpawnLightThreshold(month, day int) int {
	_, _ = month, day
	return 3
}
