//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"runtime"
	"sync"
)

// featureResult 是一个区块执行地物后产生的全部方块写入，包含跨出该区块
// 的部分。结果不保留基础地形，避免为每个缓存区块常驻一份完整区块。
type featureResult struct {
	writes   map[[3]int]SurfaceBlock
	entities map[[3]int]GeneratedBlockEntity
	// prepared 是已经应用完自身地物的区块，可在地物结果被邻域复用后
	// 直接作为中心区块使用，避免重新生成基础地形。按 preparedCacheLimit
	// 单独限量，不能跟着结果缓存的 writes 一起常驻。
	prepared *GeneratedChunk
}

type featureResultEntry struct {
	// mu 保护以下字段；cond 用于等待进行中的计算完成。
	mu     sync.Mutex
	cond   *sync.Cond
	result *featureResult
	// depth 是已请求的最大递归深度；runningDepth 是当前/最近一次计算
	// 实际使用的深度。done 表示 result 已发布且深度满足 depth。
	depth        int
	runningDepth int
	computing    bool
	done         bool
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
		old.result.prepared = nil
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
	c.entries = make(map[chunkCoord]*featureResultEntry)
	c.order = nil
	c.preparedOrder = nil
	c.mu.Unlock()
}

// resultFor 读取已完成结果（未完成时返回 nil，不等待）。
func (c *featureResultCache) resultFor(entry *featureResultEntry) *featureResult {
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.result
}

func (c *featureResultCache) get(key chunkCoord) *featureResultEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok {
		return entry
	}
	entry := &featureResultEntry{}
	entry.cond = sync.NewCond(&entry.mu)
	c.entries[key] = entry
	c.order = append(c.order, key)
	if c.limit > 0 && len(c.order) > c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		if old, ok := c.entries[oldest]; ok && old != entry {
			delete(c.entries, oldest)
		}
	}
	return entry
}

// featurePriorDepth 是“前序邻居”地物结果的递归计算深度。官方 WorldGenRegion
// 生成级联（区块状态依赖）约为 3 圈；再远的区块生成时其前序邻居通常没有
// 地物，只提供基础地形。限制递归深度可以保证真实服务器在全新世界生成
// 孤立区块时不会沿对角线递归到世界原点。
const featurePriorDepth = 12

// ensureFeatureResult 返回某区块的地物写入结果。base 可选：如果调用方已经
// 生成了该区块的基础地形，可直接复用，避免重复地形生成。
func (r *Router) ensureFeatureResult(chunkX, chunkZ int, base *GeneratedChunk, biomes *BiomeSource) *featureResult {
	return r.ensureFeatureResultDepth(chunkX, chunkZ, base, biomes, featurePriorDepth)
}

func (r *Router) ensureFeatureResultDepth(chunkX, chunkZ int, base *GeneratedChunk, biomes *BiomeSource, depth int) *featureResult {
	if r.featureCache == nil {
		return nil
	}
	key := chunkCoord{x: chunkX, z: chunkZ}
	entry := r.featureCache.get(key)
	// 等待已有计算完成；如果其深度不满足要求，则以更深深度重算。
	// 前序邻居关系严格沿 (x,z) 递减，不会形成等待环。
	for {
		entry.mu.Lock()
		if entry.depth < depth {
			entry.depth = depth
		}
		if entry.done && entry.runningDepth >= depth {
			entry.mu.Unlock()
			return entry.result
		}
		if entry.computing {
			for !entry.done {
				entry.cond.Wait()
			}
			if entry.runningDepth >= depth {
				entry.mu.Unlock()
				return entry.result
			}
			// 已有结果深度不足，升级重算。
		}
		entry.computing = true
		entry.runningDepth = entry.depth
		computeDepth := entry.runningDepth
		entry.mu.Unlock()
		result := r.computeFeatureResult(key, chunkX, chunkZ, base, biomes, computeDepth)
		entry.mu.Lock()
		entry.result = result
		entry.done = true
		entry.computing = false
		entry.cond.Broadcast()
		entry.mu.Unlock()
		return result
	}
}

// computeFeatureResult 执行单个区块的地物计算（前序邻居按 computeDepth 递归
// 准备），返回完整写入结果；base 可选（调用方已生成的基础地形）。
func (r *Router) computeFeatureResult(key chunkCoord, chunkX, chunkZ int, base *GeneratedChunk, biomes *BiomeSource, computeDepth int) *featureResult {
	{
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
				return nil
			}
			chunk = cached.materialize()
			biomes, _ = r.Biomes()
		}
		if chunk == nil || biomes == nil || r.features == nil {
			return nil
		}
		// 在应用地物前保存基础地形快照，供其他区块的地物 WorldGenRegion
		// 读取；否则每次越界查询都会重新运行密度/雕刻器。
		if !chunk.featuresApplied {
			r.baseChunkCache.put(key, chunk)
		}
		result := &featureResult{
			writes:   make(map[[3]int]SurfaceBlock, 512),
			entities: make(map[[3]int]GeneratedBlockEntity),
		}
		// 前序邻居（(x-1, z-1..z+1) 与 (x, z-1)）的地物先完成，其写入对
		// 本区块的地物可见；按官方 z 内层/x 外层的生成顺序递归准备。
		if computeDepth > 0 {
			for _, delta := range [][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}} {
				r.ensureFeatureResultDepth(chunkX+delta[0], chunkZ+delta[1], nil, biomes, computeDepth-1)
			}
		}
		// 记录完整结果（包括当前区块内的写入），这样该区块以后作为
		// 中心区块生成时可以直接重放结果，而不必再次执行全部地物。
		// 邻域合并时仍只取落在中心区块内的坐标。
		chunk.capture = result.writes
		chunk.captureEntities = result.entities
		chunk.captureOutside = false
		r.applyFeatures(chunk, biomes)
		chunk.capture = nil
		chunk.captureEntities = nil
		// 只有邻域探测生成的独立 base chunk 才能交给 prepared 缓存。
		// 中心生成路径传入的 base 就是当前返回值，后续结构/调用方还会
		// 修改它；若缓存指针会导致下次复用时重复应用结构。
		if base == nil {
			r.featureCache.setPrepared(key, result, chunk)
		}
		return result
	}
	return nil
}

