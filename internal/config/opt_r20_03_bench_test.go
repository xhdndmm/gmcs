package config

import (
	"testing"
)

func BenchmarkR2003ConfigValidate(b *testing.B) {
	cfg := Default()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := cfg.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2003StringListUnmarshalSingle(b *testing.B) {
	data := []byte(`"minecraft:diamond_sword"`)
	var list StringList
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := list.UnmarshalJSON(data); err != nil {
			b.Fatal(err)
		}
	}
}
