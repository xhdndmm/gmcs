//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestSecurityAuditR13_Advancements12111Guards(t *testing.T) {
	var nilSrv *Server
	if err := nilSrv.registerVanilla12111Advancements(); err != nil {
		t.Fatalf("nil server registerVanilla12111Advancements returned error: %v", err)
	}

	if advancementEffectsChangedConditionsMatch(json.RawMessage(`{"effects":{"minecraft:speed":{}}}`), nil) {
		t.Fatal("expected false when player is nil")
	}

	// Deeply nested JSON array beyond maxAdvancementPredicateDepth must be rejected.
	deep := strings.Repeat("[", maxAdvancementPredicateDepth+5) +
		`{"type":"minecraft:piglin"}` +
		strings.Repeat("]", maxAdvancementPredicateDepth+5)
	if advancementEntityPredicateMatchesWithFlags(json.RawMessage(deep), "minecraft:piglin", false) {
		t.Fatal("expected deeply nested entity predicate to return false")
	}

	// Valid shallow predicate still matches.
	valid := `[{"condition":"minecraft:entity_properties","entity":"this","predicate":{"type":"minecraft:piglin","flags":{"is_baby":false}}}]`
	if !advancementEntityPredicateMatchesWithFlags(json.RawMessage(valid), "minecraft:piglin", false) {
		t.Fatal("expected valid entity predicate to match")
	}
}

func TestSecurityAuditR13_AdvancementsTriggersExtraGuards(t *testing.T) {
	cond := json.RawMessage(`{"distance":{"absolute":{"min":1}}}`)
	nonFinite := []float64{math.NaN(), math.Inf(1), math.Inf(-1)}
	for _, bad := range nonFinite {
		if advancementDistanceTriggerConditionsMatch(cond, bad, 0, 0, 10, 0, 0) {
			t.Fatalf("expected non-finite startX=%v to fail distance check", bad)
		}
		if advancementDistanceTriggerConditionsMatch(cond, 0, 0, 0, bad, 0, 0) {
			t.Fatalf("expected non-finite endX=%v to fail distance check", bad)
		}
	}

	// Large finite delta that would overflow dx*dx+dy*dy+dz*dz should still work via math.Hypot.
	if !advancementDistanceTriggerConditionsMatch(cond, 0, 0, 0, 1e200, 0, 0) {
		t.Fatal("expected large finite delta to succeed with overflow-safe hypot")
	}

	// Out-of-bounds Y must not panic or trigger.
	srv := &Server{}
	p := &session{}
	advancementTriggerAllayDropItemOnBlock(srv, p, world.DimensionOverworld, 0, world.WorldMinY-1, 0, world.AirBlock, item.Stack{})
	advancementTriggerAllayDropItemOnBlock(srv, p, world.DimensionOverworld, 0, world.WorldMinY+world.WorldHeight, 0, world.AirBlock, item.Stack{})
}

func TestSecurityAuditR13_EntityTickFlushGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.flushMobSonicBooms([]pendingSonicBoom{{}})
	nilSrv.flushMobBirthsAndEggs(nil, []pendingBirth{{}}, []pendingPandaBirth{{}}, []pendingEgg{{}})
	nilSrv.flushMobTrailingPackets(nil, nil, nil, nil, nil, nil, nil, nil, nil)

	srv := &Server{}
	// Nil player and non-finite coordinates/damage must be skipped safely without panicking.
	srv.flushMobSonicBooms([]pendingSonicBoom{
		{player: nil, x: 0, y: 64, z: 0, damage: 10},
		{player: &session{}, x: math.NaN(), y: 64, z: 0, damage: 10},
		{player: &session{}, x: 0, y: 64, z: 0, damage: -5},
		{player: &session{}, x: 0, y: 64, z: 0, damage: float32(math.Inf(1))},
	})
	srv.flushMobBirthsAndEggs(nil,
		[]pendingBirth{{x: math.NaN(), y: 64, z: 0}},
		[]pendingPandaBirth{{x: 0, y: math.Inf(1), z: 0}},
		[]pendingEgg{{x: 0, y: 64, z: math.Inf(-1)}},
	)
	srv.flushMobTrailingPackets(nil,
		[]pendingPacket{{x: math.NaN(), z: 0, packet: []byte{1}}},
		nil, nil, nil, nil, nil,
		[]mobEnvironment{{x: math.Inf(1), z: 0, drop: true, lootX: math.NaN(), lootY: 64, lootZ: 0}},
		[]vibrationEvent{{x: 0, y: math.NaN(), z: 0}},
	)
}

