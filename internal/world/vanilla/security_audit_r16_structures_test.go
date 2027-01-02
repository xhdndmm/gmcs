//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

func TestSecurityAuditR16StructureDataNilReceivers(t *testing.T) {
	var data *structureData
	if _, ok := data.Template("minecraft:missing"); ok {
		t.Fatal("expected nil structureData.Template to return false")
	}
	if _, err := data.ParsedTemplate("minecraft:missing"); err == nil {
		t.Fatal("expected nil structureData.ParsedTemplate to return error")
	}
	if _, ok := data.ProcessorList("minecraft:missing"); ok {
		t.Fatal("expected nil structureData.ProcessorList to return false")
	}
	if _, ok := data.TemplatePool("minecraft:missing"); ok {
		t.Fatal("expected nil structureData.TemplatePool to return false")
	}
}

func TestSecurityAuditR16TemplateNilAndEntityPosNaN(t *testing.T) {
	var tmpl *structureTemplate
	if got := tmpl.cachedJigsawBlocks(); got != nil {
		t.Fatalf("expected nil cachedJigsawBlocks, got %v", got)
	}
	if got := tmpl.jigsawBlocks(); got != nil {
		t.Fatalf("expected nil jigsawBlocks, got %v", got)
	}
	if got := tmpl.computeJigsawBlocks(); got != nil {
		t.Fatalf("expected nil computeJigsawBlocks, got %v", got)
	}
	if _, ok := templateEntityPos([]any{math.NaN(), 0.0, 0.0}); ok {
		t.Fatal("expected NaN entity pos to be rejected")
	}
	if _, ok := templateEntityPos([]any{math.Inf(1), 0.0, 0.0}); ok {
		t.Fatal("expected +Inf entity pos to be rejected")
	}
	if _, ok := templateEntityPos([]any{0.0, math.Inf(-1), 0.0}); ok {
		t.Fatal("expected -Inf entity pos to be rejected")
	}
	if got, ok := templateEntityPos([]any{1.5, 2.0, -3.5}); !ok || got != [3]float64{1.5, 2.0, -3.5} {
		t.Fatalf("expected valid entity pos, got %v, %v", got, ok)
	}
	// Nil chunk/template guards must not panic.
	placeTemplateWithSettingsMirror(nil, nil, nil, 0, 0, 0, rotateNone, false, false, nil, nil, "", [3]int{}, false, nil)
	placeTemplateWithSettingsMirror(&GeneratedChunk{}, nil, nil, 0, 0, 0, rotateNone, false, false, nil, nil, "", [3]int{}, false, nil)
}

func TestSecurityAuditR16JigsawNilAndCaps(t *testing.T) {
	rect := jigsawRectFromTemplate([3]int{5, 6, 7}, nil, rotateNone)
	if rect.minX != 5 || rect.maxX != 5 || rect.minY != 6 || rect.maxY != 6 || rect.minZ != 7 || rect.maxZ != 7 {
		t.Fatalf("unexpected rect for nil template: %+v", rect)
	}

	var nilRT *structureRuntime
	if _, ok := nilRT.jigsawElementTemplate(templatePoolElementDef{Type: "minecraft:single_pool_element", Location: "minecraft:a"}); ok {
		t.Fatal("expected nil runtime jigsawElementTemplate to return false")
	}
	if got := nilRT.shuffledPoolElements("minecraft:a", newLegacyRandom(1)); got != nil {
		t.Fatalf("expected nil shuffledPoolElements, got %v", got)
	}
	if got := nilRT.maxPoolHeight("minecraft:a"); got != 0 {
		t.Fatalf("expected 0 maxPoolHeight, got %d", got)
	}
	if got := nilRT.materializeListChildren(templatePoolElementDef{}, structurePiece{}, newLegacyRandom(1)); got != nil {
		t.Fatalf("expected nil materializeListChildren, got %v", got)
	}

	// Ensure shuffledPoolElements caps huge weights instead of OOMing.
	rt := &structureRuntime{
		data: &structureData{},
		pools: map[string]*templatePool{
			"minecraft:huge": {
				Elements: []templatePoolElement{
					{Weight: math.MaxInt32, Element: templatePoolElementDef{Type: "minecraft:empty_pool_element"}},
				},
			},
		},
	}
	got := rt.shuffledPoolElements("minecraft:huge", newLegacyRandom(42))
	if len(got) != maxShuffledPoolElements {
		t.Fatalf("expected shuffledPoolElements to cap at %d, got %d", maxShuffledPoolElements, len(got))
	}

	// Ensure materializeListChildren caps wide/exponential expansions.
	children := make([]templatePoolElement, 64)
	leaf := templatePoolElementDef{Type: "minecraft:feature_pool_element", Feature: "minecraft:oak"}
	for i := range children {
		children[i] = templatePoolElement{Weight: 1, Element: leaf}
	}
	node := templatePoolElementDef{Type: "minecraft:list_pool_element", Elements: children}
	parent := node
	for i := 0; i < 4; i++ {
		wrap := make([]templatePoolElement, 4)
		for j := range wrap {
			wrap[j] = templatePoolElement{Weight: 1, Element: parent}
		}
		parent = templatePoolElementDef{Type: "minecraft:list_pool_element", Elements: wrap}
	}
	materialized := rt.materializeListChildren(parent, structurePiece{}, newLegacyRandom(7))
	if len(materialized) != maxMaterializedListChildren {
		t.Fatalf("expected materializeListChildren to cap at %d, got %d", maxMaterializedListChildren, len(materialized))
	}
}

