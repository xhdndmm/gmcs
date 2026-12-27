//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"slices"
	"testing"
)

// Levels extracted from the full chunks of a frozen 1.21.11 reference
// (seed 4321, chunks 0..7 × 0..7, features/carvers/ore veins/structures off).
func TestChunkTerrainFluidsVanilla(t *testing.T) {
	router := mustRouter(t, 4321)
	router.SetFeaturesEnabled(false)
	router.SetStructuresEnabled(false)
	router.biomeCarvers = nil
	router.setting.OreVeinsEnabled = false

	samples := []struct {
		x, y, z int
		level   string
	}{
		{127, -21, 47, "0"}, {126, -21, 48, "1"},
		{125, -21, 54, "1"}, {122, -21, 63, "1"},
		{110, -21, 67, "1"}, {111, -21, 68, "1"}, {111, -21, 69, "1"},
		{122, -21, 64, "1"}, {122, -21, 65, "1"}, {122, -21, 66, "1"},
		{122, -21, 67, "1"}, {122, -21, 68, "1"}, {122, -21, 69, "1"},
		{112, -21, 70, "0"}, {122, -21, 70, "1"}, {44, -27, 107, "1"},
	}
	verify := func(positions []struct{ x, z int }) {
		t.Helper()
		for _, p := range positions {
			chunk, err := router.GenerateChunk(p.x, p.z)
			if err != nil {
				t.Fatal(err)
			}
			for _, sample := range samples {
				if !chunk.InRange(sample.x, sample.y, sample.z) {
					continue
				}
				got := chunk.BlockAt(sample.x, sample.y, sample.z)
				if !got.IsWater() || got.Properties["level"] != sample.level {
					t.Errorf("water at (%d,%d,%d) = %s, want level %s", sample.x, sample.y, sample.z, got.String(), sample.level)
				}
			}
			chunk.Release()
		}
	}
	positions := []struct{ x, z int }{{7, 3}, {6, 4}, {7, 4}, {7, 2}, {2, 6}}
	verify(positions)
	for _, p := range positions {
		base, _, err := router.generateBaseChunk(p.x, p.z)
		if err != nil {
			t.Fatal(err)
		}
		for _, sample := range samples {
			if base.InRange(sample.x, sample.y, sample.z) && !base.BlockAt(sample.x, sample.y, sample.z).IsAir() {
				t.Errorf("pre-postprocess position (%d,%d,%d) should be air", sample.x, sample.y, sample.z)
			}
		}
		router.baseChunkCache.put(chunkCoord{p.x, p.z}, base)
		base.Release()
	}
	slices.Reverse(positions)
	verify(positions)
}

func TestChunkTerrainFluidsOnlySpreadMarkedPositions(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	stone := SurfaceBlock{Name: "minecraft:stone"}
	water := SurfaceBlockByID(blockIDWaterLevel0)
	for x := 3; x <= 9; x++ {
		for z := 3; z <= 7; z++ {
			chunk.SetBlock(x, 39, z, stone)
			if z != 5 || x == 3 || x == 9 {
				chunk.SetBlock(x, 40, z, stone)
			}
		}
	}
	chunk.SetBlock(4, 40, 5, water)
	chunk.markTerrainFluid(4, 40, 5)
	router.postProcessTerrainFluids(chunk)
	if got := chunk.BlockAt(5, 40, 5); !got.IsWater() || got.Properties["level"] != "1" {
		t.Fatalf("first cell = %s, want flowing water", got.String())
	}
	if got := chunk.BlockAt(6, 40, 5); !got.IsAir() {
		t.Fatalf("unmarked cell spread a second step: %s", got.String())
	}
}
