//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR13TestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	return instance
}

func newR13TestPlayer(instance *Server, name string, mode uint8) *session {
	p := &session{
		server: instance,
		name:   name,
		writer: io.Discard,
	}
	p.gameMode.Store(uint32(mode))
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 4, y: 100, z: 4})
	return p
}

func TestSecurityR13BambooCactusBoundsAndNil(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	if got := bambooColumnHeight(nil, 0, 64, 0); got != 0 {
		t.Fatalf("bambooColumnHeight(nil) = %d, want 0", got)
	}
	if got := bambooColumnHeight(w, 0, world.WorldMinY-1, 0); got != 0 {
		t.Fatalf("bambooColumnHeight(OOB) = %d, want 0", got)
	}
	bambooBase := registry.BlockStateIDs[bambooBlockName]
	if nilSrv.bambooRandomTick(w, world.DimensionOverworld, 0, 64, 0, bambooBase) {
		t.Fatal("nil server bambooRandomTick should return false")
	}
	if instance.bambooRandomTick(nil, world.DimensionOverworld, 0, 64, 0, bambooBase) {
		t.Fatal("nil world bambooRandomTick should return false")
	}
	if instance.bambooRandomTick(w, world.DimensionOverworld, 0, world.WorldMinY+world.WorldHeight-1, 0, bambooBase+6) {
		t.Fatal("bambooRandomTick should not grow above max world Y")
	}

	if got := cactusColumnHeight(nil, 0, 64, 0); got != 0 {
		t.Fatalf("cactusColumnHeight(nil) = %d, want 0", got)
	}
	if got := cactusColumnHeight(w, 0, world.WorldMinY+world.WorldHeight, 0); got != 0 {
		t.Fatalf("cactusColumnHeight(OOB) = %d, want 0", got)
	}
	cactusBase := registry.BlockStateIDs[cactusBlockName]
	if nilSrv.cactusRandomTick(w, world.DimensionOverworld, 0, 64, 0, cactusBase) {
		t.Fatal("nil server cactusRandomTick should return false")
	}
	if instance.cactusRandomTick(nil, world.DimensionOverworld, 0, 64, 0, cactusBase) {
		t.Fatal("nil world cactusRandomTick should return false")
	}
	if instance.cactusRandomTick(w, world.DimensionOverworld, 0, world.WorldMinY+world.WorldHeight-1, 0, cactusBase+15) {
		t.Fatal("cactusRandomTick should not grow above max world Y")
	}
}

func TestSecurityR13ChorusBFSCapAndBounds(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	plant, ok := registry.BlockStateWithProps(chorusPlantName, map[string]string{
		"up": "false", "down": "false", "north": "false", "east": "false", "south": "false", "west": "false",
	})
	if !ok {
		t.Fatal("chorus plant state missing")
	}
	// Nil and Y-bounds guards should not panic.
	nilSrv.removeChorusConnected(w, world.DimensionOverworld, 0, 90, 0)
	instance.removeChorusConnected(nil, world.DimensionOverworld, 0, 90, 0)
	instance.removeChorusConnected(w, world.DimensionOverworld, 0, world.WorldMinY-5, 0)
	instance.growChorusFlower(w, world.DimensionOverworld, [3]int{0, 90, 0}, -1)
	instance.growChorusFlower(w, world.DimensionOverworld, [3]int{0, 90, 0}, 6)
	instance.growChorusFlower(w, world.DimensionOverworld, [3]int{0, world.WorldMinY + world.WorldHeight, 0}, 0)

	// Build an 18x18 connected sheet (324 > maxChorusConnectedBreak=256).
	baseX, baseY, baseZ := 0, 90, 0
	for dx := 0; dx < 18; dx++ {
		for dz := 0; dz < 18; dz++ {
			w.SetBlock(baseX+dx, baseY, baseZ+dz, plant)
		}
	}
	w.SetBlock(baseX, baseY, baseZ, world.AirBlock)
	instance.removeChorusConnected(w, world.DimensionOverworld, baseX, baseY, baseZ)

	removed := 0
	remaining := 0
	for dx := 0; dx < 18; dx++ {
		for dz := 0; dz < 18; dz++ {
			if w.BlockAt(baseX+dx, baseY, baseZ+dz) == world.AirBlock {
				removed++
			} else {
				remaining++
			}
		}
	}
	if removed > maxChorusConnectedBreak {
		t.Fatalf("removed %d chorus blocks, exceeds cap %d", removed, maxChorusConnectedBreak)
	}
	if remaining == 0 {
		t.Fatal("expected BFS cap to leave some chorus blocks intact")
	}
}

