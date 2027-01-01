//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR6XPOrbValidation(t *testing.T) {
	s := &Server{}
	if got := s.spawnXPOrb(world.DimensionOverworld, math.NaN(), 64, 0, 5); got != nil {
		t.Fatalf("expected nil orb for NaN coordinate, got %+v", got)
	}
	if got := s.spawnXPOrb(world.DimensionOverworld, 0, math.Inf(1), 0, 5); got != nil {
		t.Fatalf("expected nil orb for Inf coordinate, got %+v", got)
	}
	if got := s.spawnXPOrb(world.DimensionOverworld, 0, 64, 0, 0); got != nil {
		t.Fatalf("expected nil orb for zero XP value, got %+v", got)
	}
	if got := s.spawnXPOrb(world.DimensionOverworld, 0, 64, 0, -10); got != nil {
		t.Fatalf("expected nil orb for negative XP value, got %+v", got)
	}
	if s.mergeXPOrbIntoExisting(world.DimensionOverworld, math.NaN(), 64, 0, 5) {
		t.Fatal("expected mergeXPOrbIntoExisting to reject NaN coordinate")
	}
	if s.mergeXPOrbIntoExisting(world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatal("expected mergeXPOrbIntoExisting to reject non-positive XP value")
	}
}

func TestSecurityR6FallingBlockNonFinite(t *testing.T) {
	if got := fallingBlockHurtDamage(math.NaN(), 2, 40); got != 0 {
		t.Fatalf("expected 0 damage for NaN fallDistance, got %v", got)
	}
	if got := fallingBlockHurtDamage(math.Inf(1), 2, 40); got != 0 {
		t.Fatalf("expected 0 damage for Inf fallDistance, got %v", got)
	}
	if got := fallingBlockHurtDamage(5, math.NaN(), 40); got != 0 {
		t.Fatalf("expected 0 damage for NaN perBlock, got %v", got)
	}
	if got := fallingBlockHurtDamage(5, -1, 40); got != 0 {
		t.Fatalf("expected 0 damage for negative perBlock, got %v", got)
	}
	if got := anvilFallDegradeChance(math.NaN()); got != 0 {
		t.Fatalf("expected 0 degrade chance for NaN fallDistance, got %v", got)
	}
	if got := anvilFallDegradeChance(math.Inf(-1)); got != 0 {
		t.Fatalf("expected 0 degrade chance for -Inf fallDistance, got %v", got)
	}
}

func TestSecurityR6DragonWingKnockbackNonFinite(t *testing.T) {
	body := dragonPartBox{MinX: -1, MaxX: 1, MinZ: -1, MaxZ: 1}
	vx, vy, vz := dragonWingKnockback(math.NaN(), 0, body)
	if vx != 0 || vy != 0 || vz != 0 {
		t.Fatalf("expected zero knockback for NaN input, got (%v,%v,%v)", vx, vy, vz)
	}
	infBody := dragonPartBox{MinX: math.Inf(-1), MaxX: math.Inf(1), MinZ: -1, MaxZ: 1}
	vx, vy, vz = dragonWingKnockback(1, 1, infBody)
	if vx != 0 || vy != 0 || vz != 0 {
		t.Fatalf("expected zero knockback for Inf body box, got (%v,%v,%v)", vx, vy, vz)
	}
}

func TestSecurityR6SignPlacementBoundsAndNaN(t *testing.T) {
	if _, _, ok := signPlacement("minecraft:oak_sign", float32(math.NaN()), protocol.UseItemOn{}); ok {
		t.Fatal("expected signPlacement to reject NaN yaw")
	}
	if _, _, ok := signPlacement("minecraft:oak_sign", 0, protocol.UseItemOn{Direction: 99}); ok {
		t.Fatal("expected signPlacement to reject out-of-range Direction without panicking")
	}
}

func TestSecurityR6VillagerGossipAddOverflow(t *testing.T) {
	var g gossipContainer
	g.add("target-1", gossipMajorPositive, math.MaxInt)
	entry := g.entries["target-1"]
	if entry == nil {
		t.Fatal("expected gossip entry to exist")
	}
	if entry.values[gossipMajorPositive] != gossipTypes[gossipMajorPositive].max {
		t.Fatalf("expected clamped max %d, got %d", gossipTypes[gossipMajorPositive].max, entry.values[gossipMajorPositive])
	}
	g.add("target-1", gossipMajorPositive, math.MaxInt)
	if entry.values[gossipMajorPositive] != gossipTypes[gossipMajorPositive].max {
		t.Fatalf("expected second MaxInt add to stay clamped at %d, got %d", gossipTypes[gossipMajorPositive].max, entry.values[gossipMajorPositive])
	}
	g.add("target-1", gossipMajorPositive, math.MinInt)
	if _, exists := g.entries["target-1"]; exists {
		t.Fatalf("expected entry to be cleared and deleted after MinInt add, got %+v", g.entries["target-1"])
	}
}

