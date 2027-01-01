//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityR8SmithingBoundsOverflowAndGuards(t *testing.T) {
	st := &smithingState{}
	// Nil/OOB guards on state methods must not panic.
	var nilState *smithingState
	if !nilState.inputStack(0).IsEmpty() {
		t.Fatal("expected empty stack from nil smithingState")
	}
	nilState.setInput(0, item.Stack{ItemID: 1, Count: 1})
	if !st.inputStack(-1).IsEmpty() || !st.inputStack(3).IsEmpty() {
		t.Fatal("expected empty stack for out-of-bounds smithing input index")
	}
	st.setInput(-1, item.Stack{ItemID: 1, Count: 1})
	st.setInput(3, item.Stack{ItemID: 1, Count: 1})

	player := &session{writer: io.Discard}
	backing := smithingSlotBacking{player: player, state: st}
	if backing.Supported(-1) || backing.Supported(smithingSlots) || backing.Supported(smithingResultSlot) {
		t.Fatal("expected OOB and result slots to be unsupported")
	}
	if !backing.Get(-1).IsEmpty() || !backing.Get(smithingSlots).IsEmpty() {
		t.Fatal("expected empty stack for OOB smithing backing Get")
	}
	backing.Set(-1, item.Stack{ItemID: 1, Count: 1})
	backing.Set(smithingSlots, item.Stack{ItemID: 1, Count: 1})

	// openSmithing must reject nil, unjoined, dead, and spectator sessions.
	srv := &Server{}
	srv.openSmithing(nil, 0, 64, 0)
	srv.openSmithing(player, 0, 64, 0)
	if player.getSmithing() != nil {
		t.Fatal("expected unjoined player to be denied openSmithing")
	}
	player.joined.Store(true)
	player.dead.Store(true)
	srv.openSmithing(player, 0, 64, 0)
	if player.getSmithing() != nil {
		t.Fatal("expected dead player to be denied openSmithing")
	}
	player.dead.Store(false)
	player.setGameMode(uint8(config.GameModeSpectator))
	srv.openSmithing(player, 0, 64, 0)
	if player.getSmithing() != nil {
		t.Fatal("expected spectator to be denied openSmithing")
	}

	// Verify cursor int32 overflow is rejected in smithingResultClick.
	tmplID, err1 := registry.ItemID("minecraft:netherite_upgrade_smithing_template")
	baseID, err2 := registry.ItemID("minecraft:diamond_chestplate")
	addID, err3 := registry.ItemID("minecraft:netherite_ingot")
	if err1 == nil && err2 == nil && err3 == nil {
		st.setInput(smithingTemplateSlot, item.Stack{ItemID: tmplID, Count: 1})
		st.setInput(smithingBaseSlot, item.Stack{ItemID: baseID, Count: 1})
		st.setInput(smithingAdditionSlot, item.Stack{ItemID: addID, Count: 1})
		result := st.resultStack()
		if !result.IsEmpty() {
			overflowCursor := item.Stack{ItemID: result.ItemID, Count: math.MaxInt32}
			got := srv.smithingResultClick(player, backing, make([]item.Stack, 3), overflowCursor, protocol.ContainerClick{
				Mode: protocol.ClickModePickup,
			})
			if got.Count != math.MaxInt32 {
				t.Fatalf("expected overflow cursor unchanged, got %d", got.Count)
			}
			if st.inputStack(smithingTemplateSlot).IsEmpty() {
				t.Fatal("expected inputs not consumed when cursor overflows")
			}
			// Mismatched expected stack must not consume inputs in consumeMatchingResult.
			if st.consumeMatchingResult(item.Stack{ItemID: result.ItemID + 1, Count: 1}) {
				t.Fatal("expected consumeMatchingResult to reject mismatched item")
			}
			if !st.consumeMatchingResult(result) {
				t.Fatal("expected consumeMatchingResult to consume matching result")
			}
		}
	}
}

func TestSecurityR8TNTNilWorldAndNonFiniteGuards(t *testing.T) {
	srv := &Server{tntsEnabled: true}
	if srv.primeTntBlock(world.DimensionOverworld, nil, 0, 64, 0) {
		t.Fatal("expected primeTntBlock to reject nil world")
	}
	if srv.spawnPrimedTntWithFuse(world.DimensionOverworld, math.NaN(), 64, 0, false, 80) != nil {
		t.Fatal("expected NaN X TNT spawn to be rejected")
	}
	if srv.spawnPrimedTntWithFuse(world.DimensionOverworld, 0, math.Inf(1), 0, false, 80) != nil {
		t.Fatal("expected Inf Y TNT spawn to be rejected")
	}
	if srv.spawnPrimedTntWithFuse(world.DimensionOverworld, 0, 64, math.Inf(-1), false, 80) != nil {
		t.Fatal("expected -Inf Z TNT spawn to be rejected")
	}

	// Corrupted TNT entity with NaN velocity must be pruned in tickTnts without panicking.
	srv.tnts = map[int32]*primedTnt{
		1: {ID: 1, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, VelX: math.NaN(), Fuse: 10},
		2: {ID: 2, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0, VelY: 0.1, Fuse: 10},
	}
	srv.tickTnts(nil)
	if _, exists := srv.tnts[1]; exists {
		t.Fatal("expected NaN TNT entity to be removed by tickTnts")
	}
	if _, exists := srv.tnts[2]; !exists {
		t.Fatal("expected valid TNT entity on nil world to be skipped safely")
	}
}

