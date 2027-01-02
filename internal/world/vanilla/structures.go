//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"cmp"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"gmcs/internal/registry"
)

type structureDefinition struct {
	Type                  string
	Biomes                string
	Step                  string
	StartPool             string
	StartJigsawName       string
	ProjectStart          string
	TerrainAdaptation     string
	MineshaftType         string
	Size                  int
	MaxDistanceFromCenter int
	UseExpansionHack      bool
	StartHeight           structureStartHeight
	PoolAliases           []poolAliasBinding
	RuinedPortalSetups    []ruinedPortalSetup
	// DimensionPadding 对应 JigsawStructure 的 dimension_padding：结构片段
	// 必须与维度上下边界保持的格数。trial_chambers 使用 10。
	DimensionPaddingBottom int
	DimensionPaddingTop    int
	// ShipwreckStructure 的 is_beached 决定模板集合与高度图；
	// OceanRuinStructure 的 biome_temp/large_probability 决定模板族。
	// 这些字段来自官方 structure JSON，缺省值保持零值。
	// ClusterProbability 目前只解析用于数据审计，cluster 扩展尚未实现。
	IsBeached          bool
	BiomeTemp          string
	LargeProbability   float32
	ClusterProbability float32
}

// ruinedPortalSetup 对应 ruined_portal*.json 的 setups 条目。
// placement / weight / air_pocket_probability 决定起点与模板挖空；
// mossiness / replace_with_blackstone 进入模板 processor，
// overgrown / vines 进入放置后的 postProcess。can_be_cold 参与原版
// lava/netherrack rule processor：群系 coldEnoughToSnow 时岩浆转下界岩。
type ruinedPortalSetup struct {
	Placement             string  `json:"placement"`
	AirPocketProbability  float32 `json:"air_pocket_probability"`
	Mossiness             float32 `json:"mossiness"`
	Overgrown             bool    `json:"overgrown"`
	Vines                 bool    `json:"vines"`
	CanBeCold             bool    `json:"can_be_cold"`
	ReplaceWithBlackstone bool    `json:"replace_with_blackstone"`
	Weight                float32 `json:"weight"`
}

// structureStartHeight 是原版 HeightProvider（structure 的 start_height）。
// 1.21.11 实际使用的形式：
//   - {"absolute": n}：绝对高度；
//   - {"above_bottom": n}：世界底部 + n；
//   - {"type": "minecraft:uniform", "min_inclusive": {...}, "max_inclusive": {...}}：
//     在区间内均匀采样（trial_chambers 使用 absolute -40..-20）。
type structureStartHeight struct {
	Absolute    *int
	AboveBottom *int
	Uniform     *structureHeightRange
}

// structureHeightRange 是 uniform HeightProvider 的上下界（各是一个 VerticalAnchor）。
type structureHeightRange struct {
	MinAbsolute    *int
	MinAboveBottom *int
	MinBelowTop    *int
	MaxAbsolute    *int
	MaxAboveBottom *int
	MaxBelowTop    *int
}

type structureSetDefinition struct {
	Name            string
	Spacing         int
	Separation      int
	Salt            int
	Frequency       float64
	FrequencyMethod string
	PlacementType   string
	// SpreadType 是 random_spread 的 linear/triangular。triangular 会把两次
	// nextInt 取平均，改变起点和随机流消费；林地府邸、海底神殿、末地城使用它。
	SpreadType      string
	Count           int
	Distance        int
	Spread          int
	PreferredBiomes string
	Structures      []weightedStructure
}

type weightedStructure struct {
	Name   string
	Weight int
}

// structureRegistryOrder 是官方数据驱动 STRUCTURE 注册表的迭代顺序（按
// ResourceLocation 字典序）。官方 applyBiomeDecoration 会按该顺序为同一
// generation step 内的结构分配 feature index；不能使用代码注册顺序/ map
// 顺序，否则结构内树木、花草等 FeaturePool 随机流会错位。
var structureRegistryOrder = []string{
	"minecraft:ancient_city",
	"minecraft:bastion_remnant",
	"minecraft:buried_treasure",
	"minecraft:desert_pyramid",
	"minecraft:end_city",
	"minecraft:fortress",
	"minecraft:igloo",
	"minecraft:jungle_pyramid",
	"minecraft:mansion",
	"minecraft:mineshaft",
	"minecraft:mineshaft_mesa",
	"minecraft:monument",
	"minecraft:nether_fossil",
	"minecraft:ocean_ruin_cold",
	"minecraft:ocean_ruin_warm",
	"minecraft:pillager_outpost",
	"minecraft:ruined_portal",
	"minecraft:ruined_portal_desert",
	"minecraft:ruined_portal_jungle",
	"minecraft:ruined_portal_mountain",
	"minecraft:ruined_portal_nether",
	"minecraft:ruined_portal_ocean",
	"minecraft:ruined_portal_swamp",
	"minecraft:shipwreck",
	"minecraft:shipwreck_beached",
	"minecraft:stronghold",
	"minecraft:swamp_hut",
	"minecraft:trail_ruins",
	"minecraft:trial_chambers",
	"minecraft:village_desert",
	"minecraft:village_plains",
	"minecraft:village_savanna",
	"minecraft:village_snowy",
	"minecraft:village_taiga",
}
var generationStepOrdinals = map[string]int{
	"raw_generation":         0,
	"lakes":                  1,
	"local_modifications":    2,
	"underground_structures": 3,
	"surface_structures":     4,
	"strongholds":            5,
	"underground_ores":       6,
	"underground_decoration": 7,
	"fluid_springs":          8,
	"vegetal_decoration":     9,
	"top_layer_modification": 10,
}

func normalizeGenerationStep(step string) string {
	step = strings.TrimPrefix(step, "minecraft:")
	if step == "" {
		return "surface_structures"
	}
	return step
}

func buildStructureStepIndexes(defs map[string]structureDefinition) map[string]int {
	counts := make(map[string]int)
	indexes := make(map[string]int, len(structureRegistryOrder))
	for _, name := range structureRegistryOrder {
		def, ok := defs[name]
		if !ok {
			continue
		}
		step := normalizeGenerationStep(def.Step)
		indexes[name] = counts[step]
		counts[step]++
	}
	return indexes
}

func structureGenerationStep(step string) int {
	if ordinal, ok := generationStepOrdinals[normalizeGenerationStep(step)]; ok {
		return ordinal
	}
	return generationStepOrdinals["surface_structures"]
}

type structureRuntime struct {
	data  *structureData
	defs  map[string]structureDefinition
	sets  []structureSetDefinition
	pools map[string]*templatePool
	// stepIndexes 按 1.21.11 内置 structure registry 顺序，记录每种结构在
	// 所属 generation step 内的下标。该下标参与 FeaturePoolElement 的随机种子。
	stepIndexes          map[string]int
	poolMu               sync.RWMutex
	processorMu          sync.RWMutex
	processorCache       map[string]*parsedProcessorList
	r1504PoolHeightMu    sync.RWMutex
	r1504PoolHeightCache map[string]int
	// cache 只缓存最近展开的 structure start。结构 start 可能包含矿洞/要塞的
	// 数千个方块，若按探索范围无限保留会持续占用内存；磁盘持久化仍负责
	// 跨重启一致性，缓存只是热路径加速。
	// preferredBiomeSets 缓存 preferred_biomes 字符串拆分结果（环原点群系
	// 搜索的热路径，避免每次分割字符串）。
	preferredBiomeSets map[string][]string
	cacheMu            sync.RWMutex
	cache              map[structureStartKey]*structureStart
	cacheOrder         []structureStartKey
	negCache           map[structureStartKey]struct{}
	negCacheOrder      []structureStartKey
	ringMu             sync.Mutex
	rings              map[ringCacheKey]*ringState
	storeMu            sync.Mutex
	storePtr           atomic.Pointer[structureStartStore]
}

// structureStartKey 是结构 start 的缓存键。dimension 让内存缓存与磁盘
// 文件按维度隔离：不同维度的 noise setting/结构集会复用相同的 (set,cell)
// 坐标，缺少维度会让下界的要塞/堡垒被末地或主世界的同名 cell 命中。
type structureStartKey struct {
	dimension string
	seed      int64
	set       int
	originX   int
	originZ   int
}

// structureDimensionKey 返回结构缓存使用的维度标识（noise setting 名去掉
// 命名空间；空值时回落 overworld 以兼容手工构造的键）。
func structureDimensionKey(router *Router) string {
	if router == nil {
		// 未提供 Router 的调用点（测试/重启读盘路径）使用空维度；磁盘
		// 文件名会把它映射为 overworld。
		return ""
	}
	name := router.setting.Name
	if index := strings.IndexByte(name, ':'); index >= 0 {
		name = name[index+1:]
	}
	return name
}

type structureStart struct {
	pieces    []structurePiece
	junctions []structureJunction
}

type structureJunction struct {
	point beardBox
	owner beardBox
}

type structurePiece struct {
	name         string
	template     *structureTemplate
	templateName string
	processors   string
	element      templatePoolElementDef
	projection   string
	// placeAir 表示模板中的 air 方块需要实际写入（现代 single_pool_element
	// 只忽略 structure_block，不忽略 air；旧模板/化石/传送门忽略 air）。
	placeAir          bool
	feature           string
	position          [3]int
	origin            [3]int
	rotation          templateRotation
	mirror            bool
	mansionMirrorZ    bool
	connectors        []pieceConnector
	terrainAdaptation string
	groundLevelDelta  int
	generationDepth   int32
	// ruinedPortal 保存废弃传送门 setup 的 processor 快照与 postProcess
	// 标志；structureStartStore 的磁盘格式会持久化它，重启后重建相同的
	// 模板 processor 与 postProcess。
	ruinedPortal *ruinedPortalPostProcess
	// materialized 表示 template 已烘焙随机 processor/rot 结果，持久化时
	// 必须写绝对方块而不是只写模板名。
	materialized bool
	// 专用生成器（矿洞/要塞/下界要塞）直接提供绝对坐标方块或专用 postProcess。
	size   [3]int
	blocks []structureBlockPlacement
	// beardBoxes 是专用生成器展开的完整子盒（原版每个 StructurePiece 各有
	// 独立包围盒）；为空时 Beardifier 回退为 piece 的整块包围盒。
	beardBoxes []beardBox
	// children 是 list_pool_element 展开后的子元素（按官方顺序逐个放置）。
	// 它们与父片段共享 position/rotation，但每个子模板有独立的包围盒原点、
	// processor 结果与 projection/placeAir 语义。
	children []structurePiece
	// fortress 非 nil 时表示原版 NetherFortressPieces 专用片段；区块放置阶段
	// 按当前区块裁剪执行 postProcess，而不是写入预先展开的 blocks。
	fortress   *fortressPieceData
	stronghold *strongholdPieceData
	mineshaft  *mineshaftPieceData
	scattered  *scatteredPieceData
	igloo      *iglooPieceData
	oceanRuin  *oceanRuinPieceData
	monument   *monumentLayout
}

