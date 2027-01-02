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

func TestSecurityAuditR14NilAndDeadGuards(t *testing.T) {
	// Allay
	if allayWorkCanUse(nil) || allayPlayCanUse(nil) {
		t.Fatal("allay predicates must return false for nil ctx")
	}
	if allayWorkCanUse(&aiContext{m: &mob{Dead: true, AllayTargetID: 1}}) {
		t.Fatal("allayWorkCanUse must return false for dead mob")
	}
	allayWorkTick(nil)
	allayHoverTick(nil)

	// Cave / Creaking / Frog / Tadpole
	silverfishIdleTick(nil)
	creakingCoreTick(nil)
	if frogHuntCanUse(nil) {
		t.Fatal("frogHuntCanUse must return false for nil ctx")
	}
	frogHuntTick(nil)
	frogHuntStop(nil)
	frogHuntStop(&aiContext{m: &mob{FrogTongueState: 1, FrogTongueTargetID: 5}})
	frogIdleTick(nil)
	tadpoleIdleTick(nil)

	// Illusioner / Guardian / Melee / Nautilus / Nether / Parched / Pillager / Shulker / Slime / Witch
	illusionerCooldownTick(nil)
	illusionerStartSpell(nil, illusionerSpellMirrorID, nil, 10)
	illusionerTickCasting(nil, nil)
	illusionerBowFightTick(nil, nil)
	illusionerFightTick(nil)
	illusionerIdleTick(nil)

	if guardianFightCanUse(nil) {
		t.Fatal("guardianFightCanUse must return false for nil ctx")
	}
	guardianFightTick(nil)

	finishBrainAction(nil, false, false)
	if brainMeleeTargetInRange(nil) {
		t.Fatal("brainMeleeTargetInRange must return false for nil ctx")
	}
	brainMeleeFightTick(nil)
	brainWanderTick(nil)

	if nautilusEnforceSaddleHome(nil) {
		t.Fatal("nautilusEnforceSaddleHome must return false for nil ctx")
	}
	nautilusCoreTick(nil)
	zombieNautilusCoreTick(nil)

	if brainRangedTargetInRange(nil) {
		t.Fatal("brainRangedTargetInRange must return false for nil ctx")
	}
	blazeFightTick(nil)
	ghastFightTick(nil)
	ghastIdleTick(nil)

	if parchedFightCanUse(nil) {
		t.Fatal("parchedFightCanUse must return false for nil ctx")
	}
	parchedFightTick(nil)
	pillagerFightTick(nil)

	senseShulker(nil)
	if shulkerFightCanUse(nil) {
		t.Fatal("shulkerFightCanUse must return false for nil ctx")
	}
	shulkerSetPeek(nil, 10)
	shulkerFightTick(nil)
	shulkerIdleTick(nil)

	if slimeFightCanUse(nil) {
		t.Fatal("slimeFightCanUse must return false for nil ctx")
	}
	if got := slimeAttackDamage(nil); got != 1 {
		t.Fatalf("slimeAttackDamage(nil) = %v, want 1", got)
	}
	slimeCoreTick(nil, false)
	var nilSrv *Server
	nilSrv.queueSlimeJumpParticles(&aiContext{m: &mob{Kind: mobSlime}})

	if witchFightCanUse(nil) {
		t.Fatal("witchFightCanUse must return false for nil ctx")
	}
	witchFightTick(nil)
	witchIdleTick(nil)

	// Copper golem goal
	(&goalCopperGolemCore{}).step(nil)
	(&goalCopperGolemCore{}).step(&aiContext{m: &mob{Kind: mobCopperGolem}})

	// Creeper / Iron golem
	if _, _, _ = creeperSwellStep(nil, 1, true); false {
		t.Fatal("unreachable")
	}
	if moved, handled := nilSrv.tickCreeperAvoidCats(nil, &mob{Kind: mobCreeper}, mobStats{}); moved || handled {
		t.Fatal("nil server tickCreeperAvoidCats must be no-op")
	}
	if got := nilSrv.nearestCreeperFelineLocked(&mob{Kind: mobCreeper}); got != nil {
		t.Fatal("nil server nearestCreeperFelineLocked must return nil")
	}
	if p, _ := resolveCreeperTarget(nil); p != nil {
		t.Fatal("resolveCreeperTarget(nil) must return nil")
	}
	(&goalCreeperCore{}).step(nil)
	if handled, moved := nilSrv.tickIronGolemPatrol(nil, &mob{Kind: mobIronGolem}, mobStats{}); handled || moved {
		t.Fatal("nil server tickIronGolemPatrol must be no-op")
	}
}

