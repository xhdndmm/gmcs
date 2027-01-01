//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"strings"
)

// extraFeature 保存尚未被 features.go 主 switch 特化的 configured_feature。
// 配置在放置时解析；这些地物出现频率低于矿石/树，避免为每个 placed_feature
// 常驻保存大量可选结构。
type extraFeature struct {
	kind   string
	config json.RawMessage
	parsed any
}

func (f *extraFeature) hasRuntime() bool { return f != nil }

func parseExtraFeature(kind string, config json.RawMessage) (*extraFeature, bool) {
	switch kind {
	case "minecraft:simple_random_selector",
		"minecraft:random_boolean_selector",
		"minecraft:vines",
		"minecraft:glowstone_blob",
		"minecraft:netherrack_replace_blobs",
		"minecraft:basalt_columns",
		"minecraft:basalt_pillar",
		"minecraft:block_column",
		"minecraft:huge_fungus",
		"minecraft:nether_forest_vegetation",
		"minecraft:sea_pickle",
		"minecraft:underwater_magma",
		"minecraft:freeze_top_layer",
		"minecraft:forest_rock",
		"minecraft:blue_ice",
		"minecraft:ice_spike",
		"minecraft:desert_well",
		"minecraft:delta_feature",
		"minecraft:twisting_vines",
		"minecraft:weeping_vines",
		"minecraft:chorus_plant",
		"minecraft:end_island",
		"minecraft:end_platform",
		"minecraft:end_spike",
		"minecraft:end_gateway",
		"minecraft:iceberg",
		"minecraft:monster_room",
		"minecraft:large_dripstone",
		"minecraft:dripstone_cluster",
		"minecraft:pointed_dripstone",
		"minecraft:sculk_patch",
		"minecraft:root_system",
		"minecraft:huge_brown_mushroom",
		"minecraft:huge_red_mushroom",
		"minecraft:coral_tree",
		"minecraft:coral_claw",
		"minecraft:coral_mushroom",
		"minecraft:void_start_platform":
		ef := &extraFeature{kind: kind, config: config}
		switch kind {
		case "minecraft:sculk_patch":
			if cfg, err := parseSculkPatchConfiguration(config); err == nil {
				ef.parsed = cfg
			}
		case "minecraft:large_dripstone":
			ef.parsed = parseLargeDripstoneConfiguration(config)
		case "minecraft:dripstone_cluster":
			ef.parsed = parseDripstoneClusterConfiguration(config)
		case "minecraft:pointed_dripstone":
			ef.parsed = parsePointedDripstoneConfiguration(config)
		case "minecraft:underwater_magma":
			if cfg, ok := parseUnderwaterMagmaConfig(config); ok {
				ef.parsed = cfg
			}
		}
		return ef, true
	default:
		return nil, false
	}
}

