//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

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

func TestR20EndCrystalGuardsAndAtomicConsume(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5.5, y: 65, z: 5.5})
	crystalItem, err := item.FromName("minecraft:end_crystal", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, crystalItem)
	use := protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}

	// Cross-dimension placement must be rejected without consuming item.
	if s.placeEndCrystal(player, w, world.DimensionEnd, use, world.ObsidianBlock) {
		t.Fatal("cross-dimension end crystal placement should be rejected")
	}
	if got := player.inventory.Get(0).Count; got != 1 {
		t.Fatalf("item should not be consumed on cross-dim reject: got %d", got)
	}

	// Adventure mode placement must be rejected without consuming item.
	player.setGameMode(uint8(config.GameModeAdventure))
	if s.placeEndCrystal(player, w, world.DimensionOverworld, use, world.ObsidianBlock) {
		t.Fatal("adventure mode end crystal placement should be rejected")
	}
	if got := player.inventory.Get(0).Count; got != 1 {
		t.Fatalf("item should not be consumed on adventure reject: got %d", got)
	}

	// Survival placement consumes exactly one crystal and blocks subsequent empty-hand placement.
	player.setGameMode(uint8(config.GameModeSurvival))
	if !s.placeEndCrystal(player, w, world.DimensionOverworld, use, world.ObsidianBlock) {
		t.Fatal("valid survival end crystal placement should succeed")
	}
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("expected crystal slot to be empty after placement, got count=%d", got.Count)
	}
	useNext := protocol.UseItemOn{X: 6, Y: 64, Z: 5, Direction: 1}
	if s.placeEndCrystal(player, w, world.DimensionOverworld, useNext, world.ObsidianBlock) {
		t.Fatal("placement with empty hand must fail")
	}
}

func TestR20PlacementBoundsAndGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5.5, y: 65, z: 5.5})

	// Out-of-bounds direction must return safely instead of panicking.
	if s.placeDoor(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 99}, "minecraft:oak_door") {
		t.Fatal("out-of-bounds direction should be rejected by placeDoor")
	}
	if s.placeDoor(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: -1}, "minecraft:oak_door") {
		t.Fatal("negative direction should be rejected by placeDoor")
	}
	if got := s.doorHingeIndex(w, protocol.UseItemOn{Direction: 99}, 5, 64, 5); got != 0 {
		t.Fatalf("expected 0 for out-of-bounds doorHingeIndex direction, got %d", got)
	}

	// Nil guards.
	if s.placeDoor(nil, nil, world.DimensionOverworld, protocol.UseItemOn{Direction: 1}, "minecraft:oak_door") {
		t.Fatal("nil placeDoor should return false")
	}
	if s.tryMergeSlab(nil, nil, world.DimensionOverworld, protocol.UseItemOn{}, 0, "minecraft:oak_slab") {
		t.Fatal("nil tryMergeSlab should return false")
	}
	if s.toggleTrapdoor(nil, nil, protocol.UseItemOn{}, 0) {
		t.Fatal("nil toggleTrapdoor should return false")
	}
	if s.toggleDoor(nil, nil, protocol.UseItemOn{}, 0) {
		t.Fatal("nil toggleDoor should return false")
	}
	s.removeDoorPair(nil, world.DimensionOverworld, 0, world.WorldMinY, 0, 0)
	s.removeDoorPair(w, world.DimensionOverworld, 0, world.WorldMinY, 0, world.AirBlock)

	// Adventure/spectator mode checks.
	player.setGameMode(uint8(config.GameModeAdventure))
	if s.placeDoor(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}, "minecraft:oak_door") {
		t.Fatal("adventure mode placeDoor should return false")
	}
	if s.tryMergeSlab(player, w, world.DimensionOverworld, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}, 0, "minecraft:oak_slab") {
		t.Fatal("adventure mode tryMergeSlab should return false")
	}
	player.setGameMode(uint8(config.GameModeSpectator))
	if s.toggleTrapdoor(player, w, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}, 0) {
		t.Fatal("spectator mode toggleTrapdoor should return false")
	}
	if s.toggleDoor(player, w, protocol.UseItemOn{X: 5, Y: 64, Z: 5, Direction: 1}, 0) {
		t.Fatal("spectator mode toggleDoor should return false")
	}
}

func TestR20PlaceBedGuardsAndScaffolding(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	player := &session{server: s, writer: &bytes.Buffer{}}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5.5, y: 65, z: 5.5})

	player.setGameMode(uint8(config.GameModeAdventure))
	if s.placeBed(player, w, world.DimensionOverworld, 5, 65, 5, "minecraft:red_bed", 0) {
		t.Fatal("adventure mode placeBed should return false")
	}
	player.setGameMode(uint8(config.GameModeSpectator))
	if s.placeBed(player, w, world.DimensionOverworld, 5, 65, 5, "minecraft:red_bed", 0) {
		t.Fatal("spectator mode placeBed should return false")
	}

	// Nil world / out-of-bounds Y must not panic.
	s.propagateScaffoldingDistances(world.DimensionOverworld, nil, [3]int{0, 64, 0})
	s.propagateScaffoldingDistances(world.DimensionOverworld, w, [3]int{0, 9999, 0})
	s.updateScaffoldingAfterRemoval(world.DimensionOverworld, nil, 0, 64, 0)
	s.updateScaffoldingAfterRemoval(world.DimensionOverworld, w, 0, 9999, 0)
}

