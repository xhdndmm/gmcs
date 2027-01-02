//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"math"
	"testing"
)

func TestSecurityAuditR17_MatchCraftingDimensionsAndOverflow(t *testing.T) {
	cases := []struct {
		name   string
		grid   []int32
		width  int32
		height int32
	}{
		{"zero_dims_nil", nil, 0, 0},
		{"zero_width", nil, 0, 3},
		{"zero_height", nil, 3, 0},
		{"negative_both", []int32{1, 2, 3, 4}, -2, -2},
		{"negative_width", nil, -1, 1},
		{"int32_product_overflow", nil, 65536, 65536},
		{"int32_max_overflow", nil, math.MaxInt32, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := MatchCraftingResult(tc.grid, tc.width, tc.height); ok {
				t.Fatalf("expected false for %s", tc.name)
			}
			if _, ok := MatchShapedSlice(ShapedRecipes, tc.grid, tc.width, tc.height); ok {
				t.Fatalf("expected MatchShapedSlice false for %s", tc.name)
			}
		})
	}
}

func TestSecurityAuditR17_MatchShapedMalformedRecipeBounds(t *testing.T) {
	malformed := []ShapedRecipe{
		{Width: 0, Height: 1, Cells: []int32{0}, Ingredients: []Ingredient{{1}}},
		{Width: 2, Height: 2, Cells: []int32{0, 1}, Ingredients: []Ingredient{{1}, {2}}},
		{Width: 1, Height: 1, Cells: []int32{99}, Ingredients: []Ingredient{{1}}},
		{Width: 1, Height: 1, Cells: []int32{-1}, Ingredients: nil},
	}
	grid := []int32{1}
	if _, ok := MatchShapedSlice(malformed, grid, 1, 1); ok {
		t.Fatal("expected malformed recipes not to match")
	}
}

func TestSecurityAuditR17_ShapelessBipartiteMatching(t *testing.T) {
	// Overlapping ingredients that force augmenting-path reassignment in Kuhn matching.
	recipe := ShapelessRecipe{
		Ingredients: []Ingredient{
			{1, 2},
			{2, 3},
			{3, 4},
			{4, 5},
			{5, 6},
			{6, 7},
			{7, 8},
			{8, 9},
			{9, 10},
			{10, 11},
			{11, 12},
			{12, 1},
		},
	}
	items := []int32{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 1}
	if !shapelessMatches(recipe, items) {
		t.Fatal("expected exact bipartite match")
	}
	itemsMismatch := []int32{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 99}
	if shapelessMatches(recipe, itemsMismatch) {
		t.Fatal("expected mismatch for invalid item 99")
	}
}

func TestSecurityAuditR17_GlobalSliceAndMapAliasing(t *testing.T) {
	// 1. StonecuttingRecipesFor must return a copy.
	stoneID, err := ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("ItemID stone: %v", err)
	}
	sc1 := StonecuttingRecipesFor(stoneID)
	if len(sc1) > 0 {
		orig := sc1[0]
		sc1[0] = -999
		sc2 := StonecuttingRecipesFor(stoneID)
		if sc2[0] != orig {
			t.Fatalf("StonecuttingRecipesFor aliased internal slice: got %d want %d", sc2[0], orig)
		}
	}

	// 2. Smithing*Items must return copies.
	st1 := SmithingTemplateItems()
	if len(st1) > 0 {
		orig := st1[0]
		st1[0] = -999
		st2 := SmithingTemplateItems()
		if st2[0] != orig {
			t.Fatalf("SmithingTemplateItems aliased internal slice: got %d want %d", st2[0], orig)
		}
	}
	sb1 := SmithingBaseItems()
	if len(sb1) > 0 {
		orig := sb1[0]
		sb1[0] = -999
		sb2 := SmithingBaseItems()
		if sb2[0] != orig {
			t.Fatalf("SmithingBaseItems aliased internal slice: got %d want %d", sb2[0], orig)
		}
	}
	sa1 := SmithingAdditionItems()
	if len(sa1) > 0 {
		orig := sa1[0]
		sa1[0] = -999
		sa2 := SmithingAdditionItems()
		if sa2[0] != orig {
			t.Fatalf("SmithingAdditionItems aliased internal slice: got %d want %d", sa2[0], orig)
		}
	}

	// 3. PotionEffectList must return a copy.
	pe1 := PotionEffectList(PotionPoison)
	if len(pe1) > 0 {
		orig := pe1[0].Duration
		pe1[0].Duration = -123
		pe2 := PotionEffectList(PotionPoison)
		if pe2[0].Duration != orig {
			t.Fatalf("PotionEffectList aliased internal slice: got %d want %d", pe2[0].Duration, orig)
		}
	}

	// 4. SyncTagEntries must return a copy.
	te1 := SyncTagEntries("minecraft:item", "minecraft:logs")
	if len(te1) > 0 {
		orig := te1[0]
		te1[0] = -999
		te2 := SyncTagEntries("minecraft:item", "minecraft:logs")
		if te2[0] != orig {
			t.Fatalf("SyncTagEntries aliased internal slice: got %d want %d", te2[0], orig)
		}
	}

	// 5. StateProps must return a cloned map.
	leverState, ok := BlockStateWithProps("minecraft:lever", map[string]string{
		"face":    "wall",
		"facing":  "north",
		"powered": "false",
	})
	if !ok {
		t.Fatal("expected lever state to exist")
	}
	_, p1, ok := StateProps(leverState)
	if !ok {
		t.Fatal("expected StateProps for lever")
	}
	p1["powered"] = "corrupted"
	_, p2, ok := StateProps(leverState)
	if !ok || p2["powered"] != "false" {
		t.Fatalf("StateProps aliased internal map: got %q want %q", p2["powered"], "false")
	}
}