func TestSecurityAuditR16ProcessorsGuardsAndDepth(t *testing.T) {
	// Deeply nested JSON must be rejected by jsonNBTValue depth limit.
	var deep any = "leaf"
	for i := 0; i < maxJSONNBTDepth+10; i++ {
		deep = map[string]any{"nested": deep}
	}
	if _, ok := jsonNBTValue(deep); ok {
		t.Fatal("expected deeply nested JSON to be rejected by jsonNBTValue")
	}

	// Nil worldAt and nil limits map with rule.Limit > 0 must not panic.
	out := SurfaceBlock{Name: "minecraft:stone"}
	tmpl := &structureTemplate{
		rules: []processorRule{
			{
				InputType:    "minecraft:always_true",
				LocationType: "minecraft:always_true",
				Output:       &out,
				Limit:        1,
			},
		},
	}
	got, _, _ := applyTemplateRulesWithNBTAtStatus(tmpl, SurfaceBlock{Name: "minecraft:dirt"}, nil, nil, 0, 0, 0, nil, [3]int{})
	if got.Name != "minecraft:stone" {
		t.Fatalf("expected rule output minecraft:stone, got %s", got.Name)
	}

	// Nil random / clone / template guards must not panic.
	if _, ok := agedBlockState(SurfaceBlock{Name: "minecraft:stone_bricks"}, 1.0, nil); ok {
		t.Fatal("expected agedBlockState with nil random to return false")
	}
	if processorPositionPredicateMatches(processorRule{
		PositionType:      "minecraft:linear_pos",
		PositionMinDist:   0,
		PositionMaxDist:   10,
		PositionMinChance: 1,
		PositionMaxChance: 1,
	}, 5, 0, 0, [3]int{}, nil) {
		t.Fatal("expected processorPositionPredicateMatches with nil random to return false")
	}
	if processorLocationMatches("minecraft:random_block_match", "minecraft:stone", "", nil, 0.5, SurfaceBlock{Name: "minecraft:stone"}, nil) {
		t.Fatal("expected processorLocationMatches with nil random to return false")
	}
	applyRules(nil, nil, nil, 0)
	applyRuinedPortalBlockAge(nil, 0.5, [3]int{}, rotateNone, false)
	applyRuinedPortalBlackstone(nil)

	var nilRT *structureRuntime
	if gotTmpl := nilRT.applyProcessorList(tmpl, "minecraft:test", nil); gotTmpl != tmpl {
		t.Fatal("expected nil runtime applyProcessorList to return input template")
	}
}

func TestSecurityAuditR16PoolAliasesDepthAndOverflow(t *testing.T) {
	// Deeply nested group bindings should truncate at maxPoolAliasDepth without stack overflow.
	enc := encodedPoolAliasBinding{Type: "minecraft:direct", Alias: "minecraft:a", Target: "minecraft:b"}
	for i := 0; i < maxPoolAliasDepth+8; i++ {
		enc = encodedPoolAliasBinding{
			Type:   "minecraft:random_group",
			Groups: []encodedPoolAliasGroup{{Weight: 1, Data: []encodedPoolAliasBinding{enc}}},
		}
	}
	converted := convertPoolAliasBinding(enc)
	aliases := make(map[string]string)
	applyPoolAliasBindings([]poolAliasBinding{converted}, aliases, newLegacyRandom(1))

	// Weight overflow and nil random guards.
	if idx := poolAliasWeightedIndex(nil, []int{1, 2}); idx != -1 {
		t.Fatalf("expected -1 for nil random, got %d", idx)
	}
	if idx := poolAliasWeightedIndex(newLegacyRandom(1), []int{math.MaxInt32, math.MaxInt32}); idx < 0 || idx > 1 {
		t.Fatalf("expected valid index with large weights, got %d", idx)
	}
}

