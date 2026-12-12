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

	blocks        []SurfaceBlock
	heights       [256]int
	oceanHeights  [256]int
	blockEntities map[[3]int]GeneratedBlockEntity
	entities      []GeneratedEntity
	// capture 非 nil 时按执行顺序记录 SetBlock 调用（包括越界写入），
	// 用于跨区块地物的 region 级结果缓存。使用有序切片而不是 map：
	// 地物写入通常有大量连续/重复坐标，map 的每项键值开销和扩容抖动
	// 会让区块生成的分配量成倍增加；重放时后写覆盖先写即可保持最终方块。
	capture         *[]featureWrite
	captureEntities map[[3]int]GeneratedBlockEntity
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
}

// cloneTerrain 复制基础地形方块与高度图，不复制地物/方块实体。
// 用于把即将被地物修改的区块的快照放入 baseChunkCache。
func (c *GeneratedChunk) cloneTerrain() *GeneratedChunk {
	if c == nil {
		return nil
	}
	return &GeneratedChunk{
		ChunkX:       c.ChunkX,
		ChunkZ:       c.ChunkZ,
		MinX:         c.MinX,
		MinZ:         c.MinZ,
		MinY:         c.MinY,
		Height:       c.Height,
		blocks:       append([]SurfaceBlock(nil), c.blocks...),
		heights:      c.heights,
		oceanHeights: c.oceanHeights,
		bearded:      c.bearded,
	}
}

// ForEachEntity 遍历生成阶段产生的实体。
func (c *GeneratedChunk) ForEachEntity(fn func(entity GeneratedEntity)) {
	for _, entity := range c.entities {
		fn(entity)
	}
}

// AddEntity 追加一个生成阶段实体。
func (c *GeneratedChunk) AddEntity(entity GeneratedEntity) {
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
	for i := range chunk.blocks {
		chunk.blocks[i] = SurfaceBlock{Name: "minecraft:air"}
	}
	for i := range chunk.heights {
		chunk.heights[i] = minY - 1
		chunk.oceanHeights[i] = minY - 1
	}
	return chunk
}

// index 返回方块在内部数组中的下标（y 层优先，其次 z，最后 x）。
// acquireGeneratedBlocks 复用基础地形生成期间的 SurfaceBlock 数组。
// 只有通过 baseChunkCache 压缩后丢弃的临时区块会归还；仍被调用方或
// prepared 缓存持有的区块不会进入这里。
func acquireGeneratedBlocks(blockCount int) []SurfaceBlock {
	if value := generatedBlockPool.Get(); value != nil {
		blocks := value.([]SurfaceBlock)
		if cap(blocks) >= blockCount {
			blocks = blocks[:blockCount]
			for i := range blocks {
				blocks[i] = SurfaceBlock{Name: "minecraft:air"}
			}
			return blocks
		}
	}
	blocks := make([]SurfaceBlock, blockCount)
	for i := range blocks {
		blocks[i] = SurfaceBlock{Name: "minecraft:air"}
	}
	return blocks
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

func releaseGeneratedBlocks(blocks []SurfaceBlock, blockCount int) {
	if blocks == nil || cap(blocks) < blockCount {
		return
	}
	blocks = blocks[:blockCount]
	for i := range blocks {
		blocks[i] = SurfaceBlock{}
	}
	generatedBlockPool.Put(blocks)
}

func (c *GeneratedChunk) index(x, y, z int) int {
	return ((y - c.MinY) * 16 * 16) + ((z - c.MinZ) * 16) + (x - c.MinX)
}

// InRange 报告坐标是否落在该区块内。
func (c *GeneratedChunk) InRange(x, y, z int) bool {
	return x >= c.MinX && x < c.MinX+16 &&
		z >= c.MinZ && z < c.MinZ+16 &&
		y >= c.MinY && y < c.MinY+c.Height
}

// BlockAt 返回方块；越界返回空气（与原版 getBlockState 对区块外的处理一致）。
func (c *GeneratedChunk) BlockAt(x, y, z int) SurfaceBlock {
	if !c.InRange(x, y, z) {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	return c.blocks[c.index(x, y, z)]
}

// SetBlock 写入方块并同步高度图（WORLD_SURFACE_WG：最高非空气方块）。
func (c *GeneratedChunk) SetBlock(x, y, z int, block SurfaceBlock) {
	if c.capture != nil && (!c.captureOutside || !c.InRange(x, y, z)) {
		*c.capture = append(*c.capture, featureWrite{x: x, y: y, z: z, block: block})
	}
	if !c.InRange(x, y, z) {
		return
	}
	c.blocks[c.index(x, y, z)] = block
	slot := (z-c.MinZ)*16 + (x - c.MinX)
	// WORLD_SURFACE_WG：任何非空气方块。
	if !block.IsAir() {
		if y > c.heights[slot] {
			c.heights[slot] = y
		}
	} else if y == c.heights[slot] {
		top := c.MinY - 1
		for candidate := y - 1; candidate >= c.MinY; candidate-- {
			if !c.blocks[c.index(x, candidate, z)].IsAir() {
				top = candidate
				break
			}
		}
		c.heights[slot] = top
	}
	// OCEAN_FLOOR_WG：非空气且非流体。矿石放置的 validColumn 检查原来
	// 每次都从世界顶向下扫描整列，是区块生成的热点。
	if !block.IsAir() && !block.HasFluid() {
		if y > c.oceanHeights[slot] {
			c.oceanHeights[slot] = y
		}
	} else if y == c.oceanHeights[slot] {
		top := c.MinY - 1
		for candidate := y - 1; candidate >= c.MinY; candidate-- {
			upper := c.blocks[c.index(x, candidate, z)]
			if !upper.IsAir() && !upper.HasFluid() {
				top = candidate
				break
			}
		}
		c.oceanHeights[slot] = top
	}
}

// HeightAt 返回该列最高非空气方块的 y（全空气时为 MinY-1）。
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
	if x < c.MinX || x >= c.MinX+16 || z < c.MinZ || z >= c.MinZ+16 {
		return c.MinY - 1
	}
	return c.heights[(z-c.MinZ)*16+(x-c.MinX)]
}

// ForEachBlock 按 y→z→x 顺序遍历区块内全部方块。
func (c *GeneratedChunk) ForEachBlock(fn func(x, y, z int, block SurfaceBlock)) {
	for y := c.MinY; y < c.MinY+c.Height; y++ {
		for z := c.MinZ; z < c.MinZ+16; z++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				fn(x, y, z, c.blocks[c.index(x, y, z)])
			}
		}
	}
}

