package server

import (
	"math"
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR4AIWorkerPoolRunCloseRace(t *testing.T) {
	for i := 0; i < 64; i++ {
		p := &aiWorkerPool{}
		p.setMaxWorkers(2)
		var targets [tickDimensionBucketCount][]mobTargetPlayer
		job := aiBatchJob{
			s:            &Server{},
			targetsByDim: &targets,
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			p.run(job)
		}()
		go func() {
			defer wg.Done()
			p.close()
		}()
		wg.Wait()
	}
}

func TestSecurityR4AITargetSightNonFinite(t *testing.T) {
	r := &aiChunkReader{w: &world.World{}}
	cases := [][6]float64{
		{math.NaN(), 0, 0, 1, 0, 0},
		{0, math.Inf(1), 0, 1, 0, 0},
		{0, 0, math.Inf(-1), 1, 0, 0},
		{0, 0, 0, math.NaN(), 0, 0},
		{0, 0, 0, 1, math.Inf(1), 0},
		{0, 0, 0, 1, 0, math.Inf(-1)},
	}
	for _, c := range cases {
		if aiTargetSightSegmentClearWithReader(r, c[0], c[1], c[2], c[3], c[4], c[5]) {
			t.Fatalf("expected false for non-finite sight segment %v", c)
		}
	}
}

func TestSecurityR4ChestTransferCommitClosedAndBounds(t *testing.T) {
	srv := &Server{}
	oc := &containerState{
		closed: true,
		slots:  make([]item.Stack, 2),
	}
	commit := &chestTransferCommit{server: srv, container: oc}
	target := &transferTarget{
		items:   []item.Stack{item.Empty(), item.Empty()},
		touched: []int{-1, 0, 5},
	}
	// Must not panic or mutate closed container.
	commit.apply(target)

	oc.closed = false
	commit.apply(target)
}

func TestSecurityR4PortalsNilWorldAndNonFinite(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	if kind := playerPortalKindAt(nil, world.DimensionOverworld, 0, 64, 0); kind != portalKindNone {
		t.Fatalf("expected portalKindNone for nil world, got %d", kind)
	}
	if kind := playerPortalKindAt(&world.World{}, world.DimensionOverworld, math.NaN(), 64, 0); kind != portalKindNone {
		t.Fatalf("expected portalKindNone for NaN coord, got %d", kind)
	}
	if srv.entityInNetherPortal(world.DimensionOverworld, math.Inf(1), 64, 0) {
		t.Fatalf("expected false for Inf coord")
	}
	if srv.entityInNetherPortal(world.DimensionOverworld, 0, 64, 0) {
		t.Fatalf("expected false for nil world")
	}
	if _, _, _, _, ok := srv.netherPortalDestination(world.DimensionOverworld, 0, 64, 0); ok {
		t.Fatalf("expected false for nil destination world")
	}
	if _, _, _, _, ok := srv.netherPortalDestination(world.DimensionOverworld, math.NaN(), 64, 0); ok {
		t.Fatalf("expected false for NaN destination coord")
	}

	player := newTestSession([16]byte{4}, false)
	player.server = srv
	player.setDimension(world.DimensionOverworld)
	// Must not panic on nil worlds or non-finite coordinates.
	srv.travelThroughNetherPortal(player, math.NaN(), 64, 0, 0, 0)
	srv.travelThroughNetherPortal(player, 0, 64, 0, 0, 0)
	srv.travelThroughEndGateway(player, 0, 64, 0, 0, 0)
	srv.travelThroughEndPortal(player, 0, 64, 0, 0, 0)
	srv.clearPortalsNear(world.DimensionOverworld, 0, 64, 0)
}

func TestSecurityR4MiningGuards(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	player := newTestSession([16]byte{5}, false)
	player.server = srv
	player.setDimension(world.DimensionOverworld)

	// sendBlockCorrection with nil world must not panic.
	player.sendBlockCorrection(0, 64, 0)

	// Nil player must not panic.
	srv.handleBlockBreakAction(nil, protocol.PlayerAction{X: 0, Y: 64, Z: 0})

	// Nil world in startDestroyBlock / stopDestroyBlock must not panic.
	srv.startDestroyBlock(player, protocol.PlayerAction{X: 0, Y: 64, Z: 0})
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.stopDestroyBlock(player, protocol.PlayerAction{X: 0, Y: 64, Z: 0})
}

func TestSecurityR4SculkGuards(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	if srv.sculkVibrationOccluded(nil, 0, 0, 0, 1, 1, 1) {
		t.Fatalf("expected false for nil world")
	}
	if srv.sculkVibrationOccluded(&world.World{}, math.NaN(), 0, 0, 1, 1, 1) {
		t.Fatalf("expected false for NaN vibration source")
	}
	if srv.sculkVibrationOccluded(&world.World{}, 0, 0, 0, math.Inf(1), 1, 1) {
		t.Fatalf("expected false for Inf vibration target")
	}
	srv.scanSculkBlocks(world.DimensionOverworld, math.NaN(), 0, 0, 8, func([3]int, sculkBlockKind, uint16) {
		t.Fatalf("visitor must not be called for NaN center")
	})
	if got := sculkSensorSignalStrengthFor(math.NaN(), 8); got != 1 {
		t.Fatalf("expected 1 for NaN distance, got %d", got)
	}
	if got := sculkSensorSignalStrengthFor(math.Inf(1), 8); got != 1 {
		t.Fatalf("expected 1 for Inf distance, got %d", got)
	}
	srv.summonWarden(world.DimensionOverworld, [3]int{0, 64, 0})
}

func TestSecurityR4DragonGuards(t *testing.T) {
	x, y, z := dragonNormalizeF(float32(math.NaN()), 1, 0)
	if x != 0 || y != 0 || z != 0 {
		t.Fatalf("expected zero vector for NaN input, got (%v, %v, %v)", x, y, z)
	}
	x, y, z = dragonNormalizeF(float32(math.Inf(1)), 0, 0)
	if x != 0 || y != 0 || z != 0 {
		t.Fatalf("expected zero vector for Inf input, got (%v, %v, %v)", x, y, z)
	}
	d := &dragonEntity{X: 1, Y: 70, Z: 2}
	d.dragonFly(dragonPhaseHoldingPattern, dragonPathPoint{X: math.NaN(), Y: 70, Z: 0}, true)
	if d.X != 1 || d.Y != 70 || d.Z != 2 {
		t.Fatalf("expected dragon position unchanged for NaN target, got (%v, %v, %v)", d.X, d.Y, d.Z)
	}
}

func TestSecurityR4CopperGolemAndFarmingGuards(t *testing.T) {
	srv := &Server{
		worlds: map[world.Dimension]*world.World{},
	}
	if srv.tryCopperGolemInteraction(nil, protocol.InteractDetails{}) {
		t.Fatalf("expected false for nil player")
	}
	spectator := newTestSession([16]byte{6}, false)
	spectator.setGameMode(uint8(config.GameModeSpectator))
	if srv.tryCopperGolemInteraction(spectator, protocol.InteractDetails{}) {
		t.Fatalf("expected false for spectator copper golem interaction")
	}
	if srv.tryFarmUse(nil, &world.World{}, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected false for nil player in tryFarmUse")
	}
	if srv.tryFarmUse(spectator, &world.World{}, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected false for spectator in tryFarmUse")
	}
	if srv.tryFarmUse(spectator, nil, protocol.UseItemOn{}, 0) {
		t.Fatalf("expected false for nil world in tryFarmUse")
	}
	// Must not panic on nil world or non-finite values.
	srv.tryTrampleFarmland(world.DimensionOverworld, nil, 0, 64, 0, 0, 2)
	srv.tryTrampleFarmland(world.DimensionOverworld, &world.World{}, 0, math.NaN(), 0, 0, 2)
}
