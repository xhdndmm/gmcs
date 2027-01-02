//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"
)

// featureWrite 是一次按执行顺序记录的地物方块写入。同一坐标可能被多次
// 覆盖，重放时保持顺序即可与 SetBlock 的最终状态一致。
type featureWrite struct {
	x, y, z int
	block   SurfaceBlock
}

// compactFeatureWrite 是无 GC 指针的 16 字节紧凑地物写入记录，用于
// featureResultCache（相比 48 字节的 featureWrite 减少 3× 内存并消除 GC 扫描）。
type compactFeatureWrite struct {
	x, y, z int32
	blockID uint16
}

// featureResult 是一个区块执行地物后产生的全部方块写入，包含跨出该区块
// 的部分。结果不保留基础地形，避免为每个缓存区块常驻一份完整区块。
type featureResult struct {
	writes   []compactFeatureWrite
	entities map[[3]int]GeneratedBlockEntity
	// prepared 是已经应用完自身地物的区块，可在地物结果被邻域复用后
	// 直接作为中心区块使用，避免重新生成基础地形。按 preparedCacheLimit
	// 单独限量，不能跟着结果缓存的 writes 一起常驻。
	prepared *GeneratedChunk
}

type featureResultEntry struct {
	once   sync.Once
	result *featureResult
	// refined 是同一区块在“更早邻区地物写入可见”的 3×3 顺序语义下
	// 重跑得到的结果；与 result 分离缓存，保证确定性（只依赖更早邻区的
	// 独立结果 result，不依赖调用顺序）。
	refineOnce  sync.Once
	refined     *featureResult
	refine2Once sync.Once
	refined2    *featureResult
	// causal 用于下界单遍因果区域地物：按 (x,z) 递增顺序读取已完成的更早
	// 邻区写入作为 prior，使 prior 与最终重放的写入完全一致，消除 R3/R4 错配。
	causalOnce sync.Once
	causal     atomic.Pointer[featureResult]
}

type featureResultCache struct {
	mu      sync.RWMutex
	entries map[chunkCoord]*featureResultEntry
	order   []chunkCoord
	limit   int
	// preparedLimit 是可直接复用中心区块的上限，不能跟随 writes 缓存无限增长。
	preparedLimit int
	// preparedOrder 只记录设置过 prepared 的 key，淘汰时无需扫描整个
	// order（96 项）；该扫描在 8 个预生成 worker 下会造成明显锁竞争。
	preparedOrder []chunkCoord
}

func newFeatureResultCache(limit int) *featureResultCache {
	return newFeatureResultCacheWithLimits(limit, preparedCacheLimit)
}

func newFeatureResultCacheWithLimits(limit, preparedLimit int) *featureResultCache {
	if limit < 0 {
		limit = 0
	}
	if preparedLimit <= 0 {
		preparedLimit = preparedCacheLimit
	}
	return &featureResultCache{
		entries:       make(map[chunkCoord]*featureResultEntry, limit),
		order:         make([]chunkCoord, 0, limit),
		preparedOrder: make([]chunkCoord, 0, preparedLimit),
		limit:         limit,
		preparedLimit: preparedLimit,
	}
}

func (c *featureResultCache) peek(key chunkCoord) *featureResultEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.entries[key]
}

// clear 丢弃所有已完成/进行中的结果引用。进行中的 entry 仍可由其调用方
// 安全完成，只是不再留在缓存里；本方法用锁保证与 get/peek 并发安全。
const preparedCacheLimit = 16

// setPrepared 保存一个已应用自身地物的区块，并限制 prepared 区块数量。
func (c *featureResultCache) setPrepared(key chunkCoord, result *featureResult, chunk *GeneratedChunk) {
	c.mu.Lock()
	entry, ok := c.entries[key]
	if !ok || entry.result != result {
		c.mu.Unlock()
		return
	}
	result.prepared = chunk
	c.preparedOrder = append(c.preparedOrder, key)
	// 只淘汰最旧的 prepared 项。order 中可能已有 taken/evicted 的 key，
	// 跳过它们即可；正常情况下循环最多处理新增的少量项。
	if drop := len(c.preparedOrder) - c.preparedLimit; drop > 0 {
		for i := 0; i < drop; i++ {
			oldest := c.preparedOrder[i]
			old, ok := c.entries[oldest]
			if !ok || old.result == nil || old.result.prepared == nil {
				continue
			}
			releaseGeneratedChunkBlocks(old.result.prepared)
			old.result.prepared = nil
		}
		n := copy(c.preparedOrder, c.preparedOrder[drop:])
		c.preparedOrder = c.preparedOrder[:n]
	}
	c.mu.Unlock()
}

