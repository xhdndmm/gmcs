//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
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
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + p.offset*p.offset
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

// BiomeSource 是 overworld 的多噪声群系源（原版 MultiNoiseBiomeSource）。
//
// 采样语义按 1.21.11 字节码：六个气候密度函数**直接在 quart 坐标上求值**，
// 量化后与参数表逐维比较距离，取距离最小的点（同距离时先出现者优先）。
// 这与原版 ParameterList.findValue 的 k-d 树等价（原版用暴力实现做同结果校验）。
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
	// fuzzySeed 是原版 BiomeManager 的模糊群系偏移（SHA-256(level seed)）。
	fuzzySeed int64
}

type biomeTreeNode struct {
	index          int
	left, right    int
	min, max       [6]int64
	minAbsOffset   int64
	minAbsOffsetSq int64
	// spanMin/spanMax/offsetSq 是该节点自身参数点的跨度与 offset 平方的内联
	// 副本。查询时每个被访问节点都要对它求距离，内联后无需再跳转到
	// t.points（7593 项、约 900 KiB 的随机访问）。
	spanMin, spanMax [6]int64
	offsetSq         int64
}

type biomeTree struct {
	points []biomeParameterPoint
	nodes  []biomeTreeNode
	root   int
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
	points, err := loadBiomeParameters(fileName)
	if err != nil {
		return nil, err
	}
	climates := data.BiomeClimates()
	if err := validateBiomeParameterClimates(fileName, points, climates); err != nil {
		return nil, err
	}
	source := &BiomeSource{
		router:     router,
		points:     points,
		climates:   climates,
		cache:      make(map[biomeKey]uint16),
		endCache:   make(map[biomeKey]string),
		end:        router.setting.Name == "minecraft:end",
		cacheLimit: router.biomeCacheLimit,
		fuzzySeed:  fuzzyBiomeSeed(router.seed),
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
	source.tree = newBiomeTree(points)
	return source, nil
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
	payload, err := io.ReadAll(reader)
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
			offset: record.Offset,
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

// cloneFor 为并行会话复制群系源：参数点/KD 树/气候表只读共享，
// cache 与其中的 router/evaluator 指向新会话，避免并发写同一张缓存。
func (b *BiomeSource) cloneFor(router *Router) *BiomeSource {
	return &BiomeSource{
		router:     router,
		points:     b.points,
		climates:   b.climates,
		cache:      make(map[biomeKey]uint16),
		endCache:   make(map[biomeKey]string),
		end:        b.end,
		tree:       b.tree,
		cacheLimit: b.cacheLimit,
		fuzzySeed:  b.fuzzySeed,
	}
}

// biomeCacheLimit 是单个会话群系采样缓存的条目上限。群系结果只取决于
// quart 坐标与世界种子，跨区块复用始终正确；保留缓存能让 3×3 邻域地物
// 与连续区块共享邻居列的查询结果（群系查询是整块生成的最热路径之一）。
// 超过上限时整体清空，内存占用有明确上限。
const biomeCacheLimit = 200000

// ResetCache 在缓存过大时清空群系采样缓存。不同区块并行生成时为每个
// 会话调用；已缓存的值本身是确定性的，清空不影响结果。
func (b *BiomeSource) ResetCache() {
	if b.cache == nil {
		b.cache = make(map[biomeKey]uint16)
		b.endCache = make(map[biomeKey]string)
		return
	}
	limit := b.cacheLimit
	if limit <= 0 {
		limit = biomeCacheLimit
	}
	if len(b.cache) < limit && len(b.endCache) < limit {
		return
	}
	clear(b.cache)
	clear(b.endCache)
}

// Climate 返回指定群系的气候数据。未登记的群系返回零值（温度 0、无降水）。
func (b *BiomeSource) Climate(name string) biomeClimate {
	return b.climates[qualify(name)]
}

// climateNodes 返回六个气候密度函数节点；节点在整个会话内不变，首次
// 查询后缓存指针，避免 BiomeAt 每次采样都做 map 查找。
func (b *BiomeSource) climateNodes() *[6]*Node {
	if b.climateReady {
		return &b.climate
	}
	names := [6]string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"}
	for i, name := range names {
		node, ok := b.router.nodes[name]
		if !ok {
			panic("vanilla: 噪声路由表缺少气候项 " + name)
		}
		b.climate[i] = node
	}
	b.climateReady = true
	return &b.climate
}

// sample 在 quart 坐标上求值六个气候函数并量化。
// 原版 Climate.Sampler.sample 先把 quart 坐标左移 2 变成方块坐标
// （QuartPos.fromQuart），再对这些方块坐标求值。
func (b *BiomeSource) sample(nodes *[6]*Node, quartX, quartY, quartZ int) climateTarget {
	ctx := Context{X: quartX * 4, Y: quartY * 4, Z: quartZ * 4}
	var target climateTarget
	for i := range nodes {
		target.values[i] = quantizeCoord(b.router.evaluator.Evaluate(nodes[i], ctx))
	}
	return target
}

// BiomeAt 返回给定 quart 坐标处的群系注册名（原版 MultiNoiseBiomeSource.getNoiseBiome）。
func (b *BiomeSource) BiomeAt(quartX, quartY, quartZ int) string {
	key := makeBiomeKey(quartX, quartY, quartZ)
	if index, ok := b.cache[key]; ok {
		return b.points[index].biome
	}
	if b.end {
		if name, ok := b.endCache[key]; ok {
			return name
		}
		name := endBiomeAt(b.router.seed, quartX, quartZ)
		b.endCache[key] = name
		return name
	}
	nodes := b.climateNodes()
	target := b.sample(nodes, quartX, quartY, quartZ)
	best := 0
	bestDistance := int64(math.MaxInt64)
	if b.tree != nil {
		b.tree.query(b.tree.root, &target, &best, &bestDistance)
	} else {
		for i := range b.points {
			if distance := b.points[i].distance(&target); distance < bestDistance {
				best = i
				bestDistance = distance
			}
		}
	}
	b.cache[key] = uint16(best)
	return b.points[best].biome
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

func newBiomeTree(points []biomeParameterPoint) *biomeTree {
	if len(points) == 0 {
		return nil
	}
	for i := range points {
		points[i].offsetSq = points[i].offset * points[i].offset
	}
	tree := &biomeTree{points: points, nodes: make([]biomeTreeNode, 0, len(points))}
	indices := make([]int, len(points))
	for i := range indices {
		indices[i] = i
	}
	tree.root = tree.build(indices)
	return tree
}

func (t *biomeTree) build(indices []int) int {
	if len(indices) == 0 {
		return -1
	}
	node := len(t.nodes)
	t.nodes = append(t.nodes, biomeTreeNode{index: -1, left: -1, right: -1})
	// 选择跨度最大的维度做中位数切分，降低查询剪枝成本。
	dim := 0
	var widest int64 = -1
	for d := 0; d < 6; d++ {
		minValue, maxValue := int64(math.MaxInt64), int64(math.MinInt64)
		for _, idx := range indices {
			span := t.points[idx].spans[d]
			if span.min < minValue {
				minValue = span.min
			}
			if span.max > maxValue {
				maxValue = span.max
			}
		}
		if width := maxValue - minValue; width > widest {
			widest, dim = width, d
		}
	}
	sort.Slice(indices, func(i, j int) bool {
		left, right := t.points[indices[i]].spans[dim], t.points[indices[j]].spans[dim]
		if left.min != right.min {
			return left.min < right.min
		}
		return left.max < right.max
	})
	mid := len(indices) / 2
	pointIndex := indices[mid]
	entry := biomeTreeNode{index: pointIndex, left: -1, right: -1, minAbsOffset: absInt64(t.points[pointIndex].offset)}
	entry.minAbsOffsetSq = entry.minAbsOffset * entry.minAbsOffset
	entry.offsetSq = t.points[pointIndex].offset * t.points[pointIndex].offset
	for d := 0; d < 6; d++ {
		entry.min[d] = t.points[pointIndex].spans[d].min
		entry.max[d] = t.points[pointIndex].spans[d].max
		entry.spanMin[d] = entry.min[d]
		entry.spanMax[d] = entry.max[d]
	}
	t.nodes[node] = entry
	if mid > 0 {
		left := t.build(indices[:mid])
		t.nodes[node].left = left
		if left >= 0 {
			for d := 0; d < 6; d++ {
				t.nodes[node].min[d] = min(t.nodes[node].min[d], t.nodes[left].min[d])
				t.nodes[node].max[d] = max(t.nodes[node].max[d], t.nodes[left].max[d])
			}
			t.nodes[node].minAbsOffset = min(t.nodes[node].minAbsOffset, t.nodes[left].minAbsOffset)
			t.nodes[node].minAbsOffsetSq = t.nodes[node].minAbsOffset * t.nodes[node].minAbsOffset
		}
	}
	if mid+1 < len(indices) {
		right := t.build(indices[mid+1:])
		t.nodes[node].right = right
		if right >= 0 {
			for d := 0; d < 6; d++ {
				t.nodes[node].min[d] = min(t.nodes[node].min[d], t.nodes[right].min[d])
				t.nodes[node].max[d] = max(t.nodes[node].max[d], t.nodes[right].max[d])
			}
			t.nodes[node].minAbsOffset = min(t.nodes[node].minAbsOffset, t.nodes[right].minAbsOffset)
			t.nodes[node].minAbsOffsetSq = t.nodes[node].minAbsOffset * t.nodes[node].minAbsOffset
		}
	}
	return node
}

func (t *biomeTree) query(node int, target *climateTarget, best *int, bestDistance *int64) {
	if node < 0 {
		return
	}
	t.queryLower(node, t.nodeLower(node, target), target, best, bestDistance)
}

// queryLower 与 query 相同，但调用方已经算出该节点的包围盒下界。这样
// 递归时不会对每个子节点重复计算 nodeLower（原实现每层至少多算一次）。
func (t *biomeTree) queryLower(node int, lower int64, target *climateTarget, best *int, bestDistance *int64) {
	if node < 0 || lower > *bestDistance {
		return
	}
	entry := &t.nodes[node]
	if entry.index >= 0 {
		distance := entry.pointDistance(target)
		if distance < *bestDistance || (distance == *bestDistance && entry.index < *best) {
			*best = entry.index
			*bestDistance = distance
		}
	}
	leftLower, rightLower := int64(math.MaxInt64), int64(math.MaxInt64)
	if entry.left >= 0 {
		leftLower = t.nodeLower(entry.left, target)
	}
	if entry.right >= 0 {
		rightLower = t.nodeLower(entry.right, target)
	}
	if leftLower < rightLower {
		t.queryLower(entry.left, leftLower, target, best, bestDistance)
		t.queryLower(entry.right, rightLower, target, best, bestDistance)
	} else {
		t.queryLower(entry.right, rightLower, target, best, bestDistance)
		t.queryLower(entry.left, leftLower, target, best, bestDistance)
	}
}

// pointDistance 与 biomeParameterPoint.distance 相同，但使用节点内联的
// 参数点副本，避免一次随机内存访问。
func (e *biomeTreeNode) pointDistance(target *climateTarget) int64 {
	g0 := max(e.spanMin[0]-target.values[0], target.values[0]-e.spanMax[0], 0)
	g1 := max(e.spanMin[1]-target.values[1], target.values[1]-e.spanMax[1], 0)
	g2 := max(e.spanMin[2]-target.values[2], target.values[2]-e.spanMax[2], 0)
	g3 := max(e.spanMin[3]-target.values[3], target.values[3]-e.spanMax[3], 0)
	g4 := max(e.spanMin[4]-target.values[4], target.values[4]-e.spanMax[4], 0)
	g5 := max(e.spanMin[5]-target.values[5], target.values[5]-e.spanMax[5], 0)
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + e.offsetSq
}

func (t *biomeTree) nodeLower(node int, target *climateTarget) int64 {
	entry := &t.nodes[node]
	// 六维固定展开；热量/湿度/大陆性/侵蚀/深度/怪异度的平方距离。
	g0 := max(entry.min[0]-target.values[0], target.values[0]-entry.max[0], 0)
	g1 := max(entry.min[1]-target.values[1], target.values[1]-entry.max[1], 0)
	g2 := max(entry.min[2]-target.values[2], target.values[2]-entry.max[2], 0)
	g3 := max(entry.min[3]-target.values[3], target.values[3]-entry.max[3], 0)
	g4 := max(entry.min[4]-target.values[4], target.values[4]-entry.max[4], 0)
	g5 := max(entry.min[5]-target.values[5], target.values[5]-entry.max[5], 0)
	return g0*g0 + g1*g1 + g2*g2 + g3*g3 + g4*g4 + g5*g5 + entry.minAbsOffsetSq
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
	dx := float64(x0&3) / 4
	dy := float64(y0&3) / 4
	dz := float64(z0&3) / 4
	best := 0
	bestDistance := math.Inf(1)
	for i := 0; i < 8; i++ {
		negX := i&4 == 0
		negY := i&2 == 0
		negZ := i&1 == 0
		cx, cy, cz := qx, qy, qz
		if !negX {
			cx++
		}
		if !negY {
			cy++
		}
		if !negZ {
			cz++
		}
		ox, oy, oz := dx, dy, dz
		if !negX {
			ox--
		}
		if !negY {
			oy--
		}
		if !negZ {
			oz--
		}
		distance := fuzzyBiomeDistance(b.fuzzySeed, cx, cy, cz, ox, oy, oz)
		if distance < bestDistance {
			best = i
			bestDistance = distance
		}
	}
	bx, by, bz := qx, qy, qz
	if best&4 != 0 {
		bx++
	}
	if best&2 != 0 {
		by++
	}
	if best&1 != 0 {
		bz++
	}
	return b.BiomeAt(bx, by, bz)
}

// fuzzyBiomeDistance 等价 BiomeManager.getFiddledDistance：
// 用 LinearCongruentialGenerator 对角点坐标与种子做三轮混合，得到三个
// [0.9, -0.9] 抖动，再计算 (dx+jx)^2 + (dy+jy)^2 + (dz+jz)^2。
func fuzzyBiomeDistance(seed int64, x, y, z int, dx, dy, dz float64) float64 {
	value := seed
	value = lcgNext(value, int64(x))
	value = lcgNext(value, int64(y))
	value = lcgNext(value, int64(z))
	value = lcgNext(value, int64(x))
	value = lcgNext(value, int64(y))
	value = lcgNext(value, int64(z))
	jx := fuzzyJitter(value)
	value = lcgNext(value, seed)
	jy := fuzzyJitter(value)
	value = lcgNext(value, seed)
	jz := fuzzyJitter(value)
	return squareFloat(dz+jz) + squareFloat(dy+jy) + squareFloat(dx+jx)
}

func lcgNext(seed, salt int64) int64 {
	seed *= seed*6364136223846793005 + 1442695040888963407
	return seed + salt
}

func fuzzyJitter(value int64) float64 {
	// 原版用 Math.floorMod，负 hash 也落在 [0,1023]；Go 的 % 会保留负号。
	f := float64(floorMod64(value>>24, 1024)) / 1024
	return (f - 0.5) * 0.9
}

func floorMod64(value, modulus int64) int64 {
	result := value % modulus
	if result < 0 {
		result += modulus
	}
	return result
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

// absInt64 是 Mth.abs(long)。
func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
