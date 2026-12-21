//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestListPoolElementChildrenMaterializeAndPlace 验证 list_pool_element
// （原版 pillager_outpost/towers：watchtower + watchtower_overgrown）不再是
// 空模板：展开时保留每个子元素的模板/processor/projection，放置阶段按官方
// 顺序把全部子模板实际写入区块。
func TestStructureListPoolElementChildrenMaterializeAndPlace(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := runtime.pool("minecraft:pillager_outpost/towers")
	if err != nil || pool == nil || len(pool.Elements) == 0 {
		t.Fatalf("缺少 pillager_outpost/towers 模板池：%v", err)
	}
	element := pool.Elements[0].Element
	if !isListPoolElement(element) || len(element.Elements) != 2 {
		t.Fatalf("pillager_outpost/towers 首元素应为含两个子元素 list_pool_element：%+v", element)
	}
	parent := structurePiece{
		name: "minecraft:pillager_outpost/towers", element: element,
		position: [3]int{0, 100, 0}, origin: [3]int{0, 100, 0}, size: [3]int{16, 60, 16},
		projection: poolElementProjection(element),
	}
	random := newLegacyRandom(4321)
	parent.children = runtime.materializeListChildren(element, parent, random)
	if len(parent.children) != 2 {
		t.Fatalf("list_pool_element 展开 %d 个子片段，want 2", len(parent.children))
	}
	wantNames := []string{
		"minecraft:pillager_outpost/watchtower",
		"minecraft:pillager_outpost/watchtower_overgrown",
	}
	for i, child := range parent.children {
		if child.template == nil {
			t.Fatalf("子片段 %d 没有模板", i)
		}
		if child.templateName != wantNames[i] {
			t.Fatalf("子片段 %d 模板 = %q，want %q", i, child.templateName, wantNames[i])
		}
		if child.projection != "rigid" {
			t.Fatalf("子片段 %d projection = %q，want rigid", i, child.projection)
		}
		if child.templateName == "minecraft:pillager_outpost/watchtower_overgrown" && child.processors != "minecraft:outpost_rot" {
			t.Fatalf("overgrown 子片段 processor = %q，want minecraft:outpost_rot", child.processors)
		}
	}
	// 实际落到区块：模板原点可能因旋转为负，但 watchtower 的方块必须出现在
	// 区块内，且数量明显多于空模板（0）。
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	router.placeStructurePieces(chunk, []structurePiece{parent}, nil, newFeatureRandom(0), nil, true)
	placed := 0
	for x := 0; x < 16; x++ {
		for y := 100; y < 160; y++ {
			for z := 0; z < 16; z++ {
				if !chunk.BlockAt(x, y, z).IsAir() {
					placed++
				}
			}
		}
	}
	if placed < 100 {
		t.Fatalf("list_pool_element 放置后区块内仅 %d 个非空气方块，疑似子模板未写入", placed)
	}
}
