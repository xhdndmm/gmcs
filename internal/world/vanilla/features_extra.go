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

func (r *Router) placeExtra(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, feature extraFeature, x, y, z int) {
	switch feature.kind {
	case "minecraft:simple_random_selector":
		r.placeSimpleRandomSelector(chunk, world, random, feature.config, x, y, z)
	case "minecraft:random_boolean_selector":
		r.placeRandomBooleanSelector(chunk, world, random, feature.config, x, y, z)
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
		r.placeUnderwaterMagmaInWorld(world, chunk, random, feature.config, x, y, z)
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
		r.placeMonsterRoomInWorld(chunk, world, random, x, y, z)
	case "minecraft:large_dripstone":
		r.placeLargeDripstoneInWorld(world, chunk, random, feature.config, x, y, z)
	case "minecraft:dripstone_cluster":
		r.placeDripstoneClusterInWorld(world, chunk, random, feature.config, x, y, z)
	case "minecraft:pointed_dripstone":
		r.placePointedDripstoneInWorld(world, chunk, random, feature.config, x, y, z)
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

func (r *Router) placeSimpleRandomSelector(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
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
	r.applyFeatureRef(chunk, world, random, ref, x, y, z)
}

func (r *Router) placeRandomBooleanSelector(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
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
	r.applyFeatureRef(chunk, world, random, ref, x, y, z)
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
	// ReplaceBlobsFeature：从特征位置下方一格开始向下找目标方块，再以找到的
	// 位置为中心替换一个曼哈顿球（BlockPos.betweenClosed(center, rx,ry,rz)
	// 生成按 |dx|+|dy|+|dz| 分层的八面体，循环在距离超过 max(rx,ry,rz)
	// 时终止）。不是立方体；三个半径分别采样。
	cursorY := y - 1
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
	maxRadius := maxInt(radiusX, maxInt(radiusY, radiusZ))
	if maxRadius < 0 {
		return
	}
	for px := x - radiusX; px <= x+radiusX; px++ {
		for py := cursorY - radiusY; py <= cursorY+radiusY; py++ {
			for pz := z - radiusZ; pz <= z+radiusZ; pz++ {
				if absInt(px-x)+absInt(py-cursorY)+absInt(pz-z) > maxRadius {
					continue
				}
				if !chunk.InRange(px, py, pz) || chunk.BlockAt(px, py, pz).Name != target.Name {
					continue
				}
				chunk.SetBlock(px, py, pz, state)
			}
		}
	}
}

// placeBasaltColumns 复刻 1.21.11 BasaltColumnsFeature：
//
//	reach = config.reach.sample
//	clustered = nextFloat < 0.9
//	radius = min(reach, clustered ? 5 : 8)
//	count  = clustered ? 50 : 15
//
// 在原点周围 y 固定的方盒内随机取 count 个位置，按曼哈顿距离衰减，
// 每个位置再采样高度生成一簇玄武岩柱；不是圆柱体。
func (r *Router) placeBasaltColumns(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	var encoded struct {
		Reach  json.RawMessage `json:"reach"`
		Height json.RawMessage `json:"height"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
	reachProvider, err := parseIntProvider(encoded.Reach)
	if err != nil {
		return
	}
	heightProvider, err := parseIntProvider(encoded.Height)
	if err != nil {
		return
	}
	if !basaltCanPlaceAt(chunk, r.setting.SeaLevel, x, y, z) {
		return
	}
	reach := reachProvider.sample(random)
	clustered := random.nextFloat() < 0.9
	radius := minInt(reach, 8)
	if clustered {
		radius = minInt(reach, 5)
	}
	count := 15
	if clustered {
		count = 50
	}
	if radius < 0 {
		radius = 0
	}
	if count <= 0 {
		return
	}
	span := radius*2 + 1
	for i := 0; i < count; i++ {
		px := x - radius + random.nextIntBounded(span)
		random.nextIntBounded(1) // BlockPos.randomBetweenClosed 也消费 y
		pz := z - radius + random.nextIntBounded(span)
		dist := absInt(px-x) + absInt(pz-z)
		remaining := reach - dist
		if remaining < 0 {
			continue
		}
		columnHeight := heightProvider.sample(random)
		r.placeBasaltColumn(chunk, random, r.setting.SeaLevel, px, y, pz, remaining, columnHeight)
	}
}

// basaltCannotPlaceOn 对应 BasaltColumnsFeature.CANNOT_PLACE_ON。
var basaltCannotPlaceOn = map[string]bool{
	"minecraft:lava": true, "minecraft:bedrock": true, "minecraft:magma_block": true,
	"minecraft:soul_sand": true, "minecraft:nether_bricks": true,
	"minecraft:nether_brick_fence": true, "minecraft:nether_brick_stairs": true,
	"minecraft:nether_wart": true, "minecraft:chest": true, "minecraft:spawner": true,
}

func basaltCanPlaceAt(chunk *GeneratedChunk, seaLevel, x, y, z int) bool {
	if !chunk.InRange(x, y, z) {
		return false
	}
	state := chunk.BlockAt(x, y, z)
	return state.IsAir() || (state.Name == "minecraft:basalt" && y <= seaLevel)
}

func basaltFindSurface(chunk *GeneratedChunk, seaLevel, x, y, z, distance int) (int, bool) {
	for y > chunk.MinY+1 && distance > 0 {
		distance--
		if basaltCanPlaceAt(chunk, seaLevel, x, y, z) {
			return y, true
		}
		y--
	}
	return 0, false
}

func basaltFindAir(chunk *GeneratedChunk, x, y, z, distance int) (int, bool) {
	for y <= chunk.MinY+chunk.Height-1 && distance > 0 {
		distance--
		if !chunk.InRange(x, y, z) {
			return 0, false
		}
		state := chunk.BlockAt(x, y, z)
		if basaltCannotPlaceOn[state.Name] {
			return 0, false
		}
		if state.IsAir() {
			return y, true
		}
		y++
	}
	return 0, false
}

func (r *Router) placeBasaltColumn(chunk *GeneratedChunk, random *legacyRandom, seaLevel, x, y, z, reach, height int) bool {
	placed := false
	for px := x - height; px <= x+height; px++ {
		for pz := z - height; pz <= z+height; pz++ {
			dist := absInt(px-x) + absInt(pz-z)
			startY, ok := 0, false
			if basaltCanPlaceAt(chunk, seaLevel, px, y, pz) {
				startY, ok = basaltFindSurface(chunk, seaLevel, px, y, pz, dist)
			} else {
				startY, ok = basaltFindAir(chunk, px, y, pz, dist)
			}
			if !ok {
				continue
			}
			column := reach - dist/2
			cursor := startY
			for ; column >= 0; column-- {
				if !chunk.InRange(px, cursor, pz) {
					break
				}
				if basaltCanPlaceAt(chunk, seaLevel, px, cursor, pz) {
					chunk.SetBlock(px, cursor, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
					cursor++
					placed = true
					continue
				}
				if chunk.BlockAt(px, cursor, pz).Name != "minecraft:basalt" {
					break
				}
				cursor++
			}
		}
	}
	return placed
}

func (r *Router) placeBasaltPillar(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	// BasaltPillarFeature.place：原点必须是空气且下方不是空气；向上填柱，
	// 每一层对四个水平方向各消费一次 nextInt(10)（为 0 时放侧枝），
	// 遇到非空气后下移一层再对四个方向各消费一次 nextBoolean。
	if !chunk.InRange(x, y, z) || !chunk.BlockAt(x, y, z).IsAir() ||
		chunk.BlockAt(x, y-1, z).IsAir() {
		return
	}
	maxY := chunk.MinY + chunk.Height - 1
	cursor := y
	for cursor <= maxY && chunk.BlockAt(x, cursor, z).IsAir() {
		chunk.SetBlock(x, cursor, z, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
		for _, dir := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
			if random.nextIntBounded(10) != 0 {
				continue
			}
			px, py, pz := x+dir[0], cursor, z+dir[2]
			if chunk.InRange(px, py, pz) {
				chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
			}
		}
		cursor++
	}
	if cursor > y {
		cursor--
	}
	for _, dir := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
		if random.nextBoolean() {
			px, pz := x+dir[0], z+dir[2]
			if chunk.InRange(px, cursor, pz) {
				chunk.SetBlock(px, cursor, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
			}
		}
	}
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			if random.nextIntBounded(10) >= 10-absInt(dx)*absInt(dz) {
				continue
			}
			px, pz := x+dx, z+dz
			py := y
			for step := 0; step < 3 && py > chunk.MinY && chunk.BlockAt(px, py-1, pz).IsAir(); step++ {
				py--
			}
			if chunk.BlockAt(px, py-1, pz).IsAir() {
				continue
			}
			if chunk.InRange(px, py, pz) {
				chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}})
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
	r.placeUnderwaterMagmaWithView(chunk, random, raw, x, y, z)
}

func (r *Router) placeUnderwaterMagmaInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if world == nil {
		r.placeUnderwaterMagma(chunk, random, raw, x, y, z)
		return
	}
	r.placeUnderwaterMagmaWithView(world, random, raw, x, y, z)
}

func (r *Router) placeUnderwaterMagmaWithView(view dripstoneBlockAccess, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	// 复刻 1.21.11 UnderwaterMagmaFeature（ezl）：先按 Column.scan 沿水柱
	// 找到水下固体地板，然后以地板为中心遍历 3D 立方体；每个位置无条件
	// 消耗一次 nextFloat 与 placement_probability 比较，再判断是否被
	// 上方完整面和四个水平完整面包围（非空气/水），满足则替换为岩浆块。
	var encoded struct {
		SearchRange int     `json:"floor_search_range"`
		Probability float32 `json:"placement_probability_per_valid_position"`
		Radius      int     `json:"placement_radius_around_floor"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return
	}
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
				for _, dir := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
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
			if coldEnough && freezeWaterSource(below) && above.IsAir() {
				chunk.SetBlock(px, top, pz, SurfaceBlock{Name: "minecraft:ice"})
			}
			if coldEnough && climate.hasPrecipitation && above.IsAir() &&
				below.Name != "minecraft:water" && isSolidBlock(below) {
				// Blocks.SNOW.defaultBlockState() 的 layers 默认为 1；显式写出
				// 属性，避免无属性状态在下游序列化时被当成 0 层。
				chunk.SetBlock(px, top+1, pz, SurfaceBlock{Name: "minecraft:snow", Properties: map[string]string{"layers": "1"}})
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
	// DeltaFeature.place：只有 nextDouble < 0.9 时才采样并放置 rim；
	// rim 的两个半径有一个为 0 则整次不写。size 两个方向独立采样。
	rimX, rimZ, hasRim := 0, 0, random.nextDouble() < 0.9
	if hasRim {
		rimX = rimProvider.sample(random)
		rimZ = rimProvider.sample(random)
		hasRim = rimX != 0 && rimZ != 0
	}
	sizeX := sizeProvider.sample(random)
	sizeZ := sizeProvider.sample(random)
	maxSize := maxInt(sizeX, sizeZ)
	if maxSize < 0 {
		return
	}
	for dx := -sizeX; dx <= sizeX; dx++ {
		for dz := -sizeZ; dz <= sizeZ; dz++ {
			// BlockPos.betweenClosed(pos, sizeX, 0, sizeZ) 是八面体，
			// 循环在 distManhattan > max(sizeX,sizeZ) 时终止。
			if absInt(dx)+absInt(dz) > maxSize {
				continue
			}
			px, pz := x+dx, z+dz
			if !chunk.InRange(px, y, pz) || !deltaCanPlace(chunk, px, y, pz, contents.Name) {
				continue
			}
			if hasRim {
				chunk.SetBlock(px, y, pz, rim)
			}
			// 原版 rim 的偏移是水平 x/z 正值，不是向下的 y 偏移。
			cx, cz := px+rimX, pz+rimZ
			if !chunk.InRange(cx, y, cz) || !deltaCanPlace(chunk, cx, y, cz, contents.Name) {
				continue
			}
			chunk.SetBlock(cx, y, cz, contents)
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
	// DeltaFeature.CANNOT_PLACE_ON。
	switch state.Name {
	case "minecraft:lava", "minecraft:bedrock", "minecraft:magma_block",
		"minecraft:soul_sand", "minecraft:nether_bricks", "minecraft:nether_brick_fence",
		"minecraft:nether_brick_stairs", "minecraft:nether_wart",
		"minecraft:chest", "minecraft:spawner":
		return false
	}
	neighborAir := func(nx, ny, nz int) bool {
		if !chunk.InRange(nx, ny, nz) {
			return true
		}
		return chunk.BlockAt(nx, ny, nz).IsAir()
	}
	// 上方必须是空气；下方与四个水平邻居必须不是空气（水/岩浆也算非空气）。
	if !neighborAir(x, y+1, z) {
		return false
	}
	if neighborAir(x, y-1, z) ||
		neighborAir(x+1, y, z) || neighborAir(x-1, y, z) ||
		neighborAir(x, y, z+1) || neighborAir(x, y, z-1) {
		return false
	}
	return true
}
