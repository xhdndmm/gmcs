package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
)

func TestSecurityR9WardenBrainTargetNilAndSpectator(t *testing.T) {
	if target, dist := wardenBrainTarget(nil); target != nil || dist != 0 {
		t.Fatalf("wardenBrainTarget(nil) = (%v, %v), want (nil, 0)", target, dist)
	}
	spec := &session{}
	spec.gameMode.Store(uint32(config.GameModeSpectator))
	ctx := &aiContext{
		stats: mobStats{followRange: 16},
		senses: aiSenses{
			nearest:         spec,
			nearestDistance: 4,
		},
	}
	if target, _ := wardenBrainTarget(ctx); target != nil {
		t.Fatalf("wardenBrainTarget should ignore spectator, got %v", target)
	}
	if wardenFightCanUse(nil) {
		t.Fatal("wardenFightCanUse(nil) should be false")
	}
}

func TestSecurityR9WardenNilCtxNoPanic(t *testing.T) {
	var s *Server
	s.setWardenPose(nil, wardenPoseStanding)
	wardenIdleTick(nil)
	wardenFightTick(nil)
}

func TestSecurityR9BreezeNilAndNonFiniteNoPanic(t *testing.T) {
	var s *Server
	s.setBreezePose(nil, breezePoseStanding)
	breezeFightTick(nil)
	if breezeCanLongJump(nil, nil) {
		t.Fatal("breezeCanLongJump(nil, nil) should be false")
	}
	m := &mob{X: math.NaN(), Y: 64, Z: 0}
	if breezeCanLongJump(nil, m) {
		t.Fatal("breezeCanLongJump with NaN X should be false")
	}
}

func TestSecurityR9PhantomNilAndSpectator(t *testing.T) {
	if phantomFightCanUse(nil) {
		t.Fatal("phantomFightCanUse(nil) should be false")
	}
	if phantomTouchingTarget(nil) {
		t.Fatal("phantomTouchingTarget(nil) should be false")
	}
	phantomFightStart(nil)
	phantomFightTick(nil)
	phantomSweepTick(nil, nil)
	phantomCircleTick(nil)
	phantomCircleStart(nil)
	phantomEnsureAnchor(nil)
	phantomSetAnchorAboveTarget(nil, nil)
	phantomSelectNext(nil)
	phantomPanicTick(nil)
}

func TestSecurityR9PiglinNilAndNonFinite(t *testing.T) {
	var s *Server
	if prey := s.nearestPiglinHuntPreyLocked(nil); prey != nil {
		t.Fatalf("expected nil prey, got %v", prey)
	}
	if handled, moved := s.tickPiglinBabyRide(nil, nil); handled || moved {
		t.Fatalf("expected (false, false), got (%v, %v)", handled, moved)
	}
	if handled, moved := s.tickPiglinHunt(nil, nil, mobStats{}, nil, nil); handled || moved {
		t.Fatalf("expected (false, false), got (%v, %v)", handled, moved)
	}
	if _, _, ok := s.nearestPiglinRepellent(nil, nil); ok {
		t.Fatal("expected false for nil server/world/mob")
	}
}

func TestSecurityR9EndermanNilAndNonFinite(t *testing.T) {
	var s *Server
	if s.teleportEnderman(nil) {
		t.Fatal("expected false for nil server/mob")
	}
	if endermanPickupPathClear(nil, nil, 0, 0, 0) {
		t.Fatal("expected false for nil world/mob")
	}
	if _, ok := s.tickEndermanCarry(nil, nil, nil); ok {
		t.Fatal("expected false for nil server/world/mob")
	}
	s.dropEndermanCarriedBlock(pendingEndermanCarriedDrop{x: math.NaN(), y: 0, z: 0, state: 1})
	if _, ok := s.tickEndermanTeleport(nil); ok {
		t.Fatal("expected false for nil server/mob")
	}
}

func TestSecurityR9DragonPathfindingNilAndBounds(t *testing.T) {
	var d *dragonEntity
	if state := d.findDragonPathPoints(0, 1, nil, 0); state.Valid {
		t.Fatal("expected invalid path for nil dragon")
	}
	d = &dragonEntity{}
	if state := d.findDragonPathPoints(-1, 1, nil, 0); state.Valid {
		t.Fatal("expected invalid path for negative from index")
	}
	var h dragonPathHeap
	h.init()
	h.insert(-1)
	h.insert(dragonNodeCount)
	h.changeCost(0, float32(math.NaN()))
	h.changeCost(-1, 1.0)
	if h.size != 0 {
		t.Fatalf("expected empty heap after invalid inserts, got size %d", h.size)
	}
}

func TestSecurityR9VillagerOfferBoundsAndPriceMultiplier(t *testing.T) {
	if _, ok := buildVillagerOffer(villagerTrade{
		buy: "minecraft:emerald", buyCount: 65,
		sell: "minecraft:apple", sellCount: 1,
	}); ok {
		t.Fatal("expected oversized buyCount > 64 to be rejected")
	}
	offer, ok := buildVillagerOffer(villagerTrade{
		buy: "minecraft:emerald", buyCount: 1,
		sell: "minecraft:apple", sellCount: 1,
		priceMultiplier: float32(math.NaN()),
	})
	if !ok {
		t.Fatal("expected valid trade with NaN priceMultiplier to normalize")
	}
	if !isFiniteFloat32(offer.PriceMultiplier) || offer.PriceMultiplier < 0 {
		t.Fatalf("expected finite non-negative PriceMultiplier, got %v", offer.PriceMultiplier)
	}
}

func TestSecurityR9WanderingTraderAndSpawnersNil(t *testing.T) {
	var s *Server
	s.tickWanderingTrader(nil)
	if !s.wanderingTraderDespawnDue(nil, nil) {
		t.Fatal("expected despawnDue=true for nil server/state")
	}
	if s.wanderingTraderNearby(nil) {
		t.Fatal("expected nearby=false for nil server")
	}
	if id := s.spawnWanderingTraderNearPlayer(nil); id != 0 {
		t.Fatalf("expected 0 for nil server, got %d", id)
	}
	s.despawnWanderingTrader(1, nil)
	s.closeWanderingTraderWindows(1, nil)
	if got := s.mobHexUUID(1); got != "" {
		t.Fatalf("expected empty UUID for nil server, got %q", got)
	}
	if id := s.findMobIDByHexUUID("00", mobWanderingTrader); id != 0 {
		t.Fatalf("expected 0 for nil server, got %d", id)
	}
	s.tickIronGolemBuilds(nil)
	if s.tryBuildIronGolem(0, nil, 0, 0, 0) {
		t.Fatal("expected false for nil server/world")
	}
	if s.canSpawnerSpawn(0, 0, 0, 0, mobZombie) {
		t.Fatal("expected false for nil server")
	}
	s.tickSpawners(nil)
}
