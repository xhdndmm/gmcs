//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestR19CanBlockDamageRejectsNonFinite(t *testing.T) {
	instance, player := newShieldTestPlayer(t)
	front := [3]float64{0.5, 100, 3.5}

	for _, amount := range []float32{
		float32(math.NaN()),
		float32(math.Inf(1)),
		float32(math.Inf(-1)),
		0,
		-1,
	} {
		if player.canBlockDamage(amount, instance.mobAttackDamageTypeID, &front) {
			t.Fatalf("canBlockDamage accepted invalid amount %v", amount)
		}
		if player.tryBlockDamage(instance, amount, instance.mobAttackDamageTypeID, &front) {
			t.Fatalf("tryBlockDamage accepted invalid amount %v", amount)
		}
	}

	for _, pos := range [][3]float64{
		{math.NaN(), 100, 3.5},
		{0.5, 100, math.Inf(1)},
		{math.Inf(-1), 100, 3.5},
	} {
		p := pos
		if player.canBlockDamage(4, instance.mobAttackDamageTypeID, &p) {
			t.Fatalf("canBlockDamage accepted non-finite sourcePosition %v", pos)
		}
	}

	// Ensure shield item was untouched.
	shield := player.inventory.Get(0)
	if shield.IsEmpty() || shield.Damage != 0 {
		t.Fatalf("shield durability corrupted: %+v", shield)
	}
}

func TestR19MaceSmashAndWindBurstBounds(t *testing.T) {
	for _, fall := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -5, 0, maceSmashMinFall} {
		if got := maceSmashBonusDamage(fall); got != 0 {
			t.Fatalf("maceSmashBonusDamage(%v) = %v, want 0", fall, got)
		}
	}
	if got := maceSmashBonusDamage(1e12); got != maxCommandDamage {
		t.Fatalf("maceSmashBonusDamage(1e12) = %v, want %v", got, maxCommandDamage)
	}

	if got := windBurstKnockbackMultiplier(10000); got != windBurstKnockbackMultiplier(255) {
		t.Fatalf("windBurstKnockbackMultiplier(10000) = %v, want capped %v", got, windBurstKnockbackMultiplier(255))
	}
	for _, tc := range []struct {
		dist, mult, res float64
	}{
		{math.NaN(), 1.2, 0},
		{1, math.Inf(1), 0},
		{1, 1.2, math.NaN()},
		{-0.5, 1.2, 0},
	} {
		if got := windBurstImpact(tc.dist, tc.mult, tc.res); got != 0 {
			t.Fatalf("windBurstImpact(%v, %v, %v) = %v, want 0", tc.dist, tc.mult, tc.res, got)
		}
	}
}

func TestR19TridentMetadataLoyaltyClamp(t *testing.T) {
	packets := tridentEnchantmentMetadata(42, 500, false)
	if len(packets) != 1 {
		t.Fatalf("len(packets) = %d, want 1", len(packets))
	}
	// Last byte of EncodeEntityMetadataByte payload is the byte value.
	// Verify it was clamped to 127 rather than wrapping mod 256.
	if got := packets[0][len(packets[0])-2]; got != 127 {
		t.Fatalf("clamped loyalty metadata byte = %d, want 127", got)
	}
}

func TestR19DeadAndSpectatorCombatItemGuards(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.arrowsEnabled = true
	player := newOfflineTestSession(t, instance, "R19Combat", 21, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)

	// Nil guards must never panic.
	var nilServer *Server
	nilServer.releaseUseItem(player)
	instance.releaseUseItem(nil)
	nilServer.firePlayerBow(player)
	nilServer.firePlayerTrident(player)
	nilServer.loadPlayerCrossbow(player)
	nilServer.firePlayerCrossbow(player, 0)

	// Dead player: releaseUseItem must cancel charging state without firing.
	player.bowCharging = true
	player.crossbowCharging = true
	player.tridentCharging = true
	player.spearCharging = true
	player.dead.Store(true)
	instance.releaseUseItem(player)
	if player.bowCharging || player.crossbowCharging || player.tridentCharging || player.spearCharging {
		t.Fatal("releaseUseItem did not clear charging flags for dead player")
	}

	// Spectator player: releaseUseItem must cancel charging state without firing.
	player.dead.Store(false)
	player.gameMode.Store(uint32(config.GameModeSpectator))
	player.bowCharging = true
	player.tridentCharging = true
	instance.releaseUseItem(player)
	if player.bowCharging || player.tridentCharging {
		t.Fatal("releaseUseItem did not clear charging flags for spectator player")
	}

	// applyWindBurst must be a no-op on dead or spectator sessions.
	player.applyWindBurst()
}

