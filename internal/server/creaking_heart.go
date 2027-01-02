//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 鸣骇者心脏（minecraft:creaking_heart）：鸣骇者与心脏绑定，心脏方块被破坏时
// 对应鸣骇者立即消失（原版 CreakingHeartBlockEntity 持有 creaking 关联，方块
// 移除时 removeProtector 调用 Creaking.tearDown）。
//
// 原版 1.21.11 语义（server.jar 反编译 dat/els/ebo/dau）：
//   - Creaking 本体只有 1 点生命。绑定时 home_pos 指向心脏；普通伤害在
//     Creaking.hurtServer 中转为心脏的“裂纹发射器”计时（HURT_CALL_TOTAL_TICKS
//     = 100），8 tick 无敌动画内重复命中被忽略；心脏本身没有生命值，裂纹计时
//     只播放粒子/音效，不会自动破坏方块。心脏方块被玩家/爆炸移除时才结算
//     鸣骇者（preRemoveSideEffects → removeProtector）。
//   - 心脏每 20–24 tick 更新一次方块状态：六面都贴着同轴原木时，夜晚
//     （CREAKING_ACTIVE）为 awake(2)，白昼为 dormant(1)；没有原木且没有绑定
//     鸣骇者时为 uprooted(0)。状态为 awake 且 32 格内有玩家时，心脏按
//     SpawnUtil（xz ±16、y ±8、5 次尝试、ON_TOP_OF_COLLIDER_NO_LEAVES）
//     生成一只绑定鸣骇者。
//   - 鸣骇者 1 格内有玩家注视时激活并冻结；已激活的鸣骇者只要仍有玩家注视
//     就不能移动/攻击，戴雕刻南瓜的玩家不算“注视”。超过 34 格或心脏方块
//     消失时解除绑定。
//
// 已知近似：
//   - gmcs 没有方块实体存档，绑定关系通过“心脏方块状态 + 鸣骇者位置”在载入
//     后恢复（见 restoreCreakingHeartBindings），不写 entities.json 新字段；
//   - 心脏的裂纹/绑定的 UUID 不持久化，重启后从无裂纹状态继续；
//   - 粒子/裂纹音效与客户端动画不发送，只保留服务器可观察状态与死亡结算。

const (
	// creakingHeartBindDistance 是原版 CreakingHeartBlockEntity 的
	// DISTANCE_CREAKING_TOO_FAR：绑定鸣骇者离心脏超过 34 格时解除绑定。
	creakingHeartBindDistance = 34.0
	// creakingHeartSpawnRadiusXZ/Y 与尝试次数来自
	// CreakingHeartBlockEntity.spawnProtector 的 SpawnUtil.trySpawnMob 参数
	// (5, 16, 8)。
	creakingHeartSpawnRadiusXZ = 16
	creakingHeartSpawnRadiusY  = 8
	creakingHeartSpawnAttempts = 5
	// creakingHeartCrackTicks 是原版 HURT_CALL_TOTAL_TICKS。
	creakingHeartCrackTicks = 100
	// creakingHeartHurtTicks 是原版 Creaking.hurtServer 设置的
	// INVULNERABILITY_ANIMATION_DURATION = 8。
	creakingHeartHurtTicks = 8
	// creakingActivationRangeSq 是原版 checkCanMove 中玩家距离平方 < 144
	// （12 格）才触发激活。
	creakingActivationRangeSq = 144.0
	// creakingActiveStart/End 来自 1.21.11 timeline/day.json 的
	// minecraft:gameplay/creaking_active：12600 tick 起为 true，23401 起为
	// false。与 gmcs 的通用夜晚窗口（13000–23000）分开保留。
	creakingActiveStartTick = 12600
	creakingActiveEndTick   = 23401
	// creakingHeartUpdateInterval 是原版 serverTick 的 20 + rand(5) 的近似固定值。
	creakingHeartUpdateInterval = 20
	// creakingHeartRestoreRetryTicks 是载入后等待目标区块加载的恢复窗口：
	// 每个 20 tick 节拍重试一次，30 次约 600 tick（30 秒），超过后视为没有
	// 可恢复的心脏。
	creakingHeartRestoreRetryTicks = 30
	// creakingAttackIntervalTicks 是原版 Creaking.ATTACK_INTERVAL = 40。
	creakingAttackIntervalTicks = 40
	// creakingCarvedPumpkinItem 是原版 EntitySelector.PLAYER_NOT_WEARING_DISGUISE_ITEM
	// 检查的雕刻南瓜。
	creakingCarvedPumpkinItem = "minecraft:carved_pumpkin"
)

