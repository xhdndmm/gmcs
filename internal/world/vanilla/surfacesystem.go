//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"sync/atomic"
)

// 本文件实现原版 SurfaceSystem（1.21.11 混淆名 evi）的区块地表构建流程。
//
// 上下文（evh$g）的字段与原版一一对应：
//
//	r/s      → blockX/blockZ
//	t        → minSurfaceLevel（SurfaceSystem.getMinSurfaceLevel）
//	B        → blockY
//	C        → stoneDepthBelow（从上往下遇到的流体顶部 y+1，没有则为 MIN_VALUE）
//	D        → surfaceDepth（y - minY + 1）
//	E        → stoneDepthAbove（从顶往下的连续实心方块数）
//	x/c()    → preliminarySurfaceLevel（相邻四个区块初步地表高度的双线性插值 - 8）
//
// 原版把部分条件按"上下文更新计数"缓存（evh$i 的 a/y 字段），这里不做缓存：
// 这些条件都是纯函数，跳过的只是性能优化，结果逐位相同。

// surfaceGradientFactory 统一 Xoroshiro/Legacy 的坐标随机流。
type surfaceGradientFactory interface {
	at(x, y, z int) float32
}

type xoroshiroGradientFactory struct{ f positionalRandomFactory }

func (f xoroshiroGradientFactory) at(x, y, z int) float32 { return f.f.AtFloat(x, y, z) }

type legacyGradientFactory struct{ f legacyPositionalRandomFactory }

func (f legacyGradientFactory) at(x, y, z int) float32 { return f.f.AtFloat(x, y, z) }

// surfaceSystemNoises 是原版 SurfaceSystem 构造函数里取用的噪声键。
var surfaceSystemNoiseNames = struct {
	surface, surfaceSecondary, clayBandsOffset          string
	badlandsPillar, badlandsPillarRoof, badlandsSurface string
	icebergPillar, icebergPillarRoof, icebergSurface    string
}{
	surface:            "minecraft:surface",
	surfaceSecondary:   "minecraft:surface_secondary",
	clayBandsOffset:    "minecraft:clay_bands_offset",
	badlandsPillar:     "minecraft:badlands_pillar",
	badlandsPillarRoof: "minecraft:badlands_pillar_roof",
	badlandsSurface:    "minecraft:badlands_surface",
	icebergPillar:      "minecraft:iceberg_pillar",
	icebergPillarRoof:  "minecraft:iceberg_pillar_roof",
	icebergSurface:     "minecraft:iceberg_surface",
}

type surfaceGradCacheEntry struct {
	name    string
	factory surfaceGradientFactory
}

// SurfaceSystem 等价原版 SurfaceSystem：把密度/含水层的结果按 surface_rule 换成
// 最终方块（草、沙、深板岩、冰等）。
type SurfaceSystem struct {
	setting        NoiseSetting
	defaultBlock   string
	defaultBlockID uint16
	seaLevel       int
	positional     positionalRandomFactory
	legacy         bool
	legacyFactory  legacyPositionalRandomFactory
	aquifer        *Aquifer
	preliminary    func(x, z int) int

	noiseSurface            *NormalNoise
	noiseSurfaceSecondary   *NormalNoise
	noiseClayBandsOffset    *NormalNoise
	noiseBadlandsPillar     *NormalNoise
	noiseBadlandsPillarRoof *NormalNoise
	noiseBadlandsSurface    *NormalNoise
	noiseIcebergPillar      *NormalNoise
	noiseIcebergPillarRoof  *NormalNoise
	noiseIcebergSurface     *NormalNoise

	clayBands    []SurfaceBlock
	clayBandIDs  []uint16
	rule         surfaceRule
	compiledRule *compiledSurfaceProgram

	static            *surfaceSystemStatic
	gradInline        [8]atomic.Pointer[surfaceGradCacheEntry]
	gradientFactories map[string]surfaceGradientFactory
	gradCache         [4]struct {
		name    string
		factory surfaceGradientFactory
	}
	gradCacheLen int
}

