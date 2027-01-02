//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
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
	ironGolemBuildPumpkinName = "minecraft:carved_pumpkin"
	ironGolemBuildLanternName = "minecraft:jack_o_lantern"
	ironGolemBuildBodyName    = "minecraft:iron_block"
	ironGolemBuildScanRadius  = 1 // 以玩家所在区块为中心的扫描半径（区块）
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
	if s == nil || !s.mobsEnabled {
		return
	}
	// 相邻玩家的扫描范围高度重叠。去重信息保存在 rare_scan 缓存条目的
	// visitTick 上（scanRareChunkOnce），不再每帧重建一张区块表：300 人时
	// 旧实现每 tick 约 2700 次 mapassign，是玩家扩展性最差的纯开销之一。
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
			continue
		}
		dim := player.dimensionID()
		w := s.worldFor(dim)
		if w == nil {
			continue
		}
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		for dx := -ironGolemBuildScanRadius; dx <= ironGolemBuildScanRadius; dx++ {
			for dz := -ironGolemBuildScanRadius; dz <= ironGolemBuildScanRadius; dz++ {
				pos := world.ChunkPos{X: centerX + dx, Z: centerZ + dz}
				for _, match := range s.scanRareChunkOnce(rareScanIronGolemPumpkin, dim, pos, isIronGolemBuildPumpkinState) {
					s.tryBuildIronGolem(dim, w, match[0], match[1], match[2])
				}
			}
		}
	}
}

var ironGolemBuildStates = sync.OnceValue(func() struct {
	pumpkin [2]registry.BlockStateRange
	body    uint16
	bodyOK  bool
} {
	var out struct {
		pumpkin [2]registry.BlockStateRange
		body    uint16
		bodyOK  bool
	}
	if def, ok := registry.BlockStateIDs[ironGolemBuildPumpkinName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.pumpkin[0] = r
		}
	}
	if def, ok := registry.BlockStateIDs[ironGolemBuildLanternName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			out.pumpkin[1] = r
		}
	}
	if def, ok := registry.BlockStateIDs[ironGolemBuildBodyName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.Start == r.End {
			out.body = def
			out.bodyOK = true
		}
	}
	return out
})

// isIronGolemBuildPumpkinState 报告方块状态是否为可用于搭建铁傀儡的南瓜。
func isIronGolemBuildPumpkinState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	cache := ironGolemBuildStates()
	for _, r := range cache.pumpkin {
		if r.Name != "" && state >= r.Start && state <= r.End {
			return true
		}
	}
	return false
}

// isIronGolemBuildBodyState 报告方块状态是否为铁块（铁块无属性，只有单一状态）。
func isIronGolemBuildBodyState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	cache := ironGolemBuildStates()
	return cache.bodyOK && state == cache.body
}

