//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"
)

// BiomeParameterFileName 是 overworld 多噪声群系参数表的数据文件。
//
// 原版这张表是**代码内建**的（data/minecraft/worldgen/multi_noise_biome_source_parameter_list/
// overworld.json 只有一个 preset 引用），所以由 tools/vgoracle/BiomeParameters.java
// 用反射从官方类导出，坐标是原版的量化 long（float * 10000 截断）。
const BiomeParameterFileName = "data/biome_parameters.json.gz"

// BiomeParameterNetherFileName 是下界五个群系的多噪声参数表。
const BiomeParameterNetherFileName = "data/biome_parameters_nether.json.gz"

func biomeParameterFileName(settingName string) string {
	if settingName == "minecraft:nether" {
		return BiomeParameterNetherFileName
	}
	return BiomeParameterFileName
}

// climateQuantizeScale 是原版 Climate.quantizeCoord 的量化尺度。
const climateQuantizeScale = 10000

// biomeParameterSpan 等价原版 Climate.ParameterSpan（闭区间，量化为 long）。
type biomeParameterSpan struct {
	min int64
	max int64
}

// distance 等价原版 ParameterSpan.distance(long)：
// 落在区间内为 0，否则为到最近端点的距离。
func (s biomeParameterSpan) distance(value int64) int64 {
	return max(s.min-value, value-s.max, 0)
}

// biomeParameterPoint 等价原版 Climate.ParameterPoint。
// 六个维度固定顺序：温度、湿度、大陆性、侵蚀、深度、怪异度。
type biomeParameterPoint struct {
	biome    string
	spans    [6]biomeParameterSpan
	offset   int64
	offsetSq int64
}

// distance 等价原版 ParameterPoint.fitness(TargetPoint)：
// 各维距离的平方和，再加上 offset 的平方。原版用平方距离而不是线性距离，
// 这会让最接近的参数点（而不是各维绝对差之和最小）胜出。
func (p *biomeParameterPoint) distance(target *climateTarget) int64 {
	// 六维固定展开；避免 range/数组边界和函数调用进入最热的群系查询路径。
	g0 := max(p.spans[0].min-target.values[0], target.values[0]-p.spans[0].max, 0)
	g1 := max(p.spans[1].min-target.values[1], target.values[1]-p.spans[1].max, 0)
	g2 := max(p.spans[2].min-target.values[2], target.values[2]-p.spans[2].max, 0)
	g3 := max(p.spans[3].min-target.values[3], target.values[3]-p.spans[3].max, 0)
	g4 := max(p.spans[4].min-target.values[4], target.values[4]-p.spans[4].max, 0)
	g5 := max(p.spans[5].min-target.values[5], target.values[5]-p.spans[5].max, 0)
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + p.offsetSq
}

// climateTarget 等价原版 Climate.TargetPoint（量化后的六维坐标）。
type climateTarget struct {
	values [6]int64
}

// biomeParameterFile 是导出文件的序列化结构。
type biomeParameterFile struct {
	Source        string                 `json:"source"`
	QuantizeScale int                    `json:"quantize_scale"`
	Points        []biomeParameterRecord `json:"points"`
}

// biomeParameterRecord 是导出文件的单条记录。
type biomeParameterRecord struct {
	Biome           string   `json:"biome"`
	Temperature     [2]int64 `json:"temperature"`
	Humidity        [2]int64 `json:"humidity"`
	Continentalness [2]int64 `json:"continentalness"`
	Erosion         [2]int64 `json:"erosion"`
	Depth           [2]int64 `json:"depth"`
	Weirdness       [2]int64 `json:"weirdness"`
	Offset          int64    `json:"offset"`
}

// biomeClimate 是群系气候（原版 worldgen/biome/*.json 中与地表规则相关的字段）。
type biomeClimate struct {
	temperature      float32
	downfall         float32
	hasPrecipitation bool
	// frozen 对应 temperature_modifier = "frozen"，
	// 温度 <= 0 时原版会再用 FROZEN_TEMPERATURE_NOISE 修正（见 coldEnoughToSnow）。
	frozen bool
}

// biomeHeightAdjustedTemperatureLimit 是原版 Biome.getHeightAdjustedTemperature
// 的高度衰减起点。原版这里写的是**常量 80**：Biome 拿不到维度海平面，所以
// 阈值与 sea_level 无关（此前按 seaLevel+17 计算，只在主世界 sea_level=63 时
// 恰好等于 80；下界 sea_level=32 会错算成 49）。
const biomeHeightAdjustedTemperatureLimit = 80

// biomePrecipitation 等价原版 Biome.Precipitation。
type biomePrecipitation uint8

const (
	// biomePrecipitationNone 表示该群系不降水（has_precipitation=false）。
	biomePrecipitationNone biomePrecipitation = iota
	// biomePrecipitationRain 表示降雨。
	biomePrecipitationRain
	// biomePrecipitationSnow 表示降雪。
	biomePrecipitationSnow
)

// String 返回可读名称（测试与诊断输出用）。
func (p biomePrecipitation) String() string {
	switch p {
	case biomePrecipitationRain:
		return "rain"
	case biomePrecipitationSnow:
		return "snow"
	default:
		return "none"
	}
}

// heightAdjustedTemperature 等价原版 Biome.getHeightAdjustedTemperature：
// FROZEN 温度修正器先把噪声暖斑抬到 0.2，再对 y > 80 的方块按
// (TEMP_NOISE * 8 + y - 80) * 0.05 / 40 线性降温（噪声种子 1234/2345/3456
// 见 simplex.go）。原版 SurfaceRules.temperature() 与降水判定都走这条公式。
func (c biomeClimate) heightAdjustedTemperature(x, y, z int) float32 {
	temperature := c.temperature
	if c.frozen {
		// FROZEN：用 FROZEN_TEMPERATURE_NOISE 与 BIOME_INFO_NOISE 划出暖斑，
		// 暖斑内温度回到 0.2（冰冻海洋因此可以降雨/不结冰）。
		scaledX := float64(x)
		scaledZ := float64(z)
		frozen := biomeFrozenTemperatureNoise.Value(scaledX*0.05, scaledZ*0.05, false) * 7
		info := frozen + biomeInfoNoise.Value(scaledX*0.2, scaledZ*0.2, false)
		if info < 0.3 && biomeInfoNoise.Value(scaledX*0.09, scaledZ*0.09, false) < 0.8 {
			temperature = 0.2
		}
	}
	if y > biomeHeightAdjustedTemperatureLimit {
		noise := float32(biomeTemperatureNoise.Value(float64(x)/8, float64(z)/8, false) * 8)
		temperature -= (noise + float32(y) - float32(biomeHeightAdjustedTemperatureLimit)) * 0.05 / 40
	}
	return temperature
}

