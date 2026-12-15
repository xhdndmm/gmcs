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
	for b.Loop() {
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

// BenchmarkWorldPrefetch256 度量 16×16（256 块）全新主世界区块冷生成 + 落盘吞吐，
// 用于与官方 1.21.11 服务端 forceload 16×16 + save-all flush 同口径对照。
func BenchmarkWorldPrefetch256(b *testing.B) {
	positions := make([]ChunkPos, 0, 256)
	for dz := 100; dz < 116; dz++ {
		for dx := 100; dx < 116; dx++ {
			positions = append(positions, ChunkPos{X: dx, Z: dz})
		}
	}
	for _, tc := range []struct {
		name string
		high bool
	}{
		{"low", false},
		{"high", true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			old := HighPerformanceMode()
			SetHighPerformanceMode(tc.high)
			defer SetHighPerformanceMode(old)
			b.ReportAllocs()
			for b.Loop() {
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
				genElapsed := time.Since(start)
				if err := gameWorld.Flush(); err != nil {
					b.Fatal(err)
				}
				totalElapsed := time.Since(start)
				b.ReportMetric(float64(genElapsed.Milliseconds()), "ms_gen/256chunks")
				b.ReportMetric(float64(totalElapsed.Milliseconds()), "ms_total/256chunks")
				b.ReportMetric(256/totalElapsed.Seconds(), "chunks/s")
				b.StopTimer()
				_ = gameWorld.Close()
				b.StartTimer()
			}
		})
	}
}
