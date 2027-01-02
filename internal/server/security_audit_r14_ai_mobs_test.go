//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/world"
)

func TestSecurityAuditR14SkeletonStrafeNonFinite(t *testing.T) {
	m := &mob{ID: 1, Kind: mobSkeleton, X: 0, Z: 0}
	if dx, dz := skeletonStrafeStep(m, math.NaN(), 5, 0.2); dx != 0 || dz != 0 {
		t.Fatalf("expected zero strafe for NaN target X, got (%v, %v)", dx, dz)
	}
	if dx, dz := skeletonStrafeStep(m, 5, math.Inf(1), 0.2); dx != 0 || dz != 0 {
		t.Fatalf("expected zero strafe for Inf target Z, got (%v, %v)", dx, dz)
	}
	if dx, dz := skeletonStrafeStep(m, 5, 5, math.NaN()); dx != 0 || dz != 0 {
		t.Fatalf("expected zero strafe for NaN speed, got (%v, %v)", dx, dz)
	}
}

func TestSecurityAuditR14SpiderClimbBounds(t *testing.T) {
	var s Server
	w := &world.World{}
	m := &mob{ID: 1, Kind: mobSpider, X: 0, Y: float64(world.WorldMinY - 10), Z: 0}
	if s.spiderClimbStep(w, m) {
		t.Fatal("expected spiderClimbStep to reject Y below WorldMinY")
	}
	m.Y = float64(world.WorldMinY + world.WorldHeight)
	if s.spiderClimbStep(w, m) {
		t.Fatal("expected spiderClimbStep to reject Y above world height")
	}
	m.Y = math.NaN()
	if s.spiderClimbStep(w, m) {
		t.Fatal("expected spiderClimbStep to reject NaN Y")
	}
	m.Y = 64
	m.Yaw = float32(math.NaN())
	if s.spiderClimbStep(w, m) {
		t.Fatal("expected spiderClimbStep to reject NaN Yaw")
	}
}

func TestSecurityAuditR14IronGolemRepairBounds(t *testing.T) {
	golem := &mob{ID: 1, Kind: mobIronGolem, Health: float32(math.NaN())}
	if _, consumed := repairIronGolem(golem, 100); consumed {
		t.Fatal("expected NaN health golem not to be repaired")
	}
	golem.Health = 0
	if _, consumed := repairIronGolem(golem, 100); consumed {
		t.Fatal("expected zero-health golem not to be repaired")
	}
	golem.Health = 50
	if _, consumed := repairIronGolem(golem, float32(math.NaN())); consumed {
		t.Fatal("expected NaN maxHealth not to repair golem")
	}
	if _, consumed := repairIronGolem(golem, 0); consumed {
		t.Fatal("expected non-positive maxHealth not to repair golem")
	}
	if _, consumed := repairIronGolem(golem, 100); !consumed || golem.Health != 75 {
		t.Fatalf("expected valid repair to 75, got consumed=%v health=%v", consumed, golem.Health)
	}
}

func TestSecurityAuditR14LlamaCaravanCycleDetection(t *testing.T) {
	s := &Server{mobs: make(map[int32]*mob)}
	a := &mob{ID: 1, Kind: mobTraderLlama, Dim: world.DimensionOverworld, LeashHolderID: 2, TraderLlamaLeashedToTrader: true}
	b := &mob{ID: 2, Kind: mobTraderLlama, Dim: world.DimensionOverworld, LeashHolderID: 1}
	s.mobs[1] = a
	s.mobs[2] = b
	if s.llamaCaravanChainValid(a) {
		t.Fatal("expected cycle in llama caravan leash chain to be rejected")
	}
	var links []pendingPacket
	s.tickTraderLlamaFollow(&world.World{}, a, nil, &links)
	if a.TraderLlamaLeashedToTrader || a.LeashHolderID != 0 {
		t.Fatal("expected cyclic llama leash to be cleared")
	}

	// Chain exceeding llamaCaravanMaxChain must be rejected.
	s2 := &Server{mobs: make(map[int32]*mob)}
	for i := int32(1); i <= llamaCaravanMaxChain+2; i++ {
		next := i + 1
		if i == llamaCaravanMaxChain+2 {
			next = 0
		}
		s2.mobs[i] = &mob{ID: i, Kind: mobTraderLlama, Dim: world.DimensionOverworld, LeashHolderID: next}
	}
	if s2.llamaCaravanChainValid(s2.mobs[1]) {
		t.Fatal("expected overly long llama caravan chain to be rejected")
	}
}

