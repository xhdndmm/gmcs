//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/world"
)

// 本文件实现多线程区域化 Tick（Folia 架构）的核心区域划分器、跨区异步邮箱与并行调度器：
//   - RegionPartitioner：按活跃/强加载区块的切比雪夫邻接距离做连通分量聚类，
//     支持区域动态分裂（Split）与合并（Merge），并在拓扑变化时保留主区域 ID、
//     无损迁移或重路由跨区域邮箱任务；
//   - RegionMailbox：单区域有界异步入站队列，用于跨区实体传送、投射物接力与
//     边界方块/红石更新（禁止跨区直接持锁访问）；
//   - RegionScheduler：按工作协程上限并发推进各互不重叠 TickRegion，记录每区
//     MSPT 与吞吐指标；单区域时零额外协程开销直接内联执行。

// RegionID 唯一标识一个动态 Tick 区域。
type RegionID uint64

// RegionChunkKey 唯一标识某维度下的一个区块坐标。
type RegionChunkKey struct {
	Dim world.Dimension
	Pos world.ChunkPos
}

// RegionTaskKind 标识跨区域异步消息的类型。
type RegionTaskKind uint8

const (
	RegionTaskCustom RegionTaskKind = iota
	RegionTaskEntityTransfer
	RegionTaskProjectileTransfer
	RegionTaskBlockUpdate
)

// RegionTask 是一条发往目标区域的异步任务。
type RegionTask struct {
	Kind        RegionTaskKind
	TargetDim   world.Dimension
	TargetChunk world.ChunkPos
	SourceID    RegionID
	Payload     any
	Run         func(region *TickRegion)
}

const defaultRegionMailboxCap = 4096

// RegionMailbox 是单个 TickRegion 的并发安全入站邮箱。
type RegionMailbox struct {
	mu      sync.Mutex
	cap     int
	items   []RegionTask
	pending atomic.Int64
	dropped atomic.Uint64
}

func newRegionMailbox(capacity int) *RegionMailbox {
	if capacity <= 0 {
		capacity = defaultRegionMailboxCap
	}
	return &RegionMailbox{cap: capacity}
}

// Enqueue 将任务投递到邮箱；超过容量上限时返回 false 并计数。
func (m *RegionMailbox) Enqueue(task RegionTask) bool {
	m.mu.Lock()
	if len(m.items) >= m.cap {
		m.mu.Unlock()
		m.dropped.Add(1)
		return false
	}
	m.items = append(m.items, task)
	m.pending.Store(int64(len(m.items)))
	m.mu.Unlock()
	return true
}

// Drain 最多取出 limit 条任务追加到 dst[:0]（limit <= 0 表示全部取出）。
func (m *RegionMailbox) Drain(dst []RegionTask, limit int) []RegionTask {
	out := dst[:0]
	if m.pending.Load() == 0 {
		return out
	}
	m.mu.Lock()
	n := len(m.items)
	if n == 0 {
		m.pending.Store(0)
		m.mu.Unlock()
		return out
	}
	if limit > 0 && n > limit {
		n = limit
	}
	out = append(out, m.items[:n]...)
	if n == len(m.items) {
		clear(m.items)
		m.items = m.items[:0]
	} else {
		rem := copy(m.items, m.items[n:])
		clear(m.items[rem:])
		m.items = m.items[:rem]
	}
	m.pending.Store(int64(len(m.items)))
	m.mu.Unlock()
	return out
}

// Len 返回当前待处理任务数。
func (m *RegionMailbox) Len() int {
	return int(m.pending.Load())
}

// Dropped 返回因队列满被丢弃的任务总数。
func (m *RegionMailbox) Dropped() uint64 {
	return m.dropped.Load()
}

// TickRegion 代表同一维度内一组连通、互不重叠的活跃区块集合。
type TickRegion struct {
	ID       RegionID
	Dim      world.Dimension
	Chunks   []world.ChunkPos
	chunkSet map[world.ChunkPos]struct{}
	mailbox  *RegionMailbox

	LastTickNanos atomic.Int64
	TickCount     atomic.Uint64
}

