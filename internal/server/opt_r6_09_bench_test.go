package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR6_09_TickFurnacesIdle(b *testing.B) {
	s := &Server{}
	s.furnaceScanCounter = 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.furnaceScanCounter = 0
		s.tickFurnaces()
	}
}

func BenchmarkR6_09_TickFurnaceSingleIdle(b *testing.B) {
	s := &Server{}
	state := &furnaceState{kind: registry.CookingSmelting}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.tickFurnace(state)
	}
}

func BenchmarkR6_09_FurnaceStateWithLitSame(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:furnace", map[string]string{
		"facing": "north",
		"lit":    "false",
	})
	if !ok {
		b.Skip("minecraft:furnace state unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = furnaceStateWithLit(state, false)
	}
}

func BenchmarkR6_09_TickBrewingStandsIdle(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.brewingScanCounter = 0
		s.tickBrewingStands()
	}
}

func BenchmarkR6_09_TickBrewingUnfueled(b *testing.B) {
	s := &Server{}
	id, err := registry.ItemID("minecraft:nether_wart")
	if err != nil {
		b.Skip("nether_wart unavailable")
	}
	state := &brewingState{}
	state.slots[3] = item.Stack{ItemID: id, Count: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.tickBrewing(state)
	}
}

func BenchmarkR6_09_TickCampfiresIdle(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.campfireScanCounter = 0
		s.tickCampfires()
	}
}

func BenchmarkR6_09_StandingCampfireDamageLit(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:campfire", map[string]string{
		"facing":      "north",
		"lit":         "true",
		"signal_fire": "false",
		"waterlogged": "false",
	})
	if !ok {
		b.Skip("minecraft:campfire state unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = standingCampfireDamageState(state)
	}
}

func BenchmarkR6_09_CopperBarsStateOfAir(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = copperBarsStateOf(world.AirBlock)
	}
}

func BenchmarkR6_09_TickTrialSpawnersIdle(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.trialChamberScanCounter = 0
		s.tickTrialSpawners()
	}
}

func BenchmarkR6_09_IsCreakingHeartStateAir(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isCreakingHeartState(world.AirBlock)
	}
}

func BenchmarkR6_09_DispenserBehaviorEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.dispenserBehavior(nil, world.Dimension(0), [3]int{}, "north", item.Empty())
	}
}
