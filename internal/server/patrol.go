//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var mushroomFieldsBiomeID = sync.OnceValue(func() int32 {
	id, ok := registry.StaticEntryID("minecraft:worldgen/biome", "minecraft:mushroom_fields")
	if !ok {
		return -1
	}
	return id
})

// 巡逻队（原版 PillagerPatrolSpawner 的最小实现）。
//
// 原版每隔约 1200 tick 在随机玩家附近尝试生成一支掠夺者巡逻队，队长带
// 不祥旗帜。这里只保留行为边界：
//   - 服务器级冷却 1200–2400 tick；冷却结束时随机选一名已加入且存活的
//     玩家，在其同维度、水平距离约 24–48 格处生成 2–4 只掠夺者，要求
//     该列有可站立的地面与两格净空；
//   - 和平难度、doMobSpawning=false 或 SpawnMonsters=false 时不生成；
//     96 格内已有袭击或巡逻队时不生成；同时最多保留 patrolMaxActive 支
//     活动巡逻队；
//   - 生成使用 addMobSpawnConfigured，在 Add Entity 包发出前把第一只
//     掠夺者标记为 RaidCaptain；队长死亡沿用 tickMobs 的既有结算路径，
//     给击杀玩家不祥之兆 I。巡逻队本身不会触发袭击（袭击仍只由敲钟触发）。
//
// 近似/未实现：队长已通过装备槽持有不祥旗帜（原版用头部装备标识队长，
// 不是独立元数据），但巡逻队没有原版村庄避让与“远离村庄后消失”的行为；
// 生成点不做光照与生物上限检查；巡逻队状态只存在于内存，重启后成员按
// 普通生物保留。
const (
	// patrolSpawnMinTicks/patrolSpawnMaxTicks 是服务器级巡逻生成冷却范围。
	patrolSpawnMinTicks = 1200
	patrolSpawnMaxTicks = 2400
	// patrolMinDistance/patrolMaxDistance 是生成中心与玩家的水平距离范围；
	// 加上 patrolGroupRadius 后每只掠夺者仍落在 24–48 格内。
	patrolMinDistance = 26.0
	patrolMaxDistance = 46.0
	// patrolGroupRadius 是巡逻队成员围绕生成中心的水平半径。
	patrolGroupRadius = 1.5
	// patrolMinPillagers/patrolMaxPillagers 是每次生成的掠夺者数量范围。
	patrolMinPillagers = 2
	patrolMaxPillagers = 4
	// patrolDuplicateRadius 是拒绝在已有袭击/巡逻队附近生成的半径（格）。
	patrolDuplicateRadius = 96.0
	// patrolMaxActive 是同时保留的活动巡逻队上限。
	patrolMaxActive = 2
	// patrolGroundAttempts 是找不到安全地面时重新取点的次数。
	patrolGroundAttempts = 8
)

// patrolState 是一支活动巡逻队；字段由 Server.patrolMu 保护。
type patrolState struct {
	// ID 是第一只掠夺者的实体 ID（同时作为巡逻队在 Server.patrols 中的键）。
	ID   int32
	Dim  world.Dimension
	X, Z float64
	// MobIDs 是生成时记录的巡逻队成员实体 ID（生成后不再修改）。
	MobIDs map[int32]struct{}
}

