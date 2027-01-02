package server

import (
	"bytes"
	"encoding/json"
	"testing"
)

func BenchmarkR1509FormatUUIDHex(b *testing.B) {
	uuid := [16]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1509FormatUUIDHex(uuid)
	}
}

func BenchmarkR1509DisplayRecordUnmarshalJSON(b *testing.B) {
	raw := []byte(`{"type":"text_display","uuid":"123456789abcdef01122334455667788","x":1.5,"y":64.0,"z":-2.5,"text":"hello","line_width":200,"background":1073741824,"text_opacity":255,"see_through":0,"billboard":3,"view_range":1.0}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var r displayRecord
		if err := json.Unmarshal(raw, &r); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1509PlayerJSONEncodePooled(b *testing.B) {
	pf := playerFile{
		Players: []playerRecord{
			{
				UUID:      "123456789abcdef01122334455667788",
				Name:      "PlayerOne",
				Dimension: "overworld",
				X:         12.5, Y: 64.0, Z: -48.25,
				Health: 20, Food: 20, Saturation: 5,
				GameMode: "survival",
			},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf := r1509PlayerJSONBufPool.Get().(*bytes.Buffer)
		buf.Reset()
		enc := json.NewEncoder(buf)
		enc.SetIndent("", "  ")
		if err := enc.Encode(pf); err != nil {
			b.Fatal(err)
		}
		r1509PlayerJSONBufPool.Put(buf)
	}
}

func BenchmarkR1509ScoreboardDisplayJSON(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayJSON("Kills Counter")
	}
}

func BenchmarkR1509ScoreboardDisplayFromJSON(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayFromJSON(`{"text":"Kills Counter"}`)
	}
}

func BenchmarkR1509ParseStoragePathCached(b *testing.B) {
	const p = "player.inventory[0].components.custom_data"
	if _, err := parseStoragePath(p); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseStoragePath(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1509FormatStorageSNBT(b *testing.B) {
	val := map[string]any{
		"name":  "minecraft:diamond_sword",
		"count": float64(1),
		"flag":  true,
		"meta": map[string]any{
			"damage": float64(12),
			"owner":  "Steve",
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = formatStorageSNBT(val)
	}
}

func BenchmarkR1509NoteInstrumentID(b *testing.B) {
	_ = r1509NoteInstrumentID(1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1509NoteInstrumentID(uint16(i & 255))
	}
}

func BenchmarkR1509NoteInstrumentIDFromName(b *testing.B) {
	_, _ = r1509NoteInstrumentIDFromName("minecraft:gold_block")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1509NoteInstrumentIDFromName("minecraft:gold_block")
	}
}
