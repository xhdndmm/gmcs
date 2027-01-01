package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestSecurityR6SessionOutputNilConnAndWriter(t *testing.T) {
	s := &session{}
	s.kickWithMessage("test kick")

	out := &sessionOutput{
		session:  s,
		messages: make(chan outboundMessage, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	close(out.stop)
	out.loop()
}

func TestSecurityR6PlayerMetadataNilAndNonFinite(t *testing.T) {
	var s Server
	if storeShoulderParrot(nil, shoulderParrotSnapshot{}) {
		t.Fatalf("expected false when storing shoulder parrot for nil player")
	}
	if left, right := takeShoulderParrots(nil); left != nil || right != nil {
		t.Fatalf("expected nil shoulder parrots for nil player")
	}
	if left, right, hasLeft, hasRight := shoulderParrotVariants(nil); left != 0 || right != 0 || hasLeft || hasRight {
		t.Fatalf("expected empty variants for nil player, got %d, %d, %v, %v", left, right, hasLeft, hasRight)
	}
	s.broadcastShoulderParrotAmbient(nil)

	snap := decodeShoulderParrotRecord(&shoulderParrotRecord{
		Health: float32(math.NaN()),
		Yaw:    float32(math.Inf(1)),
		Pitch:  float32(math.Inf(-1)),
	})
	if snap == nil {
		t.Fatal("expected non-nil snapshot")
	}
	if math.IsNaN(float64(snap.health)) || math.IsInf(float64(snap.health), 0) || snap.health <= 0 {
		t.Fatalf("expected sanitized positive health, got %v", snap.health)
	}
	if math.IsNaN(float64(snap.yaw)) || math.IsInf(float64(snap.yaw), 0) || snap.yaw != 0 {
		t.Fatalf("expected sanitized yaw 0, got %v", snap.yaw)
	}
	if math.IsNaN(float64(snap.pitch)) || math.IsInf(float64(snap.pitch), 0) || snap.pitch != 0 {
		t.Fatalf("expected sanitized pitch 0, got %v", snap.pitch)
	}
}

func TestSecurityR6RegionSchedulerClampAndCoords(t *testing.T) {
	rs := NewRegionScheduler(math.MaxInt, 1)
	if rs == nil {
		t.Fatal("expected non-nil RegionScheduler")
	}
	if rs.mergeRadius > maxRegionMergeRadius {
		t.Fatalf("mergeRadius %d exceeds cap %d", rs.mergeRadius, maxRegionMergeRadius)
	}

	s := &Server{}
	pNaN := &session{writer: io.Discard}
	pNaN.joined.Store(true)
	poseNaN := *pNaN.loadPose()
	poseNaN.x = math.NaN()
	pNaN.pose.Store(&poseNaN)

	pInf := &session{writer: io.Discard}
	pInf.joined.Store(true)
	poseInf := *pInf.loadPose()
	poseInf.x = math.Inf(1)
	pInf.pose.Store(&poseInf)

	pFar := &session{writer: io.Discard}
	pFar.joined.Store(true)
	pFar.setPlayerPosition(1e9, 64, 0, 0, 0)

	active := s.collectActiveRegionChunks([]*session{nil, pNaN, pInf, pFar})
	if len(active) != 0 {
		t.Fatalf("expected no active region chunks for invalid player coords, got %v", active)
	}
}

func TestSecurityR6EntityTickAndMovementGuards(t *testing.T) {
	s := &Server{}
	w := &world.World{}
	m := &mob{X: 0, Y: 64, Z: 0}

	s.respawnPlayer(nil)
	s.tickPortals([]*session{nil})
	s.tickHunger([]*session{nil})

	if s.moveMobAway(nil, m, 1, 1, 0.2) {
		t.Fatal("expected false for nil world")
	}
	if s.moveMobAway(w, m, math.NaN(), 1, 0.2) {
		t.Fatal("expected false for NaN fromX")
	}
	if s.moveFlyingMobToward(nil, 1, 64, 1, 0.2) {
		t.Fatal("expected false for nil mob")
	}
	if s.moveFlyingMobToward(m, math.Inf(1), 64, 1, 0.2) {
		t.Fatal("expected false for Inf target")
	}
	if s.moveFlyingMobTowardWorld(nil, m, 1, 64, 1, 0.2) {
		t.Fatal("expected false for nil world")
	}
	if s.moveFlyingMobTowardWorld(w, m, 1, math.NaN(), 1, 0.2) {
		t.Fatal("expected false for NaN target Y")
	}
	if s.moveMobToward(nil, m, 1, 1, 0.2) {
		t.Fatal("expected false for nil world")
	}
	if s.moveMobToward(w, m, 1, math.NaN(), 0.2) {
		t.Fatal("expected false for NaN targetZ")
	}
}

func TestSecurityR6BroadcastAndPerformMobAttackGuards(t *testing.T) {
	s := &Server{}
	p := &session{writer: io.Discard}
	p.setGameMode(uint8(config.GameModeSpectator))

	s.broadcastToNearby(world.DimensionOverworld, []byte{0}, 0, 0, []*session{nil, p})

	// Nil player must not panic.
	s.performMobAttack(pendingAttack{player: nil, roar: true, x: math.NaN(), z: math.NaN()})
	// Spectator player must be ignored.
	s.performMobAttack(pendingAttack{player: p, roar: true, x: 0, y: 64, z: 0})
}