func TestSecurityR8BlockHandlersNilAndBoundsGuards(t *testing.T) {
	srv := &Server{}
	w := &world.World{}
	player := &session{writer: io.Discard}
	spectator := &session{writer: io.Discard}
	spectator.setGameMode(uint8(config.GameModeSpectator))
	dead := &session{writer: io.Discard}
	dead.dead.Store(true)

	// openables.go guards
	if _, ok := fenceGateInWallIndex(nil, 0, 64, 0, 0); ok {
		t.Fatal("expected nil world fenceGateInWallIndex to return false")
	}
	if _, ok := fenceGateInWallIndex(w, 0, -1000, 0, 0); ok {
		t.Fatal("expected OOB y fenceGateInWallIndex to return false")
	}
	if srv.placeFenceGate(nil, w, world.DimensionOverworld, 0, 64, 0, "minecraft:oak_fence_gate", 0) {
		t.Fatal("expected nil player placeFenceGate to return false")
	}
	if srv.placeFenceGate(spectator, w, world.DimensionOverworld, 0, 64, 0, "minecraft:oak_fence_gate", 0) {
		t.Fatal("expected spectator placeFenceGate to return false")
	}
	if srv.placeFenceGate(dead, w, world.DimensionOverworld, 0, 64, 0, "minecraft:oak_fence_gate", 0) {
		t.Fatal("expected dead placeFenceGate to return false")
	}
	if srv.toggleFenceGate(player, nil, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, 0) {
		t.Fatal("expected nil world toggleFenceGate to return false")
	}
	if srv.toggleFenceGate(spectator, w, protocol.UseItemOn{X: 0, Y: 64, Z: 0}, 0) {
		t.Fatal("expected spectator toggleFenceGate to return false")
	}
	srv.refreshOpenable(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)

	// tripwire.go guards
	if srv.tripwireLineAt(nil, [3]int{0, 64, 0}) != nil {
		t.Fatal("expected nil world tripwireLineAt to return nil")
	}
	if srv.tripwireLineAt(w, [3]int{0, 10000, 0}) != nil {
		t.Fatal("expected OOB y tripwireLineAt to return nil")
	}
	srv.updateTripwireAt(nil, world.DimensionOverworld, [3]int{0, 64, 0})
	srv.applyTripwirePower(nil, world.DimensionOverworld, nil, true)
	srv.updateTripwireConnections(w, world.DimensionOverworld, [3]int{0, -1000, 0})

	// target_block.go guards
	if got := targetSignalStrength(math.NaN(), 64, 0, [3]int{0, 64, 0}); got != 1 {
		t.Fatalf("targetSignalStrength(NaN) = %d, want 1", got)
	}
	if got := targetSignalStrength(0, math.Inf(1), 0, [3]int{0, 64, 0}); got != 1 {
		t.Fatalf("targetSignalStrength(Inf) = %d, want 1", got)
	}
	if srv.setTargetPower(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 1) {
		t.Fatal("expected nil world setTargetPower to return false")
	}
	if srv.setTargetPower(w, world.DimensionOverworld, [3]int{0, 10000, 0}, 1) {
		t.Fatal("expected OOB y setTargetPower to return false")
	}
	srv.tickTargetBlock(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)

	// support_drop.go and copper_blocks.go guards (must not panic)
	srv.dropUnsupportedAttachedBlocks(world.DimensionOverworld, 0, -1000, 0)
	srv.dropUnsupportedSugarCane(world.DimensionOverworld, 0, 10000, 0)
	srv.updateVinesAround(world.DimensionOverworld, 0, -1000, 0)
	srv.refreshBarsAt(world.DimensionOverworld, w, [3]int{0, -1000, 0})

	// nbt_query.go guards
	if srv.queryBlockNBTAt(world.DimensionOverworld, 0, -1000, 0) != nil {
		t.Fatal("expected OOB y queryBlockNBTAt to return nil")
	}
	items := make([]world.ContainerItem, 130)
	if id, err := registry.ItemID("minecraft:stone"); err == nil {
		items[128] = world.ContainerItem{ItemID: id, Count: 1}
		nbt := blockEntityToNBT(0, 64, 0, world.BlockEntity{TypeID: 1, Items: items})
		if nbt != nil {
			if _, hasItems := nbt["Items"]; hasItems {
				t.Fatal("expected slot index > 127 to be skipped in blockEntityToNBT")
			}
		}
	}
}

