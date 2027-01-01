package vanilla

import (
	"testing"
)

func BenchmarkOptR703_MansionGrid(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r := newLegacyRandom(int64(4321 + i))
		_ = newMansionLayout(r)
	}
}

func BenchmarkOptR703_MansionBuild(b *testing.B) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := runtime.buildWoodlandMansion(4321, -115, 175, router)
		if start == nil {
			b.Fatal("mansion start nil")
		}
	}
}

func BenchmarkOptR703_MansionFoundation(b *testing.B) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	start := runtime.buildWoodlandMansion(4321, -115, 175, router)
	if start == nil {
		b.Fatal("mansion start nil")
	}
	chunk := NewGeneratedChunk(-115, 175, router.setting.MinY, router.setting.Height)
	defer chunk.Release()
	floorY := start.pieces[0].origin[1]
	for lx := 0; lx < 16; lx++ {
		for lz := 0; lz < 16; lz++ {
			chunk.SetBlock(chunk.MinX+lx, floorY, chunk.MinZ+lz, SurfaceBlock{Name: "minecraft:cobblestone"})
			chunk.SetBlock(chunk.MinX+lx, floorY-20, chunk.MinZ+lz, SurfaceBlock{Name: "minecraft:stone"})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		placeMansionFoundation(chunk, start.pieces, floorY)
	}
}

func BenchmarkOptR703_MansionRotateBlock(b *testing.B) {
	states := []SurfaceBlock{
		{Name: "minecraft:dark_oak_stairs", Properties: map[string]string{"facing": "north", "half": "bottom", "shape": "inner_left", "waterlogged": "false"}},
		{Name: "minecraft:dark_oak_log", Properties: map[string]string{"axis": "x"}},
		{Name: "minecraft:dark_oak_door", Properties: map[string]string{"facing": "east", "half": "lower", "hinge": "left", "open": "false", "powered": "false"}},
		{Name: "minecraft:oak_fence", Properties: map[string]string{"north": "true", "east": "false", "south": "true", "west": "false", "waterlogged": "false"}},
		{Name: "minecraft:cobblestone"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := states[i%len(states)]
		_ = rotateMansionBlock(s, templateRotation(i&3), (i&4) != 0, (i&8) != 0)
	}
}

func BenchmarkOptR703_EndCityBuild(b *testing.B) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := runtime.buildEndCity(4321, 62, 42, router)
		if start == nil {
			b.Fatal("end city start nil")
		}
	}
}

func BenchmarkOptR703_RuinedPortalPlace(b *testing.B) {
	tpl := &structureTemplate{
		Size: [3]int{10, 10, 10},
		Palette: []SurfaceBlock{
			{Name: "minecraft:obsidian"},
			{Name: "minecraft:netherrack"},
			{Name: "minecraft:stone_brick_stairs", Properties: map[string]string{"facing": "north"}},
		},
	}
	for x := 0; x < 10; x++ {
		for y := 0; y < 10; y++ {
			for z := 0; z < 10; z++ {
				if (x+y+z)%3 == 0 {
					tpl.Blocks = append(tpl.Blocks, templateBlock{Pos: [3]int{x, y, z}, State: (x + y) % 3})
				}
			}
		}
	}
	piece := structurePiece{
		templateName: "minecraft:ruined_portal/portal_1",
		template:     tpl,
		origin:       [3]int{2, 64, 2},
		rotation:     rotateNone,
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 65, z, SurfaceBlock{Name: "minecraft:lava"})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = placeRuinedPortalTemplate(chunk, chunk, piece, newLegacyRandom(4321))
	}
}

func BenchmarkOptR703_AdaptTerrain(b *testing.B) {
	tpl := &structureTemplate{
		Size: [3]int{12, 8, 12},
		Palette: []SurfaceBlock{
			{Name: "minecraft:stone_bricks"},
			{Name: "minecraft:air"},
		},
	}
	for x := 0; x < 12; x++ {
		for z := 0; z < 12; z++ {
			tpl.Blocks = append(tpl.Blocks,
				templateBlock{Pos: [3]int{x, 0, z}, State: 0},
				templateBlock{Pos: [3]int{x, 3, z}, State: 1},
				templateBlock{Pos: [3]int{x, 7, z}, State: 0},
			)
		}
	}
	piece := structurePiece{
		template:          tpl,
		origin:            [3]int{2, 70, 2},
		rotation:          rotateClockwise90,
		terrainAdaptation: "minecraft:beard_thin",
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	defer chunk.Release()
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 60, z, SurfaceBlock{Name: "minecraft:stone"})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		adaptStructureTerrain(chunk, piece)
	}
}

func BenchmarkOptR703_EndSpikesPlace(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		b.Fatal(err)
	}
	spikes := endSpikesForSeed(4321)
	var target endSpike
	for _, s := range spikes {
		if s.guarded {
			target = s
			break
		}
	}
	chunk := NewGeneratedChunk(target.centerX>>4, target.centerZ>>4, router.setting.MinY, router.setting.Height)
	defer chunk.Release()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		router.placeEndSpikeInChunk(chunk, target)
	}
}

func BenchmarkOptR703_EndIslandsValue(b *testing.B) {
	b.ReportAllocs()
	var sink float64
	for i := 0; i < b.N; i++ {
		x := 1024 + (i&63)*4
		z := 1024 + ((i>>6)&63)*4
		sink += endIslandsValue(4321, x, z)
	}
	if sink == -1e30 {
		b.Fatal(sink)
	}
}