func TestSecurityR13CopperDeadSpectatorAndBounds(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	x, y, z := 3, 100, 3
	state := registry.BlockStateIDs["minecraft:copper_block"]
	w.SetBlock(x, y, z, state)
	honey, _ := item.FromName("minecraft:honeycomb", 2)

	// Nil guards.
	if nilSrv.tryUseCopper(newR13TestPlayer(instance, "P", uint8(config.GameModeSurvival)), w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("nil server tryUseCopper should return false")
	}
	if instance.tryUseCopper(nil, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("nil player tryUseCopper should return false")
	}
	if instance.tryUseCopper(newR13TestPlayer(instance, "P", uint8(config.GameModeSurvival)), nil, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("nil world tryUseCopper should return false")
	}

	// Spectator blocked.
	spec := newR13TestPlayer(instance, "Spec", uint8(config.GameModeSpectator))
	spec.inventory.Set(spec.selectedHotbarSlot(), honey)
	if instance.tryUseCopper(spec, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("spectator should not wax copper")
	}

	// Dead player blocked.
	dead := newR13TestPlayer(instance, "Dead", uint8(config.GameModeSurvival))
	dead.dead.Store(true)
	dead.inventory.Set(dead.selectedHotbarSlot(), honey)
	if instance.tryUseCopper(dead, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("dead player should not wax copper")
	}

	// Out-of-bounds Y blocked.
	alive := newR13TestPlayer(instance, "Alive", uint8(config.GameModeSurvival))
	alive.inventory.Set(alive.selectedHotbarSlot(), honey)
	if instance.tryUseCopper(alive, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: world.WorldMinY - 1, Z: z}, state) {
		t.Fatal("out-of-bounds Y should not wax copper")
	}

	// Valid wax consumes exactly 1 honeycomb atomically.
	if !instance.tryUseCopper(alive, w, world.DimensionOverworld, protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("valid survival wax should succeed")
	}
	if got := alive.inventory.Get(alive.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("honeycomb count = %d, want 1", got)
	}
}

func TestSecurityR13CopperOxidationAndCoralBounds(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	nilSrv.registerCopperAt(world.DimensionOverworld, 0, 64, 0)
	nilSrv.unregisterCopperAt(world.DimensionOverworld, 0, 64, 0)
	nilSrv.tickCopperAt(containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	instance.registerCopperAt(world.DimensionOverworld, 0, world.WorldMinY-1, 0)
	if instance.applyCopperOxidation(nil, containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}, "minecraft:exposed_copper") {
		t.Fatal("applyCopperOxidation(nil) should return false")
	}
	if _, ok := instance.copperOxidationTarget(w, containerKey{dim: world.DimensionOverworld, x: 0, y: world.WorldMinY - 1, z: 0}, "minecraft:copper_block"); ok {
		t.Fatal("copperOxidationTarget(OOB) should return false")
	}

	nilSrv.scheduleCoralDeathIfNeeded(world.DimensionOverworld, w, 0, 64, 0, 0)
	nilSrv.tickCoral(w, world.DimensionOverworld, 0, 64, 0, 0)
	if got := nilSrv.snapshotCoralDeathTicks(); got != nil {
		t.Fatalf("nil snapshotCoralDeathTicks = %v, want nil", got)
	}
	instance.restoreCoralDeathTicks([]coralDeathTickRecord{
		{Dimension: world.DimensionOverworld.Name(), X: 0, Y: world.WorldMinY - 10, Z: 0, Remaining: 10},
	})
	if coralHasWater(nil, 0, 64, 0, 0) {
		t.Fatal("coralHasWater(nil) should return false")
	}
}

func TestSecurityR13DriedGhastCapOverflowAndBounds(t *testing.T) {
	instance := newR13TestServer(t)
	var nilSrv *Server

	nilSrv.registerDriedGhast(world.DimensionOverworld, [3]int{0, 64, 0})
	nilSrv.unregisterDriedGhast(world.DimensionOverworld, [3]int{0, 64, 0})
	nilSrv.tickDriedGhasts(10)
	if got := nilSrv.driedGhastCount(); got != 0 {
		t.Fatalf("nil driedGhastCount = %d, want 0", got)
	}

	// Out-of-bounds Y ignored.
	instance.registerDriedGhast(world.DimensionOverworld, [3]int{0, world.WorldMinY - 1, 0})
	if got := instance.driedGhastCount(); got != 0 {
		t.Fatalf("OOB driedGhast should not be registered, got %d", got)
	}

	// Overflow clamping and negative tick clamping.
	pos := [3]int{2, 64, 2}
	instance.setDriedGhastProgress(world.DimensionOverworld, pos, -50)
	if got := instance.driedGhastProgressOf(world.DimensionOverworld, pos, 0); got != 0 {
		t.Fatalf("negative progress should clamp to 0, got %d", got)
	}
	instance.setDriedGhastProgress(world.DimensionOverworld, pos, math.MaxInt32-5)
	if got := instance.driedGhastProgressOf(world.DimensionOverworld, pos, 100); got != math.MaxInt32 {
		t.Fatalf("overflow progress = %d, want MaxInt32", got)
	}

	// Tracking cap enforced.
	for i := 0; i < maxTrackedDriedGhasts+50; i++ {
		instance.registerDriedGhast(world.DimensionOverworld, [3]int{i, 64, 0})
	}
	if got := instance.driedGhastCount(); got > maxTrackedDriedGhasts {
		t.Fatalf("driedGhastCount = %d, exceeds cap %d", got, maxTrackedDriedGhasts)
	}
}

