//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

type staticTemplateWorld map[[3]int]SurfaceBlock

func (w staticTemplateWorld) BlockAt(x, y, z int) SurfaceBlock {
	if block, ok := w[[3]int{x, y, z}]; ok {
		return block
	}
	return SurfaceBlock{Name: "minecraft:air"}
}

func TestStreetProcessorUsesLocationPredicate(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	template, err := data.ParsedTemplate("minecraft:village/plains/streets/crossroad_04")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	template = runtime.applyProcessorList(template, "minecraft:street_plains", newLegacyRandom(1))

	var pathPos [3]int
	found := false
	for _, block := range template.Blocks {
		if block.State >= 0 && block.State < len(template.Palette) &&
			template.Palette[block.State].Name == "minecraft:dirt_path" {
			pathPos = transformTemplatePos(block.Pos, template.Size, rotateNone, false)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("crossroad_04 has no dirt_path block")
	}

	dryChunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(dryChunk, template, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	if got := dryChunk.BlockAt(pathPos[0], pathPos[1], pathPos[2]).Name; got == "minecraft:oak_planks" {
		t.Fatal("street rule produced planks without the water location predicate")
	}

	wetWorld := staticTemplateWorld{
		pathPos: {Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
	}
	wetChunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplateWithWorld(wetChunk, wetWorld, template, 0, 0, 0, rotateNone, false, newLegacyRandom(2))
	if got := wetChunk.BlockAt(pathPos[0], pathPos[1], pathPos[2]).Name; got != "minecraft:oak_planks" {
		t.Fatalf("water location predicate produced %s, want minecraft:oak_planks", got)
	}
}

// TestBastionHighRampartPositionPredicate 验证 processor rule 的
// position_predicate 不再被忽略：high_rampart 的 axis_aligned_linear_pos
// 只按与结构锚点的距离概率移除方块，而不是把所有方块都变成空气。
func TestBastionHighRampartPositionPredicate(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	template, err := data.ParsedTemplate("minecraft:bastion/treasure/ramparts/top_wall")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	processed := runtime.applyProcessorList(template, "minecraft:high_rampart", newLegacyRandom(1))
	hasPositionRule := false
	for _, rule := range processed.rules {
		if rule.PositionType == "minecraft:axis_aligned_linear_pos" {
			hasPositionRule = true
			if rule.PositionAxis != "y" || rule.PositionMinDist != 0 || rule.PositionMaxDist != 100 ||
				rule.PositionMinChance != 0 || rule.PositionMaxChance != 0.05 {
				t.Fatalf("unexpected position predicate: %+v", rule)
			}
		}
	}
	if !hasPositionRule {
		t.Fatal("high_rampart 未解析 position_predicate")
	}
	rule := processorRule{
		PositionType:      "minecraft:axis_aligned_linear_pos",
		PositionAxis:      "y",
		PositionMinDist:   0,
		PositionMaxDist:   100,
		PositionMinChance: 0,
		PositionMaxChance: 1,
	}
	anchor := [3]int{0, 10, 0}
	if processorPositionPredicateMatches(rule, 0, 110, 0, anchor, newLegacyRandom(1)) != true {
		t.Fatal("maxDist 处机会为 1，应命中")
	}
	if processorPositionPredicateMatches(rule, 0, 10, 0, anchor, newLegacyRandom(1)) {
		t.Fatal("minDist 处机会为 0，不应命中")
	}
	// 同一锚点 y 轴距离 50 时机会 0.5，只应消耗一次随机且不总是命中。
	hit, miss := false, false
	for seed := int64(0); seed < 32; seed++ {
		if processorPositionPredicateMatches(rule, 0, 60, 0, anchor, newLegacyRandom(seed*7919+12345)) {
			hit = true
		} else {
			miss = true
		}
	}
	if !hit || !miss {
		t.Fatalf("50%% 概率应同时出现命中/未命中，hit=%v miss=%v", hit, miss)
	}
}
