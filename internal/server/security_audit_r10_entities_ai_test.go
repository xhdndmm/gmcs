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
	"gmcs/internal/world"
)

func TestSecurityR10ItemFramesGuardsAndCaps(t *testing.T) {
	var nilSrv *Server
	if nilSrv.tryPlaceItemFrame(nil, nil, world.DimensionOverworld, protocol.UseItemOn{}, 0) {
		t.Fatal("nil server should reject item frame placement")
	}
	if nilSrv.tryUseItemFrame(nil, 1, 0) {
		t.Fatal("nil server should reject item frame use")
	}
	if nilSrv.tryAttackItemFrame(nil, 1) {
		t.Fatal("nil server should reject item frame attack")
	}
	nilSrv.refreshFramesAt(world.DimensionOverworld, 0, 64, 0)
	nilSrv.finishFrameRemoval(nil)

	s := &Server{
		itemFrameTypeID: 1,
		frames:          make(map[int32]*frameEntity),
	}
	p := &session{
		writer: io.Discard,
	}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	p.gameMode.Store(uint32(config.GameModeSpectator))

	// Invalid direction must return false instead of panicking on blockFaceOffsets.
	if frameSupportValid(nil, &frameEntity{Direction: 99, X: 0, Y: 64, Z: 0}) {
		t.Fatal("invalid direction must not be valid support")
	}
	// Non-finite coordinates must be rejected.
	if frameSupportValid(nil, &frameEntity{Direction: 2, X: math.NaN(), Y: 64, Z: 0}) {
		t.Fatal("non-finite frame coords must not be valid support")
	}
	// Spectator must not use or attack item frames.
	s.frames[1] = &frameEntity{ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Direction: 2}
	if s.tryUseItemFrame(p, 1, 0) {
		t.Fatal("spectator must not use item frame")
	}
	if s.tryAttackItemFrame(p, 1) {
		t.Fatal("spectator must not attack item frame")
	}
	// Invalid hand must be rejected.
	p.gameMode.Store(uint32(config.GameModeSurvival))
	if s.tryUseItemFrame(p, 1, 2) {
		t.Fatal("invalid hand must be rejected")
	}
	// Non-finite player position must not bypass reach checks.
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	if s.tryUseItemFrame(p, 1, 0) {
		t.Fatal("NaN player position must not bypass reach check")
	}
	if s.tryAttackItemFrame(p, 1) {
		t.Fatal("NaN player position must not bypass attack reach check")
	}
	// Global cap must prevent unbounded insertion.
	s.frames = make(map[int32]*frameEntity, maxItemFramesGlobal)
	for i := int32(0); i < maxItemFramesGlobal; i++ {
		s.frames[i] = &frameEntity{ID: i}
	}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	if s.tryPlaceItemFrame(p, nil, world.DimensionOverworld, protocol.UseItemOn{Direction: 2}, 0) {
		t.Fatal("global frame cap should reject placement")
	}
}

func TestSecurityR10AllayGuards(t *testing.T) {
	var nilSrv *Server
	if nilSrv.jukeboxPlayingNear(world.DimensionOverworld, 0, 64, 0, 3) {
		t.Fatal("nil server should return false")
	}
	if nilSrv.allayDancing(nil) {
		t.Fatal("nil mob should not be dancing")
	}
	if nilSrv.allayDancingUpdate(nil) != nil {
		t.Fatal("nil mob should produce nil dancing metadata")
	}
	if nilSrv.allayCanDuplicateUpdate(nil) != nil {
		t.Fatal("nil mob should produce nil duplicate metadata")
	}
	if nilSrv.duplicateAllay(nil) != nil {
		t.Fatal("nil source should not duplicate")
	}
	if allayHeldEquipmentMetadata(nil) != nil {
		t.Fatal("nil mob should return nil equipment packet")
	}
	var nilMob *mob
	nilMob.tickAllayDuplicationCooldown()

	s := &Server{}
	// Negative radius and non-finite coords must not panic.
	if s.jukeboxPlayingNear(world.DimensionOverworld, 0, 64, 0, -5) {
		t.Fatal("negative radius should return false")
	}
	if s.jukeboxPlayingNear(world.DimensionOverworld, math.NaN(), 64, 0, 3) {
		t.Fatal("NaN coords should return false")
	}
	if s.jukeboxPlayingNear(world.DimensionOverworld, 0, 64, 0, 100000) {
		t.Fatal("excessive radius should safely clamp without panic")
	}
	// Non-allay or non-finite allay must not duplicate.
	if s.duplicateAllay(&mob{Kind: mobZombie}) != nil {
		t.Fatal("non-allay must not duplicate")
	}
	if s.duplicateAllay(&mob{Kind: mobAllay, X: math.Inf(1), Y: 64, Z: 0}) != nil {
		t.Fatal("non-finite allay must not duplicate")
	}
}

