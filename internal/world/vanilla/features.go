//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"sync"

	"gmcs/internal/registry"
)

// featureRegistry 是 placed_feature / configured_feature 的只读解析结果。
// 被群系引用的 204 个 placed_feature 均已接入运行时；未知类型仍会保留数据
// 并标记 unsupported，避免改变 feature index（见 docs/TODO.md）。
type featureRegistry struct {
	placed        map[string]placedFeature
	configured    map[string]json.RawMessage
	biomeFeatures map[string][][]string
	// featureBiomes 是反向索引：placed feature → 允许出现它的群系集合，
	// 对应原版 BiomeFilter placement modifier。
	featureBiomes map[string]map[string]struct{}
	// featureSteps 是原版 FeatureSorter 对全部群系求出的全局 step 顺序。
	// 每个 step 内的下标就是 setFeatureSeed 使用的 feature index。
	featureSteps []featureOrderStep

	// 运行时 JSON 缓存：simple_random_selector / random_boolean_selector
	// 的内嵌 feature 以及内嵌 configured_feature 在每次放置时都会重复解析。
	// 使用 RWMutex + map[string] 使 Go 编译器对 m[string(raw)] 启用零分配查表，
	// 消除原先 sync.Map 每次 Load(string(raw)) 复制整段 JSON 字节的开销。
	jsonCacheMu          sync.RWMutex
	refCache             map[string]*featureRef
	inlineConfigured     map[string]placedFeature
	simpleSelectorCache  map[string][]*featureRef
	booleanSelectorCache map[string][2]*featureRef

	// biomeSetCache 跨 Router 会话共享“区块内全部 section 的群系集合”。
	// 每个新区块第一次作为邻域时需要采样约 1500 个 quart 点；多个预生成
	// worker 同时生成同一区域时不应重复做这件事。
	biomeSetMu    sync.Mutex
	biomeSetCache map[chunkCoord]map[string]struct{}
	biomeSetOrder []chunkCoord
}

type featureOrderStep struct {
	names []string
	index map[string]int
}

type placedFeature struct {
	feature string
	// name 是该 placed_feature 的注册名（如 minecraft:lush_caves_vegetation）。
	// BiomeFilter 必须按 placed 名查询 featureBiomes；configured 名（feature
	// 字段）在 112/258 个 placed 里与 placed 名不同（如 moss_patch），用它查
	// 会查不到群系集合而被当成“无限制”，让洞穴苔藓等群系专属地物泄漏到
	// 海洋/平原。
	name              string
	kind              string
	ore               *oreConfiguration
	tree              *treeConfiguration
	selector          *selectorConfiguration
	patch             *patchConfiguration
	simple            *simpleBlockConfiguration
	spring            *springConfiguration
	seagrass          *seagrassConfiguration
	lake              *lakeConfiguration
	vegetation        *vegetationPatchConfiguration
	pile              *pileConfiguration
	disk              *diskConfiguration
	bamboo            *bambooConfiguration
	kelp              *kelpConfiguration
	multiface         *multifaceConfiguration
	fossil            *fossilConfiguration
	fallenTree        *fallenTreeConfiguration
	geode             *geodeConfiguration
	extra             *extraFeature
	placements        []placementModifier
	supported         bool
	unsupportedReason string
}

// UnsupportedFeatures 返回保留在注册表中（以维持 feature index 不变）
// 但尚未接入运行时的地物名称及其原因。
func (r *featureRegistry) UnsupportedFeatures() map[string]string {
	if r == nil {
		return nil
	}
	out := make(map[string]string)
	for name, placed := range r.placed {
		if !placed.supported {
			reason := placed.unsupportedReason
			if reason == "" {
				reason = "unsupported feature"
			}
			out[name] = reason
		}
	}
	return out
}

func (p placedFeature) hasRuntime() bool {
	return p.ore != nil || p.tree != nil || p.selector != nil || p.patch != nil || p.simple != nil ||
		p.spring != nil || p.seagrass != nil || p.lake != nil || p.vegetation != nil || p.pile != nil ||
		p.disk != nil || p.bamboo != nil || p.kelp != nil || p.multiface != nil || p.fossil != nil ||
		p.fallenTree != nil || p.geode != nil || p.extra != nil
}

type selectorConfiguration struct {
	entries    []selectorEntry
	defaultRef *featureRef
}

type selectorEntry struct {
	chance float32
	ref    *featureRef
}

type featureRef struct {
	name       string
	inline     json.RawMessage
	placements []placementModifier
}

type patchConfiguration struct {
	tries    int
	xzSpread int
	yzSpread int
	feature  *featureRef
}

type simpleBlockConfiguration struct {
	provider stateProvider
}

type fallenTreeConfiguration struct {
	trunk           SurfaceBlock
	length          intProvider
	stumpDecorators []treeDecorator
	logDecorators   []treeDecorator
}