func TestSecurityAuditR14MobLookAndSpeciesNilGuards(t *testing.T) {
	var nilMob *mob
	if nilMob.phantomState() != nil || nilMob.illusionerState() != nil ||
		nilMob.dolphinState() != nil || nilMob.snifferState() != nil ||
		nilMob.beeState() != nil || nilMob.ravagerState() != nil {
		t.Fatal("expected nil mob species state accessors to return nil")
	}
	if got := wrapDegrees(float32(math.NaN())); got != 0 {
		t.Fatalf("expected wrapDegrees(NaN)=0, got %v", got)
	}
	angle := float32(10)
	if rotateTowardAngle(&angle, float32(math.Inf(1)), 5) {
		t.Fatal("expected rotateTowardAngle to reject Inf target")
	}
	if rotateTowardAngle(nil, 20, 5) {
		t.Fatal("expected rotateTowardAngle to reject nil current pointer")
	}

	s := &Server{}
	m := &mob{ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld}
	p := &session{server: s, writer: io.Discard}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	if s.tickMobLook(m, p, math.NaN()) {
		t.Fatal("expected tickMobLook to reject NaN playerDistance")
	}
	m.LookTarget = p
	m.LookTicks = 10
	if s.tickMobLook(m, p, 1) {
		t.Fatal("expected tickMobLook to clear target with NaN position")
	}
	if m.LookTarget != nil || m.LookTicks != 0 {
		t.Fatal("expected invalid LookTarget to be cleared")
	}
}

func TestSecurityAuditR14MobFluidAndParrotAndStriderGuards(t *testing.T) {
	var s Server
	w := &world.World{}
	if mobBoxHasWater(nil, world.Box{}) {
		t.Fatal("expected nil world mobBoxHasWater to be false")
	}
	if mobBoxHasWater(w, world.Box{MinX: math.NaN(), MinY: 64, MinZ: 0, MaxX: 1, MaxY: 65, MaxZ: 1}) {
		t.Fatal("expected NaN box mobBoxHasWater to be false")
	}
	if mobBoxHasWater(w, world.Box{MinX: 0, MinY: -100, MinZ: 0, MaxX: 1, MaxY: -99, MaxZ: 1}) {
		t.Fatal("expected out-of-world Y box mobBoxHasWater to be false")
	}
	if s.parrotDancing(nil) {
		t.Fatal("expected nil parrot not to be dancing")
	}
	if s.parrotDancing(&mob{Kind: mobParrot, X: math.NaN(), Y: 64, Z: 0}) {
		t.Fatal("expected NaN parrot not to be dancing")
	}
	if striderInWarmBlock(w, &mob{Kind: mobStrider, X: 0, Y: float64(world.WorldMinY - 5), Z: 0}) {
		t.Fatal("expected out-of-world Y striderInWarmBlock to be false")
	}
	if _, ok := s.tickStriderCold(w, &mob{Kind: mobStrider, Dead: true, X: 0, Y: 64, Z: 0}); ok {
		t.Fatal("expected dead strider tickStriderCold to return false")
	}
}

func TestSecurityAuditR14GeneratedEntitiesAndZombieEggGuards(t *testing.T) {
	var s Server
	s.itemFrameTypeID = 1
	// Non-finite and out-of-world Y coordinates must be silently ignored.
	s.processGeneratedEntity(world.PendingEntity{Type: "minecraft:item_frame", X: math.NaN(), Y: 64, Z: 0, Item: "minecraft:apple"})
	s.processGeneratedEntity(world.PendingEntity{Type: "minecraft:item_frame", X: 0, Y: -200, Z: 0, Item: "minecraft:apple"})
	if len(s.frames) != 0 {
		t.Fatalf("expected invalid generated frames to be rejected, got %d", len(s.frames))
	}
	if _, _, ok := s.zombieTurtleEggToBreakLocked(&world.World{}, &mob{Kind: mobZombie, X: math.NaN(), Y: 64, Z: 0}); ok {
		t.Fatal("expected NaN zombie not to query turtle eggs")
	}
	if _, _, ok := s.zombieTurtleEggToBreakLocked(&world.World{}, &mob{Kind: mobZombie, Dead: true, X: 0, Y: 64, Z: 0}); ok {
		t.Fatal("expected dead zombie not to query turtle eggs")
	}
	// Apply with out-of-world Y must return safely without touching worlds.
	s.applyZombieTurtleEggBreak(pendingZombieTurtleEggBreak{dim: world.DimensionOverworld, x: 0, y: world.WorldMinY - 1, z: 0})
}

func TestSecurityAuditR14DolphinFoxFrogPhantomNilAndFiniteGuards(t *testing.T) {
	var s Server
	if got := s.dolphinGracePlayersLocked(nil, nil); got != nil {
		t.Fatal("expected nil dolphin to return nil")
	}
	if got := s.dolphinGracePlayersLocked(&mob{Kind: mobDolphin, X: math.NaN(), Y: 64, Z: 0}, nil); got != nil {
		t.Fatal("expected NaN dolphin to return nil")
	}
	s.tickFoxPounce(&world.World{}, &mob{Kind: mobFox, X: math.Inf(1), Y: 64, Z: 0}, nil, nil)
	var drops []pendingFroglight
	var removals []int32
	s.tickFrogEat(nil, &drops, &removals)
	s.tickFrogEat(&mob{Kind: mobFrog, X: math.NaN(), Y: 64, Z: 0}, &drops, &removals)
	if len(drops) != 0 || len(removals) != 0 {
		t.Fatal("expected invalid frog eat call to produce no drops or removals")
	}
	if v := s.frogVariantAt(world.DimensionOverworld, math.NaN(), 0); v != frogVariantTemperate {
		t.Fatalf("expected temperate fallback for NaN coord, got %d", v)
	}
	var nilSession *session
	nilSession.tickPlayerRest()
	var nilServer *Server
	nilServer.tickPhantomSpawns(nil)
}
