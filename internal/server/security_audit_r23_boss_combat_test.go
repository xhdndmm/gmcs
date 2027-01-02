package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestR23ConsumeArrowMatchingGuardsAndItemMismatch(t *testing.T) {
	if consumeArrowMatching(nil, 0, 1) {
		t.Fatal("expected nil player consumeArrowMatching to return false")
	}
	p := &session{}
	p.reconfiguring.Store(true)
	p.inventory.Set(item.SlotHotbarStart, item.Stack{ItemID: 42, Count: 3})
	// Wrong expected item ID must not consume.
	if consumeArrowMatching(p, item.SlotHotbarStart, 99) {
		t.Fatal("expected mismatched expectedItemID to fail")
	}
	if got := p.inventory.Get(item.SlotHotbarStart); got.ItemID != 42 || got.Count != 3 {
		t.Fatalf("expected stack unchanged after mismatch, got %+v", got)
	}
	// Matching expected item ID consumes exactly 1.
	if !consumeArrowMatching(p, item.SlotHotbarStart, 42) {
		t.Fatal("expected matching expectedItemID to succeed")
	}
	if got := p.inventory.Get(item.SlotHotbarStart); got.ItemID != 42 || got.Count != 2 {
		t.Fatalf("expected count 2 after consume, got %+v", got)
	}
}

func TestR23CombatItemsNilAndNonFiniteGuards(t *testing.T) {
	var nilSess *session
	var nilSrv *Server
	nilSess.disableShield()
	if nilSess.canBlockDamage(5, 0, &[3]float64{1, 0, 0}) {
		t.Fatal("expected nil session canBlockDamage to return false")
	}
	if nilSess.tryBlockDamage(nilSrv, 5, 0, &[3]float64{1, 0, 0}) {
		t.Fatal("expected nil server/session tryBlockDamage to return false")
	}
	if got := nilSess.playerFallDistance(0); got != 0 {
		t.Fatalf("expected 0 fall distance on nil session, got %v", got)
	}
	if got := nilSess.maceSmashFallDistance(item.Stack{}, 0); got != 0 {
		t.Fatalf("expected 0 mace smash fall distance on nil session, got %v", got)
	}
	nilSrv.playMaceSmashEffects(nil, 5)
	if got := nilSrv.maceSmashKnockbackNearby(nil, 0, 0, 5); got != nil {
		t.Fatalf("expected nil packets from nil server, got %v", got)
	}

	p := &session{server: &Server{}}
	p.airborne.Store(true)
	p.fallStartY = 100
	if got := p.playerFallDistance(math.NaN()); got != 0 {
		t.Fatalf("expected 0 fall distance for NaN y, got %v", got)
	}
	if got := p.playerFallDistance(math.Inf(-1)); got != 0 {
		t.Fatalf("expected 0 fall distance for -Inf y, got %v", got)
	}
	p.setPlayerPosition(math.NaN(), 64, 0, 0, 0)
	p.blocking.Store(true)
	if p.canBlockDamage(5, 0, &[3]float64{0, 64, 1}) {
		t.Fatal("expected NaN player position not to block damage")
	}

	srv := &Server{
		mobs: map[int32]*mob{
			1: nil,
			2: {ID: 2, Dim: world.DimensionOverworld, X: math.NaN(), Y: 64, Z: 0},
		},
	}
	target := &mob{ID: 3, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	if got := srv.maceSmashKnockbackNearby(target, math.Inf(1), 0, 6); got != nil {
		t.Fatalf("expected nil packets for Inf centerX, got %v", got)
	}
	if got := srv.maceSmashKnockbackNearby(target, 0, 0, 6); len(got) != 0 {
		t.Fatalf("expected no knockback packets for nil/NaN mobs, got %d", len(got))
	}
}

func TestR23DragonNilAndNonFiniteGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.tickDragon(nil)
	nilSrv.dragonBreath(1, 0, 64, 0, nil)
	nilSrv.destroyDragonCrystalBy(&endCrystal{}, nil)
	nilSrv.damageDragon(nil, nil, 5)
	if nilSrv.tryAttackDragonCrystal(nil, 1) {
		t.Fatal("expected nil server tryAttackDragonCrystal to return false")
	}
	if nilSrv.spawnDragonFireball(1, 0, 64, 0, 10, 64, 10) != nil {
		t.Fatal("expected nil server spawnDragonFireball to return nil")
	}

	srv := &Server{dragonFireballTypeID: 1, dragonTypeID: 1}
	if srv.spawnDragonFireball(1, 0, 64, 0, math.NaN(), 64, 0) != nil {
		t.Fatal("expected NaN target fireball to be rejected")
	}
	if srv.spawnDragonFireball(1, math.Inf(1), 64, 0, 0, 64, 0) != nil {
		t.Fatal("expected Inf origin fireball to be rejected")
	}
	if got := dragonBeamTarget(math.NaN(), 64, 0); got != ([3]int{}) {
		t.Fatalf("expected zero beam target for NaN coord, got %v", got)
	}
	crystals := []*endCrystal{
		nil,
		{ID: 1, Dim: world.DimensionEnd, X: math.NaN(), Y: 70, Z: 0},
		{ID: 2, Dim: world.DimensionEnd, X: 5, Y: 70, Z: 0},
	}
	if got := dragonCrystalBeamTargetsNear(crystals, 0, 70, 0); len(got) != 1 || got[0].id != 2 {
		t.Fatalf("expected only finite crystal id=2, got %+v", got)
	}
	if got := r1707DragonCrystalBeamTargetsNearBuf(crystals, math.NaN(), 70, 0, nil); len(got) != 0 {
		t.Fatalf("expected empty buf result for NaN dragon coord, got %+v", got)
	}
	if got := dragonCrystalY(nil, math.NaN(), 0); got != dragonCrystalHeight {
		t.Fatalf("expected fallback crystal height for NaN coord, got %v", got)
	}
	if got := srv.tryAttackDragonCrystal(&session{}, 99); got {
		t.Fatal("expected missing crystal attack to return false")
	}
}

