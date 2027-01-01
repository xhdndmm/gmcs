package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newOptR710BenchServer(b *testing.B) *Server {
	b.Helper()
	return newTestHeadlessServer(b, 42)
}

func BenchmarkOptR710_StatsAwardAndMovement(b *testing.B) {
	s := newOptR710BenchServer(b)
	sess := &session{name: "BenchPlayer"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.awardPlayerStat(sess, scoreboardStatMined, "minecraft:stone", 1)
	}
}

func BenchmarkOptR710_StatsRegistryID(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = statRegistryID(protocol.StatTypeMined, "minecraft:stone")
		_, _ = statRegistryID(protocol.StatTypeUsed, "minecraft:cooked_beef")
		_, _ = statRegistryID(protocol.StatTypeCustom, "minecraft:walk_one_cm")
	}
}

func BenchmarkOptR710_TeamsLookupAndColor(b *testing.B) {
	s := newOptR710BenchServer(b)
	team := newScoreboardTeam("red")
	team.members["Alice"] = struct{}{}
	team.members["Bob"] = struct{}{}
	s.teams = map[string]*scoreboardTeam{"red": team}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.commandEntityTeam("Alice")
		_, _ = teamColorID("dark_aqua")
		_ = commandTeamMatches("red", "red")
	}
}

func BenchmarkOptR710_ScoreboardCriteriaEmpty(b *testing.B) {
	s := newOptR710BenchServer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.incrementScoreboardCriteria("Alice", "minecraft:mined.minecraft:stone", 1)
	}
}

func BenchmarkOptR710_ScoreboardCriteriaNormalize(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = normalizedScoreboardCriteria("minecraft:mined.minecraft:stone")
		_ = normalizedScoreboardCriteria("health")
		_ = scoreboardStatCriterion("used", "minecraft:cooked_beef")
	}
}

func BenchmarkOptR710_ScoreboardCriteriaTick(b *testing.B) {
	s := newOptR710BenchServer(b)
	s.objectives = map[string]*scoreboardObjective{
		"hp": {criteria: "health"},
		"fd": {criteria: "food"},
		"xp": {criteria: "xp"},
		"lv": {criteria: "level"},
	}
	sess := &session{name: "Alice"}
	sess.joined.Store(true)
	players := []*session{sess}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickScoreboardCriteria(players)
	}
}

func BenchmarkOptR710_VaultState(b *testing.B) {
	base, ok := registry.BlockStateIDs[vaultBlockName]
	if !ok {
		b.Skip("vault block state not registered")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next, _ := vaultStateWith(base, false, 2)
		_, _, _ = vaultStateOf(next)
	}
}

func BenchmarkOptR710_VaultTickIdle(b *testing.B) {
	s := newOptR710BenchServer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickVaults()
	}
}

func BenchmarkOptR710_LootTagMatch(b *testing.B) {
	s := newOptR710BenchServer(b)
	s.datapackTags = map[string]map[string][]string{
		"minecraft:block": {
			"minecraft:bench_ores": {"minecraft:iron_ore", "minecraft:gold_ore", "minecraft:diamond_ore"},
		},
	}
	raw := json.RawMessage(`"#minecraft:bench_ores"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = lootMatchesNamedOrTag(s, "minecraft:block", raw, "minecraft:diamond_ore")
	}
}

func BenchmarkOptR710_StructureSpawnChecks(b *testing.B) {
	s := newOptR710BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	brick := registry.BlockStateIDs[netherFortressBrickName]
	prismarine := registry.BlockStateIDs[oceanMonumentPrismarineBrickName]
	w := s.worldFor(world.DimensionOverworld)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isNetherFortressSpawnBlock(brick)
		_ = isNetherFortressSpawnBlock(stone)
		_ = isOceanMonumentSpawnBlock(prismarine)
		_ = isOceanMonumentSpawnBlock(stone)
		_, _ = structureSpawnSiteInChunkExact(w, world.DimensionOverworld, 0, 0)
	}
}

func BenchmarkOptR710_FishingLootRoll(b *testing.B) {
	s := newOptR710BenchServer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.rollFishingLootLuck(1.0, true)
	}
}

func BenchmarkOptR710_FishingRodHeld(b *testing.B) {
	sess := &session{name: "Angler"}
	rod, _ := item.FromName("minecraft:fishing_rod", 1)
	sess.inventory.Set(item.SlotHotbarStart, rod)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = fishingRodHeld(sess)
	}
}
