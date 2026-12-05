//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync/atomic"
)

// serverMetrics 是进程内累计指标；只增不减，读取时做快照。
type serverMetrics struct {
	ticks      atomic.Int64
	tickNanos  atomic.Int64
	chunksSent atomic.Int64
}

// MetricsSnapshot 是 Server.MetricsSnapshot 的只读结果。
type MetricsSnapshot struct {
	Ticks          int64
	TickNanos      int64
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
}

// MetricsSnapshot 返回当前服务器指标（用于诊断/压测；不改变世界状态）。
func (s *Server) MetricsSnapshot() MetricsSnapshot {
	snapshot := MetricsSnapshot{
		Ticks:      s.metrics.ticks.Load(),
		TickNanos:  s.metrics.tickNanos.Load(),
		ChunksSent: s.metrics.chunksSent.Load(),
		Players:    len(s.playerSnapshot()),
	}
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