type r1609BlockStateRange struct {
	start uint16
	end   uint16
	valid bool
}

var (
	r1609CreakingHeartStateRange = sync.OnceValue(func() r1609BlockStateRange {
		base, ok := registry.BlockStateIDs[creakingHeartBlockName]
		if !ok {
			return r1609BlockStateRange{}
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != creakingHeartBlockName || r.End-r.Start != 17 {
			return r1609BlockStateRange{}
		}
		return r1609BlockStateRange{start: r.Start, end: r.End, valid: true}
	})
	r1609CreakingHeartAxes = [3]string{"x", "y", "z"}
	r1609CarvedPumpkinID   = sync.OnceValue(func() int32 {
		id, err := registry.ItemID(creakingCarvedPumpkinItem)
		if err != nil {
			return -1
		}
		return id
	})
)

const r1609CreakingHeartBindDistSq = creakingHeartBindDistance * creakingHeartBindDistance

// creakingHeartStateWith 返回保留 axis/natural、只改 creaking_heart_state 的
// 状态（0 uprooted、1 dormant、2 awake）。reports/blocks.json 的 18 个状态
// 按 axis 外层、state 中层、natural 内层排列。
func creakingHeartStateWith(state uint16, target int) (uint16, bool) {
	if state == world.AirBlock || target < 0 || target > 2 {
		return 0, false
	}
	r := r1609CreakingHeartStateRange()
	if !r.valid || state < r.start || state > r.end {
		return 0, false
	}
	offset := int(state - r.start)
	axis := offset / 6
	natural := offset%2 == 0
	next := r.start + uint16(axis*6+target*2)
	if !natural {
		next++
	}
	return next, true
}

// creakingHeartStateOf 返回 creaking_heart_state（0 uprooted、1 dormant、2 awake）。
func creakingHeartStateOf(state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	r := r1609CreakingHeartStateRange()
	if !r.valid || state < r.start || state > r.end {
		return 0, false
	}
	return int((state-r.start)%6) / 2, true
}

// isCreakingHeartState 报告方块状态是否属于 minecraft:creaking_heart。
func isCreakingHeartState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	r := r1609CreakingHeartStateRange()
	if r.valid {
		return state >= r.start && state <= r.end
	}
	name, ok := registry.BlockNameByState(state)
	return ok && name == creakingHeartBlockName
}

// creakingHeartAxisOf 返回心脏方块状态的 axis（x/y/z）。心脏不在
// registry.BlockPropertyStates 中，因此按 18 状态区间的前 6 个一组解析。
func creakingHeartAxisOf(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	r := r1609CreakingHeartStateRange()
	if !r.valid || state < r.start || state > r.end {
		return "", false
	}
	axis := int(state-r.start) / 6
	if axis < 0 || axis >= len(r1609CreakingHeartAxes) {
		return "", false
	}
	return r1609CreakingHeartAxes[axis], true
}

var creakingHeartNeighborOffsets = [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// creakingHeartNeighborsLoaded 报告心脏六个方向所在区块是否都在内存中；
// 未加载时 BlockAtNoLoad 会返回空气，不能据此把心脏误判为 uprooted。
func creakingHeartNeighborsLoaded(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	for _, offset := range creakingHeartNeighborOffsets {
		if !w.ChunkLoaded(x+offset[0], z+offset[2]) {
			return false
		}
	}
	return true
}

// creakingHeartSurroundedByLogs 复刻 CreakingHeartBlockEntity.isSurroundedByLogs：
// 六个方向都必须是 minecraft:logs 标签方块，且每个原木的 axis 与心脏一致。
func creakingHeartSurroundedByLogs(w *world.World, x, y, z int, state uint16) bool {
	if w == nil {
		return false
	}
	axis, ok := creakingHeartAxisOf(state)
	if !ok {
		return false
	}
	for _, offset := range creakingHeartNeighborOffsets {
		ny := y + offset[1]
		if _, ok := world.SectionIndex(ny); !ok {
			return false
		}
		neighbor := w.BlockAtNoLoad(x+offset[0], ny, z+offset[2])
		if !registry.BlockTagContains("minecraft:logs", neighbor) {
			return false
		}
		neighborAxis, axisOK := creakingLogAxisOf(neighbor)
		if !axisOK || neighborAxis != axis {
			return false
		}
	}
	return true
}

// creakingLogAxisOf 返回原木/柱状方块的 axis。原木不在
// registry.BlockPropertyStates 中，优先使用放置表的 axis→状态 ID 映射，
// 其余带 axis 的属性方块回退到 StateProps。
func creakingLogAxisOf(state uint16) (string, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return "", false
	}
	if axes, ok := registry.PlacementAxis[name]; ok {
		for axis, axisState := range axes {
			if axisState != state {
				continue
			}
			switch axis {
			case 0:
				return "x", true
			case 1:
				return "y", true
			case 2:
				return "z", true
			}
		}
		return "", false
	}
	_, props, propsOK := registry.StateProps(state)
	if !propsOK || props["axis"] == "" {
		return "", false
	}
	return props["axis"], true
}

