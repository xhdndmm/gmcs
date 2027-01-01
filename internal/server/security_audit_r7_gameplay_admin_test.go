//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityR7StonecutterOverflowAndOOB(t *testing.T) {
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("missing minecraft:stone: %v", err)
	}
	st := &stonecutterState{selected: -1}
	st.setInput(item.Stack{ItemID: stoneID, Count: 4})
	accepted, changed := st.selectRecipe(0)
	if !accepted || !changed {
		t.Fatalf("expected recipe 0 to be selected")
	}
	result := st.resultStack()
	if result.IsEmpty() {
		t.Fatalf("expected non-empty stonecutter result")
	}

	// Out-of-bounds slot access must be rejected.
	player := &session{writer: io.Discard}
	backing := stonecutterSlotBacking{player: player, state: st}
	if backing.Supported(-1) || backing.Supported(stonecutterSlots) || backing.Supported(stonecutterSlots+5) {
		t.Fatalf("expected OOB slots to be unsupported")
	}
	if !backing.Get(-1).IsEmpty() || !backing.Get(stonecutterSlots).IsEmpty() {
		t.Fatalf("expected OOB Get to return empty stack")
	}

	// Cursor int32 overflow must not pass max-stack check or consume input.
	srv := &Server{}
	working := make([]item.Stack, stonecutterSlots)
	working[stonecutterInputSlot] = st.inputStack()
	overflowCursor := item.Stack{ItemID: result.ItemID, Count: math.MaxInt32}
	gotCursor := srv.stonecutterResultClick(player, backing, working, overflowCursor, protocol.ContainerClick{
		Slot: stonecutterResultSlot,
		Mode: protocol.ClickModePickup,
	})
	if gotCursor.Count != math.MaxInt32 {
		t.Fatalf("expected cursor unchanged on overflow, got %d", gotCursor.Count)
	}
	if st.inputStack().Count != 4 {
		t.Fatalf("expected input not consumed on overflow, got %d", st.inputStack().Count)
	}

	// Dead or spectator player cannot change stonecutter selection.
	player.setStonecutter(st)
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.handleStonecutterButton(player, 1)
	if st.inputStack().Count != 4 {
		t.Fatalf("unexpected input change for spectator")
	}
}

func TestSecurityR7StonecutterAtomicConsume(t *testing.T) {
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("missing minecraft:stone: %v", err)
	}
	st := &stonecutterState{selected: -1}
	st.setInput(item.Stack{ItemID: stoneID, Count: 1})
	if ok, _ := st.selectRecipe(0); !ok {
		t.Fatalf("expected recipe 0 to be selected")
	}
	result := st.resultStack()
	if result.IsEmpty() {
		t.Fatalf("expected non-empty result")
	}
	wrong := result
	wrong.Count++
	if _, ok := st.consumeMatchingResult(wrong); ok {
		t.Fatalf("expected mismatched result to be rejected")
	}
	if st.inputStack().Count != 1 {
		t.Fatalf("expected input preserved after mismatch")
	}
	if taken, input, ok := st.takeResult(); !ok || taken.IsEmpty() || !input.IsEmpty() {
		t.Fatalf("expected atomic takeResult to consume single input: ok=%v taken=%+v input=%+v", ok, taken, input)
	}
	if _, _, ok := st.takeResult(); ok {
		t.Fatalf("expected second takeResult on empty input to fail")
	}
}

func TestSecurityR7CampfireGuards(t *testing.T) {
	var srv Server
	if srv.placeCampfireFood(&campfireState{}, item.Empty(), campfireFallbackCookTicks) {
		t.Fatalf("expected empty stack placement to be rejected")
	}
	if srv.tryCampfireUse(nil, nil, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected nil player/world to return false")
	}
	spectator := &session{writer: io.Discard}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryCampfireUse(spectator, &world.World{}, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected spectator campfire use to return false")
	}
}

func TestSecurityR7VaultBoundsAndGuards(t *testing.T) {
	entity := world.BlockEntity{
		VaultUnlockTicks: math.MaxInt32,
		VaultRewarded:    make([][16]byte, maxVaultRewardedPlayers+50),
	}
	for i := range entity.VaultRewarded {
		entity.VaultRewarded[i][0] = byte(i)
		entity.VaultRewarded[i][1] = byte(i >> 8)
		entity.VaultRewarded[i][2] = byte(i >> 16)
	}
	rt := vaultRuntimeFromEntity(entity)
	if rt == nil {
		t.Fatalf("expected non-nil vaultRuntime")
	}
	if rt.UnlockTicks != vaultUnlockTicks {
		t.Fatalf("expected UnlockTicks clamped to %d, got %d", vaultUnlockTicks, rt.UnlockTicks)
	}
	if len(rt.Rewarded) != maxVaultRewardedPlayers {
		t.Fatalf("expected Rewarded capped at %d, got %d", maxVaultRewardedPlayers, len(rt.Rewarded))
	}

	negEntity := world.BlockEntity{VaultUnlockTicks: -10, VaultOminous: true}
	negRT := vaultRuntimeFromEntity(negEntity)
	if negRT == nil || negRT.UnlockTicks != 0 {
		t.Fatalf("expected negative UnlockTicks clamped to 0, got %+v", negRT)
	}

	// Spectator must not consume a trial key.
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.setGameMode(uint8(config.GameModeSpectator))
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 2})
	if !instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatalf("expected vault block interaction to be handled")
	}
	if got := player.inventory.Get(slot); got.Count != 2 {
		t.Fatalf("expected spectator key not consumed, got %+v", got)
	}
}

