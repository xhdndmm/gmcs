//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"testing"
)

func TestResidualP0RotateSurfaceBlock(t *testing.T) {
	// 90° clockwise rotation: north -> east, east -> south, south -> west, west -> north.
	fence := SurfaceBlock{
		Name: "minecraft:oak_fence",
		Properties: map[string]string{
			"north": "true",
			"east":  "false",
			"south": "false",
			"west":  "false",
		},
	}
	rotFence := rotateSurfaceBlock(fence, rotateClockwise90, false)
	if rotFence.Properties["east"] != "true" || rotFence.Properties["north"] != "false" {
		t.Fatalf("expected north->east on CW90 fence rotation, got %v", rotFence.Properties)
	}

	// Jigsaw/crafter orientation: front_top must rotate both horizontal parts.
	jigsaw := SurfaceBlock{
		Name:       "minecraft:jigsaw",
		Properties: map[string]string{"orientation": "north_up"},
	}
	rotJigsaw := rotateSurfaceBlock(jigsaw, rotateClockwise90, false)
	if rotJigsaw.Properties["orientation"] != "east_up" {
		t.Fatalf("expected orientation east_up, got %q", rotJigsaw.Properties["orientation"])
	}
	jigsawTop := SurfaceBlock{
		Name:       "minecraft:jigsaw",
		Properties: map[string]string{"orientation": "up_north"},
	}
	rotJigsawTop := rotateSurfaceBlock(jigsawTop, rotateClockwise90, false)
	if rotJigsawTop.Properties["orientation"] != "up_east" {
		t.Fatalf("expected orientation up_east, got %q", rotJigsawTop.Properties["orientation"])
	}

	// Door hinge: should NOT flip on pure rotation, SHOULD flip on mirror.
	door := SurfaceBlock{
		Name:       "minecraft:oak_door",
		Properties: map[string]string{"facing": "north", "hinge": "left"},
	}
	rotDoor := rotateSurfaceBlock(door, rotateClockwise90, false)
	if rotDoor.Properties["hinge"] != "left" {
		t.Fatalf("expected hinge unchanged on pure rotation, got %q", rotDoor.Properties["hinge"])
	}
	mirDoor := rotateSurfaceBlock(door, rotateNone, true)
	if mirDoor.Properties["hinge"] != "right" {
		t.Fatalf("expected hinge flipped on mirror, got %q", mirDoor.Properties["hinge"])
	}

	// Stairs shape: should NOT flip on CW90 without mirror; SHOULD flip on mirror when east/west.
	stairs := SurfaceBlock{
		Name:       "minecraft:oak_stairs",
		Properties: map[string]string{"facing": "east", "shape": "inner_left"},
	}
	rotStairs := rotateSurfaceBlock(stairs, rotateClockwise90, false)
	if rotStairs.Properties["shape"] != "inner_left" {
		t.Fatalf("expected stairs shape preserved on pure rotation, got %q", rotStairs.Properties["shape"])
	}
	mirStairs := rotateSurfaceBlock(stairs, rotateNone, true)
	if mirStairs.Properties["shape"] != "inner_right" {
		t.Fatalf("expected stairs shape flipped on mirror for east/west, got %q", mirStairs.Properties["shape"])
	}
}

func TestResidualP0RotateMansionBlockMirrorX(t *testing.T) {
	stairsEW := SurfaceBlock{
		Name:       "minecraft:dark_oak_stairs",
		Properties: map[string]string{"facing": "east", "shape": "inner_left"},
	}
	if got := rotateMansionBlock(stairsEW, rotateNone, true, false); got.Properties["shape"] != "inner_right" {
		t.Fatalf("expected mirrorX to flip east stairs inner_left -> inner_right, got %q", got.Properties["shape"])
	}
	stairsNS := SurfaceBlock{
		Name:       "minecraft:dark_oak_stairs",
		Properties: map[string]string{"facing": "north", "shape": "inner_left"},
	}
	if got := rotateMansionBlock(stairsNS, rotateNone, false, true); got.Properties["shape"] != "inner_right" {
		t.Fatalf("expected mirrorZ to flip north stairs inner_left -> inner_right, got %q", got.Properties["shape"])
	}
}

func TestResidualP0FortressSetLocalRotatesState(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	box := fortBox{minX: 2, minY: 64, minZ: 2, maxX: 6, maxY: 70, maxZ: 6}
	em := &fortressEmitter{
		chunk: chunk,
		data:  &fortressPieceData{box: box, dir: fortEast},
	}
	stairs := SurfaceBlock{
		Name:       "minecraft:nether_brick_stairs",
		Properties: map[string]string{"facing": "south"},
	}
	em.setLocal(1, 1, 1, stairs)
	wx, wy, wz := em.worldPos(1, 1, 1)
	got := chunk.BlockAt(wx, wy, wz)
	expected := shTransformState(stairs, fortEast)
	if got.Properties["facing"] != expected.Properties["facing"] {
		t.Fatalf("expected rotated facing %q, got %q", expected.Properties["facing"], got.Properties["facing"])
	}
}

