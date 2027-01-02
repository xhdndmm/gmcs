//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strconv"
	"sync"

	"gmcs/internal/registry"
)

// 本文件按 1.21.11 官方实现逐条对齐下界地物：玄武岩三角洲的 delta /
// basalt_columns / netherrack_replace_blobs，灵魂沙峡谷的 basalt_pillar，
// 下界森林的 huge_fungus / nether_forest_vegetation / twisting_vines /
// weeping_vines，以及所有下界群系共用的 glowstone_blob。
// 这些地物都会通过 featureWorld 在 3×3 邻域读写方块，而不是只修改中心区块。

func nfBlockAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) SurfaceBlock {
	if world != nil {
		return world.BlockAt(x, y, z)
	}
	return chunk.BlockAt(x, y, z)
}

func nfSetBlock(chunk *GeneratedChunk, world *featureWorld, x, y, z int, block SurfaceBlock) {
	if world != nil {
		world.SetBlock(x, y, z, block)
		return
	}
	chunk.SetBlock(x, y, z, block)
}

func nfInRange(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	if world != nil {
		return world.InRange(x, y, z)
	}
	return chunk.InRange(x, y, z)
}

func nfBlockIDAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) uint16 {
	if world != nil {
		return world.BlockIDAt(x, y, z)
	}
	return chunk.BlockIDAt(x, y, z)
}

type r2203NFIDTable struct {
	air           uint16
	caveAir       uint16
	voidAir       uint16
	lava          uint16
	netherrack    uint16
	basalt        uint16
	basaltAxisY   uint16
	blackstone    uint16
	glowstone     uint16
	netherWart    uint16
	warpedWart    uint16
	crimsonNylium uint16
	warpedNylium  uint16
	soulSoil      uint16
	twistPlant    uint16
	weepPlant     uint16
	twistAge      [26]uint16
	weepAge       [26]uint16
}

var r2203NFIDs = sync.OnceValue(func() *r2203NFIDTable {
	t := &r2203NFIDTable{
		air:           internBlock(nfAirBlock),
		caveAir:       internBlock(SurfaceBlock{Name: "minecraft:cave_air"}),
		voidAir:       internBlock(SurfaceBlock{Name: "minecraft:void_air"}),
		lava:          internBlock(SurfaceBlock{Name: "minecraft:lava"}),
		netherrack:    internBlock(SurfaceBlock{Name: "minecraft:netherrack"}),
		basalt:        internBlock(SurfaceBlock{Name: "minecraft:basalt"}),
		basaltAxisY:   internBlock(basaltAxisYBlock),
		blackstone:    internBlock(SurfaceBlock{Name: "minecraft:blackstone"}),
		glowstone:     internBlock(nfGlowstoneBlock),
		netherWart:    internBlock(nfNetherWartBlock),
		warpedWart:    internBlock(SurfaceBlock{Name: "minecraft:warped_wart_block"}),
		crimsonNylium: internBlock(SurfaceBlock{Name: "minecraft:crimson_nylium"}),
		warpedNylium:  internBlock(SurfaceBlock{Name: "minecraft:warped_nylium"}),
		soulSoil:      internBlock(SurfaceBlock{Name: "minecraft:soul_soil"}),
		twistPlant:    internBlock(nfTwistingVinesPlantBlock),
		weepPlant:     internBlock(nfWeepingVinesPlantBlock),
	}
	for age := 0; age < len(nfTwistingVinesAge); age++ {
		t.twistAge[age] = internBlock(nfTwistingVinesAge[age])
		t.weepAge[age] = internBlock(nfWeepingVinesAge[age])
	}
	return t
})

func nfIsAirID(id uint16, ids *r2203NFIDTable) bool {
	return id == ids.air || id == ids.caveAir || id == ids.voidAir
}

func nfIsNameID(id, wantID uint16, wantName string, ids *r2203NFIDTable) bool {
	if id == wantID {
		return true
	}
	if id == ids.air || id == ids.caveAir || id == ids.voidAir {
		return false
	}
	return SurfaceBlockByID(id).Name == wantName
}

