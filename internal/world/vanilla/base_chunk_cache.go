//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "sync"

// baseChunkEntry 是一次基础地形生成；并发请求同一区块时只生成一次。
type baseChunkEntry struct {
	once  sync.Once
	chunk *GeneratedChunk
}

// baseChunkCache 缓存“只含基础地形（密度/含水层/表面/雕刻器）”的区块，
// 供地物执行时的 3×3 WorldGenRegion 读取。
//
// 地物会频繁查询越界方块；如果每次查询都重新运行密度函数，单区块生成会
// 被同一邻域基础地形反复计算拖慢。这里保存基础地形副本（不含地物写入），
// 由所有 Router 会话共享。缓存以 FIFO 淘汰，容量按内存换速度配置。
type baseChunkCache struct {
	mu      sync.Mutex
	entries map[chunkCoord]*baseChunkEntry
	order   []chunkCoord
	limit   int
}

const baseChunkCacheLimit = 44

func newBaseChunkCache(limit int) *baseChunkCache {
	return &baseChunkCache{
		entries: make(map[chunkCoord]*baseChunkEntry, limit),
		order:   make([]chunkCoord, 0, limit),
		limit:   limit,
	}
}

// get 返回已经生成完成的快照；生成中的条目返回 nil，避免调用方读到半成品。
func (c *baseChunkCache) get(key chunkCoord) *GeneratedChunk {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok {
		return entry.chunk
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
		c.order = append(c.order, key)
		for c.limit > 0 && len(c.order) > c.limit {
			oldest := c.order[0]
			c.order = c.order[1:]
			if old, exists := c.entries[oldest]; exists && old.chunk != nil {
				delete(c.entries, oldest)
			}
		}
	}
	c.mu.Unlock()

	entry.once.Do(func() {
		generated := generate()
		c.mu.Lock()
		entry.chunk = generated
		c.mu.Unlock()
	})
	c.mu.Lock()
	chunk := entry.chunk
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
		c.mu.Unlock()
		return
	}
	c.entries[key] = &baseChunkEntry{chunk: chunk}
	c.order = append(c.order, key)
	for c.limit > 0 && len(c.order) > c.limit {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, oldest)
	}
	c.mu.Unlock()
}

func (c *baseChunkCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = make(map[chunkCoord]*baseChunkEntry)
	c.order = nil
	c.mu.Unlock()
}
