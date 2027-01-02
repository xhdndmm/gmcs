//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件实现自然刷怪的配额与调度近似（P2 #12）：
//
//   - per-chunk 密度上限（mobChunkDensityExceeded / spawnNaturalMob）
//   - 类别独立刷怪计时（mobCategorySpawnInterval / mobSpawnDueCategories）
//   - 模拟距离过滤（withinMobSpawnDistance）
//   - 原版每类 mobcap 近似（vanillaMobCategoryMaxInstances / vanillaMobCategoryCap）
//
// 结构专属刷怪见 structure_spawns.go。原版依据按 1.21.11 的官方类/方法名标注；
// 凡是无法逐项复刻的地方都在注释里写明“近似”，不声称与原版完全一致。
const (
	// mobMinSpawnDistance 是原版 NaturalSpawner.isRightDistanceToPlayerAndSpawnPoint
	// 的最小生成距离：与玩家的距离平方必须大于 576（即 24 格），避免贴脸刷怪。
	mobMinSpawnDistance = 24.0
	// mobCreatureSpawnInterval 是原版 ServerChunkCache.tickChunks 中被动动物
	// （MobCategory.CREATURE）的尝试周期：level.getGameTime() % 400 == 0。
	mobCreatureSpawnInterval = 400
	// vanillaMobCapDivisor 是原版 NaturalSpawner.SpawnState 计算类别上限时使用的
	// 基准区块数（17×17 = 289）。
	vanillaMobCapDivisor = 289
	// vanillaMobCategoryTotal 是原版 MobCategory 的枚举数量（含 MISC）。
	vanillaMobCategoryTotal = vanillaMobMisc + 1
)

// vanillaMobCategoryMaxInstances 是原版 1.21.11 MobCategory.maxInstancesPerChunk。
// 顺序与 vanillaMobCategory 一致；MISC 为 -1，原版用该值表示“不参与自然生成配额”。
var vanillaMobCategoryMaxInstances = [vanillaMobCategoryTotal]int{
	vanillaMobMonster:                  70,
	vanillaMobCreature:                 10,
	vanillaMobAmbient:                  15,
	vanillaMobAxolotls:                 5,
	vanillaMobUndergroundWaterCreature: 5,
	vanillaMobWaterCreature:            5,
	vanillaMobWaterAmbient:             20,
	vanillaMobMisc:                     -1,
}

// vanillaMobCategoryCap 返回原版 NaturalSpawner.SpawnState 的类别上限：
//
//	cap = maxInstancesPerChunk * spawnableChunkCount / 289
//
// 近似点：原版的整数除法在可刷怪区块很少时会得到 0（该类别完全不刷怪，例如
// 只有 25 个区块时可刷怪被动动物上限为 0）。gmcs 保底 1，避免小视距/少玩家
// 的服务器完全不刷动物；同时用服务端 MaxMobs 截断，保证总上限语义不变。
func vanillaMobCategoryCap(maxInstances, spawnableChunks, maxMobs int) int {
	if maxInstances <= 0 || spawnableChunks <= 0 || maxMobs <= 0 {
		return 0
	}
	if spawnableChunks > math.MaxInt/maxInstances {
		return maxMobs
	}
	cap := maxInstances * spawnableChunks / vanillaMobCapDivisor
	if cap < 1 {
		cap = 1
	}
	return min(cap, maxMobs)
}

// spawnableMobChunkCount 统计维度 dim 中“可刷怪区块”的数量，近似原版
// ServerChunkCache 的 naturalSpawnChunkCount：把每个玩家的模拟距离内的区块
// 去重计数。原版按真实加载/可 tick 区块统计，这里只按玩家位置与模拟距离近似，
// 因此结果会略大于实际加载区块数。
var spawnableChunkSeenPool = sync.Pool{
	New: func() any { return make(map[world.ChunkPos]struct{}, 512) },
}