func (r *Router) surfaceSystemStatic() *surfaceSystemStatic {
	cache := r.surfaceCache
	if cache == nil {
		cache = &surfaceRuleCache{}
	}
	cache.noiseOnce.Do(func() {
		reg := r.registry
		clayBands := buildClayBands(reg.FromHashOf("clay_bands"))
		clayBandIDs := make([]uint16, len(clayBands))
		for i, b := range clayBands {
			clayBandIDs[i] = internBlock(b)
		}
		static := &surfaceSystemStatic{
			noiseSurface:            reg.Noise(surfaceSystemNoiseNames.surface),
			noiseSurfaceSecondary:   reg.Noise(surfaceSystemNoiseNames.surfaceSecondary),
			noiseClayBandsOffset:    reg.Noise(surfaceSystemNoiseNames.clayBandsOffset),
			noiseBadlandsPillar:     reg.Noise(surfaceSystemNoiseNames.badlandsPillar),
			noiseBadlandsPillarRoof: reg.Noise(surfaceSystemNoiseNames.badlandsPillarRoof),
			noiseBadlandsSurface:    reg.Noise(surfaceSystemNoiseNames.badlandsSurface),
			noiseIcebergPillar:      reg.Noise(surfaceSystemNoiseNames.icebergPillar),
			noiseIcebergPillarRoof:  reg.Noise(surfaceSystemNoiseNames.icebergPillarRoof),
			noiseIcebergSurface:     reg.Noise(surfaceSystemNoiseNames.icebergSurface),
			clayBands:               clayBands,
			clayBandIDs:             clayBandIDs,
			gradientFactories:       make(map[string]surfaceGradientFactory, 4),
		}
		cache.static = static
	})
	return cache.static
}

// sharedSurfaceSystem 返回当前 Router 可复用的只读 SurfaceSystem（不含 per-sampler preliminary 闭包）。
func (r *Router) sharedSurfaceSystem() (*SurfaceSystem, error) {
	cache := r.surfaceCache
	if cache == nil {
		cache = &surfaceRuleCache{}
	}
	cache.systemOnce.Do(func() {
		rule, compiled, err := r.surfaceRuleCompiled()
		if err != nil {
			cache.systemErr = err
			return
		}
		if rule == nil {
			return
		}
		setting := r.setting
		reg := r.registry
		static := r.surfaceSystemStatic()
		cache.system = &SurfaceSystem{
			setting:                 setting,
			defaultBlock:            setting.DefaultBlock,
			defaultBlockID:          internBlock(SurfaceBlock{Name: qualify(setting.DefaultBlock)}),
			seaLevel:                setting.SeaLevel,
			positional:              reg.factory,
			legacy:                  reg.legacy,
			legacyFactory:           reg.legacyFactory,
			noiseSurface:            static.noiseSurface,
			noiseSurfaceSecondary:   static.noiseSurfaceSecondary,
			noiseClayBandsOffset:    static.noiseClayBandsOffset,
			noiseBadlandsPillar:     static.noiseBadlandsPillar,
			noiseBadlandsPillarRoof: static.noiseBadlandsPillarRoof,
			noiseBadlandsSurface:    static.noiseBadlandsSurface,
			noiseIcebergPillar:      static.noiseIcebergPillar,
			noiseIcebergPillarRoof:  static.noiseIcebergPillarRoof,
			noiseIcebergSurface:     static.noiseIcebergSurface,
			clayBands:               static.clayBands,
			clayBandIDs:             static.clayBandIDs,
			rule:                    rule,
			compiledRule:            compiled,
			static:                  static,
		}
	})
	return cache.system, cache.systemErr
}