// creakingHeartActiveNow 复刻 EnvironmentAttributes.CREAKING_ACTIVE 的
// timeline 取值（12600–23400 tick）。
func (s *Server) creakingHeartActiveNow() bool {
	dayTime := s.worldAge.Load() % worldDayLength
	return dayTime >= creakingActiveStartTick && dayTime < creakingActiveEndTick
}

// creakingHeartProtectorLocked 返回心脏当前绑定的存活鸣骇者；调用方必须持有
// entityMu。绑定表项失效时顺手删除。
func (s *Server) creakingHeartProtectorLocked(key containerKey) *mob {
	creakingID, ok := s.creakingHearts[key]
	if !ok {
		return nil
	}
	creaking := s.mobs[creakingID]
	if creaking == nil || creaking.Dead || creaking.Kind != mobCreaking || !creaking.HasHeart ||
		creaking.HeartX != key.x || creaking.HeartY != key.y || creaking.HeartZ != key.z ||
		creaking.HeartDim != key.dim {
		delete(s.creakingHearts, key)
		return nil
	}
	return creaking
}

// creakingHeartHasProtector 是 creakingHeartProtectorLocked 的加锁包装。
func (s *Server) creakingHeartHasProtector(key containerKey) bool {
	s.entityMu.Lock()
	creaking := s.creakingHeartProtectorLocked(key)
	s.entityMu.Unlock()
	return creaking != nil
}

// clearCreakingHeartBindingLocked 清除鸣骇者与心脏的绑定；调用方必须持有
// entityMu。心脏方块仍在时保留方块状态，后续 serverTick 可再次唤醒/生成。
func (s *Server) clearCreakingHeartBindingLocked(m *mob) {
	if m == nil || !m.HasHeart {
		return
	}
	key := containerKey{dim: m.HeartDim, x: m.HeartX, y: m.HeartY, z: m.HeartZ}
	if s.creakingHearts[key] == m.ID {
		delete(s.creakingHearts, key)
	}
	m.HasHeart = false
	m.CreakingHeartCrackTicks = 0
	m.CreakingHurtTicks = 0
}

// bindCreakingHeartLocked 把一个鸣骇者绑定到指定心脏；调用方必须持有
// entityMu。一个心脏最多绑定一只存活鸣骇者（原版 CreakingHeartBlockEntity
// 只保存一个 creaking UUID）。
func (s *Server) bindCreakingHeartLocked(m *mob, key containerKey) bool {
	if m == nil || m.Kind != mobCreaking || m.Dead {
		return false
	}
	if existing := s.creakingHeartProtectorLocked(key); existing != nil && existing != m {
		return false
	}
	if m.HasHeart {
		old := containerKey{dim: m.HeartDim, x: m.HeartX, y: m.HeartY, z: m.HeartZ}
		if old == key {
			if s.creakingHearts == nil {
				s.creakingHearts = make(map[containerKey]int32)
			}
			s.creakingHearts[key] = m.ID
			return true
		}
		if s.creakingHearts[old] == m.ID {
			delete(s.creakingHearts, old)
		}
	}
	m.HasHeart = true
	m.HeartDim = key.dim
	m.HeartX, m.HeartY, m.HeartZ = key.x, key.y, key.z
	m.CreakingHeartCrackTicks = 0
	m.CreakingHurtTicks = 0
	m.CreakingSpawnChecked = true
	if s.creakingHearts == nil {
		s.creakingHearts = make(map[containerKey]int32)
	}
	s.creakingHearts[key] = m.ID
	return true
}

// bindCreakingHeartAt 在锁外更新心脏方块状态；返回是否建立绑定。
func (s *Server) bindCreakingHeartAt(m *mob, key containerKey) bool {
	s.entityMu.Lock()
	bound := s.bindCreakingHeartLocked(m, key)
	s.entityMu.Unlock()
	if bound {
		s.updateCreakingHeartBlockState(key)
	}
	return bound
}

