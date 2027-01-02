//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件实现结构专属刷怪：按原版 1.21.11 结构定义的 spawn_overrides
// （从官方 jar 的 data/minecraft/worldgen/structure/*.json 读取）替换对应
// MobCategory 的群系生成列表：
//   - fortress（下界要塞，monster）：烈焰人 10 (2-3)、僵尸猪灵 5 (4)、
//     凋灵骷髅 8 (5)、骷髅 2 (5)、岩浆怪 3 (4)；
//   - monument（海底神殿，monster）：守卫者 1 (2-4)；
//   - swamp_hut（沼泽小屋，monster）：女巫 1 (1)；creature：猫 1 (1)；
//   - pillager_outpost（掠夺者前哨站，monster）：掠夺者 1 (1)；
//   - ancient_city / trial_chambers：所有类别 spawn_overrides 为空列表，
//     结构内禁止自然刷怪。
//
// 真实 VanillaGenerator 通过 World.StructureContainsAt 按结构片段包围盒
// 判定；测试平坦世界不支持结构查询时，要塞/神殿回退到特征方块识别。
// 结构包围盒查询按区块内 4×4 采样点近似，缓存见 structureSpawnSiteAt。
const (
	maxStructureSpawnCount           = 64
	structureSpawnSiteCacheLimit     = 4096
	netherFortressBrickName          = "minecraft:nether_bricks"
	netherFortressFenceName          = "minecraft:nether_brick_fence"
	netherFortressStairName          = "minecraft:nether_brick_stairs"
	oceanMonumentDarkPrismarineName  = "minecraft:dark_prismarine"
	oceanMonumentPrismarineBrickName = "minecraft:prismarine_bricks"
	oceanMonumentSeaLanternName      = "minecraft:sea_lantern"
)

type structureSpawnEntry struct {
	kind               mobKind
	weight             int
	minCount, maxCount int
}

type structureSpawnOverride struct {
	entries []structureSpawnEntry
}

// structureSpawnSite 描述一个识别出的结构刷怪点。overrides 按原版
// spawn_overrides 的 MobCategory 分桶；bansAll 对应空 spawn_overrides
// （ancient_city / trial_chambers）禁止全部类别自然刷怪。
type structureSpawnSite struct {
	name      string
	overrides [mobCategoryCount]structureSpawnOverride
	allowMask uint8
	bansAll   bool
}

var (
	netherFortressSpawnSite = structureSpawnSite{
		name: "minecraft:fortress",
		overrides: [mobCategoryCount]structureSpawnOverride{
			mobCategoryMonster: {entries: []structureSpawnEntry{
				{kind: mobBlaze, weight: 10, minCount: 2, maxCount: 3},
				{kind: mobZombifiedPiglin, weight: 5, minCount: 4, maxCount: 4},
				{kind: mobWitherSkeleton, weight: 8, minCount: 5, maxCount: 5},
				{kind: mobSkeleton, weight: 2, minCount: 5, maxCount: 5},
				{kind: mobMagmaCube, weight: 3, minCount: 4, maxCount: 4},
			}},
		},
		allowMask: 1 << mobCategoryMonster,
	}
	oceanMonumentSpawnSite = structureSpawnSite{
		name: "minecraft:monument",
		overrides: [mobCategoryCount]structureSpawnOverride{
			mobCategoryMonster: {entries: []structureSpawnEntry{
				{kind: mobGuardian, weight: 1, minCount: 2, maxCount: 4},
			}},
		},
		allowMask: 1 << mobCategoryMonster,
	}
	swampHutSpawnSite = structureSpawnSite{
		name: "minecraft:swamp_hut",
		overrides: [mobCategoryCount]structureSpawnOverride{
			mobCategoryMonster: {entries: []structureSpawnEntry{
				{kind: mobWitch, weight: 1, minCount: 1, maxCount: 1},
			}},
			mobCategoryCreature: {entries: []structureSpawnEntry{
				{kind: mobCat, weight: 1, minCount: 1, maxCount: 1},
			}},
		},
		allowMask: (1 << mobCategoryMonster) | (1 << mobCategoryCreature),
	}
	pillagerOutpostSpawnSite = structureSpawnSite{
		name: "minecraft:pillager_outpost",
		overrides: [mobCategoryCount]structureSpawnOverride{
			mobCategoryMonster: {entries: []structureSpawnEntry{
				{kind: mobPillager, weight: 1, minCount: 1, maxCount: 1},
			}},
		},
		allowMask: 1 << mobCategoryMonster,
	}
	ancientCitySpawnSite   = structureSpawnSite{name: "minecraft:ancient_city", bansAll: true}
	trialChambersSpawnSite = structureSpawnSite{name: "minecraft:trial_chambers", bansAll: true}
)

