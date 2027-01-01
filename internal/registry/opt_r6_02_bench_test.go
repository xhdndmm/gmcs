//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"encoding/json"
	"testing"
)

func BenchmarkBrewingLookups(b *testing.B) {
	redstone, _ := ItemID("minecraft:redstone")
	gunpowder, _ := ItemID("minecraft:gunpowder")
	potion, _ := ItemID("minecraft:potion")
	stone, _ := ItemID("minecraft:stone")

	// Warm up lazy init.
	_ = BrewingIsIngredient(redstone)

	b.Run("IsIngredientHit", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = BrewingIsIngredient(redstone)
		}
		_ = sink
	})
	b.Run("IsIngredientMiss", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = BrewingIsIngredient(stone)
		}
		_ = sink
	})
	b.Run("IsContainerItem", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = BrewingIsContainerItem(potion)
		}
		_ = sink
	})
	b.Run("PotionMixHit", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			v, _ := BrewingPotionMix(PotionNightVision, redstone)
			sink = v
		}
		_ = sink
	})
	b.Run("ContainerMixHit", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			v, _ := BrewingContainerMix(potion, gunpowder)
			sink = v
		}
		_ = sink
	})
	b.Run("HasMix", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = BrewingHasMix(potion, PotionNightVision, redstone)
		}
		_ = sink
	})
}

func BenchmarkCompostChance(b *testing.B) {
	wheat, _ := ItemID("minecraft:wheat")
	stone, _ := ItemID("minecraft:stone")
	_ = CompostChance(wheat)

	b.Run("Hit", func(b *testing.B) {
		var sink float32
		for i := 0; i < b.N; i++ {
			sink = CompostChance(wheat)
		}
		_ = sink
	})
	b.Run("Miss", func(b *testing.B) {
		var sink float32
		for i := 0; i < b.N; i++ {
			sink = CompostChance(stone)
		}
		_ = sink
	})
}

func BenchmarkFuelBurnTicks(b *testing.B) {
	coal, _ := ItemID("minecraft:coal")
	stone, _ := ItemID("minecraft:stone")
	oakPlanks, _ := ItemID("minecraft:oak_planks")

	b.Run("HitItem", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			sink = FuelBurnTicks(coal)
		}
		_ = sink
	})
	b.Run("HitTag", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			sink = FuelBurnTicks(oakPlanks)
		}
		_ = sink
	})
	b.Run("Miss", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			sink = FuelBurnTicks(stone)
		}
		_ = sink
	})
}

func BenchmarkFireFlammability(b *testing.B) {
	var sink int
	for i := 0; i < b.N; i++ {
		e, f := FireFlammability(uint16(i & 0x3FFF))
		sink += e + f
	}
	_ = sink
}

func BenchmarkTagLookups(b *testing.B) {
	coal, _ := ItemID("minecraft:coal")
	oakPlanks, _ := ItemID("minecraft:oak_planks")
	_ = ItemInTag("minecraft:planks", oakPlanks)
	_ = DamageTypeInTag("minecraft:bypasses_armor", 0)
	_ = BlockInTag("minecraft:can_glide_through", 0)

	b.Run("ItemInTagHit", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = ItemInTag("minecraft:planks", oakPlanks)
		}
		_ = sink
	})
	b.Run("ItemInTagMiss", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = ItemInTag("minecraft:planks", coal)
		}
		_ = sink
	})
	b.Run("DamageTypeInTag", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = DamageTypeInTag("minecraft:bypasses_armor", int32(i&31))
		}
		_ = sink
	})
	b.Run("BlockInTag", func(b *testing.B) {
		var sink bool
		for i := 0; i < b.N; i++ {
			sink = BlockInTag("minecraft:can_glide_through", int32(i&511))
		}
		_ = sink
	})
	b.Run("SyncTagEntries", func(b *testing.B) {
		var sink []int32
		for i := 0; i < b.N; i++ {
			sink = SyncTagEntries("minecraft:item", "minecraft:planks")
		}
		_ = sink
	})
}

func BenchmarkParseRecipeResultComponentsEmpty(b *testing.B) {
	raw := json.RawMessage("  {}  ")
	for i := 0; i < b.N; i++ {
		_, err := ParseRecipeResultComponents(raw)
		if err != nil {
			b.Fatal(err)
		}
	}
}