// ContainsChunk 报告该区块是否归属当前区域。
func (r *TickRegion) ContainsChunk(pos world.ChunkPos) bool {
	_, ok := r.chunkSet[pos]
	return ok
}

// Mailbox 返回该区域的入站邮箱。
func (r *TickRegion) Mailbox() *RegionMailbox {
	return r.mailbox
}

// RegionSnapshot 是单区域的只读可观测快照。
type RegionSnapshot struct {
	ID            RegionID
	Dim           world.Dimension
	ChunkCount    int
	LastTickNanos int64
	TickCount     uint64
	PendingTasks  int
	DroppedTasks  uint64
}

// RegionReconcileStats 记录一次动态区域重算的拓扑变化统计。
type RegionReconcileStats struct {
	RegionCount int
	Created     int
	Preserved   int
	SplitCount  int
	MergeCount  int
	Rerouted    int
}

// RegionTickReport 记录一次并行区域 Tick 的汇总统计。
type RegionTickReport struct {
	RegionCount    int
	MaxRegionNanos int64
	SumRegionNanos int64
	TasksDrained   int
}

// RegionScheduler 管理动态区域划分、跨区消息路由与并行区域 Tick 执行。
type RegionScheduler struct {
	mu            sync.RWMutex
	mergeRadius   int
	mailboxCap    int
	maxWorkers    int
	nextID        uint64
	regions       map[RegionID]*TickRegion
	regionOrder   []*TickRegion
	regionCount   atomic.Int32
	chunkIndex    map[RegionChunkKey]RegionID
	r1405Seen     map[RegionChunkKey]uint64
	r1405SeenGen  uint64
	drainPool     sync.Pool
	tickStatePool sync.Pool
}

// NewRegionScheduler 创建区域调度器。
// mergeRadius 为区块连通合并半径（切比雪夫距离，<=0 默认 1）；
// maxWorkers <= 0 时默认使用 runtime.GOMAXPROCS(0)。
const maxRegionMergeRadius = 16

func NewRegionScheduler(mergeRadius, maxWorkers int) *RegionScheduler {
	if mergeRadius < 0 {
		mergeRadius = 0
	} else if mergeRadius > maxRegionMergeRadius {
		mergeRadius = maxRegionMergeRadius
	}
	if maxWorkers <= 0 {
		maxWorkers = runtime.GOMAXPROCS(0)
		if maxWorkers < 1 {
			maxWorkers = 1
		}
	}
	return &RegionScheduler{
		mergeRadius: mergeRadius,
		mailboxCap:  defaultRegionMailboxCap,
		maxWorkers:  maxWorkers,
		regions:     make(map[RegionID]*TickRegion),
		chunkIndex:  make(map[RegionChunkKey]RegionID),
	}
}

// RegionForChunk 查询某区块当前归属的区域 ID。
func (s *RegionScheduler) RegionForChunk(dim world.Dimension, pos world.ChunkPos) (RegionID, bool) {
	s.mu.RLock()
	id, ok := s.chunkIndex[RegionChunkKey{Dim: dim, Pos: pos}]
	s.mu.RUnlock()
	return id, ok
}

// RouteTask 将跨区域任务投递到目标区块当前所属区域的邮箱。
// 若目标区块尚未归属任何活跃区域，返回 false。
func (s *RegionScheduler) RouteTask(task RegionTask) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.chunkIndex[RegionChunkKey{Dim: task.TargetDim, Pos: task.TargetChunk}]
	if !ok {
		return false
	}
	region := s.regions[id]
	if region == nil {
		return false
	}
	return region.mailbox.Enqueue(task)
}

