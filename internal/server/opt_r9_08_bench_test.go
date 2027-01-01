//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
)

func BenchmarkOptR908_NormalizeStopwatchID(b *testing.B) {
	inputs := []string{
		"minecraft:race_timer",
		"race_timer",
		"Custom:Split_1",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := normalizeStopwatchID(inputs[i%len(inputs)]); !ok {
			b.Fatal("expected valid id")
		}
	}
}

func BenchmarkOptR908_NormalizeBossBarID(b *testing.B) {
	inputs := []string{
		"minecraft:boss_alpha",
		"boss_alpha",
		"Custom:Boss_2",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := normalizeBossBarID(inputs[i%len(inputs)]); got == "" {
			b.Fatal("expected non-empty id")
		}
	}
}

func BenchmarkOptR908_ParseWaypointHexColor(b *testing.B) {
	inputs := []string{"#FF55AA", "00ffaa", "123456"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := parseWaypointHexColor(inputs[i%len(inputs)]); !ok {
			b.Fatal("expected valid hex color")
		}
	}
}

func BenchmarkOptR908_ParseAttributeCommandName(b *testing.B) {
	inputs := []string{"minecraft:max_health", "movement_speed", "ARMOR_TOUGHNESS"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := parseAttributeCommandName(inputs[i%len(inputs)]); !ok {
			b.Fatal("expected valid attribute")
		}
	}
}

func BenchmarkOptR908_ParseAttributeModifierID(b *testing.B) {
	const raw = "11223344-5566-7788-99aa-bbccddeeff00"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseAttributeModifierID(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR908_ItemReplaceEntitySlot(b *testing.B) {
	inputs := []string{"hotbar.3", "inventory.12", "armor.head", "weapon.offhand", "15"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := itemReplaceEntitySlot(nil, inputs[i%len(inputs)]); !ok {
			b.Fatal("expected valid slot")
		}
	}
}

func BenchmarkOptR908_CommandItemLabel(b *testing.B) {
	stack := item.Stack{ItemID: 1, Count: 32}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := commandItemLabel(stack); got == "" {
			b.Fatal("expected non-empty label")
		}
	}
}

func BenchmarkOptR908_SpreadPlayersFarEnough(b *testing.B) {
	placed := make([]spreadPlayerPlacement, 32)
	for i := range placed {
		placed[i] = spreadPlayerPlacement{x: float64(i * 10), z: float64(i * 7)}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = spreadPlayersFarEnough(1000, 1000, placed, 16)
	}
}

func BenchmarkOptR908_ParseRandomRange(b *testing.B) {
	inputs := []string{"1..100", "-50..50", "0..1000000"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, ok := parseRandomRange(inputs[i%len(inputs)]); !ok {
			b.Fatal("expected valid range")
		}
	}
}

func BenchmarkOptR908_ParseBossBarColorOverlay(b *testing.B) {
	colors := []string{"pink", "blue", "red", "GREEN", "yellow", "purple", "white"}
	overlays := []string{"progress", "notched_6", "notched_10", "NOTCHED_12", "notched_20"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := parseBossBarColor(colors[i%len(colors)]); !ok {
			b.Fatal("expected valid color")
		}
		if _, ok := parseBossBarOverlay(overlays[i%len(overlays)]); !ok {
			b.Fatal("expected valid overlay")
		}
	}
}
