//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件实现结构专属刷怪（P2 #12）。
//
// 原版 1.21 的结构专属刷怪由结构定义的 spawn_overrides 实现
// （Structure.StructureSettings.spawnOverrides + StructureSpawnOverride）：位于
// 结构包围盒内的位置改用结构自己的生成列表，替换对应 MobCategory 的群系生成
// 列表，例如下界要塞内的烈焰人/凋灵骷髅、海底神殿内的守卫者。
//
// gmcs 的世界生成数据不含 spawn_overrides，也没有结构包围盒查询接口
// （vanilla.LocateStructure 每次调用都会重建 Router，不能放进 tick 路径），
// 因此用“结构特征方块”判断区块内是否存在该结构，并把结构内的生成列表按原版
// MobCategory 语义实现为近似：
//
//   - 判定范围从结构包围盒放宽到整个区块；
//   - 只替换 MONSTER 类别（其余类别仍走群系生成列表）；
//   - 权重沿用 gmcs 既有的 mobKinds.spawnWeight，不是原版权重；
//   - 识别结果按区块缓存，玩家改动结构方块后不会立即刷新（见
//     structureSpawnSiteCacheLimit）。
//
// 仍未实现的结构专属刷怪：女巫小屋（女巫/猫）、掠夺者前哨站（掠夺者）、
// 沼泽与村庄的猫生成（原版由 CatSpawner 处理）。
const (
	// structureSpawnSiteCacheLimit 是结构识别缓存的最大区块数；超过后退化
	// 为整体清空（结构识别是纯函数，重新扫描只多一次区块调色板查询）。
	structureSpawnSiteCacheLimit = 4096
	// netherFortressBrickName/netherFortressFenceName/netherFortressStairName 是
	// 只出现在下界要塞结构里的方块（堡垒遗迹使用黑石系列，不含下界砖）。
	netherFortressBrickName = "minecraft:nether_bricks"
	netherFortressFenceName = "minecraft:nether_brick_fence"
	netherFortressStairName = "minecraft:nether_brick_stairs"
	// oceanMonumentBlockNames 是海底神殿的特征方块：暗海晶石/海晶石砖/海晶灯
	// 只由神殿放置（海底废墟使用砂岩/海晶石与陶瓦，不含这三种）。
	oceanMonumentDarkPrismarineName  = "minecraft:dark_prismarine"
	oceanMonumentPrismarineBrickName = "minecraft:prismarine_bricks"
	oceanMonumentSeaLanternName      = "minecraft:sea_lantern"
)

// structureSpawnSite 描述一个识别出的结构专属刷怪点。kinds 是该结构某个
// MobCategory 的生成列表（按 mobKinds.spawnWeight 加权）。
// waterOnly 表示只在水下生成（原版守卫者只能在水方块中生成）。
type structureSpawnSite struct {
	name      string
	category  mobCategoryClass
	waterOnly bool
	kinds     []mobKind
}

// 结构生成列表。
//
// 下界要塞：原版把烈焰人与凋灵骷髅限制在要塞包围盒内（要塞外的下界荒地只刷
// 僵尸猪灵/岩浆怪/恶魂等），这是烈焰棒进度的必经路径。
//
// 海底神殿：守卫者在原版只在神殿包围盒内的水中生成（普通海洋只刷鱼类）。
var (
	netherFortressSpawnSite = structureSpawnSite{
		name:     "minecraft:nether_fortress",
		category: mobCategoryMonster,
		kinds:    []mobKind{mobBlaze, mobWitherSkeleton},
	}
	oceanMonumentSpawnSite = structureSpawnSite{
		name:      "minecraft:ocean_monument",
		category:  mobCategoryMonster,
		waterOnly: true,
		kinds:     []mobKind{mobGuardian},
	}
)

// allowsCategory 报告该结构的生成列表是否替换指定配额桶的群系生成列表。
func (site structureSpawnSite) allowsCategory(category mobCategoryClass) bool {
	return site.name != "" && site.category == category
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

// structureSpawnSiteInChunk 扫描区块调色板，判断该区块内是否存在带专属刷怪的
// 结构。只匹配玩家实际能看到的方块，不加载区块。
func structureSpawnSiteInChunk(w *world.World, dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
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

// isNetherFortressSpawnBlock 报告方块状态是否为下界要塞特征方块。
func isNetherFortressSpawnBlock(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return false
	}
	return name == netherFortressBrickName || name == netherFortressFenceName ||
		name == netherFortressStairName
}

// isOceanMonumentSpawnBlock 报告方块状态是否为海底神殿特征方块。
func isOceanMonumentSpawnBlock(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return false
	}
	return name == oceanMonumentDarkPrismarineName || name == oceanMonumentPrismarineBrickName ||
		name == oceanMonumentSeaLanternName
}

