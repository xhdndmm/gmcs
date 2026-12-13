//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// spawnerMobs 是结构刷怪笼实体名到 gmcs 支持生物种类的映射。
var spawnerMobs = map[string]mobKind{
	"minecraft:zombie":         mobZombie,
	"minecraft:skeleton":       mobSkeleton,
	"minecraft:spider":         mobSpider,
	"minecraft:cave_spider":    mobCaveSpider,
	"minecraft:silverfish":     mobSilverfish,
	"minecraft:enderman":       mobEnderman,
	"minecraft:bogged":         mobBogged,
	"minecraft:witch":          mobWitch,
	"minecraft:pillager":       mobPillager,
	"minecraft:vindicator":     mobVindicator,
	"minecraft:elder_guardian": mobElderGuardian,
	"minecraft:evoker":         mobEvoker,
	"minecraft:ravager":        mobRavager,
	"minecraft:shulker":        mobShulker,
}

type spawnerEntry struct {
	dim     world.Dimension
	x, y, z int
	entity  world.BlockEntity
}

// 铁傀儡搭建结构（原版 CarvedPumpkinBlock 的方块结构感应）：
//
//	. 南瓜 .        y
//	铁块铁块铁块    y-1（手臂行，沿 X 轴或沿 Z 轴，两种朝向都成立）
//	.  铁块 .       y-2（腿）
//
// 南瓜必须是雕纹南瓜或南瓜灯（原版 BlockTags.CARVED_PUMPKINS），普通南瓜无效。
const (
	ironGolemBuildPumpkinName  = "minecraft:carved_pumpkin"
	ironGolemBuildLanternName  = "minecraft:jack_o_lantern"
	ironGolemBuildBodyName     = "minecraft:iron_block"
	ironGolemBuildScanRadius   = 1 // 以玩家所在区块为中心的扫描半径（区块）
	ironGolemBuildScanDiameter = 2*ironGolemBuildScanRadius + 1
)

// ironGolemBuildChunk 是搭建扫描的区块键（维度 + 区块坐标），用于按区块去重。
type ironGolemBuildChunk struct {
	dim world.Dimension
	pos world.ChunkPos
}

// tickIronGolemBuilds 检测玩家附近的铁傀儡搭建结构，成立时消耗南瓜与 4 块
// 铁块并生成铁傀儡。
//
// 原版在放下南瓜的同一 tick 由 CarvedPumpkinBlock 检测结构并生成铁傀儡；
// gmcs 没有方块放置回调，改为每 tick 扫描玩家周围 3×3 区块中的南瓜方块。
// 扫描先用区块调色板排除不含南瓜的 section，并按区块 revision 缓存结果：
// 没有方块变化的区块不会重复遍历 section。生成时机最迟晚 1 tick，属于近似
// 实现。
func (s *Server) tickIronGolemBuilds(players []*session) {
	if !s.mobsEnabled {
		return
	}
	// 相邻玩家的扫描范围会重叠，先按区块去重再扫描。scratch 跨 tick 复用，
	// 避免每帧为 300 名玩家分配一张新区块表。
	chunks := s.ironGolemChunkScratch
	if chunks == nil {
		chunks = make(map[ironGolemBuildChunk]struct{}, len(players)*ironGolemBuildScanDiameter*ironGolemBuildScanDiameter)
	} else {
		clear(chunks)
	}
	defer func() { s.ironGolemChunkScratch = chunks }()
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dim := player.dimensionID()
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		for dx := -ironGolemBuildScanRadius; dx <= ironGolemBuildScanRadius; dx++ {
			for dz := -ironGolemBuildScanRadius; dz <= ironGolemBuildScanRadius; dz++ {
				pos := world.ChunkPos{X: centerX + dx, Z: centerZ + dz}
				chunks[ironGolemBuildChunk{dim: dim, pos: pos}] = struct{}{}
			}
		}
	}
	for chunk := range chunks {
		w := s.worldFor(chunk.dim)
		if w == nil {
			continue
		}
		for _, pos := range s.scanRareChunk(rareScanIronGolemPumpkin, chunk.dim, chunk.pos, isIronGolemBuildPumpkinState) {
			s.tryBuildIronGolem(chunk.dim, w, pos[0], pos[1], pos[2])
		}
	}
}

// isIronGolemBuildPumpkinState 报告方块状态是否为可用于搭建铁傀儡的南瓜。
func isIronGolemBuildPumpkinState(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return false
	}
	return name == ironGolemBuildPumpkinName || name == ironGolemBuildLanternName
}

