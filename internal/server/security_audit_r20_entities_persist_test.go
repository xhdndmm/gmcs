//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR20EntityTrackingGuards(t *testing.T) {
	var nilServer *Server
	var nilPlayer *session

	// Nil server/player guards must not panic.
	nilServer.suspendEntityTracking(nilPlayer)
	nilServer.resumeEntityTracking(nilPlayer, world.DimensionOverworld)
	nilServer.dropEntityTracking(nilPlayer)
	nilServer.untrackEntityEverywhere(1)
	nilServer.sendPlayerEntityAdd(nilPlayer, world.DimensionOverworld, 0, 0)
	if got := nilServer.markTrackedNearbyLocked(world.DimensionOverworld, 0, 0, nil, 1); got != nil {
		t.Fatalf("expected nil targets from nil server, got %v", got)
	}
	if got := nilServer.markVisiblePlayersForJoin(nilPlayer, nil, world.DimensionOverworld, 0, 0); got != nil {
		t.Fatalf("expected nil visible list from nil server, got %v", got)
	}

	srv := &Server{}
	p := &session{entityID: 10}
	p.joined.Store(true)
	p.pose.Store(&playerPose{x: 0, y: 64, z: 0, dim: world.DimensionOverworld})

	// Lazily initializes entityTrack map without panicking.
	srv.suspendEntityTracking(p)
	srv.resumeEntityTracking(p, world.DimensionOverworld)
	srv.dropEntityTracking(p)

	// Nil tracker/ids entry in untrackEntityEverywhere must not panic.
	srv.entityTrack = map[*session]*sessionTracker{p: nil}
	srv.untrackEntityEverywhere(42)

	// Non-finite origin coordinates must be rejected.
	srv.players = map[[16]byte]*session{{1}: p}
	srv.entityTrack = map[*session]*sessionTracker{}
	srv.entityMu.Lock()
	if targets := srv.markTrackedNearbyLocked(world.DimensionOverworld, math.NaN(), 0, nil, 7); targets != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil targets for NaN x, got %v", targets)
	}
	if targets := srv.markTrackedNearbyLocked(world.DimensionOverworld, 0, math.Inf(1), nil, 7); targets != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil targets for Inf z, got %v", targets)
	}
	srv.entityMu.Unlock()

	if vis := srv.markVisiblePlayersForJoin(p, []*session{nil, p}, world.DimensionOverworld, math.NaN(), 0); vis != nil {
		t.Fatalf("expected nil visible players for NaN x, got %v", vis)
	}
	if vis := srv.markVisiblePlayersForJoin(p, []*session{nil, p}, world.DimensionOverworld, 0, math.Inf(-1)); vis != nil {
		t.Fatalf("expected nil visible players for Inf z, got %v", vis)
	}

	// Non-finite player position must be skipped in markVisiblePlayersForJoin.
	nanPlayer := &session{entityID: 11}
	nanPlayer.joined.Store(true)
	nanPlayer.pose.Store(&playerPose{x: math.NaN(), y: 64, z: 0, dim: world.DimensionOverworld})
	if vis := srv.markVisiblePlayersForJoin(p, []*session{nil, nanPlayer}, world.DimensionOverworld, 0, 0); len(vis) != 0 {
		t.Fatalf("expected NaN/nil players to be skipped, got %d visible", len(vis))
	}

	// forEachTrackedCandidate must ignore non-finite coordinates.
	called := false
	tracked := []trackedPlayer{{player: p, dim: world.DimensionOverworld, x: 0, z: 0}}
	forEachTrackedCandidate(tracked, nil, world.DimensionOverworld, math.NaN(), 0, func(*trackedPlayer) {
		called = true
	})
	forEachTrackedCandidate(tracked, nil, world.DimensionOverworld, 0, math.Inf(1), func(*trackedPlayer) {
		called = true
	})
	if called {
		t.Fatalf("expected forEachTrackedCandidate to skip non-finite coordinates")
	}

	// sendPlayerEntityAdd must safely ignore non-finite coordinates.
	srv.sendPlayerEntityAdd(p, world.DimensionOverworld, math.NaN(), 0)
	srv.sendPlayerEntityAdd(p, world.DimensionOverworld, 0, math.Inf(1))
}

