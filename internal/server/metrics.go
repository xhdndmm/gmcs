//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sort"
	"sync/atomic"
)

// serverMetrics 是进程内累计指标；只增不减，读取时做快照。
const tickDurationSamples = 1024

type serverMetrics struct {
	ticks        atomic.Int64
	tickNanos    atomic.Int64
	maxTickNanos atomic.Int64
	tickOverruns atomic.Int64
	chunksSent   atomic.Int64

	// tickSamples 是最近 tickDurationSamples 帧的耗时环形缓冲（纳秒），
	// 用于计算 P50/P95/P99；只由 tick 线程写入、诊断快照读取。
	tickSamples     [tickDurationSamples]atomic.Int64
	tickSampleCount atomic.Uint64

	// 区块流送样本：由各会话在自己的窗口补满时发布（写入方持有会话
	// chunkMu，这里只做原子累加/最大值更新），MetricsSnapshot 直接读取。
	chunkFillSamples            atomic.Int64
	chunkFillLastNanos          atomic.Int64
	chunkFillMaxNanos           atomic.Int64
	chunkStreamHolesLast        atomic.Int64
	chunkStreamHolesMax         atomic.Int64
	chunkStreamCatchUpSamples   atomic.Int64
	chunkStreamCatchUpLastNanos atomic.Int64
	chunkStreamCatchUpMaxNanos  atomic.Int64
	chunkStreamQueueLast        atomic.Int64
	chunkStreamQueueMax         atomic.Int64

	// 区块数据包压缩耗时样本（纳秒）：observeCompression 记录每次实际压缩
	// 的输入/输出字节与耗时；命中帧缓存不会重复压缩。
	compressCalls       atomic.Int64
	compressNanos       atomic.Int64
	compressMaxNanos    atomic.Int64
	compressInputBytes  atomic.Int64
	compressOutputBytes atomic.Int64
	compressSamples     [tickDurationSamples]atomic.Int64
	compressSampleCount atomic.Uint64

	// Folia 动态区域调度累计指标。
	regionTasksDrained atomic.Uint64
	regionReconciles   atomic.Uint64
	regionSplits       atomic.Uint64
	regionMerges       atomic.Uint64
}