type fossilConfiguration struct {
	fossilStructures  []string
	overlayStructures []string
	fossilProcessors  string
	overlayProcessors string
	maxEmptyCorners   int
}

type multifaceConfiguration struct {
	block             string
	canBePlacedOn     map[string]struct{}
	ceiling           bool
	floor             bool
	wall              bool
	chanceOfSpreading float32
	searchRange       int
}

type kelpConfiguration struct{}

type bambooConfiguration struct {
	probability float32
}

type diskConfiguration struct {
	fallback   stateProvider
	rules      []diskRule
	target     *blockPredicate
	radius     intProvider
	halfHeight int
}

type diskRule struct {
	predicate *blockPredicate
	offsetX   int
	offsetY   int
	offsetZ   int
	state     stateProvider
}

type pileConfiguration struct {
	provider stateProvider
}

type vegetationPatchConfiguration struct {
	replaceable       string
	ground            stateProvider
	vegetation        *featureRef
	surface           string
	depth             intProvider
	extraBottomChance float32
	verticalRange     int
	vegetationChance  float32
	radius            intProvider
	extraEdgeChance   float32
	waterlogged       bool
}

type lakeConfiguration struct {
	fluid   stateProvider
	barrier stateProvider
}

type seagrassConfiguration struct {
	probability float32
}

type springConfiguration struct {
	state         SurfaceBlock
	requiresBelow bool
	rockCount     int
	holeCount     int
	validBlocks   map[string]struct{}
}

type stateProvider struct {
	kind    string
	entries []weightedState
	// randomized_int_state_provider：先采样 source，再覆盖一个整数属性。
	randomizedProperty string
	randomizedValues   *intProvider
	// noise_threshold_provider：按 NormalNoise 取值在默认/低值/高值状态间选择；
	// 低值/高值状态列表使用均匀下标随机（不是带权列表）。
	noise          *NormalNoise
	noiseScale     float32
	noiseThreshold float32
	highChance     float32
	defaultState   SurfaceBlock
	lowStates      []SurfaceBlock
	highStates     []SurfaceBlock
	// noise_provider / dual_noise_provider 的慢噪声与 variety。
	slowNoise  *NormalNoise
	slowScale  float32
	varietyMin int
	varietyMax int
}

type weightedState struct {
	state  SurfaceBlock
	weight int
}

var (
	rotatedAxisXProps = map[string]string{"axis": "x"}
	rotatedAxisZProps = map[string]string{"axis": "z"}
	smallIntStrings   = [16]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15"}
)

