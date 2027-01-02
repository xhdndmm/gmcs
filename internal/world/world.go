//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/bits"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// ErrWorldClosed 表示世界已关闭，不能再加载/生成区块。调用方（例如
// 服务器关闭时的区块卸载循环）可以据此跳过预期错误日志。
var ErrWorldClosed = errors.New("世界已关闭")

// errPrefetchCancelled 表示排队中的后台预生成请求被空闲服务器取消。
// 同步加载路径（World.Chunk）遇到它会改为自行加载，因此不会把取消
// 暴露给会话层。
var errPrefetchCancelled = errors.New("预生成请求已取消")

// ChunkPos 是一个区块坐标。
type ChunkPos struct {
	X, Z int
}

// World 管理一个维度的区块：内存缓存、磁盘持久化与地形生成。
//
// 并发模型：World 的公开方法可由多个 goroutine 调用（内部加锁）；
// 返回的 *Chunk 由调用方独占使用——当前阶段游戏逻辑不会并发修改区块，
// 保存时在锁内编码，从而避免与 Flush 的数据竞争。
type World struct {
	dir       string
	generator Generator
	// dimension 是该世界所属维度（区块加载/生成后统一赋给 Chunk，
	// 网络编码按维度裁剪 section 范围）。
	dimension Dimension

	mu        sync.RWMutex
	chunks    map[ChunkPos]*Chunk
	dirty     map[ChunkPos]struct{}
	closed    bool
	seamBlend atomic.Bool

	// 延迟光照队列：SetBlockDeferred 只入队方块光照变化，由服务器每 tick
	// 以固定预算调用 ProcessLightUpdates 分帧完成 BFS，避免爆炸/填充等
	// 大范围方块修改在单 tick 内同步完成整片光照传播。
	lightQueueMu         sync.Mutex
	lightQueue           []queuedLightUpdate
	lightQueueHead       int
	lightQueueIndex      map[[3]int]int
	activeLight          *lightUpdater
	pendingLightUpdaters []*lightUpdater
	dirtyLightChunk      map[ChunkPos]struct{}

	// 异步预生成：pending 记录进行中的区块请求（去重）；genQueue 是待生成
	// 队列；quit 在 Close 时关闭以停止 worker。
	pending  map[ChunkPos]*chunkFuture
	genQueue chan ChunkPos
	// priorityQueue 承载玩家当前可见/即将进入的区块。prefetchWorker 优先
	// 消费它，避免快速移动时同步区块排在大量远处预取之后。
	priorityQueue   chan ChunkPos
	priorityPending map[ChunkPos]struct{}
	quit            chan struct{}
	closeQuitOnce   sync.Once
	// workerWg 跟踪预生成 worker。Close 必须等 worker 退出后再释放区域
	// 文件句柄：否则 worker 可能在 ReleaseRegionHandlesUnder 之后重新
	// open 区域文件，关闭后的世界仍留下打开的文件（Windows 上导致
	// 世界目录无法删除）。
	workerWg sync.WaitGroup

	// saveMu 串行化磁盘写入，防止并发 Flush 互相覆盖区域文件。
	saveMu sync.Mutex

	// 异步保存：QueueFlushAsync 递增 asyncRequested 并唤醒 worker；
	// worker 等待短暂 coalesce 窗口后把窗口内累积的全部 dirty 区块一次
	// Flush（同区域只做一次读改写），再推进 asyncCompleted。Flush/Close
	// 仍保持同步语义，并在 Close 时先排空并停止 worker。
	asyncMu        sync.Mutex
	asyncCond      *sync.Cond
	asyncRequested uint64
	asyncCompleted uint64
	asyncStarted   bool
	asyncClosed    bool
	asyncStop      chan struct{}
	asyncStopOnce  sync.Once
	asyncWg        sync.WaitGroup
	// asyncCoalesce 是异步保存聚合窗口，默认 defaultAsyncSaveCoalesce。
	asyncCoalesce time.Duration
	// 保存观测计数：一次 SavePayloads 批次与包含的区块数。
	saveBatches atomic.Int64
	saveChunks  atomic.Int64

	// unloadMu 串行化区块卸载与关闭，避免卸载与最终保存交错造成数据丢失。
	unloadMu sync.Mutex

	// 区块加载跟踪：开启后（EnableChunkLoadTracking）把新进入内存缓存的区块
	// 位置记入 loadedChunks，由上层用 TakeLoadedChunks 取走并按需注册方块级
	// 运行时状态（例如漏斗）。未开启时不记录，避免无人消费时持续增长。
	trackChunks  bool
	loadedChunks []ChunkPos
	// pendingEntities 是生成阶段产生、等待服务器实体系统接管的实体。
	pendingEntities []PendingEntity

	// stats 是区块加载/生成与预取的累计观测值。
	stats worldStats
}

// chunkFuture 表示一次进行中的区块加载/生成；done 关闭后可从 chunks 读取
// 结果（失败时读 future.err）。
type chunkFuture struct {
	done chan struct{}
	err  error
}

// worldStats 是区块加载/生成的累计观测值（只增不减，供 MetricsSnapshot
// 计算平均耗时与预取命中率；读路径用原子操作，不参与世界锁）。
// DiskLoads 只统计成功的磁盘读取；DiskMisses 是磁盘未命中（随后生成）。
type worldStats struct {
	diskLoads      atomic.Int64
	diskLoadNanos  atomic.Int64
	diskMisses     atomic.Int64
	generations    atomic.Int64
	generateNanos  atomic.Int64
	prefetchQueued atomic.Int64
	prefetchHit    atomic.Int64
	prefetchCancel atomic.Int64
}

// WorldStats 是 World.Stats 的只读快照。
type WorldStats struct {
	DiskLoads      int64
	DiskLoadNanos  int64
	DiskMisses     int64
	Generations    int64
	GenerateNanos  int64
	PrefetchQueued int64
	PrefetchHit    int64
	PrefetchCancel int64
}

// Stats 返回区块加载/生成的累计观测值（不改变世界状态）。
func (w *World) Stats() WorldStats {
	return WorldStats{
		DiskLoads:      w.stats.diskLoads.Load(),
		DiskLoadNanos:  w.stats.diskLoadNanos.Load(),
		DiskMisses:     w.stats.diskMisses.Load(),
		Generations:    w.stats.generations.Load(),
		GenerateNanos:  w.stats.generateNanos.Load(),
		PrefetchQueued: w.stats.prefetchQueued.Load(),
		PrefetchHit:    w.stats.prefetchHit.Load(),
		PrefetchCancel: w.stats.prefetchCancel.Load(),
	}
}

// recordChunkSource 记录一次磁盘加载或地形生成及其耗时。
func (w *World) recordChunkSource(generated bool, elapsed time.Duration) {
	if generated {
		w.stats.generations.Add(1)
		w.stats.generateNanos.Add(elapsed.Nanoseconds())
		return
	}
	w.stats.diskLoads.Add(1)
	w.stats.diskLoadNanos.Add(elapsed.Nanoseconds())
}

// AsyncPrefetchWorkers 是低内存档位的异步预生成 worker 数量基准。
// 实际 worker 数由性能档位与逻辑 CPU 数共同决定（见 perf.go）。
const AsyncPrefetchWorkers = 3

// chunkLoadTrackLimit 是待消费“新加载区块”列表的长度上限。
// 超过后丢弃多余记录（调用方应配合低频全量扫描兜底）。
const chunkLoadTrackLimit = 8192

// EnableChunkLoadTracking 开启区块加载跟踪：此后每个进入内存缓存的区块
// （从磁盘加载或由生成器生成）都会被记录，直到 TakeLoadedChunks 取走。
// 用于上层在区块加载后同步方块级运行时状态（例如漏斗注册表）。
func (w *World) EnableChunkLoadTracking() {
	w.mu.Lock()
	w.trackChunks = true
	w.mu.Unlock()
}

// TakeLoadedChunks 返回并清空自上次调用以来新进入内存缓存的区块位置；
// 未开启跟踪时返回 nil。列表最多保留 chunkLoadTrackLimit 项，超出部分
// 被丢弃（调用方应有低频全量扫描兜底）。
func (w *World) TakeLoadedChunks() []ChunkPos {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.loadedChunks) == 0 {
		return nil
	}
	chunks := w.loadedChunks
	w.loadedChunks = nil
	return chunks
}

// ReturnLoadedChunks 把尚未处理的“新加载区块”放回待消费列表（放在最前面，
// 保持先加载先处理）。用于上层把单 tick 的注册工作量限制在固定上限内：
// 登录突发时一次加载数百个区块，逐 tick 分批处理可避免 Tick 线程出现长帧。
// 超过列表上限的部分丢弃（调用方有低频全量扫描兜底）。
func (w *World) ReturnLoadedChunks(positions []ChunkPos) {
	if len(positions) == 0 {
		return
	}
	w.mu.Lock()
	if len(w.loadedChunks) >= chunkLoadTrackLimit {
		w.mu.Unlock()
		return
	}
	room := chunkLoadTrackLimit - len(w.loadedChunks)
	if room < len(positions) {
		positions = positions[:room]
	}
	merged := make([]ChunkPos, 0, len(positions)+len(w.loadedChunks))
	merged = append(merged, positions...)
	merged = append(merged, w.loadedChunks...)
	w.loadedChunks = merged
	w.mu.Unlock()
}

// trackChunkLoaded 记录新加载的区块（调用方持有 w.mu 写锁）。
func (w *World) trackChunkLoaded(pos ChunkPos) {
	if !w.trackChunks || len(w.loadedChunks) >= chunkLoadTrackLimit {
		return
	}
	w.loadedChunks = append(w.loadedChunks, pos)
}

// prefetchQueueLimit 是预生成队列长度上限；队列满时丢弃请求（调用方
// 回退到同步生成）。
const prefetchQueueLimit = 4096

// Open 打开（或创建）主世界目录。
func Open(dir string, generator Generator) (*World, error) {
	return OpenDimension(dir, generator, DimensionOverworld)
}

// defaultAsyncSaveCoalesce 是异步保存聚合窗口：窗口内多个 QueueFlushAsync
// 请求与窗口内新增的 dirty 区块合并为一次 Flush/同区域单次写盘。
const defaultAsyncSaveCoalesce = 20 * time.Millisecond

// OpenDimension 打开（或创建）指定维度的世界目录。
func OpenDimension(dir string, generator Generator, dimension Dimension) (*World, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建世界目录：%w", err)
	}
	tuning := tuningForLevel(CurrentPerformanceLevel(), runtime.GOMAXPROCS(0))
	workers := tuning.PrefetchWorkers
	w := &World{
		dir:             dir,
		generator:       generator,
		dimension:       dimension,
		chunks:          make(map[ChunkPos]*Chunk),
		dirty:           make(map[ChunkPos]struct{}),
		pending:         make(map[ChunkPos]*chunkFuture),
		genQueue:        make(chan ChunkPos, tuning.PrefetchQueue),
		priorityQueue:   make(chan ChunkPos, 256),
		priorityPending: make(map[ChunkPos]struct{}),
		quit:            make(chan struct{}),
		asyncStop:       make(chan struct{}),
		asyncCoalesce:   defaultAsyncSaveCoalesce,
	}
	w.workerWg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer w.workerWg.Done()
			w.prefetchWorker()
		}()
	}
	return w, nil
}

