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

// TestPerformanceProfileForLevel 验证三档 profile 的缓存随档位单调不减，
// 且三种档位生成同一区块的方块结果一致（档位只影响并发与缓存）。
func TestPerformanceProfileForLevel(t *testing.T) {
	levels := []int{0, 1, 2}
	var profiles []PerformanceProfile
	for _, level := range levels {
		profiles = append(profiles, PerformanceProfileForLevel(level, 20))
	}
	for i := 1; i < len(profiles); i++ {
		previous, current := profiles[i-1], profiles[i]
		if current.BaseChunkCacheLimit < previous.BaseChunkCacheLimit ||
			current.FeatureResultCacheLimit < previous.FeatureResultCacheLimit ||
			current.PreparedChunkCacheLimit < previous.PreparedChunkCacheLimit ||
			current.BiomeCacheLimit < previous.BiomeCacheLimit {
			t.Fatalf("level %d profile 小于上一档: %+v -> %+v", i, previous, current)
		}
	}
	// 低核数下内部并行度必须降到 1，避免与 Tick/GC 抢核。
	for _, procs := range []int{1, 2} {
		for _, level := range levels {
			profile := PerformanceProfileForLevel(level, procs)
			if profile.FeatureRegionWorkers != 1 || profile.BasePrefetchWorkers != 1 {
				t.Fatalf("level %d procs %d workers = %d/%d, want 1/1",
					level, procs, profile.FeatureRegionWorkers, profile.BasePrefetchWorkers)
			}
		}
	}
}

// TestPerformanceLevelsPreserveChunkOutput 验证低/中/高三档生成结果逐方块一致。
func TestPerformanceLevelsPreserveChunkOutput(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	generate := func(level int) *GeneratedChunk {
		router, err := NewRouterWithPerformance(data, "minecraft:overworld", 4321, PerformanceProfileForLevel(level, 8))
		if err != nil {
			t.Fatalf("level %d router: %v", level, err)
		}
		chunk, err := router.GenerateChunk(1, 1)
		if err != nil {
			t.Fatalf("level %d generate: %v", level, err)
		}
		return chunk
	}
	base := generate(0)
	for _, level := range []int{1, 2} {
		other := generate(level)
		mismatch := 0
		base.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
			if got := other.BlockAt(x, y, z); !reflect.DeepEqual(block, got) {
				mismatch++
			}
		})
		if mismatch != 0 {
			t.Fatalf("level %d 改变了 %d 个方块", level, mismatch)
		}
	}
}
