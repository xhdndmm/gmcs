//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"sort"
	"sync"
)

// Router 是某个噪声设置（维度）的路由表求值入口。
//
// 它把 noise_router 里的每一项解析成密度函数图，并绑定一个按世界种子构造的
// 求值器。提供密度值层面的能力（final_density / Solid）；含水层的逐方块判定见
// aquifer.go（ChunkSampler.Substance），表面规则、雕刻器与地物属于后续阶段。
type Router struct {
	data                     *Data
	registry                 *NoiseRegistry
	setting                  NoiseSetting
	seed                     int64
	evaluator                *Evaluator
	nodes                    map[string]*Node
	keys                     []string
	biomes                   *BiomeSource
	named                    map[string]*Node
	carvers                  map[string]carverDefinition
	biomeCarvers             map[string][]string
	carverReplaceables       map[string]struct{}
	netherCarverReplaceables map[string]struct{}
	features                 *featureRegistry
	biomeFeaturesEnabled     bool
	biomeSetCache            map[chunkCoord]map[string]struct{}
	configuredCache          map[string]placedFeature
	structureTerrain         map[chunkCoord]map[string]*[256]int
	structureTerrainOrder    []chunkCoord
	structuresEnabled        bool
	beardEnabled             bool
	regionsEnabled           bool
	structureCacheDir        string
	featureCache             *featureResultCache
	baseChunkCache           *baseChunkCache
	featureIndexOffset       int
	featureAllow             func(string) bool
	treeLogs                 []featurePosition
	treeRoots                []featurePosition
	featureRegionWorkers     int
	basePrefetchWorkers      int
	// oreFactory 是 RandomState 的 oreRandom：fromHashOf("minecraft:ore").forkPositional()。
	// 矿石脉的逐方块随机数不能直接使用主工厂，否则矿脉边界与官方不一致。
	// legacy 维度当前都关闭 ore_veins；保留对应工厂以备数据变化。
	oreFactory       positionalRandomFactory
	legacyOreFactory legacyPositionalRandomFactory
	// surfaceCache 缓存从 noise_setting.surface_rule 解析出的不可变规则；
	// 每个区块都会用到同一规则，不能每次 generateBaseChunk 重新解析。
	surfaceCache *surfaceRuleCache
	// biomesMu 只保护 biomes 的惰性初始化错误重试；正常路径在 NewRouter
	// 中已构建并缓存，不再需要锁。
	biomesMu sync.Mutex
	// sessionPool 复用 feature region/prefetch 的临时求值会话。每个会话
	// 的 Evaluator 缓存 map 在首个区块后会稳定；此前每个 3×3 邻域都新建
	// 会话，导致地物生成时反复分配几十 MB 的密度函数缓存。
	sessionPool *sync.Pool
	// gridSlotCount / flatSlotCount / cache2DSlotCount / onceSlotCount 是
	// Evaluator 各类定长缓存槽位数量（见 assignEvaluatorSlots）。
	gridSlotCount    int
	flatSlotCount    int
	cache2DSlotCount int
	onceSlotCount    int
	// interpNodes 是按后序预收集的全部 interpolated 节点，供 NewChunkSampler
	// 直接遍历，避免每区块重新 DFS 分配 visited map。
	interpNodes []*Node
	// 常用路由节点指针缓存，避免热路径对 r.nodes 做字符串 map 查找。
	veinToggleNode *Node
	veinRidgedNode *Node
	veinGapNode    *Node
	aquiferNodes   [7]*Node
	// fastDensity 是对 final_density 常见形态（纯 interpolated 或主世界
	// min(squeeze(scale*interpolated), noodle)）的预分析计划，用于按 4×8×4
	// 单元格批量插值并跳过全空气/全实心单元格。
	fastDensity fastDensityPlan
	// aquiferReuse 在同一 Router 会话内跨区块复用 Aquifer 缓冲，避免每区块分配。
	aquiferReuse *Aquifer
	// chunkHeight 是生成区块的垂直高度（dimension_type.height）。
	// noise_settings.height 只描述地形噪声范围：下界/末地都是 128，但区块
	// 数据和末地城等结构仍按 256 高存在。密度、表面规则和雕刻必须继续用
	// setting.Height 限制，不能跟着 chunkHeight 扩大。
	chunkHeight int

	// biomeCacheLimit 是每个群系源会话的采样缓存上限（来自性能档位）。
	biomeCacheLimit int
	// regionPool 是跨区块复用的有界持久化 region worker 池（所有会话共享）。
	regionPool *regionWorkerPool
	// inRegionWorker 标记当前会话正由 regionWorkerPool 内部工作协程持有，
	// 防止嵌套 runBatch 向同一工作池重入投递引发线程池死锁。
	inRegionWorker bool
}

