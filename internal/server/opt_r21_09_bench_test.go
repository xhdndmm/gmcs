package server

import (
	"fmt"
	"testing"
)

func r2109BuildAdvancementEntries(n int) map[string]*advancement {
	entries := make(map[string]*advancement, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("minecraft:bench/adv_%03d", i)
		entries[id] = &advancement{
			ID: id,
			Criteria: map[string]advancementCriterion{
				"crit_c": {Trigger: "minecraft:player_killed_entity"},
				"crit_a": {Trigger: "minecraft:inventory_changed"},
				"crit_b": {Trigger: "minecraft:location"},
			},
		}
	}
	return entries
}

func BenchmarkR2109AdvancementCriteriaForTrigger(b *testing.B) {
	entries := r2109BuildAdvancementEntries(64)
	s := &Server{
		advancements: advancementRegistry{
			entries:   entries,
			byTrigger: indexAdvancementCriteria(entries),
			loaded:    true,
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			refs := s.advancementCriteriaForTrigger("minecraft:player_killed_entity")
			if len(refs) == 0 {
				b.Fatal("expected trigger refs")
			}
		}
	})
}

func BenchmarkR2109IndexAdvancementCriteria(b *testing.B) {
	entries := r2109BuildAdvancementEntries(128)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx := indexAdvancementCriteria(entries)
		if len(idx) == 0 {
			b.Fatal("expected indexed triggers")
		}
	}
}

func BenchmarkR2109MSMPBatchDispatch(b *testing.B) {
	s := &Server{
		bannedPlayers: map[string]string{
			"zoe":     "grief",
			"alice":   "spam",
			"charlie": "cheating",
			"bob":     "ban evade",
		},
		bannedIPs: map[string]string{
			"192.0.2.3": "abuse",
			"192.0.2.1": "spam",
			"192.0.2.2": "bot",
		},
	}
	payload := []byte(`[
		{"jsonrpc":"2.0","id":1,"method":"minecraft:bans"},
		{"jsonrpc":"2.0","id":2,"method":"minecraft:players"},
		{"jsonrpc":"2.0","id":3,"method":"minecraft:bans"},
		{"jsonrpc":"2.0","id":4,"method":"minecraft:players"}
	]`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp := s.dispatchMSMPPayload(payload)
		if len(resp) == 0 {
			b.Fatal("expected batch response")
		}
	}
}

func BenchmarkR2109SanitizeStoredStats(b *testing.B) {
	input := make([]storedStat, 64)
	for i := 0; i < len(input); i++ {
		input[i] = storedStat{
			Category: fmt.Sprintf("minecraft:cat_%02d", (len(input)-i)%8),
			Stat:     fmt.Sprintf("minecraft:stat_%03d", len(input)-i),
			Value:    int32(i + 1),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, _ := sanitizeStoredStats(input)
		if len(out) == 0 {
			b.Fatal("expected sanitized stats")
		}
	}
}

func BenchmarkR2109FormatStorageSNBT(b *testing.B) {
	data := map[string]any{
		"zeta":  int64(42),
		"alpha": "hello",
		"mid": map[string]any{
			"b": true,
			"a": float64(3.5),
			"c": []any{int32(1), int32(2), "three"},
		},
		"beta": "world",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := formatStorageSNBT(data)
		if len(s) == 0 {
			b.Fatal("expected SNBT output")
		}
	}
}
