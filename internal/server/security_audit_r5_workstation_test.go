package server

import (
	"io"
	"math"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityR5AnvilEnchantLevelOverflowAndNilWorld(t *testing.T) {
	swordID := registry.ItemIDs["minecraft:diamond_sword"]
	sharpID, ok := registry.EnchantmentID("minecraft:sharpness")
	if !ok {
		t.Fatal("missing minecraft:sharpness enchantment")
	}
	in := item.Stack{
		ItemID:       swordID,
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: sharpID, Level: math.MaxInt32}},
	}
	add := item.Stack{
		ItemID:       swordID,
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: sharpID, Level: math.MaxInt32}},
	}
	res := anvilMergeEnchantments(in, add, false, true)
	for _, entry := range res.enchantments {
		if entry.ID == sharpID && entry.Level < 0 {
			t.Fatalf("enchantment level overflowed to %d", entry.Level)
		}
	}

	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	player := newTestSession([16]byte{51}, false)
	// Must not panic when world is nil.
	srv.anvilDamageChance(player, world.DimensionOverworld, [3]int{0, 64, 0})
}

func TestSecurityR5EnchantingGuards(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	if got := srv.countBookshelves(world.DimensionOverworld, [3]int{0, 64, 0}); got != 0 {
		t.Fatalf("expected 0 bookshelves for nil world, got %d", got)
	}

	player := newTestSession([16]byte{52}, false)
	player.writer = io.Discard
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	state := &enchantingState{dim: world.DimensionOverworld, pos: [3]int{1000, 64, 1000}}
	player.setEnchanting(state)

	// Out-of-range/invalid enchanting table must close state rather than keep it open.
	srv.handleEnchantingButton(player, 0)
	if player.getEnchanting() != nil {
		t.Fatalf("expected invalid enchanting state to be closed")
	}

	// Dead and spectator players must be ignored without panic.
	player.setEnchanting(state)
	player.dead.Store(true)
	srv.handleEnchantingButton(player, 0)
	if player.getEnchanting() == nil {
		t.Fatalf("expected dead player button click to return early")
	}
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.handleEnchantingButton(player, 0)
	if player.getEnchanting() == nil {
		t.Fatalf("expected spectator button click to return early")
	}
}

func TestSecurityR5EnchantCalculationClamping(t *testing.T) {
	got := linearEnchantValue(1, 1, math.MaxInt32)
	want := float32(1 + (maxEnchantCalcLevel - 1))
	if got != want {
		t.Fatalf("expected clamped linearEnchantValue %v, got %v", want, got)
	}

	helmetID := registry.ItemIDs["minecraft:diamond_helmet"]
	respID, ok := registry.EnchantmentID("minecraft:respiration")
	if !ok {
		t.Fatal("missing minecraft:respiration enchantment")
	}
	helmet := item.Stack{
		ItemID:       helmetID,
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: respID, Level: math.MaxInt32}},
	}
	air := airCapacityForHelmet(helmet)
	wantAir := maxPlayerAir + int(maxEnchantCalcLevel)*20
	if air != wantAir {
		t.Fatalf("expected clamped air capacity %d, got %d", wantAir, air)
	}
}

func TestSecurityR5FurnaceAndBrewingNilGuards(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	if st := srv.registerFurnace(world.DimensionOverworld, 0, 64, 0); st != nil {
		t.Fatalf("expected nil furnaceState for nil world")
	}

	fs := &furnaceState{dim: world.DimensionOverworld, pos: [3]int{0, 64, 0}}
	// Must not panic when world is nil.
	srv.flushFurnace(fs)

	bs := &brewingState{dim: world.DimensionOverworld, pos: [3]int{0, 64, 0}}
	srv.flushBrewing(bs)

	backing := brewingSlotBacking{server: nil, state: bs}
	// Must not panic when b.server is nil.
	backing.Set(0, item.Stack{ItemID: registry.ItemIDs["minecraft:glass_bottle"], Count: 1})
}

func TestSecurityR5DispenserAndBucketBorderAndModeGuards(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	// Nil world in dispenseFrom must not panic.
	srv.dispenseFrom(nil, world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:dispenser", "north")

	// Configure a tight border around (0, 0) so (10, 10) is outside.
	srv.setWorldBorder(0, 0, 10)
	w := &world.World{}
	if srv.dispenserIgnite(world.DimensionOverworld, [3]int{4, 64, 0}, "east") {
		t.Fatalf("expected dispenserIgnite across border to be blocked")
	}
	if srv.dispenserBoneMeal(w, world.DimensionOverworld, [3]int{4, 64, 0}, "east") {
		t.Fatalf("expected dispenserBoneMeal across border to be blocked")
	}
	waterBucket := item.Stack{ItemID: registry.ItemIDs["minecraft:water_bucket"], Count: 1}
	if _, ok := srv.dispenserEmptyBucket(w, world.DimensionOverworld, [3]int{4, 64, 0}, "east", waterBucket, "minecraft:water_bucket"); ok {
		t.Fatalf("expected dispenserEmptyBucket across border to be blocked")
	}
	emptyBucket := item.Stack{ItemID: registry.ItemIDs["minecraft:bucket"], Count: 1}
	if _, _, ok := srv.dispenserFillBucket(w, world.DimensionOverworld, [3]int{4, 64, 0}, "east", emptyBucket); ok {
		t.Fatalf("expected dispenserFillBucket across border to be blocked")
	}

	// Out-of-bounds direction and adventure mode in tryUseBucket.
	player := newTestSession([16]byte{53}, false)
	player.server = srv
	player.inventory.Set(item.SlotHotbarStart, waterBucket)
	if srv.tryUseBucket(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 99}) {
		t.Fatalf("expected out-of-range direction to be rejected")
	}
	player.setGameMode(uint8(config.GameModeAdventure))
	if srv.tryUseBucket(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 1}) {
		t.Fatalf("expected adventure mode bucket use to be rejected")
	}
	if srv.releaseAxolotlBucket(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: -1}) {
		t.Fatalf("expected negative direction axolotl release to be rejected")
	}
}