// dimensionTypeForSetting 把 noise_settings 注册名映射到 dimension_type。
// 只有三个可生成维度有映射；caves/floating_islands 等测试设置返回 false。
func dimensionTypeForSetting(settingName string) (string, bool) {
	switch settingName {
	case "minecraft:overworld":
		return "minecraft:overworld", true
	case "minecraft:nether":
		return "minecraft:the_nether", true
	case "minecraft:end":
		return "minecraft:the_end", true
	}
	return "", false
}

type surfaceRuleCache struct {
	once       sync.Once
	rule       surfaceRule
	compiled   *compiledSurfaceProgram
	err        error
	noiseOnce  sync.Once
	static     *surfaceSystemStatic
	systemOnce sync.Once
	system     *SurfaceSystem
	systemErr  error
}

type surfaceSystemStatic struct {
	noiseSurface            *NormalNoise
	noiseSurfaceSecondary   *NormalNoise
	noiseClayBandsOffset    *NormalNoise
	noiseBadlandsPillar     *NormalNoise
	noiseBadlandsPillarRoof *NormalNoise
	noiseBadlandsSurface    *NormalNoise
	noiseIcebergPillar      *NormalNoise
	noiseIcebergPillarRoof  *NormalNoise
	noiseIcebergSurface     *NormalNoise
	clayBands               []SurfaceBlock
	clayBandIDs             []uint16
	gradMu                  sync.RWMutex
	gradientFactories       map[string]surfaceGradientFactory
}

type chunkCoord struct{ x, z int }

// NewRouter 解析指定噪声设置的全部路由项，使用低内存默认缓存/并行配置。
func NewRouter(data *Data, settingName string, seed int64) (*Router, error) {
	return NewRouterWithPerformance(data, settingName, seed, DefaultPerformanceProfile())
}

