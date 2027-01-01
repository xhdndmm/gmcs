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

func TestSecurityR7BlockDropsFortuneClampAndOverflow(t *testing.T) {
	if got := clampFortuneLevel(-5); got != 0 {
		t.Fatalf("clampFortuneLevel(-5) = %d, want 0", got)
	}
	if got := clampFortuneLevel(math.MaxInt32); got != maxFortuneLevel {
		t.Fatalf("clampFortuneLevel(MaxInt32) = %d, want %d", got, maxFortuneLevel)
	}

	s := &Server{}
	// randIntBetween should not overflow on wide int32 ranges.
	got := s.randIntBetween(math.MinInt32, math.MaxInt32)
	if got < math.MinInt32 || got > math.MaxInt32 {
		t.Fatalf("randIntBetween out of int32 range: %d", got)
	}
	if eq := s.randIntBetween(42, 42); eq != 42 {
		t.Fatalf("randIntBetween(42, 42) = %d, want 42", eq)
	}

	// Extreme fortune levels must remain bounded and positive.
	if mult := s.oreDropsMultiplier(math.MaxInt32); mult < 1 || mult > maxFortuneLevel+1 {
		t.Fatalf("oreDropsMultiplier(MaxInt32) = %d, want [1, %d]", mult, maxFortuneLevel+1)
	}
	if mult := s.uniformBonusMultiplier(math.MaxInt32, -1); mult != 0 {
		t.Fatalf("uniformBonusMultiplier with negative multiplier = %d, want 0", mult)
	}
	if mult := s.uniformBonusMultiplier(math.MaxInt32, 2); mult < 0 || mult > maxFortuneLevel*2 {
		t.Fatalf("uniformBonusMultiplier(MaxInt32, 2) = %d, want [0, %d]", mult, maxFortuneLevel*2)
	}
	if bonus := s.binomialBonus(1, -10, math.MaxInt32, 1.0); bonus != 1+maxFortuneLevel {
		t.Fatalf("binomialBonus with negative extra = %d, want %d", bonus, 1+maxFortuneLevel)
	}

	// Nil world guard in removeDoublePlantPair must not panic.
	s.removeDoublePlantPair(nil, world.DimensionOverworld, 0, 64, 0, 0)
}

func TestSecurityR7MobEffectsAmplifierAndIntervalGuards(t *testing.T) {
	if got := clampMobEffectAmplifier(-1); got != 0 {
		t.Fatalf("clampMobEffectAmplifier(-1) = %d, want 0", got)
	}
	if got := clampMobEffectAmplifier(math.MaxInt32); got != maxMobEffectAmplifier {
		t.Fatalf("clampMobEffectAmplifier(MaxInt32) = %d, want %d", got, maxMobEffectAmplifier)
	}
	if amt := instantEffectAmount(4, math.MaxInt32); amt <= 0 || math.IsNaN(float64(amt)) || math.IsInf(float64(amt), 0) {
		t.Fatalf("instantEffectAmount overflowed: %v", amt)
	}
	if interval := nextEffectInterval(50, math.MaxInt32); interval < 1 {
		t.Fatalf("nextEffectInterval(50, MaxInt32) = %d, want >= 1", interval)
	}

	// Nil effects pointer must not panic.
	applyMobEffectInstance(nil, 0, 100, 1)

	var effects [mobEffectCount]mobEffectInstance
	applyMobEffectInstance(&effects, 0, 100, math.MaxInt32)
	if effects[0].amplifier != maxMobEffectAmplifier {
		t.Fatalf("effect amplifier = %d, want %d", effects[0].amplifier, maxMobEffectAmplifier)
	}

	// Verify movement/jump/attack helpers handle extreme amplifiers without overflow.
	m := &mob{Effects: effects}
	_ = mobMovementMultiplier(m)
	_ = mobJumpBoostLevel(m)
	_ = mobAttackDamage(m, 4)
	if cd := mobAttackCooldownFor(m, 20); cd < 1 {
		t.Fatalf("mobAttackCooldownFor = %d, want >= 1", cd)
	}
}

func TestSecurityR7RedstoneNilWorldGuards(t *testing.T) {
	s := &Server{}
	pos := [3]int{0, 64, 0}
	if got := s.blockOwnSignal(nil, pos, 0, "north"); got != 0 {
		t.Fatalf("blockOwnSignal(nil) = %d, want 0", got)
	}
	if got := s.directSignalTo(nil, pos); got != 0 {
		t.Fatalf("directSignalTo(nil) = %d, want 0", got)
	}
	if got := s.emittedSignal(nil, pos, "north"); got != 0 {
		t.Fatalf("emittedSignal(nil) = %d, want 0", got)
	}
	if got := s.bestNeighborSignal(nil, pos); got != 0 {
		t.Fatalf("bestNeighborSignal(nil) = %d, want 0", got)
	}
	if got := s.diodeInputPower(nil, pos, "north"); got != 0 {
		t.Fatalf("diodeInputPower(nil) = %d, want 0", got)
	}
	if got := s.blockIfLoaded(nil, pos); got != 0 {
		t.Fatalf("blockIfLoaded(nil) = %d, want 0", got)
	}
}

