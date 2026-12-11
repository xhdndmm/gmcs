//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"runtime"
	"sync"
)

// featureWrite 是一次按执行顺序记录的地物方块写入。同一坐标可能被多次
// 覆盖，重放时保持顺序即可与 SetBlock 的最终状态一致。
type featureWrite struct {
	x, y, z int
	block   SurfaceBlock
}

// featureResult 是一个区块执行地物后产生的全部方块写入，包含跨出该区块
// 的部分。结果不保留基础地形，避免为每个缓存区块常驻一份完整区块。
type featureResult struct {
	writes   []featureWrite
	entities map[[3]int]GeneratedBlockEntity
	// prepared 是已经应用完自身地物的区块，可在地物结果被邻域复用后
	// 直接作为中心区块使用，避免重新生成基础地形。按 preparedCacheLimit
	// 单独限量，不能跟着结果缓存的 writes 一起常驻。
	prepared *GeneratedChunk
}

type featureResultEntry struct {
	once   sync.Once
	result *featureResult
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
			writes:   make([]featureWrite, 0, 512),
			entities: make(map[[3]int]GeneratedBlockEntity),
		}
		// 记录完整结果（包括当前区块内的写入），这样该区块以后作为
		// 中心区块生成时可以直接重放结果，而不必再次执行全部地物。
		// 邻域合并时仍只取落在中心区块内的坐标。
		chunk.capture = &result.writes
		chunk.captureEntities = result.entities
		chunk.captureOutside = false
		r.applyFeatures(chunk, biomes)
		chunk.capture = nil
		chunk.captureEntities = nil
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
	apply := func(result *featureResult) {
		if result == nil {
			return
		}
		for _, write := range result.writes {
			if chunk.InRange(write.x, write.y, write.z) {
				chunk.SetBlock(write.x, write.y, write.z, write.block)
			}
		}
		for pos, entity := range result.entities {
			if chunk.InRange(pos[0], pos[1], pos[2]) {
				chunk.SetBlockEntity(pos[0], pos[1], pos[2], entity)
			}
		}
	}
	// 当前区块的完整地物结果（含自身写入）已经在计算邻域时缓存。
	// 直接重放它，避免同一区块从邻域变成中心时重复执行全部地物。
	key := chunkCoord{x: chunk.ChunkX, z: chunk.ChunkZ}
	entry := r.featureCache.peek(key)
	centerResult := (*featureResult)(nil)
	if entry != nil {
		centerResult = r.featureCache.resultFor(entry)
	}
	// prepared=true 表示 chunk 是从 featureCache 取出的、已经执行过自身
	// 地物的完整区块；即使 entry 在 peek 前被淘汰（centerResult==nil），
	// 也不能再对它执行或重放中心地物，否则会叠加两次。
	//
	// 未 prepared 时必须先执行中心地物：ensureFeatureResult 会把中心区块的
	// 基础地形快照（带 Beardifier）写进 baseChunkCache，邻域会话读到的就是
	// 这份快照；若让邻域会话先开始，它可能先生成一份不带 Beardifier 的
	// 地形，改变邻域地物读取结果。中心地物执行前同样要先预热 5×5 基础
	// 地形，否则它会按需串行生成 3×3 邻域。
	if !prepared {
		r.prefetchBaseNeighborhood(chunk)
		if centerResult != nil {
			apply(centerResult)
		} else {
			// ensureFeatureResult 在首次计算时会把自身地物写入 base chunk；
			// 但如果另一个并发会话先赢得 sync.Once，它只返回缓存结果，不会
			// 修改本会话的 base chunk。这里无条件重放一次结果：对已写入的
			// 方块是幂等的，同时修复并发生成同一区块时中心自身地物丢失。
			apply(r.ensureFeatureResult(chunk.ChunkX, chunk.ChunkZ, chunk, biomes))
		}
	}
	// prepared 中心没有自己的地物要执行，邻域地物与 5×5 基础地形直接交给
	// 同一个有界 region worker 池并行：邻域地物读取的正是这 25 块基础地形，
	// 两者用 baseChunkCache 单飞共享同一次生成，不必先等 5×5 预热完成。
	var neighborhood *regionNeighborhood
	if _, err := r.Biomes(); err == nil {
		neighborhood = r.startRegionNeighborhood(chunk)
	}
	if neighborhood == nil {
		// 群系源不可用：退回 “串行预取 + 串行邻域”。
		r.prefetchBaseNeighborhood(chunk)
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dz == 0 {
					continue
				}
				apply(r.ensureFeatureResult(chunk.ChunkX+dx, chunk.ChunkZ+dz, nil, biomes))
			}
		}
		chunk.featuresApplied = true
		return
	}
	ordered := neighborhood.wait()
	// 按固定 dx/dz 顺序合并，保证重叠写入的覆盖顺序与串行实现一致。
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			apply(ordered[dx+1][dz+1])
		}
	}
	chunk.featuresApplied = true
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
	keys := make([]chunkCoord, 0, 24)
	for dz := -2; dz <= 2; dz++ {
		for dx := -2; dx <= 2; dx++ {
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
	jobs := make(chan chunkCoord, len(keys))
	for _, key := range keys {
		jobs <- key
	}
	close(jobs)
	// 复用固定数量的求值会话；5×5 预取如果每块新建 Router，会重复分配
	// 求值器/密度网格，反而增加 GC 峰值。
	workers := min(r.basePrefetchWorkers, runtime.GOMAXPROCS(0))
	if workers > len(keys) {
		workers = len(keys)
	}
	if workers < 1 {
		workers = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session := r.NewSession()
			defer r.ReleaseSession(session)
			for key := range jobs {
				session.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
					generated, _, err := session.generateBaseChunk(key.x, key.z)
					if err != nil {
						return nil
					}
					return generated
				})
			}
		}()
	}
	wg.Wait()
}