// NewSurfaceSystem 为给定区块采样器建立地表系统（与含水层共享求值器状态）。
func NewSurfaceSystem(s *ChunkSampler) (*SurfaceSystem, error) {
	rule, compiled, err := s.router.surfaceRuleCompiled()
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}
	setting := s.setting
	registry := s.evaluator.noises
	static := s.router.surfaceSystemStatic()
	return &SurfaceSystem{
		setting:                 setting,
		defaultBlock:            setting.DefaultBlock,
		defaultBlockID:          internBlock(SurfaceBlock{Name: qualify(setting.DefaultBlock)}),
		seaLevel:                setting.SeaLevel,
		positional:              registry.factory,
		legacy:                  registry.legacy,
		legacyFactory:           registry.legacyFactory,
		aquifer:                 s.Aquifer(),
		noiseSurface:            static.noiseSurface,
		noiseSurfaceSecondary:   static.noiseSurfaceSecondary,
		noiseClayBandsOffset:    static.noiseClayBandsOffset,
		noiseBadlandsPillar:     static.noiseBadlandsPillar,
		noiseBadlandsPillarRoof: static.noiseBadlandsPillarRoof,
		noiseBadlandsSurface:    static.noiseBadlandsSurface,
		noiseIcebergPillar:      static.noiseIcebergPillar,
		noiseIcebergPillarRoof:  static.noiseIcebergPillarRoof,
		noiseIcebergSurface:     static.noiseIcebergSurface,
		clayBands:               static.clayBands,
		clayBandIDs:             static.clayBandIDs,
		rule:                    rule,
		compiledRule:            compiled,
		static:                  static,
	}, nil
}

// surfaceRule 解析并缓存 noise_setting.surface_rule。规则只依赖数据与噪声
// 注册表，与具体区块无关；缓存后每个区块不再重复 JSON 解码和规则树构建。
func (r *Router) surfaceRule() (surfaceRule, error) {
	rule, _, err := r.surfaceRuleCompiled()
	return rule, err
}

func (r *Router) surfaceRuleCompiled() (surfaceRule, *compiledSurfaceProgram, error) {
	cache := r.surfaceCache
	if cache == nil {
		cache = &surfaceRuleCache{}
	}
	cache.once.Do(func() {
		var raw struct {
			SurfaceRule json.RawMessage `json:"surface_rule"`
		}
		if err := json.Unmarshal(r.setting.Raw, &raw); err != nil {
			cache.err = err
			return
		}
		if len(raw.SurfaceRule) == 0 {
			return
		}
		// biome 条件的 biome_is 引用必须在当前数据包的群系集合里（原版
		// codec 解析时就解析 Biome 注册表引用）。r.data 为 nil 只会出现在
		// 手工构造的 Router 上，此时传 nil 跳过引用校验。
		var biomes map[string]struct{}
		if r.data != nil {
			biomes = make(map[string]struct{}, len(r.data.Biomes))
			for name := range r.data.Biomes {
				biomes[qualify(name)] = struct{}{}
			}
		}
		rule, problems := parseSurfaceRule(r.registry, biomes, r.setting.Name+"/surface_rule", raw.SurfaceRule)
		if len(problems) > 0 {
			cache.err = surfaceError(problems[0])
			return
		}
		cache.rule = rule
		cache.compiled = compileSurfaceProgram(rule, r.setting, r.registry)
	})
	return cache.rule, cache.compiled, cache.err
}

// surfaceError 把解析问题转成 error。
func surfaceError(problem Problem) error {
	return &surfaceProblemError{problem: problem}
}

// surfaceProblemError 包装地表规则解析错误。
type surfaceProblemError struct{ problem Problem }

func (e *surfaceProblemError) Error() string { return e.problem.String() }

