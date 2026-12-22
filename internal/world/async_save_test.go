//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
	"time"
)

// TestE1AsyncFlushCoalescesDirtyChunks 验证 coalesce 窗口内的多次
// QueueFlushAsync 请求与多个同区域 dirty 区块合并成一次 Flush/一次区域
// 写盘，并且数据在 Close 后可从磁盘重新加载。
func TestE1AsyncFlushCoalescesDirtyChunks(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w.asyncCoalesce = 100 * time.Millisecond
	positions := []ChunkPos{{0, 0}, {1, 0}, {0, 1}, {1, 1}}
	for _, pos := range positions {
		chunk, err := w.Chunk(pos.X, pos.Z)
		if err != nil {
			t.Fatal(err)
		}
		chunk.SetBlockState(0, 100, 0, SandBlock)
		w.MarkDirty(chunk)
	}
	beforeBatches, beforeChunks := w.SaveStats()
	for i := 0; i < 5; i++ {
		w.QueueFlushAsync()
	}
	w.WaitAsyncSave()
	afterBatches, afterChunks := w.SaveStats()
	if got := afterBatches - beforeBatches; got != 1 {
		t.Fatalf("coalesce 后保存批次数 = %d, want 1", got)
	}
	if got := afterChunks - beforeChunks; got != int64(len(positions)) {
		t.Fatalf("coalesce 后保存区块数 = %d, want %d", got, len(positions))
	}
	if dirty := w.DirtyCount(); dirty != 0 {
		t.Fatalf("异步保存后 dirty = %d, want 0", dirty)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopened, err := Open(dir, FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, pos := range positions {
		chunk, err := reopened.Chunk(pos.X, pos.Z)
		if err != nil {
			t.Fatal(err)
		}
		if got := chunk.GetBlockState(0, 100, 0); got != SandBlock {
			t.Fatalf("区块 (%d,%d) 重新加载后方块状态 = %d, want SandBlock %d", pos.X, pos.Z, got, SandBlock)
		}
	}
}

// TestE1CloseDrainsPendingAsyncFlush 验证 Close 会中断 coalesce 等待、
// 排空异步请求并执行最终同步 Flush，不会丢失 dirty 区块。
func TestE1CloseDrainsPendingAsyncFlush(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w.asyncCoalesce = time.Hour
	chunk, err := w.Chunk(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 100, 0, DirtBlock)
	w.MarkDirty(chunk)
	w.QueueFlushAsync()
	start := time.Now()
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Close 等待异步保存耗时过长: %v", elapsed)
	}
	reopened, err := Open(dir, FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	reloaded, err := reopened.Chunk(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetBlockState(0, 100, 0); got != DirtBlock {
		t.Fatalf("Close 后重新加载方块状态 = %d, want DirtBlock %d", got, DirtBlock)
	}
}