// Snapshot 返回全部活跃区域的只读状态快照（按 RegionID 升序）。
func (s *RegionScheduler) Snapshot() []RegionSnapshot {
	s.mu.RLock()
	out := make([]RegionSnapshot, 0, len(s.regionOrder))
	for _, r := range s.regionOrder {
		out = append(out, RegionSnapshot{
			ID:            r.ID,
			Dim:           r.Dim,
			ChunkCount:    len(r.Chunks),
			LastTickNanos: r.LastTickNanos.Load(),
			TickCount:     r.TickCount.Load(),
			PendingTasks:  r.mailbox.Len(),
			DroppedTasks:  r.mailbox.Dropped(),
		})
	}
	s.mu.RUnlock()
	return out
}

// Reconcile 根据当前各维度活跃/强加载区块集合重新划分互不重叠的连通区域，
// 并在发生 Split/Merge 时继承主区域 ID 与无损重路由跨区邮箱中的待处理任务。
func (s *RegionScheduler) Reconcile(active map[world.Dimension][]world.ChunkPos) RegionReconcileStats {
	s.mu.Lock()
	defer s.mu.Unlock()

	type rawComponent struct {
		dim    world.Dimension
		chunks []world.ChunkPos
		set    map[world.ChunkPos]struct{}
	}

	if len(active) == 0 && len(s.regions) == 0 {
		return RegionReconcileStats{}
	}

	var components []rawComponent
	var dimsBuf [3]world.Dimension
	dims := dimsBuf[:0]
	for dim, list := range active {
		if len(list) > 0 {
			dims = append(dims, dim)
		}
	}
	if len(dims) == 0 && len(s.regions) == 0 {
		return RegionReconcileStats{}
	}
	if s.r1405ActiveMatchesLocked(active, dims) {
		return RegionReconcileStats{
			RegionCount: len(s.regionOrder),
			Preserved:   len(s.regionOrder),
		}
	}
	slices.Sort(dims)

	r := s.mergeRadius
	var queue []world.ChunkPos
	for _, dim := range dims {
		raw := active[dim]
		unvisited := make(map[world.ChunkPos]struct{}, len(raw))
		for _, pos := range raw {
			unvisited[pos] = struct{}{}
		}
		// 按确定性坐标顺序启动 BFS，保证划分结果稳定可复现。
		ordered := make([]world.ChunkPos, 0, len(unvisited))
		for pos := range unvisited {
			ordered = append(ordered, pos)
		}
		slices.SortFunc(ordered, compareChunkPos)

		for _, seed := range ordered {
			if _, ok := unvisited[seed]; !ok {
				continue
			}
			delete(unvisited, seed)
			queue = append(queue[:0], seed)
			compChunks := make([]world.ChunkPos, 0, 8)
			compSet := make(map[world.ChunkPos]struct{}, 8)
			for head := 0; head < len(queue); head++ {
				cur := queue[head]
				compChunks = append(compChunks, cur)
				compSet[cur] = struct{}{}
				for dx := -r; dx <= r; dx++ {
					for dz := -r; dz <= r; dz++ {
						if dx == 0 && dz == 0 {
							continue
						}
						nb := world.ChunkPos{X: cur.X + dx, Z: cur.Z + dz}
						if _, ok := unvisited[nb]; ok {
							delete(unvisited, nb)
							queue = append(queue, nb)
						}
					}
				}
			}
			slices.SortFunc(compChunks, compareChunkPos)
			components = append(components, rawComponent{
				dim:    dim,
				chunks: compChunks,
				set:    compSet,
			})
		}
	}

	assignedID := make([]RegionID, len(components))
	var oldHitComps map[RegionID]int
	var stats RegionReconcileStats
	if len(s.chunkIndex) > 0 && len(components) > 0 {
		// 计算每个新分量与旧区域的重叠度，支持稳定的 ID 继承以及 Split/Merge 统计。
		type overlapPair struct {
			compIdx int
			oldID   RegionID
			overlap int
		}
		compOverlaps := make([]map[RegionID]int, len(components))
		oldHitComps = make(map[RegionID]int)
		var pairs []overlapPair
		for i, comp := range components {
			overlaps := make(map[RegionID]int)
			for _, pos := range comp.chunks {
				if oldID, ok := s.chunkIndex[RegionChunkKey{Dim: comp.dim, Pos: pos}]; ok {
					overlaps[oldID]++
				}
			}
			compOverlaps[i] = overlaps
			for oldID, cnt := range overlaps {
				oldHitComps[oldID]++
				pairs = append(pairs, overlapPair{compIdx: i, oldID: oldID, overlap: cnt})
			}
		}
		// 重叠区块越多越优先继承旧 ID；平手时按旧 ID 升序、分量索引升序保证确定性。
		slices.SortFunc(pairs, func(a, b overlapPair) int {
			if c := cmp.Compare(b.overlap, a.overlap); c != 0 {
				return c
			}
			if c := cmp.Compare(a.oldID, b.oldID); c != 0 {
				return c
			}
			return cmp.Compare(a.compIdx, b.compIdx)
		})

		usedOld := make(map[RegionID]bool)
		for _, p := range pairs {
			if assignedID[p.compIdx] != 0 || usedOld[p.oldID] {
				continue
			}
			assignedID[p.compIdx] = p.oldID
			usedOld[p.oldID] = true
			stats.Preserved++
		}
		for _, hitCount := range oldHitComps {
			if hitCount > 1 {
				stats.SplitCount += hitCount - 1
			}
		}
		for i := range components {
			if len(compOverlaps[i]) > 1 {
				stats.MergeCount += len(compOverlaps[i]) - 1
			}
			if assignedID[i] == 0 {
				s.nextID++
				assignedID[i] = RegionID(s.nextID)
				stats.Created++
			}
		}
	} else {
		for i := range components {
			s.nextID++
			assignedID[i] = RegionID(s.nextID)
			stats.Created++
		}
	}

	newRegions := make(map[RegionID]*TickRegion, len(components))
	newOrder := make([]*TickRegion, 0, len(components))
	newIndex := make(map[RegionChunkKey]RegionID, len(s.chunkIndex))
	for i, comp := range components {
		id := assignedID[i]
		var mb *RegionMailbox
		var prevTicks uint64
		var prevLast int64
		if old := s.regions[id]; old != nil {
			mb = old.mailbox
			prevTicks = old.TickCount.Load()
			prevLast = old.LastTickNanos.Load()
		} else {
			mb = newRegionMailbox(s.mailboxCap)
		}
		reg := &TickRegion{
			ID:       id,
			Dim:      comp.dim,
			Chunks:   comp.chunks,
			chunkSet: comp.set,
			mailbox:  mb,
		}
		reg.TickCount.Store(prevTicks)
		reg.LastTickNanos.Store(prevLast)
		newRegions[id] = reg
		newOrder = append(newOrder, reg)
		for _, pos := range comp.chunks {
			newIndex[RegionChunkKey{Dim: comp.dim, Pos: pos}] = id
		}
	}
	slices.SortFunc(newOrder, func(a, b *TickRegion) int {
		return cmp.Compare(a.ID, b.ID)
	})

	// 拓扑变化后重路由：
	// 1) 被合并/消失旧区域的剩余任务按 TargetChunk 重路由到新区域；
	// 2) 发生 Split 的保留区域中，目标区块已迁往子区域的任务同样重路由到对应子区域。
	var drainBuf []RegionTask
	for oldID, oldReg := range s.regions {
		kept := newRegions[oldID]
		if kept != nil && oldHitComps[oldID] <= 1 {
			continue
		}
		tasks := oldReg.mailbox.Drain(drainBuf, 0)
		if len(tasks) == 0 {
			drainBuf = tasks[:0]
			continue
		}
		for _, t := range tasks {
			if targetID, ok := newIndex[RegionChunkKey{Dim: t.TargetDim, Pos: t.TargetChunk}]; ok {
				if target := newRegions[targetID]; target != nil {
					target.mailbox.Enqueue(t)
					if targetID != oldID {
						stats.Rerouted++
					}
				}
			}
		}
		drainBuf = tasks[:0]
	}

	s.regions = newRegions
	s.regionOrder = newOrder
	s.regionCount.Store(int32(len(newOrder)))
	s.chunkIndex = newIndex
	stats.RegionCount = len(newOrder)
	return stats
}

