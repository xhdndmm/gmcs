package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR904_MobInteractIsItem(b *testing.B) {
	ids := mobInteractIDs()
	stack := item.Stack{ItemID: ids.saddle, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !isItemID(stack, ids.saddle) {
			b.Fatal("expected saddle match")
		}
		if isItem(stack, "minecraft:nonexistent_item_opt_r9_04") {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkOptR904_PlayerWearsGoldArmor(b *testing.B) {
	goldID := registry.ItemIDs["minecraft:golden_helmet"]
	p := &session{}
	p.inventory.Set(item.SlotChest, item.Stack{ItemID: registry.ItemIDs["minecraft:iron_chestplate"], Count: 1})
	p.inventory.Set(item.SlotHead, item.Stack{ItemID: goldID, Count: 1})
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !playerWearsGoldArmor(p) {
			b.Fatal("expected gold armor")
		}
	}
}

func BenchmarkOptR904_TickShulkerBulletsIdle(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickShulkerBullets()
	}
}

func BenchmarkOptR904_TickPlayerCombatIdle(b *testing.B) {
	s := &Server{}
	var empty []*session
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickPlayerAttackCharge(empty)
		s.tickPlayerCorpses(empty)
		s.tickPlayerArrowCount(empty)
	}
}

func BenchmarkOptR904_WardenSonicBoomDamageTypeID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = wardenSonicBoomDamageTypeID(0)
	}
}

func BenchmarkOptR904_DragonDeathTick(b *testing.B) {
	s := &Server{}
	d := &dragonEntity{ID: 1, X: 0, Y: 70, Z: 0, DeathTicks: 10, DeathXP: 12000}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d.DeathTicks = 10
		d.DeathFinished = false
		_ = s.tickDragonDeathLocked(d, nil)
	}
}

func BenchmarkOptR904_NearestRaiderPrey(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 64)}
	source := &mob{ID: 1, Kind: mobVindicator, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s.mobs[1] = source
	for i := int32(2); i <= 64; i++ {
		kind := mobZombie
		if i%8 == 0 {
			kind = mobVillager
		}
		s.mobs[i] = &mob{
			ID: i, Kind: kind, Dim: world.DimensionOverworld,
			X: float64(i * 4), Y: 64, Z: float64(i * 2),
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.nearestRaiderPreyLocked(source)
	}
}

func BenchmarkOptR904_JohnnyPreyLocked(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 64)}
	source := &mob{ID: 1, Kind: mobVindicator, CustomName: "Johnny", Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s.mobs[1] = source
	for i := int32(2); i <= 64; i++ {
		s.mobs[i] = &mob{
			ID: i, Kind: mobCow, Dim: world.DimensionOverworld,
			X: float64(i * 3), Y: 64, Z: float64(i * 2),
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.johnnyPreyLocked(source)
	}
}
