//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR1310_MobPickItemNameLookup(b *testing.B) {
	b.ReportAllocs()
	var sink string
	n := len(r1310MobPickItemNames)
	if n == 0 {
		b.Fatal("r1310MobPickItemNames empty")
	}
	for i := 0; i < b.N; i++ {
		sink = r1310MobPickItemNames[i%n]
	}
	_ = sink
}

func BenchmarkOptR1310_WithinPickReach(b *testing.B) {
	b.ReportAllocs()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = r1310WithinPickReach(3.0, 65.0, 4.0, 0.0, 65.62, 0.0)
	}
	_ = sink
}

func BenchmarkOptR1310_EggStackCache(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		stack, ok := r1310EggStack()
		if !ok || stack.IsEmpty() {
			b.Fatal("expected cached egg stack")
		}
	}
}

func BenchmarkOptR1310_RareScanCacheClear(b *testing.B) {
	b.ReportAllocs()
	m := make(map[rareScanKey]*rareScanEntry, 64)
	for i := 0; i < b.N; i++ {
		for j := 0; j < 16; j++ {
			k := rareScanKey{kind: rareScanIronGolemPumpkin, dim: world.DimensionOverworld, pos: world.ChunkPos{X: j, Z: 0}}
			m[k] = &rareScanEntry{rev: uint64(i)}
		}
		clear(m)
	}
}