type regionDrainBuf struct {
	tasks []RegionTask
}

func (s *RegionScheduler) getDrainBuf() *regionDrainBuf {
	if v := s.drainPool.Get(); v != nil {
		b := v.(*regionDrainBuf)
		b.tasks = b.tasks[:0]
		return b
	}
	return &regionDrainBuf{}
}

func (s *RegionScheduler) putDrainBuf(b *regionDrainBuf) {
	if b == nil {
		return
	}
	if cap(b.tasks) > 0 {
		clear(b.tasks[:cap(b.tasks)])
		b.tasks = b.tasks[:0]
	}
	s.drainPool.Put(b)
}

func runRegionTickSafe(r *TickRegion, inbound []RegionTask, tickFn func(region *TickRegion, inbound []RegionTask)) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("region worker panic recovered", "region", r.ID, "dim", r.Dim, "panic", rec)
		}
	}()
	tickFn(r, inbound)
}

type regionTickState struct {
	sched    *RegionScheduler
	ctx      context.Context
	checkCtx bool
	regions  []*TickRegion
	n        int
	tickFn   func(region *TickRegion, inbound []RegionTask)
	nextIdx  atomic.Int64
	maxNanos atomic.Int64
	sumNanos atomic.Int64
	drained  atomic.Int64
	count    atomic.Int64
	wg       sync.WaitGroup
}

