package vanilla

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestSecurityAuditR16_ParserDepthCaps(t *testing.T) {
	// Deeply nested block_predicate
	bp := `{"type":"minecraft:true"}`
	for i := 0; i <= maxFeatureParseDepth+2; i++ {
		bp = `{"type":"minecraft:not","predicate":` + bp + `}`
	}
	if _, err := parseBlockPredicate(json.RawMessage(bp)); err == nil {
		t.Fatal("expected parseBlockPredicate to reject deeply nested predicate")
	}

	// Deeply nested state_provider
	sp := `{"type":"minecraft:simple_state_provider","state":"minecraft:stone"}`
	for i := 0; i <= maxFeatureParseDepth+2; i++ {
		sp = `{"type":"minecraft:randomized_int_state_provider","property":"age","values":0,"source":` + sp + `}`
	}
	if _, err := parseStateProvider(json.RawMessage(sp)); err == nil {
		t.Fatal("expected parseStateProvider to reject deeply nested source")
	}

	// Deeply nested int_provider
	ip := `1`
	for i := 0; i <= maxFeatureParseDepth+2; i++ {
		ip = `{"type":"minecraft:clamped","min_inclusive":0,"max_inclusive":10,"source":` + ip + `}`
	}
	if _, err := parseIntProvider(json.RawMessage(ip)); err == nil {
		t.Fatal("expected parseIntProvider to reject deeply nested source")
	}

	// Deeply nested surface rule
	sr := `{"type":"minecraft:block","result_state":{"Name":"minecraft:stone"}}`
	for i := 0; i <= maxSurfaceRuleDepth+2; i++ {
		sr = `{"type":"minecraft:sequence","sequence":[` + sr + `]}`
	}
	if _, problems := parseSurfaceRule(nil, nil, "root", json.RawMessage(sr)); len(problems) == 0 {
		t.Fatal("expected parseSurfaceRule to reject deeply nested sequence")
	}

	// Deeply nested surface condition
	sc := `{"type":"minecraft:hole"}`
	for i := 0; i <= maxSurfaceRuleDepth+2; i++ {
		sc = `{"type":"minecraft:not","invert":` + sc + `}`
	}
	if _, problems := parseSurfaceCondition(nil, nil, "root", json.RawMessage(sc)); len(problems) == 0 {
		t.Fatal("expected parseSurfaceCondition to reject deeply nested not")
	}
}

func TestSecurityAuditR16_SurfaceCompiledGuards(t *testing.T) {
	// Nil noise and nil inner condition in interpreter
	ctx := &surfaceContext{}
	if (noiseThresholdCondition{}).test(ctx) {
		t.Fatal("expected false for nil noise")
	}
	if (notCondition{}).test(ctx) {
		t.Fatal("expected false for nil inner condition")
	}

	// Deep notCondition chain in compiler
	var deep surfaceCondition = holeCondition{}
	for i := 0; i <= maxSurfaceRuleDepth+5; i++ {
		deep = notCondition{inner: deep}
	}
	prog := compileSurfaceProgram(conditionRule{condition: deep, then: blockRule{state: SurfaceBlock{Name: "minecraft:stone"}}}, NoiseSetting{}, nil)
	if prog == nil {
		t.Fatal("expected non-nil compiledSurfaceProgram")
	}
	// Nil reg in verticalGradientCondition must not panic
	_ = compileSurfaceProgram(conditionRule{condition: verticalGradientCondition{randomName: "minecraft:bedrock_floor"}, then: blockRule{state: SurfaceBlock{Name: "minecraft:bedrock"}}}, NoiseSetting{}, nil)

	// Nil program/context in applyID
	if _, ok := (*compiledSurfaceProgram)(nil).applyID(ctx, 0, 0, 0); ok {
		t.Fatal("expected false for nil program")
	}
	if _, ok := prog.applyID(nil, 0, 0, 0); ok {
		t.Fatal("expected false for nil context")
	}
}

func TestSecurityAuditR16_SurfaceSystemEmptyClayBands(t *testing.T) {
	s := &SurfaceSystem{}
	if got := s.band(0, 64, 0); got.Name == "" {
		t.Fatal("expected non-empty fallback block for empty clayBands")
	}
	var nilSys *SurfaceSystem
	nilSys.buildSurfaceWithPreliminary(nil, nil, nil)
}

