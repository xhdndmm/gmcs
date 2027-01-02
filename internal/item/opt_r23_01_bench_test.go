package item

import (
	"testing"

	"gmcs/internal/protocol"
)

func BenchmarkR2301WithRawComponents(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1}
	entries := []RawComponent{
		{ID: ComponentDyedColor, Data: []byte{0x00, 0xFF, 0x80, 0x40}},
		{ID: ComponentMapID, Data: []byte{5}},
		{ID: ComponentMapPostProcessing, Data: []byte{1}},
		{ID: ComponentOminousBottleAmplifier, Data: []byte{2}},
		{ID: ComponentBaseColor, Data: []byte{3}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithRawComponents(entries)
	}
}

func BenchmarkR2301BookPageCountWritable(b *testing.B) {
	pages := []string{
		"Page 1 content here with some text",
		"Page 2 content here with some text",
		"Page 3 content here with some text",
		"Page 4 content here with some text",
		"Page 5 content here with some text",
	}
	s := Stack{ItemID: 1, Count: 1}.WithWritableBookPages(pages)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if n, ok := s.BookPageCount(); !ok || n != 5 {
			b.Fatalf("unexpected count=%d ok=%v", n, ok)
		}
	}
}

func BenchmarkR2301WithWrittenBookGeneration(b *testing.B) {
	payload := appendWrittenBookContent("My Title", "Steve", 0, []string{"Hello world", "Second page"}, false)
	s := Stack{ItemID: 1, Count: 1}.withOwnedComponent(ComponentWrittenBookContent, payload)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := s.WithWrittenBookGeneration(1); !ok {
			b.Fatal("expected ok")
		}
	}
}

func BenchmarkR2301RawComponentSafeLodestone(b *testing.B) {
	var payload []byte
	payload = append(payload, 1)
	payload = protocol.AppendString(payload, "minecraft:overworld")
	payload = appendPackedBlockPos(payload, 100, 64, -200)
	payload = append(payload, 1)
	entry := RawComponent{ID: ComponentLodestoneTracker, Data: payload}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !rawComponentSafe(entry) {
			b.Fatal("expected safe")
		}
	}
}

func BenchmarkR2301OminousBottleAmplifier(b *testing.B) {
	s := Stack{ItemID: 1, Count: 1}.WithOminousBottleAmplifier(3)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if v, ok := s.OminousBottleAmplifier(); !ok || v != 3 {
			b.Fatalf("unexpected %d %v", v, ok)
		}
	}
}

func BenchmarkR2301WithFireworks(b *testing.B) {
	s := Stack{ItemID: 1, Count: 1}
	rocket := FireworkRocket{
		Flight: 2,
		Explosions: []FireworkExplosion{
			{Shape: 1, Colors: []int32{0xFF0000, 0x00FF00}, FadeColors: []int32{0x0000FF}, Trail: true, Twinkle: true},
			{Shape: 2, Colors: []int32{0xFFFF00}, FadeColors: nil, Trail: false, Twinkle: true},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.WithFireworks(rocket)
	}
}
