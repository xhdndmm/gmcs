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
		return &extraFeature{kind: kind, config: config}, true
	default:
		return nil, false
	}
}

func (r *Router) placeExtra(chunk *GeneratedChunk, random *legacyRandom, feature extraFeature, x, y, z int) {
	switch feature.kind {
	case "minecraft:simple_random_selector":
		r.placeSimpleRandomSelector(chunk, random, feature.config, x, y, z)
	case "minecraft:random_boolean_selector":
		r.placeRandomBooleanSelector(chunk, random, feature.config, x, y, z)
	case "minecraft:vines":
		r.placeVines(chunk, random, x, y, z)
	case "minecraft:glowstone_blob":
		r.placeGlowstoneBlob(chunk, random, x, y, z)
	case "minecraft:netherrack_replace_blobs":
		r.placeNetherrackBlobs(chunk, random, feature.config, x, y, z)
	case "minecraft:basalt_columns":
		r.placeBasaltColumns(chunk, random, feature.config, x, y, z)
	case "minecraft:basalt_pillar":
		r.placeBasaltPillar(chunk, random, x, y, z)
	case "minecraft:block_column":
		r.placeBlockColumn(chunk, random, feature.config, x, y, z)
	case "minecraft:huge_fungus":
		r.placeHugeFungus(chunk, random, feature.config, x, y, z)
	case "minecraft:nether_forest_vegetation":
		r.placeNetherForestVegetation(chunk, random, feature.config, x, y, z)
	case "minecraft:sea_pickle":
		r.placeSeaPickle(chunk, random, feature.config, x, y, z)
	case "minecraft:underwater_magma":
		r.placeUnderwaterMagma(chunk, random, feature.config, x, y, z)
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
		r.placeDelta(chunk, random, feature.config, x, y, z)
	case "minecraft:twisting_vines":
		r.placeTwistingVines(chunk, random, feature.config, x, y, z)
	case "minecraft:weeping_vines":
		r.placeWeepingVines(chunk, random, x, y, z)
	case "minecraft:chorus_plant":
		r.placeChorusPlant(chunk, random, x, y, z)
	case "minecraft:end_island":
		r.placeEndIsland(chunk, random, x, y, z)
	case "minecraft:end_platform":
		r.placeEndPlatform(chunk, x, y, z)
	case "minecraft:end_spike":
		r.placeEndSpike(chunk, feature.config, x, y, z)
	case "minecraft:end_gateway":
		r.placeEndGateway(chunk, random, feature.config, x, y, z)
	case "minecraft:iceberg":
		r.placeIceberg(chunk, random, feature.config, x, y, z)
	case "minecraft:monster_room":
		r.placeMonsterRoom(chunk, random, x, y, z)
	case "minecraft:large_dripstone":
		r.placeLargeDripstone(chunk, random, feature.config, x, y, z)
	case "minecraft:dripstone_cluster":
		r.placeDripstoneCluster(chunk, random, feature.config, x, y, z)
	case "minecraft:pointed_dripstone":
		r.placePointedDripstone(chunk, random, feature.config, x, y, z)
	case "minecraft:sculk_patch":
		r.placeSculkPatch(chunk, random, feature.config, x, y, z)
	case "minecraft:root_system":
		r.placeRootSystem(chunk, random, feature.config, x, y, z)
	case "minecraft:huge_brown_mushroom", "minecraft:huge_red_mushroom":
		r.placeHugeMushroom(chunk, random, feature.kind, feature.config, x, y, z)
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

func featureReplaceable(block SurfaceBlock) bool {
	return block.IsAir() || block.HasFluid() || block.Name == "minecraft:short_grass" || block.Name == "minecraft:tall_grass" ||
		block.Name == "minecraft:fern" || block.Name == "minecraft:large_fern"
}

func (r *Router) placeSimpleRandomSelector(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	key := string(raw)
	refs, ok := r.features.simpleSelectorCache.Load(key)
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
		r.features.simpleSelectorCache.Store(key, parsed)
		refs = parsed
	}
	choices := refs.([]*featureRef)
	if len(choices) == 0 {
		return
	}
	ref := choices[random.nextIntBounded(len(choices))]
	r.applyFeatureRef(chunk, random, ref, x, y, z)
}

func (r *Router) placeRandomBooleanSelector(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	key := string(raw)
	refs, ok := r.features.booleanSelectorCache.Load(key)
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
		pair := [2]*featureRef{falseRef, trueRef}
		r.features.booleanSelectorCache.Store(key, pair)
		refs = pair
	}
	pair := refs.([2]*featureRef)
	ref := pair[0]
	if random.nextIntBounded(2) == 0 {
		ref = pair[1]
	}
	r.applyFeatureRef(chunk, random, ref, x, y, z)
}