func TestSecurityAuditR16_SculkAndRootSystemBounds(t *testing.T) {
	sculkRaw := json.RawMessage(`{"charge_count":999999,"amount_per_charge":999999,"spread_attempts":999999,"spread_rounds":999999,"extra_rare_growths":1}`)
	sculkCfg, err := parseSculkPatchConfiguration(sculkRaw)
	if err != nil {
		t.Fatalf("parseSculkPatchConfiguration error: %v", err)
	}
	if sculkCfg.chargeCount > 128 || sculkCfg.amountPerCharge > 256 || sculkCfg.spreadAttempts > 512 || sculkCfg.spreadRounds > 16 {
		t.Fatalf("sculk config not clamped: %+v", sculkCfg)
	}
	var r Router
	r.placeSculkPatchWithConfig(nil, nil, nil, sculkCfg, 0, 0, 0)

	rootRaw := json.RawMessage(`{"root_radius":9999,"root_attempts":9999,"root_column_max_height":9999,"hanging_root_radius":9999,"hanging_roots_amount":9999,"hanging_root_vertical_span":9999,"required_vertical_space_for_tree":9999,"root_state_provider":{"type":"minecraft:simple_state_provider","state":"minecraft:rooted_dirt"},"hanging_root_state_provider":{"type":"minecraft:simple_state_provider","state":"minecraft:hanging_roots"}}`)
	rootCfg, err := parseRootSystemConfiguration(rootRaw)
	if err != nil {
		t.Fatalf("parseRootSystemConfiguration error: %v", err)
	}
	if rootCfg.rootRadius > 16 || rootCfg.rootAttempts > 256 || rootCfg.rootColumnHeight > 384 || rootCfg.requiredSpace > 384 {
		t.Fatalf("root config not clamped: %+v", rootCfg)
	}
	r.placeRootSystem(nil, nil, rootRaw, 0, 0, 0)
}

func TestSecurityAuditR16_DripstoneAndFeatureGuards(t *testing.T) {
	if h := dripstoneGetHeight(0, 0, 1, 0); math.IsNaN(h) || math.IsInf(h, 0) || h != 0 {
		t.Fatalf("unexpected dripstoneGetHeight for radius=0: %v", h)
	}
	if dripstoneCircleEmbedded(nil, 0, 0, 0, 0) {
		t.Fatal("expected false for nil view and radius=0")
	}
	if got := clampedMapFloat(5, 10, 10, 2, 8); got != 2 {
		t.Fatalf("expected toMin=2 for fromMin==fromMax, got %v", got)
	}

	// Negative cache limit must not panic
	if c := newFeatureResultCacheWithLimits(-5, -1); c == nil || c.limit != 0 {
		t.Fatalf("expected limit clamped to 0, got %+v", c)
	}

	// Nil guards on terrain fluids and fortress piece
	var r Router
	r.postProcessTerrainFluids(nil)
	placeFortressPiece(nil, nil, structurePiece{})

	// stateProvider weighted_state_provider with zero total weight
	sp := stateProvider{
		kind:    "minecraft:weighted_state_provider",
		entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:stone"}, weight: 0}},
	}
	if got := sp.sample(newLegacyRandom(1)); got.Name != "minecraft:stone" {
		t.Fatalf("expected fallback stone, got %q", got.Name)
	}

	// intProvider invalid bounds
	ip := intProvider{kind: "minecraft:uniform", minimum: 10, maximum: 5}
	if got := ip.sample(newLegacyRandom(1)); got != 10 {
		t.Fatalf("expected minimum=10 for inverted uniform range, got %d", got)
	}

	// simplex huge octave span must panic cleanly with explicit message
	func() {
		defer func() {
			rec := recover()
			if rec == nil {
				t.Fatal("expected panic for huge octave span")
			}
			msg, _ := rec.(string)
			if !strings.Contains(msg, "八度跨度") {
				t.Fatalf("unexpected panic message: %v", rec)
			}
		}()
		_ = newPerlinSimplexNoise(newLegacyRandom(1), []int{0, 1000})
	}()
}