func (p stateProvider) sample(random *legacyRandom) SurfaceBlock {
	if p.kind == "minecraft:noise_threshold_provider" {
		// 原版 NoiseThresholdProvider.sample：位置噪声只决定走哪个阈值分支；
		// 低值分支与高值分支各消费一次 nextInt 选择列表状态，高值分支在
		// 判定前还会无条件消费一次 nextFloat。
		return p.sampleNoiseThreshold(random, 0, 0, 0)
	}
	if len(p.entries) == 0 {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	state := p.entries[0].state
	switch p.kind {
	case "minecraft:simple_state_provider":
		// SimpleStateProvider 直接返回方块状态，不消费随机数。
	case "minecraft:rotated_block_provider":
		// RotatedBlockProvider 随机选择水平轴；Direction.Axis.pickRandomAxis
		// 对 {X,Z} 使用 nextInt(2)。
		axis := random.nextIntBounded(2)
		if len(state.Properties) == 0 {
			if axis == 0 {
				state.Properties = rotatedAxisXProps
			} else {
				state.Properties = rotatedAxisZProps
			}
		} else {
			properties := make(map[string]string, len(state.Properties)+1)
			for key, value := range state.Properties {
				properties[key] = value
			}
			if axis == 0 {
				properties["axis"] = "x"
			} else {
				properties["axis"] = "z"
			}
			state.Properties = properties
		}
	default:
		total := 0
		for _, entry := range p.entries {
			total += entry.weight
		}
		if total <= 0 {
			return state
		}
		value := random.nextIntBounded(total)
		state = p.entries[len(p.entries)-1].state
		for _, entry := range p.entries {
			if value < entry.weight {
				state = entry.state
				break
			}
			value -= entry.weight
		}
	}
	if p.randomizedProperty != "" && p.randomizedValues != nil {
		// p.entries 的 SurfaceBlock 在多个 Router 会话之间共享（只读）。
		// 随机属性必须写入副本，否则会数据竞争，且后续放置会看到上一次
		// 随机值。setLeafDistance 采用同样的复制策略。
		properties := make(map[string]string, len(state.Properties)+1)
		for key, value := range state.Properties {
			properties[key] = value
		}
		v := p.randomizedValues.sample(random)
		if v >= 0 && v < len(smallIntStrings) {
			properties[p.randomizedProperty] = smallIntStrings[v]
		} else {
			properties[p.randomizedProperty] = strconv.Itoa(v)
		}
		state.Properties = properties
	}
	return state
}

type placementModifier struct {
	kind          string
	count         intProvider
	chance        int
	height        featureHeightProvider
	heightmap     string
	predicate     *blockPredicate
	maxWaterDepth int
	// environment_scan
	direction string
	maxSteps  int
	allowed   *blockPredicate
	// surface_relative_threshold_filter
	thresholdMin *int
	thresholdMax *int
	// random_offset
	xzSpread intProvider
	ySpread  intProvider
	// fixed_placement
	positions [][3]int
	// noise_based_count / noise_threshold_count
	noiseToCountRatio int
	noiseFactor       float64
	noiseOffset       float64
	noiseLevel        float64
	aboveNoise        int
	belowNoise        int
	supported         bool
}

type blockPredicate struct {
	kind     string
	state    string
	tag      string
	block    string
	blocks   []string
	fluids   []string
	offset   [3]int
	children []*blockPredicate
	child    *blockPredicate
}

type treeConfiguration struct {
	trunk                     SurfaceBlock
	leaves                    SurfaceBlock
	trunkProvider             stateProvider
	hasTrunkProvider          bool
	foliageProvider           stateProvider
	hasFoliageProvider        bool
	dirtProvider              stateProvider
	hasDirtProvider           bool
	dirt                      SurfaceBlock
	hasDirt                   bool
	ignoreVines               bool
	forceDirt                 bool
	minClippedHeightSet       bool
	baseHeight                int
	heightRandA               int
	heightRandB               int
	foliageType               string
	foliageRadius             intProvider
	foliageOffset             intProvider
	foliageHeight             int
	foliageHeightRandom       intProvider
	randomSpreadHeight        intProvider
	foliageTrunkHeight        intProvider
	crownHeight               intProvider
	leafPlacementAttempts     int
	cherryWideBottom          float32
	cherryCorner              float32
	cherryHanging             float32
	cherryHangingExt          float32
	trunkType                 string
	twoLayers                 bool
	threeLayers               bool
	minimumSizeLimit          int
	minimumLower              int
	minimumMiddle             int
	minimumUpper              int
	minimumUpperLimit         int
	minClippedHeight          int
	minimumThreeLayers        bool
	extraBranchSteps          intProvider
	extraBranchLength         intProvider
	branchProbability         float32
	branchCount               intProvider
	branchHorizontal          intProvider
	branchStartTop            int
	branchEndTop              int
	branchStartProvider       intProvider
	branchSecondStartProvider intProvider
	branchEndProvider         intProvider
	minHeightForLeaves        int
	bendLength                intProvider
	trunkCanGrowThroughTag    string
	trunkCanGrowThroughList   []string
	rootPlacer                *mangroveRootConfiguration
	decorators                []treeDecorator
}

type mangroveRootConfiguration struct {
	trunkOffsetY       intProvider
	rootProvider       stateProvider
	hasAboveRoot       bool
	aboveRootChance    float32
	aboveRootProvider  stateProvider
	canGrowThroughTag  string
	canGrowThroughList []string
	maxRootLength      int
	maxRootWidth       int
	muddyRootsInTag    string
	muddyRootsInList   []string
	muddyRootsProvider stateProvider
	randomSkewChance   float32
}

type treeDecorator struct {
	kind                string
	probability         float32
	tries               int
	radius              int
	height              int
	groundProbability   float32
	leavesProbability   float32
	trunkProbability    float32
	provider            *stateProvider
	directions          []string
	exclusionRadiusXZ   int
	exclusionRadiusY    int
	requiredEmptyBlocks int
}

type intProvider struct {
	kind      string
	constant  int
	minimum   int
	maximum   int
	mean      float32
	deviation float32
	inner     int
	source    *intProvider
	entries   []weightedInt
}

// max 等价原版 IntProvider.max()：返回 provider 理论上能取到的最大值。
// 常量/加权 provider 的 maximum 字段在解析时可能未填，geode 的 outerWallDistance
// 需要真实的 max() 而不是 0。
func (p intProvider) max() int {
	switch p.kind {
	case "constant":
		return p.constant
	case "minecraft:weighted_list":
		best := math.MinInt
		for _, entry := range p.entries {
			value := entry.value
			if entry.provider != nil {
				value = entry.provider.max()
			}
			if value > best {
				best = value
			}
		}
		if best == math.MinInt {
			return 0
		}
		return best
	default:
		return p.maximum
	}
}

type weightedInt struct {
	value    int
	weight   int
	provider *intProvider
}

func (p intProvider) sample(random *legacyRandom) int {
	switch p.kind {
	case "constant":
		return p.constant
	case "minecraft:uniform":
		span := p.maximum - p.minimum + 1
		if span <= 0 {
			return p.minimum
		}
		return p.minimum + random.nextIntBounded(span)
	case "minecraft:weighted_list":
		total := 0
		for _, entry := range p.entries {
			total += entry.weight
		}
		if total <= 0 {
			return 0
		}
		value := random.nextIntBounded(total)
		for _, entry := range p.entries {
			if value < entry.weight {
				if entry.provider != nil {
					return entry.provider.sample(random)
				}
				return entry.value
			}
			value -= entry.weight
		}
		return 0
	case "minecraft:clamped":
		value := p.minimum
		if p.source != nil {
			value = p.source.sample(random)
		}
		if value < p.minimum {
			return p.minimum
		}
		if value > p.maximum {
			return p.maximum
		}
		return value
	case "minecraft:biased_to_bottom":
		span := p.maximum - p.minimum + 1
		if span <= 0 {
			return p.minimum
		}
		return p.minimum + random.nextIntBounded(random.nextIntBounded(span)+1)
	case "minecraft:very_biased_to_bottom":
		if p.maximum-p.minimum-p.inner+1 <= 0 {
			return p.minimum
		}
		upperSpan := p.maximum - (p.minimum + p.inner) + 1
		if upperSpan <= 0 {
			return p.minimum
		}
		upper := p.minimum + p.inner + random.nextIntBounded(upperSpan)
		if upper-p.minimum <= 0 {
			return p.minimum
		}
		lower := p.minimum + random.nextIntBounded(upper-p.minimum)
		finalSpan := lower - 1 + p.inner - p.minimum + 1
		if finalSpan <= 0 {
			return p.minimum
		}
		return p.minimum + random.nextIntBounded(finalSpan)
	case "minecraft:clamped_normal":
		if random == nil {
			return p.maximum
		}
		value := int(math.Round(float64(p.mean + float32(random.nextGaussian())*p.deviation)))
		if value < p.minimum {
			return p.minimum
		}
		if value > p.maximum {
			return p.maximum
		}
		return value
	default:
		return p.constant
	}
}

// sampleWith 与 sample 相同，但把 nextInt(bound) 作为回调，便于服务器用
// 自己的 RandomSource 采样 dimension_type 的 monster_spawn_light_level。
func (p intProvider) sampleWith(nextInt func(int) int, random *legacyRandom) int {
	switch p.kind {
	case "constant":
		return p.constant
	case "minecraft:uniform":
		span := p.maximum - p.minimum + 1
		if span <= 0 {
			return p.minimum
		}
		return p.minimum + nextInt(span)
	case "minecraft:weighted_list":
		total := 0
		for _, entry := range p.entries {
			total += entry.weight
		}
		if total <= 0 {
			return 0
		}
		value := nextInt(total)
		for _, entry := range p.entries {
			if value < entry.weight {
				if entry.provider != nil {
					return entry.provider.sampleWith(nextInt, random)
				}
				return entry.value
			}
			value -= entry.weight
		}
		return 0
	case "minecraft:clamped":
		value := p.minimum
		if p.source != nil {
			value = p.source.sampleWith(nextInt, random)
		}
		if value < p.minimum {
			return p.minimum
		}
		if value > p.maximum {
			return p.maximum
		}
		return value
	case "minecraft:biased_to_bottom":
		span := p.maximum - p.minimum + 1
		if span <= 0 {
			return p.minimum
		}
		value := p.minimum + nextInt(nextInt(span)+1)
		return value
	case "minecraft:very_biased_to_bottom":
		if p.maximum-p.minimum-p.inner+1 <= 0 {
			return p.minimum
		}
		upperSpan := p.maximum - (p.minimum + p.inner) + 1
		if upperSpan <= 0 {
			return p.minimum
		}
		upper := p.minimum + p.inner + nextInt(upperSpan)
		if upper-p.minimum <= 0 {
			return p.minimum
		}
		lower := p.minimum + nextInt(upper-p.minimum)
		finalSpan := lower - 1 + p.inner - p.minimum + 1
		if finalSpan <= 0 {
			return p.minimum
		}
		return p.minimum + nextInt(finalSpan)
	case "minecraft:clamped_normal":
		if random == nil {
			return p.maximum
		}
		value := int(math.Round(float64(p.mean + float32(random.nextGaussian())*p.deviation)))
		if value < p.minimum {
			return p.minimum
		}
		if value > p.maximum {
			return p.maximum
		}
		return value
	default:
		return p.constant
	}
}

type featureHeightProvider struct {
	kind    string
	minimum heightAnchor
	maximum heightAnchor
	plateau int
	inner   int
}

func (p featureHeightProvider) sample(random *legacyRandom, setting NoiseSetting) int {
	minimum := p.minimum.resolve(setting)
	maximum := p.maximum.resolve(setting)
	if maximum < minimum {
		return minimum
	}
	switch p.kind {
	case "minecraft:constant":
		return minimum
	case "minecraft:trapezoid":
		span := maximum - minimum
		if p.plateau >= span {
			return minimum + random.nextIntBounded(span+1)
		}
		left := (span - p.plateau) / 2
		right := span - left
		return minimum + random.nextIntBounded(right+1) + random.nextIntBounded(left+1)
	case "minecraft:biased_to_bottom":
		return minimum + random.nextIntBounded(random.nextIntBounded(maximum-minimum+1)+1)
	case "minecraft:very_biased_to_bottom":
		if maximum-minimum-p.inner+1 <= 0 {
			return minimum
		}
		upper := randomIntInclusive(random, minimum+p.inner, maximum)
		lower := randomIntInclusive(random, minimum, upper-1)
		return randomIntInclusive(random, minimum, lower-1+p.inner)
	default: // uniform
		return minimum + random.nextIntBounded(maximum-minimum+1)
	}
}

type oreConfiguration struct {
	size      int
	discard   float32
	targets   []oreTarget
	scattered bool
}

type oreTarget struct {
	state         SurfaceBlock
	stateID       uint16
	tag           string
	block         string
	blockID       uint16
	fastTagMask   [2]uint64 // 位集：id < 128 时直接按位判定是否命中该 tag
	fastKnownMask [2]uint64 // 位集：id < 128 时表示该 id 是否已预计算在 fastTagMask 中
}

// parseFeatureRegistry 解析地物定义。未知/暂不支持的类型不会报错，
// 只是不会被执行；数据缺失则会返回错误。
func parseFeatureRegistry(data *Data) (*featureRegistry, error) {
	registry := &featureRegistry{
		placed:        make(map[string]placedFeature, len(data.PlacedFeatures)),
		configured:    data.ConfiguredFeatures,
		biomeFeatures: make(map[string][][]string, len(data.BiomeFeatures)),
		featureBiomes: make(map[string]map[string]struct{}, len(data.PlacedFeatures)),
	}
	for name, raw := range data.PlacedFeatures {
		var encoded struct {
			Feature   string            `json:"feature"`
			Placement []json.RawMessage `json:"placement"`
		}
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return nil, fmt.Errorf("解析 placed_feature %s 失败：%w", name, err)
		}
		placed := placedFeature{name: qualify(name), feature: qualify(encoded.Feature), supported: true}
		configuredRaw, ok := data.ConfiguredFeatures[placed.feature]
		if !ok {
			return nil, fmt.Errorf("placed_feature %s 引用了不存在的 configured_feature %s", name, placed.feature)
		}
		var configured struct {
			Type   string          `json:"type"`
			Config json.RawMessage `json:"config"`
		}
		if err := json.Unmarshal(configuredRaw, &configured); err != nil {
			return nil, fmt.Errorf("解析 configured_feature %s 失败：%w", placed.feature, err)
		}
		placed.kind = qualify(configured.Type)
		switch placed.kind {
		case "minecraft:ore", "minecraft:scattered_ore":
			ore, err := parseOreConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的矿石配置失败：%w", placed.feature, err)
			}
			ore.scattered = placed.kind == "minecraft:scattered_ore"
			placed.ore = ore
		case "minecraft:tree":
			tree, err := parseTreeConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的树木配置失败：%w", placed.feature, err)
			}
			placed.tree = tree
		case "minecraft:random_selector":
			selector, err := parseSelectorConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的 selector 配置失败：%w", placed.feature, err)
			}
			placed.selector = selector
		case "minecraft:random_patch", "minecraft:flower":
			patch, err := parsePatchConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的 patch 配置失败：%w", placed.feature, err)
			}
			placed.patch = patch
		case "minecraft:simple_block":
			simple, err := parseSimpleBlockConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的简单方块配置失败：%w", placed.feature, err)
			}
			placed.simple = simple
		case "minecraft:spring_feature":
			spring, err := parseSpringConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的 spring 配置失败：%w", placed.feature, err)
			}
			placed.spring = spring
		case "minecraft:seagrass":
			seagrass, err := parseSeagrassConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的海草地物配置失败：%w", placed.feature, err)
			}
			placed.seagrass = seagrass
		case "minecraft:lake":
			lake, err := parseLakeConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的湖泊配置失败：%w", placed.feature, err)
			}
			placed.lake = lake
		case "minecraft:vegetation_patch", "minecraft:waterlogged_vegetation_patch":
			vegetation, err := parseVegetationPatchConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的植被 patch 配置失败：%w", placed.feature, err)
			}
			vegetation.waterlogged = placed.kind == "minecraft:waterlogged_vegetation_patch"
			placed.vegetation = vegetation
		case "minecraft:block_pile":
			pile, err := parsePileConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的方块堆配置失败：%w", placed.feature, err)
			}
			placed.pile = pile
		case "minecraft:disk":
			disk, err := parseDiskConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的圆盘配置失败：%w", placed.feature, err)
			}
			placed.disk = disk
		case "minecraft:bamboo":
			bamboo, err := parseBambooConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的竹子配置失败：%w", placed.feature, err)
			}
			placed.bamboo = bamboo
		case "minecraft:kelp":
			placed.kelp = &kelpConfiguration{}
		case "minecraft:multiface_growth":
			multiface, err := parseMultifaceConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的多面生长配置失败：%w", placed.feature, err)
			}
			placed.multiface = multiface
		case "minecraft:fossil":
			fossil, err := parseFossilConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的化石配置失败：%w", placed.feature, err)
			}
			placed.fossil = fossil
		case "minecraft:fallen_tree":
			fallen, err := parseFallenTreeConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的倒木配置失败：%w", placed.feature, err)
			}
			placed.fallenTree = fallen
		case "minecraft:geode":
			geode, err := parseGeodeConfiguration(configured.Config)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的晶洞配置失败：%w", placed.feature, err)
			}
			placed.geode = geode
		default:
			extra, ok := parseExtraFeature(placed.kind, configured.Config)
			if !ok {
				placed.supported = false
				placed.unsupportedReason = fmt.Sprintf("unsupported configured_feature type %q", placed.kind)
			} else {
				placed.extra = extra
			}
		}
		for index, rawModifier := range encoded.Placement {
			modifier, err := parsePlacementModifier(rawModifier)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的第 %d 个 placement 失败：%w", name, index, err)
			}
			if !modifier.supported {
				placed.supported = false
				if placed.unsupportedReason == "" {
					placed.unsupportedReason = fmt.Sprintf("unsupported placement modifier %q", modifier.kind)
				}
			}
			placed.placements = append(placed.placements, modifier)
		}
		if !placed.hasRuntime() {
			placed.supported = false
			if placed.unsupportedReason == "" {
				placed.unsupportedReason = fmt.Sprintf("no runtime handler for configured_feature type %q", placed.kind)
			}
		}
		registry.placed[qualify(name)] = placed
	}
	for biome, raw := range data.BiomeFeatures {
		var steps [][]string
		if err := json.Unmarshal(raw, &steps); err != nil {
			return nil, fmt.Errorf("解析群系 %s 的地物列表失败：%w", biome, err)
		}
		registry.biomeFeatures[qualify(biome)] = steps
		for _, names := range steps {
			for _, name := range names {
				name = qualify(name)
				if registry.featureBiomes[name] == nil {
					registry.featureBiomes[name] = make(map[string]struct{})
				}
				registry.featureBiomes[name][qualify(biome)] = struct{}{}
			}
		}
	}
	registry.buildFeatureOrder()
	return registry, nil
}