// MetricsSnapshot 是 Server.MetricsSnapshot 的只读结果。
type MetricsSnapshot struct {
	Ticks        int64
	TickNanos    int64
	MaxTickNanos int64
	// TickOverruns 是单帧耗时超过目标 tick 间隔（默认 50ms）的次数。
	TickOverruns int64
	// TickP50Nanos / TickP95Nanos / TickP99Nanos 是最近 1024 帧的近似
	// 分位数（样本不足时基于已有帧）。ChunksSent 是累计发送区块数。
	TickP50Nanos   int64
	TickP95Nanos   int64
	TickP99Nanos   int64
	ChunksSent     int64
	ChunkCacheHits uint64
	ChunkCacheMiss uint64
	Players        int
	Mobs           int
	Items          int
	XPOrbs         int
	Vehicles       int
	Displays       int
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
	// ChunkFillSamples / ChunkFillLastNanos / ChunkFillMaxNanos 是“进入世界
	// 铺满中心窗口”的服务端代理耗时样本（纳秒）：起点是 resetChunkTracking
	// （重生/维度切换）的时刻，首次登录（未经过 reset）退化为首个 syncChunks
	// 的开始时刻；终点是中心窗口（半径 min(3, viewDistance) 的 (2r+1)² 个
	// 区块）全部写入发送队列的时刻。它衡量服务器生成/编码并下发这一圈区块
	// 的耗时，不等于客户端实际渲染或可交互时间（不含网络往返、客户端解码
	// 与渲染），也不是客户端截图口径。样本跨全部玩家累计。
	ChunkFillSamples   int64
	ChunkFillLastNanos int64
	ChunkFillMaxNanos  int64
	// ChunkStreamHolesLast / ChunkStreamHolesMax 是玩家区块中心变化那一刻
	// （每次 syncChunks 入口，尚未发送新区块前）中心窗口内尚未发送的区块数
	// 及历史最大值。窗口补满后该值不会回写为 0：它衡量“这次跨区块需要同步
	// 补发多少区块”，而不是当前剩余空洞。
	ChunkStreamHolesLast int64
	ChunkStreamHolesMax  int64
	// ChunkStreamCatchUpSamples / ChunkStreamCatchUpLastNanos /
	// ChunkStreamCatchUpMaxNanos 是“中心变化 → 新中心窗口补满”的服务端代理
	// 耗时样本（纳秒）：起点是中心变化的 syncChunks 入口，终点同 ChunkFill。
	// 与 ChunkFill 一样只是服务端发送侧代理值，不代表客户端视觉追平时间。
	ChunkStreamCatchUpSamples   int64
	ChunkStreamCatchUpLastNanos int64
	ChunkStreamCatchUpMaxNanos  int64
	// ChunkStreamQueueLast / ChunkStreamQueueMax 是每次中心变化后交给后台流
	// worker 的待发送区块数（该会话 chunkQueue 长度）及历史最大值；用于观测
	// 预取/流送积压规模，不代表发送速率。
	ChunkStreamQueueLast int64
	ChunkStreamQueueMax  int64
	// CompressCalls / CompressNanos / CompressMaxNanos 是区块帧实际压缩的
	// 累计次数、累计 CPU 耗时与单次最大耗时（纳秒）；命中帧缓存的发送不计入。
	// CompressP50Nanos / CompressP95Nanos / CompressP99Nanos 是最近 1024 次
	// 压缩耗时的近似分位数。CompressInputBytes / CompressOutputBytes 是累计
	// 压缩前/后字节数（用于估算压缩比）。
	CompressCalls       int64
	CompressNanos       int64
	CompressMaxNanos    int64
	CompressP50Nanos    int64
	CompressP95Nanos    int64
	CompressP99Nanos    int64
	CompressInputBytes  int64
	CompressOutputBytes int64
	// Folia 动态区域调度可观测指标。
	ActiveRegions         int
	RegionMaxTickNanos    int64
	RegionPendingTasks    int
	RegionDroppedTasks    uint64
	RegionTasksDrained    uint64
	RegionReconciles      uint64
	RegionSplits          uint64
	RegionMerges          uint64
	Regions               []RegionSnapshot
	RateLimitedHandshakes uint64
	RateLimitedLogins     uint64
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
	snapshot.TickP50Nanos, snapshot.TickP95Nanos, snapshot.TickP99Nanos = s.metrics.tickPercentiles()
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
		if gameWorld == nil {
			continue
		}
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
	snapshot.ChunkFillSamples = s.metrics.chunkFillSamples.Load()
	snapshot.ChunkFillLastNanos = s.metrics.chunkFillLastNanos.Load()
	snapshot.ChunkFillMaxNanos = s.metrics.chunkFillMaxNanos.Load()
	snapshot.ChunkStreamHolesLast = s.metrics.chunkStreamHolesLast.Load()
	snapshot.ChunkStreamHolesMax = s.metrics.chunkStreamHolesMax.Load()
	snapshot.ChunkStreamCatchUpSamples = s.metrics.chunkStreamCatchUpSamples.Load()
	snapshot.ChunkStreamCatchUpLastNanos = s.metrics.chunkStreamCatchUpLastNanos.Load()
	snapshot.ChunkStreamCatchUpMaxNanos = s.metrics.chunkStreamCatchUpMaxNanos.Load()
	snapshot.ChunkStreamQueueLast = s.metrics.chunkStreamQueueLast.Load()
	snapshot.ChunkStreamQueueMax = s.metrics.chunkStreamQueueMax.Load()
	snapshot.CompressCalls = s.metrics.compressCalls.Load()
	snapshot.CompressNanos = s.metrics.compressNanos.Load()
	snapshot.CompressMaxNanos = s.metrics.compressMaxNanos.Load()
	snapshot.CompressP50Nanos, snapshot.CompressP95Nanos, snapshot.CompressP99Nanos = s.metrics.compressPercentiles()
	snapshot.CompressInputBytes = s.metrics.compressInputBytes.Load()
	snapshot.CompressOutputBytes = s.metrics.compressOutputBytes.Load()
	s.entityMu.Lock()
	snapshot.Mobs = len(s.mobs)
	snapshot.Items = len(s.items)
	snapshot.XPOrbs = len(s.xpOrbs)
	snapshot.Vehicles = len(s.vehicles)
	snapshot.Displays = len(s.displays)
	s.entityMu.Unlock()
	s.hopperMu.Lock()
	snapshot.Hoppers = len(s.hoppers)
	s.hopperMu.Unlock()
	if s.regionScheduler != nil {
		regs := s.regionScheduler.Snapshot()
		snapshot.ActiveRegions = len(regs)
		snapshot.Regions = regs
		for _, r := range regs {
			if r.LastTickNanos > snapshot.RegionMaxTickNanos {
				snapshot.RegionMaxTickNanos = r.LastTickNanos
			}
			snapshot.RegionPendingTasks += r.PendingTasks
			snapshot.RegionDroppedTasks += r.DroppedTasks
		}
	}
	snapshot.RegionTasksDrained = s.metrics.regionTasksDrained.Load()
	snapshot.RegionReconciles = s.metrics.regionReconciles.Load()
	snapshot.RegionSplits = s.metrics.regionSplits.Load()
	snapshot.RegionMerges = s.metrics.regionMerges.Load()
	if s.rateLimiter != nil {
		snapshot.RateLimitedHandshakes = s.rateLimiter.rejectedHandshakes.Load()
		snapshot.RateLimitedLogins = s.rateLimiter.rejectedLogins.Load()
	}
	return snapshot
}

