//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "math"

// 本文件是原版含水层（net.minecraft.world.level.levelgen.NoiseBasedAquifer，
// 1.21.11 混淆名 euc$c）的**网格几何**部分：格尺寸、索引换算与压力插值。
// 这些数值与公式逐条取自 euc$c 的构造函数与静态辅助方法：
//
//	a(int)        = i >> 4                （方块坐标 → 水平格坐标）
//	b(int)        = Math.floorDiv(i, 12)  （方块高度 → 竖向格坐标）
//	b(int, int)   = (i << 4) + j          （水平格坐标 → 方块坐标）
//	c(int, int)   = i * 12 + j            （竖向格坐标 → 方块高度）
//	a(int, int)   = 1 - (toY - fromY) / 25.0   （压力/相似度）
//	a(x, y, z)    = ((y-K)*sizeZ + (z-L))*sizeX + (x-J)
//
// 求解流程（computeFluid / computeSurfaceLevel / ComputeSubstance）见文件后半部分，
// 逐条对照 euc$c 字节码实现。

// aquiferGrid 是含水层的格网格（原版 NoiseBasedAquifer 的 J/K/L/M/N 字段）。
type aquiferGrid struct {
	originX int // J
	originY int // K
	originZ int // L
	sizeX   int // M
	sizeY   int // 竖向格数
	sizeZ   int // N
}

// newAquiferGrid 按原版构造函数计算格网格。
// minBlockX/maxBlockX/minBlockZ/maxBlockZ 是区块的方块坐标范围（含端点），
// minY/height 是维度高度范围。
func newAquiferGrid(minBlockX, maxBlockX, minBlockZ, maxBlockZ, minY, height int) aquiferGrid {
	grid := aquiferGrid{}
	grid.originX = blockToAquiferGridXZ(minBlockX - 5)
	endX := blockToAquiferGridXZ(maxBlockX-5) + 1
	grid.sizeX = endX - grid.originX + 1

	grid.originY = blockToAquiferGridY(minY+1) - 1
	endY := blockToAquiferGridY(minY+height+1) + 1
	grid.sizeY = endY - grid.originY + 1

	grid.originZ = blockToAquiferGridXZ(minBlockZ - 5)
	endZ := blockToAquiferGridXZ(maxBlockZ-5) + 1
	grid.sizeZ = endZ - grid.originZ + 1
	return grid
}

// size 返回格总数（原版数组长度 M * 竖向格数 * N）。
func (g aquiferGrid) size() int {
	return g.sizeX * g.sizeY * g.sizeZ
}

// index 返回 (x, y, z) 所在的格下标（原版私有方法 a(int,int,int)）。
// 坐标必须落在网格内，否则调用方应先做范围检查。
func (g aquiferGrid) index(x, y, z int) int {
	return ((y-g.originY)*g.sizeZ+(z-g.originZ))*g.sizeX + (x - g.originX)
}

// contains 报告格坐标是否落在网格内。
func (g aquiferGrid) contains(x, y, z int) bool {
	return x >= g.originX && x < g.originX+g.sizeX &&
		y >= g.originY && y < g.originY+g.sizeY &&
		z >= g.originZ && z < g.originZ+g.sizeZ
}

// aquiferPressure 是原版含水层的压力（相似度）函数：
// 两个竖向格相距越近，值越接近 1；相距 25 格以上时为负。
func aquiferPressure(fromY, toY int) float64 {
	return 1 - float64(toY-fromY)/25
}

// blockToAquiferGridXZ 把方块坐标折算到水平格坐标（原版 a/c(int)：右移 4 位）。
func blockToAquiferGridXZ(block int) int {
	return block >> 4
}

// blockToAquiferGridY 把方块高度折算到竖向格坐标（原版 b(int)：floorDiv(i, 12)）。
func blockToAquiferGridY(block int) int {
	return floorDiv(block, 12)
}

// aquiferGridToBlockXZ 由水平格坐标与格内偏移得到方块坐标（原版 b/d(int,int)）。
func aquiferGridToBlockXZ(cell, offset int) int {
	return (cell << 4) + offset
}

