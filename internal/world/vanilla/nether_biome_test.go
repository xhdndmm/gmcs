//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestNetherBiomeBasaltDeltasAtOrigin 锁定 1.21.11 seed 4321 的下界
// climate 随机流：NormalNoise.createLegacyNetherBiome 顺序消耗随机源。
func TestNetherBiomeBasaltDeltasAtOrigin(t *testing.T) {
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
	if got := biomes.BiomeAtBlock(8, 64, 0); got != "minecraft:basalt_deltas" {
		t.Fatalf("nether biome at (8,64,0) = %q, want basalt_deltas", got)
	}
}