// applyRegionFeatures 执行中心区块及 3×3 邻域的地物，并把所有落在当前区块
// 的写入合并进来。结果按 3×3 缓存，连续生成相邻区块时每个区块的地物只
// 执行一次。
func (r *Router) applyRegionFeatures(chunk *GeneratedChunk, biomes *BiomeSource, prepared bool) {
	if r.features == nil {
		return
	}
	if r.featureCache == nil || !r.regionsEnabled {
		r.applyFeatures(chunk, biomes)
		return
	}
	apply := func(result *featureResult) {
		if result == nil {
			return
		}
		for pos, block := range result.writes {
			if chunk.InRange(pos[0], pos[1], pos[2]) {
				chunk.SetBlock(pos[0], pos[1], pos[2], block)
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
	if centerResult != nil && !prepared {
		apply(centerResult)
	} else if centerResult == nil {
		// 官方 z 内层/x 外层的生成顺序：中心区块执行地物前，(x-1, z-1..z+1)
		// 与 (x, z-1) 四个“前序”邻居的地物已经完成。先同步算完它们，
		// 中心执行地物时通过 featureWorld overlay 看到其写入；规则只依赖
		// 区块坐标，与调用顺序无关，因此缓存复用与并行计算都保持确定。
		for _, delta := range [][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}} {
			r.ensureFeatureResult(chunk.ChunkX+delta[0], chunk.ChunkZ+delta[1], nil, biomes)
		}
		// 首次生成中心区块：ensureFeatureResult 已经把自身地物写入
		// base chunk，这里不再重复回放。
		r.ensureFeatureResult(chunk.ChunkX, chunk.ChunkZ, chunk, biomes)
	}
	// 8 个邻域区块的 base chunk + 地物互相独立，使用各自求值会话并行生成。
	// 共享 featureCache/baseChunkCache（内部有锁），降低冷启动延迟。
	if _, err := r.Biomes(); err == nil {
		type neighborResult struct {
			dx, dz int
			result *featureResult
		}
		jobs := make(chan [2]int, 8)
		results := make(chan neighborResult, 8)
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dz == 0 {
					continue
				}
				jobs <- [2]int{dx, dz}
			}
		}
		close(jobs)
		workers := min(r.featureRegionWorkers, runtime.GOMAXPROCS(0))
		if workers < 1 {
			workers = 1
		}
		for i := 0; i < workers; i++ {
			go func() {
				session := r.NewSession()
				for delta := range jobs {
					results <- neighborResult{dx: delta[0], dz: delta[1], result: session.ensureFeatureResult(chunk.ChunkX+delta[0], chunk.ChunkZ+delta[1], nil, nil)}
				}
			}()
		}
		var ordered [3][3]*featureResult
		for i := 0; i < 8; i++ {
			result := <-results
			ordered[result.dx+1][result.dz+1] = result.result
		}
		// 按固定 dx/dz 顺序合并，保证重叠写入的覆盖顺序与串行实现一致。
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dz == 0 {
					continue
				}
				apply(ordered[dx+1][dz+1])
			}
		}
		return
	}
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			apply(r.ensureFeatureResult(chunk.ChunkX+dx, chunk.ChunkZ+dz, nil, biomes))
		}
	}
}

// prefetchBaseNeighborhood 在中心区块执行地物前，并行准备 3×3 邻域的
// 基础地形快照。地物的 WorldGenRegion 会按需读取这些区块；提前生成并
// 通过 baseChunkCache 单飞去重，可避免 8 个邻域地物会话同时为同一区块
// 重复运行密度函数。
func (r *Router) prefetchBaseNeighborhood(chunk *GeneratedChunk) {
	if chunk == nil {
		return
	}
	r.prefetchBaseNeighborhoodAt(chunk.ChunkX, chunk.ChunkZ)
}

func (r *Router) prefetchBaseNeighborhoodAt(chunkX, chunkZ int) {
	if r.baseChunkCache == nil {
		return
	}
	type job struct{ key chunkCoord }
	jobs := make(chan job)
	var wg sync.WaitGroup
	// 每个邻域区块执行自身地物时还会读取它的 3×3，因此中心 3×3 实际
	// 会扩散到 5×5；预先并行准备这 25 块的基础地形，避免 8 个邻域
	// 会话在各自临界路径上重复生成边缘区块。
	go func() {
		defer close(jobs)
		for dz := -2; dz <= 2; dz++ {
			for dx := -2; dx <= 2; dx++ {
				if dx == 0 && dz == 0 {
					continue
				}
				key := chunkCoord{x: chunkX + dx, z: chunkZ + dz}
				if r.baseChunkCache.getCompact(key) != nil {
					continue
				}
				jobs <- job{key: key}
			}
		}
	}()
	// 复用固定数量的求值会话；5×5 预取如果每块新建 Router，会重复分配
	// 求值器/密度网格，反而增加 GC 峰值。
	workers := min(r.basePrefetchWorkers, runtime.GOMAXPROCS(0))
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session := r.NewSession()
			for item := range jobs {
				key := item.key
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