func TestR23DragonPhasesNonFiniteAndBreathCloudCap(t *testing.T) {
	srv := &Server{}
	d := &dragonEntity{
		ID: 1, Dim: world.DimensionEnd,
		X: 0, Y: 70, Z: 0,
		VelocityX: math.NaN(), VelocityY: math.Inf(1), VelocityZ: math.NaN(),
		Yaw: float32(math.NaN()), YawA: float32(math.Inf(-1)),
	}
	d.dragonFly(dragonPhaseHoldingPattern, dragonPathPoint{X: 10, Y: 70, Z: 10}, true)
	if !isFiniteFloat64(d.X) || !isFiniteFloat64(d.Y) || !isFiniteFloat64(d.Z) ||
		!isFiniteFloat64(d.VelocityX) || !isFiniteFloat64(d.VelocityY) || !isFiniteFloat64(d.VelocityZ) ||
		!isFiniteFloat32(d.Yaw) || !isFiniteFloat32(d.YawA) {
		t.Fatalf("expected dragonFly to sanitize non-finite velocity/yaw, got %+v", d)
	}
	d.PhaseTargetValid = true
	d.PhaseTarget = dragonPathPoint{X: math.NaN(), Y: 70, Z: 0}
	if !d.dragonOffCourse() {
		t.Fatal("expected NaN target distance to be treated as off-course")
	}

	// Set phase with out-of-range enum must not panic.
	d.Phase = dragonPhase(250)
	srv.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)

	// Nil cloud inside BreathClouds must not panic on phase end.
	d.BreathClouds = []*dragonBreathCloud{nil}
	d.FlameCloudID = 123
	d.endDragonPhaseLocked(dragonPhaseSittingFlaming)

	// BreathClouds cap must prevent unbounded growth in dragonFlameTickLocked.
	d.X, d.Y, d.Z = 0, 70, 0
	d.BreathClouds = make([]*dragonBreathCloud, maxDragonBreathClouds)
	d.FlameTicks = dragonFlameWarmup - 1
	srv.dragonFlameTickLocked(d)
	if len(d.BreathClouds) != maxDragonBreathClouds {
		t.Fatalf("expected BreathClouds capped at %d, got %d", maxDragonBreathClouds, len(d.BreathClouds))
	}

	// Non-finite player position must not be returned by proximity helpers.
	nanPlayer := &session{}
	nanPlayer.joined.Store(true)
	nanPlayer.pose.Store(&playerPose{x: math.NaN(), y: 70, z: 0, dim: world.DimensionEnd})
	if got := dragonNearbyPlayers(srv, d, []*session{nanPlayer}, 64); len(got) != 0 {
		t.Fatalf("expected NaN player excluded, got %d", len(got))
	}
	if got := dragonNearestPlayerTo(srv, d, []*session{nanPlayer}, dragonPathPoint{}); got != nil {
		t.Fatalf("expected NaN player excluded from nearest, got %v", got)
	}
	if srv.dragonSenses(d, nanPlayer) {
		t.Fatal("expected NaN player sight check to return false")
	}
}

func TestR23WitherBreakTargetsExtremeCoords(t *testing.T) {
	srv := &Server{}
	m := &mob{Kind: mobWither, X: 1e20, Y: 64, Z: 0}
	if got := srv.witherBreakTargets(&world.World{}, m); got != nil {
		t.Fatalf("expected nil break targets for out-of-border X, got %v", got)
	}
	m.X = 0
	m.Y = 1e9
	if got := srv.witherBreakTargets(&world.World{}, m); got != nil {
		t.Fatalf("expected nil break targets for extreme Y, got %v", got)
	}
}