var (
	nfReplaceableMu           sync.RWMutex
	nfReplaceableCache        = make(map[string]bool)
	nfDirtTagMu               sync.RWMutex
	nfDirtTagCache            = make(map[string]bool)
	nfGlowstoneBlock          = SurfaceBlock{Name: "minecraft:glowstone"}
	nfAirBlock                = SurfaceBlock{Name: "minecraft:air"}
	nfNetherWartBlock         = SurfaceBlock{Name: "minecraft:nether_wart_block"}
	nfTwistingVinesPlantBlock = SurfaceBlock{Name: "minecraft:twisting_vines_plant"}
	nfWeepingVinesPlantBlock  = SurfaceBlock{Name: "minecraft:weeping_vines_plant"}
	nfTwistingVinesAge        [26]SurfaceBlock
	nfWeepingVinesAge         [26]SurfaceBlock
	nfHorizDirs               = [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

	r1604NFIDsOnce              sync.Once
	r1604NFGlowstoneID          uint16
	r1604NFNetherWartID         uint16
	r1604NFTwistingVinesPlantID uint16
	r1604NFWeepingVinesPlantID  uint16
	r1604NFBasaltAxisYID        uint16
	r1604NFTwistingVinesAgeID   [26]uint16
	r1604NFWeepingVinesAgeID    [26]uint16
)

func init() {
	for age := 0; age < len(nfTwistingVinesAge); age++ {
		s := strconv.Itoa(age)
		nfTwistingVinesAge[age] = SurfaceBlock{Name: "minecraft:twisting_vines", Properties: map[string]string{"age": s}}
		nfWeepingVinesAge[age] = SurfaceBlock{Name: "minecraft:weeping_vines", Properties: map[string]string{"age": s}}
	}
}

func r1604EnsureNFBlockIDs() {
	r1604NFIDsOnce.Do(func() {
		ids := r2203NFIDs()
		r1604NFGlowstoneID = ids.glowstone
		r1604NFNetherWartID = ids.netherWart
		r1604NFTwistingVinesPlantID = ids.twistPlant
		r1604NFWeepingVinesPlantID = ids.weepPlant
		r1604NFBasaltAxisYID = ids.basaltAxisY
		r1604NFTwistingVinesAgeID = ids.twistAge
		r1604NFWeepingVinesAgeID = ids.weepAge
	})
}

func r1604NFSetBlockID(chunk *GeneratedChunk, world *featureWorld, x, y, z int, id uint16) {
	if world != nil {
		world.SetBlockID(x, y, z, id)
		return
	}
	chunk.SetBlockID(x, y, z, id)
}

func nfReplaceableState(block SurfaceBlock) bool {
	if block.IsAir() {
		return true
	}
	switch block.Name {
	case "minecraft:netherrack", "minecraft:basalt", "minecraft:blackstone",
		"minecraft:soul_sand", "minecraft:soul_soil", "minecraft:nether_wart_block",
		"minecraft:warped_wart_block", "minecraft:crimson_nylium", "minecraft:warped_nylium",
		"minecraft:glowstone", "minecraft:bedrock", "minecraft:gravel",
		"minecraft:magma_block", "minecraft:nether_bricks", "minecraft:crimson_stem",
		"minecraft:warped_stem", "minecraft:shroomlight":
		return false
	}
	nfReplaceableMu.RLock()
	if v, ok := nfReplaceableCache[block.Name]; ok {
		nfReplaceableMu.RUnlock()
		return v
	}
	nfReplaceableMu.RUnlock()
	res := false
	if state, err := registry.BlockStateID(block.Name); err == nil {
		res = registry.BlockTagContains("minecraft:replaceable", state)
	}
	nfReplaceableMu.Lock()
	nfReplaceableCache[block.Name] = res
	nfReplaceableMu.Unlock()
	return res
}

var basaltAxisYBlock = SurfaceBlock{Name: "minecraft:basalt", Properties: map[string]string{"axis": "y"}}

type parsedNetherrackBlobsCfg struct {
	radiusProvider intProvider
	state          SurfaceBlock
	target         SurfaceBlock
	ok             bool
}

type parsedBasaltColumnsCfg struct {
	reachProvider  intProvider
	heightProvider intProvider
	ok             bool
}

type parsedDeltaCfg struct {
	contents     SurfaceBlock
	rim          SurfaceBlock
	sizeProvider intProvider
	rimProvider  intProvider
	ok           bool
}

var (
	netherrackBlobsCfgMu    sync.RWMutex
	netherrackBlobsCfgCache = make(map[string]parsedNetherrackBlobsCfg)

	basaltColumnsCfgMu    sync.RWMutex
	basaltColumnsCfgCache = make(map[string]parsedBasaltColumnsCfg)

	deltaCfgMu    sync.RWMutex
	deltaCfgCache = make(map[string]parsedDeltaCfg)
)

func getParsedNetherrackBlobsCfg(raw json.RawMessage) parsedNetherrackBlobsCfg {
	netherrackBlobsCfgMu.RLock()
	cfg, ok := netherrackBlobsCfgCache[string(raw)]
	netherrackBlobsCfgMu.RUnlock()
	if ok {
		return cfg
	}
	var encoded struct {
		Radius json.RawMessage `json:"radius"`
		State  json.RawMessage `json:"state"`
		Target json.RawMessage `json:"target"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		if rp, err := parseIntProvider(encoded.Radius); err == nil {
			if st, err := featureState(encoded.State); err == nil {
				if tg, err := featureState(encoded.Target); err == nil {
					cfg = parsedNetherrackBlobsCfg{radiusProvider: rp, state: st, target: tg, ok: true}
				}
			}
		}
	}
	netherrackBlobsCfgMu.Lock()
	netherrackBlobsCfgCache[string(raw)] = cfg
	netherrackBlobsCfgMu.Unlock()
	return cfg
}

func getParsedBasaltColumnsCfg(raw json.RawMessage) parsedBasaltColumnsCfg {
	basaltColumnsCfgMu.RLock()
	cfg, ok := basaltColumnsCfgCache[string(raw)]
	basaltColumnsCfgMu.RUnlock()
	if ok {
		return cfg
	}
	var encoded struct {
		Reach  json.RawMessage `json:"reach"`
		Height json.RawMessage `json:"height"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		if rp, err := parseIntProvider(encoded.Reach); err == nil {
			if hp, err := parseIntProvider(encoded.Height); err == nil {
				cfg = parsedBasaltColumnsCfg{reachProvider: rp, heightProvider: hp, ok: true}
			}
		}
	}
	basaltColumnsCfgMu.Lock()
	basaltColumnsCfgCache[string(raw)] = cfg
	basaltColumnsCfgMu.Unlock()
	return cfg
}

func getParsedDeltaCfg(raw json.RawMessage) parsedDeltaCfg {
	deltaCfgMu.RLock()
	cfg, ok := deltaCfgCache[string(raw)]
	deltaCfgMu.RUnlock()
	if ok {
		return cfg
	}
	var encoded struct {
		Contents json.RawMessage `json:"contents"`
		Rim      json.RawMessage `json:"rim"`
		Size     json.RawMessage `json:"size"`
		RimSize  json.RawMessage `json:"rim_size"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		if contents, err := featureState(encoded.Contents); err == nil {
			if rim, err := featureState(encoded.Rim); err == nil {
				if sp, err := parseIntProvider(encoded.Size); err == nil {
					if rp, err := parseIntProvider(encoded.RimSize); err == nil {
						cfg = parsedDeltaCfg{contents: contents, rim: rim, sizeProvider: sp, rimProvider: rp, ok: true}
					}
				}
			}
		}
	}
	deltaCfgMu.Lock()
	deltaCfgCache[string(raw)] = cfg
	deltaCfgMu.Unlock()
	return cfg
}

// placeNetherrackBlobsInWorld 复刻 ReplaceBlobsFeature（eyx）。
func (r *Router) placeNetherrackBlobsInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := getParsedNetherrackBlobsCfg(raw)
	if !cfg.ok {
		return
	}
	radiusProvider, state, target := cfg.radiusProvider, cfg.state, cfg.target
	minY := chunk.MinY
	maxY := chunk.MinY + chunk.Height - 1
	cursorY := y
	if cursorY < minY+1 {
		cursorY = minY + 1
	}
	if cursorY > maxY {
		cursorY = maxY
	}
	targetID := internBlock(target)
	ids := r2203NFIDs()
	centerY := 0
	found := false
	for cursorY > minY+1 {
		if nfIsNameID(nfBlockIDAt(chunk, world, x, cursorY, z), targetID, target.Name, ids) {
			centerY = cursorY
			found = true
			break
		}
		cursorY--
	}
	if !found {
		return
	}
	radiusX := radiusProvider.sample(random)
	radiusY := radiusProvider.sample(random)
	radiusZ := radiusProvider.sample(random)
	maxRadius := max(radiusX, max(radiusY, radiusZ))
	if maxRadius < 0 {
		return
	}
	stateID := internBlock(state)
	for py := centerY - radiusY; py <= centerY+radiusY; py++ {
		dy := absInt(py - centerY)
		if dy > maxRadius {
			continue
		}
		for pz := z - radiusZ; pz <= z+radiusZ; pz++ {
			dyz := dy + absInt(pz-z)
			if dyz > maxRadius {
				continue
			}
			for px := x - radiusX; px <= x+radiusX; px++ {
				if dyz+absInt(px-x) > maxRadius {
					continue
				}
				if !nfIsNameID(nfBlockIDAt(chunk, world, px, py, pz), targetID, target.Name, ids) {
					continue
				}
				r1604NFSetBlockID(chunk, world, px, py, pz, stateID)
			}
		}
	}
}

var glowstoneNeighborDirs = [6][3]int{
	{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0},
}

// placeGlowstoneBlobInWorld 复刻 GlowstoneFeature（eye）。
func (r *Router) placeGlowstoneBlobInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, x, y, z int) {
	ids := r2203NFIDs()
	if !nfInRange(chunk, world, x, y, z) || !nfIsAirID(nfBlockIDAt(chunk, world, x, y, z), ids) {
		return
	}
	// GlowstoneFeature：起点本身必须是空气、上方必须是下界岩/玄武岩/黑石，
	// 萤石团从天花板向下生长。
	aboveID := nfBlockIDAt(chunk, world, x, y+1, z)
	if !nfIsNameID(aboveID, ids.netherrack, "minecraft:netherrack", ids) &&
		!nfIsNameID(aboveID, ids.basalt, "minecraft:basalt", ids) &&
		!nfIsNameID(aboveID, ids.blackstone, "minecraft:blackstone", ids) {
		return
	}
	glowID := ids.glowstone
	r1604NFSetBlockID(chunk, world, x, y, z, glowID)
	for attempt := 0; attempt < 1500; attempt++ {
		px := x + random.nextIntBounded(8) - random.nextIntBounded(8)
		py := y - random.nextIntBounded(12)
		pz := z + random.nextIntBounded(8) - random.nextIntBounded(8)
		if !nfInRange(chunk, world, px, py, pz) || !nfIsAirID(nfBlockIDAt(chunk, world, px, py, pz), ids) {
			continue
		}
		neighbors := 0
		for _, d := range glowstoneNeighborDirs {
			if nfIsNameID(nfBlockIDAt(chunk, world, px+d[0], py+d[1], pz+d[2]), glowID, "minecraft:glowstone", ids) {
				neighbors++
				if neighbors > 1 {
					break
				}
			}
		}
		if neighbors != 1 {
			continue
		}
		r1604NFSetBlockID(chunk, world, px, py, pz, glowID)
	}
}

func basaltColumnCanPlaceAt(chunk *GeneratedChunk, world *featureWorld, seaLevel, x, y, z int) bool {
	state := nfBlockAt(chunk, world, x, y, z)
	return state.IsAir() || (state.Name == "minecraft:lava" && y <= seaLevel)
}

// basaltColumnCanPlaceWithSupport 对应 BasaltColumnsFeature 中带下方支撑
// 检查的重载：当前方块可放，且下方不是空气、也不在 CANNOT_PLACE_ON 中。
func basaltColumnCanPlaceWithSupport(chunk *GeneratedChunk, world *featureWorld, seaLevel, x, y, z int) bool {
	if !basaltColumnCanPlaceAt(chunk, world, seaLevel, x, y, z) {
		return false
	}
	below := nfBlockAt(chunk, world, x, y-1, z)
	return !below.IsAir() && !basaltCannotPlaceOn[below.Name]
}

func basaltColumnFindSurface(chunk *GeneratedChunk, world *featureWorld, seaLevel, x, y, z, distance int) (int, bool) {
	minY := chunk.MinY
	for y > minY+1 && distance > 0 {
		distance--
		if basaltColumnCanPlaceWithSupport(chunk, world, seaLevel, x, y, z) {
			return y, true
		}
		y--
	}
	return 0, false
}

func basaltColumnFindAir(chunk *GeneratedChunk, world *featureWorld, x, y, z, distance int) (int, bool) {
	maxY := chunk.MinY + chunk.Height - 1
	for y <= maxY && distance > 0 {
		distance--
		state := nfBlockAt(chunk, world, x, y, z)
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

func (r *Router) placeBasaltColumnInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, seaLevel, x, y, z, reach, height int) bool {
	r1604EnsureNFBlockIDs()
	basaltID := r1604NFBasaltAxisYID
	placed := false
	for pz := z - height; pz <= z+height; pz++ {
		for px := x - height; px <= x+height; px++ {
			dist := absInt(px-x) + absInt(pz-z)
			var startY int
			var ok bool
			if basaltColumnCanPlaceAt(chunk, world, seaLevel, px, y, pz) {
				startY, ok = basaltColumnFindSurface(chunk, world, seaLevel, px, y, pz, dist)
			} else {
				startY, ok = basaltColumnFindAir(chunk, world, px, y, pz, dist)
			}
			if !ok {
				continue
			}
			column := reach - dist/2
			cursor := startY
			for ; column >= 0; column-- {
				if !nfInRange(chunk, world, px, cursor, pz) {
					break
				}
				if basaltColumnCanPlaceAt(chunk, world, seaLevel, px, cursor, pz) {
					r1604NFSetBlockID(chunk, world, px, cursor, pz, basaltID)
					cursor++
					placed = true
					continue
				}
				if nfBlockAt(chunk, world, px, cursor, pz).Name != "minecraft:basalt" {
					break
				}
				cursor++
			}
		}
	}
	return placed
}

// placeBasaltColumnsInWorld 复刻 BasaltColumnsFeature（exa）。
func (r *Router) placeBasaltColumnsInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := getParsedBasaltColumnsCfg(raw)
	if !cfg.ok {
		return
	}
	reachProvider, heightProvider := cfg.reachProvider, cfg.heightProvider
	seaLevel := r.setting.SeaLevel
	if seaLevel == 0 {
		seaLevel = 32
	}
	originCursor := featurePosition{x: x, y: y, z: z}
	if !basaltColumnCanPlaceWithSupport(chunk, world, seaLevel, originCursor.x, originCursor.y, originCursor.z) {
		return
	}
	// ezv 的 JSON 字段命名与内部 getter 相反：
	// config.b()（方差控制半径/剩余高度）返回 JSON 的 height（1..10），
	// config.a()（每根柱体周围搜索半径）返回 JSON 的 reach（0..3）。
	heightValue := heightProvider.sample(random)
	clustered := random.nextFloat() < 0.9
	radius := min(heightValue, 8)
	if clustered {
		radius = min(heightValue, 5)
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
		random.nextIntBounded(1) // BlockPos.randomBetweenClosed 的 y 轴跨度恒为 1
		pz := z - radius + random.nextIntBounded(span)
		dist := absInt(px-x) + absInt(pz-z)
		remaining := heightValue - dist
		if remaining < 0 {
			continue
		}
		reachValue := reachProvider.sample(random)
		r.placeBasaltColumnInWorld(chunk, world, random, seaLevel, px, y, pz, remaining, reachValue)
	}
}

// placeBasaltPillarInWorld 复刻 BasaltPillarFeature（exb）。
func (r *Router) placeBasaltPillarInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, x, y, z int) {
	if !nfInRange(chunk, world, x, y, z) || !nfBlockAt(chunk, world, x, y, z).IsAir() {
		return
	}
	// BasaltPillarFeature 从天花板向下生长：起点上方必须不是空气。
	if nfBlockAt(chunk, world, x, y+1, z).IsAir() {
		return
	}
	r1604EnsureNFBlockIDs()
	basaltID := r1604NFBasaltAxisYID
	cursorY := y
	minY := chunk.MinY
	maxY := chunk.MinY + chunk.Height - 1
	// 四个侧枝标志：原版使用 && 短路，某方向失败后该方向的随机数不再消耗。
	var flags [4]bool
	for i := range flags {
		flags[i] = true
	}
	dirs := nfHorizDirs
	for nfBlockAt(chunk, world, x, cursorY, z).IsAir() {
		if cursorY < minY || cursorY > maxY {
			return
		}
		r1604NFSetBlockID(chunk, world, x, cursorY, z, basaltID)
		// 原版 b()：random.nextInt(10) != 0 时在侧面放一个玄武岩并返回 true。
		for i, dir := range dirs {
			if !flags[i] {
				continue
			}
			flags[i] = false
			if random.nextIntBounded(10) != 0 {
				r1604NFSetBlockID(chunk, world, x+dir[0], cursorY, z+dir[1], basaltID)
				flags[i] = true
			}
		}
		cursorY--
	}
	if cursorY < minY || cursorY > maxY {
		return
	}
	cursorY++
	for _, dir := range nfHorizDirs {
		if random.nextBoolean() {
			r1604NFSetBlockID(chunk, world, x+dir[0], cursorY, z+dir[1], basaltID)
		}
	}
	cursorY--
	for dx := -3; dx < 4; dx++ {
		for dz := -3; dz < 4; dz++ {
			if random.nextIntBounded(10) >= 10-absInt(dx)*absInt(dz) {
				continue
			}
			px, pz := x+dx, z+dz
			tx, ty, tz := px, cursorY, pz
			steps := 3
			for nfBlockAt(chunk, world, tx, ty-1, tz).IsAir() {
				ty--
				steps--
				if steps <= 0 {
					break
				}
			}
			if nfBlockAt(chunk, world, tx, ty-1, tz).IsAir() {
				continue
			}
			r1604NFSetBlockID(chunk, world, tx, ty, tz, basaltID)
		}
	}
}

// placeDeltaInWorld 复刻 DeltaFeature（exn）。
func (r *Router) placeDeltaInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := getParsedDeltaCfg(raw)
	if !cfg.ok {
		return
	}
	contents, rim, sizeProvider, rimProvider := cfg.contents, cfg.rim, cfg.sizeProvider, cfg.rimProvider
	hasRim := random.nextDouble() < 0.9
	rimX, rimZ := 0, 0
	if hasRim {
		rimX = rimProvider.sample(random)
		rimZ = rimProvider.sample(random)
		hasRim = rimX != 0 && rimZ != 0
	}
	sizeX := sizeProvider.sample(random)
	sizeZ := sizeProvider.sample(random)
	maxSize := max(sizeX, sizeZ)
	if maxSize < 0 {
		return
	}
	for dist := 0; dist <= maxSize; dist++ {
		maxX := min(sizeX, dist)
		for l := -maxX; l <= maxX; l++ {
			zoff := dist - absInt(l)
			if zoff > sizeZ {
				continue
			}
			px, pz := x+l, z+zoff
			if nfInRange(chunk, world, px, y, pz) && deltaCanPlaceInWorld(chunk, world, px, y, pz, contents.Name) {
				if hasRim {
					nfSetBlock(chunk, world, px, y, pz, rim)
				}
				cx, cz := px+rimX, pz+rimZ
				if nfInRange(chunk, world, cx, y, cz) && deltaCanPlaceInWorld(chunk, world, cx, y, cz, contents.Name) {
					nfSetBlock(chunk, world, cx, y, cz, contents)
				}
			}
			if zoff != 0 {
				px2, pz2 := x+l, z-zoff
				if nfInRange(chunk, world, px2, y, pz2) && deltaCanPlaceInWorld(chunk, world, px2, y, pz2, contents.Name) {
					if hasRim {
						nfSetBlock(chunk, world, px2, y, pz2, rim)
					}
					cx, cz := px2+rimX, pz2+rimZ
					if nfInRange(chunk, world, cx, y, cz) && deltaCanPlaceInWorld(chunk, world, cx, y, cz, contents.Name) {
						nfSetBlock(chunk, world, cx, y, cz, contents)
					}
				}
			}
		}
	}
}

func deltaCanPlaceInWorld(chunk *GeneratedChunk, world *featureWorld, x, y, z int, contents string) bool {
	if !nfInRange(chunk, world, x, y, z) {
		return false
	}
	state := nfBlockAt(chunk, world, x, y, z)
	if state.Name == contents {
		return false
	}
	// DeltaFeature.CANNOT_PLACE_ON：注意不包含岩浆块/灵魂沙（与
	// BasaltColumnsFeature 的列表不同）。
	switch state.Name {
	case "minecraft:bedrock", "minecraft:nether_bricks", "minecraft:nether_brick_fence",
		"minecraft:nether_brick_stairs", "minecraft:nether_wart",
		"minecraft:chest", "minecraft:spawner":
		return false
	}
	if !nfBlockAt(chunk, world, x, y+1, z).IsAir() {
		return false
	}
	if nfBlockAt(chunk, world, x, y-1, z).IsAir() ||
		nfBlockAt(chunk, world, x+1, y, z).IsAir() || nfBlockAt(chunk, world, x-1, y, z).IsAir() ||
		nfBlockAt(chunk, world, x, y, z+1).IsAir() || nfBlockAt(chunk, world, x, y, z-1).IsAir() {
		return false
	}
	return true
}

// netherPlantCanSurvive 对齐 RootsBlock / NetherSproutsBlock 的 mayPlaceOn：
// 下界菌类/菌索/菌胞可生于菌岩、灵魂土或 dirt 类方块。
func netherPlantCanSurvive(below SurfaceBlock) bool {
	switch below.Name {
	case "minecraft:crimson_nylium", "minecraft:warped_nylium", "minecraft:soul_soil":
		return true
	case "minecraft:air", "minecraft:cave_air", "minecraft:netherrack", "minecraft:basalt",
		"minecraft:blackstone", "minecraft:lava", "minecraft:gravel", "minecraft:soul_sand",
		"minecraft:bedrock":
		return false
	}
	nfDirtTagMu.RLock()
	if v, ok := nfDirtTagCache[below.Name]; ok {
		nfDirtTagMu.RUnlock()
		return v
	}
	nfDirtTagMu.RUnlock()
	res := false
	if state, err := registry.BlockStateID(below.Name); err == nil {
		res = registry.BlockTagContains("minecraft:dirt", state)
	}
	nfDirtTagMu.Lock()
	nfDirtTagCache[below.Name] = res
	nfDirtTagMu.Unlock()
	return res
}

type parsedNetherForestVegCfg struct {
	spreadWidth  int
	spreadHeight int
	provider     stateProvider
	ok           bool
}

type parsedTwistingVinesCfg struct {
	spreadWidth  int
	spreadHeight int
	maxHeight    int
	ok           bool
}

var (
	netherForestVegCfgMu    sync.RWMutex
	netherForestVegCfgCache = make(map[string]parsedNetherForestVegCfg)

	twistingVinesCfgMu    sync.RWMutex
	twistingVinesCfgCache = make(map[string]parsedTwistingVinesCfg)

	hugeFungusCfgMu    sync.RWMutex
	hugeFungusCfgCache = make(map[string]cachedHugeFungusCfg)
)

type cachedHugeFungusCfg struct {
	cfg hugeFungusConfiguration
	ok  bool
}

func getParsedNetherForestVegCfg(raw json.RawMessage) parsedNetherForestVegCfg {
	key := string(raw)
	netherForestVegCfgMu.RLock()
	cfg, ok := netherForestVegCfgCache[key]
	netherForestVegCfgMu.RUnlock()
	if ok {
		return cfg
	}
	var encoded struct {
		SpreadWidth  int             `json:"spread_width"`
		SpreadHeight int             `json:"spread_height"`
		Provider     json.RawMessage `json:"state_provider"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		if provider, err := parseStateProvider(encoded.Provider); err == nil {
			cfg = parsedNetherForestVegCfg{
				spreadWidth:  encoded.SpreadWidth,
				spreadHeight: encoded.SpreadHeight,
				provider:     provider,
				ok:           true,
			}
		}
	}
	netherForestVegCfgMu.Lock()
	netherForestVegCfgCache[key] = cfg
	netherForestVegCfgMu.Unlock()
	return cfg
}

func getParsedTwistingVinesCfg(raw json.RawMessage) parsedTwistingVinesCfg {
	key := string(raw)
	twistingVinesCfgMu.RLock()
	cfg, ok := twistingVinesCfgCache[key]
	twistingVinesCfgMu.RUnlock()
	if ok {
		return cfg
	}
	var encoded struct {
		SpreadWidth  int `json:"spread_width"`
		SpreadHeight int `json:"spread_height"`
		MaxHeight    int `json:"max_height"`
	}
	if json.Unmarshal(raw, &encoded) == nil {
		cfg = parsedTwistingVinesCfg{
			spreadWidth:  encoded.SpreadWidth,
			spreadHeight: encoded.SpreadHeight,
			maxHeight:    encoded.MaxHeight,
			ok:           true,
		}
	}
	twistingVinesCfgMu.Lock()
	twistingVinesCfgCache[key] = cfg
	twistingVinesCfgMu.Unlock()
	return cfg
}

func getParsedHugeFungusCfg(raw json.RawMessage) (hugeFungusConfiguration, bool) {
	key := string(raw)
	hugeFungusCfgMu.RLock()
	entry, ok := hugeFungusCfgCache[key]
	hugeFungusCfgMu.RUnlock()
	if ok {
		return entry.cfg, entry.ok
	}
	cfg, parsed := parseHugeFungusConfiguration(raw)
	hugeFungusCfgMu.Lock()
	hugeFungusCfgCache[key] = cachedHugeFungusCfg{cfg: cfg, ok: parsed}
	hugeFungusCfgMu.Unlock()
	return cfg, parsed
}

// placeNetherForestVegetationInWorld 复刻 NetherForestVegetationFeature（eyq）。
func (r *Router) placeNetherForestVegetationInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := getParsedNetherForestVegCfg(raw)
	if !cfg.ok {
		return
	}
	// NetherForestVegetationFeature 要求起点下方是 NYLIUM 标签方块
	// （crimson_nylium / warped_nylium）；灵魂土/dirt 只会用于单个目标
	// 方块的 canSurvive 检查，不能作为地物起点。
	baseName := nfBlockAt(chunk, world, x, y-1, z).Name
	if baseName != "minecraft:crimson_nylium" && baseName != "minecraft:warped_nylium" {
		return
	}
	minY := chunk.MinY
	maxY := chunk.MinY + chunk.Height - 1
	if y < minY+1 || y+1 > maxY {
		return
	}
	sw, sh, provider := cfg.spreadWidth, cfg.spreadHeight, cfg.provider
	// 官方循环上限是 spread_width * spread_width（不是 width * height）；
	// 每个位置先采样 state_provider，再检查目标为空气且 state.canSurvive。
	for attempt := 0; attempt < sw*sw; attempt++ {
		px := x + random.nextIntBounded(sw) - random.nextIntBounded(sw)
		py := y + random.nextIntBounded(sh) - random.nextIntBounded(sh)
		pz := z + random.nextIntBounded(sw) - random.nextIntBounded(sw)
		state := provider.sampleAt(random, px, py, pz)
		if !nfInRange(chunk, world, px, py, pz) || py <= minY {
			continue
		}
		if !nfBlockAt(chunk, world, px, py, pz).IsAir() {
			continue
		}
		if !netherPlantCanSurvive(nfBlockAt(chunk, world, px, py-1, pz)) {
			continue
		}
		nfSetBlock(chunk, world, px, py, pz, state)
	}
}