func (s *Server) spawnableMobChunkCount(dim world.Dimension, players []*session) int {
	const maxSpawnableChunkRadius = 32
	radius := int(math.Ceil(s.mobSimulationDistance() / 16))
	if radius < 1 {
		radius = 1
	}
	if radius > maxSpawnableChunkRadius {
		radius = maxSpawnableChunkRadius
	}
	var firstX, firstZ int
	matchCount := 0
	var seen map[world.ChunkPos]struct{}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(pz) {
			continue
		}
		centerX, centerZ := int(math.Floor(px))>>4, int(math.Floor(pz))>>4
		matchCount++
		if matchCount == 1 {
			firstX, firstZ = centerX, centerZ
			continue
		}
		if matchCount == 2 {
			seen = spawnableChunkSeenPool.Get().(map[world.ChunkPos]struct{})
			for dx := -radius; dx <= radius; dx++ {
				for dz := -radius; dz <= radius; dz++ {
					seen[world.ChunkPos{X: firstX + dx, Z: firstZ + dz}] = struct{}{}
				}
			}
		}
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				seen[world.ChunkPos{X: centerX + dx, Z: centerZ + dz}] = struct{}{}
			}
		}
	}
	if matchCount == 0 {
		return 0
	}
	if matchCount == 1 {
		side := 2*radius + 1
		return side * side
	}
	count := len(seen)
	if count <= 8192 {
		clear(seen)
		spawnableChunkSeenPool.Put(seen)
	}
	return count
}

// naturalSpawnCounts 是一次自然刷怪尝试前的生物数量快照。
type naturalSpawnCounts struct {
	// total 是全部维度的生物总数（与 MaxMobs 比较）。
	total int
	// buckets 是 gmcs 配额桶的计数（全部维度，见 mobCategoryCap）。
	buckets [mobCategoryCount]int
	// vanilla 是目标维度内按原版 MobCategory 分桶的计数（原版 mobcap 是
	// 每个 ServerLevel 独立计算的）。
	vanilla [vanillaMobCategoryTotal]int
}

// mobCountsTowardCap 报告该生物是否计入自然刷怪配额与单区块密度上限。
// 对照原版 NaturalSpawner.createState：持久化（Persistent）、已命名、已驯服、
// 或正在承载乘客的生物不占用自然刷怪 mobcap；已死亡的生物也不计入。
func mobCountsTowardCap(m *mob) bool {
	if m == nil || m.Dead {
		return false
	}
	if mobPersistenceRequired(m) || m.Passenger != nil {
		return false
	}
	return true
}

// countMobsForSpawn 在 entityMu 保护下统计生成前的生物数量。
func (s *Server) countMobsForSpawn(dim world.Dimension) naturalSpawnCounts {
	var counts naturalSpawnCounts
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, m := range s.mobs {
		if m == nil || m.Dead {
			continue
		}
		counts.total++
		if !mobCountsTowardCap(m) {
			continue
		}
		if bucket := mobCategoryOf(m.Kind); bucket < mobCategoryCount {
			counts.buckets[bucket]++
		}
		if m.Dim == dim {
			counts.vanilla[mobVanillaCategoryOf(m.Kind)]++
		}
	}
	return counts
}

// naturalSpawnAllowed 应用 gmcs 的类别配额：先看既有的配额桶上限（防止单一
// 类别占满 MaxMobs），再叠加原版公式的每类 mobcap 近似（见 vanillaMobCategoryCap）。
func (s *Server) naturalSpawnAllowed(dim world.Dimension, kind mobKind, counts naturalSpawnCounts, players []*session) bool {
	if kind >= mobKindCount {
		return false
	}
	if bucket := mobCategoryOf(kind); bucket < mobCategoryCount &&
		counts.buckets[bucket] >= mobCategoryCap(s.config.MaxMobs, bucket) {
		return false
	}
	category := mobVanillaCategoryOf(kind)
	maxInstances := vanillaMobCategoryMaxInstances[category]
	if maxInstances <= 0 {
		// 原版 MISC（村民/铁傀儡等）不参与自然生成配额。
		return true
	}
	cap := vanillaMobCategoryCap(maxInstances, s.spawnableMobChunkCount(dim, players), s.config.MaxMobs)
	return counts.vanilla[category] < cap
}

