//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

func TestBaseChunkCacheLRU(t *testing.T) {
	cache := newBaseChunkCache(2)
	a := &GeneratedChunk{ChunkX: 0, ChunkZ: 0}
	b := &GeneratedChunk{ChunkX: 1, ChunkZ: 0}
	c := &GeneratedChunk{ChunkX: 2, ChunkZ: 0}
	cache.put(chunkCoord{x: 0, z: 0}, a)
	cache.put(chunkCoord{x: 1, z: 0}, b)
	if got := cache.getCompact(chunkCoord{x: 0, z: 0}); got == nil || got.chunkX != a.ChunkX {
		t.Fatal("cache miss for a")
	}
	// a 刚被访问；插入 c 应淘汰最久未使用的 b。
	cache.put(chunkCoord{x: 2, z: 0}, c)
	if got := cache.getCompact(chunkCoord{x: 0, z: 0}); got == nil || got.chunkX != a.ChunkX {
		t.Fatal("recently used a was evicted")
	}
	if got := cache.getCompact(chunkCoord{x: 1, z: 0}); got != nil {
		t.Fatal("least recently used b was retained")
	}
	if got := cache.getCompact(chunkCoord{x: 2, z: 0}); got == nil || got.chunkX != c.ChunkX {
		t.Fatal("cache miss for c")
	}
}

// TestNewBaseChunkPaletteRoundTrip 验证哈希调色板在有属性方块上逐方块可还原，
// 且不同属性组合不会被合并成同一条目。
func TestNewBaseChunkPaletteRoundTrip(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	states := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
		{Name: "minecraft:water", Properties: map[string]string{"level": "7"}},
		{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "1", "persistent": "false", "waterlogged": "false"}},
		{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "7", "persistent": "true", "waterlogged": "false"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "east", "half": "top", "shape": "straight", "waterlogged": "true"}},
	}
	for i, state := range states {
		chunk.SetBlock(i, -64+8, 0, state)
	}
	snapshot := newBaseChunk(chunk)
	if snapshot == nil {
		t.Fatal("nil snapshot")
	}
	// 区块内的 7 种测试状态 + 空气应映射到互不相同的内部 uint16 ID。
	distinct := make(map[uint16]struct{}, len(states)+1)
	for _, id := range snapshot.blocks {
		distinct[id] = struct{}{}
	}
	if len(distinct) != len(states)+1 {
		t.Fatalf("distinct block IDs = %d, want %d (distinct states must not merge)", len(distinct), len(states)+1)
	}
	expanded := snapshot.materialize()
	for i, state := range states {
		if got := expanded.BlockAt(i, -64+8, 0); !got.Equal(state) {
			t.Fatalf("block %d = %+v, want %+v", i, got, state)
		}
	}
	expanded.Release()
}
