package vanilla

import "testing"

func BenchmarkOptR1404RotateSurfaceBlock(b *testing.B) {
	blocks := []SurfaceBlock{
		{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "3", "persistent": "false", "waterlogged": "false"}},
		{Name: "minecraft:stone_brick_slab", Properties: map[string]string{"type": "bottom", "waterlogged": "false"}},
		{Name: "minecraft:lantern", Properties: map[string]string{"hanging": "true", "waterlogged": "false"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "east", "half": "bottom", "shape": "inner_left", "waterlogged": "false"}},
		{Name: "minecraft:chest", Properties: map[string]string{"facing": "north", "type": "single", "waterlogged": "false"}},
		{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var out SurfaceBlock
	for i := 0; i < b.N; i++ {
		out = rotateSurfaceBlock(blocks[i%len(blocks)], rotateClockwise90, true)
	}
	_ = out
}

func BenchmarkOptR1404ParseSimpleBlockState(b *testing.B) {
	inputs := []string{
		"minecraft:stone",
		"minecraft:air",
		"minecraft:cobblestone",
		"minecraft:oak_planks",
		"minecraft:oak_stairs[facing=north,half=bottom,shape=straight]",
		"minecraft:chest[facing=south,type=single,waterlogged=false]",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var out SurfaceBlock
	for i := 0; i < b.N; i++ {
		out, _ = parseSimpleBlockState(inputs[i%len(inputs)])
	}
	_ = out
}

func BenchmarkOptR1404ApplyTemplateRules(b *testing.B) {
	outStone := SurfaceBlock{Name: "minecraft:cracked_stone_bricks"}
	tpl := &structureTemplate{
		rules: []processorRule{
			{
				InputType:   "minecraft:block_match",
				Block:       "minecraft:stone_bricks",
				Probability: 0.5,
				Output:      &outStone,
			},
			{
				InputType:         "minecraft:block_match",
				Block:             "minecraft:cobblestone",
				Probability:       1.0,
				PositionType:      "minecraft:axis_aligned_linear_pos",
				PositionAxis:      "y",
				PositionMinDist:   0,
				PositionMaxDist:   10,
				PositionMinChance: 0.2,
				PositionMaxChance: 0.8,
				Output:            &outStone,
			},
		},
	}
	inBlock := SurfaceBlock{Name: "minecraft:stone_bricks"}
	worldAt := func(x, y, z int) SurfaceBlock { return SurfaceBlock{Name: "minecraft:air"} }
	limits := make(map[int]int)
	b.ReportAllocs()
	b.ResetTimer()
	var res SurfaceBlock
	for i := 0; i < b.N; i++ {
		res, _, _ = applyTemplateRulesWithNBTAtStatus(tpl, inBlock, nil, worldAt, i&15, 64, (i>>4)&15, limits, [3]int{0, 60, 0})
	}
	_ = res
}

func BenchmarkOptR1404LootEval(b *testing.B) {
	data, err := LoadStructureData()
	if err != nil {
		b.Fatalf("LoadStructureData failed: %v", err)
	}
	tables := []string{
		"minecraft:chests/simple_dungeon",
		"minecraft:chests/stronghold_corridor",
		"minecraft:chests/village/village_plains_house",
		"minecraft:chests/bastion_treasure",
	}
	rng := newLegacyRandom(123456789)
	b.ReportAllocs()
	b.ResetTimer()
	total := 0
	for i := 0; i < b.N; i++ {
		items := data.LootItems(tables[i%len(tables)], rng)
		total += len(items)
	}
	_ = total
}

func BenchmarkOptR1404LootTagItems(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	total := 0
	for i := 0; i < b.N; i++ {
		total += len(lootTagItems("minecraft:planks"))
	}
	_ = total
}

func BenchmarkOptR1404WithWaterlogged(b *testing.B) {
	water := SurfaceBlock{Name: "minecraft:water"}
	air := SurfaceBlock{Name: "minecraft:air"}
	rootDry := SurfaceBlock{Name: "minecraft:mangrove_roots", Properties: map[string]string{"waterlogged": "false"}}
	rootWet := SurfaceBlock{Name: "minecraft:mangrove_roots", Properties: map[string]string{"waterlogged": "true"}}
	b.ReportAllocs()
	b.ResetTimer()
	var out SurfaceBlock
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			out = withWaterloggedIfWater(water, rootDry)
		} else {
			out = withWaterloggedIfWater(air, rootWet)
		}
	}
	_ = out
}

func BenchmarkOptR1404ChunkBiomeSet(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatalf("Load failed: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 12345)
	if err != nil {
		b.Fatalf("NewRouter failed: %v", err)
	}
	biomes, err := NewBiomeSource(router)
	if err != nil {
		b.Fatalf("NewBiomeSource failed: %v", err)
	}
	r := &Router{features: nil}
	b.ReportAllocs()
	b.ResetTimer()
	total := 0
	for i := 0; i < b.N; i++ {
		r.biomeSetCache = make(map[chunkCoord]map[string]struct{}, 1)
		set := r.chunkBiomeSet(i&3, (i>>2)&3, -64, 384, biomes)
		total += len(set)
	}
	_ = total
}
