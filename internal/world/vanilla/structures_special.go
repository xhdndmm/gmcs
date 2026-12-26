//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"runtime"
	"sort"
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
	switch set.FrequencyMethod {
	case "legacy_type_3":
		random := newLegacyRandom(0)
		random.nextLong()
		random.nextLong()
		mixed := int64(chunkX)*random.nextLong() ^ int64(chunkZ)*random.nextLong() ^ seed
		random.setSeed(mixed)
		return random.nextDouble() < set.Frequency
	default:
		random := newLegacyRandom(seed + int64(set.Salt) + int64(chunkX)*341873128712 + int64(chunkZ)*132897987541)
		return random.nextDouble() < set.Frequency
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
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].lower < candidates[j].lower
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
	for _, entry := range entries {
		if strings.HasPrefix(entry, "#") {
			id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
			if ok && registry.WorldgenBiomeInTag(strings.TrimPrefix(entry, "#"), id) {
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

func (r *Router) applyConcentricStructures(chunk *GeneratedChunk, setIndex int, set structureSetDefinition, biomes *BiomeSource) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		return
	}
	// 要塞 pieces 可能跨越 origin 周围数个区块；使用 24 区块半径覆盖。
	const radius = 24
	for _, origin := range runtime.ringOriginsNear(r.seed, setIndex, set, biomes, chunk.ChunkX, chunk.ChunkZ, radius) {
		start := runtime.cachedStart(r.seed, setIndex, origin[0], origin[1], biomes, r)
		if start == nil {
			continue
		}
		for _, piece := range start.pieces {
			if piece.template == nil {
				placeStructureBlocks(chunk, piece)
				continue
			}
			random := newLegacyRandom(r.seed + int64(piece.origin[0])*31 + int64(piece.origin[1])*17 + int64(piece.origin[2])*13)
			placeTemplate(chunk, piece.template, piece.origin[0], piece.origin[1], piece.origin[2], piece.rotation, piece.mirror, random)
		}
	}
}

type specialBlockBuilder struct {
	blocks map[[3]int]structureBlockPlacement
	min    [3]int
	max    [3]int
	boxes  []beardBox
}

func newSpecialBlockBuilder() *specialBlockBuilder {
	return &specialBlockBuilder{blocks: make(map[[3]int]structureBlockPlacement)}
}

func (b *specialBlockBuilder) set(x, y, z int, state SurfaceBlock) {
	if b.blocks == nil {
		b.blocks = make(map[[3]int]structureBlockPlacement)
	}
	pos := [3]int{x, y, z}
	if len(b.blocks) == 0 {
		b.min, b.max = pos, pos
	} else {
		for i := 0; i < 3; i++ {
			if pos[i] < b.min[i] {
				b.min[i] = pos[i]
			}
			if pos[i] > b.max[i] {
				b.max[i] = pos[i]
			}
		}
	}
	b.blocks[pos] = structureBlockPlacement{pos: pos, state: state}
}

func (b *specialBlockBuilder) setEntity(x, y, z int, state SurfaceBlock, entity GeneratedBlockEntity) {
	b.set(x, y, z, state)
	pos := [3]int{x, y, z}
	block := b.blocks[pos]
	block.entity = &entity
	b.blocks[pos] = block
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
	b.boxes = append(b.boxes, beardBox{MinX: x0, MinY: y0, MinZ: z0, MaxX: x1, MaxY: y1, MaxZ: z1})
	for y := y0; y <= y1; y++ {
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				b.set(x, y, z, state)
			}
		}
	}
}

func (b *specialBlockBuilder) piece(name string, _ [3]int) structurePiece {
	blocks := make([]structureBlockPlacement, 0, len(b.blocks))
	keys := make([][3]int, 0, len(b.blocks))
	for pos := range b.blocks {
		keys = append(keys, pos)
	}
	sort.Slice(keys, func(i, j int) bool {
		for axis := 0; axis < 3; axis++ {
			if keys[i][axis] != keys[j][axis] {
				return keys[i][axis] < keys[j][axis]
			}
		}
		return false
	})
	for _, pos := range keys {
		blocks = append(blocks, b.blocks[pos])
	}
	size := [3]int{0, 0, 0}
	for axis := 0; axis < 3; axis++ {
		size[axis] = b.max[axis] - b.min[axis] + 1
	}
	boxes := append([]beardBox(nil), b.boxes...)
	return structurePiece{name: name, origin: b.min, size: size, blocks: blocks, beardBoxes: boxes}
}

