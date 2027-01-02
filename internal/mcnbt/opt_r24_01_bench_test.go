package mcnbt

import (
	"testing"
)

func buildR2401SampleCompound() Compound {
	ints := make([]int32, 64)
	longs := make([]int64, 64)
	for i := range ints {
		ints[i] = int32(i*37 - 100)
	}
	for i := range longs {
		longs[i] = int64(i)*123456789 - 987654321
	}
	return Compound{
		"DataVersion": int32(4189),
		"LevelName":   "world_r24_bench",
		"Time":        int64(1234567890),
		"DayTime":     int64(6000),
		"raining":     int8(0),
		"thundering":  int8(0),
		"hardcore":    int8(0),
		"SpawnX":      int32(0),
		"SpawnY":      int32(64),
		"SpawnZ":      int32(0),
		"SpawnAngle":  float32(0.5),
		"BorderSize":  float64(59999968.0),
		"IntArray":    ints,
		"LongArray":   longs,
		"ByteArray":   []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		"Player": Compound{
			"Dimension": "minecraft:overworld",
			"Health":    float32(20.0),
			"foodLevel": int32(20),
			"Pos":       []any{float64(1.5), float64(64.0), float64(-3.25)},
			"Rotation":  []any{float32(90.0), float32(0.0)},
			"Tags":      []string{"builder", "explorer", "admin"},
		},
		"Items": []Compound{
			{"id": "minecraft:stone", "count": int32(64), "Slot": int8(0)},
			{"id": "minecraft:diamond_sword", "count": int32(1), "Slot": int8(1)},
			{"id": "minecraft:torch", "count": int32(32), "Slot": int8(2)},
			{"id": "minecraft:cooked_beef", "count": int32(16), "Slot": int8(3)},
		},
	}
}

func BenchmarkR2401EncodeRaw(b *testing.B) {
	root := buildR2401SampleCompound()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EncodeRaw(root); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2401EncodeNetwork(b *testing.B) {
	root := buildR2401SampleCompound()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EncodeNetwork(root); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2401DecodeRaw(b *testing.B) {
	root := buildR2401SampleCompound()
	raw, err := EncodeRaw(root)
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

func BenchmarkR2401DecodeNetwork(b *testing.B) {
	root := buildR2401SampleCompound()
	raw, err := EncodeNetwork(root)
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

func BenchmarkR2401EncodeGzip(b *testing.B) {
	root := buildR2401SampleCompound()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Encode(root); err != nil {
			b.Fatal(err)
		}
	}
}
