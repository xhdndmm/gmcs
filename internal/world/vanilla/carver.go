//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	"gmcs/internal/registry"
)

type carverDefinition struct {
	name                       string
	kind                       string
	probability                float32
	y                          heightProvider
	yScale                     floatProvider
	lavaLevel                  heightAnchor
	horizontalRadiusMultiplier floatProvider
	verticalRadiusMultiplier   floatProvider
	floorLevel                 floatProvider
	verticalRotation           floatProvider
	shape                      canyonShape
	// replaceable 是原版 CarverConfiguration.replaceable 标签（含 #）。
	// 数据里 cave/canyon 使用 overworld_carver_replaceables，nether_cave 使用
	// nether_carver_replaceables；为空时回退到 Router 的预展开集合。
	replaceable string
}

// heightProvider 对应原版 HeightProvider 的常量/梯形/均匀三种取样。
type heightProvider struct {
	kind    string
	minimum heightAnchor
	maximum heightAnchor
	plateau int
}

type heightAnchor struct {
	kind  string
	value int
}

type floatProvider struct {
	kind         string
	minimum      float32
	maximum      float32
	plateau      float32
	constant     float32
	mean         float32
	deviation    float32
	minInclusive float32
	maxInclusive float32
}

type canyonShape struct {
	distanceFactor              floatProvider
	horizontalRadiusFactor      floatProvider
	thickness                   floatProvider
	verticalRadiusCenterFactor  float32
	verticalRadiusDefaultFactor float32
	widthSmoothness             int
}

type carverRandom interface {
	carverInt(bound int) int
	carverFloat() float32
	carverLong() int64
}

func (r *legacyRandom) carverInt(bound int) int { return r.nextIntBounded(bound) }
func (r *legacyRandom) carverFloat() float32    { return r.nextFloat() }
func (r *legacyRandom) carverLong() int64       { return r.nextLong() }
func (r *Xoroshiro) carverInt(bound int) int    { return r.NextInt(bound) }
func (r *Xoroshiro) carverFloat() float32       { return r.NextFloat() }
func (r *Xoroshiro) carverLong() int64          { return r.NextLong() }

func (provider floatProvider) sample(random carverRandom) float32 {
	switch provider.kind {
	case "constant":
		return provider.constant
	case "minecraft:uniform":
		return provider.minimum + random.carverFloat()*(provider.maximum-provider.minimum)
	case "minecraft:trapezoid":
		rangeWidth := provider.maximum - provider.minimum
		plateauWidth := (rangeWidth - provider.plateau) / 2
		outerWidth := rangeWidth - plateauWidth
		return provider.minimum + random.carverFloat()*outerWidth + random.carverFloat()*plateauWidth
	default:
		panic("vanilla: 未解析的 carver float provider " + provider.kind)
	}
}

func (anchor heightAnchor) resolve(setting NoiseSetting) int {
	switch anchor.kind {
	case "absolute":
		return anchor.value
	case "above_bottom":
		return setting.MinY + anchor.value
	case "below_top":
		return setting.MinY + setting.Height - 1 - anchor.value
	default:
		panic("vanilla: 未解析的 carver height anchor " + anchor.kind)
	}
}

func (provider heightProvider) sample(random carverRandom, setting NoiseSetting) int {
	minimum := provider.minimum.resolve(setting)
	maximum := provider.maximum.resolve(setting)
	if maximum < minimum {
		return minimum
	}
	switch provider.kind {
	case "minecraft:constant":
		// 原版 ConstantHeight.sample 直接返回锚点，不消耗随机数。
		return minimum
	case "minecraft:trapezoid":
		// 原版 TrapezoidHeight.sample：plateau 覆盖整个区间时退化为
		// UniformHeight（仍然消耗一次 nextInt）；否则把剩余区间对半分，
		// 依次抽取 [0,right] 与 [0,left]。
		span := maximum - minimum
		if provider.plateau >= span {
			return minimum + random.carverInt(span+1)
		}
		left := (span - provider.plateau) / 2
		right := span - left
		return minimum + random.carverInt(right+1) + random.carverInt(left+1)
	default:
		return minimum + random.carverInt(maximum-minimum+1)
	}
}