// allowsCategory 报告该结构的生成列表是否替换指定配额桶的群系生成列表。
func (site structureSpawnSite) allowsCategory(category mobCategoryClass) bool {
	if site.name == "" || category >= mobCategoryCount {
		return false
	}
	if site.bansAll {
		return true
	}
	return site.allowMask&(1<<category) != 0
}

// structureSpawnKey 是结构识别缓存的键（维度 + 区块坐标）。
type structureSpawnKey struct {
	dim world.Dimension
	x   int
	z   int
}

// structureSpawnCacheEntry 缓存一个区块的结构识别结果。
type structureSpawnCacheEntry struct {
	site  structureSpawnSite
	found bool
}

// structureSpawnSiteInChunk 判断区块内是否存在带专属刷怪的结构。
// 优先使用生成器的 StructureContainsAt 精确片段包围盒（区块内 4×4 采样）；
// 测试平坦生成器不支持结构查询时，要塞/神殿回退为特征方块扫描。
func structureSpawnSiteInChunk(w *world.World, dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
	if w == nil {
		return structureSpawnSite{}, false
	}
	if site, ok := structureSpawnSiteInChunkExact(w, dim, chunkX, chunkZ); ok {
		return site, true
	}
	return structureSpawnSiteInChunkFallback(w, dim, chunkX, chunkZ)
}

// structureSpawnSiteInChunkFallback 是按特征方块识别（仅测试平坦世界/旧
// 生成器回退路径）：下界要塞与海底神殿。
func structureSpawnSiteInChunkFallback(w *world.World, dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
	if w == nil {
		return structureSpawnSite{}, false
	}
	switch dim {
	case world.DimensionNether:
		if len(w.ChunkBlockStatePositions(chunkX, chunkZ, isNetherFortressSpawnBlock)) > 0 {
			return netherFortressSpawnSite, true
		}
	case world.DimensionOverworld:
		if len(w.ChunkBlockStatePositions(chunkX, chunkZ, isOceanMonumentSpawnBlock)) > 0 {
			return oceanMonumentSpawnSite, true
		}
	}
	return structureSpawnSite{}, false
}

type structureSpawnQuery struct {
	name string
	site structureSpawnSite
}

var (
	overworldStructureSpawnQueries = []structureSpawnQuery{
		{"minecraft:ancient_city", ancientCitySpawnSite},
		{"minecraft:trial_chambers", trialChambersSpawnSite},
		{"minecraft:swamp_hut", swampHutSpawnSite},
		{"minecraft:pillager_outpost", pillagerOutpostSpawnSite},
		{"minecraft:monument", oceanMonumentSpawnSite},
	}
	netherStructureSpawnQueries = []structureSpawnQuery{
		{"minecraft:fortress", netherFortressSpawnSite},
	}
)

// structureSpawnSiteInChunkExact 按区块级结构片段包围盒查询官方结构。
func structureSpawnSiteInChunkExact(w *world.World, dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
	if w == nil {
		return structureSpawnSite{}, false
	}
	var queries []structureSpawnQuery
	switch dim {
	case world.DimensionOverworld:
		queries = overworldStructureSpawnQueries
	case world.DimensionNether:
		queries = netherStructureSpawnQueries
	default:
		return structureSpawnSite{}, false
	}
	for _, q := range queries {
		if w.StructureIntersectsChunk(q.name, chunkX, chunkZ) {
			return q.site, true
		}
	}
	return structureSpawnSite{}, false
}

type blockStateRange struct {
	start, end uint16
	ok         bool
}