func TestResidualP0ChooseLootEntrySingleRoll(t *testing.T) {
	entries := []lootEntryConfig{
		{
			Type:   "minecraft:item",
			Name:   "minecraft:diamond",
			Weight: 1,
			Conditions: []json.RawMessage{
				json.RawMessage(`{"condition":"minecraft:random_chance","chance":0.5}`),
			},
		},
	}
	rng := newLegacyRandom(123456789)
	const trials = 2000
	hits := 0
	for i := 0; i < trials; i++ {
		if _, ok := chooseLootEntry(nil, entries, rng); ok {
			hits++
		}
	}
	// Single roll at p=0.5 yields ~1000 hits; double roll at p=0.25 would yield ~500.
	if hits < 850 || hits > 1150 {
		t.Fatalf("expected ~50%% pass rate for single-roll 0.5 chance, got %d/%d", hits, trials)
	}
}

func TestResidualP0MineshaftFaceSturdy(t *testing.T) {
	nonSturdy := []SurfaceBlock{
		{Name: "minecraft:air"},
		{Name: "minecraft:cobweb"},
		{Name: "minecraft:rail"},
		{Name: "minecraft:torch"},
		{Name: "minecraft:wall_torch"},
		{Name: "minecraft:oak_fence"},
		{Name: "minecraft:oak_slab", Properties: map[string]string{"type": "bottom"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"half": "bottom"}},
	}
	for _, b := range nonSturdy {
		if msFaceSturdy(b) {
			t.Fatalf("expected %+v not to be sturdy", b)
		}
	}
	sturdy := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:oak_planks"},
		{Name: "minecraft:oak_slab", Properties: map[string]string{"type": "top"}},
		{Name: "minecraft:oak_slab", Properties: map[string]string{"type": "double"}},
		{Name: "minecraft:oak_stairs", Properties: map[string]string{"half": "top"}},
	}
	for _, b := range sturdy {
		if !msFaceSturdy(b) {
			t.Fatalf("expected %+v to be sturdy", b)
		}
	}
}

func TestResidualP0LeafDistanceBFSIsolation(t *testing.T) {
	// Place a chain: log at (4,64,4), leafA at (5,64,4), leafB at (6,64,4),
	// and a second log at (5,64,5) adjacent to leafA.
	// When BFS pops leafA at distance 1, visiting the second log at (5,64,5) has
	// meta.distance == 0; it must NOT lower `distance` from 1 to 0 for leafA's
	// sibling neighbor leafB at (6,64,4) (which must stay at distance 2).
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	logBlock := SurfaceBlock{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}}
	leafBlock := SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "7", "persistent": "false", "waterlogged": "false"}}

	chunk.SetBlock(4, 64, 4, logBlock)
	chunk.SetBlock(5, 64, 4, leafBlock)
	chunk.SetBlock(6, 64, 4, leafBlock)
	chunk.SetBlock(5, 64, 5, logBlock)

	lo := featurePosition{3, 63, 3}
	hi := featurePosition{7, 65, 7}
	logs := []featurePosition{{4, 64, 4}}
	var scratch treePlacementScratch
	finishTreePlacementBitset(chunk, nil, lo, hi, hi.x-lo.x+1, hi.y-lo.y+1, hi.z-lo.z+1, logs, nil, &scratch)

	gotB := chunk.BlockAt(6, 64, 4)
	if gotB.Properties["distance"] != "2" {
		t.Fatalf("expected leafB distance=2, got %q (bitset)", gotB.Properties["distance"])
	}

	// Repeat for map path.
	chunk2 := NewGeneratedChunk(0, 0, 0, 128)
	chunk2.SetBlock(4, 64, 4, logBlock)
	chunk2.SetBlock(5, 64, 4, leafBlock)
	chunk2.SetBlock(6, 64, 4, leafBlock)
	chunk2.SetBlock(5, 64, 5, logBlock)
	var scratch2 treePlacementScratch
	finishTreePlacementMap(chunk2, nil, lo, hi, logs, nil, &scratch2)

	gotB2 := chunk2.BlockAt(6, 64, 4)
	if gotB2.Properties["distance"] != "2" {
		t.Fatalf("expected leafB distance=2, got %q (map)", gotB2.Properties["distance"])
	}
}

func TestResidualP0SurfaceContextNilBiomesGuard(t *testing.T) {
	ctx := &surfaceContext{
		blockX:    0,
		blockY:    80,
		blockZ:    0,
		biomeName: "minecraft:plains",
	}
	// Must not panic when biomes is nil and hasBiome is false.
	_ = ctx.coldEnoughToSnow()
	temp := ctx.heightAdjustedTemperature()
	if math.IsNaN(float64(temp)) {
		t.Fatalf("unexpected NaN temperature")
	}
}

func TestResidualP0JavaHalfUpRounding(t *testing.T) {
	// Java Math.round(-0.5) == 0, whereas Go math.Round(-0.5) == -1.
	if got := int(math.Floor(-0.5 + 0.5)); got != 0 {
		t.Fatalf("expected floor(-0.5+0.5) == 0, got %d", got)
	}
}