// NewRouterWithPerformance 与 NewRouter 相同，但允许选择高性能生成 profile。
// profile 只调整缓存和内部并行度，blocks 输出仍由同一套算法决定。
func NewRouterWithPerformance(data *Data, settingName string, seed int64, profile PerformanceProfile) (*Router, error) {
	if data == nil {
		return nil, fmt.Errorf("世界生成数据包未初始化")
	}
	profile = profile.normalize()
	setting, err := data.NoiseSetting(settingName)
	if err != nil {
		return nil, err
	}
	chunkHeight := setting.Height
	if dimensionName, ok := dimensionTypeForSetting(settingName); ok {
		if dimension, dimensionErr := data.DimensionType(dimensionName); dimensionErr == nil && dimension.Height > 0 {
			chunkHeight = dimension.Height
		}
	}
	registry := NewNoiseRegistryWithSetting(data, seed, setting.LegacyRandomSource)
	router := &Router{
		data:             data,
		registry:         registry,
		setting:          setting,
		chunkHeight:      chunkHeight,
		seed:             seed,
		evaluator:        NewEvaluatorWithCells(registry, setting.CellWidth, setting.CellHeight),
		beardEnabled:     true,
		nodes:            make(map[string]*Node, len(setting.Router)),
		named:            make(map[string]*Node),
		biomeSetCache:    make(map[chunkCoord]map[string]struct{}),
		configuredCache:  make(map[string]placedFeature),
		structureTerrain: make(map[chunkCoord]map[string]*[256]int),
		// 结构放置是生产生成的默认行为：结构起点同时参与 Beardifier 与
		// 区块末尾的方块放置。诊断/对拍可用 SetStructuresEnabled(false) 关闭。
		structuresEnabled:    true,
		biomeFeaturesEnabled: true,
		regionsEnabled:       true,
		featureCache:         newFeatureResultCacheWithLimits(netherFeatureCacheLimit(setting.Name, profile.FeatureResultCacheLimit), profile.PreparedChunkCacheLimit),
		baseChunkCache:       newBaseChunkCache(profile.BaseChunkCacheLimit),
		featureRegionWorkers: profile.FeatureRegionWorkers,
		basePrefetchWorkers:  profile.BasePrefetchWorkers,
		biomeCacheLimit:      profile.BiomeCacheLimit,
		surfaceCache:         &surfaceRuleCache{},
		sessionPool:          &sync.Pool{},
	}
	if setting.LegacyRandomSource {
		router.legacyOreFactory = registry.legacyFactory.FromHashOf("minecraft:ore").ForkPositional()
	} else {
		router.oreFactory = registry.factory.FromHashOf("minecraft:ore").ForkPositional()
	}
	carvers, err := parseCarverDefinitions(data)
	if err != nil {
		return nil, err
	}
	router.carvers = carvers
	router.biomeCarvers = make(map[string][]string, len(data.BiomeCarvers))
	for biome, raw := range data.BiomeCarvers {
		names, err := parseBiomeCarverNames(raw)
		if err != nil {
			return nil, fmt.Errorf("解析群系 %s 的雕刻器失败：%w", biome, err)
		}
		router.biomeCarvers[biome] = names
	}
	features, err := parseFeatureRegistry(data)
	if err != nil {
		return nil, err
	}
	router.features = features
	router.carverReplaceables = make(map[string]struct{}, len(data.CarverReplaceables))
	for _, name := range data.CarverReplaceables {
		router.carverReplaceables[name] = struct{}{}
	}
	router.netherCarverReplaceables = make(map[string]struct{}, len(data.NetherCarverReplaceables))
	for _, name := range data.NetherCarverReplaceables {
		router.netherCarverReplaceables[name] = struct{}{}
	}
	for key := range setting.Router {
		router.keys = append(router.keys, key)
	}
	sort.Strings(router.keys)
	parseMemo := make(map[string]*Node, len(data.Functions))
	for _, key := range router.keys {
		node, problems := parseNodeMemo(data, settingName+"/"+key, setting.Router[key], parseMemo)
		if len(problems) > 0 {
			return nil, fmt.Errorf("%s 解析失败：%s", problems[0].Where, problems[0].Detail)
		}
		router.nodes[key] = node
	}
	finalDensity, ok := router.nodes["final_density"]
	if !ok {
		return nil, fmt.Errorf("%s 缺少 final_density", settingName)
	}
	router.evaluator.finalDensity = finalDensity
	router.veinToggleNode = router.nodes["vein_toggle"]
	router.veinRidgedNode = router.nodes["vein_ridged"]
	router.veinGapNode = router.nodes["vein_gap"]
	aquiferNames := [7]string{
		"barrier", "fluid_level_floodedness", "fluid_level_spread",
		"lava", "erosion", "depth", "preliminary_surface_level",
	}
	for i, name := range aquiferNames {
		router.aquiferNodes[i] = router.nodes[name]
	}
	router.bindNoiseNodes()
	router.assignEvaluatorSlots()
	router.fastDensity = analyzeFastDensity(finalDensity)
	router.evaluator.initSlots(router.gridSlotCount, router.flatSlotCount, router.cache2DSlotCount, router.onceSlotCount)
	// FeatureSorter 的 sources 必须与当前维度 BiomeSource.possibleBiomes()
	// 一致，否则下界/末地群系会插到 featureIndex 前面，改变主世界树木的
	// setFeatureSeed 序号。这里同时把 source 缓存到 Router，避免首个区块
	// 生成时再构造一次；后者会在多个预取 worker 之间写 node.NoiseRef，
	// 产生数据竞争。
	if source, sourceErr := NewBiomeSource(router); sourceErr == nil {
		router.biomes = source
		features.buildFeatureOrderFor(source.possibleBiomes())
	}
	router.regionPool = newRegionWorkerPool(router)
	return router, nil
}