func parseCarverDefinitions(data *Data) (map[string]carverDefinition, error) {
	definitions := make(map[string]carverDefinition, len(data.ConfiguredCarvers))
	for name, raw := range data.ConfiguredCarvers {
		var encoded struct {
			Type   string `json:"type"`
			Config struct {
				Probability                float32         `json:"probability"`
				Y                          json.RawMessage `json:"y"`
				YScale                     json.RawMessage `json:"yScale"`
				LavaLevel                  json.RawMessage `json:"lava_level"`
				HorizontalRadiusMultiplier json.RawMessage `json:"horizontal_radius_multiplier"`
				VerticalRadiusMultiplier   json.RawMessage `json:"vertical_radius_multiplier"`
				FloorLevel                 json.RawMessage `json:"floor_level"`
				VerticalRotation           json.RawMessage `json:"vertical_rotation"`
				Replaceable                string          `json:"replaceable"`
				Shape                      struct {
					DistanceFactor              json.RawMessage `json:"distance_factor"`
					HorizontalRadiusFactor      json.RawMessage `json:"horizontal_radius_factor"`
					Thickness                   json.RawMessage `json:"thickness"`
					VerticalRadiusCenterFactor  float32         `json:"vertical_radius_center_factor"`
					VerticalRadiusDefaultFactor float32         `json:"vertical_radius_default_factor"`
					WidthSmoothness             int             `json:"width_smoothness"`
				} `json:"shape"`
			} `json:"config"`
		}
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return nil, fmt.Errorf("解析雕刻器 %s 失败：%w", name, err)
		}
		definition := carverDefinition{
			name:        qualify(name),
			kind:        qualify(encoded.Type),
			probability: encoded.Config.Probability,
			replaceable: encoded.Config.Replaceable,
		}
		var err error
		if definition.y, err = parseHeightProvider(encoded.Config.Y); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 y：%w", name, err)
		}
		if definition.yScale, err = parseFloatProvider(encoded.Config.YScale); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 yScale：%w", name, err)
		}
		if definition.lavaLevel, err = parseHeightAnchor(encoded.Config.LavaLevel); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 lava_level：%w", name, err)
		}
		if definition.horizontalRadiusMultiplier, err = parseFloatProvider(encoded.Config.HorizontalRadiusMultiplier); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 horizontal_radius_multiplier：%w", name, err)
		}
		if definition.verticalRadiusMultiplier, err = parseFloatProvider(encoded.Config.VerticalRadiusMultiplier); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 vertical_radius_multiplier：%w", name, err)
		}
		if definition.floorLevel, err = parseFloatProvider(encoded.Config.FloorLevel); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 floor_level：%w", name, err)
		}
		if definition.verticalRotation, err = parseFloatProvider(encoded.Config.VerticalRotation); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 vertical_rotation：%w", name, err)
		}
		if definition.shape.distanceFactor, err = parseFloatProvider(encoded.Config.Shape.DistanceFactor); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 shape.distance_factor：%w", name, err)
		}
		if definition.shape.horizontalRadiusFactor, err = parseFloatProvider(encoded.Config.Shape.HorizontalRadiusFactor); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 shape.horizontal_radius_factor：%w", name, err)
		}
		if definition.shape.thickness, err = parseFloatProvider(encoded.Config.Shape.Thickness); err != nil {
			return nil, fmt.Errorf("雕刻器 %s 的 shape.thickness：%w", name, err)
		}
		definition.shape.verticalRadiusCenterFactor = encoded.Config.Shape.VerticalRadiusCenterFactor
		definition.shape.verticalRadiusDefaultFactor = encoded.Config.Shape.VerticalRadiusDefaultFactor
		definition.shape.widthSmoothness = encoded.Config.Shape.WidthSmoothness
		definitions[definition.name] = definition
	}
	return definitions, nil
}

func parseHeightProvider(raw json.RawMessage) (heightProvider, error) {
	var encoded struct {
		Type         string          `json:"type"`
		Value        json.RawMessage `json:"value"`
		Minimum      json.RawMessage `json:"min_inclusive"`
		Maximum      json.RawMessage `json:"max_inclusive"`
		MaximumBelow json.RawMessage `json:"max_exclusive"`
		Plateau      int             `json:"plateau"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return heightProvider{}, err
	}
	kind := qualify(encoded.Type)
	if kind == "minecraft:constant" {
		anchor, err := parseHeightAnchor(encoded.Value)
		if err != nil {
			return heightProvider{}, err
		}
		return heightProvider{kind: kind, minimum: anchor, maximum: anchor}, nil
	}
	if len(encoded.Maximum) == 0 {
		encoded.Maximum = encoded.MaximumBelow
	}
	minimum, err := parseHeightAnchor(encoded.Minimum)
	if err != nil {
		return heightProvider{}, err
	}
	maximum, err := parseHeightAnchor(encoded.Maximum)
	if err != nil {
		return heightProvider{}, err
	}
	return heightProvider{kind: kind, minimum: minimum, maximum: maximum, plateau: encoded.Plateau}, nil
}

func parseHeightAnchor(raw json.RawMessage) (heightAnchor, error) {
	var encoded map[string]int
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return heightAnchor{}, err
	}
	for kind, value := range encoded {
		switch kind {
		case "absolute", "above_bottom", "below_top":
			return heightAnchor{kind: kind, value: value}, nil
		}
	}
	return heightAnchor{}, fmt.Errorf("未知高度锚点 %s", raw)
}

func parseFloatProvider(raw json.RawMessage) (floatProvider, error) {
	if len(raw) == 0 {
		return floatProvider{}, nil
	}
	var constant float32
	if err := json.Unmarshal(raw, &constant); err == nil {
		return floatProvider{kind: "constant", constant: constant}, nil
	}
	var encoded struct {
		Type         string  `json:"type"`
		Minimum      float32 `json:"min_inclusive"`
		Maximum      float32 `json:"max_exclusive"`
		MinimumShort float32 `json:"min"`
		MaximumShort float32 `json:"max"`
		Plateau      float32 `json:"plateau"`
		Mean         float32 `json:"mean"`
		Deviation    float32 `json:"deviation"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return floatProvider{}, err
	}
	switch encoded.Type {
	case "minecraft:trapezoid":
		return floatProvider{kind: encoded.Type, minimum: encoded.MinimumShort, maximum: encoded.MaximumShort, plateau: encoded.Plateau}, nil
	case "minecraft:clamped_normal":
		return floatProvider{kind: encoded.Type, mean: encoded.Mean, deviation: encoded.Deviation,
			minInclusive: encoded.MinimumShort, maxInclusive: encoded.MaximumShort}, nil
	case "minecraft:uniform":
		return floatProvider{kind: encoded.Type, minimum: encoded.Minimum, maximum: encoded.Maximum}, nil
	case "minecraft:constant":
		return floatProvider{kind: encoded.Type, constant: encoded.Mean}, nil
	default:
		return floatProvider{}, fmt.Errorf("未知 float provider 类型 %q", encoded.Type)
	}
}