func (s *RegionScheduler) getTickState() *regionTickState {
	if v := s.tickStatePool.Get(); v != nil {
		st := v.(*regionTickState)
		st.nextIdx.Store(0)
		st.maxNanos.Store(0)
		st.sumNanos.Store(0)
		st.drained.Store(0)
		st.count.Store(0)
		return st
	}
	return &regionTickState{}
}

func (s *RegionScheduler) putTickState(st *regionTickState) {
	st.sched = nil
	st.ctx = nil
	st.regions = nil
	st.tickFn = nil
	s.tickStatePool.Put(st)
}

func runRegionWorkerDone(st *regionTickState) {
	defer st.wg.Done()
	runRegionWorker(st)
}

func runRegionWorker(st *regionTickState) {
	var (
		localCount   int64
		localDrained int64
		localSum     int64
		localMax     int64
		buf          *regionDrainBuf
	)
	s := st.sched
	regions := st.regions
	n := st.n
	ctx := st.ctx
	checkCtx := st.checkCtx
	tickFn := st.tickFn
	for {
		if checkCtx && ctx.Err() != nil {
			break
		}
		idx := int(st.nextIdx.Add(1) - 1)
		if idx >= n {
			break
		}
		r := regions[idx]
		var inbound []RegionTask
		if r.mailbox.pending.Load() > 0 {
			if buf == nil {
				buf = s.getDrainBuf()
			}
			inbound = r.mailbox.Drain(buf.tasks, 0)
		}
		start := time.Now()
		runRegionTickSafe(r, inbound, tickFn)
		elapsed := time.Since(start).Nanoseconds()
		r.LastTickNanos.Store(elapsed)
		r.TickCount.Add(1)
		localCount++
		localDrained += int64(len(inbound))
		localSum += elapsed
		if elapsed > localMax {
			localMax = elapsed
		}
		if buf != nil {
			buf.tasks = inbound[:0]
		}
	}
	if buf != nil {
		s.putDrainBuf(buf)
	}
	if localCount > 0 {
		st.count.Add(localCount)
		st.drained.Add(localDrained)
		st.sumNanos.Add(localSum)
		for {
			prev := st.maxNanos.Load()
			if localMax <= prev || st.maxNanos.CompareAndSwap(prev, localMax) {
				break
			}
		}
	}
}