func TestSecurityR6DamageMobFromNonFiniteAndNilEnv(t *testing.T) {
	s := &Server{}
	m := &mob{Health: 20}
	if s.damageMobFrom(nil, m, float32(math.NaN()), 0, nil) {
		t.Fatal("expected damageMobFrom to reject NaN damage")
	}
	if s.damageMobFrom(nil, m, float32(math.Inf(1)), 0, nil) {
		t.Fatal("expected damageMobFrom to reject Inf damage")
	}
	if s.damageMobFrom(nil, m, -5, 0, nil) {
		t.Fatal("expected damageMobFrom to reject negative damage")
	}
	if m.Health != 20 {
		t.Fatalf("expected mob health unchanged at 20, got %v", m.Health)
	}
}

func TestSecurityR6AllayCollectEmptyTarget(t *testing.T) {
	s := &Server{}
	m := &mob{Kind: mobAllay, AllayTargetID: 1}
	var pickups []pendingAllayPickup
	var equipment []pendingPacket
	s.allayCollect(m, nil, &pickups, &equipment)
	if len(pickups) != 0 {
		t.Fatalf("expected no pickups for nil target, got %d", len(pickups))
	}
	emptyItem := &itemEntity{ID: 1, Stack: item.Stack{Count: 0}}
	s.allayCollect(m, emptyItem, &pickups, &equipment)
	if len(pickups) != 0 {
		t.Fatalf("expected no pickups for zero-count stack, got %d", len(pickups))
	}
}

func TestSecurityR6EnvironmentInBoxBounds(t *testing.T) {
	w := &world.World{}
	if blocks := environmentInBox(nil, world.Box{}); blocks != (environmentBlocks{}) {
		t.Fatalf("expected empty blocks for nil world, got %+v", blocks)
	}
	if blocks := environmentInBox(w, world.Box{MinX: math.NaN(), MaxX: 1}); blocks != (environmentBlocks{}) {
		t.Fatalf("expected empty blocks for NaN box, got %+v", blocks)
	}
	if blocks := environmentInBox(w, world.Box{MinX: 0, MinY: 0, MinZ: 0, MaxX: 1000, MaxY: 1, MaxZ: 1}); blocks != (environmentBlocks{}) {
		t.Fatalf("expected empty blocks for oversized box, got %+v", blocks)
	}
}

func TestSecurityR6NilWorldAndEntityGuards(t *testing.T) {
	s := &Server{}
	if s.igniteLightningFire(nil, world.DimensionOverworld, 0, 64, 0) {
		t.Fatal("expected igniteLightningFire to return false for nil world")
	}
	s.powerLightningRod(nil, [3]int{0, 64, 0})
	s.spawnLightningBoltAt(world.DimensionOverworld, math.NaN(), 64, 0, 0)
	if pointedDripstoneCanSurvive(nil, 0, 64, 0, 0) {
		t.Fatal("expected pointedDripstoneCanSurvive to return false for nil world")
	}
	if s.tryStackSnowLayer(nil, nil, world.DimensionOverworld, protocol.UseItemOn{}, 0, "minecraft:snowball") {
		t.Fatal("expected tryStackSnowLayer to return false for nil player/world")
	}
	if s.placeBed(nil, nil, world.DimensionOverworld, 0, 64, 0, "minecraft:red_bed", 0) {
		t.Fatal("expected placeBed to return false for nil player/world")
	}
	s.removeBedPair(nil, world.DimensionOverworld, 0, 64, 0, 0)
	if _, ok := s.tickMobMagma(&world.World{}, nil); ok {
		t.Fatal("expected tickMobMagma to return false for nil mob")
	}
	if _, ok := s.tickMobFreeze(&world.World{}, nil); ok {
		t.Fatal("expected tickMobFreeze to return false for nil mob")
	}
	if _, ok := s.tickMobEnvironment(&world.World{}, nil); ok {
		t.Fatal("expected tickMobEnvironment to return false for nil mob")
	}
}
