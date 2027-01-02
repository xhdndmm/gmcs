//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"log/slog"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"gmcs/internal/registry"
	"gmcs/internal/world/vanilla"
)

// VanillaGenerator 用 internal/world/vanilla 的原版算法生成主世界区块。
//
// 并发模型：Router 本身持有可变求值缓存，不能并发使用；这里用 sync.Pool
// 为每个 worker 提供独立的 Router 会话（共享只读的密度函数图与噪声实例）。
// 因此 GenerateChunk 可以被异步预生成 worker 并发调用。
type VanillaGenerator struct {
	dimension Dimension
	base      *vanilla.Router
	pool      sync.Pool
	heights   sync.Map // ChunkPos -> *[256]int（SurfaceY 按区块缓存）
	// genSem 限制同时进行的完整区块生成。一个区块内部还会并行预取
	// 3×3/5×5 基础地形，多个预生成 worker 叠加会瞬间放大内存和 CPU。
	genSem chan struct{}
	warned sync.Map // 未收录方块名（只记录一次，避免刷日志）
}

// NewVanillaGenerator 创建原版算法生成器。数据缺失或解析失败时返回错误；
// 主世界没有其他地形生成器作为回退，调用方应中止启动。
func NewVanillaGenerator(seed int64) (*VanillaGenerator, error) {
	return NewVanillaDimensionGenerator(DimensionOverworld, "minecraft:overworld", seed)
}

// NewVanillaDimensionGenerator 为指定维度创建原版算法生成器。
// settingName 是该维度的 noise_settings 注册名（overworld/nether/end）。
func NewVanillaDimensionGenerator(dimension Dimension, settingName string, seed int64) (*VanillaGenerator, error) {
	data, err := vanilla.Load()
	if err != nil {
		return nil, err
	}
	procs := runtime.GOMAXPROCS(0)
	profile := vanilla.PerformanceProfileForLevel(int(CurrentPerformanceLevel()), procs)
	base, err := vanilla.NewRouterWithPerformance(data, settingName, seed, profile)
	if err != nil {
		return nil, err
	}
	generationConcurrency := tuningForLevel(CurrentPerformanceLevel(), procs).GenerationConcurrency
	generator := &VanillaGenerator{dimension: dimension, base: base, genSem: make(chan struct{}, generationConcurrency)}
	generator.pool.New = func() any { return base.NewSession() }
	return generator, nil
}

// StructureIntersectsChunk 实现 World 的区块级结构包围盒查询：使用池化
// Router 会话，避免与区块生成 session 共享可变缓存。
func (g *VanillaGenerator) StructureIntersectsChunk(structureName string, chunkX, chunkZ int) bool {
	if g == nil || g.base == nil {
		return false
	}
	session := g.pool.Get().(*vanilla.Router)
	defer g.pool.Put(session)
	return session.StructureIntersectsChunk(structureName, chunkX, chunkZ)
}

// StructureContainsAt 实现 world.StructureQuerier：使用池化 Router 会话查询
// 指定结构的片段包围盒，避免与区块生成 session 共享可变缓存。
func (g *VanillaGenerator) StructureContainsAt(structureName string, x, z int) bool {
	if g == nil || g.base == nil {
		return false
	}
	session := g.pool.Get().(*vanilla.Router)
	defer g.pool.Put(session)
	return session.StructureContainsAt(structureName, x, z)
}

// ReleaseCaches 释放生成器在空闲时可丢弃的跨区块缓存。玩家重新加入后
// 生成器仍可正常使用；此方法只清缓存，不改变方块数据。
func (g *VanillaGenerator) ReleaseCaches() {
	if g == nil {
		return
	}
	g.heights.Range(func(key, _ any) bool {
		g.heights.Delete(key)
		return true
	})
	if g.base != nil {
		g.base.ClearCaches()
	}
}

// SetStructureCacheDir 配置结构 start 的磁盘缓存目录。目录中的文件是 gmcs
// 自有 JSON 缓存，不是 Anvil 区块；空字符串关闭持久化。
func (g *VanillaGenerator) SetStructureCacheDir(dir string) {
	if g == nil || g.base == nil {
		return
	}
	g.base.SetStructureCacheDir(dir)
}

var (
	vanillaStateMu   sync.Mutex
	vanillaStateSnap atomic.Pointer[[]int32]
)

