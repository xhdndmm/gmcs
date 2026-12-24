//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestDeferredLightQueueRespectsBudget 验证 SetBlockDeferred 只入队光照变化，
// ProcessLightUpdates 按预算分帧推进，全部完成后返回 dirty chunk。
func TestDeferredLightQueueRespectsBudget(t *testing.T) {
	w, err := Open(t.TempDir(), FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	if !w.SetBlockDeferred(8, FlatSpawnY+6, 8, GlowstoneBlock) {
		t.Fatal("SetBlockDeferred failed")
	}
	if w.PendingLightUpdates() == 0 {
		t.Fatal("deferred light update not queued")
	}
	if dirty := w.ProcessLightUpdates(2); len(dirty) != 0 && w.PendingLightUpdates() != 0 {
		t.Fatalf("unexpected partial completion: dirty=%v pending=%d", dirty, w.PendingLightUpdates())
	}
	var dirty []ChunkPos
	for i := 0; i < 10000 && (w.PendingLightUpdates() > 0 || len(dirty) == 0); i++ {
		dirty = append(dirty, w.ProcessLightUpdates(64)...)
	}
	if w.PendingLightUpdates() != 0 {
		t.Fatalf("pending light updates = %d, want 0", w.PendingLightUpdates())
	}
	if len(dirty) == 0 || dirty[0] != (ChunkPos{X: 0, Z: 0}) {
		t.Fatalf("dirty chunks = %v, want chunk (0,0)", dirty)
	}
	if level := w.LightAt(9, FlatSpawnY+6, 8, false); level == 0 {
		t.Fatalf("block light at neighbor = %d, want > 0", level)
	}
}
