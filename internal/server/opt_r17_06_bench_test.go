package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1706WalkPathTypeFromState(b *testing.B) {
	states := []uint16{0, 1, 9, 80, 100, 1500, 5000}
	if registry.BlockLightStateCount > 10000 {
		states = append(states, 10000)
	}
	var sink pathType
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += walkPathTypeFromState(states[i%len(states)])
	}
	_ = sink
}

func BenchmarkR1706MobPathStateMalus(b *testing.B) {
	states := []uint16{0, 1, 9, 80, 100, 1500, 5000}
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += mobPathStateMalus(states[i%len(states)])
	}
	_ = sink
}

func BenchmarkR1706MobFireFlags(b *testing.B) {
	kinds := []mobKind{mobZombie, mobSkeleton, mobCreeper, mobEnderman, mobBlaze, mobSnowGolem, mobZombieHorse}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := kinds[i%len(kinds)]
		sink = sink || burnsInDaylight(k) || mobSensitiveToWater(k)
	}
	_ = sink
}

func BenchmarkR1706MobCanBreatheUnderwater(b *testing.B) {
	m := &mob{Kind: mobZombie, TypeID: 1}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = mobCanBreatheUnderwater(m)
	}
	_ = sink
}

func BenchmarkR1706SpawnDueCategories(b *testing.B) {
	var s Server
	var sink int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(s.mobSpawnDueCategories())
		sink += len(s.vanillaMobSpawnDueCategories())
	}
	_ = sink
}

func BenchmarkR1706StructureSiteAllowsCategory(b *testing.B) {
	sites := []structureSpawnSite{
		netherFortressSpawnSite,
		oceanMonumentSpawnSite,
		swampHutSpawnSite,
		pillagerOutpostSpawnSite,
		ancientCitySpawnSite,
	}
	var sink bool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		site := sites[i%len(sites)]
		sink = site.allowsCategory(mobCategoryClass(i % int(mobCategoryCount)))
	}
	_ = sink
}

func BenchmarkR1706BiomeVariantLookup(b *testing.B) {
	var sink uint8
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		info, _ := r1706BiomeVariantAtID(int32(i%64), true)
		sink ^= info.farmVariant ^ info.wolfVariant ^ info.flags
	}
	_ = sink
}

func BenchmarkR1706RaidNearbyPlayers(b *testing.B) {
	raid := &raidState{Dim: world.DimensionOverworld, CenterX: 0, CenterZ: 0}
	players := make([]*session, 0)
	var sink int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += raidNearbyPlayers(players, raid)
	}
	_ = sink
}
