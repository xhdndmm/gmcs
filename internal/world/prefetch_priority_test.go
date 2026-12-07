//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"errors"
	"testing"
	"time"
)

func TestNextPrefetchPrioritizesVisibleChunks(t *testing.T) {
	w := &World{
		priorityQueue:   make(chan ChunkPos, 1),
		genQueue:        make(chan ChunkPos, 1),
		priorityPending: make(map[ChunkPos]struct{}),
		quit:            make(chan struct{}),
	}
	low := ChunkPos{X: 10, Z: 20}
	high := ChunkPos{X: 1, Z: 2}
	w.genQueue <- low
	w.priorityQueue <- high
	got, ok := w.nextPrefetch()
	if !ok || got != high {
		t.Fatalf("nextPrefetch = %+v/%v, want high-priority %+v", got, ok, high)
	}
	got, ok = w.nextPrefetch()
	if !ok || got != low {
		t.Fatalf("nextPrefetch = %+v/%v, want low-priority %+v", got, ok, low)
	}
}

// TestCancelPrefetchDrainsQueuedRequests 验证空闲服务器可以取消排队中的
// 预生成请求，并唤醒等待者；已出队的进行中请求不受影响。
func TestCancelPrefetchDrainsQueuedRequests(t *testing.T) {
	w := &World{
		priorityQueue:   make(chan ChunkPos, 2),
		genQueue:        make(chan ChunkPos, 2),
		priorityPending: make(map[ChunkPos]struct{}),
		pending:         make(map[ChunkPos]*chunkFuture),
	}
	positions := []ChunkPos{{X: 1, Z: 1}, {X: 2, Z: 2}, {X: 3, Z: 3}}
	futures := make([]*chunkFuture, len(positions))
	for i, pos := range positions {
		futures[i] = &chunkFuture{done: make(chan struct{})}
		w.pending[pos] = futures[i]
		if i == 0 {
			w.priorityPending[pos] = struct{}{}
			w.priorityQueue <- pos
			continue
		}
		w.genQueue <- pos
	}
	if got := w.CancelPrefetch(); got != len(positions) {
		t.Fatalf("取消数量 = %d, want %d", got, len(positions))
	}
	if len(w.pending) != 0 || len(w.priorityPending) != 0 {
		t.Fatalf("取消后仍有 pending=%d priorityPending=%d", len(w.pending), len(w.priorityPending))
	}
	for i, future := range futures {
		select {
		case <-future.done:
		default:
			t.Fatalf("请求 %d 的 future 未关闭", i)
		}
		if !errors.Is(future.err, errPrefetchCancelled) {
			t.Fatalf("请求 %d 的错误 = %v", i, future.err)
		}
	}
	if len(w.priorityQueue) != 0 || len(w.genQueue) != 0 {
		t.Fatalf("队列未清空：priority=%d gen=%d", len(w.priorityQueue), len(w.genQueue))
	}
	if got := w.Stats().PrefetchCancel; got != int64(len(positions)) {
		t.Fatalf("取消计数 = %d, want %d", got, len(positions))
	}
}

// TestCancelPrefetchKeepsSynchronousLoad 验证同步 Chunk 路径遇到被取消的
// 预取请求时会自行加载，而不是把“已取消”错误暴露给会话层。
func TestCancelPrefetchKeepsSynchronousLoad(t *testing.T) {
	instance, err := Open(t.TempDir(), FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	positions := []ChunkPos{{X: 0, Z: 0}, {X: 1, Z: 0}, {X: 0, Z: 1}, {X: 1, Z: 1}}
	instance.PrefetchPriority(positions)
	instance.CancelPrefetch()
	chunk, err := instance.Chunk(positions[len(positions)-1].X, positions[len(positions)-1].Z)
	if err != nil {
		t.Fatalf("同步加载返回错误：%v", err)
	}
	if chunk == nil {
		t.Fatal("同步加载未返回区块")
	}
	if got := chunk.GetBlockState(0, FlatGroundLevel, 0); got != GrassBlock {
		t.Fatalf("区块内容错误：%d", got)
	}
}

// TestWorldStatsSeparateDiskLoadAndGeneration 验证区块来源统计：首次访问
// 计入生成，关闭后重新打开并读取同一区块计入磁盘命中。
type slowFlatGenerator struct {
	FlatGenerator
	delay time.Duration
}

func (g slowFlatGenerator) GenerateChunk(x, z int) *Chunk {
	time.Sleep(g.delay)
	return g.FlatGenerator.GenerateChunk(x, z)
}

func TestWorldStatsSeparateDiskLoadAndGeneration(t *testing.T) {
	dir := t.TempDir()
	cleanupRegionCache(t)
	// 生成器加入可观测延迟，避免高分辨率计时器在超平坦生成上读到 0 ns。
	first, err := Open(dir, slowFlatGenerator{delay: 2 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	stats := first.Stats()
	if stats.Generations != 1 || stats.DiskMisses != 1 || stats.DiskLoads != 0 {
		t.Fatalf("生成后统计 = %+v", stats)
	}
	if stats.GenerateNanos < int64(2*time.Millisecond) {
		t.Fatalf("生成耗时未记录: %+v", stats)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(dir, FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := second.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	stats = second.Stats()
	if stats.DiskLoads != 1 || stats.Generations != 0 || stats.DiskMisses != 0 {
		t.Fatalf("磁盘读取后统计 = %+v", stats)
	}
	if stats.DiskLoadNanos <= 0 {
		t.Fatalf("磁盘读取耗时未记录: %+v", stats)
	}
}
