package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

func TestSecurityR12AIContextGuards(t *testing.T) {
	var nilServer *Server
	if ctx := nilServer.resetAIContext(nil, nil, nil, mobStats{}); ctx != nil {
		t.Fatal("expected nil context for nil server")
	}

	var nilCtx *aiContext
	if nilCtx.navigateCore(0, 64, 0, 1) {
		t.Fatal("expected false for nil aiContext navigateCore")
	}
	if nilCtx.moveAwayCore(0, 0, 1) {
		t.Fatal("expected false for nil aiContext moveAwayCore")
	}
	if nilCtx.sideStepCore() {
		t.Fatal("expected false for nil aiContext sideStepCore")
	}
	nilCtx.queueMove()
	nilCtx.queueLookSync()
	nilCtx.lookAt(1, 2, 3)
	nilCtx.attackPlayer(nil, 5)
	nilCtx.shootArrow(pendingArrow{})

	m := &mob{ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Yaw: 10, Pitch: 20}
	ctx := &aiContext{m: m}
	ctx.lookAt(math.NaN(), 64, 0)
	if m.Yaw != 10 || m.Pitch != 20 {
		t.Fatalf("lookAt(NaN) mutated angles: yaw=%v pitch=%v", m.Yaw, m.Pitch)
	}
	ctx.attackPlayer(&session{}, -1)
	ctx.attackPlayer(&session{}, float32(math.NaN()))
	ctx.attackPlayer(nil, 4)
	if len(ctx.q.attacks) != 0 {
		t.Fatalf("expected no queued attacks for invalid args, got %d", len(ctx.q.attacks))
	}
	ctx.shootArrow(pendingArrow{x: math.Inf(1), damage: 2})
	ctx.shootArrow(pendingArrow{damage: -1})
	if len(ctx.q.arrows) != 0 {
		t.Fatalf("expected no queued arrows for invalid args, got %d", len(ctx.q.arrows))
	}
}

func TestSecurityR12EndermanGuards(t *testing.T) {
	var nilServer *Server
	m := &mob{ID: 1, Kind: mobEnderman, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, CarriedBlock: 1}
	w := &world.World{}

	if nilServer.endermanPlacementClear(m, 0, 64, 0, nil) {
		t.Fatal("expected false for nil server in endermanPlacementClear")
	}
	if nilServer.endermanCanPlaceCarried(w, m, 0, 64, 0, nil) {
		t.Fatal("expected false for nil server in endermanCanPlaceCarried")
	}
	if nilServer.endermanPlaceCarriedAt(w, m, 0, 64, 0, nil) {
		t.Fatal("expected false for nil server in endermanPlaceCarriedAt")
	}
	if _, ok := nilServer.tickEndermanLeaveBlockLocked(w, m, nil); ok {
		t.Fatal("expected false for nil server in tickEndermanLeaveBlockLocked")
	}
	nilServer.applyEndermanBlockPlace(pendingEndermanBlockPlace{dim: world.DimensionOverworld, y: -9999})

	s := &Server{}
	s.rules.mobGriefing.Store(true)
	// Out-of-bounds Y must be rejected.
	if s.endermanCanPlaceCarried(w, m, 0, world.WorldMinY-1, 0, nil) {
		t.Fatal("expected false for Y below WorldMinY")
	}
	if s.endermanCanPlaceCarried(w, m, 0, world.WorldMinY+world.WorldHeight, 0, nil) {
		t.Fatal("expected false for Y above world height")
	}
	// Non-finite mob coordinates must be rejected.
	badMob := &mob{ID: 2, Kind: mobEnderman, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0, CarriedBlock: 1}
	if _, ok := s.endermanLeaveBlockStep(w, badMob, 0, nil); ok {
		t.Fatal("expected false for NaN enderman coordinates")
	}
}