func TestSecurityR10EnderEyeGuardsAndCap(t *testing.T) {
	var nilSrv *Server
	nilSrv.resolveEyeOfEnderID()
	nilSrv.tickEyeOfEnders(nil)
	nilSrv.useEnderEye(nil)
	if nilSrv.spawnEyeOfEnder(world.DimensionOverworld, 0, 64, 0, 10, 64, 10, true) != nil {
		t.Fatal("nil server should not spawn eye of ender")
	}

	s := &Server{
		eyeOfEnderTypeID: 1,
		eyeOfEnders:      make(map[int32]*eyeOfEnderEntity),
	}
	if s.spawnEyeOfEnder(world.DimensionOverworld, math.NaN(), 64, 0, 10, 64, 10, true) != nil {
		t.Fatal("NaN spawn coords must be rejected")
	}
	if s.spawnEyeOfEnder(world.DimensionOverworld, 0, 64, 0, math.Inf(1), 64, 10, true) != nil {
		t.Fatal("Inf target coords must be rejected")
	}
	// Corrupted/nil entries must be evicted cleanly on tick.
	s.eyeOfEnders[1] = nil
	s.eyeOfEnders[2] = &eyeOfEnderEntity{ID: 2, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	s.tickEyeOfEnders([]*session{nil})
	if len(s.eyeOfEnders) != 0 {
		t.Fatalf("expected corrupted eyes to be evicted, got %d", len(s.eyeOfEnders))
	}
	// Cap enforcement.
	for i := int32(0); i < maxEyeOfEnders; i++ {
		s.eyeOfEnders[i] = &eyeOfEnderEntity{ID: i}
	}
	if s.spawnEyeOfEnder(world.DimensionOverworld, 0, 64, 0, 10, 64, 10, true) != nil {
		t.Fatal("active eye cap must reject spawning")
	}
	// Spectator must not throw ender eye.
	p := &session{writer: io.Discard}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	p.gameMode.Store(uint32(config.GameModeSpectator))
	s.useEnderEye(p)
}

func TestSecurityR10FoodNilSession(t *testing.T) {
	var nilSess *session
	nilSess.applyFoodConsumeEffects(item.Empty())
}

func TestSecurityR10PlayerEntitiesGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.resolvePlayerEntityType()
	nilSrv.writeToNearbyPlayers(nil, world.DimensionOverworld, 0, 0, nil)
	nilSrv.broadcastPlayerMove(nil)
	nilSrv.broadcastSwing(nil, 0)
	nilSrv.broadcastPlayerRemove(nil)
	nilSrv.broadcastPlayerRemoveFrom(nil, world.DimensionOverworld)
	nilSrv.handlePlayerAttack(nil, 1, 0, 64, 0)
	if nilSrv.playerSpawnPacket(nil) != nil {
		t.Fatal("nil player spawn packet should be nil")
	}
	if nilSrv.playerSkinPacket(nil) != nil {
		t.Fatal("nil player skin packet should be nil")
	}

	s := &Server{playerEntitiesEnabled: true}
	p := &session{writer: io.Discard, entityID: 1}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	p.joined.Store(true)
	if s.playerSpawnPacket(p) != nil {
		t.Fatal("NaN player position should not encode spawn packet")
	}
	// Must not panic or broadcast with NaN origin or invalid hand.
	s.writeToNearbyPlayers([]byte{0x00}, world.DimensionOverworld, math.NaN(), 0, nil)
	s.broadcastPlayerMove(p)
	s.broadcastSwing(p, 99)
	p.gameMode.Store(uint32(config.GameModeSpectator))
	s.handlePlayerAttack(p, 2, 0, 64, 0)
}