func TestR19ResetFallForSmashRejectsNonFinite(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "R19Fall", 22, nil)
	player.physicsMu.Lock()
	player.fallStartY = 120
	player.physicsMu.Unlock()

	player.resetFallForSmash(math.NaN())
	player.resetFallForSmash(math.Inf(1))
	player.resetFallForSmash(math.Inf(-1))

	if got := player.loadFallStartY(); got != 120 {
		t.Fatalf("fallStartY corrupted to %v, want 120", got)
	}
}

func TestR19MobInteractGuardsAndNoRace(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "R19Interact", 23, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)

	var nilServer *Server
	nilServer.handleInteract(player, protocol.InteractDetails{})
	instance.handleInteract(nil, protocol.InteractDetails{})
	if instance.tryPigInteraction(nil, 1) {
		t.Fatal("tryPigInteraction accepted nil player")
	}
	if instance.tryCureZombieVillager(nil, protocol.InteractDetails{}) {
		t.Fatal("tryCureZombieVillager accepted nil player")
	}

	// Dead/spectator rejected by tryPigInteraction and tryCureZombieVillager.
	player.dead.Store(true)
	if instance.tryPigInteraction(player, 1) {
		t.Fatal("tryPigInteraction accepted dead player")
	}
	if instance.tryCureZombieVillager(player, protocol.InteractDetails{}) {
		t.Fatal("tryCureZombieVillager accepted dead player")
	}
	player.dead.Store(false)
	player.gameMode.Store(uint32(config.GameModeSpectator))
	if instance.tryPigInteraction(player, 1) {
		t.Fatal("tryPigInteraction accepted spectator player")
	}
	if instance.tryCureZombieVillager(player, protocol.InteractDetails{}) {
		t.Fatal("tryCureZombieVillager accepted spectator player")
	}

	// Concurrent saddle attempt on a pig must not data-race on m.Kind.
	player.gameMode.Store(uint32(config.GameModeSurvival))
	saddleID := mustItemID(t, "minecraft:saddle")
	player.inventory.Set(0, item.Stack{ItemID: saddleID, Count: 2})
	pig := instance.addMob(world.DimensionOverworld, mobPig, 0.5, 100, 1.5)
	if pig == nil {
		t.Fatal("failed to spawn test pig")
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		instance.tryPigInteraction(player, pig.ID)
	}()
	go func() {
		defer wg.Done()
		instance.entityMu.Lock()
		pig.Kind = mobPig
		instance.entityMu.Unlock()
	}()
	wg.Wait()
}

func TestR19PistonResolverBoundsAndInvalidDir(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.worldFor(world.DimensionOverworld)
	if w == nil {
		t.Fatal("missing overworld")
	}

	// Invalid direction in resolver must not panic with index-out-of-range.
	r := instance.newPistonResolver(w, [3]int{0, 64, 0}, "invalid", true)
	r.addBlockLine([3]int{1, 64, 0}, "invalid")

	// checkPistonAt and tickPiston safely ignore invalid facing states.
	instance.checkPistonAt(w, world.DimensionOverworld, [3]int{0, 64, 0})
	instance.tickPiston(w, world.DimensionOverworld, [3]int{0, 64, 0}, world.AirBlock)
}

func TestR19RedstoneTickDelayClamp(t *testing.T) {
	instance := newHopperTestServer(t)
	pos := [3]int{2, 64, 2}

	instance.scheduleRedstoneTickPriority(world.DimensionOverworld, pos, math.MaxInt, redstonePriorityNormal)
	instance.redstoneMu.Lock()
	var due int64
	for _, d := range instance.redstoneDue {
		due = d
		break
	}
	instance.redstoneMu.Unlock()
	if due <= 0 || due > int64(maxRedstoneTickDelay) {
		t.Fatalf("scheduled due = %d, want in (0, %d]", due, maxRedstoneTickDelay)
	}

	instance.refreshRedstoneTick(world.DimensionOverworld, pos, math.MaxInt)
	instance.redstoneMu.Lock()
	for _, d := range instance.redstoneDue {
		due = d
		break
	}
	instance.redstoneMu.Unlock()
	if due <= 0 || due > int64(maxRedstoneTickDelay) {
		t.Fatalf("refreshed due = %d, want in (0, %d]", due, maxRedstoneTickDelay)
	}
}
