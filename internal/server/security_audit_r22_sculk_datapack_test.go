package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestR22SculkNonFiniteCoordsIgnored(t *testing.T) {
	s := &Server{}
	nan := math.NaN()
	inf := math.Inf(1)
	// None of these should panic or enqueue invalid work.
	s.deliverWardenVibrations(world.DimensionOverworld, nan, 64, 0, vibrationStep)
	s.deliverWardenVibrations(world.DimensionOverworld, inf, 64, 0, vibrationStep)
	s.deliverSculkVibrations(world.DimensionOverworld, nan, 64, 0, vibrationStep)
	s.deliverSculkVibrations(world.DimensionOverworld, 0, inf, 0, vibrationStep)
	s.deliverShrieks(world.DimensionOverworld, nan, 64, 0)
	s.deliverShrieks(world.DimensionOverworld, 0, 64, math.Inf(-1))
	if s.bloomSculkCatalyst(world.DimensionOverworld, nan, 64, 0, 10) {
		t.Fatal("expected bloomSculkCatalyst to reject NaN coord")
	}
	if s.bloomSculkCatalyst(world.DimensionOverworld, 0, inf, 0, 10) {
		t.Fatal("expected bloomSculkCatalyst to reject Inf coord")
	}
}

func TestR22SculkUnloadedChunkGuards(t *testing.T) {
	s := &Server{}
	if s.setSculkSensorPhase(world.DimensionOverworld, [3]int{1024, 64, 1024}, sculkSensorActive) {
		t.Fatal("expected setSculkSensorPhase to return false with no loaded world")
	}
	if s.setSculkShriekerShrieking(world.DimensionOverworld, [3]int{1024, 64, 1024}, true) {
		t.Fatal("expected setSculkShriekerShrieking to return false with no loaded world")
	}
	s.sculkSensors = map[containerKey]sculkSensorState{
		{dim: world.DimensionOverworld, x: 1024, y: 64, z: 1024}: {phase: sculkSensorActive, ticks: 1},
	}
	s.sculkShriekers = map[containerKey]int{
		{dim: world.DimensionOverworld, x: 1024, y: 64, z: 1024}: 1,
	}
	s.tickSculk()
	s.sculkMu.Lock()
	remainingSensors := len(s.sculkSensors)
	remainingShriekers := len(s.sculkShriekers)
	s.sculkMu.Unlock()
	if remainingSensors != 0 {
		t.Fatalf("expected unloaded sensor entry to be pruned, got %d", remainingSensors)
	}
	if remainingShriekers != 0 {
		t.Fatalf("expected expired shrieker entry to be pruned, got %d", remainingShriekers)
	}
}

func TestR22SculkCursorChargeClampAndYBounds(t *testing.T) {
	s := &Server{}
	s.enqueueSculkCursor(sculkCursorRecord{
		Dimension: world.DimensionOverworld.Name(),
		Pos:       [3]int{0, 10000, 0},
		Charge:    5,
	})
	if got := s.snapshotSculkCursors(); len(got) != 0 {
		t.Fatalf("expected out-of-range Y cursor to be rejected, got %d", len(got))
	}
	s.enqueueSculkCursor(sculkCursorRecord{
		Dimension: world.DimensionOverworld.Name(),
		Pos:       [3]int{0, 64, 0},
		Charge:    sculkCatalystMaxCharge + 500,
	})
	got := s.snapshotSculkCursors()
	if len(got) != 1 || got[0].Charge != sculkCatalystMaxCharge {
		t.Fatalf("expected charge clamped to %d, got %+v", sculkCatalystMaxCharge, got)
	}
	s.restoreSculkCursors([]sculkCursorRecord{
		{Dimension: world.DimensionOverworld.Name(), Pos: [3]int{0, -1000, 0}, Charge: 10},
		{Dimension: world.DimensionOverworld.Name(), Pos: [3]int{0, 64, 0}, Charge: sculkCatalystMaxCharge + 99},
	})
	restored := s.snapshotSculkCursors()
	if len(restored) != 1 || restored[0].Charge != sculkCatalystMaxCharge {
		t.Fatalf("expected restoreSculkCursors to drop bad Y and clamp charge, got %+v", restored)
	}
}