func TestR20EntityAndTickLoopGuards(t *testing.T) {
	var nilServer *Server
	var nilWorld *world.World

	// broadcastToNearby rejects nil server, empty packet, and non-finite coordinates.
	p := &session{entityID: 1}
	p.joined.Store(true)
	p.pose.Store(&playerPose{x: math.NaN(), y: 64, z: 0, dim: world.DimensionOverworld})
	nilServer.broadcastToNearby(world.DimensionOverworld, []byte{1}, 0, 0, []*session{p})

	srv := &Server{}
	srv.broadcastToNearby(world.DimensionOverworld, nil, 0, 0, []*session{p})
	srv.broadcastToNearby(world.DimensionOverworld, []byte{1}, math.NaN(), 0, []*session{p})
	srv.broadcastToNearby(world.DimensionOverworld, []byte{1}, 0, math.Inf(1), []*session{p})
	srv.broadcastToNearby(world.DimensionOverworld, []byte{1}, 0, 0, []*session{nil, p})

	// tickWorldTime tolerates nil entries in player slice.
	srv.tickWorldTime([]*session{nil})

	// mobFlyingNodeClear and followFlyingPath reject nil/non-finite inputs without corrupting mob state.
	if nilServer.mobFlyingNodeClear(nilWorld, 0, 64, 0, mobZombie) {
		t.Fatalf("expected false from nil server mobFlyingNodeClear")
	}
	if srv.mobFlyingNodeClear(nilWorld, 0, 64, 0, mobZombie) {
		t.Fatalf("expected false from nil world mobFlyingNodeClear")
	}

	m := &mob{
		ID:       5,
		Dim:      world.DimensionOverworld,
		Kind:     mobZombie,
		X:        math.NaN(),
		Y:        64,
		Z:        0,
		Path:     []world.PathNode{{X: 1, Y: 64, Z: 1}},
		PathStep: 0,
		Path3D:   true,
	}
	if srv.followFlyingPath(&world.World{}, m, 0.2) {
		t.Fatalf("expected false for NaN mob X in followFlyingPath")
	}
	if !math.IsNaN(m.X) {
		t.Fatalf("expected mob X untouched on early return")
	}
	m.X = 0
	if srv.followFlyingPath(&world.World{}, m, math.NaN()) {
		t.Fatalf("expected false for NaN speed in followFlyingPath")
	}
	if srv.followFlyingPath(&world.World{}, m, -1) {
		t.Fatalf("expected false for negative speed in followFlyingPath")
	}
	if srv.followFlyingPath(nilWorld, m, 0.2) {
		t.Fatalf("expected false for nil world in followFlyingPath")
	}

	// mobBubbleColumnStep resets non-finite BubbleColumnVelY and rejects non-finite positions.
	m.BubbleColumnVelY = math.NaN()
	if mobBubbleColumnStep(&world.World{}, m) {
		t.Fatalf("expected false for NaN BubbleColumnVelY")
	}
	if m.BubbleColumnVelY != 0 {
		t.Fatalf("expected NaN BubbleColumnVelY reset to 0, got %v", m.BubbleColumnVelY)
	}
	m.Z = math.Inf(1)
	if mobBubbleColumnStep(&world.World{}, m) {
		t.Fatalf("expected false for Inf Z in mobBubbleColumnStep")
	}

	// appendMobMove skips nil and non-finite positions.
	var moves []pendingMove
	var insides []insideCheck
	var heads []pendingMove
	appendMobMove(nil, nilWorld, &moves, &insides, &heads)
	appendMobMove(&mob{ID: 6, X: math.NaN(), Y: 64, Z: 0}, nilWorld, &moves, &insides, &heads)
	if len(moves) != 0 || len(insides) != 0 || len(heads) != 0 {
		t.Fatalf("expected appendMobMove to skip nil/NaN mob")
	}

	// Mob lookup helpers handle nil server and nil source safely.
	srv.entityMu.Lock()
	if nilServer.nearestHostileMobLocked(m) != nil || srv.nearestHostileMobLocked(nil) != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil from nearestHostileMobLocked with nil inputs")
	}
	if nilServer.nearestVillageThreatLocked(m) != nil || srv.nearestVillageThreatLocked(nil) != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil from nearestVillageThreatLocked with nil inputs")
	}
	if nilServer.findParentLocked(m) != nil || srv.findParentLocked(nil) != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil from findParentLocked with nil inputs")
	}
	if nilServer.findBreedPartnerLocked(m) != nil || srv.findBreedPartnerLocked(nil) != nil {
		srv.entityMu.Unlock()
		t.Fatalf("expected nil from findBreedPartnerLocked with nil inputs")
	}
	srv.entityMu.Unlock()

	// Snow golem helpers handle nil/non-finite inputs safely.
	if nilServer.trySpawnSnowGolemOnPumpkin(nilWorld, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected false from nil server trySpawnSnowGolemOnPumpkin")
	}
	if srv.trySpawnSnowGolemOnPumpkin(nilWorld, world.DimensionOverworld, 0, 64, 0, 0) {
		t.Fatalf("expected false from nil world trySpawnSnowGolemOnPumpkin")
	}
	if _, ok := srv.snowTrailAt(nilWorld, m); ok {
		t.Fatalf("expected false from nil world snowTrailAt")
	}
	if _, ok := srv.snowTrailAt(&world.World{}, &mob{X: math.NaN(), Y: 64, Z: 0}); ok {
		t.Fatalf("expected false from NaN mob in snowTrailAt")
	}
}

