//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func BenchmarkDimensionLookups(b *testing.B) {
	b.Run("SeaLevel", func(b *testing.B) {
		_ = DimensionOverworld.SeaLevel()
		b.ResetTimer()
		var sink int
		for i := 0; i < b.N; i++ {
			sink = DimensionOverworld.SeaLevel()
		}
		_ = sink
	})
	b.Run("DimensionSettings", func(b *testing.B) {
		var sink int
		for i := 0; i < b.N; i++ {
			s := DimensionOverworld.DimensionSettings()
			sink = s.MonsterSpawnBlockLightLimit
		}
		_ = sink
	})
	b.Run("TypeID", func(b *testing.B) {
		var sink int32
		for i := 0; i < b.N; i++ {
			sink = DimensionOverworld.TypeID()
		}
		_ = sink
	})
	b.Run("ParseDimension", func(b *testing.B) {
		var sink Dimension
		for i := 0; i < b.N; i++ {
			d, _ := ParseDimension("minecraft:THE_NETHER")
			sink = d
		}
		_ = sink
	})
}

func BenchmarkPrecipitation(b *testing.B) {
	b.Run("PrecipitationAt", func(b *testing.B) {
		var sink Precipitation
		for i := 0; i < b.N; i++ {
			sink = PrecipitationAt(BiomePlains)
		}
		_ = sink
	})
	b.Run("HeightAdjustedTemperature", func(b *testing.B) {
		var sink float32
		for i := 0; i < b.N; i++ {
			sink = HeightAdjustedTemperature(BiomePlains, 120)
		}
		_ = sink
	})
	b.Run("PrecipitationAtY", func(b *testing.B) {
		var sink Precipitation
		for i := 0; i < b.N; i++ {
			sink = PrecipitationAtY(BiomePlains, 120)
		}
		_ = sink
	})
}

func BenchmarkSpawnGroundY(b *testing.B) {
	chunk := NewChunk(0, 0)
	// Place stone at Y=64 so overworld scan descends from Y=319 down to Y=64.
	chunk.SetBlockState(8, 64, 8, StoneBlock)

	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		y, _ := spawnGroundY(chunk, 8, 8, DimensionOverworld)
		sink = y
	}
	_ = sink
}
