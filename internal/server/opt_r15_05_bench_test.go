package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkR1505BlockTagContains(b *testing.B) {
	state := registry.BlockStateIDs["minecraft:stone"]
	b.ResetTimer()
	for b.Loop() {
		_ = registry.BlockTagContains("minecraft:mineable/pickaxe", state)
	}
}

func BenchmarkR1505BlockHardness(b *testing.B) {
	state := registry.BlockStateIDs["minecraft:stone"]
	b.ResetTimer()
	for b.Loop() {
		_, _ = registry.BlockHardness(state)
	}
}

func BenchmarkR1505ItemInTag(b *testing.B) {
	id, _ := registry.ItemID("minecraft:oak_planks")
	b.ResetTimer()
	for b.Loop() {
		_ = registry.ItemInTag("minecraft:planks", id)
	}
}

func BenchmarkR1505EnchantmentSupported(b *testing.B) {
	enchID, _ := registry.EnchantmentID("minecraft:efficiency")
	itemID, _ := registry.ItemID("minecraft:diamond_pickaxe")
	b.ResetTimer()
	for b.Loop() {
		_ = registry.EnchantmentSupported(enchID, itemID)
	}
}

func BenchmarkR1505EnchantmentCompatible(b *testing.B) {
	a, _ := registry.EnchantmentID("minecraft:silk_touch")
	c, _ := registry.EnchantmentID("minecraft:fortune")
	b.ResetTimer()
	for b.Loop() {
		_ = registry.EnchantmentCompatible(a, c)
	}
}

func BenchmarkR1505PotionColor(b *testing.B) {
	b.ResetTimer()
	for b.Loop() {
		_ = registry.PotionColor(registry.PotionSwiftness)
	}
}

func BenchmarkR1505CompostChance(b *testing.B) {
	id, _ := registry.ItemID("minecraft:wheat_seeds")
	b.ResetTimer()
	for b.Loop() {
		_ = registry.CompostChance(id)
	}
}

func BenchmarkR1505RecipeMaxCrafts(b *testing.B) {
	planksID, _ := registry.ItemID("minecraft:oak_planks")
	working := make([]item.Stack, 46)
	working[10] = item.Stack{ItemID: planksID, Count: 64}
	working[11] = item.Stack{ItemID: planksID, Count: 64}
	targets := [][]int32{{planksID}, nil, {planksID}, nil}
	b.ResetTimer()
	for b.Loop() {
		_ = recipeMaxCrafts(working, 10, 46, 4, targets)
	}
}

func BenchmarkR1505AppendTellrawValue(b *testing.B) {
	doc := map[string]any{
		"text":  "hello ",
		"color": "gold",
		"extra": []any{
			"world",
			map[string]any{"text": "!", "bold": true},
			[]any{"nested1", "nested2"},
		},
	}
	var dst []byte
	b.ResetTimer()
	for b.Loop() {
		var err error
		dst, err = appendTellrawValue(dst[:0], doc, true)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1505AppendJSONNBT(b *testing.B) {
	payload := map[string]any{
		"count": float64(42),
		"flag":  true,
		"items": []any{float64(1), float64(2), float64(3), float64(4)},
		"name":  "example",
	}
	var dst []byte
	b.ResetTimer()
	for b.Loop() {
		var err error
		dst, err = appendJSONNBT(dst[:0], payload)
		if err != nil {
			b.Fatal(err)
		}
	}
}