// Prefetch 请求在后台加载/生成给定区块（不阻塞）。重复请求与已缓存区块
// 会被跳过；队列满时静默丢弃（调用方随后同步加载）。
// 生成结果与同步路径一致：写入内存缓存并标记为待保存。
func (w *World) Prefetch(positions []ChunkPos) {
	if len(positions) == 0 {
		return
	}
	// 整批一次加锁：进入世界/跨区块时一次提交数百个位置，逐位置加锁会让
	// 世界写锁频繁与 Tick 的读锁竞争。队列投递（非阻塞 channel 发送）在
	// 解锁后进行，只有队列满回滚才重新加锁（罕见路径）。
	var stackBuffer [64]ChunkPos
	accepted := stackBuffer[:0]
	if len(positions) > len(stackBuffer) {
		accepted = make([]ChunkPos, 0, len(positions))
	}
	hits := 0
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	for _, pos := range positions {
		if _, cached := w.chunks[pos]; cached {
			hits++
			continue
		}
		if _, inFlight := w.pending[pos]; inFlight {
			hits++
			continue
		}
		w.pending[pos] = &chunkFuture{done: make(chan struct{})}
		accepted = append(accepted, pos)
	}
	w.mu.Unlock()
	if hits > 0 {
		w.stats.prefetchHit.Add(int64(hits))
	}
	if len(accepted) > 0 {
		w.stats.prefetchQueued.Add(int64(len(accepted)))
	}
	for _, pos := range accepted {
		select {
		case w.genQueue <- pos:
		default:
			// 队列已满：撤销请求（同步路径会处理）。
			w.mu.Lock()
			if future, ok := w.pending[pos]; ok {
				future.err = fmt.Errorf("预生成队列已满")
				close(future.done)
				delete(w.pending, pos)
			}
			w.mu.Unlock()
		}
	}
}

// PrefetchPriority 请求在后台优先生成给定区块。用于玩家视距内/即将跨入的
// 区块：这些区块不能排在旧的低优先级预取之后，否则快速移动会同步等待生成。
// 与 Prefetch 一样只登记去重请求，真正的加载/生成在 worker 中完成。
func (w *World) PrefetchPriority(positions []ChunkPos) {
	if len(positions) == 0 {
		return
	}
	type prefetchEntry struct {
		pos    ChunkPos
		future *chunkFuture // 仅当本次调用新建时非空
	}
	var stackBuffer [32]prefetchEntry
	accepted := stackBuffer[:0]
	if len(positions) > len(stackBuffer) {
		accepted = make([]prefetchEntry, 0, len(positions))
	}
	hits := 0
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	for _, pos := range positions {
		if _, cached := w.chunks[pos]; cached {
			hits++
			continue
		}
		var created *chunkFuture
		if _, inFlight := w.pending[pos]; !inFlight {
			created = &chunkFuture{done: make(chan struct{})}
			w.pending[pos] = created
		}
		if _, alreadyQueued := w.priorityPending[pos]; alreadyQueued {
			hits++
			continue
		}
		w.priorityPending[pos] = struct{}{}
		accepted = append(accepted, prefetchEntry{pos: pos, future: created})
	}
	w.mu.Unlock()
	if hits > 0 {
		w.stats.prefetchHit.Add(int64(hits))
	}
	if len(accepted) > 0 {
		w.stats.prefetchQueued.Add(int64(len(accepted)))
	}
	for _, entry := range accepted {
		pos := entry.pos
		select {
		case w.priorityQueue <- pos:
		default:
			// 高优先级队列也满：退回普通队列，至少保证请求不会丢失。
			w.mu.Lock()
			delete(w.priorityPending, pos)
			w.mu.Unlock()
			select {
			case w.genQueue <- pos:
			default:
				if entry.future != nil {
					w.mu.Lock()
					if future, ok := w.pending[pos]; ok && future == entry.future {
						future.err = fmt.Errorf("预生成队列已满")
						close(future.done)
						delete(w.pending, pos)
					}
					w.mu.Unlock()
				}
			}
		}
	}
}

// CancelPrefetch 取消所有仍在队列中的后台预生成请求（空闲服务器
// 卸载全部区块后调用）：防止 worker 继续生成无人使用的区块，把刚卸载的
// 区块重新发布回内存，造成每 5 秒一次的 unload→generate→save 抖动。
// 正在生成的请求不等待；其结果会因 pending 已被删除而被丢弃。
// 被取消位置的同步等待者会收到 errPrefetchCancelled 并改为自行加载。
func (w *World) CancelPrefetch() int {
	cancelled := 0
	w.mu.Lock()
	for {
		select {
		case pos := <-w.priorityQueue:
			delete(w.priorityPending, pos)
			cancelled += w.cancelPendingLocked(pos)
			continue
		default:
		}
		break
	}
	for {
		select {
		case pos := <-w.genQueue:
			cancelled += w.cancelPendingLocked(pos)
			continue
		default:
		}
		break
	}
	w.mu.Unlock()
	if cancelled > 0 {
		w.stats.prefetchCancel.Add(int64(cancelled))
	}
	return cancelled
}

// cancelPendingLocked 取消一个位置的未来请求（调用方持有 w.mu）。
func (w *World) cancelPendingLocked(pos ChunkPos) int {
	future, ok := w.pending[pos]
	if !ok {
		return 0
	}
	delete(w.pending, pos)
	future.err = errPrefetchCancelled
	close(future.done)
	return 1
}

// nextPrefetch 优先取高优先级队列；没有时再取普通预取队列。
func (w *World) nextPrefetch() (ChunkPos, bool) {
	for {
		select {
		case <-w.quit:
			return ChunkPos{}, false
		default:
		}
		select {
		case pos := <-w.priorityQueue:
			w.mu.Lock()
			delete(w.priorityPending, pos)
			w.mu.Unlock()
			return pos, true
		default:
		}
		select {
		case pos := <-w.priorityQueue:
			w.mu.Lock()
			delete(w.priorityPending, pos)
			w.mu.Unlock()
			return pos, true
		case pos := <-w.genQueue:
			return pos, true
		case <-w.quit:
			return ChunkPos{}, false
		}
	}
}

// prefetchWorker 消费预生成队列：加载磁盘区块或调用生成器，然后发布结果。
// quit 关闭后退会出（未处理的请求由 Close 统一解决）。
func (w *World) prefetchWorker() {
	for {
		pos, ok := w.nextPrefetch()
		if !ok {
			return
		}

		w.mu.Lock()
		_, stillPending := w.pending[pos]
		closed := w.closed
		w.mu.Unlock()
		if !stillPending || closed {
			continue
		}

		start := time.Now()
		chunk, err := LoadChunk(w.dir, pos.X, pos.Z)
		generated := false
		if err == nil && chunk == nil {
			start = time.Now()
			chunk = w.generator.GenerateChunk(pos.X, pos.Z)
			w.blendGeneratedChunkSeams(chunk)
			w.recordChunkSource(true, time.Since(start))
			w.stats.diskMisses.Add(1)
			generated = true
		} else {
			w.recordChunkSource(false, time.Since(start))
		}

		w.mu.Lock()
		published := w.publishChunkLoad(pos, chunk, generated, err)
		w.mu.Unlock()
		if published && err == nil {
			w.seedChunkBoundaryLight(chunk)
		}
	}
}

// publishChunkLoad 发布一次区块加载/生成的结果（调用方持有 w.mu 写锁）。
// Close 可能已提前解决并删除请求：此时丢弃结果并返回 false。
// 同步路径（Chunk）与异步预生成（prefetchWorker）共用，
// 保证两条路径的发布语义完全一致。
func (w *World) publishChunkLoad(pos ChunkPos, chunk *Chunk, generated bool, err error) bool {
	future, inFlight := w.pending[pos]
	if !inFlight {
		return false
	}
	if err != nil || w.closed {
		delete(w.pending, pos)
		future.err = err
		close(future.done)
		return false
	}
	if chunk.Dimension() != w.dimension {
		chunk.SetDimension(w.dimension)
	}
	w.chunks[pos] = chunk
	if pending := chunk.TakeGeneratedEntities(); len(pending) > 0 {
		for index := range pending {
			pending[index].Dim = w.dimension
		}
		w.pendingEntities = append(w.pendingEntities, pending...)
	}
	w.trackChunkLoaded(pos)
	if generated {
		w.dirty[pos] = struct{}{}
	}
	delete(w.pending, pos)
	future.err = nil
	close(future.done)
	return true
}

// Dimension 返回世界所属维度。
func (w *World) Dimension() Dimension {
	return w.dimension
}

// Dir 返回世界目录。
func (w *World) Dir() string {
	return w.dir
}

// SurfaceY 返回世界坐标 (x, z) 处生成器给出的地形表面 Y（最高固体方块）。
// 用于出生点等需要与生成器一致的场景。
func (w *World) SurfaceY(x, z int) int {
	return w.generator.SurfaceY(x, z)
}

// GroundY 返回世界坐标 (x, z) 处可供站立的脚部 Y 坐标（最高非空气、
// 非水方块的上一格）；该列没有地面时返回 false。区块不存在时按需生成。
func (w *World) GroundY(x, z int) (float64, bool) {
	chunk, err := w.Chunk(floorDiv(x, SectionSize), floorDiv(z, SectionSize))
	if err != nil {
		return 0, false
	}
	y, ok := chunk.TopSolidY(floorMod(x, SectionSize), floorMod(z, SectionSize))
	if !ok {
		return 0, false
	}
	return float64(y + 1), true
}

// GroundYLoaded 与 GroundY 相同，但只读取已加载区块：区块不在内存时返回
// false，不触发磁盘加载或地形生成。供 Tick 线程上的生成点选择使用。
func (w *World) GroundYLoaded(x, z int) (float64, bool) {
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if chunk == nil {
		return 0, false
	}
	y, ok := chunk.TopSolidY(x&15, z&15)
	if !ok {
		return 0, false
	}
	return float64(y + 1), true
}

// TopBlockLoaded 读取已加载区块列顶，区块不在内存时返回 false；不触发加载。
func (w *World) TopBlockLoaded(x, z int) (uint16, int, bool) {
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if chunk == nil {
		return 0, 0, false
	}
	return chunk.TopBlock(x&15, z&15)
}

// TopBlock 返回世界坐标 (x, z) 处最高的非空气方块（包括水）。
func (w *World) TopBlock(x, z int) (uint16, int, bool) {
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return 0, 0, false
	}
	return chunk.TopBlock(x&15, z&15)
}

// ColumnAtLoaded 读取已加载区块的方块列信息，区块不在内存时返回 false；
// 不触发磁盘加载或地形生成（供随机刻/天气抽样使用）。
func (w *World) ColumnAtLoaded(x, z int) (Column, bool) {
	w.mu.RLock()
	chunk, ok := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if !ok {
		return Column{}, false
	}
	return chunk.Column(x&15, z&15), true
}

// ColumnAt 返回世界坐标 (x, z) 对应列的高度信息（按列缓存，方块修改后失效）。
// 一次调用即可获得 TopBlock 与 GroundY 两者所需的数据，供生物移动等
// 频繁查询的路径使用。区块不可用时返回 false。
func (w *World) ColumnAt(x, z int) (Column, bool) {
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return Column{}, false
	}
	return chunk.Column(x&15, z&15), true
}

// LoadedChunk 返回已在内存中的区块指针，未加载时返回 nil；不触发磁盘加载或地形生成。
// 供并行 AI 感知/寻路工作协程做短周期区块句柄缓存，避免每格重复获取 w.mu.RLock。
func (w *World) LoadedChunk(cx, cz int) *Chunk {
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
	w.mu.RUnlock()
	return chunk
}

// BlockAtLoaded 读取已加载区块上的方块状态，区块不在内存时返回 ok=false。
// 与 BlockAt 不同，它绝不触发磁盘加载或地形生成，适合随机刻/天气抽样等
// “只处理已加载区块”的路径（原版随机刻只发生在 ticking chunk 中）。
func (w *World) BlockAtLoaded(x, y, z int) (uint16, bool) {
	if _, ok := SectionIndex(y); !ok {
		return AirBlock, false
	}
	w.mu.RLock()
	chunk, ok := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if !ok {
		return AirBlock, false
	}
	return chunk.GetBlockState(x&15, y, z&15), true
}

// BlockAtNoLoad 与 BlockAt 相同，但区块不在内存时直接返回空气，绝不触发
// 磁盘加载或地形生成。Tick 线程上的方块更新级联、随机刻与红石观察者
// 必须使用它（未加载区块本来就不参与模拟）。
func (w *World) BlockAtNoLoad(x, y, z int) uint16 {
	state, _ := w.BlockAtLoaded(x, y, z)
	return state
}

