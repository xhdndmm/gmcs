//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strings"
	"testing"
)

func TestPlaceTemplateWithProcessorsAppliesProcessorList(t *testing.T) {
	placement, err := NewPlacement("minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	tmpl := "minecraft:village/plains/houses/plains_small_house_1"
	base, err := placement.PlaceTemplate(tmpl, 4, 64, 4, "none", "none", true, false, chunk, 7)
	if err != nil {
		t.Fatal(err)
	}
	processed, err := placement.PlaceTemplateWithProcessors(tmpl, 4, 64, 4, "none", "none", "minecraft:mossify_10_percent", true, false, chunk, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(base.Changes) == 0 || len(processed.Changes) == 0 {
		t.Fatal("processor placement returned no blocks")
	}
	if _, err := placement.PlaceTemplateWithProcessors(tmpl, 4, 64, 4, "none", "none", "minecraft:no_such_processor", true, false, chunk, 7); err == nil || !strings.Contains(err.Error(), "未知处理器列表") {
		t.Fatalf("unknown processor error = %v", err)
	}
}

func TestTemplateEntityNBTStringRetainsFullNBT(t *testing.T) {
	raw := nbtCompound{
		"id":         "minecraft:villager",
		"pos":        []any{int32(1), int32(2), int32(3)},
		"CustomName": `Bob`,
		"NoAI":       int8(1),
		"Xp":         int32(42),
		"Motion":     []any{float64(0.1), float64(0.2), float64(0.3)},
		"Nested":     nbtCompound{"Value": int16(7)},
	}
	got := templateEntityNBTString(raw)
	for _, want := range []string{`CustomName:"Bob"`, "NoAI:1b", "Xp:42", "Nested:{Value:7s}", "Motion:[0.1d,0.2d,0.3d]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("NBT = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "pos:") || strings.Contains(got, "id:") {
		t.Fatalf("NBT should drop id/pos: %q", got)
	}
}
