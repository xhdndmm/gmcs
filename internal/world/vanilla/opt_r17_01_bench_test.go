package vanilla

import (
	"testing"
)

func BenchmarkR1701SurfaceBlockString(b *testing.B) {
	blocks := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}},
		{Name: "minecraft:amethyst_cluster", Properties: map[string]string{"facing": "up", "waterlogged": "false"}},
		{Name: "minecraft:redstone_wire", Properties: map[string]string{"east": "none", "north": "side", "power": "0", "south": "side", "west": "none"}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = blocks[i&3].String()
	}
}

func BenchmarkR1701GeodeExact(b *testing.B) {
	router := &Router{seed: 123456789}
	cfg := geodeConfiguration{
		filling:          stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:air"}, weight: 1}}},
		inner:            stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:amethyst_block"}, weight: 1}}},
		alternate:        stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:budding_amethyst"}, weight: 1}}},
		middle:           stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:calcite"}, weight: 1}}},
		outer:            stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:smooth_basalt"}, weight: 1}}},
		placements:       []SurfaceBlock{{Name: "minecraft:amethyst_cluster", Properties: map[string]string{"facing": "up", "waterlogged": "false"}}},
		cannotReplace:    "#minecraft:features_cannot_replace",
		invalid:          "#minecraft:geode_invalid_blocks",
		layers:           [4]float64{1.7, 2.2, 3.2, 4.2},
		crackChance:      0.95,
		crackSize:        2.0,
		crackOffset:      2,
		outerDistance:    intProvider{kind: "minecraft:uniform", minimum: 4, maximum: 6},
		distribution:     intProvider{kind: "minecraft:uniform", minimum: 3, maximum: 4},
		pointOffset:      intProvider{kind: "minecraft:uniform", minimum: 1, maximum: 2},
		minOffset:        -16,
		maxOffset:        16,
		noiseScale:       0.05,
		invalidLimit:     1,
		alternateChance:  0.083,
		placementChance:  0.35,
		requireAlternate: true,
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	for y := 0; y < 48; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				chunk.SetBlockID(x, y, z, stoneID)
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(i) + 42)
		router.placeGeodeExact(chunk, rng, cfg, 8, 24, 8)
	}
}

func BenchmarkR1701DecodeTextComponent(b *testing.B) {
	samples := []string{
		"",
		"Hello World",
		`"Quoted Sign Text"`,
		`{"text":"Component Text"}`,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = decodeTextComponent(samples[i&3])
	}
}

func BenchmarkR1701SignTextStyle(b *testing.B) {
	data := nbtCompound{
		"front_text": nbtCompound{
			"color":            "light_blue",
			"has_glowing_text": int8(1),
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = signTextStyle(data, "front_text")
	}
}
