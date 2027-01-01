package server

import (
	"testing"

	"gmcs/internal/registry"
)

func BenchmarkOptR608VanillaUUIDString(b *testing.B) {
	uuid := [16]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	b.ReportAllocs()
	for b.Loop() {
		_ = vanillaPlayerDatUUIDString(uuid)
	}
}

func BenchmarkOptR608ParseVanillaUUID(b *testing.B) {
	const raw = "12345678-9abc-def0-1122-334455667788"
	b.ReportAllocs()
	for b.Loop() {
		_, _ = parseVanillaPlayerDatUUID(raw)
	}
}

func BenchmarkOptR608ParseMobUUID(b *testing.B) {
	const raw = "123456789abcdef01122334455667788"
	b.ReportAllocs()
	for b.Loop() {
		_, _ = parseMobUUID(raw)
	}
}

func BenchmarkOptR608VanillaPotionName(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = vanillaPotionComponentName(13)
	}
}

func BenchmarkOptR608VanillaItemToNBTPlain(b *testing.B) {
	item := playerItem{Slot: 0, Item: "minecraft:stone", Count: 64}
	b.ReportAllocs()
	for b.Loop() {
		_ = vanillaPlayerDatItemToNBT(item)
	}
}

func BenchmarkOptR608SanitizeCleanPlayerRecord(b *testing.B) {
	rec := playerRecord{
		UUID:      "123456789abcdef01122334455667788",
		Name:      "Steve",
		Dimension: "overworld",
		X:         10,
		Y:         64,
		Z:         -20,
		Health:    20,
		Food:      20,
		EnderItems: []playerItem{
			{Slot: 0, Item: "minecraft:diamond", Count: 8},
			{Slot: 5, Item: "minecraft:obsidian", Count: 12},
		},
		Effects: []effectRecord{
			{ID: 1, Duration: 200, Amplifier: 0, Visible: true, ShowIcon: true},
			{ID: 5, Duration: 400, Amplifier: 1, Visible: true, ShowIcon: true},
		},
		Recipes: []recipeOverrideRecord{
			{Name: "minecraft:bread", Unlocked: true},
			{Name: "minecraft:torch", Unlocked: false},
		},
		Advancements: []advancementProgressRecord{
			{ID: "minecraft:story/root", Criteria: []string{"crafting_table"}},
		},
		Stats: []storedStat{
			{Category: "minecraft:custom", Stat: "minecraft:jumps", Value: 42},
			{Category: "minecraft:mined", Stat: "minecraft:stone", Value: 100},
		},
	}
	b.ReportAllocs()
	for b.Loop() {
		r := rec
		sanitizePlayerRecordSlices(&r)
	}
}

func BenchmarkOptR608PortalStateCheck(b *testing.B) {
	portalState, _ := registry.BlockStateWithProps("minecraft:nether_portal", map[string]string{"axis": "x"})
	b.ReportAllocs()
	for b.Loop() {
		_ = isNetherPortalState(portalState)
	}
}

func BenchmarkOptR608ShoulderMetadataPackets(b *testing.B) {
	slots := &shoulderParrotSlots{left: &shoulderParrotSnapshot{health: 6}}
	b.ReportAllocs()
	for b.Loop() {
		_ = shoulderMetadataPackets(42, slots)
	}
}