// ForEachNonAir 按 y→z→x 顺序遍历非空气方块。接线层用它在写入区块时跳过
// 大量空气，避免每个空气方块都查一次注册表并写一次存储。
func (c *GeneratedChunk) ForEachNonAir(fn func(x, y, z int, block SurfaceBlock)) {
	for y := c.MinY; y < c.MinY+c.Height; y++ {
		for z := c.MinZ; z < c.MinZ+16; z++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				block := c.blocks[c.index(x, y, z)]
				if block.IsAir() {
					continue
				}
				fn(x, y, z, block)
			}
		}
	}
}

// RecalculateHeights 按当前方块重新计算高度图。
func (c *GeneratedChunk) RecalculateHeights() {
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			top := c.MinY - 1
			oceanTop := c.MinY - 1
			for y := c.MinY + c.Height - 1; y >= c.MinY; y-- {
				block := c.blocks[c.index(c.MinX+x, y, c.MinZ+z)]
				if !block.IsAir() {
					if top < c.MinY {
						top = y
					}
					if !block.HasFluid() {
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

// GenerateChunk 用原版算法生成一个区块：
// 密度 → 含水层（石头/水/岩浆/空气）→ 表面规则（草/沙/深板岩/冰/基岩等）。
func (r *Router) GenerateChunk(chunkX, chunkZ int) (*GeneratedChunk, error) {
	return r.generateChunkInternal(chunkX, chunkZ, true)
}

func (r *Router) generateBaseChunk(chunkX, chunkZ int) (*GeneratedChunk, *BiomeSource, error) {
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
	chunk := NewGeneratedChunk(chunkX, chunkZ, setting.MinY, setting.Height)
	// 记录 Beardifier 是否参与密度阶段：带 Beardifier 的地形只属于这个
	// 区块，不能当作 plain 基础地形快照复用。
	chunk.bearded = beard != nil
	sampler := r.NewChunkSampler(chunkX, chunkZ)
	sampler.SetBeard(beard)
	aquifer := sampler.Aquifer()

	stone := SurfaceBlock{Name: qualify(setting.DefaultBlock)}
	water := SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	lava := SurfaceBlock{Name: "minecraft:lava"}
	air := SurfaceBlock{Name: "minecraft:air"}

	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
				density := sampler.Density(x, y, z)
				kind, defaultBlock := aquifer.ComputeSubstance(x, y, z, density)
				switch {
				case defaultBlock:
					// 原版 NoiseChunk 的 materialRule 顺序是
					// aquifer -> ore vein；矿脉只替换默认石头。
					placed := false
					if setting.OreVeinsEnabled {
						if vein, ok := r.oreVeinAt(sampler, x, y, z); ok {
							chunk.SetBlock(x, y, z, vein)
							placed = true
						}
					}
					if !placed {
						chunk.SetBlock(x, y, z, stone)
					}
				case kind == fluidWater:
					chunk.SetBlock(x, y, z, water)
				case kind == fluidLava:
					chunk.SetBlock(x, y, z, lava)
				default:
					chunk.SetBlock(x, y, z, air)
				}
			}
		}
	}

	biomes, err := r.Biomes()
	if err != nil {
		return nil, nil, err
	}
	// 原版 ChunkStatus 顺序为 NOISE → SURFACE → CARVERS：
	// 表面规则先于雕刻器执行，雕刻出的洞穴/峡谷不会被重新铺上草/沙/水。
	system, err := NewSurfaceSystem(sampler)
	if err != nil {
		return nil, nil, err
	}
	if system != nil {
		system.BuildSurface(chunk, biomes)
	}
	if err := r.carveChunk(chunk, sampler, biomes); err != nil {
		return nil, nil, err
	}
	if setting.Name == "minecraft:nether" {
		// 原版下界基岩顶位于噪声设置高度范围的最高一层（y=127）。
		// 表面规则在部分列会留下净岩，这里按维度边界补齐；不改变 y<127 的洞穴。
		roof := setting.MinY + setting.Height - 1
		bedrock := SurfaceBlock{Name: "minecraft:bedrock"}
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				chunk.SetBlock(x, roof, z, bedrock)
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
	beardApplied := false
	if withStructures && r.beardEnabled && !prepared {
		if beard := r.BeardifierForChunk(chunk, biomes); beard != nil {
			var err error
			chunk, biomes, err = r.generateBaseChunkWithBeard(chunkX, chunkZ, beard)
			if err != nil {
				return nil, err
			}
			beardApplied = true
		}
	}
	if r.biomeFeaturesEnabled && r.features != nil {
		// 5×5 基础地形预取与 3×3 邻域地物由同一个 region worker 池执行：
		// 邻域地物读取的正是这 25 块基础地形，串行预取会让两者各自等侯。
		r.applyRegionFeatures(chunk, biomes, prepared)
	}
	if withStructures {
		r.applyStructures(chunk, biomes, beardApplied)
	}
	return chunk, nil
}

// oreVeinAt 复刻 1.21.11 OreVeinifier。
// 铜脉 y∈[0,50]、铁脉 y∈[-60,-8]；toggle>0 选铜，否则选铁。
func (r *Router) oreVeinAt(sampler *ChunkSampler, x, y, z int) (SurfaceBlock, bool) {
	toggle := sampler.Field("vein_toggle", x, y, z)
	veininess := math.Abs(toggle)
	var minimum, maximum int
	var ore, raw, shell string
	if toggle > 0 {
		minimum, maximum = 0, 50
		ore, raw, shell = "minecraft:copper_ore", "minecraft:raw_copper_block", "minecraft:granite"
	} else {
		minimum, maximum = -60, -8
		ore, raw, shell = "minecraft:iron_ore", "minecraft:raw_iron_block", "minecraft:tuff"
	}
	if y < minimum || y > maximum {
		return SurfaceBlock{}, false
	}
	distanceToEdge := min(maximum-y, y-minimum)
	edgeFactor := clampedMap(float64(distanceToEdge), 0, 20, -0.2, 0)
	if veininess+edgeFactor < 0.4 {
		return SurfaceBlock{}, false
	}
	var nextFloat func() float32
	if r.registry.legacy {
		positional := r.legacyOreFactory.At(x, y, z)
		nextFloat = positional.nextFloat
	} else {
		positional := r.oreFactory.At(x, y, z)
		nextFloat = positional.NextFloat
	}
	if nextFloat() > 0.7 {
		return SurfaceBlock{}, false
	}
	if sampler.Field("vein_ridged", x, y, z) >= 0 {
		return SurfaceBlock{}, false
	}
	threshold := clampedMap(veininess, 0.4, 0.6, 0.1, 0.3)
	if float64(nextFloat()) < threshold && sampler.Field("vein_gap", x, y, z) > -0.3 {
		if nextFloat() < 0.02 {
			return SurfaceBlock{Name: raw}, true
		}
		return SurfaceBlock{Name: ore}, true
	}
	return SurfaceBlock{Name: shell}, true
}

// isSolidBlock 等价原版 SurfaceSystem 的"实心"判定：
// 非空气且不含流体。
func isSolidBlock(block SurfaceBlock) bool {
	return !block.IsAir() && !block.HasFluid()
}