// takePrepared 取出并清空一个 prepared 区块；调用方拥有返回对象。
func (c *featureResultCache) takePrepared(key chunkCoord) *GeneratedChunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || entry.result == nil {
		return nil
	}
	chunk := entry.result.prepared
	entry.result.prepared = nil
	return chunk
}

func (c *featureResultCache) clear() {
	c.mu.Lock()
	for _, entry := range c.entries {
		if entry.result != nil && entry.result.prepared != nil {
			releaseGeneratedChunkBlocks(entry.result.prepared)
			entry.result.prepared = nil
		}
	}
	c.entries = make(map[chunkCoord]*featureResultEntry)
	c.order = nil
	c.preparedOrder = nil
	c.mu.Unlock()
}

// resultFor 在锁内读取已完成结果；entry.result 由 setResult 在锁内发布。
func (c *featureResultCache) resultFor(entry *featureResultEntry) *featureResult {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return entry.result
}

func (c *featureResultCache) setResult(entry *featureResultEntry, result *featureResult) {
	// 即使条目在计算期间被淘汰，也要发布到本地 entry；当前调用方仍需
	// 使用完整写入结果，只是不再重新加入缓存。
	c.mu.Lock()
	entry.result = result
	c.mu.Unlock()
}

func (c *featureResultCache) get(key chunkCoord) *featureResultEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok {
		return entry
	}
	entry := &featureResultEntry{}
	c.entries[key] = entry
	c.order = append(c.order, key)
	if c.limit > 0 {
		if drop := len(c.order) - c.limit; drop > 0 {
			for i := 0; i < drop; i++ {
				oldest := c.order[i]
				if old, ok := c.entries[oldest]; ok && old != entry {
					if old.result != nil && old.result.prepared != nil {
						releaseGeneratedChunkBlocks(old.result.prepared)
						old.result.prepared = nil
					}
					delete(c.entries, oldest)
				}
			}
			n := copy(c.order, c.order[drop:])
			c.order = c.order[:n]
		}
	}
	return entry
}

// ensureFeatureResult 返回某区块的地物写入结果。base 可选：如果调用方已经
// 生成了该区块的基础地形，可直接复用，避免重复地形生成。
func (r *Router) ensureFeatureResult(chunkX, chunkZ int, base *GeneratedChunk, biomes *BiomeSource) *featureResult {
	if r.featureCache == nil {
		return nil
	}
	key := chunkCoord{x: chunkX, z: chunkZ}
	entry := r.featureCache.get(key)
	entry.once.Do(func() {
		chunk := base
		if chunk == nil {
			// 地物 WorldGenRegion/邻域预取可能已经生成并缓存了该区块的
			// 基础地形；取共享快照的副本，避免同一区块重复运行密度函数。
			cached := r.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
				generated, _, err := r.generateBaseChunk(chunkX, chunkZ)
				if err != nil {
					return nil
				}
				return generated
			})
			if cached == nil {
				return
			}
			chunk = cached.materialize()
			biomes, _ = r.Biomes()
		}
		if chunk == nil || biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
			return
		}
		// 在应用地物前保存基础地形快照，供其他区块的地物 WorldGenRegion
		// 读取；否则每次越界查询都会重新运行密度/雕刻器。
		if !chunk.featuresApplied {
			r.baseChunkCache.put(key, chunk)
		}
		result := &featureResult{
			entities: acquireEntityMap(),
		}
		writeBuf := acquireCompactWriteBuf()
		// 记录完整结果（包括当前区块内的写入），这样该区块以后作为
		// 中心区块生成时可以直接重放结果，而不必再次执行全部地物。
		// 邻域合并时仍只取落在中心区块内的坐标。
		chunk.captureCompact = writeBuf
		chunk.captureEntities = result.entities
		chunk.captureOutside = false
		r.applyFeatures(chunk, biomes)
		chunk.captureCompact = nil
		chunk.captureEntities = nil
		result.entities = finishEntityMap(result.entities)
		result.writes = finishCompactWriteBuf(writeBuf)
		r.featureCache.setResult(entry, result)
		// 只有邻域探测生成的独立 base chunk 才能交给 prepared 缓存。
		// 中心生成路径传入的 base 就是当前返回值，后续结构/调用方还会
		// 修改它；若缓存指针会导致下次复用时重复应用结构。
		if base == nil {
			r.featureCache.setPrepared(key, result, chunk)
		}
	})
	return r.featureCache.resultFor(entry)
}