// getMinSurfaceLevel 等价原版 SurfaceSystem.getMinSurfaceLevel。
func (s *SurfaceSystem) getMinSurfaceLevel(x, z int) int {
	value := s.noiseSurface.Value(float64(x), 0, float64(z))*2.75 + 3.0
	if s.legacy {
		value += s.legacyFactory.AtDouble(x, 0, z) * 0.25
	} else {
		value += s.positional.AtDouble(x, 0, z) * 0.25
	}
	return int(value)
}

// surfaceDepth 等价原版 SurfaceSystem.getSurfaceDepth。
func (s *SurfaceSystem) surfaceDepth(x, z int) float64 {
	return s.noiseSurfaceSecondary.Value(float64(x), 0, float64(z))
}

// band 等价原版 SurfaceSystem.getBand(x, y, z)。
func (s *SurfaceSystem) band(x, y, z int) SurfaceBlock {
	n := len(s.clayBands)
	if n == 0 {
		return SurfaceBlock{Name: "minecraft:terracotta"}
	}
	offset := 0
	if s.noiseClayBandsOffset != nil {
		offset = int(math.Floor(s.noiseClayBandsOffset.Value(float64(x), 0, float64(z))*4 + 0.5))
	}
	index := (y + offset + n) % n
	if index < 0 {
		index += n
	}
	return s.clayBands[index]
}

func (s *SurfaceSystem) bandID(x, y, z int) uint16 {
	offset := int(math.Floor(s.noiseClayBandsOffset.Value(float64(x), 0, float64(z))*4 + 0.5))
	n := len(s.clayBandIDs)
	if n == 0 {
		return internBlock(s.band(x, y, z))
	}
	index := (y + offset + n) % n
	if index < 0 {
		index += n
	}
	return s.clayBandIDs[index]
}

// gradientValue 等价原版 RandomState.getOrCreateRandomFactory(name).at(x,y,z)
// 的 NextFloat；下界 legacy 使用 LegacyRandomSource。
func (s *SurfaceSystem) gradientValue(name string, x, y, z int) float32 {
	for i := range s.gradInline {
		entry := s.gradInline[i].Load()
		if entry == nil {
			break
		}
		if entry.name == name {
			return entry.factory.at(x, y, z)
		}
	}
	if s.static != nil {
		s.static.gradMu.RLock()
		factory, ok := s.static.gradientFactories[name]
		s.static.gradMu.RUnlock()
		if !ok {
			s.static.gradMu.Lock()
			factory, ok = s.static.gradientFactories[name]
			if !ok {
				if s.legacy {
					factory = legacyGradientFactory{f: s.legacyFactory.FromHashOf(name).ForkPositional()}
				} else {
					factory = xoroshiroGradientFactory{f: s.positional.FromHashOf(name).ForkPositional()}
				}
				s.static.gradientFactories[name] = factory
			}
			s.static.gradMu.Unlock()
		}
		s.storeGradInline(name, factory)
		return factory.at(x, y, z)
	}
	if s.gradientFactories == nil {
		s.gradientFactories = make(map[string]surfaceGradientFactory)
	}
	factory, ok := s.gradientFactories[name]
	if !ok {
		if s.legacy {
			factory = legacyGradientFactory{f: s.legacyFactory.FromHashOf(name).ForkPositional()}
		} else {
			factory = xoroshiroGradientFactory{f: s.positional.FromHashOf(name).ForkPositional()}
		}
		s.gradientFactories[name] = factory
	}
	s.storeGradInline(name, factory)
	return factory.at(x, y, z)
}

func (s *SurfaceSystem) storeGradInline(name string, factory surfaceGradientFactory) {
	newEntry := &surfaceGradCacheEntry{name: name, factory: factory}
	for i := range s.gradInline {
		existing := s.gradInline[i].Load()
		if existing != nil && existing.name == name {
			return
		}
		if existing == nil {
			if s.gradInline[i].CompareAndSwap(nil, newEntry) {
				return
			}
			if existing = s.gradInline[i].Load(); existing != nil && existing.name == name {
				return
			}
		}
	}
}

