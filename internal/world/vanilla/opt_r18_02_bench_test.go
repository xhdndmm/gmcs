//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

func BenchmarkR1802MansionGridLayout(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(12345 + i))
		_ = newMansionLayout(rng)
	}
}

func BenchmarkR1802BlockInternLookup(b *testing.B) {
	blocks := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
		{Name: "minecraft:water", Properties: map[string]string{"level": "3"}},
		{Name: "minecraft:deepslate"},
		{Name: "minecraft:sculk"},
		{Name: "minecraft:oak_fence", Properties: map[string]string{"north": "true", "waterlogged": "false"}},
	}
	for _, blk := range blocks {
		_ = internBlock(blk)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink ^= internBlock(blocks[i%len(blocks)])
	}
	_ = sink
}

func BenchmarkR1802TerrainFluidSpread(b *testing.B) {
	r1802InitFluidIDs()
	waterID := r1802WaterLevelID[0]
	stoneID := blockIDStone
	r := &Router{setting: NoiseSetting{Name: "minecraft:overworld", AquifersEnabled: true}}
	chunk := &GeneratedChunk{
		MinX: 0, MinY: 0, MinZ: 0, Height: 32,
		blocks: make([]uint16, 32*256),
	}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			chunk.blocks[chunk.index(x, 10, z)] = stoneID
		}
	}
	chunk.blocks[chunk.index(8, 11, 8)] = waterID
	world := featureWorld{router: r, source: chunk, overlay: make(map[biomeKey]uint16)}
	world.chunks[1][1] = chunk
	water := terrainFluid{name: "minecraft:water", isWater: true, dropOff: 1, slopeLimit: 4, levelIDs: &r1802WaterLevelID}
	entries := blockInternSnap.Load().entries
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		water.spreadID(&world, &entries, 8, 11, 8)
		chunk.blocks[chunk.index(7, 11, 8)] = blockIDAir
		chunk.blocks[chunk.index(9, 11, 8)] = blockIDAir
		chunk.blocks[chunk.index(8, 11, 7)] = blockIDAir
		chunk.blocks[chunk.index(8, 11, 9)] = blockIDAir
	}
}

func BenchmarkR1802SculkPatch(b *testing.B) {
	r := &Router{}
	cfg := &sculkPatchConfiguration{
		chargeCount:      10,
		amountPerCharge:  32,
		spreadAttempts:   64,
		spreadRounds:     1,
		catalystChance:   0.5,
		extraRareGrowths: intProvider{kind: "constant"},
	}
	chunk := &GeneratedChunk{
		MinX: 0, MinY: 0, MinZ: 0, Height: 32,
		blocks: make([]uint16, 32*256),
	}
	for y := 0; y < 12; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				chunk.blocks[chunk.index(x, y, z)] = blockIDDeepslate
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(98765 + i))
		r.placeSculkPatchWithConfig(chunk, nil, rng, cfg, 8, 12, 8)
	}
}

func BenchmarkR1802TemplateShapeRefresh(b *testing.B) {
	chunk := &GeneratedChunk{
		MinX: 0, MinY: 0, MinZ: 0, Height: 16,
		blocks: make([]uint16, 16*256),
	}
	wallID := internBlock(SurfaceBlock{Name: "minecraft:cobblestone_wall"})
	stoneID := blockIDStone
	chunk.blocks[chunk.index(8, 4, 8)] = wallID
	chunk.blocks[chunk.index(9, 4, 8)] = stoneID
	chunk.blocks[chunk.index(7, 4, 8)] = stoneID
	chunk.blocks[chunk.index(8, 4, 9)] = stoneID
	chunk.blocks[chunk.index(8, 4, 7)] = stoneID
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		refreshTemplateShape(chunk, chunk, 8, 4, 8)
	}
}

func BenchmarkR1802CoralPlacement(b *testing.B) {
	r := &Router{}
	chunk := &GeneratedChunk{
		MinX: 0, MinY: 0, MinZ: 0, Height: 16,
		blocks: make([]uint16, 16*256),
	}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			chunk.blocks[chunk.index(x, 2, z)] = blockIDSand
			for y := 3; y < 12; y++ {
				chunk.blocks[chunk.index(x, y, z)] = blockIDWater
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(42 + i))
		r.placeCoral(chunk, rng, "minecraft:coral_tree", 8, 3, 8)
		for y := 3; y < 9; y++ {
			chunk.blocks[chunk.index(8, y, 8)] = blockIDWater
		}
	}
}

func BenchmarkR1802PoolAliasResolve(b *testing.B) {
	def := structureDefinition{
		PoolAliases: []poolAliasBinding{
			{Type: "minecraft:direct", Alias: "minecraft:a", Target: "minecraft:x"},
			{Type: "minecraft:direct", Alias: "minecraft:b", Target: "minecraft:y"},
			{
				Type:  "minecraft:random",
				Alias: "minecraft:c",
				Targets: []poolAliasTarget{
					{Data: "minecraft:c1", Weight: 2},
					{Data: "minecraft:c2", Weight: 3},
				},
			},
			{
				Type: "minecraft:random_group",
				Groups: []poolAliasGroup{
					{
						Weight: 1,
						Bindings: []poolAliasBinding{
							{Type: "minecraft:direct", Alias: "minecraft:d", Target: "minecraft:d1"},
						},
					},
					{
						Weight: 2,
						Bindings: []poolAliasBinding{
							{Type: "minecraft:direct", Alias: "minecraft:d", Target: "minecraft:d2"},
						},
					},
				},
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(777 + i))
		_ = resolveStructurePoolAliases(def, rng)
	}
}
