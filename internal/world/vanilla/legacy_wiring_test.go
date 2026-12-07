//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

// TestBlendedNoiseLegacyOfficialValues 锁定 legacy 维度 old_blended_noise 的
// 随机源与顺序八度消费。期望值来自 1.21.11 官方 BlendedNoise（seed 4321，
// xz_scale=0.25, y_scale=0.25, xz_factor=80, y_factor=160,
// smear_scale_multiplier=4）。common 错误是使用 fromHashOf("terrain") 或按
// octave 名派生随机流，都会得到不同的数值。
func TestBlendedNoiseLegacyOfficialValues(t *testing.T) {
	noise := NewBlendedNoiseLegacy(newLegacyRandom(4321), 0.25, 0.25, 80, 160, 4)
	cases := []struct {
		x, y, z int
		want    float64
	}{
		{0, 0, 0, -0.08271132259154693},
		{8, 60, 8, -0.18204829186805105},
		{16, 64, 16, -0.16034998017083746},
		{64, 64, 64, 0.06023093462354566},
	}
	for _, c := range cases {
		got := noise.Value(c.x, c.y, c.z)
		if math.Abs(got-c.want) > 1e-15 {
			t.Fatalf("BlendedNoise(%d,%d,%d) = %.17g, want %.17g", c.x, c.y, c.z, got, c.want)
		}
	}
}

// TestNormalNoiseLegacyNetherOfficialValues 锁定下界 temperature 噪声：
// 硬编码 firstOctave=-7、amplitudes=[1,1]，随机源是 LegacyRandomSource(seed)。
func TestNormalNoiseLegacyNetherOfficialValues(t *testing.T) {
	noise := NewNormalNoiseLegacyNether(newLegacyRandom(4321), -7, []float64{1, 1})
	cases := []struct {
		x, y, z float64
		want    float64
	}{
		{8, 0, 8, -0.48462621738862777},
		{8, 1, 8, -0.4790084657750733},
		{8, 20, 8, -0.4130817918302391},
		{23, 1, 0, -0.41798953209813683},
	}
	for _, c := range cases {
		got := noise.Value(c.x, c.y, c.z)
		if math.Abs(got-c.want) > 1e-15 {
			t.Fatalf("NormalNoise(%v,%v,%v) = %.17g, want %.17g", c.x, c.y, c.z, got, c.want)
		}
	}
}

// TestLegacyShiftNoiseIsZero 锁定 RandomState$NoiseWiringHelper 对
// minecraft:offset（SHIFT）的特殊处理：legacy 维度使用全零噪声。
func TestLegacyShiftNoiseIsZero(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	legacy := NewNoiseRegistryWithSetting(data, 4321, true)
	if got := legacy.Noise("minecraft:offset").Value(12, 3, -7); got != 0 {
		t.Fatalf("legacy offset noise = %v, want 0", got)
	}
	normal := NewNoiseRegistryWithSetting(data, 4321, false)
	if got := normal.Noise("minecraft:offset").Value(12, 3, -7); got == 0 {
		t.Fatal("overworld offset noise 不应为 0")
	}
}

// TestNetherBiomeOfficialRawAndFuzzy 锁定 1.21.11 seed 4321 下界群系的原始
// quart 结果与 BiomeManager 模糊结果。原始值来自官方区块 NBT；模糊值来自
// 官方 /execute if biome。两者不同是正常的，SurfaceSystem 使用模糊值。
func TestNetherBiomeOfficialRawAndFuzzy(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	raw := []struct {
		x, y, z int
		want    string
	}{
		{8, 0, 8, "minecraft:basalt_deltas"},
		{12, 0, -4, "minecraft:basalt_deltas"},
		{20, 0, -4, "minecraft:soul_sand_valley"},
		{24, 0, -4, "minecraft:soul_sand_valley"},
	}
	for _, c := range raw {
		if got := biomes.BiomeAtBlock(c.x, c.y, c.z); got != c.want {
			t.Fatalf("raw biome at (%d,%d,%d) = %q, want %q", c.x, c.y, c.z, got, c.want)
		}
	}
	fuzzy := []struct {
		x, y, z int
		want    string
	}{
		{17, 1, 0, "minecraft:basalt_deltas"},
		{23, 1, 0, "minecraft:soul_sand_valley"},
		{28, 1, 1, "minecraft:soul_sand_valley"},
	}
	for _, c := range fuzzy {
		if got := biomes.FuzzyBiomeAt(c.x, c.y, c.z); got != c.want {
			t.Fatalf("fuzzy biome at (%d,%d,%d) = %q, want %q", c.x, c.y, c.z, got, c.want)
		}
	}
}

// TestEndIslandsOfficialSeedValues 锁定 EndIslandDensityFunction 按世界种子
// 构造的 SimplexNoise（LegacyRandomSource(seed) + consumeCount(17292)）。
func TestEndIslandsOfficialSeedValues(t *testing.T) {
	cases := []struct {
		seed int64
		x, z int
		want float64
	}{
		{4321, 0, 0, 0.5625},
		{4321, 1000, 1000, -0.3861043453216553},
		{4321, 4000, 4000, 0.0625},
		{4321, 10000, 10000, -0.84375},
		{4322, 1000, 1000, -0.0829358696937561},
		{4322, 4000, 4000, -0.15625},
		{4322, 10000, 10000, 0.4043029248714447},
	}
	for _, c := range cases {
		got := endIslandsValue(c.seed, c.x, c.z)
		if math.Abs(got-c.want) > 1e-15 {
			t.Fatalf("endIslandsValue(%d,%d,%d) = %.17g, want %.17g", c.seed, c.x, c.z, got, c.want)
		}
	}
}
