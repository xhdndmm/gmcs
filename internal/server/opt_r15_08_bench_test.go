package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1508EnvAttrLookup(b *testing.B) {
	var srv *Server
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = srv.envBoolAt(world.DimensionOverworld, "minecraft:plains", envAttrSnowGolemMelts, 0)
		_, _ = srv.envFloatAt(world.DimensionOverworld, "minecraft:plains", envAttrMusicVolume, 0)
	}
}

func BenchmarkR1508EnvFloatModifier(b *testing.B) {
	b.ReportAllocs()
	acc := 1.0
	for i := 0; i < b.N; i++ {
		acc = applyEnvFloatModifier(acc, 1.0001, "multiply")
		acc = applyEnvFloatModifier(acc, 0.5, "add")
		acc = applyEnvFloatModifier(acc, 1.0, "override")
	}
	if acc == 0 {
		b.Fatal("unexpected zero")
	}
}

func BenchmarkR1508PrecipCauldronState(b *testing.B) {
	waterCauldron, _ := cauldronWaterState(2)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = waterCauldronStateInfo(waterCauldron)
		_, _ = cauldronLevel(waterCauldron)
		_, _ = snowCauldronState(2)
	}
}

func BenchmarkR1508FishingOpenWaterState(b *testing.B) {
	state := registry.BlockStateIDs["minecraft:seagrass"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = fishingOpenWaterState(state)
	}
}

func BenchmarkR1508FishingTreasureCandidates(b *testing.B) {
	bowID := registry.ItemIDs["minecraft:bow"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = fishingTreasureEnchantCandidates(bowID)
	}
}

func BenchmarkR1508CombatItemIDLookup(b *testing.B) {
	c := r1508CombatIDs()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1508IsArrowID(c.arrow, c)
		_ = r1508IsArrowID(c.shield, c)
	}
}

func BenchmarkR1508MobBodyEquipmentAllowed(b *testing.B) {
	stack := item.Stack{ItemID: registry.ItemIDs["minecraft:diamond_horse_armor"], Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = mobBodyEquipmentAllowed(mobHorse, stack)
	}
}

func BenchmarkR1508MobInteractRange(b *testing.B) {
	b.ReportAllocs()
	hits := 0
	for i := 0; i < b.N; i++ {
		if !r1201OutOfMobInteractRange(10.0, 64.0, 10.0, 12.0, 64.0, 11.5, 4.5, 4.0) {
			hits++
		}
	}
	if hits == 0 {
		b.Fatal("expected hits")
	}
}