// assignEvaluatorSlots 为全部密度函数节点分配 interpolated / flat_cache /
// cache_2d / cache_once 槽位，并按后序预收集全部 interpolated 节点。
// 节点由同一 Router 的所有会话共享且只读，槽位在构造阶段一次性写入；
// 求值器据此用定长切片直取缓存，避免热路径 Go map 哈希与内存分配。
func (r *Router) assignEvaluatorSlots() {
	r.gridSlotCount = 0
	r.flatSlotCount = 0
	r.cache2DSlotCount = 0
	r.onceSlotCount = 0
	r.interpNodes = nil
	seen := make(map[*Node]struct{})
	var walk func(*Node)
	walk = func(node *Node) {
		if node == nil {
			return
		}
		if _, ok := seen[node]; ok {
			return
		}
		seen[node] = struct{}{}
		if node.Kind == nodeUnknown {
			node.Kind = nodeKindOf(node.Type)
		}
		if node.Kind == nodeCoordinate && node.r1602CoordAxis == 0 {
			node.r1602CoordAxis = r1602CoordAxisOf(node.RefName)
		}
		if node.Kind == nodeWeirdScaledSampler && node.r1602RarityKind == 0 {
			node.r1602RarityKind = r1602RarityKindOf(node.RarityMapper)
		}
		for _, child := range node.Children {
			walk(child)
		}
		if node.Spline != nil {
			walk(node.Spline.Coordinate)
			var walkSpline func(*Spline)
			walkSpline = func(spline *Spline) {
				for i := range spline.Points {
					if spline.Points[i].Sub != nil {
						walkSpline(spline.Points[i].Sub)
					}
				}
			}
			walkSpline(node.Spline)
		}
		switch node.Kind {
		case nodeInterpolated:
			r.gridSlotCount++
			node.GridSlot = int32(r.gridSlotCount)
			r.interpNodes = append(r.interpNodes, node)
		case nodeFlatCache:
			r.flatSlotCount++
			node.FlatSlot = int32(r.flatSlotCount)
		case nodeCache2D:
			r.cache2DSlotCount++
			node.Cache2DSlot = int32(r.cache2DSlotCount)
		case nodeCacheOnce:
			r.onceSlotCount++
			node.OnceSlot = int32(r.onceSlotCount)
		}
	}
	for _, key := range r.keys {
		walk(r.nodes[key])
	}
}

// bindNoiseNodes 在 Router 构造完成后把节点引用的噪声实例与 BlendedNoise
// 绑定到节点。所有后续 Evaluator 会话共享这些不可变指针，避免噪声采样热路径上的
// NoiseRegistry 互斥锁和 map 查找。
func (r *Router) bindNoiseNodes() {
	seen := make(map[*Node]bool)
	var walk func(*Node)
	walk = func(node *Node) {
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		if node.Noise != "" {
			node.NoiseRef = r.registry.Noise(node.Noise)
		}
		if node.Kind == nodeOldBlendedNoise || node.Type == "old_blended_noise" {
			node.BlendedRef = r.registry.BlendedNoiseFor(node)
		}
		for _, child := range node.Children {
			walk(child)
		}
		if node.Spline != nil {
			walk(node.Spline.Coordinate)
			var walkSpline func(*Spline)
			walkSpline = func(spline *Spline) {
				for _, point := range spline.Points {
					if point.Sub != nil {
						walkSpline(point.Sub)
					}
				}
			}
			walkSpline(node.Spline)
		}
	}
	for _, node := range r.nodes {
		walk(node)
	}
}

// NewSession 创建一个独立的求值会话：复用只读的解析结果与噪声注册表，
// 但拥有自己的 Evaluator / BiomeSource 缓存，因此可以在不同 goroutine 中
// 并行生成区块。Router 本身（NewRouter 的返回值）不应跨 goroutine 使用。
// 会话从 sessionPool 取出时先清理逐区块缓存；不同 worker 不会同时持有
// 同一个会话。
func (r *Router) NewSession() *Router {
	if r.sessionPool != nil {
		if value := r.sessionPool.Get(); value != nil {
			session := value.(*Router)
			session.resetForReuse()
			return session
		}
	}
	session := r.newSession()
	session.sessionPool = r.sessionPool
	return session
}

// ReleaseSession 把临时会话归还 sessionPool；只应由会话的独占持有者调用。
func (r *Router) ReleaseSession(session *Router) {
	if session == nil || session.sessionPool == nil {
		return
	}
	session.resetForReuse()
	session.sessionPool.Put(session)
}

func (r *Router) resetForReuse() {
	if r.evaluator != nil {
		r.evaluator.ResetInterpolationCache()
	}
	if r.biomes != nil {
		r.biomes.ResetCache()
	}
	r.ClearTransientCaches()
	r.treeLogs = r.treeLogs[:0]
	r.treeRoots = r.treeRoots[:0]
	r.inRegionWorker = false
}