// tickPatrols 推进巡逻生成冷却，并在冷却结束时尝试生成一支巡逻队。
// 由 tickRaids 每帧调用（见 raid.go），因此只在实体模拟阶段运行。
func (s *Server) tickPatrols(players []*session) {
	// max_mobs=0 明确表示“不生成生物”；巡逻队也属于自然生成，不能绕过
	// 该上限。否则空配置的测试/低配服务器仍会在登录后按 24–48 格生成
	// 掠夺者，并同步加载/生成目标区块，造成 tick 尖峰。
	if s.config.MaxMobs <= 0 || !s.mobsEnabled || !s.config.SpawnMonsters || s.peaceful() || !s.rules.doMobSpawning.Load() || !s.rules.spawnPatrolsEnabled() {
		return
	}
	s.patrolMu.Lock()
	if s.patrolCooldown > 0 {
		s.patrolCooldown--
		s.patrolMu.Unlock()
		return
	}
	s.patrolMu.Unlock()

	// 清掉成员已全部死亡/移除的巡逻队，避免活动列表无限增长。
	s.prunePatrols()

	s.patrolMu.Lock()
	atCap := len(s.patrols) >= patrolMaxActive
	// 先排定下一次尝试：生成失败或达到上限时也等待完整冷却，避免逐 tick
	// 重试安全地面查询（会触发区块生成）。
	s.patrolCooldown = patrolSpawnMinTicks +
		int(s.nextRandom()%uint64(patrolSpawnMaxTicks-patrolSpawnMinTicks+1))
	s.patrolMu.Unlock()
	if atCap {
		return
	}

	player := s.patrolTargetPlayer(players)
	if player == nil {
		return
	}
	dim := player.dimensionID()
	px, _, pz, _, _ := player.playerPosition()
	if !finiteFloat(px) || !finiteFloat(pz) {
		return
	}
	if s.countMobsForSpawn(dim).total >= s.config.MaxMobs {
		return
	}
	x, y, z, ok := s.patrolSpawnPosition(dim, px, pz)
	if !ok || s.patrolAreaBlocked(dim, x, z) {
		return
	}
	count := patrolMinPillagers +
		int(s.nextRandom()%uint64(patrolMaxPillagers-patrolMinPillagers+1))
	patrol := &patrolState{Dim: dim, X: x, Z: z, MobIDs: make(map[int32]struct{}, count)}
	gameWorld := s.worldFor(dim)
	for i := 0; i < count; i++ {
		angle := 2 * math.Pi * float64(i) / float64(count)
		sin, cos := math.Sincos(angle)
		mx := x + cos*patrolGroupRadius
		mz := z + sin*patrolGroupRadius
		my := y
		if gameWorld != nil {
			if ground, groundOK := gameWorld.GroundYLoaded(int(math.Floor(mx)), int(math.Floor(mz))); groundOK {
				my = ground
			}
		}
		// 队长标记在 Add Entity 包发布前通过 configure 写入，避免生成后
		// 单独加锁设置时被同一帧的玩家击杀抢先。原版队长没有专用元数据
		// （Raider 索引 16 是 DATA_IS_CELEBRATING），由头部 ominous banner
		// 装备标识客户端的队长渲染。
		if i == 0 {
			m := s.addMobSpawnConfigured(dim, mobPillager, mx, my, mz, 0, false, r2006ConfigurePatrolCaptain)
			if m == nil {
				continue
			}
			if patrol.ID == 0 {
				patrol.ID = m.ID
			}
			patrol.MobIDs[m.ID] = struct{}{}
		} else {
			m := s.addMobSpawnConfigured(dim, mobPillager, mx, my, mz, 0, false, r2006ConfigurePatrolMember)
			if m == nil {
				continue
			}
			if patrol.ID == 0 {
				patrol.ID = m.ID
			}
			patrol.MobIDs[m.ID] = struct{}{}
		}
	}
	if len(patrol.MobIDs) == 0 {
		return
	}
	s.patrolMu.Lock()
	if s.patrols == nil {
		s.patrols = make(map[int32]*patrolState)
	}
	s.patrols[patrol.ID] = patrol
	s.patrolMu.Unlock()
}

// patrolTargetPlayer 从在线玩家中均匀随机选择一名巡逻目标（蓄水池抽样，零分配）。
func (s *Server) patrolTargetPlayer(players []*session) *session {
	var chosen *session
	var seen uint64
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		seen++
		if seen == 1 || s.nextRandom()%seen == 0 {
			chosen = player
		}
	}
	return chosen
}

// patrolSpawnPosition 在玩家周围取一个可站立的位置：脚下有地面，脚部与
// 头部两格为空气，且位于世界边界内。取不到时返回 false。
func (s *Server) patrolSpawnPosition(dim world.Dimension, px, pz float64) (float64, float64, float64, bool) {
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return 0, 0, 0, false
	}
	mushroomID := mushroomFieldsBiomeID()
	var col [2]uint16
	const angleStep = 2 * math.Pi / 1000000
	for attempt := 0; attempt < patrolGroundAttempts; attempt++ {
		angle := float64(s.nextRandom()%1000000) * angleStep
		distance := patrolMinDistance +
			float64(s.nextRandom()%uint64(patrolMaxDistance-patrolMinDistance+1))
		sin, cos := math.Sincos(angle)
		x := px + cos*distance
		z := pz + sin*distance
		if !s.insideBorder(x, z) {
			continue
		}
		blockX, blockZ := int(math.Floor(x)), int(math.Floor(z))
		// 只在已加载区块上选择生成点：Tick 线程不能为了巡逻队同步生成区块。
		ground, ok := gameWorld.GroundYLoaded(blockX, blockZ)
		if !ok {
			continue
		}
		// 原版蘑菇岛（mushroom_fields）禁止敌对自然生成，巡逻队也不能进入。
		if dim == world.DimensionOverworld && mushroomID >= 0 {
			if biomeID, biomeOK := gameWorld.BiomeAt(blockX, blockZ); biomeOK && int32(biomeID) == mushroomID {
				continue
			}
		}
		feetY := int(math.Floor(ground))
		// GroundY 已保证下方存在非空气地面，这里再要求脚部与头部净空。
		if gameWorld.LoadedColumn(blockX, feetY, feetY+1, blockZ, col[:]) != 2 ||
			col[0] != world.AirBlock || col[1] != world.AirBlock {
			continue
		}
		return x, ground, z, true
	}
	return 0, 0, 0, false
}

