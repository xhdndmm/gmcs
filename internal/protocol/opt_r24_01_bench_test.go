package protocol

import (
	"testing"
)

func buildR2401RecipeBookEntries(n int) []RecipeBookAddItem {
	entries := make([]RecipeBookAddItem, n)
	for i := range entries {
		switch i % 4 {
		case 0:
			entries[i] = RecipeBookAddItem{
				DisplayID:       int32(i),
				Category:        RecipeCategoryCraftingBuildingBlocks,
				Flags:           0,
				HasRequirements: true,
				Requirements:    [][]int32{{1, 2, 3}, {4, 5}},
				Display: RecipeDisplay{
					Type:            RecipeDisplayCraftingShaped,
					Width:           3,
					Height:          3,
					Ingredients:     [][]int32{{1, 2}, {3}, {}, {4, 5}, {6}, {}, {7}, {8}, {9}},
					ResultItem:      100 + int32(i%50),
					ResultCount:     4,
					CraftingStation: 58,
				},
			}
		case 1:
			entries[i] = RecipeBookAddItem{
				DisplayID:       int32(i),
				Category:        RecipeCategoryCraftingMisc,
				HasRequirements: true,
				Requirements:    [][]int32{{10}, {11, 12}},
				Display: RecipeDisplay{
					Type:            RecipeDisplayCraftingShapeless,
					Ingredients:     [][]int32{{10}, {11, 12}},
					ResultItem:      200 + int32(i%50),
					ResultCount:     1,
					CraftingStation: 0,
				},
			}
		case 2:
			entries[i] = RecipeBookAddItem{
				DisplayID:       int32(i),
				Category:        RecipeCategoryFurnaceFood,
				HasRequirements: false,
				Display: RecipeDisplay{
					Type:            RecipeDisplayFurnace,
					Ingredients:     [][]int32{{30, 31}},
					ResultItem:      300 + int32(i%50),
					ResultCount:     1,
					CraftingStation: 61,
					Duration:        200,
					Experience:      0.35,
				},
			}
		default:
			entries[i] = RecipeBookAddItem{
				DisplayID:       int32(i),
				Category:        RecipeCategorySmithing,
				HasRequirements: false,
				Display: RecipeDisplay{
					Type:            RecipeDisplaySmithing,
					Template:        []int32{40},
					Base:            []int32{41, 42},
					Addition:        []int32{43},
					ResultItem:      400 + int32(i%50),
					ResultCount:     1,
					CraftingStation: 150,
				},
			}
		}
	}
	return entries
}

func BenchmarkR2401EncodeRecipeBookAdd(b *testing.B) {
	entries := buildR2401RecipeBookEntries(200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := EncodeRecipeBookAdd(entries, true)
		if len(out) == 0 {
			b.Fatal("empty packet")
		}
	}
}

func BenchmarkR2401EncodeUpdateRecipes(b *testing.B) {
	props := []PropertySetEntry{
		{Name: "minecraft:smithing_base", Items: []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{Name: "minecraft:smithing_template", Items: []int32{20, 21, 22, 23, 24}},
		{Name: "minecraft:smithing_addition", Items: []int32{30, 31, 32, 33}},
		{Name: "minecraft:furnace_input", Items: []int32{40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51}},
		{Name: "minecraft:blast_furnace_input", Items: []int32{60, 61, 62, 63, 64}},
		{Name: "minecraft:smoker_input", Items: []int32{70, 71, 72, 73, 74}},
		{Name: "minecraft:campfire_input", Items: []int32{80, 81, 82, 83}},
	}
	stone := make([]StonecutterRecipeEntry, 64)
	for i := range stone {
		stone[i] = StonecutterRecipeEntry{
			Input:       []int32{int32(100 + i), int32(200 + i)},
			ResultItem:  int32(300 + i),
			ResultCount: int32(1 + i%4),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := EncodeUpdateRecipes(props, stone)
		if len(out) == 0 {
			b.Fatal("empty packet")
		}
	}
}

func BenchmarkR2401ChatLastSeenChecksum(b *testing.B) {
	entries := make([][]byte, 20)
	for i := range entries {
		sig := make([]byte, MaxChatSignatureLength)
		for j := range sig {
			sig[j] = byte((i*31 + j*17) ^ 0xA5)
		}
		entries[i] = sig
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		sink ^= ChatLastSeenChecksum(entries)
	}
	if sink == 0xFF && b.N == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2401EncodeContainerSetContent(b *testing.B) {
	slots := make([][]byte, 36)
	for i := range slots {
		if i%3 == 0 {
			slots[i] = []byte{0}
		} else {
			slots[i] = []byte{byte(1 + i%64), byte(0x80 | (i & 0x7f)), byte(1 + i/128), 0, 0}
		}
	}
	carried := []byte{0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := EncodeContainerSetContent(1, 42, slots, carried)
		if len(out) == 0 {
			b.Fatal("empty packet")
		}
	}
}
