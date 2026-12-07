//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync/atomic"
)

// serverMetrics 是进程内累计指标；只增不减，读取时做快照。
type serverMetrics struct {
	ticks        atomic.Int64
	tickNanos    atomic.Int64
	maxTickNanos atomic.Int64
	tickOverruns atomic.Int64
	chunksSent   atomic.Int64
}

// MetricsSnapshot 是 Server.MetricsSnapshot 的只读结果。
type MetricsSnapshot struct {
	Ticks        int64
	TickNanos    int64
	MaxTickNanos int64
	// TickOverruns 是单帧耗时超过目标 tick 间隔（默认 50ms）的次数。
	TickOverruns   int64
	ChunksSent     int64
	ChunkCacheHits uint64
	ChunkCacheMiss uint64
	Players        int
	Mobs           int
	Items          int
	XPOrbs         int
	Vehicles       int
	Hoppers        int
	ChunkCacheSize int
	// ChunkQueue 是所有会话待发送区块队列之和（客户端流送积压）。
	ChunkQueue int
	// PendingChunks 是所有维度正在加载/生成中的区块请求之和。
	PendingChunks int
	// LoadedChunks 是所有维度内存中的区块数。
	LoadedChunks int
	// ChunkDiskLoads / ChunkGenerations 是所有维度的区块磁盘读取与地形生成
	// 次数；Nanos 为对应累计耗时。平均每区块耗时 = Nanos / 次数。
	ChunkDiskLoads     int64
	ChunkDiskLoadNanos int64
	ChunkDiskMisses    int64
	ChunkGenerations   int64
	ChunkGenerateNanos int64
	// PrefetchQueued / PrefetchHit 是后台预取请求的入队数与命中（已在缓存或
	// 已在进行中）数；PrefetchCancel 是空闲卸载取消的排队请求数。
	PrefetchQueued int64
	PrefetchHit    int64
	PrefetchCancel int64
}

// MetricsSnapshot 返回当前服务器指标（用于诊断/压测；不改变世界状态）。
func (s *Server) MetricsSnapshot() MetricsSnapshot {
	players := s.playerSnapshot()
	snapshot := MetricsSnapshot{
		Ticks:        s.metrics.ticks.Load(),
		TickNanos:    s.metrics.tickNanos.Load(),
		MaxTickNanos: s.metrics.maxTickNanos.Load(),
		TickOverruns: s.metrics.tickOverruns.Load(),
		ChunksSent:   s.metrics.chunksSent.Load(),
		Players:      len(players),
	}
	for _, player := range players {
		if player == nil {
			continue
		}
		player.chunkMu.Lock()
		snapshot.ChunkQueue += len(player.chunkQueue)
		player.chunkMu.Unlock()
	}
	s.worldMu.RLock()
	for _, gameWorld := range s.worlds {
		snapshot.PendingChunks += gameWorld.PendingCount()
		snapshot.LoadedChunks += gameWorld.ChunkCount()
		stats := gameWorld.Stats()
		snapshot.ChunkDiskLoads += stats.DiskLoads
		snapshot.ChunkDiskLoadNanos += stats.DiskLoadNanos
		snapshot.ChunkDiskMisses += stats.DiskMisses
		snapshot.ChunkGenerations += stats.Generations
		snapshot.ChunkGenerateNanos += stats.GenerateNanos
		snapshot.PrefetchQueued += stats.PrefetchQueued
		snapshot.PrefetchHit += stats.PrefetchHit
		snapshot.PrefetchCancel += stats.PrefetchCancel
	}
	s.worldMu.RUnlock()
	snapshot.ChunkCacheHits = s.chunkPackets.hits.Load()
	snapshot.ChunkCacheMiss = s.chunkPackets.misses.Load()
	snapshot.ChunkCacheSize = s.chunkPackets.size()
	s.entityMu.Lock()
	snapshot.Mobs = len(s.mobs)
	snapshot.Items = len(s.items)
	snapshot.XPOrbs = len(s.xpOrbs)
	snapshot.Vehicles = len(s.vehicles)
	s.entityMu.Unlock()
	s.hopperMu.Lock()
	snapshot.Hoppers = len(s.hoppers)
	s.hopperMu.Unlock()
	return snapshot
}

// chunkPacketCacheSize 返回缓存项数（诊断/指标用）。
func (c *chunkPacketCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