// ensureRefinedFeatureResult 计算区块在顺序生成语义下（能看到 chunkX 外层、
// chunkZ 内层更早的 4 个相邻区块地物写入）的地物结果。它只依赖更早邻区的
// 独立结果 result，因此与调用顺序和并发调度无关，可安全并发/缓存。

var entityMapPool = sync.Pool{
	New: func() any {
		return make(map[[3]int]GeneratedBlockEntity)
	},
}

func acquireEntityMap() map[[3]int]GeneratedBlockEntity {
	return entityMapPool.Get().(map[[3]int]GeneratedBlockEntity)
}

func finishEntityMap(m map[[3]int]GeneratedBlockEntity) map[[3]int]GeneratedBlockEntity {
	if len(m) == 0 {
		clear(m)
		entityMapPool.Put(m)
		return nil
	}
	return m
}

var compactWriteBufPool = sync.Pool{
	New: func() any {
		buf := make([]compactFeatureWrite, 0, 8192)
		return &buf
	},
}

func acquireCompactWriteBuf() *[]compactFeatureWrite {
	buf := compactWriteBufPool.Get().(*[]compactFeatureWrite)
	*buf = (*buf)[:0]
	return buf
}

func finishCompactWriteBuf(buf *[]compactFeatureWrite) []compactFeatureWrite {
	src := *buf
	var out []compactFeatureWrite
	if len(src) > 0 {
		out = make([]compactFeatureWrite, len(src))
		copy(out, src)
	}
	if cap(src) <= 65536 {
		*buf = src[:0]
		compactWriteBufPool.Put(buf)
	}
	return out
}

var priorMapPool = sync.Pool{
	New: func() any {
		return make(map[biomeKey]uint16, 8192)
	},
}

func acquirePriorMap() map[biomeKey]uint16 {
	return priorMapPool.Get().(map[biomeKey]uint16)
}

func releasePriorMap(m map[biomeKey]uint16) {
	if m == nil || len(m) > 65536 {
		return
	}
	clear(m)
	priorMapPool.Put(m)
}

func (r *Router) ensureRefinedFeatureResult(chunkX, chunkZ int, biomes *BiomeSource) *featureResult {
	if r.featureCache == nil {
		return nil
	}
	key := chunkCoord{x: chunkX, z: chunkZ}
	entry := r.featureCache.get(key)
	if r.ensureFeatureResult(chunkX, chunkZ, nil, biomes) == nil {
		return nil
	}
	entry.refineOnce.Do(func() {
		if biomes == nil {
			biomes, _ = r.Biomes()
		}
		if biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
			return
		}
		earlier := [4][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}}
		var results [4]*featureResult
		totalWrites := 0
		for i, d := range earlier {
			res := r.ensureFeatureResult(chunkX+d[0], chunkZ+d[1], nil, biomes)
			results[i] = res
			if res != nil {
				totalWrites += len(res.writes)
			}
		}
		var prior map[biomeKey]uint16
		if totalWrites > 0 {
			prior = acquirePriorMap()
			defer releasePriorMap(prior)
			minWX := (chunkX - 1) << 4
			minWZ := (chunkZ - 1) << 4
			minY := r.setting.MinY
			height := uint(r.setting.Height)
			for _, res := range results {
				if res == nil || len(res.writes) == 0 {
					continue
				}
				for _, write := range res.writes {
					wx, wy, wz := int(write.x), int(write.y), int(write.z)
					if uint(wx-minWX) >= 48 || uint(wz-minWZ) >= 48 || uint(wy-minY) >= height {
						continue
					}
					prior[makeBiomeKey(wx, wy, wz)] = write.blockID
				}
			}
		}
		baseSnap := r.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := r.generateBaseChunk(chunkX, chunkZ)
			if err != nil {
				return nil
			}
			return generated
		})
		if baseSnap == nil {
			return
		}
		refinedChunk := baseSnap.materialize()
		refined := &featureResult{
			entities: acquireEntityMap(),
		}
		writeBuf := acquireCompactWriteBuf()
		refinedChunk.captureCompact = writeBuf
		refinedChunk.captureEntities = refined.entities
		refinedChunk.captureOutside = false
		r.applyFeaturesWithPrior(refinedChunk, biomes, prior)
		refinedChunk.captureCompact = nil
		refinedChunk.captureEntities = nil
		refined.entities = finishEntityMap(refined.entities)
		refined.writes = finishCompactWriteBuf(writeBuf)
		releaseGeneratedBlocks(refinedChunk.blocks, refinedChunk.Height*16*16)
		refinedChunk.blocks = nil
		entry.refined = refined
	})
	return entry.refined
}