func TestSecurityR7BrushGuards(t *testing.T) {
	srv := &Server{}
	spectator := &session{writer: io.Discard}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryStartBrushing(spectator, &world.World{}, world.DimensionOverworld, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected spectator tryStartBrushing to return false")
	}
	// completeBrushing must reject dimension mismatch without clearing active state.
	player := &session{writer: io.Discard}
	player.beginBrushing(world.DimensionOverworld, [3]int{1, 64, 1}, 0, 123)
	srv.completeBrushing(player, world.DimensionNether, [3]int{1, 64, 1}, 0, 123)
	if !player.isBrushing() {
		t.Fatalf("expected brushing state preserved when dimension mismatches")
	}
}

func TestSecurityR7ComposterGuardsAndExtractOrder(t *testing.T) {
	srv := &Server{}
	spectator := &session{writer: io.Discard}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryComposterUse(spectator, &world.World{}, 0, 64, 0, 0) {
		t.Fatalf("expected spectator tryComposterUse to return false")
	}
	// Nil world guard in composterExtractProduce.
	srv.composterExtractProduce(world.DimensionOverworld, nil, 0, 64, 0)
}

func TestSecurityR7SpecialRecipesOverflowAndBounds(t *testing.T) {
	paper, err := item.FromName("minecraft:paper", 1)
	if err != nil {
		t.Fatalf("missing minecraft:paper: %v", err)
	}
	gp, err := item.FromName("minecraft:gunpowder", 1)
	if err != nil {
		t.Fatalf("missing minecraft:gunpowder: %v", err)
	}
	gp1 := gp
	gp1.Count = math.MaxInt32
	gp2 := gp
	gp2.Count = 2
	if _, ok := fireworkRocketRecipe([]item.Stack{paper, gp1, gp2}); ok {
		t.Fatalf("expected int32-overflowing gunpowder counts to be rejected")
	}
}

func TestSecurityR7FillVolumeOverflow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.closeWorlds()
	res := srv.handleFillCommand(nil, commandSource{dim: world.DimensionOverworld},
		fmt.Sprintf("%d 0 %d %d 0 %d minecraft:stone", math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32))
	if res.success {
		t.Fatalf("expected overflowing /fill to fail, got %+v", res)
	}
}

func TestSecurityR7ExecuteStoreNonFiniteAndBossbar(t *testing.T) {
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, dt := range []string{"byte", "short", "int", "long", "float", "double"} {
			if _, err := parseExecuteStoreDataValue(bad, dt); err == nil {
				t.Fatalf("expected non-finite %v for %s to fail", bad, dt)
			}
		}
	}
	if got := clampFloatToInt64(1e30); got != math.MaxInt64 {
		t.Fatalf("expected clampFloatToInt64(+1e30) == MaxInt64, got %d", got)
	}
	if got := clampFloatToInt64(-1e30); got != math.MinInt64 {
		t.Fatalf("expected clampFloatToInt64(-1e30) == MinInt64, got %d", got)
	}
}

func TestSecurityR7WebAdminHardening(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WebAdminSecret = "r7-test-secret"
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.closeWorlds()
	h := srv.webAdminHandler()

	// Security headers include Cache-Control: no-store and Referrer-Policy: no-referrer.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("expected Referrer-Policy: no-referrer, got %q", rec.Header().Get("Referrer-Policy"))
	}

	// Reject control characters in MOTD.
	badMOTD := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(`{"motd":"hi\r\ninject","max_players":10,"idle_hibernate_seconds":0}`))
	badMOTD.Header.Set("Authorization", "Bearer r7-test-secret")
	recMOTD := httptest.NewRecorder()
	h.ServeHTTP(recMOTD, badMOTD)
	if recMOTD.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for control chars in MOTD, got %d", recMOTD.Code)
	}

	// Reject oversized command in /api/action.
	oversized := fmt.Sprintf(`{"action":"command","command":"%s"}`, strings.Repeat("a", webAdminMaxCommandBytes+1))
	cmdReq := httptest.NewRequest(http.MethodPost, "/api/action", strings.NewReader(oversized))
	cmdReq.Header.Set("Authorization", "Bearer r7-test-secret")
	recCmd := httptest.NewRecorder()
	h.ServeHTTP(recCmd, cmdReq)
	if recCmd.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized command, got %d", recCmd.Code)
	}
	if isValidWebAdminMOTD("ok\x00bad") || !isValidWebAdminMOTD("Hello GMCS") {
		t.Fatalf("unexpected isValidWebAdminMOTD behavior")
	}
}

func TestSecurityR7StatusHardening(t *testing.T) {
	if _, _, err := decodeLength([]byte{1, 2}, -1); err == nil {
		t.Fatalf("expected negative offset to error")
	}
	if _, _, err := decodeLength([]byte{1, 2}, 10); err == nil {
		t.Fatalf("expected out-of-range offset to error")
	}
	srv := &Server{players: make(map[[16]byte]*session)}
	srv.players[[16]byte{0xff}] = nil
	for i := 0; i < maxStatusPlayerSample+20; i++ {
		var uuid [16]byte
		uuid[0] = byte(i)
		uuid[1] = byte(i >> 8)
		name := fmt.Sprintf("p%03d", i)
		srv.players[uuid] = &session{name: name, uuid: uuid}
	}
	sample, online := srv.statusPlayerSample()
	if online != maxStatusPlayerSample+21 {
		t.Fatalf("expected exact online count %d, got %d", maxStatusPlayerSample+21, online)
	}
	if len(sample) != maxStatusPlayerSample {
		t.Fatalf("expected sample capped at %d, got %d", maxStatusPlayerSample, len(sample))
	}
}
