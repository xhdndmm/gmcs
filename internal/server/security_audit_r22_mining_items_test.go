package server

import (
	"io"
	"math"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR22MiningNilWorldAndUnloadedChunkGuards(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	player := newTestSession([16]byte{22, 1}, false)
	player.writer = io.Discard
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	player.joined.Store(true)
	player.setPlayerPosition(0, 64, 0, 0, 0)

	// removeBlockAndBroadcast must safely return false on nil world.
	if srv.removeBlockAndBroadcast(world.DimensionOverworld, nil, 0, 64, 0, 1) {
		t.Fatal("expected removeBlockAndBroadcast to return false for nil world")
	}

	// finishBreakBlock, advanceMining, completeDelayedDestroy, applyDeferredMiningEffects must not panic on nil world.
	if removed, correction := srv.finishBreakBlock(player, item.Empty(), world.DimensionOverworld, 0, 64, 0, 1); removed || correction {
		t.Fatalf("expected (false, false) for nil world finishBreakBlock, got (%v, %v)", removed, correction)
	}
	player.beginMiningTrack(0, 64, 0, 0)
	srv.advanceMining(player)
	srv.completeDelayedDestroy(player, item.Empty(), world.DimensionOverworld, [3]int{0, 64, 0}, 1)
	player.stateMu.Lock()
	player.miningDeferredCompletion = true
	player.miningDelayedPos = [3]int{0, 64, 0}
	player.stateMu.Unlock()
	player.applyDeferredMiningEffects()

	// Out-of-bounds below WorldMinY must be rejected without panic.
	srv.handleBlockBreakAction(player, protocol.PlayerAction{
		Status: statusStartDestroy,
		X:      0,
		Y:      world.WorldMinY - 1,
		Z:      0,
	})

	// Unloaded chunk must not be modified by removeBlockAndBroadcast.
	headless := newTestHeadlessServer(t, 42)
	w := headless.worldFor(world.DimensionOverworld)
	if headless.removeBlockAndBroadcast(world.DimensionOverworld, w, 10000, 64, 10000, 1) {
		t.Fatal("expected removeBlockAndBroadcast to refuse unloaded chunk")
	}
}

func TestR22MiningApplyToolDamageNilServerAndMatching(t *testing.T) {
	pick, err := item.FromName("minecraft:wooden_pickaxe", 1)
	if err != nil {
		t.Fatalf("wooden_pickaxe: %v", err)
	}
	player := newTestSession([16]byte{22, 2}, false)
	player.writer = io.Discard
	player.server = nil
	player.setSelectedHotbarSlot(0)
	player.inventory.Set(0, pick)

	// Must not panic even when tool breaks with nil server.
	player.applyToolDamage(1000)
	if !player.inventory.Get(0).IsEmpty() {
		t.Fatal("expected broken tool to be cleared from slot 0")
	}
}

func TestR22FarmingGuardsAndAtomicConsume(t *testing.T) {
	srv := newTestHeadlessServer(t, 43)
	w := srv.worldFor(world.DimensionOverworld)
	player := newTestSession([16]byte{22, 3}, false)
	player.writer = io.Discard
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	player.setGameMode(uint8(config.GameModeSurvival))
	player.setSelectedHotbarSlot(0)

	// Nil player/world and invalid direction must return false without panic.
	if srv.tryTillSoil(nil, w, protocol.UseItemOn{Direction: 1}, 0) {
		t.Fatal("expected nil player tryTillSoil to return false")
	}
	if srv.tryPlantCrop(player, w, protocol.UseItemOn{Direction: 99}, "minecraft:wheat") {
		t.Fatal("expected invalid direction tryPlantCrop to return false")
	}
	if srv.tryPlantPitcher(player, w, protocol.UseItemOn{Direction: -1}) {
		t.Fatal("expected negative direction tryPlantPitcher to return false")
	}
	if srv.tryPlantCocoa(player, w, protocol.UseItemOn{Direction: 99}) {
		t.Fatal("expected invalid direction tryPlantCocoa to return false")
	}
	if srv.tryBoneMeal(player, w, protocol.UseItemOn{Direction: 99}, world.AirBlock) {
		t.Fatal("expected invalid direction tryBoneMeal to return false")
	}
	if srv.applyPitcherBoneMeal(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0) {
		t.Fatal("expected nil world applyPitcherBoneMeal to return false")
	}

	// Dead and spectator players must not harvest berries/cave vines.
	player.dead.Store(true)
	if srv.tryPickSweetBerries(player, w, protocol.UseItemOn{}, 0) {
		t.Fatal("expected dead player tryPickSweetBerries to return false")
	}
	if srv.tryPickCaveVines(player, w, protocol.UseItemOn{}, 0) {
		t.Fatal("expected dead player tryPickCaveVines to return false")
	}
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryPickSweetBerries(player, w, protocol.UseItemOn{}, 0) {
		t.Fatal("expected spectator tryPickSweetBerries to return false")
	}
	if srv.tryPickCaveVines(player, w, protocol.UseItemOn{}, 0) {
		t.Fatal("expected spectator tryPickCaveVines to return false")
	}

	// Creative mode consumeHeldItemChecked returns true without decrementing.
	player.setGameMode(uint8(config.GameModeCreative))
	seeds, err := item.FromName("minecraft:wheat_seeds", 5)
	if err != nil {
		t.Fatalf("wheat_seeds: %v", err)
	}
	player.inventory.Set(0, seeds)
	if !srv.consumeHeldItemChecked(player) {
		t.Fatal("expected creative consumeHeldItemChecked to return true")
	}
	if got := player.inventory.Get(0).Count; got != 5 {
		t.Fatalf("expected creative count unchanged (5), got %d", got)
	}

	// Concurrent survival consumption must never duplicate or underflow.
	player.setGameMode(uint8(config.GameModeSurvival))
	seeds.Count = 10
	player.inventory.Set(0, seeds)
	var wg sync.WaitGroup
	consumedCount := make(chan bool, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			consumedCount <- srv.consumeHeldItemChecked(player)
		}()
	}
	wg.Wait()
	close(consumedCount)
	okCount := 0
	for ok := range consumedCount {
		if ok {
			okCount++
		}
	}
	if okCount != 10 {
		t.Fatalf("expected exactly 10 successful consumes, got %d", okCount)
	}
	if !player.inventory.Get(0).IsEmpty() {
		t.Fatalf("expected slot empty after consuming all 10, got %d", player.inventory.Get(0).Count)
	}
}

