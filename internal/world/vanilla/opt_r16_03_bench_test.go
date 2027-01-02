package vanilla

import (
	"testing"
)

func r1603NewTestChunk(minY, height int, fillID uint16) *GeneratedChunk {
	blocks := make([]uint16, height*256)
	if fillID != 0 {
		for i := range blocks {
			blocks[i] = fillID
		}
	}
	var heights [256]int
	for i := range heights {
		if fillID != 0 {
			heights[i] = minY + height - 1
		} else {
			heights[i] = minY - 1
		}
	}
	return &GeneratedChunk{
		ChunkX:       0,
		ChunkZ:       0,
		MinX:         0,
		MinZ:         0,
		MinY:         minY,
		Height:       height,
		blocks:       blocks,
		heights:      heights,
		oceanHeights: heights,
	}
}

func BenchmarkR1603HasAirExposure(b *testing.B) {
	chunk := r1603NewTestChunk(-64, 128, blockIDStone)
	world := &featureWorld{source: chunk}
	var exposed int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := 2 + (i & 7)
		y := -32 + ((i >> 3) & 31)
		z := 2 + ((i >> 8) & 7)
		if world.HasAirExposure(x, y, z) {
			exposed++
		}
	}
	if exposed == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1603PlaceOre(b *testing.B) {
	chunk := r1603NewTestChunk(-64, 128, blockIDStone)
	r := &Router{}
	world := r.newFeatureWorld(chunk)
	ironOreID := internBlock(SurfaceBlock{Name: "minecraft:iron_ore"})
	matchMask, knownMask := computeOreFastTagMask("minecraft:stone_ore_replaceables")
	cfg := oreConfiguration{
		size:    9,
		discard: 0.5,
		targets: []oreTarget{
			{
				state:         SurfaceBlock{Name: "minecraft:iron_ore"},
				stateID:       ironOreID,
				tag:           "minecraft:stone_ore_replaceables",
				fastTagMask:   matchMask,
				fastKnownMask: knownMask,
			},
		},
	}
	random := newLegacyRandom(123456)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.placeOre(world, random, cfg, 8, -16+(i&31), 8)
	}
}

func BenchmarkR1603EndIsland(b *testing.B) {
	chunk := r1603NewTestChunk(0, 128, blockIDAir)
	r := &Router{}
	world := r.newFeatureWorld(chunk)
	random := newLegacyRandom(998877)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.placeEndIslandInWorld(chunk, world, random, 8, 64, 8)
	}
}

func BenchmarkR1603DesertWell(b *testing.B) {
	chunk := r1603NewTestChunk(0, 128, blockIDSand)
	r := &Router{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.placeDesertWell(chunk, 8, 64, 8)
	}
}

func BenchmarkR1603SurfaceSteep(b *testing.B) {
	chunk := r1603NewTestChunk(-64, 128, blockIDStone)
	for i := range chunk.heights {
		chunk.heights[i] = (i & 3) * 2
	}
	ctx := &surfaceContext{chunk: chunk}
	var steepCount int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ctx.blockX = i & 15
		ctx.blockZ = (i >> 4) & 15
		ctx.hasSteep = false
		if ctx.steep() {
			steepCount++
		}
	}
	if steepCount == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1603MushroomLight(b *testing.B) {
	chunk := r1603NewTestChunk(-64, 128, blockIDAir)
	world := &featureWorld{source: chunk}
	var bright int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := 3 + (i & 7)
		y := 10 + ((i >> 3) & 15)
		z := 3 + ((i >> 7) & 7)
		if mushroomHasBrightBlockLight(chunk, world, x, y, z) {
			bright++
		}
	}
	if bright == -1 {
		b.Fatal("unreachable")
	}
}