// nearestCreakingHeart 返回距离鸣骇者 34 格内、状态非 uprooted 且尚未绑定
// 其他存活鸣骇者的最近心脏。只扫描已加载区块。
func (s *Server) nearestCreakingHeart(m *mob) (containerKey, bool) {
	if m == nil || math.IsNaN(m.X) || math.IsInf(m.X, 0) || math.IsNaN(m.Y) || math.IsInf(m.Y, 0) || math.IsNaN(m.Z) || math.IsInf(m.Z, 0) {
		return containerKey{}, false
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return containerKey{}, false
	}
	radius := int(math.Ceil(creakingHeartBindDistance))
	positions := w.BlockStatePositionsInRadius(int(math.Floor(m.X)), int(math.Floor(m.Z)), radius, isCreakingHeartState)
	bestDistance := creakingHeartBindDistance * creakingHeartBindDistance
	var best containerKey
	found := false
	for _, pos := range positions {
		state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
		if stateValue, ok := creakingHeartStateOf(state); !ok || stateValue == 0 {
			continue
		}
		dx := float64(pos[0]) + 0.5 - m.X
		dy := float64(pos[1]) + 0.5 - m.Y
		dz := float64(pos[2]) + 0.5 - m.Z
		distance := dx*dx + dy*dy + dz*dz
		if distance > bestDistance {
			continue
		}
		key := containerKey{dim: m.Dim, x: pos[0], y: pos[1], z: pos[2]}
		if s.creakingHeartHasProtector(key) {
			continue
		}
		bestDistance = distance
		best = key
		found = true
	}
	return best, found
}

// bindCreakingHeart 把新生成的鸣骇者绑定到 34 格内最近的心脏方块。找不到
// 可绑定心脏时不做任何处理（鸣骇者按普通、可受伤的 1 生命实体存活）。
func (s *Server) bindCreakingHeart(m *mob) {
	if m == nil || m.Kind != mobCreaking {
		return
	}
	key, found := s.nearestCreakingHeart(m)
	if !found {
		return
	}
	s.bindCreakingHeartAt(m, key)
}

// updateCreakingHeartBlockState 复刻 CreakingHeartBlockEntity.serverTick 的
// updateCreakingState：无原木且无绑定时 uprooted；否则按 CREAKING_ACTIVE
// 在 dormant/awake 之间切换。状态变化写回世界并广播。
func (s *Server) updateCreakingHeartBlockState(key containerKey) {
	s.updateCreakingHeartBlockStateWith(s.worldFor(key.dim), key)
}

func (s *Server) updateCreakingHeartBlockStateWith(w *world.World, key containerKey) (uint16, bool) {
	if w == nil {
		return 0, false
	}
	state := w.BlockAtNoLoad(key.x, key.y, key.z)
	if !isCreakingHeartState(state) {
		return state, false
	}
	bound := s.creakingHeartHasProtector(key)
	if !creakingHeartNeighborsLoaded(w, key.x, key.y, key.z) {
		return state, bound
	}
	hasLogs := creakingHeartSurroundedByLogs(w, key.x, key.y, key.z, state)
	target := 0
	if hasLogs || bound {
		if s.creakingHeartActiveNow() {
			target = 2
		} else {
			target = 1
		}
	}
	next, ok := creakingHeartStateWith(state, target)
	if !ok || next == state {
		return state, bound
	}
	if w.SetBlockLoaded(key.x, key.y, key.z, next) {
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
		return next, bound
	}
	return state, bound
}

