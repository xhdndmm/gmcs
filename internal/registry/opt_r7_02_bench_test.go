package registry

import "testing"

func BenchmarkOptR702_DefaultSpearWeaponProfile(b *testing.B) {
	id, err := ItemID("minecraft:netherite_spear")
	if err != nil {
		b.Fatal(err)
	}
	missID := int32(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = DefaultSpearWeaponProfile(id)
		} else {
			_, _ = DefaultSpearWeaponProfile(missID)
		}
	}
}

func BenchmarkOptR702_PotionEffectList(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = PotionEffectList(PotionTurtleMaster)
		_ = PotionEffectList(PotionLongSwiftness)
		_ = PotionEffectList(PotionWater)
	}
}

func BenchmarkOptR702_PotionColor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = PotionColor(PotionTurtleMaster)
		_ = PotionColor(PotionLongSwiftness)
		_ = PotionColor(PotionWater)
	}
}

func BenchmarkOptR702_ItemCombatStat(b *testing.B) {
	swordID, err := ItemID("minecraft:diamond_sword")
	if err != nil {
		b.Fatal(err)
	}
	appleID, err := ItemID("minecraft:apple")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = ItemCombatStat(swordID)
		} else {
			_, _ = ItemCombatStat(appleID)
		}
	}
}

func BenchmarkOptR702_ItemAttackDamage(b *testing.B) {
	swordID, err := ItemID("minecraft:diamond_sword")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ItemAttackDamage(swordID)
	}
}

func BenchmarkOptR702_ItemAttackSpeed(b *testing.B) {
	swordID, err := ItemID("minecraft:diamond_sword")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ItemAttackSpeed(swordID)
	}
}

func BenchmarkOptR702_BlockTagContains(b *testing.B) {
	stoneState := BlockStateIDs["minecraft:stone"]
	netherrackState := BlockStateIDs["minecraft:netherrack"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = BlockTagContains("minecraft:infiniburn_overworld", netherrackState)
		_ = BlockTagContains("minecraft:infiniburn_overworld", stoneState)
	}
}

func BenchmarkOptR702_BlockNameInTag(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = BlockNameInTag("minecraft:infiniburn_overworld", "minecraft:netherrack")
		_ = BlockNameInTag("minecraft:infiniburn_overworld", "minecraft:stone")
	}
}

func BenchmarkOptR702_BlockHardness(b *testing.B) {
	stoneState := BlockStateIDs["minecraft:stone"]
	obsidianState := BlockStateIDs["minecraft:obsidian"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = BlockHardness(stoneState)
		_, _ = BlockHardness(obsidianState)
	}
}