// coldEnoughToSnow 等价原版 Biome.coldEnoughToSnow：温度严格小于 0.15 时降雪。
func (c biomeClimate) coldEnoughToSnow(x, y, z int) bool {
	return c.heightAdjustedTemperature(x, y, z) < 0.15
}

// precipitation 等价原版 Biome.getPrecipitationAt(BlockPos)：无降水群系恒为
// NONE，其余按 coldEnoughToSnow 给出 SNOW / RAIN。
func (c biomeClimate) precipitation(x, y, z int) biomePrecipitation {
	if !c.hasPrecipitation {
		return biomePrecipitationNone
	}
	if c.coldEnoughToSnow(x, y, z) {
		return biomePrecipitationSnow
	}
	return biomePrecipitationRain
}

// biomeKey 是群系采样缓存的紧凑键（26/12/26 位，等同 BlockPos 打包）。
type biomeKey uint64

func makeBiomeKey(x, y, z int) biomeKey {
	return biomeKey(uint64(uint32(x)&0x3FFFFFF)<<38 |
		uint64(uint32(z)&0x3FFFFFF)<<12 |
		uint64(uint32(y)&0xFFF))
}

func unpackBiomeKey(k biomeKey) (x, y, z int) {
	u := uint64(k)
	x = int(int64(u) >> 38)
	z = int(int64(u<<26) >> 38)
	y = int(int64(u<<52) >> 52)
	return x, y, z
}

// BiomeSource 是 overworld 的多噪声群系源（原版 MultiNoiseBiomeSource）。
//
// 采样语义按 1.21.11 字节码：六个气候密度函数**直接在 quart 坐标上求值**，
// 量化后与参数表逐维比较距离，取距离最小的点（同距离时先出现者优先）。
// 这与原版 ParameterList.findValue 的 R-树等价（原版用暴力实现做同结果校验）。
type BiomeSource struct {
	router   *Router
	points   []biomeParameterPoint
	climates map[string]biomeClimate
	cache    map[biomeKey]uint16
	endCache map[biomeKey]string
	end      bool
	tree     *biomeTree
	// cacheLimit 是 cache 的条目上限（来自性能档位；<=0 用默认值）。
	cacheLimit   int
	climate      [6]*Node
	climateReady bool
	// climate2DMask 标记六个气候函数哪些不依赖 Y 坐标（主世界前 5 维与
	// 下界全部 6 维都不依赖 Y）；depthLinear 标记 depth = y_clamped_gradient + 2D_offset。
	climate2DMask   uint8
	depthLinear     bool
	depthGradNode   *Node
	depthOffsetNode *Node
	// climate2DCache 是按 (quartX, quartZ) 索引的定长直接映射缓存（1024 项，
	// 覆盖 32×32 quart = 8×8 区块），避免同一列 96 个 quartY 重复求值 2D 气候噪声。
	climate2DCache []climate2DEntry
	// l1Cache 是定长无指针 2-way 组相联群系缓存（16384 组 × 2 路 = 32768 条，
	// 约 384 KiB，完全替代热路径 Go map，消除 80+ MB 哈希桶分配与 matchH2 开销）。
	l1Cache []biomeL1Set
	// lastLeaf 记录上次 R-树命中的参数点下标，利用空间局部性为下次查询提供
	// 初始上界（多数相邻 quart 落在同一参数点，距离为 0，直接剪枝整棵树）。
	lastLeaf int
	// fuzzyCell 缓存上次 FuzzyBiomeAt 所在的 (qx, qy, qz) 八个角点抖动向量；
	// BuildSurface 逐列沿 Y 向下扫描时，连续 4 个 Y 共享同一 (qx, qy, qz)，
	// 跳过 75% 的 LCG 哈希计算。
	fuzzyCellValid bool
	fuzzyUniform   bool
	fuzzyQX        int
	fuzzyQY        int
	fuzzyQZ        int
	fuzzyBiomes    [8]string
	fuzzyJitter    [8][3]float64
	// fuzzySeed 是原版 BiomeManager 的模糊群系偏移（SHA-256(level seed)）。
	fuzzySeed int64
}

const (
	climate2DCacheBits = 10 // 1024 entries (32x32 quarts = 8x8 chunks)
	climate2DCacheSize = 1 << climate2DCacheBits
	climate2DCacheMask = climate2DCacheSize - 1

	biomeL1Bits = 14 // 16384 sets × 2 ways = 32768 entries (~384 KiB, zero GC pointers)
	biomeL1Size = 1 << biomeL1Bits
	biomeL1Mask = biomeL1Size - 1
)

type climate2DEntry struct {
	qx, qz       int32
	valid        bool
	zeroDepthIdx int32 // -1: 未计算, -2: 不可短路, >=0: depth<=0 时的精确最优群系下标
	values       [6]int64
	depthOffset  float64
}

type biomeL1Set struct {
	key0, key1 biomeKey
	idx0, idx1 uint16
	flags      uint8 // bit 0: way0 valid, bit 1: way1 valid, bit 2: next evict (0->way0, 1->way1)
}

const rTreeBranch = 6

// biomeRNode 是 64 字节（单缓存行）的 6D R-树节点。
// packed >= 0 表示内部节点：子节点连续存放在 nodes[childStart : childStart+childCount]；
// packed < 0 表示叶子节点：对应的参数点下标为 ^packed。
type biomeRNode struct {
	min         [6]int32
	max         [6]int32
	minOffsetSq int64
	packed      int32
	minPointIdx int32
}

type biomeTree struct {
	points []biomeParameterPoint
	nodes  []biomeRNode
	root   int
	// minDim / maxDim / minOffsetSq 是全表 6D 包围盒与最小偏移平方，用于给出
	// 任意目标点的全局距离下界（例如主世界 depth <= 0 时全局下界为 depth^2）。
	minDim      [6]int64
	maxDim      [6]int64
	minOffsetSq int64
	// uniqueZero[i] 为 true 表示不存在 j < i 且 offset==0 的参数点与点 i 的
	// 6D 包围盒相交；因此一旦点 i 达到全局最小距离下界，点 i 必为全局最优。
	uniqueZero []bool
	// strictUniqueZero[i] 为 true 表示不存在 j < i 且 offset==0 的参数点与点 i
	// 的正宽维度开区间（零宽维度闭区间）相交。
	strictUniqueZero []bool
}