// placeVines 对应 VinesFeature：在空气方块上按方向随机选择一个可附着面。
func (r *Router) placeVines(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if !chunk.InRange(x, y, z) || !chunk.BlockAt(x, y, z).IsAir() {
		return
	}
	directions := [][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
	shuffleDirections(random, directions)
	for _, dir := range directions {
		support := chunk.BlockAt(x+dir[0], y+dir[1], z+dir[2])
		if !vineSupport(support, dir) {
			continue
		}
		properties := map[string]string{}
		switch {
		case dir[1] == 1:
			properties["up"] = "true"
		case dir[1] == -1:
			properties["down"] = "true"
		case dir[0] == 1:
			properties["east"] = "true"
		case dir[0] == -1:
			properties["west"] = "true"
		case dir[2] == 1:
			properties["south"] = "true"
		default:
			properties["north"] = "true"
		}
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:vine", Properties: properties})
		return
	}
}

func vineSupport(block SurfaceBlock, dir [3]int) bool {
	if block.IsAir() || block.HasFluid() {
		return false
	}
	return block.Name != "minecraft:vine"
}

// placeGlowstoneBlob 对应 GlowstoneFeature：在顶部基岩/下界岩下方生成悬挂团。
func (r *Router) placeGlowstoneBlob(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if !chunk.InRange(x, y, z) || !chunk.BlockAt(x, y, z).IsAir() {
		return
	}
	below := chunk.BlockAt(x, y-1, z)
	if below.Name != "minecraft:netherrack" && below.Name != "minecraft:basalt" && below.Name != "minecraft:blackstone" {
		return
	}
	chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:glowstone"})
	for attempt := 0; attempt < 1500; attempt++ {
		px := x + random.nextIntBounded(17) - random.nextIntBounded(17)
		py := y - random.nextIntBounded(13)
		pz := z + random.nextIntBounded(17) - random.nextIntBounded(17)
		if !chunk.InRange(px, py, pz) || !chunk.BlockAt(px, py, pz).IsAir() {
			continue
		}
		neighbors := 0
		for _, d := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			if chunk.BlockAt(px+d[0], py+d[1], pz+d[2]).Name == "minecraft:glowstone" {
				neighbors++
			}
		}
		if neighbors == 1 {
			chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:glowstone"})
		}
	}
}