func (r *Router) ensureRefined2FeatureResult(chunkX, chunkZ int, biomes *BiomeSource) *featureResult {
	if r.featureCache == nil {
		return nil
	}
	key := chunkCoord{x: chunkX, z: chunkZ}
	entry := r.featureCache.get(key)
	if r.ensureRefinedFeatureResult(chunkX, chunkZ, biomes) == nil {
		return nil
	}
	entry.refine2Once.Do(func() {
		if biomes == nil {
			biomes, _ = r.Biomes()
		}
		if biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
			return
		}
		earlier := [4][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}}
		minWX := (chunkX - 1) << 4
		minWZ := (chunkZ - 1) << 4
		minY := r.setting.MinY
		height := uint(r.setting.Height)
		var prior map[biomeKey]uint16
		for _, d := range earlier {
			res := r.ensureRefinedFeatureResult(chunkX+d[0], chunkZ+d[1], biomes)
			if res == nil || len(res.writes) == 0 {
				continue
			}
			for _, write := range res.writes {
				wx, wy, wz := int(write.x), int(write.y), int(write.z)
				if uint(wx-minWX) >= 48 || uint(wz-minWZ) >= 48 || uint(wy-minY) >= height {
					continue
				}
				if prior == nil {
					prior = acquirePriorMap()
					defer releasePriorMap(prior)
				}
				prior[makeBiomeKey(wx, wy, wz)] = write.blockID
			}
		}
		baseSnap := r.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := r.generateBaseChunk(chunkX, chunkZ)
			if err != nil {
				return nil
			}
			return generated
		})
		if baseSnap == nil {
			return
		}
		refinedChunk := baseSnap.materialize()
		refined := &featureResult{
			entities: acquireEntityMap(),
		}
		writeBuf := acquireCompactWriteBuf()
		refinedChunk.captureCompact = writeBuf
		refinedChunk.captureEntities = refined.entities
		refinedChunk.captureOutside = false
		r.applyFeaturesWithPrior(refinedChunk, biomes, prior)
		refinedChunk.captureCompact = nil
		refinedChunk.captureEntities = nil
		refined.entities = finishEntityMap(refined.entities)
		refined.writes = finishCompactWriteBuf(writeBuf)
		releaseGeneratedBlocks(refinedChunk.blocks, refinedChunk.Height*16*16)
		refinedChunk.blocks = nil
		entry.refined2 = refined
	})
	return entry.refined2
}

// neighborFeatureResult 是一个邻域区块的地物结果，附带它相对中心区块的
// 偏移；合并时必须按固定 dx/dz 顺序进行。
type neighborFeatureResult struct {
	dx, dz int
	result *featureResult
}

// regionNeighborhood 是一次 3×3 邻域工作的句柄。
type regionNeighborhood struct {
	results chan neighborFeatureResult
}

// applyRegionFeatures 执行中心区块及 3×3 邻域的地物，并把所有落在当前区块
// 的写入合并进来。结果按 3×3 缓存，连续生成相邻区块时每个区块的地物只
// 执行一次。
func (r *Router) applyRegionFeatures(chunk *GeneratedChunk, biomes *BiomeSource, prepared bool) {
	if !r.biomeFeaturesEnabled || r.features == nil {
		return
	}
	if r.featureCache == nil || !r.regionsEnabled {
		r.prefetchBaseNeighborhood(chunk)
		r.applyFeatures(chunk, biomes)
		return
	}
	r.applyRegionFeaturesOrdered(chunk, biomes)
}

