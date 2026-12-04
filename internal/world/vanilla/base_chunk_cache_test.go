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
