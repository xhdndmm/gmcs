//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestDeferredLightResendQueueNeverDropsOverflowChunks 验证：
//  1. 超过单 tick 限额（64 个区块）的 dirty chunk 不会被静默丢弃，而是去重排队分帧重发；
//  2. 超大范围红石网络（>= 64 节点）自动走延迟光照队列并在 tickDeferredLight 中收敛。
func TestDeferredLightResendQueueNeverDropsOverflowChunks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()

	// 1) 入队 90 个唯一区块 + 重复区块，验证去重与分两帧完整排空（64 + 26）
	chunks := make([]world.ChunkPos, 0, 100)
	for i := 0; i < 90; i++ {
		chunks = append(chunks, world.ChunkPos{X: i, Z: 0})
	}
	chunks = append(chunks, world.ChunkPos{X: 0, Z: 0}, world.ChunkPos{X: 1, Z: 0})
	srv.enqueueLightResendChunks(world.DimensionOverworld, chunks)

	if got := srv.pendingLightResendCount(); got != 90 {
		t.Fatalf("pendingLightResendCount = %d, want 90 (deduplicated)", got)
	}
	firstBatch := srv.tickDeferredLight(nil)
	if firstBatch != lightDirtyChunksPerTick {
		t.Fatalf("first tick drained = %d, want %d", firstBatch, lightDirtyChunksPerTick)
	}
	if rem := srv.pendingLightResendCount(); rem != 90-lightDirtyChunksPerTick {
		t.Fatalf("remaining after tick 1 = %d, want %d", rem, 90-lightDirtyChunksPerTick)
	}
	secondBatch := srv.tickDeferredLight(nil)
	if secondBatch != 90-lightDirtyChunksPerTick {
		t.Fatalf("second tick drained = %d, want %d", secondBatch, 90-lightDirtyChunksPerTick)
	}
	if rem := srv.pendingLightResendCount(); rem != 0 {
		t.Fatalf("remaining after tick 2 = %d, want 0", rem)
	}

	// 2) 超大范围红石线网络（>= 64 格）触发延迟光照入队
	w := srv.testWorld()
	wireState, ok := registry.BlockStateIDs["minecraft:redstone_wire"]
	if !ok {
		t.Fatal("missing redstone_wire state")
	}
	blockState, ok := registry.BlockStateIDs["minecraft:redstone_block"]
	if !ok {
		t.Fatal("missing redstone_block state")
	}
	y := world.FlatSpawnY + 2
	// 铺设 8×9 = 72 格红石线（跨多个区块）
	for dx := 0; dx < 9; dx++ {
		for dz := 0; dz < 8; dz++ {
			w.SetBlock(dx, y-1, dz, world.StoneBlock)
			w.SetBlock(dx, y, dz, wireState)
		}
	}
	w.SetBlock(-1, y, 0, blockState)
	changed := srv.recomputeWireNetworks(w, world.DimensionOverworld, [][3]int{{0, y, 0}})
	if len(changed) == 0 {
		t.Fatal("expected oversized redstone wire network to change state")
	}
	if srv.pendingLightResendCount() == 0 {
		t.Fatal("expected oversized redstone wire network to enqueue deferred light resend chunks")
	}
	if drained := srv.tickDeferredLight(nil); drained == 0 {
		t.Fatal("expected tickDeferredLight to drain redstone light resend chunks")
	}
}
