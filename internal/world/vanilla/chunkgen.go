//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"math"
	"sync"
)

// GeneratedChunk 是按原版算法生成出来的区块：每个方块保存注册名与方块状态属性。
//
// 它只是"生成结果"，不是服务器的区块存储格式；接线层负责把它转换成
// internal/world 需要的方块 id。
var generatedBlockPool sync.Pool

type GeneratedChunk struct {
	ChunkX int
	ChunkZ int
	MinX   int
	MinZ   int
	MinY   int
	Height int

	blocks  []uint16
	heights [256]int
	// baseHeights 是 NOISE 阶段（密度+含水层+Beardifier，尚未应用地表规则/
	// 雕刻器）的 WORLD_SURFACE_WG 高度快照；terrain_matching 结构模板用它在
	// 放置时投影到地形。
	baseHeights   [256]int
	oceanHeights  [256]int
	blockEntities map[[3]int]GeneratedBlockEntity
	entities      []GeneratedEntity
	// Indices marked during noise and carving, in postprocessing order.
	// The list is immutable after base generation and shared with its snapshot.
	terrainFluids []uint32
	// capture 非 nil 时按执行顺序记录 SetBlock 调用（包括越界写入），
	// 用于跨区块地物的 region 级结果缓存。使用有序切片而不是 map：
	// 地物写入通常有大量连续/重复坐标，map 的每项键值开销和扩容抖动
	// 会让区块生成的分配量成倍增加；重放时后写覆盖先写即可保持最终方块。
	capture                *[]featureWrite
	captureCompact         *[]compactFeatureWrite
	captureEntities        map[[3]int]GeneratedBlockEntity
	captureClearedEntities map[[3]int]struct{}
	// captureOutside 只记录越界写入，用于跨区块地物缓存；区块自身写入不需要
	// 在邻域重放。
	captureOutside bool
	// featuresApplied 标记该区块是否已经执行过地物；基础地形缓存不能
	// 保存执行过地物的区块。
	featuresApplied bool
	// bearded 标记基础地形叠加过 Beardifier（结构对密度阶段的偏移）。
	// 这种地形只对生成它的区块有效，不能作为 plain 快照供其它区块复用。
	bearded bool
}

// GeneratedEntity 是结构模板/标记方块在生成阶段产生的实体。
// 目前用于末地城船上的物品展示框和哨兵潜影贝。
type GeneratedEntity struct {
	Type   string
	Pos    [3]float64
	Item   string
	Facing string
	// NBT 是模板携带的完整实体 SNBT（不含 id/pos），供服务器 /summon 路径应用。
	NBT string
}

// cloneTerrain 复制基础地形方块与高度图，不复制地物/方块实体。
// 用于把即将被地物修改的区块的快照放入 baseChunkCache。
func (c *GeneratedChunk) cloneTerrain() *GeneratedChunk {
	if c == nil {
		return nil
	}
	blocks := acquireGeneratedBlocksRaw(len(c.blocks))
	copy(blocks, c.blocks)
	return &GeneratedChunk{
		ChunkX:        c.ChunkX,
		ChunkZ:        c.ChunkZ,
		MinX:          c.MinX,
		MinZ:          c.MinZ,
		MinY:          c.MinY,
		Height:        c.Height,
		blocks:        blocks,
		heights:       c.heights,
		baseHeights:   c.baseHeights,
		oceanHeights:  c.oceanHeights,
		terrainFluids: c.terrainFluids,
		bearded:       c.bearded,
	}
}

// ForEachEntity 遍历生成阶段产生的实体。
func (c *GeneratedChunk) ForEachEntity(fn func(entity GeneratedEntity)) {
	if c == nil || fn == nil {
		return
	}
	for _, entity := range c.entities {
		fn(entity)
	}
}

// AddEntity 追加一个生成阶段实体。
func (c *GeneratedChunk) AddEntity(entity GeneratedEntity) {
	if c == nil {
		return
	}
	c.entities = append(c.entities, entity)
}

// NewGeneratedChunk 创建一个全空气的区块。
func NewGeneratedChunk(chunkX, chunkZ, minY, height int) *GeneratedChunk {
	const chunkArea = 16 * 16
	if height <= 0 || height > math.MaxInt/chunkArea {
		panic(fmt.Sprintf("invalid chunk height: %d", height))
	}
	blockCount := height * chunkArea
	chunk := &GeneratedChunk{
		ChunkX: chunkX,
		ChunkZ: chunkZ,
		MinX:   chunkX * 16,
		MinZ:   chunkZ * 16,
		MinY:   minY,
		Height: height,
		blocks: acquireGeneratedBlocks(blockCount),
	}
	for i := range chunk.heights {
		chunk.heights[i] = minY - 1
		chunk.baseHeights[i] = minY - 1
		chunk.oceanHeights[i] = minY - 1
	}
	return chunk
}

// acquireGeneratedBlocksRaw 从复用池取一个长度为 blockCount 的 uint16 切片（未清零，
// 供 materialize 等会整块覆盖的调用方使用）。
func acquireGeneratedBlocksRaw(blockCount int) []uint16 {
	if value := generatedBlockPool.Get(); value != nil {
		blocks := value.([]uint16)
		if cap(blocks) >= blockCount {
			return blocks[:blockCount]
		}
	}
	return make([]uint16, blockCount)
}

// acquireGeneratedBlocks 返回全零（blockIDAir == 0）的 uint16 方块数组。
func acquireGeneratedBlocks(blockCount int) []uint16 {
	if value := generatedBlockPool.Get(); value != nil {
		blocks := value.([]uint16)
		if cap(blocks) >= blockCount {
			blocks = blocks[:blockCount]
			clear(blocks)
			return blocks
		}
	}
	return make([]uint16, blockCount)
}

// Release 释放区块的方块数组并归还复用池。只应由不再持有该区块的调用方
// 执行（命令放置等一次性快照使用）。
func (c *GeneratedChunk) Release() {
	releaseGeneratedChunkBlocks(c)
}

func releaseGeneratedChunkBlocks(chunk *GeneratedChunk) {
	if chunk == nil {
		return
	}
	releaseGeneratedBlocks(chunk.blocks, chunk.Height*16*16)
	chunk.blocks = nil
}

func releaseGeneratedBlocks(blocks []uint16, blockCount int) {
	if blocks == nil || cap(blocks) < blockCount {
		return
	}
	generatedBlockPool.Put(blocks[:blockCount])
}