// tickCreakingHearts 在每 20 tick 扫描玩家附近的已加载心脏：更新方块状态，
// 并在 awake、无绑定鸣骇者、32 格内有玩家、刷怪规则允许时尝试生成保护者。
//
// 扫描按区块 revision 缓存（见 rare_scan.go）：心脏所在区块没有方块变化时
// 不会重复遍历全部 section。
func (s *Server) tickCreakingHearts(players []*session) {
	if !s.mobsEnabled || len(players) == 0 {
		return
	}
	if s.gameTicks.Load()%creakingHeartUpdateInterval != 0 {
		return
	}
	canSpawn := s.config.SpawnMonsters && s.config.MaxMobs > 0 && s.rules.doMobSpawning.Load() && !s.peaceful()
	chunks := s.creakingChunkScratch
	if chunks == nil {
		chunks = make(map[ironGolemBuildChunk]struct{})
	} else {
		clear(chunks)
	}
	defer func() { s.creakingChunkScratch = chunks }()
	radius := creakingHeartSpawnRadiusXZ * 2
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		dim := player.dimensionID()
		px, _, pz, _, _ := player.playerPosition()
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		chunkRadius := radius >> 4
		for dx := -chunkRadius; dx <= chunkRadius; dx++ {
			for dz := -chunkRadius; dz <= chunkRadius; dz++ {
				chunks[ironGolemBuildChunk{dim: dim, pos: world.ChunkPos{X: centerX + dx, Z: centerZ + dz}}] = struct{}{}
			}
		}
	}
	seen := s.creakingHeartSeenScratch
	if seen == nil {
		seen = make(map[containerKey]struct{})
	} else {
		clear(seen)
	}
	defer func() { s.creakingHeartSeenScratch = seen }()
	for chunk := range chunks {
		w := s.worldFor(chunk.dim)
		if w == nil {
			continue
		}
		positions := s.scanRareChunk(rareScanCreakingHeart, chunk.dim, chunk.pos, isCreakingHeartState)
		if len(positions) == 0 {
			continue
		}
		for _, pos := range positions {
			key := containerKey{dim: chunk.dim, x: pos[0], y: pos[1], z: pos[2]}
			if _, ok := seen[key]; ok {
				continue
			}
			if !creakingHeartNearPlayer(players, key, radius) {
				continue
			}
			seen[key] = struct{}{}
			state, bound := s.updateCreakingHeartBlockStateWith(w, key)
			if !canSpawn || bound {
				continue
			}
			if stateValue, ok := creakingHeartStateOf(state); !ok || stateValue != 2 {
				continue
			}
			s.trySpawnCreakingProtector(w, chunk.dim, key)
		}
	}
}

// creakingHeartNearPlayer 报告是否有同维度玩家位于心脏一定半径内。
// 心脏数量很少，逐玩家距离判定比构建玩家空间索引更简单。
func creakingHeartNearPlayer(players []*session, key containerKey, radius int) bool {
	limitSq := float64(radius * radius)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != key.dim {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx := float64(key.x) + 0.5 - px
		dy := float64(key.y) + 0.5 - py
		dz := float64(key.z) + 0.5 - pz
		if dx*dx+dy*dy+dz*dz <= limitSq {
			return true
		}
	}
	return false
}

// trySpawnCreakingProtector 复刻 CreakingHeartBlockEntity.spawnProtector：
// 以心脏为中心 xz ±16、y ±8 随机尝试 5 次，要求落点为无树叶的可站立表面。
func (s *Server) trySpawnCreakingProtector(w *world.World, dim world.Dimension, key containerKey) bool {
	if _, ok := s.mobTypeIDs[mobCreaking]; !ok {
		return false
	}
	for attempt := 0; attempt < creakingHeartSpawnAttempts; attempt++ {
		x := key.x + s.nextInt(creakingHeartSpawnRadiusXZ*2+1) - creakingHeartSpawnRadiusXZ
		z := key.z + s.nextInt(creakingHeartSpawnRadiusXZ*2+1) - creakingHeartSpawnRadiusXZ
		probeY := float64(key.y + creakingHeartSpawnRadiusY)
		probe := &mob{Kind: mobCreaking, Dim: dim, X: float64(x) + 0.5, Y: probeY, Z: float64(z) + 0.5}
		ground, ok := s.mobGroundY(w, probe, x, z, probeY)
		if !ok || math.Abs(ground-float64(key.y)) > float64(creakingHeartSpawnRadiusY) {
			continue
		}
		if w.Collides(mobBox(float64(x)+0.5, ground, float64(z)+0.5)) {
			continue
		}
		below := w.BlockAtNoLoad(x, int(math.Floor(ground))-1, z)
		if registry.BlockTagContains("minecraft:leaves", below) {
			continue
		}
		creaking := s.addMob(dim, mobCreaking, float64(x)+0.5, ground, float64(z)+0.5)
		if creaking == nil {
			return false
		}
		s.entityMu.Lock()
		boundToTarget := creaking.HasHeart && creaking.HeartDim == key.dim &&
			creaking.HeartX == key.x && creaking.HeartY == key.y && creaking.HeartZ == key.z
		s.entityMu.Unlock()
		if !boundToTarget {
			s.bindCreakingHeartAt(creaking, key)
		}
		return true
	}
	return false
}

