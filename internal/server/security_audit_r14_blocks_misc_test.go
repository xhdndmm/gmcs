package server

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR14T3NilAndBoundsGuards(t *testing.T) {
	var nilSrv *Server
	var nilWorld *world.World
	var nilSession *session

	// commands_version.go
	nilSrv.handleVersionCommand(nilSession)
	(&Server{}).handleVersionCommand(nilSession)

	// concrete.go
	if concreteAdjacentWater(nilWorld, 0, 64, 0) {
		t.Fatalf("expected false for nil world in concreteAdjacentWater")
	}

	// copper_bulb.go
	nilSrv.refreshCopperBulb(nilWorld, [3]int{0, 64, 0}, 0)
	(&Server{}).refreshCopperBulb(nilWorld, [3]int{0, 64, 0}, 0)
	(&Server{}).refreshCopperBulb(&world.World{}, [3]int{0, world.WorldMinY - 10, 0}, 0)

	// difficulty.go
	if nilSrv.difficultyID() != 0 {
		t.Fatalf("expected 0 difficultyID for nil server")
	}
	if nilSrv.difficultyLocked() {
		t.Fatalf("expected false difficultyLocked for nil server")
	}
	if nilSrv.difficultyPacket() != nil {
		t.Fatalf("expected nil difficultyPacket for nil server")
	}
	if nilSrv.setDifficulty(config.DifficultyNormal, true) != nil {
		t.Fatalf("expected nil from setDifficulty on nil server")
	}
	if pkt, ok := nilSrv.trySetWorldDifficulty(config.DifficultyNormal); pkt != nil || ok {
		t.Fatalf("expected nil,false from trySetWorldDifficulty on nil server")
	}
	if nilSrv.setDifficultyLockFlag(true) != nil {
		t.Fatalf("expected nil from setDifficultyLockFlag on nil server")
	}
	if nilSrv.peaceful() {
		t.Fatalf("expected false peaceful on nil server")
	}

	srv := &Server{}
	if pkt := srv.setDifficulty(config.Difficulty(99), false); pkt != nil {
		t.Fatalf("expected out-of-range difficulty to be rejected in setDifficulty")
	}
	if pkt, ok := srv.trySetWorldDifficulty(config.Difficulty(99)); pkt != nil || ok {
		t.Fatalf("expected out-of-range difficulty to be rejected in trySetWorldDifficulty")
	}

	// farm_sim.go
	if boxes := nilSrv.farmSimBoxes(nil, 64); boxes != nil {
		t.Fatalf("expected nil boxes for nil server")
	}

	// glow_lichen.go
	if nilSrv.applyGlowLichenBoneMeal(nilWorld, world.DimensionOverworld, [3]int{0, 64, 0}) {
		t.Fatalf("expected false for nil server/world in applyGlowLichenBoneMeal")
	}
	if srv.applyGlowLichenBoneMeal(&world.World{}, world.DimensionOverworld, [3]int{0, world.WorldMinY - 1, 0}) {
		t.Fatalf("expected false for out-of-bounds Y in applyGlowLichenBoneMeal")
	}

	// kelp.go
	if kelpColumnHeight(nilWorld, 0, 64, 0) != 0 {
		t.Fatalf("expected 0 for nil world in kelpColumnHeight")
	}
	if kelpColumnHeight(&world.World{}, 0, world.WorldMinY-5, 0) != 0 {
		t.Fatalf("expected 0 for out-of-bounds Y in kelpColumnHeight")
	}
	if nilSrv.kelpRandomTick(nilWorld, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected false for nil server/world in kelpRandomTick")
	}
	if srv.kelpRandomTick(&world.World{}, world.DimensionOverworld, 0, world.WorldMinY-1, 0, 0) {
		t.Fatalf("expected false for out-of-bounds Y in kelpRandomTick")
	}

	// leaves.go
	nilSrv.decayLeavesAround(world.DimensionOverworld, nilWorld, 0, 64, 0, 0)
	srv.decayLeavesAround(world.DimensionOverworld, &world.World{}, 0, world.WorldMinY-1, 0, 0)
	nilSrv.updateLeafLitterAbove(world.DimensionOverworld, nilWorld, 0, 64, 0)
	srv.updateLeafLitterAbove(world.DimensionOverworld, &world.World{}, 0, world.WorldMinY-1, 0)
	nilSrv.decayLeafAt(world.DimensionOverworld, nilWorld, 0, 64, 0)
	srv.decayLeafAt(world.DimensionOverworld, &world.World{}, 0, world.WorldMinY-1, 0)

	// mushrooms.go
	if nilSrv.growMegaMushroom(nilWorld, world.DimensionOverworld, [3]int{0, 64, 0}, megaMushroomSpec{}) {
		t.Fatalf("expected false for nil server/world in growMegaMushroom")
	}
	if nilSrv.applyMushroomBoneMeal(nilWorld, world.DimensionOverworld, [3]int{0, 64, 0}, mushroomRedBlockName) {
		t.Fatalf("expected false for nil server/world in applyMushroomBoneMeal")
	}
	if srv.applyMushroomBoneMeal(&world.World{}, world.DimensionOverworld, [3]int{0, world.WorldMinY, 0}, mushroomRedBlockName) {
		t.Fatalf("expected false for Y-1 out of bounds in applyMushroomBoneMeal")
	}

	// openable_sounds.go
	nilSrv.resolveOpenableSounds()
	nilSrv.playDoorSound(world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:oak_door", true)
	nilSrv.playTrapdoorSound(world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:oak_trapdoor", true)
	nilSrv.playFenceGateSound(world.DimensionOverworld, [3]int{0, 64, 0}, true)
	nilSrv.playBlockOpenSound(world.DimensionOverworld, [3]int{0, 64, 0}, -1)
	srv.playBlockOpenSound(world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.playBlockOpenSound(world.DimensionOverworld, [3]int{0, 64, 0}, -5)

	// sea_pickle.go
	if nilSrv.applySeaPickleBoneMeal(nilWorld, world.DimensionOverworld, [3]int{0, 64, 0}, 0) {
		t.Fatalf("expected false for nil server/world in applySeaPickleBoneMeal")
	}
	if srv.applySeaPickleBoneMeal(&world.World{}, world.DimensionOverworld, [3]int{0, world.WorldMinY - 1, 0}, 0) {
		t.Fatalf("expected false for out-of-bounds Y in applySeaPickleBoneMeal")
	}

	// sugar_cane.go
	if sugarCaneCanSurvive(nilWorld, 0, 64, 0) {
		t.Fatalf("expected false for nil world in sugarCaneCanSurvive")
	}
	if sugarCaneCanSurvive(&world.World{}, 0, world.WorldMinY, 0) {
		t.Fatalf("expected false for Y-1 out of bounds in sugarCaneCanSurvive")
	}
	nilSrv.tickSugarCaneAt(nilWorld, containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}, 0)
	srv.tickSugarCaneAt(&world.World{}, containerKey{dim: world.DimensionOverworld, x: 0, y: world.WorldMinY - 1, z: 0}, 0)
	if nilSrv.applySugarCaneBoneMeal(nilWorld, world.DimensionOverworld, [3]int{0, 64, 0}, 0) {
		t.Fatalf("expected false for nil server/world in applySugarCaneBoneMeal")
	}
	if srv.applySugarCaneBoneMeal(&world.World{}, world.DimensionOverworld, [3]int{0, world.WorldMinY - 1, 0}, 0) {
		t.Fatalf("expected false for out-of-bounds Y in applySugarCaneBoneMeal")
	}

	// turtle_egg.go
	if _, ok := nilSrv.turtleEggLayFor(nilWorld, nil); ok {
		t.Fatalf("expected false for nil server/world/mob in turtleEggLayFor")
	}
	if _, ok := srv.turtleEggLayFor(&world.World{}, &mob{Kind: mobTurtle, X: math.NaN(), Y: 64, Z: 0}); ok {
		t.Fatalf("expected false for NaN mob X in turtleEggLayFor")
	}
	if _, ok := srv.turtleEggLayFor(&world.World{}, &mob{Kind: mobTurtle, X: 0, Y: float64(world.WorldMinY), Z: 0}); ok {
		t.Fatalf("expected false for Y-1 out of bounds in turtleEggLayFor")
	}
	if nilSrv.applyTurtleEggLay(pendingTurtleEggLay{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}) {
		t.Fatalf("expected false for nil server in applyTurtleEggLay")
	}
	if srv.applyTurtleEggLay(pendingTurtleEggLay{dim: world.DimensionOverworld, x: 0, y: world.WorldMinY - 1, z: 0}) {
		t.Fatalf("expected false for out-of-bounds Y in applyTurtleEggLay")
	}
	if nilSrv.turtleEggRandomTick(nilWorld, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected false for nil server/world in turtleEggRandomTick")
	}
	if srv.turtleEggRandomTick(&world.World{}, world.DimensionOverworld, 0, world.WorldMinY-1, 0, 0) {
		t.Fatalf("expected false for out-of-bounds Y in turtleEggRandomTick")
	}
	_ = registry.BlockStateIDs
}

func TestR14T3FarmSimBoxesSanity(t *testing.T) {
	srv := &Server{}
	pValid := &session{}
	pValid.joined.Store(true)
	pValid.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})

	pNaN := &session{}
	pNaN.joined.Store(true)
	pNaN.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})

	boxes := srv.farmSimBoxes([]*session{pValid, pNaN}, math.Inf(1))
	if len(boxes) != 1 {
		t.Fatalf("expected 1 merged box (NaN player skipped), got %d", len(boxes))
	}
	if boxes[0].maxCX-boxes[0].minCX != 2 {
		t.Fatalf("expected minimal fallback radius 1 (span 2) for +Inf limit, got span %d", boxes[0].maxCX-boxes[0].minCX)
	}
	srv.farmBoxesValid = false
	boxes = srv.farmSimBoxes([]*session{pValid, pNaN}, 1e9)
	if len(boxes) != 1 || boxes[0].maxCX-boxes[0].minCX != 2*maxFarmSimRadiusChunks {
		t.Fatalf("expected clamped radius %d (span %d) for huge finite limit, got %+v", maxFarmSimRadiusChunks, 2*maxFarmSimRadiusChunks, boxes)
	}
}

