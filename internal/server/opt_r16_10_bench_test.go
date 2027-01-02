package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/registry"
)

func BenchmarkR1610ParseBlockStateSpecBare(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseBlockStateSpec("minecraft:stone"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1610ParseBlockStateSpecProps(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseBlockStateSpec("oak_stairs[half=top,facing=east,shape=inner_left,waterlogged=true]"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1610ParseCommandBlockFilter(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseCommandBlockFilter("minecraft:oak_log[axis=x]"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1610CommandBlockStateMatchesSpec(b *testing.B) {
	state, err := registry.BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ok, err := commandBlockStateMatchesSpec(state, "minecraft:stone")
		if err != nil || !ok {
			b.Fatalf("match=%v err=%v", ok, err)
		}
	}
}

func BenchmarkR1610ParseCommandScoresFilter(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m, ok := parseCommandScoresFilter("{kills=1..5,deaths=0,phase=2..}")
		if !ok || len(m) != 3 {
			b.Fatalf("ok=%v len=%d", ok, len(m))
		}
	}
}

func BenchmarkR1610ScoreboardRangeContains(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !scoreboardRangeContains("10..50", 25) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR1610CommandArgumentRemainder(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := commandArgumentRemainder("objectives add kills dummy \"Total Kills\"", 4); got == "" {
			b.Fatal("expected remainder")
		}
	}
}

func BenchmarkR1610ValidateCommandPassengersList(b *testing.B) {
	raw := `[{id:"minecraft:zombie",Passengers:[{id:"minecraft:skeleton"}]}]`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rem := maxCommandPassengersTotal
		if err := validateCommandPassengersList(raw, 0, &rem); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1610CommandTeamMatches(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !commandTeamMatches("red", "red") || !commandTeamMatches("red", "!blue") {
			b.Fatal("unexpected mismatch")
		}
	}
}

func BenchmarkR1610TeamOptionParsers(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseTeamBool("true")
		_, _ = teamVisibilityID("hideForOtherTeams")
		_, _ = teamCollisionID("pushOtherTeams")
	}
}

func BenchmarkR1610ParseDatapackRecipeJSON(b *testing.B) {
	raw := []byte(`{"type":"minecraft:crafting_shaped","pattern":["DD"],"key":{"D":"minecraft:dirt"},"result":{"id":"minecraft:diamond","count":4}}`)
	shaped := make(map[string]registry.ShapedRecipe, 1)
	shapeless := make(map[string]registry.ShapelessRecipe, 1)
	cooking := make(map[string]registry.CookingRecipe, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := parseDatapackRecipeJSON("mycraft:dirt_to_diamond", raw, shaped, shapeless, cooking); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1610ParseRecipeIngredientSingle(b *testing.B) {
	raw := json.RawMessage(`"minecraft:dirt"`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ing := parseRecipeIngredient(raw)
		if len(ing) != 1 {
			b.Fatalf("len=%d", len(ing))
		}
	}
}