func TestSecurityR12WitherEvokerVexRaiderGuards(t *testing.T) {
	// Nil context guards must not panic.
	if witherFightCanUse(nil) {
		t.Fatal("expected false for nil witherFightCanUse")
	}
	witherFightTick(nil)
	witherFinishFight(nil, false)
	witherIdleTick(nil)
	evokerFightTick(nil)
	vexFightTick(nil)
	vexIdleTick(nil)

	s := &Server{}
	w := &world.World{}
	p := &session{}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})

	wither := &mob{ID: 1, Kind: mobWither, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Health: 300}
	ctx := &aiContext{
		s:      s,
		w:      w,
		m:      wither,
		stats:  mobStats{followRange: 40, walkSpeed: 0.25},
		senses: aiSenses{nearest: p, nearestDistance: math.NaN()},
	}
	if witherFightCanUse(ctx) {
		t.Fatal("expected false for NaN nearestDistance")
	}
	witherFightTick(ctx)
	if len(ctx.q.arrows) != 0 || len(ctx.q.summons) != 0 {
		t.Fatal("expected no arrows/summons for NaN target position")
	}

	// Evoker vex summon cap guard when queue is already full.
	evoker := &mob{ID: 2, Kind: mobEvoker, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	pValid := &session{}
	pValid.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 5, y: 64, z: 0})
	eCtx := &aiContext{
		s:      s,
		w:      w,
		m:      evoker,
		stats:  mobStats{followRange: 24, walkSpeed: 0.25},
		senses: aiSenses{nearest: pValid, nearestDistance: 5},
	}
	for i := 0; i < evokerVexCap; i++ {
		eCtx.q.summons = append(eCtx.q.summons, pendingSummon{dim: world.DimensionOverworld, kind: mobVex})
	}
	evokerFightTick(eCtx)
	if len(eCtx.q.summons) != evokerVexCap {
		t.Fatalf("evoker exceeded vex cap: got %d, want %d", len(eCtx.q.summons), evokerVexCap)
	}

	// Vex non-finite Yaw sanitized on idle tick.
	vex := &mob{ID: 3, Kind: mobVex, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, Yaw: float32(math.NaN())}
	vexIdleTick(&aiContext{s: s, w: w, m: vex})
	if !isFiniteFloat32(vex.Yaw) || vex.Yaw != 2 {
		t.Fatalf("expected vex yaw reset to 2, got %v", vex.Yaw)
	}

	// Raider nil server and non-finite guards.
	var nilServer *Server
	raider := &mob{ID: 4, Kind: mobVindicator, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0}
	if nilServer.nearestRaiderPreyLocked(raider) != nil {
		t.Fatal("expected nil for nil server")
	}
	if s.nearestRaiderPreyLocked(raider) != nil {
		t.Fatal("expected nil for NaN raider")
	}
	if handled, moved := nilServer.tickRaiderPrey(w, raider, mobStats{}, nil, nil); handled || moved {
		t.Fatal("expected false,false for nil server tickRaiderPrey")
	}
	if handled, moved := s.tickRaiderPrey(w, raider, mobStats{}, nil, nil); handled || moved {
		t.Fatal("expected false,false for NaN raider tickRaiderPrey")
	}
}

func TestSecurityR12EntityMetadataNilGuards(t *testing.T) {
	var nilSession *session
	var nilServer *Server
	if nilSession.playerSharedFlags() != 0 {
		t.Fatal("expected 0 for nil session flags")
	}
	if playerSharedFlagsPacket(nil) != nil {
		t.Fatal("expected nil packet for nil player")
	}
	if playerLivingFlagsPacket(nil) != nil {
		t.Fatal("expected nil packet for nil player")
	}
	if playerMainHandPacket(nil) != nil {
		t.Fatal("expected nil packet for nil player")
	}
	if playerCurrentPose(nil) != playerPoseStanding {
		t.Fatal("expected standing pose for nil player")
	}
	if playerSleepingPosPacket(nil) != nil {
		t.Fatal("expected nil packet for nil player")
	}
	if nilServer.playerEntityMetadataPackets(nil) != nil {
		t.Fatal("expected nil packets for nil server/player")
	}
	if playerStateMetadataPackets(nil) != nil {
		t.Fatal("expected nil packets for nil player")
	}
	nilServer.syncPlayerSharedFlags(nil)
	nilServer.syncPlayerInputMetadata(nil)
}