// BlockPairNoLoad 在单次世界读锁与单次区块读锁内读取同列 (x, z) 上两个高度的方块状态，
// 区块未加载或坐标越界返回空气。
func (w *World) BlockPairNoLoad(x, y1, y2, z int) (uint16, uint16) {
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if chunk == nil {
		return AirBlock, AirBlock
	}
	return chunk.GetBlockStatePair(x&15, y1, y2, z&15)
}

// BlockAt 返回世界坐标处方块的方块状态；超出世界高度或区块不可用时返回空气。
func (w *World) BlockAt(x, y, z int) uint16 {
	if _, ok := SectionIndex(y); !ok {
		return AirBlock
	}
	cx, cz := x>>4, z>>4
	localX, localZ := x&15, z&15
	// 快路径：区块已加载时用读锁查询（实体物理/实体进入方块扫描等逐格读取
	// 非常频繁，避免每格取得排他锁与加载/生成分支）。
	w.mu.RLock()
	chunk, ok := w.chunks[ChunkPos{X: cx, Z: cz}]
	w.mu.RUnlock()
	if ok {
		return chunk.GetBlockState(localX, y, localZ)
	}
	// 慢路径：区块不在内存中时保持原有语义（从磁盘加载或生成）。
	loaded, err := w.Chunk(cx, cz)
	if err != nil {
		return AirBlock
	}
	return loaded.GetBlockState(localX, y, localZ)
}

// LoadedColumn 读取已加载区块上 (x, z) 列在 y ∈ [y1, y2] 闭区间内的方块状态，
// 按从低到高的顺序写入 dst（最多 len(dst) 个），返回写入数量；区块未加载时
// 返回 0。与逐格调用 BlockAt 相比，区块只解析/加锁一次，适合实体物理与
// 实体进入方块扫描这类小范围连续读取；不触发区块加载或地形生成。
func (w *World) LoadedColumn(x, y1, y2, z int, dst []uint16) int {
	if w == nil || y2 < y1 || len(dst) == 0 {
		return 0
	}
	w.mu.RLock()
	chunk, ok := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if !ok {
		return 0
	}
	return chunk.CopyColumn(x&15, y1, y2, z&15, dst)
}

// SetBlock 设置世界坐标处方块的状态并标记区块待保存（下一次 Flush/卸载时落盘）。
// 超出世界高度或区块不可用时返回 false。
func (w *World) SetBlock(x, y, z int, state uint16) bool {
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return false
	}
	w.setBlockInChunk(chunk, x, y, z, state)
	return true
}

// SetBlockLoaded 与 SetBlock 相同，但区块不在内存时返回 false，绝不触发
// 磁盘加载或地形生成。随机刻/方块更新级联等 Tick 线程路径必须使用它：
// 旧实现先 ChunkLoaded 再 SetBlock，卸载竞态下会在 Tick 线程同步生成区块
// （实测可在低配机器造成数秒 tick 停顿）。
func (w *World) SetBlockLoaded(x, y, z int, state uint16) bool {
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if chunk == nil {
		return false
	}
	w.setBlockInChunk(chunk, x, y, z, state)
	return true
}

// setBlockInChunk 在已解析的区块上写入方块并执行增量光照/脏标记。
func (w *World) setBlockInChunk(chunk *Chunk, x, y, z int, state uint16) {
	localX, localZ := x&15, z&15
	oldState, changed := chunk.SetBlockStateSwap(localX, y, localZ, state)
	if !changed {
		return
	}
	w.MarkDirty(chunk)
	oldProps := lightPropertyOf(oldState)
	newProps := lightPropertyOf(state)
	if oldProps.opacity != newProps.opacity || oldProps.emission != newProps.emission {
		w.updateLight(x, y, z, oldState, state)
	}
}

// SetBlockDeferred 与 SetBlock 相同，但光照变化只入队，由 ProcessLightUpdates
// 按 tick 预算推进。适用于爆炸、/fill、/clone 等可能一次改动大量方块、
// 单次同步 BFS 会阻塞 Tick 的路径。
func (w *World) SetBlockDeferred(x, y, z int, state uint16) bool {
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return false
	}
	w.setBlockInChunkDeferred(chunk, x, y, z, state)
	return true
}

// SetBlockLoadedDeferred 是 SetBlockDeferred 的不加载区块版本。
func (w *World) SetBlockLoadedDeferred(x, y, z int, state uint16) bool {
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if chunk == nil {
		return false
	}
	w.setBlockInChunkDeferred(chunk, x, y, z, state)
	return true
}

const maxLightQueueSize = 16384

func (w *World) enqueueLightUpdateLocked(event queuedLightUpdate) {
	key := [3]int{event.x, event.y, event.z}
	if w.lightQueueIndex != nil {
		if idx, ok := w.lightQueueIndex[key]; ok && idx >= w.lightQueueHead && idx < len(w.lightQueue) {
			w.lightQueue[idx].newState = event.newState
			return
		}
	}
	if len(w.lightQueue)-w.lightQueueHead >= maxLightQueueSize {
		if w.dirtyLightChunk == nil {
			w.dirtyLightChunk = make(map[ChunkPos]struct{})
		}
		w.dirtyLightChunk[ChunkPos{X: floorDiv(event.x, SectionSize), Z: floorDiv(event.z, SectionSize)}] = struct{}{}
		return
	}
	if w.lightQueueIndex == nil {
		w.lightQueueIndex = make(map[[3]int]int)
	}
	w.lightQueueIndex[key] = len(w.lightQueue)
	w.lightQueue = append(w.lightQueue, event)
}

func (w *World) setBlockInChunkDeferred(chunk *Chunk, x, y, z int, state uint16) {
	localX, localZ := x&15, z&15
	oldState, changed := chunk.SetBlockStateSwap(localX, y, localZ, state)
	if !changed {
		return
	}
	oldProps := lightPropertyOf(oldState)
	newProps := lightPropertyOf(state)
	if oldProps.opacity != newProps.opacity || oldProps.emission != newProps.emission {
		w.lightQueueMu.Lock()
		w.enqueueLightUpdateLocked(queuedLightUpdate{x: x, y: y, z: z, oldState: oldState, newState: state})
		w.lightQueueMu.Unlock()
	}
	w.MarkDirty(chunk)
}

// BlockEntityAt 返回世界坐标处的方块实体数据；不存在时返回空数据。
func (w *World) BlockEntityAt(x, y, z int) (BlockEntity, error) {
	if _, ok := SectionIndex(y); !ok {
		return BlockEntity{}, nil
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return BlockEntity{}, err
	}
	entity, _ := chunk.BlockEntityAt(x&15, y, z&15)
	return entity, nil
}

// ReadBlockEntityItems 将世界坐标处方块实体的槽位零分配拷贝到 dst。
func (w *World) ReadBlockEntityItems(x, y, z int, dst []ContainerItem) (int, bool, error) {
	if _, ok := SectionIndex(y); !ok {
		return 0, false, nil
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return 0, false, err
	}
	n, ok := chunk.ReadBlockEntityItems(x&15, y, z&15, dst)
	return n, ok, nil
}

// SetBlockEntity 设置世界坐标处的方块实体数据并标记区块待保存。
func (w *World) SetBlockEntity(x, y, z int, entity BlockEntity) error {
	if _, ok := SectionIndex(y); !ok {
		return nil
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return err
	}
	chunk.SetBlockEntity(x&15, y, z&15, entity)
	w.MarkDirty(chunk)
	return nil
}

// SetBlockEntityItems 就地更新世界坐标处方块实体的槽位（及可选的传送冷却）
// 并标记区块待保存，复用底层切片以消除高频容器搬运的分配开销。
func (w *World) SetBlockEntityItems(x, y, z int, typeID int32, src []ContainerItem, cooldown int32, updateCooldown bool) error {
	if _, ok := SectionIndex(y); !ok {
		return nil
	}
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		return err
	}
	chunk.SetBlockEntityItems(x&15, y, z&15, typeID, src, cooldown, updateCooldown)
	w.MarkDirty(chunk)
	return nil
}

// SetTransferCooldown 就地更新世界坐标处方块实体的传送冷却字段并标记区块待保存
// （漏斗每 tick 递减时调用：不重建槽位数组，也不产生闭包分配）。
// 为降低高频调用的锁开销，这里先用读锁查找区块并判断是否已标脏，
// 仅在首次标脏时升级为写锁；且不触发区块加载（仅更新已在内存中的区块）。
func (w *World) SetTransferCooldown(x, y, z int, cooldown int32) bool {
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	w.mu.RLock()
	chunk, ok := w.chunks[pos]
	var alreadyDirty bool
	if ok {
		_, alreadyDirty = w.dirty[pos]
	}
	w.mu.RUnlock()
	if !ok {
		return false
	}
	if !chunk.SetTransferCooldown(x&15, y, z&15, cooldown) {
		return false
	}
	if !alreadyDirty {
		w.mu.Lock()
		w.dirty[pos] = struct{}{}
		w.mu.Unlock()
	}
	return true
}

// RemoveBlockEntity 清除世界坐标处的方块实体数据并标记区块待保存。
func (w *World) RemoveBlockEntity(x, y, z int) error {
	if _, ok := SectionIndex(y); !ok {
		return nil
	}
	chunk, err := w.Chunk(floorDiv(x, SectionSize), floorDiv(z, SectionSize))
	if err != nil {
		return err
	}
	chunk.RemoveBlockEntity(floorMod(x, SectionSize), y, floorMod(z, SectionSize))
	w.MarkDirty(chunk)
	return nil
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorMod(a, b int) int {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

// Chunk 返回区块：依次尝试内存缓存、进行中的请求、磁盘文件，最后调用
// 生成器生成。新生成的区块会被标记为需要保存。
//
// 缓存命中（绝大多数调用：列/高度/方块查询经此入口）只取读锁，
// 并发查询互不阻塞；磁盘读取与地形生成都在 w.mu 之外执行：没有进行中
// 的请求时，本调用注册一个请求（与 Prefetch 共用去重表），在锁外完成
// IO/生成后发布；期间其他 goroutine 对同一区块的请求等待同一结果。
func (w *World) Chunk(x, z int) (*Chunk, error) {
	pos := ChunkPos{X: x, Z: z}
	for {
		// 快路径：缓存命中（读锁）。关闭状态必须与缓存一起在同一次读锁内
		// 判定：预生成 worker 可能在 Close 之前把区块发布进缓存，
		// 关闭后的调用必须一律报错（见 TestPrefetchAfterClose）。
		w.mu.RLock()
		chunk, ok := w.chunks[pos]
		closed := w.closed
		w.mu.RUnlock()
		if closed {
			return nil, ErrWorldClosed
		}
		if ok {
			return chunk, nil
		}
		w.mu.Lock()
		if w.closed {
			w.mu.Unlock()
			return nil, ErrWorldClosed
		}
		if chunk, ok := w.chunks[pos]; ok {
			w.mu.Unlock()
			return chunk, nil
		}
		if future, inFlight := w.pending[pos]; inFlight {
			w.mu.Unlock()
			// 等待进行中的异步加载/生成，然后重新读取结果。
			<-future.done
			if errors.Is(future.err, errPrefetchCancelled) {
				// 空闲服务器取消了排队的预生成：同步路径自行加载。
				continue
			}
			if future.err != nil {
				return nil, future.err
			}
			continue
		}
		// 没有进行中的请求：注册本 goroutine 的请求并在锁外完成
		// 磁盘读取/地形生成（与其他 goroutine 的同一请求去重）。
		w.pending[pos] = &chunkFuture{done: make(chan struct{})}
		w.mu.Unlock()

		start := time.Now()
		chunk, err := LoadChunk(w.dir, x, z)
		generated := false
		if err == nil && chunk == nil {
			start = time.Now()
			chunk = w.generator.GenerateChunk(x, z)
			w.blendGeneratedChunkSeams(chunk)
			w.recordChunkSource(true, time.Since(start))
			w.stats.diskMisses.Add(1)
			generated = true
		} else {
			w.recordChunkSource(false, time.Since(start))
		}

		w.mu.Lock()
		published := w.publishChunkLoad(pos, chunk, generated, err)
		w.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if !published {
			// 请求被 Close 取消（世界已关闭）。
			return nil, ErrWorldClosed
		}
		w.seedChunkBoundaryLight(chunk)
		return chunk, nil
	}
}

// ForEachBlockEntity 遍历当前已加载区块中的方块实体。维度与坐标由 fn 的
// 世界坐标参数给出；不触发区块加载。
func (w *World) ForEachBlockEntity(fn func(dim Dimension, x, y, z int, entity BlockEntity)) {
	var stackBuf [8]*Chunk
	chunks := stackBuf[:0]
	w.mu.RLock()
	for _, chunk := range w.chunks {
		if chunk.blockEntityCount.Load() > 0 {
			chunks = append(chunks, chunk)
		}
	}
	w.mu.RUnlock()
	if len(chunks) == 0 {
		return
	}
	for _, chunk := range chunks {
		minX, minZ := chunk.X*SectionSize, chunk.Z*SectionSize
		chunk.ForEachBlockEntity(func(x, y, z int, entity BlockEntity) {
			fn(w.dimension, minX+x, y, minZ+z, entity)
		})
	}
}

// TakeGeneratedEntities 返回并清空生成阶段产生的待接管实体。
func (w *World) TakeGeneratedEntities() []PendingEntity {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pendingEntities) == 0 {
		return nil
	}
	entities := w.pendingEntities
	w.pendingEntities = nil
	return entities
}

// MarkDirty 标记区块需要保存。
func (w *World) MarkDirty(chunk *Chunk) {
	pos := ChunkPos{X: chunk.X, Z: chunk.Z}
	w.mu.RLock()
	_, already := w.dirty[pos]
	w.mu.RUnlock()
	if already {
		return
	}
	w.mu.Lock()
	w.dirty[pos] = struct{}{}
	w.mu.Unlock()
}

// DirtyCount 返回待保存的区块数量。
func (w *World) DirtyCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.dirty)
}