// structureSpawnSiteAt 返回区块 (chunkX, chunkZ) 的结构刷怪点（带缓存）。
// 区块未加载时不缓存结果：加载后才会得到真实扫描结果。
func (s *Server) structureSpawnSiteAt(dim world.Dimension, chunkX, chunkZ int) (structureSpawnSite, bool) {
	key := structureSpawnKey{dim: dim, x: chunkX, z: chunkZ}
	s.structureSpawnMu.Lock()
	if entry, ok := s.structureSpawnCache[key]; ok {
		s.structureSpawnMu.Unlock()
		return entry.site, entry.found
	}
	s.structureSpawnMu.Unlock()

	w := s.worldFor(dim)
	loaded := w != nil && w.ChunkLoaded(chunkX<<4, chunkZ<<4)
	site, found := structureSpawnSiteInChunk(w, dim, chunkX, chunkZ)
	if !loaded {
		return site, found
	}
	s.structureSpawnMu.Lock()
	if s.structureSpawnCache == nil {
		s.structureSpawnCache = make(map[structureSpawnKey]structureSpawnCacheEntry)
	}
	if len(s.structureSpawnCache) >= structureSpawnSiteCacheLimit {
		s.structureSpawnCache = make(map[structureSpawnKey]structureSpawnCacheEntry)
	}
	s.structureSpawnCache[key] = structureSpawnCacheEntry{site: site, found: found}
	s.structureSpawnMu.Unlock()
	return site, found
}

// pickStructureSpawnKind 按 mobKinds.spawnWeight 加权挑选结构生成列表中的一种
// 生物。权重 0 的种类视为 1（避免“结构专属但权重表为 0”导致永不生成），
// 未注册到本服的种类直接跳过。
func (s *Server) pickStructureSpawnKind(site structureSpawnSite) (mobKind, bool) {
	total := 0
	for _, kind := range site.kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		total += max(1, mobKinds[kind].spawnWeight)
	}
	if total <= 0 {
		return mobZombie, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range site.kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		weight := max(1, mobKinds[kind].spawnWeight)
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return mobZombie, false
}

// spawnStructureMob 在结构刷怪点尝试生成一只结构专属生物，返回是否生成。
//
// 生成高度近似原版：
//   - 水域列（海底神殿）取水面下一格，与溺尸/守卫者的水下生成一致；
//   - 其余（下界要塞）沿用 mobGroundY 从玩家高度向下找落脚面，
//     因为下界顶部基岩之上有大量空间，不能直接用列最高实心方块。
func (s *Server) spawnStructureMob(dim world.Dimension, w *world.World, site structureSpawnSite,
	blockX, playerY, blockZ int, counts naturalSpawnCounts, players []*session) bool {
	if w == nil {
		return false
	}
	kind, ok := s.pickStructureSpawnKind(site)
	if !ok {
		return false
	}
	// 结构内的生成列表同样受类别配额（含原版 mobcap 近似）限制。
	if !s.naturalSpawnAllowed(dim, kind, counts, players) {
		return false
	}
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
		if site.waterOnly {
			// 原版守卫者只能在水方块里生成：结构内的陆地列不生成。
			return false
		}
		probe := &mob{Kind: kind, Dim: dim, X: float64(blockX) + 0.5, Y: float64(playerY), Z: float64(blockZ) + 0.5}
		ground, groundOK := s.mobGroundY(w, probe, blockX, blockZ, float64(playerY))
		if !groundOK {
			return false
		}
		spawnY = int(ground)
	}
	if !s.spawnLightAllowed(w, dim, blockX, spawnY, blockZ, mobVanillaCategoryOf(kind) != vanillaMobMonster) {
		return false
	}
	return s.spawnNaturalMob(dim, kind, float64(blockX)+0.5, float64(spawnY), float64(blockZ)+0.5) != nil
}
