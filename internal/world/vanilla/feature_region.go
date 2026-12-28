//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"runtime"
	"sort"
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
	for len(c.preparedOrder) > c.preparedLimit {
		oldest := c.preparedOrder[0]
		c.preparedOrder = c.preparedOrder[1:]
		old, ok := c.entries[oldest]
		if !ok || old.result == nil || old.result.prepared == nil {
			continue
		}
		if old.result.prepared != nil {
			releaseGeneratedChunkBlocks(old.result.prepared)
			old.result.prepared = nil
		}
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
	if c.limit > 0 && len(c.order) > c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		if old, ok := c.entries[oldest]; ok && old != entry {
			if old.result != nil && old.result.prepared != nil {
				releaseGeneratedChunkBlocks(old.result.prepared)
				old.result.prepared = nil
			}
			delete(c.entries, oldest)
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
			entities: make(map[[3]int]GeneratedBlockEntity),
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
			for _, res := range results {
				if res == nil || len(res.writes) == 0 {
					continue
				}
				for _, write := range res.writes {
					wx, wy, wz := int(write.x), int(write.y), int(write.z)
					dx := (wx >> 4) - chunkX
					dz := (wz >> 4) - chunkZ
					if dx < -1 || dx > 1 || dz < -1 || dz > 1 {
						continue
					}
					if wy < r.setting.MinY || wy >= r.setting.MinY+r.setting.Height {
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
			entities: make(map[[3]int]GeneratedBlockEntity),
		}
		writeBuf := acquireCompactWriteBuf()
		refinedChunk.captureCompact = writeBuf
		refinedChunk.captureEntities = refined.entities
		refinedChunk.captureOutside = false
		r.applyFeaturesWithPrior(refinedChunk, biomes, prior)
		refinedChunk.captureCompact = nil
		refinedChunk.captureEntities = nil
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
		var prior map[biomeKey]uint16
		for _, d := range earlier {
			res := r.ensureRefinedFeatureResult(chunkX+d[0], chunkZ+d[1], biomes)
			if res == nil || len(res.writes) == 0 {
				continue
			}
			for _, write := range res.writes {
				wx, wy, wz := int(write.x), int(write.y), int(write.z)
				dx := (wx >> 4) - chunkX
				dz := (wz >> 4) - chunkZ
				if dx < -1 || dx > 1 || dz < -1 || dz > 1 {
					continue
				}
				if wy < r.setting.MinY || wy >= r.setting.MinY+r.setting.Height {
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
			entities: make(map[[3]int]GeneratedBlockEntity),
		}
		writeBuf := acquireCompactWriteBuf()
		refinedChunk.captureCompact = writeBuf
		refinedChunk.captureEntities = refined.entities
		refinedChunk.captureOutside = false
		r.applyFeaturesWithPrior(refinedChunk, biomes, prior)
		refinedChunk.captureCompact = nil
		refinedChunk.captureEntities = nil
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

// startRegionNeighborhood 启动一个有界 region worker 池，同时执行中心区块
// 8 个邻域的地物，并把 5×5 邻域里还没有快照的基础地形一起生成。
//
// 这两类工作面向同一批区块：邻域地物执行时通过 baseChunkCache 单飞按需
// 读取 3×3 基础地形，和预取拿到的是同一次生成。串行的“先预取 5×5，再
// 执行邻域地物”会让预取（内存带宽受限）与地物执行（CPU 受限）互相空转
// 核心；放进同一个池里以后，邻域地物不必等整个 5×5 预热完成，缺失的基础
// 地形也会被正在执行的邻域会话顺手生成。
//
// 调度顺序不影响方块结果：基础地形与地物都由种子和坐标唯一决定，
// baseChunkCache 的单飞保证每个区块只生成一次。地物结果只在 wait 里按
// 固定顺序合并。
func (r *Router) startRegionNeighborhood(chunk *GeneratedChunk) *regionNeighborhood {
	type regionJob struct {
		feature bool
		dx, dz  int
		key     chunkCoord
	}
	neighborhood := &regionNeighborhood{results: make(chan neighborFeatureResult, 8)}
	jobs := make([]regionJob, 0, 8+25)
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			jobs = append(jobs, regionJob{feature: true, dx: dx, dz: dz})
		}
	}
	for _, key := range r.neighborhoodBaseKeys(chunk.ChunkX, chunk.ChunkZ) {
		jobs = append(jobs, regionJob{key: key})
	}
	queue := make(chan regionJob, len(jobs))
	for _, job := range jobs {
		queue <- job
	}
	close(queue)
	workers := min(r.featureRegionWorkers+r.basePrefetchWorkers, runtime.GOMAXPROCS(0))
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers < 1 {
		workers = 1
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			session := r.NewSession()
			defer r.ReleaseSession(session)
			for job := range queue {
				if job.feature {
					neighborhood.results <- neighborFeatureResult{
						dx:     job.dx,
						dz:     job.dz,
						result: session.ensureFeatureResult(chunk.ChunkX+job.dx, chunk.ChunkZ+job.dz, nil, nil),
					}
					continue
				}
				session.baseChunkCache.getOrGenerateCompact(job.key, func() *GeneratedChunk {
					generated, _, err := session.generateBaseChunk(job.key.x, job.key.z)
					if err != nil {
						return nil
					}
					return generated
				})
			}
		}()
	}
	go func() {
		wg.Wait()
		close(neighborhood.results)
	}()
	return neighborhood
}

// wait 等待全部邻域工作结束，并按固定 dx/dz 顺序返回地物结果。
func (n *regionNeighborhood) wait() [3][3]*featureResult {
	var ordered [3][3]*featureResult
	for item := range n.results {
		ordered[item.dx+1][item.dz+1] = item.result
	}
	return ordered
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
	if r.baseChunkCache == nil {
		return nil
	}
	// 顺序精炼会为 3×3 内每个区块计算 refined 结果，其依赖的更早邻区
	// 独立结果最多落在中心 7×7 邻域；一起预取可避免地物执行期间按需
	// 串行生成基础地形。
	radius := 2
	if r.featureCache != nil && r.regionsEnabled && r.setting.Name != "minecraft:nether" {
		radius = 3
	}
	keys := make([]chunkCoord, 0, (2*radius+1)*(2*radius+1)-1)
	for dz := -radius; dz <= radius; dz++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			key := chunkCoord{x: chunkX + dx, z: chunkZ + dz}
			if r.baseChunkCache.getCompact(key) != nil {
				continue
			}
			keys = append(keys, key)
		}
	}
	return keys
}

func (r *Router) prefetchBaseNeighborhoodAt(chunkX, chunkZ int) {
	keys := r.neighborhoodBaseKeys(chunkX, chunkZ)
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
	type item struct {
		dx, dz int
		result *featureResult
	}
	var beardedBase *GeneratedChunk
	if chunk.bearded && !chunk.featuresApplied {
		beardedBase = chunk.cloneTerrain()
	}
	r.prefetchBaseNeighborhood(chunk)
	if r.setting.Name == "minecraft:nether" && r.featureCache != nil {
		// 下界使用单遍因果区域地物：按 (x,z) 递增顺序依次计算 3×3 邻域的
		// causal 结果，使每个区块读取到的 prior 与最终重放的写入完全一致，
		// 既消除 R3/R4 错配与 4 跳截断，又避免 5 遍重复计算。
		items := make([]item, 0, 9)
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
				items = append(items, item{dx: dx, dz: dz, result: res})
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
		for _, it := range items {
			if it.result == nil {
				continue
			}
			for _, write := range it.result.writes {
				x, y, z := int(write.x), int(write.y), int(write.z)
				if chunk.InRange(x, y, z) {
					chunk.setBlockIDInRange(x, y, z, write.blockID)
				}
			}
			for pos, entity := range it.result.entities {
				if chunk.InRange(pos[0], pos[1], pos[2]) {
					chunk.SetBlockEntity(pos[0], pos[1], pos[2], entity)
				}
			}
		}
		chunk.featuresApplied = true
		return
	}
	items := make([]item, 0, 9)
	center := r.ensureFeatureResult(chunk.ChunkX, chunk.ChunkZ, chunk, biomes)
	items = append(items, item{result: center})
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
		items = append(items, item{dx: off[0], dz: off[1], result: neighborResults[idx]})
	}
	// 用顺序语义下（能看到更早邻区写入）的 refined 结果替换 9 个来源的
	// 独立结果；中心区块先恢复为基础地形，再统一按来源区块顺序重放所有
	// 写入，避免 prepared/R0 中心区块残留已被 refined 覆盖掉的写入。
	// 若中心区块经过 Beardifier（如要塞、村庄等），不能用无 beard 的 baseSnap
	// 重跑中心地物，否则矿石/装饰会错失 beard 填充后的石头/深板岩。
	refinedResults := make([]*featureResult, len(items))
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
	sort.SliceStable(items, func(i, j int) bool {
		xi, zi := chunk.ChunkX+items[i].dx, chunk.ChunkZ+items[i].dz
		xj, zj := chunk.ChunkX+items[j].dx, chunk.ChunkZ+items[j].dz
		if xi != xj {
			return xi < xj
		}
		return zi < zj
	})
	for _, it := range items {
		if it.result == nil {
			continue
		}
		for _, write := range it.result.writes {
			x, y, z := int(write.x), int(write.y), int(write.z)
			if chunk.InRange(x, y, z) {
				chunk.setBlockIDInRange(x, y, z, write.blockID)
			}
		}
		for pos, entity := range it.result.entities {
			if chunk.InRange(pos[0], pos[1], pos[2]) {
				chunk.SetBlockEntity(pos[0], pos[1], pos[2], entity)
			}
		}
	}
	chunk.featuresApplied = true
}

