//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestTemplateAirDoesNotReplaceExistingTerrain 回归村庄街道模板：
// 模板中没有实际方块的空位不能把已生成的地形改写为空气，否则街道覆盖层
// 会把石/泥土挖出大片空洞。
func TestTemplateAirDoesNotReplaceExistingTerrain(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(0, 0, 0, SurfaceBlock{Name: "minecraft:stone"})
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:air"}},
		Blocks: []templateBlock{{
			Pos:   [3]int{0, 0, 0},
			State: 0,
		}},
	}
	placeTemplate(chunk, template, 0, 0, 0, rotateNone, false, nil)
	if got := chunk.BlockAt(0, 0, 0).Name; got != "minecraft:stone" {
		t.Fatalf("template air replaced terrain with %s, want stone", got)
	}
}

func TestParseStructureTemplateNBT(t *testing.T) {
	for _, path := range []string{"testdata/terminator.nbt", "testdata/gold.nbt"} {
		raw := mustReadTestdata(t, path)
		template, err := parseStructureTemplate(raw)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if template.Size[0] <= 0 || template.Size[1] <= 0 || template.Size[2] <= 0 {
			t.Fatalf("%s: 非法模板尺寸 %v", path, template.Size)
		}
		if len(template.Palette) == 0 || len(template.Blocks) == 0 {
			t.Fatalf("%s: 模板没有 palette/blocks", path)
		}
		for _, block := range template.Blocks {
			if block.State < 0 || block.State >= len(template.Palette) {
				t.Fatalf("%s: 方块 palette 索引 %d 越界", path, block.State)
			}
		}
	}
}

func TestParseTemplatePool(t *testing.T) {
	pool, err := parseTemplatePool(mustReadTestdata(t, "testdata/terminators_pool.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pool.Elements) != 4 {
		t.Fatalf("element 数 = %d, want 4", len(pool.Elements))
	}
	for _, element := range pool.Elements {
		if element.Element.Type != "minecraft:legacy_single_pool_element" {
			t.Fatalf("element type = %q", element.Element.Type)
		}
		if element.Element.Location == "" {
			t.Fatal("element 缺少 location")
		}
	}
}
