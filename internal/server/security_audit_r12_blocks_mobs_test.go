package server

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityR12HeadBlockBoundsAndProfileCaps(t *testing.T) {
	// Out-of-bounds direction must not panic.
	if _, _, ok := headPlacementState("minecraft:player_head", 0, protocol.UseItemOn{Direction: 99}); ok {
		t.Fatal("expected out-of-bounds direction to fail or avoid panic")
	}
	// Non-finite yaw should safely fall back instead of panicking.
	if _, _, ok := headPlacementState("minecraft:player_head", float32(math.NaN()), protocol.UseItemOn{Direction: 1}); !ok {
		t.Fatal("expected valid standing head placement with NaN yaw fallback")
	}

	// Oversized profile name, property count, and property value on block entity must be rejected.
	base := item.Stack{ItemID: 1, Count: 1}
	longName := strings.Repeat("a", maxHeadProfileNameLen+1)
	got := attachBlockEntityPlayerProfile(base, world.BlockEntity{ProfileName: longName})
	if _, present, _ := got.PlayerProfile(); present {
		t.Fatal("oversized block entity profile name should be rejected")
	}

	tooMany := make([]world.BlockEntityProfileProperty, maxHeadProfileProperties+1)
	got = attachBlockEntityPlayerProfile(base, world.BlockEntity{ProfileProperties: tooMany})
	if _, present, _ := got.PlayerProfile(); present {
		t.Fatal("oversized block entity profile property list should be rejected")
	}

	oversizedVal := item.Stack{ItemID: 1, Count: 1}.WithPlayerProfile(item.PlayerProfile{
		Properties: []item.ProfileProperty{{Name: "textures", Value: strings.Repeat("x", maxHeadProfilePropertyValueLen+1)}},
	})
	if _, _, _, ok := worldProfileFromStack(oversizedVal); ok {
		t.Fatal("oversized profile property value should be rejected")
	}
	stack := base

	// Nil server/world and invalid Y must be safe no-ops.
	var nilServer *Server
	nilServer.placePlayerHeadBlockEntity(nil, 0, 64, 0, stack)
	s := newHopperTestServer(t)
	s.placePlayerHeadBlockEntity(nil, 0, 64, 0, stack)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	s.placePlayerHeadBlockEntity(w, 0, world.WorldMinY-10, 0, stack)
}

func TestSecurityR12DecoratedPotDragonEggSpongeGuards(t *testing.T) {
	var nilServer *Server
	nilServer.saveDecoratedPot(nil, world.DimensionOverworld, 0, 64, 0, item.Stack{ItemID: 1, Count: 1})
	if _, ok := decoratedPotDropStack(nil, 0, 64, 0); ok {
		t.Fatal("nil world decoratedPotDropStack should return false")
	}
	if _, ok := decoratedPotDropStack(nil, 0, world.WorldMinY-1, 0); ok {
		t.Fatal("out-of-bounds Y decoratedPotDropStack should return false")
	}
	if nilServer.teleportDragonEgg(nil, world.DimensionOverworld, 0, 64, 0) {
		t.Fatal("nil server teleportDragonEgg should return false")
	}
	if nilServer.absorbSpongeWater(world.DimensionOverworld, nil, 0, 64, 0) != 0 {
		t.Fatal("nil server absorbSpongeWater should return 0")
	}

	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	if s.teleportDragonEgg(w, world.DimensionOverworld, 0, world.WorldMinY-1, 0) {
		t.Fatal("out-of-bounds Y teleportDragonEgg should return false")
	}
	if s.absorbSpongeWater(world.DimensionOverworld, w, 0, world.WorldMinY-1, 0) != 0 {
		t.Fatal("out-of-bounds Y absorbSpongeWater should return 0")
	}
	if _, ok := decoratedPotDropStack(w, 0, world.WorldMinY-1, 0); ok {
		t.Fatal("out-of-bounds Y decoratedPotDropStack should return false")
	}
}

