//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"reflect"
	"testing"
)

func TestPerformanceProfileNormalize(t *testing.T) {
	got := (PerformanceProfile{}).normalize()
	if want := DefaultPerformanceProfile(); got != want {
		t.Fatalf("zero profile = %+v, want %+v", got, want)
	}
}

func TestHighPerformanceProfileIsLarger(t *testing.T) {
	low := DefaultPerformanceProfile()
	high := HighPerformancePerformanceProfile()
	if high.BaseChunkCacheLimit <= low.BaseChunkCacheLimit ||
		high.FeatureResultCacheLimit <= low.FeatureResultCacheLimit ||
		high.PreparedChunkCacheLimit <= low.PreparedChunkCacheLimit {
		t.Fatalf("high profile 未扩大缓存: low=%+v high=%+v", low, high)
	}
	// 内部并行度保持与 low 相同，避免外层 4 worker 与内层并行叠加造成
	// 超订阅；高性能的额外并发由世界预生成 worker 提供。
	if high.FeatureRegionWorkers != low.FeatureRegionWorkers ||
		high.BasePrefetchWorkers != low.BasePrefetchWorkers {
		t.Fatalf("high profile 内部并行度不应改变: low=%+v high=%+v", low, high)
	}
}

// TestHighPerformanceProfilePreservesChunkOutput 验证高性能 profile 只调整
// 缓存/并行度，不改变方块结果。
func TestHighPerformanceProfilePreservesChunkOutput(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	low, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	high, err := NewRouterWithPerformance(data, "minecraft:overworld", 4321, HighPerformancePerformanceProfile())
	if err != nil {
		t.Fatal(err)
	}
	lowChunk, err := low.GenerateChunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	highChunk, err := high.GenerateChunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	mismatch := 0
	lowChunk.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if other := highChunk.BlockAt(x, y, z); !reflect.DeepEqual(block, other) {
			mismatch++
		}
	})
	if mismatch != 0 {
		t.Fatalf("high profile 改变了 %d 个方块", mismatch)
	}
}

func TestFeatureResultCachePreparedLimit(t *testing.T) {
	cache := newFeatureResultCacheWithLimits(8, 2)
	if cache.limit != 8 || cache.preparedLimit != 2 {
		t.Fatalf("cache limits = (%d,%d), want (8,2)", cache.limit, cache.preparedLimit)
	}
}