// prefetchBaseNeighborhood 在中心区块执行地物前，并行准备 5×5 邻域的
// 基础地形快照。地物的 WorldGenRegion 会按需读取这些区块；提前生成并
// 通过 baseChunkCache 单飞去重，可避免 8 个邻域地物会话同时为同一区块
// 重复运行密度函数。串行/回退路径使用它；region 路径把同一批区块交给
// startRegionNeighborhood 与邻域地物一起生成。
func (r *Router) prefetchBaseNeighborhood(chunk *GeneratedChunk) {
	if chunk == nil {
		return
	}
	r.prefetchBaseNeighborhoodAt(chunk.ChunkX, chunk.ChunkZ)
}

// neighborhoodBaseKeys 返回中心区块 5×5 邻域里还没有基础地形快照的坐标。
// 中心区块本身由调用方生成或复用，不在此列。
// 每个邻域区块执行自身地物时还会读取它的 3×3，因此中心 3×3 实际会扩散
// 到 5×5；这 25 块就是邻域地物可能读取的全部基础地形。
func (r *Router) neighborhoodBaseKeys(chunkX, chunkZ int) []chunkCoord {
	var buf [24]chunkCoord
	return r.neighborhoodBaseKeysInto(buf[:0], chunkX, chunkZ)
}

func (r *Router) neighborhoodBaseKeysInto(dst []chunkCoord, chunkX, chunkZ int) []chunkCoord {
	if r.baseChunkCache == nil {
		return nil
	}
	// 所有维度统一采用单遍因果区域地物，仅需 5×5（radius=2）基础地形邻域。
	const radius = 2
	keys := dst[:0]
	for dz := -radius; dz <= radius; dz++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			key := chunkCoord{x: chunkX + dx, z: chunkZ + dz}
			if r.baseChunkCache.getCompact(key) != nil {
				continue
			}
			if keys == nil {
				keys = make([]chunkCoord, 0, (2*radius+1)*(2*radius+1)-1)
			}
			keys = append(keys, key)
		}
	}
	return keys
}

func (r *Router) prefetchBaseNeighborhoodAt(chunkX, chunkZ int) {
	var keysBuf [24]chunkCoord
	keys := r.neighborhoodBaseKeysInto(keysBuf[:0], chunkX, chunkZ)
	if len(keys) == 0 {
		return
	}
	r.regionPool.runBatch(r, len(keys), func(session *Router, idx int) {
		key := keys[idx]
		session.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := session.generateBaseChunk(key.x, key.z)
			if err != nil {
				return nil
			}
			return generated
		})
	})
}