// restoreCreakingHeartBindings 在载入/区块加载后恢复绑定：原版把 creaking UUID
// 存在方块实体里，gmcs 不扩展存档格式，改为从已保存的心脏方块状态与鸣骇者
// 位置重建。新建鸣骇者在 addMob 中已标记 SpawnChecked=true，因此这里只处理
// 从 entities.json 恢复的鸣骇者。
func (s *Server) restoreCreakingHeartBindings() {
	type pendingCreaking struct {
		id      int32
		dim     world.Dimension
		x, y, z float64
	}
	s.entityMu.Lock()
	var pending []pendingCreaking
	for _, m := range s.mobs {
		if m != nil && m.Kind == mobCreaking && !m.Dead && !m.CreakingSpawnChecked {
			pending = append(pending, pendingCreaking{
				id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
			})
		}
	}
	s.entityMu.Unlock()
	if len(pending) == 0 {
		s.creakingRestorePending.Store(false)
		return
	}
	s.creakingRestorePending.Store(true)
	radius := int(math.Ceil(creakingHeartBindDistance))
	isNonUprootedHeart := func(state uint16) bool {
		value, ok := creakingHeartStateOf(state)
		return ok && value != 0
	}
	for _, item := range pending {
		w := s.worldFor(item.dim)
		if w == nil {
			continue
		}
		hearts := w.BlockStatePositionsInRadius(int(math.Floor(item.x)), int(math.Floor(item.z)), radius, isNonUprootedHeart)
		s.entityMu.Lock()
		m := s.mobs[item.id]
		if m == nil || m.Kind != mobCreaking || m.Dead || m.CreakingSpawnChecked || m.Dim != item.dim {
			s.entityMu.Unlock()
			continue
		}
		m.CreakingRestoreTicks++
		if len(hearts) == 0 {
			if m.CreakingRestoreTicks >= creakingHeartRestoreRetryTicks {
				m.CreakingSpawnChecked = true
			}
			s.entityMu.Unlock()
			continue
		}
		bestDistance := creakingHeartBindDistance * creakingHeartBindDistance
		var best containerKey
		found := false
		for _, pos := range hearts {
			dx := float64(pos[0]) + 0.5 - m.X
			dy := float64(pos[1]) + 0.5 - m.Y
			dz := float64(pos[2]) + 0.5 - m.Z
			distance := dx*dx + dy*dy + dz*dz
			if distance > bestDistance {
				continue
			}
			key := containerKey{dim: item.dim, x: pos[0], y: pos[1], z: pos[2]}
			if s.creakingHeartProtectorLocked(key) != nil {
				continue
			}
			bestDistance = distance
			best = key
			found = true
		}
		if found {
			s.bindCreakingHeartLocked(m, best)
			m.CreakingSpawnChecked = true
		} else if m.CreakingRestoreTicks >= creakingHeartRestoreRetryTicks {
			m.CreakingSpawnChecked = true
		}
		s.entityMu.Unlock()
	}
}

// tickCreakingHeartBindingLocked 校验绑定仍然有效：心脏方块被替换或距离超过
// 34 格时解除绑定并移除鸣骇者（原版 serverTick 的 removeProtector(null) 会
// 立即 tearDown）。方块移除路径由 releaseCreakingHeart 负责广播死亡。
// 调用方必须持有 entityMu。
func (s *Server) tickCreakingHeartBindingLocked(m *mob) {
	if m == nil || !m.HasHeart {
		return
	}
	key := containerKey{dim: m.HeartDim, x: m.HeartX, y: m.HeartY, z: m.HeartZ}
	if creakingID, ok := s.creakingHearts[key]; !ok || creakingID != m.ID {
		s.removeCreakingHeartProtectorLocked(m)
		return
	}
	w := s.worldFor(m.Dim)
	if w == nil || !w.ChunkLoaded(key.x, key.z) {
		return
	}
	if !isCreakingHeartState(w.BlockAtNoLoad(key.x, key.y, key.z)) {
		s.removeCreakingHeartProtectorLocked(m)
		return
	}
	dx := float64(key.x) + 0.5 - m.X
	dy := float64(key.y) + 0.5 - m.Y
	dz := float64(key.z) + 0.5 - m.Z
	if dx*dx+dy*dy+dz*dz > r1609CreakingHeartBindDistSq {
		s.removeCreakingHeartProtectorLocked(m)
	}
}

// removeCreakingHeartProtectorLocked 清除绑定并标记鸣骇者移除；调用方必须
// 持有 entityMu。实体移除包由下一帧的 dead 分支统一广播；
// releaseCreakingHeart 的方块破坏路径会立即广播死亡事件/音效。
func (s *Server) removeCreakingHeartProtectorLocked(m *mob) {
	if m == nil || m.Dead {
		return
	}
	s.clearCreakingHeartBindingLocked(m)
	m.Health = 0
	m.Dead = true
	m.DeadTicks = mobDeathTicks
	m.CreakingActive = false
	m.CreakingCanMove = false
}