func TestSecurityR12BellAndNoteBlockGuards(t *testing.T) {
	var nilServer *Server
	if nilServer.tryUseBell(nil, nil, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatal("nil server tryUseBell should return false")
	}
	if _, ok := nilServer.noteBlockPlacementState(nil, 0, 64, 0); ok {
		t.Fatal("nil server noteBlockPlacementState should return false")
	}
	if nilServer.tryUseNoteBlock(nil, world.DimensionOverworld, protocol.UseItemOn{Y: 64}, 0) {
		t.Fatal("nil server tryUseNoteBlock should return false")
	}
	nilServer.playNoteBlockSound(world.DimensionOverworld, 0, 64, 0, nil, 99)
	nilServer.refreshNoteBlock(nil, [3]int{0, 64, 0}, 0)
	nilServer.tickNoteBlock(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)

	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	bellState, ok := registry.BlockStateIDs["minecraft:bell"]
	if !ok {
		t.Fatal("missing minecraft:bell block state")
	}
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0.5, y: 65, z: 0.5})
	player.setGameMode(uint8(config.GameModeSpectator))
	if s.tryUseBell(player, w, world.DimensionOverworld, 0, 64, 0, bellState) {
		t.Fatal("spectator should not ring bell")
	}
	player.setGameMode(uint8(config.GameModeSurvival))
	if s.tryUseBell(player, w, world.DimensionOverworld, 0, world.WorldMinY-1, 0, bellState) {
		t.Fatal("out-of-bounds Y bell should return false")
	}
	if _, ok := s.noteBlockPlacementState(w, 0, world.WorldMinY-1, 0); ok {
		t.Fatal("out-of-bounds Y noteBlockPlacementState should return false")
	}
	if s.tryUseNoteBlock(w, world.DimensionOverworld, protocol.UseItemOn{Y: world.WorldMinY - 1}, 0) {
		t.Fatal("out-of-bounds Y tryUseNoteBlock should return false")
	}
}

func TestSecurityR12CandlesGuardsAndBounds(t *testing.T) {
	var nilServer *Server
	if nilServer.tryUseCandle(nil, nil, protocol.UseItemOn{Y: 64}, 0) {
		t.Fatal("nil server tryUseCandle should return false")
	}
	if nilServer.tryPlaceCandleOnCake(nil, nil, protocol.UseItemOn{Y: 64}, 0) {
		t.Fatal("nil server tryPlaceCandleOnCake should return false")
	}
	if nilServer.tryUseCandleCake(nil, nil, protocol.UseItemOn{Y: 64}, 0) {
		t.Fatal("nil server tryUseCandleCake should return false")
	}
	nilServer.dropCandleCakeCandle(world.DimensionOverworld, nil, 0, 64, 0, 0)

	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	candleState, ok := registry.BlockStateIDs["minecraft:candle"]
	if !ok {
		t.Fatal("missing minecraft:candle block state")
	}
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0.5, y: 65, z: 0.5})
	player.setGameMode(uint8(config.GameModeSpectator))
	if s.tryUseCandle(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, candleState) {
		t.Fatal("spectator should not use candle")
	}
	player.setGameMode(uint8(config.GameModeSurvival))
	if s.tryUseCandle(player, w, protocol.UseItemOn{X: 0, Y: world.WorldMinY - 1, Z: 0}, candleState) {
		t.Fatal("out-of-bounds Y candle should return false")
	}
}

