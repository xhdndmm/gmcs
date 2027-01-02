//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/registry"
)

var (
	geodeDirections  = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
	geodeFacingNames = [6]string{"down", "up", "north", "south", "west", "east"}
	geodeAirBlock    = SurfaceBlock{Name: "minecraft:air"}

	geodeNoiseMu    sync.RWMutex
	geodeNoiseCache = make(map[int64]*NormalNoise, 8)

	r1701GeodeOnce             sync.Once
	r1701GeodeAirID            uint16
	r1701GeodeCaveAirID        uint16
	r1701GeodeVoidAirID        uint16
	r1701GeodeWaterID          uint16
	r1701GeodeLavaID           uint16
	r1701GeodeFacingProps      [6]map[string]string
	r1701GeodeFacingWaterProps [6][2]map[string]string
)

func r1701GeodeIsAirID(id uint16) bool {
	return id == r1701GeodeAirID || id == r1701GeodeCaveAirID || id == r1701GeodeVoidAirID
}

type r1701GeodeIDAccess interface {
	BlockIDAt(x, y, z int) uint16
	SetBlockID(x, y, z int, id uint16)
}

type r1701GeodeTagCache struct {
	tag   string
	small [512]uint8 // 0=unknown, 1=false (or air), 2=true (in tag)
}

func (c *r1701GeodeTagCache) hit(id uint16) bool {
	if c.tag == "" || r1701GeodeIsAirID(id) {
		return false
	}
	if int(id) < len(c.small) {
		if v := c.small[id]; v != 0 {
			return v == 2
		}
		block := SurfaceBlockByID(id)
		if !block.IsAir() && registry.BlockNameInTag(c.tag, block.Name) {
			c.small[id] = 2
			return true
		}
		c.small[id] = 1
		return false
	}
	block := SurfaceBlockByID(id)
	return !block.IsAir() && registry.BlockNameInTag(c.tag, block.Name)
}

func r1701GeodeInit() {
	r1701GeodeOnce.Do(func() {
		r1701GeodeAirID = internBlock(geodeAirBlock)
		r1701GeodeCaveAirID = internBlock(SurfaceBlock{Name: "minecraft:cave_air"})
		r1701GeodeVoidAirID = internBlock(SurfaceBlock{Name: "minecraft:void_air"})
		r1701GeodeWaterID = internBlock(SurfaceBlock{Name: "minecraft:water"})
		r1701GeodeLavaID = internBlock(SurfaceBlock{Name: "minecraft:lava"})
		for i, facing := range geodeFacingNames {
			r1701GeodeFacingProps[i] = map[string]string{"facing": facing}
			r1701GeodeFacingWaterProps[i][0] = map[string]string{"facing": facing, "waterlogged": "false"}
			r1701GeodeFacingWaterProps[i][1] = map[string]string{"facing": facing, "waterlogged": "true"}
		}
	})
}

const geodeNoiseCacheMax = 64

func geodeNoiseForSeed(seed int64) *NormalNoise {
	geodeNoiseMu.RLock()
	if n, ok := geodeNoiseCache[seed]; ok {
		geodeNoiseMu.RUnlock()
		return n
	}
	geodeNoiseMu.RUnlock()

	noise := NewNormalNoiseLegacySource(newLegacyRandom(seed), -4, []float64{1})
	geodeNoiseMu.Lock()
	if existing, ok := geodeNoiseCache[seed]; ok {
		geodeNoiseMu.Unlock()
		return existing
	}
	if len(geodeNoiseCache) >= geodeNoiseCacheMax {
		for k := range geodeNoiseCache {
			delete(geodeNoiseCache, k)
			break
		}
	}
	geodeNoiseCache[seed] = noise
	geodeNoiseMu.Unlock()
	return noise
}

type geodeConfiguration struct {
	filling          stateProvider
	inner            stateProvider
	alternate        stateProvider
	middle           stateProvider
	outer            stateProvider
	placements       []SurfaceBlock
	cannotReplace    string
	invalid          string
	layers           [4]float64 // filling, inner, middle, outer
	crackChance      float64
	crackSize        float64
	crackOffset      int
	outerDistance    intProvider
	distribution     intProvider
	pointOffset      intProvider
	minOffset        int
	maxOffset        int
	noiseScale       float64
	invalidLimit     int
	alternateChance  float64
	placementChance  float64
	requireAlternate bool
}

