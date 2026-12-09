//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// newPrefetchDegradeTestWorld 构造一个队列容量由测试指定、且不启动预生成
// worker 的 World：队列不会被消费，才能确定性地构造“队列已满”的降级分支。
// 需要真正生成区块的用例再用 startPrefetchWorker 启动一个与 OpenDimension
// 相同的 worker（Close 会等待它退出）。
func newPrefetchDegradeTestWorld(t *testing.T, genCapacity, priorityCapacity int) *World {
	t.Helper()
	w := &World{
		dir:             t.TempDir(),
		generator:       FlatGenerator{},
		dimension:       DimensionOverworld,
		chunks:          make(map[ChunkPos]*Chunk),
		dirty:           make(map[ChunkPos]struct{}),
		pending:         make(map[ChunkPos]*chunkFuture),
		genQueue:        make(chan ChunkPos, genCapacity),
		priorityQueue:   make(chan ChunkPos, priorityCapacity),
		priorityPending: make(map[ChunkPos]struct{}),
		quit:            make(chan struct{}),
	}
	// 清理顺序（LIFO）：先 Close（停 worker、保存并释放 region 句柄），
	// 再释放句柄缓存，最后删除 TempDir（Windows 上打开的文件无法删除）。
	cleanupRegionCache(t)
	t.Cleanup(func() { _ = w.Close() })
	return w
}

// startPrefetchWorker 启动一个与 OpenDimension 相同的预生成 worker。
func startPrefetchWorker(w *World) {
	w.workerWg.Add(1)
	go func() {
		defer w.workerWg.Done()
		w.prefetchWorker()
	}()
}

// TestPrefetchDegradeFullQueueDropsWithoutBlocking 验证普通预取队列已满时
// Prefetch 立即返回、不入队、撤销 pending（调用方随后自行同步加载），
// 并且丢弃不会破坏之后的同步 Chunk 加载。
func TestPrefetchDegradeFullQueueDropsWithoutBlocking(t *testing.T) {
	w := newPrefetchDegradeTestWorld(t, 1, 1)
	sentinel := ChunkPos{X: 90, Z: 90}
	w.genQueue <- sentinel // 占满唯一的普通队列槽位
	target := ChunkPos{X: 3, Z: 4}

	returned := make(chan struct{})
	go func() {
		w.Prefetch([]ChunkPos{target})
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("队列满时 Prefetch 没有立即返回（阻塞了调用方）")
	}

	if got := len(w.genQueue); got != 1 {
		t.Fatalf("普通队列长度 = %d, want 1：被丢弃的请求不能入队", got)
	}
	if queued := <-w.genQueue; queued != sentinel {
		t.Fatalf("普通队列内容 = %+v, want %+v", queued, sentinel)
	}
	if got := w.PendingCount(); got != 0 {
		t.Fatalf("丢弃后仍有 %d 个进行中的请求：必须撤销 pending，否则同步路径会一直等待", got)
	}
	// 丢弃也算一次入队尝试：PrefetchQueued 统计“请求数”，命中率分母因此
	// 包含降级请求；PrefetchHit/Cancel 不因丢弃变化。
	stats := w.Stats()
	if stats.PrefetchQueued != 1 || stats.PrefetchHit != 0 || stats.PrefetchCancel != 0 {
		t.Fatalf("统计 = %+v, want Queued=1 Hit=0 Cancel=0", stats)
	}

	// 之前的丢弃不得影响后续同步加载。
	chunk, err := w.Chunk(target.X, target.Z)
	if err != nil {
		t.Fatalf("丢弃后同步加载失败：%v", err)
	}
	if got := chunk.GetBlockState(0, FlatGroundLevel, 0); got != GrassBlock {
		t.Fatalf("同步加载的区块内容 = %d, want %d", got, GrassBlock)
	}
}

// TestPrefetchDegradePriorityFallsBackToNormalQueue 验证高优先级队列满时
// PrefetchPriority 退回普通队列（请求不丢失），并清掉 priorityPending，
// 避免 worker 出队时误清其他位置的状态。
func TestPrefetchDegradePriorityFallsBackToNormalQueue(t *testing.T) {
	w := newPrefetchDegradeTestWorld(t, 2, 1)
	blocked := ChunkPos{X: 90, Z: 90}
	w.priorityPending[blocked] = struct{}{}
	w.priorityQueue <- blocked // 高优先级队列已满，普通队列还有空位
	target := ChunkPos{X: 7, Z: -3}

	w.PrefetchPriority([]ChunkPos{target})

	if _, ok := w.priorityPending[target]; ok {
		t.Fatal("退回普通队列后仍留在 priorityPending 中")
	}
	if got := len(w.priorityQueue); got != 1 {
		t.Fatalf("高优先级队列长度 = %d, want 1（不得插入已满的队列）", got)
	}
	if got := len(w.genQueue); got != 1 {
		t.Fatalf("普通队列长度 = %d, want 1（应退回普通队列）", got)
	}
	if pos := <-w.genQueue; pos != target {
		t.Fatalf("普通队列内容 = %+v, want %+v", pos, target)
	}
	future, ok := w.pending[target]
	if !ok {
		t.Fatal("退回普通队列的请求没有登记 pending，同步等待者会各自生成")
	}
	select {
	case <-future.done:
		t.Fatalf("退回普通队列的请求被误撤销：%v", future.err)
	default:
	}
	if got := w.Stats().PrefetchQueued; got != 1 {
		t.Fatalf("PrefetchQueued = %d, want 1", got)
	}
}

