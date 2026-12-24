//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"reflect"
	"sync"
	"testing"
)

// TestRingOriginsNearMatchesFull 验证惰性按半径解析的 concentric_rings 原点与
// 全量解析后过滤完全一致，且不同种子在缓存中互不污染。
func TestRingOriginsNearMatchesFull(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for i, set := range rt.sets {
		if set.PlacementType == "minecraft:concentric_rings" {
			setIndex = i
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("未找到 concentric_rings 结构集")
	}
	set := rt.sets[setIndex]

	// 验证不同种子的原始环原点互不覆盖。
	s1 := rt.ringStateFor(1234, setIndex, set)
	s2 := rt.ringStateFor(4321, setIndex, set)
	if reflect.DeepEqual(s1.rawOrigins, s2.rawOrigins) {
		t.Fatal("不同种子返回了相同的环原点列表")
	}

	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}

	// 出生点附近（0,0）不应命中任何第一环要塞（第一环半径约 128 区块）。
	if near := rt.ringOriginsNear(4321, setIndex, set, biomes, 0, 0, 24); len(near) != 0 {
		t.Fatalf("出生点附近意外命中要塞：%v", near)
	}

	// 在第一个原始环原点处查询：只解析局部候选原点，并与直接解析该原点结果一致。
	firstRaw := s2.rawOrigins[0]
	near := rt.ringOriginsNear(4321, setIndex, set, biomes, firstRaw[0], firstRaw[1], 24)
	if len(near) == 0 {
		t.Fatalf("第一环原点 %v 半径 24 内未命中任何要塞", firstRaw)
	}
	resolvedFirst := rt.resolveRingOrigin(s2, 0, biomes, set)
	found := false
	for _, o := range near {
		if o == resolvedFirst {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ringOriginsNear=%v 未包含已解析的第一环原点 %v", near, resolvedFirst)
	}
}

// TestBiomeTreeQueryWithHintMatchesBruteForce 验证带 lastLeaf 提示与全局下界
// 剪枝的 6D R-树在纵向列扫描（含 depth<=0 与 depth>=11000）上与线性扫描逐项一致。
func TestBiomeTreeQueryWithHintMatchesBruteForce(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	source, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	nodes := source.climateNodes()
	hint := -1
	for qx := -4; qx < 4; qx++ {
		for qz := -4; qz < 4; qz++ {
			for qy := -16; qy <= 79; qy += 3 {
				target := source.sample(nodes, qx, qy, qz)
				got := source.tree.queryWithHint(&target, hint)
				hint = got

				want := 0
				wantDist := int64(math.MaxInt64)
				for i := range source.points {
					if d := source.points[i].distance(&target); d < wantDist {
						want, wantDist = i, d
					}
				}
				if got != want {
					t.Fatalf("quart(%d,%d,%d) target=%v: got=%d (%s) want=%d (%s)",
						qx, qy, qz, target.values, got, source.points[got].biome, want, source.points[want].biome)
				}
			}
		}
	}
}

// TestFastDensityCellFillMatchesPointwise 验证按单元格批量插值 + 延迟条件网格
// 生成的基础地形与逐方块求值路径逐方块一致（覆盖主世界、下界与末地）。
func TestFastDensityCellFillMatchesPointwise(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, dim := range []string{"minecraft:overworld", "minecraft:nether", "minecraft:end"} {
		t.Run(dim, func(t *testing.T) {
			fastRouter, err := NewRouter(data, dim, 4321)
			if err != nil {
				t.Fatal(err)
			}
			if fastRouter.fastDensity.kind == fastDensityNone {
				t.Fatalf("%s 未识别出 fastDensityPlan", dim)
			}
			slowRouter, err := NewRouter(data, dim, 4321)
			if err != nil {
				t.Fatal(err)
			}
			slowRouter.fastDensity = fastDensityPlan{}

			fastChunk, _, err := fastRouter.generateBaseChunk(2, -1)
			if err != nil {
				t.Fatal(err)
			}
			defer fastChunk.Release()
			slowChunk, _, err := slowRouter.generateBaseChunk(2, -1)
			if err != nil {
				t.Fatal(err)
			}
			defer slowChunk.Release()

			mismatch := 0
			for i := range fastChunk.blocks {
				if fastChunk.blocks[i] != slowChunk.blocks[i] {
					mismatch++
				}
			}
			if mismatch != 0 {
				t.Fatalf("%s 快速单元格路径与逐点路径存在 %d 个方块差异", dim, mismatch)
			}
			if fastChunk.heights != slowChunk.heights {
				t.Fatalf("%s WORLD_SURFACE_WG 高度图不一致", dim)
			}
			if fastChunk.oceanHeights != slowChunk.oceanHeights {
				t.Fatalf("%s OCEAN_FLOOR_WG 高度图不一致", dim)
			}
		})
	}
}

// TestBlockInternerConcurrentRoundTrip 验证并发驻留大量带属性方块状态时无竞态且可精确还原。
func TestBlockInternerConcurrentRoundTrip(t *testing.T) {
	states := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:deepslate", Properties: map[string]string{"axis": "y"}},
		{Name: "minecraft:grass_block", Properties: map[string]string{"snowy": "false"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "north", "half": "top", "shape": "straight", "waterlogged": "false"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "south", "half": "bottom", "shape": "inner_left", "waterlogged": "true"}},
		{Name: "minecraft:chest", Properties: map[string]string{"facing": "west", "type": "single", "waterlogged": "false"}},
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for iter := 0; iter < 500; iter++ {
				for _, st := range states {
					id := internBlock(st)
					got := SurfaceBlockByID(id)
					if !got.Equal(st) {
						t.Errorf("intern roundtrip mismatch: got %+v, want %+v", got, st)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

// 保留优化前从区块顶部逐格扫描的算法，校验缓存高度的读取边界。
func chunkHeightmapReference(chunk *GeneratedChunk, x, z int, kind string) int {
	if x < chunk.MinX || x >= chunk.MinX+16 || z < chunk.MinZ || z >= chunk.MinZ+16 {
		return chunk.MinY - 1
	}
	for y := chunk.MinY + chunk.Height - 1; y >= chunk.MinY; y-- {
		block := chunk.BlockAt(x, y, z)
		switch kind {
		case "OCEAN_FLOOR", "OCEAN_FLOOR_WG":
			if heightmapOceanFloorSolid(block) {
				return y
			}
		case "MOTION_BLOCKING":
			if heightmapOceanFloorSolid(block) || block.HasFluid() {
				return y
			}
		case "MOTION_BLOCKING_NO_LEAVES":
			if (heightmapOceanFloorSolid(block) || block.HasFluid()) && !isLeafBlock(block.Name) {
				return y
			}
		default:
			if !block.IsAir() {
				return y
			}
		}
	}
	return chunk.MinY - 1
}

func TestChunkHeightmapMatchesFullScan(t *testing.T) {
	check := func(chunk *GeneratedChunk) {
		t.Helper()
		for x := chunk.MinX - 1; x <= chunk.MinX+16; x++ {
			for z := chunk.MinZ - 1; z <= chunk.MinZ+16; z++ {
				for _, kind := range []string{"WORLD_SURFACE", "WORLD_SURFACE_WG", "OCEAN_FLOOR", "OCEAN_FLOOR_WG", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES", ""} {
					got := chunkHeightmap(chunk, x, z, kind)
					if want := chunkHeightmapReference(chunk, x, z, kind); got != want {
						t.Fatalf("(%d,%d) %s height=%d, want %d", x, z, kind, got, want)
					}
				}
			}
		}
	}
	chunk := NewGeneratedChunk(-2, 3, -64, 384)
	defer chunk.Release()
	check(chunk)
	for _, name := range []string{"minecraft:stone", "minecraft:water", "minecraft:lava", "minecraft:oak_leaves", "minecraft:short_grass", "minecraft:snow", "minecraft:cave_air", "minecraft:void_air"} {
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				for _, y := range []int{-64, 63, 319} {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: name})
				}
			}
		}
		check(chunk)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, dimension := range []string{"minecraft:overworld", "minecraft:nether", "minecraft:end"} {
		router, err := NewRouter(data, dimension, 4321)
		if err != nil {
			t.Fatal(err)
		}
		generated, err := router.GenerateChunk(-2, 3)
		if err != nil {
			t.Fatal(err)
		}
		check(generated)
		generated.Release()
	}
}

func BenchmarkChunkHeightmap(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:stone"})
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:water"})
		}
	}
	for _, kind := range []string{"WORLD_SURFACE_WG", "OCEAN_FLOOR_WG", "MOTION_BLOCKING_NO_LEAVES"} {
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for x := 0; x < 16; x++ {
					for z := 0; z < 16; z++ {
						if got := chunkHeightmap(chunk, x, z, kind); got < 63 || got > 64 {
							b.Fatal(got)
						}
					}
				}
			}
		})
	}
}