// mobPerChunkDensityCap 是 gmcs 的单区块同类生物数量硬上限。
//
// 原版没有单区块硬上限：密度由“类别上限按可刷怪区块数缩放”间接控制，平均每
// 区块上限约为 maxInstancesPerChunk/289（怪物 ≈ 0.24 只/区块），局部允许成队
// 生成。gmcs 的 mobcap 是按在线区块数算的整数近似、落点又按玩家半径随机，
// 同一区块可能被反复命中，所以再叠加一层单区块硬上限；取值约为原版“一次成群
// 生成”的量级。这是 gmcs 的近似值，不是原版数值。
var r1706MobPerChunkDensityCap = [mobCategoryCount]int{
	mobCategoryMonster:  8,
	mobCategoryCreature: 6,
	mobCategoryWater:    8,
	mobCategoryFlying:   4,
}

func mobPerChunkDensityCap(category mobCategoryClass) int {
	if category < mobCategoryCount {
		return r1706MobPerChunkDensityCap[category]
	}
	return 4
}

// vanillaMobPerChunkDensityCap 返回各原版 MobCategory 的单区块密度上限。
// MISC（0）表示不施加单区块自然生成密度限制。
var r1706VanillaMobPerChunkDensityCap = [vanillaMobCategoryTotal]int{
	vanillaMobMonster:                  8,
	vanillaMobCreature:                 6,
	vanillaMobAmbient:                  4,
	vanillaMobAxolotls:                 4,
	vanillaMobUndergroundWaterCreature: 4,
	vanillaMobWaterCreature:            4,
	vanillaMobWaterAmbient:             8,
	vanillaMobMisc:                     0,
}

func vanillaMobPerChunkDensityCap(category vanillaMobCategory) int {
	if category < vanillaMobCategoryTotal {
		return r1706VanillaMobPerChunkDensityCap[category]
	}
	return 0
}

// vanillaMobChunkDensityExceeded 报告 (x, z) 所在区块内指定原版 MobCategory 的
// 非持久化存活生物是否已达单区块密度上限。
func (s *Server) vanillaMobChunkDensityExceededLocked(dim world.Dimension, x, z int, category vanillaMobCategory) bool {
	limit := vanillaMobPerChunkDensityCap(category)
	if limit <= 0 {
		return false
	}
	chunkX, chunkZ := x>>4, z>>4
	minX, maxX := float64(chunkX<<4), float64((chunkX+1)<<4)
	minZ, maxZ := float64(chunkZ<<4), float64((chunkZ+1)<<4)
	count := 0
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim || !(m.X >= minX && m.X < maxX && m.Z >= minZ && m.Z < maxZ) {
			continue
		}
		if mobVanillaCategoryOf(m.Kind) != category || !mobCountsTowardCap(m) {
			continue
		}
		count++
		if count >= limit {
			return true
		}
	}
	return false
}

func (s *Server) vanillaMobChunkDensityExceeded(dim world.Dimension, x, z int, category vanillaMobCategory) bool {
	s.entityMu.Lock()
	exceeded := s.vanillaMobChunkDensityExceededLocked(dim, x, z, category)
	s.entityMu.Unlock()
	return exceeded
}

// mobChunkDensityExceededLocked 报告 (x, z) 所在区块内同类生物是否已达密度上限（调用方需持有 entityMu）。
func (s *Server) mobChunkDensityExceededLocked(dim world.Dimension, x, z int, category mobCategoryClass) bool {
	chunkX, chunkZ := x>>4, z>>4
	minX, maxX := float64(chunkX<<4), float64((chunkX+1)<<4)
	minZ, maxZ := float64(chunkZ<<4), float64((chunkZ+1)<<4)
	limit := mobPerChunkDensityCap(category)
	count := 0
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim || !(m.X >= minX && m.X < maxX && m.Z >= minZ && m.Z < maxZ) {
			continue
		}
		if mobCategoryOf(m.Kind) != category || !mobCountsTowardCap(m) {
			continue
		}
		count++
		if count >= limit {
			return true
		}
	}
	return false
}

// mobChunkDensityExceeded 报告 (x, z) 所在区块内同类生物是否已达密度上限。
// 区块归属与实体跟踪一致：floor 坐标后算术右移 4 位（负数同样向下取整）。
func (s *Server) mobChunkDensityExceeded(dim world.Dimension, x, z int, category mobCategoryClass) bool {
	s.entityMu.Lock()
	exceeded := s.mobChunkDensityExceededLocked(dim, x, z, category)
	s.entityMu.Unlock()
	return exceeded
}

