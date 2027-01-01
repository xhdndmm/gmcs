//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestSecurityR8MobPathCheckNilGuards(t *testing.T) {
	var nilCheck *mobPathCheck
	if nilCheck.Passable(0, 64, 0) {
		t.Fatal("nil mobPathCheck must return false")
	}
	emptyCheck := &mobPathCheck{mode: mobPathModeGround3D}
	if emptyCheck.Passable(0, 64, 0) {
		t.Fatal("mobPathCheck with nil server/world must return false")
	}
}

func TestSecurityR8AxolotlAndDolphinNaNAndSpectator(t *testing.T) {
	s := &Server{
		mobs: make(map[int32]*mob),
	}
	axolotl := &mob{ID: 1, Kind: mobAxolotl, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	nanCod := &mob{ID: 2, Kind: mobCod, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	validCod := &mob{ID: 3, Kind: mobCod, Dim: world.DimensionOverworld, X: 2, Y: 64, Z: 0}
	s.mobs[1] = axolotl
	s.mobs[2] = nanCod
	s.mobs[3] = validCod

	ctx := &aiContext{s: s, m: axolotl}
	senseAxolotl(ctx)
	if ctx.mobPrey == nil || ctx.mobPrey.ID != validCod.ID {
		t.Fatalf("senseAxolotl selected %v, want valid cod ID %d", ctx.mobPrey, validCod.ID)
	}

	// Non-finite target or nil context must return false without mutating coords.
	if axolotlSwimToward(nil, 1, 64, 1, 0.2) {
		t.Fatal("axolotlSwimToward(nil, ...) must return false")
	}
	w := &world.World{}
	ctx.w = w
	if axolotlSwimToward(ctx, math.NaN(), 64, 0, 0.2) {
		t.Fatal("axolotlSwimToward with NaN target must return false")
	}
	if !finiteFloat(axolotl.X) || !finiteFloat(axolotl.Y) || !finiteFloat(axolotl.Z) {
		t.Fatalf("axolotl coords became non-finite: %v %v %v", axolotl.X, axolotl.Y, axolotl.Z)
	}

	// Dolphin guide must reject spectator owner and non-finite guide target.
	spec := &session{name: "spec", writer: io.Discard}
	spec.joined.Store(true)
	spec.setGameMode(uint8(config.GameModeSpectator))
	spec.setDimension(world.DimensionOverworld)
	s.players = map[[16]byte]*session{{1}: spec}

	dolphin := &mob{ID: 4, Kind: mobDolphin, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ds := dolphin.dolphinState()
	ds.GuideTicks = 100
	ds.GuidePlayer = "spec"
	ds.GuideX = 10
	ds.GuideZ = 10
	dCtx := &aiContext{s: s, w: w, m: dolphin}
	if s.tickDolphinGuideMove(dCtx, 0.2) {
		t.Fatal("tickDolphinGuideMove must not follow spectator owner")
	}
	if ds.GuideTicks != 0 {
		t.Fatalf("GuideTicks = %d, want 0 after spectator owner", ds.GuideTicks)
	}

	ds.GuideTicks = 100
	ds.GuidePlayer = ""
	ds.GuideX = math.NaN()
	ds.GuideZ = 10
	if s.tickDolphinGuideMove(dCtx, 0.2) {
		t.Fatal("tickDolphinGuideMove must reject NaN guide target")
	}
}

func TestSecurityR8PufferfishUnjoinedAndNaN(t *testing.T) {
	puffer := &mob{ID: 1, Kind: mobPufferfish, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	unjoined := &session{name: "unjoined", writer: io.Discard}
	unjoined.joined.Store(false)
	unjoined.setDimension(world.DimensionOverworld)

	nanPlayer := &session{name: "nan", writer: io.Discard}
	nanPlayer.joined.Store(true)
	nanPlayer.setDimension(world.DimensionOverworld)

	ctx := &aiContext{
		m: puffer,
		targets: []mobTargetPlayer{
			{player: unjoined, dim: world.DimensionOverworld, x: 0.5, y: 64, z: 0.5, attackable: true},
			{player: nanPlayer, dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0},
		},
	}
	sensePufferfish(ctx)
	if ctx.playerTarget != nil {
		t.Fatalf("sensePufferfish selected %q, want nil", ctx.playerTarget.name)
	}
}

func TestSecurityR8RavagerNilAndNaNGuards(t *testing.T) {
	w := &world.World{}
	// Nil ctx.s must not panic.
	ravagerBreakLeaves(&aiContext{w: w, m: &mob{Kind: mobRavager, X: 0, Y: 64, Z: 0}})

	s := &Server{}
	s.rules.mobGriefing.Store(true)
	// NaN/Inf coords must not panic or hang in unbounded loop.
	ravagerBreakLeaves(&aiContext{s: s, w: w, m: &mob{Kind: mobRavager, X: math.NaN(), Y: 64, Z: 0}})
	ravagerBreakLeaves(&aiContext{s: s, w: w, m: &mob{Kind: mobRavager, X: math.Inf(1), Y: 64, Z: 0}})

	// ravagerBlockedByItem with nil server or NaN x/z must not panic or emit NaN velocity.
	var nilServer *Server
	rav := &mob{ID: 10, Kind: mobRavager}
	nilServer.ravagerBlockedByItem(rav, nil, 0, 64, 0)

	p := &session{entityID: 99, writer: io.Discard}
	p.setPlayerPosition(1, 64, 0, 0, 0)
	s.ravagerBlockedByItem(rav, p, math.NaN(), 64, 0)
}

func TestSecurityR8EvokerFangsCapNaNAndSpectator(t *testing.T) {
	s := &Server{
		evokerFangTypeID: 42,
		evokerFangs:      make(map[int32]*evokerFang),
	}
	target := &session{entityID: 7, name: "p", writer: io.Discard}
	target.joined.Store(true)
	target.setDimension(world.DimensionOverworld)
	target.setPlayerPosition(5, 64, 5, 0, 0)

	// Non-finite origin must not spawn fangs.
	s.spawnEvokerFangPattern(pendingEvokerFang{
		dim:    world.DimensionOverworld,
		x:      math.NaN(),
		y:      64,
		z:      0,
		target: target,
	})
	if len(s.evokerFangs) != 0 {
		t.Fatalf("expected 0 fangs for NaN origin, got %d", len(s.evokerFangs))
	}

	// Fill to cap and verify additional patterns do not exceed maxActiveEvokerFangs.
	for i := int32(1); i <= maxActiveEvokerFangs; i++ {
		s.evokerFangs[i] = &evokerFang{ID: i, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Warmup: 10, Life: 20}
	}
	s.spawnEvokerFangPattern(pendingEvokerFang{
		dim:    world.DimensionOverworld,
		x:      0,
		y:      64,
		z:      0,
		target: target,
	})
	if len(s.evokerFangs) != maxActiveEvokerFangs {
		t.Fatalf("evokerFangs len = %d, want capped at %d", len(s.evokerFangs), maxActiveEvokerFangs)
	}

	// Nil and NaN entries in evokerFangs must be cleaned up safely by tickEvokerFangs.
	s.evokerFangs[9999] = nil
	s.evokerFangs[10000] = &evokerFang{ID: 10000, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	s.tickEvokerFangs([]*session{target})
	if _, ok := s.evokerFangs[9999]; ok {
		t.Fatal("nil evokerFang entry was not pruned")
	}
	if _, ok := s.evokerFangs[10000]; ok {
		t.Fatal("NaN evokerFang entry was not pruned")
	}

	// Fallback direct-damage path (evokerFangTypeID == 0) must skip spectator.
	s.evokerFangTypeID = 0
	target.setGameMode(uint8(config.GameModeSpectator))
	s.spawnEvokerFangPattern(pendingEvokerFang{
		dim:    world.DimensionOverworld,
		x:      0,
		y:      64,
		z:      0,
		target: target,
	})
}

func TestSecurityR8PatrolSpectatorCapAndNilGuard(t *testing.T) {
	s := &Server{
		patrols: map[int32]*patrolState{1: nil},
		mobs:    make(map[int32]*mob),
	}
	s.prunePatrols()
	if len(s.patrols) != 0 {
		t.Fatalf("nil patrol entry was not pruned: %v", s.patrols)
	}

	spec := &session{name: "spec", writer: io.Discard}
	spec.joined.Store(true)
	spec.setGameMode(uint8(config.GameModeSpectator))
	if got := s.patrolTargetPlayer([]*session{nil, spec}); got != nil {
		t.Fatalf("patrolTargetPlayer selected %q, want nil for spectator", got.name)
	}
}

func TestSecurityR8SpawnQuotaOverflowAndRadiusCap(t *testing.T) {
	if got := vanillaMobCategoryCap(70, math.MaxInt, 100); got != 100 {
		t.Fatalf("vanillaMobCategoryCap overflowed: got %d, want 100", got)
	}
	if got := vanillaMobCategoryCap(-5, 100, 100); got != 0 {
		t.Fatalf("vanillaMobCategoryCap negative maxInstances = %d, want 0", got)
	}
	s := &Server{}
	s.config.ViewDistance = 100000
	p := &session{name: "p", writer: io.Discard}
	p.joined.Store(true)
	p.setDimension(world.DimensionOverworld)
	p.setPlayerPosition(0, 64, 0, 0, 0)
	count := s.spawnableMobChunkCount(world.DimensionOverworld, []*session{nil, p})
	// maxSpawnableChunkRadius = 32 -> (2*32+1)^2 = 4225
	if count > (2*32+1)*(2*32+1) {
		t.Fatalf("spawnableMobChunkCount uncapped: got %d", count)
	}
}

func TestSecurityR8WeatherDurationClampAndNilGuards(t *testing.T) {
	s := &Server{}
	s.setWeatherParameters(-50, -100, true, false)
	ws := s.weatherSnapshot()
	if ws.clearTicks != 0 || ws.rainTicks != 0 || ws.thunderTicks != 0 {
		t.Fatalf("negative weather durations not clamped: %+v", ws)
	}

	// Must not panic on nil player in broadcastToOverworld or nil world in skyExposedAt.
	s.broadcastToOverworld([]byte{0x01}, []*session{nil})
	if skyExposedAt(nil, 0, 64, 0) {
		t.Fatal("skyExposedAt(nil, ...) must return false")
	}

	// weatherUniform on wide range must not panic.
	_ = s.weatherUniform(math.MinInt32, math.MaxInt32)
}

func TestSecurityR8PrecipitationOverflowAndNilGuards(t *testing.T) {
	if got := precipitationSamplesForTick(math.MaxInt, 16); got != precipitationMaxSampleBudget {
		t.Fatalf("precipitationSamplesForTick overflowed: got %d, want %d", got, precipitationMaxSampleBudget)
	}
	if _, ok := motionBlockingColumnAt(nil, 0, 0); ok {
		t.Fatal("motionBlockingColumnAt(nil, ...) must return false")
	}
	s := &Server{}
	s.rainingFlag.Store(true)
	if s.tryPrecipitation(nil, 0, 0) {
		t.Fatal("tryPrecipitation(nil, ...) must return false")
	}
	// Nil players in tickPrecipitation / tickMeltSampling must not panic.
	s.tickPrecipitation([]*session{nil})
	s.tickMeltSampling([]*session{nil})
}

func TestSecurityR8TreesAndVinesNilAndYBounds(t *testing.T) {
	s := &Server{}
	if sapling2x2Patch(nil, 0, 64, 0, saplingOakBlockName) {
		t.Fatal("sapling2x2Patch(nil, ...) must return false")
	}
	w := &world.World{}
	if sapling2x2Patch(w, 0, world.WorldMinY-10, 0, saplingOakBlockName) {
		t.Fatal("sapling2x2Patch out-of-bounds Y must return false")
	}
	if growthRectLoaded(nil, 0, 1, 0, 1) {
		t.Fatal("growthRectLoaded(nil, ...) must return false")
	}
	if s.applySaplingBoneMeal(nil, world.DimensionOverworld, [3]int{0, 64, 0}, saplingOakBlockName) {
		t.Fatal("applySaplingBoneMeal(nil, ...) must return false")
	}
	if mask := vinePlacementMask(nil, 0, 64, 0); mask != 0 {
		t.Fatalf("vinePlacementMask(nil, ...) = %d, want 0", mask)
	}
	if mask := vinePlacementMask(w, 0, world.WorldMinY-10, 0); mask != 0 {
		t.Fatalf("vinePlacementMask out-of-bounds Y = %d, want 0", mask)
	}
	// Must not panic on nil world or out-of-bounds Y in spreadVineHorizontal.
	s.spreadVineHorizontal(nil, containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}, 0, vineHorizontalDirections[0])
	s.spreadVineHorizontal(w, containerKey{dim: world.DimensionOverworld, x: 0, y: world.WorldMinY + world.WorldHeight + 5, z: 0}, 0, vineHorizontalDirections[0])
}
