//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

// assertSameBaseBlocks 逐方块比较两个基础地形区块（含高度图与属性）。
func assertSameBaseBlocks(t *testing.T, want, got *GeneratedChunk) {
	t.Helper()
	if got.MinX != want.MinX || got.MinZ != want.MinZ || got.MinY != want.MinY || got.Height != want.Height {
		t.Fatalf("区块范围不同：%+v vs %+v", got, want)
	}
	for x := want.MinX; x < want.MinX+16; x++ {
		for z := want.MinZ; z < want.MinZ+16; z++ {
			if a, b := want.HeightAt(x, z), got.HeightAt(x, z); a != b {
				t.Fatalf("(%d,%d) 高度不同：%d != %d", x, z, b, a)
			}
			if a, b := want.OceanFloorHeight(x, z), got.OceanFloorHeight(x, z); a != b {
				t.Fatalf("(%d,%d) 海底高度不同：%d != %d", x, z, b, a)
			}
			for y := want.MinY; y < want.MinY+want.Height; y++ {
				a, b := want.BlockAt(x, y, z), got.BlockAt(x, y, z)
				if a.Name != b.Name || len(a.Properties) != len(b.Properties) {
					t.Fatalf("(%d,%d,%d) 方块不同：%v != %v", x, y, z, b, a)
				}
				for key, value := range a.Properties {
					if b.Properties[key] != value {
						t.Fatalf("(%d,%d,%d) 属性不同：%v != %v", x, y, z, b, a)
					}
				}
			}
		}
	}
}

// TestMaterializeCachedBaseMatchesColdGeneration 校验基础地形快照展开后与
// 重新生成的结果逐方块一致：中心区块复用邻域地物留下的快照依赖这一点。
func TestMaterializeCachedBaseMatchesColdGeneration(t *testing.T) {
	for _, pos := range []chunkCoord{{x: 3, z: 12}, {x: -3, z: 7}} {
		router := mustRouter(t, 4321)
		key := pos
		snapshot := router.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := router.generateBaseChunk(key.x, key.z)
			if err != nil {
				t.Fatalf("生成基础地形失败：%v", err)
			}
			return generated
		})
		if snapshot == nil {
			t.Fatalf("(%d,%d) 基础地形快照为空", pos.x, pos.z)
		}
		if !snapshot.plain {
			t.Fatalf("(%d,%d) 新生成的基础地形快照不是 plain", pos.x, pos.z)
		}
		reused := router.materializeCachedBase(pos.x, pos.z)
		if reused == nil {
			t.Fatalf("(%d,%d) 没有复用已有基础地形快照", pos.x, pos.z)
		}
		want, _, err := mustRouter(t, 4321).generateBaseChunk(pos.x, pos.z)
		if err != nil {
			t.Fatalf("冷生成基础地形失败：%v", err)
		}
		assertSameBaseBlocks(t, want, reused)
	}
}

// TestMaterializeCachedBaseSkipsBeardedSnapshot 校验叠加过 Beardifier 的
// 基础地形不会被当成冷生成结果复用：它只对生成它的区块有效。
func TestMaterializeCachedBaseSkipsBeardedSnapshot(t *testing.T) {
	router := mustRouter(t, 4321)
	key := chunkCoord{x: 5, z: -2}
	bearded, _, err := router.generateBaseChunkWithBeard(key.x, key.z, &Beardifier{})
	if err != nil {
		t.Fatalf("生成带 Beardifier 的基础地形失败：%v", err)
	}
	if !bearded.bearded {
		t.Fatal("Beardifier 地形没有标记 bearded")
	}
	router.baseChunkCache.put(key, bearded)
	if snapshot := router.baseChunkCache.getPlainCompact(key); snapshot != nil {
		t.Fatal("带 Beardifier 的快照被当成了 plain 快照")
	}
	if chunk := router.materializeCachedBase(key.x, key.z); chunk != nil {
		t.Fatal("带 Beardifier 的快照被复用为中心基础地形")
	}
}

// TestGenerateChunkWithWarmBaseMatchesCold 校验中心区块复用邻域基础地形快照
// 后的完整区块（地形 + 地物 + 结构）与冷生成完全一致。
func TestGenerateChunkWithWarmBaseMatchesCold(t *testing.T) {
	positions := []chunkCoord{{x: 3, z: 12}, {x: 4, z: 12}, {x: -3, z: 7}}
	for _, pos := range positions {
		cold := mustRouter(t, 4321)
		want, err := cold.GenerateChunk(pos.x, pos.z)
		if err != nil {
			t.Fatalf("冷生成失败：%v", err)
		}
		warm := mustRouter(t, 4321)
		key := pos
		warmSnapshot := warm.baseChunkCache.getOrGenerateCompact(key, func() *GeneratedChunk {
			generated, _, err := warm.generateBaseChunk(key.x, key.z)
			if err != nil {
				t.Fatalf("生成基础地形失败：%v", err)
			}
			return generated
		})
		if warmSnapshot == nil || !warmSnapshot.plain {
			t.Fatalf("(%d,%d) 预热的基础地形快照不可复用", pos.x, pos.z)
		}
		got, err := warm.GenerateChunk(pos.x, pos.z)
		if err != nil {
			t.Fatalf("复用快照生成失败：%v", err)
		}
		assertSameBaseBlocks(t, want, got)
	}
}

// TestAncientCityNoFloatingBeardOres 校验古城 beard_box 镂空洞腔内不会因邻域
// 缓存缺少 Beardifier 而被邻区地物写入浮空矿石、凝灰岩或砂砾。
func TestAncientCityNoFloatingBeardOres(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk, err := router.GenerateChunk(107, 86)
	if err != nil {
		t.Fatalf("生成古城区块 (107,86) 失败：%v", err)
	}
	base, _, err := router.generateBaseChunk(107, 86)
	if err != nil {
		t.Fatalf("生成古城基础地形 (107,86) 失败：%v", err)
	}
	if !base.bearded {
		t.Fatal("古城基础地形 (107,86) 未应用 Beardifier")
	}
	for y := -55; y <= -20; y++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				if base.BlockAt(x, y, z).Name != "minecraft:air" {
					continue
				}
				got := chunk.BlockAt(x, y, z).Name
				switch got {
				case "minecraft:tuff", "minecraft:gravel",
					"minecraft:deepslate_diamond_ore", "minecraft:deepslate_redstone_ore",
					"minecraft:deepslate_lapis_ore", "minecraft:deepslate_gold_ore",
					"minecraft:deepslate_iron_ore", "minecraft:deepslate_copper_ore",
					"minecraft:deepslate_coal_ore", "minecraft:deepslate_emerald_ore":
					t.Fatalf("古城 beard_box 空气 (%d,%d,%d) 出现浮空矿物/凝灰岩：%s", x, y, z, got)
				}
			}
		}
	}
}