// PendingCount 返回正在加载/生成中的区块请求数量（观测与空闲释放用）。
// 空闲卸载需要同时等待这些请求发布，否则刚卸载完又有在途区块写回缓存。
func (w *World) PendingCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.pending)
}

// ChunkCount 返回内存缓存中的区块数量（观测与测试用）。
func (w *World) ChunkCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.chunks)
}

// FurnaceBlockPositions 返回当前已加载区块中指定类型方块实体的世界坐标快照
// （熔炉 Tick 扫描用；调用方随后按坐标读写方块实体）。
func (w *World) FurnaceBlockPositions(typeIDs map[int32]bool) [][3]int {
	var stackBuf [8]*Chunk
	chunks := stackBuf[:0]
	w.mu.RLock()
	for _, chunk := range w.chunks {
		if chunk.blockEntityCount.Load() > 0 {
			chunks = append(chunks, chunk)
		}
	}
	w.mu.RUnlock()
	if len(chunks) == 0 {
		return nil
	}
	var result [][3]int
	for _, chunk := range chunks {
		baseX, baseZ := chunk.X*SectionSize, chunk.Z*SectionSize
		chunk.mu.RLock()
		for index, entity := range chunk.blockEntities {
			if !typeIDs[entity.TypeID] {
				continue
			}
			x := index & 0xF
			z := (index >> 4) & 0xF
			y := (index >> 8) + WorldMinY
			result = append(result, [3]int{baseX + x, y, baseZ + z})
		}
		chunk.mu.RUnlock()
	}
	return result
}

// BlockStatePositions 返回当前已加载区块中含有满足 match 的方块状态的坐标快照
// （先用 section 调色板快速排除不含目标状态的 section；直连（16 位）模式逐格检查）。
// 用于按方块种类注册运行时状态（例如尚无方块实体记录的空漏斗）。
func (w *World) BlockStatePositions(match func(uint16) bool) [][3]int {
	type chunkEntry struct {
		pos   ChunkPos
		chunk *Chunk
	}
	var stackBuf [64]chunkEntry
	var chunks []chunkEntry
	w.mu.RLock()
	if len(w.chunks) <= len(stackBuf) {
		chunks = stackBuf[:0]
	} else {
		chunks = make([]chunkEntry, 0, len(w.chunks))
	}
	for pos, chunk := range w.chunks {
		chunks = append(chunks, chunkEntry{pos: pos, chunk: chunk})
	}
	w.mu.RUnlock()
	var result [][3]int
	for _, entry := range chunks {
		entry.chunk.mu.RLock()
		result = appendSectionMatches(result, entry.chunk, entry.pos, match)
		entry.chunk.mu.RUnlock()
	}
	return result
}

// BlockStatePositionsInRadius 返回以方块坐标 (x, z) 为中心、水平半径 radius
// 格内**已加载**区块中匹配 match 的方块坐标快照（不触发区块加载或生成）。
// 与 BlockStatePositions 一样先用 section 调色板排除不含目标状态的 section，
// 再在命中的 section 内逐格检查，因此对“少数目标方块”的搜索很便宜。
func (w *World) BlockStatePositionsInRadius(x, z, radius int, match func(uint16) bool) [][3]int {
	if radius < 0 {
		radius = 0
	}
	minCX, maxCX := (x-radius)>>4, (x+radius)>>4
	minCZ, maxCZ := (z-radius)>>4, (z+radius)>>4
	type chunkEntry struct {
		pos   ChunkPos
		chunk *Chunk
	}
	var stackBuf [16]chunkEntry
	chunks := stackBuf[:0]
	w.mu.RLock()
	if numChunks, ok := denseChunkScanCount(minCX, maxCX, minCZ, maxCZ); ok {
		if numChunks > len(stackBuf) {
			chunks = make([]chunkEntry, 0, numChunks)
		}
		for cx := minCX; cx <= maxCX; cx++ {
			for cz := minCZ; cz <= maxCZ; cz++ {
				pos := ChunkPos{X: cx, Z: cz}
				if chunk := w.chunks[pos]; chunk != nil {
					chunks = append(chunks, chunkEntry{pos: pos, chunk: chunk})
				}
			}
		}
	} else {
		for pos, chunk := range w.chunks {
			if pos.X < minCX || pos.X > maxCX || pos.Z < minCZ || pos.Z > maxCZ {
				continue
			}
			chunks = append(chunks, chunkEntry{pos: pos, chunk: chunk})
		}
	}
	w.mu.RUnlock()
	var result [][3]int
	for _, entry := range chunks {
		entry.chunk.mu.RLock()
		result = appendSectionMatches(result, entry.chunk, entry.pos, match)
		entry.chunk.mu.RUnlock()
	}
	// 区块级预筛是矩形范围，仍需按半径精确过滤。
	kept := result[:0]
	for _, point := range result {
		dx, dz := point[0]-x, point[2]-z
		if dx < 0 {
			dx = -dx
		}
		if dz < 0 {
			dz = -dz
		}
		if dx > radius || dz > radius {
			continue
		}
		kept = append(kept, point)
	}
	return kept
}

// ChunkBlockStatePositions 返回指定区块（区块坐标）中匹配 match 的方块坐标快照；
// 区块不在内存缓存中时返回 nil（不触发加载或生成）。
func (w *World) ChunkBlockStatePositions(cx, cz int, match func(uint16) bool) [][3]int {
	pos := ChunkPos{X: cx, Z: cz}
	w.mu.RLock()
	chunk := w.chunks[pos]
	w.mu.RUnlock()
	if chunk == nil {
		return nil
	}
	chunk.mu.RLock()
	defer chunk.mu.RUnlock()
	return appendSectionMatches(nil, chunk, pos, match)
}

// appendSectionMatches 把 chunk 中匹配 match 的方块坐标追加到 result
// （调用方持有 chunk.mu 读锁）。先用 section 的调色板构建 256 位命中掩码，
// 不含目标状态的 section 直接跳过；uniform/调色板模式均走词级快速扫描。
func appendSectionMatches(result [][3]int, chunk *Chunk, pos ChunkPos, match func(uint16) bool) [][3]int {
	baseX := pos.X * SectionSize
	baseZ := pos.Z * SectionSize
	var stack [16][3]int
	stackLen := 0
	emit := func(pt [3]int) {
		if result == nil {
			if stackLen < len(stack) {
				stack[stackLen] = pt
				stackLen++
				return
			}
			result = make([][3]int, stackLen, stackLen*2)
			copy(result, stack[:stackLen])
			stackLen = 0
		}
		result = append(result, pt)
	}

	for sectionIndex, section := range chunk.sections {
		if section == nil || section.storage.allAir() {
			continue
		}
		st := &section.storage
		baseY := WorldMinY + sectionIndex*SectionSize
		switch {
		case st.bits == 0:
			if !match(st.uniform) {
				continue
			}
			if result == nil {
				need := stackLen + SectionVolume
				result = make([][3]int, stackLen, need)
				copy(result, stack[:stackLen])
				stackLen = 0
			} else if cap(result)-len(result) < SectionVolume {
				grown := make([][3]int, len(result), len(result)+SectionVolume)
				copy(grown, result)
				result = grown
			}
			start := len(result)
			result = result[:start+SectionVolume]
			out := result[start:]
			idx := 0
			for ly := 0; ly < SectionSize; ly++ {
				wy := baseY + ly
				for lz := 0; lz < SectionSize; lz++ {
					wz := baseZ + lz
					for lx := 0; lx < SectionSize; lx++ {
						out[idx] = [3]int{baseX + lx, wy, wz}
						idx++
					}
				}
			}

		case st.palette != nil:
			var matched [4]uint64
			anyMatch := false
			for i, state := range st.palette {
				if match(state) {
					matched[i>>6] |= uint64(1) << (uint(i) & 63)
					anyMatch = true
				}
			}
			if !anyMatch {
				continue
			}
			matchZero := matched[0]&1 != 0
			switch st.bits {
			case 1:
				matchOne := matched[0]&2 != 0
				if matchZero && matchOne {
					if result == nil {
						need := stackLen + SectionVolume
						result = make([][3]int, stackLen, need)
						copy(result, stack[:stackLen])
						stackLen = 0
					} else if cap(result)-len(result) < SectionVolume {
						grown := make([][3]int, len(result), len(result)+SectionVolume)
						copy(grown, result)
						result = grown
					}
					start := len(result)
					result = result[:start+SectionVolume]
					out := result[start:]
					idx := 0
					for ly := 0; ly < SectionSize; ly++ {
						wy := baseY + ly
						for lz := 0; lz < SectionSize; lz++ {
							wz := baseZ + lz
							for lx := 0; lx < SectionSize; lx++ {
								out[idx] = [3]int{baseX + lx, wy, wz}
								idx++
							}
						}
					}
					continue
				}
				for wIdx, word := range st.data {
					if matchZero {
						word = ^word
					}
					baseIdx := wIdx << 6
					for word != 0 {
						tz := bits.TrailingZeros64(word)
						index := baseIdx + tz
						emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
						word &= word - 1
					}
				}
			case 2:
				m0 := matched[0]
				for wIdx, word := range st.data {
					if word == 0 && !matchZero {
						continue
					}
					baseIdx := wIdx << 5
					for slot := 0; slot < 32; slot++ {
						if m0&(uint64(1)<<(word&3)) != 0 {
							index := baseIdx + slot
							emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
						}
						word >>= 2
					}
				}
			case 4:
				m0 := matched[0]
				for wIdx, word := range st.data {
					if word == 0 && !matchZero {
						continue
					}
					baseIdx := wIdx << 4
					for slot := 0; slot < 16; slot++ {
						if m0&(uint64(1)<<(word&0xF)) != 0 {
							index := baseIdx + slot
							emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
						}
						word >>= 4
					}
				}
			case 8:
				for wIdx, word := range st.data {
					if word == 0 && !matchZero {
						continue
					}
					baseIdx := wIdx << 3
					for slot := 0; slot < 8; slot++ {
						pIdx := word & 0xFF
						if matched[pIdx>>6]&(uint64(1)<<(pIdx&63)) != 0 {
							index := baseIdx + slot
							emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
						}
						word >>= 8
					}
				}
			default:
				for index := 0; index < SectionVolume; index++ {
					if !match(st.at(index)) {
						continue
					}
					emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
				}
			}

		default:
			// 直连（16 位）模式：每 64 位字包含 4 个方块状态。
			for wIdx, word := range st.data {
				baseIdx := wIdx << 2
				if match(uint16(word)) {
					index := baseIdx
					emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
				}
				if match(uint16(word >> 16)) {
					index := baseIdx + 1
					emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
				}
				if match(uint16(word >> 32)) {
					index := baseIdx + 2
					emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
				}
				if match(uint16(word >> 48)) {
					index := baseIdx + 3
					emit([3]int{baseX + (index & 0xF), (index >> 8) + baseY, baseZ + ((index >> 4) & 0xF)})
				}
			}
		}
	}
	if result == nil && stackLen > 0 {
		result = make([][3]int, stackLen)
		copy(result, stack[:stackLen])
	}
	return result
}

