package registry

import "testing"

func BenchmarkR1601ShapeBoxesKey(b *testing.B) {
	boxes := []ShapeBox{
		{0, 10, 0, 16, 11, 16},
		{0, 11, 0, 2, 16, 16},
		{14, 11, 0, 16, 16, 16},
		{2, 11, 0, 14, 16, 2},
		{2, 11, 14, 14, 16, 16},
		{4, 4, 4, 12, 10, 12},
		{6, 0, 6, 10, 4, 10},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = shapeBoxesKey(boxes)
	}
}

func BenchmarkR1601StaticEntryName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = StaticEntryName("minecraft:entity_type", int32(i%64))
	}
}

func BenchmarkR1601ItemLookups(b *testing.B) {
	appleID, err := ItemID("minecraft:apple")
	if err != nil {
		b.Fatal(err)
	}
	pickaxeID, err := ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = ItemName(appleID)
		_, _ = Food(appleID)
		_ = MaxStackSize(appleID)
		_, _ = MaxDamage(pickaxeID)
		_, _ = ItemTool(pickaxeID)
		_ = HasStoredEnchantments(appleID)
	}
}

func BenchmarkR1601ToolMiningSpeed(b *testing.B) {
	pickaxeID, err := ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		b.Fatal(err)
	}
	tool, ok := ItemTool(pickaxeID)
	if !ok {
		b.Fatal("diamond_pickaxe tool missing")
	}
	stoneState, ok := BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Fatal("minecraft:stone missing")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = tool.MiningSpeed(stoneState)
	}
}

func BenchmarkR1601BrewingIsIngredient(b *testing.B) {
	wartID, err := ItemID("minecraft:nether_wart")
	if err != nil {
		b.Fatal(err)
	}
	dirtID, err := ItemID("minecraft:dirt")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = BrewingIsIngredient(wartID)
		_ = BrewingIsIngredient(dirtID)
	}
}

func BenchmarkR1601BrewingContainerMix(b *testing.B) {
	potionID, err := ItemID("minecraft:potion")
	if err != nil {
		b.Fatal(err)
	}
	gunpowderID, err := ItemID("minecraft:gunpowder")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = BrewingContainerMix(potionID, gunpowderID)
	}
}

func BenchmarkR1601BrewingPotionMix(b *testing.B) {
	wartID, err := ItemID("minecraft:nether_wart")
	if err != nil {
		b.Fatal(err)
	}
	sugarID, err := ItemID("minecraft:sugar")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = BrewingPotionMix(PotionWater, wartID)
		_, _ = BrewingPotionMix(PotionAwkward, sugarID)
	}
}

func BenchmarkR1601BrewingHasMix(b *testing.B) {
	potionID, err := ItemID("minecraft:potion")
	if err != nil {
		b.Fatal(err)
	}
	dirtID, err := ItemID("minecraft:dirt")
	if err != nil {
		b.Fatal(err)
	}
	wartID, err := ItemID("minecraft:nether_wart")
	if err != nil {
		b.Fatal(err)
	}
	gunpowderID, err := ItemID("minecraft:gunpowder")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = BrewingHasMix(potionID, PotionWater, dirtID)
		_ = BrewingHasMix(potionID, PotionWater, wartID)
		_ = BrewingHasMix(potionID, PotionWater, gunpowderID)
	}
}
