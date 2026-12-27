//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"

	"gmcs/internal/registry"
)

func TestTreeReplaceableByTreesUsesOfficialTag(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"minecraft:air", true},
		{"minecraft:oak_leaves", true},
		{"minecraft:short_grass", true},
		{"minecraft:leaf_litter", true},
		{"minecraft:water", true},
		{"minecraft:oak_log", false},
		{"minecraft:torch", false},
		{"minecraft:stone", false},
	}
	for _, tc := range cases {
		block := SurfaceBlock{Name: tc.name}
		if got := treeReplaceableByTrees(block); got != tc.want {
			t.Errorf("treeReplaceableByTrees(%s)=%v, want %v", tc.name, got, tc.want)
		}
		if got := treeIsFree(block); got != tc.want {
			t.Errorf("treeIsFree(%s)=%v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTreeFitsRejectsLogsAndAcceptsLeaves(t *testing.T) {
	router := mustRouter(t, 4321)
	config := treeConfiguration{
		foliageType:      "minecraft:blob_foliage_placer",
		foliageHeight:    2,
		foliageRadius:    intProvider{kind: "minecraft:constant", constant: 2},
		foliageOffset:    intProvider{kind: "minecraft:constant", constant: 0},
		minimumSizeLimit: 1,
		minimumLower:     1,
		minimumUpper:     1,
	}
	makeChunk := func(obstacle string) *GeneratedChunk {
		chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlock(x, 63, z, SurfaceBlock{Name: "minecraft:stone"})
				chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:air"})
				for y := 65; y < 72; y++ {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
				}
			}
		}
		chunk.SetBlock(8, 67, 8, SurfaceBlock{Name: obstacle})
		return chunk
	}
	logChunk := makeChunk("minecraft:oak_log")
	if _, ok := router.treeFits(logChunk, nil, config, 8, 64, 8, 5); ok {
		t.Fatal("treeFits accepted a trunk through an existing oak_log")
	}
	leafChunk := makeChunk("minecraft:oak_leaves")
	if _, ok := router.treeFits(leafChunk, nil, config, 8, 64, 8, 5); !ok {
		t.Fatal("treeFits rejected a trunk through replaceable oak_leaves")
	}
}