func TestR23RaidNilNegativeAndNonFiniteGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.tickRaids(nil)
	nilSrv.spawnRaidWave(&raidState{}, 0)
	nilSrv.finishRaid(raidEnding{raid: &raidState{}})
	if got := nilSrv.raidBossBarViews(); got != nil {
		t.Fatalf("expected nil boss bars on nil server, got %v", got)
	}

	srv := &Server{
		mobsEnabled: true,
		raids: map[int32]*raidState{
			1: nil,
			2: {ID: 2, Dim: world.DimensionOverworld, CenterX: math.NaN(), CenterZ: 0, Delay: -5, Wave: -2},
		},
	}
	srv.tickRaids(nil)
	if _, ok := srv.raids[1]; ok {
		t.Fatal("expected nil raid entry pruned by tickRaids")
	}
	if r := srv.raids[2]; r != nil && (r.Delay < 0 || r.Wave < 0) {
		t.Fatalf("expected negative delay/wave normalized, got delay=%d wave=%d", r.Delay, r.Wave)
	}
	if got := srv.raidBossBarViews(); len(got) != 1 {
		t.Fatalf("expected 1 boss bar view after pruning nil raid, got %d", len(got))
	}
	p := &session{}
	p.joined.Store(true)
	p.pose.Store(&playerPose{x: math.NaN(), y: 64, z: 0, dim: world.DimensionOverworld})
	r := &raidState{Dim: world.DimensionOverworld, CenterX: 0, CenterZ: 0}
	if got := raidNearbyPlayers([]*session{p}, r); got != 0 {
		t.Fatalf("expected NaN player excluded from raidNearbyPlayers, got %d", got)
	}
}

func TestR23TrialSpawnerCapsAndNilGuards(t *testing.T) {
	// Negative index in trialSpawnerSpawnOffset must not panic.
	_ = trialSpawnerSpawnOffset(-1)
	_ = trialSpawnerSpawnOffset(-100)

	// Restored runtime caps ticks and mob IDs.
	manyIDs := make([]int32, maxTrialSpawnerMobIDs+50)
	for i := range manyIDs {
		manyIDs[i] = int32(i + 1)
	}
	rt := trialSpawnerRuntimeFromEntity(world.BlockEntity{
		TrialSpawnerCooldown:    math.MaxInt32,
		TrialSpawnerRewardTicks: -10,
		TrialSpawnerEjectTicks:  maxTrialSpawnerTicks + 999,
		TrialSpawnerMobIDs:      manyIDs,
	})
	if rt == nil {
		t.Fatal("expected non-nil runtime")
	}
	if rt.Cooldown != maxTrialSpawnerTicks || rt.RewardTicks != 0 || rt.EjectTicks != maxTrialSpawnerTicks {
		t.Fatalf("unexpected clamped ticks: %+v", rt)
	}
	if len(rt.MobIDs) != maxTrialSpawnerMobIDs {
		t.Fatalf("expected MobIDs capped at %d, got %d", maxTrialSpawnerMobIDs, len(rt.MobIDs))
	}

	var nilSrv *Server
	nilSrv.restoreTrialSpawner(world.DimensionOverworld, [3]int{}, world.BlockEntity{TrialSpawnerCooldown: 5})
	nilSrv.setTrialSpawnerBlockState(world.DimensionOverworld, [3]int{}, false, 0)
	nilSrv.completeTrialSpawnerReward(trialSpawnerReward{})
	nilSrv.tickTrialSpawners()
	nilSrv.removeTrialSpawner(world.DimensionOverworld, 0, 0, 0)
	if nilSrv.tryUseTrialSpawner(&session{}, nil, world.DimensionOverworld, 0, 0, 0, 0) {
		t.Fatal("expected nil server tryUseTrialSpawner to return false")
	}

	// Nil runtime entry in tickTrialSpawners must be pruned cleanly.
	srv := &Server{
		trialSpawners: map[trialChamberBlockKey]*trialSpawnerRuntime{
			{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}: nil,
		},
	}
	srv.tickTrialSpawners()
	if len(srv.trialSpawners) != 0 {
		t.Fatalf("expected nil runtime pruned, got %d", len(srv.trialSpawners))
	}

	// restoreTrialSpawner respects maxActiveTrialSpawners.
	srv.trialSpawners = make(map[trialChamberBlockKey]*trialSpawnerRuntime, maxActiveTrialSpawners)
	for i := 0; i < maxActiveTrialSpawners; i++ {
		srv.trialSpawners[trialChamberBlockKey{dim: world.DimensionOverworld, x: i, y: 64, z: 0}] = &trialSpawnerRuntime{}
	}
	srv.restoreTrialSpawner(world.DimensionOverworld, [3]int{99999, 64, 0}, world.BlockEntity{TrialSpawnerCooldown: 10})
	if len(srv.trialSpawners) != maxActiveTrialSpawners {
		t.Fatalf("expected trialSpawners capped at %d, got %d", maxActiveTrialSpawners, len(srv.trialSpawners))
	}
}
