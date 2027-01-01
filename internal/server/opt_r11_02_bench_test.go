package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func BenchmarkOptR1102_ScoreboardDisplayFromJSON(b *testing.B) {
	inputs := []string{
		`{"text":"Kills"}`,
		`{"text":"Score","color":"gold"}`,
		"PlainName",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayFromJSON(inputs[i%len(inputs)])
	}
}

func BenchmarkOptR1102_SortStoredStats(b *testing.B) {
	base := make([]storedStat, 64)
	for i := range base {
		base[i] = storedStat{
			Category: fmt.Sprintf("cat_%02d", (63-i)%8),
			Stat:     fmt.Sprintf("minecraft:stat_%02d", 63-i),
			Value:    int32(i + 1),
		}
	}
	work := make([]storedStat, len(base))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(work, base)
		sortStoredStats(work)
	}
}

func BenchmarkOptR1102_VanillaCriterionCompleted(b *testing.B) {
	raws := []json.RawMessage{
		json.RawMessage(`"2026-01-01 12:00:00 +0000"`),
		json.RawMessage(`null`),
		json.RawMessage(`{"achieved":true}`),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = vanillaCriterionCompleted(raws[i%len(raws)])
	}
}

func BenchmarkOptR1102_ExpandDialogTemplate(b *testing.B) {
	tmpl := "give $(player) $(item) $(count)"
	vals := map[string]string{
		"player": "Steve",
		"item":   "minecraft:diamond",
		"count":  "16",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = expandDialogTemplate(tmpl, vals)
	}
}

func BenchmarkOptR1102_IsDamageClause(b *testing.B) {
	inputs := []string{"at", "AT", "by", "from", "minecraft:generic"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isDamageClause(inputs[i%len(inputs)])
	}
}

func BenchmarkOptR1102_BossBarParseBool(b *testing.B) {
	inputs := []string{"true", "TRUE", "false", "FALSE", "other"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseBool(inputs[i%len(inputs)])
	}
}

func BenchmarkOptR1102_IsZipDatapackFile(b *testing.B) {
	inputs := []string{"my_pack.zip", "MY_PACK.ZIP", "my_pack_dir", "a.json"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isZipDatapackFile(inputs[i%len(inputs)])
	}
}

func BenchmarkOptR1102_ItemReplaceEntitySlot(b *testing.B) {
	p := &session{}
	slots := []string{"weapon.mainhand", "WEAPON.OFFHAND", "armor.head", "armor.chest", "hotbar.0", "inventory.5"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = itemReplaceEntitySlot(p, slots[i%len(slots)])
	}
}

func BenchmarkOptR1102_EncodeDialogInlineNBT(b *testing.B) {
	def := dialogDefinition{
		ID:          "minecraft:test_dialog",
		Type:        dialogTypeNotice,
		Title:       json.RawMessage(`"Server Notice"`),
		AfterAction: "close",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = encodeDialogInlineNBT(def)
	}
}

func BenchmarkOptR1102_ConsoleSeed(b *testing.B) {
	s := &Server{}
	s.config.WorldSeed = 1234567890123456789
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = s.ExecuteConsoleCommand("seed")
	}
}

func BenchmarkOptR1102_StopwatchQuery(b *testing.B) {
	base := time.Unix(1700000000, 0)
	s := &Server{
		stopwatches: map[string]time.Time{
			"minecraft:run": base,
		},
		stopwatchNow: func() time.Time {
			return base.Add(12345 * time.Millisecond)
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = s.evaluateExecuteStopwatch("minecraft:run", "10..20")
	}
}