func TestR20PlayersFileSanitization(t *testing.T) {
	// Nil guards on save/read/apply helpers.
	var nilServer *Server
	var nilSession *session
	nilServer.savePlayerData(nilSession)
	(&Server{}).savePlayerData(nilSession)
	_ = playerRecordFromSession(nilSession)
	applyStoredComponents(nil, []storedComponent{{ID: 1, Data: []byte{1}}})
	nilSession.applyPlayerRecord(playerRecord{})

	// sanitizePlayerRecord clamps out-of-range vitals and sanitizes record.Inventory.
	negAbs := float32(-5)
	rec := playerRecord{
		Health:     -10,
		Dead:       false,
		Saturation: 999,
		Exhaustion: maxStoredExhaustion + 50,
		Experience: -100,
		Absorption: &negAbs,
		Inventory: []playerItem{
			{Slot: -1, Item: "minecraft:stone", Count: 1},
			{Slot: item.InventorySlots, Item: "minecraft:stone", Count: 1},
			{Slot: 0, Item: "minecraft:stone", Count: 0},
			{Slot: 1, Item: "minecraft:stone", Count: 1},
			{Slot: 1, Item: "minecraft:dirt", Count: 2},
		},
	}
	sanitizePlayerRecord(&rec)
	if rec.Health != maxPlayerHealth {
		t.Fatalf("expected negative alive health reset to %v, got %v", maxPlayerHealth, rec.Health)
	}
	if rec.Saturation != float32(maxPlayerFood) {
		t.Fatalf("expected saturation clamped to %v, got %v", maxPlayerFood, rec.Saturation)
	}
	if rec.Exhaustion != maxStoredExhaustion {
		t.Fatalf("expected exhaustion clamped to %v, got %v", maxStoredExhaustion, rec.Exhaustion)
	}
	if rec.Experience != 0 {
		t.Fatalf("expected negative experience clamped to 0, got %v", rec.Experience)
	}
	if rec.Absorption == nil || *rec.Absorption != 0 {
		t.Fatalf("expected negative absorption clamped to 0, got %v", rec.Absorption)
	}
	if len(rec.Inventory) != 1 || rec.Inventory[0].Slot != 1 || rec.Inventory[0].Item != "minecraft:dirt" {
		t.Fatalf("unexpected sanitized inventory: %+v", rec.Inventory)
	}

	// sanitizeStoredItemSlots rejects slots <= 0.
	if out, changed := sanitizeStoredItemSlots([]playerItem{{Slot: 0, Item: "minecraft:stone", Count: 1}}, 0); out != nil || !changed {
		t.Fatalf("expected nil, true for slots<=0; got %+v, %v", out, changed)
	}

	// itemEnchantments deduplicates by ID, caps level, and caps total entries.
	var enchIn []storedEnchantment
	enchIn = append(enchIn, storedEnchantment{ID: 0, Level: 5})
	enchIn = append(enchIn, storedEnchantment{ID: 0, Level: maxStoredEnchantmentLevel + 100})
	enchs := itemEnchantments(enchIn)
	if len(enchs) != 1 || enchs[0].ID != 0 || enchs[0].Level != maxStoredEnchantmentLevel {
		t.Fatalf("unexpected sanitized enchantments: %+v", enchs)
	}

	// sanitizeStoredRecipeOverrides enforces maxStoredRecipeOverrides.
	recipes := make([]recipeOverrideRecord, maxStoredRecipeOverrides+10)
	for i := range recipes {
		recipes[i] = recipeOverrideRecord{Name: fmt.Sprintf("minecraft:r_%d", i), Unlocked: false}
	}
	if out, changed := sanitizeStoredRecipeOverrides(recipes); len(out) != maxStoredRecipeOverrides || !changed {
		t.Fatalf("expected %d recipes (changed=true), got %d (%v)", maxStoredRecipeOverrides, len(out), changed)
	}

	// sanitizeStoredAdvancementProgress enforces advancement and criteria caps.
	advs := make([]advancementProgressRecord, maxStoredAdvancements+5)
	for i := range advs {
		advs[i] = advancementProgressRecord{ID: fmt.Sprintf("minecraft:a_%d", i), Criteria: []string{"c1"}}
	}
	criteria := make([]string, maxStoredAdvancementCriteria+5)
	for i := range criteria {
		criteria[i] = fmt.Sprintf("c_%d", i)
	}
	advs[0].Criteria = criteria
	if out, changed := sanitizeStoredAdvancementProgress(advs); len(out) != maxStoredAdvancements || !changed {
		t.Fatalf("expected %d advancements (changed=true), got %d (%v)", maxStoredAdvancements, len(out), changed)
	} else {
		for _, a := range out {
			if a.ID == "minecraft:a_0" && len(a.Criteria) != maxStoredAdvancementCriteria {
				t.Fatalf("expected %d criteria for a_0, got %d", maxStoredAdvancementCriteria, len(a.Criteria))
			}
		}
	}

	// sanitizeStoredStats enforces maxStoredStats.
	stats := make([]storedStat, maxStoredStats+10)
	for i := range stats {
		stats[i] = storedStat{Category: "custom", Stat: fmt.Sprintf("minecraft:s_%d", i), Value: 1}
	}
	if out, changed := sanitizeStoredStats(stats); len(out) != maxStoredStats || !changed {
		t.Fatalf("expected %d stats (changed=true), got %d (%v)", maxStoredStats, len(out), changed)
	}

	// applyPlayerRecord handles nil server and skips instant effects.
	sess := &session{
		health: maxPlayerHealth,
	}
	sess.pose.Store(&playerPose{dim: world.DimensionOverworld})
	sess.applyPlayerRecord(playerRecord{
		X:      math.NaN(),
		Y:      64,
		Z:      0,
		Health: float32(math.NaN()),
		Effects: []effectRecord{
			{ID: registry.MobEffectInstantHealth, Duration: 20, Amplifier: 1},
		},
	})
	if sess.effects[registry.MobEffectInstantHealth].active {
		t.Fatalf("expected instant health effect to be skipped during applyPlayerRecord")
	}
	if sess.health != maxPlayerHealth {
		t.Fatalf("expected NaN health fallback to %v, got %v", maxPlayerHealth, sess.health)
	}
}
