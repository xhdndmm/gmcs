//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1609PredicateJSONNumber(b *testing.B) {
	inputs := []json.RawMessage{
		json.RawMessage(`0`),
		json.RawMessage(`42`),
		json.RawMessage(`-12345`),
		json.RawMessage(`true`),
		json.RawMessage(`false`),
		json.RawMessage(`3.14159`),
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		if v, ok := predicateJSONNumber(inputs[i%len(inputs)]); ok {
			sink += v
		}
	}
	_ = sink
}

func BenchmarkR1609PredicateWeatherCheck(b *testing.B) {
	s := &Server{}
	raw := json.RawMessage(`{"condition":"minecraft:weather_check","raining":false,"thundering":false}`)
	source := commandSource{dim: world.DimensionOverworld}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		ok, err := s.evaluatePredicateJSON(raw, nil, source)
		if err != nil {
			b.Fatal(err)
		}
		sink = sink || ok
	}
	_ = sink
}

func BenchmarkR1609VanillaPlayerDatItemRoundtrip(b *testing.B) {
	stored := playerItem{
		Slot:       0,
		Item:       "minecraft:diamond_sword",
		Count:      1,
		Damage:     12,
		RepairCost: 3,
		CustomName: `{"text":"Blade"}`,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		nbt := vanillaPlayerDatItemToNBT(stored)
		if _, ok := vanillaPlayerDatItemFromNBT(nbt); !ok {
			b.Fatal("unexpected roundtrip failure")
		}
	}
}

func BenchmarkR1609DisplayMetadataPacket(b *testing.B) {
	s := &Server{}
	d := newDisplayEntity(100, [16]byte{1, 2, 3}, world.DimensionOverworld, displayText, 0, 64, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pkt := s.displayMetadataPacket(d)
		if len(pkt) == 0 {
			b.Fatal("empty metadata packet")
		}
	}
}

func BenchmarkR1609CreakingHeartStateLookup(b *testing.B) {
	base := registry.BlockStateIDs[creakingHeartBlockName]
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		if isCreakingHeartState(base) {
			if st, ok := creakingHeartStateOf(base); ok {
				if next, ok := creakingHeartStateWith(base, (st+1)%3); ok {
					sink += int(next)
				}
			}
		}
	}
	_ = sink
}

func BenchmarkR1609TrialSpawnerStateLookup(b *testing.B) {
	base := registry.BlockStateIDs[trialSpawnerBlockName]
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		if ominous, phase, ok := trialSpawnerStateOf(base); ok {
			if next, ok := trialSpawnerStateWith(base, !ominous, (phase+1)%6); ok {
				sink += int(next)
			}
		}
	}
}

func BenchmarkR1609LeashTickEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickLeashes(nil)
	}
}