func (c *GeneratedChunk) index(x, y, z int) int {
	return ((y - c.MinY) * 16 * 16) + ((z - c.MinZ) * 16) + (x - c.MinX)
}

// InRange 报告坐标是否落在该区块内。
func (c *GeneratedChunk) InRange(x, y, z int) bool {
	return c != nil && x >= c.MinX && x < c.MinX+16 &&
		z >= c.MinZ && z < c.MinZ+16 &&
		y >= c.MinY && y < c.MinY+c.Height
}

// BlockAt 返回方块；越界返回空气（与原版 getBlockState 对区块外的处理一致）。
func (c *GeneratedChunk) BlockAt(x, y, z int) SurfaceBlock {
	if !c.InRange(x, y, z) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	idx := c.index(x, y, z)
	if idx < 0 || idx >= len(c.blocks) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	return SurfaceBlockByID(c.blocks[idx])
}

// BlockIDAt 返回驻留方块 ID；越界返回 blockIDAir。
func (c *GeneratedChunk) BlockIDAt(x, y, z int) uint16 {
	if !c.InRange(x, y, z) {
		return blockIDAir
	}
	idx := c.index(x, y, z)
	if idx < 0 || idx >= len(c.blocks) {
		return blockIDAir
	}
	return c.blocks[idx]
}

// SetBlockID 以驻留方块 ID 写入方块，跳过热路径上的 internBlock 查找。
func (c *GeneratedChunk) SetBlockID(x, y, z int, id uint16) {
	if c == nil {
		return
	}
	inRange := c.InRange(x, y, z)
	if c.capture != nil && (!c.captureOutside || !inRange) {
		*c.capture = append(*c.capture, featureWrite{x: x, y: y, z: z, block: SurfaceBlockByID(id)})
	}
	if !inRange && c.captureCompact == nil {
		return
	}
	if c.captureCompact != nil && (!c.captureOutside || !inRange) {
		*c.captureCompact = append(*c.captureCompact, compactFeatureWrite{
			x: int32(x), y: int32(y), z: int32(z), blockID: id,
		})
	}
	if !inRange {
		return
	}
	c.setBlockIDInRange(x, y, z, id)
}

// SetBlock 写入方块并同步高度图（WORLD_SURFACE_WG：最高非空气方块）。
func (c *GeneratedChunk) SetBlock(x, y, z int, block SurfaceBlock) {
	if c == nil {
		return
	}
	inRange := c.InRange(x, y, z)
	if c.capture != nil && (!c.captureOutside || !inRange) {
		*c.capture = append(*c.capture, featureWrite{x: x, y: y, z: z, block: block})
	}
	if !inRange && c.captureCompact == nil {
		return
	}
	id := internBlock(block)
	if c.captureCompact != nil && (!c.captureOutside || !inRange) {
		*c.captureCompact = append(*c.captureCompact, compactFeatureWrite{
			x: int32(x), y: int32(y), z: int32(z), blockID: id,
		})
	}
	if !inRange {
		return
	}
	c.setBlockIDInRange(x, y, z, id)
}

func (c *GeneratedChunk) setBlockIDInRange(x, y, z int, id uint16) {
	idx := c.index(x, y, z)
	if idx < 0 || idx >= len(c.blocks) {
		return
	}
	c.blocks[idx] = id
	snap := blockInternSnap.Load()
	var entry internedBlock
	if snap != nil && int(id) < len(snap.entries) {
		entry = snap.entries[id]
	} else {
		entry = blockEntryByID(id)
	}
	slot := (z-c.MinZ)*16 + (x - c.MinX)
	// WORLD_SURFACE_WG：任何非空气方块。
	if !entry.isAir {
		if y > c.heights[slot] {
			c.heights[slot] = y
		}
	} else if y == c.heights[slot] {
		top := c.MinY - 1
		step := 256
		pos := idx - step
		for candidate := y - 1; candidate >= c.MinY; candidate-- {
			if !snap.entries[c.blocks[pos]].isAir {
				top = candidate
				break
			}
			pos -= step
		}
		c.heights[slot] = top
	}
	// OCEAN_FLOOR_WG：blocksMotion 谓词（官方 Heightmap.Types.OCEAN_FLOOR_WG）。
	if entry.oceanFloor {
		if y > c.oceanHeights[slot] {
			c.oceanHeights[slot] = y
		}
	} else if y == c.oceanHeights[slot] {
		top := c.MinY - 1
		step := 256
		pos := idx - step
		for candidate := y - 1; candidate >= c.MinY; candidate-- {
			upper := snap.entries[c.blocks[pos]]
			if upper.oceanFloor {
				top = candidate
				break
			}
			pos -= step
		}
		c.oceanHeights[slot] = top
	}
}

// HeightAt 返回该列最高非空气方块的 y（全空气时为 MinY-1）。
// SurfaceHeights 返回 WORLD_SURFACE_WG 高度数组（只读）。
func (c *GeneratedChunk) SurfaceHeights() *[256]int {
	if c == nil {
		return nil
	}
	return &c.heights
}

// OceanFloorHeights 返回 OCEAN_FLOOR_WG 高度数组（只读）。
func (c *GeneratedChunk) OceanFloorHeights() *[256]int {
	if c == nil {
		return nil
	}
	return &c.oceanHeights
}

// OceanFloorHeight 返回该列 OCEAN_FLOOR_WG 高度（非空气且非流体）。
func (c *GeneratedChunk) OceanFloorHeight(x, z int) int {
	if c == nil || x < c.MinX || x >= c.MinX+16 || z < c.MinZ || z >= c.MinZ+16 {
		if c == nil {
			return 0
		}
		return c.MinY - 1
	}
	return c.oceanHeights[(z-c.MinZ)*16+(x-c.MinX)]
}

func (c *GeneratedChunk) HeightAt(x, z int) int {
	if c == nil {
		return 0
	}
	if x < c.MinX || x >= c.MinX+16 || z < c.MinZ || z >= c.MinZ+16 {
		return c.MinY - 1
	}
	return c.heights[(z-c.MinZ)*16+(x-c.MinX)]
}

// ForEachBlock 按 y→z→x 顺序遍历区块内全部方块。
func (c *GeneratedChunk) ForEachBlock(fn func(x, y, z int, block SurfaceBlock)) {
	if c == nil || fn == nil || c.Height <= 0 || len(c.blocks) < c.Height*256 {
		return
	}
	snap := blockInternSnap.Load()
	if snap == nil || len(snap.entries) == 0 {
		return
	}
	idx := 0
	for y := c.MinY; y < c.MinY+c.Height; y++ {
		for z := c.MinZ; z < c.MinZ+16; z++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				id := c.blocks[idx]
				idx++
				if int(id) >= len(snap.entries) {
					fn(x, y, z, snap.entries[blockIDAir].block)
					continue
				}
				fn(x, y, z, snap.entries[id].block)
			}
		}
	}
}

