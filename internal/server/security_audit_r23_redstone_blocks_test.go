//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR23RedstoneExtraNilAndBoundsGuards(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	w := srv.testWorld()

	// Nil server / nil world / OOB Y must not panic or write.
	var nilSrv *Server
	nilSrv.checkDiodeUpdate(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.checkDiodeUpdate(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.checkDiodeUpdate(w, world.DimensionOverworld, [3]int{0, -1000, 0}, 0)

	nilSrv.tickRepeater(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickRepeater(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickRepeater(w, world.DimensionOverworld, [3]int{0, 1000, 0}, 0)

	nilSrv.tickComparator(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickComparator(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickComparator(w, world.DimensionOverworld, [3]int{0, 1000, 0}, 0)

	nilSrv.refreshComparatorOutput(w, [3]int{0, 64, 0})
	srv.refreshComparatorOutput(nil, [3]int{0, 64, 0})
	srv.refreshComparatorOutput(w, [3]int{0, -1000, 0})

	nilSrv.tickDaylightDetector(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickDaylightDetector(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickDaylightDetector(w, world.DimensionOverworld, [3]int{0, -1000, 0}, 0)

	nilSrv.tickTorch(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickTorch(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickTorch(w, world.DimensionOverworld, [3]int{0, 1000, 0}, 0)

	nilSrv.tickObserver(w, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickObserver(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	srv.tickObserver(w, world.DimensionOverworld, [3]int{0, -1000, 0}, 0)

	if nilSrv.torchToggledTooFrequently(world.DimensionOverworld, [3]int{0, 64, 0}, true) {
		t.Fatal("nil server torchToggledTooFrequently should return false")
	}

	if got := srv.comparatorInputSignalFacing(nil, [3]int{0, 64, 0}, "north"); got != 0 {
		t.Fatalf("nil world comparatorInputSignalFacing = %d, want 0", got)
	}
	if got := srv.containerAnalogSignalWithState(nil, [3]int{0, 64, 0}, 0, "minecraft:chest"); got != 0 {
		t.Fatalf("nil world containerAnalogSignalWithState = %d, want 0", got)
	}
	if got := srv.containerAnalogSignalWithState(w, [3]int{0, -1000, 0}, 0, "minecraft:chest"); got != 0 {
		t.Fatalf("OOB Y containerAnalogSignalWithState = %d, want 0", got)
	}
}

func TestR23RedstoneExtraUnloadedChunkNoForce(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	w := srv.testWorld()

	// Choose coordinates far away so the chunk is definitely unloaded.
	farX, farY, farZ := 8192, 64, 8192
	if w.ChunkLoaded(farX, farZ) {
		t.Fatalf("expected chunk at (%d,%d) to be unloaded", farX, farZ)
	}

	if srv.setDaylightDetectorState(w, [3]int{farX, farY, farZ}, world.StoneBlock) {
		t.Fatal("setDaylightDetectorState should return false for unloaded chunk")
	}
	if w.ChunkLoaded(farX, farZ) {
		t.Fatal("setDaylightDetectorState forced unloaded chunk load")
	}

	if got := srv.containerAnalogSignalWithState(w, [3]int{farX, farY, farZ}, world.AirBlock, "minecraft:chest"); got != 0 {
		t.Fatalf("containerAnalogSignalWithState on unloaded chunk = %d, want 0", got)
	}
	if w.ChunkLoaded(farX, farZ) {
		t.Fatal("containerAnalogSignalWithState forced unloaded chunk load via BlockEntityAt")
	}
}

func TestR23OpenablesGuardsAndUnloadedChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	w := srv.testWorld()

	gateTable, ok := registry.PlacementFenceGates["minecraft:oak_fence_gate"]
	if !ok {
		t.Skip("oak_fence_gate not in PlacementFenceGates")
	}
	gateClosed := gateTable[0][0]

	dead := &session{server: srv, name: "DeadOpenable"}
	dead.dead.Store(true)
	spectator := &session{server: srv, name: "SpecOpenable"}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	adventure := &session{server: srv, name: "AdvOpenable"}
	adventure.setGameMode(uint8(config.GameModeAdventure))
	survival := &session{server: srv, name: "SurvOpenable"}
	survival.setGameMode(uint8(config.GameModeSurvival))
	survival.setDimension(world.DimensionOverworld)

	// Dead / spectator / nil / wrong-dim / OOB Y must be rejected even with real gate state.
	if srv.toggleFenceGate(nil, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, gateClosed) {
		t.Fatal("nil player toggleFenceGate should fail")
	}
	if srv.toggleFenceGate(dead, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, gateClosed) {
		t.Fatal("dead player toggleFenceGate should fail")
	}
	if srv.toggleFenceGate(spectator, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, gateClosed) {
		t.Fatal("spectator toggleFenceGate should fail")
	}
	if srv.toggleFenceGate(survival, nil, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, gateClosed) {
		t.Fatal("nil world toggleFenceGate should fail")
	}
	if srv.toggleFenceGate(survival, w, protocol.UseItemOn{X: 0, Y: -1000, Z: 0}, gateClosed) {
		t.Fatal("OOB Y toggleFenceGate should fail")
	}
	survival.setDimension(world.DimensionNether)
	if srv.toggleFenceGate(survival, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, gateClosed) {
		t.Fatal("cross-dimension toggleFenceGate should fail")
	}
	survival.setDimension(world.DimensionOverworld)

	// Adventure mode must not place fence gates.
	if srv.placeFenceGate(adventure, w, world.DimensionOverworld, 0, 64, 0, "minecraft:oak_fence_gate", 0) {
		t.Fatal("adventure mode placeFenceGate should fail")
	}

	// Unloaded chunk must not be force-loaded by placeFenceGate or toggleFenceGate.
	farX, farY, farZ := 8192, 64, 8192
	if srv.placeFenceGate(survival, w, world.DimensionOverworld, farX, farY, farZ, "minecraft:oak_fence_gate", 0) {
		t.Fatal("placeFenceGate should fail on unloaded chunk")
	}
	if w.ChunkLoaded(farX, farZ) {
		t.Fatal("placeFenceGate forced unloaded chunk load")
	}
	if srv.toggleFenceGate(survival, w, protocol.UseItemOn{X: farX, Y: farY, Z: farZ}, gateClosed) {
		t.Fatal("toggleFenceGate should fail on unloaded chunk")
	}
	if w.ChunkLoaded(farX, farZ) {
		t.Fatal("toggleFenceGate forced unloaded chunk load")
	}

	// World border rejection.
	srv.setWorldBorder(0, 0, 10)
	if srv.placeFenceGate(survival, w, world.DimensionOverworld, 100, 64, 100, "minecraft:oak_fence_gate", 0) {
		t.Fatal("placeFenceGate outside world border should fail")
	}
	if srv.toggleFenceGate(survival, w, protocol.UseItemOn{X: 100, Y: 64, Z: 100}, gateClosed) {
		t.Fatal("toggleFenceGate outside world border should fail")
	}

	// refreshOpenable with nil world and real gate state must not panic.
	srv.refreshOpenable(nil, world.DimensionOverworld, [3]int{0, 64, 0}, gateClosed)
	srv.refreshOpenable(w, world.DimensionOverworld, [3]int{0, -1000, 0}, gateClosed)
}

func TestR23RailsGuardsAndUnloadedChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	w := srv.testWorld()

	srv.updateDetectorRail(nil, detectorRailPress{dim: world.DimensionOverworld, pos: [3]int{0, 64, 0}})
	srv.updateDetectorRail(w, detectorRailPress{dim: world.DimensionOverworld, pos: [3]int{0, -1000, 0}})
	srv.refreshRail(nil, [3]int{0, 64, 0}, 0)
	srv.refreshRail(w, [3]int{0, 1000, 0}, 0)
	if got := srv.railPlacementState(nil, 0, 64, 0, "minecraft:rail", 0); got != 0 {
		t.Fatalf("nil world railPlacementState = %d, want 0", got)
	}

	farX, farY, farZ := 8192, 64, 8192
	srv.updateRailNeighbors(world.DimensionOverworld, w, farX, farY, farZ)
	if w.ChunkLoaded(farX, farZ) {
		t.Fatal("updateRailNeighbors forced unloaded chunk load")
	}
}

func TestR23BedsGuardsAndUnloadedChunk(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	w := srv.testWorld()

	bedTable, ok := registry.PlacementBeds["minecraft:red_bed"]
	if !ok {
		t.Skip("red_bed not in PlacementBeds")
	}
	foot := bedTable[0][bedPartFoot]

	dead := &session{server: srv, name: "DeadBed"}
	dead.dead.Store(true)
	spectator := &session{server: srv, name: "SpecBed"}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	survival := &session{server: srv, name: "SurvBed"}
	survival.setGameMode(uint8(config.GameModeSurvival))

	if srv.tryUseBed(nil, w, world.DimensionOverworld, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, foot) {
		t.Fatal("nil player tryUseBed should fail")
	}
	if srv.tryUseBed(dead, w, world.DimensionOverworld, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, foot) {
		t.Fatal("dead player tryUseBed should fail")
	}
	if srv.tryUseBed(spectator, w, world.DimensionOverworld, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, foot) {
		t.Fatal("spectator tryUseBed should fail")
	}
	if srv.tryUseBed(survival, w, world.DimensionNether, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, foot) {
		t.Fatal("mismatched world/dim tryUseBed should fail")
	}
	if srv.tryUseBed(survival, w, world.DimensionOverworld, protocol.UseItemOn{X: 0, Y: world.WorldMinY - 1, Z: 0}, foot) {
		t.Fatal("OOB Y tryUseBed should fail")
	}

	srv.setWorldBorder(0, 0, 10)
	if srv.tryUseBed(survival, w, world.DimensionOverworld, protocol.UseItemOn{X: 100, Y: 64, Z: 100}, foot) {
		t.Fatal("tryUseBed outside world border should fail")
	}

	var nilSrv *Server
	if nilSrv.setBedOccupied(bedSpawnPoint{Dim: world.DimensionOverworld, X: 0.5, Y: 65, Z: 0.5}, true) {
		t.Fatal("nil server setBedOccupied should fail")
	}
	if srv.setBedOccupied(bedSpawnPoint{Dim: world.DimensionOverworld, X: 8192.5, Y: 65, Z: 8192.5}, true) {
		t.Fatal("setBedOccupied on unloaded chunk should fail")
	}
	if w.ChunkLoaded(8192, 8192) {
		t.Fatal("setBedOccupied forced unloaded chunk load")
	}
	if nilSrv.validBedSpawn(bedSpawnPoint{Dim: world.DimensionOverworld, X: 0.5, Y: 65, Z: 0.5}) {
		t.Fatal("nil server validBedSpawn should return false")
	}
}

func TestR23RespawnAnchorAtomicConsumeAndGuards(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	overworld := srv.testWorld()
	nether := srv.worldFor(world.DimensionNether)

	anchor0, ok := registry.BlockStateWithProps(respawnAnchorName, map[string]string{"charges": "0"})
	if !ok {
		t.Skip("respawn_anchor charges=0 not in registry")
	}
	glowstoneID, err := registry.ItemID("minecraft:glowstone")
	if err != nil {
		t.Fatalf("glowstone item ID: %v", err)
	}

	player := &session{server: srv, name: "AnchorTest"}
	player.setGameMode(uint8(config.GameModeSurvival))
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: glowstoneID, Count: 1})

	// Mismatched world/dim must fail without consuming glowstone.
	if srv.tryUseRespawnAnchor(player, overworld, world.DimensionNether, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, anchor0) {
		t.Fatal("mismatched world/dim tryUseRespawnAnchor should fail")
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("glowstone count after rejected dim mismatch = %d, want 1", got)
	}

	// Unloaded chunk must fail without forcing chunk load or consuming glowstone.
	farX, farY, farZ := 8192, 64, 8192
	if srv.tryUseRespawnAnchor(player, nether, world.DimensionNether, protocol.UseItemOn{X: farX, Y: farY, Z: farZ}, anchor0) {
		t.Fatal("tryUseRespawnAnchor on unloaded chunk should fail")
	}
	if nether.ChunkLoaded(farX, farZ) {
		t.Fatal("tryUseRespawnAnchor forced unloaded chunk load")
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("glowstone count after unloaded chunk reject = %d, want 1", got)
	}

	// World border rejection must not consume glowstone.
	srv.setWorldBorder(0, 0, 10)
	if srv.tryUseRespawnAnchor(player, nether, world.DimensionNether, protocol.UseItemOn{X: 100, Y: 64, Z: 100}, anchor0) {
		t.Fatal("tryUseRespawnAnchor outside world border should fail")
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("glowstone count after border reject = %d, want 1", got)
	}
}