// playerWearsCarvedPumpkin 对应原版 EntitySelector.PLAYER_NOT_WEARING_DISGUISE_ITEM：
// 戴雕刻南瓜的玩家不会激活/冻结鸣骇者。
func playerWearsCarvedPumpkin(player *session) bool {
	if player == nil {
		return false
	}
	want := r1609CarvedPumpkinID()
	if want < 0 {
		return false
	}
	return player.inventory.Get(item.SlotHead).ItemID == want
}

// tickCreakingGazeLocked 复刻 Creaking.checkCanMove 的玩家注视规则：未激活时
// 12 格内被注视会激活并冻结；已激活时任何未戴雕刻南瓜的注视都会冻结；没有
// 可攻击玩家时解除激活。返回本 tick 是否可以移动/攻击。
func (s *Server) tickCreakingGazeLocked(m *mob, targets []mobTargetPlayer) bool {
	if m == nil {
		return false
	}
	hasTarget := false
	freeze := false
	followRange := mobKinds[mobCreaking].followRange
	followRangeSq := followRange * followRange
	for i := range targets {
		target := &targets[i]
		if target.player == nil || !target.attackable || target.dim != m.Dim {
			continue
		}
		dx := target.x - m.X
		dy := target.y - m.Y
		dz := target.z - m.Z
		distanceSq := dx*dx + dy*dy + dz*dz
		if math.IsNaN(distanceSq) || math.IsInf(distanceSq, 0) {
			continue
		}
		if distanceSq > followRangeSq {
			continue
		}
		hasTarget = true
		if playerWearsCarvedPumpkin(target.player) {
			continue
		}
		if !playerLooksAtMob(target.player, m) {
			continue
		}
		if m.CreakingActive {
			freeze = true
			break
		}
		if distanceSq < creakingActivationRangeSq {
			m.CreakingActive = true
			freeze = true
			break
		}
	}
	if !hasTarget {
		m.CreakingActive = false
	}
	m.CreakingCanMove = !freeze
	return m.CreakingCanMove
}

// releaseCreakingHeart 在心脏方块被破坏时结算绑定的鸣骇者：标记死亡并广播
// 死亡动画/音效（与生物正常死亡的广播一致），然后清除绑定。原版
// preRemoveSideEffects 的 removeProtector(null) 会立即 tearDown，因此这里
// 把 DeadTicks 设为 mobDeathTicks，使实体在下一 tick 被移除。
func (s *Server) releaseCreakingHeart(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.entityMu.Lock()
	creakingID, ok := s.creakingHearts[key]
	if !ok && s.creakingRestorePending.Load() {
		// 绑定表可能尚未恢复（例如载入后第一个 tick 前玩家就拆了心脏）；
		// 按实体上的 home 坐标回退查找。
		for id, candidate := range s.mobs {
			if candidate == nil || candidate.Dead || candidate.Kind != mobCreaking || !candidate.HasHeart ||
				candidate.HeartDim != dim || candidate.HeartX != pos[0] ||
				candidate.HeartY != pos[1] || candidate.HeartZ != pos[2] {
				continue
			}
			creakingID, ok = id, true
			break
		}
	}
	if !ok {
		s.entityMu.Unlock()
		return
	}
	delete(s.creakingHearts, key)
	creaking := s.mobs[creakingID]
	if creaking == nil || creaking.Kind != mobCreaking || !creaking.HasHeart ||
		creaking.HeartX != pos[0] || creaking.HeartY != pos[1] || creaking.HeartZ != pos[2] ||
		creaking.Dim != dim || creaking.Dead {
		s.entityMu.Unlock()
		return
	}
	creaking.HasHeart = false
	creaking.CreakingHeartCrackTicks = 0
	creaking.CreakingHurtTicks = 0
	creaking.CreakingActive = false
	creaking.CreakingCanMove = false
	creaking.Health = 0
	creaking.Dead = true
	creaking.DeadTicks = mobDeathTicks
	x, z := creaking.X, creaking.Z
	s.entityMu.Unlock()
	players := s.playerSnapshot()
	s.broadcastToNearby(dim, protocol.EncodeEntityEvent(creakingID, protocol.EntityEventDeath), x, z, players)
	s.broadcastToNearby(dim,
		protocol.EncodeEntitySoundEffect(s.mobDeathSound(mobCreaking), protocol.SoundCategoryHostile, creakingID, 1, 1, 0),
		x, z, players)
}