// NewBiomeSource 为给定路由表创建群系源，并加载内嵌的参数表与群系气候数据。
func NewBiomeSource(router *Router) (*BiomeSource, error) {
	data, err := Load()
	if err != nil {
		return nil, err
	}
	if router.setting.Name == "minecraft:end" {
		// 末地使用 TheEndBiomeSource（固定五群系规则），不需要多噪声参数表。
		return &BiomeSource{
			router:    router,
			climates:  data.BiomeClimates(),
			cache:     make(map[biomeKey]uint16),
			endCache:  make(map[biomeKey]string),
			end:       true,
			fuzzySeed: fuzzyBiomeSeed(router.seed),
		}, nil
	}
	fileName := biomeParameterFileName(router.setting.Name)
	points, tree, err := loadBiomeParametersAndTreeCached(fileName)
	if err != nil {
		return nil, err
	}
	climates := data.BiomeClimates()
	if err := validateBiomeParameterClimates(fileName, points, climates); err != nil {
		return nil, err
	}
	isEnd := router.setting.Name == "minecraft:end"
	source := &BiomeSource{
		router:     router,
		points:     points,
		climates:   climates,
		end:        isEnd,
		tree:       tree,
		cacheLimit: router.biomeCacheLimit,
		lastLeaf:   -1,
		fuzzySeed:  fuzzyBiomeSeed(router.seed),
	}
	if isEnd {
		source.endCache = make(map[biomeKey]string)
	} else {
		source.climate2DCache = make([]climate2DEntry, climate2DCacheSize)
		source.l1Cache = make([]biomeL1Set, biomeL1Size)
	}
	// RandomState$NoiseWiringHelper：legacy_random_source=true 时，
	// temperature / vegetation 分别使用 new LegacyRandomSource(世界种子 + 0/1)
	// 与 NormalNoise.createLegacyNetherBiome（顺序八度），并且参数由代码
	// 硬编码为 firstOctave=-7、amplitudes=[1,1]。不能复用注册表里的
	// minecraft:temperature / minecraft:vegetation 参数，否则下界群系分布会错。
	if router.setting.LegacyRandomSource {
		legacyAmplitudes := []float64{1, 1}
		for index, name := range []string{"temperature", "vegetation"} {
			node, ok := router.nodes[name]
			if !ok || node.Noise == "" {
				continue
			}
			node.NoiseRef = NewNormalNoiseLegacyNether(
				newLegacyRandom(router.seed+int64(index)), -7, legacyAmplitudes)
		}
	}
	return source, nil
}

type cachedBiomeParamTree struct {
	once   sync.Once
	points []biomeParameterPoint
	tree   *biomeTree
	err    error
}

var (
	cachedOverworldBiomeParams cachedBiomeParamTree
	cachedNetherBiomeParams    cachedBiomeParamTree
)

func loadBiomeParametersAndTreeCached(fileName string) ([]biomeParameterPoint, *biomeTree, error) {
	var slot *cachedBiomeParamTree
	if fileName == BiomeParameterNetherFileName {
		slot = &cachedNetherBiomeParams
	} else if fileName == BiomeParameterFileName {
		slot = &cachedOverworldBiomeParams
	} else {
		points, err := loadBiomeParameters(fileName)
		if err != nil {
			return nil, nil, err
		}
		return points, newBiomeTree(points), nil
	}
	slot.once.Do(func() {
		points, err := loadBiomeParameters(fileName)
		if err != nil {
			slot.err = err
			return
		}
		slot.points = points
		slot.tree = newBiomeTree(points)
	})
	return slot.points, slot.tree, slot.err
}

// validateBiomeParameterClimates 校验多噪声参数表引用的群系都有气候数据。
// 原版参数表持有 Biome 注册表引用，缺失即加载失败；这里同样 fail-fast，
// 否则 BiomeSource.Climate 会静默回退到零值气候（温度 0、无降水），把
// 地表规则与降水判定改到错误分支上。
func validateBiomeParameterClimates(fileName string, points []biomeParameterPoint, climates map[string]biomeClimate) error {
	for _, point := range points {
		if _, ok := climates[point.biome]; !ok {
			return fmt.Errorf("%s 引用群系 %s，但缺少该群系的气候数据", fileName, point.biome)
		}
	}
	return nil
}

// loadBiomeParameters 读取内嵌的群系参数表。
func loadBiomeParameters(fileName string) ([]biomeParameterPoint, error) {
	compressed, err := dataFiles.ReadFile(fileName)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败：%w", fileName, err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("解压 %s 失败：%w", fileName, err)
	}
	defer reader.Close()
	const maxWorldgenJSONBytes = 64 << 20
	payload, err := io.ReadAll(io.LimitReader(reader, maxWorldgenJSONBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 %s 内容失败：%w", fileName, err)
	}
	var file biomeParameterFile
	if err := json.Unmarshal(payload, &file); err != nil {
		return nil, fmt.Errorf("解析 %s 失败：%w", fileName, err)
	}
	if len(file.Points) == 0 {
		return nil, fmt.Errorf("%s 没有群系参数点", fileName)
	}
	// 参数点是原版 quantizeCoord 的量化坐标；量化尺度不同会让六维距离整体
	// 失真（群系边界漂移），因此必须与代码内的 Climate 量化尺度一致。
	if file.QuantizeScale != 0 && file.QuantizeScale != climateQuantizeScale {
		return nil, fmt.Errorf("%s 的量化尺度是 %d，期望 %d", fileName, file.QuantizeScale, climateQuantizeScale)
	}
	points := make([]biomeParameterPoint, len(file.Points))
	for i, record := range file.Points {
		points[i] = biomeParameterPoint{
			biome: qualify(record.Biome),
			spans: [6]biomeParameterSpan{
				{min: record.Temperature[0], max: record.Temperature[1]},
				{min: record.Humidity[0], max: record.Humidity[1]},
				{min: record.Continentalness[0], max: record.Continentalness[1]},
				{min: record.Erosion[0], max: record.Erosion[1]},
				{min: record.Depth[0], max: record.Depth[1]},
				{min: record.Weirdness[0], max: record.Weirdness[1]},
			},
			offset:   record.Offset,
			offsetSq: record.Offset * record.Offset,
		}
	}
	return points, nil
}

// possibleBiomes 返回当前维度 BiomeSource 可产生的群系集合（按参数表顺序），
// 对应原版 BiomeSource.possibleBiomes()，供 FeatureSorter 建立 sources。
func (b *BiomeSource) possibleBiomes() []string {
	if b.end {
		return []string{
			"minecraft:the_end", "minecraft:end_barrens", "minecraft:end_highlands",
			"minecraft:end_midlands", "minecraft:small_end_islands",
		}
	}
	result := make([]string, 0, len(b.points))
	seen := make(map[string]struct{}, len(b.points))
	for _, point := range b.points {
		if _, ok := seen[point.biome]; ok {
			continue
		}
		seen[point.biome] = struct{}{}
		result = append(result, point.biome)
	}
	return result
}