type structureBlockPlacement struct {
	pos    [3]int
	state  SurfaceBlock
	entity *GeneratedBlockEntity
}

type pieceConnector struct {
	pos               [3]int
	direction         string
	topDirection      string
	name              string
	target            string
	pool              string
	joint             string
	selectionPriority int
	placementPriority int
}

var (
	structureRuntimeOnce sync.Once
	structureRuntimeAll  *structureRuntime
	structureRuntimeErr  error
)

func loadStructureRuntime() (*structureRuntime, error) {
	structureRuntimeOnce.Do(func() {
		data, err := LoadStructureData()
		if err != nil {
			structureRuntimeErr = err
			return
		}
		runtime := &structureRuntime{
			data:     data,
			defs:     make(map[string]structureDefinition),
			pools:    make(map[string]*templatePool),
			cache:    make(map[structureStartKey]*structureStart),
			negCache: make(map[structureStartKey]struct{}),
		}
		for name, raw := range data.Structures {
			var encoded struct {
				Type               string              `json:"type"`
				Biomes             json.RawMessage     `json:"biomes"`
				Step               string              `json:"step"`
				StartPool          string              `json:"start_pool"`
				StartJigsawName    string              `json:"start_jigsaw_name"`
				ProjectStart       string              `json:"project_start_to_heightmap"`
				TerrainAdaptation  string              `json:"terrain_adaptation"`
				MineshaftType      string              `json:"mineshaft_type"`
				Size               int                 `json:"size"`
				MaxDistance        int                 `json:"max_distance_from_center"`
				UseExpansionHack   bool                `json:"use_expansion_hack"`
				StartHeight        json.RawMessage     `json:"start_height"`
				Height             json.RawMessage     `json:"height"`
				PoolAliases        json.RawMessage     `json:"pool_aliases"`
				DimensionPadding   json.RawMessage     `json:"dimension_padding"`
				Setups             []ruinedPortalSetup `json:"setups"`
				IsBeached          bool                `json:"is_beached"`
				BiomeTemp          string              `json:"biome_temp"`
				LargeProbability   float32             `json:"large_probability"`
				ClusterProbability float32             `json:"cluster_probability"`
			}
			if err := json.Unmarshal(raw, &encoded); err != nil {
				structureRuntimeErr = err
				return
			}
			def := structureDefinition{
				Type:                  qualify(encoded.Type),
				Step:                  qualify(encoded.Step),
				StartPool:             qualify(encoded.StartPool),
				StartJigsawName:       encoded.StartJigsawName,
				ProjectStart:          encoded.ProjectStart,
				TerrainAdaptation:     qualify(encoded.TerrainAdaptation),
				MineshaftType:         encoded.MineshaftType,
				Size:                  encoded.Size,
				MaxDistanceFromCenter: encoded.MaxDistance,
				UseExpansionHack:      encoded.UseExpansionHack,
				RuinedPortalSetups:    encoded.Setups,
				PoolAliases:           parsePoolAliasBindings(encoded.PoolAliases),
				IsBeached:             encoded.IsBeached,
				BiomeTemp:             encoded.BiomeTemp,
				LargeProbability:      encoded.LargeProbability,
				ClusterProbability:    encoded.ClusterProbability,
			}
			def.StartHeight = parseStructureStartHeight(encoded.StartHeight)
			if def.Type == "minecraft:nether_fossil" {
				def.StartHeight = parseStructureStartHeight(encoded.Height)
			}
			def.DimensionPaddingBottom, def.DimensionPaddingTop = parseDimensionPadding(encoded.DimensionPadding)
			var biomeNames []string
			if json.Unmarshal(encoded.Biomes, &biomeNames) == nil {
				// 原版结构 biomes 可以是单个标签或列表；列表时要求命中任意一个。
				parts := make([]string, 0, len(biomeNames))
				for _, name := range biomeNames {
					parts = append(parts, qualify(name))
				}
				def.Biomes = strings.Join(parts, "|")
			} else {
				var biomeName string
				if json.Unmarshal(encoded.Biomes, &biomeName) == nil {
					def.Biomes = qualify(biomeName)
				}
			}
			runtime.defs[name] = def
		}
		runtime.stepIndexes = buildStructureStepIndexes(runtime.defs)
		setNames := make([]string, 0, len(data.StructureSets))
		for name := range data.StructureSets {
			setNames = append(setNames, name)
		}
		sort.Strings(setNames)
		for _, setName := range setNames {
			raw := data.StructureSets[setName]
			var encoded struct {
				Placement struct {
					Type            string          `json:"type"`
					Spacing         int             `json:"spacing"`
					Separation      int             `json:"separation"`
					Salt            int             `json:"salt"`
					Frequency       float64         `json:"frequency"`
					FrequencyMethod string          `json:"frequency_reduction_method"`
					Count           int             `json:"count"`
					Distance        int             `json:"distance"`
					Spread          int             `json:"spread"`
					SpreadType      string          `json:"spread_type"`
					PreferredBiomes json.RawMessage `json:"preferred_biomes"`
				} `json:"placement"`
				Structures []struct {
					Structure string `json:"structure"`
					Weight    int    `json:"weight"`
				} `json:"structures"`
			}
			if err := json.Unmarshal(raw, &encoded); err != nil {
				structureRuntimeErr = err
				return
			}
			if encoded.Placement.Type != "minecraft:random_spread" && encoded.Placement.Type != "minecraft:concentric_rings" {
				continue
			}
			set := structureSetDefinition{
				Name:            setName,
				Spacing:         encoded.Placement.Spacing,
				Separation:      encoded.Placement.Separation,
				Salt:            encoded.Placement.Salt,
				Frequency:       encoded.Placement.Frequency,
				FrequencyMethod: encoded.Placement.FrequencyMethod,
				PlacementType:   encoded.Placement.Type,
				SpreadType:      strings.TrimPrefix(encoded.Placement.SpreadType, "minecraft:"),
				Count:           encoded.Placement.Count,
				Distance:        encoded.Placement.Distance,
				Spread:          encoded.Placement.Spread,
				PreferredBiomes: parseBiomeList(encoded.Placement.PreferredBiomes),
			}
			if set.Frequency <= 0 {
				set.Frequency = 1
			}
			for _, entry := range encoded.Structures {
				set.Structures = append(set.Structures, weightedStructure{Name: qualify(entry.Structure), Weight: entry.Weight})
			}
			runtime.sets = append(runtime.sets, set)
		}
		structureRuntimeAll = runtime
	})
	return structureRuntimeAll, structureRuntimeErr
}

type chunkStructureEntry struct {
	name       string
	step       int
	stepIndex  int
	start      *structureStart
	definition structureDefinition
}

func appendChunkStructureEntry(byStep map[int][]chunkStructureEntry, runtime *structureRuntime,
	structureName string, def structureDefinition, start *structureStart) map[int][]chunkStructureEntry {
	if start == nil || len(start.pieces) == 0 {
		return byStep
	}
	step := structureGenerationStep(def.Step)
	if byStep == nil {
		byStep = make(map[int][]chunkStructureEntry)
	}
	byStep[step] = append(byStep[step], chunkStructureEntry{
		name:       structureName,
		step:       step,
		stepIndex:  runtime.stepIndexes[structureName],
		start:      start,
		definition: def,
	})
	return byStep
}

// collectChunkStructuresByStep 收集与当前区块可能相交的全部结构起点，按官方
// GenerationStep.Decoration (0..10) 分组，并在同一 step 内按官方 STRUCTURE
// 注册表顺序排列，供 applyFeaturesWithPrior 精确交错执行。
func (r *Router) collectChunkStructuresByStep(chunk *GeneratedChunk, biomes *BiomeSource) map[int][]chunkStructureEntry {
	if !r.structuresEnabled {
		return nil
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil
	}
	if r.structureCacheDir != "" {
		runtime.SetStructureCacheDir(r.structureCacheDir)
	}
	var byStep map[int][]chunkStructureEntry
	for setIndex, set := range runtime.sets {
		if len(set.Structures) == 0 {
			continue
		}
		if set.PlacementType == "minecraft:concentric_rings" {
			const radius = 24
			for _, origin := range runtime.ringOriginsNear(r.seed, setIndex, set, biomes, chunk.ChunkX, chunk.ChunkZ, radius) {
				start := runtime.cachedStart(r.seed, setIndex, origin[0], origin[1], biomes, r)
				if start == nil {
					continue
				}
				structureName, definition, ok := runtime.selectStartStructure(r.seed, setIndex, origin[0], origin[1], biomes, r)
				if !ok {
					continue
				}
				byStep = appendChunkStructureEntry(byStep, runtime, structureName, definition, start)
			}
			continue
		}
		if set.Spacing <= 0 {
			continue
		}
		radius := 8
		startCellX := floorDiv(chunk.ChunkX-radius, set.Spacing)
		endCellX := floorDiv(chunk.ChunkX+radius, set.Spacing)
		startCellZ := floorDiv(chunk.ChunkZ-radius, set.Spacing)
		endCellZ := floorDiv(chunk.ChunkZ+radius, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(r.seed, set, cellX, cellZ)
				if !structureFrequencyAllows(r.seed, set, originX, originZ) {
					continue
				}
				if originX < chunk.ChunkX-radius || originX > chunk.ChunkX+radius ||
					originZ < chunk.ChunkZ-radius || originZ > chunk.ChunkZ+radius {
					continue
				}
				start := runtime.cachedStart(r.seed, setIndex, originX, originZ, biomes, r)
				if start == nil {
					continue
				}
				structureName, definition, ok := runtime.selectStartStructure(r.seed, setIndex, originX, originZ, biomes, r)
				if !ok {
					continue
				}
				byStep = appendChunkStructureEntry(byStep, runtime, structureName, definition, start)
			}
		}
	}
	for step := range byStep {
		entries := byStep[step]
		if len(entries) > 1 {
			slices.SortStableFunc(entries, func(a, b chunkStructureEntry) int {
				return cmp.Compare(a.stepIndex, b.stepIndex)
			})
		}
	}
	return byStep
}