// ringPercentiles 返回环形原子样本最近窗口的 P50/P95/P99（纳秒）。
func ringPercentiles(samples *[tickDurationSamples]atomic.Int64, total uint64) (p50, p95, p99 int64) {
	if samples == nil || total == 0 {
		return 0, 0, 0
	}
	count := tickDurationSamples
	if total < tickDurationSamples {
		count = int(total)
	}
	values := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		index := int((total - 1 - uint64(i)) % tickDurationSamples)
		if value := samples[index].Load(); value > 0 {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return 0, 0, 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	at := func(percent int) int64 {
		index := (len(values) - 1) * percent / 100
		return values[index]
	}
	return at(50), at(95), at(99)
}

// tickPercentiles 返回最近 tick 样本的 P50/P95/P99（纳秒）。样本不足时
// 使用现有样本；没有样本时返回 0。
func (m *serverMetrics) tickPercentiles() (p50, p95, p99 int64) {
	return ringPercentiles(&m.tickSamples, m.tickSampleCount.Load())
}

// compressPercentiles 返回最近区块压缩耗时样本的 P50/P95/P99（纳秒）。
func (m *serverMetrics) compressPercentiles() (p50, p95, p99 int64) {
	return ringPercentiles(&m.compressSamples, m.compressSampleCount.Load())
}

// observeCompression 记录一次数据包压缩的 CPU 耗时（纳秒）与输入/输出字节。
// 调用方负责计时起止；并发调用只做原子累加与近似环形样本，不持有锁。
func (m *serverMetrics) observeCompression(nanos, inputBytes, outputBytes int64) {
	if nanos < 0 {
		nanos = 0
	}
	m.compressCalls.Add(1)
	m.compressNanos.Add(nanos)
	raiseAtomicMax(&m.compressMaxNanos, nanos)
	if inputBytes > 0 {
		m.compressInputBytes.Add(inputBytes)
	}
	if outputBytes > 0 {
		m.compressOutputBytes.Add(outputBytes)
	}
	index := m.compressSampleCount.Add(1) - 1
	m.compressSamples[index%tickDurationSamples].Store(nanos)
}

// observeChunkFill 记录一次“进入世界铺满中心窗口”的耗时样本（纳秒）。
func (m *serverMetrics) observeChunkFill(nanos int64) {
	if nanos < 0 {
		nanos = 0
	}
	m.chunkFillSamples.Add(1)
	m.chunkFillLastNanos.Store(nanos)
	raiseAtomicMax(&m.chunkFillMaxNanos, nanos)
}

// observeChunkStreamCatchUp 记录一次“中心变化后补满窗口”的耗时样本（纳秒）。
func (m *serverMetrics) observeChunkStreamCatchUp(nanos int64) {
	if nanos < 0 {
		nanos = 0
	}
	m.chunkStreamCatchUpSamples.Add(1)
	m.chunkStreamCatchUpLastNanos.Store(nanos)
	raiseAtomicMax(&m.chunkStreamCatchUpMaxNanos, nanos)
}

// observeChunkStreamHoles 记录一次中心变化时的窗口空洞数与历史最大值。
func (m *serverMetrics) observeChunkStreamHoles(holes int) {
	if holes < 0 {
		holes = 0
	}
	value := int64(holes)
	m.chunkStreamHolesLast.Store(value)
	raiseAtomicMax(&m.chunkStreamHolesMax, value)
}

// observeChunkStreamQueue 记录一次中心变化后的待发送队列长度与历史最大值。
func (m *serverMetrics) observeChunkStreamQueue(length int) {
	if length < 0 {
		length = 0
	}
	value := int64(length)
	m.chunkStreamQueueLast.Store(value)
	raiseAtomicMax(&m.chunkStreamQueueMax, value)
}

// raiseAtomicMax 用 CAS 把 target 提升到至少 value（写少读多，无锁）。
func raiseAtomicMax(target *atomic.Int64, value int64) {
	for {
		current := target.Load()
		if value <= current {
			return
		}
		if target.CompareAndSwap(current, value) {
			return
		}
	}
}

// chunkPacketCacheSize 返回缓存项数（诊断/指标用）。
func (c *chunkPacketCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