type carvingContext struct {
	router       *Router
	chunk        *GeneratedChunk
	aquifer      *Aquifer
	mask         []bool
	maskBits     []uint64
	canyonWidths []float32
}

const (
	carveSkipCave uint8 = iota
	carveSkipCanyon
	carveSkipNone
)

type carveSkipFilter struct {
	mode         uint8
	floor        float64
	minY         int
	widthFactors []float32
}

func (f carveSkipFilter) shouldSkip(nx, ny, nz float64, blockY int) bool {
	switch f.mode {
	case carveSkipCave:
		return caveShouldSkip(nx, ny, nz, f.floor)
	case carveSkipCanyon:
		index := blockY - f.minY - 1
		if index < 0 || index >= len(f.widthFactors) {
			return true
		}
		return (nx*nx+nz*nz)*float64(f.widthFactors[index])+ny*ny/6 >= 1
	default:
		return false
	}
}

type carveScratch struct {
	maskBits     []uint64
	canyonWidths []float32
}

var carveMaskPool = sync.Pool{
	New: func() any {
		return &carveScratch{
			maskBits: make([]uint64, 0, (16*16*384+63)>>6),
		}
	},
}

func (r *Router) carveChunk(chunk *GeneratedChunk, sampler *ChunkSampler, biomes *BiomeSource) error {
	biomeCarvers := r.biomeCarvers
	if len(biomeCarvers) == 0 {
		return nil
	}
	carvers := r.carvers
	seed := r.seed
	var scratch *carveScratch
	var context carvingContext
	initialized := false
	defer func() {
		if scratch != nil {
			scratch.maskBits = context.maskBits
			scratch.canyonWidths = context.canyonWidths
			carveMaskPool.Put(scratch)
		}
	}()
	random := newWorldgenRandom()
	for sourceX := chunk.ChunkX - 8; sourceX <= chunk.ChunkX+8; sourceX++ {
		qx := sourceX << 2
		for sourceZ := chunk.ChunkZ - 8; sourceZ <= chunk.ChunkZ+8; sourceZ++ {
			biome := biomes.BiomeAt(qx, 0, sourceZ<<2)
			names := biomeCarvers[biome]
			if len(names) == 0 {
				continue
			}
			for index, name := range names {
				definition, ok := carvers[name]
				if !ok {
					definition, ok = carvers[qualify(name)]
					if !ok {
						return fmt.Errorf("群系 %s 引用了未知雕刻器 %s", biome, name)
					}
				}
				random.setLargeFeatureSeed(seed+int64(index), sourceX, sourceZ)
				if random.nextFloat() > definition.probability {
					continue
				}
				if !initialized {
					scratch = carveMaskPool.Get().(*carveScratch)
					needWords := (len(chunk.blocks) + 63) >> 6
					maskBits := scratch.maskBits
					if cap(maskBits) < needWords {
						maskBits = make([]uint64, needWords)
					} else {
						maskBits = maskBits[:needWords]
						clear(maskBits)
					}
					context = carvingContext{
						router:       r,
						chunk:        chunk,
						aquifer:      sampler.Aquifer(),
						maskBits:     maskBits,
						canyonWidths: scratch.canyonWidths,
					}
					initialized = true
				}
				switch definition.kind {
				case "minecraft:cave":
					context.carveCaves(definition, sourceX, sourceZ, random)
				case "minecraft:nether_cave":
					context.carveNetherCaves(definition, sourceX, sourceZ, random)
				case "minecraft:canyon":
					context.carveCanyon(definition, sourceX, sourceZ, random)
				default:
					return fmt.Errorf("不支持的雕刻器类型 %s", definition.kind)
				}
			}
		}
	}
	return nil
}