// TickAll 并行执行所有活跃区域的单帧 Tick，并在进入 tickFn 前取出各区域邮箱内的入站任务。
func (s *RegionScheduler) TickAll(ctx context.Context, tickFn func(region *TickRegion, inbound []RegionTask)) RegionTickReport {
	s.mu.RLock()
	regions := s.regionOrder
	workers := s.maxWorkers
	s.mu.RUnlock()

	n := len(regions)
	if n == 0 || tickFn == nil {
		return RegionTickReport{}
	}
	checkCtx := ctx != nil && ctx.Done() != nil
	if n == 1 || workers <= 1 {
		var report RegionTickReport
		var buf *regionDrainBuf
		for _, r := range regions {
			if checkCtx && ctx.Err() != nil {
				break
			}
			var inbound []RegionTask
			if r.mailbox.pending.Load() > 0 {
				if buf == nil {
					buf = s.getDrainBuf()
				}
				inbound = r.mailbox.Drain(buf.tasks, 0)
			}
			start := time.Now()
			runRegionTickSafe(r, inbound, tickFn)
			elapsed := time.Since(start).Nanoseconds()
			r.LastTickNanos.Store(elapsed)
			r.TickCount.Add(1)
			report.RegionCount++
			report.TasksDrained += len(inbound)
			report.SumRegionNanos += elapsed
			if elapsed > report.MaxRegionNanos {
				report.MaxRegionNanos = elapsed
			}
			if buf != nil {
				buf.tasks = inbound[:0]
			}
		}
		if buf != nil {
			s.putDrainBuf(buf)
		}
		return report
	}

	if workers > n {
		workers = n
	}
	st := s.getTickState()
	st.sched = s
	st.ctx = ctx
	st.checkCtx = checkCtx
	st.regions = regions
	st.n = n
	st.tickFn = tickFn
	st.wg.Add(workers - 1)
	for w := 1; w < workers; w++ {
		go runRegionWorkerDone(st)
	}
	runRegionWorker(st)
	st.wg.Wait()
	report := RegionTickReport{
		RegionCount:    int(st.count.Load()),
		MaxRegionNanos: st.maxNanos.Load(),
		SumRegionNanos: st.sumNanos.Load(),
		TasksDrained:   int(st.drained.Load()),
	}
	s.putTickState(st)
	return report
}

func compareChunkPos(a, b world.ChunkPos) int {
	if c := cmp.Compare(a.X, b.X); c != 0 {
		return c
	}
	return cmp.Compare(a.Z, b.Z)
}

// RegionCount 返回当前活跃区域数。
func (s *RegionScheduler) RegionCount() int {
	return int(s.regionCount.Load())
}

const defaultRegionReconcileInterval = 20

// RegionScheduler 返回服务器挂载的动态区域调度器。
func (s *Server) RegionScheduler() *RegionScheduler {
	return s.regionScheduler
}

// RouteRegionTask 向目标区块所属 TickRegion 投递一条跨区域异步任务。
func (s *Server) RouteRegionTask(task RegionTask) bool {
	if s.regionScheduler == nil {
		return false
	}
	return s.regionScheduler.RouteTask(task)
}

func (s *Server) collectActiveRegionChunks(players []*session) map[world.Dimension][]world.ChunkPos {
	hasForced := s.hasForceLoadedChunks()
	if len(players) == 0 && !hasForced {
		return nil
	}
	var active map[world.Dimension][]world.ChunkPos
	addChunk := func(dim world.Dimension, pos world.ChunkPos) {
		if active == nil {
			active = make(map[world.Dimension][]world.ChunkPos, 3)
		}
		active[dim] = append(active[dim], pos)
	}
	for _, p := range players {
		if p == nil || !p.isJoined() {
			continue
		}
		x, _, z, _, _ := p.playerPosition()
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(z) || math.IsInf(z, 0) ||
			math.Abs(x) > 3e7+1024 || math.Abs(z) > 3e7+1024 {
			continue
		}
		cx := int(math.Floor(x)) >> 4
		cz := int(math.Floor(z)) >> 4
		addChunk(p.dimensionID(), world.ChunkPos{X: cx, Z: cz})
	}
	if hasForced {
		for dim, chunks := range s.forceLoadSnapshot() {
			for pos := range chunks {
				addChunk(dim, pos)
			}
		}
	}
	return active
}