// aquiferGridToBlockY 由竖向格坐标与格内偏移得到方块高度（原版 c(int,int)）。
func aquiferGridToBlockY(cell, offset int) int {
	return cell*12 + offset
}

// fluidKind 是含水层关心的方块类别（原版用 BlockState 比较 Blocks.WATER/LAVA/AIR）。
type fluidKind uint8

const (
	fluidAir fluidKind = iota
	fluidWater
	fluidLava
)

// fluidStatus 等价原版 Aquifer.FluidStatus（euc$b）：
// 记录液面高度与流体类型，at(y) 在液面以下返回流体、否则返回空气。
type fluidStatus struct {
	level int
	kind  fluidKind
}

// at 返回高度 y 处的流体类别（原版 FluidStatus.at：y < fluidLevel ? fluidType : AIR）。
func (s fluidStatus) at(y int) fluidKind {
	if y < s.level {
		return s.kind
	}
	return fluidAir
}

// aquiferBlockPosKey 等价原版 BlockPos.asLong：
// x 低 26 位 << 38 | z 低 26 位 << 12 | y 低 12 位，用于含水层位置缓存。
func aquiferBlockPosKey(x, y, z int) int64 {
	const mask26 = int64(0x3FFFFFF)
	return (int64(x)&mask26)<<38 | (int64(z)&mask26)<<12 | (int64(y) & 0xFFF)
}

// aquiferBlockPosX/Y/Z 是 BlockPos.asLong 的逆运算（含符号扩展）。
func aquiferBlockPosX(key int64) int { return int(key << 0 >> 38) }
func aquiferBlockPosY(key int64) int { return int(key << 52 >> 52) }
func aquiferBlockPosZ(key int64) int { return int(key << 26 >> 38) }

// aquiferCalculatePressure 等价原版 NoiseBasedAquifer.calculatePressure：
// 两个相邻流体格在高度 y 处的水/岩浆交界返回 2，液面相同返回 0，
// 其余按液面差与竖直距离给出 [-2,2] 内的压力，再叠加 barrier 噪声。
// barrier 只在需要时求值并缓存到 *cached（原版用 MutableDouble 承载 NaN 哨兵）。
func aquiferCalculatePressure(y int, first, second fluidStatus, cached *float64, barrier func() float64) float64 {
	kindA := first.at(y)
	kindB := second.at(y)
	if (kindA == fluidLava && kindB == fluidWater) || (kindA == fluidWater && kindB == fluidLava) {
		return 2
	}
	levelDiff := first.level - second.level
	if levelDiff < 0 {
		levelDiff = -levelDiff
	}
	if levelDiff == 0 {
		return 0
	}
	mid := 0.5 * float64(first.level+second.level)
	distance := float64(y) + 0.5 - mid
	half := float64(levelDiff) / 2
	remaining := half - math.Abs(distance)
	var slope float64
	if distance > 0 {
		value := 0 + remaining
		if value > 0 {
			slope = value / 1.5
		} else {
			slope = value / 2.5
		}
	} else {
		value := 3 + remaining
		if value > 0 {
			slope = value / 3
		} else {
			slope = value / 10
		}
	}
	var noiseValue float64
	if slope < -2 || slope > 2 {
		noiseValue = 0
	} else if math.IsNaN(*cached) {
		*cached = barrier()
		noiseValue = *cached
	} else {
		noiseValue = *cached
	}
	return 2 * (noiseValue + slope)
}

// ---- 全局流体选择器（原版 NoiseBasedChunkGenerator.createFluidPicker） ----

// aquiferLavaLevel 是原版全局含水层里岩浆液面的固定高度。
const aquiferLavaLevel = -54

// aquiferWayBelowMinY 等价原版 DimensionType.WAY_BELOW_MIN_Y。
// 原版构造函数里 MIN_Y = -2032（可用高度的低 12 位），乘以 16 得到该常量。
const aquiferWayBelowMinY = -32512

// fluidKindOfBlock 把方块注册名折算成流体类别。含水层只关心水/岩浆/其它。
func fluidKindOfBlock(name string) fluidKind {
	switch qualify(name) {
	case "minecraft:water":
		return fluidWater
	case "minecraft:lava":
		return fluidLava
	default:
		return fluidAir
	}
}