func (r *Router) applyRegionFeaturesOrdered(chunk *GeneratedChunk, biomes *BiomeSource) {
	var beardedBase *GeneratedChunk
	if chunk.bearded && !chunk.featuresApplied {
		beardedBase = chunk.cloneTerrain()
		defer beardedBase.Release()
	}
	r.prefetchBaseNeighborhood(chunk)
	if r.featureCache != nil {
		// 单遍因果区域地物：按 (x,z) 递增顺序依次计算 3×3 邻域的 causal
		// 结果。causal 的 prior 来自与调用顺序无关的独立地物结果，因此
		// 同一区块无论冷生成还是先由邻域预热，结果都保持一致。
		var itemsBuf [9]featureReplayItem
		items := itemsBuf[:0]
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				x := chunk.ChunkX + dx
				z := chunk.ChunkZ + dz
				var res *featureResult
				if beardedBase != nil && dx == 0 && dz == 0 {
					res = r.computeCausalNetherOnChunk(beardedBase.cloneTerrain(), biomes)
				} else {
					res = r.ensureCausalNetherFeatureResult(x, z, biomes)
				}
				items = append(items, featureReplayItem{dx: dx, dz: dz, result: res})
			}
		}
		if beardedBase != nil {
			copy(chunk.blocks, beardedBase.blocks)
			chunk.heights = beardedBase.heights
			chunk.baseHeights = beardedBase.baseHeights
			chunk.oceanHeights = beardedBase.oceanHeights
			chunk.terrainFluids = beardedBase.terrainFluids
			chunk.blockEntities = nil
			chunk.entities = nil
			chunk.featuresApplied = false
			chunk.bearded = true
		} else if baseSnap := r.baseChunkCache.getCompact(chunkCoord{x: chunk.ChunkX, z: chunk.ChunkZ}); baseSnap != nil {
			baseSnap.restoreBaseInto(chunk)
		}
		replayFeatureItems(chunk, items)
		chunk.featuresApplied = true
		return
	}
	var itemsBuf [9]featureReplayItem
	items := itemsBuf[:0]
	center := r.ensureFeatureResult(chunk.ChunkX, chunk.ChunkZ, chunk, biomes)
	items = append(items, featureReplayItem{result: center})
	var neighborOffsets [8][2]int
	nIdx := 0
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			neighborOffsets[nIdx] = [2]int{dx, dz}
			nIdx++
		}
	}
	var neighborResults [8]*featureResult
	r.regionPool.runBatch(r, len(neighborOffsets), func(session *Router, idx int) {
		dx, dz := neighborOffsets[idx][0], neighborOffsets[idx][1]
		neighborResults[idx] = session.ensureFeatureResult(chunk.ChunkX+dx, chunk.ChunkZ+dz, nil, nil)
	})
	for idx, off := range neighborOffsets {
		items = append(items, featureReplayItem{dx: off[0], dz: off[1], result: neighborResults[idx]})
	}
	// 用顺序语义下（能看到更早邻区写入）的 refined 结果替换 9 个来源的
	// 独立结果；中心区块先恢复为基础地形，再统一按来源区块顺序重放所有
	// 写入，避免 prepared/R0 中心区块残留已被 refined 覆盖掉的写入。
	// 若中心区块经过 Beardifier（如要塞、村庄等），不能用无 beard 的 baseSnap
	// 重跑中心地物，否则矿石/装饰会错失 beard 填充后的石头/深板岩。
	var refinedResultsBuf [9]*featureResult
	refinedResults := refinedResultsBuf[:len(items)]
	r.regionPool.runBatch(r, len(items), func(session *Router, idx int) {
		x := chunk.ChunkX + items[idx].dx
		z := chunk.ChunkZ + items[idx].dz
		if beardedBase != nil && items[idx].dx == 0 && items[idx].dz == 0 {
			// biomes 属于调用方 Router；worker 必须使用自己的 clone，避免并发
			// 写同一 BiomeSource 的 FuzzyBiomeAt 缓存。
			refinedResults[idx] = session.computeRefined2OnChunk(beardedBase.cloneTerrain(), nil)
			return
		}
		refinedResults[idx] = session.ensureRefined2FeatureResult(x, z, nil)
	})
	refinedUsed := false
	for i := range items {
		if refinedResults[i] != nil {
			items[i].result = refinedResults[i]
			refinedUsed = true
		}
	}
	if refinedUsed {
		if beardedBase != nil {
			copy(chunk.blocks, beardedBase.blocks)
			chunk.heights = beardedBase.heights
			chunk.baseHeights = beardedBase.baseHeights
			chunk.oceanHeights = beardedBase.oceanHeights
			chunk.terrainFluids = beardedBase.terrainFluids
			chunk.blockEntities = nil
			chunk.entities = nil
			chunk.featuresApplied = false
			chunk.bearded = true
		} else if baseSnap := r.baseChunkCache.getCompact(chunkCoord{x: chunk.ChunkX, z: chunk.ChunkZ}); baseSnap != nil {
			baseSnap.restoreBaseInto(chunk)
		}
	}
	// 原版 /forceload add 按 chunkX 外层、chunkZ 内层递增登记；地物写入
	// 覆盖顺序与区块生成顺序一致。9 个来源区块按 (x,z) 全局排序重放，
	// 而不是“中心先、邻区后”，保证跨区块重叠写入与顺序生成一致。
	slices.SortStableFunc(items, func(a, b featureReplayItem) int {
		if a.dx != b.dx {
			return cmp.Compare(a.dx, b.dx)
		}
		return cmp.Compare(a.dz, b.dz)
	})
	replayFeatureItems(chunk, items)
	chunk.featuresApplied = true
}

