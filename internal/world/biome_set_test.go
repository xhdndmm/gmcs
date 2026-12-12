//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestSetBiomeArea 验证世界级群系写入按 4×4 单元裁剪并跨区块生效。
func TestSetBiomeArea(t *testing.T) {
	w, err := OpenDimension(t.TempDir(), FlatGenerator{}, DimensionOverworld)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	changed, err := w.SetBiomeArea(-1, -1, 1, 1, biomeDesert)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 4 {
		t.Fatalf("changed cells = %d, want 4", changed)
	}
	for _, pos := range [][2]int{{-1, -1}, {0, 0}, {1, 1}} {
		if got, ok := w.BiomeAt(pos[0], pos[1]); !ok || got != biomeDesert {
			t.Fatalf("BiomeAt(%d,%d) = %d,%v, want desert", pos[0], pos[1], got, ok)
		}
	}
	if got, ok := w.BiomeAt(4, 4); !ok || got != BiomePlains {
		t.Fatalf("BiomeAt(4,4) = %d,%v, want unchanged plains", got, ok)
	}
	if w.SetBiome(0, 0, biomeDesert) {
		t.Fatal("SetBiome should report false when the biome is unchanged")
	}
}