// aquiferFluidPicker 等价原版 Aquifer.FluidPicker（euc$a）在正式服务器上的实现：
//
//	lava  = FluidStatus(-54, LAVA)
//	water = FluidStatus(sea_level, default_fluid)
//	return y < min(-54, sea_level) ? lava : water
//
// 原版在 IDE 调试模式下会额外返回一个位于 MIN_Y*2 的空气层，正式服务器不会
// 走到该分支，这里不实现。
type aquiferFluidPicker struct {
	threshold int
	water     fluidStatus
	lava      fluidStatus
}

// newAquiferFluidPicker 按原版 createFluidPicker 构造全局流体选择器。
func newAquiferFluidPicker(seaLevel int, defaultFluid fluidKind) aquiferFluidPicker {
	threshold := aquiferLavaLevel
	if seaLevel < threshold {
		threshold = seaLevel
	}
	return aquiferFluidPicker{
		threshold: threshold,
		water:     fluidStatus{level: seaLevel, kind: defaultFluid},
		lava:      fluidStatus{level: aquiferLavaLevel, kind: fluidLava},
	}
}

// computeFluid 返回该坐标的全局流体状态（与原版一致：只依赖 y）。
func (p aquiferFluidPicker) computeFluid(x, y, z int) fluidStatus {
	if y < p.threshold {
		return p.lava
	}
	return p.water
}

// aquiferSamplingOffsets 等价原版 SURFACE_SAMPLING_OFFSETS_IN_CHUNKS（13 项）。
// 每项是区块坐标偏移，使用时乘以 16 得到方块偏移。
var aquiferSamplingOffsets = [13][2]int{
	{0, 0},
	{-2, -1}, {-1, -1}, {0, -1}, {1, -1},
	{-3, 0}, {-2, 0}, {-1, 0}, {1, 0},
	{-2, 1}, {-1, 1}, {0, 1}, {1, 1},
}

// aquiferPressureThreshold 等价原版静态常量 m = aquiferPressure(Mth.square(10),
// Mth.square(12))，即 1 - 44/25 = -0.76。用于判断两个流体格是否"足够接近"。
var aquiferPressureThreshold = aquiferPressure(100, 144)

// Aquifer 是原版 NoiseBasedAquifer（euc$c）的实现：把"密度为正"以外的空间
// 划分成空气 / 水 / 岩浆，是逐方块地形判定的最后一步。
//
// 使用方式（与原版 NoiseChunk 一致）：
//
//	sampler := router.NewChunkSampler(chunkX, chunkZ)
//	aquifer := sampler.Aquifer()
//	kind, defaultBlock := aquifer.ComputeSubstance(x, y, z, sampler.Density(x, y, z))
//
// 密度为正时 defaultBlock 为 true（调用方放置 noise_settings.default_block），
// 否则 kind 为 air / water / lava。
//
// 不可并发使用（内部含格缓存）。
type Aquifer struct {
	setting   NoiseSetting
	evaluator *Evaluator
	grid      aquiferGrid
	picker    aquiferFluidPicker
	random    positionalRandomFactory
	maxGridY  int

	barrier     *Node
	floodedness *Node
	spread      *Node
	lava        *Node
	erosion     *Node
	depth       *Node
	preliminary *Node

	statuses    []fluidStatus
	statusKnown []bool
	locations   []int64

	prelimCache [1024]preliminaryCacheEntry
	prelimGen   uint32

	shouldScheduleFluidUpdate bool

	// 缓存最近一次 (gridX, gridY, gridZ) 对应的 12 个解包后的 Voronoi 格点，
	// 同一 16×12×16 含水层格内连续上千次 ComputeSubstance 直接命中寄存器循环。
	lastGridValid bool
	lastGridX     int
	lastGridY     int
	lastGridZ     int
	cachedCells   [12]aquiferCachedCell

	// disabled 对应原版 Aquifer.createDisabled()：aquifers_enabled=false 时
	// 不做含水层插值，密度为正放默认方块，否则直接用全局流体选择器。
	disabled bool
}