// caveCarverProfile 是 CaveWorldCarver 与 NetherWorldCarver 的差异参数。
type caveCarverProfile struct {
	caveBound int
	yScale    float64
	nether    bool
}

var (
	caveProfileOverworld = caveCarverProfile{caveBound: 15, yScale: 1}
	caveProfileNether    = caveCarverProfile{caveBound: 10, yScale: 5, nether: true}
)

// carveCaves 对应原版 CaveWorldCarver.carve（1.21.11 字节码逐条复刻）。
func (c *carvingContext) carveCaves(definition carverDefinition, sourceX, sourceZ int, random *worldgenRandom) {
	c.carveCaveLike(definition, sourceX, sourceZ, random, caveProfileOverworld)
}

func (c *carvingContext) carveNetherCaves(definition carverDefinition, sourceX, sourceZ int, random *worldgenRandom) {
	c.carveCaveLike(definition, sourceX, sourceZ, random, caveProfileNether)
}

func (c *carvingContext) carveCaveLike(definition carverDefinition, sourceX, sourceZ int, random *worldgenRandom, profile caveCarverProfile) {
	// CaveWorldCarver.carve：count = nextInt(nextInt(nextInt(caveBound) + 1) + 1)。
	count := random.nextIntBounded(random.nextIntBounded(random.nextIntBounded(profile.caveBound)+1) + 1)
	for range count {
		x := float64(sourceX*16 + random.nextIntBounded(16))
		y := float64(definition.y.sample(random, c.router.setting))
		z := float64(sourceZ*16 + random.nextIntBounded(16))
		horizontal := definition.horizontalRadiusMultiplier.sample(random)
		vertical := definition.verticalRadiusMultiplier.sample(random)
		floor := definition.floorLevel.sample(random)
		skipFilter := carveSkipFilter{floor: float64(floor)}
		tunnelCount := 1
		if random.nextIntBounded(4) == 0 {
			yScale := definition.yScale.sample(random)
			roomRadius := float32(1) + random.nextFloat()*6
			// CaveWorldCarver.createRoom：水平半径 = 1.5 + sin(pi/2) * roomRadius，
			// 垂直半径 = 水平半径 * yScale。
			horizontalRadius := 1.5 + float64(mthSin(math.Pi/2)*roomRadius)
			verticalRadius := horizontalRadius * float64(yScale)
			c.carveEllipsoid(x+1, y, z, horizontalRadius, verticalRadius, horizontalRadius, definition, profile.nether, skipFilter)
			tunnelCount += random.nextIntBounded(4)
		}
		for range tunnelCount {
			yaw := random.nextFloat() * 2 * float32(math.Pi)
			pitch := (random.nextFloat() - 0.5) / 4
			var thickness float32
			if profile.nether {
				thickness = netherCaveThickness(random)
			} else {
				thickness = caveThickness(random)
			}
			// getRange() 固定为 4：SectionPos.sectionToBlockCoord(4*2-1) = 112。
			length := 112 - random.nextIntBounded(112/4)
			seed := random.nextLong()
			c.carveCaveTunnel(definition, seed, x, y, z, thickness, yaw, pitch, float64(horizontal), float64(vertical), profile.yScale, length, 0, profile.nether, skipFilter)
		}
	}
}

// carverRadiusAngle 对应原版 ((float)Math.PI * (float)step / (float)length)：
// 三步都保持 float32，避免用 double 乘 PI 造成 sin 查表索引偏移。
func carverRadiusAngle(step, length int) float32 {
	return float32(math.Pi) * float32(step) / float32(length)
}

// caveShouldSkip 对应 CaveWorldCarver.shouldSkip：y <= floorLevel 或
// 归一化坐标落在椭球外时跳过。方向写反会把洞穴限制在地板一侧，造成
// 跨区块大片残差。
func caveShouldSkip(nx, ny, nz, floor float64) bool {
	return ny <= floor || nx*nx+ny*ny+nz*nz >= 1
}

func caveThickness(random *worldgenRandom) float32 {
	thickness := random.nextFloat()*2 + random.nextFloat()
	if random.nextIntBounded(10) == 0 {
		thickness *= random.nextFloat()*random.nextFloat()*3 + 1
	}
	return thickness
}

// netherCaveThickness 对应 NetherWorldCarver.getThickness：没有 Cave 的
// 1/10 加粗分支，整体乘 2。
func netherCaveThickness(random *worldgenRandom) float32 {
	return (random.nextFloat()*2 + random.nextFloat()) * 2
}