func TestSecurityR5PlacementBoundsAndBorder(t *testing.T) {
	if _, _, ok := orientPlacement("minecraft:oak_stairs", 0, 0, 0, protocol.UseItemOn{Direction: 99}); ok {
		t.Fatalf("expected invalid direction in orientPlacement to return false")
	}
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	srv.setWorldBorder(0, 0, 10)
	player := newTestSession([16]byte{54}, false)
	player.server = srv
	w := &world.World{}
	if srv.tryMergeSlab(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 20, Y: 64, Z: 20, Direction: 1}, 0, "minecraft:oak_slab") {
		t.Fatalf("expected tryMergeSlab outside border to return false")
	}
	if srv.placeDoor(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 20, Y: 64, Z: 20, Direction: 1}, "minecraft:oak_door") {
		t.Fatalf("expected placeDoor outside border to return false")
	}
}

func TestSecurityR5EditBookDeadSpectatorAndTitleLength(t *testing.T) {
	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	bookID := registry.ItemIDs["minecraft:writable_book"]
	player := newTestSession([16]byte{55}, false)
	player.server = srv
	player.inventory.Set(item.SlotHotbarStart, item.Stack{ItemID: bookID, Count: 1})

	// Overlong title must be rejected.
	srv.handleEditBook(player, editBookPacket{
		Slot:     0,
		HasTitle: true,
		Title:    strings.Repeat("a", item.MaxBookTitleLength+1),
	})
	if got := player.inventory.Get(item.SlotHotbarStart); got.ItemID != bookID {
		t.Fatalf("expected overlong title edit to leave writable_book unchanged")
	}

	// Dead player edit must be rejected.
	player.dead.Store(true)
	srv.handleEditBook(player, editBookPacket{Slot: 0, Pages: []string{"test"}})
	if len(player.inventory.Get(item.SlotHotbarStart).Components) != 0 {
		t.Fatalf("expected dead player book edit to be ignored")
	}

	// Spectator player edit must be rejected.
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.handleEditBook(player, editBookPacket{Slot: 0, Pages: []string{"test"}})
	if len(player.inventory.Get(item.SlotHotbarStart).Components) != 0 {
		t.Fatalf("expected spectator book edit to be ignored")
	}
}

func TestSecurityR5FishingGuards(t *testing.T) {
	// NaN/Inf/huge luck must stay finite and non-negative.
	for _, luck := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e12, -1e12} {
		f, j, tr := fishingCategoryWeightsFloat(luck, true)
		if f < 0 || j < 0 || tr < 0 {
			t.Fatalf("negative weights for luck=%v: (%d, %d, %d)", luck, f, j, tr)
		}
	}

	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	player := newTestSession([16]byte{56}, false)
	player.server = srv
	player.entityID = 10
	player.setDimension(world.DimensionOverworld)
	player.setPlayerPosition(math.NaN(), 64, 0, 0, 0)
	// Must return early on non-finite player pose.
	srv.castFishingBobber(player, 0, item.Stack{ItemID: registry.ItemIDs["minecraft:fishing_rod"], Count: 1})

	// tickFishingBobberLocked must remove bobber cleanly on nil world / non-finite velocity.
	a := &arrowEntity{
		ID:      1,
		OwnerID: 10,
		Dim:     world.DimensionOverworld,
		X:       0,
		Y:       64,
		Z:       0,
		VelX:    math.NaN(),
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	srv.tickFishingBobberLocked(a, nil, &moves, &removals, &sounds, &particles)
	if len(removals) != 1 {
		t.Fatalf("expected bobber removal on nil world/non-finite state, got %d removals", len(removals))
	}
}

func TestSecurityR5TrialSpawnerGuards(t *testing.T) {
	rt := trialSpawnerRuntimeFromEntity(world.BlockEntity{
		TrialSpawnerCooldown:    -50,
		TrialSpawnerRewardTicks: -20,
		TrialSpawnerEjectTicks:  -10,
	})
	if rt.Cooldown != 0 || rt.RewardTicks != 0 || rt.EjectTicks != 0 {
		t.Fatalf("expected negative timers clamped to 0, got %+v", rt)
	}

	srv := &Server{worlds: map[world.Dimension]*world.World{}}
	w := &world.World{}
	player := newTestSession([16]byte{57}, false)
	player.dead.Store(true)
	if srv.tryUseTrialSpawner(player, w, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected dead player trial spawner use to return false")
	}
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryUseTrialSpawner(player, w, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected spectator trial spawner use to return false")
	}
}