func TestSecurityR7FluidNilAndBoundsGuards(t *testing.T) {
	s := &Server{}
	pos := [3]int{0, 64, 0}
	fx, fy, fz := s.fluidFlowVector(nil, pos)
	if fx != 0 || fy != 0 || fz != 0 {
		t.Fatalf("fluidFlowVector(nil) = (%v,%v,%v), want (0,0,0)", fx, fy, fz)
	}
	if h := fluidSurfaceHeight(nil, 0, 64, 0); h != 0 {
		t.Fatalf("fluidSurfaceHeight(nil) = %v, want 0", h)
	}
	if _, ok := fluidTopAboveBox(nil, 0, 64, 0, 64, "minecraft:water"); ok {
		t.Fatal("fluidTopAboveBox(nil) returned ok=true, want false")
	}
	if inCol, up := bubbleColumnAt(nil, math.NaN(), 64, 0); inCol || up {
		t.Fatalf("bubbleColumnAt(NaN) = (%v,%v), want (false,false)", inCol, up)
	}

	// Out-of-bounds Y and huge delay must not enqueue or overflow.
	s.scheduleFluidTick(world.DimensionOverworld, [3]int{0, -10000, 0}, 5)
	if len(s.fluidTicks) != 0 {
		t.Fatalf("expected out-of-bounds Y fluid tick to be ignored, got %d", len(s.fluidTicks))
	}
	s.fluidTickNow = 100
	s.scheduleFluidTick(world.DimensionOverworld, pos, math.MaxInt)
	if len(s.fluidTicks) != 1 {
		t.Fatalf("expected clamped fluid tick to be enqueued, got %d", len(s.fluidTicks))
	}
	for _, due := range s.fluidTicks {
		if due <= s.fluidTickNow {
			t.Fatalf("fluid tick due overflowed: due=%d now=%d", due, s.fluidTickNow)
		}
	}

	// Nil world guards in tickFluid and fluidSpreadContext.blockState.
	s.tickFluid(nil, world.DimensionOverworld, pos, 0)
	var nilCtx *fluidSpreadContext
	if got := nilCtx.blockState(pos); got != 0 {
		t.Fatalf("nil fluidSpreadContext.blockState = %d, want 0", got)
	}
}

func TestSecurityR7RaidCapAndNilGuards(t *testing.T) {
	s := &Server{
		raids: make(map[int32]*raidState),
	}
	if raidWaveAliveLocked(s, nil) {
		t.Fatal("raidWaveAliveLocked(nil) = true, want false")
	}
	if got := raidNearbyPlayers(nil, nil); got != 0 {
		t.Fatalf("raidNearbyPlayers(nil, nil) = %d, want 0", got)
	}
	s.spawnRaidWave(nil, 1)
	s.finishRaid(raidEnding{})

	// Pre-fill raids to cap; tryStartRaidFromBell must reject new raids.
	for i := range 64 {
		id := int32(i + 1)
		s.raids[id] = &raidState{ID: id}
	}
	p := &session{writer: io.Discard}
	if s.tryStartRaidFromBell(p, world.DimensionOverworld, 0, 64, 0) {
		t.Fatal("expected tryStartRaidFromBell to reject raid when maxActiveRaids reached")
	}
}

func TestSecurityR7BeeNilAndNaNGuards(t *testing.T) {
	s := &Server{}
	s.pollinateNearbyCrops(nil, world.DimensionOverworld, math.NaN(), 64, 0)
	if _, _, _, ok := s.findBeeFlower(nil, math.NaN(), 64, 0); ok {
		t.Fatal("findBeeFlower(nil, NaN) = true, want false")
	}
	if _, _, _, ok := s.findBeeHive(nil, 0, math.Inf(1), 0); ok {
		t.Fatal("findBeeHive(nil, Inf) = true, want false")
	}
	if s.tickBee(nil, nil) {
		t.Fatal("tickBee(nil, nil) = true, want false")
	}
	s.fillBeeHive(nil, world.DimensionOverworld, math.NaN(), 64, 0)
	if s.tryUseBeeHive(nil, nil, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatal("tryUseBeeHive(nil, nil) = true, want false")
	}
}