var (
	structureSpawnRangesOnce  sync.Once
	netherFortressBlockRanges [3]blockStateRange
	oceanMonumentBlockRanges  [3]blockStateRange
)

func initStructureSpawnRanges() {
	structureSpawnRangesOnce.Do(func() {
		lookup := func(name string) blockStateRange {
			id, ok := registry.BlockStateIDs[name]
			if !ok {
				return blockStateRange{}
			}
			r, ok := registry.BlockStateRangeOf(id)
			if !ok {
				return blockStateRange{}
			}
			return blockStateRange{start: r.Start, end: r.End, ok: true}
		}
		netherFortressBlockRanges = [3]blockStateRange{
			lookup(netherFortressBrickName),
			lookup(netherFortressFenceName),
			lookup(netherFortressStairName),
		}
		oceanMonumentBlockRanges = [3]blockStateRange{
			lookup(oceanMonumentDarkPrismarineName),
			lookup(oceanMonumentPrismarineBrickName),
			lookup(oceanMonumentSeaLanternName),
		}
	})
}

func stateInAnyRange(state uint16, ranges [3]blockStateRange) bool {
	for i := range ranges {
		r := ranges[i]
		if r.ok && state >= r.start && state <= r.end {
			return true
		}
	}
	return false
}

// isNetherFortressSpawnBlock 报告方块状态是否为下界要塞特征方块。
func isNetherFortressSpawnBlock(state uint16) bool {
	initStructureSpawnRanges()
	return stateInAnyRange(state, netherFortressBlockRanges)
}

// isOceanMonumentSpawnBlock 报告方块状态是否为海底神殿特征方块。
func isOceanMonumentSpawnBlock(state uint16) bool {
	initStructureSpawnRanges()
	return stateInAnyRange(state, oceanMonumentBlockRanges)
}

// structureSpawnSiteAt 返回区块 (chunkX, chunkZ) 的结构刷怪点（带缓存）。
// 区块未加载时不缓存结果：加载后才会得到真实扫描结果。
func (s *Server) structureSpawnSiteAt(dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
	if s == nil {
		return structureSpawnSite{}, false
	}
	key := structureSpawnKey{dim: dim, x: chunkX, z: chunkZ}
	s.structureSpawnMu.Lock()
	if entry, ok := s.structureSpawnCache[key]; ok {
		s.structureSpawnMu.Unlock()
		return entry.site, entry.found
	}
	s.structureSpawnMu.Unlock()

	w := s.worldFor(dim)
	loaded := w != nil && w.ChunkLoaded(chunkX<<4, chunkZ<<4)
	site, found := structureSpawnSiteInChunkExact(w, dim, chunkX, chunkZ)
	if !found {
		site, found = structureSpawnSiteInChunkFallback(w, dim, chunkX, chunkZ)
	}
	if !loaded {
		return site, found
	}
	s.structureSpawnMu.Lock()
	if s.structureSpawnCache == nil {
		s.structureSpawnCache = make(map[structureSpawnKey]structureSpawnCacheEntry)
	}
	if len(s.structureSpawnCache) >= structureSpawnSiteCacheLimit {
		clear(s.structureSpawnCache)
	}
	s.structureSpawnCache[key] = structureSpawnCacheEntry{site: site, found: found}
	s.structureSpawnMu.Unlock()
	return site, found
}

