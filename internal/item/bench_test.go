package item

import (
	"testing"

	"gmcs/internal/registry"
)

func BenchmarkAppendSlotSimple(b *testing.B) {
	s, err := FromName("minecraft:stone", 64)
	if err != nil {
		b.Fatal(err)
	}
	var dst [64]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.AppendSlot(dst[:0])
	}
}

func BenchmarkAppendSlotTypedComponents(b *testing.B) {
	s, err := FromName("minecraft:diamond_chestplate", 1)
	if err != nil {
		b.Fatal(err)
	}
	s.Damage = 15
	s.RepairCost = 3
	s.CustomName = "Knight Plate"
	s.Enchantments = []EnchantmentEntry{{ID: 1, Level: 4}, {ID: 10, Level: 3}}
	s.TrimPattern = "minecraft:bolt"
	s.TrimMaterial = "minecraft:gold"
	var dst [256]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.AppendSlot(dst[:0])
	}
}

func BenchmarkAppendSlotRawComponents(b *testing.B) {
	s, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		b.Fatal(err)
	}
	s = s.WithBaseColor(14)
	s = s.WithMapID(42)
	var dst [256]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.AppendSlot(dst[:0])
	}
}

func BenchmarkWithBaseColor(b *testing.B) {
	s, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithBaseColor(int32(i & 15))
	}
}

func BenchmarkWithDyedColor(b *testing.B) {
	s, err := FromName("minecraft:leather_chestplate", 1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithDyedColor(0x336699)
	}
}

func BenchmarkWithMapID(b *testing.B) {
	s, err := FromName("minecraft:filled_map", 1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithMapID(42)
	}
}

func BenchmarkWithBannerLayers(b *testing.B) {
	s, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		b.Fatal(err)
	}
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	if len(names) < 2 {
		b.Skip("banner_pattern registry not populated")
	}
	layers := []BannerLayer{
		{Pattern: names[0], Color: 1},
		{Pattern: names[1], Color: 14},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithBannerLayers(layers)
	}
}

func BenchmarkWithLodestoneTracker(b *testing.B) {
	s, err := FromName("minecraft:compass", 1)
	if err != nil {
		b.Fatal(err)
	}
	tracker := LodestoneTracker{
		Target:    LodestoneTarget{Dimension: "minecraft:overworld", X: 100, Y: 64, Z: -200},
		HasTarget: true,
		Tracked:   true,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithLodestoneTracker(tracker)
	}
}

func BenchmarkWithFireworkExplosion(b *testing.B) {
	s, err := FromName("minecraft:firework_star", 1)
	if err != nil {
		b.Fatal(err)
	}
	exp := FireworkExplosion{
		Shape:      1,
		Colors:     []int32{0xFF0000, 0x00FF00},
		FadeColors: []int32{0x0000FF},
		Trail:      true,
		Twinkle:    false,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithFireworkExplosion(exp)
	}
}

func BenchmarkWithRawComponents(b *testing.B) {
	s, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		b.Fatal(err)
	}
	raw := []RawComponent{
		{ID: ComponentBaseColor, Data: []byte{5}},
		{ID: ComponentMapID, Data: []byte{42}},
		{ID: ComponentOminousBottleAmplifier, Data: []byte{2}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.WithRawComponents(raw)
	}
}

func BenchmarkSameKindSimple(b *testing.B) {
	a, err := FromName("minecraft:stone", 32)
	if err != nil {
		b.Fatal(err)
	}
	c, _ := FromName("minecraft:stone", 16)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !a.SameKind(c) {
			b.Fatal("expected SameKind")
		}
	}
}