func TestR20FluidGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	// Nil world and out-of-bounds Y must return false safely.
	if s.setFluidBlock(nil, world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:obsidian") {
		t.Fatal("setFluidBlock on nil world should return false")
	}
	if s.setFluidBlock(w, world.DimensionOverworld, [3]int{0, 9999, 0}, "minecraft:obsidian") {
		t.Fatal("setFluidBlock out of height bounds should return false")
	}
	if s.fluidShouldSpread(nil, world.DimensionOverworld, [3]int{0, 64, 0}, world.LavaBlock, fluidInfo{name: lavaBlockName, source: true, amount: 8}) {
		t.Fatal("fluidShouldSpread on nil world should return false")
	}
	if s.fluidShouldSpread(w, world.DimensionOverworld, [3]int{0, 9999, 0}, world.LavaBlock, fluidInfo{name: lavaBlockName, source: true, amount: 8}) {
		t.Fatal("fluidShouldSpread out of height bounds should return false")
	}

	// Unloaded chunk must not be generated by setFluidBlock.
	unloadedX, unloadedZ := 100000, 100000
	if s.setFluidBlock(w, world.DimensionOverworld, [3]int{unloadedX, 64, unloadedZ}, "minecraft:obsidian") {
		t.Fatal("setFluidBlock on unloaded chunk should return false")
	}
	if w.ChunkLoaded(unloadedX, unloadedZ) {
		t.Fatal("setFluidBlock must not load/generate unloaded chunk")
	}

	// fluidSpreadTo must reject non-fluid block states.
	bedrock, ok := registry.BlockStateIDs["minecraft:bedrock"]
	if !ok {
		t.Fatal("missing bedrock block state")
	}
	w.SetBlock(10, 64, 10, world.AirBlock)
	s.fluidSpreadTo(w, world.DimensionOverworld, [3]int{10, 64, 10}, world.AirBlock, bedrock)
	if got := w.BlockAtNoLoad(10, 64, 10); got != world.AirBlock {
		t.Fatalf("fluidSpreadTo wrote non-fluid state %d", got)
	}

	// itemWaterFlowPush must handle nil world cleanly.
	vx, vy, vz := s.itemWaterFlowPush(nil, world.Box{MinX: 0, MinY: 0, MinZ: 0, MaxX: 1, MaxY: 1, MaxZ: 1}, 0, 0)
	if vx != 0 || vy != 0 || vz != 0 {
		t.Fatalf("expected zero push for nil world, got %v,%v,%v", vx, vy, vz)
	}
}

func TestR20MobNilAndNaNGuards(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.testWorld()
	t.Cleanup(func() { _ = w.Close() })

	// ArmorStand damage must reject NaN/Inf without poisoning health.
	stand := &mob{Kind: mobArmorStand, Health: 10}
	var packets [][]byte
	s.armorStandCauseDamageLocked(stand, float32(math.NaN()), &packets)
	s.armorStandCauseDamageLocked(stand, float32(math.Inf(1)), &packets)
	if stand.Health != 10 {
		t.Fatalf("armor stand health corrupted by NaN/Inf damage: %v", stand.Health)
	}

	// Mob movement / targeting / door helpers must handle nil and NaN/Inf inputs cleanly.
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	if _, _, _, ok := s.mobDoorAt(nil, 0, 0, 64); ok {
		t.Fatal("mobDoorAt on nil world should return false")
	}
	if _, _, _, ok := s.mobDoorAt(w, 0, 0, math.NaN()); ok {
		t.Fatal("mobDoorAt with NaN Y should return false")
	}
	if _, ok := s.mobGroundY(nil, m, 0, 0, 64); ok {
		t.Fatal("mobGroundY on nil world should return false")
	}
	if _, ok := s.mobGroundY(w, m, 0, 0, math.NaN()); ok {
		t.Fatal("mobGroundY with NaN fromY should return false")
	}
	if s.navigateMob(nil, m, 1, 64, 1, 0.2) {
		t.Fatal("navigateMob on nil world should return false")
	}
	if s.navigateMob(w, m, math.NaN(), 64, 1, 0.2) {
		t.Fatal("navigateMob with NaN target should return false")
	}
	if s.tryMoveMob(nil, m, 1, 1) {
		t.Fatal("tryMoveMob on nil world should return false")
	}
	if s.tryMoveMob(w, m, math.Inf(1), 1) {
		t.Fatal("tryMoveMob with Inf coord should return false")
	}
	if pkt := s.knockbackMob(nil, 0, 0, 1); pkt != nil {
		t.Fatal("knockbackMob on nil mob should return nil")
	}
	if pkt := s.knockbackMob(m, math.NaN(), 0, 1); pkt != nil {
		t.Fatal("knockbackMob with NaN origin should return nil")
	}
	if playerLooksAtMob(nil, m) {
		t.Fatal("playerLooksAtMob on nil player should return false")
	}
	s.handleAttack(nil, 1)
	if err := s.sendExistingEntities(nil); err != nil {
		t.Fatalf("sendExistingEntities on nil player returned error: %v", err)
	}
}