type aquiferCachedCell struct {
	px, py, pz int32
	index      int32
}

type preliminaryCacheEntry struct {
	x, z  int32
	gen   uint32
	value int
}

// newAquifer 按原版 NoiseBasedAquifer 构造函数建立某个区块的含水层。
// 复用同一 Router 会话上的 Aquifer 切片，消除每区块重复分配。
func newAquifer(s *ChunkSampler) *Aquifer {
	setting := s.setting
	grid := newAquiferGrid(s.originX, s.originX+15, s.originZ, s.originZ+15, setting.MinY, setting.Height)
	aquifer := s.router.aquiferReuse
	if aquifer == nil {
		aquifer = &Aquifer{
			setting:   setting,
			evaluator: s.evaluator,
			picker:    newAquiferFluidPicker(setting.SeaLevel, fluidKindOfBlock(setting.DefaultFluid)),
			random:    s.evaluator.noises.FromHashOf("aquifer").ForkPositional(),
			disabled:  !setting.AquifersEnabled,
		}
		if s.router.aquiferNodes[0] != nil {
			aquifer.barrier = s.router.aquiferNodes[0]
			aquifer.floodedness = s.router.aquiferNodes[1]
			aquifer.spread = s.router.aquiferNodes[2]
			aquifer.lava = s.router.aquiferNodes[3]
			aquifer.erosion = s.router.aquiferNodes[4]
			aquifer.depth = s.router.aquiferNodes[5]
			aquifer.preliminary = s.router.aquiferNodes[6]
		} else {
			var ok bool
			if aquifer.barrier, ok = s.router.nodes["barrier"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 barrier")
			}
			if aquifer.floodedness, ok = s.router.nodes["fluid_level_floodedness"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 fluid_level_floodedness")
			}
			if aquifer.spread, ok = s.router.nodes["fluid_level_spread"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 fluid_level_spread")
			}
			if aquifer.lava, ok = s.router.nodes["lava"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 lava")
			}
			if aquifer.erosion, ok = s.router.nodes["erosion"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 erosion")
			}
			if aquifer.depth, ok = s.router.nodes["depth"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 depth")
			}
			if aquifer.preliminary, ok = s.router.nodes["preliminary_surface_level"]; !ok {
				panic("vanilla: 噪声设置 " + setting.Name + " 缺少噪声路由项 preliminary_surface_level")
			}
		}
		s.router.aquiferReuse = aquifer
	} else {
		aquifer.evaluator = s.evaluator
	}
	aquifer.grid = grid
	aquifer.shouldScheduleFluidUpdate = false
	aquifer.lastGridValid = false
	aquifer.prelimGen++
	if aquifer.prelimGen == 0 {
		aquifer.prelimGen = 1
		clear(aquifer.prelimCache[:])
	}

	size := grid.size()
	if cap(aquifer.statuses) < size {
		aquifer.statuses = make([]fluidStatus, size)
		aquifer.statusKnown = make([]bool, size)
		aquifer.locations = make([]int64, size)
	} else {
		aquifer.statuses = aquifer.statuses[:size]
		aquifer.statusKnown = aquifer.statusKnown[:size]
		aquifer.locations = aquifer.locations[:size]
		clear(aquifer.statusKnown)
	}
	r1403FillMaxInt64(aquifer.locations)

	// 原版：preliminarySurfaceLevel 取格网格四角所在的最大地表高度，再加 8，
	// 换算回格坐标得到 maxGridY。高于 maxGridY 的方块直接使用全局流体选择器。
	preliminary := aquifer.preliminarySurfaceLevelRange(
		aquiferGridToBlockXZ(grid.originX, 0), aquiferGridToBlockXZ(grid.originZ, 0),
		aquiferGridToBlockXZ(grid.originX+grid.sizeX-1, 9), aquiferGridToBlockXZ(grid.originZ+grid.sizeZ-1, 9),
	) + 8
	gridY := floorDiv(preliminary+12, 12) + 1
	aquifer.maxGridY = aquiferGridToBlockY(gridY, 11) - 1
	return aquifer
}

