package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR11EnderChestGuardsAndBounds(t *testing.T) {
	var nilStorage *enderChestStorage
	if !nilStorage.Get(0).IsEmpty() {
		t.Fatal("nil enderChestStorage.Get should return empty stack")
	}
	nilStorage.Set(0, item.Stack{ItemID: 1, Count: 1})

	backing := enderSlotBacking{}
	if !backing.Get(-1).IsEmpty() || !backing.Get(backing.SlotCount()).IsEmpty() {
		t.Fatal("nil-player/out-of-bounds enderSlotBacking.Get should return empty stack")
	}
	if backing.Supported(-1) || backing.Supported(backing.SlotCount()) {
		t.Fatal("out-of-bounds enderSlotBacking.Supported should return false")
	}

	s := newHopperTestServer(t)
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.setGameMode(uint8(config.GameModeSpectator))
	s.openEnderChest(player)
	if player.getOpenEnder() {
		t.Fatal("spectator should not open ender chest")
	}

	player.setGameMode(uint8(config.GameModeSurvival))
	player.enderChest.Set(0, item.Stack{ItemID: 1, Count: -5})
	if !player.enderChest.Get(0).IsEmpty() {
		t.Fatal("negative stack count in ender chest should normalize to empty")
	}
}

func TestSecurityR11SpawnEggGuardsAndDirectionBounds(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5})

	// Out-of-bounds direction must not panic.
	badDir := protocol.UseItemOn{X: 8, Y: 64, Z: 8, Direction: 99}
	if s.tryUseSpawnEgg(player, w, world.DimensionOverworld, badDir, world.StoneBlock, "minecraft:pig_spawn_egg") {
		t.Fatal("out-of-bounds direction should be rejected")
	}
	// Spectator must be rejected.
	player.setGameMode(uint8(config.GameModeSpectator))
	goodDir := protocol.UseItemOn{X: 8, Y: 64, Z: 8, Direction: 1}
	if s.tryUseSpawnEgg(player, w, world.DimensionOverworld, goodDir, world.StoneBlock, "minecraft:pig_spawn_egg") {
		t.Fatal("spectator should not use spawn egg")
	}
	// Missing matching item in survival must not spawn mob for free.
	player.setGameMode(uint8(config.GameModeSurvival))
	s.entityMu.Lock()
	before := len(s.mobs)
	s.entityMu.Unlock()
	if s.tryUseSpawnEgg(player, w, world.DimensionOverworld, goodDir, world.StoneBlock, "minecraft:pig_spawn_egg") {
		t.Fatal("survival without matching spawn egg must not spawn mob")
	}
	s.entityMu.Lock()
	after := len(s.mobs)
	s.entityMu.Unlock()
	if after != before {
		t.Fatalf("mob count changed from %d to %d without item", before, after)
	}
}

func TestSecurityR11ThrownItemsCapAndFiniteGuards(t *testing.T) {
	s := newHopperTestServer(t)
	s.arrowsEnabled = true
	s.snowballTypeID = 1
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	snowball, err := item.FromName("minecraft:snowball", 4)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, snowball)

	s.throwThrownItem(player, 0, snowball, false)
	if got := player.inventory.Get(0); got.Count != 4 {
		t.Fatalf("non-finite player pose should not consume snowball, count=%d", got.Count)
	}
	s.throwThrownItem(player, -1, snowball, false)
	s.throwThrownItem(player, item.SlotOffhand+1, snowball, false)
	s.hatchEgg(world.DimensionOverworld, 0, -500, 0)
	s.hatchEgg(world.DimensionOverworld, math.Inf(1), 64, 0)
}

func TestSecurityR11FireworksCapsAndGuards(t *testing.T) {
	s := newHopperTestServer(t)
	s.arrowsEnabled = true
	s.resolveFireworkIDs()
	if s.fireworkRocketTypeID == 0 || s.fireworkRocketItemID == 0 {
		t.Skip("firework IDs unavailable in test registry")
	}
	explosions := make([]item.FireworkExplosion, maxFireworkExplosions+5)
	p := s.spawnFireworkProjectile(world.DimensionOverworld, 0, 64, 0, 0, 0.2, 0, 1, item.Stack{ItemID: s.fireworkRocketItemID, Count: 1}, 999999, explosions)
	if p == nil {
		t.Fatal("expected valid firework projectile to spawn")
	}
	if p.FireworkLife != maxFireworkLifeTicks {
		t.Fatalf("FireworkLife = %d, want %d", p.FireworkLife, maxFireworkLifeTicks)
	}
	if len(p.FireworkExplosions) != maxFireworkExplosions {
		t.Fatalf("FireworkExplosions len = %d, want %d", len(p.FireworkExplosions), maxFireworkExplosions)
	}
	if s.spawnFireworkProjectile(world.DimensionOverworld, math.NaN(), 64, 0, 0, 0.2, 0, 1, item.Stack{}, 20, nil) != nil {
		t.Fatal("non-finite firework position should be rejected")
	}
}