// carveCaveTunnel 对应原版 CaveWorldCarver.createTunnel。
// 注意：隧道内部的随机流是 RandomSource.create(seed)，即 LegacyRandomSource。
func (c *carvingContext) carveCaveTunnel(definition carverDefinition, seed int64, x, y, z float64, thickness, yaw, pitch float32, horizontal, vertical, yScale float64, length, start int, nether bool, skipFilter carveSkipFilter) {
	if c == nil || c.chunk == nil || length < 2 {
		return
	}
	random := newLegacyRandom(seed)
	branchStep := random.nextIntBounded(length/2) + length/4
	branch := random.nextIntBounded(6) == 0
	yawChange, pitchChange := float32(0), float32(0)
	for step := start; step < length; step++ {
		radius := 1.5 + float64(mthSin(float64(carverRadiusAngle(step, length)))*thickness)
		radiusX := radius * horizontal
		radiusY := radius * vertical * yScale
		radiusZ := radius * horizontal
		cosPitch := mthCos(float64(pitch))
		x += float64(mthCos(float64(yaw)) * cosPitch)
		y += float64(mthSin(float64(pitch)))
		z += float64(mthSin(float64(yaw)) * cosPitch)
		if branch {
			pitch *= 0.92
		} else {
			pitch *= 0.7
		}
		pitch += pitchChange * 0.1
		yaw += yawChange * 0.1
		// 原版：pitchChange 乘 0.9、yawChange 乘 0.75；随机扰动分别加到
		// pitchChange（*2）与 yawChange（*4）。两者写反会让隧道渐行渐远。
		pitchChange *= 0.9
		yawChange *= 0.75
		pitchA, pitchB, pitchScale := random.nextFloat(), random.nextFloat(), random.nextFloat()
		pitchChange += (pitchA - pitchB) * pitchScale * 2
		yawA, yawB, yawScale := random.nextFloat(), random.nextFloat(), random.nextFloat()
		yawChange += (yawA - yawB) * yawScale * 4
		if step == branchStep && thickness > 1 {
			branchSeedA, branchThicknessA, branchSeedB, branchThicknessB := caveBranchParams(random)
			// 原版递归分支把 yScale 参数固定传 1.0（不是父隧道的 yScale）。
			c.carveCaveTunnel(definition, branchSeedA, x, y, z, branchThicknessA, yaw-float32(math.Pi/2), pitch/3, horizontal, vertical, 1.0, length, step, nether, skipFilter)
			c.carveCaveTunnel(definition, branchSeedB, x, y, z, branchThicknessB, yaw+float32(math.Pi/2), pitch/3, horizontal, vertical, 1.0, length, step, nether, skipFilter)
			return
		}
		if random.nextIntBounded(4) == 0 {
			continue
		}
		if !canReachChunk(c.chunk, x, z, step, length, thickness) {
			return
		}
		c.carveEllipsoid(x, y, z, radiusX, radiusY, radiusZ, definition, nether, skipFilter)
	}
}

// caveBranchParams 按 Java 参数求值顺序读取两个分支的参数：
// 分支 A 的 nextLong、nextFloat，再分支 B 的 nextLong、nextFloat。
// 分支厚度只是 nextFloat()*0.5+0.5，不乘父隧道厚度。
type caveBranchRandom interface {
	nextFloat() float32
	nextLong() int64
}

func caveBranchParams(random caveBranchRandom) (int64, float32, int64, float32) {
	seedA := random.nextLong()
	thicknessA := random.nextFloat()*0.5 + 0.5
	seedB := random.nextLong()
	thicknessB := random.nextFloat()*0.5 + 0.5
	return seedA, thicknessA, seedB, thicknessB
}

// carveCanyon 对应原版 CanyonWorldCarver.carve / doCarve。
func (c *carvingContext) carveCanyon(definition carverDefinition, sourceX, sourceZ int, random *worldgenRandom) {
	// getRange()*2-1 = 7，再乘 16 得到 112。
	baseLength := float32((4*2 - 1) * 16)
	x := float64(sourceX*16 + random.nextIntBounded(16))
	y := float64(definition.y.sample(random, c.router.setting))
	z := float64(sourceZ*16 + random.nextIntBounded(16))
	yaw := random.nextFloat() * 2 * float32(math.Pi)
	verticalRotation := definition.verticalRotation.sample(random)
	// CanyonWorldCarver.carve 的采样顺序：verticalRotation → yScale → thickness →
	// distanceFactor（length 由 distanceFactor 决定）。
	yScale := definition.yScale.sample(random)
	thickness := definition.shape.thickness.sample(random)
	length := int(baseLength * definition.shape.distanceFactor.sample(random))
	seed := random.nextLong()
	c.doCarveCanyon(definition, seed, x, y, z, thickness, yaw, verticalRotation, length, yScale)
}