// cloneFor 为并行会话复制群系源：参数点/R-树/气候表只读共享，
// cache 与其中的 router/evaluator 指向新会话，避免并发写同一张缓存。
func (b *BiomeSource) cloneFor(router *Router) *BiomeSource {
	cloned := &BiomeSource{
		router:     router,
		points:     b.points,
		climates:   b.climates,
		end:        b.end,
		tree:       b.tree,
		cacheLimit: b.cacheLimit,
		lastLeaf:   -1,
		fuzzySeed:  b.fuzzySeed,
	}
	if b.end {
		cloned.endCache = make(map[biomeKey]string)
	} else {
		cloned.climate2DCache = make([]climate2DEntry, climate2DCacheSize)
		cloned.l1Cache = make([]biomeL1Set, biomeL1Size)
	}
	return cloned
}

// biomeCacheLimit 是单个会话群系采样缓存的条目上限。群系结果只取决于
// quart 坐标与世界种子，跨区块复用始终正确；保留缓存能让 3×3 邻域地物
// 与连续区块共享邻居列的查询结果（群系查询是整块生成的最热路径之一）。
// 超过上限时整体清空，内存占用有明确上限。
const biomeCacheLimit = 200000

// ResetCache 在缓存过大时清空群系采样缓存。不同区块并行生成时为每个
// 会话调用；已缓存的值本身是确定性的，清空不影响结果。
func (b *BiomeSource) ResetCache() {
	if b == nil {
		return
	}
	limit := b.cacheLimit
	if limit <= 0 {
		limit = biomeCacheLimit
	}
	if len(b.cache) >= limit {
		clear(b.cache)
	}
	if len(b.endCache) >= limit {
		clear(b.endCache)
	}
}

// Climate 返回指定群系的气候数据。未登记的群系返回零值（温度 0、无降水）。
func (b *BiomeSource) Climate(name string) biomeClimate {
	if b == nil || b.climates == nil {
		return biomeClimate{}
	}
	return b.climates[qualify(name)]
}

// nodeDependsOnY 报告密度函数节点的值是否可能随 Y 坐标变化。
// 用于识别 2D 气候函数（主世界前 5 维及下界全 6 维均不依赖 Y），使同一列的
// 96 个 quartY 共享一次 2D 噪声求值。
func nodeDependsOnY(node *Node) bool {
	if node == nil {
		return false
	}
	kind := node.Kind
	if kind == nodeUnknown {
		kind = nodeKindOf(node.Type)
	}
	switch kind {
	case nodeConstant, nodeBlendAlpha, nodeBlendOffset, nodeEndIslands, nodeFlatCache, nodeShiftA, nodeShiftB:
		return false
	case nodeCoordinate:
		return node.RefName == "minecraft:y"
	case nodeYClampedGradient, nodeOldBlendedNoise, nodeFindTopSurface, nodeShift:
		return true
	case nodeNoise:
		return node.YScale != 0
	case nodeShiftedNoise:
		if node.YScale != 0 {
			return true
		}
		for _, child := range node.Children {
			if nodeDependsOnY(child) {
				return true
			}
		}
		return false
	case nodeSpline:
		if node.Spline == nil {
			return false
		}
		return splineDependsOnY(node.Spline)
	default:
		for _, child := range node.Children {
			if nodeDependsOnY(child) {
				return true
			}
		}
		return false
	}
}

func splineDependsOnY(spline *Spline) bool {
	if spline == nil {
		return false
	}
	if nodeDependsOnY(spline.Coordinate) {
		return true
	}
	for i := range spline.Points {
		if spline.Points[i].Sub != nil && splineDependsOnY(spline.Points[i].Sub) {
			return true
		}
	}
	return false
}

// climateNodes 返回六个气候密度函数节点；节点在整个会话内不变，首次
// 查询后缓存指针并分析 Y 依赖性，避免 BiomeAt 每次采样都做 map 查找。
func (b *BiomeSource) climateNodes() *[6]*Node {
	if b.climateReady {
		return &b.climate
	}
	names := [6]string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"}
	var mask uint8
	for i, name := range names {
		node, ok := b.router.nodes[name]
		if !ok {
			panic("vanilla: 噪声路由表缺少气候项 " + name)
		}
		b.climate[i] = node
		if !nodeDependsOnY(node) {
			mask |= 1 << uint(i)
		}
	}
	b.climate2DMask = mask
	// 检测 depth = add(y_clamped_gradient, 2D_offset) 形式（主世界标准结构）。
	if mask&(1<<4) == 0 {
		depthNode := b.climate[4]
		dk := depthNode.Kind
		if dk == nodeUnknown {
			dk = nodeKindOf(depthNode.Type)
		}
		if dk == nodeAdd && len(depthNode.Children) == 2 {
			c0, c1 := depthNode.Children[0], depthNode.Children[1]
			k0, k1 := c0.Kind, c1.Kind
			if k0 == nodeUnknown {
				k0 = nodeKindOf(c0.Type)
			}
			if k1 == nodeUnknown {
				k1 = nodeKindOf(c1.Type)
			}
			if k0 == nodeYClampedGradient && !nodeDependsOnY(c1) {
				b.depthLinear = true
				b.depthGradNode = c0
				b.depthOffsetNode = c1
			} else if k1 == nodeYClampedGradient && !nodeDependsOnY(c0) {
				b.depthLinear = true
				b.depthGradNode = c1
				b.depthOffsetNode = c0
			}
		}
	}
	b.climateReady = true
	return &b.climate
}

// sample 在 quart 坐标上求值六个气候函数并量化。
// 原版 Climate.Sampler.sample 先把 quart 坐标左移 2 变成方块坐标
// （QuartPos.fromQuart），再对这些方块坐标求值。
func (b *BiomeSource) sample(nodes *[6]*Node, quartX, quartY, quartZ int) climateTarget {
	target, _ := b.r2102SampleWithEntry(nodes, quartX, quartY, quartZ)
	return target
}

