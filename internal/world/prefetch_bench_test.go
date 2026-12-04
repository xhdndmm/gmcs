//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
	"time"
)

// BenchmarkWorldPrefetch49 度量 7×7 全新区块冷加载吞吐（含基础地形、
// 地物解析与 LRU 基础地形缓存）。默认基准不会运行；可用：
//
//	go test ./internal/world -run '^$' -bench BenchmarkWorldPrefetch49 -benchtime=1x
func BenchmarkWorldPrefetch49(b *testing.B) {
	positions := make([]ChunkPos, 0, 49)
	for dz := -3; dz <= 3; dz++ {
		for dx := -3; dx <= 3; dx++ {
			positions = append(positions, ChunkPos{X: dx, Z: dz})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		generator, err := NewVanillaGenerator(4321)
		if err != nil {
			b.Fatal(err)
		}
		gameWorld, err := Open(b.TempDir(), generator)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		start := time.Now()
		gameWorld.PrefetchPriority(positions)
		for gameWorld.ChunkCount() < len(positions) {
			time.Sleep(time.Millisecond)
		}
		elapsed := time.Since(start)
		b.ReportMetric(float64(elapsed.Milliseconds()), "ms/49chunks")
		b.StopTimer()
		_ = gameWorld.Close()
		b.StartTimer()
	}
}