// absorbCreakingHeartDamageLocked 把鸣骇者本体的一次伤害转换为心脏裂纹计时：
// 8 tick 无敌动画内忽略，否则在裂纹计时为 0 时开始 100 tick 裂纹（原版
// CreakingHeartBlockEntity.creakingHurt 的 emitter）。返回 absorbed 表示伤害
// 被心脏拦截；原版心脏没有生命值，因此 breakNow 恒为 false（保留该返回值是
// 为了不改动 mob_fire.go 的通用伤害路径）。调用方必须持有 entityMu。
func (s *Server) absorbCreakingHeartDamageLocked(m *mob, _ float32) (absorbed, breakNow bool, key containerKey) {
	if m == nil || m.Kind != mobCreaking || !m.HasHeart {
		return false, false, containerKey{}
	}
	key = containerKey{dim: m.HeartDim, x: m.HeartX, y: m.HeartY, z: m.HeartZ}
	creakingID, ok := s.creakingHearts[key]
	if !ok || creakingID != m.ID {
		m.HasHeart = false
		return false, false, containerKey{}
	}
	if m.CreakingHurtTicks > 0 {
		return true, false, key
	}
	m.CreakingHurtTicks = creakingHeartHurtTicks
	if m.CreakingHeartCrackTicks == 0 {
		m.CreakingHeartCrackTicks = creakingHeartCrackTicks
	}
	return true, false, key
}

// damageCreakingViaHeart 把一次近战伤害转嫁给鸣骇者绑定的心脏；返回 true
// 表示伤害被心脏吸收（鸣骇者本体未受伤）。心脏没有生命值，伤害只刷新裂纹
// 计时，不会自动破坏方块。
func (s *Server) damageCreakingViaHeart(creakingID int32, damage float32) bool {
	s.entityMu.Lock()
	m := s.mobs[creakingID]
	wasInvuln := m != nil && m.CreakingHurtTicks > 0
	absorbed, _, _ := s.absorbCreakingHeartDamageLocked(m, damage)
	var dim world.Dimension
	var x, z float64
	broadcastSway := absorbed && !wasInvuln && m != nil
	if broadcastSway {
		dim, x, z = m.Dim, m.X, m.Z
	}
	s.entityMu.Unlock()
	if broadcastSway {
		s.broadcastToNearby(dim, protocol.EncodeEntityEvent(creakingID, protocol.EntityEventCreakingSway), x, z, s.playerSnapshot())
	}
	return absorbed
}

// breakCreakingHeart 在 entityMu 之外移除心脏方块；方块移除通过
// removeBlockAndBroadcast 触发 releaseCreakingHeart 结算鸣骇者死亡。保留的
// 兼容路径（原版不会因鸣骇者受击自动破坏心脏）。
func (s *Server) breakCreakingHeart(key containerKey) {
	if w := s.worldFor(key.dim); w != nil {
		current := w.BlockAtNoLoad(key.x, key.y, key.z)
		if name, ok := s.blockNameOf(current); ok && name == creakingHeartBlockName {
			if s.removeBlockAndBroadcast(key.dim, w, key.x, key.y, key.z, current) {
				return
			}
		}
	}
	s.releaseCreakingHeart(key.dim, [3]int{key.x, key.y, key.z})
}

// queueCreakingHeartBreak 在持有 entityMu 时登记一次延迟的心脏破坏，避免在
// entityMu 内走会再次加锁的方块破坏/掉落路径。调用方必须持有 entityMu。
// 原版受击不会走到这里；保留给旧调用点/兼容路径。
const maxPendingCreakingHeartBreaks = 1024

func (s *Server) queueCreakingHeartBreak(key containerKey) {
	if len(s.pendingCreakingHeartBreaks) >= maxPendingCreakingHeartBreaks {
		return
	}
	for _, pending := range s.pendingCreakingHeartBreaks {
		if pending == key {
			return
		}
	}
	s.pendingCreakingHeartBreaks = append(s.pendingCreakingHeartBreaks, key)
}

// drainCreakingHeartBreaks 在 entityMu 之外移除已登记的心脏方块，由每帧
// tick 末尾调用（见 entity.go tickFrame）。
func (s *Server) drainCreakingHeartBreaks() {
	s.entityMu.Lock()
	if len(s.pendingCreakingHeartBreaks) == 0 {
		s.entityMu.Unlock()
		return
	}
	pending := s.pendingCreakingHeartBreaks
	s.pendingCreakingHeartBreaks = nil
	s.entityMu.Unlock()
	for _, key := range pending {
		s.breakCreakingHeart(key)
	}
}