func (b *BiomeSource) r2102SampleWithEntry(nodes *[6]*Node, quartX, quartY, quartZ int) (climateTarget, *climate2DEntry) {
	if len(b.climate2DCache) == climate2DCacheSize && b.climate2DMask != 0 {
		slot := ((quartX & 31) << 5) | (quartZ & 31)
		entry := &b.climate2DCache[slot]
		if !entry.valid || int(entry.qx) != quartX || int(entry.qz) != quartZ {
			ctx2D := Context{X: quartX << 2, Y: 0, Z: quartZ << 2}
			eval := b.router.evaluator
			if b.climate2DMask == 0x2F && b.depthLinear {
				entry.values[0] = quantizeCoord(eval.Evaluate(nodes[0], ctx2D))
				entry.values[1] = quantizeCoord(eval.Evaluate(nodes[1], ctx2D))
				entry.values[2] = quantizeCoord(eval.Evaluate(nodes[2], ctx2D))
				entry.values[3] = quantizeCoord(eval.Evaluate(nodes[3], ctx2D))
				entry.values[5] = quantizeCoord(eval.Evaluate(nodes[5], ctx2D))
				entry.depthOffset = eval.Evaluate(b.depthOffsetNode, ctx2D)
			} else {
				for i := 0; i < 6; i++ {
					if b.climate2DMask&(1<<uint(i)) != 0 {
						entry.values[i] = quantizeCoord(eval.Evaluate(nodes[i], ctx2D))
					}
				}
				if b.depthLinear {
					entry.depthOffset = eval.Evaluate(b.depthOffsetNode, ctx2D)
				}
			}
			entry.qx = int32(quartX)
			entry.qz = int32(quartZ)
			entry.zeroDepthIdx = -1
			entry.valid = true
		}
		var target climateTarget
		target.values = entry.values
		if b.climate2DMask == 0x3F {
			return target, entry
		}
		if b.depthLinear {
			g := b.depthGradNode
			depthVal := clampedMap(float64(quartY<<2), g.FromY, g.ToY, g.FromValue, g.ToValue) + entry.depthOffset
			target.values[4] = quantizeCoord(depthVal)
			if b.climate2DMask == 0x2F { // 0,1,2,3,5 均为 2D，4 为 depthLinear
				return target, entry
			}
		}
		ctx := Context{X: quartX << 2, Y: quartY << 2, Z: quartZ << 2}
		eval := b.router.evaluator
		for i := 0; i < 6; i++ {
			if b.climate2DMask&(1<<uint(i)) == 0 && !(i == 4 && b.depthLinear) {
				target.values[i] = quantizeCoord(eval.Evaluate(nodes[i], ctx))
			}
		}
		return target, entry
	}
	ctx := Context{X: quartX << 2, Y: quartY << 2, Z: quartZ << 2}
	var target climateTarget
	for i := range nodes {
		target.values[i] = quantizeCoord(b.router.evaluator.Evaluate(nodes[i], ctx))
	}
	return target, nil
}

func biomeL1Slot(key biomeKey) uint64 {
	// 乘法混合坐标位，避免按列/按行访问时 L1 槽位冲突。
	h := uint64(key) * 0x9e3779b97f4a7c15
	return (h >> (64 - biomeL1Bits)) & biomeL1Mask
}

// BiomeAt 返回给定 quart 坐标处的群系注册名（原版 MultiNoiseBiomeSource.getNoiseBiome）。
func (b *BiomeSource) BiomeAt(quartX, quartY, quartZ int) string {
	key := makeBiomeKey(quartX, quartY, quartZ)
	if !b.end && len(b.l1Cache) == biomeL1Size {
		set := &b.l1Cache[biomeL1Slot(key)]
		f := set.flags
		if f&1 != 0 && set.key0 == key {
			if f&4 == 0 {
				set.flags = f | 4
			}
			return b.points[set.idx0].biome
		}
		if f&2 != 0 && set.key1 == key {
			if f&4 != 0 {
				set.flags = f &^ 4
			}
			return b.points[set.idx1].biome
		}
		nodes := b.climateNodes()
		target, entry := b.r2102SampleWithEntry(nodes, quartX, quartY, quartZ)
		best := -1
		if entry != nil && b.climate2DMask == 0x2F && b.depthLinear && target.values[4] <= 0 &&
			b.tree != nil && b.tree.minDim[4] >= 0 {
			if entry.zeroDepthIdx >= 0 {
				best = int(entry.zeroDepthIdx)
			} else if entry.zeroDepthIdx == -1 {
				zeroTarget := target
				zeroTarget.values[4] = 0
				zBest := b.queryTree(&zeroTarget)
				if b.points[zBest].spans[4].min == 0 {
					entry.zeroDepthIdx = int32(zBest)
					best = zBest
				} else {
					entry.zeroDepthIdx = -2
				}
			}
		}
		if best < 0 {
			best = b.queryTree(&target)
		}
		b.lastLeaf = best
		if f&1 == 0 || (f&2 != 0 && f&4 == 0) {
			set.key0 = key
			set.idx0 = uint16(best)
			set.flags = f | 1 | 4
		} else {
			set.key1 = key
			set.idx1 = uint16(best)
			set.flags = (f | 2) &^ 4
		}
		return b.points[best].biome
	}
	if b.end {
		if b.endCache == nil {
			b.endCache = make(map[biomeKey]string)
		}
		if name, ok := b.endCache[key]; ok {
			return name
		}
		name := endBiomeAt(b.router.seed, quartX, quartZ)
		b.endCache[key] = name
		return name
	}
	if b.cache != nil {
		if index, ok := b.cache[key]; ok {
			return b.points[index].biome
		}
	} else {
		b.cache = make(map[biomeKey]uint16)
	}
	nodes := b.climateNodes()
	target := b.sample(nodes, quartX, quartY, quartZ)
	best := b.queryTree(&target)
	b.lastLeaf = best
	b.cache[key] = uint16(best)
	return b.points[best].biome
}

func (b *BiomeSource) queryTree(target *climateTarget) int {
	if b.tree == nil {
		best := 0
		bestDistance := int64(math.MaxInt64)
		for i := range b.points {
			if distance := b.points[i].distance(target); distance < bestDistance {
				best = i
				bestDistance = distance
			}
		}
		return best
	}
	return b.tree.queryWithHint(target, b.lastLeaf)
}

// Router 返回群系源绑定的路由表（用于清理求值器中转缓存）。
func (b *BiomeSource) Router() *Router {
	if b == nil {
		return nil
	}
	return b.router
}

// BiomeAtBlock 返回该方块坐标所属的群系（按原版 4 格对齐规则取 quart 坐标）。
func (b *BiomeSource) BiomeAtBlock(x, y, z int) string {
	return b.BiomeAt(blockToQuart(x), blockToQuart(y), blockToQuart(z))
}

// PrecipitationAt 返回方块坐标处的降水类型，等价原版 Biome.getPrecipitationAt：
// 先取该位置所属群系的气候（原版 Level.getBiome 走 quart 网格群系，不经
// BiomeManager 的模糊偏移），再按 has_precipitation 与 coldEnoughToSnow 判定。
// 与 internal/world 的静态降水表不同，这里包含 FROZEN 温度修正器与高度降温
// （海拔越高越容易降雪）。
func (b *BiomeSource) PrecipitationAt(x, y, z int) biomePrecipitation {
	return b.Climate(b.BiomeAtBlock(x, y, z)).precipitation(x, y, z)
}

type rTreeBuildItem struct {
	min         [7]int64 // 0..5 = climate spans, 6 = offset
	max         [7]int64
	minOffsetSq int64
	minPointIdx int32
	pointIdx    int32 // >= 0 for leaf, -1 for internal
	children    []rTreeBuildItem
}