func TestR14T3WolfTailNonFiniteHealth(t *testing.T) {
	w := &mob{ID: 7, Kind: mobWolf, Tamed: true, Health: float32(math.NaN()), WolfHealthSynced: 20}
	if angle := wolfTailAngle(w); angle != float32(wolfTailAngleDefault) {
		t.Fatalf("expected default angle for NaN wolf health, got %v", angle)
	}
	if pkt := wolfHealthMetadata(w); pkt != nil {
		t.Fatalf("expected nil metadata for NaN wolf health")
	}
	if pkt := wolfHealthUpdateLocked(w); pkt != nil {
		t.Fatalf("expected nil update packet for NaN wolf health")
	}
	if w.WolfHealthSynced != 20 {
		t.Fatalf("expected WolfHealthSynced unchanged on NaN health, got %v", w.WolfHealthSynced)
	}

	w.Health = float32(math.Inf(1))
	if angle := wolfTailAngle(w); angle != float32(wolfTailAngleDefault) {
		t.Fatalf("expected default angle for +Inf wolf health, got %v", angle)
	}
	if pkt := wolfHealthMetadata(w); pkt != nil {
		t.Fatalf("expected nil metadata for +Inf wolf health")
	}
}

func TestR14T3OpenReadNoFollowHardening(t *testing.T) {
	if f, err := openReadNoFollow(""); err == nil {
		_ = f.Close()
		t.Fatalf("expected error for empty path")
	}

	dir := t.TempDir()
	if f, err := openReadNoFollow(dir); err == nil {
		_ = f.Close()
		t.Fatalf("expected error for directory path")
	}

	reg := filepath.Join(dir, "regular.txt")
	if err := os.WriteFile(reg, []byte("ok"), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	f, err := openReadNoFollow(reg)
	if err != nil {
		t.Fatalf("open regular file failed: %v", err)
	}
	_ = f.Close()

	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(reg, link); err == nil {
		if lf, lerr := openReadNoFollow(link); lerr == nil {
			_ = lf.Close()
			t.Fatalf("expected symlink to be rejected by openReadNoFollow")
		}
	}
}
