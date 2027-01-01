//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func r1203MakeEnchantSource() *enchantSource {
	const count = 40
	enchants := make([]parsedEnchantment, count)
	enchIndex := make(map[string]int32, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("minecraft:ench_%02d", i)
		enchIndex[name] = int32(i)
		excl := ""
		if i%3 == 0 {
			excl = "#minecraft:exclusive_group"
		}
		enchants[i] = parsedEnchantment{
			name:         name,
			maxLevel:     int32(i%5 + 1),
			weight:       int32(i%10 + 1),
			anvilCost:    int32(i%4 + 1),
			minCosts:     []int32{1, 10, 20, 30, 40}[:i%5+1],
			maxCosts:     []int32{15, 25, 35, 45, 55}[:i%5+1],
			supported:    []string{"#minecraft:sword_like", "minecraft:item_000"},
			primaryItems: []string{"minecraft:item_000"},
			exclusiveSet: excl,
		}
	}
	itemIDs := make(map[string]int32, 60)
	for i := 0; i < 60; i++ {
		itemIDs[fmt.Sprintf("minecraft:item_%03d", i)] = int32(i)
	}
	return &enchantSource{
		enchants:  enchants,
		enchIndex: enchIndex,
		enchTags: map[string][]int32{
			"minecraft:exclusive_group":     {9, 3, 6, 1, 0, 12, 15},
			"minecraft:in_enchanting_table": {0, 1, 2, 3, 4, 5},
		},
		blockTags: map[string][]int32{
			"minecraft:enchantment_power_provider":    {5, 2, 8, 1},
			"minecraft:enchantment_power_transmitter": {10, 3, 7, 1, 4, 9, 2, 6, 8, 0},
		},
		itemIDs: itemIDs,
		itemTags: map[string][]int32{
			"minecraft:sword_like": {12, 4, 8, 1, 3, 7, 11},
		},
	}
}

func r1203MakePropStateBlocks() map[string]blockShapeData {
	blocks := r1009MakeShapeBlocks()
	var nextID uint16 = 40000
	for _, name := range propStateBlocks {
		if _, ok := blocks[name]; ok {
			continue
		}
		blocks[name] = blockShapeData{
			defType: "minecraft:block",
			states: []stateShapeData{
				{id: nextID, props: map[string]string{"facing": "north", "powered": "false", "waterlogged": "false"}},
				{id: nextID + 1, props: map[string]string{"facing": "south", "powered": "true", "waterlogged": "true"}},
			},
		}
		nextID += 2
	}
	return blocks
}

func TestOptR1203_GenRegistriesGolden(t *testing.T) {
	dir := os.Getenv("R1203_GOLDEN_DIR")
	mode := os.Getenv("R1203_GOLDEN_MODE")
	if dir == "" || mode == "" {
		t.Skip("set R1203_GOLDEN_DIR and R1203_GOLDEN_MODE")
	}
	tmp := t.TempDir()
	blocks := r1203MakePropStateBlocks()
	src := r1203MakeEnchantSource()
	if err := writeBlockPropertyStates(tmp, "1.21.11", blocks); err != nil {
		t.Fatal(err)
	}
	if err := writeBlockStateNames(tmp, "1.21.11", blocks); err != nil {
		t.Fatal(err)
	}
	if err := writeWaterloggedStates(tmp, "1.21.11", blocks); err != nil {
		t.Fatal(err)
	}
	if err := writeEnchants(tmp, "1.21.11", src); err != nil {
		t.Fatal(err)
	}
	if err := writePlacementStates(tmp, "1.21.11", r1009MakeShapeBlocks()); err != nil {
		t.Fatal(err)
	}
	files := []string{
		"block_states_generated.go",
		"block_state_names_generated.go",
		"block_waterlogged_generated.go",
		"enchants_generated.go",
		"block_placement_generated.go",
	}
	if mode == "write" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(tmp, f))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for _, f := range files {
		want, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(tmp, f))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("output mismatch for %s: got %d bytes, want %d bytes", f, len(got), len(want))
		}
	}
}

func BenchmarkOptR1203_WriteBlockPropertyStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1203MakePropStateBlocks()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockPropertyStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1203_WriteBlockStateNames(b *testing.B) {
	dir := b.TempDir()
	blocks := r1203MakePropStateBlocks()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockStateNames(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1203_WriteWaterloggedStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1203MakePropStateBlocks()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeWaterloggedStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1203_WriteEnchants(b *testing.B) {
	dir := b.TempDir()
	src := r1203MakeEnchantSource()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeEnchants(dir, "1.21.11", src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1203_WritePlacementStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1009MakeShapeBlocks()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writePlacementStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}