func (r *Router) placeChunkStructuresForStep(chunk *GeneratedChunk, biomes *BiomeSource, entries []chunkStructureEntry,
	decorationSeed int64, structureRandoms map[string]*legacyRandom, world *featureWorld, skipTerrainAdaptation bool) *featureWorld {
	for _, entry := range entries {
		structureRandom := structureRandoms[entry.name]
		if structureRandom == nil {
			structureRandom = newFeatureRandom(0)
			structureRandom.setSeed(decorationSeed + int64(entry.stepIndex) + int64(10000*entry.step))
			structureRandoms[entry.name] = structureRandom
		}
		world = r.placeStructurePieces(chunk, entry.start.pieces, biomes, structureRandom, world, skipTerrainAdaptation)
	}
	return world
}

func isInlineStepStructure(entry chunkStructureEntry) bool {
	if entry.step != 4 && entry.step != 7 {
		return false
	}
	adapt := strings.TrimPrefix(entry.definition.TerrainAdaptation, "minecraft:")
	return adapt == "" || adapt == "none"
}

var r2103StructRandomMapPool = sync.Pool{
	New: func() any {
		return make(map[string]*legacyRandom, 8)
	},
}

func r2103AcquireStructRandoms() map[string]*legacyRandom {
	return r2103StructRandomMapPool.Get().(map[string]*legacyRandom)
}

func r2103ReleaseStructRandoms(m map[string]*legacyRandom) {
	if m == nil || len(m) > 64 {
		return
	}
	clear(m)
	r2103StructRandomMapPool.Put(m)
}

func (r *Router) applyStructuresExceptInlineSurface(chunk *GeneratedChunk, biomes *BiomeSource, skipTerrainAdaptation bool) {
	if !r.structuresEnabled {
		return
	}
	byStep := r.collectChunkStructuresByStep(chunk, biomes)
	if len(byStep) == 0 {
		return
	}
	decorationRandom := newFeatureWorldgenRandom()
	decorationSeed := decorationRandom.setDecorationSeed(r.seed, chunk.MinX, chunk.MinZ)
	structureRandoms := r2103AcquireStructRandoms()
	defer r2103ReleaseStructRandoms(structureRandoms)
	var world *featureWorld
	for step := 0; step <= 10; step++ {
		entries := byStep[step]
		if len(entries) == 0 {
			continue
		}
		if step == 4 || step == 7 {
			var filteredBuf [16]chunkStructureEntry
			filtered := filteredBuf[:0]
			for _, entry := range entries {
				if !isInlineStepStructure(entry) {
					filtered = append(filtered, entry)
				}
			}
			entries = filtered
		}
		if len(entries) > 0 {
			world = r.placeChunkStructuresForStep(chunk, biomes, entries, decorationSeed, structureRandoms, world, skipTerrainAdaptation)
		}
	}
}

// applyStructures 在区块生成末尾放置结构。jigsaw 结构与要塞/矿洞/末地城
// 等专用生成器都通过 buildStructure 进入统一的放置路径。
func (r *Router) applyStructures(chunk *GeneratedChunk, biomes *BiomeSource, skipTerrainAdaptation bool) {
	if !r.structuresEnabled {
		return
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return
	}
	if r.structureCacheDir != "" {
		runtime.SetStructureCacheDir(r.structureCacheDir)
	}
	decorationRandom := newFeatureWorldgenRandom()
	decorationSeed := decorationRandom.setDecorationSeed(r.seed, chunk.MinX, chunk.MinZ)
	structureRandoms := r2103AcquireStructRandoms()
	defer r2103ReleaseStructRandoms(structureRandoms)
	var featureWorld *featureWorld
	for setIndex, set := range runtime.sets {
		if len(set.Structures) == 0 {
			continue
		}
		if set.PlacementType == "minecraft:concentric_rings" {
			featureWorld = r.applyConcentricStructures(chunk, setIndex, set, biomes, decorationSeed, structureRandoms, featureWorld, skipTerrainAdaptation)
			continue
		}
		if set.Spacing <= 0 {
			continue
		}
		radius := 8
		startCellX := floorDiv(chunk.ChunkX-radius, set.Spacing)
		endCellX := floorDiv(chunk.ChunkX+radius, set.Spacing)
		startCellZ := floorDiv(chunk.ChunkZ-radius, set.Spacing)
		endCellZ := floorDiv(chunk.ChunkZ+radius, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(r.seed, set, cellX, cellZ)
				if !structureFrequencyAllows(r.seed, set, originX, originZ) {
					continue
				}
				if originX < chunk.ChunkX-radius || originX > chunk.ChunkX+radius ||
					originZ < chunk.ChunkZ-radius || originZ > chunk.ChunkZ+radius {
					continue
				}
				start := runtime.cachedStart(r.seed, setIndex, originX, originZ, biomes, r)
				if start == nil {
					continue
				}
				structureName, definition, ok := runtime.selectStartStructure(r.seed, setIndex, originX, originZ, biomes, r)
				if !ok {
					continue
				}
				structureRandom := structureRandoms[structureName]
				if structureRandom == nil {
					structureRandom = newFeatureRandom(0)
					featureIndex := runtime.stepIndexes[structureName]
					step := structureGenerationStep(definition.Step)
					structureRandom.setSeed(decorationSeed + int64(featureIndex) + int64(10000*step))
					structureRandoms[structureName] = structureRandom
				}
				featureWorld = r.placeStructurePieces(chunk, start.pieces, biomes, structureRandom, featureWorld, skipTerrainAdaptation)
			}
		}
	}
}

// placeStructurePieces 把一个结构起点的全部 piece 放入区块，并返回（可能
// 被惰性创建的）featureWorld。区块生成与 /place structure 共用这一入口，
// 保证模板旋转、结构标记、FeaturePoolElement 与随机流完全一致。
func (r *Router) placeStructurePieces(chunk *GeneratedChunk, pieces []structurePiece, biomes *BiomeSource,
	structureRandom *legacyRandom, featureWorld *featureWorld, skipTerrainAdaptation bool) *featureWorld {
	// StructureStart.placeInChunk 的处理器位置谓词锚点：首片段包围盒中心
	// 的 x/z 与首片段 minY（原版 new BlockPos(box.getCenter().x, box.minY, z)）。
	anchor := [3]int{}
	if len(pieces) > 0 {
		box := jigsawPieceBox(pieces[0])
		anchor = [3]int{
			box.minX + (box.maxX-box.minX+1)/2,
			box.minY,
			box.minZ + (box.maxZ-box.minZ+1)/2,
		}
	}
	for _, piece := range pieces {
		// 原版 StructureStart.placeInChunk 只对与当前区块相交的片段调用
		// postProcess；不相交片段既不写入方块，也不消耗当前区块共享随机流。
		if piece.size != [3]int{} && !jigsawPieceIntersectsChunk(piece, chunk) {
			continue
		}
		if piece.feature != "" {
			// FeaturePoolElement 是结构 piece 本身：官方只在该 piece 的
			// 1×1×1 包围盒与当前 chunk 相交时调用 PlacedFeature.place，
			// 不消费随机数的无关 piece 必须跳过。
			if jigsawPieceIntersectsChunk(piece, chunk) && r.features != nil {
				placed, ok := r.features.placed[piece.feature]
				if ok && placed.supported && placed.hasRuntime() {
					if featureWorld == nil {
						featureWorld = r.newFeatureWorld(chunk)
					}
					r.applyPlacedFeatureFrom(chunk, featureWorld, structureRandom, placed, biomes,
						featurePosition{x: piece.origin[0], y: piece.origin[1], z: piece.origin[2]})
				}
			}
			continue
		}
		if piece.fortress != nil {
			placeFortressPiece(chunk, featureWorld, piece)
			continue
		}
		if piece.stronghold != nil {
			placeStrongholdPiece(chunk, piece, structureRandom)
			continue
		}
		if piece.mineshaft != nil {
			placeMineshaftPiece(chunk, piece, biomes, structureRandom)
			continue
		}
		if piece.scattered != nil {
			placeScatteredPiece(chunk, piece, structureRandom)
			continue
		}
		if piece.igloo != nil {
			placeIglooPiece(chunk, piece, structureRandom)
			continue
		}
		if piece.oceanRuin != nil {
			placeOceanRuinPiece(chunk, piece, structureRandom, r.setting.SeaLevel)
			continue
		}
		if piece.monument != nil {
			placeMonumentPiece(chunk, piece, structureRandom, r.setting.SeaLevel)
			continue
		}
		if len(piece.children) > 0 {
			random := newLegacyRandom(r.seed + int64(piece.origin[0])*31 + int64(piece.origin[1])*17 + int64(piece.origin[2])*13)
			if featureWorld == nil {
				featureWorld = r.newFeatureWorld(chunk)
			}
			for _, child := range piece.children {
				if child.feature != "" {
					if jigsawPieceIntersectsChunk(child, chunk) && r.features != nil {
						if placed, ok := r.features.placed[child.feature]; ok && placed.supported && placed.hasRuntime() {
							r.applyPlacedFeatureFrom(chunk, featureWorld, structureRandom, placed, biomes,
								featurePosition{x: child.origin[0], y: child.origin[1], z: child.origin[2]})
						}
					}
					continue
				}
				if child.template == nil {
					continue
				}
				if !skipTerrainAdaptation {
					adaptStructureTerrain(chunk, child)
				}
				placeTemplateWithWorldProjectionAnchor(chunk, featureWorld, child.template,
					child.origin[0], child.origin[1], child.origin[2], child.rotation, child.mirror, random, structureRandom, child.projection, anchor, child.placeAir)
			}
			continue
		}
		if piece.template == nil {
			placeStructureBlocks(chunk, piece)
			continue
		}
		if !skipTerrainAdaptation {
			adaptStructureTerrain(chunk, piece)
		}
		random := newLegacyRandom(r.seed + int64(piece.origin[0])*31 + int64(piece.origin[1])*17 + int64(piece.origin[2])*13)
		if featureWorld == nil {
			featureWorld = r.newFeatureWorld(chunk)
		}
		if piece.ruinedPortal != nil {
			// 废弃传送门需要放置前快照来执行 protected_blocks /
			// lava_submerged 边界；其它结构继续走通用放置路径。
			placeRuinedPortalTemplate(chunk, featureWorld, piece, random)
		} else if isMansionPiece(piece) || isEndCityPiece(piece) {
			placeTemplateWithSettings(chunk, featureWorld, piece.template, piece.origin[0], piece.origin[1], piece.origin[2],
				piece.rotation, piece.mirror, random, structureRandom, piece.projection, anchor, piece.placeAir,
				&piece)
		} else {
			placeTemplateWithWorldProjectionAnchor(chunk, featureWorld, piece.template,
				piece.origin[0], piece.origin[1], piece.origin[2], piece.rotation, piece.mirror, random, structureRandom, piece.projection, anchor, piece.placeAir)
			if strings.HasPrefix(piece.templateName, "minecraft:nether_fossils/") {
				postProcessNetherFossil(chunk, piece, r.seed)
			}
		}
		postProcessRuinedPortalPiece(chunk, piece)
	}
	if len(pieces) != 0 && isMansionPiece(pieces[0]) {
		placeMansionFoundation(chunk, pieces, pieces[0].origin[1])
	}
	return featureWorld
}