func (r *Router) placeExtra(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, feature extraFeature, x, y, z int) {
	switch feature.kind {
	case "minecraft:simple_random_selector":
		r.placeSimpleRandomSelector(chunk, world, random, feature.config, x, y, z)
	case "minecraft:random_boolean_selector":
		r.placeRandomBooleanSelector(chunk, world, random, feature.config, x, y, z)
	case "minecraft:vines":
		placeVines(chunk, world, x, y, z)
	case "minecraft:glowstone_blob":
		r.placeGlowstoneBlobInWorld(chunk, world, random, x, y, z)
	case "minecraft:netherrack_replace_blobs":
		r.placeNetherrackBlobsInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:basalt_columns":
		r.placeBasaltColumnsInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:basalt_pillar":
		r.placeBasaltPillarInWorld(chunk, world, random, x, y, z)
	case "minecraft:block_column":
		r.placeBlockColumnInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:huge_fungus":
		r.placeHugeFungusInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:nether_forest_vegetation":
		r.placeNetherForestVegetationInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:sea_pickle":
		r.placeSeaPickle(chunk, random, feature.config, x, y, z)
	case "minecraft:underwater_magma":
		r.placeUnderwaterMagmaFeature(world, chunk, random, feature, x, y, z)
	case "minecraft:freeze_top_layer":
		r.placeFreezeTopLayer(chunk, random, x, y, z)
	case "minecraft:forest_rock":
		r.placeForestRock(chunk, random, feature.config, x, y, z)
	case "minecraft:blue_ice":
		r.placeBlueIce(chunk, random, x, y, z)
	case "minecraft:ice_spike":
		r.placeIceSpike(chunk, random, x, y, z)
	case "minecraft:desert_well":
		r.placeDesertWell(chunk, x, y, z)
	case "minecraft:delta_feature":
		r.placeDeltaInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:twisting_vines":
		r.placeTwistingVinesInWorld(chunk, world, random, feature.config, x, y, z)
	case "minecraft:weeping_vines":
		r.placeWeepingVinesInWorld(chunk, world, random, x, y, z)
	case "minecraft:chorus_plant":
		r.placeChorusPlantInWorld(chunk, world, random, x, y, z)
	case "minecraft:end_island":
		r.placeEndIslandInWorld(chunk, world, random, x, y, z)
	case "minecraft:end_platform":
		r.placeEndPlatform(chunk, x, y, z)
	case "minecraft:end_spike":
		r.placeEndSpike(chunk, feature.config, x, y, z)
	case "minecraft:end_gateway":
		r.placeEndGateway(chunk, world, feature.config, x, y, z)
	case "minecraft:iceberg":
		r.placeIceberg(chunk, random, feature.config, x, y, z)
	case "minecraft:monster_room":
		r.placeMonsterRoomInWorld(chunk, world, random, x, y, z)
	case "minecraft:large_dripstone":
		r.placeLargeDripstoneExtra(world, chunk, random, feature, x, y, z)
	case "minecraft:dripstone_cluster":
		r.placeDripstoneClusterExtra(world, chunk, random, feature, x, y, z)
	case "minecraft:pointed_dripstone":
		r.placePointedDripstoneExtra(world, chunk, random, feature, x, y, z)
	case "minecraft:sculk_patch":
		r.placeSculkPatchExtra(chunk, world, random, feature, x, y, z)
	case "minecraft:root_system":
		r.placeRootSystem(chunk, random, feature.config, x, y, z)
	case "minecraft:huge_brown_mushroom", "minecraft:huge_red_mushroom":
		r.placeHugeMushroom(chunk, world, random, feature.kind, feature.config, x, y, z)
	case "minecraft:coral_tree", "minecraft:coral_claw", "minecraft:coral_mushroom":
		r.placeCoral(chunk, random, feature.kind, x, y, z)
	case "minecraft:void_start_platform":
		r.placeVoidStartPlatform(chunk, x, y, z)
	}
}

func featureState(raw json.RawMessage) (SurfaceBlock, error) {
	if len(raw) == 0 {
		return SurfaceBlock{}, fmt.Errorf("缺少方块状态")
	}
	return parseFeatureSurfaceBlock(raw)
}

func (r *Router) placeSimpleRandomSelector(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.features.jsonCacheMu.RLock()
	choices, ok := r.features.simpleSelectorCache[string(raw)]
	r.features.jsonCacheMu.RUnlock()
	if !ok {
		var encoded struct {
			Features []json.RawMessage `json:"features"`
		}
		if json.Unmarshal(raw, &encoded) != nil || len(encoded.Features) == 0 {
			return
		}
		parsed := make([]*featureRef, 0, len(encoded.Features))
		for _, entry := range encoded.Features {
			ref, err := r.cachedFeatureRef(entry)
			if err != nil {
				return
			}
			parsed = append(parsed, ref)
		}
		r.features.jsonCacheMu.Lock()
		if r.features.simpleSelectorCache == nil {
			r.features.simpleSelectorCache = make(map[string][]*featureRef)
		}
		r.features.simpleSelectorCache[string(raw)] = parsed
		r.features.jsonCacheMu.Unlock()
		choices = parsed
	}
	if len(choices) == 0 {
		return
	}
	ref := choices[random.nextIntBounded(len(choices))]
	r.applyFeatureRef(chunk, world, random, ref, x, y, z)
}

