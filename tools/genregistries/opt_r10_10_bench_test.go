//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func r1010MakeTestBlocks() map[string]blockShapeData {
	blocks := make(map[string]blockShapeData, len(propStateBlocks)+300)
	var nextID uint16
	facings := []string{"north", "south", "east", "west"}
	waterlogged := []string{"false", "true"}
	halves := []string{"top", "bottom"}

	for i, name := range propStateBlocks {
		var states []stateShapeData
		count := 4
		if strings.Contains(name, "stairs") {
			count = 16
		} else if i%3 == 0 {
			count = 8
		}
		for s := 0; s < count; s++ {
			props := map[string]string{
				"facing":      facings[s%len(facings)],
				"waterlogged": waterlogged[(s/4)%2],
				"half":        halves[(s/8)%2],
			}
			states = append(states, stateShapeData{id: nextID, props: props})
			nextID++
		}
		blocks[name] = blockShapeData{states: states}
	}

	for i := 0; i < 300; i++ {
		name := fmt.Sprintf("minecraft:extra_block_%03d", i)
		var states []stateShapeData
		hasWaterlogged := i%3 == 0
		count := 2
		if hasWaterlogged {
			count = 8
		}
		for s := 0; s < count; s++ {
			props := map[string]string{
				"facing": facings[s%len(facings)],
			}
			if hasWaterlogged {
				props["waterlogged"] = waterlogged[(s/4)%2]
			}
			states = append(states, stateShapeData{id: nextID, props: props})
			nextID++
		}
		blocks[name] = blockShapeData{states: states}
	}
	return blocks
}

