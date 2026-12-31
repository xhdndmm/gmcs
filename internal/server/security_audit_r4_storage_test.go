package server

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/world"
)

func TestSecurityR4VanillaDatSymlinkRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.dat")
	if err := os.WriteFile(outside, []byte("not-nbt"), 0o600); err != nil {
		t.Fatal(err)
	}
	levelLink := filepath.Join(dir, "level.dat")
	if err := os.Symlink(outside, levelLink); err != nil {
		t.Fatal(err)
	}
	if _, err := readVanillaLevelDat(dir); err == nil {
		t.Fatal("expected symlink level.dat to be rejected")
	}

	scoreboardLink := filepath.Join(dir, "scoreboard.dat")
	if err := os.Symlink(outside, scoreboardLink); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: config.Config{WorldDir: dir}}
	if err := s.loadVanillaScoreboardDat(); err == nil {
		t.Fatal("expected symlink scoreboard.dat to be rejected")
	}
}

func TestSecurityR4VanillaLevelDatNonFiniteWorldBorder(t *testing.T) {
	s := &Server{
		borderHalfSize:     100,
		borderDamageAmount: 0.25,
		borderDamageBuffer: 5,
	}
	data := mcnbt.Compound{
		"WorldBorder": mcnbt.Compound{
			"Size":           math.Inf(1),
			"DamagePerBlock": math.NaN(),
			"SafeZone":       math.Inf(1),
		},
	}
	if err := s.applyVanillaLevelDat(data); err != nil {
		t.Fatalf("applyVanillaLevelDat failed: %v", err)
	}
	if s.borderHalfSize != 100 || s.borderDamageAmount != 0.25 || s.borderDamageBuffer != 5 {
		t.Fatalf("non-finite border values overwrote state: half=%v dmg=%v buf=%v",
			s.borderHalfSize, s.borderDamageAmount, s.borderDamageBuffer)
	}
}

func TestSecurityR4MobPassengerNonFiniteSanitized(t *testing.T) {
	s := &Server{
		mobs:       make(map[int32]*mob),
		mobTypeIDs: map[mobKind]int32{mobZombie: 1},
	}
	kindByName := map[string]mobKind{mobKinds[mobZombie].name: mobZombie}
	rec := &mobPassengerRecord{
		Type:    mobKinds[mobZombie].name,
		Health:  20,
		Yaw:     float32(math.NaN()),
		Pitch:   float32(math.Inf(1)),
		MotionX: math.NaN(),
		MotionY: math.Inf(1),
		MotionZ: -9999,
	}
	restored := s.restoreMobPassengerLocked(rec, world.DimensionOverworld, kindByName)
	if restored == nil {
		t.Fatal("expected mob passenger to be restored")
	}
	if restored.Yaw != 0 || restored.Pitch != 0 {
		t.Fatalf("expected non-finite yaw/pitch reset to 0, got yaw=%v pitch=%v", restored.Yaw, restored.Pitch)
	}
	if restored.MotionX != 0 || restored.MotionY != 0 || restored.MotionZ != -100 {
		t.Fatalf("unexpected sanitized motion: (%v, %v, %v)", restored.MotionX, restored.MotionY, restored.MotionZ)
	}
}

func TestSecurityR4MerchantOfferPriceMultiplierSanitized(t *testing.T) {
	records := []merchantOfferRecord{
		{Buy: "minecraft:emerald", BuyCount: 1, Sell: "minecraft:bread", SellCount: 1, MaxUses: 4, PriceMultiplier: float32(math.NaN())},
		{Buy: "minecraft:emerald", BuyCount: 1, Sell: "minecraft:bread", SellCount: 1, MaxUses: 4, PriceMultiplier: float32(math.Inf(1))},
		{Buy: "minecraft:emerald", BuyCount: 1, Sell: "minecraft:bread", SellCount: 1, MaxUses: 4, PriceMultiplier: -0.5},
	}
	offers := loadMerchantOffers(records)
	if len(offers) != len(records) {
		t.Fatalf("got %d offers, want %d", len(offers), len(records))
	}
	for i, offer := range offers {
		if offer.PriceMultiplier != 0 {
			t.Fatalf("offer[%d].PriceMultiplier = %v, want 0", i, offer.PriceMultiplier)
		}
	}
}

func TestSecurityR4PendingBlockUpdatesCapped(t *testing.T) {
	sess := &session{
		sentChunks: make(map[world.ChunkPos]struct{}),
	}
	pos := world.ChunkPos{X: 1, Z: 2}
	for i := 0; i < maxPendingBlockUpdatesPerChunk+50; i++ {
		sess.queueBlockUpdate(pos, []byte{1})
		sess.queueBlockUpdateFrame(pos, []byte{2})
	}
	if got := len(sess.pendingBlockUpdates[pos]); got != maxPendingBlockUpdatesPerChunk {
		t.Fatalf("pendingBlockUpdates len = %d, want %d", got, maxPendingBlockUpdatesPerChunk)
	}
	if got := len(sess.pendingBlockUpdatesFrame[pos]); got != maxPendingBlockUpdatesPerChunk {
		t.Fatalf("pendingBlockUpdatesFrame len = %d, want %d", got, maxPendingBlockUpdatesPerChunk)
	}
}

func TestSecurityR4PlayerRecordNonFiniteClamped(t *testing.T) {
	s := &Server{}
	sess := &session{
		server: s,
	}
	infAbs := float32(math.Inf(1))
	sess.applyPlayerRecord(playerRecord{
		Saturation: float32(math.Inf(1)),
		Absorption: &infAbs,
		Exhaustion: float32(math.Inf(1)),
	})
	sess.stateMu.Lock()
	sat, abs, exh := sess.saturation, sess.absorption, sess.exhaustion
	sess.stateMu.Unlock()
	if sat != 0 || abs != 0 || exh != 0 {
		t.Fatalf("expected +Inf values reset to 0, got sat=%v abs=%v exh=%v", sat, abs, exh)
	}
}

func TestSecurityR4TrackedAliveIndexOutOfRangeDim(t *testing.T) {
	var idx trackedAliveIndex
	idx.reset()
	// High ID forces the a.high[dim] branch.
	idx.set(world.Dimension(255), trackedIDBitsetSize+1, 0, 0)
	idx.set(world.Dimension(99), trackedIDBitsetSize+2, 0, 0)
	if _, ok := idx.get(world.Dimension(255), trackedIDBitsetSize+1); ok {
		t.Fatal("expected out-of-range negative dim get to return false")
	}
	if _, ok := idx.get(world.Dimension(99), trackedIDBitsetSize+2); ok {
		t.Fatal("expected out-of-range high dim get to return false")
	}
}

func TestSecurityR4PublishWorldsCacheNegativeDim(t *testing.T) {
	s := &Server{
		worlds: map[world.Dimension]*world.World{
			world.Dimension(255): nil,
		},
	}
	// Must not panic.
	s.publishWorldsCacheLocked()
}