func TestR22AdvancementParseLimits(t *testing.T) {
	tooManyLoot := make([]string, maxAdvancementRewardLootTables+1)
	for i := range tooManyLoot {
		tooManyLoot[i] = fmt.Sprintf("minecraft:loot_%d", i)
	}
	lootJSON, err := json.Marshal(map[string]any{
		"criteria": map[string]any{
			"c": map[string]any{"trigger": "minecraft:impossible"},
		},
		"rewards": map[string]any{
			"loot": tooManyLoot,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseAdvancement("test:too_many_loot", lootJSON); err == nil {
		t.Fatal("expected parseAdvancement to reject excessive reward loot tables")
	}

	tooManyRecipes := make([]string, maxAdvancementRewardRecipes+1)
	for i := range tooManyRecipes {
		tooManyRecipes[i] = fmt.Sprintf("minecraft:recipe_%d", i)
	}
	recipeJSON, err := json.Marshal(map[string]any{
		"criteria": map[string]any{
			"c": map[string]any{"trigger": "minecraft:impossible"},
		},
		"rewards": map[string]any{
			"recipes": tooManyRecipes,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseAdvancement("test:too_many_recipes", recipeJSON); err == nil {
		t.Fatal("expected parseAdvancement to reject excessive reward recipes")
	}

	tooManyReqs := make([]string, maxAdvancementRequirements+1)
	for i := range tooManyReqs {
		tooManyReqs[i] = "c"
	}
	reqJSON, err := json.Marshal(map[string]any{
		"criteria": map[string]any{
			"c": map[string]any{"trigger": "minecraft:impossible"},
		},
		"requirements": [][]string{tooManyReqs},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseAdvancement("test:too_many_reqs", reqJSON); err == nil {
		t.Fatal("expected parseAdvancement to reject excessive requirements")
	}
}

func TestR22AdvancementPositionAxisNaNInfAndNilGuards(t *testing.T) {
	if advancementPositionAxisMatches(json.RawMessage(`0`), math.NaN()) {
		t.Fatal("expected NaN value to fail axis match")
	}
	if advancementPositionAxisMatches(json.RawMessage(`{"min":0,"max":10}`), math.Inf(1)) {
		t.Fatal("expected +Inf value to fail axis range match")
	}
	// Should return early without panicking on non-finite coordinates.
	advancementTriggerPosition(nil, nil, world.DimensionOverworld, math.NaN(), 64, 0)
	var s Server
	p := &session{}
	advancementTriggerPosition(&s, p, world.DimensionOverworld, math.Inf(1), 64, 0)
}

func TestR22TellrawControlCharAndLimits(t *testing.T) {
	cleaned := sanitizeTellrawControlChars("ok\x00\x1b[31m\nline\t2\x7f!")
	if cleaned != "ok[31m\nline\t2!" {
		t.Fatalf("unexpected sanitized string: %q", cleaned)
	}
	oversized := strings.Repeat("a", maxTellrawJSONBytes+1)
	if _, err := encodeTellrawComponent(oversized); err == nil {
		t.Fatal("expected encodeTellrawComponent to reject oversized JSON input")
	}
	if _, err := appendJSONNBT(nil, math.NaN()); err == nil {
		t.Fatal("expected appendJSONNBT to reject NaN float64")
	}
	if _, err := appendJSONNBT(nil, math.Inf(-1)); err == nil {
		t.Fatal("expected appendJSONNBT to reject -Inf float64")
	}
}

func TestR22SummonCoordAndNestingGuards(t *testing.T) {
	if isFiniteSummonCoord(math.NaN(), 0, 0) {
		t.Fatal("expected NaN coord to be invalid")
	}
	if isFiniteSummonCoord(0, math.Inf(1), 0) {
		t.Fatal("expected +Inf coord to be invalid")
	}
	if !isFiniteSummonCoord(maxSummonCoord-1, 64, -100) {
		t.Fatal("expected valid finite coord to pass")
	}
	tooDeep := strings.Repeat("{", maxSummonNBTNestingDepth+1) + strings.Repeat("}", maxSummonNBTNestingDepth+1)
	_, err := splitSummonFields("minecraft:pig ~ ~ ~ " + tooDeep)
	if !errors.Is(err, errTooDeepSummonNBT) {
		t.Fatalf("expected errTooDeepSummonNBT, got %v", err)
	}
}

func TestR22DatapackZipSecurity(t *testing.T) {
	badPaths := []string{
		"",
		"../secret.json",
		"data/ns/../../secret.json",
		"/etc/passwd",
		`data\ns\a.json`,
		"C:/windows/win.ini",
		"data/ns/a\x00.json",
		"data/ns/a\x1fb.json",
		"data/ns/dir/",
		"data/ns/" + strings.Repeat("a", maxZipEntryPathLen),
	}
	for _, p := range badPaths {
		if _, ok := isSafeZipEntryPath(p); ok {
			t.Fatalf("expected isSafeZipEntryPath to reject %q", p)
		}
	}
	if _, _, _, ok := splitDatapackResourcePath("data/a:b/advancement/x.json"); ok {
		t.Fatal("expected splitDatapackResourcePath to reject ':' in namespace")
	}
	if _, _, _, ok := splitDatapackResourcePath("data/ns/advancement/../x.json"); ok {
		t.Fatal("expected splitDatapackResourcePath to reject '..' segment")
	}

	// Build a zip with > maxZipDatapackMaxEntries entries.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < maxZipDatapackMaxEntries+1; i++ {
		w, err := zw.Create(fmt.Sprintf("data/test/functions/f_%d.mcfunction", i))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("say hi\n"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "too_many.zip")
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	err := walkZipDatapackFiles(zipPath, func(string, []byte) error { return nil })
	if err == nil {
		t.Fatal("expected walkZipDatapackFiles to reject zip exceeding entry cap")
	}
}

func TestR22DataStorageSecurity(t *testing.T) {
	badIDs := []string{
		"",
		"../escape",
		`ns\path`,
		"a:b:c",
		"ns/path\x00bad",
		"ns//bad",
		"ns/bad/",
		"/leading",
		strings.Repeat("a", 200),
	}
	for _, id := range badIDs {
		if isValidDataStorageID(id) {
			t.Fatalf("expected isValidDataStorageID to reject %q", id)
		}
	}
	if !isValidDataStorageID("minecraft:custom/data_1") {
		t.Fatal("expected valid data storage ID to pass")
	}

	deepPath := strings.Repeat("a.", maxDataStorageDepth+2) + "end"
	if _, err := parseStoragePath(deepPath); err == nil {
		t.Fatal("expected parseStoragePath to reject path exceeding maxDataStorageDepth")
	}

	wideSNBT := "[" + strings.Repeat("1,", maxDataStorageSNBTNodes+1) + "1]"
	if _, err := parseStorageSNBTValue(wideSNBT); err == nil {
		t.Fatal("expected parseStorageSNBTValue to reject SNBT exceeding maxDataStorageSNBTNodes")
	}

	// Verify loadDataStorage rejects > maxDataStorageNamespaces.
	dir := t.TempDir()
	over := make(map[string]map[string]any, maxDataStorageNamespaces+1)
	for i := 0; i < maxDataStorageNamespaces+1; i++ {
		over[fmt.Sprintf("ns:s_%d", i)] = map[string]any{}
	}
	raw, err := json.Marshal(over)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, dataStorageFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: config.Config{WorldDir: dir}}
	if err := s.loadDataStorage(); err == nil {
		t.Fatal("expected loadDataStorage to reject excessive namespaces")
	}
}