// buildClayBands 等价原版 SurfaceSystem.<clinit> 之后的粘土带初始化。
// 颜色顺序按全局静态块字段（WHITE/ORANGE/TERRACOTTA/YELLOW/BROWN/RED/LIGHT_GRAY）。
func buildClayBands(random *Xoroshiro) []SurfaceBlock {
	const (
		whiteTerracotta     = "minecraft:white_terracotta"
		orangeTerracotta    = "minecraft:orange_terracotta"
		terracotta          = "minecraft:terracotta"
		yellowTerracotta    = "minecraft:yellow_terracotta"
		brownTerracotta     = "minecraft:brown_terracotta"
		redTerracotta       = "minecraft:red_terracotta"
		lightGrayTerracotta = "minecraft:light_gray_terracotta"
	)
	bands := make([]SurfaceBlock, 192)
	for i := range bands {
		bands[i] = SurfaceBlock{Name: terracotta}
	}
	for index := 0; index < len(bands); {
		index += random.NextInt(5) + 1
		if index < len(bands) {
			bands[index] = SurfaceBlock{Name: orangeTerracotta}
		}
		index++
	}
	fillClayBands(random, bands, 1, yellowTerracotta)
	fillClayBands(random, bands, 2, brownTerracotta)
	fillClayBands(random, bands, 1, redTerracotta)
	spread := random.NextIntBetween(9, 15)
	for index, cursor := 0, 0; index < spread && cursor < len(bands); index++ {
		bands[cursor] = SurfaceBlock{Name: whiteTerracotta}
		if cursor > 0 && random.NextBoolean() {
			bands[cursor-1] = SurfaceBlock{Name: lightGrayTerracotta}
		}
		if cursor+1 < len(bands) && random.NextBoolean() {
			bands[cursor+1] = SurfaceBlock{Name: lightGrayTerracotta}
		}
		cursor += random.NextInt(16) + 4
	}
	return bands
}

// fillClayBands 等价原版 SurfaceSystem.a(RandomSource, BlockState[], int, BlockState)。
func fillClayBands(random *Xoroshiro, bands []SurfaceBlock, thickness int, name string) {
	layers := random.NextIntBetween(6, 15)
	for i := 0; i < layers; i++ {
		length := thickness + random.NextInt(3)
		start := random.NextInt(len(bands))
		for offset := 0; start+offset < len(bands) && offset < length; offset++ {
			bands[start+offset] = SurfaceBlock{Name: name}
		}
	}
}

// ---- 上下文 ----

// surfaceContext 等价原版 SurfaceRules.Context。
type surfaceContext struct {
	system        *SurfaceSystem
	chunk         *GeneratedChunk
	biomes        *BiomeSource
	preliminaryFn func(x, z int) int
	rule          surfaceRule
	pending       int64

	blockX, blockZ          int
	minSurfaceLevel         int
	preliminarySurfaceLevel int

	blockY          int
	surfaceDepth    int
	stoneDepthAbove int
	stoneDepthBelow int

	// 区块四角 preliminarySurfaceLevel 缓存，避免每列重复查询 4 次。
	chunkPrelimReady bool
	prelimChunkX     int
	prelimChunkZ     int
	p00, p10         float64
	p01, p11         float64

	biomeName       string
	climate         biomeClimate
	hasBiome        bool
	lastClimateName string
	lastClimate     biomeClimate
	hasLastClimate  bool

	// 列级（仅依赖 X/Z）条件缓存：避免同一列逐 Y 重复求值 2D 噪声与高度差。
	noiseProgram      *compiledSurfaceProgram
	noiseValidMask    uint64
	noiseResultMask   uint64
	hasSecondaryDepth bool
	secondaryDepthVal float64
	hasSteep          bool
	steepVal          bool
	hasBandOffset     bool
	bandOffset        int
}

