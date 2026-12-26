//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"reflect"
	"sync"
	"testing"
)

func assertGeneratedChunksEqual(t testing.TB, label string, a, b *GeneratedChunk) {
	t.Helper()
	if a.ChunkX != b.ChunkX || a.ChunkZ != b.ChunkZ || a.MinY != b.MinY || a.Height != b.Height {
		t.Fatalf("%s 维度元信息不一致: (%d,%d,%d,%d) vs (%d,%d,%d,%d)",
			label, a.ChunkX, a.ChunkZ, a.MinY, a.Height, b.ChunkX, b.ChunkZ, b.MinY, b.Height)
	}
	if len(a.blocks) != len(b.blocks) {
		t.Fatalf("%s 方块数组长度不一致: %d vs %d", label, len(a.blocks), len(b.blocks))
	}
	for i := range a.blocks {
		if a.blocks[i] != b.blocks[i] {
			t.Fatalf("%s 方块索引 %d 不一致: %d vs %d", label, i, a.blocks[i], b.blocks[i])
		}
	}
	if a.heights != b.heights {
		t.Fatalf("%s WORLD_SURFACE_WG 高度图不一致", label)
	}
	if a.baseHeights != b.baseHeights {
		t.Fatalf("%s baseHeights 高度图不一致", label)
	}
	if !reflect.DeepEqual(a.terrainFluids, b.terrainFluids) {
		t.Fatalf("%s terrainFluids 不一致", label)
	}
	if !reflect.DeepEqual(a.blockEntities, b.blockEntities) {
		t.Fatalf("%s blockEntities 不一致", label)
	}
}

// TestRegionWorkerPoolMatchesSerial 验证持久化 regionWorkerPool（4 并发）与单线程
// （workers=1）生成的 2×2 主世界区块在方块、高度图、流体与方块实体上逐项一致。
func TestRegionWorkerPoolMatchesSerial(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	serialRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	defer serialRouter.Close()
	serialRouter.SetRegionWorkerPool(1)

	parallelRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	defer parallelRouter.Close()
	parallelRouter.SetRegionWorkerPool(4)

	for cx := 0; cx < 2; cx++ {
		for cz := 0; cz < 2; cz++ {
			sc, err := serialRouter.GenerateChunk(cx, cz)
			if err != nil {
				t.Fatalf("serial (%d,%d): %v", cx, cz, err)
			}
			pc, err := parallelRouter.GenerateChunk(cx, cz)
			if err != nil {
				sc.Release()
				t.Fatalf("parallel (%d,%d): %v", cx, cz, err)
			}
			assertGeneratedChunksEqual(t, "RegionWorkerPoolMatchesSerial", sc, pc)
			sc.Release()
			pc.Release()
		}
	}
}

// TestGenerateRegionMatchesSingleChunk 验证四阶段去重批量生成 GenerateRegion
// 与逐块调用 GenerateChunk 产出 100% 逐方块一致。
func TestGenerateRegionMatchesSingleChunk(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	singleRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	defer singleRouter.Close()
	singleRouter.SetRegionWorkerPool(1)

	batchRouter, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	defer batchRouter.Close()
	batchRouter.SetRegionWorkerPool(4)

	const (
		minX, minZ = 1, -1
		w, h       = 2, 2
	)
	batchChunks, err := batchRouter.GenerateRegion(minX, minZ, w, h, true)
	if err != nil {
		t.Fatalf("GenerateRegion: %v", err)
	}
	defer func() {
		for _, ch := range batchChunks {
			if ch != nil {
				ch.Release()
			}
		}
	}()
	if len(batchChunks) != w*h {
		t.Fatalf("GenerateRegion count = %d, want %d", len(batchChunks), w*h)
	}

	idx := 0
	for cx := minX; cx < minX+w; cx++ {
		for cz := minZ; cz < minZ+h; cz++ {
			sc, err := singleRouter.GenerateChunk(cx, cz)
			if err != nil {
				t.Fatalf("GenerateChunk(%d,%d): %v", cx, cz, err)
			}
			assertGeneratedChunksEqual(t, "GenerateRegionMatchesSingleChunk", sc, batchChunks[idx])
			sc.Release()
			idx++
		}
	}
}

// TestRegionWorkerPoolConcurrentCallersNoRace 验证多个外部会话并发调用 GenerateChunk
// 共享同一持久化 regionWorkerPool 时无死锁、无数据竞争。
func TestRegionWorkerPoolConcurrentCallersNoRace(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	defer router.Close()
	router.SetRegionWorkerPool(4)

	coords := [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}}
	var wg sync.WaitGroup
	errCh := make(chan error, len(coords))
	for _, pos := range coords {
		wg.Add(1)
		go func(cx, cz int) {
			defer wg.Done()
			sess := router.NewSession()
			defer router.ReleaseSession(sess)
			ch, err := sess.GenerateChunk(cx, cz)
			if err != nil {
				errCh <- err
				return
			}
			ch.Release()
		}(pos[0], pos[1])
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

// TestRegionWorkerPoolCloseIsIdempotent 验证重复 Close 与关闭后降级串行不 panic。
func TestRegionWorkerPoolCloseIsIdempotent(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	router.Close()
	router.Close()
	ch, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("GenerateChunk after Close: %v", err)
	}
	ch.Release()
}

// BenchmarkRegionWorkerAB 同机 A/B 对比冷缓存 2×2 主世界区块生成在三种模式下的耗时与分配：
//   - SingleChunk_Serial_1Worker：关闭并行（workers=1）逐块生成；
//   - SingleChunk_RegionPool：开启持久化 regionWorkerPool 逐块生成；
//   - GenerateRegion_BatchPool：开启持久化 regionWorkerPool + 四阶段去重批量生成。
func BenchmarkRegionWorkerAB(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	b.Run("SingleChunk_Serial_1Worker", func(b *testing.B) {
		router, err := NewRouter(data, "minecraft:overworld", 4321)
		if err != nil {
			b.Fatal(err)
		}
		defer router.Close()
		router.SetRegionWorkerPool(1)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			router.ClearCaches()
			baseX := (i % 4) * 8
			for cx := baseX; cx < baseX+2; cx++ {
				for cz := 0; cz < 2; cz++ {
					ch, err := router.GenerateChunk(cx, cz)
					if err != nil {
						b.Fatal(err)
					}
					ch.Release()
				}
			}
		}
	})
	b.Run("SingleChunk_RegionPool", func(b *testing.B) {
		router, err := NewRouter(data, "minecraft:overworld", 4321)
		if err != nil {
			b.Fatal(err)
		}
		defer router.Close()
		router.SetRegionWorkerPool(0)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			router.ClearCaches()
			baseX := (i % 4) * 8
			for cx := baseX; cx < baseX+2; cx++ {
				for cz := 0; cz < 2; cz++ {
					ch, err := router.GenerateChunk(cx, cz)
					if err != nil {
						b.Fatal(err)
					}
					ch.Release()
				}
			}
		}
	})
	b.Run("GenerateRegion_BatchPool", func(b *testing.B) {
		router, err := NewRouter(data, "minecraft:overworld", 4321)
		if err != nil {
			b.Fatal(err)
		}
		defer router.Close()
		router.SetRegionWorkerPool(0)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			router.ClearCaches()
			baseX := (i % 4) * 8
			chunks, err := router.GenerateRegion(baseX, 0, 2, 2, true)
			if err != nil {
				b.Fatal(err)
			}
			for _, ch := range chunks {
				ch.Release()
			}
		}
	})
}