func TestSecurityAuditR14SpectatorAndNonFiniteGuards(t *testing.T) {
	w, err := world.Open(t.TempDir(), world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open: %v", err)
	}
	defer w.Close()

	s := &Server{}
	spectator := &session{writer: io.Discard}
	spectator.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 1, y: 64, z: 1})
	spectator.gameMode.Store(uint32(config.GameModeSpectator))

	q := aiQueues{}
	m := &mob{ID: 1, Kind: mobGuardian, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	ctx := &aiContext{
		s:      s,
		w:      w,
		m:      m,
		q:      q,
		stats:  mobStats{followRange: 16, damage: 4, walkSpeed: 0.2},
		senses: aiSenses{nearest: spectator, nearestDistance: 1},
	}

	if guardianFightCanUse(ctx) {
		t.Fatal("guardianFightCanUse must reject spectator target")
	}
	if brainMeleeTargetInRange(ctx) {
		t.Fatal("brainMeleeTargetInRange must reject spectator target")
	}
	if brainRangedTargetInRange(ctx) {
		t.Fatal("brainRangedTargetInRange must reject spectator target")
	}
	if parchedFightCanUse(ctx) {
		t.Fatal("parchedFightCanUse must reject spectator target")
	}
	if shulkerFightCanUse(ctx) {
		t.Fatal("shulkerFightCanUse must reject spectator target")
	}
	if slimeFightCanUse(ctx) {
		t.Fatal("slimeFightCanUse must reject spectator target")
	}
	if witchFightCanUse(ctx) {
		t.Fatal("witchFightCanUse must reject spectator target")
	}

	// Non-finite yaw reset for allay & ghast
	allay := &mob{ID: 2, Kind: mobAllay, Yaw: float32(math.NaN())}
	allayHoverTick(&aiContext{s: s, m: allay, q: q})
	if !isFiniteFloat32(allay.Yaw) {
		t.Fatalf("expected finite allay yaw after hover tick, got %v", allay.Yaw)
	}
	ghast := &mob{ID: 3, Kind: mobGhast, Yaw: float32(math.Inf(1))}
	ghastIdleTick(&aiContext{s: s, m: ghast, q: q})
	if !isFiniteFloat32(ghast.Yaw) {
		t.Fatalf("expected finite ghast yaw after idle tick, got %v", ghast.Yaw)
	}

	// Shulker peek byte wraparound protection (255 must clamp to 100, not wrap to 0)
	shulker := &mob{ID: 4, Kind: mobShulker, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, ShulkerPeek: 255}
	shulkerFightTick(&aiContext{s: s, w: w, m: shulker, q: q})
	if shulker.ShulkerPeek != 100 {
		t.Fatalf("expected shulker peek clamped to 100, got %d", shulker.ShulkerPeek)
	}

	// Shulker sensor rejects spectator and non-finite target positions
	survival := &session{writer: io.Discard}
	survival.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 2, y: 64, z: 2})
	survival.gameMode.Store(uint32(config.GameModeSurvival))
	shulker.X, shulker.Y, shulker.Z = 0, 64, 0
	sctx := &aiContext{
		s: s, w: w, m: shulker, q: q,
		targets: []mobTargetPlayer{
			{player: spectator, attackable: true, x: 1, y: 64, z: 1},
			{player: survival, attackable: true, x: math.NaN(), y: 64, z: 2},
		},
	}
	senseShulker(sctx)
	if sctx.senses.nearest != nil {
		t.Fatal("senseShulker must ignore spectator and NaN-coordinate targets")
	}

	// Creeper swell rejects negative and NaN distance
	creeper := &mob{ID: 5, Kind: mobCreeper, Fuse: 0}
	if swell, primed, exploded := creeperSwellStep(creeper, -1, true); swell != 0 || primed || exploded {
		t.Fatalf("negative distance must not prime creeper: swell=%d primed=%v exploded=%v", swell, primed, exploded)
	}
	if swell, primed, exploded := creeperSwellStep(creeper, math.NaN(), true); swell != 0 || primed || exploded {
		t.Fatalf("NaN distance must not prime creeper: swell=%d primed=%v exploded=%v", swell, primed, exploded)
	}

	// Nautilus saddle home rejects NaN
	naut := &mob{ID: 6, Kind: mobNautilus, Saddle: true, SaddleHomeSet: true, SaddleHomeX: math.NaN(), X: 0, Z: 0}
	if nautilusEnforceSaddleHome(&aiContext{s: s, w: w, m: naut, q: q}) {
		t.Fatal("nautilusEnforceSaddleHome must return false for NaN SaddleHomeX")
	}

	// Iron golem patrol rejects NaN mob position and recovers from NaN patrol center
	golem := &mob{ID: 7, Kind: mobIronGolem, X: math.NaN(), Y: 64, Z: 0}
	if handled, moved := s.tickIronGolemPatrol(w, golem, mobStats{walkSpeed: 0.25}); handled || moved {
		t.Fatal("tickIronGolemPatrol must reject NaN mob position")
	}
}