func TestSecurityR7CreakingHeartGazeAndQueueCap(t *testing.T) {
	s := &Server{}
	if s.tickCreakingGazeLocked(nil, nil) {
		t.Fatal("tickCreakingGazeLocked(nil) = true, want false")
	}
	m := &mob{Kind: mobCreaking, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	p := &session{writer: io.Discard}
	targets := []mobTargetPlayer{
		{player: p, attackable: true, dim: world.DimensionNether, x: 1, y: 64, z: 0},
		{player: p, attackable: true, dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0},
	}
	if canMove := s.tickCreakingGazeLocked(m, targets); !canMove {
		t.Fatal("expected creaking to ignore cross-dimension and NaN targets")
	}
	if m.CreakingActive {
		t.Fatal("expected creaking to remain inactive for cross-dim/NaN targets")
	}

	for i := range maxPendingCreakingHeartBreaks + 100 {
		s.queueCreakingHeartBreak(containerKey{dim: world.DimensionOverworld, x: i, y: 64, z: 0})
	}
	if len(s.pendingCreakingHeartBreaks) != maxPendingCreakingHeartBreaks {
		t.Fatalf("pendingCreakingHeartBreaks len = %d, want %d", len(s.pendingCreakingHeartBreaks), maxPendingCreakingHeartBreaks)
	}
}

func TestSecurityR7MobAINilNaNAndCrossDimGuards(t *testing.T) {
	s := &Server{
		mobs: make(map[int32]*mob),
	}
	if _, _, _, ok := s.zombieDoorToBreakLocked(nil, nil, 1, 1); ok {
		t.Fatal("zombieDoorToBreakLocked(nil, nil) = true, want false")
	}
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	if _, _, _, ok := s.zombieDoorToBreakLocked(nil, m, math.NaN(), 0); ok {
		t.Fatal("zombieDoorToBreakLocked(NaN) = true, want false")
	}

	// Wolf defense must reject nil / unjoined owner.
	var envs []mobEnvironment
	if handled, moved := s.tickWolfDefense(nil, m, nil, mobStats{}, &envs); handled || moved {
		t.Fatalf("tickWolfDefense(nil) = (%v,%v), want (false,false)", handled, moved)
	}

	// Goat ram must reject NaN/Inf distance or targetY.
	goat := &mob{Kind: mobGoat, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	if tr := goatRamStep(nil, goat, math.NaN(), 64, true); tr.started || tr.stopped {
		t.Fatalf("goatRamStep(NaN) = %+v, want zero transition", tr)
	}

	// Ocelot avoid must ignore nil world / nil player / cross-dim targets.
	ocelot := &mob{Kind: mobOcelot, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	if moved, handled := s.tickOcelotAvoid(nil, ocelot, nil, mobStats{}); moved || handled {
		t.Fatalf("tickOcelotAvoid(nil) = (%v,%v), want (false,false)", moved, handled)
	}

	// Polar bear parent alert must tolerate nil entries in s.mobs.
	s.mobs[1] = nil
	baby := &mob{Kind: mobPolarBear, Baby: true, Dim: world.DimensionOverworld}
	s.alertPolarBearParentsLocked(baby, "alice")

	// Nautilus charge must reject nil / NaN.
	if s.f23ZNautilusChargeStep(nil, nil, 0, 0, 0) {
		t.Fatal("f23ZNautilusChargeStep(nil, nil) = true, want false")
	}

	// mobNodeClear and witchEyeInWater nil world guards.
	if s.mobNodeClear(nil, 0, 64, 0, mobZombie) {
		t.Fatal("mobNodeClear(nil) = true, want false")
	}
	if witchEyeInWater(nil, m) {
		t.Fatal("witchEyeInWater(nil) = true, want false")
	}

	// tickMobHop must clear NaN/Inf velocity instead of propagating.
	hopMob := &mob{Y: 64, PandaHopVelocity: math.NaN()}
	if s.tickMobHop(hopMob) {
		t.Fatal("tickMobHop(NaN) = true, want false")
	}
	if hopMob.PandaHopVelocity != 0 {
		t.Fatalf("expected PandaHopVelocity reset to 0, got %v", hopMob.PandaHopVelocity)
	}

	// neutralRangedAttackGoalStep must reject nil ctx/spec.
	if attempted, moved := neutralRangedAttackGoalStep(nil, nil, 0, 64, 0, 5, nil); attempted || moved {
		t.Fatalf("neutralRangedAttackGoalStep(nil) = (%v,%v), want (false,false)", attempted, moved)
	}
}