func (c *carvingContext) doCarveCanyon(definition carverDefinition, seed int64, x, y, z float64, thickness, yaw, verticalRotation float32, length int, yScale float32) {
	if c == nil || c.chunk == nil || c.router == nil || c.router.setting.Height <= 0 || length <= 0 {
		return
	}
	random := newLegacyRandom(seed)
	// 原版 CanyonWorldCarver 的宽度因子数组长度是生成器高度
	// （ChunkGenerator.getGenDepth() = noise_settings.height），
	// 不是 256 高的区块高度。
	if cap(c.canyonWidths) < c.router.setting.Height {
		c.canyonWidths = make([]float32, c.router.setting.Height)
	}
	widthFactors := c.canyonWidths[:c.router.setting.Height]
	factor := float32(1)
	widthSmoothness := definition.shape.widthSmoothness
	for index := range widthFactors {
		if index == 0 || (widthSmoothness > 0 && random.nextIntBounded(widthSmoothness) == 0) {
			factor = 1 + random.nextFloat()*random.nextFloat()
		}
		widthFactors[index] = factor * factor
	}
	skipFilter := carveSkipFilter{
		mode:         carveSkipCanyon,
		minY:         c.router.setting.MinY,
		widthFactors: widthFactors,
	}
	yawChange, pitchChange := float32(0), float32(0)
	for step := 0; step < length; step++ {
		radius := 1.5 + float64(mthSin(float64(carverRadiusAngle(step, length)))*thickness)
		horizontalRadius, verticalRadius := canyonTunnelRadii(definition, random, radius, float64(yScale), length, step)
		cosPitch := mthCos(float64(verticalRotation))
		x += float64(mthCos(float64(yaw)) * cosPitch)
		y += float64(mthSin(float64(verticalRotation)))
		z += float64(mthSin(float64(yaw)) * cosPitch)
		verticalRotation = verticalRotation*0.7 + pitchChange*0.05
		yaw = yaw + yawChange*0.05
		pitchChange *= 0.8
		yawChange *= 0.5
		pitchA, pitchB, pitchScale := random.nextFloat(), random.nextFloat(), random.nextFloat()
		pitchChange += (pitchA - pitchB) * pitchScale * 2
		yawA, yawB, yawScale := random.nextFloat(), random.nextFloat(), random.nextFloat()
		yawChange += (yawA - yawB) * yawScale * 4
		if random.nextIntBounded(4) == 0 {
			continue
		}
		if !canReachChunk(c.chunk, x, z, step, length, thickness) {
			return
		}
		c.carveEllipsoid(x, y, z, horizontalRadius, verticalRadius, horizontalRadius, definition, false, skipFilter)
	}
}

// canyonTunnelRadii 复刻 1.21.11 CanyonWorldCarver.doCarve 的单步半径计算。
// 原版顺序是：
//
//	double radius = 1.5 + sin(...) * thickness;
//	double horizontal = radius * shape.horizontal_radius_factor.sample(random);
//	double vertical = updateVerticalRadius(..., radius * yScale);
//
// 因此垂直半径的基数不能使用已乘 horizontal_radius_factor 的半径；
// 旧实现会按水平因子放大垂直椭球，峡谷在 y 方向被系统性撑大。
// 随机数顺序与反编译一致：先采样 horizontal_radius_factor，再在
// updateVerticalRadius 中采样 0.75..1.0 的抖动。
func canyonTunnelRadii(definition carverDefinition, random *legacyRandom, radius, yScale float64, length, step int) (horizontalRadius, verticalRadius float64) {
	horizontalRadius = radius * float64(definition.shape.horizontalRadiusFactor.sample(random))
	verticalRadius = canyonVerticalRadius(definition, random, radius*yScale, float32(length), float32(step))
	return horizontalRadius, verticalRadius
}

func canyonVerticalRadius(definition carverDefinition, random *legacyRandom, baseRadius float64, length, step float32) float64 {
	if length == 0 {
		return 0
	}
	// 原版 CanyonWorldCarver.updateVerticalRadius 使用 Mth.floor 的分段函数：
	//   f = 1.0F - floor(0.5F - step / length) * 2.0F
	// 因此 f 在隧道前半段为 1，后半段突然变为 3，而不是线性插值。
	// 旧实现用 abs 替代 floor，整个后半段被压成 1..3 的斜坡。
	progress := float32(1) - float32(math.Floor(float64(float32(0.5)-step/length)))*2
	factor := definition.shape.verticalRadiusDefaultFactor + definition.shape.verticalRadiusCenterFactor*progress
	jitter := float32(0.75) + random.nextFloat()*0.25
	return baseRadius * float64(factor*jitter)
}

