//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"sync/atomic"

	"gmcs/internal/world"
)

// rareScanKind 标识一种“稀有方块”的区块扫描。不同种类使用独立缓存，
// 互不影响（例如铁傀儡南瓜与鸣骇者心脏不会因为同区块缓存而互相覆盖）。
type rareScanKind uint8

const (
	rareScanIronGolemPumpkin rareScanKind = iota
	rareScanCreakingHeart
	rareScanKindCount
)

// rareScanKey 是扫描缓存的键：种类 + 维度 + 区块坐标。
type rareScanKey struct {
	kind rareScanKind
	dim  world.Dimension
	pos  world.ChunkPos
}

// rareScanEntry 缓存一次扫描的结果。
//
// chunk 指针用于识别“同一坐标被卸载后重新加载”：重载会产生新的 *Chunk，
// 指针不同即视为失效，不需要额外的实例编号。缓存只在附近区块上使用，
// 且定期裁剪，因此持有指针不会长期阻止区块回收。
type rareScanEntry struct {
	chunk   *world.Chunk
	rev     uint64
	matches [][3]int
	// visitTick 是本条目最近一次被 scanRareChunkOnce 命中的游戏刻，
	// 用于在同一 tick 内对同一区块只处理一次（铁傀儡扫描的 3×3 区块在
	// 多名邻近玩家之间大量重叠）。使用 atomic.Int64 允许在 RLock 下无写锁认领。
	visitTick atomic.Int64
}

// rareScanCacheLimit 是扫描缓存的条目上限。每个条目约 80 字节（空结果），
// 命中时还会持有匹配坐标切片；16384 条约 1.3 MiB，足以覆盖多视距玩家群
// 附近的区块。超过上限时整体清空（这些缓存随时可重建）。
const rareScanCacheLimit = 16384

// rareScanCache 缓存“按区块 revision 扫描稀有方块”的结果。
//
// 后台扫描（铁傀儡搭建、鸣骇者心脏）若每 tick 重新遍历全部 section，
// 成本会随玩家数 × 附近区块数线性增长。区块内容只在 revision 变化时
// 改变，因此扫描结果在 revision 不变时可以安全复用。
type rareScanCache struct {
	mu      sync.RWMutex
	entries map[rareScanKey]*rareScanEntry
}

// scan 返回 (dim, pos) 区块中匹配 match 的方块坐标；同一区块 revision
// 未变化时直接返回缓存结果。区块未加载时返回 nil 且不缓存。
//
// match 必须与 kind 一一对应：缓存键只含 kind，不包含 match 函数本身。
func (s *Server) scanRareChunk(kind rareScanKind, dim world.Dimension, pos world.ChunkPos, match func(uint16) bool) [][3]int {
	if s == nil || match == nil || kind >= rareScanKindCount {
		return nil
	}
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	chunk, loaded := w.ChunkAt(pos)
	if !loaded || chunk == nil {
		return nil
	}
	revision := chunk.Revision()
	key := rareScanKey{kind: kind, dim: dim, pos: pos}

	cache := &s.rareScans
	cache.mu.RLock()
	if entry, ok := cache.entries[key]; ok && entry.chunk == chunk && entry.rev == revision {
		matches := entry.matches
		cache.mu.RUnlock()
		return matches
	}
	cache.mu.RUnlock()

	matches := w.ChunkBlockStatePositions(pos.X, pos.Z, match)

	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = make(map[rareScanKey]*rareScanEntry, 64)
	} else if len(cache.entries) >= rareScanCacheLimit {
		clear(cache.entries)
	}
	if entry, ok := cache.entries[key]; ok {
		entry.chunk = chunk
		entry.rev = revision
		entry.matches = matches
	} else {
		cache.entries[key] = &rareScanEntry{chunk: chunk, rev: revision, matches: matches}
	}
	cache.mu.Unlock()
	return matches
}

// scanRareChunkOnce 与 scanRareChunk 相同，但同一 tick 内对同一
// (kind, dim, pos) 只返回一次结果：已经被本 tick 处理过的区块返回 nil。
func (s *Server) scanRareChunkOnce(kind rareScanKind, dim world.Dimension, pos world.ChunkPos, match func(uint16) bool) [][3]int {
	if s == nil || match == nil || kind >= rareScanKindCount {
		return nil
	}
	tick := s.gameTicks.Load()
	key := rareScanKey{kind: kind, dim: dim, pos: pos}
	cache := &s.rareScans
	cache.mu.RLock()
	entry := cache.entries[key]
	if entry != nil && entry.visitTick.Load() == tick {
		cache.mu.RUnlock()
		return nil
	}
	cache.mu.RUnlock()

	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	chunk, loaded := w.ChunkAt(pos)
	if !loaded || chunk == nil {
		return nil
	}
	revision := chunk.Revision()

	cache.mu.RLock()
	entry = cache.entries[key]
	if entry != nil && entry.chunk == chunk && entry.rev == revision {
		if entry.visitTick.Swap(tick) == tick {
			cache.mu.RUnlock()
			return nil
		}
		matches := entry.matches
		cache.mu.RUnlock()
		return matches
	}
	cache.mu.RUnlock()

	matches := w.ChunkBlockStatePositions(pos.X, pos.Z, match)

	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = make(map[rareScanKey]*rareScanEntry, 64)
	} else if len(cache.entries) >= rareScanCacheLimit {
		clear(cache.entries)
	}
	if existing, ok := cache.entries[key]; ok {
		existing.chunk = chunk
		existing.rev = revision
		existing.matches = matches
		existing.visitTick.Store(tick)
	} else {
		e := &rareScanEntry{chunk: chunk, rev: revision, matches: matches}
		e.visitTick.Store(tick)
		cache.entries[key] = e
	}
	cache.mu.Unlock()
	return matches
}

// forgetRareScan 丢弃一个区块的全部扫描缓存（区块卸载时调用；不调用也
// 只是浪费少量内存，正确性由 chunk 指针比较保证）。
func (s *Server) forgetRareScan(dim world.Dimension, pos world.ChunkPos) {
	if s == nil {
		return
	}
	cache := &s.rareScans
	cache.mu.Lock()
	if len(cache.entries) == 0 {
		cache.mu.Unlock()
		return
	}
	for kind := rareScanKind(0); kind < rareScanKindCount; kind++ {
		delete(cache.entries, rareScanKey{kind: kind, dim: dim, pos: pos})
	}
	cache.mu.Unlock()
}
