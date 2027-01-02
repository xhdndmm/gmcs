//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func BenchmarkR1803DimensionLookups(b *testing.B) {
	dims := [...]Dimension{DimensionOverworld, DimensionNether, DimensionEnd}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d := dims[i%len(dims)]
		_ = d.MinY()
		_ = d.Height()
		_ = d.SectionCount()
		_ = d.HasSkyLight()
		_ = d.Name()
		_ = d.noiseSettingName()
	}
}

func BenchmarkR1803ParseDimension(b *testing.B) {
	names := [...]string{
		"overworld",
		"minecraft:overworld",
		"nether",
		"minecraft:the_nether",
		"end",
		"minecraft:THE_END",
		"invalid",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = ParseDimension(names[i%len(names)])
	}
}

func BenchmarkR1803RestoreMemorySnapshotUnchanged(b *testing.B) {
	w := &World{
		dimension: DimensionOverworld,
		chunks:    make(map[ChunkPos]*Chunk, 1),
		dirty:     make(map[ChunkPos]struct{}),
	}
	c := NewChunkDim(0, 0, DimensionOverworld)
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	snap := w.CaptureMemorySnapshot()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := w.RestoreMemorySnapshot(snap); err != nil {
			b.Fatal(err)
		}
	}
}