func (r *Router) placeRandomBooleanSelector(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.features.jsonCacheMu.RLock()
	pair, ok := r.features.booleanSelectorCache[string(raw)]
	r.features.jsonCacheMu.RUnlock()
	if !ok {
		var encoded struct {
			True  json.RawMessage `json:"feature_true"`
			False json.RawMessage `json:"feature_false"`
		}
		if json.Unmarshal(raw, &encoded) != nil {
			return
		}
		trueRef, err := r.cachedFeatureRef(encoded.True)
		if err != nil {
			return
		}
		falseRef, err := r.cachedFeatureRef(encoded.False)
		if err != nil {
			return
		}
		pair = [2]*featureRef{falseRef, trueRef}
		r.features.jsonCacheMu.Lock()
		if r.features.booleanSelectorCache == nil {
			r.features.booleanSelectorCache = make(map[string][2]*featureRef)
		}
		r.features.booleanSelectorCache[string(raw)] = pair
		r.features.jsonCacheMu.Unlock()
	}
	ref := pair[0]
	if random.nextIntBounded(2) == 0 {
		ref = pair[1]
	}
	r.applyFeatureRef(chunk, world, random, ref, x, y, z)
}

// VinesFeature 依 Direction.values() 顺序检查支撑面，不消费随机数。
func placeVines(chunk *GeneratedChunk, world *featureWorld, x, y, z int) {
	if !treeViewInRange(chunk, world, x, y, z) || !treeViewBlockAt(chunk, world, x, y, z).IsAir() {
		return
	}
	for _, dir := range multifaceDirections[1:] {
		support := treeViewBlockAt(chunk, world, x+dir.dx, y+dir.dy, z+dir.dz)
		if vineSupport(support, dir) {
			setTreeBlock(chunk, world, x, y, z, vineStaticState(dir.name))
			return
		}
	}
}

var (
	vineNorthBlock = SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{"north": "true", "south": "false", "east": "false", "west": "false", "up": "false"}}
	vineSouthBlock = SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{"north": "false", "south": "true", "east": "false", "west": "false", "up": "false"}}
	vineEastBlock  = SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{"north": "false", "south": "false", "east": "true", "west": "false", "up": "false"}}
	vineWestBlock  = SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{"north": "false", "south": "false", "east": "false", "west": "true", "up": "false"}}
	vineUpBlock    = SurfaceBlock{Name: "minecraft:vine", Properties: map[string]string{"north": "false", "south": "false", "east": "false", "west": "false", "up": "true"}}
)

// vineStaticState 返回不可变的单面藤蔓方块状态，供只读放置路径复用以消除 map 分配。
func vineStaticState(face string) SurfaceBlock {
	switch face {
	case "north":
		return vineNorthBlock
	case "south":
		return vineSouthBlock
	case "east":
		return vineEastBlock
	case "west":
		return vineWestBlock
	case "up":
		return vineUpBlock
	default:
		return vineState(face)
	}
}

func vineState(face string) SurfaceBlock {
	properties := map[string]string{"north": "false", "south": "false", "east": "false", "west": "false", "up": "false"}
	properties[face] = "true"
	return SurfaceBlock{Name: "minecraft:vine", Properties: properties}
}

func vineSupport(block SurfaceBlock, towardSupport multifaceDirection) bool {
	// VineBlock delegates to MultifaceBlock.canAttachTo. For terrain blocks
	// with a shared support and collision shape, test the face toward the vine.
	switch towardSupport.name {
	case "up":
		return templateFaceCovers(block, 4, 0, 0, 16, 16)
	case "north":
		return templateFaceCovers(block, 2, 0, 0, 16, 16)
	case "south":
		return templateFaceCovers(block, 0, 0, 0, 16, 16)
	case "west":
		return templateFaceCovers(block, 1, 0, 0, 16, 16)
	case "east":
		return templateFaceCovers(block, 3, 0, 0, 16, 16)
	default:
		return false
	}
}

func (r *Router) placeNetherrackBlobs(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeNetherrackBlobsInWorld(chunk, nil, random, raw, x, y, z)
}

// basaltCannotPlaceOn 对应 BasaltColumnsFeature.CANNOT_PLACE_ON。
var basaltCannotPlaceOn = map[string]bool{
	"minecraft:lava": true, "minecraft:bedrock": true, "minecraft:magma_block": true,
	"minecraft:soul_sand": true, "minecraft:nether_bricks": true,
	"minecraft:nether_brick_fence": true, "minecraft:nether_brick_stairs": true,
	"minecraft:nether_wart": true, "minecraft:chest": true, "minecraft:spawner": true,
}

func (r *Router) placeBlockColumn(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeBlockColumnInWorld(chunk, nil, random, raw, x, y, z)
}

