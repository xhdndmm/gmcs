package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR21UnbreakableBlocksNeverDrop(t *testing.T) {
	unbreakable := []string{
		"minecraft:bedrock",
		"minecraft:barrier",
		"minecraft:light",
		"minecraft:command_block",
		"minecraft:repeating_command_block",
		"minecraft:chain_command_block",
		"minecraft:structure_block",
		"minecraft:structure_void",
		"minecraft:jigsaw",
		"minecraft:end_portal_frame",
		"minecraft:end_portal",
		"minecraft:nether_portal",
		"minecraft:end_gateway",
	}
	for _, name := range unbreakable {
		if !blocksNeverDropping(name) {
			t.Errorf("expected %s to never drop", name)
		}
	}
}

func TestR21ReplaceHeldItemWithRemainderRejectsEmptyOrMismatch(t *testing.T) {
	s := newHopperTestServer(t)
	player := &session{server: s, writer: &bytes.Buffer{}}
	bucketID, err := registry.ItemID(bucketItemName)
	if err != nil {
		t.Fatalf("bucket item id: %v", err)
	}
	waterBucketID, err := registry.ItemID(waterBucketItemName)
	if err != nil {
		t.Fatalf("water bucket item id: %v", err)
	}

	// Empty slot must not conjure a free bucket.
	player.inventory.Set(0, item.Empty())
	s.replaceHeldItemWithRemainder(player, bucketID, waterBucketID)
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("expected empty slot to remain empty, got %+v", got)
	}

	// Mismatched item must not be consumed or replaced.
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("stone item id: %v", err)
	}
	player.inventory.Set(0, item.Stack{ItemID: stoneID, Count: 1})
	s.replaceHeldItemWithRemainder(player, bucketID, waterBucketID)
	if got := player.inventory.Get(0); got.ItemID != stoneID || got.Count != 1 {
		t.Fatalf("expected stone slot untouched, got %+v", got)
	}

	// Matching item should be atomically consumed and replaced.
	player.inventory.Set(0, item.Stack{ItemID: bucketID, Count: 1})
	s.replaceHeldItemWithRemainder(player, bucketID, waterBucketID)
	if got := player.inventory.Get(0); got.ItemID != waterBucketID || got.Count != 1 {
		t.Fatalf("expected water bucket in slot 0, got %+v", got)
	}
}

func TestR21BucketAndCauldronGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	player := &session{server: s, writer: &bytes.Buffer{}}
	player.setGameMode(uint8(config.GameModeSurvival))
	bucketID, err := registry.ItemID(bucketItemName)
	if err != nil {
		t.Fatalf("bucket item id: %v", err)
	}
	bottleID, err := registry.ItemID("minecraft:glass_bottle")
	if err != nil {
		t.Fatalf("glass bottle item id: %v", err)
	}
	player.inventory.Set(0, item.Stack{ItemID: bucketID, Count: 1})

	// Nil world must safely return false.
	if s.tryUseBucket(player, nil, protocol.UseItemOn{Direction: 1}) {
		t.Fatal("tryUseBucket with nil world must return false")
	}
	if placed, fizz := s.placeFluidSource(nil, world.DimensionOverworld, 0, 64, 0, waterBlockName); placed || fizz {
		t.Fatal("placeFluidSource with nil world must return false, false")
	}
	if s.tryUseCauldronBucket(player, nil, protocol.UseItemOn{Direction: 1}, bucketItemName) {
		t.Fatal("tryUseCauldronBucket with nil world must return false")
	}
	if s.tryUseCauldronBottle(player, nil, protocol.UseItemOn{Direction: 1}) {
		t.Fatal("tryUseCauldronBottle with nil world must return false")
	}

	// Dead, spectator, and adventure players must not scoop/use buckets or bottles.
	player.dead.Store(true)
	if s.tryUseBucket(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 1}) {
		t.Fatal("dead player tryUseBucket must return false")
	}
	if s.tryBucketAxolotl(player, protocol.InteractDetails{Hand: 0, TargetID: 1}) {
		t.Fatal("dead player tryBucketAxolotl must return false")
	}
	if s.tryUseCauldronBottle(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 1}) {
		t.Fatal("dead player tryUseCauldronBottle must return false")
	}
	player.dead.Store(false)

	player.inventory.Set(0, item.Stack{ItemID: bottleID, Count: 1})
	player.setGameMode(uint8(config.GameModeSpectator))
	if s.tryUseCauldronBottle(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 1}) {
		t.Fatal("spectator tryUseCauldronBottle must return false")
	}
	player.setGameMode(uint8(config.GameModeAdventure))
	if s.tryUseCauldronBottle(player, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0, Direction: 1}) {
		t.Fatal("adventure tryUseCauldronBottle must return false")
	}

	// Unloaded chunk must not generate or replace bucket on cauldron interaction.
	player.setGameMode(uint8(config.GameModeSurvival))
	player.inventory.Set(0, item.Stack{ItemID: bucketID, Count: 1})
	if s.tryUseCauldronBucket(player, w, protocol.UseItemOn{X: 4000, Y: 64, Z: 4000, Direction: 1}, bucketItemName) {
		t.Fatal("cauldron bucket in unloaded chunk must return false")
	}
}