func (r *Router) placeTwistingVinesInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := getParsedTwistingVinesCfg(raw)
	if !cfg.ok {
		return
	}
	// 起点必须是空气且下方为下界岩/诡异菌岩/诡异疣块。
	originState := nfBlockAt(chunk, world, x, y, z)
	if !originState.IsAir() {
		return
	}
	below := nfBlockAt(chunk, world, x, y-1, z)
	if below.Name != "minecraft:netherrack" && below.Name != "minecraft:warped_nylium" &&
		below.Name != "minecraft:warped_wart_block" {
		return
	}
	spreadWidth := cfg.spreadWidth
	spreadHeight := cfg.spreadHeight
	minY := chunk.MinY
	maxY := chunk.MinY + chunk.Height - 1
	for attempt := 0; attempt < spreadWidth*spreadWidth; attempt++ {
		cx := x + random.nextIntBounded(spreadWidth*2+1) - spreadWidth
		cy := y + random.nextIntBounded(spreadHeight*2+1) - spreadHeight
		cz := z + random.nextIntBounded(spreadWidth*2+1) - spreadWidth
		// 向下找到地面，光标回到地面上一格。
		found := false
		for {
			cy--
			if !nfInRange(chunk, world, cx, cy, cz) {
				// 原版 y() 只检查垂直范围；水平越界时方块仍按外部空气处理。
				if cy < minY || cy > maxY {
					break
				}
			}
			if !nfBlockAt(chunk, world, cx, cy, cz).IsAir() {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		cy++
		if !nfBlockAt(chunk, world, cx, cy, cz).IsAir() {
			continue
		}
		ground := nfBlockAt(chunk, world, cx, cy-1, cz)
		if ground.Name != "minecraft:netherrack" && ground.Name != "minecraft:warped_nylium" &&
			ground.Name != "minecraft:warped_wart_block" {
			continue
		}
		height := 1 + random.nextIntBounded(cfg.maxHeight)
		if random.nextIntBounded(6) == 0 {
			height *= 2
		}
		if random.nextIntBounded(5) == 0 {
			height = 1
		}
		placeTwistingVinesColumn(chunk, world, random, cx, cy, cz, height, 17, 25)
	}
}

func placeTwistingVinesColumn(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	x, y, z, height, minAge, maxAge int) {
	r1604EnsureNFBlockIDs()
	plantID := r1604NFTwistingVinesPlantID
	cursorY := y
	for i := 1; i <= height; i++ {
		if nfBlockAt(chunk, world, x, cursorY, z).IsAir() {
			if i == height || !nfBlockAt(chunk, world, x, cursorY+1, z).IsAir() {
				age := minAge + random.nextIntBounded(maxAge-minAge+1)
				if age >= 0 && age < len(r1604NFTwistingVinesAgeID) {
					r1604NFSetBlockID(chunk, world, x, cursorY, z, r1604NFTwistingVinesAgeID[age])
				} else {
					state := SurfaceBlock{Name: "minecraft:twisting_vines", Properties: map[string]string{"age": strconv.Itoa(age)}}
					nfSetBlock(chunk, world, x, cursorY, z, state)
				}
				break
			}
			r1604NFSetBlockID(chunk, world, x, cursorY, z, plantID)
		}
		cursorY++
	}
}

func (r *Router) placeWeepingVinesInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, x, y, z int) {
	ids := r2203NFIDs()
	if !nfInRange(chunk, world, x, y, z) || !nfIsAirID(nfBlockIDAt(chunk, world, x, y, z), ids) {
		return
	}
	// WeepingVinesFeature 的起点附着在天花板下方：上方必须是下界岩或
	// 下界疣块（不是下方）。
	aboveID := nfBlockIDAt(chunk, world, x, y+1, z)
	if !nfIsNameID(aboveID, ids.netherrack, "minecraft:netherrack", ids) &&
		!nfIsNameID(aboveID, ids.netherWart, "minecraft:nether_wart_block", ids) {
		return
	}
	wartID := ids.netherWart
	netherrackID := ids.netherrack
	// 官方 a()：先把起点替换为下界疣块，再在 200 次随机采样中给恰好
	// 拥有一个下界岩/疣块邻居的空气位置补下界疣块（不是藤蔓方块）。
	r1604NFSetBlockID(chunk, world, x, y, z, wartID)
	for attempt := 0; attempt < 200; attempt++ {
		px := x + random.nextIntBounded(6) - random.nextIntBounded(6)
		py := y + random.nextIntBounded(2) - random.nextIntBounded(5)
		pz := z + random.nextIntBounded(6) - random.nextIntBounded(6)
		if !nfInRange(chunk, world, px, py, pz) || !nfIsAirID(nfBlockIDAt(chunk, world, px, py, pz), ids) {
			continue
		}
		neighbors := 0
		for _, d := range glowstoneNeighborDirs {
			nid := nfBlockIDAt(chunk, world, px+d[0], py+d[1], pz+d[2])
			if nfIsNameID(nid, netherrackID, "minecraft:netherrack", ids) ||
				nfIsNameID(nid, wartID, "minecraft:nether_wart_block", ids) {
				neighbors++
				if neighbors > 1 {
					break
				}
			}
		}
		if neighbors != 1 {
			continue
		}
		r1604NFSetBlockID(chunk, world, px, py, pz, wartID)
	}
	// 100 次：在上方有下界岩/疣块支撑且自身为空气的位置生成下垂藤蔓。
	for attempt := 0; attempt < 100; attempt++ {
		px := x + random.nextIntBounded(8) - random.nextIntBounded(8)
		py := y + random.nextIntBounded(2) - random.nextIntBounded(7)
		pz := z + random.nextIntBounded(8) - random.nextIntBounded(8)
		if !nfInRange(chunk, world, px, py, pz) || !nfIsAirID(nfBlockIDAt(chunk, world, px, py, pz), ids) {
			continue
		}
		aid := nfBlockIDAt(chunk, world, px, py+1, pz)
		if !nfIsNameID(aid, netherrackID, "minecraft:netherrack", ids) &&
			!nfIsNameID(aid, wartID, "minecraft:nether_wart_block", ids) {
			continue
		}
		height := 1 + random.nextIntBounded(8)
		if random.nextIntBounded(6) == 0 {
			height *= 2
		}
		if random.nextIntBounded(5) == 0 {
			height = 1
		}
		placeWeepingVinesColumn(chunk, world, random, px, py, pz, height, 17, 25)
	}
}