func TestOceanFloorHeightIgnoresNonBlocksMotionStates(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	defer chunk.Release()
	chunk.SetBlock(1, 60, 1, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(1, 65, 1, SurfaceBlock{
		Name:       "minecraft:snow",
		Properties: map[string]string{"layers": "1"},
	})
	if got := chunk.OceanFloorHeight(1, 1); got != 60 {
		t.Fatalf("ocean floor height after snow = %d, want 60 (snow blocksMotion=false)", got)
	}
	chunk.SetBlock(1, 66, 1, SurfaceBlock{Name: "minecraft:short_grass"})
	if got := chunk.OceanFloorHeight(1, 1); got != 60 {
		t.Fatalf("ocean floor height after short_grass = %d, want 60", got)
	}
	// AnyOceanFloorAtLeast 使用同一 OCEAN_FLOOR_WG 高度图快照。
	world := router.newFeatureWorld(chunk)
	if world.AnyOceanFloorAtLeast(0, 0, 15, 15, 65) {
		t.Fatal("ore ocean-floor threshold counted snow/short_grass as blocksMotion")
	}
	chunk.SetBlock(1, 70, 1, SurfaceBlock{Name: "minecraft:oak_leaves"})
	if got := chunk.OceanFloorHeight(1, 1); got != 70 {
		t.Fatalf("ocean floor height after leaves = %d, want 70", got)
	}
	world = router.newFeatureWorld(chunk)
	if !world.AnyOceanFloorAtLeast(0, 0, 15, 15, 70) {
		t.Fatal("ore ocean-floor threshold missed leaves at y=70")
	}
	if world.AnyOceanFloorAtLeast(0, 0, 15, 15, 71) {
		t.Fatal("ore ocean-floor threshold over-counted above leaves")
	}
}

func TestStrongholdMineshaftBeardifierSubBoxes(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	stronghold := runtime.buildStructure(runtime.defs["minecraft:stronghold"], 4321, 0, 0, 0, 0, router)
	if stronghold == nil || len(stronghold.pieces) == 0 {
		t.Fatal("stronghold start missing")
	}
	sp := stronghold.pieces[0]
	if sp.terrainAdaptation != "minecraft:bury" {
		t.Fatalf("stronghold terrain adaptation = %q, want minecraft:bury", sp.terrainAdaptation)
	}
	if len(sp.beardBoxes) == 0 {
		t.Fatal("stronghold piece did not expose expanded beard sub-boxes")
	}
	for _, box := range sp.beardBoxes {
		if box.MinX < sp.origin[0] || box.MinY < sp.origin[1] || box.MinZ < sp.origin[2] ||
			box.MaxX > sp.origin[0]+sp.size[0]-1 ||
			box.MaxY > sp.origin[1]+sp.size[1]-1 ||
			box.MaxZ > sp.origin[2]+sp.size[2]-1 {
			t.Fatalf("stronghold sub-box %+v outside piece box origin=%v size=%v", box, sp.origin, sp.size)
		}
	}
	mineshaft := runtime.buildStructure(runtime.defs["minecraft:mineshaft"], 4321, 0, 0, 0, 0, router)
	if mineshaft == nil || len(mineshaft.pieces) == 0 {
		t.Fatal("mineshaft start missing")
	}
	mp := mineshaft.pieces[0]
	if mp.mineshaft == nil {
		t.Fatal("mineshaft has no exact piece")
	}
	wantOrigin := [3]int{mp.mineshaft.box.minX, mp.mineshaft.box.minY, mp.mineshaft.box.minZ}
	if mp.origin != wantOrigin {
		t.Fatalf("mineshaft origin = %v, want piece box min corner %v", mp.origin, wantOrigin)
	}
}

func TestOreDiscardZeroPlacementOnSolidTerrain(t *testing.T) {
	router := mustRouter(t, 4321)
	run := func() (int, int64) {
		chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
		defer chunk.Release()
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := 60; y <= 68; y++ {
					chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
				}
			}
		}
		world := router.newFeatureWorld(chunk)
		random := newLegacyRandom(123)
		router.placeOre(world, random, oreConfiguration{
			size:    8,
			discard: 0,
			targets: []oreTarget{{
				state: SurfaceBlock{Name: "minecraft:iron_ore"},
				block: "minecraft:stone",
			}},
		}, 8, 64, 8)
		count := 0
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == "minecraft:iron_ore" {
				count++
			}
		})
		return count, random.nextLong()
	}
	a, ra := run()
	b, rb := run()
	if a == 0 || a != b || ra != rb {
		t.Fatalf("discard=0 ore placement mismatch: count=%d/%d random=%d/%d", a, b, ra, rb)
	}
	if registry.BlockStateIDs["minecraft:iron_ore"] == 0 {
		t.Fatal("iron_ore state missing")
	}
}

func TestMangrovePropaguleWouldSurvive(t *testing.T) {
	router := mustRouter(t, 4321)
	pred := &blockPredicate{kind: "minecraft:would_survive", state: "minecraft:mangrove_propagule"}
	cases := []struct {
		name   string
		at     string
		below  string
		expect bool
	}{
		{"air_on_mud", "minecraft:air", "minecraft:mud", true},
		{"water_on_mud", "minecraft:water", "minecraft:mud", true},
		{"water_on_clay", "minecraft:water", "minecraft:clay", true},
		{"air_on_muddy_roots", "minecraft:air", "minecraft:muddy_mangrove_roots", true},
		{"air_on_mangrove_leaves", "minecraft:air", "minecraft:mangrove_leaves", false},
		{"air_on_mangrove_log", "minecraft:air", "minecraft:mangrove_log", false},
		{"air_on_stone", "minecraft:air", "minecraft:stone", false},
	}
	for _, tc := range cases {
		chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
		chunk.SetBlock(8, 63, 8, SurfaceBlock{Name: tc.below})
		chunk.SetBlock(8, 64, 8, SurfaceBlock{Name: tc.at})
		got := router.blockPredicateMatchesAt(chunk, nil, pred, 8, 64, 8)
		if got != tc.expect {
			t.Errorf("%s: would_survive(mangrove_propagule)=%v, want %v", tc.name, got, tc.expect)
		}
	}
}