func r1010MakeTestSnapshots(dir string, blocks map[string]blockShapeData) (motionPath, lightPath string, totalStates int) {
	for _, b := range blocks {
		totalStates += len(b.states)
	}
	var mb, lb strings.Builder
	mb.WriteString("# BlockMotion snapshot\n")
	lb.WriteString("# BlockLight snapshot\n")
	for id := 0; id < totalStates; id++ {
		motion := id & 1
		solid := (id >> 1) & 1
		mb.WriteString(strconv.Itoa(id))
		mb.WriteByte(' ')
		mb.WriteString(strconv.Itoa(motion))
		mb.WriteByte(' ')
		mb.WriteString(strconv.Itoa(solid))
		mb.WriteByte('\n')

		emission := id % 16
		block := (id * 3) % 16
		lb.WriteString(strconv.Itoa(id))
		lb.WriteByte(' ')
		lb.WriteString(strconv.Itoa(emission))
		lb.WriteByte(' ')
		lb.WriteString(strconv.Itoa(block))
		lb.WriteByte('\n')
	}
	motionPath = filepath.Join(dir, "motion.txt")
	lightPath = filepath.Join(dir, "light.txt")
	if err := os.WriteFile(motionPath, []byte(mb.String()), 0o644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(lightPath, []byte(lb.String()), 0o644); err != nil {
		panic(err)
	}
	return motionPath, lightPath, totalStates
}

func r1010MakeTestEnchants() *enchantSource {
	const numEnch = 40
	const numItems = 120
	itemIDs := make(map[string]int32, numItems)
	for i := 0; i < numItems; i++ {
		itemIDs[fmt.Sprintf("minecraft:item_%03d", i)] = int32(i + 1)
	}
	itemTags := map[string][]int32{
		"minecraft:enchantable/sword": {1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		"minecraft:enchantable/armor": {11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22},
		"minecraft:enchantable/tool":  {23, 24, 25, 26, 27, 28, 29, 30},
	}
	enchants := make([]parsedEnchantment, numEnch)
	enchIndex := make(map[string]int32, numEnch)
	allEnchIDs := make([]int32, numEnch)
	for i := 0; i < numEnch; i++ {
		name := fmt.Sprintf("minecraft:ench_%02d", i)
		enchIndex[name] = int32(i)
		allEnchIDs[i] = int32(i)
		maxLvl := int32((i % 5) + 1)
		minCosts := make([]int32, maxLvl)
		maxCosts := make([]int32, maxLvl)
		for l := int32(0); l < maxLvl; l++ {
			minCosts[l] = 1 + l*10
			maxCosts[l] = 15 + l*10
		}
		var primary []string
		if i%2 == 0 {
			primary = []string{"#minecraft:enchantable/sword"}
		}
		var excl string
		if i%3 == 0 {
			excl = "#minecraft:exclusive_set/damage"
		} else if i%3 == 1 {
			excl = fmt.Sprintf("minecraft:ench_%02d", (i+1)%numEnch)
		}
		enchants[i] = parsedEnchantment{
			name:         name,
			maxLevel:     maxLvl,
			weight:       int32((i % 10) + 1),
			anvilCost:    int32((i % 4) + 1),
			minCosts:     minCosts,
			maxCosts:     maxCosts,
			supported:    []string{"#minecraft:enchantable/sword", "#minecraft:enchantable/tool", "minecraft:item_050"},
			primaryItems: primary,
			exclusiveSet: excl,
		}
	}
	return &enchantSource{
		enchants:  enchants,
		enchIndex: enchIndex,
		enchTags: map[string][]int32{
			"minecraft:in_enchanting_table":  allEnchIDs,
			"minecraft:exclusive_set/damage": {0, 3, 6, 9, 12},
		},
		blockTags: map[string][]int32{
			"minecraft:enchantment_power_provider":    {47, 100},
			"minecraft:enchantment_power_transmitter": {0, 1, 2, 3, 4, 5, 10, 20, 30},
		},
		itemIDs:  itemIDs,
		itemTags: itemTags,
	}
}

func r1010MakeTestRecipes() ([]parsedRecipe, map[string]int32, map[string][]int32, map[string]int32) {
	itemIDs := make(map[string]int32, 200)
	for i := 0; i < 200; i++ {
		itemIDs[fmt.Sprintf("minecraft:item_%03d", i)] = int32(i + 1)
	}
	itemTags := map[string][]int32{
		"minecraft:planks": {1, 2, 3, 4, 5, 6, 7, 8},
		"minecraft:logs":   {9, 10, 11, 12, 13, 14, 15, 16},
		"minecraft:stone":  {17, 18, 19, 20, 21, 22},
	}
	mobEffectIDs := map[string]int32{
		"minecraft:speed":        1,
		"minecraft:regeneration": 10,
	}
	recipes := make([]parsedRecipe, 0, 250)
	for i := 0; i < 80; i++ {
		recipes = append(recipes, parsedRecipe{
			name:   fmt.Sprintf("minecraft:shaped_%03d", i),
			group:  "group_shaped",
			shaped: true,
			width:  3,
			height: 3,
			pattern: []string{
				"ABA",
				"BAB",
				"ABA",
			},
			key: map[string]recipeIngredientSpec{
				"A": {Tags: []string{"minecraft:planks"}},
				"B": {Items: []string{fmt.Sprintf("minecraft:item_%03d", i%100)}},
			},
			result:      fmt.Sprintf("minecraft:item_%03d", (i+10)%200),
			resultCount: 4,
		})
	}
	for i := 0; i < 60; i++ {
		var stew []parsedStewEffect
		if i%10 == 0 {
			stew = []parsedStewEffect{{ID: "minecraft:regeneration", Duration: 160}}
		}
		recipes = append(recipes, parsedRecipe{
			name:  fmt.Sprintf("minecraft:shapeless_%03d", i),
			group: "group_shapeless",
			ingredients: []recipeIngredientSpec{
				{Tags: []string{"minecraft:logs"}},
				{Items: []string{fmt.Sprintf("minecraft:item_%03d", i%100)}},
			},
			result:      fmt.Sprintf("minecraft:item_%03d", (i+20)%200),
			resultCount: 1,
			stewEffects: stew,
		})
	}
	for i := 0; i < 40; i++ {
		recipes = append(recipes, parsedRecipe{
			name:        fmt.Sprintf("minecraft:cook_%03d", i),
			group:       "group_cook",
			kind:        recipeKind(i % 4),
			ingredients: []recipeIngredientSpec{{Items: []string{fmt.Sprintf("minecraft:item_%03d", i%100)}}},
			result:      fmt.Sprintf("minecraft:item_%03d", (i+30)%200),
			resultCount: 1,
			experience:  0.35 + float64(i%5)*0.1,
			cookTime:    200,
		})
	}
	for i := 0; i < 40; i++ {
		recipes = append(recipes, parsedRecipe{
			name:         fmt.Sprintf("minecraft:stonecut_%03d", i),
			stonecutting: true,
			ingredients:  []recipeIngredientSpec{{Tags: []string{"minecraft:stone"}}},
			result:       fmt.Sprintf("minecraft:item_%03d", (i+40)%200),
			resultCount:  2,
		})
	}
	for i := 0; i < 15; i++ {
		recipes = append(recipes, parsedRecipe{
			name:        fmt.Sprintf("minecraft:smith_%03d", i),
			smithing:    true,
			template:    recipeIngredientSpec{Items: []string{"minecraft:item_001"}},
			base:        recipeIngredientSpec{Items: []string{fmt.Sprintf("minecraft:item_%03d", i+2)}},
			addition:    recipeIngredientSpec{Tags: []string{"minecraft:stone"}},
			result:      fmt.Sprintf("minecraft:item_%03d", (i+50)%200),
			resultCount: 1,
		})
	}
	for i := 0; i < 15; i++ {
		recipes = append(recipes, parsedRecipe{
			name:         fmt.Sprintf("minecraft:trim_%03d", i),
			smithingTrim: true,
			trimPattern:  "minecraft:bolt",
			template:     recipeIngredientSpec{Items: []string{"minecraft:item_001"}},
			base:         recipeIngredientSpec{Items: []string{fmt.Sprintf("minecraft:item_%03d", i+2)}},
			addition:     recipeIngredientSpec{Tags: []string{"minecraft:planks"}},
		})
	}
	return recipes, itemIDs, itemTags, mobEffectIDs
}

func r1010FileSHA256(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestOptR1010_GoldenOutput(t *testing.T) {
	dir := t.TempDir()
	blocks := r1010MakeTestBlocks()
	motionPath, lightPath, _ := r1010MakeTestSnapshots(dir, blocks)
	enchSrc := r1010MakeTestEnchants()
	recipes, itemIDs, itemTags, mobEffects := r1010MakeTestRecipes()

	tables, err := resolveRecipes(recipes, itemIDs, itemTags, mobEffects)
	if err != nil {
		t.Fatalf("resolveRecipes: %v", err)
	}
	if err := writeRecipes(dir, "1.21.11", tables); err != nil {
		t.Fatalf("writeRecipes: %v", err)
	}
	if err := writeEnchants(dir, "1.21.11", enchSrc); err != nil {
		t.Fatalf("writeEnchants: %v", err)
	}
	if err := writeBlockPropertyStates(dir, "1.21.11", blocks); err != nil {
		t.Fatalf("writeBlockPropertyStates: %v", err)
	}
	if err := writeBlockStateNames(dir, "1.21.11", blocks); err != nil {
		t.Fatalf("writeBlockStateNames: %v", err)
	}
	if err := writeBlockMotion(dir, "1.21.11", motionPath, blocks); err != nil {
		t.Fatalf("writeBlockMotion: %v", err)
	}
	if err := writeWaterloggedStates(dir, "1.21.11", blocks); err != nil {
		t.Fatalf("writeWaterloggedStates: %v", err)
	}
	if err := writeBlockLight(dir, "1.21.11", lightPath, blocks); err != nil {
		t.Fatalf("writeBlockLight: %v", err)
	}

	files := []string{
		"recipes_generated.go",
		"enchants_generated.go",
		"block_states_generated.go",
		"block_state_names_generated.go",
		"block_motion_generated.go",
		"block_waterlogged_generated.go",
		"light_generated.go",
	}
	expected := map[string]string{
		"recipes_generated.go":           "1907ebca175cf81c73c08016d859a2db0734015ec33ba4a497ad18f9108b9624",
		"enchants_generated.go":          "6011949ab2e9a619674505a9c85064f9c9301b28f02c02459ed8cfa283d9ab87",
		"block_states_generated.go":      "c9ee63d5921099973bf60cefa5da26b3ececbd5c3e5b414be076d0daf20a8cdc",
		"block_state_names_generated.go": "937ba48adf50672883e59907f1fa14e440626c4c3a4e7a05422bfd911fb88111",
		"block_motion_generated.go":      "5283cbf311a9ac22006d4aad4abe36667da2b07b4e95046a18ae9626e262fc1c",
		"block_waterlogged_generated.go": "a339290fc13bc6364798da5f25cff2dd4abe99e96bead789115f8549f25d6f8a",
		"light_generated.go":             "5aed74ee8aff09d7e0200acbbd3750918602445870506aa566e76a08f97d5bea",
	}
	for _, f := range files {
		got := r1010FileSHA256(t, filepath.Join(dir, f))
		if got != expected[f] {
			t.Errorf("SHA256 mismatch for %s: got %s, want %s", f, got, expected[f])
		}
	}
}

func r1010SilenceStdout(b *testing.B) func() {
	b.Helper()
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = devNull
	return func() {
		os.Stdout = old
		_ = devNull.Close()
	}
}

func BenchmarkOptR1010_ResolveAndWriteRecipes(b *testing.B) {
	dir := b.TempDir()
	recipes, itemIDs, itemTags, mobEffects := r1010MakeTestRecipes()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tables, err := resolveRecipes(recipes, itemIDs, itemTags, mobEffects)
		if err != nil {
			b.Fatal(err)
		}
		if err := writeRecipes(dir, "1.21.11", tables); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_WriteEnchants(b *testing.B) {
	dir := b.TempDir()
	src := r1010MakeTestEnchants()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeEnchants(dir, "1.21.11", src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_WriteBlockPropertyStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1010MakeTestBlocks()
	restore := r1010SilenceStdout(b)
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockPropertyStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_WriteBlockStateNames(b *testing.B) {
	dir := b.TempDir()
	blocks := r1010MakeTestBlocks()
	restore := r1010SilenceStdout(b)
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockStateNames(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_LoadAndWriteBlockMotion(b *testing.B) {
	dir := b.TempDir()
	blocks := r1010MakeTestBlocks()
	motionPath, _, _ := r1010MakeTestSnapshots(dir, blocks)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockMotion(dir, "1.21.11", motionPath, blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_WriteWaterloggedStates(b *testing.B) {
	dir := b.TempDir()
	blocks := r1010MakeTestBlocks()
	restore := r1010SilenceStdout(b)
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeWaterloggedStates(dir, "1.21.11", blocks); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1010_LoadAndWriteBlockLight(b *testing.B) {
	dir := b.TempDir()
	blocks := r1010MakeTestBlocks()
	_, lightPath, _ := r1010MakeTestSnapshots(dir, blocks)
	restore := r1010SilenceStdout(b)
	defer restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeBlockLight(dir, "1.21.11", lightPath, blocks); err != nil {
			b.Fatal(err)
		}
	}
}