func (s *SurfaceSystem) preliminaryAt(x, z int) int {
	if s.aquifer != nil {
		return s.aquifer.preliminarySurfaceLevel(x, z)
	}
	return s.preliminary(x, z)
}

func (c *surfaceContext) preliminaryAt(x, z int) int {
	if c.preliminaryFn != nil {
		return c.preliminaryFn(x, z)
	}
	if c.system.aquifer != nil {
		return c.system.aquifer.preliminarySurfaceLevel(x, z)
	}
	return c.system.preliminary(x, z)
}

func (c *surfaceContext) preloadChunkPreliminary(chunkX, chunkZ int) {
	c.prelimChunkX = chunkX
	c.prelimChunkZ = chunkZ
	c.p00 = float64(c.preliminaryAt(chunkX<<4, chunkZ<<4))
	c.p10 = float64(c.preliminaryAt((chunkX+1)<<4, chunkZ<<4))
	c.p01 = float64(c.preliminaryAt(chunkX<<4, (chunkZ+1)<<4))
	c.p11 = float64(c.preliminaryAt((chunkX+1)<<4, (chunkZ+1)<<4))
	c.chunkPrelimReady = true
}

// updateXZ 等价原版 Context.updateXZ。
func (c *surfaceContext) updateXZ(x, z int) {
	c.blockX = x
	c.blockZ = z
	c.minSurfaceLevel = c.system.getMinSurfaceLevel(x, z)
	c.preliminarySurfaceLevel = c.computePreliminarySurfaceLevel()
	c.hasBiome = false
	c.noiseValidMask = 0
	c.hasSecondaryDepth = false
	c.hasSteep = false
	c.hasBandOffset = false
}

// updateY 等价原版 Context.updateY(stoneDepthAbove, surfaceDepth, stoneDepthBelow, x, y, z)。
func (c *surfaceContext) updateY(stoneDepthAbove, surfaceDepth, stoneDepthBelow, x, y, z int) {
	if x != c.blockX || z != c.blockZ {
		c.noiseValidMask = 0
		c.hasSecondaryDepth = false
		c.hasSteep = false
		c.hasBandOffset = false
	}
	c.stoneDepthAbove = stoneDepthAbove
	c.surfaceDepth = surfaceDepth
	c.stoneDepthBelow = stoneDepthBelow
	c.blockX = x
	c.blockY = y
	c.blockZ = z
	c.hasBiome = false
}

func (c *surfaceContext) secondaryDepth() float64 {
	if !c.hasSecondaryDepth {
		c.secondaryDepthVal = c.system.surfaceDepth(c.blockX, c.blockZ)
		c.hasSecondaryDepth = true
	}
	return c.secondaryDepthVal
}

func (c *surfaceContext) bandIDAtY(y int) uint16 {
	n := len(c.system.clayBandIDs)
	if n == 0 {
		return internBlock(c.system.band(c.blockX, y, c.blockZ))
	}
	if !c.hasBandOffset {
		c.bandOffset = int(math.Floor(c.system.noiseClayBandsOffset.Value(float64(c.blockX), 0, float64(c.blockZ))*4 + 0.5))
		c.hasBandOffset = true
	}
	index := (y + c.bandOffset + n) % n
	if index < 0 {
		index += n
	}
	return c.system.clayBandIDs[index]
}

