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
	once  sync.Once
	chunk *GeneratedChunk
	elem  *list.Element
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
	// worker 下会同时活跃约 75 块；128 留出足够的复用余量。
	// 该缓存用内存换冷区块生成吞吐，可通过 ClearCaches 在空闲时释放。
}

const baseChunkCacheLimit = 128

func newBaseChunkCache(limit int) *baseChunkCache {
	return &baseChunkCache{
		entries: make(map[chunkCoord]*baseChunkEntry, limit),
		order:   list.New(),
		limit:   limit,
	}
}

// get 返回已经生成完成的快照；生成中的条目返回 nil，避免调用方读到半成品。
func (c *baseChunkCache) get(key chunkCoord) *GeneratedChunk {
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

// getOrGenerate 返回基础地形快照；同一区块的并发调用共享一次生成。
// generate 只在未命中时执行，且必须返回独立的、之后不会被地物修改的区块。
func (c *baseChunkCache) getOrGenerate(key chunkCoord, generate func() *GeneratedChunk) *GeneratedChunk {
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
		entry.chunk = generated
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

// put 保存一个已经生成完成的基础地形快照；已有条目（可能仍在生成）优先。
func (c *baseChunkCache) put(key chunkCoord, chunk *GeneratedChunk) {
	if c == nil || chunk == nil {
		return
	}
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok {
		if entry.chunk == nil {
			entry.chunk = chunk
		}
		c.touchLocked(entry)
		c.mu.Unlock()
		return
	}
	entry := &baseChunkEntry{chunk: chunk}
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
	c.entries = make(map[chunkCoord]*baseChunkEntry)
	c.order = list.New()
	c.mu.Unlock()
}
