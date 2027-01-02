package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

func BenchmarkR1510CommandByName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := commandByName("summon"); !ok {
			b.Fatal("missing summon")
		}
	}
}

func BenchmarkR1510RawCommandArgument(b *testing.B) {
	const line = "/summon minecraft:zombie ~ ~1 ~ {CustomName:\"a b\"}"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if rawCommandArgument(line) == "" {
			b.Fatal("empty arg")
		}
	}
}

func BenchmarkR1510LookupMobKind(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, ok := r1510LookupMobKind("minecraft:zombie"); !ok {
			b.Fatal("missing zombie")
		}
	}
}

func BenchmarkR1510SplitSummonFields(b *testing.B) {
	const line = `minecraft:zombie ~ ~1 ~ {CustomName:"a b",Health:20.0f}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		fields, err := splitSummonFields(line)
		if err != nil || len(fields) != 5 {
			b.Fatalf("unexpected: %v %d", err, len(fields))
		}
	}
}

func BenchmarkR1510CommandDataFull(b *testing.B) {
	d := commandData{
		fields: []commandDataField{
			{key: "id", value: `"minecraft:zombie"`},
			{key: "Health", value: "20"},
			{key: "Pos", value: "[0.000,64.000,0.000]"},
			{key: "Dimension", value: `"minecraft:overworld"`},
			{key: "NoAI", value: "0b"},
			{key: "Invulnerable", value: "0b"},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if len(d.full()) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkR1510FormatArmorStandPose(b *testing.B) {
	var pose [6][3]float32
	pose[0] = [3]float32{1, 2, 3}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if len(formatArmorStandPose(pose)) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkR1510FormatMobEquipmentEmpty(b *testing.B) {
	var eq [protocol.EquipmentSlotCount]item.Stack
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if formatMobEquipment(eq) != "{}" {
			b.Fatal("unexpected")
		}
	}
}

func BenchmarkR1510ParseFunctionFile(b *testing.B) {
	data := []byte("# comment\r\n/say hello\r\n\r\nexecute as @a run say hi\n# another\nfunction ns:sub\n")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		lines, err := parseFunctionFile(data)
		if err != nil || len(lines) != 3 {
			b.Fatalf("unexpected: %v %d", err, len(lines))
		}
	}
}

func BenchmarkR1510NormalizeFunctionID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if normalizeFunctionID("minecraft:tick") != "minecraft:tick" {
			b.Fatal("unexpected")
		}
	}
}

func BenchmarkR1510DragonNearbyPlayersEmpty(b *testing.B) {
	d := &dragonEntity{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if dragonNearbyPlayers(nil, d, nil, 64) != nil {
			b.Fatal("unexpected")
		}
	}
}
