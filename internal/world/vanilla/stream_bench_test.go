//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// BenchmarkGenerateChunkSequential 度量连续生成相邻区块的吞吐。
// 与 BenchmarkGenerateChunk 反复生成同一坐标不同，本基准模拟玩家跑图时
// 3×3 邻域不断向右推进的真实访问序列。
func BenchmarkGenerateChunkSequential(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("加载数据失败：%v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatalf("构造路由表失败：%v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := router.GenerateChunk(i, 0); err != nil {
			b.Fatalf("生成失败：%v", err)
		}
	}
}

func BenchmarkGenerateBaseChunk(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := router.generateBaseChunk(i, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGenerateChunkSequentialNoStructures(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatal(err)
	}
	router.SetStructuresEnabled(false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := router.GenerateChunk(i, 0); err != nil {
			b.Fatal(err)
		}
	}
}