func TestSecurityR8ForceloadOverflowAndCaps(t *testing.T) {
	dir := t.TempDir()
	srv := &Server{config: config.Config{WorldDir: dir}}
	player := &session{writer: io.Discard}
	src := commandSource{dim: world.DimensionOverworld}

	// Huge chunk range that would overflow int64 multiplication must be rejected cleanly.
	srv.handleForceloadCommand(nil, src, "add 0 0 0 16 0 16")
	srv.handleForceloadCommand(player, src, "add -20000000000 0 -20000000000 20000000000 0 20000000000")
	if len(srv.forceLoadSnapshot()[world.DimensionOverworld]) != 0 {
		t.Fatal("expected overflowing /forceload range to be rejected")
	}

	// loadForceload must reject symlink and cap oversized chunk lists.
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{"chunks":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, forceloadFileName)); err != nil {
		t.Skip("symlinks not supported in environment")
	}
	if err := srv.loadForceload(); err == nil {
		t.Fatal("expected loadForceload to reject symlinked forceload.json")
	}
	_ = os.Remove(filepath.Join(dir, forceloadFileName))

	var entries string
	for i := 0; i < maxForceloadPerDim+50; i++ {
		if i > 0 {
			entries += ","
		}
		entries += fmt.Sprintf(`{"dimension":"minecraft:overworld","x":%d,"z":0}`, i)
	}
	data := []byte(`{"chunks":[` + entries + `]}`)
	if err := os.WriteFile(filepath.Join(dir, forceloadFileName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := srv.loadForceload(); err != nil {
		t.Fatalf("loadForceload failed: %v", err)
	}
	if got := len(srv.forceLoadSnapshot()[world.DimensionOverworld]); got != maxForceloadPerDim {
		t.Fatalf("loaded %d chunks, want capped at %d", got, maxForceloadPerDim)
	}
}

func TestSecurityR8WaypointAndLevelStateHardening(t *testing.T) {
	srv := &Server{}
	// Nil player guard.
	if srv.handleWaypointCommand(nil, commandSource{}, "list").success {
		t.Fatal("expected nil player handleWaypointCommand to fail")
	}

	// Waypoint icon map cap.
	srv.waypointMu.Lock()
	srv.waypointIcons = make(map[[16]byte]waypointIconConfig, maxWaypointIcons)
	for i := 0; i < maxWaypointIcons; i++ {
		var id [16]byte
		id[0] = byte(i)
		id[1] = byte(i >> 8)
		srv.waypointIcons[id] = waypointIconConfig{HasColor: true, Color: 0xFF0000}
	}
	var extraID [16]byte
	extraID[15] = 0xFF
	srv.saveWaypointConfigLocked(extraID, waypointIconConfig{HasColor: true, Color: 0x00FF00})
	count := len(srv.waypointIcons)
	srv.waypointMu.Unlock()
	if count != maxWaypointIcons {
		t.Fatalf("waypointIcons grew to %d, want cap %d", count, maxWaypointIcons)
	}

	// Non-finite waypoint coordinates must return nil packet.
	obs := &session{writer: io.Discard}
	tgt := &session{writer: io.Discard}
	obs.joined.Store(true)
	tgt.joined.Store(true)
	obs.setPlayerPosition(0, 64, 0, 0, 0)
	tgt.pose.Store(&playerPose{x: math.NaN(), y: 64, z: 0})
	if srv.waypointPacketForObserver(obs, tgt, protocol.WaypointOpTrack) != nil {
		t.Fatal("expected NaN target position to produce nil waypoint packet")
	}

	// level_state.go symlink rejection & non-finite float sanitization.
	dir := t.TempDir()
	lvlSrv := &Server{config: config.Config{WorldDir: dir}}
	target := filepath.Join(dir, "real_level.json")
	if err := os.WriteFile(target, []byte(`{"world_age":10}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, levelFileName)); err != nil {
		t.Skip("symlinks not supported in environment")
	}
	if err := lvlSrv.loadLevelState(); err == nil {
		t.Fatal("expected loadLevelState to reject symlinked level.json")
	}
	_ = os.Remove(filepath.Join(dir, levelFileName))

	lvlSrv.borderHalfSize = math.Inf(1)
	lvlSrv.borderDamageAmount = math.NaN()
	lvlSrv.borderDamageBuffer = math.Inf(-1)
	if err := lvlSrv.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState should sanitize non-finite floats, got error: %v", err)
	}

	// metrics.go guards
	var samples [tickDurationSamples]atomic.Int64
	if p50, p95, p99 := ringPercentiles(nil, 10); p50 != 0 || p95 != 0 || p99 != 0 {
		t.Fatalf("expected zeros for nil samples, got %d,%d,%d", p50, p95, p99)
	}
	if p50, p95, p99 := ringPercentiles(&samples, math.MaxUint64); p50 != 0 || p95 != 0 || p99 != 0 {
		t.Fatalf("expected zeros for empty MaxUint64 samples, got %d,%d,%d", p50, p95, p99)
	}
	var m serverMetrics
	m.observeChunkFill(-5)
	m.observeChunkStreamCatchUp(-5)
	m.observeChunkStreamHoles(-5)
	m.observeChunkStreamQueue(-5)
	if m.chunkFillLastNanos.Load() != 0 || m.chunkStreamCatchUpLastNanos.Load() != 0 ||
		m.chunkStreamHolesLast.Load() != 0 || m.chunkStreamQueueLast.Load() != 0 {
		t.Fatal("expected negative metric observations to be clamped to 0")
	}
}