// MatchedBlock 是按表/谓词区域扫描命中的方块坐标与状态。
type MatchedBlock struct {
	X, Y, Z int
	State   uint16
}

// mayContainTable 报告存储调色板中是否可能含有 table[state] != 0 的方块状态。
func (st *sectionStorage) mayContainTable(table *[65536]uint8) bool {
	switch {
	case st.bits == 0:
		return st.uniform != AirBlock && table[st.uniform] != 0
	case st.palette != nil:
		for _, state := range st.palette {
			if state != AirBlock && table[state] != 0 {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// CollectLoadedByTable 扫描 [minX..maxX]×[minY..maxY]×[minZ..maxZ] 内已加载区块中
// 满足 table[state] != 0 的方块并写入 dst（超出 dst 时追加到 extra）。每个 section
// 先用调色板 O(len(palette)) 预筛，不含目标状态的段直接跳过；调用方传入栈数组时
// 常见路径零分配。

// BlockBoxNoLoad reads a rectangular box [minX..minX+sizeX) x [minY..minY+sizeY) x
// [minZ..minZ+sizeZ) into dst (length >= sizeX*sizeY*sizeZ) under a single world
// read lock. Unloaded chunks and out-of-bounds Y cells are filled with AirBlock.
// Index layout: ((x-minX)*sizeZ + (z-minZ))*sizeY + (y-minY).
func (w *World) BlockBoxNoLoad(minX, minY, minZ, sizeX, sizeY, sizeZ int, dst []uint16) {
	if w == nil || sizeX <= 0 || sizeY <= 0 || sizeZ <= 0 {
		return
	}
	if sizeX > len(dst)/sizeY {
		return
	}
	xy := sizeX * sizeY
	if xy > len(dst)/sizeZ {
		return
	}
	total := xy * sizeZ
	clear(dst[:total])
	maxX := minX + sizeX - 1
	maxY := minY + sizeY - 1
	maxZ := minZ + sizeZ - 1
	validMinY := minY
	if validMinY < WorldMinY {
		validMinY = WorldMinY
	}
	validMaxY := maxY
	if validMaxY >= WorldMinY+WorldHeight {
		validMaxY = WorldMinY + WorldHeight - 1
	}
	if validMinY > validMaxY {
		return
	}
	s1 := (validMinY - WorldMinY) >> 4
	s2 := (validMaxY - WorldMinY) >> 4
	minCX, maxCX := minX>>4, maxX>>4
	minCZ, maxCZ := minZ>>4, maxZ>>4
	nChunks := (maxCX - minCX + 1) * (maxCZ - minCZ + 1)
	var chunkStack [4]*Chunk
	var chunks []*Chunk
	if nChunks <= len(chunkStack) {
		chunks = chunkStack[:nChunks]
	} else {
		chunks = make([]*Chunk, nChunks)
	}
	w.mu.RLock()
	idx := 0
	for cx := minCX; cx <= maxCX; cx++ {
		for cz := minCZ; cz <= maxCZ; cz++ {
			chunks[idx] = w.chunks[ChunkPos{X: cx, Z: cz}]
			idx++
		}
	}
	w.mu.RUnlock()

	idx = 0
	for cx := minCX; cx <= maxCX; cx++ {
		x0 := cx << 4
		if x0 < minX {
			x0 = minX
		}
		x1 := (cx << 4) + 15
		if x1 > maxX {
			x1 = maxX
		}
		for cz := minCZ; cz <= maxCZ; cz++ {
			chunk := chunks[idx]
			idx++
			if chunk == nil {
				continue
			}
			z0 := cz << 4
			if z0 < minZ {
				z0 = minZ
			}
			z1 := (cz << 4) + 15
			if z1 > maxZ {
				z1 = maxZ
			}
			z0Base := z0 - minZ
			chunk.mu.RLock()
			for si := s1; si <= s2; si++ {
				s := chunk.sections[si]
				if s == nil || s.storage.allAir() {
					continue
				}
				secBaseY := WorldMinY + (si << 4)
				y0 := secBaseY
				if y0 < validMinY {
					y0 = validMinY
				}
				y1 := secBaseY + 15
				if y1 > validMaxY {
					y1 = validMaxY
				}
				if s.storage.bits == 0 {
					v := s.storage.uniform
					for x := x0; x <= x1; x++ {
						xzBase := ((x-minX)*sizeZ + z0Base) * sizeY
						for z := z0; z <= z1; z++ {
							base := xzBase + (y0 - minY)
							for y := y0; y <= y1; y++ {
								dst[base] = v
								base++
							}
							xzBase += sizeY
						}
					}
					continue
				}
				r1502ReadBoxSection(&s.storage, dst, minX, minY, minZ, sizeY, sizeZ, x0, x1, y0, y1, z0, z1, z0Base)
			}
			chunk.mu.RUnlock()
		}
	}
}

func r1502ReadBoxSection(st *sectionStorage, dst []uint16, minX, minY, minZ, sizeY, sizeZ, x0, x1, y0, y1, z0, z1, z0Base int) {
	data := st.data
	palette := st.palette
	switch st.bits {
	case 1:
		p0, p1 := palette[0], palette[1]
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					idx := lyOff | ((z & 15) << 4) | lx
					if (data[idx>>6]>>(uint(idx)&63))&1 == 0 {
						dst[dstIdx] = p0
					} else {
						dst[dstIdx] = p1
					}
					dstIdx += sizeY
				}
			}
		}
	case 2:
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					idx := lyOff | ((z & 15) << 4) | lx
					dst[dstIdx] = palette[(data[idx>>5]>>((uint(idx)&31)<<1))&3]
					dstIdx += sizeY
				}
			}
		}
	case 4:
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					idx := lyOff | ((z & 15) << 4) | lx
					dst[dstIdx] = palette[(data[idx>>4]>>((uint(idx)&15)<<2))&0xF]
					dstIdx += sizeY
				}
			}
		}
	case 8:
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					idx := lyOff | ((z & 15) << 4) | lx
					dst[dstIdx] = palette[(data[idx>>3]>>((uint(idx)&7)<<3))&0xFF]
					dstIdx += sizeY
				}
			}
		}
	case 16:
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					idx := lyOff | ((z & 15) << 4) | lx
					dst[dstIdx] = uint16(data[idx>>2] >> ((uint(idx) & 3) << 4))
					dstIdx += sizeY
				}
			}
		}
	default:
		for y := y0; y <= y1; y++ {
			lyOff := (y & 15) << 8
			dy := y - minY
			for x := x0; x <= x1; x++ {
				lx := x & 15
				dstIdx := ((x-minX)*sizeZ+z0Base)*sizeY + dy
				for z := z0; z <= z1; z++ {
					dst[dstIdx] = st.at(lyOff | ((z & 15) << 4) | lx)
					dstIdx += sizeY
				}
			}
		}
	}
}

const maxDenseChunkScan = 1024

func denseChunkScanCount(minCX, maxCX, minCZ, maxCZ int) (int, bool) {
	if maxCX < minCX || maxCZ < minCZ {
		return 0, true
	}
	width := int64(maxCX) - int64(minCX) + 1
	height := int64(maxCZ) - int64(minCZ) + 1
	if width <= 0 || height <= 0 || width > maxDenseChunkScan || height > maxDenseChunkScan {
		return 0, false
	}
	total := width * height
	if total > maxDenseChunkScan {
		return 0, false
	}
	return int(total), true
}

func (w *World) CollectLoadedByTable(minX, minY, minZ, maxX, maxY, maxZ int, table *[65536]uint8, dst []MatchedBlock) (n int, extra []MatchedBlock) {
	if w == nil || table == nil || maxX < minX || maxY < minY || maxZ < minZ {
		return 0, nil
	}
	if minY < WorldMinY {
		minY = WorldMinY
	}
	if maxY >= WorldMinY+WorldHeight {
		maxY = WorldMinY + WorldHeight - 1
	}
	if maxY < minY {
		return 0, nil
	}
	minCX, maxCX := minX>>4, maxX>>4
	minCZ, maxCZ := minZ>>4, maxZ>>4
	s1, s2 := (minY-WorldMinY)>>4, (maxY-WorldMinY)>>4
	type loadedEntry struct {
		pos   ChunkPos
		chunk *Chunk
	}
	var loadedStack [4]loadedEntry
	loaded := loadedStack[:0]
	w.mu.RLock()
	if numChunks, ok := denseChunkScanCount(minCX, maxCX, minCZ, maxCZ); ok {
		if numChunks > len(loadedStack) {
			loaded = make([]loadedEntry, 0, numChunks)
		}
		for cx := minCX; cx <= maxCX; cx++ {
			for cz := minCZ; cz <= maxCZ; cz++ {
				pos := ChunkPos{X: cx, Z: cz}
				if chunk := w.chunks[pos]; chunk != nil {
					loaded = append(loaded, loadedEntry{pos: pos, chunk: chunk})
				}
			}
		}
	} else {
		for pos, chunk := range w.chunks {
			if chunk == nil || pos.X < minCX || pos.X > maxCX || pos.Z < minCZ || pos.Z > maxCZ {
				continue
			}
			loaded = append(loaded, loadedEntry{pos: pos, chunk: chunk})
		}
	}
	w.mu.RUnlock()
	for _, entry := range loaded {
		baseX := entry.pos.X << 4
		lx1 := minX - baseX
		if lx1 < 0 {
			lx1 = 0
		}
		lx2 := maxX - baseX
		if lx2 >= SectionSize {
			lx2 = SectionSize - 1
		}
		baseZ := entry.pos.Z << 4
		lz1 := minZ - baseZ
		if lz1 < 0 {
			lz1 = 0
		}
		lz2 := maxZ - baseZ
		if lz2 >= SectionSize {
			lz2 = SectionSize - 1
		}
		chunk := entry.chunk
		chunk.mu.RLock()
		for si := s1; si <= s2; si++ {
			sec := chunk.sections[si]
			if sec == nil || sec.storage.allAir() || !sec.storage.mayContainTable(table) {
				continue
			}
			secBaseY := WorldMinY + si*SectionSize
			ly1 := minY - secBaseY
			if ly1 < 0 {
				ly1 = 0
			}
			ly2 := maxY - secBaseY
			if ly2 >= SectionSize {
				ly2 = SectionSize - 1
			}
			st := &sec.storage
			if st.bits == 0 {
				state := st.uniform
				for ly := ly1; ly <= ly2; ly++ {
					wy := secBaseY + ly
					for lz := lz1; lz <= lz2; lz++ {
						wz := baseZ + lz
						for lx := lx1; lx <= lx2; lx++ {
							m := MatchedBlock{X: baseX + lx, Y: wy, Z: wz, State: state}
							if n < len(dst) {
								dst[n] = m
								n++
							} else {
								extra = append(extra, m)
							}
						}
					}
				}
				continue
			}
			if st.palette != nil && st.validLayout() {
				var matched [4]uint64
				for pi, state := range st.palette {
					if state != AirBlock && table[state] != 0 {
						matched[pi>>6] |= uint64(1) << (uint(pi) & 63)
					}
				}
				data := st.data
				palette := st.palette
				bitsW := uint(st.bits)
				mask := (uint64(1) << bitsW) - 1
				for ly := ly1; ly <= ly2; ly++ {
					yOff := ly << 8
					wy := secBaseY + ly
					for lz := lz1; lz <= lz2; lz++ {
						yzOff := yOff | (lz << 4)
						wz := baseZ + lz
						for lx := lx1; lx <= lx2; lx++ {
							pos := uint(yzOff|lx) * bitsW
							raw := (data[pos>>6] >> (pos & 63)) & mask
							if matched[raw>>6]&(uint64(1)<<(raw&63)) == 0 {
								continue
							}
							m := MatchedBlock{X: baseX + lx, Y: wy, Z: wz, State: palette[raw]}
							if n < len(dst) {
								dst[n] = m
								n++
							} else {
								extra = append(extra, m)
							}
						}
					}
				}
				continue
			}
			if st.bits == 16 && st.validLayout() {
				data := st.data
				for ly := ly1; ly <= ly2; ly++ {
					yOff := ly << 8
					wy := secBaseY + ly
					for lz := lz1; lz <= lz2; lz++ {
						yzOff := yOff | (lz << 4)
						wz := baseZ + lz
						for lx := lx1; lx <= lx2; lx++ {
							pos := (yzOff | lx) * 16
							state := uint16(data[pos>>6] >> uint(pos&63))
							if state == AirBlock || table[state] == 0 {
								continue
							}
							m := MatchedBlock{X: baseX + lx, Y: wy, Z: wz, State: state}
							if n < len(dst) {
								dst[n] = m
								n++
							} else {
								extra = append(extra, m)
							}
						}
					}
				}
				continue
			}
			for ly := ly1; ly <= ly2; ly++ {
				yOff := ly << 8
				wy := secBaseY + ly
				for lz := lz1; lz <= lz2; lz++ {
					yzOff := yOff | (lz << 4)
					wz := baseZ + lz
					for lx := lx1; lx <= lx2; lx++ {
						state := st.at(yzOff | lx)
						if state == AirBlock || table[state] == 0 {
							continue
						}
						m := MatchedBlock{X: baseX + lx, Y: wy, Z: wz, State: state}
						if n < len(dst) {
							dst[n] = m
							n++
						} else {
							extra = append(extra, m)
						}
					}
				}
			}
		}
		chunk.mu.RUnlock()
	}
	return n, extra
}

