//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR9WorldBorderSanitization(t *testing.T) {
	s := &Server{}
	s.setWorldBorder(10, 20, 100)
	if pkt := s.setWorldBorder(math.NaN(), 0, 50); len(pkt) == 0 {
		t.Fatal("expected state packet when rejecting NaN center")
	}
	if pkt := s.setWorldBorder(0, math.Inf(1), 50); len(pkt) == 0 {
		t.Fatal("expected state packet when rejecting Inf center")
	}
	if pkt := s.setWorldBorder(0, 0, -10); len(pkt) == 0 {
		t.Fatal("expected state packet when rejecting negative size")
	}
	cx, cz, half := s.worldBorderSnapshot()
	if cx != 10 || cz != 20 || half != 50 {
		t.Fatalf("world border mutated by invalid inputs: (%v, %v, %v)", cx, cz, half)
	}
	if _, _, ok := s.startWorldBorderLerp(0, 0, math.NaN(), 10); ok {
		t.Fatal("startWorldBorderLerp should reject NaN targetSize")
	}
	if _, _, ok := s.startWorldBorderLerp(0, 0, -5, 10); ok {
		t.Fatal("startWorldBorderLerp should reject negative targetSize")
	}
	s.setWorldBorderSettings(math.NaN(), -5, -10, -20)
	amt, buf := s.worldBorderDamageConfig()
	wb, wt := s.worldBorderWarningConfig()
	if amt != 0 || buf != 0 || wb != 0 || wt != 0 {
		t.Fatalf("invalid border settings not sanitized: amt=%v buf=%v wb=%v wt=%v", amt, buf, wb, wt)
	}
	if dmg := worldBorderDamageFor(math.NaN(), 0, 1); dmg != 0 {
		t.Fatalf("expected 0 damage for NaN distance, got %v", dmg)
	}
	if dmg := worldBorderDamageFor(1e308, 0, 1e308); !isFiniteFloat32(dmg) || dmg != math.MaxFloat32 {
		t.Fatalf("expected clamped finite MaxFloat32 damage, got %v", dmg)
	}
	x, z := clampToWorldBorderBox(math.NaN(), 5, 0, 0, 10)
	if !math.IsNaN(x) || z != 5 {
		t.Fatalf("expected unchanged coordinates on NaN input, got (%v, %v)", x, z)
	}
}

func TestSecurityR9BossBarSanitizationAndNilGuards(t *testing.T) {
	if got := bossHealthFraction(float32(math.NaN()), 100); got != 0 {
		t.Fatalf("expected 0 for NaN health, got %v", got)
	}
	if got := bossHealthFraction(50, float32(math.Inf(1))); got != 0 {
		t.Fatalf("expected 0 for Inf maxHealth, got %v", got)
	}
	if got := bossHealthFraction(200, 100); got != 1 {
		t.Fatalf("expected 1 clamped health fraction, got %v", got)
	}
	var nilServer *Server
	if bars := nilServer.bossBarSnapshot(); bars != nil {
		t.Fatalf("expected nil snapshot for nil server, got %v", bars)
	}
	nilServer.syncBossBars(nil)
	s := &Server{}
	s.syncBossBars([]*session{nil})
	var nilSession *session
	nilSession.syncBossBars(nil)
}

func TestSecurityR9MacroWithLimits(t *testing.T) {
	tooMany := make(map[string]any, maxMacroWithVariables+1)
	for i := 0; i <= maxMacroWithVariables; i++ {
		tooMany[fmt.Sprintf("k%d", i)] = "v"
	}
	if _, err := convertStorageMacroValues(tooMany); err == nil {
		t.Fatal("expected error when macro variable count exceeds cap")
	}
	if _, err := convertStorageMacroValues(map[string]any{"bad\nkey": "v"}); err == nil {
		t.Fatal("expected error for macro key containing newline")
	}
	if _, err := convertStorageMacroValues(map[string]any{"big": strings.Repeat("a", maxMacroWithValueBytes+1)}); err == nil {
		t.Fatal("expected error for oversized macro value")
	}
	if got := normalizeSNBTValueForMacro("NaNd"); got != "0" {
		t.Fatalf("expected 0 for NaNd SNBT float, got %q", got)
	}
	if got := normalizeSNBTValueForMacro("Inff"); got != "0" {
		t.Fatalf("expected 0 for Inff SNBT float, got %q", got)
	}
	s := &Server{}
	if _, err := s.readStorageCompoundForMacro("minecraft:test", strings.Repeat("a", maxMacroWithPathBytes+1)); err == nil {
		t.Fatal("expected error for oversized macro storage path")
	}
}