// tryBuildIronGolem 检查 (x, y, z) 处的南瓜是否坐落在完整的铁傀儡结构上；
// 成立时清空结构方块并生成铁傀儡，返回是否生成。
//
// 铁傀儡生成在结构最底层铁块的位置（脚底 y-2、中心 x+0.5/z+0.5）：原版在原
// 结构处生成铁傀儡，gmcs 采用同一位置以便复用玩家可见的空间。
func (s *Server) tryBuildIronGolem(dim world.Dimension, w *world.World, x, y, z int) bool {
	if s == nil || w == nil || !isIronGolemBuildPumpkinState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	// 中央立柱：南瓜下方的手臂行中心与腿。
	if !isIronGolemBuildBodyState(w.BlockAtNoLoad(x, y-1, z)) ||
		!isIronGolemBuildBodyState(w.BlockAtNoLoad(x, y-2, z)) {
		return false
	}
	// 手臂行沿 X 或沿 Z 完整（原版 BlockPattern 会尝试 4 个水平朝向）。
	for _, offsets := range r1806IronGolemArms {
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

var r1806IronGolemArms = [2][2][2]int{
	{{-1, 0}, {1, 0}},
	{{0, -1}, {0, 1}},
}

const (
	spawnerSpawnRange        = 4 // 原版 BaseSpawner.spawnRange
	spawnerMaxNearbyEntities = 6 // 原版 BaseSpawner.maxNearbyEntities
)

// canSpawnerSpawn 检查全局生物上限与刷怪笼附近的同类生物数量上限。
func (s *Server) canSpawnerSpawn(dim world.Dimension, x, y, z int, kind mobKind) bool {
	if s == nil || s.config.MaxMobs <= 0 {
		return false
	}
	cx, cy, cz := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	halfExtent := float64(spawnerSpawnRange) + 0.5
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	if len(s.mobs) >= s.config.MaxMobs {
		return false
	}
	nearby := 0
	for _, m := range s.mobs {
		if m == nil || m.Dim != dim || m.Kind != kind {
			continue
		}
		if math.Abs(m.X-cx) <= halfExtent && math.Abs(m.Y-cy) <= halfExtent && math.Abs(m.Z-cz) <= halfExtent {
			nearby++
			if nearby >= spawnerMaxNearbyEntities {
				return false
			}
		}
	}
	return true
}

// currentSpawnerEntity 在写回或生成前重新核验方块实体未被移除或替换。
func currentSpawnerEntity(gameWorld *world.World, entry spawnerEntry) (world.BlockEntity, bool) {
	if gameWorld == nil {
		return world.BlockEntity{}, false
	}
	current, err := gameWorld.BlockEntityAt(entry.x, entry.y, entry.z)
	if err != nil {
		return world.BlockEntity{}, false
	}
	if current.SpawnerEntity == "" || current.TypeID != entry.entity.TypeID || current.SpawnerEntity != entry.entity.SpawnerEntity {
		return world.BlockEntity{}, false
	}
	return current, true
}

// tickSpawners 每 20 tick 推进结构刷怪笼。原版刷怪笼有玩家半径、光照与
// 生成数量限制；gmcs 实现玩家半径、延迟与局部/全局数量上限。
func (s *Server) tickSpawners(players []*session) {
	if s == nil || !s.mobsEnabled || !s.rules.spawnerBlocksWorkEnabled() {
		return
	}
	var worldsBuf [4]*world.World
	worlds := worldsBuf[:0]
	s.worldMu.Lock()
	for _, gameWorld := range s.worlds {
		if gameWorld != nil {
			worlds = append(worlds, gameWorld)
		}
	}
	s.worldMu.Unlock()
	var entriesBuf [16]spawnerEntry
	entries := entriesBuf[:0]
	for _, gameWorld := range worlds {
		gameWorld.ForEachBlockEntity(func(dim world.Dimension, x, y, z int, entity world.BlockEntity) {
			if entity.SpawnerEntity != "" {
				entries = append(entries, spawnerEntry{dim: dim, x: x, y: y, z: z, entity: entity})
			}
		})
	}
	if len(entries) == 0 {
		return
	}
	for _, entry := range entries {
		gameWorld := s.worldFor(entry.dim)
		current, ok := currentSpawnerEntity(gameWorld, entry)
		if !ok {
			continue
		}
		if current.SpawnerDelay > 0 {
			current.SpawnerDelay--
			_ = gameWorld.SetBlockEntity(entry.x, entry.y, entry.z, current)
			continue
		}
		kind, ok := spawnerMobs[current.SpawnerEntity]
		if !ok {
			current.SpawnerDelay = 200
			_ = gameWorld.SetBlockEntity(entry.x, entry.y, entry.z, current)
			continue
		}
		near := false
		ex := float64(entry.x) + 0.5
		ez := float64(entry.z) + 0.5
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != entry.dim ||
				player.gameModeID() == uint8(config.GameModeSpectator) {
				continue
			}
			px, _, pz, _, _ := player.playerPosition()
			if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
				continue
			}
			dx, dz := px-ex, pz-ez
			if dx*dx+dz*dz <= 256 {
				near = true
				break
			}
		}
		if near && entry.y >= world.WorldMinY && entry.y+1 < world.WorldMinY+world.WorldHeight &&
			s.spawnLightAllowed(gameWorld, entry.dim, entry.x, entry.y+1, entry.z, false) &&
			s.canSpawnerSpawn(entry.dim, entry.x, entry.y, entry.z, kind) {
			s.addMob(entry.dim, kind, ex, float64(entry.y), ez)
		}
		// 200–800 tick 的近似原版延迟；写回前重新核验，避免覆盖已破坏/替换的方块实体。
		current, ok = currentSpawnerEntity(gameWorld, entry)
		if !ok {
			continue
		}
		current.SpawnerDelay = 200 + int32(s.nextRandom()%601)
		_ = gameWorld.SetBlockEntity(entry.x, entry.y, entry.z, current)
	}
}
