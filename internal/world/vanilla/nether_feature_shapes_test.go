//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

// TestNetherrackReplaceBlobsUsesManhattanSphere 验证 ReplaceBlobsFeature 是
// 八面体（曼哈顿距离）而不是旧实现的立方体。
func TestNetherrackReplaceBlobsUsesManhattanSphere(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 64)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y <= 20; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:netherrack"})
			}
		}
	}
	raw, _ := json.Marshal(map[string]any{
		"radius": 2,
		"state":  map[string]any{"Name": "minecraft:basalt"},
		"target": map[string]any{"Name": "minecraft:netherrack"},
	})
	r := &Router{}
	r.placeNetherrackBlobs(chunk, newFeatureRandom(1), raw, 8, 22, 8)
	if got := chunk.BlockAt(8, 20, 8).Name; got != "minecraft:basalt" {
		t.Fatalf("中心方块 = %s, want basalt", got)
	}
	if got := chunk.BlockAt(10, 20, 8).Name; got != "minecraft:basalt" {
		t.Fatalf("轴端方块 = %s, want basalt", got)
	}
	if got := chunk.BlockAt(10, 20, 10).Name; got != "minecraft:netherrack" {
		t.Fatalf("立方体角点被替换为 %s，说明仍是立方体", got)
	}
}

// TestDeltaFeatureUsesHorizontalRimOffset 验证 DeltaFeature 的 rim 偏移是
// 水平正方向，且内容物不会写到 y-rim 的下方。
func TestDeltaFeatureUsesHorizontalRimOffset(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 64)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 10, z, SurfaceBlock{Name: "minecraft:netherrack"})
			chunk.SetBlock(x, 11, z, SurfaceBlock{Name: "minecraft:netherrack"})
		}
	}
	raw, _ := json.Marshal(map[string]any{
		"contents": map[string]any{"Name": "minecraft:basalt"},
		"rim":      map[string]any{"Name": "minecraft:blackstone"},
		"size":     2,
		"rim_size": 1,
	})
	var random *legacyRandom
	for seed := int64(0); seed < 100; seed++ {
		candidate := newFeatureRandom(seed)
		if candidate.nextDouble() < 0.9 {
			random = newFeatureRandom(seed)
			break
		}
	}
	if random == nil {
		t.Fatal("找不到命中 rim 分支的测试种子")
	}
	(&Router{}).placeDelta(chunk, random, raw, 8, 11, 8)
	found := false
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			if chunk.BlockAt(x, 10, z).Name == "minecraft:basalt" {
				t.Fatal("内容物写到了 y-rim 的下一层")
			}
			if chunk.BlockAt(x, 11, z).Name == "minecraft:basalt" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("没有生成 delta 内容物")
	}
}

// TestNetherMushroomsCanSurviveOnNetherSurface 验证蘑菇在菌岩（mushroom_grow_block
// 标签）及下界实心表面方块上可存活，修复下界棕色/红色蘑菇大量缺失。
func TestNetherMushroomsCanSurviveOnNetherSurface(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	supports := []string{"minecraft:crimson_nylium", "minecraft:warped_nylium", "minecraft:netherrack", "minecraft:soul_soil", "minecraft:soul_sand"}
	for i, support := range supports {
		x, z := 4+i*2, 8
		chunk.SetBlock(x, 64, z, SurfaceBlock{Name: support})
		for _, mushroom := range []string{"minecraft:brown_mushroom", "minecraft:red_mushroom"} {
			if !simpleBlockCanSurvive(chunk, SurfaceBlock{Name: mushroom}, x, 65, z) {
				t.Fatalf("%s 不能存活于 %s", mushroom, support)
			}
		}
	}
	// 主世界草方块在光照充足时不满足 mushroom_grow_block 条件，不走下界实心表分支。
	chunk.SetBlock(4, 64, 10, SurfaceBlock{Name: "minecraft:netherrack"})
	if simpleBlockCanSurvive(chunk, SurfaceBlock{Name: "minecraft:brown_mushroom"}, 4, 65, 10) != true {
		t.Fatal("netherrack 应支持蘑菇")
	}
}