func TestSecurityR9PackMetaBounds(t *testing.T) {
	oversized := make([]byte, maxPackMetaBytes+1)
	if _, err := ParsePackMeta(oversized); err == nil {
		t.Fatal("expected error for oversized pack.mcmeta")
	}
	if _, err := ParsePackMeta([]byte(`{"pack":{"pack_format":-1,"description":"bad"}}`)); err == nil {
		t.Fatal("expected error for negative pack_format")
	}
	if _, err := ParsePackMeta([]byte(`{"pack":{"pack_format":10000000,"description":"bad"}}`)); err == nil {
		t.Fatal("expected error for excessive pack_format")
	}
	if _, err := ParsePackMeta([]byte(`{"pack":{"pack_format":80,"supported_formats":{"min_inclusive":-5,"max_inclusive":10},"description":"bad"}}`)); err == nil {
		t.Fatal("expected error for negative supported_formats bounds")
	}
	if _, err := ParsePackMeta([]byte(`{"pack":{"min_format":[94,0],"max_format":[10000000,0],"description":"bad"}}`)); err == nil {
		t.Fatal("expected error for excessive max_format")
	}
	longDesc := strings.Repeat("x", maxPackDescriptionLen+200)
	meta, err := ParsePackMeta([]byte(fmt.Sprintf(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":%q}}`, longDesc)))
	if err != nil {
		t.Fatalf("unexpected error for valid range with long description: %v", err)
	}
	if len(meta.Description) != maxPackDescriptionLen {
		t.Fatalf("expected description truncated to %d, got %d", maxPackDescriptionLen, len(meta.Description))
	}
}

func TestSecurityR9AttributeAndStopwatchGuards(t *testing.T) {
	if _, err := parseAttributeCommandValue("1e308"); err == nil {
		t.Fatal("expected error for extreme attribute value 1e308")
	}
	if _, err := parseAttributeCommandValue("NaN"); err == nil {
		t.Fatal("expected error for NaN attribute value")
	}
	var nilServer *Server
	nilServer.handleAttributeCommand(nil, commandSource{}, "a b get")
	if res := nilServer.handleStopwatchCommand(nil, "create a"); res.success {
		t.Fatal("expected failure on nil server/player stopwatch command")
	}
	if _, ok := normalizeStopwatchID(strings.Repeat("a", maxStopwatchIDLen+1)); ok {
		t.Fatal("expected normalizeStopwatchID to reject oversized ID")
	}
	if _, ok := normalizeStopwatchID("bad\x00id"); ok {
		t.Fatal("expected normalizeStopwatchID to reject NUL byte")
	}
	s := &Server{
		stopwatchNow: func() time.Time { return time.Unix(100, 0) },
	}
	player := &session{name: "tester", writer: io.Discard}
	s.stopwatches = map[string]time.Time{"minecraft:t": time.Unix(90, 0)}
	if res := s.handleStopwatchCommand(player, "query t 1e308"); res.success {
		t.Fatal("expected failure on stopwatch scaled overflow")
	}
}

func TestSecurityR9RandomSequenceCap(t *testing.T) {
	s := &Server{}
	for i := 0; i < maxRandomSequences+20; i++ {
		_ = s.nextRandomForSequence(fmt.Sprintf("minecraft:seq_%d", i))
	}
	s.randomSeqMu.Lock()
	count := len(s.randomSeqs)
	s.randomSeqMu.Unlock()
	if count > maxRandomSequences {
		t.Fatalf("randomSeqs exceeded cap: %d > %d", count, maxRandomSequences)
	}
	player := &session{name: "tester", writer: io.Discard}
	if res := s.handleRandomReset(player, []string{"minecraft:overflow_seq"}); res.success {
		t.Fatal("expected reset failure when randomSeqs cap reached")
	}
}

func TestSecurityR9RecipeOverrideGuards(t *testing.T) {
	var nilServer *Server
	nilServer.handleRecipeCommand(nil, commandSource{}, "give a *")
	if pkts := nilServer.playerRecipeRestorePackets(nil); pkts != nil {
		t.Fatalf("expected nil restore packets for nil server/player, got %d", len(pkts))
	}
	player := &session{}
	player.setRecipeOverride(strings.Repeat("r", maxRecipeNameLen+1), true)
	if len(player.recipeOverrideSnapshot()) != 0 {
		t.Fatal("expected overlong recipe override name to be rejected")
	}
	for i := 0; i < maxRecipeOverrides+50; i++ {
		player.setRecipeOverride(fmt.Sprintf("minecraft:r_%d", i), false)
	}
	if got := len(player.recipeOverrideSnapshot()); got != maxRecipeOverrides {
		t.Fatalf("recipeOverrides exceeded cap: %d > %d", got, maxRecipeOverrides)
	}
}

func TestSecurityR9BedsSleepEatingRailsGuards(t *testing.T) {
	s := &Server{}
	spectator := &session{name: "spec"}
	spectator.gameMode.Store(uint32(config.GameModeSpectator))
	w := &world.World{}
	if s.tryUseBed(spectator, w, world.DimensionOverworld, protocol.UseItemOn{Y: 64}, 0) {
		t.Fatal("spectator should not be able to use a bed")
	}
	if s.tryUseBed(spectator, w, world.DimensionOverworld, protocol.UseItemOn{Y: -1000}, 0) {
		t.Fatal("out-of-bounds Y should be rejected by tryUseBed")
	}
	if bedIsOccupied([4][2]uint16{}, 0) {
		t.Fatal("bedIsOccupied should guard against uint16 underflow")
	}
	if got := bedStateWithOccupied([4][2]uint16{}, 0, 0, true); got != 0 {
		t.Fatalf("bedStateWithOccupied should guard against uint16 underflow, got %d", got)
	}
	if !playerCrawlingSpace(nil, 0, 0, 0) {
		t.Fatal("expected playerCrawlingSpace to return true for nil world")
	}
	if !playerCrawlingSpace(w, math.NaN(), 0, 0) {
		t.Fatal("expected playerCrawlingSpace to return true for NaN coordinate")
	}
	spectator.beginEatingAt(0, 1, time.Now().Add(time.Second))
	if spectator.isEating() {
		t.Fatal("spectator should not begin eating")
	}
	var nilSession *session
	nilSession.beginEating(0, 1)
	nilSession.completeEating()
	nilSession.cancelEating()
	if s.railCanSurvive(nil, 0, 64, 0) {
		t.Fatal("railCanSurvive should return false for nil world")
	}
	if s.railCanSurvive(w, 0, world.WorldMinY, 0) {
		t.Fatal("railCanSurvive should return false at WorldMinY")
	}
	s.updateRailNeighbors(world.DimensionOverworld, nil, 0, 64, 0)
	s.updateRailNeighbors(world.DimensionOverworld, w, 0, -1000, 0)
}
