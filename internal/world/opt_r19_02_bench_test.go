package world

import (
	"testing"

	"gmcs/internal/world/vanilla"
)

func BenchmarkR1902LookupBlockEntityTypeID(b *testing.B) {
	names := []string{
		"minecraft:oak_sign",
		"minecraft:spruce_hanging_sign",
		"minecraft:spawner",
		"minecraft:bee_nest",
		"minecraft:chest",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = lookupBlockEntityTypeID(names[i%len(names)])
	}
}

func BenchmarkR1902MergePlacedBlockEntity(b *testing.B) {
	existing := BlockEntity{
		TypeID: 1,
		Items:  make([]ContainerItem, 4),
		Bees:   make([]BeeEntry, 2),
	}
	incoming := BlockEntity{
		TypeID: 1,
		Items:  make([]ContainerItem, 4),
		Bees:   make([]BeeEntry, 2),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = MergePlacedBlockEntity(existing, incoming)
	}
}

func BenchmarkR1902BlockEntityFromVanilla(b *testing.B) {
	entity := vanilla.GeneratedBlockEntity{
		Type: "minecraft:oak_sign",
		Bees: []vanilla.GeneratedBee{{TicksInHive: 10, MinTicksInHive: 20}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = BlockEntityFromVanilla(entity)
	}
}

func BenchmarkR1902PrecipitationAtY(b *testing.B) {
	biomes := []uint16{BiomePlains, biomeSnowyPlains, biomeDesert, biomeTaiga, biomeJungle}
	b.ReportAllocs()
	var sink Precipitation
	for i := 0; i < b.N; i++ {
		sink = PrecipitationAtY(biomes[i%len(biomes)], 64+(i&127))
	}
	_ = sink
}

func BenchmarkR1902SpawnGroundY(b *testing.B) {
	chunk := NewChunk(0, 0)
	chunk.SetBlockState(8, 70, 8, StoneBlock)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = spawnGroundY(chunk, 8, 8, DimensionOverworld)
	}
}

func BenchmarkR1902TuningForLevel(b *testing.B) {
	b.ReportAllocs()
	var sink generationTuning
	for i := 0; i < b.N; i++ {
		sink = tuningForLevel(PerformanceLevel(i%3), 8)
	}
	_ = sink
}