func TestSecurityAuditR16StructuresMiscGuards(t *testing.T) {
	// structure_store: nil runtime must return false cleanly.
	if _, ok := (&structureStartStore{}).load(structureStartKey{}, nil); ok {
		t.Fatal("expected load with nil runtime to return false")
	}

	// monument_store & monument nil guards.
	if got := snapshotMonument(nil); got != nil {
		t.Fatalf("expected nil snapshotMonument, got %+v", got)
	}
	if monumentSurroundingsAllowed(nil, 0, 0, 0) {
		t.Fatal("expected monumentSurroundingsAllowed with nil biomes to return false")
	}
	placeMonumentPiece(nil, structurePiece{monument: &monumentLayout{}}, nil, 63)
	(&monumentLayout{}).addRoom("test", nil, 1, 1, 1, 0)

	// piece_emitter, structure_adapt, structure_beard, structure_blocks, structure_template_shapes.
	fillPieceBox(0, 0, 0, 1, 1, 1, SurfaceBlock{}, SurfaceBlock{}, true, nil, nil)
	adaptStructureTerrain(nil, structurePiece{template: &structureTemplate{}})
	if got := (*Router)(nil).beardifierForCoords(0, 0, nil); got != nil {
		t.Fatalf("expected nil beardifierForCoords, got %+v", got)
	}
	placeStructureBlocks(nil, structurePiece{})
	updateTemplateWater(nil, nil, [][3]int{{0, 0, 0}}, nil)
	if got := templateStairShape(SurfaceBlock{Name: "minecraft:oak_stairs", Properties: map[string]string{"facing": "north"}}, nil, 0, 0, 0); got != "straight" {
		t.Fatalf("expected straight stair shape with nil world, got %s", got)
	}
	refreshTemplateShape(nil, nil, 0, 0, 0)

	// end_city, mansion, missing, scattered, stronghold.
	if got := (*structureRuntime)(nil).buildEndCity(0, 0, 0, nil); got != nil {
		t.Fatalf("expected nil buildEndCity, got %+v", got)
	}
	placeEndCityMarker(nil, nbtCompound{"mode": "DATA", "metadata": "Sentry"}, 0, 0, 0, rotateNone, nil)
	if (&endCityLayout{}).recursive(nil, endCityPiece{}, 1, [3]int{}, nil) {
		t.Fatal("expected endCityLayout.recursive with nil pieces to return false")
	}
	placeMansionFoundation(nil, nil, 64)
	placeMansionMarker(nil, nbtCompound{"mode": "DATA"}, 0, 0, 0, rotateNone, nil)
	if got := (&mansionPlacer{}).roomName(0, 99, false); got != "" {
		t.Fatalf("expected empty roomName for invalid kind, got %q", got)
	}
	placeIglooPiece(nil, structurePiece{}, nil)
	placeOceanRuinPiece(nil, structurePiece{}, nil, 63)
	if got := oceanRuinNextIntBetween(nil, 5, 10); got != 5 {
		t.Fatalf("expected lo=5 for nil random, got %d", got)
	}
	placeScatteredPiece(nil, structurePiece{scattered: &scatteredPieceData{}}, nil)
	placeStrongholdPiece(nil, structurePiece{stronghold: &strongholdPieceData{}}, nil)

	// structures_special: ringStateFor count cap and empty specialBlockBuilder.piece size.
	rt := &structureRuntime{}
	state := rt.ringStateFor(123, 0, structureSetDefinition{Count: 100000, Distance: 32, Spread: 3})
	if len(state.rawOrigins) != maxConcentricRingCount {
		t.Fatalf("expected ringStateFor count cap %d, got %d", maxConcentricRingCount, len(state.rawOrigins))
	}
	var emptyBuilder specialBlockBuilder
	emptyPiece := emptyBuilder.piece("minecraft:empty", [3]int{})
	if emptyPiece.size != [3]int{0, 0, 0} {
		t.Fatalf("expected zero size for empty specialBlockBuilder, got %v", emptyPiece.size)
	}
	(*Router)(nil).applyConcentricStructures(nil, 0, structureSetDefinition{}, nil, 0, nil, nil, false)

	// structures.go helpers.
	(*Router)(nil).placeStructurePieces(nil, nil, nil, nil, nil, false)
	shuffleList([]int{1, 2, 3}, nil)
	if h := rt.startHeight(nil, structureDefinition{}, 0, 0); h != 64 {
		t.Fatalf("expected fallback height 64, got %d", h)
	}
	if h := rt.worldgenSurfaceHeight(nil, 0, 0); h != 64 {
		t.Fatalf("expected fallback surface height 64, got %d", h)
	}
	if rt.biomeAllowed(structureDefinition{Biomes: "minecraft:plains"}, nil, 0, 0, 0) {
		t.Fatal("expected biomeAllowed with nil biomes to return false")
	}
	if idx := chooseWeightedStructureIndex([]weightedStructure{{Weight: math.MaxInt32}, {Weight: math.MaxInt32}}, newLegacyRandom(1)); idx < 0 || idx > 1 {
		t.Fatalf("expected valid weighted index, got %d", idx)
	}
	if _, _, ok := LocateStructure(0, "minecraft:overworld", "minecraft:village", 0, 0, -5); ok {
		t.Fatal("expected negative radiusChunks to return false")
	}
}