// buildFeatureOrder 复刻原版 FeatureSorter.buildFeaturesPerStep：
// 1. 按群系注册顺序扫描全部群系，给每个 (step, feature) 记录首次出现顺序；
// 2. 同一群系内相邻地物连边；
// 3. 对 DAG 做 DFS 后序，反转得到拓扑序；
// 4. 按 step 分组，组内顺序即 setFeatureSeed 的 index。
func (r *featureRegistry) buildFeatureOrder() {
	// 默认回退到全部注册群系；Router 初始化后会改用当前维度的
	// BiomeSource.possibleBiomes() 重新构建。
	r.buildFeatureOrderFor(nil)
}

// buildFeatureOrderFor 复刻 FeatureSorter.buildFeaturesPerStep 的 sources 集合。
// 原版 sources 只包含当前 ChunkGenerator 的 BiomeSource.possibleBiomes()，
// 不是全部世界群系；把下界/末地群系混入会改变 featureIndex 和拓扑序，
// 进而改变每个地物的 setFeatureSeed index，导致树木等位置整体偏移。
func (r *featureRegistry) buildFeatureOrderFor(sourceBiomes []string) {
	biomes := append([]string(nil), sourceBiomes...)
	if len(biomes) == 0 {
		biomes = append(biomes, registry.SyncEntryNames("minecraft:worldgen/biome")...)
	}
	seen := make(map[string]struct{}, len(biomes))
	for _, name := range biomes {
		seen[name] = struct{}{}
	}
	if len(sourceBiomes) == 0 {
		extras := make([]string, 0)
		for name := range r.biomeFeatures {
			if _, ok := seen[name]; !ok {
				extras = append(extras, name)
			}
		}
		sort.Strings(extras)
		biomes = append(biomes, extras...)
	}

	type node struct {
		step    int
		feature string
	}
	featureIDs := make(map[string]int)
	nextID := 0
	nodes := make(map[node]int)
	edges := make(map[node]map[node]struct{})
	for _, biome := range biomes {
		steps := r.biomeFeatures[biome]
		flattened := make([]node, 0)
		for step, names := range steps {
			for _, name := range names {
				name = qualify(name)
				if _, ok := featureIDs[name]; !ok {
					featureIDs[name] = nextID
					nextID++
				}
				n := node{step: step, feature: name}
				nodes[n] = featureIDs[name]
				flattened = append(flattened, n)
			}
		}
		for i := 0; i+1 < len(flattened); i++ {
			// 原版 FeatureSorter 对每个群系展开后的相邻地物全部连边，
			// 不区分 generation step；跨阶段边会改变 DFS 后序，进而改变
			// 同一阶段内的 feature index 与 setFeatureSeed。
			if edges[flattened[i]] == nil {
				edges[flattened[i]] = make(map[node]struct{})
			}
			edges[flattened[i]][flattened[i+1]] = struct{}{}
		}
	}
	ordered := make([]node, 0, len(nodes))
	for n := range nodes {
		ordered = append(ordered, n)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].step != ordered[j].step {
			return ordered[i].step < ordered[j].step
		}
		return nodes[ordered[i]] < nodes[ordered[j]]
	})
	visited := make(map[node]bool)
	inProgress := make(map[node]bool)
	result := make([]node, 0, len(nodes))
	var visit func(node) bool
	visit = func(n node) bool {
		if visited[n] {
			return true
		}
		if inProgress[n] {
			return false
		}
		inProgress[n] = true
		children := make([]node, 0, len(edges[n]))
		for child := range edges[n] {
			children = append(children, child)
		}
		sort.Slice(children, func(i, j int) bool {
			if children[i].step != children[j].step {
				return children[i].step < children[j].step
			}
			return nodes[children[i]] < nodes[children[j]]
		})
		for _, child := range children {
			if !visit(child) {
				return false
			}
		}
		delete(inProgress, n)
		visited[n] = true
		result = append(result, n)
		return true
	}
	ok := true
	for _, n := range ordered {
		if !visit(n) {
			ok = false
			break
		}
	}
	if !ok {
		// 数据异常时退回各 step 的首次出现顺序，保证服务器仍能启动。
		r.featureSteps = nil
		return
	}
	maxStep := 11 // GenerationStep.Decoration 的 11 个阶段
	for _, n := range result {
		if n.step+1 > maxStep {
			maxStep = n.step + 1
		}
	}
	steps := make([]featureOrderStep, maxStep)
	for i := range steps {
		steps[i].index = make(map[string]int)
	}
	for i := len(result) - 1; i >= 0; i-- {
		n := result[i]
		steps[n.step].index[n.feature] = len(steps[n.step].names)
		steps[n.step].names = append(steps[n.step].names, n.feature)
	}
	r.featureSteps = steps
}