// ScanLoadedBox 扫描 [minX..maxX]×[minY..maxY]×[minZ..maxZ] 内已加载区块中
// 满足 match 的方块，并在释放区块读锁后逐个调用 visit。每个 section 先用调色板
// 快速预筛，不含目标方块的 section 直接跳过，且不触发区块加载或地形生成。
func (w *World) ScanLoadedBox(minX, minY, minZ, maxX, maxY, maxZ int, match func(uint16) bool, visit func(x, y, z int, state uint16)) {
	if w == nil || match == nil || visit == nil || maxX < minX || maxY < minY || maxZ < minZ {
		return
	}
	if minY < WorldMinY {
		minY = WorldMinY
	}
	if maxY >= WorldMinY+WorldHeight {
		maxY = WorldMinY + WorldHeight - 1
	}
	if maxY < minY {
		return
	}
	minCX, maxCX := minX>>4, maxX>>4
	minCZ, maxCZ := minZ>>4, maxZ>>4
	s1, s2 := (minY-WorldMinY)>>4, (maxY-WorldMinY)>>4

	type matchedBlock struct {
		x, y, z int
		state   uint16
	}
	var stackBuf [64]matchedBlock
	type loadedEntry struct {
		pos   ChunkPos
		chunk *Chunk
	}
	var loadedStack [4]loadedEntry
	loaded := loadedStack[:0]
	w.mu.RLock()
	if numChunks, ok := denseChunkScanCount(minCX, maxCX, minCZ, maxCZ); ok {
		if numChunks > len(loadedStack) {
			loaded = make([]loadedEntry, 0, numChunks)
		}
		for cx := minCX; cx <= maxCX; cx++ {
			for cz := minCZ; cz <= maxCZ; cz++ {
				pos := ChunkPos{X: cx, Z: cz}
				if chunk := w.chunks[pos]; chunk != nil {
					loaded = append(loaded, loadedEntry{pos: pos, chunk: chunk})
				}
			}
		}
	} else {
		for pos, chunk := range w.chunks {
			if chunk == nil || pos.X < minCX || pos.X > maxCX || pos.Z < minCZ || pos.Z > maxCZ {
				continue
			}
			loaded = append(loaded, loadedEntry{pos: pos, chunk: chunk})
		}
	}
	w.mu.RUnlock()

	for _, entry := range loaded {
		baseX := entry.pos.X << 4
		lx1 := minX - baseX
		if lx1 < 0 {
			lx1 = 0
		}
		lx2 := maxX - baseX
		if lx2 >= SectionSize {
			lx2 = SectionSize - 1
		}
		baseZ := entry.pos.Z << 4
		lz1 := minZ - baseZ
		if lz1 < 0 {
			lz1 = 0
		}
		lz2 := maxZ - baseZ
		if lz2 >= SectionSize {
			lz2 = SectionSize - 1
		}
		n := 0
		var extra []matchedBlock
		chunk := entry.chunk
		chunk.mu.RLock()
		for si := s1; si <= s2; si++ {
			sec := chunk.sections[si]
			if sec == nil || sec.storage.allAir() || !sec.storage.mayContainState(match) {
				continue
			}
			secBaseY := WorldMinY + si*SectionSize
			ly1 := minY - secBaseY
			if ly1 < 0 {
				ly1 = 0
			}
			ly2 := maxY - secBaseY
			if ly2 >= SectionSize {
				ly2 = SectionSize - 1
			}
			for ly := ly1; ly <= ly2; ly++ {
				yOff := ly << 8
				wy := secBaseY + ly
				for lz := lz1; lz <= lz2; lz++ {
					yzOff := yOff | (lz << 4)
					wz := baseZ + lz
					for lx := lx1; lx <= lx2; lx++ {
						state := sec.storage.at(yzOff | lx)
						if state == AirBlock || !match(state) {
							continue
						}
						m := matchedBlock{x: baseX + lx, y: wy, z: wz, state: state}
						if n < len(stackBuf) {
							stackBuf[n] = m
							n++
						} else {
							extra = append(extra, m)
						}
					}
				}
			}
		}
		chunk.mu.RUnlock()
		for i := 0; i < n; i++ {
			m := stackBuf[i]
			visit(m.x, m.y, m.z, m.state)
		}
		for _, m := range extra {
			visit(m.x, m.y, m.z, m.state)
		}
	}
}

// ChunkAt 返回内存中已加载的区块；不在缓存中时返回 false，且不会触发
// 加载或生成。供只读扫描（方块状态搜索、缓存键校验）使用。
func (w *World) ChunkAt(pos ChunkPos) (*Chunk, bool) {
	w.mu.RLock()
	chunk, ok := w.chunks[pos]
	w.mu.RUnlock()
	return chunk, ok
}

// FlaggedBlock 是 ScanFlaggedBlocks 返回的命中方块坐标与状态。
type FlaggedBlock struct {
	X, Y, Z int
	State   uint16
	Flags   uint16
	// ExposedFluid 仅在 lavaFlag 命中时有意义：true 表示同区块内已有空气/水邻格；
	// false 且 OnBorder 为 true 时需由调用方跨区块检查边界邻格。
	ExposedFluid bool
	OnBorder     bool
}

// ScanFlaggedBlocks 单遍扫描区块的全部非空 section：
//   - 先对每个 section 调色板求 flags 按位或掩码，掩码为 0 的 section 直接跳过；
//   - 若掩码命中 sectionMask，记录 (sectionIndex, mask) 而不逐格展开；
//   - 仅当掩码命中 coordMask 时才逐格扫描，并在持有 chunk.mu 读锁期间完成
//     lavaFlag 的同区块 5 邻域暴露预判，大幅减少跨锁 BlockAtNoLoad 调用。
func (c *Chunk) ScanFlaggedBlocks(
	pos ChunkPos,
	flags []uint16,
	sectionMask, coordMask, lavaFlag uint16,
	sectionsOut [][2]int,
	blocksOut []FlaggedBlock,
) ([][2]int, []FlaggedBlock) {
	if c == nil {
		return sectionsOut, blocksOut
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	baseX := pos.X * SectionSize
	baseZ := pos.Z * SectionSize
	blockAtLocal := func(lx, y, lz int) uint16 {
		si, ok := SectionIndex(y)
		if !ok {
			return AirBlock
		}
		sec := c.sections[si]
		if sec == nil {
			return AirBlock
		}
		return sec.storage.at(((y & 15) << 8) | (lz << 4) | lx)
	}
	for sectionIndex, section := range c.sections {
		if section == nil || section.storage.allAir() {
			continue
		}
		secMask := section.storage.paletteFlags(flags)
		if secMask == 0 {
			continue
		}
		if (secMask & sectionMask) != 0 {
			sectionsOut = append(sectionsOut, [2]int{sectionIndex, int(secMask & sectionMask)})
		}
		if (secMask & coordMask) == 0 {
			continue
		}
		st := &section.storage
		baseY := WorldMinY + sectionIndex*SectionSize
		if st.palette != nil && st.validLayout() && (st.bits == 1 || st.bits == 2 || st.bits == 4 || st.bits == 8) {
			var matched [4]uint64
			var palCF [256]uint16
			for pi, state := range st.palette {
				if int(state) >= len(flags) {
					continue
				}
				cf := flags[state] & coordMask
				if cf != 0 {
					palCF[pi] = cf
					matched[pi>>6] |= uint64(1) << (uint(pi) & 63)
				}
			}
			matchZero := matched[0]&1 != 0
			bitsW := uint(st.bits)
			mask := (uint64(1) << bitsW) - 1
			perWord := 64 / int(bitsW)
			palette := st.palette
			for wIdx, word := range st.data {
				if word == 0 && !matchZero {
					continue
				}
				baseIdx := wIdx * perWord
				for slot := 0; slot < perWord; slot++ {
					pIdx := (word >> (uint(slot) * bitsW)) & mask
					if matched[pIdx>>6]&(uint64(1)<<(pIdx&63)) == 0 {
						continue
					}
					index := baseIdx + slot
					state := palette[pIdx]
					cf := palCF[pIdx]
					lx := index & 0xF
					lz := (index >> 4) & 0xF
					ly := index >> 8
					y := ly + baseY
					if cf == lavaFlag {
						exposed := false
						onBorder := lx == 0 || lx == 15 || lz == 0 || lz == 15
						if y > WorldMinY {
							below := blockAtLocal(lx, y-1, lz)
							if below == AirBlock || below == WaterBlock {
								exposed = true
							}
						}
						if !exposed && lx+1 < 16 {
							if n := st.at(index + 1); n == AirBlock || n == WaterBlock {
								exposed = true
							}
						}
						if !exposed && lx > 0 {
							if n := st.at(index - 1); n == AirBlock || n == WaterBlock {
								exposed = true
							}
						}
						if !exposed && lz+1 < 16 {
							if n := st.at(index + 16); n == AirBlock || n == WaterBlock {
								exposed = true
							}
						}
						if !exposed && lz > 0 {
							if n := st.at(index - 16); n == AirBlock || n == WaterBlock {
								exposed = true
							}
						}
						if !exposed && !onBorder {
							continue
						}
						blocksOut = append(blocksOut, FlaggedBlock{
							X: baseX + lx, Y: y, Z: baseZ + lz,
							State: state, Flags: cf,
							ExposedFluid: exposed, OnBorder: onBorder,
						})
						continue
					}
					blocksOut = append(blocksOut, FlaggedBlock{
						X: baseX + lx, Y: y, Z: baseZ + lz,
						State: state, Flags: cf,
					})
				}
			}
			continue
		}
		// 调色板直连模式 (0xFFFF) 下仍逐格判断，确保 sectionMask 也不漏记。
		checkSectionInLoop := secMask == 0xFFFF && sectionMask != 0
		var foundSecMask uint16
		for index := 0; index < SectionVolume; index++ {
			state := st.at(index)
			if int(state) >= len(flags) {
				continue
			}
			f := flags[state]
			if checkSectionInLoop {
				foundSecMask |= f & sectionMask
			}
			cf := f & coordMask
			if cf == 0 {
				continue
			}
			lx := index & 0xF
			lz := (index >> 4) & 0xF
			ly := index >> 8
			y := ly + baseY
			if cf == lavaFlag {
				exposed := false
				onBorder := lx == 0 || lx == 15 || lz == 0 || lz == 15
				if y > WorldMinY {
					below := blockAtLocal(lx, y-1, lz)
					if below == AirBlock || below == WaterBlock {
						exposed = true
					}
				}
				if !exposed && lx+1 < 16 {
					if n := st.at(index + 1); n == AirBlock || n == WaterBlock {
						exposed = true
					}
				}
				if !exposed && lx > 0 {
					if n := st.at(index - 1); n == AirBlock || n == WaterBlock {
						exposed = true
					}
				}
				if !exposed && lz+1 < 16 {
					if n := st.at(index + 16); n == AirBlock || n == WaterBlock {
						exposed = true
					}
				}
				if !exposed && lz > 0 {
					if n := st.at(index - 16); n == AirBlock || n == WaterBlock {
						exposed = true
					}
				}
				if !exposed && !onBorder {
					continue
				}
				blocksOut = append(blocksOut, FlaggedBlock{
					X: baseX + lx, Y: y, Z: baseZ + lz,
					State: state, Flags: cf,
					ExposedFluid: exposed, OnBorder: onBorder,
				})
				continue
			}
			blocksOut = append(blocksOut, FlaggedBlock{
				X: baseX + lx, Y: y, Z: baseZ + lz,
				State: state, Flags: cf,
			})
		}
		if checkSectionInLoop && foundSecMask != 0 {
			// 修正直连模式占位掩码。
			sectionsOut[len(sectionsOut)-1][1] = int(foundSecMask)
		}
	}
	return sectionsOut, blocksOut
}

// ChunkLoaded 报告方块坐标 (x, z) 所在区块当前是否在内存缓存中
// （不触发加载或生成）。注意入参是方块坐标而非区块坐标。
func (w *World) ChunkLoaded(x, z int) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, ok := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	return ok
}