func TestSecurityR13FlowerPotGuardsAndStaleState(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	x, y, z := 4, 100, 4
	pot := registry.BlockStateIDs["minecraft:flower_pot"]
	potted := registry.BlockStateIDs["minecraft:potted_dandelion"]
	w.SetBlock(x, y, z, pot)

	dandelion, _ := item.FromName("minecraft:dandelion", 2)
	if nilSrv.tryUseFlowerPot(newR13TestPlayer(instance, "P", uint8(config.GameModeSurvival)), w, protocol.UseItemOn{X: x, Y: y, Z: z}, pot) {
		t.Fatal("nil server tryUseFlowerPot should return false")
	}

	spec := newR13TestPlayer(instance, "Spec", uint8(config.GameModeSpectator))
	spec.inventory.Set(spec.selectedHotbarSlot(), dandelion)
	if instance.tryUseFlowerPot(spec, w, protocol.UseItemOn{X: x, Y: y, Z: z}, pot) {
		t.Fatal("spectator should not use flower pot")
	}

	dead := newR13TestPlayer(instance, "Dead", uint8(config.GameModeSurvival))
	dead.dead.Store(true)
	dead.inventory.Set(dead.selectedHotbarSlot(), dandelion)
	if instance.tryUseFlowerPot(dead, w, protocol.UseItemOn{X: x, Y: y, Z: z}, pot) {
		t.Fatal("dead player should not use flower pot")
	}

	// Out-of-bounds Y rejected.
	alive := newR13TestPlayer(instance, "Alive", uint8(config.GameModeSurvival))
	alive.inventory.Set(alive.selectedHotbarSlot(), dandelion)
	if instance.tryUseFlowerPot(alive, w, protocol.UseItemOn{X: x, Y: world.WorldMinY - 1, Z: z}, pot) {
		t.Fatal("OOB Y should not use flower pot")
	}

	// Stale potted state rejected (prevents double-extract flower duplication).
	alive.inventory.Set(alive.selectedHotbarSlot(), item.Empty())
	if instance.tryUseFlowerPot(alive, w, protocol.UseItemOn{X: x, Y: y, Z: z}, potted) {
		t.Fatal("stale potted state should not extract a flower from an empty pot")
	}
}

func TestSecurityR13FXResidualsF45Validation(t *testing.T) {
	instance := newR13TestServer(t)
	var nilSrv *Server

	// Nil server calls must not panic.
	nilSrv.broadcastSoundF45(world.DimensionOverworld, 0, 64, 0, "minecraft:block.stone.place", protocol.SoundCategoryBlock, 1, 1)
	nilSrv.broadcastParticleF45(world.DimensionOverworld, 0, 64, 0, 0, 0, 0, 0, 1, "minecraft:splash")
	nilSrv.playFurnaceAmbientSoundF45(nil)
	nilSrv.playEnchantingGlyphParticlesF45(nil)
	nilSrv.playCampfireCrackleSoundF45(nil)
	nilSrv.playCampfireSmokeParticlesF45(nil)
	nilSrv.playPortalAmbientSoundF45(world.DimensionOverworld, math.NaN(), 64, 0)

	// Non-finite coords and bad params must be rejected without panic.
	instance.broadcastSoundF45(world.DimensionOverworld, math.NaN(), 64, 0, "minecraft:block.stone.place", protocol.SoundCategoryBlock, 1, 1)
	instance.broadcastSoundF45(world.DimensionOverworld, 0, math.Inf(1), 0, "minecraft:block.stone.place", protocol.SoundCategoryBlock, 1, 1)
	instance.broadcastSoundF45(world.DimensionOverworld, 0, 64, 0, "minecraft:block.stone.place", protocol.SoundCategoryBlock, float32(math.NaN()), 1)
	instance.broadcastSoundF45(world.DimensionOverworld, 0, 64, 0, "minecraft:block.stone.place", protocol.SoundCategoryBlock, 999, 999)
	instance.broadcastParticleF45(world.DimensionOverworld, 0, 64, 0, 0, 0, 0, 0, -1, "minecraft:splash")
	instance.broadcastParticleF45(world.DimensionOverworld, 0, 64, 0, 0, 0, 0, 0, 999999, "minecraft:splash")
	instance.broadcastParticleF45(world.DimensionOverworld, 0, 64, 0, float32(math.Inf(1)), 0, 0, 0, 1, "minecraft:splash")

	if _, ok := fishingWaterEntryParticleF45(world.DimensionOverworld, math.NaN(), 64, 0); ok {
		t.Fatal("fishingWaterEntryParticleF45 should reject NaN")
	}
	if _, ok := snowballHitParticleF45(world.DimensionOverworld, 0, math.Inf(-1), 0); ok {
		t.Fatal("snowballHitParticleF45 should reject Inf")
	}
	if pkt := endermanTeleportParticlePacketF45(math.NaN(), 64, 0); pkt != nil {
		t.Fatal("endermanTeleportParticlePacketF45 should reject NaN")
	}
}