func parseOreConfiguration(raw json.RawMessage) (*oreConfiguration, error) {
	var encoded struct {
		Size    int     `json:"size"`
		Discard float32 `json:"discard_chance_on_air_exposure"`
		Targets []struct {
			State  json.RawMessage `json:"state"`
			Target struct {
				PredicateType string `json:"predicate_type"`
				Tag           string `json:"tag"`
				Block         string `json:"block"`
			} `json:"target"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	configuration := &oreConfiguration{size: encoded.Size, discard: encoded.Discard}
	for _, target := range encoded.Targets {
		state, err := parseFeatureSurfaceBlock(target.State)
		if err != nil {
			return nil, err
		}
		entry := oreTarget{
			state:   state,
			stateID: internBlock(state),
		}
		switch target.Target.PredicateType {
		case "minecraft:tag_match":
			if target.Target.Tag == "" {
				return nil, fmt.Errorf("ore target tag_match 缺少 tag")
			}
			entry.tag = trimTagPrefix(target.Target.Tag)
			entry.fastTagMask, entry.fastKnownMask = computeOreFastTagMask(entry.tag)
		case "minecraft:block_match":
			if target.Target.Block == "" {
				return nil, fmt.Errorf("ore target block_match 缺少 block")
			}
			entry.block = qualify(target.Target.Block)
			entry.blockID = internBlock(SurfaceBlock{Name: entry.block})
		default:
			return nil, fmt.Errorf("不支持的 ore target 谓词 %q", target.Target.PredicateType)
		}
		configuration.targets = append(configuration.targets, entry)
	}
	if configuration.size <= 0 || len(configuration.targets) == 0 {
		return nil, fmt.Errorf("矿石配置缺少 size 或 targets")
	}
	return configuration, nil
}

func r1701ProviderSimpleID(p stateProvider) (uint16, bool) {
	if p.kind == "minecraft:simple_state_provider" && len(p.entries) > 0 && p.randomizedProperty == "" {
		return internBlock(p.entries[0].state), true
	}
	return 0, false
}

func r1701FirstNonSpaceByte(raw []byte) byte {
	for _, b := range raw {
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			return b
		}
	}
	return 0
}

func parseFeatureSurfaceBlock(raw json.RawMessage) (SurfaceBlock, error) {
	if r1701FirstNonSpaceByte(raw) == '"' {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil {
			return SurfaceBlock{Name: qualify(name)}, nil
		}
	}
	var block SurfaceBlock
	if err := json.Unmarshal(raw, &block); err != nil {
		return SurfaceBlock{}, err
	}
	block.Name = qualify(block.Name)
	return block, nil
}

// sampleAt 在指定方块坐标采样状态提供器；noise_threshold_provider 依赖
// 位置噪声，其余 provider 与 sample 相同。
func (p stateProvider) sampleAt(random *legacyRandom, x, y, z int) SurfaceBlock {
	switch p.kind {
	case "minecraft:noise_threshold_provider":
		return p.sampleNoiseThreshold(random, x, y, z)
	case "minecraft:noise_provider":
		return p.sampleNoiseProvider(x, y, z)
	case "minecraft:dual_noise_provider":
		return p.sampleDualNoiseProvider(x, y, z)
	}
	return p.sample(random)
}

// sampleNoiseProvider / sampleDualNoiseProvider 复刻原版 NoiseProvider 与
// DualNoiseProvider：噪声值线性映射到 states 下标（不消费随机数）。
func (p stateProvider) sampleNoiseProvider(x, y, z int) SurfaceBlock {
	if len(p.entries) == 0 {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	value := 0.0
	if p.noise != nil {
		scale := float64(p.noiseScale)
		value = p.noise.Value(float64(x)*scale, float64(y)*scale, float64(z)*scale)
	}
	state, _ := p.noiseProviderStateAt(p.entries, value)
	return state
}

func (p stateProvider) sampleDualNoiseProvider(x, y, z int) SurfaceBlock {
	if len(p.entries) == 0 {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	slowScale := float64(p.slowScale)
	ySlow := float64(y) * slowScale
	slowValue := 0.0
	if p.slowNoise != nil {
		slowValue = p.slowNoise.Value(float64(x)*slowScale, ySlow, float64(z)*slowScale)
	}
	minVariety, maxVariety := p.varietyMin, p.varietyMax
	if minVariety <= 0 {
		minVariety = 1
	}
	if maxVariety < minVariety {
		maxVariety = minVariety
	}
	clamped := (slowValue + 1.0) / 2.0
	if clamped < 0 {
		clamped = 0
	} else if clamped > 1 {
		clamped = 1
	}
	variety := int(float64(minVariety) + clamped*(float64(maxVariety+1)-float64(minVariety)))
	if variety < minVariety {
		variety = minVariety
	}
	if variety > maxVariety+1 {
		variety = maxVariety + 1
	}
	var candidateBuf [65]weightedState
	candidates := candidateBuf[:0]
	slowNoise := p.slowNoise
	for i := 0; i < variety; i++ {
		value := 0.0
		if slowNoise != nil {
			ox := x + i*54545
			oz := z + i*34234
			value = slowNoise.Value(float64(ox)*slowScale, ySlow, float64(oz)*slowScale)
		}
		state, _ := p.noiseProviderStateAt(p.entries, value)
		candidates = append(candidates, weightedState{state: state, weight: 1})
	}
	value := 0.0
	if p.noise != nil {
		noiseScale := float64(p.noiseScale)
		value = p.noise.Value(float64(x)*noiseScale, float64(y)*noiseScale, float64(z)*noiseScale)
	}
	state, _ := p.noiseProviderStateAt(candidates, value)
	return state
}

func (p stateProvider) noiseProviderStateAt(states []weightedState, value float64) (SurfaceBlock, bool) {
	if len(states) == 0 {
		return SurfaceBlock{}, false
	}
	mapped := (1.0 + value) / 2.0
	if mapped < 0 {
		mapped = 0
	} else if mapped > 0.9999 {
		mapped = 0.9999
	}
	index := int(mapped * float64(len(states)))
	if index < 0 {
		index = 0
	}
	if index >= len(states) {
		index = len(states) - 1
	}
	return states[index].state, true
}

// sampleNoiseThreshold 按 NoiseThresholdProvider 规则采样；位置用于计算
// NormalNoise 值。调用方必须传入真实方块坐标。
func (p stateProvider) sampleNoiseThreshold(random *legacyRandom, x, y, z int) SurfaceBlock {
	value := 0.0
	if p.noise != nil {
		value = p.noise.Value(float64(x)*float64(p.noiseScale), float64(y)*float64(p.noiseScale), float64(z)*float64(p.noiseScale))
	}
	if value < float64(p.noiseThreshold) {
		if len(p.lowStates) > 0 {
			return p.lowStates[random.nextIntBounded(len(p.lowStates))]
		}
		return p.defaultState
	}
	if random.nextFloat() < p.highChance {
		if len(p.highStates) > 0 {
			return p.highStates[random.nextIntBounded(len(p.highStates))]
		}
	}
	return p.defaultState
}