// computeRefined2OnChunk 在给定的基础区块（例如已应用 Beardifier 的中心区块）上
// 使用更早 4 个邻区的 R1 结果作为 prior 重跑地物，不污染无 beard 的 featureCache。
func (r *Router) collectCausalNetherPrior(chunkX, chunkZ int) map[biomeKey]uint16 {
	if r.featureCache == nil {
		return nil
	}
	var prior map[biomeKey]uint16
	// 按 (x,z) 递增顺序叠加所有已完成的更早邻区写入（覆盖 2 跳范围内落入
	// 当前区块 3×3 读取窗口的写入），保持与顺序生成完全一致的覆盖语义。
	for dx := -2; dx <= 0; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if dx == 0 && dz >= 0 {
				continue
			}
			prev := r.featureCache.peek(chunkCoord{x: chunkX + dx, z: chunkZ + dz})
			if prev == nil {
				continue
			}
			res := prev.causal.Load()
			if res == nil || len(res.writes) == 0 {
				continue
			}
			for _, write := range res.writes {
				wx, wy, wz := int(write.x), int(write.y), int(write.z)
				cdx := (wx >> 4) - chunkX
				cdz := (wz >> 4) - chunkZ
				if cdx < -1 || cdx > 1 || cdz < -1 || cdz > 1 {
					continue
				}
				if wy < r.setting.MinY || wy >= r.setting.MinY+r.setting.Height {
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
		entities: make(map[[3]int]GeneratedBlockEntity),
	}
	writeBuf := acquireCompactWriteBuf()
	baseChunk.captureCompact = writeBuf
	baseChunk.captureEntities = refined.entities
	baseChunk.captureOutside = false
	r.applyFeaturesWithPrior(baseChunk, biomes, prior)
	baseChunk.captureCompact = nil
	baseChunk.captureEntities = nil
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
	var prior map[biomeKey]uint16
	for _, d := range earlier {
		res := r.ensureRefinedFeatureResult(chunkX+d[0], chunkZ+d[1], biomes)
		if res == nil || len(res.writes) == 0 {
			continue
		}
		for _, write := range res.writes {
			wx, wy, wz := int(write.x), int(write.y), int(write.z)
			dx := (wx >> 4) - chunkX
			dz := (wz >> 4) - chunkZ
			if dx < -1 || dx > 1 || dz < -1 || dz > 1 {
				continue
			}
			if wy < r.setting.MinY || wy >= r.setting.MinY+r.setting.Height {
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
		entities: make(map[[3]int]GeneratedBlockEntity),
	}
	writeBuf := acquireCompactWriteBuf()
	baseChunk.captureCompact = writeBuf
	baseChunk.captureEntities = refined.entities
	baseChunk.captureOutside = false
	r.applyFeaturesWithPrior(baseChunk, biomes, prior)
	baseChunk.captureCompact = nil
	baseChunk.captureEntities = nil
	refined.writes = finishCompactWriteBuf(writeBuf)
	releaseGeneratedBlocks(baseChunk.blocks, baseChunk.Height*16*16)
	baseChunk.blocks = nil
	return refined
}