type featureReplayItem struct {
	dx, dz int
	result *featureResult
}

func replayFeatureItems(chunk *GeneratedChunk, items []featureReplayItem) {
	minX, minY, minZ := chunk.MinX, chunk.MinY, chunk.MinZ
	height := uint(chunk.Height)
	for _, it := range items {
		if it.result == nil {
			continue
		}
		replayFeatureWrites(chunk, it.result.writes)
		for pos, entity := range it.result.entities {
			if uint(pos[0]-minX) < 16 && uint(pos[2]-minZ) < 16 && uint(pos[1]-minY) < height {
				chunk.SetBlockEntity(pos[0], pos[1], pos[2], entity)
			}
		}
	}
}

func replayFeatureWrites(chunk *GeneratedChunk, writes []compactFeatureWrite) {
	if len(writes) == 0 {
		return
	}
	minX, minY, minZ := chunk.MinX, chunk.MinY, chunk.MinZ
	height := uint(chunk.Height)
	blocks := chunk.blocks
	heights := &chunk.heights
	oceanHeights := &chunk.oceanHeights
	snap := blockInternSnap.Load()
	var entries []internedBlock
	if snap != nil {
		entries = snap.entries
	}
	for _, write := range writes {
		lx := int(write.x) - minX
		if uint(lx) >= 16 {
			continue
		}
		lz := int(write.z) - minZ
		if uint(lz) >= 16 {
			continue
		}
		ly := int(write.y) - minY
		if uint(ly) >= height {
			continue
		}
		id := write.blockID
		slot := (lz << 4) | lx
		idx := (ly << 8) | slot
		if idx >= len(blocks) {
			continue
		}
		blocks[idx] = id
		if int(id) >= len(entries) {
			snap = blockInternSnap.Load()
			if snap != nil {
				entries = snap.entries
			}
		}
		entry := entries[id]
		y := int(write.y)
		if !entry.isAir {
			if y > heights[slot] {
				heights[slot] = y
			}
		} else if y == heights[slot] {
			top := minY - 1
			pos := idx - 256
			for candidate := y - 1; candidate >= minY; candidate-- {
				if !entries[blocks[pos]].isAir {
					top = candidate
					break
				}
				pos -= 256
			}
			heights[slot] = top
		}
		if entry.oceanFloor {
			if y > oceanHeights[slot] {
				oceanHeights[slot] = y
			}
		} else if y == oceanHeights[slot] {
			top := minY - 1
			pos := idx - 256
			for candidate := y - 1; candidate >= minY; candidate-- {
				if entries[blocks[pos]].oceanFloor {
					top = candidate
					break
				}
				pos -= 256
			}
			oceanHeights[slot] = top
		}
	}
}

// computeRefined2OnChunk 在给定的基础区块（例如已应用 Beardifier 的中心区块）上
// 使用更早 4 个邻区的 R1 结果作为 prior 重跑地物，不污染无 beard 的 featureCache。
func (r *Router) collectCausalNetherPrior(chunkX, chunkZ int) map[biomeKey]uint16 {
	if r.featureCache == nil {
		return nil
	}
	minY := r.setting.MinY
	height := uint(r.setting.Height)
	minWX := (chunkX - 1) << 4
	minWZ := (chunkZ - 1) << 4
	var prior map[biomeKey]uint16
	// 按 (x,z) 递增顺序叠加更早邻区的独立地物写入（覆盖 2 跳范围内落入
	// 当前区块 3×3 读取窗口的写入），保持覆盖语义且不依赖缓存时序。
	for dx := -2; dx <= 0; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if dx == 0 && dz >= 0 {
				continue
			}
			// 使用与调用顺序无关的独立地物结果作为 prior 来源：causal 结果
			// 可能是在邻域生成时按不同的左侧边界缓存的，直接读取会让结果
			// 依赖先前的 GenerateChunk 调用顺序。
			res := r.ensureFeatureResult(chunkX+dx, chunkZ+dz, nil, nil)
			if res == nil || len(res.writes) == 0 {
				continue
			}
			for _, write := range res.writes {
				wx, wy, wz := int(write.x), int(write.y), int(write.z)
				if uint(wx-minWX) >= 48 || uint(wz-minWZ) >= 48 || uint(wy-minY) >= height {
					continue
				}
				if prior == nil {
					prior = acquirePriorMap()
				}
				prior[makeBiomeKey(wx, wy, wz)] = write.blockID
			}
		}
	}
	return prior
}