var airState = SurfaceBlock{Name: "minecraft:air"}
var caveAirState = SurfaceBlock{Name: "minecraft:cave_air"}

func planksState() SurfaceBlock { return SurfaceBlock{Name: "minecraft:oak_planks"} }
func fenceState() SurfaceBlock  { return SurfaceBlock{Name: "minecraft:oak_fence"} }
func railState() SurfaceBlock   { return SurfaceBlock{Name: "minecraft:rail"} }

// buildMineshaft 实现矿洞的主通道/分支/房间/楼梯骨架。它沿用原版
// MineshaftPieces 的尺寸和方块语义，但不依赖模板；这是专用生成器路径。
func (r *structureRuntime) buildMineshaft(seed int64, originX, originZ int, def structureDefinition, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	startX, startZ := originX*16+8, originZ*16+8
	startY := 50
	mesa := def.MineshaftType == "mesa"
	planks := SurfaceBlock{Name: "minecraft:oak_planks"}
	if mesa {
		planks = SurfaceBlock{Name: "minecraft:dark_oak_planks"}
	}
	_ = router
	start := &structureStart{}
	builder := newSpecialBlockBuilder()
	// 官方 MineshaftPieces 的起始房间（d）是 7–13 格见方的房间，
	// 四个方向随机开口；这里先铺出中心大厅，再接入走廊队列。
	roomX, roomZ := 7+random.nextIntBounded(6), 7+random.nextIntBounded(6)
	builder.fill(startX-roomX/2, startY-1, startZ-roomZ/2, startX+roomX/2, startY-1, startZ+roomZ/2, planks)
	builder.fill(startX-roomX/2, startY, startZ-roomZ/2, startX+roomX/2, startY+2, startZ+roomZ/2, airState)
	for x := startX - roomX/2; x <= startX+roomX/2; x++ {
		builder.set(x, startY+3, startZ-roomZ/2, planks)
		builder.set(x, startY+3, startZ+roomZ/2, planks)
	}
	for z := startZ - roomZ/2; z <= startZ+roomZ/2; z++ {
		builder.set(startX-roomX/2, startY+3, z, planks)
		builder.set(startX+roomX/2, startY+3, z, planks)
	}
	type segment struct {
		x, y, z int
		dir     int
		length  int
	}
	directions := [4][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	visited := make(map[[3]int]bool)
	queue := []segment{{x: startX, y: startY, z: startZ, dir: random.nextIntBounded(4), length: 10 + random.nextIntBounded(8)}}
	segments := 0
	for len(queue) > 0 && segments < 80 {
		current := queue[0]
		queue = queue[1:]
		segments++
		dx, dz := directions[current.dir][0], directions[current.dir][1]
		x, y, z := current.x, current.y, current.z
		for step := 0; step < current.length; step++ {
			for side := -1; side <= 1; side++ {
				bx, bz := x+dz*side, z-dx*side
				for by := y; by < y+3; by++ {
					builder.set(bx, by, bz, airState)
				}
				builder.set(bx, y-1, bz, planks)
			}
			builder.set(x, y, z, railState())
			if step%5 == 0 {
				for side := -1; side <= 1; side++ {
					bx, bz := x+dz*side, z-dx*side
					builder.set(bx, y+3, bz, planks)
					if side != 0 {
						builder.set(bx, y, bz, fenceState())
						builder.set(bx, y+1, bz, fenceState())
					}
				}
			}
			key := [3]int{x, y, z}
			if visited[key] {
				break
			}
			visited[key] = true
			x += dx
			z += dz
			if random.nextIntBounded(12) == 0 {
				queue = append(queue, segment{x: x, y: y, z: z, dir: (current.dir + 1 + random.nextIntBounded(2)) % 4, length: 5 + random.nextIntBounded(8)})
			}
			if random.nextIntBounded(18) == 0 {
				queue = append(queue, segment{x: x, y: y - 4, z: z, dir: current.dir, length: 5 + random.nextIntBounded(6)})
			}
			if step == 3 && random.nextIntBounded(4) == 0 {
				builder.setEntity(x+dz, y, z-dx, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": "north", "waterlogged": "false"}},
					GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/abandoned_mineshaft", Data: nbtCompound{"id": "minecraft:chest"}})
			}
			if step == 6 && random.nextIntBounded(10) == 0 {
				builder.setEntity(x, y, z, SurfaceBlock{Name: "minecraft:spawner"},
					GeneratedBlockEntity{Type: "minecraft:spawner", SpawnerEntity: "minecraft:cave_spider", SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800, Data: nbtCompound{"id": "minecraft:spawner"}})
			}
		}
		// 末端房间；原版在部分交叉点生成 7×7 房间。
		if random.nextIntBounded(3) == 0 {
			for ry := -1; ry <= 3; ry++ {
				for rz := -3; rz <= 3; rz++ {
					for rx := -3; rx <= 3; rx++ {
						state := airState
						if ry == -1 || ry == 3 {
							state = planks
						}
						builder.set(x+rx, y+ry, z+rz, state)
					}
				}
			}
		}
		if len(queue) < 5 && random.nextBoolean() {
			queue = append(queue, segment{x: x, y: y, z: z, dir: random.nextIntBounded(4), length: 5 + random.nextIntBounded(10)})
		}
	}
	start.pieces = append(start.pieces, builder.piece("minecraft:mineshaft", [3]int{startX, startY, startZ}))
	return start
}

// buildStronghold 生成要塞的走廊/房间/传送门房间骨架。原版 StrongholdPieces
// 的房间模板是一个独立的生成器；这里使用同一套方块语义和尺寸构造专用路径。
func (r *structureRuntime) buildStronghold(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	startX, startZ := originX*16+8, originZ*16+8
	// StrongholdPieces 的起始 y 是 64（不是地表高度）；保留该固定层，
	// 与官方 fig.m 起始房间一致。
	startY := 64
	_ = router
	stone := SurfaceBlock{Name: "minecraft:stone_bricks"}
	mossy := SurfaceBlock{Name: "minecraft:mossy_stone_bricks"}
	cracked := SurfaceBlock{Name: "minecraft:cracked_stone_bricks"}
	root := newSpecialBlockBuilder()
	// 中央大厅。
	root.fill(startX-6, startY-1, startZ-6, startX+6, startY+6, startZ+6, stone)
	root.fill(startX-5, startY, startZ-5, startX+5, startY+5, startZ+5, airState)
	root.fill(startX-5, startY-1, startZ-5, startX+5, startY-1, startZ+5, stone)
	// 中央大厅两侧箱子（StrongholdPieces 的 ChestCorridor/图书馆战利品）。
	root.setEntity(startX-5, startY, startZ-1, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": "east", "waterlogged": "false"}},
		GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/stronghold_corridor", Data: nbtCompound{"id": "minecraft:chest"}})
	root.setEntity(startX+5, startY, startZ+1, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": "west", "waterlogged": "false"}},
		GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/stronghold_crossing", Data: nbtCompound{"id": "minecraft:chest"}})
	for i := 0; i < 4; i++ {
		dir := [2]int{0, 1}
		switch i {
		case 1:
			dir = [2]int{1, 0}
		case 2:
			dir = [2]int{0, -1}
		case 3:
			dir = [2]int{-1, 0}
		}
		x, z := startX+dir[0]*7, startZ+dir[1]*7
		length := 8 + random.nextIntBounded(8)
		for step := 0; step < length; step++ {
			for side := -1; side <= 1; side++ {
				bx, bz := x+dir[1]*side, z+dir[0]*side
				root.fill(bx, startY-1, bz, bx, startY+3, bz, stone)
				root.fill(bx, startY, bz, bx, startY+2, bz, airState)
			}
			if step%4 == 0 {
				root.set(x, startY+3, z, mossy)
			}
			x += dir[0]
			z += dir[1]
		}
		// 支路房间：分别近似图书馆、监狱与普通房间。
		switch i {
		case 0: // 图书馆
			root.fill(x-4, startY-1, z-4, x+4, startY+5, z+4, stone)
			root.fill(x-3, startY, z-3, x+3, startY+4, z+3, airState)
			for bx := x - 3; bx <= x+3; bx++ {
				root.set(bx, startY, z-3, SurfaceBlock{Name: "minecraft:bookshelf"})
				root.set(bx, startY+1, z-3, SurfaceBlock{Name: "minecraft:bookshelf"})
			}
			root.setEntity(x+3, startY, z+2, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": "west", "waterlogged": "false"}},
				GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/stronghold_library", Data: nbtCompound{"id": "minecraft:chest"}})
		case 1: // 监狱
			root.fill(x-4, startY-1, z-4, x+4, startY+5, z+4, stone)
			root.fill(x-3, startY, z-3, x+3, startY+4, z+3, airState)
			for cell := -3; cell <= 3; cell += 2 {
				root.fill(x+cell, startY, z-3, x+cell, startY+3, z-3, SurfaceBlock{Name: "minecraft:iron_bars"})
			}
			root.set(x, startY+1, z, cracked)
		default:
			root.fill(x-3, startY-1, z-3, x+3, startY+4, z+3, stone)
			root.fill(x-2, startY, z-2, x+2, startY+3, z+2, airState)
			root.set(x, startY+1, z, cracked)
		}
	}
	// 传送门房间：中央 3×3 岩浆池和末地传送门框架。
	// 原版 StrongholdPieces.PortalRoom 只放 12 个框架，5×5 外圈的四角为空；
	// 框架朝向环内。旧实现把四角也放了框架，生成出 16 个框架的错误布局。
	px, pz := startX, startZ
	root.fill(px-4, startY-1, pz-4, px+4, startY+4, pz+4, stone)
	root.fill(px-3, startY, pz-3, px+3, startY+3, pz+3, airState)
	for z := -2; z <= 2; z++ {
		for x := -2; x <= 2; x++ {
			if x != -2 && x != 2 && z != -2 && z != 2 {
				continue
			}
			if x == -2 && z == -2 || x == -2 && z == 2 || x == 2 && z == -2 || x == 2 && z == 2 {
				continue
			}
			facing := "north"
			switch {
			case z == -2:
				facing = "south"
			case z == 2:
				facing = "north"
			case x == -2:
				facing = "east"
			case x == 2:
				facing = "west"
			}
			root.set(px+x, startY, pz+z, SurfaceBlock{Name: "minecraft:end_portal_frame", Properties: map[string]string{"facing": facing, "eye": "false"}})
		}
	}
	root.fill(px-1, startY-1, pz-1, px+1, startY-1, pz+1, SurfaceBlock{Name: "minecraft:lava"})
	// 传送门房间后方的银鱼刷怪笼（原版 stronghold 的 portal room spawner）。
	root.setEntity(px, startY+1, pz+4, SurfaceBlock{Name: "minecraft:spawner"},
		GeneratedBlockEntity{Type: "minecraft:spawner", SpawnerEntity: "minecraft:silverfish", SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800, Data: nbtCompound{"id": "minecraft:spawner"}})
	start := &structureStart{}
	strongholdPiece := root.piece("minecraft:stronghold", [3]int{startX, startY, startZ})
	// Stronghold 的 structure JSON 使用 terrain_adaptation=minecraft:bury，
	// 专用生成器必须把该值带入片段，Beardifier 才会纳入要塞。
	strongholdPiece.terrainAdaptation = "minecraft:bury"
	start.pieces = append(start.pieces, strongholdPiece)
	return start
}
