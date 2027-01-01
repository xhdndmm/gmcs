package world

import (
	"math"
	"testing"
)

func TestSecurityR8MemorySnapshotNilSafety(t *testing.T) {
	var nilWorld *World
	if snap := nilWorld.CaptureMemorySnapshot(); snap != nil {
		t.Fatalf("expected nil snapshot for nil world, got %+v", snap)
	}
	if pos := nilWorld.LoadedChunkPositions(); pos != nil {
		t.Fatalf("expected nil loaded positions for nil world, got %+v", pos)
	}
	if _, err := nilWorld.RestoreMemorySnapshot(&WorldMemorySnapshot{}); err == nil {
		t.Fatal("expected error restoring snapshot onto nil world")
	}
	if snap := snapshotChunk(nil); snap != nil {
		t.Fatalf("expected nil chunkSnapshot for nil chunk, got %+v", snap)
	}
	if restoreChunkFromSnapshot(nil, nil) {
		t.Fatal("expected false for nil chunk/snapshot restore")
	}

	w := &World{
		dimension: DimensionOverworld,
		chunks:    make(map[ChunkPos]*Chunk),
		dirty:     make(map[ChunkPos]struct{}),
	}
	snap := &WorldMemorySnapshot{
		Dimension: DimensionOverworld,
		Chunks: map[ChunkPos]*chunkSnapshot{
			{X: 0, Z: 0}: nil,
		},
	}
	if _, err := w.RestoreMemorySnapshot(snap); err != nil {
		t.Fatalf("unexpected error restoring snapshot with nil chunk entry: %v", err)
	}
}

func TestSecurityR8SpawnNilAndNaNSafety(t *testing.T) {
	var nilWorld *World
	if _, _, _, ok := nilWorld.FindSpawn(100); ok {
		t.Fatal("expected FindSpawn to return false on nil world")
	}
	if _, ok := spawnGroundY(nil, 0, 0, DimensionOverworld); ok {
		t.Fatal("expected spawnGroundY to return false on nil chunk")
	}
	w := &World{dimension: DimensionOverworld}
	if _, _, _, ok := w.FindSpawn(math.NaN()); ok {
		t.Fatal("expected FindSpawn to return false when generator is nil")
	}
}