func truncateBlockColumnHeights(heights []int, total, allowed int, prioritizeTip bool) {
	remove := total - allowed
	if remove <= 0 {
		return
	}
	if prioritizeTip {
		for i := 0; i < len(heights) && remove > 0; i++ {
			drop := min(heights[i], remove)
			heights[i] -= drop
			remove -= drop
		}
		return
	}
	for i := len(heights) - 1; i >= 0 && remove > 0; i-- {
		drop := min(heights[i], remove)
		heights[i] -= drop
		remove -= drop
	}
}

func (r *Router) placeBlockColumnInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Allowed       json.RawMessage `json:"allowed_placement"`
		Direction     string          `json:"direction"`
		PrioritizeTip bool            `json:"prioritize_tip"`
		Layers        []struct {
			Height   json.RawMessage `json:"height"`
			Provider json.RawMessage `json:"provider"`
		} `json:"layers"`
	}
	if json.Unmarshal(raw, &encoded) != nil || len(encoded.Layers) == 0 {
		return
	}
	allowed, err := parseBlockPredicate(encoded.Allowed)
	if err != nil {
		return
	}
	direction := directionVector(encoded.Direction)
	if direction == [3]int{} {
		direction = [3]int{0, -1, 0}
	}
	total := 0
	var heightsBuf [8]int
	var statesBuf [8]stateProvider
	heights := heightsBuf[:0]
	states := statesBuf[:0]
	if len(encoded.Layers) > len(heightsBuf) {
		heights = make([]int, len(encoded.Layers))
		states = make([]stateProvider, len(encoded.Layers))
	} else {
		heights = heightsBuf[:len(encoded.Layers)]
		states = statesBuf[:len(encoded.Layers)]
	}
	for i, layer := range encoded.Layers {
		heightProvider, err := parseIntProvider(layer.Height)
		if err != nil {
			return
		}
		heights[i] = heightProvider.sample(random)
		total += heights[i]
		provider, err := parseStateProvider(layer.Provider)
		if err != nil {
			return
		}
		states[i] = provider
	}
	if total <= 0 || !treeViewInRange(chunk, world, x, y, z) {
		return
	}
	// 原版 BlockColumnFeature.place 从 origin 沿 direction 逐格检查 allowed_placement，
	// 空间不足时按 prioritize_tip 从头或尾截断（cave_vines 为 true，保留末端藤尖）。
	checkX, checkY, checkZ := x, y, z
	allowedHeight := total
	for step := 0; step < total; step++ {
		if !treeViewInRange(chunk, world, checkX, checkY, checkZ) || !r.blockPredicateMatchesAt(chunk, world, allowed, checkX, checkY, checkZ) {
			allowedHeight = step
			break
		}
		checkX += direction[0]
		checkY += direction[1]
		checkZ += direction[2]
	}
	if allowedHeight <= 0 {
		return
	}
	if allowedHeight < total {
		truncateBlockColumnHeights(heights, total, allowedHeight, encoded.PrioritizeTip)
	}
	placeX, placeY, placeZ := x, y, z
	for i, count := range heights {
		for j := 0; j < count; j++ {
			if !treeViewInRange(chunk, world, placeX, placeY, placeZ) {
				return
			}
			state := states[i].sampleAt(random, placeX, placeY, placeZ)
			if world != nil {
				world.SetBlock(placeX, placeY, placeZ, state)
			} else {
				chunk.SetBlock(placeX, placeY, placeZ, state)
			}
			placeX += direction[0]
			placeY += direction[1]
			placeZ += direction[2]
		}
	}
}