// ShouldScheduleFluidUpdate 等价原版 Aquifer.shouldScheduleFluidUpdate()：
// 最近一次 ComputeSubstance 是否判定该方块需要重新调度流体更新。
func (a *Aquifer) ShouldScheduleFluidUpdate() bool {
	return a.shouldScheduleFluidUpdate
}

// preliminarySurfaceLevel 等价原版 NoiseChunk.preliminarySurfaceLevel(x, z)：
// 对 4 格对齐的列求 preliminary_surface_level 密度函数（一个 find_top_surface
// 节点，返回值本身就是方块高度）并取整，结果按列缓存。
func (a *Aquifer) preliminarySurfaceLevel(x, z int) int {
	qx := x >> 2
	qz := z >> 2
	slot := ((qx & 31) << 5) | (qz & 31)
	entry := &a.prelimCache[slot]
	if entry.gen == a.prelimGen && int(entry.x) == qx && int(entry.z) == qz {
		return entry.value
	}
	value := int(math.Floor(a.evaluator.Evaluate(a.preliminary, Context{X: qx << 2, Y: 0, Z: qz << 2})))
	*entry = preliminaryCacheEntry{x: int32(qx), z: int32(qz), gen: a.prelimGen, value: value}
	return value
}

func (a *Aquifer) preliminaryCacheCount() int {
	count := 0
	for i := range a.prelimCache {
		if a.prelimCache[i].gen == a.prelimGen {
			count++
		}
	}
	return count
}

// preliminarySurfaceLevelRange 等价原版 NoiseChunk.preliminarySurfaceLevel
// 的四参数重载：在 [x1, x2] × [z1, z2] 上以 4 为步长取样并取最大值。
func (a *Aquifer) preliminarySurfaceLevelRange(x1, z1, x2, z2 int) int {
	best := math.MinInt32
	for z := z1; z <= z2; z += 4 {
		for x := x1; x <= x2; x += 4 {
			if level := a.preliminarySurfaceLevel(x, z); level > best {
				best = level
			}
		}
	}
	return best
}

// statusAt 等价原版 getAquiferStatus(int)：按格下标取流体状态，带缓存。
func (a *Aquifer) statusAt(index int) fluidStatus {
	if a.statusKnown[index] {
		return a.statuses[index]
	}
	return a.statusAtSlow(index)
}

func (a *Aquifer) statusAtSlow(index int) fluidStatus {
	loc := a.locations[index]
	status := a.computeFluid(aquiferBlockPosX(loc), aquiferBlockPosY(loc), aquiferBlockPosZ(loc))
	a.statuses[index] = status
	a.statusKnown[index] = true
	return status
}

// computeFluid 等价原版 computeFluid(int, int, int)：为一个含水层格求出
// 液面高度与流体类别。它会采样周围 13 个区块的地表高度来校正液面。
func (a *Aquifer) computeFluid(x, y, z int) fluidStatus {
	global := a.picker.computeFluid(x, y, z)
	bestSurface := math.MaxInt32
	top := y + 12
	bottom := y - 12
	foundSurface := false
	for _, offset := range aquiferSamplingOffsets {
		sampleX := x + (offset[0] << 4)
		sampleZ := z + (offset[1] << 4)
		// 原版 euc$c.b(int,int,int)：$11 是 preliminary_surface_level 的原始
		// 返回值，$12=$11+8 才用于流体选择器与高度比较；bestSurface 记录的是
		// **原始 $11**，computeSurfaceLevel 内部再加 8。此前把 +8 后的值同时
		// 当作 bestSurface，导致深度多算 8 格、液面与洪水噪声整体偏移。
		rawSurface := a.preliminarySurfaceLevel(sampleX, sampleZ)
		surface := rawSurface + 8
		center := offset[0] == 0 && offset[1] == 0
		if center && bottom > surface {
			return global
		}
		aboveTop := top > surface
		if aboveTop || center {
			status := a.picker.computeFluid(sampleX, surface, sampleZ)
			if status.at(surface) != fluidAir {
				if center {
					foundSurface = true
				}
				if aboveTop {
					return status
				}
			}
		}
		// 原版 euc$c.b 的 `i = Math.min(i, n)` 在 if 之外：13 个采样点**无条件**
		// 参与 bestSurface 最小值。此前写在 if 内，只统计“高于液面或中心点”
		// 的采样，bestSurface 偏大 → depth 偏大 → 液面/洪水噪声整体偏移，
		// 表现为地下含水层的水缺失或被压实成固体。
		if rawSurface < bestSurface {
			bestSurface = rawSurface
		}
	}
	level := a.computeSurfaceLevel(x, y, z, global, bestSurface, foundSurface)
	return fluidStatus{level: level, kind: a.computeFluidType(x, y, z, global, level)}
}