func isMansionPiece(piece structurePiece) bool {
	return piece.groundLevelDelta == 0 && strings.HasPrefix(piece.templateName, "minecraft:woodland_mansion/")
}

func isEndCityPiece(piece structurePiece) bool {
	return piece.groundLevelDelta == 0 && strings.HasPrefix(piece.templateName, "minecraft:end_city/")
}

func jigsawPieceIntersectsChunk(piece structurePiece, chunk *GeneratedChunk) bool {
	box := jigsawPieceBox(piece)
	return box.maxX >= chunk.MinX && box.minX < chunk.MinX+16 &&
		box.maxZ >= chunk.MinZ && box.minZ < chunk.MinZ+16 &&
		box.maxY >= chunk.MinY && box.minY < chunk.MinY+chunk.Height
}

func randomSpreadOrigin(seed int64, set structureSetDefinition, cellX, cellZ int) (int, int) {
	rangeSize := set.Spacing - set.Separation
	if rangeSize <= 0 {
		rangeSize = 1
	}
	random := newLegacyRandom(seed + int64(set.Salt) + int64(cellX)*341873128712 + int64(cellZ)*132897987541)
	// 随机流顺序与官方 RandomSpreadStructurePlacement.getPotentialStructureChunk
	// 一致：先取 X 偏移，再取 Z 偏移；triangular 每个轴消费两次 nextInt
	// 并取平均（RandomSpreadType.evaluate）。
	x := cellX*set.Spacing + randomSpreadOffset(random, set.SpreadType, rangeSize)
	z := cellZ*set.Spacing + randomSpreadOffset(random, set.SpreadType, rangeSize)
	return x, z
}

// randomSpreadOffset 对应 RandomSpreadType.evaluate：
//
//	linear:     nextInt(bound)
//	triangular: (nextInt(bound) + nextInt(bound)) / 2
func randomSpreadOffset(random *legacyRandom, spreadType string, bound int) int {
	if spreadType == "triangular" {
		return (random.nextIntBounded(bound) + random.nextIntBounded(bound)) / 2
	}
	return random.nextIntBounded(bound)
}

const (
	structureStartCacheLimit = 256
	structureNegCacheLimit   = 2048
)

func (r *structureRuntime) cacheGet(key structureStartKey) (*structureStart, bool) {
	r.cacheMu.RLock()
	defer r.cacheMu.RUnlock()
	if start, ok := r.cache[key]; ok {
		return start, true
	}
	if _, ok := r.negCache[key]; ok {
		return nil, true
	}
	return nil, false
}

func (r *structureRuntime) cachePut(key structureStartKey, start *structureStart) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	if r.negCache != nil {
		delete(r.negCache, key)
	}
	if _, exists := r.cache[key]; !exists {
		r.cacheOrder = append(r.cacheOrder, key)
	}
	r.cache[key] = start
	if len(r.cacheOrder) > structureStartCacheLimit {
		drop := len(r.cacheOrder) - structureStartCacheLimit
		for i := 0; i < drop; i++ {
			delete(r.cache, r.cacheOrder[i])
		}
		n := copy(r.cacheOrder, r.cacheOrder[drop:])
		clear(r.cacheOrder[n:])
		r.cacheOrder = r.cacheOrder[:n]
	}
}

func (r *structureRuntime) cachePutNeg(key structureStartKey) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	if _, exists := r.cache[key]; exists {
		return
	}
	if r.negCache == nil {
		r.negCache = make(map[structureStartKey]struct{})
	}
	if _, exists := r.negCache[key]; !exists {
		r.negCacheOrder = append(r.negCacheOrder, key)
		r.negCache[key] = struct{}{}
	}
	if len(r.negCacheOrder) > structureNegCacheLimit {
		drop := len(r.negCacheOrder) - structureNegCacheLimit
		for i := 0; i < drop; i++ {
			delete(r.negCache, r.negCacheOrder[i])
		}
		n := copy(r.negCacheOrder, r.negCacheOrder[drop:])
		clear(r.negCacheOrder[n:])
		r.negCacheOrder = r.negCacheOrder[:n]
	}
}

func (r *structureRuntime) cachedStart(seed int64, setIndex, originX, originZ int, biomes *BiomeSource, router *Router) *structureStart {
	key := structureStartKey{dimension: structureDimensionKey(router), seed: seed, set: setIndex, originX: originX, originZ: originZ}
	if cached, ok := r.cacheGet(key); ok {
		return cached
	}
	// 先尝试磁盘 start；没有时再构建。原版 start 会在区块状态中持久化，
	// 这里用独立目录保存展开后的 pieces，保证重启前后一致。
	if start, ok := r.startStore().load(key, r); ok {
		r.cachePut(key, start)
		return start
	}
	start := r.buildStart(seed, setIndex, originX, originZ, biomes, router)
	if start == nil {
		r.cachePutNeg(key)
		return nil
	}
	r.cachePut(key, start)
	r.startStore().save(key, start)
	return start
}

// startStore 返回当前的 structure start 磁盘缓存 store。
// store 不可变（dir 只在创建时设置），目录变化时整体替换原子指针，因此热路径
// 读无需加锁，返回值也可以被多个生成 worker 同时使用。
func (r *structureRuntime) startStore() *structureStartStore {
	if s := r.storePtr.Load(); s != nil {
		return s
	}
	r.storeMu.Lock()
	defer r.storeMu.Unlock()
	if s := r.storePtr.Load(); s != nil {
		return s
	}
	s := &structureStartStore{}
	r.storePtr.Store(s)
	return s
}

// SetStructureCacheDir 配置结构 start 的磁盘缓存目录；空字符串关闭持久化。
//
// applyStructures 与 BeardifierForChunk 每个区块都会调用一次，因此目录未变化时
// 必须直接返回：store 是不可变的，改目录要替换指针，不能去写并发读取的
// store.dir（那会是数据竞争）；同时避免每区块替换实例造成分配。
func (r *structureRuntime) SetStructureCacheDir(dir string) {
	if s := r.storePtr.Load(); s != nil && s.dir == dir {
		return
	}
	r.storeMu.Lock()
	defer r.storeMu.Unlock()
	if s := r.storePtr.Load(); s != nil && s.dir == dir {
		return
	}
	r.storePtr.Store(&structureStartStore{dir: dir})
}

func (r *structureRuntime) selectStartStructure(seed int64, setIndex, originX, originZ int,
	biomes *BiomeSource, router *Router) (string, structureDefinition, bool) {
	set := r.sets[setIndex]
	// 原版 ChunkGenerator.createStructures 用当前候选区块坐标（结构起点的
	// chunk 坐标，不是结构集网格 cell 坐标）初始化结构集选择随机流。
	var random legacyRandom
	random.setLargeFeatureSeed(seed, originX, originZ)
	var remBuf [8]weightedStructure
	var remaining []weightedStructure
	if len(set.Structures) <= len(remBuf) {
		remaining = remBuf[:len(set.Structures)]
		copy(remaining, set.Structures)
	} else {
		remaining = append([]weightedStructure(nil), set.Structures...)
	}
	for len(remaining) > 0 {
		index := chooseWeightedStructureIndex(remaining, &random)
		choice := remaining[index].Name
		remaining = append(remaining[:index], remaining[index+1:]...)
		def, ok := r.defs[choice]
		if !ok {
			continue
		}
		x, z := originX*16+8, originZ*16+8
		y := r.biomeSampleY(router, def, originX, originZ)
		if def.Type == "minecraft:ocean_monument" {
			if !r.biomeAllowed(def, biomes, x, y, z) || !monumentSurroundingsAllowed(biomes, x+1, router.setting.SeaLevel, z+1) {
				continue
			}
			y = r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z)
		}
		if r.biomeAllowed(def, biomes, x, y, z) {
			return choice, def, true
		}
	}
	return "", structureDefinition{}, false
}

func (r *structureRuntime) buildStart(seed int64, setIndex, originX, originZ int, biomes *BiomeSource, router *Router) *structureStart {
	set := r.sets[setIndex]
	cellX, cellZ := originX, originZ
	if set.Spacing > 0 {
		cellX = floorDiv(originX, set.Spacing)
		cellZ = floorDiv(originZ, set.Spacing)
	}
	// 原版 Structure.GenerationContext.makeRandom 用 new WorldgenRandom(
	// new LegacyRandomSource(0L))，再 setLargeFeatureSeed(worldSeed, chunkX,
	// chunkZ)；set.Salt 只参与结构起点网格的哈希，不能再次混入这里。
	_, def, ok := r.selectStartStructure(seed, setIndex, originX, originZ, biomes, router)
	if !ok {
		return nil
	}
	return r.buildStructure(def, seed, originX, originZ, cellX, cellZ, router)
}

