//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"gmcs/internal/registry"
)

// structureFrequencyAllows 复刻 StructurePlacement 的频率过滤。
// 目前覆盖 random_spread 的 default 与 legacy_type_3；后者是矿洞使用的算法。
func structureFrequencyAllows(seed int64, set structureSetDefinition, chunkX, chunkZ int) bool {
	if set.Frequency >= 1 {
		return true
	}
	freq := float32(set.Frequency)
	switch set.FrequencyMethod {
	case "legacy_type_1":
		rx := chunkX >> 4
		rz := chunkZ >> 4
		random := newLegacyRandom(int64(rx^(rz<<4)) ^ seed)
		random.nextInt()
		bound := int(1.0 / freq)
		if bound <= 0 {
			return false
		}
		return random.nextIntBounded(bound) == 0
	case "legacy_type_2":
		random := newLegacyRandom(int64(chunkX)*341873128712 + int64(chunkZ)*132897987541 + seed + 10387320)
		return random.nextFloat() < freq
	case "legacy_type_3":
		random := newLegacyRandom(0)
		random.setLargeFeatureSeed(seed, chunkX, chunkZ)
		return random.nextDouble() < float64(freq)
	default:
		// StructurePlacement.probabilityReducer: setLargeFeatureWithSalt(seed, salt, chunkX, chunkZ)
		random := newLegacyRandom(int64(set.Salt)*341873128712 + int64(chunkX)*132897987541 + seed + int64(chunkZ))
		return random.nextFloat() < freq
	}
}

func parseBiomeList(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var names []string
	if json.Unmarshal(raw, &names) == nil {
		parts := make([]string, 0, len(names))
		for _, name := range names {
			parts = append(parts, qualify(name))
		}
		return strings.Join(parts, "|")
	}
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return qualify(name)
	}
	return ""
}

type ringCacheKey struct {
	seed     int64
	setIndex int
}

// ringState 缓存一个 concentric_rings 结构集的原始环原点与随机种子，并支持
// 按单个原点惰性解析偏好群系偏移。原版 findBiomeHorizontal 半径 112 方块
// （±7 区块），因此区块生成只需解析落在目标半径 + 8 区块内的少数原点，
// 不必在生成第一个出生点区块时把 128 个原点全部扫描（41 万次群系查询）。
type ringState struct {
	rawOrigins   [][2]int
	originSeeds  []int64
	resolved     [][2]int
	resolvedOnce []sync.Once

	metaOnce sync.Once
	entries  []string
	allMatch bool
}

// ringBiomeMaxShift 是 nearPreferredBiome（±112 方块 = ±7 区块）可能引起的
// 最大区块坐标偏移上界（多留 1 区块安全余量）。
const ringBiomeMaxShift = 8

func (r *structureRuntime) ringStateFor(seed int64, setIndex int, set structureSetDefinition) *ringState {
	key := ringCacheKey{seed: seed, setIndex: setIndex}
	r.ringMu.Lock()
	if r.rings == nil {
		r.rings = make(map[ringCacheKey]*ringState)
	}
	if state, ok := r.rings[key]; ok {
		r.ringMu.Unlock()
		return state
	}
	r.ringMu.Unlock()

	count := set.Count
	if count <= 0 {
		count = 128
	}
	distance := set.Distance
	if distance <= 0 {
		distance = 32
	}
	spread := set.Spread
	if spread <= 0 {
		spread = 3
	}
	random := newLegacyRandom(seed)
	angle := random.nextDouble() * math.Pi * 2
	ring := 0
	inRing := 0
	perRing := spread
	origins := make([][2]int, 0, count)
	originSeeds := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		radius := float64(4*distance+distance*ring*6) + (random.nextDouble()-0.5)*float64(distance)*2.5
		x := int(math.Round(math.Cos(angle) * radius))
		z := int(math.Round(math.Sin(angle) * radius))
		// 原版 ChunkGeneratorStructureState 的 concentric_rings：x/z 已经是
		// **区块坐标**（distance=32 时第一环半径约 128 区块 ≈ 2048 方块），
		// 后续用 ChunkPos.getMinBlockX()+8 采样群系。此前把它当作方块坐标再
		// /16，要塞被放大 16 倍地拉近（种子 4321 时直接落在出生点附近）。
		origin := [2]int{x, z}
		// 原版在这里无条件执行 `bgr perOrigin = random.fork()`：fork 会从环
		// 随机源消费一个 nextLong。漏掉这次消费会让后续每个环原点的角度/
		// 抖动整体错位，因此即使没有偏好群系也必须消费。
		originSeeds = append(originSeeds, random.nextLong())
		origins = append(origins, origin)
		angle += math.Pi * 2 / float64(perRing)
		inRing++
		if inRing == perRing {
			inRing = 0
			ring++
			perRing += 2 * perRing / (ring + 1)
			if perRing < 1 {
				perRing = 1
			}
			if perRing > count-i-1 && count-i-1 > 0 {
				perRing = count - i - 1
			}
			angle += random.nextDouble() * math.Pi * 2
		}
	}
	state := &ringState{
		rawOrigins:   origins,
		originSeeds:  originSeeds,
		resolved:     make([][2]int, len(origins)),
		resolvedOnce: make([]sync.Once, len(origins)),
	}
	r.ringMu.Lock()
	if existing, ok := r.rings[key]; ok {
		r.ringMu.Unlock()
		return existing
	}
	r.rings[key] = state
	r.ringMu.Unlock()
	return state
}