// computeSurfaceLevel 等价原版 computeSurfaceLevel：结合深暗之域判定与
// fluid_level_floodedness 噪声决定液面高度。
func (a *Aquifer) computeSurfaceLevel(x, y, z int, global fluidStatus, bestSurface int, foundSurface bool) int {
	ctx := Context{X: x, Y: y, Z: z}
	var first, second float64
	if a.isDeepDarkRegion(ctx) {
		first = -1
		second = -1
	} else {
		depth := float64(bestSurface + 8 - y)
		var flooding float64
		if foundSurface {
			flooding = clampedMap(depth, 0, 64, 1, 0)
		}
		noise := clampValue(a.evaluator.Evaluate(a.floodedness, ctx), -1, 1)
		// 原版：Mth.b(f, 1.0, 0.0, -0.3, 0.8) = lerp(inverseLerp(f, 1, 0), -0.3, 0.8)
		inverse := inverseLerp(flooding, 1, 0)
		high := lerpUnclamped(inverse, -0.3, 0.8)
		low := lerpUnclamped(inverse, -0.8, 0.4)
		first = noise - low
		second = noise - high
	}
	if second > 0 {
		return global.level
	}
	if first > 0 {
		return a.computeRandomizedFluidSurfaceLevel(x, y, z, bestSurface)
	}
	return aquiferWayBelowMinY
}

// isDeepDarkRegion 等价原版 OverworldBiomeBuilder.isDeepDarkRegion。
func (a *Aquifer) isDeepDarkRegion(ctx Context) bool {
	return a.evaluator.Evaluate(a.erosion, ctx) < -0.22499999403953552 &&
		a.evaluator.Evaluate(a.depth, ctx) > 0.8999999761581421
}

// computeRandomizedFluidSurfaceLevel 等价原版同名方法：用
// fluid_level_spread 噪声在 40 格高度带内给出确定性的液面扰动。
func (a *Aquifer) computeRandomizedFluidSurfaceLevel(x, y, z, bestSurface int) int {
	cellX := floorDiv(x, 16)
	cellY := floorDiv(y, 40)
	cellZ := floorDiv(z, 16)
	base := cellY*40 + 20
	value := a.evaluator.Evaluate(a.spread, Context{X: cellX, Y: cellY, Z: cellZ}) * 10
	candidate := base + roundToward(value, 3)
	if candidate < bestSurface {
		return candidate
	}
	return bestSurface
}

// computeFluidType 等价原版 computeFluidType：液面足够低时用 lava 噪声决定
// 该格是岩浆还是水。
func (a *Aquifer) computeFluidType(x, y, z int, global fluidStatus, level int) fluidKind {
	kind := global.kind
	if level <= -10 && level != aquiferWayBelowMinY && global.kind != fluidLava {
		ctx := Context{X: floorDiv(x, 64), Y: floorDiv(y, 40), Z: floorDiv(z, 64)}
		if math.Abs(a.evaluator.Evaluate(a.lava, ctx)) > 0.3 {
			kind = fluidLava
		}
	}
	return kind
}

