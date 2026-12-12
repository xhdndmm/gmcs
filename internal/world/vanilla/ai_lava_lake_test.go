//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

func aiLavaLakeTestConfig(t *testing.T) (*Router, lakeConfiguration) {
	t.Helper()
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	placed := router.features.placed["minecraft:lake_lava_surface"]
	if !placed.supported || placed.lake == nil {
		t.Fatal("lake_lava_surface 未被解析为 lake")
	}
	return router, *placed.lake
}

// aiLavaLakeFill 填充闭合的测试地形；调用方负责保证流体层四周有实心外壳。
func aiLavaLakeFill(chunk *GeneratedChunk, from, to int, block SurfaceBlock) {
	for y := from; y <= to; y++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				chunk.SetBlock(x, y, z, block)
			}
		}
	}
}

func aiLavaLakePlace(t *testing.T, router *Router, configuration lakeConfiguration, chunk *GeneratedChunk, seed int64, x, y, z int) {
	t.Helper()
	random := newWorldgenRandom()
	random.setSeed(seed)
	router.placeLake(chunk, random.legacyRandom, configuration, x, y, z)
}

func aiLavaLakeCountLava(chunk *GeneratedChunk) (count, highest int) {
	highest = chunk.MinY - 1
	chunk.ForEachBlock(func(_, y, _ int, block SurfaceBlock) {
		if !block.IsLava() {
			return
		}
		count++
		if y > highest {
			highest = y
		}
	})
	return count, highest
}

// aiLavaLakeAssertSupported 逐列下探到最低岩浆层，要求其下方是实心方块；
// 这正是不变量测试“lava 柱下方不能是 air/fluid”的直接形式。
func aiLavaLakeAssertSupported(t *testing.T, chunk *GeneratedChunk) {
	t.Helper()
	chunk.ForEachBlock(func(x, y, z int, block SurfaceBlock) {
		if !block.IsLava() {
			return
		}
		lowest := y
		for chunk.BlockAt(x, lowest-1, z).IsLava() {
			lowest--
		}
		below := chunk.BlockAt(x, lowest-1, z)
		if !isSolidBlock(below) {
			t.Fatalf("岩浆 (%d,%d,%d) 的柱底 %d 下方是 %q，不是实心方块", x, y, z, lowest, below.Name)
		}
	})
}

// 无支撑的空中候选：同一 seed 在合法地形下会生成岩浆（见下方测试），
// 因此这里 shape 非空；修复前 y+=4 会把岩浆写进空气，修复后必须整湖放弃。
func TestAiLavaLakeRejectsFloatingCandidate(t *testing.T) {
	router, configuration := aiLavaLakeTestConfig(t)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	aiLavaLakePlace(t, router, configuration, chunk, 1, 0, 32, 0)
	if lava, _ := aiLavaLakeCountLava(chunk); lava != 0 {
		t.Fatalf("无支撑的空中候选仍生成了 %d 格岩浆", lava)
	}
}

// 合法地下湖：流体层嵌在实心地形里，应保留岩浆且柱底有实心支撑。
func TestAiLavaLakePlacesSupportedUndergroundLake(t *testing.T) {
	router, configuration := aiLavaLakeTestConfig(t)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	aiLavaLakeFill(chunk, 20, 40, SurfaceBlock{Name: "minecraft:stone"})
	aiLavaLakePlace(t, router, configuration, chunk, 1, 0, 32, 0)

	lava, highest := aiLavaLakeCountLava(chunk)
	if lava == 0 {
		t.Fatal("合法地下位置没有生成岩浆")
	}
	// 原版 LakeFeature 先 below(4)：流体相对 origin 只占 y=1..3，最高
	// 不会达到 placement 原点。旧实现 y+=4 会把岩浆抬到原点以上。
	if highest >= 32 {
		t.Fatalf("地下湖的最高岩浆 y=%d 达到/超过 placement 原点 y=32", highest)
	}
	aiLavaLakeAssertSupported(t, chunk)
}

// 地表湖：placement 的 heightmap 会给出生表高度 +1（这里地表 y=40），
// LakeFeature 再 below(4)。流体必须留在地表及以下，且柱底仍有实心支撑。
func TestAiLavaLakeSurfaceLakeStaysAtOrBelowSurface(t *testing.T) {
	router, configuration := aiLavaLakeTestConfig(t)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	aiLavaLakeFill(chunk, 20, 40, SurfaceBlock{Name: "minecraft:stone"})
	aiLavaLakePlace(t, router, configuration, chunk, 1, 0, 41, 0)

	lava, highest := aiLavaLakeCountLava(chunk)
	if lava == 0 {
		t.Fatal("合法地表位置没有生成岩浆")
	}
	if highest > 40 {
		t.Fatalf("地表湖的最高岩浆 y=%d 高于地表 y=40", highest)
	}
	aiLavaLakeAssertSupported(t, chunk)
}

// 只有一层薄地表、下方为空：候选看起来在地表，但流体柱底没有支撑，
// 必须整湖放弃，不能留下悬空岩浆。
func TestAiLavaLakeRejectsSurfaceCandidateWithoutSupport(t *testing.T) {
	router, configuration := aiLavaLakeTestConfig(t)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	aiLavaLakeFill(chunk, 40, 40, SurfaceBlock{Name: "minecraft:stone"})
	aiLavaLakePlace(t, router, configuration, chunk, 1, 0, 41, 0)
	if lava, _ := aiLavaLakeCountLava(chunk); lava != 0 {
		t.Fatalf("无支撑的薄地表候选仍生成了 %d 格岩浆", lava)
	}
}
