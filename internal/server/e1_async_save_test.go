//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestE1ServerAutosaveUsesAsyncCoalescedFlush 验证服务器自动保存循环通过
// World.QueueFlushAsync 异步入队（而非阻塞在同步 Flush），并在关闭世界时
// 由 World.Close 排空后落盘。
func TestE1ServerAutosaveUsesAsyncCoalescedFlush(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()
	w := instance.testWorld()
	w.SetAsyncSaveCoalesceForTest(30 * time.Millisecond)
	chunk, err := w.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 100, 0, world.SandBlock)
	w.MarkDirty(chunk)
	batchesBefore, chunksBefore := w.SaveStats()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		instance.autosaveLoop(ctx, 15*time.Millisecond)
		close(done)
	}()
	time.Sleep(120 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("autosaveLoop 未在 ctx 取消后退出")
	}
	w.WaitAsyncSave()
	batchesAfter, chunksAfter := w.SaveStats()
	if batchesAfter <= batchesBefore || chunksAfter <= chunksBefore {
		t.Fatalf("异步自动保存未写入区块：batches %d->%d chunks %d->%d",
			batchesBefore, batchesAfter, chunksBefore, chunksAfter)
	}
	if dirty := w.DirtyCount(); dirty != 0 {
		t.Fatalf("自动保存后 dirty = %d, want 0", dirty)
	}
}

// TestE1LoginInProgressDoesNotUnloadChunks 验证已注册但尚未 markJoined 的
// 会话（登录/接收初始区块期间）不会被空闲卸载当成“无玩家”而清空区块。
func TestE1LoginInProgressDoesNotUnloadChunks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	// 先加载一个区块，模拟登录途中的 syncChunks 已完成部分生成。
	if _, err := instance.testWorld().Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	sess := newEntityTestSession(t, instance, "LoggingIn", 7)
	instance.mu.Lock()
	instance.players[sess.uuid] = sess
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	defer instance.unregisterPlayer(sess)
	before := instance.testWorld().ChunkCount()
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatalf("unloadFarChunks: %v", err)
	}
	if after := instance.testWorld().ChunkCount(); after != before {
		t.Fatalf("登录中会话导致区块被卸载：%d -> %d", before, after)
	}
}

// TestE1AsyncAutosaveAndSaveAllConcurrent 验证自动保存（异步队列）与显式
// /save-all（同步 Flush）在区块持续修改下并发执行：不产生错误/死锁，停止
// 后最后一次修改经异步队列落盘，重新打开世界可读取。
func TestE1AsyncAutosaveAndSaveAllConcurrent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	w.SetAsyncSaveCoalesceForTest(5 * time.Millisecond)
	chunk, err := w.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		instance.autosaveLoop(ctx, 5*time.Millisecond)
		close(done)
	}()

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for n := 0; n < 20; n++ {
				chunk.SetBlockState(i, 100+n%4, n%16, world.StoneBlock)
				w.MarkDirty(chunk)
				w.QueueFlushAsync()
				if n%5 == 0 {
					if err := instance.saveAllWorlds(); err != nil {
						errs <- err
						return
					}
				}
			}
		}(i)
	}
	wg.Wait()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("autosaveLoop 未退出")
	}
	chunk.SetBlockState(0, 100, 0, world.SandBlock)
	w.MarkDirty(chunk)
	w.WaitAsyncSave()
	if err := instance.closeWorlds(); err != nil {
		t.Fatalf("closeWorlds: %v", err)
	}
	close(errs)
	for err := range errs {
		t.Fatalf("并发保存失败: %v", err)
	}

	reopened, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.closeWorlds()
	reloaded, err := reopened.testWorld().Chunk(0, 0)
	if err != nil {
		t.Fatalf("重开读取区块: %v", err)
	}
	if got := reloaded.BlockStateAt(0, 100, 0); got != world.SandBlock {
		t.Fatalf("重开后 (0,100,0) = %d, want SandBlock %d", got, world.SandBlock)
	}
}