func parseGeodeConfiguration(raw json.RawMessage) (*geodeConfiguration, error) {
	var encoded struct {
		Blocks struct {
			Filling         json.RawMessage   `json:"filling_provider"`
			Inner           json.RawMessage   `json:"inner_layer_provider"`
			Alternate       json.RawMessage   `json:"alternate_inner_layer_provider"`
			Middle          json.RawMessage   `json:"middle_layer_provider"`
			Outer           json.RawMessage   `json:"outer_layer_provider"`
			InnerPlacements []json.RawMessage `json:"inner_placements"`
			CannotReplace   string            `json:"cannot_replace"`
			Invalid         string            `json:"invalid_blocks"`
		} `json:"blocks"`
		Crack struct {
			Chance float64 `json:"generate_crack_chance"`
			Size   float64 `json:"base_crack_size"`
			Offset int     `json:"crack_point_offset"`
		} `json:"crack"`
		Layers struct {
			Filling float64 `json:"filling"`
			Inner   float64 `json:"inner_layer"`
			Middle  float64 `json:"middle_layer"`
			Outer   float64 `json:"outer_layer"`
		} `json:"layers"`
		OuterDistance    json.RawMessage `json:"outer_wall_distance"`
		Distribution     json.RawMessage `json:"distribution_points"`
		PointOffset      json.RawMessage `json:"point_offset"`
		MinOffset        int             `json:"min_gen_offset"`
		MaxOffset        int             `json:"max_gen_offset"`
		NoiseScale       float64         `json:"noise_multiplier"`
		InvalidLimit     int             `json:"invalid_blocks_threshold"`
		AlternateChance  float64         `json:"use_alternate_layer0_chance"`
		PlacementChance  float64         `json:"use_potential_placements_chance"`
		RequireAlternate bool            `json:"placements_require_layer0_alternate"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	cfg := &geodeConfiguration{
		cannotReplace:    encoded.Blocks.CannotReplace,
		invalid:          encoded.Blocks.Invalid,
		layers:           [4]float64{encoded.Layers.Filling, encoded.Layers.Inner, encoded.Layers.Middle, encoded.Layers.Outer},
		crackChance:      encoded.Crack.Chance,
		crackSize:        encoded.Crack.Size,
		crackOffset:      encoded.Crack.Offset,
		minOffset:        encoded.MinOffset,
		maxOffset:        encoded.MaxOffset,
		noiseScale:       encoded.NoiseScale,
		invalidLimit:     encoded.InvalidLimit,
		alternateChance:  encoded.AlternateChance,
		placementChance:  encoded.PlacementChance,
		requireAlternate: encoded.RequireAlternate,
	}
	var err error
	if cfg.filling, err = parseStateProvider(encoded.Blocks.Filling); err != nil {
		return nil, err
	}
	if cfg.inner, err = parseStateProvider(encoded.Blocks.Inner); err != nil {
		return nil, err
	}
	if cfg.alternate, err = parseStateProvider(encoded.Blocks.Alternate); err != nil {
		return nil, err
	}
	if cfg.middle, err = parseStateProvider(encoded.Blocks.Middle); err != nil {
		return nil, err
	}
	if cfg.outer, err = parseStateProvider(encoded.Blocks.Outer); err != nil {
		return nil, err
	}
	for _, rawPlacement := range encoded.Blocks.InnerPlacements {
		block, err := parseFeatureSurfaceBlock(rawPlacement)
		if err != nil {
			return nil, err
		}
		cfg.placements = append(cfg.placements, block)
	}
	if cfg.outerDistance, err = parseIntProvider(encoded.OuterDistance); err != nil {
		return nil, err
	}
	if cfg.distribution, err = parseIntProvider(encoded.Distribution); err != nil {
		return nil, err
	}
	if cfg.pointOffset, err = parseIntProvider(encoded.PointOffset); err != nil {
		return nil, err
	}
	return cfg, nil
}

func geodeTagMatches(tag string, block SurfaceBlock) bool {
	tag = strings.TrimPrefix(tag, "#")
	if tag == "" || block.IsAir() {
		return false
	}
	return registry.BlockNameInTag(tag, block.Name)
}

type geodePoint struct {
	x, y, z int
	offset  int
}

// geodeBlockAccess 是晶洞读写所需的方块视图。原版 GeodeFeature 在
// WorldGenRegion 的 3×3 邻域内读写，中心区块只持有 1/9 视野，必须通过
// featureWorld 读取邻区地形并记录越界写入；直接调用测试可传入
// GeneratedChunk。
type geodeBlockAccess interface {
	BlockAt(x, y, z int) SurfaceBlock
	SetBlock(x, y, z int, block SurfaceBlock)
}

// placeGeodeExact 复刻 1.21.11 GeodeFeature.place（CFR 反编译 eyd）。
// 随机流顺序取自字节码：size → 层阈值 → 裂纹阈值 nextDouble →
// 裂纹 nextFloat → 外壁点采样 → 裂纹方向；此前把阈值与裂纹抖动放到点采样
// 之后，会让整座晶洞的随机流错位。
func (r *Router) placeGeodeExact(chunk *GeneratedChunk, random *legacyRandom, cfg geodeConfiguration, x, y, z int) {
	r.placeGeodeExactWithView(chunk, chunk, random, cfg, x, y, z)
}

// placeGeodeExactInWorld 是地物执行路径使用的版本：读写都经过 3×3 的
// featureWorld，避免中心区块外的采样点被误判为空气导致整座晶洞放弃，
// 并让跨区块的晶洞部分记录到 capture 供邻区块合并。
func (r *Router) placeGeodeExactInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, cfg geodeConfiguration, x, y, z int) {
	if world == nil {
		r.placeGeodeExact(chunk, random, cfg, x, y, z)
		return
	}
	r.placeGeodeExactWithView(chunk, world, random, cfg, x, y, z)
}

func (r *Router) placeGeodeExactWithView(chunk *GeneratedChunk, view geodeBlockAccess, random *legacyRandom, cfg geodeConfiguration, x, y, z int) {
	// 原版 GeodeFeature 使用独立的 LegacyRandomSource 构造 -4..0 的 NormalNoise。
	noise := geodeNoiseForSeed(r.seed)
	size := cfg.distribution.sample(random)
	if size <= 0 {
		return
	}
	// 原版 threshold 基于 outer_wall_distance.max()（IntProvider.max()），
	// 不是本次采样值；常量/加权 provider 的 maximum 字段可能为 0。
	outerMax := cfg.outerDistance.max()
	if outerMax <= 0 {
		outerMax = size
	}
	scaled := float64(size) / float64(outerMax)
	fillingThreshold := 1 / math.Sqrt(cfg.layers[0])
	innerThreshold := 1 / math.Sqrt(cfg.layers[1]+scaled)
	middleThreshold := 1 / math.Sqrt(cfg.layers[2]+scaled)
	outerThreshold := 1 / math.Sqrt(cfg.layers[3]+scaled)
	// 裂纹阈值每座晶洞固定采样一次，与裂纹是否生成无关。
	crackThreshold := 1 / math.Sqrt(cfg.crackSize+random.nextDouble()/2+boolFloat(size > 3, scaled))
	crackChance := float32(cfg.crackChance)
	alternateChance := float32(cfg.alternateChance)
	placementChance := float32(cfg.placementChance)
	crack := random.nextFloat() < crackChance
	cannotReplaceTag := strings.TrimPrefix(cfg.cannotReplace, "#")
	invalidTag := strings.TrimPrefix(cfg.invalid, "#")
	r1701GeodeInit()
	idView, hasIDView := view.(r1701GeodeIDAccess)
	cannotCache := r1701GeodeTagCache{tag: cannotReplaceTag}
	invalidCache := r1701GeodeTagCache{tag: invalidTag}
	var pointsBuf [8]geodePoint
	points := pointsBuf[:0]
	if size > len(pointsBuf) {
		points = make([]geodePoint, 0, size)
	}
	invalid := 0
	for i := 0; i < size; i++ {
		px := x + cfg.outerDistance.sample(random)
		py := y + cfg.outerDistance.sample(random)
		pz := z + cfg.outerDistance.sample(random)
		isInvalid := false
		if hasIDView {
			bid := idView.BlockIDAt(px, py, pz)
			isInvalid = r1701GeodeIsAirID(bid) || (invalidTag != "" && invalidCache.hit(bid))
		} else {
			block := view.BlockAt(px, py, pz)
			isInvalid = block.IsAir() || (invalidTag != "" && registry.BlockNameInTag(invalidTag, block.Name))
		}
		if isInvalid {
			invalid++
			if invalid > cfg.invalidLimit {
				return
			}
		}
		points = append(points, geodePoint{x: px, y: py, z: pz, offset: cfg.pointOffset.sample(random)})
	}
	var crackPointsBuf [3]geodePoint
	crackPoints := crackPointsBuf[:0]
	if crack {
		side := random.nextIntBounded(4)
		span := size*2 + 1
		for _, dy := range [3]int{7, 5, 1} {
			switch side {
			case 0:
				crackPoints = append(crackPoints, geodePoint{x: x + span, y: y + dy, z: z})
			case 1:
				crackPoints = append(crackPoints, geodePoint{x: x, y: y + dy, z: z + span})
			case 2:
				crackPoints = append(crackPoints, geodePoint{x: x + span, y: y + dy, z: z + span})
			default:
				crackPoints = append(crackPoints, geodePoint{x: x, y: y + dy, z: z})
			}
		}
	}
	fillingID, fillingHasID := r1701ProviderSimpleID(cfg.filling)
	innerID, innerHasID := r1701ProviderSimpleID(cfg.inner)
	alternateID, alternateHasID := r1701ProviderSimpleID(cfg.alternate)
	middleID, middleHasID := r1701ProviderSimpleID(cfg.middle)
	outerID, outerHasID := r1701ProviderSimpleID(cfg.outer)

	var placementBuf [64]geodePoint
	placementCandidates := placementBuf[:0]
	noiseScale := cfg.noiseScale
	crackOffset := float64(cfg.crackOffset)
	minZ, maxZ := z+cfg.minOffset, z+cfg.maxOffset
	minY, maxY := y+cfg.minOffset, y+cfg.maxOffset
	minX, maxX := x+cfg.minOffset, x+cfg.maxOffset
	// 原版 BlockPos.betweenClosed 的迭代顺序是 x 最快、y 次之、z 最慢；
	// 内层的 nextFloat/状态 provider 随机数按这个顺序消费。
	var pointX [8]int
	var pointOffsetF [8]float64
	var pointDZ2 [8]float64
	var pointDY2DZ2 [8]float64
	var crackX [3]int
	var crackDZ2 [3]float64
	var crackDY2DZ2 [3]float64
	useFastPoints := len(points) <= len(pointDZ2)
	if useFastPoints {
		for i := range points {
			pointX[i] = points[i].x
			pointOffsetF[i] = float64(points[i].offset)
		}
	}
	if crack {
		for i := range crackPoints {
			crackX[i] = crackPoints[i].x
		}
	}
	setBlockFast := func(bx, by, bz int, state SurfaceBlock) {
		if hasIDView {
			if !cannotCache.hit(idView.BlockIDAt(bx, by, bz)) {
				idView.SetBlockID(bx, by, bz, internBlock(state))
			}
			return
		}
		geodeSetBlockTag(view, cannotReplaceTag, bx, by, bz, state)
	}
	setBlockIDFast := func(bx, by, bz int, sid uint16) {
		if !cannotCache.hit(idView.BlockIDAt(bx, by, bz)) {
			idView.SetBlockID(bx, by, bz, sid)
		}
	}
	for pz := minZ; pz <= maxZ; pz++ {
		if useFastPoints {
			for i := range points {
				pointDZ2[i] = sq(pz - points[i].z)
			}
		}
		if crack {
			for i := range crackPoints {
				crackDZ2[i] = sq(pz - crackPoints[i].z)
			}
		}
		for py := minY; py <= maxY; py++ {
			if useFastPoints {
				for i := range points {
					pointDY2DZ2[i] = sq(py-points[i].y) + pointDZ2[i]
				}
			}
			if crack {
				for i := range crackPoints {
					crackDY2DZ2[i] = sq(py-crackPoints[i].y) + crackDZ2[i]
				}
			}
			for px := minX; px <= maxX; px++ {
				noiseValue := noise.Value(float64(px), float64(py), float64(pz)) * noiseScale
				distance := 0.0
				if useFastPoints {
					for i := range points {
						distance += 1/math.Sqrt(sq(px-pointX[i])+pointDY2DZ2[i]+pointOffsetF[i]) + noiseValue
					}
				} else {
					for _, point := range points {
						distance += 1/math.Sqrt(sq(px-point.x)+sq(py-point.y)+sq(pz-point.z)+float64(point.offset)) + noiseValue
					}
				}
				if distance < outerThreshold {
					continue
				}
				crackDistance := 0.0
				if crack {
					for i := range crackPoints {
						crackDistance += 1/math.Sqrt(sq(px-crackX[i])+crackDY2DZ2[i]+crackOffset) + noiseValue
					}
					if crackDistance >= crackThreshold && distance < fillingThreshold {
						// 原版裂纹先把中心格清成空气（仍受 features_cannot_replace 限制），
						// 再把六个相邻液体格重置成自身流体方块，避免裂纹边缘留下流动液面。
						if hasIDView {
							setBlockIDFast(px, py, pz, r1701GeodeAirID)
							for _, direction := range geodeDirections {
								nx, ny, nz := px+direction[0], py+direction[1], pz+direction[2]
								nid := idView.BlockIDAt(nx, ny, nz)
								if r1701GeodeIsAirID(nid) {
									continue
								}
								if nid == r1701GeodeWaterID || nid == r1701GeodeLavaID {
									idView.SetBlockID(nx, ny, nz, nid)
								} else if block := SurfaceBlockByID(nid); block.Name == "minecraft:water" || block.Name == "minecraft:lava" {
									idView.SetBlockID(nx, ny, nz, nid)
								}
							}
						} else {
							geodeSetBlockTag(view, cannotReplaceTag, px, py, pz, geodeAirBlock)
							for _, direction := range geodeDirections {
								nx, ny, nz := px+direction[0], py+direction[1], pz+direction[2]
								block := view.BlockAt(nx, ny, nz)
								if block.Name == "minecraft:water" || block.Name == "minecraft:lava" {
									view.SetBlock(nx, ny, nz, block)
								}
							}
						}
						continue
					}
				}
				switch {
				case distance >= fillingThreshold:
					if hasIDView && fillingHasID {
						setBlockIDFast(px, py, pz, fillingID)
					} else {
						setBlockFast(px, py, pz, cfg.filling.sample(random))
					}
				case distance >= innerThreshold:
					// 原版内层用 nextFloat() 比较两个概率；nextDouble 会多消费一次
					// nextInt 并把后续状态 provider/摆放的随机流整体错位。
					alternate := random.nextFloat() < alternateChance
					if hasIDView {
						if alternate && alternateHasID {
							setBlockIDFast(px, py, pz, alternateID)
						} else if !alternate && innerHasID {
							setBlockIDFast(px, py, pz, innerID)
						} else if alternate {
							setBlockFast(px, py, pz, cfg.alternate.sample(random))
						} else {
							setBlockFast(px, py, pz, cfg.inner.sample(random))
						}
					} else {
						state := cfg.inner
						if alternate {
							state = cfg.alternate
						}
						geodeSetBlockTag(view, cannotReplaceTag, px, py, pz, state.sample(random))
					}
					if (!cfg.requireAlternate || alternate) && random.nextFloat() < placementChance {
						placementCandidates = append(placementCandidates, geodePoint{x: px, y: py, z: pz})
					}
				case distance >= middleThreshold:
					if hasIDView && middleHasID {
						setBlockIDFast(px, py, pz, middleID)
					} else {
						setBlockFast(px, py, pz, cfg.middle.sample(random))
					}
				default:
					if hasIDView && outerHasID {
						setBlockIDFast(px, py, pz, outerID)
					} else {
						setBlockFast(px, py, pz, cfg.outer.sample(random))
					}
				}
			}
		}
	}
	// 原版 inner_placements 放在内层方块的相邻空气/水源格上，朝向为
	// 该相邻方向；此处按 Direction.values() 的 DOWN/UP/NORTH/SOUTH/WEST/EAST
	// 顺序选择第一个可生长方向。
	for _, point := range placementCandidates {
		if len(cfg.placements) == 0 {
			break
		}
		state := cfg.placements[random.nextIntBounded(len(cfg.placements))]
		propLen := len(state.Properties)
		_, hasWaterlogged := state.Properties["waterlogged"]
		_, hasFacing := state.Properties["facing"]
		for dirIdx, direction := range geodeDirections {
			nx, ny, nz := point.x+direction[0], point.y+direction[1], point.z+direction[2]
			var neighbor SurfaceBlock
			isAir := false
			if hasIDView {
				nid := idView.BlockIDAt(nx, ny, nz)
				if r1701GeodeIsAirID(nid) {
					isAir = true
				} else {
					neighbor = SurfaceBlockByID(nid)
					if !geodeCanClusterGrow(neighbor) {
						continue
					}
				}
			} else {
				neighbor = view.BlockAt(nx, ny, nz)
				if !geodeCanClusterGrow(neighbor) {
					continue
				}
			}
			if propLen == 0 || (propLen == 1 && hasFacing) {
				state.Properties = r1701GeodeFacingProps[dirIdx]
			} else if hasWaterlogged && (propLen == 1 || (propLen == 2 && hasFacing)) {
				wl := 0
				if !isAir && geodeWaterSource(neighbor) {
					wl = 1
				}
				state.Properties = r1701GeodeFacingWaterProps[dirIdx][wl]
			} else {
				properties := copyProperties(state.Properties)
				if properties == nil {
					properties = make(map[string]string, 2)
				}
				properties["facing"] = geodeFacingNames[dirIdx]
				if hasWaterlogged {
					properties["waterlogged"] = strconv.FormatBool(!isAir && geodeWaterSource(neighbor))
				}
				state.Properties = properties
			}
			if hasIDView {
				idView.SetBlockID(nx, ny, nz, internBlock(state))
			} else {
				view.SetBlock(nx, ny, nz, state)
			}
			break
		}
	}
}

func geodeSetBlockTag(view geodeBlockAccess, cannotReplaceTag string, x, y, z int, state SurfaceBlock) bool {
	if cannotReplaceTag != "" {
		existing := view.BlockAt(x, y, z)
		if !existing.IsAir() && registry.BlockNameInTag(cannotReplaceTag, existing.Name) {
			return false
		}
	}
	view.SetBlock(x, y, z, state)
	return true
}

// geodeSetBlock 等价 Feature.setBlock(level, pos, state, predicate)：只有当前
// 方块不在 features_cannot_replace 标签内时才写入；状态 provider 的采样在
// 调用前完成，和原版一样会消费随机数。
func (r *Router) geodeSetBlock(view geodeBlockAccess, cfg geodeConfiguration, x, y, z int, state SurfaceBlock) bool {
	return geodeSetBlockTag(view, strings.TrimPrefix(cfg.cannotReplace, "#"), x, y, z, state)
}

// geodeWaterSource 近似原版 FluidState.isSource()：含水层/地形里的水源方块
// 用 level=0（或未写 level）表示。
func geodeWaterSource(block SurfaceBlock) bool {
	if block.Name != "minecraft:water" {
		return false
	}
	level, ok := block.Properties["level"]
	return !ok || level == "0"
}

// geodeCanClusterGrow 等价 BuddingAmethystBlock.canClusterGrowAtState：
// 空气或完整水源格；水晶芽/晶簇可以长在被水淹没的内壁上。
func geodeCanClusterGrow(block SurfaceBlock) bool {
	if block.IsAir() {
		return true
	}
	return block.Name == "minecraft:water" && geodeWaterSource(block)
}

func sq(v int) float64 { return float64(v) * float64(v) }
func boolFloat(ok bool, value float64) float64 {
	if ok {
		return value
	}
	return 0
}
func copyProperties(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	output := make(map[string]string, len(input))
	for k, v := range input {
		output[k] = v
	}
	return output
}