// TestPrefetchDegradeDropFailsPendingFuture 验证高优先级队列与普通队列都满时，
// 进行中的请求以“预生成队列已满”结束：同步等待者立即得到该错误（不会永久
// 阻塞），之后同一位置的同步加载恢复正常。
func TestPrefetchDegradeDropFailsPendingFuture(t *testing.T) {
	w := newPrefetchDegradeTestWorld(t, 1, 1)
	pos := ChunkPos{X: 5, Z: 5}
	// 前置状态等价于一次已入队的高优先级请求：普通队列里是它，pending 里
	// 是同步等待者（Chunk）正在等待的 future。
	future := &chunkFuture{done: make(chan struct{})}
	w.pending[pos] = future
	w.genQueue <- pos
	w.priorityQueue <- ChunkPos{X: 90, Z: 90}

	w.PrefetchPriority([]ChunkPos{pos})

	select {
	case <-future.done:
	default:
		t.Fatal("队列满时没有结束 pending future，同步等待者会永久阻塞")
	}
	if future.err == nil || !strings.Contains(future.err.Error(), "预生成队列已满") {
		t.Fatalf("pending future 的错误 = %v, want 预生成队列已满", future.err)
	}
	if errors.Is(future.err, errPrefetchCancelled) {
		t.Fatal("队列满不能复用空闲取消错误：同步路径会重试并再次触发同步生成")
	}
	if got := w.PendingCount(); got != 0 {
		t.Fatalf("丢弃后 pending 长度 = %d, want 0", got)
	}
	if _, ok := w.priorityPending[pos]; ok {
		t.Fatal("丢弃后 priorityPending 仍保留该位置")
	}
	if got := len(w.genQueue); got != 1 {
		t.Fatalf("普通队列长度 = %d, want 1：被丢弃的请求留在队列里，worker 出队时会因无 pending 跳过", got)
	}
	if got := w.Stats().PrefetchQueued; got != 1 {
		t.Fatalf("PrefetchQueued = %d, want 1", got)
	}

	// 同步等待者拿到的是同一个错误对象（Chunk 在 future 结束后返回
	// future.err）。重新登记已结束的 future 等价于“等待者在错误发布前挂起”，
	// 不引入任何时序竞争。
	w.mu.Lock()
	w.pending[pos] = future
	w.mu.Unlock()
	if _, err := w.Chunk(pos.X, pos.Z); err == nil || !strings.Contains(err.Error(), "预生成队列已满") {
		t.Fatalf("同步路径返回 %v, want 预生成队列已满", err)
	}

	// 生产路径丢弃时会同时删除 pending；恢复该状态后同步加载必须正常工作。
	w.mu.Lock()
	delete(w.pending, pos)
	w.mu.Unlock()
	chunk, err := w.Chunk(pos.X, pos.Z)
	if err != nil {
		t.Fatalf("丢弃后同步加载失败：%v", err)
	}
	if got := chunk.GetBlockState(0, FlatGroundLevel, 0); got != GrassBlock {
		t.Fatalf("同步加载的区块内容 = %d, want %d", got, GrassBlock)
	}
}

// TestPrefetchDegradeRecoversAfterQueueDrain 验证队列释放后同一个位置可以重新
// 入队，并由 worker 正常生成；统计仍与实际入队尝试一致。
func TestPrefetchDegradeRecoversAfterQueueDrain(t *testing.T) {
	w := newPrefetchDegradeTestWorld(t, 1, 1)
	first := ChunkPos{X: 1, Z: 1}
	dropped := ChunkPos{X: 2, Z: 2}

	w.Prefetch([]ChunkPos{first})   // 入队并占满队列
	w.Prefetch([]ChunkPos{dropped}) // 队列满 → 丢弃
	if _, ok := w.pending[dropped]; ok {
		t.Fatal("丢弃的请求仍在 pending 中")
	}
	if _, ok := w.pending[first]; !ok {
		t.Fatal("成功入队的请求不在 pending 中")
	}

	<-w.genQueue // 释放队列
	w.Prefetch([]ChunkPos{dropped})
	if got := len(w.genQueue); got != 1 {
		t.Fatalf("释放队列后普通队列长度 = %d, want 1", got)
	}
	future, ok := w.pending[dropped]
	if !ok {
		t.Fatal("重新入队的请求没有登记 pending")
	}
	select {
	case <-future.done:
		t.Fatalf("重新入队的请求被撤销：%v", future.err)
	default:
	}

	// 启动生产路径同样的 worker：之前被丢弃的请求不影响后续生成与同步加载。
	startPrefetchWorker(w)
	chunk, err := w.Chunk(dropped.X, dropped.Z)
	if err != nil {
		t.Fatalf("重新入队后同步加载失败：%v", err)
	}
	if got := chunk.GetBlockState(0, FlatGroundLevel, 0); got != GrassBlock {
		t.Fatalf("区块内容 = %d, want %d", got, GrassBlock)
	}
	if stats := w.Stats(); stats.PrefetchQueued != 3 || stats.PrefetchHit != 0 || stats.PrefetchCancel != 0 {
		t.Fatalf("统计 = %+v, want Queued=3（两次入队 + 一次丢弃）Hit=0 Cancel=0", stats)
	}
}