func newBiomeTree(points []biomeParameterPoint) *biomeTree {
	if len(points) == 0 {
		return nil
	}
	for i := range points {
		points[i].offsetSq = points[i].offset * points[i].offset
	}
	items := make([]rTreeBuildItem, len(points))
	for i := range points {
		p := &points[i]
		item := rTreeBuildItem{
			minOffsetSq: p.offsetSq,
			minPointIdx: int32(i),
			pointIdx:    int32(i),
		}
		for d := 0; d < 6; d++ {
			item.min[d] = p.spans[d].min
			item.max[d] = p.spans[d].max
		}
		item.min[6] = p.offset
		item.max[6] = p.offset
		items[i] = item
	}
	rootItem := buildRTreeItem(items)
	tree := &biomeTree{
		points: points,
		nodes:  make([]biomeRNode, 0, len(points)+len(points)/3+16),
	}
	// 根放在 nodes[0]，内部节点子节点连续扁平展开，最大化硬件预取与缓存命中率。
	tree.nodes = append(tree.nodes, rTreeItemToNode(&rootItem))
	tree.flattenChildren(0, &rootItem)
	tree.root = 0
	for d := 0; d < 6; d++ {
		tree.minDim[d] = rootItem.min[d]
		tree.maxDim[d] = rootItem.max[d]
	}
	tree.minOffsetSq = rootItem.minOffsetSq
	tree.computeUniqueZero()
	return tree
}

func rTreeItemToNode(item *rTreeBuildItem) biomeRNode {
	n := biomeRNode{
		minOffsetSq: item.minOffsetSq,
		minPointIdx: item.minPointIdx,
	}
	for d := 0; d < 6; d++ {
		n.min[d] = int32(item.min[d])
		n.max[d] = int32(item.max[d])
	}
	if item.pointIdx >= 0 {
		n.packed = ^item.pointIdx
	}
	return n
}

func (t *biomeTree) flattenChildren(nodeIdx int, item *rTreeBuildItem) {
	if len(item.children) == 0 {
		return
	}
	start := len(t.nodes)
	count := len(item.children)
	for i := range item.children {
		t.nodes = append(t.nodes, rTreeItemToNode(&item.children[i]))
	}
	t.nodes[nodeIdx].packed = int32(start<<4) | int32(count)
	for i := range item.children {
		if len(item.children[i].children) > 0 {
			t.flattenChildren(start+i, &item.children[i])
		}
	}
}

// buildRTreeItem 按原版 Climate.RTree.build 的 7D 最小周长切分策略自底向上构建
// 6 叉 R-树：尝试全部 7 维的中点排序并选出分桶包围盒周长之和最小的维度，
// 使原版网格状气候参数表的兄弟子树几乎不重叠。
func buildRTreeItem(items []rTreeBuildItem) rTreeBuildItem {
	if len(items) == 1 {
		return items[0]
	}
	if len(items) <= rTreeBranch {
		return mergeRTreeItems(items)
	}
	bucketSize := rTreeBranch
	for bucketSize*rTreeBranch < len(items) {
		bucketSize *= rTreeBranch
	}
	bestDim := 0
	bestCost := int64(math.MaxInt64)
	for d := 0; d < 7; d++ {
		sortRTreeByDim(items, d)
		cost := bucketSplitCost(items, bucketSize)
		if cost < bestCost {
			bestCost = cost
			bestDim = d
		}
	}
	if bestDim != 6 {
		sortRTreeByDim(items, bestDim)
	}
	children := make([]rTreeBuildItem, 0, rTreeBranch)
	for start := 0; start < len(items); start += bucketSize {
		end := start + bucketSize
		if end > len(items) {
			end = len(items)
		}
		children = append(children, buildRTreeItem(items[start:end]))
	}
	return mergeRTreeItems(children)
}

func sortRTreeByDim(items []rTreeBuildItem, dim int) {
	slices.SortFunc(items, func(a, b rTreeBuildItem) int {
		ca := a.min[dim] + a.max[dim]
		cb := b.min[dim] + b.max[dim]
		if ca != cb {
			return cmp.Compare(ca, cb)
		}
		return cmp.Compare(a.minPointIdx, b.minPointIdx)
	})
}

func bucketSplitCost(items []rTreeBuildItem, bucketSize int) int64 {
	var total int64
	for start := 0; start < len(items); start += bucketSize {
		end := start + bucketSize
		if end > len(items) {
			end = len(items)
		}
		bMin := items[start].min
		bMax := items[start].max
		for i := start + 1; i < end; i++ {
			for d := 0; d < 7; d++ {
				if items[i].min[d] < bMin[d] {
					bMin[d] = items[i].min[d]
				}
				if items[i].max[d] > bMax[d] {
					bMax[d] = items[i].max[d]
				}
			}
		}
		var cost int64
		for d := 0; d < 7; d++ {
			cost += bMax[d] - bMin[d]
		}
		total += cost
	}
	return total
}

func mergeRTreeItems(children []rTreeBuildItem) rTreeBuildItem {
	merged := rTreeBuildItem{
		min:         children[0].min,
		max:         children[0].max,
		minOffsetSq: children[0].minOffsetSq,
		minPointIdx: children[0].minPointIdx,
		pointIdx:    -1,
		children:    children,
	}
	for i := 1; i < len(children); i++ {
		c := &children[i]
		for d := 0; d < 7; d++ {
			if c.min[d] < merged.min[d] {
				merged.min[d] = c.min[d]
			}
			if c.max[d] > merged.max[d] {
				merged.max[d] = c.max[d]
			}
		}
		if c.minOffsetSq < merged.minOffsetSq {
			merged.minOffsetSq = c.minOffsetSq
		}
		if c.minPointIdx < merged.minPointIdx {
			merged.minPointIdx = c.minPointIdx
		}
	}
	return merged
}

// computeUniqueZero 利用刚建好的 R-树预计算每个 offset==0 参数点的无重叠标记：
// 当 lastLeaf 命中且距离为 0 时，若不存在更小下标的零偏移重叠点，可直接跳过整棵树。
func (t *biomeTree) computeUniqueZero() {
	n := len(t.points)
	t.uniqueZero = make([]bool, n)
	t.strictUniqueZero = make([]bool, n)
	for i := range t.points {
		p := &t.points[i]
		if p.offset != 0 {
			continue
		}
		var pMin, pMax [6]int32
		for d := 0; d < 6; d++ {
			pMin[d] = int32(p.spans[d].min)
			pMax[d] = int32(p.spans[d].max)
		}
		if !t.hasEarlierZeroOverlap(t.root, &pMin, &pMax, int32(i), false) {
			t.uniqueZero[i] = true
			t.strictUniqueZero[i] = true
		} else if !t.hasEarlierZeroOverlap(t.root, &pMin, &pMax, int32(i), true) {
			t.strictUniqueZero[i] = true
		}
	}
}