func (r *Router) computeCausalNetherOnChunk(baseChunk *GeneratedChunk, biomes *BiomeSource) *featureResult {
	if baseChunk == nil {
		return nil
	}
	if biomes == nil {
		biomes, _ = r.Biomes()
	}
	if biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
		return nil
	}
	prior := r.collectCausalNetherPrior(baseChunk.ChunkX, baseChunk.ChunkZ)
	if prior != nil {
		defer releasePriorMap(prior)
	}
	refined := &featureResult{
		entities: acquireEntityMap(),
	}
	writeBuf := acquireCompactWriteBuf()
	baseChunk.captureCompact = writeBuf
	baseChunk.captureEntities = refined.entities
	baseChunk.captureOutside = false
	r.applyFeaturesWithPrior(baseChunk, biomes, prior)
	baseChunk.captureCompact = nil
	baseChunk.captureEntities = nil
	refined.entities = finishEntityMap(refined.entities)
	refined.writes = finishCompactWriteBuf(writeBuf)
	releaseGeneratedBlocks(baseChunk.blocks, baseChunk.Height*16*16)
	baseChunk.blocks = nil
	return refined
}

func (r *Router) ensureCausalNetherFeatureResult(chunkX, chunkZ int, biomes *BiomeSource) *featureResult {
	if r.featureCache == nil {
		return nil
	}
	key := chunkCoord{x: chunkX, z: chunkZ}
	entry := r.featureCache.get(key)
	entry.causalOnce.Do(func() {
		if biomes == nil {
			biomes, _ = r.Biomes()
		}
		if biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
			return
		}
		baseSnap := r.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := r.generateBaseChunk(chunkX, chunkZ)
			if err != nil {
				return nil
			}
			return generated
		})
		if baseSnap == nil {
			return
		}
		refined := r.computeCausalNetherOnChunk(baseSnap.materialize(), biomes)
		entry.causal.Store(refined)
	})
	return entry.causal.Load()
}

func (r *Router) computeRefined2OnChunk(baseChunk *GeneratedChunk, biomes *BiomeSource) *featureResult {
	if baseChunk == nil {
		return nil
	}
	if biomes == nil {
		biomes, _ = r.Biomes()
	}
	if biomes == nil || r.features == nil || !r.biomeFeaturesEnabled {
		return nil
	}
	chunkX, chunkZ := baseChunk.ChunkX, baseChunk.ChunkZ
	earlier := [4][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}}
	minWX := (chunkX - 1) << 4
	minWZ := (chunkZ - 1) << 4
	minY := r.setting.MinY
	height := uint(r.setting.Height)
	var prior map[biomeKey]uint16
	for _, d := range earlier {
		res := r.ensureRefinedFeatureResult(chunkX+d[0], chunkZ+d[1], biomes)
		if res == nil || len(res.writes) == 0 {
			continue
		}
		for _, write := range res.writes {
			wx, wy, wz := int(write.x), int(write.y), int(write.z)
			if uint(wx-minWX) >= 48 || uint(wz-minWZ) >= 48 || uint(wy-minY) >= height {
				continue
			}
			if prior == nil {
				prior = acquirePriorMap()
				defer releasePriorMap(prior)
			}
			prior[makeBiomeKey(wx, wy, wz)] = write.blockID
		}
	}
	refined := &featureResult{
		entities: acquireEntityMap(),
	}
	writeBuf := acquireCompactWriteBuf()
	baseChunk.captureCompact = writeBuf
	baseChunk.captureEntities = refined.entities
	baseChunk.captureOutside = false
	r.applyFeaturesWithPrior(baseChunk, biomes, prior)
	baseChunk.captureCompact = nil
	baseChunk.captureEntities = nil
	refined.entities = finishEntityMap(refined.entities)
	refined.writes = finishCompactWriteBuf(writeBuf)
	releaseGeneratedBlocks(baseChunk.blocks, baseChunk.Height*16*16)
	baseChunk.blocks = nil
	return refined
}
