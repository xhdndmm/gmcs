//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"container/list"
	"sync"
)

// baseChunkEntry 是一次基础地形生成；并发请求同一区块时只生成一次。
type baseChunkEntry struct {
	once     sync.Once
	chunk    *baseChunk
	expanded *GeneratedChunk // 仅供 get/getOrGenerate 兼容测试调用，生产不填充
	elem     *list.Element
}

// baseChunkCache 缓存“只含基础地形（密度/含水层/表面/雕刻器）”的区块，
// 供地物执行时的 3×3 WorldGenRegion 读取。
//
// 地物会频繁查询越界方块；如果每次查询都重新运行密度函数，单区块生成会
// 被同一邻域基础地形反复计算拖慢。这里保存基础地形副本（不含地物写入），
// 由所有 Router 会话共享。缓存使用 LRU：正在生成的区块不会被淘汰，最近
// 被地物读取的邻域会保留下来，避免按 FIFO 顺序扫动时反复重算 5×5 邻域。
type baseChunkCache struct {
	mu      sync.Mutex
	entries map[chunkCoord]*baseChunkEntry
	order   *list.List // 前端最新
	limit   int
	// baseChunkCacheLimit 是基础地形缓存上限。5×5 邻域在 3 个预生成
	// worker 下会同时活跃约 75 块；160 留出足够复用余量，同时保持缓存
	// 体积远低于完整 GeneratedChunk 方案。
	// 该缓存用内存换冷区块生成吞吐，可通过 ClearCaches 在空闲时释放。
}

const baseChunkCacheLimit = 160

func newBaseChunkCache(limit int) *baseChunkCache {
	return &baseChunkCache{
		entries: make(map[chunkCoord]*baseChunkEntry, limit),
		order:   list.New(),
		limit:   limit,
	}
}

// getCompact 返回已经生成完成的紧凑快照；生成中的条目返回 nil。
func (c *baseChunkCache) getCompact(key chunkCoord) *baseChunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok {
		if entry.chunk != nil {
			c.touchLocked(entry)
			return entry.chunk
		}
	}
	return nil
}

// getPlainCompact 返回可作为中心区块基础地形复用的 plain 快照；生成中或
// 叠加过 Beardifier 的条目返回 nil。
func (c *baseChunkCache) getPlainCompact(key chunkCoord) *baseChunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || entry.chunk == nil || !entry.chunk.plain {
		return nil
	}
	c.touchLocked(entry)
	return entry.chunk
}

// get 返回展开后的快照，供测试/旧调用方使用。
// 生产热路径应使用 getCompact，避免为只读查询展开整块地形。
func (c *baseChunkCache) get(key chunkCoord) *GeneratedChunk {
	return c.expanded(c.getCompact(key))
}

// getOrGenerateCompact 返回基础地形紧凑快照；同一区块的并发调用共享一次生成。
// generate 只在未命中时执行，且必须返回独立的、之后不会被地物修改的区块。
func (c *baseChunkCache) getOrGenerateCompact(key chunkCoord, generate func() *GeneratedChunk) *baseChunk {
	c.mu.Lock()
	entry, ok := c.entries[key]
	if !ok {
		entry = &baseChunkEntry{}
		c.entries[key] = entry
		entry.elem = c.order.PushFront(key)
		c.evictLocked()
	} else if entry.chunk != nil {
		c.touchLocked(entry)
	}
	c.mu.Unlock()

	entry.once.Do(func() {
		generated := generate()
		c.mu.Lock()
		entry.chunk = newBaseChunk(generated)
		if generated != nil {
			releaseGeneratedBlocks(generated.blocks, generated.Height*16*16)
			generated.blocks = nil
		}
		entry.expanded = nil
		if current, exists := c.entries[key]; exists && current == entry && entry.elem != nil {
			c.order.MoveToFront(entry.elem)
		}
		c.mu.Unlock()
	})
	c.mu.Lock()
	chunk := entry.chunk
	if current, exists := c.entries[key]; exists && current == entry {
		c.touchLocked(entry)
	}
	c.mu.Unlock()
	return chunk
}

// getOrGenerate 是 getOrGenerateCompact 的展开版本，保留给测试使用。
func (c *baseChunkCache) getOrGenerate(key chunkCoord, generate func() *GeneratedChunk) *GeneratedChunk {
	return c.expanded(c.getOrGenerateCompact(key, generate))
}

func (c *baseChunkCache) expanded(compact *baseChunk) *GeneratedChunk {
	if compact == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.entries {
		if entry.chunk == compact {
			if entry.expanded == nil {
				entry.expanded = compact.materialize()
			}
			return entry.expanded
		}
	}
	return compact.materialize()
}

// put 保存一个已经生成完成的基础地形快照；已有条目（可能仍在生成）优先。
func (c *baseChunkCache) put(key chunkCoord, chunk *GeneratedChunk) {
	if c == nil || chunk == nil {
		return
	}
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok {
		if entry.chunk == nil {
			entry.chunk = newBaseChunk(chunk)
			entry.expanded = nil
		}
		c.touchLocked(entry)
		c.mu.Unlock()
		return
	}
	entry := &baseChunkEntry{chunk: newBaseChunk(chunk)}
	c.entries[key] = entry
	entry.elem = c.order.PushFront(key)
	c.evictLocked()
	c.mu.Unlock()
}

func (c *baseChunkCache) touchLocked(entry *baseChunkEntry) {
	if entry.elem != nil {
		c.order.MoveToFront(entry.elem)
	}
}

// evictLocked 从最旧端淘汰已完成的区块；正在生成的条目保留，避免其
// 并发调用方失去缓存定位（它们仍持有 entry 指针并完成生成）。
func (c *baseChunkCache) evictLocked() {
	if c.limit <= 0 {
		return
	}
	for c.order.Len() > c.limit {
		elem := c.order.Back()
		if elem == nil {
			return
		}
		key := elem.Value.(chunkCoord)
		entry, ok := c.entries[key]
		if ok && entry.chunk == nil {
			// 生成中的条目不能删；移到前端，避免阻塞淘汰循环。
			c.order.MoveToFront(elem)
			// 如果所有条目都在生成中，停止本轮扫描。
			if c.allInFlightLocked() {
				return
			}
			continue
		}
		c.order.Remove(elem)
		delete(c.entries, key)
	}
}

func (c *baseChunkCache) allInFlightLocked() bool {
	for _, entry := range c.entries {
		if entry.chunk != nil {
			return false
		}
	}
	return true
}

func (c *baseChunkCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	for _, entry := range c.entries {
		if entry.expanded != nil {
			releaseGeneratedChunkBlocks(entry.expanded)
			entry.expanded = nil
		}
	}
	c.entries = make(map[chunkCoord]*baseChunkEntry)
	c.order = list.New()
	c.mu.Unlock()
}