func TestSecurityAuditR13_HeadlessAndHibernateGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.SetDeterministicSeed(42)
	if got := nilSrv.Step(5); got != 0 {
		t.Fatalf("expected nil Step=0, got %d", got)
	}
	if got := nilSrv.StepUntil(5, func() bool { return true }); got != 0 {
		t.Fatalf("expected nil StepUntil=0, got %d", got)
	}
	if nilSrv.GameTick() != 0 || nilSrv.WorldAge() != 0 || nilSrv.DeterministicStateHash() != 0 {
		t.Fatal("expected zero values from nil Server getters")
	}
	if nilSrv.SaveSnapshot() != nil {
		t.Fatal("expected nil SaveSnapshot from nil Server")
	}
	if _, err := nilSrv.RestoreSnapshot(&MemorySnapshot{}); err == nil {
		t.Fatal("expected error from nil Server RestoreSnapshot")
	}
	if nilSrv.WorldByDimension(world.DimensionOverworld) != nil {
		t.Fatal("expected nil WorldByDimension from nil Server")
	}

	// Nil mob pointer inside s.mobs must not panic DeterministicStateHash.
	srv := &Server{
		mobs: map[int32]*mob{
			1: nil,
			2: {ID: 2, X: 1, Y: 64, Z: 2, Health: 20},
		},
	}
	_ = srv.DeterministicStateHash()

	// RestoreSnapshot with nil s.mobs / s.items must initialize maps instead of panicking.
	dst := &Server{}
	snap := &MemorySnapshot{
		Mobs:  map[int32]mob{1: {ID: 1, X: 3, Y: 64, Z: 4}},
		Items: map[int32]itemEntity{},
	}
	if _, err := dst.RestoreSnapshot(snap); err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	if len(dst.mobs) != 1 {
		t.Fatalf("expected 1 restored mob, got %d", len(dst.mobs))
	}

	// Hibernate nil guards.
	if nilSrv.IsHibernating() {
		t.Fatal("expected nil Server IsHibernating=false")
	}
	if _, err := nilSrv.Hibernate(); err == nil {
		t.Fatal("expected error from nil Server Hibernate")
	}
	if woke, _, err := nilSrv.Wake(); woke || err != nil {
		t.Fatalf("expected nil Server Wake=(false,0,nil), got (%v,%v)", woke, err)
	}
	nilSrv.idleHibernateLoop(context.Background())
	srv.idleHibernateLoop(nil)
}

func TestSecurityAuditR13_LightGuards(t *testing.T) {
	if _, ok := rawBrightness(nil, 0, 64, 0, 0); ok {
		t.Fatal("expected rawBrightness ok=false on nil world")
	}
	if canSeeSky(nil, 0, 64, 0) {
		t.Fatal("expected canSeeSky=false on nil world")
	}
	w := &world.World{}
	if _, ok := rawBrightness(w, 0, world.WorldMinY-1, 0, 0); ok {
		t.Fatal("expected rawBrightness ok=false below WorldMinY")
	}
	if _, ok := rawBrightness(w, 0, world.WorldMinY+world.WorldHeight, 0, 0); ok {
		t.Fatal("expected rawBrightness ok=false above WorldMaxY")
	}
	if canSeeSky(w, 0, world.WorldMinY-1, 0) {
		t.Fatal("expected canSeeSky=false below WorldMinY")
	}

	// Queue cap enforcement in light_schedule.go.
	srv := &Server{}
	chunks := make([]world.ChunkPos, maxLightResendQueueSize+128)
	for i := range chunks {
		chunks[i] = world.ChunkPos{X: i, Z: 0}
	}
	srv.enqueueLightResendChunks(world.DimensionOverworld, chunks)
	if got := srv.pendingLightResendCount(); got != maxLightResendQueueSize {
		t.Fatalf("expected queue capped at %d, got %d", maxLightResendQueueSize, got)
	}
	// Draining everything shrinks oversized backing slice.
	for srv.pendingLightResendCount() > 0 {
		srv.drainLightResendBatch(maxLightResendQueueSize)
	}
	if cap(srv.lightResendQueue) != 0 {
		t.Fatalf("expected drained queue capacity to be released, got %d", cap(srv.lightResendQueue))
	}
	srv.resendLightDirtyChunk(nil, world.DimensionOverworld, world.ChunkPos{})
}

