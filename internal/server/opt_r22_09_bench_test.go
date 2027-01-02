package server

import (
	"testing"

	"gmcs/internal/mcnbt"
)

func BenchmarkR2209FormatUUIDHex(b *testing.B) {
	uuid := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	var sink string
	for b.Loop() {
		sink = r1509FormatUUIDHex(uuid)
	}
	_ = sink
}

func BenchmarkR2209MapPixelColor(b *testing.B) {
	var sink byte
	for b.Loop() {
		for state := uint16(1); state <= 64; state++ {
			sink ^= mapPixelColor(state, 64)
			sink ^= mapPixelColor(state, 110)
			sink ^= mapPixelColor(state, 20)
		}
	}
	_ = sink
}

func BenchmarkR2209TeamColorID(b *testing.B) {
	inputs := [...]string{"red", "dark_blue", "minecraft:gold", "light_purple", "reset", "invalid"}
	var sink int32
	for b.Loop() {
		for _, in := range inputs {
			c, _ := teamColorID(in)
			sink ^= c
		}
	}
	_ = sink
}

func BenchmarkR2209TeamMemberNames(b *testing.B) {
	team := newScoreboardTeam("red")
	for _, name := range []string{"zoe", "alice", "charlie", "bob", "eve", "mallory", "trent", "peggy"} {
		team.members[name] = struct{}{}
	}
	var sink int
	for b.Loop() {
		names := team.memberNames()
		sink += len(names)
	}
	_ = sink
}

func BenchmarkR2209ScoreboardCriteriaAutoObjectives(b *testing.B) {
	s := &Server{
		objectives: map[string]*scoreboardObjective{
			"hp":    {name: "hp", criteria: "health"},
			"food":  {name: "food", criteria: "minecraft:food"},
			"air":   {name: "air", criteria: "AIR"},
			"armor": {name: "armor", criteria: "armor"},
			"xp":    {name: "xp", criteria: "xp"},
			"lvl":   {name: "lvl", criteria: "level"},
			"dummy": {name: "dummy", criteria: "dummy"},
		},
	}
	var sink int
	for b.Loop() {
		objs := s.scoreboardAutoObjectives()
		sink += len(objs)
	}
	_ = sink
}

func BenchmarkR2209ScoreboardCriteriaApplyArray(b *testing.B) {
	s := &Server{
		scores: map[string]map[string]int32{
			"hp":   {"Steve": 20},
			"food": {"Steve": 20},
			"air":  {"Steve": 300},
		},
	}
	objs := map[string][]string{
		"health": {"hp"},
		"food":   {"food"},
		"air":    {"air"},
	}
	mask := r1410ScoreHealth | r1410ScoreFood | r1410ScoreAir
	vals := [6]int32{20, 20, 300, 0, 0, 0}
	for b.Loop() {
		s.r1410ApplyScoreboardCriteriaArray("Steve", mask, vals, objs)
	}
}

func BenchmarkR2209VanillaPlayerDatItemFromNBT(b *testing.B) {
	compound := mcnbt.Compound{
		"Slot":  int8(0),
		"id":    "minecraft:diamond_sword",
		"count": int32(1),
		"components": mcnbt.Compound{
			"minecraft:damage":      int32(42),
			"minecraft:repair_cost": int32(3),
			"minecraft:enchantments": mcnbt.Compound{
				"minecraft:sharpness":  int32(5),
				"minecraft:unbreaking": int32(3),
				"minecraft:mending":    int32(1),
			},
		},
	}
	var sink playerItem
	for b.Loop() {
		item, _ := vanillaPlayerDatItemFromNBT(compound)
		sink = item
	}
	_ = sink
}

func BenchmarkR2209ScoreboardDisplayJSON(b *testing.B) {
	var sink string
	for b.Loop() {
		sink = scoreboardDisplayJSON("Scoreboard Title")
		sink = scoreboardDisplayFromJSON(`{"text":"Scoreboard Title"}`)
	}
	_ = sink
}