// ComputeSubstance 等价原版 NoiseBasedAquifer.computeSubstance：
//
//   - density > 0：返回 defaultBlock=true，调用方放置 noise_settings.default_block；
//   - 高度高于 maxGridY：直接使用全局流体选择器；
//   - 否则在 4 个最近的含水层格之间按距离加权求压力，决定最终是
//     空气、水还是岩浆（与原版一样，被压实的负密度区域也可能是空气）。
//
// y 必须与 density 对应的方块高度一致。
func (a *Aquifer) ComputeSubstance(x, y, z int, density float64) (kind fluidKind, defaultBlock bool) {
	if a.disabled {
		a.shouldScheduleFluidUpdate = false
		if density > 0 {
			return fluidAir, true
		}
		return a.picker.computeFluid(x, y, z).at(y), false
	}
	if density > 0 {
		a.shouldScheduleFluidUpdate = false
		return fluidAir, true
	}
	global := a.picker.computeFluid(x, y, z)
	if y > a.maxGridY {
		a.shouldScheduleFluidUpdate = false
		return global.at(y), false
	}
	if global.at(y) == fluidLava {
		a.shouldScheduleFluidUpdate = false
		return fluidLava, false
	}

	gridX := blockToAquiferGridXZ(x - 5)
	gridY := blockToAquiferGridY(y + 1)
	gridZ := blockToAquiferGridXZ(z - 5)

	if !a.lastGridValid || a.lastGridX != gridX || a.lastGridY != gridY || a.lastGridZ != gridZ {
		k := 0
		strideZ := a.grid.sizeX
		strideY := a.grid.sizeZ * strideZ
		baseX := ((gridY-1-a.grid.originY)*a.grid.sizeZ+(gridZ-a.grid.originZ))*strideZ + (gridX - a.grid.originX)
		for offsetX := 0; offsetX <= 1; offsetX++ {
			cellX := gridX + offsetX
			baseY := baseX + offsetX
			for offsetY := -1; offsetY <= 1; offsetY++ {
				cellY := gridY + offsetY
				baseZ := baseY
				for offsetZ := 0; offsetZ <= 1; offsetZ++ {
					cellZ := gridZ + offsetZ
					index := baseZ
					baseZ += strideZ
					loc := a.locations[index]
					if loc == math.MaxInt64 {
						rng := a.random.At(cellX, cellY, cellZ)
						loc = aquiferBlockPosKey(
							aquiferGridToBlockXZ(cellX, rng.NextInt(10)),
							aquiferGridToBlockY(cellY, rng.NextInt(9)),
							aquiferGridToBlockXZ(cellZ, rng.NextInt(10)),
						)
						a.locations[index] = loc
					}
					a.cachedCells[k] = aquiferCachedCell{
						px:    int32(aquiferBlockPosX(loc)),
						py:    int32(aquiferBlockPosY(loc)),
						pz:    int32(aquiferBlockPosZ(loc)),
						index: int32(index),
					}
					k++
				}
				baseY += strideY
			}
		}
		a.lastGridX = gridX
		a.lastGridY = gridY
		a.lastGridZ = gridZ
		a.lastGridValid = true
	}

	cells := &a.cachedCells
	d0, d1, d2, d3 := math.MaxInt32, math.MaxInt32, math.MaxInt32, math.MaxInt32
	var i0, i1, i2, i3 int
	for k := 0; k < 12; k++ {
		c := &cells[k]
		dx := int(c.px) - x
		dy := int(c.py) - y
		dz := int(c.pz) - z
		dist := dx*dx + dy*dy + dz*dz
		if dist > d3 {
			continue
		}
		idx := int(c.index)
		if dist <= d0 {
			i3, i2, i1, i0 = i2, i1, i0, idx
			d3, d2, d1, d0 = d2, d1, d0, dist
		} else if dist <= d1 {
			i3, i2, i1 = i2, i1, idx
			d3, d2, d1 = d2, d1, dist
		} else if dist <= d2 {
			i3, i2 = i2, idx
			d3, d2 = d2, dist
		} else {
			i3, d3 = idx, dist
		}
	}

	status1 := a.statusAt(i0)
	diff12 := d1 - d0
	state := status1.at(y)
	// aquiferPressure(a, b) = 1 - float64(b-a)/25:
	//   <= 0  <=>  b-a >= 25
	//   >= -0.76 (aquiferPressureThreshold)  <=>  b-a <= 44
	if diff12 >= 25 {
		if diff12 <= 44 {
			status2 := a.statusAt(i1)
			a.shouldScheduleFluidUpdate = status1 != status2
		} else {
			a.shouldScheduleFluidUpdate = false
		}
		return state, false
	}

	// 水面上方紧邻岩浆时，需要调度流体更新（原版在水与岩浆交界的处理）。
	if state == fluidWater && y-1 < a.picker.threshold {
		a.shouldScheduleFluidUpdate = true
		return state, false
	}

	pressure12 := aquiferPressure(d0, d1)
	cached := math.NaN()
	status2 := a.statusAt(i1)
	p12 := pressure12 * a.calculatePressure(x, y, z, status1, status2, &cached)
	if density+p12 > 0 {
		a.shouldScheduleFluidUpdate = false
		return fluidAir, true
	}

	diff13 := d2 - d0
	diff23 := d2 - d1
	var status3 fluidStatus
	if diff23 <= 44 {
		status3 = a.statusAt(i2)
		if diff13 < 25 {
			pressure13 := aquiferPressure(d0, d2)
			p13 := pressure12 * pressure13 * a.calculatePressure(x, y, z, status1, status3, &cached)
			if density+p13 > 0 {
				a.shouldScheduleFluidUpdate = false
				return fluidAir, true
			}
		}
		if diff23 < 25 {
			pressure23 := aquiferPressure(d1, d2)
			p23 := pressure12 * pressure23 * a.calculatePressure(x, y, z, status2, status3, &cached)
			if density+p23 > 0 {
				a.shouldScheduleFluidUpdate = false
				return fluidAir, true
			}
		}
	}

	neighbourDiffers := status1 != status2
	secondDiffers := diff23 <= 44 && status2 != status3
	thirdDiffers := diff13 <= 44 && status1 != status3
	if neighbourDiffers || secondDiffers || thirdDiffers {
		a.shouldScheduleFluidUpdate = true
	} else if diff13 <= 44 && d3-d0 <= 44 {
		a.shouldScheduleFluidUpdate = status1 != a.statusAt(i3)
	} else {
		a.shouldScheduleFluidUpdate = false
	}
	return state, false
}