func (s *Server) naturalMobChunkDensityExceededLocked(dim world.Dimension, x, z int, kind mobKind) bool {
	chunkX, chunkZ := x>>4, z>>4
	minX, maxX := float64(chunkX<<4), float64((chunkX+1)<<4)
	minZ, maxZ := float64(chunkZ<<4), float64((chunkZ+1)<<4)
	cat := mobCategoryOf(kind)
	catLimit := mobPerChunkDensityCap(cat)
	vanillaCat := mobVanillaCategoryOf(kind)
	vanillaLimit := vanillaMobPerChunkDensityCap(vanillaCat)
	catCount := 0
	vanillaCount := 0
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim || !(m.X >= minX && m.X < maxX && m.Z >= minZ && m.Z < maxZ) {
			continue
		}
		if !mobCountsTowardCap(m) {
			continue
		}
		if mobCategoryOf(m.Kind) == cat {
			catCount++
			if catCount >= catLimit {
				return true
			}
		}
		if vanillaLimit > 0 && mobVanillaCategoryOf(m.Kind) == vanillaCat {
			vanillaCount++
			if vanillaCount >= vanillaLimit {
				return true
			}
		}
	}
	return false
}

func (s *Server) naturalMobChunkDensityExceeded(dim world.Dimension, x, z int, kind mobKind) bool {
	s.entityMu.Lock()
	exceeded := s.naturalMobChunkDensityExceededLocked(dim, x, z, kind)
	s.entityMu.Unlock()
	return exceeded
}

// spawnNaturalMob 是自然刷怪路径的 addMob：先应用粗分桶与原版 MobCategory 的
// per-chunk 密度上限。返回 nil 表示被密度上限拒绝，或该种类未注册。
func (s *Server) spawnNaturalMob(dim world.Dimension, kind mobKind, x, y, z float64) *mob {
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	if s.naturalMobChunkDensityExceeded(dim, bx, bz, kind) {
		return nil
	}
	if kind == mobZombieHorse {
		horse, _ := s.spawnZombieHorseWithRider(dim, x, y, z)
		return horse
	}
	if kind == mobZombieNautilus {
		biome := ""
		if w := s.worldFor(dim); w != nil {
			if biomeID, ok := w.BiomeAt(bx, bz); ok {
				biome, _ = registry.StaticEntryName("minecraft:worldgen/biome", int32(biomeID))
			}
		}
		zn, _ := s.spawnZombieNautilusWithDrownedRider(dim, x, y, z, biome)
		return zn
	}
	if kind == mobNautilus {
		return s.spawnNaturalNautilus(dim, x, y, z)
	}
	if kind == mobCamelHusk {
		camel, _, _ := s.spawnCamelHuskWithRiders(dim, x, y, z)
		return camel
	}
	return s.addMobSpawnWithAdmit(dim, kind, x, y, z, 0, false, func() bool {
		return !s.naturalMobChunkDensityExceededLocked(dim, bx, bz, kind)
	})
}

// withinMobSpawnDistance 过滤掉不在模拟距离内、或离玩家过近的生成点。
//
// 原版 ServerChunkCache.tickChunks 只为“模拟距离内、且有玩家”的区块挑选生成
// 位置，NaturalSpawner 再要求与玩家距离 > 24 格。gmcs 用
// mobSimulationDistance()（由视距换算）作为上界，24 格作为下界，与最近玩家的
// 水平距离比较；同一维度内没有玩家时返回 false。
func (s *Server) withinMobSpawnDistance(dim world.Dimension, x, z float64, players []*session) bool {
	nearestSq := math.Inf(1)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if distSq := dx*dx + dz*dz; distSq < nearestSq {
			nearestSq = distSq
		}
	}
	if math.IsInf(nearestSq, 1) {
		return false
	}
	simDist := s.mobSimulationDistance()
	return nearestSq >= mobMinSpawnDistance*mobMinSpawnDistance && nearestSq <= simDist*simDist
}

var r1706DueMobCategories = func() [1 << mobCategoryCount][]mobCategoryClass {
	var table [1 << mobCategoryCount][]mobCategoryClass
	for mask := 1; mask < len(table); mask++ {
		var list []mobCategoryClass
		for category := mobCategoryMonster; category < mobCategoryCount; category++ {
			if mask&(1<<category) != 0 {
				list = append(list, category)
			}
		}
		table[mask] = list
	}
	return table
}()