func resolveVanillaBlockID(id uint16, warned *sync.Map) (uint16, []int32) {
	idx := int(id)
	if ptr := vanillaStateSnap.Load(); ptr != nil {
		snap := *ptr
		if idx < len(snap) {
			if cached := snap[idx]; cached >= 0 {
				return uint16(cached), snap
			} else if cached == -2 {
				return 0, snap
			}
		}
	}
	block := vanilla.SurfaceBlockByID(id)
	state, ok := SurfaceBlockState(block)
	if !ok {
		if _, logged := warned.LoadOrStore(block.Name, struct{}{}); !logged {
			slog.Warn("原版地形包含未收录的方块，已按空气处理", "block", block.Name)
		}
	}
	vanillaStateMu.Lock()
	var old []int32
	if ptr := vanillaStateSnap.Load(); ptr != nil {
		old = *ptr
	}
	newLen := len(old)
	if idx >= newLen {
		newLen = len(old) * 2
		if newLen <= idx {
			newLen = idx + 64
		}
	}
	grown := make([]int32, newLen)
	copy(grown, old)
	for i := len(old); i < newLen; i++ {
		grown[i] = -1
	}
	if ok {
		grown[idx] = int32(state)
	} else {
		grown[idx] = -2
	}
	vanillaStateSnap.Store(&grown)
	vanillaStateMu.Unlock()
	if !ok {
		return 0, grown
	}
	return state, grown
}

// GenerateChunk 实现 Generator。
func (g *VanillaGenerator) GenerateChunk(x, z int) *Chunk {
	if g == nil {
		return FlatGenerator{}.GenerateChunk(x, z)
	}
	g.genSem <- struct{}{}
	defer func() { <-g.genSem }()
	session := g.pool.Get().(*vanilla.Router)
	defer func() {
		// 保留 structureTerrain/biomeSetCache 等有界缓存：同一 worker 连续生成
		// 相邻区块时可复用结构高度图与群系集合。缓存都在 ReleaseCaches /
		// ClearCaches 中清理，内存增长有明确上限。
		g.pool.Put(session)
	}()
	generated, err := session.GenerateChunk(x, z)
	if err != nil {
		// 运行期生成失败属于数据/实现错误。这里不伪装成成功区块：
		// 记录错误并生成一个平坦的应急区块，避免单个区块拖垮整个服务。
		// 正常数据不应走到这里；测试会覆盖初始化与生成路径。
		slog.Error("原版区块生成失败，返回平坦应急区块", "chunk_x", x, "chunk_z", z, "err", err)
		return FlatGenerator{}.GenerateChunk(x, z)
	}
	chunk := NewChunkDim(x, z, g.dimension)
	minX := x * SectionSize
	minZ := z * SectionSize
	// 原子读不可变快照：热路径零锁零竞态、按 uint16 下标直取方块状态 ID。
	var stateSnap []int32
	if ptr := vanillaStateSnap.Load(); ptr != nil {
		stateSnap = *ptr
	}
	generated.ForEachNonAirID(func(blockX, blockY, blockZ int, id uint16) {
		if int(id) < len(stateSnap) {
			if cached := stateSnap[id]; cached >= 0 {
				chunk.setBlockStateDirect(blockX&15, blockY, blockZ&15, uint16(cached))
				return
			} else if cached == -2 {
				return
			}
		}
		var state uint16
		state, stateSnap = resolveVanillaBlockID(id, &g.warned)
		chunk.setBlockStateDirect(blockX&15, blockY, blockZ&15, state)
	})
	generated.ForEachBlockEntity(func(blockX, blockY, blockZ int, entity vanilla.GeneratedBlockEntity) {
		blockEntity, ok := BlockEntityFromVanilla(entity)
		if !ok {
			return
		}
		chunk.SetBlockEntity(blockX&15, blockY, blockZ&15, blockEntity)
	})
	var pending []PendingEntity
	generated.ForEachEntity(func(entity vanilla.GeneratedEntity) {
		pending = append(pending, PendingEntity{
			Type:   entity.Type,
			X:      entity.Pos[0],
			Y:      entity.Pos[1],
			Z:      entity.Pos[2],
			Item:   entity.Item,
			Facing: entity.Facing,
			NBT:    entity.NBT,
		})
	})
	if len(pending) > 0 {
		chunk.SetGeneratedEntities(pending)
	}
	chunk.SetBiomeGrid(g.biomeGrid(session, minX, minZ))
	// 生成结果已完整复制进世界区块；把 GenerateChunk 独占的方块数组归还
	// 复用池。每个区块的 SurfaceBlock 数组约 2.36 MiB，不归还时每人跑图都
	// 会新增一份垃圾，是 GC 与内存峰值的主要来源之一。
	generated.Release()
	return chunk
}