func TestSecurityR10RedstoneAndBlockSpreadGuards(t *testing.T) {
	var nilSrv *Server
	if nilSrv.playRedstoneSoundAt(world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:block.lever.click", 1, 1) {
		t.Fatal("nil server should return false")
	}
	nilSrv.playRedstoneComponentSound(world.DimensionOverworld, [3]int{0, 64, 0}, 0, 0)
	nilSrv.playPistonSound(world.DimensionOverworld, [3]int{0, 64, 0}, true)
	nilSrv.refreshBell(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	nilSrv.ringBellAt(world.DimensionOverworld, [3]int{0, 64, 0}, 0)

	s := &Server{}
	if s.playRedstoneSoundAt(world.DimensionOverworld, [3]int{0, 64, 0}, "minecraft:block.lever.click", float32(math.NaN()), 1) {
		t.Fatal("NaN volume should be rejected")
	}
	if s.playRedstoneSoundAt(world.DimensionOverworld, [3]int{0, 9999, 0}, "minecraft:block.lever.click", 1, 1) {
		t.Fatal("out-of-bounds Y should be rejected")
	}

	if spreadingSnowyAbove(nil, 0, 64, 0) {
		t.Fatal("nil world should return false")
	}
	if spreadingDirtCanSurvive(nil, 0, 64, 0) {
		t.Fatal("nil world should return false")
	}
	if spreadingDirtCanPropagate(nil, 0, 64, 0) {
		t.Fatal("nil world should return false")
	}
	if s.spreadDirtTarget(nil, world.DimensionOverworld, grassBlockName, 0, 64, 0) {
		t.Fatal("nil world should return false")
	}
	nilSrv.spreadingDirtTick(nil, world.DimensionOverworld, 0, 64, 0, 0)
	nilSrv.nyliumRandomTick(nil, world.DimensionOverworld, 0, 64, 0)
}

func TestSecurityR10AIVillageZombieDragonAndStructureSpawns(t *testing.T) {
	var nilSrv *Server
	if _, ok := nilSrv.villageGolemSpawnLocked(&mob{Kind: mobVillager}); ok {
		t.Fatal("nil server should return false")
	}
	if nilSrv.villageHasBedAndWorkstationLocked(nil, &mob{Kind: mobVillager}) {
		t.Fatal("nil world/server should return false")
	}
	if _, ok := nilSrv.findVillagerBedLocked(nil, &mob{Kind: mobVillager}); ok {
		t.Fatal("nil world/server should return false")
	}
	if nilSrv.villagerBedAt(nil, [3]int{0, 64, 0}) {
		t.Fatal("nil world/server should return false")
	}
	if mobWithinVillageBox(&mob{X: 0, Y: 0, Z: 0}, &mob{X: 0, Y: 0, Z: 0}, -1) {
		t.Fatal("negative range should return false")
	}
	if mobWithinVillageBox(&mob{X: math.NaN(), Y: 0, Z: 0}, &mob{X: 0, Y: 0, Z: 0}, 10) {
		t.Fatal("NaN coords should return false")
	}

	// Zombie AI must not panic with nil ctx.s or non-finite coords.
	zombieCoreGoal.step(&aiContext{m: &mob{Kind: mobZombie}})
	(&aiContext{m: &mob{Kind: mobZombie}}).tickZombiePreyTarget()
	if p, _, prey := resolveZombieTargets(&aiContext{m: &mob{Kind: mobZombie, X: math.NaN()}}); p != nil || prey != nil {
		t.Fatal("NaN zombie coords should resolve no targets")
	}

	// Dragon brain must not panic on out-of-range popped path index or NaN coords.
	d := &dragonEntity{
		X: 0, Y: 70, Z: 0,
		Brain: dragonBrainState{Path: []int{0, 999, -5}},
	}
	d.ensureDragonNodes(nil)
	d.advanceAlongDragonPath()
	d.X = math.NaN()
	d.advanceOrbitWaypoint()
	nilSrv.advanceDragonOrbitLocked(d)

	// Dragon death guards.
	_ = nilSrv.tickDragonDeathLocked(d, nil)
	nilSrv.broadcastDragonDeathActions(dragonDeathActions{}, math.NaN(), 0, 0, 1, nil)
	if updates := buildDragonExitPortalStage(nil, dragonDeathPortalStageBase, 64, true); len(updates) != 0 {
		t.Fatal("nil world should produce no portal updates")
	}

	// Structure spawns guards & cap.
	if _, ok := structureSpawnSiteInChunkFallback(nil, world.DimensionOverworld, 0, 0); ok {
		t.Fatal("nil world should return false")
	}
	if _, ok := structureSpawnSiteInChunkExact(nil, world.DimensionOverworld, 0, 0); ok {
		t.Fatal("nil world should return false")
	}
	if _, ok := nilSrv.structureSpawnSiteAt(world.DimensionOverworld, 0, 0); ok {
		t.Fatal("nil server should return false")
	}
	if nilSrv.rollStructureSpawnCount(structureSpawnEntry{minCount: 1, maxCount: 100}) != 0 {
		t.Fatal("nil server should roll 0 spawn count")
	}
	s := &Server{}
	if got := s.rollStructureSpawnCount(structureSpawnEntry{minCount: 100, maxCount: 500}); got != maxStructureSpawnCount {
		t.Fatalf("expected capped spawn count %d, got %d", maxStructureSpawnCount, got)
	}
}