// patrolAreaBlocked 报告生成点附近（patrolDuplicateRadius 内）是否已有
// 进行中的袭击或活动巡逻队。
func (s *Server) patrolAreaBlocked(dim world.Dimension, x, z float64) bool {
	const limitSq = patrolDuplicateRadius * patrolDuplicateRadius
	s.raidMu.Lock()
	blocked := false
	for _, raid := range s.raids {
		dx, dz := raid.CenterX-x, raid.CenterZ-z
		if raid.Dim == dim && dx*dx+dz*dz <= limitSq {
			blocked = true
			break
		}
	}
	s.raidMu.Unlock()
	if blocked {
		return true
	}
	s.patrolMu.Lock()
	for _, patrol := range s.patrols {
		dx, dz := patrol.X-x, patrol.Z-z
		if patrol.Dim == dim && dx*dx+dz*dz <= limitSq {
			blocked = true
			break
		}
	}
	s.patrolMu.Unlock()
	if blocked {
		return true
	}
	return s.isNearVillagePOI(dim, x, z, patrolVillageAvoidRadius)
}

const patrolVillageAvoidRadius = 32.0

// isNearVillagePOI 报告指定位置在 radius 格内是否存在绑定了工作站或床的村民
// （对应原版 PatrolSpawner.tick 的 level.isCloseToVillage(pos, 2) 规避语义）。
func (s *Server) isNearVillagePOI(dim world.Dimension, x, z, radius float64) bool {
	limitSq := radius * radius
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	if idx := s.ensureMobQueryIndexLocked(); idx != nil {
		for _, m := range idx.kindBuckets[mobVillager] {
			if !s.mobQueryStillPresentLocked(m) || m.Dead || m.Dim != dim || !m.HasJobSite {
				continue
			}
			dx := m.X - x
			dxSq := dx * dx
			if dxSq > limitSq {
				continue
			}
			dz := m.Z - z
			if dxSq+dz*dz <= limitSq {
				return true
			}
		}
		return false
	}
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Kind != mobVillager || m.Dim != dim || !m.HasJobSite {
			continue
		}
		dx := m.X - x
		dxSq := dx * dx
		if dxSq > limitSq {
			continue
		}
		dz := m.Z - z
		if dxSq+dz*dz <= limitSq {
			return true
		}
	}
	return false
}

func r2006ConfigurePatrolCaptain(m *mob) {
	m.PatrolMember = true
	m.RaidCaptain = true
	if banner, ok := ominousBannerStack(); ok {
		m.Equipment[protocol.EquipmentHead] = banner
	}
}

func r2006ConfigurePatrolMember(m *mob) {
	m.PatrolMember = true
}

// prunePatrols 移除成员已全部死亡或从实体表移除的巡逻队。
func (s *Server) prunePatrols() {
	s.patrolMu.Lock()
	if len(s.patrols) == 0 {
		s.patrolMu.Unlock()
		return
	}
	// 锁顺序 patrolMu -> entityMu；raid.go 使用 raidMu -> entityMu，没有
	// 持有 entityMu 再获取 patrolMu 的路径。
	s.entityMu.Lock()
	for id, patrol := range s.patrols {
		if patrol == nil {
			delete(s.patrols, id)
			continue
		}
		alive := false
		for mobID := range patrol.MobIDs {
			if m := s.mobs[mobID]; m != nil && !m.Dead {
				alive = true
				break
			}
		}
		if !alive {
			delete(s.patrols, id)
		}
	}
	s.entityMu.Unlock()
	s.patrolMu.Unlock()
}