// computePreliminarySurfaceLevel 等价原版 Context.c()：
// 相邻四个区块初步地表高度的双线性插值，再加上本列 getMinSurfaceLevel 并减去 8。
func (c *surfaceContext) computePreliminarySurfaceLevel() int {
	chunkX := c.blockX >> 4
	chunkZ := c.blockZ >> 4
	var p00, p10, p01, p11 float64
	if c.chunkPrelimReady && chunkX == c.prelimChunkX && chunkZ == c.prelimChunkZ {
		p00, p10, p01, p11 = c.p00, c.p10, c.p01, c.p11
	} else {
		p00 = float64(c.preliminaryAt(chunkX<<4, chunkZ<<4))
		p10 = float64(c.preliminaryAt((chunkX+1)<<4, chunkZ<<4))
		p01 = float64(c.preliminaryAt(chunkX<<4, (chunkZ+1)<<4))
		p11 = float64(c.preliminaryAt((chunkX+1)<<4, (chunkZ+1)<<4))
	}
	deltaX := float64(c.blockX&15) / 16.0
	deltaZ := float64(c.blockZ&15) / 16.0
	level := int(math.Floor(lerp2(deltaX, deltaZ, p00, p10, p01, p11)))
	const howFarBelowPreliminarySurfaceLevelToBuildSurface = 8
	return level + c.minSurfaceLevel - howFarBelowPreliminarySurfaceLevelToBuildSurface
}

// biome 返回当前方块所在群系（原版 Context 在每方块上用 (x, y, z) 查群系）。
func (c *surfaceContext) biome() string {
	if !c.hasBiome {
		name := c.biomes.FuzzyBiomeAt(c.blockX, c.blockY, c.blockZ)
		c.biomeName = name
		if c.hasLastClimate && name == c.lastClimateName {
			c.climate = c.lastClimate
		} else {
			c.climate = c.biomes.Climate(name)
			c.lastClimateName = name
			c.lastClimate = c.climate
			c.hasLastClimate = true
		}
		c.hasBiome = true
	}
	return c.biomeName
}

// steep 等价原版 Context.steep：相邻列高度差达到 4 格。
func (c *surfaceContext) steep() bool {
	if c.hasSteep {
		return c.steepVal
	}
	localX := c.blockX & 15
	localZ := c.blockZ & 15
	zMinus := max(localZ-1, 0)
	zPlus := min(localZ+1, 15)
	zMinusHeight := c.chunk.HeightAt(c.chunk.MinX+localX, c.chunk.MinZ+zMinus)
	zPlusHeight := c.chunk.HeightAt(c.chunk.MinX+localX, c.chunk.MinZ+zPlus)
	if zPlusHeight >= zMinusHeight+4 {
		c.steepVal = true
		c.hasSteep = true
		return true
	}
	xMinus := max(localX-1, 0)
	xPlus := min(localX+1, 15)
	xMinusHeight := c.chunk.HeightAt(c.chunk.MinX+xMinus, c.chunk.MinZ+localZ)
	xPlusHeight := c.chunk.HeightAt(c.chunk.MinX+xPlus, c.chunk.MinZ+localZ)
	c.steepVal = xMinusHeight >= xPlusHeight+4
	c.hasSteep = true
	return c.steepVal
}

// coldEnoughToSnow 等价原版 Biome.coldEnoughToSnow：温度是否低于 0.15。
// 公式（FROZEN 温度修正器 + y > 80 的高度衰减）统一在 biomeClimate 上，
// 地表规则与降水判定共用同一份实现。
func (c *surfaceContext) coldEnoughToSnow() bool {
	if !c.hasBiome && c.biomes != nil {
		c.biome()
	}
	return c.climate.coldEnoughToSnow(c.blockX, c.blockY, c.blockZ)
}

// heightAdjustedTemperature 对应 Biome.getHeightAdjustedTemperature。
// 只依赖群系气候与位置：原版该方法是 Biome 的实例方法，拿不到维度海平面。
func (c *surfaceContext) heightAdjustedTemperature() float32 {
	if !c.hasBiome && c.biomes != nil {
		c.biome()
	}
	return c.climate.heightAdjustedTemperature(c.blockX, c.blockY, c.blockZ)
}

// lerp2 等价原版 Mth.lerp2。
func lerp2(deltaX, deltaZ, v00, v10, v01, v11 float64) float64 {
	return lerpUnclamped(deltaZ, lerpUnclamped(deltaX, v00, v10), lerpUnclamped(deltaX, v01, v11))
}