func (r *Router) placeNetherrackBlobs(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Radius json.RawMessage `json:"radius"`
		State  json.RawMessage `json:"state"`
		Target json.RawMessage `json:"target"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	radiusProvider, err := parseIntProvider(encoded.Radius)
	if err != nil {
		return
	}
	state, err := featureState(encoded.State)
	if err != nil {
		return
	}
	target, err := featureState(encoded.Target)
	if err != nil {
		return
	}
	// ReplaceBlobsFeature：先从特征位置向下找目标方块，再以找到的位置
	// 为中心替换一个 xRadius × yRadius × zRadius 的立方体。三个半径分别
	// 采样，不是球体，也没有 1/3 跳过。
	cursorY := y
	if cursorY < chunk.MinY+1 {
		cursorY = chunk.MinY + 1
	}
	if maxY := chunk.MinY + chunk.Height - 1; cursorY > maxY {
		cursorY = maxY
	}
	for cursorY > chunk.MinY+1 && chunk.BlockAt(x, cursorY, z).Name != target.Name {
		cursorY--
	}
	if chunk.BlockAt(x, cursorY, z).Name != target.Name {
		return
	}
	radiusX := radiusProvider.sample(random)
	radiusY := radiusProvider.sample(random)
	radiusZ := radiusProvider.sample(random)
	for px := x - radiusX; px <= x+radiusX; px++ {
		for py := cursorY - radiusY; py <= cursorY+radiusY; py++ {
			for pz := z - radiusZ; pz <= z+radiusZ; pz++ {
				if !chunk.InRange(px, py, pz) || chunk.BlockAt(px, py, pz).Name != target.Name {
					continue
				}
				chunk.SetBlock(px, py, pz, state)
			}
		}
	}
}

func (r *Router) placeBasaltColumns(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Reach  json.RawMessage `json:"reach"`
		Height json.RawMessage `json:"height"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	reach, err := parseIntProvider(encoded.Reach)
	if err != nil {
		return
	}
	height, err := parseIntProvider(encoded.Height)
	if err != nil {
		return
	}
	columnHeight := height.sample(random)
	if columnHeight <= 0 {
		return
	}
	radius := reach.sample(random)
	if radius < 0 {
		radius = 0
	}
	// 原版围绕源点做若干列；这里生成一个近似圆柱，并保留顶部高度随机。
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			px, pz := x+dx, z+dz
			top := y
			for top+1 < chunk.MinY+chunk.Height && chunk.BlockAt(px, top+1, pz).Name == "minecraft:basalt" {
				top++
			}
			for h := 0; h < columnHeight; h++ {
				if !chunk.InRange(px, top+h, pz) {
					break
				}
				current := chunk.BlockAt(px, top+h, pz)
				if !current.IsAir() && current.Name != "minecraft:basalt" && current.Name != "minecraft:lava" {
					break
				}
				chunk.SetBlock(px, top+h, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
			}
		}
	}
}

func (r *Router) placeBasaltPillar(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	if !chunk.InRange(x, y, z) || !chunk.BlockAt(x, y, z).IsAir() {
		return
	}
	top := y
	for top < chunk.MinY+chunk.Height && chunk.BlockAt(x, top, z).IsAir() {
		top++
	}
	if top >= chunk.MinY+chunk.Height {
		return
	}
	for cursor := y; cursor < top; cursor++ {
		chunk.SetBlock(x, cursor, z, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
	}
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			if dx*dx+dz*dz > 9 || random.nextIntBounded(10) >= 10-dx*dx-dz*dz {
				continue
			}
			px, pz := x+dx, z+dz
			py := top - 1
			for py >= y && chunk.BlockAt(px, py, pz).IsAir() {
				py--
			}
			for h := 0; h < 3 && chunk.InRange(px, py+h, pz); h++ {
				chunk.SetBlock(px, py+h, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
			}
		}
	}
}