// BiomeAt 返回方块列 (x, z) 的群系 ID；区块不在内存缓存时返回 false
// （不触发加载或生成，供火焰等低频逻辑查询群系相关行为）。
func (w *World) BiomeAt(x, z int) (uint16, bool) {
	w.mu.RLock()
	chunk, ok := w.chunks[ChunkPos{X: x >> 4, Z: z >> 4}]
	w.mu.RUnlock()
	if !ok {
		return 0, false
	}
	return chunk.ColumnBiome(x&(SectionSize-1), z&(SectionSize-1)), true
}

// SetBiome 设置方块列 (x, z) 所属的 4×4 群系单元，并在群系变化时把区块
// 标记为待保存。区块不在内存时会按正常路径加载/生成；失败返回 false。
func (w *World) SetBiome(x, z int, biome uint16) bool {
	chunk, err := w.Chunk(floorDiv(x, SectionSize), floorDiv(z, SectionSize))
	if err != nil {
		return false
	}
	if !chunk.SetBiomeCell(floorMod(x, SectionSize), floorMod(z, SectionSize), biome) {
		return false
	}
	w.MarkDirty(chunk)
	return true
}

// StructureQuerier 是可选生成器能力：报告坐标是否落在指定结构片段内。
// 目前由 VanillaGenerator 实现；其他生成器（平坦测试世界）返回 false。
type StructureQuerier interface {
	StructureContainsAt(structureName string, x, z int) bool
}

// StructureChunkQuerier 是可选生成器能力：报告区块是否与指定结构片段
// 包围盒相交。
type StructureChunkQuerier interface {
	StructureIntersectsChunk(structureName string, chunkX, chunkZ int) bool
}

// StructureIntersectsChunk 报告区块 (chunkX,chunkZ) 是否与指定结构的
// 任一已展开片段包围盒相交；不支持精确查询的生成器回退到区块内采样。
func (w *World) StructureIntersectsChunk(structureName string, chunkX, chunkZ int) bool {
	if w == nil {
		return false
	}
	if querier, ok := w.generator.(StructureChunkQuerier); ok {
		return querier.StructureIntersectsChunk(structureName, chunkX, chunkZ)
	}
	for dx := 2; dx <= 14; dx += 4 {
		for dz := 2; dz <= 14; dz += 4 {
			if w.StructureContainsAt(structureName, chunkX<<4+dx, chunkZ<<4+dz) {
				return true
			}
		}
	}
	return false
}

// StructureContainsAt 报告世界坐标 (x,z) 是否属于指定结构片段；
// 生成器不支持结构查询时返回 false。
func (w *World) StructureContainsAt(structureName string, x, z int) bool {
	if w == nil {
		return false
	}
	querier, ok := w.generator.(StructureQuerier)
	if !ok {
		return false
	}
	return querier.StructureContainsAt(structureName, x, z)
}

// SetBiomeArea 批量设置方块矩形 [minX, maxX]×[minZ, maxZ] 覆盖的 4×4
// 群系单元，返回发生变化的单元数量。所有区块先加载成功后再写入，避免
// 中途失败留下部分修改；每个被修改的区块只标记一次待保存。
func (w *World) SetBiomeArea(minX, minZ, maxX, maxZ int, biome uint16) (int, error) {
	if minX > maxX {
		minX, maxX = maxX, minX
	}
	if minZ > maxZ {
		minZ, maxZ = maxZ, minZ
	}
	type chunkBiomeRange struct {
		chunk                  *Chunk
		minX, minZ, maxX, maxZ int
	}
	ranges := make([]chunkBiomeRange, 0)
	for chunkZ := floorDiv(minZ, SectionSize); chunkZ <= floorDiv(maxZ, SectionSize); chunkZ++ {
		for chunkX := floorDiv(minX, SectionSize); chunkX <= floorDiv(maxX, SectionSize); chunkX++ {
			chunk, err := w.Chunk(chunkX, chunkZ)
			if err != nil {
				return 0, err
			}
			localMinX := 0
			if minX > chunkX*SectionSize {
				localMinX = floorMod(minX, SectionSize)
			}
			localMaxX := SectionSize - 1
			if maxX < chunkX*SectionSize+SectionSize-1 {
				localMaxX = floorMod(maxX, SectionSize)
			}
			localMinZ := 0
			if minZ > chunkZ*SectionSize {
				localMinZ = floorMod(minZ, SectionSize)
			}
			localMaxZ := SectionSize - 1
			if maxZ < chunkZ*SectionSize+SectionSize-1 {
				localMaxZ = floorMod(maxZ, SectionSize)
			}
			ranges = append(ranges, chunkBiomeRange{
				chunk: chunk, minX: localMinX, minZ: localMinZ, maxX: localMaxX, maxZ: localMaxZ,
			})
		}
	}
	changed := 0
	for _, entry := range ranges {
		count := entry.chunk.SetBiomeCellRange(entry.minX, entry.minZ, entry.maxX, entry.maxZ, biome)
		if count == 0 {
			continue
		}
		w.MarkDirty(entry.chunk)
		changed += count
	}
	return changed, nil
}

// QueueFlushAsync 请求后台异步保存当前 dirty 区块，不阻塞调用方（通常
// 是自动保存循环）。worker 会在 coalesce 窗口结束后把所有 pending dirty
// 区块一次 Flush；多次请求与窗口内新增修改会合并为同一批/同一区域写入。
// 手动 /save-all、Close 与需要立即持久化的调用仍使用同步 Flush。
func (w *World) QueueFlushAsync() {
	w.asyncMu.Lock()
	if w.asyncCond == nil {
		w.asyncCond = sync.NewCond(&w.asyncMu)
	}
	if w.asyncStop == nil {
		w.asyncStop = make(chan struct{})
	}
	if w.asyncClosed {
		w.asyncMu.Unlock()
		return
	}
	w.asyncRequested++
	if !w.asyncStarted {
		w.asyncStarted = true
		w.asyncWg.Add(1)
		go w.asyncSaveWorker()
	}
	w.asyncCond.Signal()
	w.asyncMu.Unlock()
}

// WaitAsyncSave 等待当前已提交的异步保存请求全部完成（包括失败后记录）。
// 没有启动过异步保存时立即返回；不会关闭后台 worker。
func (w *World) WaitAsyncSave() {
	w.asyncMu.Lock()
	defer w.asyncMu.Unlock()
	if w.asyncCond == nil || !w.asyncStarted {
		return
	}
	target := w.asyncRequested
	for w.asyncCompleted < target {
		w.asyncCond.Wait()
	}
}

// SetAsyncSaveCoalesceForTest 仅供测试调整异步保存聚合窗口。
func (w *World) SetAsyncSaveCoalesceForTest(d time.Duration) {
	w.asyncMu.Lock()
	w.asyncCoalesce = d
	w.asyncMu.Unlock()
}

// SaveStats 返回成功写入的保存批次与区块数（Flush/异步保存共用）。
func (w *World) SaveStats() (batches, chunks int64) {
	return w.saveBatches.Load(), w.saveChunks.Load()
}

// stopAsyncSaver 阻止新的异步保存请求并等待 worker 排空退出；Close 在
// 最终同步 Flush 之前调用。
func (w *World) stopAsyncSaver() {
	w.asyncMu.Lock()
	if w.asyncCond == nil || !w.asyncStarted {
		w.asyncClosed = true
		w.asyncMu.Unlock()
		return
	}
	w.asyncClosed = true
	w.asyncStopOnce.Do(func() {
		if w.asyncStop != nil {
			close(w.asyncStop)
		}
	})
	w.asyncCond.Broadcast()
	w.asyncMu.Unlock()
	w.asyncWg.Wait()
}

// asyncSaveWorker 在 coalesce 窗口后执行一次 Flush；只把窗口开始前提交的
// 请求标记完成，窗口期间/Flush 期间新提交的请求会触发下一批，从而既不
// 丢失后续修改，又能把短时间内多次保存请求合并为一次写盘。
func (w *World) asyncSaveWorker() {
	defer w.asyncWg.Done()
	for {
		w.asyncMu.Lock()
		for w.asyncRequested <= w.asyncCompleted && !w.asyncClosed {
			w.asyncCond.Wait()
		}
		if w.asyncRequested <= w.asyncCompleted && w.asyncClosed {
			w.asyncMu.Unlock()
			return
		}
		delay := w.asyncCoalesce
		if delay <= 0 {
			delay = defaultAsyncSaveCoalesce
		}
		w.asyncMu.Unlock()

		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-w.asyncStop:
				timer.Stop()
			}
		}

		w.asyncMu.Lock()
		target := w.asyncRequested
		completed := w.asyncCompleted
		w.asyncMu.Unlock()
		if target > completed {
			if err := w.Flush(); err != nil {
				slog.Error("async world flush failed", "dir", w.dir, "error", err)
			}
		}
		w.asyncMu.Lock()
		if target > w.asyncCompleted {
			w.asyncCompleted = target
		}
		w.asyncCond.Broadcast()
		w.asyncMu.Unlock()
	}
}