var r1706DueVanillaCategories = func() [1 << vanillaMobMisc][]vanillaMobCategory {
	var table [1 << vanillaMobMisc][]vanillaMobCategory
	for mask := 1; mask < len(table); mask++ {
		var list []vanillaMobCategory
		for category := vanillaMobMonster; category < vanillaMobMisc; category++ {
			if mask&(1<<category) != 0 {
				list = append(list, category)
			}
		}
		table[mask] = list
	}
	return table
}()

// mobCategorySpawnInterval 返回各类别的刷怪尝试间隔（tick）。
//
// 原版 ServerChunkCache.tickChunks 每个 tick 都尝试 MONSTER/AMBIENT/水生类别，
// 只有被动动物（CREATURE）按 gameTime % 400 == 0 尝试。gmcs 之前把怪物也限制为
// 每 100 tick 才尝试一次，导致夜间几乎不刷怪；现在 MONSTER 按原版每 tick 尝试，
// 其余旧限流类别保持原有近似。
func mobCategorySpawnInterval(category mobCategoryClass) int {
	if category == mobCategoryCreature {
		return mobCreatureSpawnInterval
	}
	if category == mobCategoryMonster {
		return 1
	}
	return spawnCheckInterval
}

// mobSpawnDueCategories 推进各类别的计时器，返回本 tick 应该尝试的类别。
func (s *Server) mobSpawnDueCategories() []mobCategoryClass {
	var mask int
	for category := mobCategoryMonster; category < mobCategoryCount; category++ {
		s.mobSpawnTicks[category]++
		if s.mobSpawnTicks[category] < mobCategorySpawnInterval(category) {
			continue
		}
		s.mobSpawnTicks[category] = 0
		mask |= 1 << category
	}
	return r1706DueMobCategories[mask]
}

// vanillaMobCategorySpawnInterval 返回各原版 MobCategory 的独立刷怪尝试周期（tick）。
// 对照原版 ServerChunkCache.tickChunks：CREATURE 为 400 tick，MONSTER 每 tick，
// 其余水生/环境类别按 spawnCheckInterval，MISC 为 0（不参与自然刷怪）。
var r1706VanillaMobCategorySpawnInterval = [vanillaMobCategoryTotal]int{
	vanillaMobMonster:                  1,
	vanillaMobCreature:                 mobCreatureSpawnInterval,
	vanillaMobAmbient:                  spawnCheckInterval,
	vanillaMobAxolotls:                 spawnCheckInterval,
	vanillaMobUndergroundWaterCreature: spawnCheckInterval,
	vanillaMobWaterCreature:            spawnCheckInterval,
	vanillaMobWaterAmbient:             spawnCheckInterval,
	vanillaMobMisc:                     0,
}

func vanillaMobCategorySpawnInterval(category vanillaMobCategory) int {
	if category < vanillaMobCategoryTotal {
		return r1706VanillaMobCategorySpawnInterval[category]
	}
	return 0
}

// vanillaMobSpawnDueCategories 推进各原版 MobCategory 的独立计时器，返回本 tick
// 到期的类别列表（确定性枚举顺序）。
func (s *Server) vanillaMobSpawnDueCategories() []vanillaMobCategory {
	var mask int
	for category := vanillaMobMonster; category < vanillaMobMisc; category++ {
		interval := r1706VanillaMobCategorySpawnInterval[category]
		if interval <= 0 {
			continue
		}
		s.mobVanillaSpawnTicks[category]++
		if s.mobVanillaSpawnTicks[category] < interval {
			continue
		}
		s.mobVanillaSpawnTicks[category] = 0
		mask |= 1 << category
	}
	return r1706DueVanillaCategories[mask]
}

// tickMobSpawning 按类别独立计时推进自然刷怪：每个到期的类别各尝试一次。
func (s *Server) tickMobSpawning(players []*session) {
	for category := mobCategoryMonster; category < mobCategoryCount; category++ {
		s.mobSpawnTicks[category]++
		if s.mobSpawnTicks[category] < mobCategorySpawnInterval(category) {
			continue
		}
		s.mobSpawnTicks[category] = 0
		s.trySpawnMobCategory(players, category)
	}
}