func (r *Router) newSession() *Router {
	session := &Router{
		data:                     r.data,
		registry:                 r.registry,
		setting:                  r.setting,
		chunkHeight:              r.chunkHeight,
		seed:                     r.seed,
		nodes:                    r.nodes,
		keys:                     r.keys,
		named:                    make(map[string]*Node),
		carvers:                  r.carvers,
		biomeCarvers:             r.biomeCarvers,
		carverReplaceables:       r.carverReplaceables,
		netherCarverReplaceables: r.netherCarverReplaceables,
		features:                 r.features,
		biomeFeaturesEnabled:     r.biomeFeaturesEnabled,
		biomeSetCache:            make(map[chunkCoord]map[string]struct{}),
		configuredCache:          make(map[string]placedFeature),
		structureTerrain:         make(map[chunkCoord]map[string]*[256]int),
		structuresEnabled:        r.structuresEnabled,
		beardEnabled:             r.beardEnabled,
		regionsEnabled:           r.regionsEnabled,
		structureCacheDir:        r.structureCacheDir,
		featureIndexOffset:       r.featureIndexOffset,
		featureAllow:             r.featureAllow,
		featureRegionWorkers:     r.featureRegionWorkers,
		basePrefetchWorkers:      r.basePrefetchWorkers,
		biomeCacheLimit:          r.biomeCacheLimit,
		featureCache:             r.featureCache,
		baseChunkCache:           r.baseChunkCache,
		surfaceCache:             r.surfaceCache,
		oreFactory:               r.oreFactory,
		legacyOreFactory:         r.legacyOreFactory,
		gridSlotCount:            r.gridSlotCount,
		flatSlotCount:            r.flatSlotCount,
		cache2DSlotCount:         r.cache2DSlotCount,
		onceSlotCount:            r.onceSlotCount,
		interpNodes:              r.interpNodes,
		veinToggleNode:           r.veinToggleNode,
		veinRidgedNode:           r.veinRidgedNode,
		veinGapNode:              r.veinGapNode,
		aquiferNodes:             r.aquiferNodes,
		fastDensity:              r.fastDensity,
		regionPool:               r.regionPool,
	}
	if r.biomes != nil {
		session.biomes = r.biomes.cloneFor(session)
	}
	session.evaluator = NewEvaluatorWithCells(r.registry, r.setting.CellWidth, r.setting.CellHeight)
	session.evaluator.initSlots(r.gridSlotCount, r.flatSlotCount, r.cache2DSlotCount, r.onceSlotCount)
	session.evaluator.finalDensity = session.nodes["final_density"]
	return session
}

// ClearTransientCaches 丢弃只服务于单个区块生成过程的缓存。Router 会话在
// 生成结束后调用它，避免 sync.Pool 长期持有结构高度图/群系集合等临时对象。
func (r *Router) ClearTransientCaches() {
	// 复用 map 容量：池化会话会在多个区块之间重复使用。
	if r.structureTerrain == nil {
		r.structureTerrain = make(map[chunkCoord]map[string]*[256]int)
	} else {
		clear(r.structureTerrain)
	}
	r.structureTerrainOrder = nil
	if r.biomeSetCache == nil {
		r.biomeSetCache = make(map[chunkCoord]map[string]struct{})
	} else {
		clear(r.biomeSetCache)
	}
}

// ClearCaches 释放跨区块共享的大对象。空闲服务器在卸载区块后调用，
// 避免 featureResult（含整棵树/结构写出的方块 map）长期常驻。
func (r *Router) ClearCaches() {
	if r.featureCache != nil {
		r.featureCache.clear()
	}
	if r.baseChunkCache != nil {
		r.baseChunkCache.clear()
	}
	if r.features != nil {
		r.features.clearBiomeSetCache()
	}
	r.ClearTransientCaches()
}

// SetBeardifierEnabled 控制结构是否在密度阶段应用 Beardifier（对拍用）。
func (r *Router) SetBeardifierEnabled(enabled bool) {
	if r.beardEnabled == enabled {
		return
	}
	r.beardEnabled = enabled
	if r.baseChunkCache != nil {
		r.baseChunkCache.clear()
	}
	if r.featureCache != nil {
		r.featureCache.clear()
	}
}

// SetStructuresEnabled 控制是否在区块生成末尾放置结构（诊断/对拍用）。
func (r *Router) SetStructuresEnabled(enabled bool) {
	if r.structuresEnabled == enabled {
		return
	}
	r.structuresEnabled = enabled
	if r.baseChunkCache != nil {
		r.baseChunkCache.clear()
	}
	if r.featureCache != nil {
		r.featureCache.clear()
	}
}

// SetStructureCacheDir 配置结构 start 的磁盘缓存目录（空字符串关闭）。
// 目录只保存 gmcs 自己的结构展开结果，不是 Anvil 区块格式。
func (r *Router) SetStructureCacheDir(dir string) {
	if r == nil {
		return
	}
	r.structureCacheDir = dir
}