// pickStructureSpawnEntry 按原版权重从 override 中挑选条目。
func (s *Server) pickStructureSpawnEntry(override structureSpawnOverride) (structureSpawnEntry, bool) {
	total := 0
	for _, entry := range override.entries {
		if _, ok := s.mobTypeIDs[entry.kind]; !ok {
			continue
		}
		if entry.weight > 0 {
			total += entry.weight
		}
	}
	if total <= 0 {
		return structureSpawnEntry{}, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, entry := range override.entries {
		if _, ok := s.mobTypeIDs[entry.kind]; !ok || entry.weight <= 0 {
			continue
		}
		if roll < entry.weight {
			return entry, true
		}
		roll -= entry.weight
	}
	return structureSpawnEntry{}, false
}

// pickStructureSpawnKind 兼容测试/旧调用：从 MONSTER 类别生成列表按权重挑
// 一种生物。
func (s *Server) pickStructureSpawnKind(site structureSpawnSite) (mobKind, bool) {
	if site.allowMask&(1<<mobCategoryMonster) == 0 {
		return mobZombie, false
	}
	entry, ok := s.pickStructureSpawnEntry(site.overrides[mobCategoryMonster])
	if !ok {
		return mobZombie, false
	}
	return entry.kind, true
}

// rollStructureSpawnCount 返回条目的一次生成数量（原版 minCount..maxCount 闭区间）。
func (s *Server) rollStructureSpawnCount(entry structureSpawnEntry) int {
	if s == nil {
		return 0
	}
	minCount := max(entry.minCount, 1)
	if minCount > maxStructureSpawnCount {
		minCount = maxStructureSpawnCount
	}
	maxCount := max(entry.maxCount, minCount)
	if maxCount > maxStructureSpawnCount {
		maxCount = maxStructureSpawnCount
	}
	if maxCount == minCount {
		return minCount
	}
	return minCount + int(s.nextRandom()%uint64(maxCount-minCount+1))
}

// spawnStructureMob 兼容旧调用：按 MONSTER 类别生成一次。
func (s *Server) spawnStructureMob(dim world.Dimension, w *world.World, site structureSpawnSite,
	blockX, playerY, blockZ int, counts naturalSpawnCounts, players []*session) bool {
	return s.spawnStructureMobForCategory(dim, w, site, mobCategoryMonster,
		blockX, playerY, blockZ, counts, players)
}

// spawnStructureMobForCategory 在结构刷怪点尝试生成一只结构专属生物，返回是否生成。
// 量按条目 minCount..maxCount 掷骰；每个个体都重新校验类别配额/光照/地表。
// 生成高度：
//   - 水域列（海底神殿）取水面下一格，与溺尸/守卫者的水下生成一致；
//   - 其余（下界要塞/沼泽小屋/前哨站）沿用 mobGroundY 从玩家高度向下找落脚面。
func (s *Server) spawnStructureMobForCategory(dim world.Dimension, w *world.World,
	site structureSpawnSite, category mobCategoryClass,
	blockX, playerY, blockZ int, counts naturalSpawnCounts, players []*session) bool {
	if w == nil || site.bansAll || category >= mobCategoryCount || site.allowMask&(1<<category) == 0 {
		return false
	}
	override := site.overrides[category]
	if len(override.entries) == 0 {
		return false
	}
	entry, ok := s.pickStructureSpawnEntry(override)
	if !ok {
		return false
	}
	kind := entry.kind
	waterOnly := category == mobCategoryMonster && site.name == "minecraft:monument"
	column, columnOK := w.ColumnAtLoaded(blockX, blockZ)
	if !columnOK {
		return false
	}
	spawnY := 0
	if dim != world.DimensionNether && isWaterState(column.TopState) {
		spawnY = column.TopY - 1
		if spawnY < world.WorldMinY || !isWaterState(w.BlockAtNoLoad(blockX, spawnY, blockZ)) {
			return false
		}
	} else {
		if waterOnly {
			return false
		}
		probe := &mob{Kind: kind, Dim: dim, X: float64(blockX) + 0.5, Y: float64(playerY), Z: float64(blockZ) + 0.5}
		ground, groundOK := s.mobGroundY(w, probe, blockX, blockZ, float64(playerY))
		if !groundOK {
			return false
		}
		spawnY = int(ground)
	}
	spawnedAny := false
	for i := 0; i < s.rollStructureSpawnCount(entry); i++ {
		if !s.naturalSpawnAllowed(dim, kind, counts, players) {
			break
		}
		if !s.spawnLightAllowed(w, dim, blockX, spawnY, blockZ, mobVanillaCategoryOf(kind) != vanillaMobMonster) {
			break
		}
		if s.spawnNaturalMob(dim, kind, float64(blockX)+0.5, float64(spawnY), float64(blockZ)+0.5) == nil {
			break
		}
		spawnedAny = true
		// 同一 tick 内已生成个体计入局部配额，避免一次达到上限后继续超刷。
		if bucket := mobCategoryOf(kind); bucket < mobCategoryCount {
			counts.buckets[bucket]++
		}
	}
	return spawnedAny
}
