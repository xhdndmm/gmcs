package mcnbt

import "testing"

func makeBenchCompound() Compound {
	return Compound{
		"DataVersion": int32(4189),
		"Name":        "minecraft:diamond_sword",
		"Count":       int8(1),
		"Pos":         []any{float64(10.5), float64(64.0), float64(-22.25)},
		"Flags":       int64(0x123456789abcdef),
		"Health":      float32(20.0),
		"Tag": Compound{
			"Damage":      int32(12),
			"RepairCost":  int32(3),
			"Unbreakable": int8(0),
			"display": Compound{
				"Name": "Excalibur",
				"Lore": []string{"First line", "Second line", "Third line"},
			},
			"Enchantments": []Compound{
				{"id": "minecraft:sharpness", "lvl": int16(5)},
				{"id": "minecraft:unbreaking", "lvl": int16(3)},
				{"id": "minecraft:mending", "lvl": int16(1)},
			},
		},
		"Chunks": []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		"States": []int64{100, 200, 300, 400, 500, 600, 700, 800},
		"Bytes":  []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
	}
}

func BenchmarkEncode(b *testing.B) {
	c := makeBenchCompound()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Encode(c); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	raw, err := Encode(makeBenchCompound())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Decode(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeRaw(b *testing.B) {
	c := makeBenchCompound()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := EncodeRaw(c); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeRaw(b *testing.B) {
	raw, err := EncodeRaw(makeBenchCompound())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Decode(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeNetwork(b *testing.B) {
	c := makeBenchCompound()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := EncodeNetwork(c); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeNetwork(b *testing.B) {
	raw, err := EncodeNetwork(makeBenchCompound())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeNetwork(raw); err != nil {
			b.Fatal(err)
		}
	}
}
