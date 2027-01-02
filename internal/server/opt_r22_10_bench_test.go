package server

import (
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR2210ExecuteCondition(b *testing.B) {
	stoneState, err := registry.BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatalf("stone state: %v", err)
	}
	b.Run("BlockStateMatchesSpec", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if ok, err := commandBlockStateMatchesSpec(stoneState, "minecraft:stone"); err != nil || !ok {
				b.Fatalf("unexpected result: ok=%v err=%v", ok, err)
			}
		}
	})
	b.Run("ParseCommandScoresFilter", func(b *testing.B) {
		b.ReportAllocs()
		const expr = "{kills=5..20,deaths=..3,coins=100..,rank=1}"
		for i := 0; i < b.N; i++ {
			m, ok := parseCommandScoresFilter(expr)
			if !ok || len(m) != 4 {
				b.Fatalf("unexpected result: ok=%v len=%d", ok, len(m))
			}
		}
	})
	b.Run("ScoreboardRangeContains", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !scoreboardRangeContains("5..20", 12) {
				b.Fatal("expected match")
			}
		}
	})
	b.Run("ExecuteMobEquipmentSlot", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, ok := executeMobEquipmentSlot("Weapon.Mainhand"); !ok {
				b.Fatal("expected ok")
			}
		}
	})
}

func BenchmarkR2210Scoreboard(b *testing.B) {
	s := &Server{
		objectives: map[string]*scoreboardObjective{
			"pts": {name: "pts", criteria: "dummy", display: "Points"},
			"src": {name: "src", criteria: "dummy", display: "Source"},
		},
		scores: map[string]map[string]int32{
			"pts": {},
			"src": {"p0": 3},
		},
	}
	for i := 0; i < 64; i++ {
		name := fmt.Sprintf("p%d", i)
		s.scores["pts"][name] = int32(i)
	}
	b.Run("ObjectivesList", func(b *testing.B) {
		p := &session{name: "tester", writer: io.Discard}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			s.handleScoreboardObjectives(p, "objectives list", []string{"list"})
		}
	})
	b.Run("PlayersList", func(b *testing.B) {
		p := &session{name: "tester", writer: io.Discard}
		src := commandSource{dim: world.DimensionOverworld}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			s.handleScoreboardPlayers(p, src, []string{"list"})
		}
	})
}

func BenchmarkR2210Setblock(b *testing.B) {
	b.Run("ParseBlockStateSpecBare", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := parseBlockStateSpec("stone"); err != nil {
				b.Fatalf("parse failed: %v", err)
			}
		}
	})
	b.Run("ParseCommandBlockFilter", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := parseCommandBlockFilter("minecraft:oak_log[axis=x]"); err != nil {
				b.Fatalf("parse failed: %v", err)
			}
		}
	})
	b.Run("FormatBlockProps", func(b *testing.B) {
		props := map[string]string{"facing": "north", "half": "bottom", "open": "false", "waterlogged": "false"}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = formatBlockProps(props)
		}
	})
}

func BenchmarkR2210Fill(b *testing.B) {
	b.Run("SplitFillArgs", func(b *testing.B) {
		const raw = "0 64 0 15 67 15 minecraft:oak_log[axis=y] replace #minecraft:logs strict"
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			args, err := splitFillArgs(raw)
			if err != nil || len(args) != 10 {
				b.Fatalf("unexpected args: len=%d err=%v", len(args), err)
			}
		}
	})
}

func BenchmarkR2210Targets(b *testing.B) {
	s := &Server{}
	players := make([]*session, 32)
	for i := range players {
		p := &session{
			name: fmt.Sprintf("Player%02d", i),
		}
		p.pose.Store(&playerPose{
			dim: world.DimensionOverworld,
			x:   float64(i * 3),
			y:   64,
			z:   float64(i * 2),
		})
		p.joined.Store(true)
		players[i] = p
	}
	s.players = make(map[[16]byte]*session, len(players))
	for i, p := range players {
		var u [16]byte
		u[0] = byte(i + 1)
		p.uuid = u
		s.players[u] = p
	}
	src := commandSource{dim: world.DimensionOverworld, x: 10, y: 64, z: 10}

	b.Run("ResolveAllSortNearest", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			res, err := s.resolveCommandTargetsFrom(players[0], src, "@a[sort=nearest]")
			if err != nil || len(res) != len(players) {
				b.Fatalf("unexpected: len=%d err=%v", len(res), err)
			}
		}
	})
	b.Run("ResolveAllSortName", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			res, err := s.resolveCommandTargetsFrom(players[0], src, "@a")
			if err != nil || len(res) != len(players) {
				b.Fatalf("unexpected: len=%d err=%v", len(res), err)
			}
		}
	})
	b.Run("ParseSelectorDistance", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, _, err := parseSelectorDistance("2.5..18.75"); err != nil {
				b.Fatalf("err: %v", err)
			}
		}
	})
}

func BenchmarkR2210CommandState(b *testing.B) {
	dir := b.TempDir()
	s := &Server{
		config: config.Config{WorldDir: filepath.Join(dir, "world")},
		objectives: map[string]*scoreboardObjective{
			"kills": {name: "kills", criteria: "dummy", display: "Kills"},
		},
		scores: map[string]map[string]int32{
			"kills": {"a": 1, "b": 2, "c": 3, "d": 4},
		},
		entityTags: map[[16]byte][]string{},
	}
	for i := 0; i < 32; i++ {
		var u [16]byte
		u[0] = byte(i)
		u[15] = byte(i ^ 0x5a)
		s.entityTags[u] = []string{"t1", "t2"}
	}
	if err := s.saveCommandState(); err != nil {
		b.Fatalf("saveCommandState failed: %v", err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst := &Server{config: config.Config{WorldDir: s.config.WorldDir}}
		if err := dst.loadCommandState(); err != nil {
			b.Fatalf("loadCommandState failed: %v", err)
		}
	}
}