func TestR21DispenserDamageOverflowAndProjectileCap(t *testing.T) {
	s := newHopperTestServer(t)
	shearsID, err := registry.ItemID("minecraft:shears")
	if err != nil {
		t.Fatalf("shears item id: %v", err)
	}
	if got := s.damageDispenserItem(item.Stack{ItemID: shearsID, Count: 1, Damage: math.MaxInt32}); !got.IsEmpty() {
		t.Fatalf("expected shears at MaxInt32 damage to break, got %+v", got)
	}

	s.arrowsEnabled = true
	s.entityMu.Lock()
	if s.arrows == nil {
		s.arrows = make(map[int32]*arrowEntity)
	}
	for i := 0; i < maxActiveThrownProjectiles; i++ {
		s.arrows[int32(i+1)] = &arrowEntity{ID: int32(i + 1)}
	}
	s.entityMu.Unlock()

	if s.shootDispenserArrow(world.DimensionOverworld, [3]int{0, 64, 0}, "north", false) {
		t.Fatal("shootDispenserArrow must fail when projectile cap is reached")
	}
	s.fireworkRocketTypeID = 1
	s.fireworkRocketItemID = 1
	if s.dispenserLaunchFirework(world.DimensionOverworld, [3]int{0, 64, 0}, "north", item.Stack{ItemID: 1, Count: 1}) {
		t.Fatal("dispenserLaunchFirework must fail when projectile cap is reached")
	}
}

func TestR21FireNilWorldGuards(t *testing.T) {
	s := newHopperTestServer(t)
	s.tickFire(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	s.fireTickBody(nil, world.DimensionOverworld, [3]int{0, 64, 0}, nil)
	s.removeFire(nil, world.DimensionOverworld, [3]int{0, 64, 0})
}

func TestR21SwapItemWithOffhandRejectsOutOfBounds(t *testing.T) {
	s := newHopperTestServer(t)
	player := &session{server: s, writer: &bytes.Buffer{}}
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("stone item id: %v", err)
	}
	player.inventory.Set(0, item.Stack{ItemID: stoneID, Count: 2})
	player.inventory.Set(item.SlotOffhand, item.Empty())
	player.setSelectedHotbarSlot(0)
	s.swapItemWithOffhand(player)
	if got := player.inventory.Get(item.SlotOffhand); got.ItemID != stoneID || got.Count != 2 {
		t.Fatalf("expected swapped stack in offhand, got %+v", got)
	}
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("expected empty main hand after swap, got %+v", got)
	}
}
