//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"math/bits"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/registry"
)

func parseFeatureHeightProvider(raw json.RawMessage) (featureHeightProvider, error) {
	var encoded struct {
		Type    string          `json:"type"`
		Minimum json.RawMessage `json:"min_inclusive"`
		Maximum json.RawMessage `json:"max_inclusive"`
		Plateau int             `json:"plateau"`
		Inner   int             `json:"inner"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return featureHeightProvider{}, err
	}
	minimum, err := parseHeightAnchor(encoded.Minimum)
	if err != nil {
		return featureHeightProvider{}, err
	}
	maximum, err := parseHeightAnchor(encoded.Maximum)
	if err != nil {
		return featureHeightProvider{}, err
	}
	return featureHeightProvider{
		kind:    qualify(encoded.Type),
		minimum: minimum,
		maximum: maximum,
		plateau: encoded.Plateau,
		inner:   encoded.Inner,
	}, nil
}

// applyFeatures 执行区块的 generation steps。当前已实现矿石与部分树木；
// 未实现的地物/placement 会被标记为 unsupported 并跳过。

// featureAllowedAt 实现原版 BiomeFilter：只在当前方块群系确实包含该
// placed feature 时继续。中心区块的 3×3 群系集合会包含邻区丛林/河流等，
// 如果不做此过滤，邻区群系的高大树木会被错误生成到森林/平原中心。
func (r *Router) featureAllowedAt(feature string, biomes *BiomeSource, position featurePosition) bool {
	if r.features == nil || biomes == nil {
		return true
	}
	allowed := r.features.featureBiomes[feature]
	if len(allowed) == 0 {
		// 该 placed feature 不在任何群系列表里（或按 configured 名传入）：
		// 没有限制信息，保持放行以兼容旧行为。
		return true
	}
	// 原版 BiomeFilter 通过 LevelSimulatedReader.getBiome → BiomeManager 取
	// 带模糊偏移的群系，而不是直接的 quart 网格群系。
	_, ok := allowed[biomes.FuzzyBiomeAt(position.x, position.y, position.z)]
	return ok
}

func (r *Router) applyFeatures(chunk *GeneratedChunk, biomes *BiomeSource) {
	r.applyFeaturesWithPrior(chunk, biomes, nil)
}

var overlayMapPool = sync.Pool{
	New: func() any {
		return make(map[biomeKey]uint16, 256)
	},
}

func acquireOverlayMap() map[biomeKey]uint16 {
	return overlayMapPool.Get().(map[biomeKey]uint16)
}

func releaseOverlayMap(m map[biomeKey]uint16) {
	if m == nil || len(m) > 16384 {
		return
	}
	clear(m)
	overlayMapPool.Put(m)
}

var colMaskPool = sync.Pool{
	New: func() any {
		return new([3][3][256]uint32)
	},
}

func acquireColMask() *[3][3][256]uint32 {
	return colMaskPool.Get().(*[3][3][256]uint32)
}

func releaseColMask(m *[3][3][256]uint32) {
	if m == nil {
		return
	}
	*m = [3][3][256]uint32{}
	colMaskPool.Put(m)
}

func (w *featureWorld) release() {
	releaseOverlayMap(w.overlay)
	w.overlay = nil
	releaseColMask(w.overlayColMask)
	w.overlayColMask = nil
	w.overlaySecMask = [3][3]uint32{}
	releaseColMask(w.priorColMask)
	w.priorColMask = nil
	w.priorSecMask = [3][3]uint32{}
}

func (r *Router) applyFeaturesWithPrior(chunk *GeneratedChunk, biomes *BiomeSource, prior map[biomeKey]uint16) {
	if !r.biomeFeaturesEnabled || r.features == nil {
		return
	}
	if len(r.features.featureSteps) == 0 {
		return
	}
	// 原版 applyBiomeDecoration 收集中心区块周围 3×3 区块内全部
	// 4×4×4 section 群系，再用全局 FeatureSorter 顺序筛选本 step 的
	// feature index，并按升序执行。
	//
	// 注意：原版传入 setDecorationSeed 的是 SectionPos.origin() 的方块坐标
	// （区块最小方块 x/z，即 chunkX*16/chunkZ*16），不是区块坐标。只有
	// 区块 (0,0) 两者相同，其它区块会直接得到不同的 decoration seed。
	present := r2103AcquirePresentMap()
	defer r2103ReleasePresentMap(present)
	r.r2103CollectFeatureBiomesInto(present, chunk, biomes)
	random := newFeatureWorldgenRandom()
	decorationSeed := random.setDecorationSeed(r.seed, chunk.MinX, chunk.MinZ)
	world := r.newFeatureWorld(chunk)
	world.setPrior(prior)
	defer func() {
		if world != nil {
			world.release()
		}
	}()
	var structsByStep map[int][]chunkStructureEntry
	var structureRandoms map[string]*legacyRandom
	if r.structuresEnabled {
		structsByStep = r.collectChunkStructuresByStep(chunk, biomes)
		if len(structsByStep) > 0 {
			structureRandoms = r2103AcquireStructRandoms()
			defer r2103ReleaseStructRandoms(structureRandoms)
		}
	}
	var indicesBuf [64]int
	indices := indicesBuf[:0]
	var inlineBuf [16]chunkStructureEntry
	for step, order := range r.features.featureSteps {
		if step == 4 || step == 7 {
			if entries := structsByStep[step]; len(entries) > 0 {
				inlineEntries := inlineBuf[:0]
				for _, entry := range entries {
					if isInlineStepStructure(entry) {
						if inlineEntries == nil {
							inlineEntries = make([]chunkStructureEntry, 0, len(entries))
						}
						inlineEntries = append(inlineEntries, entry)
					}
				}
				if len(inlineEntries) > 0 {
					world = r.placeChunkStructuresForStep(chunk, biomes, inlineEntries, decorationSeed, structureRandoms, world, r.beardEnabled)
				}
			}
		}
		indices = indices[:0]
		for biome := range present {
			steps := r.features.biomeFeatures[biome]
			if step >= len(steps) {
				continue
			}
			for _, name := range steps[step] {
				index, ok := order.index[name]
				if !ok {
					index, ok = order.index[qualify(name)]
				}
				if ok {
					indices = append(indices, index)
				}
			}
		}
		sort.Ints(indices)
		last := -1
		for _, index := range indices {
			if index == last {
				continue
			}
			last = index
			name := order.names[index]
			if r.featureAllow != nil && !r.featureAllow(name) {
				continue
			}
			placed, ok := r.features.placed[name]
			if !ok || !placed.supported || !placed.hasRuntime() {
				continue
			}
			random.setFeatureSeed(decorationSeed, index+r.featureIndexOffset, step)
			r.applyPlacedFeature(chunk, world, random.legacyRandom, placed, biomes)
		}
	}
	// 标记该区块已经执行过地物；computeFeatureResult 会据此避免把
	// 已带地物的区块写入基础地形缓存。
	chunk.featuresApplied = true
}

// collectFeatureBiomes 收集中心区块周围 3×3 区块内所有 section 的群系。
// 与原版 ChunkAccess.getSections → BiomeManager 的 4×4×4 采样一致。
// clearBiomeSetCache 释放跨会话共享的群系集合；只在空闲释放时调用。
func (f *featureRegistry) clearBiomeSetCache() {
	f.biomeSetMu.Lock()
	f.biomeSetCache = nil
	f.biomeSetOrder = nil
	f.biomeSetMu.Unlock()
}

var r2103PresentMapPool = sync.Pool{
	New: func() any {
		return make(map[string]struct{}, 32)
	},
}

func r2103AcquirePresentMap() map[string]struct{} {
	return r2103PresentMapPool.Get().(map[string]struct{})
}

func r2103ReleasePresentMap(m map[string]struct{}) {
	if m == nil || len(m) > 256 {
		return
	}
	clear(m)
	r2103PresentMapPool.Put(m)
}

func (r *Router) r2103CollectFeatureBiomesInto(present map[string]struct{}, chunk *GeneratedChunk, biomes *BiomeSource) {
	for chunkX := chunk.ChunkX - 1; chunkX <= chunk.ChunkX+1; chunkX++ {
		for chunkZ := chunk.ChunkZ - 1; chunkZ <= chunk.ChunkZ+1; chunkZ++ {
			for biome := range r.chunkBiomeSet(chunkX, chunkZ, chunk.MinY, chunk.Height, biomes) {
				present[biome] = struct{}{}
			}
		}
	}
}

func (r *Router) collectFeatureBiomes(chunk *GeneratedChunk, biomes *BiomeSource) map[string]struct{} {
	present := make(map[string]struct{}, 32)
	r.r2103CollectFeatureBiomesInto(present, chunk, biomes)
	return present
}

// chunkBiomeSet 缓存单个区块全部 section 的 4×4×4 群系集合，等价于原版
// ChunkAccess.getSections() 后逐 section 读取 biome container。
// 3×3 邻域复用后，每个区块只完整采样一次。
func (r *Router) chunkBiomeSet(chunkX, chunkZ, minY, height int, biomes *BiomeSource) map[string]struct{} {
	key := chunkCoord{x: chunkX, z: chunkZ}
	if cached, ok := r.biomeSetCache[key]; ok {
		return cached
	}
	if r.features != nil {
		r.features.biomeSetMu.Lock()
		cached := r.features.biomeSetCache[key]
		r.features.biomeSetMu.Unlock()
		if cached != nil {
			return cached
		}
	}
	if len(r.biomeSetCache) > 1024 {
		r.biomeSetCache = make(map[chunkCoord]map[string]struct{}, 1024)
	}
	set := make(map[string]struct{}, 16)
	firstQuartY := minY >> 2
	lastQuartY := (minY + height - 1) >> 2
	// 外层遍历 (quartX, quartZ)、内层遍历 quartY：同一列复用 2D 气候缓存与
	// R-树 lastLeaf 提示，避免重复求值 2D 气候噪声。
	var lastBiome string
	for quartX := 0; quartX < 4; quartX++ {
		qx := chunkX*4 + quartX
		for quartZ := 0; quartZ < 4; quartZ++ {
			qz := chunkZ*4 + quartZ
			for quartY := firstQuartY; quartY <= lastQuartY; quartY++ {
				b := biomes.BiomeAt(qx, quartY, qz)
				if b != lastBiome {
					lastBiome = b
					set[b] = struct{}{}
				}
			}
		}
	}
	r.biomeSetCache[key] = set
	if r.features != nil {
		r.features.biomeSetMu.Lock()
		if r.features.biomeSetCache == nil {
			r.features.biomeSetCache = make(map[chunkCoord]map[string]struct{}, 2048)
		}
		r.features.biomeSetCache[key] = set
		r.features.biomeSetOrder = append(r.features.biomeSetOrder, key)
		const sharedBiomeSetLimit = 4096
		if len(r.features.biomeSetOrder) > sharedBiomeSetLimit {
			oldest := r.features.biomeSetOrder[0]
			n := copy(r.features.biomeSetOrder, r.features.biomeSetOrder[1:])
			r.features.biomeSetOrder = r.features.biomeSetOrder[:n]
			delete(r.features.biomeSetCache, oldest)
		}
		r.features.biomeSetMu.Unlock()
	}
	return set
}

type featurePosition struct {
	x, y, z int
}

// featureWorld 是地物执行时的 WorldGenRegion 视图：中心区块是 source，
// 周围 3×3 区块按需生成只含基础地形（密度/含水层/表面/雕刻器）的区块，
// 用于读取越界位置的方块。越界写入只记录到 source.capture，不回写邻区块的
// 基础地形，避免区块以后作为中心时重复叠加地物。
//
// 原版 OreFeature 会在 WorldGenRegion 的 3×3 范围内放置矿石，中心区块自己
// 的矿脉可以延伸到相邻区块；只在中心区块内裁切会丢失这些方块。
type featureChunkView interface {
	BlockAt(x, y, z int) SurfaceBlock
	BlockIDAt(x, y, z int) uint16
	OceanFloorHeight(x, z int) int
	OceanFloorHeights() *[256]int
	SurfaceHeights() *[256]int
}

type featureWorld struct {
	router *Router
	source *GeneratedChunk
	// overlay 记录地物写入邻区块 3×3 范围的方块（打包坐标 + 驻留 uint16 ID，
	// 零 GC 指针）。WorldGenRegion 的写入对后续同批地物可见；邻区块基础地形
	// 本身不能修改，只用 overlay 覆盖读取。
	overlay map[biomeKey]uint16
	// prior 是中心区块地物执行前，按顺序生成的更早邻区地物写入覆盖层；
	// 只参与读取，中心区块自己的写入通过 overlay 覆盖它。
	prior map[biomeKey]uint16
	// overlayColMask / priorColMask 按 3×3 区块 × 256 列 × Y-section（每 bit 对应
	// 1×16×1 列段）标记存在写入的坐标，比按 16×16×16 段粒度精确 256 倍，
	// 让 99%+ 的 BlockAt/BlockIDAt 在命中矿石/植被热路径时直接跳过 map 查找。
	overlaySecMask [3][3]uint32
	priorSecMask   [3][3]uint32
	overlayColMask *[3][3][256]uint32
	priorColMask   *[3][3][256]uint32
	// chunks 是中心区块 3×3 邻域的固定槽位（dx/dz 各 -1..1）。
	// 地物高度/海洋底面查询非常频繁，用数组避免每次 hash map 查找。
	// 邻域快照使用紧凑 baseChunk；中心区块仍使用可修改的 GeneratedChunk。
	chunks [3][3]featureChunkView
	// oceans 缓存每个邻域区块的 OCEAN_FLOOR_WG 高度数组，避免矿石的
	// validColumn 循环反复经过接口和缓存查找。
	oceans [3][3]*[256]int
	// surfaces 是 WORLD_SURFACE_WG 高度数组（源区块在地物执行前冻结快照）。
	surfaces [3][3]*[256]int
}

func (r *Router) newFeatureWorld(source *GeneratedChunk) *featureWorld {
	world := &featureWorld{router: r, source: source, overlay: acquireOverlayMap()}
	world.chunks[1][1] = source
	// 高度图在整个地物阶段保持地物前快照；海草/海带写入不能反过来
	// 抬高 OCEAN_FLOOR，否则 count 会在同一列叠出多层植物。
	baseOceans := *source.OceanFloorHeights()
	world.oceans[1][1] = &baseOceans
	baseSurfaces := *source.SurfaceHeights()
	world.surfaces[1][1] = &baseSurfaces
	return world
}

func (w *featureWorld) chunkSlot(x, z int) (int, int, bool) {
	dx := (x >> 4) - w.source.ChunkX
	dz := (z >> 4) - w.source.ChunkZ
	if dx < -1 || dx > 1 || dz < -1 || dz > 1 {
		return 0, 0, false
	}
	return dx + 1, dz + 1, true
}

func (w *featureWorld) coversChunk(x, z int) bool {
	return absInt((x>>4)-w.source.ChunkX) <= 1 && absInt((z>>4)-w.source.ChunkZ) <= 1
}

func (w *featureWorld) chunkAt(x, z int) featureChunkView {
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return nil
	}
	if chunk := w.chunks[sx][sz]; chunk != nil {
		return chunk
	}
	key := chunkCoord{x: x >> 4, z: z >> 4}
	chunk := w.router.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
		generated, _, err := w.router.generateBaseChunk(key.x, key.z)
		if err != nil {
			return nil
		}
		return generated
	})
	w.chunks[sx][sz] = chunk
	if chunk != nil {
		w.oceans[sx][sz] = chunk.OceanFloorHeights()
		w.surfaces[sx][sz] = chunk.SurfaceHeights()
	}
	return chunk
}

func (w *featureWorld) InRange(x, y, z int) bool {
	if y < w.source.MinY || y >= w.source.MinY+w.source.Height {
		return false
	}
	return w.coversChunk(x, z)
}

func (w *featureWorld) setPrior(prior map[biomeKey]uint16) {
	w.prior = prior
	w.priorSecMask = [3][3]uint32{}
	if w.priorColMask != nil {
		releaseColMask(w.priorColMask)
		w.priorColMask = nil
	}
	if len(prior) == 0 {
		return
	}
	mask := acquireColMask()
	w.priorColMask = mask
	minY := w.source.MinY
	maxY := minY + w.source.Height
	for key := range prior {
		x, y, z := unpackBiomeKey(key)
		if y < minY || y >= maxY {
			continue
		}
		if sx, sz, ok := w.chunkSlot(x, z); ok {
			col := ((z & 15) << 4) | (x & 15)
			bit := uint32(1) << uint((y-minY)>>4)
			mask[sx][sz][col] |= bit
			w.priorSecMask[sx][sz] |= bit
		}
	}
}

func (w *featureWorld) markOverlay(sx, sz, x, y, z int, minY int) {
	if w.overlayColMask == nil {
		w.overlayColMask = acquireColMask()
	}
	col := ((z & 15) << 4) | (x & 15)
	bit := uint32(1) << uint((y-minY)>>4)
	w.overlayColMask[sx][sz][col] |= bit
	w.overlaySecMask[sx][sz] |= bit
}

func (w *featureWorld) BlockAt(x, y, z int) SurfaceBlock {
	minY := w.source.MinY
	if y < minY || y >= minY+w.source.Height {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return SurfaceBlock{Name: "minecraft:air"}
	}
	yBit := uint32(1) << uint((y-minY)>>4)
	var oMask, pMask uint32
	if (w.overlaySecMask[sx][sz] & yBit) != 0 {
		oMask = w.overlayColMask[sx][sz][((z&15)<<4)|(x&15)] & yBit
	}
	if (w.priorSecMask[sx][sz] & yBit) != 0 {
		pMask = w.priorColMask[sx][sz][((z&15)<<4)|(x&15)] & yBit
	}
	if (oMask | pMask) != 0 {
		key := makeBiomeKey(x, y, z)
		if oMask != 0 {
			if id, ok := w.overlay[key]; ok {
				return SurfaceBlockByID(id)
			}
		}
		if pMask != 0 {
			if id, ok := w.prior[key]; ok {
				return SurfaceBlockByID(id)
			}
		}
	}
	if sx == 1 && sz == 1 {
		return w.source.BlockAt(x, y, z)
	}
	chunk := w.chunks[sx][sz]
	if chunk == nil {
		chunk = w.chunkAt(x, z)
		if chunk == nil {
			return SurfaceBlock{Name: "minecraft:air"}
		}
	}
	return chunk.BlockAt(x, y, z)
}

func (w *featureWorld) BlockIDAt(x, y, z int) uint16 {
	minY := w.source.MinY
	if y < minY || y >= minY+w.source.Height {
		return blockIDAir
	}
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return blockIDAir
	}
	yBit := uint32(1) << uint((y-minY)>>4)
	var oMask, pMask uint32
	if (w.overlaySecMask[sx][sz] & yBit) != 0 {
		oMask = w.overlayColMask[sx][sz][((z&15)<<4)|(x&15)] & yBit
	}
	if (w.priorSecMask[sx][sz] & yBit) != 0 {
		pMask = w.priorColMask[sx][sz][((z&15)<<4)|(x&15)] & yBit
	}
	if (oMask | pMask) != 0 {
		key := makeBiomeKey(x, y, z)
		if oMask != 0 {
			if id, ok := w.overlay[key]; ok {
				return id
			}
		}
		if pMask != 0 {
			if id, ok := w.prior[key]; ok {
				return id
			}
		}
	}
	if sx == 1 && sz == 1 {
		return w.source.BlockIDAt(x, y, z)
	}
	chunk := w.chunks[sx][sz]
	if chunk == nil {
		chunk = w.chunkAt(x, z)
		if chunk == nil {
			return blockIDAir
		}
	}
	return chunk.BlockIDAt(x, y, z)
}

func (w *featureWorld) SetBlockID(x, y, z int, id uint16) {
	minY := w.source.MinY
	if y < minY || y >= minY+w.source.Height {
		return
	}
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return
	}
	if sx != 1 || sz != 1 {
		w.overlay[makeBiomeKey(x, y, z)] = id
		w.markOverlay(sx, sz, x, y, z, minY)
	} else if yBit := uint32(1) << uint((y-minY)>>4); (w.priorSecMask[1][1] & yBit) != 0 {
		col := ((z & 15) << 4) | (x & 15)
		if (w.priorColMask[1][1][col] & yBit) != 0 {
			key := makeBiomeKey(x, y, z)
			if _, ok := w.prior[key]; ok {
				w.overlay[key] = id
				w.markOverlay(1, 1, x, y, z, minY)
			}
		}
	}
	w.source.SetBlockID(x, y, z, id)
}

func (w *featureWorld) SetBlock(x, y, z int, block SurfaceBlock) {
	minY := w.source.MinY
	if y < minY || y >= minY+w.source.Height || !w.coversChunk(x, z) {
		return
	}
	w.SetBlockID(x, y, z, internBlock(block))
}

// ColumnHeightmap 在 featureWorld 的 3×3 视图中按列查询动态高度图，直接从该列
// 最高非空气方块（源区块 heights / 邻区 SurfaceHeight 与 overlay/prior 最高段之大者）
// 向下扫描，并用 blockTreeMeta 避免逐格解码 SurfaceBlock 与重复查表。
func (w *featureWorld) ColumnHeightmap(x, z int, kind string) int {
	minY := w.source.MinY
	switch kind {
	case "OCEAN_FLOOR_WG":
		return w.OceanFloorHeight(x, z)
	case "WORLD_SURFACE_WG":
		return w.SurfaceHeight(x, z)
	}
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return minY - 1
	}
	col := ((z & 15) << 4) | (x & 15)
	maxY := minY + w.source.Height - 1
	var oColMask, pColMask uint32
	if w.overlaySecMask[sx][sz] != 0 {
		oColMask = w.overlayColMask[sx][sz][col]
	}
	if w.priorSecMask[sx][sz] != 0 {
		pColMask = w.priorColMask[sx][sz][col]
	}
	var top int
	var view featureChunkView
	if sx == 1 && sz == 1 {
		top = w.source.heights[col]
	} else {
		view = w.chunks[sx][sz]
		if view == nil {
			view = w.chunkAt(x, z)
		}
		if surf := w.surfaces[sx][sz]; surf != nil {
			top = surf[col]
		} else if view != nil {
			if sh := view.SurfaceHeights(); sh != nil {
				w.surfaces[sx][sz] = sh
				top = sh[col]
			} else {
				top = maxY
			}
		} else {
			top = minY - 1
		}
	}
	if combined := oColMask | pColMask; combined != 0 {
		if hi := minY + bits.Len32(combined)*16 - 1; hi > top {
			top = hi
		}
	}
	if top > maxY {
		top = maxY
	}
	if top < minY {
		return minY - 1
	}
	if sx == 1 && sz == 1 && (oColMask|pColMask) == 0 {
		blocks := w.source.blocks
		for y := top; y >= minY; y-- {
			id := blocks[(y-minY)*256+col]
			if id == blockIDAir {
				continue
			}
			if heightmapMatchesID(id, kind) {
				return y
			}
		}
		return minY - 1
	}
	for y := top; y >= minY; y-- {
		yBit := uint32(1) << uint((y-minY)>>4)
		var id uint16
		found := false
		if (oColMask & yBit) != 0 {
			if oid, ok := w.overlay[makeBiomeKey(x, y, z)]; ok {
				id = oid
				found = true
			}
		}
		if !found && (pColMask&yBit) != 0 {
			if pid, ok := w.prior[makeBiomeKey(x, y, z)]; ok {
				id = pid
				found = true
			}
		}
		if !found {
			if sx == 1 && sz == 1 {
				id = w.source.blocks[(y-minY)*256+col]
			} else if view != nil {
				id = view.BlockIDAt(x, y, z)
			}
		}
		if id == blockIDAir {
			continue
		}
		if heightmapMatchesID(id, kind) {
			return y
		}
	}
	return minY - 1
}

func heightmapMatchesID(id uint16, kind string) bool {
	meta := getBlockTreeMeta(id)
	switch kind {
	case "OCEAN_FLOOR", "OCEAN_FLOOR_WG":
		return meta.isOceanFloorSolid
	case "MOTION_BLOCKING":
		return meta.isOceanFloorSolid || meta.hasFluid
	case "MOTION_BLOCKING_NO_LEAVES":
		return (meta.isOceanFloorSolid || meta.hasFluid) && !meta.isLeaf
	default:
		return !meta.isAir
	}
}

// AnyOceanFloorAtLeast 在矩形范围内查找是否存在高度 >= threshold 的列。
// 矿石放置的 validColumn 只需要这个布尔判断；按区块批量读取高度数组，
// 先扫已物化槽位（尤其是中心区块），命中即返回，避免为必然通过的地下
// 矿石提前物化未访问的邻区基础地形。
func (w *featureWorld) AnyOceanFloorAtLeast(x1, z1, x2, z2, threshold int) bool {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if z1 > z2 {
		z1, z2 = z2, z1
	}
	chunkX1, chunkX2 := x1>>4, x2>>4
	chunkZ1, chunkZ2 := z1>>4, z2>>4
	hasUnloaded := false
	for cz := chunkZ1; cz <= chunkZ2; cz++ {
		for cx := chunkX1; cx <= chunkX2; cx++ {
			sx, sz, ok := w.chunkSlot(cx<<4, cz<<4)
			if !ok {
				continue
			}
			heights := w.oceans[sx][sz]
			if heights == nil {
				hasUnloaded = true
				continue
			}
			startX, endX := max(x1, cx<<4), min(x2, (cx<<4)+15)
			startZ, endZ := max(z1, cz<<4), min(z2, (cz<<4)+15)
			for z := startZ; z <= endZ; z++ {
				row := (z & 15) * 16
				for x := startX; x <= endX; x++ {
					if heights[row+(x&15)] >= threshold {
						return true
					}
				}
			}
		}
	}
	if !hasUnloaded {
		return false
	}
	for cz := chunkZ1; cz <= chunkZ2; cz++ {
		for cx := chunkX1; cx <= chunkX2; cx++ {
			sx, sz, ok := w.chunkSlot(cx<<4, cz<<4)
			if !ok || w.oceans[sx][sz] != nil {
				continue
			}
			if w.chunkAt(cx<<4, cz<<4) == nil {
				continue
			}
			heights := w.oceans[sx][sz]
			if heights == nil {
				continue
			}
			startX, endX := max(x1, cx<<4), min(x2, (cx<<4)+15)
			startZ, endZ := max(z1, cz<<4), min(z2, (cz<<4)+15)
			for z := startZ; z <= endZ; z++ {
				row := (z & 15) * 16
				for x := startX; x <= endX; x++ {
					if heights[row+(x&15)] >= threshold {
						return true
					}
				}
			}
		}
	}
	return false
}

func (w *featureWorld) OceanFloorHeight(x, z int) int {
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return w.source.MinY - 1
	}
	heights := w.oceans[sx][sz]
	if heights == nil {
		chunk := w.chunkAt(x, z)
		if chunk == nil {
			return w.source.MinY - 1
		}
		heights = w.oceans[sx][sz]
		if heights == nil {
			return w.source.MinY - 1
		}
	}
	chunkX := x >> 4
	chunkZ := z >> 4
	return heights[(z-chunkZ*16)*16+(x-chunkX*16)]
}

func (w *featureWorld) SurfaceHeight(x, z int) int {
	sx, sz, ok := w.chunkSlot(x, z)
	if !ok {
		return w.source.MinY - 1
	}
	heights := w.surfaces[sx][sz]
	if heights == nil {
		chunk := w.chunkAt(x, z)
		if chunk == nil {
			return w.source.MinY - 1
		}
		heights = w.surfaces[sx][sz]
		if heights == nil {
			return w.source.MinY - 1
		}
	}
	chunkX := x >> 4
	chunkZ := z >> 4
	return heights[(z-chunkZ*16)*16+(x-chunkX*16)]
}

// applyPlacedFeature 按原版 PlacedFeature.placeWithContext 的惰性 Stream 语义
// 逐个最终位置执行 placement 修饰器，并在每个位置走完整条修饰器链后立刻放置
// 地物。原版用 Stream.flatMap + forEach，count / in_square / height_range 的
// 随机数消耗与地物自身的随机数消耗是交错进行的；先算完所有位置再放置会从
// 第二个位置起把随机流错位。
func (r *Router) applyPlacedFeature(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, placed placedFeature, biomes *BiomeSource) {
	r.applyPlacedFeatureFrom(chunk, world, random, placed, biomes,
		featurePosition{x: chunk.MinX, y: 0, z: chunk.MinZ})
}

func (r *Router) applyPlacedFeatureFrom(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	placed placedFeature, biomes *BiomeSource, origin featurePosition) {
	var apply func(index int, position featurePosition)
	apply = func(index int, position featurePosition) {
		if index >= len(placed.placements) {
			// 原版 forEach 无条件调用 Feature.place：即使高度在建造范围外，
			// 地物内部仍会先消费随机数再决定是否写入。若在这里按 y 裁切，
			// 后续位置的随机流会错位（典型：高度范围低于世界底部的矿石）。
			if placed.ore != nil || placed.geode != nil ||
				(position.y >= chunk.MinY && position.y < chunk.MinY+chunk.Height) {
				r.placePlacedFeatureAt(chunk, world, random, placed, position)
			}
			return
		}
		modifier := placed.placements[index]
		if !modifier.supported {
			return
		}
		switch modifier.kind {
		case "minecraft:count":
			count := modifier.count.sample(random)
			for n := 0; n < count; n++ {
				apply(index+1, position)
			}
		case "minecraft:noise_based_count":
			count := noiseBasedCount(position.x, position.y, position.z, modifier)
			for n := 0; n < count; n++ {
				apply(index+1, position)
			}
		case "minecraft:noise_threshold_count":
			count := noiseThresholdCount(position.x, position.z, modifier)
			for n := 0; n < count; n++ {
				apply(index+1, position)
			}
		case "minecraft:in_square":
			position.x += random.nextIntBounded(16)
			position.z += random.nextIntBounded(16)
			apply(index+1, position)
		case "minecraft:height_range":
			position.y = modifier.height.sample(random, r.setting)
			apply(index+1, position)
		case "minecraft:heightmap":
			position.y = treeViewHeightmap(chunk, world, position.x, position.z, modifier.heightmap) + 1
			apply(index+1, position)
		case "minecraft:surface_water_depth_filter":
			// 原版 SurfaceWaterDepthFilter：
			// WORLD_SURFACE - OCEAN_FLOOR <= max_water_depth。
			oceanFloor := treeViewHeightmap(chunk, world, position.x, position.z, "OCEAN_FLOOR")
			worldSurface := treeViewHeightmap(chunk, world, position.x, position.z, "WORLD_SURFACE")
			if worldSurface-oceanFloor <= modifier.maxWaterDepth {
				apply(index+1, position)
			}
		case "minecraft:rarity_filter":
			// 原版 RarityFilterPlacementModifier 使用 nextFloat() < 1/chance，
			// 不是 nextInt(chance)==0；后者既改变概率，也会让随机流错位。
			if modifier.chance > 0 && random.nextFloat() < 1/float32(modifier.chance) {
				apply(index+1, position)
			}
		case "minecraft:environment_scan":
			// 原版 EnvironmentScanPlacement（fel）：先检查起点 allowed_search_condition，
			// 然后每轮**先检查当前位置** target_condition，再沿 direction 移动一格；
			// 移动后仅检查世界垂直范围与 allowed，不检查水平范围。旧实现在循环里
			// 先移动再检查 target，导致起点本身满足 target 时整体偏移一格（湖泊等）。
			matches := func(p featurePosition) bool {
				return modifier.predicate == nil || r.blockPredicateMatchesAt(chunk, world, modifier.predicate, p.x, p.y, p.z)
			}
			if modifier.allowed != nil && !r.blockPredicateMatchesAt(chunk, world, modifier.allowed, position.x, position.y, position.z) {
				return
			}
			dx, dy, dz := directionDelta(modifier.direction)
			for step := 0; step < modifier.maxSteps; step++ {
				if matches(position) {
					apply(index+1, position)
					return
				}
				position.x += dx
				position.y += dy
				position.z += dz
				if position.y < chunk.MinY || position.y >= chunk.MinY+chunk.Height {
					return
				}
				if modifier.allowed != nil && !r.blockPredicateMatchesAt(chunk, world, modifier.allowed, position.x, position.y, position.z) {
					break
				}
			}
			if matches(position) {
				apply(index+1, position)
			}
		case "minecraft:surface_relative_threshold_filter":
			// 原版 SurfaceRelativeThresholdFilter 使用 PlacementContext.getHeight，
			// 即 WorldGenRegion.getHeight = 高度图顶端 + 1（first available）。
			height := treeViewHeightmap(chunk, world, position.x, position.z, modifier.heightmap) + 1
			if modifier.thresholdMin != nil && position.y < height+*modifier.thresholdMin {
				return
			}
			if modifier.thresholdMax != nil && position.y > height+*modifier.thresholdMax {
				return
			}
			apply(index+1, position)
		case "minecraft:count_on_every_layer":
			// CountOnEveryLayerPlacement 在返回 Stream 前已经把所有层的随机数
			// 消耗完，因此先完整生成输出，再逐个交给下游；注意原版 fej.java 的
			// for (int i = 0; i < this.count.sample(random); i++) 每次迭代都采样 count。
			var nextBuf [32]featurePosition
			next := nextBuf[:0]
			layer := 0
			for {
				found := false
				for n := 0; n < modifier.count.sample(random); n++ {
					px := position.x + random.nextIntBounded(16)
					pz := position.z + random.nextIntBounded(16)
					py := countOnEveryLayerY(chunk, world, px, pz, layer)
					if py != math.MinInt {
						next = append(next, featurePosition{x: px, y: py, z: pz})
						found = true
					}
				}
				if !found {
					break
				}
				layer++
			}
			for _, out := range next {
				apply(index+1, out)
			}
		case "minecraft:fixed_placement":
			for _, fixed := range modifier.positions {
				if fixed[0] >= chunk.MinX && fixed[0] < chunk.MinX+16 && fixed[2] >= chunk.MinZ && fixed[2] < chunk.MinZ+16 {
					apply(index+1, featurePosition{x: fixed[0], y: fixed[1], z: fixed[2]})
				}
			}
		case "minecraft:random_offset":
			position.x += modifier.xzSpread.sample(random)
			position.z += modifier.xzSpread.sample(random)
			position.y += modifier.ySpread.sample(random)
			apply(index+1, position)
		case "minecraft:block_predicate_filter":
			if r.blockPredicateMatchesAt(chunk, world, modifier.predicate, position.x, position.y, position.z) {
				apply(index+1, position)
			}
		case "minecraft:biome":
			if biomes != nil && !r.featureAllowedAt(placed.name, biomes, position) {
				return
			}
			apply(index+1, position)
		default:
			return
		}
	}
	apply(0, origin)
}

func (r *Router) placePlacedFeatureAt(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, placed placedFeature, position featurePosition) {
	switch {
	case placed.ore != nil:
		r.placeOre(world, random, *placed.ore, position.x, position.y, position.z)
	case placed.tree != nil:
		r.placeTree(chunk, world, random, *placed.tree, position.x, position.y, position.z)
	case placed.selector != nil:
		r.placeSelector(chunk, world, random, *placed.selector, position.x, position.y, position.z)
	case placed.patch != nil:
		r.placePatch(chunk, world, random, *placed.patch, position.x, position.y, position.z)
	case placed.simple != nil:
		r.placeSimpleAt(chunk, world, random, *placed.simple, position.x, position.y, position.z)
	case placed.spring != nil:
		r.placeSpringInWorld(chunk, world, *placed.spring, position.x, position.y, position.z)
	case placed.seagrass != nil:
		r.placeSeagrass(chunk, world, random, *placed.seagrass, position.x, position.y, position.z)
	case placed.lake != nil:
		r.placeLakeInWorld(chunk, world, random, *placed.lake, position.x, position.y, position.z)
	case placed.vegetation != nil:
		r.placeVegetationPatch(chunk, world, random, *placed.vegetation, position.x, position.y, position.z)
	case placed.pile != nil:
		r.placeBlockPile(chunk, world, random, *placed.pile, position.x, position.y, position.z)
	case placed.disk != nil:
		r.placeDiskInWorld(chunk, world, random, *placed.disk, position.x, position.y, position.z)
	case placed.bamboo != nil:
		r.placeBamboo(chunk, random, *placed.bamboo, position.x, position.y, position.z)
	case placed.kelp != nil:
		r.placeKelpInWorld(chunk, world, random, position.x, position.y, position.z)
	case placed.multiface != nil:
		r.placeMultifaceInWorld(chunk, world, random, *placed.multiface, position.x, position.y, position.z)
	case placed.fossil != nil:
		r.placeFossilInWorld(chunk, world, random, *placed.fossil, position.x, position.y, position.z)
	case placed.fallenTree != nil:
		r.placeFallenTreeInWorld(chunk, world, random, *placed.fallenTree, position.x, position.y, position.z)
	case placed.geode != nil:
		r.placeGeodeExactInWorld(world, chunk, random, *placed.geode, position.x, position.y, position.z)
	case placed.extra != nil:
		r.placeExtra(chunk, world, random, *placed.extra, position.x, position.y, position.z)
	}
}
func randomIntInclusive(random *legacyRandom, minimum, maximum int) int {
	if minimum >= maximum {
		return minimum
	}
	return minimum + random.nextIntBounded(maximum-minimum+1)
}

func countOnEveryLayerY(chunk *GeneratedChunk, world *featureWorld, x, z, layer int) int {
	if x < chunk.MinX || x >= chunk.MinX+16 || z < chunk.MinZ || z >= chunk.MinZ+16 {
		return math.MinInt
	}
	// 对应 CountOnEveryLayerPlacement.findOnGroundYPosition：
	// 从 MOTION_BLOCKING 高度图 firstAvailable 处向下扫描，把空气/水/岩浆
	// 之上的非基岩边界计为一层（岩浆块不算空层），返回该层上方一格的 y。
	top := treeViewHeightmap(chunk, world, x, z, "MOTION_BLOCKING")
	topY := top + 1
	previous := nfBlockAt(chunk, world, x, topY, z)
	prevEmpty := previous.IsAir() || previous.Name == "minecraft:water" || previous.Name == "minecraft:lava"
	seen := 0
	for y := topY; y >= chunk.MinY+1; y-- {
		current := nfBlockAt(chunk, world, x, y-1, z)
		currEmpty := current.IsAir() || current.Name == "minecraft:water" || current.Name == "minecraft:lava"
		if !currEmpty && prevEmpty && current.Name != "minecraft:bedrock" {
			if seen == layer {
				return y
			}
			seen++
		}
		prevEmpty = currEmpty
	}
	return math.MinInt
}

func noiseBasedCount(x, y, z int, modifier placementModifier) int {
	if modifier.noiseFactor == 0 {
		return 0
	}
	// 原版使用 Biome.BIOME_INFO_NOISE（PerlinSimplexNoise，seed 2345）的
	// 二维取值，坐标是 x/z；不是按 y 采样的 NormalNoise。
	value := biomeInfoNoise.Value(float64(x)/modifier.noiseFactor, float64(z)/modifier.noiseFactor, false)
	count := int(math.Ceil((value + modifier.noiseOffset) * float64(modifier.noiseToCountRatio)))
	if count < 0 {
		return 0
	}
	return count
}

func noiseThresholdCount(x, z int, modifier placementModifier) int {
	// NoiseThresholdCountPlacement（fer）使用 BIOME_INFO_NOISE，坐标除以固定因子 200。
	value := biomeInfoNoise.Value(float64(x)/200, float64(z)/200, false)
	if value < modifier.noiseLevel {
		return modifier.belowNoise
	}
	return modifier.aboveNoise
}

func directionDelta(direction string) (int, int, int) {
	switch direction {
	case "up":
		return 0, 1, 0
	case "north":
		return 0, 0, -1
	case "south":
		return 0, 0, 1
	case "west":
		return -1, 0, 0
	case "east":
		return 1, 0, 0
	default:
		return 0, -1, 0
	}
}

func chunkHeightmap(chunk *GeneratedChunk, x, z int, kind string) int {
	if x < chunk.MinX || x >= chunk.MinX+16 || z < chunk.MinZ || z >= chunk.MinZ+16 {
		return chunk.MinY - 1
	}
	// SetBlock 持续维护 WORLD_SURFACE_WG，所有高度谓词都可以从该列
	// 最高非空气方块开始扫描。地物会反复查询同一列，跳过上方空气层。
	top := chunk.heights[(z-chunk.MinZ)*16+x-chunk.MinX]
	switch kind {
	case "OCEAN_FLOOR", "OCEAN_FLOOR_WG", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES":
	default:
		return top
	}
	col := (z-chunk.MinZ)*16 + x - chunk.MinX
	minY := chunk.MinY
	blocks := chunk.blocks
	for y := top; y >= minY; y-- {
		id := blocks[(y-minY)*256+col]
		if id == blockIDAir {
			continue
		}
		if heightmapMatchesID(id, kind) {
			return y
		}
	}
	return chunk.MinY - 1
}

// heightmapOceanFloorSolid 对应原版 Heightmap.Types.OCEAN_FLOOR 的谓词：
// BlockStateBase.blocksMotion()——方块是否有碰撞形状（官方 euq$c =
// eog$a::d）。树叶、原木、泥土、石头都算；空气、水、岩浆、花草、雪层
// 不算。1.21.11 官方 worldtrace 证明树叶计入 OCEAN_FLOOR：树冠覆盖的
// 列高度是树冠顶，后续树的高度修饰器会把树直接叠在树冠上。
func heightmapOceanFloorSolid(block SurfaceBlock) bool {
	if block.IsAir() || block.HasFluid() {
		return false
	}
	state, ok := blockStateIDForPredicate(block)
	if !ok {
		// 注册表没有该状态时回退到“非空气非流体”。
		return true
	}
	// blocksMotion 是 legacy solid，不是碰撞形状：雪层/地毯有碰撞形状但
	// blocksMotion=false，蜘蛛网则相反。使用官方逐状态导出表。
	return registry.BlockStateBlocksMotion(state)
}

// solidRenderBlock 是 PlaceOnGroundDecorator 的地面谓词，对应官方
// BlockStateBase.isSolidRender()。它与 blocksMotion/碰撞形状都不同：
// 树叶、玻璃、台阶 blocksMotion=true 但 solidRender=false；石头/泥土为 true。
func solidRenderBlock(block SurfaceBlock) bool {
	state, ok := blockStateIDForPredicate(block)
	if !ok {
		return heightmapOceanFloorSolid(block)
	}
	return registry.BlockStateSolidRender(state)
}

// blockStateIDForPredicate 解析 SurfaceBlock 到注册表状态 ID，供碰撞/
// 渲染谓词使用。有属性状态的方块按属性解析（如雪层、含水方块）；
// 其余方块直接用默认状态（leaf_litter 等单状态方块在属性表里没有条目）。
func blockStateIDForPredicate(block SurfaceBlock) (uint16, bool) {
	if len(block.Properties) == 0 {
		// 无属性时直接取默认状态。树叶/雪层/台阶等有属性表的方块
		// 若走 BlockStateWithProps("") 会遍历全部状态后失败，再回退到
		// 默认状态；高度图扫描会因此多做一次无效查找。
		id, err := registry.BlockStateID(block.Name)
		return id, err == nil
	}
	if len(registry.BlockPropertyStates[block.Name]) > 0 {
		if id, ok := registry.BlockStateWithProps(block.Name, block.Properties); ok {
			return id, true
		}
		// SurfaceBlock 可能只带部分属性；回退到默认状态，而不是把整个
		// 方块当作无碰撞/无 motion。
	}
	id, err := registry.BlockStateID(block.Name)
	return id, err == nil
}

func isLeafBlock(name string) bool {
	return len(name) >= 7 && name[len(name)-7:] == "_leaves"
}

func (r *Router) blockPredicateMatches(chunk *GeneratedChunk, predicate *blockPredicate, x, y, z int) bool {
	return r.blockPredicateMatchesAt(chunk, nil, predicate, x, y, z)
}

// blockPredicateMatchesAt 是 blockPredicateMatches 的 WorldGenRegion 版本。
// patch 在区块边缘扩散时，谓词必须读取 3×3 邻域；只读中心区块会把邻域的
// 地面当成空气，即使 placeSimpleAt 已经支持跨区块写入也仍会提前拒绝。
func blockHasWaterFluid(block SurfaceBlock) bool {
	if block.IsWater() || block.Properties["waterlogged"] == "true" {
		return true
	}
	switch block.Name {
	case "minecraft:seagrass", "minecraft:tall_seagrass", "minecraft:kelp", "minecraft:kelp_plant", "minecraft:bubble_column":
		return true
	}
	return false
}

func (r *Router) blockPredicateMatchesAt(chunk *GeneratedChunk, world *featureWorld,
	predicate *blockPredicate, x, y, z int) bool {
	if predicate == nil {
		return true
	}
	block := treeViewBlockAt(chunk, world, x+predicate.offset[0], y+predicate.offset[1], z+predicate.offset[2])
	switch predicate.kind {
	case "minecraft:all_of":
		for _, child := range predicate.children {
			if !r.blockPredicateMatchesAt(chunk, world, child, x, y, z) {
				return false
			}
		}
		return true
	case "minecraft:any_of":
		for _, child := range predicate.children {
			if r.blockPredicateMatchesAt(chunk, world, child, x, y, z) {
				return true
			}
		}
		return false
	case "minecraft:not":
		return predicate.child == nil || !r.blockPredicateMatchesAt(chunk, world, predicate.child, x, y, z)
	case "minecraft:inside_world_bounds":
		return y >= chunk.MinY && y < chunk.MinY+chunk.Height && x >= chunk.MinX-15 && x < chunk.MinX+31 && z >= chunk.MinZ-15 && z < chunk.MinZ+31
	case "minecraft:would_survive":
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		if predicate.state == "minecraft:mangrove_propagule" {
			// 1.21.11 MangrovePropaguleBlock.canSurvive (hanging=false)：
			// 允许水下原点（block 可为水），仅要求下方为 #dirt、耕地或黏土；
			// 旧逻辑既拒绝水下红树，又把非 *_sapling 回退到“任意非空非流体”，
			// 导致红树在树叶/原木/石头上层层叠生。
			if below.Name == "minecraft:farmland" || below.Name == "minecraft:clay" {
				return true
			}
			if state, err := registry.BlockStateID(below.Name); err == nil {
				return registry.BlockTagContains("minecraft:dirt", state)
			}
			return false
		}
		if !block.IsAir() {
			return false
		}
		switch predicate.state {
		case "minecraft:cactus":
			// CactusBlock.canSurvive：下方必须是沙/红沙，且四个水平邻格
			// 不能是 blocksMotion 方块；旧的通用分支允许草/石头支撑，
			// 会让沙漠 patch 在非沙地面上生成仙人掌。
			if below.Name != "minecraft:sand" && below.Name != "minecraft:red_sand" {
				return false
			}
			for _, direction := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				if heightmapOceanFloorSolid(treeViewBlockAt(chunk, world, x+direction[0], y, z+direction[1])) {
					return false
				}
			}
			return true
		case "minecraft:sugar_cane":
			// SugarCaneBlock.canSurvive：下方为 #dirt、沙或红沙。
			if below.Name == "minecraft:sand" || below.Name == "minecraft:red_sand" {
				return true
			}
			if state, err := registry.BlockStateID(below.Name); err == nil {
				return registry.BlockTagContains("minecraft:dirt", state)
			}
			return false
		}
		if strings.HasSuffix(predicate.state, "_sapling") {
			// 原版 SaplingBlock.canSurvive：下方必须是 #dirt 或耕地。
			// 官方 worldtrace 证明树冠上的树苗不满足该谓词，随机选择器
			// 的默认树因此被拒绝（block_predicate_filter）。
			if below.Name == "minecraft:farmland" {
				return true
			}
			if state, err := registry.BlockStateID(below.Name); err == nil {
				return registry.BlockTagContains("minecraft:dirt", state)
			}
			return false
		}
		return !below.IsAir() && !below.HasFluid()
	case "minecraft:matching_blocks":
		if predicate.block != "" && (predicate.block == block.Name || qualify(predicate.block) == block.Name) {
			return true
		}
		for _, name := range predicate.blocks {
			if name == block.Name || qualify(name) == block.Name {
				return true
			}
		}
		return false
	case "minecraft:matching_block_tag":
		if state, err := registry.BlockStateID(block.Name); err == nil {
			return registry.BlockTagContains(predicate.tag, state)
		}
		return false
	case "minecraft:matching_fluids":
		if len(predicate.fluids) == 0 {
			// 兼容手写配置：未写 fluids 时保留旧的“任意流体”语义。
			return block.HasFluid()
		}
		for _, fluid := range predicate.fluids {
			switch qualify(fluid) {
			case "minecraft:empty":
				if !blockHasWaterFluid(block) && !block.IsLava() {
					return true
				}
			case "minecraft:water", "minecraft:flowing_water":
				if blockHasWaterFluid(block) {
					return true
				}
			case "minecraft:lava", "minecraft:flowing_lava":
				if block.IsLava() {
					return true
				}
			}
		}
		return false
	case "minecraft:replaceable":
		// BlockPredicate.replaceable 对应 BlockState.isReplaceable()，不是
		// 只判断空气；#minecraft:replaceable 标签覆盖草、花、水、雪层等。
		if block.IsAir() {
			return true
		}
		if state, err := registry.BlockStateID(block.Name); err == nil {
			return registry.BlockTagContains("minecraft:replaceable", state)
		}
		return false
	case "minecraft:solid":
		return heightmapOceanFloorSolid(block)
	default:
		return false
	}
}

func (r *Router) placeFallenTree(chunk *GeneratedChunk, random *legacyRandom, configuration fallenTreeConfiguration, x, y, z int) {
	r.placeFallenTreeInWorld(chunk, nil, random, configuration, x, y, z)
}

func placeFallenLogBlock(chunk *GeneratedChunk, world *featureWorld, block SurfaceBlock, x, y, z int) {
	setTreeBlock(chunk, world, x, y, z, block)
}

// placeFallenTreeInWorld 复刻 FallenTreeFeature（exw）。
func (r *Router) placeFallenTreeInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration fallenTreeConfiguration, x, y, z int) {
	trunk := configuration.trunk
	stump := trunk
	if stump.Properties == nil {
		stump.Properties = map[string]string{"axis": "y"}
	} else {
		stump.Properties = cloneStringMap(stump.Properties)
		stump.Properties["axis"] = "y"
	}
	placeFallenLogBlock(chunk, world, stump, x, y, z)
	if len(configuration.stumpDecorators) > 0 {
		r.applyFallenTreeDecorators(chunk, world, random, configuration.stumpDecorators, []featurePosition{{x: x, y: y, z: z}})
	}

	directions := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	direction := directions[random.nextIntBounded(4)]
	length := configuration.length.sample(random) - 2
	offset := 2 + random.nextIntBounded(2)
	startX := x + direction[0]*offset
	startZ := z + direction[1]*offset
	startY := y + 1
	for i := 0; i < 6; i++ {
		if fallenTreeValidPos(treeViewBlockAt(chunk, world, startX, startY, startZ)) &&
			fallenTreeSupported(chunk, world, startX, startY, startZ) {
			break
		}
		startY--
	}
	if length < 0 {
		return
	}
	gaps := 0
	checkX, checkY, checkZ := startX, startY, startZ
	for i := 0; i < length; i++ {
		if !fallenTreeValidPos(treeViewBlockAt(chunk, world, checkX, checkY, checkZ)) {
			return
		}
		if fallenTreeSupported(chunk, world, checkX, checkY, checkZ) {
			gaps = 0
		} else {
			gaps++
			if gaps > 2 {
				return
			}
		}
		checkX += direction[0]
		checkZ += direction[1]
	}
	axis := "x"
	if direction[1] != 0 {
		axis = "z"
	}
	logBlock := trunk
	logBlock.Properties = cloneStringMap(trunk.Properties)
	if logBlock.Properties == nil {
		logBlock.Properties = map[string]string{}
	}
	logBlock.Properties["axis"] = axis
	logs := make([]featurePosition, 0, length)
	for i := 0; i < length; i++ {
		placeFallenLogBlock(chunk, world, logBlock, startX, startY, startZ)
		logs = append(logs, featurePosition{x: startX, y: startY, z: startZ})
		startX += direction[0]
		startZ += direction[1]
	}
	if len(configuration.logDecorators) > 0 && len(logs) > 0 {
		r.applyFallenTreeDecorators(chunk, world, random, configuration.logDecorators, logs)
	}
}

func cloneStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	out := make(map[string]string, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func fallenTreeValidPos(block SurfaceBlock) bool {
	return treeReplaceableByTrees(block)
}

func fallenTreeSupported(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	return solidRenderBlock(treeViewBlockAt(chunk, world, x, y-1, z))
}

func (r *Router) applyFallenTreeDecorators(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, decorators []treeDecorator, positions []featurePosition) {
	for _, decorator := range decorators {
		switch decorator.kind {
		case "minecraft:trunk_vine":
			logs := javaBlockPosHashSetOrder(positions)
			sortFeaturePositionsByY(logs)
			for _, position := range logs {
				for _, direction := range treeVineDirections {
					if random.nextIntBounded(3) == 0 {
						continue
					}
					px, pz := position.x+direction.dx, position.z+direction.dz
					if treeViewInRange(chunk, world, px, position.y, pz) && treeViewBlockAt(chunk, world, px, position.y, pz).IsAir() {
						setTreeBlock(chunk, world, px, position.y, pz, vineStaticState(multifaceDirections[direction.opposite].name))
					}
				}
			}
		case "minecraft:attached_to_logs":
			if decorator.provider == nil || len(decorator.directions) == 0 {
				continue
			}
			shuffled := javaBlockPosHashSetOrder(positions)
			sortFeaturePositionsByY(shuffled)
			shuffleFeaturePositions(random, shuffled)
			for _, position := range shuffled {
				direction := decorator.directions[random.nextIntBounded(len(decorator.directions))]
				dx, dy, dz := 0, 0, 0
				switch direction {
				case "down":
					dy = -1
				case "up":
					dy = 1
				case "north":
					dz = -1
				case "south":
					dz = 1
				case "west":
					dx = -1
				case "east":
					dx = 1
				default:
					continue
				}
				tx, ty, tz := position.x+dx, position.y+dy, position.z+dz
				if random.nextFloat() > decorator.probability ||
					!treeViewInRange(chunk, world, tx, ty, tz) ||
					!treeViewBlockAt(chunk, world, tx, ty, tz).IsAir() {
					continue
				}
				setTreeBlock(chunk, world, tx, ty, tz, decorator.provider.sampleAt(random, tx, ty, tz))
			}
		}
	}
}

func (r *Router) placeFossil(chunk *GeneratedChunk, random *legacyRandom, configuration fossilConfiguration, x, y, z int) {
	r.placeFossilInWorld(chunk, r.newFeatureWorld(chunk), random, configuration, x, y, z)
}

// placeFossilInWorld 按 1.21.11 反编译 FossilFeature（eyb.class）逐行实现：
//   - 先随机 rotation (nextInt(4))，再随机 index (nextInt(len))；
//   - 按旋转后尺寸居中偏移 (-sizeX/2, 0, -sizeZ/2)，扫描覆盖范围 OCEAN_FLOOR_WG 最小值 minY；
//   - placeY = max(minY - 15 - nextInt(10), chunk.MinY + 10)；
//   - 在 3×3 WorldGenRegion 上统计 8 个角的空/水/岩浆数，超过 maxEmptyCorners 则中止；
//   - 依次应用 fossil_processors (block_rot 0.9 + protected) 与 overlay_processors (block_rot 0.1 + rule + protected)。
func (r *Router) placeFossilInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration fossilConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	data, err := LoadStructureData()
	if err != nil {
		return
	}
	if len(configuration.fossilStructures) == 0 {
		return
	}
	rotation := templateRotation(random.nextIntBounded(4))
	index := random.nextIntBounded(len(configuration.fossilStructures))
	template, err := data.ParsedTemplate(configuration.fossilStructures[index])
	if err != nil || template == nil {
		return
	}
	var overlay *structureTemplate
	if len(configuration.overlayStructures) > 0 {
		overlay, _ = data.ParsedTemplate(configuration.overlayStructures[index%len(configuration.overlayStructures)])
	}
	size := transformedSize(template.Size, rotation)
	baseX := x - size[0]/2
	baseZ := z - size[2]/2
	minY := y
	for dx := 0; dx < size[0]; dx++ {
		for dz := 0; dz < size[2]; dz++ {
			h := treeViewHeightmap(chunk, world, baseX+dx, baseZ+dz, "OCEAN_FLOOR_WG") + 1
			if h < minY {
				minY = h
			}
		}
	}
	placeY := minY - 15 - random.nextIntBounded(10)
	if floorY := chunk.MinY + 10; placeY < floorY {
		placeY = floorY
	}
	// 统计 8 个顶点中空气/水/岩浆的数量（FossilFeature.countEmptyCorners）。
	originChunkX := floorDiv(x, 16) * 16
	originChunkZ := floorDiv(z, 16) * 16
	bboxMinX, bboxMaxX := originChunkX-16, originChunkX+31
	bboxMinZ, bboxMaxZ := originChunkZ-16, originChunkZ+31
	corners := [8][3]int{
		{baseX, placeY, baseZ},
		{baseX + size[0] - 1, placeY, baseZ},
		{baseX, placeY, baseZ + size[2] - 1},
		{baseX + size[0] - 1, placeY, baseZ + size[2] - 1},
		{baseX, placeY + size[1] - 1, baseZ},
		{baseX + size[0] - 1, placeY + size[1] - 1, baseZ},
		{baseX, placeY + size[1] - 1, baseZ + size[2] - 1},
		{baseX + size[0] - 1, placeY + size[1] - 1, baseZ + size[2] - 1},
	}
	empty := 0
	for _, c := range corners {
		b := world.BlockAt(c[0], c[1], c[2])
		if b.IsAir() || b.Name == "minecraft:water" || b.Name == "minecraft:lava" {
			empty++
		}
	}
	if empty > configuration.maxEmptyCorners {
		return
	}
	placeLayer := func(tmpl *structureTemplate, integrity float32, coalToDiamond bool) {
		if tmpl == nil {
			return
		}
		for _, block := range tmpl.Blocks {
			if block.State < 0 || block.State >= len(tmpl.Palette) {
				continue
			}
			pos := transformTemplatePos(block.Pos, tmpl.Size, rotation, false)
			wx, wy, wz := baseX+pos[0], placeY+pos[1], baseZ+pos[2]
			if wx < bboxMinX || wx > bboxMaxX || wz < bboxMinZ || wz > bboxMaxZ || wy < chunk.MinY || wy >= chunk.MinY+chunk.Height {
				continue
			}
			if integrity < 1.0 && random.nextFloat() > integrity {
				continue
			}
			state := tmpl.Palette[block.State]
			if coalToDiamond && state.Name == "minecraft:coal_ore" {
				state = SurfaceBlock{Name: "minecraft:deepslate_diamond_ore"}
			}
			if existing := world.BlockAt(wx, wy, wz); lakeBlockInTag(existing, "minecraft:features_cannot_replace") {
				continue
			}
			world.SetBlock(wx, wy, wz, rotateSurfaceBlock(state, rotation, false))
		}
	}
	fossilIntegrity := float32(1.0)
	if configuration.fossilProcessors == "minecraft:fossil_rot" {
		fossilIntegrity = 0.9
	}
	placeLayer(template, fossilIntegrity, false)
	if overlay != nil {
		overlayIntegrity := float32(1.0)
		coalToDiamond := false
		switch configuration.overlayProcessors {
		case "minecraft:fossil_coal":
			overlayIntegrity = 0.1
		case "minecraft:fossil_diamonds":
			overlayIntegrity = 0.1
			coalToDiamond = true
		}
		placeLayer(overlay, overlayIntegrity, coalToDiamond)
	}
}

// multifaceDirection 对应原版 Direction 枚举与 MultifaceGrowthFeature 的
// 固定初始遍历顺序（Direction.values(): down, up, north, south, west, east）。
type multifaceDirection struct {
	name           string
	dx, dy, dz     int
	axis, opposite int
}

var multifaceDirections = [6]multifaceDirection{
	{name: "down", dx: 0, dy: -1, dz: 0, axis: 1, opposite: 1},
	{name: "up", dx: 0, dy: 1, dz: 0, axis: 1, opposite: 0},
	{name: "north", dx: 0, dy: 0, dz: -1, axis: 2, opposite: 3},
	{name: "south", dx: 0, dy: 0, dz: 1, axis: 2, opposite: 2},
	{name: "west", dx: -1, dy: 0, dz: 0, axis: 0, opposite: 5},
	{name: "east", dx: 1, dy: 0, dz: 0, axis: 0, opposite: 4},
}

// multifaceConfigDirections 对应 MultifaceGrowthConfiguration 构造的 i 列表：
// 先 ceiling(up)，再 floor(down)，最后 wall 按 Plane.HORIZONTAL 顺序
// (north, east, south, west)。
func multifaceConfigDirectionsInto(dst *[6]multifaceDirection, configuration multifaceConfiguration) []multifaceDirection {
	n := 0
	if configuration.ceiling {
		dst[n] = multifaceDirections[1]
		n++
	}
	if configuration.floor {
		dst[n] = multifaceDirections[0]
		n++
	}
	if configuration.wall {
		dst[n] = multifaceDirections[2]
		dst[n+1] = multifaceDirections[5]
		dst[n+2] = multifaceDirections[3]
		dst[n+3] = multifaceDirections[4]
		n += 4
	}
	return dst[:n]
}

// shuffleMultifaceDirectionsInto 复刻 Util.shuffledCopy（bhs.c），写入调用方栈缓冲避免堆分配。
func shuffleMultifaceDirectionsInto(dst *[6]multifaceDirection, list []multifaceDirection, random *legacyRandom) []multifaceDirection {
	n := copy(dst[:], list)
	out := dst[:n]
	for i := n; i > 1; i-- {
		j := random.nextIntBounded(i)
		out[i-1], out[j] = out[j], out[i-1]
	}
	return out
}

// placeMultifaceInWorld 按反编译 MultifaceGrowthFeature（eyp）、
// MultifaceGrowthConfiguration（fah）与 MultifaceBlock/GlowLichenBlock（eey/efm）
// 实现：
//   - 允许在空气或水方块中生成（水中 waterlogged=true）；
//   - 方向列表先按配置顺序构造并洗牌（消耗 size-1 次 nextInt）；
//   - 先在原点尝试，失败后沿洗牌方向以 search_range 步进；
//   - 每次成功放置后按 chance_of_spreading 消耗 nextFloat，并洗牌全部 6 个
//     方向（再消耗 5 次 nextInt），按 3 种几何模式扩散一个相邻面。
//
// 旧实现只读源区块、只接受空气、不洗牌也不扩散，既漏掉水下/跨区块 glow_lichen，
// 又让同一 feature 内后续位置的随机流整体错位。
var multifaceSingleProps = [6][2]map[string]string{
	{{"down": "true"}, {"down": "true", "waterlogged": "true"}},
	{{"up": "true"}, {"up": "true", "waterlogged": "true"}},
	{{"north": "true"}, {"north": "true", "waterlogged": "true"}},
	{{"south": "true"}, {"south": "true", "waterlogged": "true"}},
	{{"west": "true"}, {"west": "true", "waterlogged": "true"}},
	{{"east": "true"}, {"east": "true", "waterlogged": "true"}},
}

func multifaceSingleFaceProps(dirName string, waterlogged bool) map[string]string {
	w := 0
	if waterlogged {
		w = 1
	}
	switch dirName {
	case "down":
		return multifaceSingleProps[0][w]
	case "up":
		return multifaceSingleProps[1][w]
	case "north":
		return multifaceSingleProps[2][w]
	case "south":
		return multifaceSingleProps[3][w]
	case "west":
		return multifaceSingleProps[4][w]
	case "east":
		return multifaceSingleProps[5][w]
	default:
		if waterlogged {
			return map[string]string{dirName: "true", "waterlogged": "true"}
		}
		return map[string]string{dirName: "true"}
	}
}

func (r *Router) placeMultifaceInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	configuration multifaceConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	var baseBuf [6]multifaceDirection
	baseDirs := multifaceConfigDirectionsInto(&baseBuf, configuration)
	if len(baseDirs) == 0 {
		return
	}
	isPlaceableState := func(block SurfaceBlock, allowSame bool) bool {
		if block.IsAir() || block.Name == "minecraft:water" {
			return true
		}
		return allowSame && block.Name == configuration.block
	}
	placeAt := func(posX, posY, posZ int, dir multifaceDirection, current SurfaceBlock) bool {
		if !world.InRange(posX, posY, posZ) || !isPlaceableState(current, true) {
			return false
		}
		if current.Name == configuration.block && current.Properties[dir.name] == "true" {
			return false
		}
		neighbor := world.BlockAt(posX+dir.dx, posY+dir.dy, posZ+dir.dz)
		if _, ok := configuration.canBePlacedOn[neighbor.Name]; !ok {
			return false
		}
		var properties map[string]string
		if current.Name == configuration.block {
			properties = make(map[string]string, len(current.Properties)+1)
			for k, v := range current.Properties {
				properties[k] = v
			}
			properties[dir.name] = "true"
		} else {
			properties = multifaceSingleFaceProps(dir.name, current.Name == "minecraft:water")
		}
		world.SetBlock(posX, posY, posZ, SurfaceBlock{Name: configuration.block, Properties: properties})
		return true
	}
	var spread func(posX, posY, posZ int, placed SurfaceBlock, face multifaceDirection)
	spread = func(posX, posY, posZ int, placed SurfaceBlock, face multifaceDirection) {
		var allBuf [6]multifaceDirection
		all := shuffleMultifaceDirectionsInto(&allBuf, multifaceDirections[:], random)
		for _, other := range all {
			if other.axis == face.axis {
				continue
			}
			if placed.Properties[face.name] != "true" || placed.Properties[other.name] == "true" {
				continue
			}
			// efa.e 的 3 种模式：同方块另一面、相邻方块同面、对角方块反向面。
			candidates := [3]struct {
				x, y, z int
				dir     multifaceDirection
			}{
				{posX, posY, posZ, other},
				{posX + other.dx, posY + other.dy, posZ + other.dz, face},
				{posX + other.dx + face.dx, posY + other.dy + face.dy, posZ + other.dz + face.dz,
					multifaceDirections[other.opposite]},
			}
			for _, candidate := range candidates {
				current := world.BlockAt(candidate.x, candidate.y, candidate.z)
				if !isPlaceableState(current, true) {
					continue
				}
				if placeAt(candidate.x, candidate.y, candidate.z, candidate.dir, current) {
					return
				}
			}
		}
	}
	placeGrowth := func(posX, posY, posZ int, current SurfaceBlock, dirs []multifaceDirection) bool {
		for _, dir := range dirs {
			neighbor := world.BlockAt(posX+dir.dx, posY+dir.dy, posZ+dir.dz)
			if _, ok := configuration.canBePlacedOn[neighbor.Name]; !ok {
				continue
			}
			if !placeAt(posX, posY, posZ, dir, current) {
				// 官方 eyp.a 在邻居可放但 getStateForPlacement 返回 null 时
				// 立即返回 false，不再尝试后续方向。
				return false
			}
			placed := world.BlockAt(posX, posY, posZ)
			if random.nextFloat() < configuration.chanceOfSpreading {
				spread(posX, posY, posZ, placed, dir)
			}
			return true
		}
		return false
	}
	state := world.BlockAt(x, y, z)
	if !isPlaceableState(state, false) {
		return
	}
	var shufBuf [6]multifaceDirection
	shuffled := shuffleMultifaceDirectionsInto(&shufBuf, baseDirs, random)
	if placeGrowth(x, y, z, state, shuffled) {
		return
	}
	searchRange := configuration.searchRange
	if searchRange <= 0 {
		searchRange = 10
	}
	_ = searchRange
	for _, dir := range shuffled {
		// 原版 eyp 的 MutableBlockPos.a(BlockPos, Direction) 是
		// setWithOffset（每次重置为 origin + dir），不是 move 累加；因此
		// search_range 内每轮检查的是同一个 pos+dir。placeGrowthIfPossible
		// 失败时不修改世界也不消耗随机数，重复 20 次没有可观察差异，这里
		// 只检查一次，避免错误地向外延伸 20 格（会多生成大量 glow_lichen）。
		px, py, pz := x+dir.dx, y+dir.dy, z+dir.dz
		var filtBuf, dirsBuf [6]multifaceDirection
		filtered := filtBuf[:0]
		oppName := multifaceDirections[dir.opposite].name
		for _, candidate := range baseDirs {
			if candidate.name != oppName {
				filtered = append(filtered, candidate)
			}
		}
		dirs := shuffleMultifaceDirectionsInto(&dirsBuf, filtered, random)
		current := world.BlockAt(px, py, pz)
		if !isPlaceableState(current, true) {
			continue
		}
		if placeGrowth(px, py, pz, current, dirs) {
			return
		}
	}
}

func (r *Router) placeKelp(chunk *GeneratedChunk, random *legacyRandom, x, y, z int) {
	r.placeKelpInWorld(chunk, r.newFeatureWorld(chunk), random, x, y, z)
}

// placeKelpInWorld 按反编译 KelpFeature（eyl）实现：
//   - 重新用 OCEAN_FLOOR 高度图计算海底上方位置（忽略 heightmap 修饰器传入的 y）；
//   - 原点必须是 water 方块；否则不消耗后续随机数；
//   - 采样 height = 1 + nextInt(10)；循环 offset=0..height：
//   - 当前与上方都是水且 KELP_PLANT.canSurvive 时，offset==height 放
//     age=20+nextInt(4) 的海带头，否则放 kelp_plant；
//   - 失败且 offset>0 时，尝试把上一格改成海带头（需 canSurvive 且下方
//     不是海带头），然后结束；
//   - 全部在 3×3 WorldGenRegion 上读写，跨区块海带不再丢失或截断。
func (r *Router) placeKelpInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int) {
	_ = y
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	posY := treeViewHeightmap(chunk, world, x, z, "OCEAN_FLOOR") + 1
	if world.BlockAt(x, posY, z).Name != "minecraft:water" {
		return
	}
	height := 1 + random.nextIntBounded(10)
	kelpBelowCanSurvive := func(py int) bool {
		below := world.BlockAt(x, py-1, z)
		if below.Name == "minecraft:magma_block" {
			return false
		}
		if below.Name == "minecraft:kelp" || below.Name == "minecraft:kelp_plant" {
			return true
		}
		return solidRenderBlock(below)
	}
	for offset := 0; offset <= height; offset++ {
		current := world.BlockAt(x, posY, z)
		above := world.BlockAt(x, posY+1, z)
		if current.Name == "minecraft:water" && above.Name == "minecraft:water" && kelpBelowCanSurvive(posY) {
			if offset == height {
				world.SetBlock(x, posY, z, kelpAgeBlocks[random.nextIntBounded(4)])
			} else {
				world.SetBlock(x, posY, z, kelpPlantBlock)
			}
		} else if offset > 0 {
			prevY := posY - 1
			if !kelpBelowCanSurvive(prevY) || world.BlockAt(x, prevY-1, z).Name == "minecraft:kelp" {
				break
			}
			world.SetBlock(x, prevY, z, kelpAgeBlocks[random.nextIntBounded(4)])
			break
		}
		posY++
	}
}

var (
	waterLevel0Block = SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	kelpPlantBlock   = SurfaceBlock{Name: "minecraft:kelp_plant"}
	kelpAgeBlocks    = [4]SurfaceBlock{
		{Name: "minecraft:kelp", Properties: map[string]string{"age": "20"}},
		{Name: "minecraft:kelp", Properties: map[string]string{"age": "21"}},
		{Name: "minecraft:kelp", Properties: map[string]string{"age": "22"}},
		{Name: "minecraft:kelp", Properties: map[string]string{"age": "23"}},
	}
	podzolBlock = SurfaceBlock{Name: "minecraft:podzol"}
	bambooBlock = SurfaceBlock{Name: "minecraft:bamboo"}
)

func (r *Router) placeBamboo(chunk *GeneratedChunk, random *legacyRandom, configuration bambooConfiguration, x, y, z int) {
	if !chunk.InRange(x, y, z) || !chunk.BlockAt(x, y, z).IsAir() {
		return
	}
	below := chunk.BlockAt(x, y-1, z)
	if below.Name != "minecraft:grass_block" && below.Name != "minecraft:dirt" && below.Name != "minecraft:podzol" {
		return
	}
	height := random.nextIntBounded(12) + 5
	if random.nextFloat() < configuration.probability {
		radius := random.nextIntBounded(4) + 1
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				if dx*dx+dz*dz > radius*radius {
					continue
				}
				posX, posZ := x+dx, z+dz
				if !chunk.InRange(posX, y-1, posZ) {
					continue
				}
				if block := chunk.BlockAt(posX, y-1, posZ); block.Name == "minecraft:grass_block" || block.Name == "minecraft:dirt" {
					chunk.SetBlock(posX, y-1, posZ, podzolBlock)
				}
			}
		}
	}
	for offset := 0; offset < height && chunk.InRange(x, y+offset, z); offset++ {
		if !chunk.BlockAt(x, y+offset, z).IsAir() {
			break
		}
		chunk.SetBlock(x, y+offset, z, bambooBlock)
	}
}

func (r *Router) placeDisk(chunk *GeneratedChunk, random *legacyRandom, configuration diskConfiguration, x, y, z int) {
	r.placeDiskInWorld(chunk, r.newFeatureWorld(chunk), random, configuration, x, y, z)
}

// placeDiskInWorld 按反编译 DiskFeature（exp）实现：在 3×3 WorldGenRegion
// 范围内按 x 外层、z 内层遍历列，每一列从 top 到 bottom 逐格检查 target；
// 命中就替换，未命中只重置“连续命中”状态，并不能像旧实现那样 break。
// 旧实现还只读写源区块，导致跨区块的圆盘边缘丢失（disk_sand 约 500 块残差）。
func (r *Router) placeDiskInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration diskConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	radius := configuration.radius.sample(random)
	if radius < 0 {
		return
	}
	if radius > 32 {
		radius = 32
	}
	halfHeight := configuration.halfHeight
	if halfHeight < 0 {
		halfHeight = 0
	} else if halfHeight > 32 {
		halfHeight = 32
	}
	top := y + halfHeight
	bottom := y - halfHeight - 1
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			for cursorY := top; cursorY > bottom; cursorY-- {
				posX, posZ := x+dx, z+dz
				if !world.InRange(posX, cursorY, posZ) {
					continue
				}
				if !r.blockPredicateMatchesAt(chunk, world, configuration.target, posX, cursorY, posZ) {
					continue
				}
				state := configuration.fallback.sampleAt(random, posX, cursorY, posZ)
				for _, rule := range configuration.rules {
					if r.blockPredicateMatchesAt(chunk, world, rule.predicate, posX+rule.offsetX, cursorY+rule.offsetY, posZ+rule.offsetZ) {
						state = rule.state.sampleAt(random, posX, cursorY, posZ)
						break
					}
				}
				world.SetBlock(posX, cursorY, posZ, state)
			}
		}
	}
}

func (r *Router) placeBlockPile(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	configuration pileConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if y < chunk.MinY+5 {
		return
	}
	radiusX := random.nextIntBounded(2) + 2
	radiusZ := random.nextIntBounded(2) + 2
	// BlockPos.betweenClosed 的顺序是 x 最快、随后 y、最后 z。该顺序直接
	// 决定 BlockPileFeature 仍在条件内的随机数消费，不能交换循环层级。
	for dz := -radiusZ; dz <= radiusZ; dz++ {
		for dy := 0; dy <= 1; dy++ {
			for dx := -radiusX; dx <= radiusX; dx++ {
				if float32(dx*dx+dz*dz) > random.nextFloat()*10-random.nextFloat()*6 && random.nextFloat() >= 0.031 {
					continue
				}
				posX, posY, posZ := x+dx, y+dy, z+dz
				if !world.InRange(posX, posY, posZ) || !world.BlockAt(posX, posY, posZ).IsAir() {
					continue
				}
				below := world.BlockAt(posX, posY-1, posZ)
				if below.Name == "minecraft:dirt_path" {
					if !random.nextBoolean() {
						continue
					}
				} else if !solidRenderBlock(below) {
					continue
				}
				world.SetBlock(posX, posY, posZ, configuration.provider.sampleAt(random, posX, posY, posZ))
			}
		}
	}
}

func (r *Router) placeVegetationPatch(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration vegetationPatchConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	radiusX := configuration.radius.sample(random) + 1
	radiusZ := configuration.radius.sample(random) + 1
	if radiusX <= 0 || radiusZ <= 0 {
		return
	}
	if radiusX > 32 {
		radiusX = 32
	}
	if radiusZ > 32 {
		radiusZ = 32
	}
	// CaveSurface 的 direction：floor=DOWN、ceiling=UP（原版 fei）。
	direction := -1
	if configuration.surface == "ceiling" {
		direction = 1
	}
	surfaceList := make([]featurePosition, 0, (2*radiusX+1)*(2*radiusZ+1))
	surfaceSet := r2103PosSetPool.Get().(map[[3]int]struct{})
	defer r2103ReleasePosSet(surfaceSet)
	for dx := -radiusX; dx <= radiusX; dx++ {
		edgeX := dx == -radiusX || dx == radiusX
		for dz := -radiusZ; dz <= radiusZ; dz++ {
			edgeZ := dz == -radiusZ || dz == radiusZ
			// 原版 VegetationPatchFeature.placeGroundPatch：
			//	if (isCorner || (isEdge && !isCorner && extraEdgeColumnChance != 0 &&
			//	                random.nextFloat() > extraEdgeColumnChance)) continue;
			if edgeX && edgeZ {
				continue
			}
			if (edgeX || edgeZ) && configuration.extraEdgeChance != 0 &&
				random.nextFloat() > configuration.extraEdgeChance {
				continue
			}
			cursor := featurePosition{x: x + dx, y: y, z: z + dz}
			for steps := 0; steps < configuration.verticalRange && world.BlockAt(cursor.x, cursor.y, cursor.z).IsAir(); steps++ {
				cursor.y += direction
			}
			for steps := 0; steps < configuration.verticalRange && !world.BlockAt(cursor.x, cursor.y, cursor.z).IsAir(); steps++ {
				cursor.y -= direction
			}
			below := featurePosition{x: cursor.x, y: cursor.y + direction, z: cursor.z}
			if !world.BlockAt(cursor.x, cursor.y, cursor.z).IsAir() {
				continue
			}
			if !solidRenderBlock(world.BlockAt(below.x, below.y, below.z)) {
				continue
			}
			depth := configuration.depth.sample(random)
			if configuration.extraBottomChance > 0 && random.nextFloat() < configuration.extraBottomChance {
				depth++
			}
			if !r.placeVegetationGround(world, configuration, random, below, depth, direction) {
				continue
			}
			key := [3]int{below.x, below.y, below.z}
			if _, exists := surfaceSet[key]; !exists {
				surfaceSet[key] = struct{}{}
				surfaceList = append(surfaceList, below)
			}
		}
	}
	// WaterloggedVegetationPatchFeature.placeGroundPatch：对未暴露在边缘/悬空的
	// 内部地表格替换为水源，并仅在水池格上分发水生植被（如大型/小型垂滴叶）。
	orderedSurface := javaBlockPosHashSetOrder(surfaceList)
	if configuration.waterlogged {
		poolList := make([]featurePosition, 0, len(orderedSurface))
		isExposed := func(pos featurePosition) bool {
			for _, d := range [5][3]int{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}, {0, -1, 0}} {
				nx, ny, nz := pos.x+d[0], pos.y+d[1], pos.z+d[2]
				if !solidRenderBlock(world.BlockAt(nx, ny, nz)) {
					return true
				}
			}
			return false
		}
		for _, pos := range orderedSurface {
			if !isExposed(pos) {
				poolList = append(poolList, pos)
			}
		}
		for _, pos := range poolList {
			world.SetBlock(pos.x, pos.y, pos.z, waterLevel0Block)
		}
		orderedSurface = javaBlockPosHashSetOrder(poolList)
	}
	// 原版 distributeVegetation 在 placeGroundPatch 全部结束后才按 HashSet
	// 顺序判定 vegetationChance，不能与地面列循环交错消耗随机数。
	for _, surfacePos := range orderedSurface {
		if configuration.vegetationChance > 0 && random.nextFloat() < configuration.vegetationChance {
			vegY := surfacePos.y - direction
			if configuration.waterlogged {
				// WaterloggedVegetationPatchFeature.placeVegetation 在 pos.below()
				// 上再取反方向，即直接位于刚写入水的 surfacePos。
				vegY = surfacePos.y
			}
			r.applyFeatureRef(chunk, world, random, configuration.vegetation, surfacePos.x, vegY, surfacePos.z)
		}
	}
}

var r2103PosSetPool = sync.Pool{
	New: func() any {
		return make(map[[3]int]struct{}, 128)
	},
}

func r2103ReleasePosSet(m map[[3]int]struct{}) {
	if m == nil || len(m) > 4096 {
		return
	}
	clear(m)
	r2103PosSetPool.Put(m)
}

// placeVegetationGround 复刻 VegetationPatchFeature.placeGround：
//
//	for (i = 0; i < depth; i++) {
//	   ground = groundState.sample(random);       // 先抽样，再判定
//	   existing = getBlockState(cursor);
//	   if (!ground.is(existing.getBlock())) {
//	      if (!replaceable.test(existing)) return i != 0;
//	      setBlock(cursor, ground); cursor.move(dir);
//	   }
//	}
//	return true;
func (r *Router) placeVegetationGround(world *featureWorld, configuration vegetationPatchConfiguration, random *legacyRandom, cursor featurePosition, depth, direction int) bool {
	tag := configuration.replaceable
	if len(tag) > 0 && tag[0] == '#' {
		tag = tag[1:]
	}
	for i := 0; i < depth; i++ {
		ground := configuration.ground.sample(random)
		existing := world.BlockAt(cursor.x, cursor.y, cursor.z)
		if ground.Name == existing.Name {
			continue
		}
		if !r.vegetationReplaceableTrimmed(tag, existing) {
			return i != 0
		}
		world.SetBlock(cursor.x, cursor.y, cursor.z, ground)
		cursor.y += direction
	}
	return true
}

func (r *Router) vegetationReplaceable(tag string, block SurfaceBlock) bool {
	if len(tag) > 0 && tag[0] == '#' {
		tag = tag[1:]
	}
	return r.vegetationReplaceableTrimmed(tag, block)
}

func (r *Router) vegetationReplaceableTrimmed(tag string, block SurfaceBlock) bool {
	if tag == "" {
		return !block.IsAir() && !block.HasFluid()
	}
	state, err := registry.BlockStateID(block.Name)
	return err == nil && registry.BlockTagContains(tag, state)
}