// ForEachNonAir 按 y→z→x 顺序遍历非空气方块。接线层用它在写入区块时跳过
// 大量空气，避免每个空气方块都查一次注册表并写一次存储。
func (c *GeneratedChunk) ForEachNonAir(fn func(x, y, z int, block SurfaceBlock)) {
	if c == nil || fn == nil || c.Height <= 0 || len(c.blocks) < c.Height*256 {
		return
	}
	snap := blockInternSnap.Load()
	if snap == nil || len(snap.entries) == 0 {
		return
	}
	idx := 0
	for y := c.MinY; y < c.MinY+c.Height; y++ {
		for z := c.MinZ; z < c.MinZ+16; z++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				id := c.blocks[idx]
				idx++
				if id == blockIDAir || int(id) >= len(snap.entries) {
					continue
				}
				entry := snap.entries[id]
				if entry.isAir {
					continue
				}
				fn(x, y, z, entry.block)
			}
		}
	}
}

// ForEachNonAirID 按 y→z→x 顺序遍历非空气方块的内部 uint16 ID，供接线层做
// O(1) 的 ID→方块状态缓存，避免每方块查询注册表。
func (c *GeneratedChunk) ForEachNonAirID(fn func(x, y, z int, id uint16)) {
	if c == nil || fn == nil || c.Height <= 0 || len(c.blocks) < c.Height*256 {
		return
	}
	snap := blockInternSnap.Load()
	if snap == nil || len(snap.entries) == 0 {
		return
	}
	idx := 0
	for y := c.MinY; y < c.MinY+c.Height; y++ {
		for z := c.MinZ; z < c.MinZ+16; z++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				id := c.blocks[idx]
				idx++
				if id == blockIDAir || int(id) >= len(snap.entries) {
					continue
				}
				if snap.entries[id].isAir {
					continue
				}
				fn(x, y, z, id)
			}
		}
	}
}

// RecalculateHeights 按当前方块重新计算高度图。
func (c *GeneratedChunk) RecalculateHeights() {
	if c == nil || c.Height <= 0 || len(c.blocks) < c.Height*256 {
		return
	}
	snap := blockInternSnap.Load()
	if snap == nil || len(snap.entries) == 0 {
		return
	}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			top := c.MinY - 1
			oceanTop := c.MinY - 1
			pos := ((c.Height-1)*16+z)*16 + x
			for y := c.MinY + c.Height - 1; y >= c.MinY; y-- {
				id := c.blocks[pos]
				pos -= 256
				if id == blockIDAir || int(id) >= len(snap.entries) {
					continue
				}
				entry := snap.entries[id]
				if !entry.isAir {
					if top < c.MinY {
						top = y
					}
					if entry.oceanFloor {
						oceanTop = y
						break
					}
				}
			}
			c.heights[z*16+x] = top
			c.oceanHeights[z*16+x] = oceanTop
		}
	}
}

// GenerateChunk 生成地形并完成装饰和液体后处理。
func (r *Router) GenerateChunk(chunkX, chunkZ int) (*GeneratedChunk, error) {
	if r == nil {
		return nil, fmt.Errorf("路由器未初始化")
	}
	return r.generateChunkInternal(chunkX, chunkZ, true)
}

func (r *Router) generateBaseChunk(chunkX, chunkZ int) (*GeneratedChunk, *BiomeSource, error) {
	if r.structuresEnabled && r.beardEnabled {
		biomes, err := r.Biomes()
		if err != nil {
			return nil, nil, err
		}
		if beard := r.beardifierForCoords(chunkX, chunkZ, biomes); beard != nil {
			return r.generateBaseChunkWithBeard(chunkX, chunkZ, beard)
		}
	}
	return r.generateBaseChunkWithBeard(chunkX, chunkZ, nil)
}

// materializeCachedBase 返回该位置已有基础地形快照的可修改副本；没有可复用
// 快照时返回 nil，调用方需要自行生成。
//
// 3×3 邻域地物会为 5×5 窗口里的每个区块生成基础地形快照，中心区块自己的
// 快照也包含在其中（它的地物结果被邻域合并时用过）。中心区块随后生成时
// 直接展开这份快照即可，不必把密度/含水层/表面规则/雕刻器再跑一遍。
// 只能复用 plain 快照：带 Beardifier 的地形只对生成它的区块有效。
func (r *Router) materializeCachedBase(chunkX, chunkZ int) *GeneratedChunk {
	if r.baseChunkCache == nil {
		return nil
	}
	snapshot := r.baseChunkCache.getPlainCompact(chunkCoord{x: chunkX, z: chunkZ})
	if snapshot == nil {
		return nil
	}
	return snapshot.materialize()
}

