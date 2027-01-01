package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func BenchmarkOptR1202_SplitCommandTokens(b *testing.B) {
	line := `/attribute Alice minecraft:max_health modifier add 123e4567-e89b-12d3-a456-426614174000 boost 2.5 add_value`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		toks, err := splitCommandTokens(line)
		if err != nil || len(toks) != 9 {
			b.Fatalf("unexpected result: len=%d err=%v", len(toks), err)
		}
	}
}

func BenchmarkOptR1202_SplitCommandTokensWithOffsets(b *testing.B) {
	line := `/execute as @a at @s run tellraw @s {"text":"hello world"}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		toks, err := splitCommandTokensWithOffsets(line)
		if err != nil || len(toks) != 9 {
			b.Fatalf("unexpected result: len=%d err=%v", len(toks), err)
		}
	}
}

func BenchmarkOptR1202_ParseCommandPosition(b *testing.B) {
	src := commandSource{x: 100.5, y: 64.0, z: -200.25, yaw: 45, pitch: -15}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := parseCommandPositionFrom(src, "~10.5", "65", "~-3.25"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1202_ParseSpreadCoordinate(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseSpreadCoordinate(100.5, "~-42.5"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1202_SpreadEntitiesGroupsNoTeams(b *testing.B) {
	s := &Server{}
	targets := make([]commandEntity, 32)
	for i := range targets {
		targets[i] = commandEntity{kind: commandEntityPlayer, name: "P"}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		groups := s.spreadEntitiesGroups(targets, false)
		if len(groups) != 32 {
			b.Fatalf("unexpected group count: %d", len(groups))
		}
	}
}

func BenchmarkOptR1202_ParsePackMeta(b *testing.B) {
	data := []byte(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":"Example pack"}}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		meta, err := ParsePackMeta(data)
		if err != nil || !meta.HasRange {
			b.Fatalf("unexpected result: err=%v meta=%+v", err, meta)
		}
	}
}

func BenchmarkOptR1202_ParsePlaySoundLevels(b *testing.B) {
	fields := []string{"1.0", "1.2", "0.25"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := parsePlaySoundLevels(fields); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1202_RandomDraw(b *testing.B) {
	cfg := config.Default()
	cfg.WorldSeed = 42
	s := &Server{config: cfg}
	p := &session{server: s, name: "Bench", writer: io.Discard, system: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := s.handleRandomCommand(p, "VALUE 1..100")
		if !res.success {
			b.Fatal("expected success")
		}
	}
}

func BenchmarkOptR1202_AttributeCommandGet(b *testing.B) {
	cfg := config.Default()
	s := &Server{
		config:  cfg,
		players: make(map[[16]byte]*session),
	}
	p := &session{server: s, name: "Alice", uuid: [16]byte{1}, writer: io.Discard}
	p.markJoined()
	s.players[p.uuid] = p
	src := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handleAttributeCommand(p, src, "Alice MINECRAFT:max_health GET")
	}
}

func BenchmarkOptR1202_LootCommandUsage(b *testing.B) {
	p := &session{name: "Alice", writer: io.Discard, system: true}
	s := &Server{}
	src := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handleLootCommand(p, src, "GIVE @s")
	}
}

func BenchmarkOptR1202_PlaceCommandUsage(b *testing.B) {
	p := &session{name: "Alice", writer: io.Discard, system: true}
	s := &Server{}
	src := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handlePlaceCommand(p, src, "FEATURE minecraft:oak_tree 1 2")
	}
}