func TestR22FishingNilWorldAndNonFiniteGuards(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
		arrows: map[int32]*arrowEntity{},
		items:  map[int32]*itemEntity{},
	}
	player := newTestSession([16]byte{22, 4}, false)
	player.writer = io.Discard
	player.server = srv
	player.entityID = 100
	player.joined.Store(true)
	player.setDimension(world.DimensionOverworld)
	player.setGameMode(uint8(config.GameModeSurvival))
	player.setPlayerPosition(0, 64, 0, 0, 0)
	rod, err := item.FromName("minecraft:fishing_rod", 1)
	if err != nil {
		t.Fatalf("fishing_rod: %v", err)
	}
	player.setSelectedHotbarSlot(0)
	player.inventory.Set(0, rod)
	srv.players = map[[16]byte]*session{{1}: player}

	// Spectator and dead players cannot cast.
	player.dead.Store(true)
	srv.castFishingBobber(player, 0, rod)
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.castFishingBobber(player, 0, rod)
	player.setGameMode(uint8(config.GameModeSurvival))

	// Nil world in flight branch of tickFishingBobberLocked must not panic.
	bobber := &arrowEntity{
		ID:      200,
		OwnerID: player.entityID,
		Dim:     world.DimensionOverworld,
		Fishing: true,
		X:       0, Y: 65, Z: 0,
	}
	srv.arrows[bobber.ID] = bobber
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	srv.entityMu.Lock()
	srv.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	srv.entityMu.Unlock()

	// Non-finite bobber coordinates must be removed cleanly.
	bobber.X = math.NaN()
	srv.entityMu.Lock()
	srv.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	_, stillPresent := srv.arrows[bobber.ID]
	srv.entityMu.Unlock()
	if stillPresent {
		t.Fatal("expected NaN bobber to be removed")
	}

	// Non-finite player position during retrieve must not poison hooked item velocity.
	player.setPlayerPosition(math.NaN(), 64, 0, 0, 0)
	hookedItem := &itemEntity{
		ID:    300,
		Dim:   world.DimensionOverworld,
		Stack: rod,
		X:     1, Y: 64, Z: 1,
	}
	bobber2 := &arrowEntity{
		ID:                201,
		OwnerID:           player.entityID,
		Dim:               world.DimensionOverworld,
		Fishing:           true,
		FishingHookedItem: hookedItem.ID,
		X:                 1, Y: 64, Z: 1,
	}
	srv.items[hookedItem.ID] = hookedItem
	srv.arrows[bobber2.ID] = bobber2
	srv.retrieveFishingBobber(player, bobber2.ID, 0, rod)
	if !finiteFloat(hookedItem.VelX) || !finiteFloat(hookedItem.VelY) || !finiteFloat(hookedItem.VelZ) {
		t.Fatalf("hooked item velocity poisoned: (%v, %v, %v)", hookedItem.VelX, hookedItem.VelY, hookedItem.VelZ)
	}
}