func TestSecurityR12WardenWitherShulkerGuards(t *testing.T) {
	if got := wardenDecayAnger(math.MaxInt); got != wardenMaxAnger-1 {
		t.Fatalf("wardenDecayAnger(MaxInt) = %d, want %d", got, wardenMaxAnger-1)
	}
	if wardenSonicBoomInRange(math.NaN(), 0) || wardenSonicBoomInRange(5, math.Inf(1)) || wardenSonicBoomInRange(-4, 0) {
		t.Fatal("wardenSonicBoomInRange should reject non-finite and negative distances")
	}

	var nilServer *Server
	if nilServer.witherImmuneToDrowning(&mob{Kind: mobWither}) {
		t.Fatal("nil server witherImmuneToDrowning should return false")
	}
	if targets := nilServer.witherBreakTargets(nil, &mob{Kind: mobWither}); targets != nil {
		t.Fatal("nil server witherBreakTargets should return nil")
	}
	if nilServer.shulkerTeleportSomewhere(&mob{Kind: mobShulker}) {
		t.Fatal("nil server shulkerTeleportSomewhere should return false")
	}
	if nilServer.tryShulkerTeleport(&mob{Kind: mobShulker}) {
		t.Fatal("nil server tryShulkerTeleport should return false")
	}
	if nilServer.tickShulkerTeleport(nil, nil) {
		t.Fatal("nil args tickShulkerTeleport should return false")
	}
	if nilServer.shulkerUnsupported(nil, nil) {
		t.Fatal("nil args shulkerUnsupported should return false")
	}

	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	nanWither := &mob{Kind: mobWither, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	if targets := s.witherBreakTargets(w, nanWither); targets != nil {
		t.Fatal("NaN wither coordinates should return nil break targets")
	}
	nanShulker := &mob{Kind: mobShulker, Dim: world.DimensionOverworld, X: math.Inf(1), Y: 64, Z: 0}
	if s.shulkerTeleportSomewhere(nanShulker) {
		t.Fatal("non-finite shulker coordinates should not teleport")
	}
	if s.shulkerUnsupported(w, nanShulker) {
		t.Fatal("non-finite shulker coordinates should return false for unsupported")
	}
}

func TestSecurityR12MobEquipmentAndAttackEffectsGuards(t *testing.T) {
	var nilServer *Server
	nilServer.rollMobEquipment(nil)
	if mobHasEquipment(nil) {
		t.Fatal("nil mobHasEquipment should return false")
	}
	if mobEquipmentPacketAlways(nil) != nil {
		t.Fatal("nil mobEquipmentPacketAlways should return nil")
	}
	if nilServer.damageMobHeadEquipmentLocked(nil, nil) {
		t.Fatal("nil damageMobHeadEquipmentLocked should return false")
	}
	if armor, tough := mobArmorValues(nil); armor != 0 || tough != 0 {
		t.Fatalf("nil mobArmorValues = (%v, %v), want (0, 0)", armor, tough)
	}
	if got := applyMobBodyArmorReduction(&mob{Kind: mobHorse}, float32(math.NaN()), 0); got != 0 {
		t.Fatalf("NaN damage should return 0, got %v", got)
	}
	if mobHoldsTrident(nil) {
		t.Fatal("nil mobHoldsTrident should return false")
	}

	h, v := hoglinKnockback(math.NaN(), math.Inf(1))
	if !isFiniteFloat64(h) || !isFiniteFloat64(v) || h != 0.2 || v != 0 {
		t.Fatalf("hoglinKnockback(NaN, +Inf) = (%v, %v), want (0.2, 0)", h, v)
	}
	gh, gv := goatRamKnockback(-5, 99)
	if math.Abs(gh-1.2) > 1e-9 || math.Abs(gv-0.6) > 1e-9 {
		t.Fatalf("goatRamKnockback(-5, 99) = (%v, %v), want (1.2, 0.6)", gh, gv)
	}
	if playerWearsGoldArmor(nil) || mobIgnoresPlayer(nil, nil) || mobMissesInvisiblePlayer(nil, 10) {
		t.Fatal("nil guards in mob_attack_effects should return false")
	}
	if mobMissesInvisiblePlayer(&session{}, math.NaN()) {
		t.Fatal("NaN distance in mobMissesInvisiblePlayer should return false")
	}
	nilServer.alertPiglinGroupToAttackerLocked(nil, mobPiglin, "attacker")
}