// generateBaseChunkWithBeard 与 generateBaseChunk 相同，但在密度阶段叠加
// Beardifier 偏移。结构运行时在算出结构片段后调用它重新生成一次基础地形。
func (r *Router) generateBaseChunkWithBeard(chunkX, chunkZ int, beard *Beardifier) (*GeneratedChunk, *BiomeSource, error) {
	setting := r.setting
	// 区块按 dimension_type.height 建块（下界/末地 256），但下面的密度、
	// 表面规则、雕刻与基岩顶仍只处理 noise_settings.height（0..127）。
	// 末地城等结构可以写到 y>=128，若按噪声高度建块会被 SetBlock 静默裁掉。
	chunkHeight := r.chunkHeight
	if chunkHeight <= 0 {
		// 手工构造的 Router（测试/命令调试）没有维度高度，回退到噪声高度。
		chunkHeight = setting.Height
	}
	chunk := NewGeneratedChunk(chunkX, chunkZ, setting.MinY, chunkHeight)
	// 记录 Beardifier 是否参与密度阶段：带 Beardifier 的地形只属于这个
	// 区块，不能当作 plain 基础地形快照复用。
	chunk.bearded = beard != nil
	sampler := r.NewChunkSampler(chunkX, chunkZ)
	sampler.SetBeard(beard)
	aquifer := sampler.Aquifer()

	stoneID := internBlock(SurfaceBlock{Name: qualify(setting.DefaultBlock)})
	waterID := blockIDWaterLevel0
	lavaID := blockIDLava

	if !r.fillBaseChunkCells(chunk, sampler, aquifer, beard, stoneID, waterID, lavaID) {
		for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
			rowBase := (y - setting.MinY) * 256
			for lz := 0; lz < 16; lz++ {
				z := chunk.MinZ + lz
				for lx := 0; lx < 16; lx++ {
					x := chunk.MinX + lx
					density := sampler.Density(x, y, z)
					kind, defaultBlock := aquifer.ComputeSubstance(x, y, z, density)
					colSlot := lz*16 + lx
					switch {
					case defaultBlock:
						id := stoneID
						if setting.OreVeinsEnabled && y >= -60 && y <= 50 {
							if veinID, ok := r.oreVeinIDAt(sampler, x, y, z); ok {
								id = veinID
							}
						}
						chunk.blocks[rowBase+colSlot] = id
						chunk.heights[colSlot] = y
						chunk.oceanHeights[colSlot] = y
					case kind == fluidWater:
						chunk.blocks[rowBase+colSlot] = waterID
						chunk.heights[colSlot] = y
					case kind == fluidLava:
						chunk.blocks[rowBase+colSlot] = lavaID
						chunk.heights[colSlot] = y
					}
					if kind != fluidAir && aquifer.ShouldScheduleFluidUpdate() {
						chunk.markTerrainFluid(x, y, z)
					}
				}
			}
		}
	}

	// 保留 NOISE 阶段的高度图（含水层流体，尚未应用地表规则/雕刻器）。
	chunk.baseHeights = chunk.heights
	biomes, err := r.Biomes()
	if err != nil {
		return nil, nil, err
	}
	// 原版 ChunkStatus 顺序为 NOISE → SURFACE → CARVERS：
	// 表面规则先于雕刻器执行，雕刻出的洞穴/峡谷不会被重新铺上草/沙/水。
	system, err := r.sharedSurfaceSystem()
	if err != nil {
		return nil, nil, err
	}
	if system != nil {
		system.buildSurfaceWithPreliminary(chunk, biomes, sampler.Aquifer().preliminarySurfaceLevel)
	}
	if err := r.carveChunk(chunk, sampler, biomes); err != nil {
		return nil, nil, err
	}
	chunk.orderTerrainFluids(setting.CellWidth)
	if setting.Name == "minecraft:nether" {
		// 原版下界基岩顶位于噪声设置高度范围的最高一层（y=127）。
		// 表面规则在部分列会留下净岩，这里按维度边界补齐；不改变 y<127 的洞穴。
		roof := setting.MinY + setting.Height - 1
		bedrockID := internBlock(SurfaceBlock{Name: "minecraft:bedrock"})
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				chunk.SetBlockID(x, roof, z, bedrockID)
			}
		}
	}
	return chunk, biomes, nil
}

// generateChunkInternal 生成基础地形/雕刻器后，按 region 缓存应用 3×3
// 邻域地物写入，再放置当前区块结构。
func (r *Router) generateChunkInternal(chunkX, chunkZ int, withStructures bool) (*GeneratedChunk, error) {
	var chunk *GeneratedChunk
	var biomes *BiomeSource
	prepared := false
	if r.biomeFeaturesEnabled && r.features != nil && r.featureCache != nil {
		chunk = r.featureCache.takePrepared(chunkCoord{x: chunkX, z: chunkZ})
		if chunk != nil {
			prepared = true
			var err error
			biomes, err = r.Biomes()
			if err != nil {
				return nil, err
			}
		}
	}
	if chunk == nil {
		if snapshot := r.materializeCachedBase(chunkX, chunkZ); snapshot != nil {
			// 邻域地物读取已经生成过这个位置的基础地形；展开复用，避免
			// 重新运行密度/含水层/表面规则/雕刻器。
			chunk = snapshot
			var err error
			if biomes, err = r.Biomes(); err != nil {
				return nil, err
			}
		} else {
			var err error
			chunk, biomes, err = r.generateBaseChunk(chunkX, chunkZ)
			if err != nil {
				return nil, err
			}
		}
	}
	beardApplied := chunk.bearded
	if withStructures && r.beardEnabled && !beardApplied {
		if beard := r.BeardifierForChunk(chunk, biomes); beard != nil {
			if prepared {
				// 邻域地物缓存复用会使区块跳过 Beardifier；结构对密度阶段
				// 的偏移必须在放置结构与最终地物写入前生效，因此退回复用，
				// 用带 Beardifier 的基础地形重新生成。
				prepared = false
				if chunk.blocks != nil {
					releaseGeneratedBlocks(chunk.blocks, chunk.Height*16*16)
				}
				chunk = nil
			}
			var err error
			chunk, biomes, err = r.generateBaseChunkWithBeard(chunkX, chunkZ, beard)
			if err != nil {
				return nil, err
			}
			beardApplied = true
		}
	}
	if r.biomeFeaturesEnabled && r.features != nil {
		// 5×5 基础地形预取与 3×3 邻域地物由同一个 region worker 池执行；
		// surface_structures (step 4) 在 applyFeaturesWithPrior 内交错放置，
		// 使 step 9 树木与 step 10 顶层积雪感知地表结构；地下结构 (step 3/5)
		// 在邻域地物合并后放置，避免邻区 step 6 矿石覆盖要塞/矿井方块。
		r.applyRegionFeatures(chunk, biomes, prepared)
		if withStructures {
			r.applyStructuresExceptInlineSurface(chunk, biomes, beardApplied)
		}
	} else if withStructures {
		r.applyStructures(chunk, biomes, beardApplied)
	}
	r.postProcessTerrainFluids(chunk)
	return chunk, nil
}

// oreVeinIDs holds pre-interned block IDs for OreVeinifier outputs to avoid
// string-keyed internBlock lookups inside the chunk generation hot loop.
var oreVeinIDs struct {
	once                                                           sync.Once
	copperOre, rawCopper, granite, deepslateIronOre, rawIron, tuff uint16
}

func initOreVeinIDs() {
	oreVeinIDs.once.Do(func() {
		oreVeinIDs.copperOre = internBlock(SurfaceBlock{Name: "minecraft:copper_ore"})
		oreVeinIDs.rawCopper = internBlock(SurfaceBlock{Name: "minecraft:raw_copper_block"})
		oreVeinIDs.granite = internBlock(SurfaceBlock{Name: "minecraft:granite"})
		oreVeinIDs.deepslateIronOre = internBlock(SurfaceBlock{Name: "minecraft:deepslate_iron_ore"})
		oreVeinIDs.rawIron = internBlock(SurfaceBlock{Name: "minecraft:raw_iron_block"})
		oreVeinIDs.tuff = internBlock(SurfaceBlock{Name: "minecraft:tuff"})
	})
}

