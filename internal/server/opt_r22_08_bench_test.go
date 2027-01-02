//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR2208TrialSpawnerPersistEmpty(b *testing.B) {
	entity := world.BlockEntity{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if trialSpawnerRuntimeFromEntity(entity) != nil {
			b.Fatal("expected nil")
		}
	}
}

func BenchmarkR2208TrialSpawnerPersistPopulated(b *testing.B) {
	entity := world.BlockEntity{
		TrialSpawnerActive:   true,
		TrialSpawnerOminous:  true,
		TrialSpawnerCooldown: 50,
		TrialSpawnerMobIDs:   []int32{1, 2, 3},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if trialSpawnerRuntimeFromEntity(entity) == nil {
			b.Fatal("expected non-nil")
		}
	}
}

func BenchmarkR2208VaultPersistEmpty(b *testing.B) {
	entity := world.BlockEntity{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if vaultRuntimeFromEntity(entity) != nil {
			b.Fatal("expected nil")
		}
	}
}

func BenchmarkR2208VaultStateLookup(b *testing.B) {
	start, _, ok := vaultStateRange()
	if !ok {
		b.Skip("vault state range unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, isVault := vaultStateOf(start + uint16(i&31))
		if !isVault {
			b.Fatal("expected vault state")
		}
	}
}

func BenchmarkR2208CreakingHeartStateLookup(b *testing.B) {
	r := r1609CreakingHeartStateRange()
	if !r.valid {
		b.Skip("creaking heart state range unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state := r.start + uint16(i%18)
		if !isCreakingHeartState(state) {
			b.Fatal("expected creaking heart")
		}
		if _, ok := creakingHeartStateOf(state); !ok {
			b.Fatal("expected state value")
		}
	}
}

func BenchmarkR2208LootTableRoll(b *testing.B) {
	table, err := parseLootTable([]byte(`{
		"type": "minecraft:chest",
		"pools": [
			{
				"rolls": {"type": "minecraft:uniform", "min": 2, "max": 4},
				"entries": [
					{"type": "minecraft:item", "name": "minecraft:diamond", "weight": 2, "functions": [{"function": "minecraft:set_count", "count": {"type": "minecraft:uniform", "min": 1, "max": 3}}]},
					{"type": "minecraft:item", "name": "minecraft:emerald", "weight": 5, "functions": [{"function": "minecraft:set_count", "count": 2}]},
					{"type": "minecraft:item", "name": "minecraft:iron_ingot", "weight": 10},
					{"type": "minecraft:item", "name": "minecraft:gold_ingot", "weight": 6},
					{"type": "minecraft:empty", "weight": 4}
				]
			},
			{
				"rolls": 1,
				"entries": [
					{
						"type": "minecraft:alternatives",
						"children": [
							{"type": "minecraft:item", "name": "minecraft:apple", "conditions": [{"condition": "minecraft:killed_by_player"}]},
							{"type": "minecraft:item", "name": "minecraft:bread"}
						]
					}
				]
			}
		]
	}`))
	if err != nil {
		b.Fatal(err)
	}
	s := &Server{}
	s.randState.Store(123456789)
	ctx := lootRollContext{KilledByPlayer: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		drops := rollLootTable(s, table, ctx)
		if len(drops) == 0 {
			b.Fatal("expected drops")
		}
	}
}

func BenchmarkR2208LootEnchantCandidates(b *testing.B) {
	id, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		b.Skip("diamond_sword unavailable")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cands := lootEnchantCandidates(nil, false, id, true)
		if len(cands) == 0 {
			b.Fatal("expected candidates")
		}
	}
}

func BenchmarkR2208PredicateEval(b *testing.B) {
	s := &Server{}
	s.worldAge.Store(14000)
	raw := json.RawMessage(`{
		"condition": "minecraft:all_of",
		"terms": [
			{"condition": "minecraft:time_check", "value": {"min": 12000, "max": 23000}},
			{"condition": "minecraft:random_chance", "chance": 1.0},
			{"condition": "minecraft:weather_check", "raining": false},
			{"condition": "minecraft:entity_properties", "predicate": {"type": "minecraft:player"}}
		]
	}`)
	source := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok, err := s.evaluatePredicateJSON(raw, nil, source)
		if err != nil || !ok {
			// entity_properties may not match nil actor; just bench evaluation path
		}
	}
}

func BenchmarkR2208DatapackRecipeParse(b *testing.B) {
	shapedJSON := []byte(`{
		"type": "minecraft:crafting_shaped",
		"pattern": ["DDD", " S ", " S "],
		"key": {"D": "minecraft:diamond", "S": {"item": "minecraft:stick"}},
		"result": {"id": "minecraft:diamond_pickaxe", "count": 1}
	}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		shaped := make(map[string]registry.ShapedRecipe, 1)
		shapeless := make(map[string]registry.ShapelessRecipe, 1)
		cooking := make(map[string]registry.CookingRecipe, 1)
		if err := parseDatapackRecipeJSON("test:pick", shapedJSON, shaped, shapeless, cooking); err != nil {
			b.Fatal(err)
		}
		if len(shaped) != 1 {
			b.Fatal("expected 1 recipe")
		}
	}
}

func BenchmarkR2208LootRollSimpleItem(b *testing.B) {
	table, err := parseLootTable([]byte(`{
		"pools": [{"rolls": 3, "entries": [{"type": "minecraft:item", "name": "minecraft:stone"}]}]
	}`))
	if err != nil {
		b.Fatal(err)
	}
	s := &Server{}
	s.randState.Store(42)
	ctx := lootRollContext{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		drops := rollLootTable(s, table, ctx)
		if len(drops) != 3 || drops[0].ItemID == item.Empty().ItemID {
			b.Fatal("unexpected drop")
		}
	}
}
