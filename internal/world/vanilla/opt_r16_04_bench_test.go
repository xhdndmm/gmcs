package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkR1604MonumentLayout(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		layout := newMonumentLayout(12345+int64(i&7), 0, 0)
		if layout == nil || len(layout.children) == 0 {
			b.Fatal("empty monument layout")
		}
	}
}

func BenchmarkR1604MonumentPlace(b *testing.B) {
	layout := newMonumentLayout(12345, 0, 0)
	piece := structurePiece{
		name:     "minecraft:ocean_monument",
		origin:   [3]int{layout.box.minX, layout.box.minY, layout.box.minZ},
		size:     [3]int{layout.box.width(), layout.box.height(), layout.box.depth()},
		monument: layout,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		rng := newLegacyRandom(42)
		placeMonumentPiece(chunk, piece, rng, 63)
	}
}

func BenchmarkR1604ScatteredDesertPyramidPlace(b *testing.B) {
	rt, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	start := rt.buildDesertPyramid(12345, 0, 0, nil)
	if start == nil || len(start.pieces) == 0 {
		b.Fatal("empty desert pyramid")
	}
	piece := start.pieces[0]
	piece.scattered.hPos = 64
	piece.scattered.box.minY = 64
	piece.scattered.box.maxY = 78
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		rng := newLegacyRandom(99)
		placeScatteredPiece(chunk, piece, rng)
	}
}

func BenchmarkR1604ScatteredJungleTemplePlace(b *testing.B) {
	rt, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	start := rt.buildJungleTemple(12345, 0, 0, nil)
	if start == nil || len(start.pieces) == 0 {
		b.Fatal("empty jungle temple")
	}
	piece := start.pieces[0]
	piece.scattered.hPos = 64
	piece.scattered.box.minY = 64
	piece.scattered.box.maxY = 73
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		rng := newLegacyRandom(77)
		placeScatteredPiece(chunk, piece, rng)
	}
}

func BenchmarkR1604DripstoneCluster(b *testing.B) {
	router := &Router{}
	raw := json.RawMessage(`{
		"floor_to_ceiling_search_range": 12,
		"height": {"type": "minecraft:uniform", "min_inclusive": 3, "max_inclusive": 6},
		"radius": {"type": "minecraft:uniform", "min_inclusive": 2, "max_inclusive": 5},
		"max_stalagmite_stalactite_height_diff": 1,
		"height_deviation": 3,
		"dripstone_block_layer_thickness": {"type": "minecraft:uniform", "min_inclusive": 2, "max_inclusive": 4},
		"density": {"type": "minecraft:uniform", "min_inclusive": 0.3, "max_inclusive": 0.7},
		"wetness": {"type": "minecraft:clamped_normal", "mean": 0.1, "deviation": 0.3, "min": 0.1, "max": 0.9},
		"chance_of_dripstone_column_at_max_distance_from_center": 0.1,
		"max_distance_from_edge_affecting_chance_of_dripstone_column": 3,
		"max_distance_from_center_affecting_height_bias": 8
	}`)
	cfg := parseDripstoneClusterConfiguration(raw)
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlockID(x, 20, z, stoneID)
				chunk.SetBlockID(x, 21, z, stoneID)
				chunk.SetBlockID(x, 28, z, stoneID)
				chunk.SetBlockID(x, 29, z, stoneID)
			}
		}
		rng := newLegacyRandom(int64(1000 + (i & 7)))
		router.placeDripstoneClusterWithConfig(chunk, rng, cfg, 8, 24, 8)
	}
}

func BenchmarkR1604NetherGlowstoneBlob(b *testing.B) {
	router := &Router{}
	netherrackID := internBlock(SurfaceBlock{Name: "minecraft:netherrack"})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, 0, 128)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlockID(x, 80, z, netherrackID)
			}
		}
		rng := newLegacyRandom(int64(2000 + (i & 7)))
		router.placeGlowstoneBlobInWorld(chunk, nil, rng, 8, 79, 8)
	}
}

func BenchmarkR1604StructureStorePath(b *testing.B) {
	store := &structureStartStore{dir: "/tmp/gmcs-structure-cache"}
	key := structureStartKey{
		dimension: "minecraft:overworld",
		seed:      123456789012345,
		set:       7,
		originX:   -123,
		originZ:   456,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := store.path(key)
		if len(p) == 0 {
			b.Fatal("empty path")
		}
	}
}

func BenchmarkR1604StructureTemplateJigsaws(b *testing.B) {
	tpl := &structureTemplate{
		Size: [3]int{10, 10, 10},
		Palette: []SurfaceBlock{
			{Name: "minecraft:stone"},
			{Name: "minecraft:jigsaw", Properties: map[string]string{"orientation": "north_up"}},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0},
			{Pos: [3]int{5, 2, 3}, State: 1, NBT: nbtCompound{"id": "minecraft:jigsaw", "name": "minecraft:a", "target": "minecraft:b", "pool": "minecraft:c", "final_state": "minecraft:air"}},
			{Pos: [3]int{2, 1, 7}, State: 1, NBT: nbtCompound{"id": "minecraft:jigsaw", "name": "minecraft:d", "target": "minecraft:e", "pool": "minecraft:f", "final_state": "minecraft:air"}},
		},
	}
	tpl.cachedJigsaws = tpl.computeJigsawBlocks()
	tpl.jigsawsReady = true
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := tpl.cachedJigsawBlocks()
		if len(out) != 2 {
			b.Fatalf("expected 2 jigsaws, got %d", len(out))
		}
	}
}
