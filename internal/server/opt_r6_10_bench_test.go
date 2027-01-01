package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR6_10_GameRuleLookup(b *testing.B) {
	var rules gameRuleState
	rules.reset()
	names := []string{
		"keep_inventory",
		"minecraft:keep_inventory",
		"random_tick_speed",
		"minecraft:random_tick_speed",
		"spawn_mobs",
		"minecraft:max_command_sequence_length",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = rules.get(names[i%len(names)])
	}
}

func BenchmarkR6_10_GameRuleRaw(b *testing.B) {
	var rules gameRuleState
	rules.reset()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rules.raw()
	}
}

func BenchmarkR6_10_ProtectionEPF(b *testing.B) {
	player := &session{}
	ids := enchants()
	helmID, _ := registry.ItemID("minecraft:diamond_helmet")
	chestID, _ := registry.ItemID("minecraft:diamond_chestplate")
	legsID, _ := registry.ItemID("minecraft:diamond_leggings")
	bootsID, _ := registry.ItemID("minecraft:diamond_boots")
	if helmID > 0 && ids.protection >= 0 {
		h := (item.Stack{ItemID: helmID, Count: 1}).WithEnchantment(ids.protection, 2)
		c := (item.Stack{ItemID: chestID, Count: 1}).WithEnchantment(ids.protection, 2)
		l := (item.Stack{ItemID: legsID, Count: 1}).WithEnchantment(ids.protection, 2)
		bt := (item.Stack{ItemID: bootsID, Count: 1}).WithEnchantment(ids.protection, 2)
		if ids.featherFalling >= 0 {
			bt = bt.WithEnchantment(ids.featherFalling, 2)
		}
		player.inventory.Set(item.SlotHead, h)
		player.inventory.Set(item.SlotChest, c)
		player.inventory.Set(item.SlotLegs, l)
		player.inventory.Set(item.SlotFeet, bt)
	}
	dmgType, _ := registry.SyncEntryID("minecraft:damage_type", "minecraft:fall")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = player.protectionEPF(dmgType)
	}
}

func newBenchServerWithPlayers(n int) (*Server, *session) {
	s := &Server{}
	s.players = make(map[[16]byte]*session, n)
	var first *session
	for i := 0; i < n; i++ {
		var uuid [16]byte
		uuid[15] = byte(i + 1)
		p := &session{
			server: s,
			uuid:   uuid,
			name:   fmt.Sprintf("Player%02d", n-i),
		}
		p.joined.Store(true)
		p.setPlayerPosition(float64(i*3), 64, float64(i*2), 0, 0)
		p.setDimension(world.DimensionOverworld)
		s.players[uuid] = p
		if i == 0 {
			first = p
		}
	}
	return s, first
}

func BenchmarkR6_10_ResolveTargetsNearest(b *testing.B) {
	s, src := newBenchServerWithPlayers(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.resolveCommandTargets(src, "@a[sort=nearest]")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR6_10_ResolveTargetsP(b *testing.B) {
	s, src := newBenchServerWithPlayers(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.resolveCommandTargets(src, "@p")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR6_10_ResolveTargetsDefaultSort(b *testing.B) {
	s, src := newBenchServerWithPlayers(32)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.resolveCommandTargets(src, "@a")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR6_10_PredicateJSONNumber(b *testing.B) {
	raws := []json.RawMessage{
		json.RawMessage(`42`),
		json.RawMessage(`3.14159`),
		json.RawMessage(`-12.5`),
		json.RawMessage(`true`),
		json.RawMessage(`{"min":1,"max":10}`),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = predicateJSONNumber(raws[i%len(raws)])
	}
}

func BenchmarkR6_10_PredicateLookup(b *testing.B) {
	s := &Server{
		predicatesLoaded: true,
		predicates: map[string]json.RawMessage{
			"minecraft:test_pred": json.RawMessage(`{"condition":"minecraft:weather_check","raining":true}`),
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.predicateJSON("minecraft:test_pred")
	}
}

func BenchmarkR6_10_TellrawEncode(b *testing.B) {
	comp := map[string]any{
		"text":  "Header",
		"color": "gold",
		"bold":  true,
		"extra": []any{
			" one ",
			" two ",
			" three ",
			map[string]any{"text": "four", "color": "green"},
			" five ",
			map[string]any{"text": "six", "italic": true},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := appendTellrawValue(nil, comp, true)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR6_10_AdvancementCriteriaForTrigger(b *testing.B) {
	s := &Server{}
	_ = s.registerAdvancementJSON("test:enter", []byte(`{"criteria":{"c":{"trigger":"minecraft:enter_block","conditions":{"block":"minecraft:stone"}}}}`))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.advancementCriteriaForTrigger(advancementTriggerEnterBlockName)
	}
}

func BenchmarkR6_10_AdvancementPositionPredicate(b *testing.B) {
	raw := json.RawMessage(`{"x":{"min":0,"max":100},"y":{"min":60,"max":80},"z":{"min":-50,"max":50}}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = advancementPositionPredicateMatches(raw, 50, 64, 10)
	}
}

func BenchmarkR6_10_AdvancementTriggerKillEntity(b *testing.B) {
	s := &Server{}
	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("test:adv_%02d", i)
		trig := "minecraft:enter_block"
		if i == 5 || i == 15 {
			trig = "minecraft:player_killed_entity"
		}
		_ = s.registerAdvancementJSON(id, []byte(fmt.Sprintf(`{"criteria":{"c":{"trigger":"%s","conditions":{}}}}`, trig)))
	}
	p := &session{server: s, name: "Steve"}
	p.advancementProgress = map[string]map[string]bool{
		"test:adv_05": {"c": true},
		"test:adv_15": {"c": true},
	}
	p.stateMu.Lock()
	p.advancementPosition.snapshotSent = true
	p.stateMu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		advancementTriggerKillEntity(s, p, "minecraft:zombie")
	}
}