// oreVeinIDAt 复刻 1.21.11 OreVeinifier，直接返回驻留方块 ID。
// 铜脉 y∈[0,50]、铁脉 y∈[-60,-8]；toggle>0 选铜，否则选铁。
func (r *Router) oreVeinIDAt(sampler *ChunkSampler, x, y, z int) (uint16, bool) {
	// 铜脉 [0,50]、铁脉 [-60,-8]；高度落在这两个区间外（含 [-7,-1] 间隙）时不可能产生矿脉，
	// 提前返回避免白算 vein_toggle 密度函数。
	if y < -60 || y > 50 || (y > -8 && y < 0) {
		return 0, false
	}
	var toggle float64
	if r.veinToggleNode != nil {
		toggle = sampler.evaluator.Evaluate(r.veinToggleNode, Context{X: x, Y: y, Z: z})
	} else {
		toggle = sampler.Field("vein_toggle", x, y, z)
	}
	veininess := math.Abs(toggle)
	var minimum, maximum int
	var oreID, rawID, shellID uint16
	if toggle > 0 {
		minimum, maximum = 0, 50
		initOreVeinIDs()
		oreID, rawID, shellID = oreVeinIDs.copperOre, oreVeinIDs.rawCopper, oreVeinIDs.granite
	} else {
		minimum, maximum = -60, -8
		initOreVeinIDs()
		oreID, rawID, shellID = oreVeinIDs.deepslateIronOre, oreVeinIDs.rawIron, oreVeinIDs.tuff
	}
	if y < minimum || y > maximum {
		return 0, false
	}
	distanceToEdge := min(maximum-y, y-minimum)
	edgeFactor := clampedMap(float64(distanceToEdge), 0, 20, -0.2, 0)
	if veininess+edgeFactor < 0.4 {
		return 0, false
	}
	var legacyRng *legacyRandom
	var xoroRng *Xoroshiro
	var r1 float32
	if r.registry.legacy {
		legacyRng = r.legacyOreFactory.At(x, y, z)
		r1 = legacyRng.nextFloat()
	} else {
		xoroRng = r.oreFactory.At(x, y, z)
		r1 = xoroRng.NextFloat()
	}
	if r1 > 0.7 {
		return 0, false
	}
	var ridged float64
	if r.veinRidgedNode != nil {
		ridged = sampler.evaluator.Evaluate(r.veinRidgedNode, Context{X: x, Y: y, Z: z})
	} else {
		ridged = sampler.Field("vein_ridged", x, y, z)
	}
	if ridged >= 0 {
		return 0, false
	}
	threshold := clampedMap(veininess, 0.4, 0.6, 0.1, 0.3)
	var r2 float32
	if legacyRng != nil {
		r2 = legacyRng.nextFloat()
	} else {
		r2 = xoroRng.NextFloat()
	}
	if float64(r2) < threshold {
		var gap float64
		if r.veinGapNode != nil {
			gap = sampler.evaluator.Evaluate(r.veinGapNode, Context{X: x, Y: y, Z: z})
		} else {
			gap = sampler.Field("vein_gap", x, y, z)
		}
		if gap > -0.3 {
			var r3 float32
			if legacyRng != nil {
				r3 = legacyRng.nextFloat()
			} else {
				r3 = xoroRng.NextFloat()
			}
			if r3 < 0.02 {
				return rawID, true
			}
			return oreID, true
		}
	}
	return shellID, true
}

// oreVeinAt 复刻 1.21.11 OreVeinifier。
// 铜脉 y∈[0,50]、铁脉 y∈[-60,-8]；toggle>0 选铜，否则选铁。
func (r *Router) oreVeinAt(sampler *ChunkSampler, x, y, z int) (SurfaceBlock, bool) {
	id, ok := r.oreVeinIDAt(sampler, x, y, z)
	if !ok {
		return SurfaceBlock{}, false
	}
	return SurfaceBlockByID(id), true
}

// isSolidBlock 等价原版 SurfaceSystem 的"实心"判定：
// 非空气且不含流体。
func isSolidBlock(block SurfaceBlock) bool {
	return !block.IsAir() && !block.HasFluid()
}

const (
	fastDensityNone uint8 = iota
	fastDensityDirect
	fastDensitySqueezeScaled
	fastDensityOverworldNoodle
)

// fastDensityPlan 描述 final_density 的已知结构化形态，使基础地形生成可以
// 按 4×8×4 单元格直接展开三线性插值并批量跳过全空气/全实心单元格，结果与
// 逐方块调用 Evaluator.Evaluate 等价。
type fastDensityPlan struct {
	kind             uint8
	mainSlot         int32
	mainScale        float64
	noodleToggleSlot int32
	noodleMin        float64
	noodleMax        float64
	noodleInVal      float64
	noodleThickSlot  int32
	ridgeScale       float64
	ridgeASlot       int32
	ridgeBSlot       int32
}

func extractSqueezeScaledInterp(node *Node) (float64, *Node, bool) {
	if node == nil || node.Kind != nodeSqueeze || len(node.Children) != 1 {
		return 0, nil, false
	}
	mulNode := node.Children[0]
	if mulNode.Kind != nodeMul || len(mulNode.Children) != 2 {
		return 0, nil, false
	}
	var scale float64
	var interp *Node
	if mulNode.Children[0].Kind == nodeConstant && mulNode.Children[1].Kind == nodeInterpolated {
		scale, interp = mulNode.Children[0].Value, mulNode.Children[1]
	} else if mulNode.Children[1].Kind == nodeConstant && mulNode.Children[0].Kind == nodeInterpolated {
		scale, interp = mulNode.Children[1].Value, mulNode.Children[0]
	} else {
		return 0, nil, false
	}
	if scale <= 0 || interp.GridSlot <= 0 {
		return 0, nil, false
	}
	return scale, interp, true
}