func (t *biomeTree) hasEarlierZeroOverlap(nodeIdx int, pMin, pMax *[6]int32, limitIdx int32, strict bool) bool {
	node := &t.nodes[nodeIdx]
	if node.minOffsetSq > 0 || node.minPointIdx >= limitIdx {
		return false
	}
	if strict {
		for d := 0; d < 6; d++ {
			if pMin[d] == pMax[d] {
				if node.max[d] < pMin[d] || node.min[d] > pMax[d] {
					return false
				}
			} else if node.max[d] <= pMin[d] || node.min[d] >= pMax[d] {
				return false
			}
		}
	} else {
		for d := 0; d < 6; d++ {
			if node.max[d] < pMin[d] || node.min[d] > pMax[d] {
				return false
			}
		}
	}
	if node.packed < 0 {
		return ^node.packed < limitIdx
	}
	start := int(node.packed >> 4)
	count := int(node.packed & 0xF)
	for i := 0; i < count; i++ {
		if t.hasEarlierZeroOverlap(start+i, pMin, pMax, limitIdx, strict) {
			return true
		}
	}
	return false
}

func (t *biomeTree) globalMinDistance(target *climateTarget) int64 {
	g0 := max(t.minDim[0]-target.values[0], target.values[0]-t.maxDim[0], 0)
	g1 := max(t.minDim[1]-target.values[1], target.values[1]-t.maxDim[1], 0)
	g2 := max(t.minDim[2]-target.values[2], target.values[2]-t.maxDim[2], 0)
	g3 := max(t.minDim[3]-target.values[3], target.values[3]-t.maxDim[3], 0)
	g4 := max(t.minDim[4]-target.values[4], target.values[4]-t.maxDim[4], 0)
	g5 := max(t.minDim[5]-target.values[5], target.values[5]-t.maxDim[5], 0)
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + t.minOffsetSq
}

func (t *biomeTree) queryWithHint(target *climateTarget, hint int) int {
	if t == nil || target == nil || len(t.nodes) == 0 {
		return 0
	}
	best := 0
	bestDistance := int64(math.MaxInt64)
	if hint >= 0 && hint < len(t.points) {
		p := &t.points[hint]
		dist := p.distance(target)
		best = hint
		bestDistance = dist
		if p.offsetSq == t.minOffsetSq && dist == t.globalMinDistance(target) {
			if t.uniqueZero[hint] {
				return hint
			}
			if t.strictUniqueZero[hint] {
				strictInside := true
				for d := 0; d < 6; d++ {
					sMin, sMax := p.spans[d].min, p.spans[d].max
					if sMin == sMax {
						continue
					}
					v := target.values[d]
					if v < t.minDim[d] {
						v = t.minDim[d]
					} else if v > t.maxDim[d] {
						v = t.maxDim[d]
					}
					if v <= sMin || v >= sMax {
						strictInside = false
						break
					}
				}
				if strictInside {
					return hint
				}
			}
		}
	}
	t.query(t.root, target, &best, &bestDistance)
	return best
}

func (t *biomeTree) query(node int, target *climateTarget, best *int, bestDistance *int64) {
	if node < 0 || node >= len(t.nodes) {
		return
	}
	entry := &t.nodes[node]
	lower := entry.boxDistance(target)
	if lower > *bestDistance || (lower == *bestDistance && int(entry.minPointIdx) >= *best) {
		return
	}
	t.queryLower(node, target, best, bestDistance)
}

func (t *biomeTree) queryLower(nodeIdx int, target *climateTarget, best *int, bestDistance *int64) {
	if t == nil || nodeIdx < 0 || nodeIdx >= len(t.nodes) {
		return
	}
	entry := &t.nodes[nodeIdx]
	if entry.packed < 0 {
		pointIdx := int(^entry.packed)
		dist := entry.boxDistance(target)
		if dist < *bestDistance || (dist == *bestDistance && pointIdx < *best) {
			*best = pointIdx
			*bestDistance = dist
		}
		return
	}
	start := int(entry.packed >> 4)
	count := int(entry.packed & 0xF)
	if start < 0 || count < 0 || start+count > len(t.nodes) {
		return
	}
	children := t.nodes[start : start+count]

	var childDist [rTreeBranch]int64
	var order [rTreeBranch]int
	active := 0
	bd := *bestDistance
	bi := *best
	for i := 0; i < count; i++ {
		c := &children[i]
		d, pruned := c.boxDistancePruned(target, bd, bi)
		if pruned {
			continue
		}
		// 叶子直接更新最优值，减少一次递归压栈。
		if c.packed < 0 {
			pointIdx := int(^c.packed)
			if d < bd || (d == bd && pointIdx < bi) {
				bd = d
				bi = pointIdx
				*bestDistance = d
				*best = pointIdx
			}
			continue
		}
		// 插入排序维持按距离下界升序，最多 6 个元素。
		pos := active
		for pos > 0 && childDist[pos-1] > d {
			childDist[pos] = childDist[pos-1]
			order[pos] = order[pos-1]
			pos--
		}
		childDist[pos] = d
		order[pos] = start + i
		active++
	}
	for i := 0; i < active; i++ {
		d := childDist[i]
		bd = *bestDistance
		if d > bd {
			break
		}
		idx := order[i]
		if d == bd && int(t.nodes[idx].minPointIdx) >= *best {
			continue
		}
		t.queryLower(idx, target, best, bestDistance)
	}
}