// placeWeepingVinesColumn 对应 WeepingVinesFeature 的静态放置函数。
func placeWeepingVinesColumn(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	x, y, z, height, minAge, maxAge int) {
	ids := r2203NFIDs()
	plantID := ids.weepPlant
	cursorY := y
	for i := 0; i <= height; i++ {
		if nfIsAirID(nfBlockIDAt(chunk, world, x, cursorY, z), ids) {
			if i == height || !nfIsAirID(nfBlockIDAt(chunk, world, x, cursorY-1, z), ids) {
				age := minAge + random.nextIntBounded(maxAge-minAge+1)
				if age >= 0 && age < len(ids.weepAge) {
					r1604NFSetBlockID(chunk, world, x, cursorY, z, ids.weepAge[age])
				} else {
					state := SurfaceBlock{Name: "minecraft:weeping_vines", Properties: map[string]string{"age": strconv.Itoa(age)}}
					nfSetBlock(chunk, world, x, cursorY, z, state)
				}
				break
			}
			r1604NFSetBlockID(chunk, world, x, cursorY, z, plantID)
		}
		cursorY--
	}
}

type hugeFungusConfiguration struct {
	stemState   SurfaceBlock
	hatState    SurfaceBlock
	decorState  SurfaceBlock
	validBase   SurfaceBlock
	replaceable map[string]struct{}
	planted     bool
}