func analyzeFastDensity(root *Node) fastDensityPlan {
	if root == nil {
		return fastDensityPlan{}
	}
	if root.Kind == nodeInterpolated && root.GridSlot > 0 {
		return fastDensityPlan{kind: fastDensityDirect, mainSlot: root.GridSlot}
	}
	// 下界/末地形态：squeeze(mul(const, interpolated))
	if scale, interp, ok := extractSqueezeScaledInterp(root); ok {
		return fastDensityPlan{
			kind:      fastDensitySqueezeScaled,
			mainSlot:  interp.GridSlot,
			mainScale: scale,
		}
	}
	// 主世界形态：min(squeeze(mul(const, interpolated)), range_choice(...))
	if root.Kind != nodeMin || len(root.Children) != 2 {
		return fastDensityPlan{}
	}
	left, right := root.Children[0], root.Children[1]
	mainScale, mainInterp, ok := extractSqueezeScaledInterp(left)
	if !ok {
		return fastDensityPlan{}
	}
	if right.Kind != nodeRangeChoice || len(right.Children) != 3 {
		return fastDensityPlan{}
	}
	toggle, inRange, outRange := right.Children[0], right.Children[1], right.Children[2]
	if toggle.Kind != nodeInterpolated || toggle.GridSlot <= 0 || inRange.Kind != nodeConstant || inRange.Value < 0.5 {
		return fastDensityPlan{}
	}
	if outRange.Kind != nodeAdd || len(outRange.Children) != 2 {
		return fastDensityPlan{}
	}
	var thickNode, ridgeMul *Node
	if outRange.Children[0].Kind == nodeInterpolated && outRange.Children[1].Kind == nodeMul {
		thickNode, ridgeMul = outRange.Children[0], outRange.Children[1]
	} else if outRange.Children[1].Kind == nodeInterpolated && outRange.Children[0].Kind == nodeMul {
		thickNode, ridgeMul = outRange.Children[1], outRange.Children[0]
	} else {
		return fastDensityPlan{}
	}
	if thickNode.GridSlot <= 0 || len(ridgeMul.Children) != 2 {
		return fastDensityPlan{}
	}
	var ridgeScale float64
	var ridgeMax *Node
	if ridgeMul.Children[0].Kind == nodeConstant && ridgeMul.Children[1].Kind == nodeMax {
		ridgeScale, ridgeMax = ridgeMul.Children[0].Value, ridgeMul.Children[1]
	} else if ridgeMul.Children[1].Kind == nodeConstant && ridgeMul.Children[0].Kind == nodeMax {
		ridgeScale, ridgeMax = ridgeMul.Children[1].Value, ridgeMul.Children[0]
	} else {
		return fastDensityPlan{}
	}
	if len(ridgeMax.Children) != 2 ||
		ridgeMax.Children[0].Kind != nodeAbs || len(ridgeMax.Children[0].Children) != 1 ||
		ridgeMax.Children[1].Kind != nodeAbs || len(ridgeMax.Children[1].Children) != 1 {
		return fastDensityPlan{}
	}
	ridgeA := ridgeMax.Children[0].Children[0]
	ridgeB := ridgeMax.Children[1].Children[0]
	if ridgeA.Kind != nodeInterpolated || ridgeA.GridSlot <= 0 || ridgeB.Kind != nodeInterpolated || ridgeB.GridSlot <= 0 {
		return fastDensityPlan{}
	}
	return fastDensityPlan{
		kind:             fastDensityOverworldNoodle,
		mainSlot:         mainInterp.GridSlot,
		mainScale:        mainScale,
		noodleToggleSlot: toggle.GridSlot,
		noodleMin:        right.Min,
		noodleMax:        right.Max,
		noodleInVal:      inRange.Value,
		noodleThickSlot:  thickNode.GridSlot,
		ridgeScale:       ridgeScale,
		ridgeASlot:       ridgeA.GridSlot,
		ridgeBSlot:       ridgeB.GridSlot,
	}
}

func squeezeFast(v float64) float64 {
	if v < -1 {
		v = -1
	} else if v > 1 {
		v = 1
	}
	return v*0.5 - v*v*v/24.0
}

