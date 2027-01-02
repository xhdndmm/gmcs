//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"testing"

	"gmcs/internal/registry"
)

var r2101SinkStack Stack
var r2101SinkLayers []BannerLayer
var r2101SinkStacks []Stack

func BenchmarkR2101WithBannerLayers(b *testing.B) {
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	if len(names) == 0 {
		b.Skip("banner_pattern registry empty")
	}
	layers := []BannerLayer{
		{Pattern: names[0], Color: 1},
		{Pattern: names[0], Color: 4},
		{Pattern: names[0], Color: 14},
	}
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithBannerLayers(layers)
	}
}

func BenchmarkR2101BannerLayers(b *testing.B) {
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	if len(names) == 0 {
		b.Skip("banner_pattern registry empty")
	}
	stack := Stack{ItemID: 1, Count: 1}.WithBannerLayers([]BannerLayer{
		{Pattern: names[0], Color: 1},
		{Pattern: names[0], Color: 4},
		{Pattern: names[0], Color: 14},
	})
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		layers, ok := stack.BannerLayers()
		if !ok {
			b.Fatal("BannerLayers failed")
		}
		r2101SinkLayers = layers
	}
}

func BenchmarkR2101WithRawComponents(b *testing.B) {
	entries := []RawComponent{
		{ID: ComponentDyedColor, Data: []byte{0x00, 0xFF, 0x00, 0x00}},
		{ID: ComponentMapID, Data: []byte{7}},
		{ID: ComponentBaseColor, Data: []byte{3}},
		{ID: ComponentOminousBottleAmplifier, Data: []byte{2}},
	}
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithRawComponents(entries)
	}
}

func BenchmarkR2101WithContainerContents(b *testing.B) {
	slots := make([]Stack, 27)
	slots[0] = Stack{ItemID: 1, Count: 64}
	slots[5] = Stack{ItemID: 2, Count: 32, Damage: 3}
	slots[13] = Stack{ItemID: 3, Count: 16}
	slots[26] = Stack{ItemID: 4, Count: 1, CustomName: "Tool"}
	base := Stack{ItemID: 10, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithContainerContents(slots)
	}
}

func BenchmarkR2101WithWritableBookPages(b *testing.B) {
	pages := []string{
		"Page one text",
		"Page two text",
		"Page three text",
		"Page four text",
		"Page five text",
	}
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithWritableBookPages(pages)
	}
}

func BenchmarkR2101WithLodestoneTracker(b *testing.B) {
	tracker := LodestoneTracker{
		Target: LodestoneTarget{
			Dimension: "minecraft:overworld",
			X:         120,
			Y:         64,
			Z:         -340,
		},
		HasTarget: true,
		Tracked:   true,
	}
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithLodestoneTracker(tracker)
	}
}

func BenchmarkR2101WithSuspiciousStewEffects(b *testing.B) {
	effects := []StewEffect{
		{Effect: 1, Duration: 100},
		{Effect: 5, Duration: 200},
	}
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkStack = base.WithSuspiciousStewEffects(effects)
	}
}

func BenchmarkR2101ContainerContents(b *testing.B) {
	slots := make([]Stack, 27)
	slots[0] = Stack{ItemID: 1, Count: 64}
	slots[5] = Stack{ItemID: 2, Count: 32}.WithComponent(ComponentMapID, []byte{5}).WithComponent(ComponentBaseColor, []byte{2})
	slots[13] = Stack{ItemID: 3, Count: 16}.WithComponent(ComponentDyedColor, []byte{0, 1, 2, 3}).WithComponent(ComponentMapPostProcessing, []byte{1})
	stack := Stack{ItemID: 10, Count: 1}.WithContainerContents(slots)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		got, ok := stack.ContainerContents()
		if !ok {
			b.Fatal("ContainerContents failed")
		}
		r2101SinkStacks = got
	}
}