// biomeGrid 生成 gmcs 区块使用的 4×4 群系网格。
// 原版 Biomes 是 4×4×4；gmcs 的区块存储只保留地表格网，这里按 y=64 采样
// 地表格网。
func (g *VanillaGenerator) biomeGrid(session *vanilla.Router, minX, minZ int) [16]uint16 {
	var grid [16]uint16
	source, err := session.Biomes()
	if err != nil {
		for i := range grid {
			grid[i] = BiomePlains
		}
		slog.Error("原版群系源初始化失败，区块使用平原群系", "err", err)
		return grid
	}
	source.ResetCache()
	var (
		cacheNames [4]string
		cacheIDs   [4]uint16
		cacheLen   int
	)
	for gridZ := 0; gridZ < 4; gridZ++ {
		for gridX := 0; gridX < 4; gridX++ {
			name := source.BiomeAtBlock(minX+gridX*4+2, 64, minZ+gridZ*4+2)
			found := false
			for i := 0; i < cacheLen; i++ {
				if cacheNames[i] == name {
					grid[gridZ*4+gridX] = cacheIDs[i]
					found = true
					break
				}
			}
			if found {
				continue
			}
			id := uint16(BiomePlains)
			if resolved, ok := registry.SyncEntryID("minecraft:worldgen/biome", name); ok {
				id = uint16(resolved)
			}
			if cacheLen < len(cacheNames) {
				cacheNames[cacheLen] = name
				cacheIDs[cacheLen] = id
				cacheLen++
			} else {
				cacheNames[0] = name
				cacheIDs[0] = id
			}
			grid[gridZ*4+gridX] = id
		}
	}
	return grid
}

// SurfaceBlockState 把原版生成结果的注册名/属性映射为 gmcs 的方块状态 ID。
func generatedInts(value any) ([]int, bool) {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return nil, false
	}
	result := make([]int, 0, len(list))
	for _, entry := range list {
		switch number := entry.(type) {
		case int32:
			result = append(result, int(number))
		case int64:
			result = append(result, int(number))
		case int:
			result = append(result, number)
		case float64:
			if math.IsNaN(number) || math.IsInf(number, 0) {
				return nil, false
			}
			result = append(result, int(number))
		default:
			return nil, false
		}
	}
	return result, true
}

func SurfaceBlockState(block vanilla.SurfaceBlock) (uint16, bool) {
	if len(block.Properties) != 0 {
		if id, ok := registry.BlockStateWithProps(block.Name, block.Properties); ok {
			return id, true
		}
	}
	if id, err := registry.BlockStateID(block.Name); err == nil {
		return id, true
	}
	return 0, false
}

// SpawnHint 是 world.FindSpawn 的可选廉价提示：用群系源跳过海洋/河流，
// 避免为每个出生点候选列生成完整区块。原版出生点搜索不会在海洋中心落地。
func (g *VanillaGenerator) SpawnHint(x, z int) bool {
	if g == nil || g.dimension != DimensionOverworld {
		return true
	}
	session := g.pool.Get().(*vanilla.Router)
	defer g.pool.Put(session)
	source, err := session.Biomes()
	if err != nil {
		return true // 群系不可用时交给完整区块判定
	}
	name := source.BiomeAtBlock(x, 64, z)
	return !strings.Contains(name, "ocean") && !strings.Contains(name, "river")
}

// SurfaceY 实现 Generator。原版生成器没有独立的纯函数高度图，
// 这里按区块生成一次并缓存每列最高固体方块，供出生点搜索使用。
func (g *VanillaGenerator) SurfaceY(x, z int) int {
	if g == nil {
		return FlatGroundLevel
	}
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	value, ok := g.heights.Load(pos)
	if !ok {
		heights := new([256]int)
		for i := range heights {
			heights[i] = g.dimension.MinY() - 1
		}
		chunk := g.GenerateChunk(pos.X, pos.Z)
		chunk.mu.Lock()
		for localZ := 0; localZ < SectionSize; localZ++ {
			for localX := 0; localX < SectionSize; localX++ {
				if column := chunk.columnLocked(localX, localZ); column.HasSolid {
					heights[localZ*SectionSize+localX] = column.SolidY
				}
			}
		}
		chunk.mu.Unlock()
		value, _ = g.heights.LoadOrStore(pos, heights)
	}
	heights := value.(*[256]int)
	return heights[(z&15)*SectionSize+(x&15)]
}

// Dimension 实现 Generator。
func (g *VanillaGenerator) Dimension() Dimension {
	if g == nil {
		return DimensionOverworld
	}
	return g.dimension
}