func TestSecurityAuditR13_PistonRareScanRecipeTickScratchGuards(t *testing.T) {
	// Piston animation nil/bounds/cap guards.
	var nilSrv *Server
	if nilSrv.startMovingPiston(&world.World{}, world.DimensionOverworld, [3]int{0, 64, 0}, world.AirBlock, "north", false, true, false) {
		t.Fatal("expected false on nil server")
	}
	nilSrv.sendMovingPistonEntity(world.DimensionOverworld, [3]int{0, 64, 0}, "north", world.AirBlock, 0.5, true, false)
	nilSrv.finishMovingPistonAt(world.DimensionOverworld, [3]int{0, 64, 0})
	nilSrv.tickMovingPistons()
	nilSrv.finishMovingPistons(true)
	nilSrv.applyMovingPiston(nil)

	srv := &Server{
		movingPistons: map[containerKey]*movingPistonBlock{
			{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}: nil,
		},
	}
	srv.tickMovingPistons()
	if len(srv.movingPistons) != 0 {
		t.Fatal("expected nil movingPiston entry to be cleaned up")
	}
	if srv.startMovingPiston(&world.World{}, world.DimensionOverworld, [3]int{0, world.WorldMinY - 1, 0}, world.AirBlock, "north", false, true, false) {
		t.Fatal("expected false for out-of-bounds Y")
	}
	srv.sendMovingPistonEntity(world.DimensionOverworld, [3]int{0, 64, 0}, "north", world.AirBlock, float32(math.NaN()), true, false)

	// Rare scan nil/bounds guards.
	if nilSrv.scanRareChunk(rareScanIronGolemPumpkin, world.DimensionOverworld, world.ChunkPos{}, func(uint16) bool { return true }) != nil {
		t.Fatal("expected nil from nil Server scanRareChunk")
	}
	if srv.scanRareChunk(rareScanKindCount, world.DimensionOverworld, world.ChunkPos{}, func(uint16) bool { return true }) != nil {
		t.Fatal("expected nil for invalid rareScanKind")
	}
	if srv.scanRareChunkOnce(rareScanIronGolemPumpkin, world.DimensionOverworld, world.ChunkPos{}, nil) != nil {
		t.Fatal("expected nil for nil match callback")
	}
	nilSrv.forgetRareScan(world.DimensionOverworld, world.ChunkPos{})

	// Recipe book nil callback guard.
	if specialBookDisplays(nil) != nil {
		t.Fatal("expected nil specialBookDisplays for nil itemID callback")
	}

	// tickScratch trimOversized nil guard and capacity release.
	var nilScratch *tickScratch
	nilScratch.trimOversized()

	sc := &tickScratch{
		removals:    make([]int32, tickScratchSliceMaxCap+10),
		itemBuckets: make(map[uint64][]*itemEntity, tickScratchMapMaxLen+1),
	}
	for i := 0; i < tickScratchMapMaxLen+1; i++ {
		sc.itemBuckets[uint64(i)] = nil
	}
	sc.trimOversized()
	if cap(sc.removals) != 0 {
		t.Fatalf("expected oversized removals slice to be released, got cap=%d", cap(sc.removals))
	}
	if sc.itemBuckets != nil {
		t.Fatal("expected oversized itemBuckets map to be released")
	}
}
