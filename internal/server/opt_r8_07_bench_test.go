package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func benchMustItem(b *testing.B, name string, count int32) item.Stack {
	b.Helper()
	st, err := item.FromName(name, count)
	if err != nil {
		b.Fatalf("item.FromName(%q): %v", name, err)
	}
	return st
}

func BenchmarkOptR807_SpecialCrafting_Miss(b *testing.B) {
	stone := benchMustItem(b, "minecraft:stone", 1)
	grid := []item.Stack{stone, stone, stone, {}, {}, {}, {}, {}, {}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := specialCrafting(grid); ok {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkOptR807_SpecialCrafting_ArmorDye(b *testing.B) {
	helmet := benchMustItem(b, "minecraft:leather_helmet", 1)
	redDye := benchMustItem(b, "minecraft:red_dye", 1)
	blueDye := benchMustItem(b, "minecraft:blue_dye", 1)
	grid := []item.Stack{helmet, redDye, blueDye, {}, {}, {}, {}, {}, {}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := specialCrafting(grid); !ok {
			b.Fatal("expected armor dye match")
		}
	}
}

func BenchmarkOptR807_SpecialCrafting_FireworkStar(b *testing.B) {
	gunpowder := benchMustItem(b, "minecraft:gunpowder", 1)
	redDye := benchMustItem(b, "minecraft:red_dye", 1)
	feather := benchMustItem(b, "minecraft:feather", 1)
	grid := []item.Stack{gunpowder, redDye, feather, {}, {}, {}, {}, {}, {}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := specialCrafting(grid); !ok {
			b.Fatal("expected firework star match")
		}
	}
}

func BenchmarkOptR807_DyeColorOf(b *testing.B) {
	redDye := benchMustItem(b, "minecraft:red_dye", 1)
	stone := benchMustItem(b, "minecraft:stone", 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := dyeColorOf(redDye); !ok {
			b.Fatal("expected dye")
		}
		if _, ok := dyeColorOf(stone); ok {
			b.Fatal("unexpected dye")
		}
	}
}

func BenchmarkOptR807_SignStripFormatting(b *testing.B) {
	formatted := "§aHello §lWorld §r§0Test Line"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := signStripFormatting(formatted); len(got) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkOptR807_AnvilMergeEnchantments(b *testing.B) {
	sword := benchMustItem(b, "minecraft:diamond_sword", 1)
	book := benchMustItem(b, "minecraft:enchanted_book", 1)
	sharp, _ := registry.EnchantmentID("minecraft:sharpness")
	unbr, _ := registry.EnchantmentID("minecraft:unbreaking")
	loot, _ := registry.EnchantmentID("minecraft:looting")
	mend, _ := registry.EnchantmentID("minecraft:mending")
	sword.Enchantments = []item.EnchantmentEntry{
		{ID: sharp, Level: 4},
		{ID: unbr, Level: 2},
	}
	book.Enchantments = []item.EnchantmentEntry{
		{ID: sharp, Level: 4},
		{ID: loot, Level: 3},
		{ID: mend, Level: 1},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := anvilMergeEnchantments(sword, book, true, false)
		if res.conflictOnly || len(res.enchantments) == 0 {
			b.Fatal("unexpected merge result")
		}
	}
}

func BenchmarkOptR807_AnvilFilterName(b *testing.B) {
	ascii := "ExcaliburMkII"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := anvilFilterName(ascii); !ok {
			b.Fatal("expected valid")
		}
	}
}

func BenchmarkOptR807_GrindstoneMergeItems(b *testing.B) {
	a := benchMustItem(b, "minecraft:diamond_sword", 1)
	c := benchMustItem(b, "minecraft:diamond_sword", 1)
	a.Damage = 100
	c.Damage = 200
	sharp, _ := registry.EnchantmentID("minecraft:sharpness")
	unbr, _ := registry.EnchantmentID("minecraft:unbreaking")
	vanish, _ := registry.EnchantmentID("minecraft:vanishing_curse")
	a.Enchantments = []item.EnchantmentEntry{{ID: sharp, Level: 3}, {ID: vanish, Level: 1}}
	c.Enchantments = []item.EnchantmentEntry{{ID: unbr, Level: 2}, {ID: vanish, Level: 1}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if res := grindstoneMergeItems(a, c); res.IsEmpty() {
			b.Fatal("expected merge result")
		}
	}
}

func BenchmarkOptR807_EnchantingResults(b *testing.B) {
	pick := benchMustItem(b, "minecraft:diamond_pickaxe", 1)
	var rng javaRandom
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list := enchantingResults(&rng, 123456, pick, 2, 30)
		if len(list) == 0 {
			b.Fatal("expected enchantments")
		}
	}
}

func BenchmarkOptR807_GenerateWanderingTraderOffers(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		offers := generateWanderingTraderOffers(nil)
		if len(offers) == 0 {
			b.Fatal("expected offers")
		}
	}
}

func BenchmarkOptR807_GenerateVillagerOffers(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		offers := generateVillagerOffers(villagerProfessionLibrarian, 5, nil)
		if len(offers) == 0 {
			b.Fatal("expected offers")
		}
	}
}

func BenchmarkOptR807_ParseDatapackRecipeJSON(b *testing.B) {
	raw := []byte(`{
		"type": "minecraft:crafting_shaped",
		"pattern": ["AAA", " B ", " B "],
		"key": {
			"A": {"item": "minecraft:iron_ingot"},
			"B": {"item": "minecraft:stick"}
		},
		"result": {"id": "minecraft:iron_pickaxe", "count": 1}
	}`)
	shaped := make(map[string]registry.ShapedRecipe, 1)
	shapeless := make(map[string]registry.ShapelessRecipe)
	cooking := make(map[string]registry.CookingRecipe)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := parseDatapackRecipeJSON("test:pickaxe", raw, shaped, shapeless, cooking); err != nil {
			b.Fatal(err)
		}
	}
}