// canReachChunk 对应 WorldCarver.canReach：判断隧道剩余长度是否仍可能触及本区块。
func canReachChunk(chunk *GeneratedChunk, x, z float64, step, length int, radius float32) bool {
	centerX := float64(chunk.MinX + 8)
	centerZ := float64(chunk.MinZ + 8)
	dx := x - centerX
	dz := z - centerZ
	// 原版 WorldCarver.canReach（eww.a）：
	//   d = chunkPos.getMiddleBlockX() - x
	//   e = chunkPos.getMiddleBlockZ() - z
	//   f = (length - step) + radius
	//   return d*d + e*e - (length-step)^2 <= (radius + 2 + 16)^2
	// 注意官方是比较“剩余长度平方 + 缓冲”，不是简单的 (length-step+radius)^2。
	remaining := float64(length - step)
	limit := float64(radius + 2 + 16)
	return dx*dx+dz*dz-remaining*remaining <= limit*limit
}

func (c *carvingContext) resolveReplaceables(definition carverDefinition, nether bool) (map[string]struct{}, string) {
	if definition.replaceable == "" {
		if nether {
			return c.router.netherCarverReplaceables, ""
		}
		return c.router.carverReplaceables, ""
	}
	tag := strings.TrimPrefix(definition.replaceable, "#")
	switch tag {
	case "minecraft:overworld_carver_replaceables":
		return c.router.carverReplaceables, ""
	case "minecraft:nether_carver_replaceables":
		return c.router.netherCarverReplaceables, ""
	}
	return nil, tag
}

func (c *carvingContext) carveEllipsoid(centerX, centerY, centerZ, radiusX, radiusY, radiusZ float64, definition carverDefinition, nether bool, skipFilter carveSkipFilter) {
	if c == nil || c.chunk == nil || c.router == nil {
		return
	}
	if radiusX <= 0 || radiusY <= 0 || radiusZ <= 0 ||
		math.IsNaN(centerX) || math.IsInf(centerX, 0) ||
		math.IsNaN(centerY) || math.IsInf(centerY, 0) ||
		math.IsNaN(centerZ) || math.IsInf(centerZ, 0) ||
		math.IsNaN(radiusX) || math.IsInf(radiusX, 0) ||
		math.IsNaN(radiusY) || math.IsInf(radiusY, 0) ||
		math.IsNaN(radiusZ) || math.IsInf(radiusZ, 0) {
		return
	}
	// 注意：不能按“椭球中心到区块中心的距离”整体剔除。原版 carveEllipsoid
	// 只把椭球包围盒裁到当前区块；长隧道（getRange()=4，长度可达 112）的
	// 当前段中心经常已经在区块外十几甚至上百格，但椭球仍可能进入区块。
	minX := max(c.chunk.MinX, int(math.Floor(centerX-radiusX))-1)
	maxX := min(c.chunk.MinX+15, int(math.Floor(centerX+radiusX)))
	// 原版非调试模式在生成高度顶部保留 7 格，且最低一格的基岩层不参与
	// 雕刻。这里必须用噪声设置高度（ChunkGenerator.getGenDepth()），不能
	// 用区块高度：下界/末地区块是 256 高，但雕刻只覆盖 0..127。
	setting := c.router.setting
	minY := max(int(math.Floor(centerY-radiusY))-1, max(setting.MinY+1, c.chunk.MinY))
	maxY := min(int(math.Floor(centerY+radiusY))+1, min(setting.MinY+setting.Height-1-7, c.chunk.MinY+c.chunk.Height-1))
	minZ := max(c.chunk.MinZ, int(math.Floor(centerZ-radiusZ))-1)
	maxZ := min(c.chunk.MinZ+15, int(math.Floor(centerZ+radiusZ)))
	if minX > maxX || minZ > maxZ || maxY <= minY {
		return
	}
	lavaLevel := definition.lavaLevel.resolve(setting)
	replaceables, customTag := c.resolveReplaceables(definition, nether)
	snap := blockInternSnap.Load()
	entries := snap.entries
	blocks := c.chunk.blocks
	maskBits := c.maskBits
	maskBool := c.mask
	useBits := len(maskBits) > 0
	chunkMinX := c.chunk.MinX
	chunkMinY := c.chunk.MinY
	chunkMinZ := c.chunk.MinZ
	maxYBase := (maxY - chunkMinY) * 256
	lastID := ^uint16(0)
	lastReplaceable := false
	noCapture := c.chunk.capture == nil && c.chunk.captureCompact == nil
	skipMode := skipFilter.mode
	skipFloor := skipFilter.floor
	skipMinY := skipFilter.minY
	skipWidthFactors := skipFilter.widthFactors
	for x := minX; x <= maxX; x++ {
		nx := (float64(x) + 0.5 - centerX) / radiusX
		nx2 := nx * nx
		if nx2 >= 1 {
			continue
		}
		localX := x - chunkMinX
		for z := minZ; z <= maxZ; z++ {
			nz := (float64(z) + 0.5 - centerZ) / radiusZ
			nx2nz2 := nx2 + nz*nz
			if nx2nz2 >= 1 {
				continue
			}
			index := maxYBase + (z-chunkMinZ)*16 + localX
			wordIdx := index >> 6
			bit := uint64(1) << (uint(index) & 63)
			for y := maxY; y > minY; y-- {
				if useBits {
					if maskBits[wordIdx]&bit != 0 {
						index -= 256
						wordIdx -= 4
						continue
					}
				} else if maskBool[index] {
					index -= 256
					wordIdx -= 4
					continue
				}
				ny := (float64(y) - 0.5 - centerY) / radiusY
				var skip bool
				if skipMode == carveSkipCave {
					skip = ny <= skipFloor || nx2nz2+ny*ny >= 1
				} else if skipMode == carveSkipCanyon {
					wi := y - skipMinY - 1
					skip = wi < 0 || wi >= len(skipWidthFactors) || nx2nz2*float64(skipWidthFactors[wi])+ny*ny/6 >= 1
				}
				if skip {
					index -= 256
					wordIdx -= 4
					continue
				}
				if useBits {
					maskBits[wordIdx] |= bit
				} else {
					maskBool[index] = true
				}
				id := blocks[index]
				index -= 256
				wordIdx -= 4
				if id != lastID {
					lastID = id
					if int(id) >= len(entries) {
						snap = blockInternSnap.Load()
						entries = snap.entries
					}
					blockName := entries[id].block.Name
					if replaceables != nil {
						_, lastReplaceable = replaceables[blockName]
					} else {
						state, err := registry.BlockStateID(blockName)
						lastReplaceable = err == nil && registry.BlockTagContains(customTag, state)
					}
				}
				if !lastReplaceable {
					continue
				}
				if nether {
					// 原版 NetherWorldCarver.carveBlock：y <= minY+31 放岩浆，否则放
					// cave_air（不是普通 air）。cave_air 与 air 的碰撞相同，但方块
					// 状态会随区块数据下发，二者不能互换。
					var outID uint16
					if y <= chunkMinY+31 {
						outID = blockIDLava
					} else {
						outID = blockIDCaveAir
					}
					if noCapture {
						c.chunk.setBlockIDInRange(x, y, z, outID)
					} else {
						c.chunk.SetBlockID(x, y, z, outID)
					}
					continue
				}
				if y <= lavaLevel {
					if noCapture {
						c.chunk.setBlockIDInRange(x, y, z, blockIDLava)
					} else {
						c.chunk.SetBlockID(x, y, z, blockIDLava)
					}
					continue
				}
				kind, defaultBlock := c.aquifer.ComputeSubstance(x, y, z, 0)
				if defaultBlock {
					continue
				}
				var outID uint16
				switch kind {
				case fluidWater:
					outID = blockIDWaterLevel0
				case fluidLava:
					outID = blockIDLava
				default:
					outID = blockIDAir
				}
				if noCapture {
					c.chunk.setBlockIDInRange(x, y, z, outID)
				} else {
					c.chunk.SetBlockID(x, y, z, outID)
				}
				if kind != fluidAir && c.aquifer.ShouldScheduleFluidUpdate() {
					c.chunk.markTerrainFluid(x, y, z)
				}
			}
		}
	}
}

