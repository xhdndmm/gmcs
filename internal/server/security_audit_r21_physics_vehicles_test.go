//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestR21VehicleNonFiniteAndNilGuards(t *testing.T) {
	srv := &Server{}
	if v := srv.spawnVehicleEntity(world.DimensionOverworld, "minecraft:oak_boat", vehicleBoat, math.NaN(), 64, 0, 0, nil); v != nil {
		t.Fatalf("expected nil vehicle for NaN x, got %+v", v)
	}
	if v := srv.spawnVehicleEntity(world.DimensionOverworld, "minecraft:oak_boat", vehicleBoat, 0, math.Inf(1), 0, 0, nil); v != nil {
		t.Fatalf("expected nil vehicle for Inf y, got %+v", v)
	}
	if v := srv.spawnVehicleEntity(world.DimensionOverworld, "minecraft:oak_boat", vehicleBoat, 0, 64, 0, float32(math.NaN()), nil); v != nil {
		t.Fatalf("expected nil vehicle for NaN yaw, got %+v", v)
	}
	if srv.tryPlaceVehicleItem(nil, nil, world.DimensionOverworld, "minecraft:oak_boat", protocol.UseItemOn{}) {
		t.Fatal("expected tryPlaceVehicleItem to fail on nil player/world")
	}
	srv.damageVehiclesInExplosion(world.DimensionOverworld, math.NaN(), 64, 0, 4, 1)
	srv.damageVehiclesInExplosion(world.DimensionOverworld, 0, 64, 0, float32(math.NaN()), 1)
	srv.handleMoveVehicle(nil, protocol.MoveVehicle{})
	srv.handleStartRidingJump(nil, 0, 100)
}

func TestR21ArrowProjectileGuardsAndCaps(t *testing.T) {
	srv := &Server{arrowsEnabled: true, arrows: make(map[int32]*arrowEntity)}
	if a := srv.spawnProjectile(world.DimensionOverworld, math.NaN(), 64, 0, 0, 0, 1, 2, 1, 0, false, 0, 0, 0, ""); a != nil {
		t.Fatalf("expected nil arrow for NaN position, got %+v", a)
	}
	if a := srv.spawnProjectile(world.DimensionOverworld, 0, 64, 0, math.Inf(1), 0, 1, 2, 1, 0, false, 0, 0, 0, ""); a != nil {
		t.Fatalf("expected nil arrow for Inf velocity, got %+v", a)
	}
	if a := srv.spawnProjectile(world.DimensionOverworld, 0, 64, 0, 0, 0, 1, float32(math.NaN()), 1, 0, false, 0, 0, 0, ""); a != nil {
		t.Fatalf("expected nil arrow for NaN damage, got %+v", a)
	}

	// Fill up to maxArrows and verify additional spawns are rejected.
	for i := 0; i < maxArrows; i++ {
		srv.arrows[int32(i+1)] = &arrowEntity{ID: int32(i + 1), Dim: world.DimensionOverworld}
	}
	if a := srv.spawnProjectile(world.DimensionOverworld, 0, 64, 0, 0, 0, 1, 2, 1, 0, false, 0, 0, 0, ""); a != nil {
		t.Fatalf("expected spawnProjectile to reject above maxArrows=%d", maxArrows)
	}

	srv.fireArrow(pendingArrow{dim: world.DimensionOverworld, x: math.NaN(), targetX: 1})
	srv.damageFireworkBurst(fireworkBurst{dim: world.DimensionOverworld, x: math.NaN(), explosions: 1}, nil)
	srv.applyArrowPlayerHit(arrowHit{player: nil, damage: 2})
	srv.applyArrowPlayerHit(arrowHit{player: &session{}, damage: float32(math.NaN())})
	srv.explode(world.DimensionOverworld, math.NaN(), 64, 0, 4, 1, "TNT", false)
	srv.explode(world.DimensionOverworld, 0, 64, 0, float32(math.Inf(1)), 1, "TNT", false)
	srv.damageMobsInExplosion(world.DimensionOverworld, math.NaN(), 64, 0, 4, 1, false)
	srv.knockbackItemsInExplosion(world.DimensionOverworld, 0, math.NaN(), 0, 4)

	// Nil entries in s.arrows and players slice must not panic tickArrows.
	srv.arrows[9999] = nil
	srv.tickArrows([]*session{nil})
	if _, exists := srv.arrows[9999]; exists {
		t.Fatal("expected nil arrow entry to be cleaned up")
	}
}

