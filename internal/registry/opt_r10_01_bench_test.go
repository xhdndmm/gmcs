//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

func BenchmarkOptR1001_BlockHardness(b *testing.B) {
	stone, err := BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatal(err)
	}
	dirt, err := BlockStateID("minecraft:dirt")
	if err != nil {
		b.Fatal(err)
	}
	obsidian, err := BlockStateID("minecraft:obsidian")
	if err != nil {
		b.Fatal(err)
	}
	air, err := BlockStateID("minecraft:air")
	if err != nil {
		b.Fatal(err)
	}
	states := [4]uint16{stone, dirt, obsidian, air}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = BlockHardness(states[i&3])
	}
}