func TestR22ItemEntitiesAtomicDropAndGuards(t *testing.T) {
	srv := &Server{
		itemsEnabled: true,
		worlds:       map[world.Dimension]*world.World{},
		items:        map[int32]*itemEntity{},
	}
	// Nil server/player drop must not panic.
	var nilSrv *Server
	nilSrv.dropItemFromPlayer(nil, false)
	srv.dropItemFromPlayer(nil, false)

	// mergeItems must ignore nil and zero-count stacks.
	if _, _ = srv.mergeItems(nil, nil, nil); false {
		t.Fatal("unreachable")
	}
	zeroItem := &itemEntity{ID: 1, Stack: item.Stack{ItemID: 1, Count: 0}}
	updates, removals := srv.mergeItems(zeroItem, nil, nil)
	if len(updates) != 0 || len(removals) != 0 {
		t.Fatal("expected zero-count mergeItems to be a no-op")
	}

	// Concurrent single-item drop must consume exactly the stack count.
	player := newTestSession([16]byte{22, 5}, false)
	player.writer = io.Discard
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	player.setGameMode(uint8(config.GameModeSurvival))
	player.setSelectedHotbarSlot(0)
	player.setPlayerPosition(0, 64, 0, 0, 0)
	apple, err := item.FromName("minecraft:apple", 16)
	if err != nil {
		t.Fatalf("apple: %v", err)
	}
	player.inventory.Set(0, apple)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			srv.dropItemFromPlayer(player, false)
		}()
	}
	wg.Wait()
	if !player.inventory.Get(0).IsEmpty() {
		t.Fatalf("expected slot empty after 32 concurrent drops of 16 apples, got %d", player.inventory.Get(0).Count)
	}

	// tickItems must safely drop nil map entries and skip nil/NaN players.
	srv.items[999] = nil
	nanPlayer := newTestSession([16]byte{22, 6}, false)
	nanPlayer.joined.Store(true)
	nanPlayer.setGameMode(uint8(config.GameModeSurvival))
	nanPlayer.setPlayerPosition(math.NaN(), 64, 0, 0, 0)
	srv.tickItems([]*session{nil, nanPlayer})
	if _, ok := srv.items[999]; ok {
		t.Fatal("expected nil item entry to be cleaned from s.items")
	}
}

