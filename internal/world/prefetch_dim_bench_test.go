//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
	"time"
)

// BenchmarkWorldPrefetchDimensions 对三个维度的 7×7 冷区块预取做吞吐对比。
// 运行：go test ./internal/world -run '^$' -bench BenchmarkWorldPrefetchDimensions -benchtime=1x
func BenchmarkWorldPrefetchDimensions(b *testing.B) {
	cases := []struct {
		name    string
		dim     Dimension
		setting string
	}{
		{"overworld", DimensionOverworld, "minecraft:overworld"},
		{"nether", DimensionNether, "minecraft:nether"},
		{"end", DimensionEnd, "minecraft:end"},
	}
	positions := make([]ChunkPos, 0, 49)
	for dz := -3; dz <= 3; dz++ {
		for dx := -3; dx <= 3; dx++ {
			positions = append(positions, ChunkPos{X: dx, Z: dz})
		}
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				generator, err := NewVanillaDimensionGenerator(tc.dim, tc.setting, 4321)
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
				b.ReportMetric(49/elapsed.Seconds(), "chunks/s")
				b.StopTimer()
				_ = gameWorld.Close()
				b.StartTimer()
			}
		})
	}
}

// BenchmarkWorldPrefetchHighPerformance 与 BenchmarkWorldPrefetchDimensions
// 使用相同的 7×7 冷区块场景，但启用高性能生成 profile（更大缓存、更多
// 内部并行度、6 个预生成 worker），用于 low/high 对照。
func BenchmarkWorldPrefetchHighPerformance(b *testing.B) {
	old := HighPerformanceMode()
	SetHighPerformanceMode(true)
	defer SetHighPerformanceMode(old)
	cases := []struct {
		name    string
		dim     Dimension
		setting string
	}{
		{"overworld", DimensionOverworld, "minecraft:overworld"},
		{"nether", DimensionNether, "minecraft:nether"},
		{"end", DimensionEnd, "minecraft:end"},
	}
	positions := make([]ChunkPos, 0, 49)
	for dz := -3; dz <= 3; dz++ {
		for dx := -3; dx <= 3; dx++ {
			positions = append(positions, ChunkPos{X: dx, Z: dz})
		}
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				generator, err := NewVanillaDimensionGenerator(tc.dim, tc.setting, 4321)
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
				b.ReportMetric(49/elapsed.Seconds(), "chunks/s")
				b.StopTimer()
				_ = gameWorld.Close()
				b.StartTimer()
			}
		})
	}
}