// SetRegionFeaturesEnabled 控制是否合并 3×3 邻域地物写入（诊断/性能用）。
func (r *Router) SetRegionFeaturesEnabled(enabled bool) {
	if r == nil {
		return
	}
	r.regionsEnabled = enabled
}

// SetFeaturesEnabled 控制是否执行群系地物（诊断/对拍用）。
// 结构内 feature_pool_element 属于结构本身，即使关闭群系地物也必须继续执行；
// 因此这里保留已解析的 feature registry，只切换群系地物执行开关。
func (r *Router) SetFeaturesEnabled(enabled bool) {
	if r == nil {
		return
	}
	r.biomeFeaturesEnabled = enabled
	if enabled {
		if r.features == nil && r.data != nil {
			features, err := parseFeatureRegistry(r.data)
			if err == nil {
				r.features = features
			}
		}
	}
}

// SetFeatureIndexOffset 仅用于诊断：在 setFeatureSeed 时给 feature index 加偏移。
// SetFeatureAllowFilter 只影响执行阶段，不改变 FeatureSorter 的 feature
// 顺序/index。诊断工具过滤地物时必须保留原始 index，否则地物随机种子
// 会整体偏移。
func (r *Router) SetFeatureAllowFilter(allow func(string) bool) {
	if r == nil {
		return
	}
	r.featureAllow = allow
}

func (r *Router) SetFeatureIndexOffset(offset int) {
	if r == nil {
		return
	}
	r.featureIndexOffset = offset
}

// Setting 返回该路由表对应的噪声设置。
func (r *Router) Setting() NoiseSetting {
	return r.setting
}

// Evaluator 返回底层求值器（供诊断与基准使用）。
func (r *Router) Evaluator() *Evaluator {
	return r.evaluator
}

// Biomes 返回缓存的群系源（首次调用时构造）。参数表解析成本较高，
// 区块生成时不应每次重建。
func (r *Router) Biomes() (*BiomeSource, error) {
	if r.biomes != nil {
		return r.biomes, nil
	}
	r.biomesMu.Lock()
	defer r.biomesMu.Unlock()
	if r.biomes == nil {
		source, err := NewBiomeSource(r)
		if err != nil {
			return nil, err
		}
		r.biomes = source
	}
	return r.biomes, nil
}

// Field 返回路由表中某一项的取值。name 必须是最终密度函数图（如 final_density、
// continentalness），未定义的键是编程错误，会 panic。
func (r *Router) Field(name string, ctx Context) float64 {
	node, ok := r.nodes[name]
	if !ok {
		panic("vanilla: 路由表中没有 " + name)
	}
	return r.evaluator.Evaluate(node, ctx)
}

// Node 按注册名返回可求值的密度函数节点（如 "minecraft:overworld/sloped_cheese"）。
// 仅用于诊断与测试：正常区块生成只走路由表的固定几项。
func (r *Router) Node(name string) (*Node, error) {
	if node, ok := r.named[name]; ok {
		return node, nil
	}
	data, err := Load()
	if err != nil {
		return nil, err
	}
	raw, ok := data.Functions[name]
	if !ok {
		return nil, fmt.Errorf("没有密度函数 %s", name)
	}
	node, problems := parseNode(data, name, raw)
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s 解析失败：%s", problems[0].Where, problems[0].Detail)
	}
	r.named[name] = node
	return node, nil
}

// EvaluateNamed 按注册名求值一个密度函数。
func (r *Router) EvaluateNamed(name string, ctx Context) (float64, error) {
	node, err := r.Node(name)
	if err != nil {
		return 0, err
	}
	return r.evaluator.Evaluate(node, ctx), nil
}

// FinalDensity 返回 final_density 的取值（> 0 表示实心）。
func (r *Router) FinalDensity(ctx Context) float64 {
	if node := r.evaluator.finalDensity; node != nil {
		return r.evaluator.Evaluate(node, ctx)
	}
	return r.Field("final_density", ctx)
}

// Solid 报告该坐标是否实心：final_density > 0。
// 这还不是最终的方块判定：原版在密度不为正时还要经过含水层
// （见 ChunkSampler.Substance），表面规则也会改写最终方块。
func (r *Router) Solid(x, y, z int) bool {
	return r.FinalDensity(Context{X: x, Y: y, Z: z}) > 0
}

func netherFeatureCacheLimit(settingName string, limit int) int {
	if settingName == "minecraft:nether" && limit < 256 {
		return 256
	}
	return limit
}