func TestR22UseItemBottleConjurationAndGuards(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	player := newTestSession([16]byte{22, 7}, false)
	player.writer = io.Discard
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	player.setPlayerPosition(0, 64, 0, 0, 0)

	// replaceGlassBottleWith on an EMPTY slot must NOT conjure a product item.
	player.inventory.Set(0, item.Empty())
	player.replaceGlassBottleWith(0, "minecraft:dragon_breath")
	if !player.inventory.Get(0).IsEmpty() {
		t.Fatalf("empty slot conjured item: %+v", player.inventory.Get(0))
	}

	// replaceGlassBottleWithMatching with mismatched itemID must fail safely.
	apple, err := item.FromName("minecraft:apple", 1)
	if err != nil {
		t.Fatalf("apple: %v", err)
	}
	player.inventory.Set(0, apple)
	if player.replaceGlassBottleWithMatching(0, apple.ItemID+1, "minecraft:glass_bottle") {
		t.Fatal("expected mismatched itemID replaceGlassBottleWithMatching to return false")
	}
	if player.inventory.Get(0).ItemID != apple.ItemID {
		t.Fatal("expected slot unchanged after mismatched replaceGlassBottleWithMatching")
	}

	// Nil guards on handleUseItem, handleUseItemRotation, useGoatHorn, replaceConsumedWith.
	var nilSrv *Server
	nilSrv.handleUseItem(player, 0)
	srv.handleUseItem(nil, 0)
	srv.handleUseItemRotation(nil, 0, 0, 0)
	srv.useGoatHorn(nil, item.Empty())
	var nilSession *session
	nilSession.replaceConsumedWith(0, "minecraft:bucket")
	player.replaceConsumedWith(-1, "minecraft:bucket")
	player.replaceConsumedWith(item.InventorySlots, "minecraft:bucket")
}

func TestR22EatingStackedBottleAndDeadSpectatorGuards(t *testing.T) {
	player := newTestSession([16]byte{22, 8}, false)
	player.writer = io.Discard
	player.server = nil
	player.setGameMode(uint8(config.GameModeSurvival))
	player.setSelectedHotbarSlot(0)

	// Stacked honey bottles must decrement by 1 and NOT wipe the whole stack.
	honey, err := item.FromName("minecraft:honey_bottle", 4)
	if err != nil {
		t.Fatalf("honey_bottle: %v", err)
	}
	player.inventory.Set(0, honey)
	player.beginEatingAt(0, honey.ItemID, time.Now().Add(-time.Second))
	player.completeEating()
	if got := player.inventory.Get(0); got.ItemID != honey.ItemID || got.Count != 3 {
		t.Fatalf("expected 3 honey bottles remaining, got %+v", got)
	}
	glassBottleID := registry.ItemIDs["minecraft:glass_bottle"]
	foundBottle := false
	for slot := 0; slot < item.InventorySlots; slot++ {
		if st := player.inventory.Get(slot); st.ItemID == glassBottleID && st.Count == 1 {
			foundBottle = true
			break
		}
	}
	if !foundBottle {
		t.Fatal("expected 1 glass_bottle remainder added to inventory")
	}

	// Dead and spectator players must NOT consume items in completeEating.
	player.dead.Store(true)
	player.beginEatingAt(0, honey.ItemID, time.Now().Add(-time.Second))
	player.completeEating()
	if got := player.inventory.Get(0).Count; got != 3 {
		t.Fatalf("expected dead player honey count unchanged (3), got %d", got)
	}
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	player.beginEatingAt(0, honey.ItemID, time.Now().Add(-time.Second))
	player.completeEating()
	if got := player.inventory.Get(0).Count; got != 3 {
		t.Fatalf("expected spectator honey count unchanged (3), got %d", got)
	}
}
