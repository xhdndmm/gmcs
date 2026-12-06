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
	for i := 0; b.Loop(); i++ {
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
	for i := 0; b.Loop(); i++ {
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
	for i := 0; b.Loop(); i++ {
		if _, err := router.GenerateChunk(i, 0); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGenerateChunkRings 按玩家视距的环形顺序生成 21×21 区块，
// 模拟真实区块流式预取；用于评估共享地物/基础地形缓存容量。
func BenchmarkGenerateChunkRings(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("加载数据失败：%v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1234)
	if err != nil {
		b.Fatalf("构造路由表失败：%v", err)
	}
	type pos struct{ x, z int }
	positions := make([]pos, 0, 21*21)
	for ring := 0; ring <= 10; ring++ {
		for dx := -ring; dx <= ring; dx++ {
			for dz := -ring; dz <= ring; dz++ {
				if max(absBenchInt(dx), absBenchInt(dz)) != ring {
					continue
				}
				positions = append(positions, pos{x: dx, z: dz})
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		p := positions[i%len(positions)]
		if _, err := router.GenerateChunk(p.x, p.z); err != nil {
			b.Fatal(err)
		}
	}
}

func absBenchInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