// fillBaseChunkCells 按 cellWidth×cellHeight×cellWidth 单元格批量填充基础地形：
// 1) 全空气单元格（地上空气）单次判断跳过 128 方块；
// 2) 全实心单元格（地下无洞穴）跳过三线性插值与含水层；
// 3) 混合单元格按 y→z→x 顺序增量插值，最大化顺序写局部性与高度图 O(1) 维护。
func (r *Router) fillBaseChunkCells(chunk *GeneratedChunk, sampler *ChunkSampler, aquifer *Aquifer, beard *Beardifier, stoneID, waterID, lavaID uint16) bool {
	plan := r.fastDensity
	if plan.kind == fastDensityNone {
		return false
	}
	slots := sampler.evaluator.gridSlots
	if int(plan.mainSlot) > len(slots) {
		return false
	}
	mainGrid := slots[plan.mainSlot-1]
	if mainGrid == nil {
		return false
	}
	cw := mainGrid.cellWidth
	ch := mainGrid.cellHeight
	if cw <= 0 || ch <= 0 || 16%cw != 0 || r.setting.Height%ch != 0 {
		return false
	}
	var toggleGrid, thickGrid, ridgeAGrid, ridgeBGrid *denseGrid
	isNoodle := plan.kind == fastDensityOverworldNoodle
	if isNoodle {
		if int(plan.noodleToggleSlot) > len(slots) || int(plan.noodleThickSlot) > len(slots) ||
			int(plan.ridgeASlot) > len(slots) || int(plan.ridgeBSlot) > len(slots) {
			return false
		}
		toggleGrid = slots[plan.noodleToggleSlot-1]
		thickGrid = slots[plan.noodleThickSlot-1]
		ridgeAGrid = slots[plan.ridgeASlot-1]
		ridgeBGrid = slots[plan.ridgeBSlot-1]
		if toggleGrid == nil || thickGrid == nil || ridgeAGrid == nil || ridgeBGrid == nil {
			return false
		}
	}

	setting := r.setting
	minY := setting.MinY
	minX := chunk.MinX
	minZ := chunk.MinZ
	cellsX := 16 / cw
	cellsZ := 16 / cw
	// 密度只覆盖 noise_settings.height；下界/末地区块虽为 256 高，
	// 128..255 必须保持空气。
	cellsY := setting.Height / ch
	rowStride := mainGrid.countZ
	planeStride := mainGrid.countX * rowStride
	deltaX := mainGrid.deltaX
	deltaY := mainGrid.deltaY
	oreVeins := setting.OreVeinsEnabled
	var veinToggleGrid *denseGrid
	if oreVeins && r.veinToggleNode != nil && (r.veinToggleNode.Kind == nodeInterpolated || r.veinToggleNode.Type == "interpolated") {
		if slot := int(r.veinToggleNode.GridSlot); slot > 0 && slot <= len(slots) {
			g := slots[slot-1]
			if g != nil && g.cellWidth == cw && g.cellHeight == ch && g.originX == minX && g.originZ == minZ && g.originY == minY {
				veinToggleGrid = g
			}
		}
	}
	aqDisabled := aquifer.disabled
	aqMaxY := aquifer.maxGridY
	picker := aquifer.picker
	blocks := chunk.blocks
	md := mainGrid.data

	for cy := 0; cy < cellsY; cy++ {
		cellY0 := minY + cy*ch
		cellYMax := cellY0 + ch - 1
		// 上方全部为全局空气（高于含水层网格且高于海平面与岩浆阈值）。
		allGlobalAirY := (aqDisabled || cellY0 > aqMaxY) && cellY0 >= picker.threshold && picker.computeFluid(0, cellY0, 0).at(cellY0) == fluidAir
		inOreRangeY := oreVeins && cellYMax >= -60 && cellY0 <= 50
		planeBase := cy * planeStride

		for cx := 0; cx < cellsX; cx++ {
			cellX0 := minX + cx*cw
			localX0 := cx * cw
			ixBase := planeBase + cx*rowStride

			for cz := 0; cz < cellsZ; cz++ {
				cellZ0 := minZ + cz*cw
				localZ0 := cz * cw
				base := ixBase + cz

				m000 := md[base]
				m100 := md[base+rowStride]
				m010 := md[base+planeStride]
				m110 := md[base+planeStride+rowStride]
				m001 := md[base+1]
				m101 := md[base+rowStride+1]
				m011 := md[base+planeStride+1]
				m111 := md[base+planeStride+rowStride+1]

				// 快速路径 1：全空气单元格直接跳过全部 128 方块。
				if beard == nil && allGlobalAirY &&
					m000 <= 0 && m100 <= 0 && m010 <= 0 && m110 <= 0 &&
					m001 <= 0 && m101 <= 0 && m011 <= 0 && m111 <= 0 {
					continue
				}

				noodleActive := false
				var t000, t100, t010, t110, t001, t101, t011, t111 float64
				if isNoodle {
					t000, t100, t010, t110, t001, t101, t011, t111 = toggleGrid.cellCorners(cx, cy, cz)
					nMin, nMax := plan.noodleMin, plan.noodleMax
					if t000 < nMin || t000 >= nMax || t100 < nMin || t100 >= nMax ||
						t010 < nMin || t010 >= nMax || t110 < nMin || t110 >= nMax ||
						t001 < nMin || t001 >= nMax || t101 < nMin || t101 >= nMax ||
						t011 < nMin || t011 >= nMax || t111 < nMin || t111 >= nMax {
						noodleActive = true
					}
				}

				// 按单元格 8 个 vein_toggle 角点的凸包上下界提前剔除不可能产生矿脉的单元格。
				// 三线性插值必落在 8 角点闭区间内，且 edgeFactor<=0，因此 |toggle|<0.399 时必然无矿脉。
				cellCheckOre := inOreRangeY
				if cellCheckOre && veinToggleGrid != nil {
					v000, v100, v010, v110, v001, v101, v011, v111 := veinToggleGrid.cellCorners(cx, cy, cz)
					if cellY0 >= 0 {
						// 纯铜脉区间 [0,50]，仅 toggle >= 0.4 可能触发
						if v000 < 0.399 && v100 < 0.399 && v010 < 0.399 && v110 < 0.399 &&
							v001 < 0.399 && v101 < 0.399 && v011 < 0.399 && v111 < 0.399 {
							cellCheckOre = false
						}
					} else if cellYMax <= -1 {
						// 铁脉区间 [-60,-8]（[-7,-1] 间隙无矿脉），仅 toggle <= -0.4 可能触发
						if v000 > -0.399 && v100 > -0.399 && v010 > -0.399 && v110 > -0.399 &&
							v001 > -0.399 && v101 > -0.399 && v011 > -0.399 && v111 > -0.399 {
							cellCheckOre = false
						}
					} else if v000 > -0.399 && v000 < 0.399 && v100 > -0.399 && v100 < 0.399 &&
						v010 > -0.399 && v010 < 0.399 && v110 > -0.399 && v110 < 0.399 &&
						v001 > -0.399 && v001 < 0.399 && v101 > -0.399 && v101 < 0.399 &&
						v011 > -0.399 && v011 < 0.399 && v111 > -0.399 && v111 < 0.399 {
						cellCheckOre = false
					}
				}

				// 快速路径 2：全实心单元格（无面条洞穴、无 Beardifier），跳过插值与含水层。
				if beard == nil && !noodleActive &&
					m000 > 0 && m100 > 0 && m010 > 0 && m110 > 0 &&
					m001 > 0 && m101 > 0 && m011 > 0 && m111 > 0 {
					if !cellCheckOre {
						if cw == 4 {
							colBase0 := localZ0*16 + localX0
							yBase := (cellY0 - minY) * 256
							for ly := 0; ly < ch; ly++ {
								row := yBase + colBase0
								for lz := 0; lz < 4; lz++ {
									s := blocks[row : row+4]
									s[0], s[1], s[2], s[3] = stoneID, stoneID, stoneID, stoneID
									row += 16
								}
								yBase += 256
							}
							colBase := colBase0
							for lz := 0; lz < 4; lz++ {
								h := chunk.heights[colBase : colBase+4]
								h[0], h[1], h[2], h[3] = cellYMax, cellYMax, cellYMax, cellYMax
								oh := chunk.oceanHeights[colBase : colBase+4]
								oh[0], oh[1], oh[2], oh[3] = cellYMax, cellYMax, cellYMax, cellYMax
								colBase += 16
							}
						} else {
							for ly := 0; ly < ch; ly++ {
								y := cellY0 + ly
								yBase := (y - minY) * 256
								for lz := 0; lz < cw; lz++ {
									row := yBase + (localZ0+lz)*16 + localX0
									for lx := 0; lx < cw; lx++ {
										blocks[row+lx] = stoneID
									}
								}
							}
							for lz := 0; lz < cw; lz++ {
								colBase := (localZ0+lz)*16 + localX0
								for lx := 0; lx < cw; lx++ {
									chunk.heights[colBase+lx] = cellYMax
									chunk.oceanHeights[colBase+lx] = cellYMax
								}
							}
						}
					} else {
						for ly := 0; ly < ch; ly++ {
							y := cellY0 + ly
							yBase := (y - minY) * 256
							checkOre := y >= -60 && y <= 50
							for lz := 0; lz < cw; lz++ {
								z := cellZ0 + lz
								colBase := (localZ0+lz)*16 + localX0
								row := yBase + colBase
								for lx := 0; lx < cw; lx++ {
									id := stoneID
									if checkOre {
										if veinID, ok := r.oreVeinIDAt(sampler, cellX0+lx, y, z); ok {
											id = veinID
										}
									}
									blocks[row+lx] = id
									chunk.heights[colBase+lx] = y
									chunk.oceanHeights[colBase+lx] = y
								}
							}
						}
					}
					continue
				}

				// 混合或含面条洞穴单元格：按 y→z→x 顺序增量三线性插值。
				var k000, k100, k010, k110, k001, k101, k011, k111 float64
				var a000, a100, a010, a110, a001, a101, a011, a111 float64
				var b000, b100, b010, b110, b001, b101, b011, b111 float64
				if noodleActive {
					k000, k100, k010, k110, k001, k101, k011, k111 = thickGrid.cellCorners(cx, cy, cz)
					a000, a100, a010, a110, a001, a101, a011, a111 = ridgeAGrid.cellCorners(cx, cy, cz)
					b000, b100, b010, b110, b001, b101, b011, b111 = ridgeBGrid.cellCorners(cx, cy, cz)
				}

				for ly := 0; ly < ch; ly++ {
					y := cellY0 + ly
					dy := deltaY[ly]
					my00 := m000 + dy*(m010-m000)
					my10 := m100 + dy*(m110-m100)
					my01 := m001 + dy*(m011-m001)
					my11 := m101 + dy*(m111-m101)

					var ty00, ty10, ty01, ty11 float64
					var ky00, ky10, ky01, ky11 float64
					var ay00, ay10, ay01, ay11 float64
					var by00, by10, by01, by11 float64
					if noodleActive {
						ty00, ty10 = t000+dy*(t010-t000), t100+dy*(t110-t100)
						ty01, ty11 = t001+dy*(t011-t001), t101+dy*(t111-t101)
						ky00, ky10 = k000+dy*(k010-k000), k100+dy*(k110-k100)
						ky01, ky11 = k001+dy*(k011-k001), k101+dy*(k111-k101)
						ay00, ay10 = a000+dy*(a010-a000), a100+dy*(a110-a100)
						ay01, ay11 = a001+dy*(a011-a001), a101+dy*(a111-a101)
						by00, by10 = b000+dy*(b010-b000), b100+dy*(b110-b100)
						by01, by11 = b001+dy*(b011-b001), b101+dy*(b111-b101)
					}

					yBase := (y - minY) * 256
					checkOre := cellCheckOre && y >= -60 && y <= 50 && (y <= -8 || y >= 0)
					simpleAquiferY := aqDisabled || y > aqMaxY
					var globalFluidY fluidKind
					if simpleAquiferY {
						globalFluidY = picker.computeFluid(0, y, 0).at(y)
					}

					for lz := 0; lz < cw; lz++ {
						z := cellZ0 + lz
						dz := deltaX[lz]
						mz0 := my00 + dz*(my01-my00)
						mz1 := my10 + dz*(my11-my10)

						var tz0, tz1, kz0, kz1, az0, az1, bz0, bz1 float64
						var tzDelta, kzDelta, azDelta, bzDelta float64
						if noodleActive {
							tz0, tz1 = ty00+dz*(ty01-ty00), ty10+dz*(ty11-ty10)
							kz0, kz1 = ky00+dz*(ky01-ky00), ky10+dz*(ky11-ky10)
							az0, az1 = ay00+dz*(ay01-ay00), ay10+dz*(ay11-ay10)
							bz0, bz1 = by00+dz*(by01-by00), by10+dz*(by11-by10)
							tzDelta = tz1 - tz0
							kzDelta = kz1 - kz0
							azDelta = az1 - az0
							bzDelta = bz1 - bz0
						}
						mzDelta := mz1 - mz0

						colBase := (localZ0+lz)*16 + localX0
						row := yBase + colBase

						for lx := 0; lx < cw; lx++ {
							x := cellX0 + lx
							dx := deltaX[lx]
							mainVal := mz0 + dx*mzDelta

							var density float64
							if plan.kind == fastDensityDirect {
								density = mainVal
							} else if !noodleActive {
								if beard == nil && (mainVal > 0 || simpleAquiferY) {
									// squeeze(mainScale * mainVal) 与 mainVal 同号，
									// 此时不需要 squeeze 精确幅值。
									density = mainVal
								} else {
									density = squeezeFast(plan.mainScale * mainVal)
								}
							} else {
								density = squeezeFast(plan.mainScale * mainVal)
								tVal := tz0 + dx*tzDelta
								if tVal < plan.noodleMin || tVal >= plan.noodleMax {
									kVal := kz0 + dx*kzDelta
									aVal := math.Abs(az0 + dx*azDelta)
									bVal := math.Abs(bz0 + dx*bzDelta)
									if bVal > aVal {
										aVal = bVal
									}
									noodleVal := kVal + plan.ridgeScale*aVal
									if noodleVal < density {
										density = noodleVal
									}
								}
							}
							if beard != nil {
								density += beard.Offset(x, y, z)
							}
							if density > 0 {
								id := stoneID
								if checkOre {
									if veinID, ok := r.oreVeinIDAt(sampler, x, y, z); ok {
										id = veinID
									}
								}
								blocks[row+lx] = id
								chunk.heights[colBase+lx] = y
								chunk.oceanHeights[colBase+lx] = y
							} else if simpleAquiferY {
								if globalFluidY == fluidWater {
									blocks[row+lx] = waterID
									chunk.heights[colBase+lx] = y
								} else if globalFluidY == fluidLava {
									blocks[row+lx] = lavaID
									chunk.heights[colBase+lx] = y
								}
							} else {
								kind, defaultBlock := aquifer.ComputeSubstance(x, y, z, density)
								if defaultBlock {
									id := stoneID
									if checkOre {
										if veinID, ok := r.oreVeinIDAt(sampler, x, y, z); ok {
											id = veinID
										}
									}
									blocks[row+lx] = id
									chunk.heights[colBase+lx] = y
									chunk.oceanHeights[colBase+lx] = y
								} else if kind == fluidWater {
									blocks[row+lx] = waterID
									chunk.heights[colBase+lx] = y
								} else if kind == fluidLava {
									blocks[row+lx] = lavaID
									chunk.heights[colBase+lx] = y
								}
								if kind != fluidAir && aquifer.ShouldScheduleFluidUpdate() {
									chunk.markTerrainFluid(x, y, z)
								}
							}
						}
					}
				}
			}
		}
	}
	return true
}
