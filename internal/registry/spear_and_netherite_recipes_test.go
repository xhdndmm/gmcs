//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"slices"
	"testing"
)

func TestSpearRecipesComplete(t *testing.T) {
	shaped := []struct {
		recipeName string
		itemName   string
	}{
		{"minecraft:wooden_spear", "minecraft:wooden_spear"},
		{"minecraft:stone_spear", "minecraft:stone_spear"},
		{"minecraft:copper_spear", "minecraft:copper_spear"},
		{"minecraft:iron_spear", "minecraft:iron_spear"},
		{"minecraft:golden_spear", "minecraft:golden_spear"},
		{"minecraft:diamond_spear", "minecraft:diamond_spear"},
	}
	byName := make(map[string]ShapedRecipe, len(ShapedRecipes))
	for _, r := range ShapedRecipes {
		byName[r.Name] = r
	}
	for _, tc := range shaped {
		r, ok := byName[tc.recipeName]
		if !ok {
			t.Errorf("missing shaped spear recipe %s", tc.recipeName)
			continue
		}
		wantID, err := ItemID(tc.itemName)
		if err != nil {
			t.Fatalf("ItemID(%s): %v", tc.itemName, err)
		}
		if r.Result != wantID || r.ResultCount != 1 {
			t.Errorf("recipe %s: got result=(%d,%d), want (%d,1)", tc.recipeName, r.Result, r.ResultCount, wantID)
		}
		if r.Width != 3 || r.Height != 3 {
			t.Errorf("recipe %s: got size %dx%d, want 3x3", tc.recipeName, r.Width, r.Height)
		}
	}

	// Verify all 12 1.21.11 smithing_transform recipes including netherite_spear & netherite_horse_armor.
	smithingByName := make(map[string]SmithingTransformRecipe, len(SmithingTransformRecipes))
	for _, r := range SmithingTransformRecipes {
		smithingByName[r.Name] = r
	}
	wantSmithing := []struct {
		recipeName string
		baseItem   string
		resultItem string
	}{
		{"minecraft:netherite_axe_smithing", "minecraft:diamond_axe", "minecraft:netherite_axe"},
		{"minecraft:netherite_boots_smithing", "minecraft:diamond_boots", "minecraft:netherite_boots"},
		{"minecraft:netherite_chestplate_smithing", "minecraft:diamond_chestplate", "minecraft:netherite_chestplate"},
		{"minecraft:netherite_helmet_smithing", "minecraft:diamond_helmet", "minecraft:netherite_helmet"},
		{"minecraft:netherite_hoe_smithing", "minecraft:diamond_hoe", "minecraft:netherite_hoe"},
		{"minecraft:netherite_horse_armor_smithing", "minecraft:diamond_horse_armor", "minecraft:netherite_horse_armor"},
		{"minecraft:netherite_leggings_smithing", "minecraft:diamond_leggings", "minecraft:netherite_leggings"},
		{"minecraft:netherite_nautilus_armor_smithing", "minecraft:diamond_nautilus_armor", "minecraft:netherite_nautilus_armor"},
		{"minecraft:netherite_pickaxe_smithing", "minecraft:diamond_pickaxe", "minecraft:netherite_pickaxe"},
		{"minecraft:netherite_shovel_smithing", "minecraft:diamond_shovel", "minecraft:netherite_shovel"},
		{"minecraft:netherite_spear_smithing", "minecraft:diamond_spear", "minecraft:netherite_spear"},
		{"minecraft:netherite_sword_smithing", "minecraft:diamond_sword", "minecraft:netherite_sword"},
	}
	templateID, err := ItemID("minecraft:netherite_upgrade_smithing_template")
	if err != nil {
		t.Fatalf("template ItemID: %v", err)
	}
	ingotID, err := ItemID("minecraft:netherite_ingot")
	if err != nil {
		t.Fatalf("ingot ItemID: %v", err)
	}
	for _, tc := range wantSmithing {
		r, ok := smithingByName[tc.recipeName]
		if !ok {
			t.Errorf("missing smithing_transform recipe %s", tc.recipeName)
			continue
		}
		baseID, err := ItemID(tc.baseItem)
		if err != nil {
			t.Fatalf("ItemID(%s): %v", tc.baseItem, err)
		}
		resultID, err := ItemID(tc.resultItem)
		if err != nil {
			t.Fatalf("ItemID(%s): %v", tc.resultItem, err)
		}
		if r.Result != resultID || r.ResultCount != 1 {
			t.Errorf("%s: got result=(%d,%d), want (%d,1)", tc.recipeName, r.Result, r.ResultCount, resultID)
		}
		if !slices.Contains(r.Template, templateID) || !slices.Contains(r.Base, baseID) || !slices.Contains(r.Addition, ingotID) {
			t.Errorf("%s: unexpected ingredients template=%v base=%v addition=%v", tc.recipeName, r.Template, r.Base, r.Addition)
		}
		matched, ok := MatchSmithing(templateID, baseID, ingotID)
		if !ok || matched.Result != resultID {
			t.Errorf("MatchSmithing(%s) = (%+v, %v), want result=%d", tc.recipeName, matched, ok, resultID)
		}
	}
}

func TestNetheriteHorseArmorStats(t *testing.T) {
	id, err := ItemID("minecraft:netherite_horse_armor")
	if err != nil {
		t.Fatalf("ItemID(netherite_horse_armor): %v", err)
	}
	stats, ok := ArmorStats(id)
	if !ok {
		t.Fatal("ArmorStats(netherite_horse_armor) not found")
	}
	if stats.Armor != 19 || stats.Toughness != 3 {
		t.Fatalf("netherite_horse_armor stats = %+v, want Armor=19 Toughness=3", stats)
	}
	if got := MaxStackSize(id); got != 1 {
		t.Fatalf("MaxStackSize(netherite_horse_armor) = %d, want 1", got)
	}
}