func parseHugeFungusConfiguration(raw json.RawMessage) (hugeFungusConfiguration, bool) {
	var encoded struct {
		Stem      json.RawMessage `json:"stem_state"`
		Hat       json.RawMessage `json:"hat_state"`
		Decor     json.RawMessage `json:"decor_state"`
		Planted   bool            `json:"planted"`
		ValidBase json.RawMessage `json:"valid_base_block"`
		Replace   struct {
			Blocks []string `json:"blocks"`
		} `json:"replaceable_blocks"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return hugeFungusConfiguration{}, false
	}
	var config hugeFungusConfiguration
	var err error
	if config.stemState, err = featureState(encoded.Stem); err != nil {
		return config, false
	}
	if config.hatState, err = featureState(encoded.Hat); err != nil {
		return config, false
	}
	if config.decorState, err = featureState(encoded.Decor); err != nil {
		return config, false
	}
	if config.validBase, err = featureState(encoded.ValidBase); err != nil {
		return config, false
	}
	config.planted = encoded.Planted
	config.replaceable = make(map[string]struct{}, len(encoded.Replace.Blocks))
	for _, name := range encoded.Replace.Blocks {
		config.replaceable[qualify(name)] = struct{}{}
	}
	return config, true
}

func hugeFungusReplaceable(chunk *GeneratedChunk, world *featureWorld,
	config hugeFungusConfiguration, x, y, z int, allowConfig bool) bool {
	state := nfBlockAt(chunk, world, x, y, z)
	if nfReplaceableState(state) {
		return true
	}
	if allowConfig {
		_, ok := config.replaceable[state.Name]
		return ok
	}
	return false
}

// placeHugeFungusInWorld 复刻 HugeFungusFeature（eyh）。
func (r *Router) placeHugeFungusInWorld(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, raw json.RawMessage, x, y, z int) {
	config, ok := getParsedHugeFungusCfg(raw)
	if !ok {
		return
	}
	base := nfBlockAt(chunk, world, x, y-1, z)
	if base.Name != config.validBase.Name {
		return
	}
	height := 4 + random.nextIntBounded(10)
	if random.nextIntBounded(12) == 0 {
		height *= 2
	}
	genDepth := r.setting.Height
	if genDepth <= 0 {
		genDepth = chunk.Height
	}
	minY := chunk.MinY
	if !config.planted {
		// 原版 getGenDepth() 是维度生成高度（下界 128）；坐标按维度相对 y。
		if y-minY+height+1 >= genDepth {
			return
		}
	}
	thick := !config.planted && random.nextFloat() < 0.06
	nfSetBlock(chunk, world, x, y, z, nfAirBlock)
	r.placeHugeFungusStem(chunk, world, random, config, x, y, z, height, thick)
	r.placeHugeFungusHat(chunk, world, random, config, x, y, z, height, thick)
}

func (r *Router) placeHugeFungusStem(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, config hugeFungusConfiguration, x, y, z, height int, thick bool) {
	radius := 0
	if thick {
		radius = 1
	}
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			corner := thick && absInt(dx) == radius && absInt(dz) == radius
			for dy := 0; dy < height; dy++ {
				cx, cy, cz := x+dx, y+dy, z+dz
				if !hugeFungusReplaceable(chunk, world, config, cx, cy, cz, true) {
					continue
				}
				if config.planted {
					if !nfBlockAt(chunk, world, cx, cy-1, cz).IsAir() {
						nfSetBlock(chunk, world, cx, cy, cz, nfAirBlock)
					}
					nfSetBlock(chunk, world, cx, cy, cz, config.stemState)
					continue
				}
				if corner {
					if !(random.nextFloat() < 0.1) {
						continue
					}
					nfSetBlock(chunk, world, cx, cy, cz, config.stemState)
					continue
				}
				nfSetBlock(chunk, world, cx, cy, cz, config.stemState)
			}
		}
	}
}

func (r *Router) placeHugeFungusHat(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, config hugeFungusConfiguration, x, y, z, height int, thick bool) {
	hatIsWart := config.hatState.Name == "minecraft:nether_wart_block"
	radiusMax := random.nextIntBounded(1+height/3) + 5
	if radiusMax > height {
		radiusMax = height
	}
	start := height - radiusMax
	for yOff := start; yOff <= height; yOff++ {
		radius := 1
		if yOff < height-random.nextIntBounded(3) {
			radius = 2
		}
		if radiusMax > 8 && yOff < start+4 {
			radius = 3
		}
		if thick {
			radius++
		}
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				xEdge := dx == -radius || dx == radius
				zEdge := dz == -radius || dz == radius
				inner := !xEdge && !zEdge && yOff != height
				corner := xEdge && zEdge
				low := yOff < start+3
				cx, cy, cz := x+dx, y+yOff, z+dz
				if !hugeFungusReplaceable(chunk, world, config, cx, cy, cz, false) {
					continue
				}
				if config.planted && !nfBlockAt(chunk, world, cx, cy-1, cz).IsAir() {
					nfSetBlock(chunk, world, cx, cy, cz, nfAirBlock)
				}
				if low {
					if inner {
						continue
					}
					r.placeHugeFungusDropBlock(chunk, world, random, cx, cy, cz, config.hatState, hatIsWart)
					continue
				}
				vineChance := float32(0)
				if hatIsWart {
					switch {
					case inner:
						vineChance = 0.1
					case corner:
						vineChance = 0.083
					default:
						vineChance = 0.07
					}
				}
				switch {
				case inner:
					r.placeHugeFungusHatBlock(chunk, world, random, config, cx, cy, cz, 0.1, 0.2, vineChance)
				case corner:
					r.placeHugeFungusHatBlock(chunk, world, random, config, cx, cy, cz, 0.01, 0.7, vineChance)
				default:
					r.placeHugeFungusHatBlock(chunk, world, random, config, cx, cy, cz, 5.0e-4, 0.98, vineChance)
				}
			}
		}
	}
}

func (r *Router) placeHugeFungusHatBlock(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, config hugeFungusConfiguration, x, y, z int, p1, p2, vineChance float32) {
	if random.nextFloat() < p1 {
		nfSetBlock(chunk, world, x, y, z, config.decorState)
		return
	}
	if random.nextFloat() < p2 {
		nfSetBlock(chunk, world, x, y, z, config.hatState)
		if random.nextFloat() < vineChance {
			r.tryPlaceFungusWeepingVines(chunk, world, random, x, y, z)
		}
	}
}

func (r *Router) placeHugeFungusDropBlock(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, x, y, z int, state SurfaceBlock, weeping bool) {
	if nfBlockAt(chunk, world, x, y-1, z).Name == state.Name {
		nfSetBlock(chunk, world, x, y, z, state)
		return
	}
	if random.nextFloat() < 0.15 {
		nfSetBlock(chunk, world, x, y, z, state)
		if weeping && random.nextIntBounded(11) == 0 {
			r.tryPlaceFungusWeepingVines(chunk, world, random, x, y, z)
		}
	}
}

func (r *Router) tryPlaceFungusWeepingVines(chunk *GeneratedChunk, world *featureWorld,
	random *legacyRandom, x, y, z int) {
	vy := y - 1
	if !nfBlockAt(chunk, world, x, vy, z).IsAir() {
		return
	}
	height := 1 + random.nextIntBounded(5)
	if random.nextIntBounded(7) == 0 {
		height *= 2
	}
	placeWeepingVinesColumn(chunk, world, random, x, vy, z, height, 23, 25)
}

// placeScatteredOre 复刻 ScatteredOreFeature（eza）：以特征起点为中心做
// 分形随机游走，每个候选位置检查目标并尝试放置一个方块。
func (r *Router) placeScatteredOre(world *featureWorld, random *legacyRandom,
	configuration oreConfiguration, originX, originY, originZ int) {
	count := random.nextIntBounded(configuration.size + 1)
	for i := 0; i < count; i++ {
		spread := i
		if spread > 7 {
			spread = 7
		}
		dx := javaRoundFloat((random.nextFloat() - random.nextFloat()) * float32(spread))
		dy := javaRoundFloat((random.nextFloat() - random.nextFloat()) * float32(spread))
		dz := javaRoundFloat((random.nextFloat() - random.nextFloat()) * float32(spread))
		px, py, pz := originX+dx, originY+dy, originZ+dz
		current := world.BlockAt(px, py, pz)
		for _, target := range configuration.targets {
			if !r.oreTargetMatches(target, current) {
				continue
			}
			if !oreTargetPlaceAllowed(random, configuration.discard, world, px, py, pz) {
				continue
			}
			world.SetBlock(px, py, pz, target.state)
			break
		}
	}
}

func javaRoundFloat(value float32) int {
	return int(math.Floor(float64(value) + 0.5))
}