func TestSecurityAuditR17_StateCacheDoesNotCacheMisses(t *testing.T) {
	unknownName := "minecraft:nonexistent_r17_test_block"
	if _, ok := BlockStateWithProps(unknownName, map[string]string{"a": "1"}); ok {
		t.Fatal("expected unknown block lookup to fail")
	}
	if _, cached := stateLookupCache.Load(stateCacheKey(unknownName, map[string]string{"a": "1"})); cached {
		t.Fatal("expected unknown block lookup not to be stored in stateLookupCache")
	}
}

func TestSecurityAuditR17_StateCacheKeyNoDelimiterCollision(t *testing.T) {
	k1 := stateCacheKey("minecraft:test", map[string]string{"a": "1,b=2"})
	k2 := stateCacheKey("minecraft:test", map[string]string{"a": "1", "b": "2"})
	if k1 == k2 {
		t.Fatalf("stateCacheKey collision: %q == %q", k1, k2)
	}
}

func TestSecurityAuditR17_NegativeBrewingAndRecipeIDs(t *testing.T) {
	if BrewingIsIngredient(-1) || BrewingIsContainerItem(-1) {
		t.Fatal("expected negative IDs rejected by brewing predicates")
	}
	if _, ok := BrewingContainerMix(-1, 1); ok {
		t.Fatal("expected negative inputItem rejected by BrewingContainerMix")
	}
	if _, ok := BrewingPotionMix(-1, 1); ok {
		t.Fatal("expected negative inputPotion rejected by BrewingPotionMix")
	}
	if BrewingHasMix(-1, -1, 1) || BrewingHasMix(1, 1, -1) {
		t.Fatal("expected negative IDs rejected by BrewingHasMix")
	}
	if _, ok := CookingRecipeFor(CookingSmelting, -1); ok {
		t.Fatal("expected negative itemID rejected by CookingRecipeFor")
	}
	if _, ok := MatchSmithing(-1, 1, 1); ok {
		t.Fatal("expected negative ID rejected by MatchSmithing")
	}
	if _, ok := MatchSmithingTrim(1, -1, 1); ok {
		t.Fatal("expected negative ID rejected by MatchSmithingTrim")
	}
}

func TestSecurityAuditR17_EnchantmentCostRangeBounds(t *testing.T) {
	if _, _, ok := EnchantmentCostRange(-1, 1); ok {
		t.Fatal("expected negative enchant ID rejected")
	}
	if _, _, ok := EnchantmentCostRange(0, 0); ok {
		t.Fatal("expected zero level rejected")
	}
	if _, _, ok := EnchantmentCostRange(math.MaxInt32, 1); ok {
		t.Fatal("expected out-of-range enchant ID rejected")
	}
}