// buildStructure 按结构定义构造一个起点。buildStart 在结构集候选/群系筛选
// 之后调用它；/place structure 也直接调用它，从而复用完全相同的模板池、
// 随机流与专用生成器路径。
func (r *structureRuntime) buildStructure(def structureDefinition, seed int64, originX, originZ, cellX, cellZ int, router *Router) *structureStart {
	if def.Type == "minecraft:end_city" {
		return r.buildEndCity(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:mineshaft" {
		return r.buildMineshaft(seed, originX, originZ, def, router)
	}
	if def.Type == "minecraft:stronghold" {
		return r.buildStronghold(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:fortress" {
		return r.buildFortress(seed, originX, originZ, def, router)
	}
	if def.Type == "minecraft:nether_fossil" {
		return r.buildNetherFossil(seed, originX, originZ, def, router)
	}
	if def.Type == "minecraft:ruined_portal" {
		return r.buildRuinedPortalWithDefinition(seed, originX, originZ, def, router)
	}
	if def.Type == "minecraft:buried_treasure" {
		return r.buildBuriedTreasure(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:shipwreck" {
		return r.buildShipwreckWithDefinition(def, seed, originX, originZ, router)
	}
	if def.Type == "minecraft:igloo" {
		return r.buildIgloo(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:woodland_mansion" {
		return r.buildWoodlandMansion(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:desert_pyramid" {
		return r.buildDesertPyramid(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:jungle_temple" {
		return r.buildJungleTemple(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:ocean_monument" {
		return r.buildOceanMonument(seed, originX, originZ, router)
	}
	if def.Type == "minecraft:ocean_ruin" {
		return r.buildOceanRuinWithDefinition(def, seed, originX, originZ, router)
	}
	if def.Type == "minecraft:swamp_hut" {
		return r.buildSwampHut(seed, originX, originZ, router)
	}
	if def.Type != "minecraft:jigsaw" || def.StartPool == "" {
		return nil
	}
	// 原版结构起点生成使用独立 GenerationContext 随机流，种子为
	// setLargeFeatureSeed(worldSeed, originChunkX, originChunkZ)。同一个
	// 随机流依次用于：uniform start_height 采样、起点旋转、起点模板池选择、
	// 以及后续 jigsaw 展开；不能换成结构集网格坐标或分叉成第二个随机流。
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	startX := originX * 16
	startZ := originZ * 16
	heightOffset, hasHeight := r.structureStartHeightValueWithRandom(router, def, startX, startZ, random)
	if !hasHeight {
		heightOffset = 0
	}
	rotation := templateRotation(random.nextIntBounded(4))
	poolAliases := structurePoolAliasesAt(def, seed, [3]int{startX, heightOffset, startZ})
	element, ok := r.choosePoolElement(resolvePoolAlias(poolAliases, def.StartPool), random)
	if !ok {
		return nil
	}
	template, err := r.data.ParsedTemplate(element.Location)
	if err != nil {
		return nil
	}
	startPosition := [3]int{startX, heightOffset, startZ}
	if def.StartJigsawName != "" {
		// 原版 JigsawPlacement.addPieces 在 start_jigsaw_name 存在时用模板内
		// 命名的 jigsaw 方块（ancient_city 的 city_anchor）对准生成点，模板
		// 最小角不再等于生成点；不处理会让整座远古城市高 24 格并露出地表。
		anchor, ok := findJigsawStartAnchor(shuffledJigsaws(template, random), rotation, def.StartJigsawName)
		if !ok {
			return nil
		}
		startPosition = [3]int{startX - anchor[0], heightOffset - anchor[1], startZ - anchor[2]}
	}
	if def.ProjectStart != "" {
		// project_start_to_heightmap 取起点片段包围盒中心的高度图，并叠加
		// start_height 偏移；JigsawPlacement 随后再减去 ground_level_delta=1。
		size := transformedSize(template.Size, rotation)
		centerX := startPosition[0] + (size[0]-1)/2
		centerZ := startPosition[2] + (size[2]-1)/2
		topPlusOne := r.startHeight(router, structureDefinition{ProjectStart: def.ProjectStart}, centerX, centerZ)
		startPosition[1] = heightOffset + topPlusOne - 1
	} else {
		// 原版 JigsawPlacement 把起点片段的 ground_level_delta（池元素高度，
		// single/legacy/list 均为 1）计入高度：minY = startPos.y - 1。
		startPosition[1]--
	}
	if startPosition[1] < -64 {
		startPosition[1] = -64
	}
	piece := makeJigsawPiece(r, element, template, startPosition[0], startPosition[1], startPosition[2], rotation)
	piece.terrainAdaptation = def.TerrainAdaptation
	start := &structureStart{pieces: []structurePiece{piece}}
	if (def.DimensionPaddingBottom != 0 || def.DimensionPaddingTop != 0) &&
		(piece.origin[1] < router.setting.MinY+def.DimensionPaddingBottom ||
			jigsawPieceBox(piece).maxY >= router.setting.MinY+router.chunkHeight-def.DimensionPaddingTop) {
		return nil
	}
	centerY := heightOffset
	if def.ProjectStart != "" {
		centerY = piece.position[1] + piece.groundLevelDelta
	}
	r.expandJigsawStartAt(def, piece, start, random, router, "", poolAliases, centerY)
	return start
}

// expandJigsawStart 在已选定的起点片段上按模板池连接展开子片段，并在
// 最后应用处理器列表。poolOverride 非空时替换每个连接点的候选池
// （供 /place jigsaw 的 target_pool 使用）；世界生成传空字符串保持原语义。
func (r *structureRuntime) expandJigsawStart(def structureDefinition, piece structurePiece, start *structureStart, random *legacyRandom, router *Router, poolOverride string) {
	poolAliases := structurePoolAliasesAt(def, router.seed, piece.position)
	r.expandJigsawStartAt(def, piece, start, random, router, poolOverride, poolAliases, piece.position[1])
}

func (r *structureRuntime) expandJigsawStartAt(def structureDefinition, piece structurePiece, start *structureStart, random *legacyRandom, router *Router, poolOverride string, poolAliases map[string]string, centerY int) {
	startBox := jigsawPieceBox(piece)
	center := [3]int{(startBox.minX + startBox.maxX) / 2, centerY, (startBox.minZ + startBox.maxZ) / 2}
	radius := def.MaxDistanceFromCenter
	if radius <= 0 {
		radius = 80
	}
	// 原版 JigsawStructure.dimension_padding 把自由空间限制在维度边界内缩
	// bottom/top 格；trial_chambers 的 dimension_padding=10 防止片段贴到
	// 世界底部/顶部。这里把同一约束施加在展开的初始自由空间上。
	// dimension_padding 约束的是维度高度（dimension_type.height），不是
	// 噪声地形高度。下界/末地噪声只有 128 高，但区块仍是 256，下界堡垒和
	// 末地城等结构可以占用 128 以上的空间。
	worldMinY, worldMaxY := router.setting.MinY, router.setting.MinY+router.chunkHeight
	if router.chunkHeight <= 0 {
		// 手工构造的空 Router（测试/命令调试）没有维度高度，回退到主世界。
		worldMinY, worldMaxY = -64, 320
	}
	minY := max(worldMinY+def.DimensionPaddingBottom, center[1]-radius)
	maxYExclusive := min(worldMaxY-def.DimensionPaddingTop, center[1]+radius+1)
	if maxYExclusive <= minY {
		maxYExclusive = minY + 1
	}
	free := &jigsawFreeSpace{boxes: []jigsawShapeBox{{
		minX: int64(center[0]-radius) * 4,
		minY: int64(minY) * 4,
		minZ: int64(center[2]-radius) * 4,
		maxX: int64(center[0]+radius+1) * 4,
		maxY: int64(maxYExclusive) * 4,
		maxZ: int64(center[2]+radius+1) * 4,
	}}}
	free.remove(jigsawShapeFromRect(startBox))
	// 原版 JigsawPlacement.Placer 使用 placement_priority 最高优先的队列
	//（同优先级 FIFO），而不是按深度 BFS。
	type queuedPiece struct {
		piece    structurePiece
		depth    int
		priority int
		sequence int
		free     *jigsawFreeSpace
	}
	queue := make([]queuedPiece, 0, 32)
	sequence := 0
	enqueue := func(item queuedPiece) {
		item.sequence = sequence
		sequence++
		index := sort.Search(len(queue), func(index int) bool {
			if queue[index].priority != item.priority {
				return queue[index].priority < item.priority
			}
			return queue[index].sequence > item.sequence
		})
		queue = append(queue, queuedPiece{})
		copy(queue[index+1:], queue[index:])
		queue[index] = item
	}
	var expand func(structurePiece, int, *jigsawFreeSpace)
	expand = func(current structurePiece, depth int, currentFree *jigsawFreeSpace) {
		currentBox := jigsawPieceBox(current)
		currentConnectors := r.shuffledPieceConnectors(current, random)
		var localInsideFree *jigsawFreeSpace
		var candidatesBuf [16]templatePoolElementDef
		candidates := candidatesBuf[:0]
		for _, sourceConnector := range currentConnectors {
			poolName := resolvePoolAlias(poolAliases, sourceConnector.pool)
			if poolOverride != "" {
				poolName = poolOverride
			}
			if poolName == "" || poolName == "minecraft:empty" {
				continue
			}
			normalPool, _ := r.pool(poolName)
			if normalPool == nil || len(normalPool.Elements) == 0 {
				continue
			}
			if normalPool.Fallback != "" && normalPool.Fallback != "minecraft:empty" {
				fallback, _ := r.pool(normalPool.Fallback)
				if fallback == nil || len(fallback.Elements) == 0 {
					continue
				}
			}
			sourceDirection := directionVector(sourceConnector.direction)
			sourceFront := [3]int{
				sourceConnector.pos[0] + sourceDirection[0],
				sourceConnector.pos[1] + sourceDirection[1],
				sourceConnector.pos[2] + sourceDirection[2],
			}
			sourceYOffset := sourceConnector.pos[1] - currentBox.minY
			branchFree := currentFree
			if currentBox.contains(sourceFront) {
				if localInsideFree == nil {
					localInsideFree = jigsawFreeSpaceFromRect(currentBox)
				}
				branchFree = localInsideFree
			}

			candidates = candidates[:0]
			if depth != def.Size {
				candidates = r.r1504AppendShuffledPoolElements(candidates, poolName, random)
			}
			if normalPool.Fallback != "" && normalPool.Fallback != "minecraft:empty" {
				candidates = r.r1504AppendShuffledPoolElements(candidates, normalPool.Fallback, random)
			}
			if len(candidates) == 0 {
				continue
			}

			surfaceY := 0
			haveSurfaceY := false
			placed := false
			for _, targetElement := range candidates {
				if isEmptyPoolElement(targetElement) {
					break
				}
				targetTemplate, _ := r.jigsawElementTemplate(targetElement)
				rotations := shuffledRotations(random)
				for _, targetRotation := range rotations {
					targetJigsaws, initialBox, ok := r.jigsawElementGeometry(targetElement, targetRotation, random)
					if !ok {
						continue
					}
					requiredClearance := 0
					if def.UseExpansionHack && initialBox.height() <= 16 {
						requiredClearance = r.requiredJigsawClearance(targetJigsaws, targetRotation, initialBox)
					}
					targetRigid := isRigidPoolElementDef(targetElement)
					for _, targetJigsaw := range targetJigsaws {
						if !jigsawConnectorsAttach(sourceConnector, targetJigsaw, targetRotation) {
							continue
						}
						targetLocal := transformJigsawPos(targetJigsaw.Pos, targetRotation)
						candidatePosition := [3]int{
							sourceFront[0] - targetLocal[0],
							sourceFront[1] - targetLocal[1],
							sourceFront[2] - targetLocal[2],
						}
						targetBox := r.jigsawElementBox(targetElement, targetTemplate, candidatePosition, targetRotation)
						horizontalOffset := sourceYOffset - targetLocal[1] + sourceDirection[1]
						desiredBaseY := currentBox.minY + horizontalOffset
						if !(isRigidPoolElement(current) && targetRigid) {
							if !haveSurfaceY {
								surfaceY = r.worldgenSurfaceHeight(router, sourceConnector.pos[0], sourceConnector.pos[2])
								haveSurfaceY = true
							}
							desiredBaseY = surfaceY - targetLocal[1]
						}
						yOffset := desiredBaseY - targetBox.minY
						candidatePosition[1] += yOffset
						targetBox.minY += yOffset
						targetBox.maxY += yOffset
						if requiredClearance > 0 {
							// 原版 ffg.l() - ffg.i() 是闭区间跨度（height-1），
							// 不是 ffg.e() 的方块数量。差这一格会多展开一层，
							// 改变碰撞，并把房屋包围盒持续放大。
							targetBox.includeY(targetBox.minY + max(requiredClearance+1, targetBox.maxY-targetBox.minY))
						}
						expandedBox := jigsawShapeFromRect(targetBox)
						expandedBox.minX++
						expandedBox.minY++
						expandedBox.minZ++
						expandedBox.maxX--
						expandedBox.maxY--
						expandedBox.maxZ--
						if !branchFree.contains(expandedBox) {
							continue
						}

						targetPiece := makeJigsawPieceAtBox(targetElement, targetTemplate, candidatePosition, targetRotation, targetBox)
						targetPiece.terrainAdaptation = def.TerrainAdaptation
						currentRigid := isRigidPoolElement(current)
						childGroundLevelDelta := 1
						if targetRigid {
							childGroundLevelDelta = current.groundLevelDelta - horizontalOffset
						}
						targetPiece.groundLevelDelta = childGroundLevelDelta
						junctionBaseY := sourceConnector.pos[1]
						if !currentRigid {
							if targetRigid {
								junctionBaseY = desiredBaseY + targetLocal[1]
							} else {
								junctionBaseY = surfaceY + horizontalOffset/2
							}
						}
						start.pieces = append(start.pieces, targetPiece)
						start.junctions = append(start.junctions,
							structureJunction{
								point: pointBeardBox(sourceFront[0], junctionBaseY-sourceYOffset+current.groundLevelDelta, sourceFront[2]),
								owner: jigsawRectToBeardBox(currentBox),
							},
							structureJunction{
								point: pointBeardBox(sourceConnector.pos[0], junctionBaseY-targetLocal[1]+childGroundLevelDelta, sourceConnector.pos[2]),
								owner: jigsawRectToBeardBox(targetBox),
							})
						branchFree.remove(jigsawShapeFromRect(targetBox))
						if depth+1 <= def.Size {
							enqueue(queuedPiece{
								piece:    targetPiece,
								depth:    depth + 1,
								priority: sourceConnector.placementPriority,
								free:     branchFree,
							})
						}
						placed = true
						break
					}
					if placed {
						break
					}
				}
				if placed {
					break
				}
			}
		}
	}
	expand(piece, 0, free)
	for len(queue) > 0 {
		item := queue[0]
		n := copy(queue, queue[1:])
		queue[n] = queuedPiece{}
		queue = queue[:n]
		expand(item.piece, item.depth, item.free)
	}
	for index := range start.pieces {
		target := &start.pieces[index]
		if target.template != nil && target.processors != "" {
			target.template = r.applyProcessorList(target.template, target.processors, random)
		}
		if isListPoolElement(target.element) {
			target.children = r.materializeListChildren(target.element, *target, random)
		}
	}
}

// shuffleList 对应 bhs.c(List, RandomSource)：i 从 len 递减到 2，
// j = nextInt(i)，交换 i-1 与 j。
func shuffleList[T any](items []T, random *legacyRandom) {
	for i := len(items); i > 1; i-- {
		j := random.nextIntBounded(i)
		items[i-1], items[j] = items[j], items[i-1]
	}
}

// shuffledJigsaws 对应 StructurePoolElement.getShuffledJigsawBlocks：
// 模板扫描顺序 → 洗牌 → selection_priority 稳定降序。
func shuffledJigsaws(template *structureTemplate, random *legacyRandom) []jigsawBlock {
	jigsaws := template.jigsawBlocks()
	shuffleList(jigsaws, random)
	slices.SortStableFunc(jigsaws, func(a, b jigsawBlock) int {
		return cmp.Compare(b.SelectionPriority, a.SelectionPriority)
	})
	return jigsaws
}

func shuffledRotations(random *legacyRandom) [4]templateRotation {
	rotations := [4]templateRotation{rotateNone, rotateClockwise90, rotate180, rotateCounterClockwise90}
	shuffleList(rotations[:], random)
	return rotations
}

func makePiece(runtime *structureRuntime, name string, template *structureTemplate, originX, originY, originZ int, rotation templateRotation, mirror bool, processors string, random *legacyRandom) structurePiece {
	template = runtime.applyProcessorList(template, processors, random)
	piece := structurePiece{name: name, template: template, templateName: name, processors: processors, origin: [3]int{originX, originY, originZ}, rotation: rotation, mirror: mirror, size: transformedSize(template.Size, rotation), groundLevelDelta: 1}
	jigsaws := shuffledJigsaws(template, random)
	for _, jigsaw := range jigsaws {
		pos := transformTemplatePos(jigsaw.Pos, template.Size, rotation, mirror)
		piece.connectors = append(piece.connectors, pieceConnector{
			pos:               [3]int{originX + pos[0], originY + pos[1], originZ + pos[2]},
			direction:         rotateDirection(jigsaw.Direction, rotation, mirror),
			topDirection:      rotateDirection(jigsaw.TopDirection, rotation, mirror),
			name:              jigsaw.Name,
			target:            jigsaw.Target,
			pool:              jigsaw.Pool,
			selectionPriority: jigsaw.SelectionPriority,
			placementPriority: jigsaw.PlacementPriority,
		})
	}
	return piece
}

func withinCenter(origin [3]int, size [3]int, center [3]int, def structureDefinition) bool {
	dx := origin[0] + size[0]/2 - center[0]
	dz := origin[2] + size[2]/2 - center[2]
	limit := 80
	if def.MaxDistanceFromCenter > 0 {
		limit = def.MaxDistanceFromCenter
	} else if def.Size > 0 {
		limit = def.Size * 16
	}
	return dx*dx+dz*dz <= limit*limit
}

func structurePieceSize(piece structurePiece) [3]int {
	if piece.template != nil {
		return transformedSize(piece.template.Size, piece.rotation)
	}
	return piece.size
}

func overlapsAny(piece structurePiece, pieces []structurePiece) bool {
	size := structurePieceSize(piece)
	for _, other := range pieces {
		otherSize := structurePieceSize(other)
		if piece.origin[0] < other.origin[0]+otherSize[0] && piece.origin[0]+size[0] > other.origin[0] &&
			piece.origin[1] < other.origin[1]+otherSize[1] && piece.origin[1]+size[1] > other.origin[1] &&
			piece.origin[2] < other.origin[2]+otherSize[2] && piece.origin[2]+size[2] > other.origin[2] {
			return true
		}
	}
	return false
}

func rotateHorizontalOffset(x, z int, rotation templateRotation) (int, int) {
	switch rotation {
	case rotateClockwise90:
		return -z, x
	case rotate180:
		return -x, -z
	case rotateCounterClockwise90:
		return z, -x
	default:
		return x, z
	}
}

// parseDimensionPadding 解析 JigsawStructure 的 dimension_padding。
// 1.21.11 数据有整数简写（trial_chambers=10）和 {bottom, top} 对象两种形式；
// 缺省字段为 0。
func parseDimensionPadding(raw json.RawMessage) (int, int) {
	if len(raw) == 0 {
		return 0, 0
	}
	var single int
	if json.Unmarshal(raw, &single) == nil {
		if single < 0 {
			single = 0
		}
		return single, single
	}
	var encoded struct {
		Bottom *int `json:"bottom"`
		Top    *int `json:"top"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return 0, 0
	}
	bottom, top := 0, 0
	if encoded.Bottom != nil {
		bottom = *encoded.Bottom
	}
	if encoded.Top != nil {
		top = *encoded.Top
	}
	if bottom < 0 {
		bottom = 0
	}
	if top < 0 {
		top = 0
	}
	return bottom, top
}

// parseStructureStartHeight 解析 start_height（HeightProvider）。
// 未知/缺失时返回零值（startHeight 会回退到 64）。
func parseStructureStartHeight(raw json.RawMessage) structureStartHeight {
	if len(raw) == 0 || string(raw) == "null" {
		return structureStartHeight{}
	}
	type verticalAnchor struct {
		Absolute    *int `json:"absolute"`
		AboveBottom *int `json:"above_bottom"`
		BelowTop    *int `json:"below_top"`
	}
	var encoded struct {
		Absolute     *int            `json:"absolute"`
		AboveBottom  *int            `json:"above_bottom"`
		BelowTop     *int            `json:"below_top"`
		Type         string          `json:"type"`
		MinInclusive *verticalAnchor `json:"min_inclusive"`
		MaxInclusive *verticalAnchor `json:"max_inclusive"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return structureStartHeight{}
	}
	height := structureStartHeight{Absolute: encoded.Absolute, AboveBottom: encoded.AboveBottom}
	if encoded.MinInclusive != nil && encoded.MaxInclusive != nil {
		height.Uniform = &structureHeightRange{
			MinAbsolute:    encoded.MinInclusive.Absolute,
			MinAboveBottom: encoded.MinInclusive.AboveBottom,
			MinBelowTop:    encoded.MinInclusive.BelowTop,
			MaxAbsolute:    encoded.MaxInclusive.Absolute,
			MaxAboveBottom: encoded.MaxInclusive.AboveBottom,
			MaxBelowTop:    encoded.MaxInclusive.BelowTop,
		}
	}
	return height
}

// resolveStructureHeightAnchor 把 HeightProvider 的 VerticalAnchor 换算为绝对高度。
func resolveStructureHeightAnchor(minY, height int, absolute, aboveBottom, belowTop *int) (int, bool) {
	if absolute != nil {
		return *absolute, true
	}
	if aboveBottom != nil {
		return minY + *aboveBottom, true
	}
	if belowTop != nil {
		return minY + height - 1 - *belowTop, true
	}
	return 0, false
}

// structureUniformHeightSample 在 [lo,hi] 内确定性地采样一个高度。
// 原版用区块随机流采样 uniform HeightProvider；这里用坐标散列，避免额外
// 消耗 jigsaw 主随机流（否则所有 jigsaw 结构的随机序列都会整体偏移），
// 同时保证同一结构在重载/重启后位置稳定。
func structureUniformHeightSample(x, z, lo, hi int) int {
	if hi <= lo {
		return lo
	}
	h := uint64(int64(x))*0x9E3779B97F4A7C15 ^ uint64(int64(z))*0xC2B2AE3D27D4EB4F
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	return lo + int(h%uint64(hi-lo+1))
}

// projectStartHeight 把结构起点投影到指定高度图（原版各结构
// findGenerationPoint 使用的 Heightmap.Types，如 WORLD_SURFACE_WG /
// OCEAN_FLOOR_WG），返回第一个自由高度（高度图值 + 1）。
func (r *structureRuntime) projectStartHeight(router *Router, heightmap string, x, z int) int {
	return r.startHeight(router, structureDefinition{ProjectStart: heightmap}, x, z)
}

func (r *structureRuntime) startHeight(router *Router, def structureDefinition, x, z int) int {
	if def.ProjectStart != "" || def.Type == "minecraft:end_city" {
		key := chunkCoord{x: x >> 4, z: z >> 4}
		heightmap := def.ProjectStart
		if heightmap == "" {
			heightmap = "WORLD_SURFACE_WG"
		}
		entry, ok := router.structureTerrain[key]
		var generatedChunk *GeneratedChunk
		if !ok {
			// 只缓存 16×16 的高度图，而不是整块 GeneratedChunk。
			// 一个完整区块约 3 MB（字符串方块状态），16 块就是 ~48 MB/会话；
			// 高度图每块只有 2 KB，能避免结构生成把常驻内存推高。
			chunk, _, err := router.generateBaseChunkWithBeard(key.x, key.z, nil)
			if err != nil {
				return 64
			}
			generatedChunk = chunk
			entry = make(map[string]*[256]int)
			router.structureTerrain[key] = entry
			router.structureTerrainOrder = append(router.structureTerrainOrder, key)
			const terrainCacheLimit = 64
			if drop := len(router.structureTerrainOrder) - terrainCacheLimit; drop > 0 {
				for i := 0; i < drop; i++ {
					delete(router.structureTerrain, router.structureTerrainOrder[i])
				}
				n := copy(router.structureTerrainOrder, router.structureTerrainOrder[drop:])
				router.structureTerrainOrder = router.structureTerrainOrder[:n]
			}
		}
		heights, ok := entry[heightmap]
		if !ok {
			// 同一区块的第二种 heightmap 才需要重新生成基础地形。
			chunk := generatedChunk
			if chunk == nil {
				var err error
				chunk, _, err = router.generateBaseChunkWithBeard(key.x, key.z, nil)
				if err != nil {
					return 64
				}
			}
			heights = new([256]int)
			for lz := 0; lz < 16; lz++ {
				for lx := 0; lx < 16; lx++ {
					heights[lz*16+lx] = chunkHeightmap(chunk, key.x*16+lx, key.z*16+lz, heightmap)
				}
			}
			entry[heightmap] = heights
		}
		return heights[(z&15)*16+(x&15)] + 1
	}
	if height, ok := r.structureStartHeightValue(router, def, x, z); ok {
		return height
	}
	return 64
}

// structureStartHeightValueWithRandom 按原版 HeightProvider.sample 从
// GenerationContext 随机流采样；uniform 会消耗一次 nextInt，constant 不消耗。
func (r *structureRuntime) structureStartHeightValueWithRandom(router *Router, def structureDefinition, x, z int, random *legacyRandom) (int, bool) {
	if uniform := def.StartHeight.Uniform; uniform != nil {
		lo, okLo := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, uniform.MinAbsolute, uniform.MinAboveBottom, uniform.MinBelowTop)
		hi, okHi := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, uniform.MaxAbsolute, uniform.MaxAboveBottom, uniform.MaxBelowTop)
		if okLo && okHi {
			if hi < lo {
				lo, hi = hi, lo
			}
			return lo + random.nextIntBounded(hi-lo+1), true
		}
	}
	if height, ok := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, def.StartHeight.Absolute, def.StartHeight.AboveBottom, nil); ok {
		return height, true
	}
	return 0, false
}

// structureStartHeightValue 返回 HeightProvider 的采样值；没有 start_height
// 或形式未知时 ok=false。绝对生成（startHeight）与
// project_start_to_heightmap 的偏移叠加共用同一采样逻辑。
func (r *structureRuntime) structureStartHeightValue(router *Router, def structureDefinition, x, z int) (int, bool) {
	// uniform HeightProvider（trial_chambers 的 -40..-20）：按坐标确定性地
	// 在区间内采样，保证试炼密室位于地下而不是被兜底到海平面高度。
	if uniform := def.StartHeight.Uniform; uniform != nil {
		lo, okLo := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, uniform.MinAbsolute, uniform.MinAboveBottom, uniform.MinBelowTop)
		hi, okHi := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, uniform.MaxAbsolute, uniform.MaxAboveBottom, uniform.MaxBelowTop)
		if okLo && okHi {
			if hi < lo {
				lo, hi = hi, lo
			}
			return structureUniformHeightSample(x, z, lo, hi), true
		}
	}
	if height, ok := resolveStructureHeightAnchor(router.setting.MinY, router.setting.Height, def.StartHeight.Absolute, def.StartHeight.AboveBottom, nil); ok {
		return height, true
	}
	return 0, false
}

// worldgenSurfaceHeight 对应结构放置阶段读取的 WORLD_SURFACE_WG。
// 此时高度图来自 NOISE 阶段，只包含密度材质规则，不包含之后才放置的表层、
// 含水层水体或地物。直接扫描最终 GeneratedChunk 会把海平面水体误判为地面，
// 导致村庄分支被放到错误高度。
func (r *structureRuntime) worldgenSurfaceHeight(router *Router, x, z int) int {
	key := chunkCoord{x: x >> 4, z: z >> 4}
	entry, ok := router.structureTerrain[key]
	if !ok {
		entry = make(map[string]*[256]int)
		router.structureTerrain[key] = entry
		router.structureTerrainOrder = append(router.structureTerrainOrder, key)
		const terrainCacheLimit = 64
		if drop := len(router.structureTerrainOrder) - terrainCacheLimit; drop > 0 {
			for i := 0; i < drop; i++ {
				delete(router.structureTerrain, router.structureTerrainOrder[i])
			}
			n := copy(router.structureTerrainOrder, router.structureTerrainOrder[drop:])
			router.structureTerrainOrder = router.structureTerrainOrder[:n]
		}
	}
	const cacheKey = "WORLDGEN_SURFACE_DENSITY"
	heights, ok := entry[cacheKey]
	if !ok {
		heights = new([256]int)
		sampler := router.NewChunkSampler(key.x, key.z)
		minY := router.setting.MinY
		maxY := minY + router.setting.Height
		for localZ := 0; localZ < 16; localZ++ {
			for localX := 0; localX < 16; localX++ {
				worldX, worldZ := key.x*16+localX, key.z*16+localZ
				height := minY + 1
				for y := maxY - 1; y >= minY; y-- {
					if sampler.Density(worldX, y, worldZ) > 0 {
						height = y + 1
						break
					}
				}
				heights[localZ*16+localX] = height
			}
		}
		entry[cacheKey] = heights
	}
	return heights[(z&15)*16+(x&15)]
}

// biomeSampleY 返回结构群系判定使用的采样 y。
//
// 原版 Structure.isValidBiome 是在**生成点（GenerationStub.position）**上取
// getNoiseBiome：对带绝对/均匀 start_height 的地下结构（远古城市 -27、
// 试炼密室 -40..-20、堡垒 33），采样 y 就是 start_height 本身，而不是
// y=64。此前一律在 y=64 采群系，导致只存在于深暗之域的地物结构
// （ancient_city 的 #has_structure/ancient_city = deep_dark）永远被判定
// 为“群系不允许”，整座远古城市及其深层洞穴完全缺失。
//
// 地表投影结构（村庄/前哨站等 project_start_to_heightmap）保持旧的 y=64：
// 它们的群系候选都是地表群系，且这里不额外生成地形高度图，避免为每个
// 被拒绝的候选块多付一次基础地形生成。
func (r *structureRuntime) biomeSampleY(router *Router, def structureDefinition, originX, originZ int) int {
	if router == nil || def.ProjectStart != "" {
		return 64
	}
	if height, ok := r.structureStartHeightValue(router, def, originX*16+8, originZ*16+8); ok {
		return height
	}
	return 64
}

func (r *structureRuntime) biomeAllowed(def structureDefinition, biomes *BiomeSource, x, y, z int) bool {
	if def.Biomes == "" {
		return true
	}
	name := biomes.BiomeAtBlock(x, y, z)
	var biomeID int32
	var biomeIDChecked, biomeIDOK bool
	rest := def.Biomes
	for {
		var entry string
		if sep := strings.IndexByte(rest, '|'); sep >= 0 {
			entry = rest[:sep]
			rest = rest[sep+1:]
		} else {
			entry = rest
			rest = ""
		}
		if len(entry) > 0 && entry[0] == '#' {
			if !biomeIDChecked {
				biomeID, biomeIDOK = registry.SyncEntryID("minecraft:worldgen/biome", name)
				biomeIDChecked = true
			}
			if biomeIDOK && registry.WorldgenBiomeInTag(entry[1:], biomeID) {
				return true
			}
		} else if entry == name {
			return true
		}
		if rest == "" {
			return false
		}
	}
}

func chooseWeightedStructureIndex(entries []weightedStructure, random *legacyRandom) int {
	total := 0
	for _, entry := range entries {
		total += entry.Weight
	}
	if total <= 0 {
		return 0
	}
	value := random.nextIntBounded(total)
	for i, entry := range entries {
		if value < entry.Weight {
			return i
		}
		value -= entry.Weight
	}
	return len(entries) - 1
}

func (r *structureRuntime) choosePoolElement(name string, random *legacyRandom) (templatePoolElementDef, bool) {
	pool, err := r.pool(name)
	if err != nil || pool == nil || len(pool.Elements) == 0 {
		return templatePoolElementDef{}, false
	}
	total := 0
	for _, element := range pool.Elements {
		total += element.Weight
	}
	if total <= 0 {
		return templatePoolElementDef{}, false
	}
	value := random.nextIntBounded(total)
	for _, element := range pool.Elements {
		if value < element.Weight {
			return element.Element, true
		}
		value -= element.Weight
	}
	return templatePoolElementDef{}, false
}

func (r *structureRuntime) pool(name string) (*templatePool, error) {
	name = qualify(name)
	r.poolMu.RLock()
	if pool, ok := r.pools[name]; ok {
		r.poolMu.RUnlock()
		return pool, nil
	}
	r.poolMu.RUnlock()
	raw, ok := r.data.TemplatePool(name)
	if !ok {
		return nil, nil
	}
	pool, err := parseTemplatePool(raw)
	if err != nil {
		return nil, err
	}
	r.poolMu.Lock()
	if existing, ok := r.pools[name]; ok {
		r.poolMu.Unlock()
		return existing, nil
	}
	r.pools[name] = pool
	r.poolMu.Unlock()
	return pool, nil
}

var horizontalDirections = [4]string{"north", "east", "south", "west"}

func rotateDirection(direction string, rotation templateRotation, mirror bool) string {
	var index int
	switch direction {
	case "up", "down":
		return direction
	case "north":
		index = 0
	case "east":
		index = 1
	case "south":
		index = 2
	case "west":
		index = 3
	default:
		index = 0
	}
	if mirror {
		index = (4 - index) % 4
	}
	index = (index + int(rotation)) % 4
	return horizontalDirections[(index+4)%4]
}

func oppositeDirection(direction string) string {
	switch direction {
	case "north":
		return "south"
	case "south":
		return "north"
	case "east":
		return "west"
	case "west":
		return "east"
	case "up":
		return "down"
	case "down":
		return "up"
	}
	return direction
}

func directionVector(direction string) [3]int {
	switch direction {
	case "north":
		return [3]int{0, 0, -1}
	case "south":
		return [3]int{0, 0, 1}
	case "east":
		return [3]int{1, 0, 0}
	case "west":
		return [3]int{-1, 0, 0}
	case "up":
		return [3]int{0, 1, 0}
	case "down":
		return [3]int{0, -1, 0}
	default:
		return [3]int{0, 0, 0}
	}
}

// 保持 registry 导入用于后续群系标签过滤；当前 biomeAllowed 仍为占位。
var _ = registry.WorldgenBiomeInTag
var _ = sort.Ints
var _ = strings.TrimPrefix

// LocateStructure 在指定维度中搜索最近的指定结构起点。它只检查结构集的
// random_spread 候选网格，不扫描方块；返回区块坐标。concentric_rings
// 结构（要塞）不走此简单网格，暂不返回。
func LocateStructure(seed int64, settingName, structureName string, centerX, centerZ, radiusChunks int) (int, int, bool) {
	data, err := Load()
	if err != nil {
		return 0, 0, false
	}
	router, err := NewRouter(data, settingName, seed)
	if err != nil {
		return 0, 0, false
	}
	biomes, err := router.Biomes()
	if err != nil {
		return 0, 0, false
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return 0, 0, false
	}
	target := qualify(structureName)
	bestX, bestZ, bestDistance := 0, 0, int(^uint(0)>>1)
	found := false
	for setIndex, set := range runtime.sets {
		if set.PlacementType == "minecraft:concentric_rings" {
			if target == "minecraft:stronghold" {
				if origin, ok := runtime.nearestRingOrigin(seed, setIndex, set, biomes, centerX, centerZ); ok {
					dx, dz := origin[0]-centerX, origin[1]-centerZ
					distance := dx*dx + dz*dz
					if distance < bestDistance {
						bestX, bestZ, bestDistance, found = origin[0], origin[1], distance, true
					}
				}
			}
			continue
		}
		if set.Spacing <= 0 {
			continue
		}
		hasTarget := false
		for _, structure := range set.Structures {
			if structure.Name == target ||
				(target == "minecraft:village" && strings.HasPrefix(structure.Name, "minecraft:village_")) {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			continue
		}
		startCellX := floorDiv(centerX-radiusChunks, set.Spacing)
		endCellX := floorDiv(centerX+radiusChunks, set.Spacing)
		startCellZ := floorDiv(centerZ-radiusChunks, set.Spacing)
		endCellZ := floorDiv(centerZ+radiusChunks, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(seed, set, cellX, cellZ)
				if !structureFrequencyAllows(seed, set, originX, originZ) {
					continue
				}
				if int(absInt(originX-centerX)) > radiusChunks || int(absInt(originZ-centerZ)) > radiusChunks {
					continue
				}
				start := runtime.cachedStart(seed, setIndex, originX, originZ, biomes, router)
				if start == nil || !structureStartMatchesTarget(start, target) {
					continue
				}
				dx, dz := originX-centerX, originZ-centerZ
				distance := dx*dx + dz*dz
				if distance < bestDistance {
					bestX, bestZ, bestDistance, found = originX, originZ, distance, true
				}
			}
		}
	}
	return bestX, bestZ, found
}

// StructureContainsAt 报告世界坐标 (x,z) 是否落在指定结构的任一已展开片段
// 包围盒内（XZ 平面）。用于原版生成条件查询（例如猫的 swamp_hut 结构
// 判定）；只检查坐标附近若干区块，避免全范围搜索。
func (r *Router) StructureContainsAt(structureName string, x, z int) bool {
	if r == nil || !r.structuresEnabled || structureName == "" {
		return false
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return false
	}
	biomes, err := r.Biomes()
	if err != nil {
		return false
	}
	target := qualify(structureName)
	chunkX, chunkZ := floorDiv(x, 16), floorDiv(z, 16)
	const radiusChunks = 3
	for setIndex, set := range runtime.sets {
		if set.PlacementType == "minecraft:concentric_rings" || set.Spacing <= 0 {
			continue
		}
		hasTarget := false
		for _, structure := range set.Structures {
			if structure.Name == target {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			continue
		}
		startCellX := floorDiv(chunkX-radiusChunks, set.Spacing)
		endCellX := floorDiv(chunkX+radiusChunks, set.Spacing)
		startCellZ := floorDiv(chunkZ-radiusChunks, set.Spacing)
		endCellZ := floorDiv(chunkZ+radiusChunks, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(r.seed, set, cellX, cellZ)
				if absInt(originX-chunkX) > radiusChunks || absInt(originZ-chunkZ) > radiusChunks {
					continue
				}
				if !structureFrequencyAllows(r.seed, set, originX, originZ) {
					continue
				}
				start := runtime.cachedStart(r.seed, setIndex, originX, originZ, biomes, r)
				if start == nil || !structureStartMatchesTarget(start, target) {
					continue
				}
				for _, piece := range start.pieces {
					if piece.name != target && piece.templateName != target {
						continue
					}
					if x >= piece.origin[0] && x < piece.origin[0]+piece.size[0] &&
						z >= piece.origin[2] && z < piece.origin[2]+piece.size[2] {
						return true
					}
				}
			}
		}
	}
	return false
}

// StructureIntersectsChunk 报告指定结构的任一已展开片段（含子元素）是否
// 与区块 (chunkX, chunkZ) 的 16×16 柱相交。用于原版结构刷怪的区块级
// 包围盒判定，代替区块内 4×4 采样点近似。
func (r *Router) StructureIntersectsChunk(structureName string, chunkX, chunkZ int) bool {
	if r == nil || !r.structuresEnabled || structureName == "" {
		return false
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return false
	}
	biomes, err := r.Biomes()
	if err != nil {
		return false
	}
	target := qualify(structureName)
	const radiusChunks = 16
	minX, maxX := chunkX<<4, chunkX<<4+15
	minZ, maxZ := chunkZ<<4, chunkZ<<4+15
	pieceIntersects := func(piece structurePiece) bool {
		px, pz := piece.origin[0], piece.origin[2]
		sx, sz := piece.size[0], piece.size[2]
		if sx <= 0 || sz <= 0 {
			return false
		}
		return px <= maxX && px+sx-1 >= minX && pz <= maxZ && pz+sz-1 >= minZ
	}
	for setIndex, set := range runtime.sets {
		if set.PlacementType == "minecraft:concentric_rings" || set.Spacing <= 0 {
			continue
		}
		hasTarget := false
		for _, structure := range set.Structures {
			if structure.Name == target {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			continue
		}
		startCellX := floorDiv(chunkX-radiusChunks, set.Spacing)
		endCellX := floorDiv(chunkX+radiusChunks, set.Spacing)
		startCellZ := floorDiv(chunkZ-radiusChunks, set.Spacing)
		endCellZ := floorDiv(chunkZ+radiusChunks, set.Spacing)
		for cellX := startCellX; cellX <= endCellX; cellX++ {
			for cellZ := startCellZ; cellZ <= endCellZ; cellZ++ {
				originX, originZ := randomSpreadOrigin(r.seed, set, cellX, cellZ)
				if absInt(originX-chunkX) > radiusChunks || absInt(originZ-chunkZ) > radiusChunks {
					continue
				}
				if !structureFrequencyAllows(r.seed, set, originX, originZ) {
					continue
				}
				start := runtime.cachedStart(r.seed, setIndex, originX, originZ, biomes, r)
				if start == nil || !structureStartMatchesTarget(start, target) {
					continue
				}
				for _, piece := range start.pieces {
					if pieceIntersects(piece) {
						return true
					}
					for _, child := range piece.children {
						if pieceIntersects(child) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func structureStartMatchesTarget(start *structureStart, target string) bool {
	if start == nil {
		return false
	}
	for _, piece := range start.pieces {
		if piece.name == target || piece.templateName == target {
			return true
		}
		switch target {
		case "minecraft:end_city":
			if strings.HasPrefix(piece.name, "minecraft:end_city/") ||
				strings.HasPrefix(piece.templateName, "minecraft:end_city/") {
				return true
			}
		case "minecraft:bastion_remnant":
			if strings.HasPrefix(piece.templateName, "minecraft:bastion/") {
				return true
			}
		case "minecraft:nether_fossil":
			if strings.HasPrefix(piece.templateName, "minecraft:nether_fossils/") {
				return true
			}
		case "minecraft:ruined_portal":
			if strings.HasPrefix(piece.templateName, "minecraft:ruined_portal/") {
				return true
			}
		case "minecraft:village":
			if strings.HasPrefix(piece.templateName, "minecraft:village/") {
				return true
			}
		}
	}
	return false
}