// carverReplaceable 对应原版 CarverConfiguration.replaceable：
// 每个雕刻器可以声明自己的可替换方块标签。数据包里的 cave/canyon 使用
// overworld_carver_replaceables，nether_cave 使用 nether_carver_replaceables，
// 与 Router 预展开的集合一致；这两个标准标签走预展开 map 快路径，只有
// 自定义数据包标签才回退到 registry 查询。
func (c *carvingContext) carverReplaceable(definition carverDefinition, block SurfaceBlock, nether bool) bool {
	if definition.replaceable == "" {
		replaceables := c.router.carverReplaceables
		if nether {
			replaceables = c.router.netherCarverReplaceables
		}
		_, ok := replaceables[block.Name]
		return ok
	}
	tag := strings.TrimPrefix(definition.replaceable, "#")
	switch tag {
	case "minecraft:overworld_carver_replaceables":
		_, ok := c.router.carverReplaceables[block.Name]
		return ok
	case "minecraft:nether_carver_replaceables":
		_, ok := c.router.netherCarverReplaceables[block.Name]
		return ok
	}
	state, err := registry.BlockStateID(block.Name)
	return err == nil && registry.BlockTagContains(tag, state)
}

// carverRandom 是 carver 取样层的随机源接口（高度/浮点提供器共用）。

// mthCos 复刻 Mth.cos(double)：cos 查表等价于 sin 表偏移 16384 项。
func mthCos(value float64) float32 {
	index := int(int64(value*10430.378350470453+16384.0) & 0xFFFF)
	return mthSinTable[index]
}