func TestSecurityR11FireChargeGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5})

	// Out-of-bounds Y and direction.
	if s.tryUseFireCharge(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 8, Y: 1000, Z: 8, Direction: 1}, world.AirBlock) {
		t.Fatal("out-of-bounds Y should be rejected")
	}
	if s.tryUseFireCharge(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 8, Y: 64, Z: 8, Direction: 9}, world.AirBlock) {
		t.Fatal("out-of-bounds direction should be rejected")
	}
}

func TestSecurityR11ChorusFruitSpectatorAndNonFinite(t *testing.T) {
	s := newHopperTestServer(t)
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.setGameMode(uint8(config.GameModeSpectator))
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	if s.teleportChorusFruit(player) {
		t.Fatal("spectator should not teleport via chorus fruit")
	}
	player.setGameMode(uint8(config.GameModeSurvival))
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	if s.teleportChorusFruit(player) {
		t.Fatal("non-finite pose should not teleport via chorus fruit")
	}
}

func TestSecurityR11RespawnAnchorAndEndCrystalGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })
	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5.5, y: 65, z: 5.5})

	if s.tryUseRespawnAnchor(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 999, Z: 5, Direction: 1}, world.AirBlock) {
		t.Fatal("out-of-bounds Y should be rejected by tryUseRespawnAnchor")
	}
	if s.placeEndCrystal(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 7}, world.ObsidianBlock) {
		t.Fatal("out-of-bounds direction should be rejected by placeEndCrystal")
	}
	crystalItem, err := item.FromName("minecraft:end_crystal", 4)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, crystalItem)
	use := protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}
	if !s.placeEndCrystal(player, w, world.DimensionOverworld, use, world.ObsidianBlock) {
		t.Fatal("first valid end crystal placement should succeed")
	}
	if s.placeEndCrystal(player, w, world.DimensionOverworld, use, world.ObsidianBlock) {
		t.Fatal("duplicate overlapping end crystal placement should be rejected")
	}
}

func TestSecurityR11OminousSpawnerHopperShulkerAndBarter(t *testing.T) {
	s := newHopperTestServer(t)
	// Ominous spawner delay/stack clamping & Y bounds.
	stack := trialChamberItem("minecraft:diamond", 99)
	if s.spawnOminousItemSpawner(world.DimensionOverworld, stack, 8.5, 999, 8.5, 10) != nil {
		t.Fatal("out-of-bounds Y spawner should be rejected")
	}
	spawner := s.spawnOminousItemSpawner(world.DimensionOverworld, stack, 8.5, 65, 8.5, 99999)
	if spawner != nil {
		if spawner.TicksLeft != ominousItemSpawnerMaxDelay {
			t.Fatalf("TicksLeft = %d, want %d", spawner.TicksLeft, ominousItemSpawnerMaxDelay)
		}
		if spawner.Item.Count != 64 {
			t.Fatalf("Item.Count = %d, want 64", spawner.Item.Count)
		}
	}

	// Hopper backing bounds & nil safety.
	hb := hopperSlotBacking{}
	if !hb.Get(-1).IsEmpty() || !hb.Get(hb.SlotCount()).IsEmpty() {
		t.Fatal("out-of-bounds hopperSlotBacking.Get should return empty")
	}
	if hb.Supported(-1) || hb.Supported(hb.SlotCount()) {
		t.Fatal("out-of-bounds hopperSlotBacking.Supported should return false")
	}
	hs := &hopperState{}
	hb = hopperSlotBacking{state: hs}
	if _, ok := hb.commitShared(nil, []item.Stack{{ItemID: 1, Count: 1}}); !ok {
		t.Fatal("short before slice in commitShared should not panic")
	}

	// Shulker bullet spectator/finite/corrupt eviction.
	s.shulkerBulletTypeID = 1
	target := &session{server: s, writer: &bytes.Buffer{}}
	target.setGameMode(uint8(config.GameModeSpectator))
	target.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	s.spawnShulkerBullet(pendingShulkerShot{dim: world.DimensionOverworld, x: 1, y: 64, z: 1, target: target})
	s.entityMu.Lock()
	if len(s.shulkerBullets) != 0 {
		s.entityMu.Unlock()
		t.Fatal("spectator target should not spawn shulker bullet")
	}
	s.shulkerBullets = map[int32]*shulkerBullet{
		1: nil,
		2: {ID: 2, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0, Target: target},
	}
	s.entityMu.Unlock()
	s.tickShulkerBullets()
	s.entityMu.Lock()
	remaining := len(s.shulkerBullets)
	s.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected corrupted shulker bullets evicted, remaining=%d", remaining)
	}

	// Piglin barter nil server safety.
	var nilServer *Server
	if _, ok := nilServer.rollPiglinBarter(); ok {
		t.Fatal("nil server rollPiglinBarter should return false")
	}
}
