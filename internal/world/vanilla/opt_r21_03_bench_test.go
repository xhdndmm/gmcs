package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkR2103ProcessorApplyRules(b *testing.B) {
	palette := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:cobblestone"},
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:cracked_stone_bricks"},
		{Name: "minecraft:mossy_stone_bricks"},
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:grass_block"},
		{Name: "minecraft:sandstone"},
		{Name: "minecraft:air"},
	}
	baseBlocks := make([]templateBlock, 512)
	for i := range baseBlocks {
		baseBlocks[i] = templateBlock{
			Pos:   [3]int{i % 8, (i / 8) % 8, i / 64},
			State: i % len(palette),
		}
	}
	rules := []encodedRule{
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:tag_match",
				Tag:           "#minecraft:base_stone_overworld",
				Probability:   0.5,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cobblestone"}`),
		},
		{
			InputPredicate: encodedRuleTest{
				PredicateType: "minecraft:block_match",
				Block:         "minecraft:stone_bricks",
				Probability:   0.3,
			},
			OutputState: json.RawMessage(`{"Name":"minecraft:cracked_stone_bricks"}`),
		},
	}
	tpl := &structureTemplate{
		Palette: append([]SurfaceBlock(nil), palette...),
		Blocks:  make([]templateBlock, len(baseBlocks)),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tpl.Palette = append(tpl.Palette[:0], palette...)
		copy(tpl.Blocks, baseBlocks)
		rng := newLegacyRandom(int64(i) + 1)
		applyRules(tpl, rules, rng, 0)
	}
}

func BenchmarkR2103ProcessorMatches(b *testing.B) {
	blocks := map[string]struct{}{
		"#minecraft:base_stone_overworld": {},
		"#minecraft:logs":                 {},
		"#minecraft:leaves":               {},
		"#minecraft:dirt":                 {},
		"minecraft:water":                 {},
	}
	names := []string{
		"minecraft:oak_planks",
		"minecraft:stone",
		"minecraft:oak_log",
		"minecraft:grass_block",
		"minecraft:sand",
	}
	b.ReportAllocs()
	b.ResetTimer()
	var hit int
	for i := 0; i < b.N; i++ {
		if processorMatches(blocks, names[i%len(names)]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR2103RuinedPortalBlackstone(b *testing.B) {
	states := []SurfaceBlock{
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:stone_brick_stairs", Properties: map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false"}},
		{Name: "minecraft:stone_brick_slab", Properties: map[string]string{"type": "bottom", "waterlogged": "false"}},
		{Name: "minecraft:cobblestone"},
		{Name: "minecraft:oak_planks"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ruinedPortalBlackstoneState(states[i%len(states)])
	}
}

func BenchmarkR2103MsFaceSturdy(b *testing.B) {
	states := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:deepslate"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:cobblestone"},
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:oak_fence"},
		{Name: "minecraft:stone_slab", Properties: map[string]string{"type": "bottom"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"half": "bottom"}},
		{Name: "minecraft:air"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sturdy int
	for i := 0; i < b.N; i++ {
		if msFaceSturdy(states[i%len(states)]) {
			sturdy++
		}
	}
	_ = sturdy
}

func BenchmarkR2103StrongholdCollision(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g := newShGenerator()
		for j := 0; j < 48; j++ {
			box := fortBox{minX: j * 6, minY: 0, minZ: j * 4, maxX: j*6 + 4, maxY: 6, maxZ: j*4 + 4}
			p := &strongholdPieceData{box: box}
			g.r2103AddPiece(p)
		}
		probe := fortBox{minX: 250, minY: 0, minZ: 170, maxX: 254, maxY: 6, maxZ: 174}
		_ = g.findCollision(probe)
	}
}

func BenchmarkR2103PlaceCherryFoliage(b *testing.B) {
	r := &Router{}
	chunk := &GeneratedChunk{ChunkX: 0, ChunkZ: 0, MinX: 0, MinZ: 0, MinY: -64, Height: 384}
	cfg := treeConfiguration{
		leaves:           SurfaceBlock{Name: "minecraft:cherry_leaves"},
		foliageOffset:    intProvider{kind: "minecraft:constant", constant: 0},
		cherryWideBottom: 0.25,
		cherryCorner:     0.25,
		cherryHanging:    0.16,
		cherryHangingExt: 0.16,
	}
	attachment := treeAttachment{x: 8, y: 70, z: 8, radiusOffset: 0}
	leaves := make([]featurePosition, 0, 256)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		leaves = leaves[:0]
		rng := newLegacyRandom(int64(i) + 12345)
		r.placeCherryFoliage(chunk, nil, rng, cfg, attachment, 5, 4, &leaves)
	}
}

func BenchmarkR2103VegetationReplaceable(b *testing.B) {
	r := &Router{}
	block := SurfaceBlock{Name: "minecraft:stone"}
	b.ReportAllocs()
	b.ResetTimer()
	var ok bool
	for i := 0; i < b.N; i++ {
		ok = r.vegetationReplaceable("#minecraft:base_stone_overworld", block)
	}
	_ = ok
}
