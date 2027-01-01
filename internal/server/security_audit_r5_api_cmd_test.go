package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/registry"
)

func TestSecurityR5AgentAPIValidation(t *testing.T) {
	if !isValidAgentID("agent-0") || !isValidAgentID("bot_1.alpha") {
		t.Fatal("expected valid agent IDs to be accepted")
	}
	for _, bad := range []string{"", "../escape", "a/b", "a\\b", "a?b", "a#b", "a%20b", "a b", strings.Repeat("x", maxAgentIDLen+1)} {
		if isValidAgentID(bad) {
			t.Fatalf("expected invalid agent ID %q to be rejected", bad)
		}
	}

	if !isAllowedAgentOrigin("") || !isAllowedAgentOrigin("http://127.0.0.1:8080") || !isAllowedAgentOrigin("http://[::1]:8080") {
		t.Fatal("expected empty or loopback Origin to be allowed")
	}
	for _, bad := range []string{"https://evil.example", "http://127.0.0.1.evil.example", "not-a-url"} {
		if isAllowedAgentOrigin(bad) {
			t.Fatalf("expected Origin %q to be rejected", bad)
		}
	}

	s := &Server{}
	h := s.AgentHTTPHandlerWithSecret("")

	// Cross-origin loopback request must be rejected with 403.
	req := httptest.NewRequest(http.MethodPost, "/v1/agents", strings.NewReader(`{"id":"agent-1"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin loopback request, got %d", rec.Code)
	}

	// Invalid agent ID must be rejected with 400.
	req = httptest.NewRequest(http.MethodPost, "/v1/agents", strings.NewReader(`{"id":"../bad"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid agent ID, got %d", rec.Code)
	}

	// Oversized block_name must be rejected with 400.
	body := fmt.Sprintf(`{"type":"place","block_name":%q}`, strings.Repeat("a", maxAgentBlockNameLen+1))
	req = httptest.NewRequest(http.MethodPost, "/v1/agents/agent-0/step", strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized block_name, got %d", rec.Code)
	}
}

func TestSecurityR5PredicateDepthAndBudget(t *testing.T) {
	s := &Server{}

	// Deeply nested inverted predicate must fail with depth error.
	nested := `{"condition":"minecraft:random_chance","chance":1}`
	for i := 0; i <= maxPredicateEvalDepth+2; i++ {
		nested = fmt.Sprintf(`{"condition":"minecraft:inverted","term":%s}`, nested)
	}
	if _, err := s.evaluatePredicateJSON(json.RawMessage(nested), nil, commandSource{}); err == nil {
		t.Fatal("expected error for deeply nested predicate")
	}

	// Extreme uniform range overflowing float64 span must be rejected.
	if _, ok := s.predicateNumberProvider(json.RawMessage(`{"type":"minecraft:uniform","min":-1e308,"max":1e308}`)); ok {
		t.Fatal("expected overflowing uniform range to be rejected")
	}

	// Binomial with extreme/negative N must be rejected.
	if _, ok := s.predicateNumberProvider(json.RawMessage(`{"type":"minecraft:binomial","n":-1,"p":0.5}`)); ok {
		t.Fatal("expected negative binomial n to be rejected")
	}

	// Direct non-finite uniform value via evaluatePredicateJSON chance rejection.
	matched, err := s.evaluatePredicateJSON(json.RawMessage(`{"condition":"minecraft:random_chance","chance":0}`), nil, commandSource{})
	if err != nil || matched {
		t.Fatalf("expected false, nil for zero chance; got %v, %v", matched, err)
	}
}

func TestSecurityR5PredicateDatapackSymlink(t *testing.T) {
	dir := t.TempDir()
	predDir := filepath.Join(dir, "pack", "data", "test", "predicate")
	if err := os.MkdirAll(predDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(target, []byte(`{"condition":"minecraft:random_chance","chance":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(predDir, "sym.json")
	if err := os.Symlink(target, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	preds, err := readPredicateDatapack(dir)
	if err != nil {
		t.Fatalf("readPredicateDatapack returned unexpected error: %v", err)
	}
	if _, ok := preds["test:sym"]; ok {
		t.Fatal("expected symlink predicate file to be skipped")
	}
}

func TestSecurityR5GameRuleCaps(t *testing.T) {
	var rules gameRuleState
	rules.reset()

	for _, name := range []string{
		"minecraft:max_command_sequence_length",
		"minecraft:max_block_modifications",
		"minecraft:random_tick_speed",
		"minecraft:respawn_radius",
		"minecraft:max_entity_cramming",
		"minecraft:max_command_forks",
	} {
		if err := rules.set(name, "2147483647"); err == nil {
			t.Fatalf("expected gamerule %s to reject 2147483647", name)
		}
	}
}

func TestSecurityR5AttributeModifierLimits(t *testing.T) {
	sess := &session{}

	// Oversized ID and Name must fail validation.
	if err := sess.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID:        strings.Repeat("a", maxAttributeModifierIDLen+1),
		Name:      "test",
		Amount:    1,
		Operation: attributeAdd,
	}); err == nil {
		t.Fatal("expected oversized modifier ID to be rejected")
	}
	if err := sess.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID:        "gmcs:valid_id",
		Name:      strings.Repeat("b", maxAttributeModifierNameLen+1),
		Amount:    1,
		Operation: attributeAdd,
	}); err == nil {
		t.Fatal("expected oversized modifier Name to be rejected")
	}

	// Modifier count cap per attribute in addAttributeModifier.
	for i := 0; i < maxAttributeModifiersPerAttr; i++ {
		if err := sess.addAttributeModifier(attrAttackDamage, attributeModifier{
			ID:        fmt.Sprintf("gmcs:mod_%d", i),
			Name:      "m",
			Amount:    1,
			Operation: attributeAdd,
		}); err != nil {
			t.Fatalf("unexpected error adding modifier %d: %v", i, err)
		}
	}
	if err := sess.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID:        "gmcs:mod_overflow",
		Name:      "m",
		Amount:    1,
		Operation: attributeAdd,
	}); err == nil {
		t.Fatal("expected modifier count overflow to be rejected")
	}

	// sanitizeStoredAttributes must drop excess and oversized modifiers.
	mods := make([]storedAttributeModifier, 0, maxAttributeModifiersPerAttr+3)
	mods = append(mods, storedAttributeModifier{ID: strings.Repeat("x", maxAttributeModifierIDLen+1), Amount: 1, Operation: "add"})
	mods = append(mods, storedAttributeModifier{ID: "gmcs:ok_name", Name: strings.Repeat("y", maxAttributeModifierNameLen+1), Amount: 1, Operation: "add"})
	for i := 0; i < maxAttributeModifiersPerAttr+1; i++ {
		mods = append(mods, storedAttributeModifier{ID: fmt.Sprintf("gmcs:s_%d", i), Amount: 1, Operation: "add"})
	}
	cleaned, changed := sanitizeStoredAttributes([]storedAttribute{{
		ID:        attributeName(attrAttackDamage),
		Base:      2,
		Modifiers: mods,
	}})
	if !changed {
		t.Fatal("expected sanitizeStoredAttributes to report changes")
	}
	if len(cleaned) != 1 || len(cleaned[0].Modifiers) != maxAttributeModifiersPerAttr {
		t.Fatalf("expected %d cleaned modifiers, got %v", maxAttributeModifiersPerAttr, cleaned)
	}
}

func TestSecurityR5ExecuteAndCommandGuards(t *testing.T) {
	yaw, pitch := executeFacingRotation(0, 0, 0, math.NaN(), 0, math.Inf(1))
	if math.IsNaN(float64(yaw)) || math.IsInf(float64(yaw), 0) || math.IsNaN(float64(pitch)) || math.IsInf(float64(pitch), 0) {
		t.Fatalf("expected finite rotation from executeFacingRotation, got yaw=%v pitch=%v", yaw, pitch)
	}
	if got := executeWrapDegrees(math.NaN()); got != 0 {
		t.Fatalf("expected 0 from executeWrapDegrees(NaN), got %v", got)
	}
	if got := executeWrapDegrees(math.Inf(1)); got != 0 {
		t.Fatalf("expected 0 from executeWrapDegrees(Inf), got %v", got)
	}

	s := &Server{}
	if got := s.suggestCommand(nil, strings.Repeat("a", 128)); got != "" {
		t.Fatalf("expected empty suggestion for oversized command name, got %q", got)
	}

	if _, _, err := selectCommandData(commandData{}, strings.Repeat("a", maxCommandDataPathLen+1)); err == nil {
		t.Fatal("expected error for oversized /data path")
	}

	pairs := make([]string, maxCommandScoreFilterEntries+1)
	for i := range pairs {
		pairs[i] = fmt.Sprintf("obj%d=1", i)
	}
	if _, ok := parseCommandScoresFilter("{" + strings.Join(pairs, ",") + "}"); ok {
		t.Fatal("expected oversized scores filter to be rejected")
	}
}

func TestSecurityR5DatapackRecipeLimits(t *testing.T) {
	shaped := make(map[string]registry.ShapedRecipe)
	shapeless := make(map[string]registry.ShapelessRecipe)
	cooking := make(map[string]registry.CookingRecipe)

	raw := []byte(`{"type":"minecraft:smelting","ingredient":"minecraft:cobblestone","result":"minecraft:stone","experience":-5,"cookingtime":999999999}`)
	if err := parseDatapackRecipeJSON("test:smelt", raw, shaped, shapeless, cooking); err != nil {
		t.Fatalf("parseDatapackRecipeJSON failed: %v", err)
	}
	got, ok := cooking["test:smelt"]
	if !ok {
		t.Fatal("expected cooking recipe to be parsed")
	}
	if got.Experience != 0 {
		t.Fatalf("expected negative experience to be clamped to 0, got %v", got.Experience)
	}
	if got.CookTime != maxRecipeCookTime {
		t.Fatalf("expected cookTime clamped to %d, got %d", maxRecipeCookTime, got.CookTime)
	}

	// loadDatapackState must reject a symlinked datapack_state.json.
	worldDir := t.TempDir()
	target := filepath.Join(worldDir, "real_state.json")
	if err := os.WriteFile(target, []byte(`{"disabled":["pack1"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(worldDir, datapackStateFileName)
	if err := os.Symlink(target, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	s := &Server{config: config.Config{WorldDir: worldDir}}
	if err := s.loadDatapackState(); err == nil {
		t.Fatal("expected loadDatapackState to reject symlink")
	}
}

func TestSecurityR5VanillaPlayerDatSanitization(t *testing.T) {
	worldDir := t.TempDir()
	var uuid [16]byte
	uuid[0] = 0x42

	items := make([]any, 0, maxVanillaPlayerDatItems+5)
	for i := 0; i < maxVanillaPlayerDatItems+5; i++ {
		items = append(items, mcnbt.Compound{
			"Slot":  int8(i % 36),
			"id":    "minecraft:stone",
			"count": int32(1),
		})
	}
	mods := make([]any, 0, maxAttributeModifiersPerAttr+3)
	mods = append(mods, mcnbt.Compound{
		"id":        "gmcs:nan_mod",
		"amount":    math.NaN(),
		"operation": "add",
	})
	mods = append(mods, mcnbt.Compound{
		"id":        strings.Repeat("z", maxAttributeModifierIDLen+1),
		"amount":    float64(1),
		"operation": "add",
	})
	for i := 0; i < maxAttributeModifiersPerAttr+1; i++ {
		mods = append(mods, mcnbt.Compound{
			"id":        fmt.Sprintf("gmcs:m_%d", i),
			"Amount":    float64(1),
			"operation": "add",
		})
	}
	attrs := make([]any, 0, maxVanillaPlayerDatAttributes+3)
	attrs = append(attrs, mcnbt.Compound{
		"id":   "minecraft:movement_speed",
		"Base": math.Inf(1),
	})
	attrs = append(attrs, mcnbt.Compound{
		"id":        "minecraft:attack_damage",
		"Base":      float64(2),
		"Modifiers": mods,
	})
	for i := 0; i < maxVanillaPlayerDatAttributes+1; i++ {
		attrs = append(attrs, mcnbt.Compound{
			"id":   fmt.Sprintf("minecraft:custom_%d", i),
			"Base": float64(1),
		})
	}
	effects := make([]any, 0, maxVanillaPlayerDatEffects+3)
	for i := 0; i < maxVanillaPlayerDatEffects+3; i++ {
		effects = append(effects, mcnbt.Compound{
			"id":       "minecraft:speed",
			"duration": int32(20),
		})
	}

	compound := mcnbt.Compound{
		"Pos":           []any{math.NaN(), float64(64), float64(0)},
		"Rotation":      []any{math.Inf(1), float64(0)},
		"Health":        float32(math.NaN()),
		"Absorption":    float32(math.Inf(-1)),
		"Inventory":     items,
		"Attributes":    attrs,
		"ActiveEffects": effects,
	}
	raw, err := mcnbt.Encode(compound)
	if err != nil {
		t.Fatalf("mcnbt.Encode failed: %v", err)
	}
	datPath := vanillaPlayerDatPath(worldDir, uuid)
	if err := os.MkdirAll(filepath.Dir(datPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(datPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err := readVanillaPlayerDat(worldDir, uuid)
	if err != nil {
		t.Fatalf("readVanillaPlayerDat failed: %v", err)
	}
	if rec.X != 0 || rec.Y != 0 || rec.Z != 0 {
		t.Fatalf("expected non-finite Pos to be ignored, got (%v,%v,%v)", rec.X, rec.Y, rec.Z)
	}
	if rec.Yaw != 0 || rec.Pitch != 0 {
		t.Fatalf("expected non-finite Rotation to be ignored, got (%v,%v)", rec.Yaw, rec.Pitch)
	}
	if rec.Health != 20 || rec.Absorption != nil {
		t.Fatalf("expected non-finite Health/Absorption to be ignored, got health=%v absorption=%v", rec.Health, rec.Absorption)
	}
	if len(rec.Inventory) > maxVanillaPlayerDatItems {
		t.Fatalf("expected inventory capped at %d, got %d", maxVanillaPlayerDatItems, len(rec.Inventory))
	}
	if len(rec.Attributes) > maxVanillaPlayerDatAttributes {
		t.Fatalf("expected attributes capped at %d, got %d", maxVanillaPlayerDatAttributes, len(rec.Attributes))
	}
	if len(rec.Effects) > maxVanillaPlayerDatEffects {
		t.Fatalf("expected effects capped at %d, got %d", maxVanillaPlayerDatEffects, len(rec.Effects))
	}
	for _, attr := range rec.Attributes {
		if attr.ID == "attack_damage" && len(attr.Modifiers) != maxAttributeModifiersPerAttr {
			t.Fatalf("expected %d valid modifiers (including capitalized Amount), got %d", maxAttributeModifiersPerAttr, len(attr.Modifiers))
		}
	}
}