func TestR21PlayerPhysicsNonFiniteAndNilGuards(t *testing.T) {
	if got := stalagmiteFallDamage(math.NaN()); got != 0 {
		t.Fatalf("stalagmiteFallDamage(NaN) = %v, want 0", got)
	}
	if got := stalagmiteFallDamage(math.Inf(1)); got != 0 {
		t.Fatalf("stalagmiteFallDamage(+Inf) = %v, want 0", got)
	}
	if _, _, ok := stalagmiteTipBelow(nil, 0, 64, 0); ok {
		t.Fatal("expected false from stalagmiteTipBelow with nil world")
	}
	boosted := elytraFireworkBoost(elytraVelocity{x: math.NaN(), y: 1, z: 0}, elytraVelocity{x: 1, y: math.Inf(1), z: 0})
	if math.IsNaN(boosted.x) || math.IsInf(boosted.y, 0) {
		t.Fatalf("elytraFireworkBoost propagated non-finite value: %+v", boosted)
	}
	srv := &Server{}
	srv.applyElytraWallCrash(nil, 1.0)
	srv.applyElytraWallCrash(&session{}, math.NaN())
	srv.tickPlayerGravity([]*session{nil})
	srv.tickPlayerBubbleColumn(nil, nil, 0, 64, 0, 0, 0, true)
	srv.tickElytraGlide(nil, nil, 0, 64, 0, 0, 0)
	if frozen := srv.freezeFrostWalkerWater(nil, nil, 0, 64, 0, true); frozen != 0 {
		t.Fatalf("expected 0 frozen blocks for nil args, got %d", frozen)
	}
	for i := 0; i < serverFrostedIceMaxEntries+10; i++ {
		srv.trackServerFrostedIce(containerKey{dim: world.DimensionOverworld, x: i, y: 64, z: 0}, 20)
	}
	srv.frostedIceMu.Lock()
	count := len(srv.frostedIceTicks)
	srv.frostedIceMu.Unlock()
	if count != serverFrostedIceMaxEntries {
		t.Fatalf("frostedIceTicks len = %d, want cap %d", count, serverFrostedIceMaxEntries)
	}
}

func TestR21PotionCapsAndOverflowGuards(t *testing.T) {
	srv := &Server{
		arrowsEnabled:      true,
		splashPotionTypeID: 1,
		arrows:             make(map[int32]*arrowEntity),
	}
	for i := 0; i < maxArrows; i++ {
		srv.arrows[int32(i+1)] = &arrowEntity{ID: int32(i + 1), Dim: world.DimensionOverworld}
	}
	if srv.spawnPotionProjectile(world.DimensionOverworld, 0, 64, 0, 0, 0, 0.5, 1, 1, 1, false) {
		t.Fatal("expected spawnPotionProjectile to respect maxArrows cap")
	}
	srv.addPotionCloud(potionShatter{dim: world.DimensionOverworld, x: 0, y: 64, z: 0, potionID: 0})
	srv.entityMu.Lock()
	clouds := len(srv.potionClouds)
	srv.entityMu.Unlock()
	if clouds != 0 {
		t.Fatalf("expected invalid potionID=0 cloud to be rejected, got %d clouds", clouds)
	}
	// Huge finite radius would overflow radius*radius to +Inf.
	srv.applyPotionCloudAoe(world.DimensionOverworld, 0, 64, 0, 1, 1e200, nil)
	srv.applyPotionAoeScaled(world.DimensionOverworld, 0, 64, 0, 1, 1e200, nil)
}
