package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkR1902BlendedNoiseValue(b *testing.B) {
	rng := NewXoroshiro(123456789)
	noise := NewBlendedNoise(rng, 0.25, 0.125, 80, 160, 8)
	b.ReportAllocs()
	var sink float64
	for i := 0; i < b.N; i++ {
		sink += noise.Value(i&63, 64+(i&31), (i>>6)&63)
	}
	_ = sink
}

func BenchmarkR1902EndIslandsValue(b *testing.B) {
	const seed int64 = 42
	_ = endIslandsValue(seed, 1024, 1024)
	b.ReportAllocs()
	var sink float64
	for i := 0; i < b.N; i++ {
		sink += endIslandsValue(seed, 1024+(i&127), 1024+((i>>7)&127))
	}
	_ = sink
}

func BenchmarkR1902EndSpikesForSeed(b *testing.B) {
	const seed int64 = 42
	_ = endSpikesForSeed(seed)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = endSpikesForSeed(seed)
	}
}

func BenchmarkR1902PlaceEndSpikeInChunk(b *testing.B) {
	r := &Router{setting: NoiseSetting{MinY: 0, Height: 128}}
	spikes := endSpikesForSeed(42)
	spike := spikes[0]
	chunk := NewGeneratedChunk(spike.centerX>>4, spike.centerZ>>4, 0, 128)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r.placeEndSpikeInChunk(chunk, spike)
	}
}

func BenchmarkR1902AdaptStructureTerrain(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	tpl := &structureTemplate{
		Size:    [3]int{4, 3, 4},
		Palette: []SurfaceBlock{{Name: "minecraft:air"}, {Name: "minecraft:stone_bricks"}},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 1},
			{Pos: [3]int{1, 0, 0}, State: 1},
			{Pos: [3]int{0, 0, 1}, State: 1},
			{Pos: [3]int{1, 0, 1}, State: 1},
		},
	}
	piece := structurePiece{
		template:          tpl,
		origin:            [3]int{4, 70, 4},
		terrainAdaptation: "minecraft:beard_thin",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		chunk.heights[4*16+4] = 60
		chunk.heights[4*16+5] = 60
		chunk.heights[5*16+4] = 60
		chunk.heights[5*16+5] = 60
		adaptStructureTerrain(chunk, piece)
	}
}

func BenchmarkR1902RootConfigCache(b *testing.B) {
	raw := json.RawMessage(`{"root_radius":3,"root_placement_attempts":20,"root_column_max_height":100,"root_state_provider":{"state":{"Name":"minecraft:rooted_dirt"}},"root_replaceable":"#minecraft:azalea_root_replaceable","hanging_root_radius":3,"hanging_root_placement_attempts":20,"hanging_roots_vertical_span":2,"hanging_root_state_provider":{"state":{"Name":"minecraft:hanging_roots"}}}`)
	_, _ = r1902GetRootSystemConfig(raw)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = r1902GetRootSystemConfig(raw)
	}
}

func BenchmarkR1902MonumentSnapshotRestore(b *testing.B) {
	r0 := &monumentRoom{id: 0}
	r1 := &monumentRoom{id: 1}
	r0.neighbors[monumentEast] = r1
	r1.neighbors[monumentWest] = r0
	layout := &monumentLayout{
		dir: fortNorth,
		box: fortBox{0, 40, 0, 58, 62, 58},
		children: []monumentChild{
			{kind: "entranceRoom", box: fortBox{0, 40, 0, 10, 50, 10}, room: r0},
			{kind: "coreRoom", box: fortBox{10, 40, 0, 20, 50, 10}, room: r1},
			{kind: "wingRoom", box: fortBox{20, 40, 0, 30, 50, 10}},
			{kind: "wingRoom", box: fortBox{30, 40, 0, 40, 50, 10}},
			{kind: "penthouse", box: fortBox{40, 50, 0, 50, 62, 10}},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		disk := snapshotMonument(layout)
		_, _ = restoreMonument(*disk)
	}
}

func BenchmarkR1902RuinedPortalEntries(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	tpl := &structureTemplate{
		Size:    [3]int{4, 4, 4},
		Palette: []SurfaceBlock{{Name: "minecraft:obsidian"}},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0},
			{Pos: [3]int{1, 0, 0}, State: 0},
			{Pos: [3]int{2, 0, 0}, State: 0},
			{Pos: [3]int{3, 0, 0}, State: 0},
		},
	}
	piece := structurePiece{template: tpl, origin: [3]int{4, 64, 4}}
	var buf [32]ruinedPortalOriginalEntry
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1902RuinedPortalOriginalEntriesBuf(chunk, piece, buf[:0])
	}
}