// calculatePressure 与 aquiferCalculatePressure 相同，但直接持有 Aquifer 引用，
// 避免 ComputeSubstance 每次构造 barrier 闭包。
func (a *Aquifer) calculatePressure(x, y, z int, first, second fluidStatus, cached *float64) float64 {
	kindA := first.at(y)
	kindB := second.at(y)
	if (kindA == fluidLava && kindB == fluidWater) || (kindA == fluidWater && kindB == fluidLava) {
		return 2
	}
	levelDiff := first.level - second.level
	if levelDiff < 0 {
		levelDiff = -levelDiff
	}
	if levelDiff == 0 {
		return 0
	}
	mid := 0.5 * float64(first.level+second.level)
	distance := float64(y) + 0.5 - mid
	half := float64(levelDiff) / 2
	remaining := half - math.Abs(distance)
	var slope float64
	if distance > 0 {
		value := remaining
		if value > 0 {
			slope = value / 1.5
		} else {
			slope = value / 2.5
		}
	} else {
		value := 3 + remaining
		if value > 0 {
			slope = value / 3
		} else {
			slope = value / 10
		}
	}
	var noiseValue float64
	if slope < -2 || slope > 2 {
		noiseValue = 0
	} else if *cached != *cached {
		*cached = a.evaluator.Evaluate(a.barrier, Context{X: x, Y: y, Z: z})
		noiseValue = *cached
	} else {
		noiseValue = *cached
	}
	return 2 * (noiseValue + slope)
}

var r1403MaxInt64Table = func() [512]int64 {
	var t [512]int64
	for i := range t {
		t[i] = math.MaxInt64
	}
	return t
}()

func r1403FillMaxInt64(dst []int64) {
	n := len(dst)
	if n == 0 {
		return
	}
	copied := copy(dst, r1403MaxInt64Table[:])
	for copied < n {
		copied += copy(dst[copied:], dst[:copied])
	}
}
