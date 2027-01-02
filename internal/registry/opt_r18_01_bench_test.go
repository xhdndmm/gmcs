package registry

import (
	"encoding/json"
	"testing"
)

func BenchmarkR1801ParseRecipeResultComponents(b *testing.B) {
	raw := json.RawMessage(`{"minecraft:custom_name":{"text":"Excalibur"},"minecraft:damage":5,"minecraft:dyed_color":{"rgb":16711680},"minecraft:enchantments":{"levels":{"minecraft:sharpness":5,"minecraft:unbreaking":3}}}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseRecipeResultComponents(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1801ParseRecipeResultComponentsSingle(b *testing.B) {
	raw := json.RawMessage(`{"minecraft:damage":12}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseRecipeResultComponents(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1801FireFlammability(b *testing.B) {
	var states [8]uint16
	for i := range states {
		states[i] = uint16(i * 100)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		e, f := FireFlammability(states[i&7])
		sink += e + f
	}
	_ = sink
}