func (r *Router) placeBlockColumn(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Allowed   json.RawMessage `json:"allowed_placement"`
		Direction string          `json:"direction"`
		Layers    []struct {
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
	heights := make([]int, len(encoded.Layers))
	states := make([]stateProvider, len(encoded.Layers))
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
	if total <= 0 || !chunk.InRange(x, y, z) {
		return
	}
	cursor := featurePosition{x: x, y: y, z: z}
	limit := total
	for step := 0; step < total; step++ {
		next := featurePosition{x: cursor.x + direction[0], y: cursor.y + direction[1], z: cursor.z + direction[2]}
		if !chunk.InRange(next.x, next.y, next.z) || !r.blockPredicateMatches(chunk, allowed, next.x, next.y, next.z) {
			limit = step
			break
		}
		cursor = next
	}
	placeX, placeY, placeZ := x, y, z
	for i, count := range heights {
		remaining := count
		if limit < remaining {
			remaining = limit
		}
		for j := 0; j < remaining; j++ {
			if !chunk.InRange(placeX, placeY, placeZ) {
				return
			}
			chunk.SetBlock(placeX, placeY, placeZ, states[i].sample(random))
			placeX += direction[0]
			placeY += direction[1]
			placeZ += direction[2]
		}
		limit -= remaining
		if limit <= 0 {
			break
		}
	}
}

func (r *Router) placeHugeFungus(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Stem      json.RawMessage `json:"stem_state"`
		Hat       json.RawMessage `json:"hat_state"`
		Decor     json.RawMessage `json:"decor_state"`
		Planted   bool            `json:"planted"`
		ValidBase json.RawMessage `json:"valid_base_block"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	stem, err := featureState(encoded.Stem)
	if err != nil {
		return
	}
	hat, err := featureState(encoded.Hat)
	if err != nil {
		return
	}
	decor, err := featureState(encoded.Decor)
	if err != nil {
		return
	}
	base := chunk.BlockAt(x, y-1, z)
	if encoded.ValidBase != nil {
		valid, err := featureState(encoded.ValidBase)
		if err == nil && base.Name != valid.Name {
			return
		}
	}
	height := 4 + random.nextIntBounded(10)
	if random.nextIntBounded(12) == 0 {
		height *= 2
	}
	if y+height+1 >= chunk.MinY+chunk.Height {
		return
	}
	thick := !encoded.Planted && random.nextFloat() < 0.06
	for h := 0; h < height; h++ {
		for dx := 0; dx <= 0; dx++ {
			for dz := 0; dz <= 0; dz++ {
				chunk.SetBlock(x+dx, y+h, z+dz, stem)
			}
		}
	}
	// 树冠：顶部若干层，厚度与半径随高度增加。
	top := y + height
	radius := 1
	for layer := 0; layer < 3; layer++ {
		r := radius + layer/2
		if thick && layer == 0 {
			r++
		}
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				if dx*dx+dz*dz > r*r+1 {
					continue
				}
				if random.nextFloat() < 0.9 {
					chunk.SetBlock(x+dx, top+layer, z+dz, hat)
				}
			}
		}
	}
	if random.nextFloat() < 0.3 {
		chunk.SetBlock(x, top, z, decor)
	}
}

func (r *Router) placeNetherForestVegetation(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		SpreadWidth  int             `json:"spread_width"`
		SpreadHeight int             `json:"spread_height"`
		Provider     json.RawMessage `json:"state_provider"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	provider, err := parseStateProvider(encoded.Provider)
	if err != nil {
		return
	}
	for attempt := 0; attempt < encoded.SpreadWidth*encoded.SpreadHeight; attempt++ {
		px := x + random.nextIntBounded(encoded.SpreadWidth*2+1) - encoded.SpreadWidth
		py := y + random.nextIntBounded(encoded.SpreadHeight*2+1) - encoded.SpreadHeight
		pz := z + random.nextIntBounded(encoded.SpreadWidth*2+1) - encoded.SpreadWidth
		if !chunk.InRange(px, py, pz) || !chunk.BlockAt(px, py, pz).IsAir() {
			continue
		}
		below := chunk.BlockAt(px, py-1, pz)
		if below.Name != "minecraft:crimson_nylium" && below.Name != "minecraft:warped_nylium" {
			continue
		}
		chunk.SetBlock(px, py, pz, provider.sample(random))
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
		if !chunk.BlockAt(px, py, pz).IsWater() {
			continue
		}
		chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:sea_pickle", Properties: map[string]string{"pickles": fmt.Sprintf("%d", random.nextIntBounded(4)+1), "waterlogged": "true"}})
	}
}

func (r *Router) placeUnderwaterMagma(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		SearchRange     int     `json:"floor_search_range"`
		Probability     float32 `json:"placement_probability_per_valid_position"`
		PlacementRadius int     `json:"placement_radius_around_floor"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	centerY := y
	for dy := 0; dy <= encoded.SearchRange; dy++ {
		if chunk.BlockAt(x, y-dy, z).IsAir() {
			centerY = y - dy
			break
		}
	}
	radius := encoded.PlacementRadius
	if radius < 0 {
		radius = 0
	}
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius || random.nextFloat() >= encoded.Probability {
				continue
			}
			px, pz := x+dx, z+dz
			py := centerY
			// 从水面/起点向下穿过水体，岩浆块替换最底层水方块。
			for py >= chunk.MinY && chunk.BlockAt(px, py, pz).IsWater() {
				py--
			}
			if py+1 > centerY || py+1 < chunk.MinY || !chunk.BlockAt(px, py+1, pz).IsWater() {
				continue
			}
			chunk.SetBlock(px, py+1, pz, SurfaceBlock{Name: "minecraft:magma_block"})
		}
	}
}

func (r *Router) placeFreezeTopLayer(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	// 复刻 SnowAndFreezeFeature：只对 MOTION_BLOCKING 高度处的空气/水做
	// shouldSnow/shouldFreeze 判定，不能无条件把海水冻成冰。
	biomes, err := r.Biomes()
	if err != nil {
		return
	}
	system := &SurfaceSystem{seaLevel: r.setting.SeaLevel}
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
			context := &surfaceContext{
				system: system, biomeName: biomeName, climate: climate,
				blockX: px, blockY: top, blockZ: pz,
			}
			coldEnough := context.heightAdjustedTemperature() < 0.15
			if coldEnough && below.Name == "minecraft:water" &&
				below.Properties["level"] == "0" && above.IsAir() {
				chunk.SetBlock(px, top, pz, SurfaceBlock{Name: "minecraft:ice"})
			}
			if coldEnough && climate.hasPrecipitation && above.IsAir() &&
				below.Name != "minecraft:water" && isSolidBlock(below) {
				chunk.SetBlock(px, top+1, pz, SurfaceBlock{Name: "minecraft:snow"})
				if below.Name == "minecraft:grass_block" || below.Name == "minecraft:podzol" ||
					below.Name == "minecraft:mycelium" {
					properties := map[string]string{}
					for key, value := range below.Properties {
						properties[key] = value
					}
					properties["snowy"] = "true"
					chunk.SetBlock(px, top, pz, SurfaceBlock{Name: below.Name, Properties: properties})
				}
			}
		}
	}
	_ = random
	_ = x
	_ = y
	_ = z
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
	var encoded struct {
		Contents json.RawMessage `json:"contents"`
		Rim      json.RawMessage `json:"rim"`
		Size     json.RawMessage `json:"size"`
		RimSize  json.RawMessage `json:"rim_size"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	contents, err := featureState(encoded.Contents)
	if err != nil {
		return
	}
	rim, err := featureState(encoded.Rim)
	if err != nil {
		return
	}
	sizeProvider, err := parseIntProvider(encoded.Size)
	if err != nil {
		return
	}
	rimProvider, err := parseIntProvider(encoded.RimSize)
	if err != nil {
		return
	}
	// DeltaFeature.place：rim 启用概率 90%，rim 的两个尺寸与池子的两个
	// 尺寸各自独立采样。rim 任一侧为 0 时不写入任何方块。
	if random.nextDouble() >= 0.9 {
		return
	}
	rimX := rimProvider.sample(random)
	rimZ := rimProvider.sample(random)
	if rimX == 0 || rimZ == 0 {
		return
	}
	sizeX := sizeProvider.sample(random)
	sizeZ := sizeProvider.sample(random)
	for dx := -sizeX; dx <= sizeX; dx++ {
		for dz := -sizeZ; dz <= sizeZ; dz++ {
			px, pz := x+dx, z+dz
			if !deltaCanPlace(chunk, px, y, pz, contents.Name) {
				continue
			}
			chunk.SetBlock(px, y, pz, rim)
			if deltaCanPlace(chunk, px, y-rimX, pz, contents.Name) {
				chunk.SetBlock(px, y-rimX, pz, contents)
			}
		}
	}
}

// deltaCanPlace 等价 DeltaFeature.canPlace：当前位置不是 contents，且不在
// 保护方块集合内；下方与四个水平邻居必须是实心，上方必须不是实心。
func deltaCanPlace(chunk *GeneratedChunk, x, y, z int, contents string) bool {
	if !chunk.InRange(x, y, z) {
		return false
	}
	state := chunk.BlockAt(x, y, z)
	if state.Name == contents {
		return false
	}
	switch state.Name {
	case "minecraft:bedrock", "minecraft:spawner", "minecraft:chest",
		"minecraft:nether_bricks", "minecraft:nether_brick_fence",
		"minecraft:nether_brick_stairs", "minecraft:nether_wart":
		return false
	}
	solid := func(bx, by, bz int) bool {
		if by < chunk.MinY || by >= chunk.MinY+chunk.Height {
			return false
		}
		block := chunk.BlockAt(bx, by, bz)
		return !block.IsAir() && !block.HasFluid()
	}
	if solid(x, y+1, z) {
		return false
	}
	if !solid(x, y-1, z) {
		return false
	}
	return solid(x+1, y, z) && solid(x-1, y, z) && solid(x, y, z+1) && solid(x, y, z-1)
}