func (r *structureRuntime) ringOrigins(seed int64, setIndex int, set structureSetDefinition) [][2]int {
	return r.ringOriginsWithBiomes(seed, setIndex, set, nil)
}

func (r *structureRuntime) ensureRingMeta(state *ringState, biomes *BiomeSource, preferred string) {
	state.metaOnce.Do(func() {
		r.ringMu.Lock()
		entries := r.preferredEntries(preferred)
		r.ringMu.Unlock()
		state.entries = entries
		state.allMatch = r.preferredBiomesCoverAll(entries, biomes)
	})
}

func (r *structureRuntime) resolveRingOrigin(state *ringState, index int, biomes *BiomeSource, set structureSetDefinition) [2]int {
	if biomes == nil || set.PreferredBiomes == "" {
		return state.rawOrigins[index]
	}
	r.ensureRingMeta(state, biomes, set.PreferredBiomes)
	state.resolvedOnce[index].Do(func() {
		if state.allMatch {
			state.resolved[index] = r.nearPreferredBiome(nil, newLegacyRandom(state.originSeeds[index]), state.rawOrigins[index], state.entries, true)
			return
		}
		base := biomes.Router()
		if base == nil {
			state.resolved[index] = r.nearPreferredBiome(biomes, newLegacyRandom(state.originSeeds[index]), state.rawOrigins[index], state.entries, false)
			return
		}
		session := base.NewSession()
		defer base.ReleaseSession(session)
		sessionBiomes, err := session.Biomes()
		if err != nil {
			state.resolved[index] = state.rawOrigins[index]
			return
		}
		state.resolved[index] = r.nearPreferredBiome(sessionBiomes, newLegacyRandom(state.originSeeds[index]), state.rawOrigins[index], state.entries, false)
	})
	return state.resolved[index]
}

// ringOriginsNear 返回所有落在 (chunkX, chunkZ) ± radius 区块范围内的环原点。
// 利用 nearPreferredBiome 最大偏移 ≤ ±7 区块的几何上界，跳过远处原点，
// 只对候选原点惰性执行群系搜索；结果与全量解析后过滤完全一致。
func (r *structureRuntime) ringOriginsNear(seed int64, setIndex int, set structureSetDefinition, biomes *BiomeSource, chunkX, chunkZ, radius int) [][2]int {
	state := r.ringStateFor(seed, setIndex, set)
	coarse := radius + ringBiomeMaxShift
	minRawX, maxRawX := chunkX-coarse, chunkX+coarse
	minRawZ, maxRawZ := chunkZ-coarse, chunkZ+coarse
	minX, maxX := chunkX-radius, chunkX+radius
	minZ, maxZ := chunkZ-radius, chunkZ+radius
	var matched [][2]int
	for i, raw := range state.rawOrigins {
		if raw[0] < minRawX || raw[0] > maxRawX || raw[1] < minRawZ || raw[1] > maxRawZ {
			continue
		}
		origin := r.resolveRingOrigin(state, i, biomes, set)
		if origin[0] < minX || origin[0] > maxX || origin[1] < minZ || origin[1] > maxZ {
			continue
		}
		matched = append(matched, origin)
	}
	return matched
}

