package item

import (
	"testing"

	"gmcs/internal/protocol"
)

func BenchmarkWithBaseColor(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithBaseColor(int32(i & 15))
	}
}

func BenchmarkWithDyedColor(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithDyedColor(0x336699)
	}
}

func BenchmarkWithMapID(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithMapID(42)
	}
}

func BenchmarkWithFireworkExplosion(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	exp := FireworkExplosion{
		Shape:      1,
		Colors:     []int32{0xFF0000, 0x00FF00, 0x0000FF},
		FadeColors: []int32{0xFFFFFF},
		Trail:      true,
		Twinkle:    false,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithFireworkExplosion(exp)
	}
}

func BenchmarkBookPageCountWritable(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}.WithWritableBookPages([]string{"page 1", "page 2", "page 3", "page 4"})
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if n, ok := base.BookPageCount(); !ok || n != 4 {
			b.Fatalf("unexpected %d %v", n, ok)
		}
	}
}

func BenchmarkWithRawComponentsMultiple(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}.WithDyedColor(0x112233)
	entries := []RawComponent{
		{ID: ComponentMapID, Data: protocol.AppendVarInt(nil, 7)},
		{ID: ComponentBaseColor, Data: protocol.AppendVarInt(nil, 5)},
		{ID: ComponentOminousBottleAmplifier, Data: protocol.AppendVarInt(nil, 2)},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithRawComponents(entries)
	}
}

func BenchmarkNormalizeTypedComponentsNoOp(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}.WithDyedColor(0x112233).WithMapID(12).WithBaseColor(3)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.normalizeTypedComponents()
	}
}

func BenchmarkWithContainerContents(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	slots := []Stack{
		{ItemID: 2, Count: 64},
		{},
		{ItemID: 3, Count: 16, Damage: 5},
		{ItemID: 4, Count: 1},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithContainerContents(slots)
	}
}