func TestSecurityR13MossGuardsAndBounds(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	if nilSrv.applyMossBoneMeal(w, world.DimensionOverworld, [3]int{0, 64, 0}) {
		t.Fatal("nil server applyMossBoneMeal should return false")
	}
	if instance.applyMossBoneMeal(nil, world.DimensionOverworld, [3]int{0, 64, 0}) {
		t.Fatal("nil world applyMossBoneMeal should return false")
	}
	if _, ok := mossPatchSurfaceY(nil, 0, 64, 0); ok {
		t.Fatal("mossPatchSurfaceY(nil) should return false")
	}
	if nilSrv.placeMossVegetation(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0, false) {
		t.Fatal("nil server placeMossVegetation should return false")
	}
}

func TestSecurityR13SilverfishWakeCapAndGuards(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	infested := registry.BlockStateIDs["minecraft:infested_stone"]
	// Non-finite coords and nil guards.
	badMob := &mob{Kind: mobSilverfish, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	if instance.silverfishCanHide(w, badMob) {
		t.Fatal("silverfishCanHide should return false for NaN coords")
	}
	if nilSrv.silverfishCanHide(w, badMob) {
		t.Fatal("nil server silverfishCanHide should return false")
	}
	var wakes []pendingSilverfishWake
	instance.silverfishWakeScan(badMob, w, &wakes)
	if len(wakes) != 0 {
		t.Fatalf("expected 0 wakes for NaN coords, got %d", len(wakes))
	}
	nilSrv.spawnSilverfishFromInfested(world.DimensionOverworld, infested, 0, 64, 0)
	nilSrv.applySilverfishWake(pendingSilverfishWake{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})

	// Place a dense cube of infested stone and ensure a single scan never exceeds cap.
	bx, by, bz := 8, 90, 8
	for dx := -3; dx <= 3; dx++ {
		for dy := -2; dy <= 2; dy++ {
			for dz := -3; dz <= 3; dz++ {
				w.SetBlock(bx+dx, by+dy, bz+dz, infested)
			}
		}
	}
	sf := &mob{Kind: mobSilverfish, Dim: world.DimensionOverworld, X: float64(bx) + 0.5, Y: float64(by), Z: float64(bz) + 0.5}
	for trial := 0; trial < 32; trial++ {
		wakes = wakes[:0]
		instance.silverfishWakeScan(sf, w, &wakes)
		if len(wakes) > maxSilverfishWakePerScan {
			t.Fatalf("silverfishWakeScan returned %d wakes, exceeds cap %d", len(wakes), maxSilverfishWakePerScan)
		}
	}
}

func TestSecurityR13SpecialSupportGuardsAndBounds(t *testing.T) {
	instance := newR13TestServer(t)
	w := instance.testWorld()
	var nilSrv *Server

	nilSrv.updateSpecialSupportAround(world.DimensionOverworld, 0, 64, 0)
	instance.updateSpecialSupportAround(world.DimensionOverworld, 0, world.WorldMinY-1, 0)
	if caveVinesCanSurvive(nil, 0, 64, 0) {
		t.Fatal("caveVinesCanSurvive(nil) should return false")
	}
	if caveVinesCanSurvive(w, 0, world.WorldMinY+world.WorldHeight-1, 0) {
		t.Fatal("caveVinesCanSurvive at max Y should return false")
	}
	if bigDripleafCanSurvive(nil, 0, 64, 0, bigDripleafBlockName) {
		t.Fatal("bigDripleafCanSurvive(nil) should return false")
	}
	if bigDripleafCanSurvive(w, 0, world.WorldMinY, 0, bigDripleafBlockName) {
		t.Fatal("bigDripleafCanSurvive at min Y should return false")
	}
	if nilSrv.removeUnsupportedBlock(w, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatal("nil server removeUnsupportedBlock should return false")
	}
	nilSrv.updateCaveVinesBelow(w, world.DimensionOverworld, 0, 64, 0)
	nilSrv.updateBigDripleafChain(w, world.DimensionOverworld, 0, 64, 0)
}