func (r *structureRuntime) ringOriginsWithBiomes(seed int64, setIndex int, set structureSetDefinition, biomes *BiomeSource) [][2]int {
	state := r.ringStateFor(seed, setIndex, set)
	if biomes == nil || set.PreferredBiomes == "" {
		return state.rawOrigins
	}
	r.ensureRingMeta(state, biomes, set.PreferredBiomes)
	r.resolveOriginBiomes(state, biomes, set)
	return state.resolved
}

// nearestRingOrigin 按原始环原点到 (centerX, centerZ) 的距离下界递增解析，
// 找到最近要塞后立即剪枝，避免为 /locate stronghold 解析全部 128 个环原点。
func (r *structureRuntime) nearestRingOrigin(seed int64, setIndex int, set structureSetDefinition, biomes *BiomeSource, centerX, centerZ int) ([2]int, bool) {
	state := r.ringStateFor(seed, setIndex, set)
	if len(state.rawOrigins) == 0 {
		return [2]int{}, false
	}
	type candidate struct {
		index int
		lower int
	}
	candidates := make([]candidate, len(state.rawOrigins))
	for i, raw := range state.rawOrigins {
		dx := absInt(raw[0] - centerX)
		dz := absInt(raw[1] - centerZ)
		if dx > ringBiomeMaxShift {
			dx -= ringBiomeMaxShift
		} else {
			dx = 0
		}
		if dz > ringBiomeMaxShift {
			dz -= ringBiomeMaxShift
		} else {
			dz = 0
		}
		candidates[i] = candidate{index: i, lower: dx*dx + dz*dz}
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		if a.lower < b.lower {
			return -1
		}
		if a.lower > b.lower {
			return 1
		}
		return 0
	})
	bestDistance := int(^uint(0) >> 1)
	var best [2]int
	found := false
	for _, cand := range candidates {
		if found && cand.lower >= bestDistance {
			break
		}
		origin := r.resolveRingOrigin(state, cand.index, biomes, set)
		dx, dz := origin[0]-centerX, origin[1]-centerZ
		distance := dx*dx + dz*dz
		if !found || distance < bestDistance {
			best, bestDistance, found = origin, distance, true
		}
	}
	return best, found
}

// resolveOriginBiomes 并行地为尚未解析的环原点执行原版 findBiomeHorizontal 群系搜索。
func (r *structureRuntime) resolveOriginBiomes(state *ringState, biomes *BiomeSource, set structureSetDefinition) {
	base := biomes.Router()
	if base == nil {
		for i := range state.rawOrigins {
			r.resolveRingOrigin(state, i, biomes, set)
		}
		return
	}
	workers := runtime.GOMAXPROCS(0) / 2
	if workers > 8 {
		workers = 8
	}
	if state.allMatch {
		workers = 1
	}
	if workers > len(state.rawOrigins) {
		workers = len(state.rawOrigins)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int, len(state.rawOrigins))
	for i := range state.rawOrigins {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			session := base.NewSession()
			defer base.ReleaseSession(session)
			sessionBiomes := biomes
			if !state.allMatch {
				clone, err := session.Biomes()
				if err != nil {
					return
				}
				sessionBiomes = clone
			}
			for index := range jobs {
				state.resolvedOnce[index].Do(func() {
					state.resolved[index] = r.nearPreferredBiome(sessionBiomes, newLegacyRandom(state.originSeeds[index]), state.rawOrigins[index], state.entries, state.allMatch)
					session.evaluator.ResetInterpolationCache()
				})
			}
		}()
	}
	wg.Wait()
}

