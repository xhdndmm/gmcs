//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestDimensionSeaLevelsFromData 验证维度海平面与官方 noise_settings 数据一致：
// overworld 63（最高水方块 62）、nether 32、end 0。
func TestDimensionSeaLevelsFromData(t *testing.T) {
	cases := map[Dimension]int{
		DimensionOverworld: 63,
		DimensionNether:    32,
		DimensionEnd:       0,
	}
	for dimension, want := range cases {
		if got := dimension.SeaLevel(); got != want {
			t.Fatalf("%s SeaLevel() = %d, want %d", dimension, got, want)
		}
	}
	if SeaLevel != DimensionOverworld.SeaLevel() {
		t.Fatalf("world.SeaLevel = %d, overworld data = %d", SeaLevel, DimensionOverworld.SeaLevel())
	}
}

// TestDimensionSkyLightFromData 验证天空光标志来自官方 dimension_type：
// 末地虽然固定时间，但 has_skylight=true，不能按下界处理。
func TestDimensionSkyLightFromData(t *testing.T) {
	cases := map[Dimension]bool{
		DimensionOverworld: true,
		DimensionNether:    false,
		DimensionEnd:       true,
	}
	for dimension, want := range cases {
		if got := dimension.HasSkyLight(); got != want {
			t.Fatalf("%s HasSkyLight() = %v, want %v", dimension, got, want)
		}
	}
}

// TestDimensionBoundsFromData 验证高度范围来自官方 dimension_type。
func TestDimensionBoundsFromData(t *testing.T) {
	cases := map[Dimension]struct{ minY, height int }{
		DimensionOverworld: {-64, 384},
		DimensionNether:    {0, 256},
		DimensionEnd:       {0, 256},
	}
	for dimension, want := range cases {
		settings := dimension.DimensionSettings()
		if settings.MinY != want.minY || settings.Height != want.height {
			t.Fatalf("%s dimension_type min_y/height = %d/%d, want %d/%d",
				dimension, settings.MinY, settings.Height, want.minY, want.height)
		}
	}
}

// TestDimensionMonsterSettingsFromData 验证刷怪亮度参数来自 dimension_type。
func TestDimensionMonsterSettingsFromData(t *testing.T) {
	cases := map[Dimension]struct {
		blockLimit int
		spawnMax   int
	}{
		DimensionOverworld: {0, 7},
		DimensionNether:    {15, 7},
		DimensionEnd:       {0, 15},
	}
	for dimension, want := range cases {
		settings := dimension.DimensionSettings()
		if settings.MonsterSpawnBlockLightLimit != want.blockLimit {
			t.Fatalf("%s block light limit = %d, want %d", dimension, settings.MonsterSpawnBlockLightLimit, want.blockLimit)
		}
		if settings.MonsterSpawnLightMax() != want.spawnMax {
			t.Fatalf("%s spawn light max = %d, want %d", dimension, settings.MonsterSpawnLightMax(), want.spawnMax)
		}
	}
}
