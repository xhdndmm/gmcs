//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestP2FishingBobberDriftsWithWaterCurrent(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BobberFlow")
	w := instance.testWorld()
	x, y, z := fluidBase(t, instance)
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, mustFluidState(t, waterBlockName, 2))
	player := findSession(t, instance, "P2BobberFlow")
	rod, _ := item.FromName("minecraft:fishing_rod", 1)
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	bobber := &arrowEntity{
		ID: 901, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.3, Y: float64(y) + 0.15, Z: float64(z) + 0.5,
		Fishing: true, FishingInWater: true, NoDrop: true,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	instance.entityMu.Lock()
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	instance.entityMu.Unlock()
	if bobber.X <= float64(x)+0.3 {
		t.Fatalf("bobber did not drift with water current: x=%v", bobber.X)
	}
	if len(moves) == 0 {
		t.Fatal("floating bobber drift did not emit network movement")
	}
}

func TestP2FishingBobberRisesInBubbleColumn(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BobberBubble")
	w := instance.testWorld()
	x, y, z := fishingTestPool(t, instance)
	bubble := registry.BlockStateIDs["minecraft:bubble_column"]
	w.SetBlock(x, y, z, bubble)
	player := findSession(t, instance, "P2BobberBubble")
	rod, _ := item.FromName("minecraft:fishing_rod", 1)
	player.inventory.Set(player.selectedHotbarSlot(), rod)
	bobber := &arrowEntity{
		ID: 902, Dim: world.DimensionOverworld, OwnerID: player.entityID,
		X: float64(x) + 0.5, Y: float64(y) + 0.4, Z: float64(z) + 0.5,
		Fishing: true, FishingInWater: true, NoDrop: true,
	}
	var moves []arrowMove
	var removals []arrowRemoval
	var sounds []fishingSound
	var particles []fishingParticle
	instance.entityMu.Lock()
	instance.tickFishingBobberLocked(bobber, []*session{player}, &moves, &removals, &sounds, &particles)
	instance.entityMu.Unlock()
	if bobber.Y <= float64(y)+0.4 {
		t.Fatalf("bobber did not rise in bubble column: y=%v", bobber.Y)
	}
}

func TestP2BoatDriftsWithWaterCurrent(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BoatFlow")
	w := instance.testWorld()
	x, y, z := fluidBase(t, instance)
	for dx := -2; dx <= 3; dx++ {
		w.SetBlock(x+dx, y-1, z, world.StoneBlock)
		w.SetBlock(x+dx, y, z, world.AirBlock)
	}
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, mustFluidState(t, waterBlockName, 2))
	v := &vehicle{
		ID: 903, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y) + 0.1, Z: float64(z) + 0.5,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.tickVehicles(instance.playerSnapshot())
	if v.X <= float64(x)+0.5 {
		t.Fatalf("boat did not drift with water current: x=%v", v.X)
	}
}

func TestP2ExplosionDestroysVehicleAndDismountsPassenger(t *testing.T) {
	instance := newFluidLevelServer(t, "P2BoatExplode")
	w := instance.testWorld()
	player := findSession(t, instance, "P2BoatExplode")
	x, y, z := fluidBase(t, instance)
	w.SetBlock(x, y, z, world.AirBlock)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	v := &vehicle{
		ID: 904, UUID: newEntityUUID(), Kind: vehicleBoat,
		ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5,
		Passenger: player,
	}
	player.mountedVehicle.Store(v.ID)
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	instance.explode(world.DimensionOverworld, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 2, 1, "TNT", false)
	instance.entityMu.Lock()
	_, still := instance.vehicles[v.ID]
	instance.entityMu.Unlock()
	if still {
		t.Fatal("boat survived center explosion")
	}
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("passenger still mounted after exploding boat: %d", player.mountedVehicle.Load())
	}
	foundDrop := false
	instance.entityMu.Lock()
	for _, drop := range instance.items {
		if name, ok := registry.ItemName(drop.Stack.ItemID); ok && name == "minecraft:oak_boat" {
			foundDrop = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !foundDrop {
		t.Fatal("exploded boat did not drop item")
	}
}

func TestP2FireworkExplosionEffectsAndDamage(t *testing.T) {
	if got := fireworkEffectExplosionCount([]item.FireworkExplosion{{Shape: 0}}); got != 0 {
		t.Fatalf("empty explosion effects = %d, want 0", got)
	}
	effects := fireworkEffectExplosionCount([]item.FireworkExplosion{
		{Shape: 0, Colors: []int32{0xff0000}},
		{Shape: 1, Trail: true},
		{Shape: 2},
	})
	if effects != 2 {
		t.Fatalf("effect explosions = %d, want 2", effects)
	}
	instance, player := joinP1Server(t, "P2Firework")
	const fx, fy, fz = 8.5, 65.0, 8.5
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, fx+4.5, fy, fz)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: fx, y: fy, z: fz, ownerID: player.entityID, explosions: 1,
	}, []*session{player})
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	if math.Abs(float64(health)-19.5) > 1e-4 {
		t.Fatalf("near-edge firework damage health=%v, want 19.5", health)
	}
}

// TestP2FireworkParametersAndRadiusBoundary 验证颜色/淡出/尾迹/闪烁都计入
// 有效爆炸、半径边缘 5 格不造成伤害、0 个有效爆炸不造成伤害。
func TestP2FireworkParametersAndRadiusBoundary(t *testing.T) {
	effects := []item.FireworkExplosion{
		{Colors: []int32{1}}, {FadeColors: []int32{2}}, {Trail: true}, {Twinkle: true}, {},
	}
	if got := fireworkEffectExplosionCount(effects); got != 4 {
		t.Fatalf("effect explosion count = %d, want 4", got)
	}
	instance := newP1TestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 13.5, 65, 8.5)
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.entityMu.Lock()
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 1,
	}, nil)
	instance.entityMu.Lock()
	if zombie.Health != 20 {
		instance.entityMu.Unlock()
		t.Fatalf("firework at radius edge damaged zombie: health=%v", zombie.Health)
	}
	zombie.Health = 20
	instance.entityMu.Unlock()
	instance.damageFireworkBurst(fireworkBurst{
		dim: world.DimensionOverworld, x: 8.5, y: 65, z: 8.5, explosions: 0,
	}, nil)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if zombie.Health != 20 {
		t.Fatalf("zero firework explosions damaged zombie: health=%v", zombie.Health)
	}
}

func TestP2FireworkProjectileCarriesFullComponentAndJitteredLife(t *testing.T) {
	instance, player := joinP1Server(t, "P2FireworkItem")
	stack, _ := item.FromName("minecraft:firework_rocket", 1)
	stack = stack.WithFireworks(item.FireworkRocket{
		Flight: 1,
		Explosions: []item.FireworkExplosion{{
			Shape: 2, Colors: []int32{0x112233}, Trail: true,
		}},
	})
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stack)
	instance.useFireworkRocket(player, slot, stack)
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		if a.Firework {
			projectile = a
		}
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("firework projectile was not spawned")
	}
	if projectile.FireworkLife < 20 || projectile.FireworkLife > 30 {
		t.Fatalf("firework life = %d, want 20..30 for flight=1", projectile.FireworkLife)
	}
	rocket, ok := projectile.ItemStack.Fireworks()
	if !ok || len(rocket.Explosions) != 1 || rocket.Explosions[0].Shape != 2 || !rocket.Explosions[0].Trail {
		t.Fatalf("projectile stack lost fireworks component: %+v ok=%v", rocket, ok)
	}
}