// nearPreferredBiome 复刻原版 BiomeSource.findBiomeHorizontal(
// blockX=origin.x*16+8, y=0, blockZ=origin.z*16+8, radius=112, ...)：
// 在 ±112 方块的方形区域里按 quart 分辨率（每 4 方块一个采样点）逐行扫描，
// 用蓄水池抽样（random.nextInt(matches+1) == 0）在所有匹配点中随机选一个。
//
// 之前用“±8 区块取最近匹配”的近似实现：区域大小接近，但采样分辨率、
// 扫描顺序与随机数消费都与原版不同，会让要塞原点额外偏移最多 7 区块。
//
// 性能：要塞的 preferred_biomes 是 #minecraft:is_overworld，覆盖全部主世界
// 群系，因此方形区域里**每个**采样点都命中。此时可以只按原版顺序走一遍
// 蓄水池抽样的随机数（3249 次 nextInt），完全跳过群系查询——否则每次
// 计算 128 个环原点要做约 41 万次 k-d 树群系查询（实测约 11 秒）。
func (r *structureRuntime) nearPreferredBiome(biomes *BiomeSource, random *legacyRandom, origin [2]int, entries []string, allMatch bool) [2]int {
	// 原版参数：radius=112 方块、step=1（quart 单位）→ 28 个 quart。
	const radiusBlocks = 112
	quarterRadius := radiusBlocks >> 2
	centerX := origin[0]*16 + 8
	centerZ := origin[1]*16 + 8
	quartX := floorDiv(centerX, 4)
	quartZ := floorDiv(centerZ, 4)
	best := origin
	found := 0
	for dz := -quarterRadius; dz <= quarterRadius; dz++ {
		for dx := -quarterRadius; dx <= quarterRadius; dx++ {
			if !allMatch && !r.preferredBiomeMatches(biomes, quartX+dx, quartZ+dz, entries) {
				continue
			}
			if found == 0 || random.nextIntBounded(found+1) == 0 {
				// BlockPos(QuartPos.toBlock(x), y, QuartPos.toBlock(z)) → ChunkPos
				best = [2]int{floorDiv(quartX+dx, 4), floorDiv(quartZ+dz, 4)}
			}
			found++
		}
	}
	return best
}

// preferredEntries 拆分并缓存 preferred_biomes 字符串。调用方（环计算）
// 持有 ringMu，缓存之后只读，worker goroutine 不会并发写。
func (r *structureRuntime) preferredEntries(preferred string) []string {
	if entries, ok := r.preferredBiomeSets[preferred]; ok {
		return entries
	}
	entries := strings.Split(preferred, "|")
	if r.preferredBiomeSets == nil {
		r.preferredBiomeSets = make(map[string][]string)
	}
	r.preferredBiomeSets[preferred] = entries
	return entries
}

// preferredBiomeMatches 报告某个 quart 坐标处的群系是否属于给定集合。
func (r *structureRuntime) preferredBiomeMatches(biomes *BiomeSource, quartX, quartZ int, entries []string) bool {
	return r.preferredBiomeMatchesName(biomes.BiomeAt(quartX, 0, quartZ), entries)
}

// preferredBiomesCoverAll 报告集合是否覆盖当前维度可产生的全部群系。
// 覆盖全部命中时，findBiomeHorizontal 的每个采样点都会命中，因此结果只取决于
// 蓄水池抽样的随机数，不需要真实查询群系。
func (r *structureRuntime) preferredBiomesCoverAll(entries []string, biomes *BiomeSource) bool {
	if biomes == nil {
		return false
	}
	possible := biomes.possibleBiomes()
	if len(possible) == 0 {
		return false
	}
	for _, name := range possible {
		if !r.preferredBiomeMatchesName(name, entries) {
			return false
		}
	}
	return true
}

// preferredBiomeMatchesName 是 preferredBiomeMatches 的名字版本（不查群系源）。
func (r *structureRuntime) preferredBiomeMatchesName(name string, entries []string) bool {
	var (
		resolvedID   bool
		biomeEntryID int32
		biomeOK      bool
	)
	for _, entry := range entries {
		if strings.HasPrefix(entry, "#") {
			if !resolvedID {
				biomeEntryID, biomeOK = registry.SyncEntryID("minecraft:worldgen/biome", name)
				resolvedID = true
			}
			if biomeOK && registry.WorldgenBiomeInTag(strings.TrimPrefix(entry, "#"), biomeEntryID) {
				return true
			}
			continue
		}
		if entry == name {
			return true
		}
	}
	return false
}

