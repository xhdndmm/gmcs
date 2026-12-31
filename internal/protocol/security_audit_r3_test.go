package protocol

import "testing"

func TestSecurityR3AppendRecipeDisplayEmptyIngredients(t *testing.T) {
	t.Run("furnace", func(t *testing.T) {
		got := appendRecipeDisplay(nil, RecipeDisplay{
			Type:            RecipeDisplayFurnace,
			ResultItem:      1,
			ResultCount:     1,
			CraftingStation: 1,
		})
		if len(got) == 0 {
			t.Fatal("expected non-empty encoded furnace recipe display")
		}
	})
	t.Run("stonecutter", func(t *testing.T) {
		got := appendRecipeDisplay(nil, RecipeDisplay{
			Type:            RecipeDisplayStonecutter,
			ResultItem:      1,
			ResultCount:     1,
			CraftingStation: 1,
		})
		if len(got) == 0 {
			t.Fatal("expected non-empty encoded stonecutter recipe display")
		}
	})
}