func (e *biomeRNode) boxDistancePruned(target *climateTarget, bestDist int64, bestIdx int) (int64, bool) {
	tiePrune := int(e.minPointIdx) >= bestIdx
	d := e.minOffsetSq
	if d > bestDist || (d == bestDist && tiePrune) {
		return d, true
	}
	t0 := target.values[0]
	if g := max(int64(e.min[0])-t0, t0-int64(e.max[0]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	t1 := target.values[1]
	if g := max(int64(e.min[1])-t1, t1-int64(e.max[1]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	t2 := target.values[2]
	if g := max(int64(e.min[2])-t2, t2-int64(e.max[2]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	t3 := target.values[3]
	if g := max(int64(e.min[3])-t3, t3-int64(e.max[3]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	t4 := target.values[4]
	if g := max(int64(e.min[4])-t4, t4-int64(e.max[4]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	t5 := target.values[5]
	if g := max(int64(e.min[5])-t5, t5-int64(e.max[5]), 0); g != 0 {
		d += g * g
		if d > bestDist || (d == bestDist && tiePrune) {
			return d, true
		}
	}
	return d, false
}

func (e *biomeRNode) boxDistance(target *climateTarget) int64 {
	t0, t1, t2 := target.values[0], target.values[1], target.values[2]
	t3, t4, t5 := target.values[3], target.values[4], target.values[5]
	g0 := max(int64(e.min[0])-t0, t0-int64(e.max[0]), 0)
	g1 := max(int64(e.min[1])-t1, t1-int64(e.max[1]), 0)
	g2 := max(int64(e.min[2])-t2, t2-int64(e.max[2]), 0)
	g3 := max(int64(e.min[3])-t3, t3-int64(e.max[3]), 0)
	g4 := max(int64(e.min[4])-t4, t4-int64(e.max[4]), 0)
	g5 := max(int64(e.min[5])-t5, t5-int64(e.max[5]), 0)
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + e.minOffsetSq
}

// fuzzyBiomeSeed 等价 BiomeManager.getFuzzyOffset(seed)：
// Guava Hashing.sha256().hashLong(seed) 的 SHA-256（seed 按小端 8 字节输入）；
// HashCode.asLong() 再按小端读取前 8 字节。
func fuzzyBiomeSeed(seed int64) int64 {
	var input [8]byte
	binary.LittleEndian.PutUint64(input[:], uint64(seed))
	sum := sha256.Sum256(input[:])
	return int64(binary.LittleEndian.Uint64(sum[:8]))
}

// FuzzyBiomeAt 复刻 BiomeManager.getBiome(BlockPos)：SurfaceSystem 的地表规则
// 使用带随机偏移的模糊群系，而不是直接使用 BiomeSource 的 quart 网格。
// 它从方块坐标周围 8 个 quart 角点中选出加权距离最近的一个，再返回该角点的
// 原始群系。坐标、抖动与哈希顺序按 1.21.11 字节码复刻。
func (b *BiomeSource) FuzzyBiomeAt(x, y, z int) string {
	x0, y0, z0 := x-2, y-2, z-2
	qx, qy, qz := x0>>2, y0>>2, z0>>2
	if !b.fuzzyCellValid || b.fuzzyQX != qx || b.fuzzyQY != qy || b.fuzzyQZ != qz {
		first := b.BiomeAt(qx, qy, qz)
		b.fuzzyBiomes[0] = first
		uniform := true
		for i := 1; i < 8; i++ {
			cx := qx + ((i >> 2) & 1)
			cy := qy + ((i >> 1) & 1)
			cz := qz + (i & 1)
			biome := b.BiomeAt(cx, cy, cz)
			b.fuzzyBiomes[i] = biome
			if biome != first {
				uniform = false
			}
		}
		b.fuzzyQX, b.fuzzyQY, b.fuzzyQZ = qx, qy, qz
		b.fuzzyUniform = uniform
		b.fuzzyCellValid = true
		if !uniform {
			seed := b.fuzzySeed
			for i := 0; i < 8; i++ {
				cx := qx + ((i >> 2) & 1)
				cy := qy + ((i >> 1) & 1)
				cz := qz + (i & 1)
				value := seed
				value = lcgNext(value, int64(cx))
				value = lcgNext(value, int64(cy))
				value = lcgNext(value, int64(cz))
				value = lcgNext(value, int64(cx))
				value = lcgNext(value, int64(cy))
				value = lcgNext(value, int64(cz))
				b.fuzzyJitter[i][0] = fuzzyJitter(value)
				value = lcgNext(value, seed)
				b.fuzzyJitter[i][1] = fuzzyJitter(value)
				value = lcgNext(value, seed)
				b.fuzzyJitter[i][2] = fuzzyJitter(value)
			}
		}
	}
	if b.fuzzyUniform {
		return b.fuzzyBiomes[0]
	}
	dx := float64(x0&3) * 0.25
	dy := float64(y0&3) * 0.25
	dz := float64(z0&3) * 0.25
	dx1 := dx - 1
	dy1 := dy - 1
	dz1 := dz - 1
	j := &b.fuzzyJitter
	best := 0
	tx := dx + j[0][0]
	ty := dy + j[0][1]
	tz := dz + j[0][2]
	bestDistance := tz*tz + ty*ty + tx*tx

	tx = dx + j[1][0]
	ty = dy + j[1][1]
	tz = dz1 + j[1][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 1, d
	}
	tx = dx + j[2][0]
	ty = dy1 + j[2][1]
	tz = dz + j[2][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 2, d
	}
	tx = dx + j[3][0]
	ty = dy1 + j[3][1]
	tz = dz1 + j[3][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 3, d
	}
	tx = dx1 + j[4][0]
	ty = dy + j[4][1]
	tz = dz + j[4][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 4, d
	}
	tx = dx1 + j[5][0]
	ty = dy + j[5][1]
	tz = dz1 + j[5][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 5, d
	}
	tx = dx1 + j[6][0]
	ty = dy1 + j[6][1]
	tz = dz + j[6][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best, bestDistance = 6, d
	}
	tx = dx1 + j[7][0]
	ty = dy1 + j[7][1]
	tz = dz1 + j[7][2]
	if d := tz*tz + ty*ty + tx*tx; d < bestDistance {
		best = 7
	}
	return b.fuzzyBiomes[best&7]
}

func lcgNext(seed, salt int64) int64 {
	seed *= seed*6364136223846793005 + 1442695040888963407
	return seed + salt
}

func fuzzyJitter(value int64) float64 {
	// 1024 是 2 的幂，二进制补码下 (value>>24)&1023 与 Math.floorMod(value>>24, 1024) 逐位一致。
	f := float64((value>>24)&1023) / 1024
	return (f - 0.5) * 0.9
}

func squareFloat(value float64) float64 { return value * value }

// endBiomeAt 复刻 TheEndBiomeSource.getNoiseBiome 的群系选择。
// 原版按 section 中心（(section*2+1)*8）采样 end_islands，而不是直接
// 使用 quart 转出的方块坐标；两者会在 section 内部产生不同的群系边界。
func endBiomeAt(seed int64, quartX, quartZ int) string {
	blockX := quartX * 4
	blockZ := quartZ * 4
	sectionX := blockX >> 4
	sectionZ := blockZ >> 4
	if sectionX*sectionX+sectionZ*sectionZ <= 4096 {
		return "minecraft:the_end"
	}
	value := endIslandsValue(seed, (sectionX*2+1)*8, (sectionZ*2+1)*8)
	switch {
	case value > 0.25:
		return "minecraft:end_highlands"
	case value >= -0.0625:
		return "minecraft:end_midlands"
	case value < -0.21875:
		return "minecraft:small_end_islands"
	default:
		return "minecraft:end_barrens"
	}
}

// blockToQuart 等价原版 QuartPos.fromBlock（算术右移 2，即向下取整）。
func blockToQuart(block int) int {
	return block >> 2
}

// quantizeCoord 等价原版 Climate.quantizeCoord(float) = (long)(f * 10000.0F)。
func quantizeCoord(value float64) int64 {
	scaled := float32(value) * float32(climateQuantizeScale)
	if math.IsNaN(float64(scaled)) || math.IsInf(float64(scaled), 0) {
		return 0
	}
	return int64(scaled)
}