func (r *Router) applyConcentricStructures(chunk *GeneratedChunk, setIndex int, set structureSetDefinition, biomes *BiomeSource,
	decorationSeed int64, structureRandoms map[string]*legacyRandom, featureWorld *featureWorld, skipTerrainAdaptation bool) *featureWorld {
	runtime, err := loadStructureRuntime()
	if err != nil {
		return featureWorld
	}
	// 要塞 pieces 可能跨越 origin 周围数个区块；使用 24 区块半径覆盖。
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
	return featureWorld
}

type specialBlockBuilder struct {
	blocks map[[3]int]structureBlockPlacement
	min    [3]int
	max    [3]int
	boxes  []beardBox
}

func (b *specialBlockBuilder) set(x, y, z int, state SurfaceBlock) {
	if b.blocks == nil {
		b.blocks = make(map[[3]int]structureBlockPlacement)
	}
	pos := [3]int{x, y, z}
	if len(b.blocks) == 0 {
		b.min, b.max = pos, pos
	} else {
		if x < b.min[0] {
			b.min[0] = x
		} else if x > b.max[0] {
			b.max[0] = x
		}
		if y < b.min[1] {
			b.min[1] = y
		} else if y > b.max[1] {
			b.max[1] = y
		}
		if z < b.min[2] {
			b.min[2] = z
		} else if z > b.max[2] {
			b.max[2] = z
		}
	}
	b.blocks[pos] = structureBlockPlacement{pos: pos, state: state}
}

func (b *specialBlockBuilder) fill(x0, y0, z0, x1, y1, z1 int, state SurfaceBlock) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if b.blocks == nil {
		vol := (x1 - x0 + 1) * (y1 - y0 + 1) * (z1 - z0 + 1)
		if vol > 0 && vol <= 16384 {
			b.blocks = make(map[[3]int]structureBlockPlacement, vol)
		} else {
			b.blocks = make(map[[3]int]structureBlockPlacement)
		}
	}
	if len(b.blocks) == 0 {
		b.min = [3]int{x0, y0, z0}
		b.max = [3]int{x1, y1, z1}
	} else {
		if x0 < b.min[0] {
			b.min[0] = x0
		}
		if x1 > b.max[0] {
			b.max[0] = x1
		}
		if y0 < b.min[1] {
			b.min[1] = y0
		}
		if y1 > b.max[1] {
			b.max[1] = y1
		}
		if z0 < b.min[2] {
			b.min[2] = z0
		}
		if z1 > b.max[2] {
			b.max[2] = z1
		}
	}
	b.boxes = append(b.boxes, beardBox{MinX: x0, MinY: y0, MinZ: z0, MaxX: x1, MaxY: y1, MaxZ: z1})
	blocks := b.blocks
	for y := y0; y <= y1; y++ {
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				pos := [3]int{x, y, z}
				blocks[pos] = structureBlockPlacement{pos: pos, state: state}
			}
		}
	}
}

func (b *specialBlockBuilder) piece(name string, _ [3]int) structurePiece {
	blocks := make([]structureBlockPlacement, 0, len(b.blocks))
	for _, placement := range b.blocks {
		blocks = append(blocks, placement)
	}
	slices.SortFunc(blocks, func(a, c structureBlockPlacement) int {
		if a.pos[0] != c.pos[0] {
			if a.pos[0] < c.pos[0] {
				return -1
			}
			return 1
		}
		if a.pos[1] != c.pos[1] {
			if a.pos[1] < c.pos[1] {
				return -1
			}
			return 1
		}
		if a.pos[2] != c.pos[2] {
			if a.pos[2] < c.pos[2] {
				return -1
			}
			return 1
		}
		return 0
	})
	size := [3]int{
		b.max[0] - b.min[0] + 1,
		b.max[1] - b.min[1] + 1,
		b.max[2] - b.min[2] + 1,
	}
	var boxes []beardBox
	if len(b.boxes) > 0 {
		boxes = make([]beardBox, len(b.boxes))
		copy(boxes, b.boxes)
	}
	return structurePiece{name: name, origin: b.min, size: size, blocks: blocks, beardBoxes: boxes}
}

var airState = SurfaceBlock{Name: "minecraft:air"}
var caveAirState = SurfaceBlock{Name: "minecraft:cave_air"}

func planksState() SurfaceBlock { return SurfaceBlock{Name: "minecraft:oak_planks"} }
func fenceState() SurfaceBlock  { return SurfaceBlock{Name: "minecraft:oak_fence"} }