func (r *Router) placeSeaPickle(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Count int `json:"count"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	for i := 0; i < encoded.Count; i++ {
		px := x + random.nextIntBounded(9) - random.nextIntBounded(9)
		pz := z + random.nextIntBounded(9) - random.nextIntBounded(9)
		py := -1
		for cursor := y + 1; cursor >= chunk.MinY; cursor-- {
			block := chunk.BlockAt(px, cursor, pz)
			if block.Name == "minecraft:water" {
				py = cursor
				break
			}
			if !block.IsAir() {
				break
			}
		}
		if py < 0 || !strings.HasPrefix(chunk.BlockAt(px, py-1, pz).Name, "minecraft:") {
			continue
		}
		chunk.SetBlock(px, py, pz, seaPickleBlocks[random.nextIntBounded(4)])
	}
}

var seaPickleBlocks = [4]SurfaceBlock{
	{Name: "minecraft:sea_pickle", Properties: map[string]string{"pickles": "1", "waterlogged": "true"}},
	{Name: "minecraft:sea_pickle", Properties: map[string]string{"pickles": "2", "waterlogged": "true"}},
	{Name: "minecraft:sea_pickle", Properties: map[string]string{"pickles": "3", "waterlogged": "true"}},
	{Name: "minecraft:sea_pickle", Properties: map[string]string{"pickles": "4", "waterlogged": "true"}},
}

func (r *Router) placeUnderwaterMagma(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeUnderwaterMagmaWithView(chunk, random, raw, x, y, z)
}

func (r *Router) placeUnderwaterMagmaInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if world == nil {
		r.placeUnderwaterMagma(chunk, random, raw, x, y, z)
		return
	}
	r.placeUnderwaterMagmaWithView(world, random, raw, x, y, z)
}

type underwaterMagmaConfig struct {
	SearchRange int     `json:"floor_search_range"`
	Probability float32 `json:"placement_probability_per_valid_position"`
	Radius      int     `json:"placement_radius_around_floor"`
}

func parseUnderwaterMagmaConfig(raw json.RawMessage) (underwaterMagmaConfig, bool) {
	var encoded underwaterMagmaConfig
	if json.Unmarshal(raw, &encoded) != nil {
		return underwaterMagmaConfig{}, false
	}
	return encoded, true
}

func (r *Router) placeUnderwaterMagmaFeature(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, feature extraFeature, x, y, z int) {
	var view dripstoneBlockAccess = chunk
	if world != nil {
		view = world
	}
	if cfg, ok := feature.parsed.(underwaterMagmaConfig); ok {
		r.placeUnderwaterMagmaWithConfig(view, random, cfg, x, y, z)
		return
	}
	r.placeUnderwaterMagmaWithView(view, random, feature.config, x, y, z)
}

func (r *Router) placeUnderwaterMagmaWithView(view dripstoneBlockAccess, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg, ok := parseUnderwaterMagmaConfig(raw)
	if !ok {
		return
	}
	r.placeUnderwaterMagmaWithConfig(view, random, cfg, x, y, z)
}

func (r *Router) placeUnderwaterMagmaWithConfig(view dripstoneBlockAccess, random *legacyRandom, encoded underwaterMagmaConfig, x, y, z int) {
	// 复刻 1.21.11 UnderwaterMagmaFeature（ezl）：先按 Column.scan 沿水柱
	// 找到水下固体地板，然后以地板为中心遍历 3D 立方体；每个位置无条件
	// 消耗一次 nextFloat 与 placement_probability 比较，再判断是否被
	// 上方完整面和四个水平完整面包围（非空气/水），满足则替换为岩浆块。
	column, ok := dripstoneColumnScan(view, x, y, z, encoded.SearchRange,
		func(block SurfaceBlock) bool { return block.Name == "minecraft:water" },
		func(block SurfaceBlock) bool { return block.Name != "minecraft:water" })
	if !ok || !column.hasFloor {
		return
	}
	floorY := column.floor
	radius := encoded.Radius
	if radius < 0 {
		radius = 0
	}
	placed := false
	// BlockPos.betweenClosed 的遍历顺序是 x 最快、y 次之、z 最慢。
	for pz := z - radius; pz <= z+radius; pz++ {
		for py := floorY - radius; py <= floorY+radius; py++ {
			for px := x - radius; px <= x+radius; px++ {
				if random.nextFloat() >= encoded.Probability {
					continue
				}
				block := view.BlockAt(px, py, pz)
				if block.IsAir() || block.Name == "minecraft:water" {
					continue
				}
				if !solidRenderBlock(view.BlockAt(px, py-1, pz)) {
					continue
				}
				supported := true
				for _, dir := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
					if !solidRenderBlock(view.BlockAt(px+dir[0], py, pz+dir[1])) {
						supported = false
						break
					}
				}
				if !supported {
					continue
				}
				view.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:magma_block"})
				placed = true
			}
		}
	}
	_ = placed
}

var (
	snowLayer1Block    = SurfaceBlock{Name: "minecraft:snow", Properties: map[string]string{"layers": "1"}}
	snowyGrassBlock    = SurfaceBlock{Name: "minecraft:grass_block", Properties: map[string]string{"snowy": "true"}}
	snowyPodzolBlock   = SurfaceBlock{Name: "minecraft:podzol", Properties: map[string]string{"snowy": "true"}}
	snowyMyceliumBlock = SurfaceBlock{Name: "minecraft:mycelium", Properties: map[string]string{"snowy": "true"}}
)

func snowySurfaceVariant(below SurfaceBlock) (SurfaceBlock, bool) {
	var preset SurfaceBlock
	switch below.Name {
	case "minecraft:grass_block":
		preset = snowyGrassBlock
	case "minecraft:podzol":
		preset = snowyPodzolBlock
	case "minecraft:mycelium":
		preset = snowyMyceliumBlock
	default:
		return SurfaceBlock{}, false
	}
	if len(below.Properties) == 0 {
		return preset, true
	}
	if len(below.Properties) == 1 {
		if _, ok := below.Properties["snowy"]; ok {
			return preset, true
		}
	}
	properties := make(map[string]string, len(below.Properties)+1)
	for key, value := range below.Properties {
		properties[key] = value
	}
	properties["snowy"] = "true"
	return SurfaceBlock{Name: below.Name, Properties: properties}, true
}

func (r *Router) placeFreezeTopLayer(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	// 复刻 SnowAndFreezeFeature：只对 MOTION_BLOCKING 高度处的空气/水做
	// shouldSnow/shouldFreeze 判定，不能无条件把海水冻成冰。
	biomes, err := r.Biomes()
	if err != nil {
		return
	}
	for px := chunk.MinX; px < chunk.MinX+16; px++ {
		for pz := chunk.MinZ; pz < chunk.MinZ+16; pz++ {
			top := chunkHeightmap(chunk, px, pz, "MOTION_BLOCKING")
			if top < chunk.MinY || top >= chunk.MinY+chunk.Height {
				continue
			}
			// chunkHeightmap 返回 MOTION_BLOCKING 的最高方块本身；
			// 冻结/积雪判定要检查该方块及其上方一格。
			below := chunk.BlockAt(px, top, pz)
			above := chunk.BlockAt(px, top+1, pz)
			biomeName := biomes.BiomeAtBlock(px, top, pz)
			climate := biomes.Climate(biomeName)
			coldEnough := climate.heightAdjustedTemperature(px, top, pz) < 0.15
			if coldEnough && freezeWaterSource(below) && above.IsAir() {
				chunk.SetBlock(px, top, pz, SurfaceBlock{Name: "minecraft:ice"})
			}
			if coldEnough && climate.hasPrecipitation && above.IsAir() &&
				below.Name != "minecraft:water" && isSolidBlock(below) {
				// Blocks.SNOW.defaultBlockState() 的 layers 默认为 1；显式写出
				// 属性，避免无属性状态在下游序列化时被当成 0 层。
				chunk.SetBlock(px, top+1, pz, snowLayer1Block)
				if snowy, ok := snowySurfaceVariant(below); ok {
					chunk.SetBlock(px, top, pz, snowy)
				}
			}
		}
	}
	_ = random
	_ = x
	_ = y
	_ = z
}

// freezeWaterSource 判断 SnowAndFreezeFeature 可冻结的水源方块。
// 区块生成写出的水通常没有 level 属性（默认即 level=0），旧实现只接受
// 显式 level=0，导致自然水体完全不结冰。
func freezeWaterSource(block SurfaceBlock) bool {
	if block.Name != "minecraft:water" {
		return false
	}
	level, ok := block.Properties["level"]
	return !ok || level == "0"
}

func (r *Router) placeForestRock(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		State json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	state, err := featureState(encoded.State)
	if err != nil {
		return
	}
	radiusX := random.nextIntBounded(3) + 3
	radiusY := random.nextIntBounded(2) + 2
	radiusZ := random.nextIntBounded(3) + 3
	for dx := -radiusX; dx <= radiusX; dx++ {
		for dy := -radiusY; dy <= radiusY; dy++ {
			for dz := -radiusZ; dz <= radiusZ; dz++ {
				nx := float64(dx) / float64(radiusX)
				ny := float64(dy) / float64(radiusY)
				nz := float64(dz) / float64(radiusZ)
				if nx*nx+ny*ny+nz*nz > 1.0 {
					continue
				}
				px, py, pz := x+dx, y+dy, z+dz
				if chunk.InRange(px, py, pz) && chunk.BlockAt(px, py, pz).IsAir() {
					chunk.SetBlock(px, py, pz, state)
				}
			}
		}
	}
}

func (r *Router) placeBlueIce(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if !chunk.InRange(x, y, z) {
		return
	}
	height := random.nextIntBounded(4) + 1
	for h := 0; h < height && chunk.InRange(x, y+h, z); h++ {
		chunk.SetBlock(x, y+h, z, SurfaceBlock{Name: "minecraft:blue_ice"})
	}
}

func (r *Router) placeIceSpike(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	height := random.nextIntBounded(4) + 4
	for h := 0; h < height; h++ {
		radius := 1
		if h > height/2 {
			radius = 0
		}
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				if !chunk.InRange(x+dx, y+h, z+dz) {
					continue
				}
				chunk.SetBlock(x+dx, y+h, z+dz, SurfaceBlock{Name: "minecraft:packed_ice"})
			}
		}
	}
}

func (r *Router) placeDesertWell(chunk *GeneratedChunk, x, y, z int) {
	y++
	for dy := 0; dy < 4; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				if (dx == -2 || dx == 2 || dz == -2 || dz == 2) && dy == 0 {
					continue
				}
				if dx*dx+dz*dz > 6 && dy == 0 {
					continue
				}
				if chunk.InRange(x+dx, y+dy, z+dz) {
					chunk.SetBlock(x+dx, y+dy, z+dz, SurfaceBlock{Name: "minecraft:sandstone"})
				}
			}
		}
	}
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if dx == 0 && dz == 0 {
				continue
			}
			if chunk.InRange(x+dx, y+1, z+dz) {
				chunk.SetBlock(x+dx, y+1, z+dz, SurfaceBlock{Name: "minecraft:sandstone"})
			}
		}
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if chunk.InRange(x+dx, y+1, z+dz) {
				chunk.SetBlock(x+dx, y+1, z+dz, SurfaceBlock{Name: "minecraft:water"})
			}
		}
	}
	if chunk.InRange(x, y+4, z) {
		chunk.SetBlock(x, y+4, z, SurfaceBlock{Name: "minecraft:sandstone"})
	}
	for _, d := range [][3]int{{-1, 3, 0}, {1, 3, 0}, {0, 3, -1}, {0, 3, 1}} {
		if chunk.InRange(x+d[0], y+d[1], z+d[2]) {
			chunk.SetBlock(x+d[0], y+d[1], z+d[2], SurfaceBlock{Name: "minecraft:sandstone"})
		}
	}
}

func (r *Router) placeDelta(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeDeltaInWorld(chunk, nil, random, raw, x, y, z)
}

func (r *Router) placeLargeDripstoneExtra(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, feature extraFeature, x, y, z int) {
	if cfg, ok := feature.parsed.(largeDripstoneConfiguration); ok {
		view := dripstoneBlockAccess(chunk)
		if world != nil {
			view = world
		}
		r.placeLargeDripstoneWithConfig(view, chunk, world, random, cfg, x, y, z)
		return
	}
	r.placeLargeDripstoneInWorld(world, chunk, random, feature.config, x, y, z)
}

func (r *Router) placeDripstoneClusterExtra(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, feature extraFeature, x, y, z int) {
	if cfg, ok := feature.parsed.(dripstoneClusterConfiguration); ok {
		view := dripstoneBlockAccess(chunk)
		if world != nil {
			view = world
		}
		r.placeDripstoneClusterWithConfig(view, random, cfg, x, y, z)
		return
	}
	r.placeDripstoneClusterInWorld(world, chunk, random, feature.config, x, y, z)
}

func (r *Router) placePointedDripstoneExtra(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, feature extraFeature, x, y, z int) {
	if cfg, ok := feature.parsed.(pointedDripstoneConfiguration); ok {
		view := dripstoneBlockAccess(chunk)
		if world != nil {
			view = world
		}
		r.placePointedDripstoneWithConfig(view, random, cfg, x, y, z)
		return
	}
	r.placePointedDripstoneInWorld(world, chunk, random, feature.config, x, y, z)
}

func (r *Router) placeSculkPatchExtra(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, feature extraFeature, x, y, z int) {
	if cfg, ok := feature.parsed.(*sculkPatchConfiguration); ok && cfg != nil {
		r.placeSculkPatchWithConfig(chunk, world, random, cfg, x, y, z)
		return
	}
	r.placeSculkPatchInWorld(chunk, world, random, feature.config, x, y, z)
}
