//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

func BenchmarkR2201FarmlandMoisture(b *testing.B) {
	state, ok := FarmlandStateWithMoisture(5)
	if !ok {
		b.Fatal("farmland state missing")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m, ok := FarmlandMoisture(state)
		if !ok || m != 5 {
			b.Fatalf("got %d %v", m, ok)
		}
	}
}

func BenchmarkR2201AnvilDamageNext(b *testing.B) {
	state, ok := BlockStateWithProps("minecraft:anvil", map[string]string{"facing": "north"})
	if !ok {
		b.Fatal("anvil state missing")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, ok := AnvilDamageNext(state)
		if !ok {
			b.Fatal("expected ok")
		}
	}
}

func BenchmarkR2201StateWithPropsWall(b *testing.B) {
	props := map[string]string{"up": "true", "north": "low"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, ok := StateWithProps("minecraft:cobblestone_wall", props)
		if !ok {
			b.Fatal("expected ok")
		}
	}
}

func BenchmarkR2201BlockTagContains(b *testing.B) {
	state, err := BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatal("stone state missing")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !BlockTagContains("minecraft:mineable/pickaxe", state) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR2201BlockNameInTag(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !BlockNameInTag("minecraft:mineable/pickaxe", "minecraft:stone") {
			b.Fatal("expected match")
		}
	}
}