// isIronGolemBuildBodyState 报告方块状态是否为铁块（铁块无属性，只有单一状态）。
func isIronGolemBuildBodyState(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	return ok && name == ironGolemBuildBodyName
}

// tryBuildIronGolem 检查 (x, y, z) 处的南瓜是否坐落在完整的铁傀儡结构上；
// 成立时清空结构方块并生成铁傀儡，返回是否生成。
//
// 铁傀儡生成在结构最底层铁块的位置（脚底 y-2、中心 x+0.5/z+0.5）：原版在原
// 结构处生成铁傀儡，gmcs 采用同一位置以便复用玩家可见的空间。
func (s *Server) tryBuildIronGolem(dim world.Dimension, w *world.World, x, y, z int) bool {
	if w == nil || !isIronGolemBuildPumpkinState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	// 中央立柱：南瓜下方的手臂行中心与腿。
	if !isIronGolemBuildBodyState(w.BlockAtNoLoad(x, y-1, z)) ||
		!isIronGolemBuildBodyState(w.BlockAtNoLoad(x, y-2, z)) {
		return false
	}
	// 手臂行沿 X 或沿 Z 完整（原版 BlockPattern 会尝试 4 个水平朝向）。
	arms := [2][2][2]int{
		{{-1, 0}, {1, 0}},
		{{0, -1}, {0, 1}},
	}
	for _, offsets := range arms {
		left := [3]int{x + offsets[0][0], y - 1, z + offsets[0][1]}
		right := [3]int{x + offsets[1][0], y - 1, z + offsets[1][1]}
		if !isIronGolemBuildBodyState(w.BlockAtNoLoad(left[0], left[1], left[2])) ||
			!isIronGolemBuildBodyState(w.BlockAtNoLoad(right[0], right[1], right[2])) {
			continue
		}
		// 原版 CarvedPumpkinBlock 在生成铁傀儡前清空结构方块。
		for _, pos := range [5][3]int{{x, y, z}, {x, y - 1, z}, {x, y - 2, z}, left, right} {
			if w.SetBlock(pos[0], pos[1], pos[2], world.AirBlock) {
				s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
			}
		}
		s.addMob(dim, mobIronGolem, float64(x)+0.5, float64(y-2), float64(z)+0.5)
		return true
	}
	return false
}

// tickSpawners 每 20 tick 推进结构刷怪笼。原版刷怪笼有玩家半径、光照与
// 生成数量限制；gmcs 先实现玩家半径与延迟，不声称完全复刻原版生成算法。
func (s *Server) tickSpawners(players []*session) {
	if !s.mobsEnabled {
		return
	}
	s.worldMu.Lock()
	worlds := make([]*world.World, 0, len(s.worlds))
	for _, gameWorld := range s.worlds {
		worlds = append(worlds, gameWorld)
	}
	s.worldMu.Unlock()
	entries := make([]spawnerEntry, 0)
	for _, gameWorld := range worlds {
		gameWorld.ForEachBlockEntity(func(dim world.Dimension, x, y, z int, entity world.BlockEntity) {
			if entity.SpawnerEntity != "" {
				entries = append(entries, spawnerEntry{dim: dim, x: x, y: y, z: z, entity: entity})
			}
		})
	}
	for _, entry := range entries {
		if entry.entity.SpawnerDelay > 0 {
			entry.entity.SpawnerDelay--
			_ = s.worldFor(entry.dim).SetBlockEntity(entry.x, entry.y, entry.z, entry.entity)
			continue
		}
		kind, ok := spawnerMobs[entry.entity.SpawnerEntity]
		if !ok {
			entry.entity.SpawnerDelay = 200
			_ = s.worldFor(entry.dim).SetBlockEntity(entry.x, entry.y, entry.z, entry.entity)
			continue
		}
		near := false
		for _, player := range players {
			if !player.isJoined() || player.dimensionID() != entry.dim {
				continue
			}
			px, _, pz, _, _ := player.playerPosition()
			if math.Hypot(px-(float64(entry.x)+0.5), pz-(float64(entry.z)+0.5)) <= 16 {
				near = true
				break
			}
		}
		if near {
			gameWorld := s.worldFor(entry.dim)
			if gameWorld != nil && s.spawnLightAllowed(gameWorld, entry.dim, entry.x, entry.y+1, entry.z, false) {
				s.addMob(entry.dim, kind, float64(entry.x)+0.5, float64(entry.y), float64(entry.z)+0.5)
			}
		}
		// 200–800 tick 的近似原版延迟。
		entry.entity.SpawnerDelay = 200 + int32(s.nextRandom()%601)
		_ = s.worldFor(entry.dim).SetBlockEntity(entry.x, entry.y, entry.z, entry.entity)
	}
}