// ReconcileRegionsNow 立即按当前在线玩家与 /forceload 强加载区块重算区域划分。
func (s *Server) ReconcileRegionsNow() RegionReconcileStats {
	return s.reconcileRegions(s.playerSnapshot())
}

func (s *Server) reconcileRegions(players []*session) RegionReconcileStats {
	if s.regionScheduler == nil {
		return RegionReconcileStats{}
	}
	active := s.collectActiveRegionChunks(players)
	stats := s.regionScheduler.Reconcile(active)
	s.metrics.regionReconciles.Add(1)
	if stats.SplitCount > 0 {
		s.metrics.regionSplits.Add(uint64(stats.SplitCount))
	}
	if stats.MergeCount > 0 {
		s.metrics.regionMerges.Add(uint64(stats.MergeCount))
	}
	return stats
}

func runRegionInboundTasks(region *TickRegion, inbound []RegionTask) {
	for i := range inbound {
		if inbound[i].Run != nil {
			inbound[i].Run(region)
		}
	}
}

func (s *RegionScheduler) r1405ActiveMatchesLocked(active map[world.Dimension][]world.ChunkPos, dims []world.Dimension) bool {
	if len(s.chunkIndex) == 0 || len(s.regionOrder) == 0 {
		return false
	}
	s.r1405SeenGen++
	gen := s.r1405SeenGen
	if gen == 0 {
		clear(s.r1405Seen)
		s.r1405SeenGen = 1
		gen = 1
	}
	if s.r1405Seen == nil {
		s.r1405Seen = make(map[RegionChunkKey]uint64, len(s.chunkIndex))
	}
	unique := 0
	for _, dim := range dims {
		for _, pos := range active[dim] {
			key := RegionChunkKey{Dim: dim, Pos: pos}
			if _, ok := s.chunkIndex[key]; !ok {
				return false
			}
			if s.r1405Seen[key] != gen {
				s.r1405Seen[key] = gen
				unique++
			}
		}
	}
	return unique == len(s.chunkIndex)
}

func (s *Server) tickRegions(players []*session) {
	if s.regionScheduler == nil {
		return
	}
	s.regionReconcileTicks++
	needReconcile := s.regionReconcileTicks == 1 ||
		s.regionReconcileTicks%defaultRegionReconcileInterval == 0 ||
		(s.regionScheduler.RegionCount() == 0 && (len(players) > 0 || s.hasForceLoadedChunks()))
	if needReconcile {
		s.reconcileRegions(players)
	}
	if s.regionScheduler.RegionCount() == 0 {
		return
	}
	if s.r1405TickRegionsIfEmpty() {
		return
	}
	report := s.regionScheduler.TickAll(context.Background(), runRegionInboundTasks)
	if report.TasksDrained > 0 {
		s.metrics.regionTasksDrained.Add(uint64(report.TasksDrained))
	}
}

func (s *Server) r1405TickRegionsIfEmpty() bool {
	sched := s.regionScheduler
	sched.mu.RLock()
	regions := sched.regionOrder
	for _, r := range regions {
		if r.mailbox.pending.Load() > 0 {
			sched.mu.RUnlock()
			return false
		}
	}
	for _, r := range regions {
		r.LastTickNanos.Store(0)
		r.TickCount.Add(1)
	}
	sched.mu.RUnlock()
	return true
}