func TestMangroveRootPlacerAndDecoratorParsed(t *testing.T) {
	router := mustRouter(t, 4321)
	for _, name := range []string{"minecraft:mangrove", "minecraft:tall_mangrove"} {
		raw, ok := router.features.configured[name]
		if !ok {
			t.Fatalf("missing configured feature %s", name)
		}
		var cfg struct {
			Config json.RawMessage `json:"config"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		tree, err := parseTreeConfiguration(cfg.Config)
		if err != nil || tree == nil {
			t.Fatalf("%s did not parse as tree: %v", name, err)
		}
		if tree.rootPlacer == nil {
			t.Fatalf("%s missing rootPlacer", name)
		}
		if tree.rootPlacer.maxRootLength != 15 || tree.rootPlacer.maxRootWidth != 8 {
			t.Fatalf("%s rootPlacer limits=(%d,%d), want (15,8)", name, tree.rootPlacer.maxRootLength, tree.rootPlacer.maxRootWidth)
		}
		if tree.trunkCanGrowThroughTag != "minecraft:mangrove_logs_can_grow_through" {
			t.Fatalf("%s trunkCanGrowThroughTag=%q", name, tree.trunkCanGrowThroughTag)
		}
		foundAttached := false
		for _, dec := range tree.decorators {
			if dec.kind == "minecraft:attached_to_leaves" && dec.provider != nil {
				foundAttached = true
			}
		}
		if !foundAttached {
			t.Fatalf("%s attached_to_leaves decorator missing block_provider", name)
		}
	}
}

func TestWaterloggedVegetationPatchPlacesPool(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 20; y <= 30; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:deepslate"})
			}
			for y := 31; y <= 36; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	world := router.newFeatureWorld(chunk)
	cfg, err := parseVegetationPatchConfiguration(json.RawMessage(`{
		"replaceable": "#minecraft:lush_ground_replaceable",
		"ground_state": {"type": "minecraft:simple_state_provider", "state": {"Name": "minecraft:clay"}},
		"vegetation_feature": {"feature": "minecraft:dripleaf", "placement": []},
		"surface": "floor",
		"depth": 2,
		"extra_bottom_block_chance": 0.0,
		"vertical_range": 5,
		"vegetation_chance": 0.0,
		"xz_radius": 2,
		"extra_edge_column_chance": 0.0
	}`))
	if err != nil {
		t.Fatalf("parseVegetationPatchConfiguration: %v", err)
	}
	cfg.waterlogged = true
	router.placeVegetationPatch(chunk, world, newLegacyRandom(42), *cfg, 8, 31, 8)
	// Center cell (8,30,8) is enclosed by solid neighbors and must become water.
	if got := world.BlockAt(8, 30, 8).Name; got != "minecraft:water" {
		t.Fatalf("center pool cell (8,30,8)=%q, want minecraft:water", got)
	}
	// Beneath the water cell, depth=2 placed clay at (8,29,8).
	if got := world.BlockAt(8, 29, 8).Name; got != "minecraft:clay" {
		t.Fatalf("sub-pool clay cell (8,29,8)=%q, want minecraft:clay", got)
	}
}

func TestBlockColumnPrioritizeTipAndCrossChunk(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	world := router.newFeatureWorld(chunk)
	// Place ceiling at y=40, 2 air blocks at y=39,38, and stone floor at y=37 at x=16 (neighbor chunk).
	world.SetBlock(16, 40, 8, SurfaceBlock{Name: "minecraft:stone"})
	world.SetBlock(16, 39, 8, SurfaceBlock{Name: "minecraft:air"})
	world.SetBlock(16, 38, 8, SurfaceBlock{Name: "minecraft:air"})
	world.SetBlock(16, 37, 8, SurfaceBlock{Name: "minecraft:stone"})

	raw := json.RawMessage(`{
		"allowed_placement": {"type": "minecraft:matching_blocks", "blocks": "minecraft:air"},
		"direction": "down",
		"prioritize_tip": true,
		"layers": [
			{"height": 3, "provider": {"type": "minecraft:simple_state_provider", "state": {"Name": "minecraft:cave_vines_plant"}}},
			{"height": 1, "provider": {"type": "minecraft:simple_state_provider", "state": {"Name": "minecraft:cave_vines"}}}
		]
	}`)
	router.placeBlockColumnInWorld(chunk, world, newLegacyRandom(7), raw, 16, 39, 8)
	if got := world.BlockAt(16, 39, 8).Name; got != "minecraft:cave_vines_plant" {
		t.Fatalf("top block at (16,39,8)=%q, want minecraft:cave_vines_plant", got)
	}
	if got := world.BlockAt(16, 38, 8).Name; got != "minecraft:cave_vines" {
		t.Fatalf("tip block at (16,38,8)=%q, want minecraft:cave_vines (prioritize_tip)", got)
	}
}

func TestSculkPatchCrossChunkSpread(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	world := router.newFeatureWorld(chunk)
	for x := 10; x <= 21; x++ {
		for z := 3; z <= 13; z++ {
			for y := 10; y <= 14; y++ {
				world.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:deepslate"})
			}
			for y := 15; y <= 18; y++ {
				world.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:air"})
			}
		}
	}
	raw := json.RawMessage(`{
		"can_place_sculk_catalyst": false,
		"charge_count": 10,
		"amount_per_charge": 32,
		"spread_attempts": 64,
		"growth_rounds": 1,
		"spread_rounds": 1,
		"extra_rare_growths": 0,
		"catalyst_chance": 0
	}`)
	router.placeSculkPatchInWorld(chunk, world, newLegacyRandom(99), raw, 15, 15, 8)
	neighborSculk := 0
	for x := 16; x <= 21; x++ {
		for z := 3; z <= 13; z++ {
			for y := 10; y <= 16; y++ {
				name := world.BlockAt(x, y, z).Name
				if name == "minecraft:sculk" || name == "minecraft:sculk_vein" {
					neighborSculk++
				}
			}
		}
	}
	if neighborSculk == 0 {
		t.Fatalf("expected sculk_patch near x=15 to spread across chunk boundary into x>=16, got 0 blocks")
	}
}

func TestMonsterRoomUnsupportedBoundaryClearsToCaveAirAndOrientsChest(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	// Fill a solid stone volume around (8, 20, 8) covering the maximum 9×7×9 dungeon box.
	for x := 2; x <= 14; x++ {
		for z := 2; z <= 14; z++ {
			for y := 17; y <= 26; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
		}
	}
	// Open a single doorway on the north/west side at y=20..21 so openings is in [1, 5],
	// and carve air underneath (8, 21, z) across candidate boundary walls so an unsupported
	// boundary wall block exists at py=21 while leaving the floor mostly intact.
	// Using legacyRandom(1): check which widthX/widthZ it picks deterministically.
	probe := newLegacyRandom(1)
	widthX := probe.nextIntBounded(2) + 2
	widthZ := probe.nextIntBounded(2) + 2
	minX, maxX := -widthX-1, widthX+1
	minZ, maxZ := -widthZ-1, widthZ+1
	// Create 1 valid opening on the minX wall at (8+minX, 20, 8) and (8+minX, 21, 8).
	chunk.SetBlock(8+minX, 20, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(8+minX, 21, 8, SurfaceBlock{Name: "minecraft:air"})
	// Create an unsupported boundary wall position on the maxX wall:
	// stone at (8+maxX, 22, 8) with air below at (8+maxX, 21, 8).
	chunk.SetBlock(8+maxX, 21, 8, SurfaceBlock{Name: "minecraft:air"})
	chunk.SetBlock(8+maxX, 22, 8, SurfaceBlock{Name: "minecraft:stone"})
	// Place a non-solid water block on the maxZ wall with solid stone beneath it;
	// vanilla state.isSolid() skips non-solid boundary blocks instead of turning them into cobblestone.
	chunk.SetBlock(8, 22, 8+maxZ, SurfaceBlock{Name: "minecraft:water"})

	world := router.newFeatureWorld(chunk)
	router.placeMonsterRoomInWorld(chunk, world, newLegacyRandom(1), 8, 20, 8)

	if got := chunk.BlockAt(8+maxX, 22, 8).Name; got != "minecraft:cave_air" {
		t.Fatalf("expected unsupported boundary wall block to become minecraft:cave_air, got %q", got)
	}
	if got := chunk.BlockAt(8, 22, 8+maxZ).Name; got != "minecraft:water" {
		t.Fatalf("expected non-solid boundary block to remain minecraft:water, got %q", got)
	}

	// Verify every generated dungeon chest faces away from its single adjacent solid wall.
	chests := 0
	for x := 8 + minX; x <= 8+maxX; x++ {
		for z := 8 + minZ; z <= 8+maxZ; z++ {
			blk := chunk.BlockAt(x, 20, z)
			if blk.Name != "minecraft:chest" {
				continue
			}
			chests++
			facing := blk.Properties["facing"]
			if facing == "" {
				t.Fatalf("chest at (%d,20,%d) missing facing property", x, z)
			}
			expected := ""
			solidCount := 0
			for _, d := range [][4]any{
				{1, 0, 0, "west"},
				{-1, 0, 0, "east"},
				{0, 0, 1, "north"},
				{0, 0, -1, "south"},
			} {
				if isSolidBlock(chunk.BlockAt(x+d[0].(int), 20+d[1].(int), z+d[2].(int))) {
					solidCount++
					expected = d[3].(string)
				}
			}
			if solidCount == 1 && facing != expected {
				t.Fatalf("chest at (%d,20,%d) facing=%q, want %q", x, z, facing, expected)
			}
		}
	}
	if chests == 0 {
		t.Fatalf("expected at least one dungeon chest to be placed")
	}
}

func TestGeodeWaterSourceRejectsLava(t *testing.T) {
	if !geodeWaterSource(SurfaceBlock{Name: "minecraft:water"}) {
		t.Fatalf("default minecraft:water should be treated as water source")
	}
	if !geodeWaterSource(SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}) {
		t.Fatalf("level=0 minecraft:water should be treated as water source")
	}
	if geodeWaterSource(SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "1"}}) {
		t.Fatalf("flowing water (level=1) should not be treated as water source")
	}
	if geodeWaterSource(SurfaceBlock{Name: "minecraft:lava"}) {
		t.Fatalf("minecraft:lava should not be treated as water source")
	}
	if geodeWaterSource(SurfaceBlock{Name: "minecraft:lava", Properties: map[string]string{"level": "0"}}) {
		t.Fatalf("level=0 minecraft:lava should not be treated as water source")
	}
	if geodeCanClusterGrow(SurfaceBlock{Name: "minecraft:lava"}) {
		t.Fatalf("amethyst clusters must not grow into lava")
	}
	if !geodeCanClusterGrow(SurfaceBlock{Name: "minecraft:air"}) || !geodeCanClusterGrow(SurfaceBlock{Name: "minecraft:water"}) {
		t.Fatalf("amethyst clusters should grow into air and source water")
	}
}