// Flush 把所有待保存的区块写入磁盘。
// 编码 + 压缩在锁内完成（区块数据在锁内保持一致性）；磁盘 IO 在锁外执行。
// 保存失败的区块会被重新标记为待保存以便重试。可被多个 goroutine 并发调用。
func (w *World) Flush() error {
	w.saveMu.Lock()
	defer w.saveMu.Unlock()

	w.mu.Lock()
	if len(w.dirty) == 0 {
		w.mu.Unlock()
		return nil
	}
	// 先快照待保存列表并释放世界锁：编码（zlib 压缩）在锁外进行，
	// 避免保存期间阻塞方块查询/移动碰撞等读路径。
	type saveItem struct {
		pos   ChunkPos
		chunk *Chunk
	}
	items := make([]saveItem, 0, len(w.dirty))
	for pos := range w.dirty {
		chunk, ok := w.chunks[pos]
		if !ok {
			delete(w.dirty, pos)
			continue
		}
		items = append(items, saveItem{pos: pos, chunk: chunk})
		delete(w.dirty, pos)
	}
	w.mu.Unlock()

	payloads := make(map[ChunkPos][]byte, len(items))
	var encodeErr error
	if len(items) >= 4 {
		type encodedItem struct {
			data []byte
			err  error
		}
		results := make([]encodedItem, len(items))
		workers := min(maxConcurrentRegionSaves, len(items))
		var nextIdx atomic.Int64
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for {
					i := int(nextIdx.Add(1) - 1)
					if i >= len(items) {
						return
					}
					data, err := encodeCompressedChunkPayload(items[i].chunk)
					results[i] = encodedItem{data: data, err: err}
				}
			}()
		}
		wg.Wait()
		var failed []ChunkPos
		for i, item := range items {
			if results[i].err != nil {
				if encodeErr == nil {
					encodeErr = fmt.Errorf("区块 (%d,%d) 编码失败：%w", item.pos.X, item.pos.Z, results[i].err)
				}
				failed = append(failed, item.pos)
				continue
			}
			payloads[item.pos] = results[i].data
		}
		if len(failed) > 0 {
			w.mu.Lock()
			for _, pos := range failed {
				w.dirty[pos] = struct{}{}
			}
			w.mu.Unlock()
		}
	} else {
		for _, item := range items {
			compressed, err := encodeCompressedChunkPayload(item.chunk)
			if err != nil {
				// 保留为待保存，下一次 Flush 重试。
				if encodeErr == nil {
					encodeErr = fmt.Errorf("区块 (%d,%d) 编码失败：%w", item.pos.X, item.pos.Z, err)
				}
				w.mu.Lock()
				w.dirty[item.pos] = struct{}{}
				w.mu.Unlock()
				continue
			}
			payloads[item.pos] = compressed
		}
	}

	if len(payloads) > 0 {
		if err := SavePayloads(w.dir, payloads); err != nil {
			w.mu.Lock()
			for pos := range payloads {
				w.dirty[pos] = struct{}{}
			}
			w.mu.Unlock()
			return err
		}
		w.saveBatches.Add(1)
		w.saveChunks.Add(int64(len(payloads)))
	}
	slog.Debug("world flushed", "chunks", len(payloads))
	return encodeErr
}

// UnloadFar 把距所有中心点都超过 radius 的区块移出内存缓存
// （切比雪夫距离，单位：区块），返回被卸载的区块位置。
//
// grace 是卸载宽限期：区块首次被判定为“远离所有玩家”后先保留 grace
// 时长（期间玩家回头不会触发卸载→重加载的循环与重复写盘），持续超出后
// 才真正卸载；宽限期内重新变近会清零计时；grace <= 0 时立即卸载。
//
// 待保存的区块会被先编码（锁外）并写盘；保存或编码失败时保留内存中的
// 区块并重新标记为待保存（返回错误）。与 Chunk 并发调用是安全的：
// 已由调用方持有的 *Chunk 指针仍然有效，后续访问同一位置会从磁盘或
// 生成器重新加载。没有中心点时不做任何事（UnloadAll 用于释放全部区块）。
func (w *World) UnloadFar(centers []ChunkPos, radius int, grace time.Duration) ([]ChunkPos, error) {
	return w.UnloadFarExcept(centers, radius, grace, nil)
}

// UnloadFarExcept 与 UnloadFar 相同，但 keep 返回 true 的区块永远不会因
// 远离玩家而卸载（/forceload）。keep 在持有世界锁时调用。
func (w *World) UnloadFarExcept(centers []ChunkPos, radius int, grace time.Duration, keep func(ChunkPos) bool) ([]ChunkPos, error) {
	if len(centers) == 0 {
		return nil, nil
	}
	now := time.Now()
	return w.unloadChunks(func(pos ChunkPos, chunk *Chunk) bool {
		if keep != nil && keep(pos) {
			chunk.farSince.Store(0)
			return true
		}
		if withinAny(pos, centers, radius) {
			chunk.farSince.Store(0)
			return true
		}
		if grace <= 0 {
			return false
		}
		since := chunk.farSince.Load()
		if since == 0 {
			chunk.farSince.Store(now.UnixNano())
			return true
		}
		return now.Sub(time.Unix(0, since)) < grace
	})
}

// UnloadAll 把所有区块移出内存缓存（服务器没有任何玩家时释放资源），
// 返回被卸载的区块位置。未保存的区块会先写盘，重新访问时按需从磁盘加载
// 或由生成器重新生成。
func (w *World) UnloadAll() ([]ChunkPos, error) {
	return w.unloadChunks(nil)
}

// UnloadAllExcept 与 UnloadAll 相同，但保留 keep 返回 true 的区块
// （用于 /forceload；调用方负责后续释放不再需要的缓存）。
func (w *World) UnloadAllExcept(keep func(ChunkPos) bool) ([]ChunkPos, error) {
	if keep == nil {
		return w.unloadChunks(nil)
	}
	return w.unloadChunks(func(pos ChunkPos, _ *Chunk) bool { return keep(pos) })
}

// unloadChunks 卸载 keep 返回 false 的全部区块；keep 为 nil 时卸载全部。
// keep 在持有世界锁时按（位置, 区块）调用（供调用方维护区块上的卸载状态）。
//
// 脏区块的编码（zlib 压缩，单区块数百微秒）在世界锁外执行：先快照候选
// 列表，锁外编码，重新取锁后复查脏标记与保存结果再删除——卸载不会长
// 时间阻塞实体 Tick 与世界查询。
// 与 Flush/Close 共用 unloadMu 保证不会在最终保存之后残留未保存数据。
func (w *World) unloadChunks(keep func(pos ChunkPos, chunk *Chunk) bool) ([]ChunkPos, error) {
	w.unloadMu.Lock()
	defer w.unloadMu.Unlock()

	type unloadItem struct {
		pos   ChunkPos
		chunk *Chunk
		// dirty 是快照时的待保存标记；chunk 置 nil 表示编码失败（跳过卸载）。
		dirty bool
		rev   uint64
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil, ErrWorldClosed
	}
	candidates := make([]unloadItem, 0, len(w.chunks))
	for pos, chunk := range w.chunks {
		if keep != nil && keep(pos, chunk) {
			continue
		}
		_, dirty := w.dirty[pos]
		if dirty {
			// 在同一个临界区清除标记：编码期间的新修改会重新 MarkDirty，
			// 不会被这里误删（Flush 也使用同一模式）。
			delete(w.dirty, pos)
		}
		candidates = append(candidates, unloadItem{pos: pos, chunk: chunk, dirty: dirty, rev: chunk.Revision()})
	}
	w.mu.Unlock()

	// 锁外编码待保存的区块（与 Flush 相同的模式）。
	payloads := make(map[ChunkPos][]byte)
	revisions := make(map[ChunkPos]uint64)
	var encodeErr error
	for i := range candidates {
		item := &candidates[i]
		if !item.dirty {
			continue
		}
		compressed, err := encodeCompressedChunkPayload(item.chunk)
		if err != nil {
			// 保留在内存中并保持待保存，避免丢失修改。
			if encodeErr == nil {
				encodeErr = fmt.Errorf("区块 (%d,%d) 编码失败：%w", item.pos.X, item.pos.Z, err)
			}
			w.mu.Lock()
			w.dirty[item.pos] = struct{}{}
			w.mu.Unlock()
			item.chunk = nil
			continue
		}
		if item.chunk.Revision() != item.rev {
			// 编码期间区块被修改：丢弃旧 payload，保留区块并恢复 dirty。
			w.mu.Lock()
			w.dirty[item.pos] = struct{}{}
			w.mu.Unlock()
			item.chunk = nil
			continue
		}
		payloads[item.pos] = compressed
		revisions[item.pos] = item.rev
	}

	if len(payloads) > 0 {
		// 写入前在同一 saveMu 临界区内再次核对 revision，避免 Flush 或
		// 并发修改后用旧 payload 覆盖磁盘上的新版本。
		w.saveMu.Lock()
		w.mu.Lock()
		for pos := range payloads {
			itemChunk, ok := w.chunks[pos]
			if !ok || revisions[pos] != itemChunk.Revision() {
				delete(payloads, pos)
				w.dirty[pos] = struct{}{}
			}
		}
		w.mu.Unlock()
		err := SavePayloads(w.dir, payloads)
		w.saveMu.Unlock()
		if err != nil {
			// 保存失败：恢复待保存标记，区块保留在内存（不删除任何区块）。
			w.mu.Lock()
			for pos := range payloads {
				w.dirty[pos] = struct{}{}
			}
			w.mu.Unlock()
			return nil, err
		}
	}

	w.mu.Lock()
	unloaded := make([]ChunkPos, 0, len(candidates))
	for _, item := range candidates {
		if item.chunk == nil {
			continue
		}
		if _, dirty := w.dirty[item.pos]; dirty || item.chunk.Revision() != item.rev {
			// 编码后又发生修改（或编码/保存失败）：保留在内存中，
			// 等待下一次卸载/保存。
			if !dirty {
				w.dirty[item.pos] = struct{}{}
			}
			continue
		}
		if _, ok := w.chunks[item.pos]; ok {
			delete(w.chunks, item.pos)
			unloaded = append(unloaded, item.pos)
		}
	}
	w.mu.Unlock()
	return unloaded, encodeErr
}

// withinAny 报告 pos 是否位于任一中心点的 radius 半径内（切比雪夫距离）。
func withinAny(pos ChunkPos, centers []ChunkPos, radius int) bool {
	for _, center := range centers {
		if abs(pos.X-center.X) <= radius && abs(pos.Z-center.Z) <= radius {
			return true
		}
	}
	return false
}

// Autosave 周期保存待保存的区块，直到 ctx 取消。
// 应该在单独的 goroutine 中运行。
func (w *World) Autosave(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.QueueFlushAsync()
		}
	}
}

// ReleaseCaches 请求生成器释放可按需重建的缓存。空闲服务器卸载区块后调用；
// 不影响仍可从磁盘读取的区块数据。
func (w *World) ReleaseCaches() {
	if releaser, ok := w.generator.(interface{ ReleaseCaches() }); ok {
		releaser.ReleaseCaches()
	}
}

// Close 保存全部待保存区块并停止接受新的区块加载。
// 与 UnloadFar 互斥，保证卸载不会在最终保存之后残留未保存数据。
// 进行中的异步预生成请求会被解决为“世界已关闭”错误。
func (w *World) Close() error {
	// 先排空并停止异步保存 worker，再执行最终同步 Flush，保证异步队列中
	// 的区块在关闭前落盘且没有 worker 在关闭后继续触碰世界/区域句柄。
	w.stopAsyncSaver()
	w.unloadMu.Lock()
	defer w.unloadMu.Unlock()
	err := w.Flush()
	w.mu.Lock()
	w.closed = true
	for pos, future := range w.pending {
		future.err = ErrWorldClosed
		close(future.done)
		delete(w.pending, pos)
	}
	w.mu.Unlock()
	w.closeQuitOnce.Do(func() { close(w.quit) })
	// 等预生成 worker 真正退出后再释放句柄：worker 退出前可能仍在读取
	// 磁盘区块（LoadChunk），若在其重新 open 之后才清理缓存，关闭后的
	// 世界会残留打开的 region 文件。worker 只做只读加载/纯函数生成，
	// 等待时间上界是一次进行中的区块生成。
	w.workerWg.Wait()
	// 维度关闭后释放该目录下不再被读取的区域文件句柄；正在 ReadAt 的引用
	// 会在 release 时关闭，不影响并发读取。
	ReleaseRegionHandlesUnder(w.dir)
	return err
}

// SetSeamBlending 开启或关闭新旧世界种子交界处的地形接缝平滑混合。
func (w *World) SetSeamBlending(enabled bool) {
	if w != nil {
		w.seamBlend.Store(enabled)
	}
}

// SeamBlending 报告当前世界是否启用了新旧地形接缝平滑混合。
func (w *World) SeamBlending() bool {
	return w != nil && w.seamBlend.Load()
}
