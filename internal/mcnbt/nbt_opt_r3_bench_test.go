//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package mcnbt

import "testing"

func benchCompound() Compound {
	return Compound{
		"name":   "minecraft:diamond_sword",
		"count":  int32(1),
		"damage": int32(42),
		"tag": Compound{
			"Unbreakable": int8(1),
			"RepairCost":  int32(3),
			"CustomName":  `{"text":"Excalibur"}`,
		},
		"pos": []int32{10, 64, -20},
	}
}

func BenchmarkEncodeRawOptR3(b *testing.B) {
	c := benchCompound()
	b.ReportAllocs()
	for b.Loop() {
		out, err := EncodeRaw(c)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkEncodeNetworkOptR3(b *testing.B) {
	c := benchCompound()
	b.ReportAllocs()
	for b.Loop() {
		out, err := EncodeNetwork(c)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkDecodeGzipOptR3(b *testing.B) {
	raw, err := Encode(benchCompound())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		got, err := Decode(raw)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) == 0 {
			b.Fatal("empty")
		}
	}
}
