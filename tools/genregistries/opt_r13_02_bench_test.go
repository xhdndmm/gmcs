//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"fmt"
	"slices"
	"testing"
)

func r1302MakeTagResolver(preserveOrder bool) *tagResolver {
	index := make(map[string]int32, 200)
	for i := 0; i < 200; i++ {
		index[fmt.Sprintf("minecraft:entry_%03d", i)] = int32(i)
	}
	subValues := make([]rawValue, 0, 50)
	for i := 49; i >= 0; i-- {
		subValues = append(subValues, rawValue{id: fmt.Sprintf("minecraft:entry_%03d", i*2), required: true})
	}
	rootValues := make([]rawValue, 0, 120)
	rootValues = append(rootValues, rawValue{id: "#minecraft:sub_tag", required: true})
	for i := 199; i >= 80; i-- {
		rootValues = append(rootValues, rawValue{id: fmt.Sprintf("minecraft:entry_%03d", i), required: true})
	}
	// Include duplicates to exercise dedup path.
	for i := 0; i < 20; i++ {
		rootValues = append(rootValues, rawValue{id: fmt.Sprintf("minecraft:entry_%03d", i*2), required: true})
	}
	return &tagResolver{
		registryName: "minecraft:item",
		raw: map[string]rawTag{
			"minecraft:sub_tag":  {values: subValues},
			"minecraft:root_tag": {values: rootValues},
		},
		index:         index,
		memo:          make(map[string][]int32),
		visiting:      make(map[string]bool),
		preserveOrder: preserveOrder,
	}
}

func r1302MakeItemRefs() ([]string, map[string]int32, map[string][]int32) {
	itemIDs := make(map[string]int32, 200)
	refs := make([]string, 0, 64)
	for i := 0; i < 200; i++ {
		name := fmt.Sprintf("minecraft:item_%03d", i)
		itemIDs[name] = int32(i)
		if i%4 == 0 {
			refs = append(refs, name)
		}
	}
	tagEntries := make([]int32, 0, 40)
	for i := 39; i >= 0; i-- {
		tagEntries = append(tagEntries, int32(i*3))
	}
	refs = append(refs, "#minecraft:repair_group")
	itemTags := map[string][]int32{
		"minecraft:repair_group": tagEntries,
	}
	return refs, itemIDs, itemTags
}

func r1302MakeStringMap() map[string]int32 {
	m := make(map[string]int32, 256)
	for i := 0; i < 256; i++ {
		m[fmt.Sprintf("minecraft:block_%03d", i)] = int32(i)
	}
	return m
}

func TestOptR1302_TagResolverAndShapeKey(t *testing.T) {
	rOrder := r1302MakeTagResolver(true)
	gotOrder, err := rOrder.resolve("minecraft:root_tag")
	if err != nil {
		t.Fatal(err)
	}
	// First element must be entry_098 (49*2) from sub_tag, followed by descending even entries.
	if len(gotOrder) == 0 || gotOrder[0] != 98 {
		t.Fatalf("expected preserveOrder first element 98, got %v", gotOrder[:min(5, len(gotOrder))])
	}
	// Verify no duplicates.
	seen := make(map[int32]bool, len(gotOrder))
	for _, id := range gotOrder {
		if seen[id] {
			t.Fatalf("duplicate id %d in preserveOrder result", id)
		}
		seen[id] = true
	}

	rSorted := r1302MakeTagResolver(false)
	gotSorted, err := rSorted.resolve("minecraft:root_tag")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSorted(gotSorted) {
		t.Fatalf("expected sorted result, got unsorted")
	}
	if len(gotSorted) != len(gotOrder) {
		t.Fatalf("length mismatch: sorted=%d order=%d", len(gotSorted), len(gotOrder))
	}

	// Verify shapeKey formatting.
	gotKey := shapeKey([]shapeBox{{0, 6, 6, 16, 10, 10}, {4, 0, 4, 12, 24, 12}})
	wantKey := "0,6,6,16,10,10;4,0,4,12,24,12;"
	if gotKey != wantKey {
		t.Fatalf("shapeKey mismatch: got %q want %q", gotKey, wantKey)
	}
}

func BenchmarkOptR1302_ExpandItemRefs(b *testing.B) {
	refs, itemIDs, itemTags := r1302MakeItemRefs()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := expandItemRefs(refs, itemIDs, itemTags); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1302_SortedKeys(b *testing.B) {
	m := r1302MakeStringMap()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sortedKeys(m)
	}
}

func BenchmarkOptR1302_TagResolverPreserveOrder(b *testing.B) {
	base := r1302MakeTagResolver(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clear(base.memo)
		if _, err := base.resolve("minecraft:root_tag"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1302_TagResolverSorted(b *testing.B) {
	base := r1302MakeTagResolver(false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clear(base.memo)
		if _, err := base.resolve("minecraft:root_tag"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1302_WriteBlockShapes(b *testing.B) {
	dir := b.TempDir()
	blocks := r1009MakeShapeBlocks()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockShapes(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1302_ShapeKey(b *testing.B) {
	shape := []shapeBox{{0, 6, 6, 16, 10, 10}, {4, 0, 4, 12, 24, 12}, {6, 12, 6, 10, 16, 10}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = shapeKey(shape)
	}
}
