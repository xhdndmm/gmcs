package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2310BenchServer(b *testing.B) (*Server, *session) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin:4", "Mod:2"}
	s, err := newServer(cfg, world.FlatGenerator{})
	if err != nil {
		b.Fatalf("newServer failed: %v", err)
	}
	b.Cleanup(func() { _ = s.testWorld().Close() })
	p := &session{
		server: s,
		name:   "Admin",
		writer: io.Discard,
	}
	return s, p
}

func BenchmarkR2310CommandDispatch(b *testing.B) {
	s, p := newR2310BenchServer(b)
	src := commandSourceForSession(p)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handleCommandWithSource(p, p, src, "/scoreboard players set Admin bench_obj 42")
	}
}

func BenchmarkR2310CommandDataLookupPath(b *testing.B) {
	data := commandData{
		fields: []commandDataField{
			{key: "Pos", value: "[12.5d,64.0d,-30.25d]"},
			{key: "Health", value: "20.0f"},
			{key: "profile", value: "{name:\"Steve\",id:[I;1,2,3,4],properties:[{name:\"textures\",value:\"abc123\"},{name:\"extra\",value:\"xyz\"}]}"},
			{key: "Items", value: "[{Slot:0b,id:\"minecraft:stone\",count:64},{Slot:1b,id:\"minecraft:diamond_sword\",count:1}]"},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, ok, err := commandDataLookupPath(data, "profile.properties[0].value")
		if err != nil || !ok || v == "" {
			b.Fatalf("unexpected lookup result: v=%q ok=%v err=%v", v, ok, err)
		}
		v, ok, err = commandDataLookupPath(data, "Items[1].id")
		if err != nil || !ok || v == "" {
			b.Fatalf("unexpected lookup result: v=%q ok=%v err=%v", v, ok, err)
		}
	}
}

func BenchmarkR2310CommandDataArrayElement(b *testing.B) {
	arr := "[{Slot:0b,id:\"minecraft:stone\",count:64},{Slot:1b,id:\"minecraft:diamond_sword\",count:1},{Slot:2b,id:\"minecraft:dirt\",count:32},{Slot:3b,id:\"minecraft:oak_planks\",count:16}]"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		elem, ok := dataArrayElement(arr, 1)
		if !ok || elem == "" {
			b.Fatalf("dataArrayElement failed")
		}
	}
}

func BenchmarkR2310ExecuteCommand(b *testing.B) {
	s, p := newR2310BenchServer(b)
	src := commandSourceForSession(p)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.handleExecuteCommand(p, p, src, "positioned 10 64 20 align xyz anchored eyes run help")
	}
}

func BenchmarkR2310FunctionMacroExpand(b *testing.B) {
	args := map[string]string{
		"target": "Steve",
		"x":      "10",
		"y":      "64",
		"z":      "-20",
	}
	line := "$tp $(target) $(x) $(y) $(z)"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := expandFunctionMacroLine(line, args)
		if err != nil || out == "" {
			b.Fatalf("expandFunctionMacroLine failed: %v", err)
		}
	}
}

func BenchmarkR2310TellrawEncode(b *testing.B) {
	s, p := newR2310BenchServer(b)
	src := commandSourceForSession(p)
	comp := map[string]any{
		"text":  "Hello ",
		"color": "gold",
		"bold":  true,
		"extra": []any{
			map[string]any{"text": "World", "color": "green"},
			"!",
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resolved, err := s.resolveTellrawValue(comp, p, src, p)
		if err != nil {
			b.Fatalf("resolveTellrawValue failed: %v", err)
		}
		out, err := appendTellrawValue(nil, resolved, true)
		if err != nil || len(out) == 0 {
			b.Fatalf("appendTellrawValue failed: %v", err)
		}
	}
}

func BenchmarkR2310AdvancementNormalizeID(b *testing.B) {
	ids := []string{
		"minecraft:story/root",
		"minecraft:adventure/kill_a_mob",
		"story/mine_stone",
		"minecraft:nether/obtain_ancient_debris",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = normalizeAdvancementID(ids[i&3])
	}
}

func BenchmarkR2310EnchantDamage(b *testing.B) {
	s, p := newR2310BenchServer(b)
	ids := enchants()
	swordID := registry.ItemIDs["minecraft:diamond_sword"]
	chestID := registry.ItemIDs["minecraft:diamond_chestplate"]
	legsID := registry.ItemIDs["minecraft:diamond_leggings"]
	held := item.Stack{
		ItemID: swordID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: ids.sharpness, Level: 5},
			{ID: ids.smite, Level: 3},
		},
	}
	chest := item.Stack{
		ItemID: chestID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: ids.protection, Level: 4},
		},
	}
	legs := item.Stack{
		ItemID: legsID,
		Count:  1,
		Enchantments: []item.EnchantmentEntry{
			{ID: ids.protection, Level: 4},
			{ID: ids.fireProtection, Level: 2},
		},
	}
	p.inventory.Set(item.SlotChest, chest)
	p.inventory.Set(item.SlotLegs, legs)
	m := &mob{Kind: mobZombie}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.meleeEnchantDamage(held, m)
		_, _ = s.computePlayerDamage(p, 10.0, s.mobAttackDamageTypeID)
	}
}
