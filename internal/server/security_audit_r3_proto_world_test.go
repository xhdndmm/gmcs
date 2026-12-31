package server

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	mcnbt "gmcs/internal/mcnbt"
	"gmcs/internal/world"
)

func TestSecurityR3LoadDataStorageRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "outside.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(dir, dataStorageFileName)); err != nil {
		t.Fatalf("create symlink: %v", err)
	}
	srv := &Server{config: config.Config{WorldDir: dir}}
	if err := srv.loadDataStorage(); err == nil {
		t.Fatal("expected loadDataStorage to reject symlinked storage file")
	}
}

func TestSecurityR3RestoreWorldSnapshotRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	worldDir := filepath.Join(dir, "world")
	if err := os.MkdirAll(worldDir, 0o755); err != nil {
		t.Fatalf("mkdir world: %v", err)
	}
	snapRoot := filepath.Join(worldDir, "snapshots")
	if err := os.MkdirAll(snapRoot, 0o755); err != nil {
		t.Fatalf("mkdir snapRoot: %v", err)
	}
	outside := filepath.Join(dir, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, snapshotManifestName), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	snapID := "20261231_000000"
	if err := os.Symlink(outside, filepath.Join(snapRoot, snapID)); err != nil {
		t.Fatalf("create symlink: %v", err)
	}
	srv := &Server{config: config.Config{WorldDir: worldDir}}
	if err := srv.RestoreWorldSnapshot(snapID); err == nil {
		t.Fatal("expected RestoreWorldSnapshot to reject symlinked snapshot directory")
	}
}

func TestSecurityR3ApplyDamageRejectsNonFiniteAndNegative(t *testing.T) {
	s := &session{health: maxPlayerHealth, food: maxPlayerFood, saturation: 5}
	srv := &Server{}
	now := time.Now()
	for _, amt := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), -5} {
		h, _, _, applied, died, _ := s.applyDamage(srv, amt, 0, now)
		if applied || died {
			t.Fatalf("amount=%v unexpectedly applied=%v died=%v", amt, applied, died)
		}
		if math.IsNaN(float64(h)) || h != maxPlayerHealth {
			t.Fatalf("amount=%v corrupted health=%v", amt, h)
		}
	}
}

func TestSecurityR3MerchantAdjustedBuyNonFiniteAndOverflow(t *testing.T) {
	offer := merchantOffer{
		Buy:             item.Stack{ItemID: 1, Count: 10},
		Demand:          math.MaxInt32,
		SpecialPrice:    math.MaxInt32,
		PriceMultiplier: float32(math.NaN()),
	}
	got := merchantAdjustedBuyWithReputation(offer, 0, 100)
	if got.Count < 1 {
		t.Fatalf("unexpected count %d for NaN price multiplier", got.Count)
	}
	offer.PriceMultiplier = float32(math.Inf(1))
	got = merchantAdjustedBuyWithReputation(offer, 5, -100)
	if got.Count < 1 {
		t.Fatalf("unexpected count %d for +Inf price multiplier", got.Count)
	}
}

func TestSecurityR3BlockEntityProfilePropertiesCapped(t *testing.T) {
	props := make([]any, 0, 40)
	for i := 0; i < 40; i++ {
		props = append(props, mcnbt.Compound{
			"name":  "textures",
			"value": "abc",
		})
	}
	root := mcnbt.Compound{
		"profile": mcnbt.Compound{
			"properties": props,
		},
	}
	var be world.BlockEntity
	applyBlockEntityNBTFields(&be, root)
	if len(be.ProfileProperties) > 16 {
		t.Fatalf("ProfileProperties length = %d, want <= 16", len(be.ProfileProperties))
	}
}

func TestSecurityR3ApplyPickedItemConcurrentRace(t *testing.T) {
	s := &session{writer: io.Discard}
	s.gameMode.Store(uint32(config.GameModeCreative))
	s.inventory.Set(10, item.Stack{ItemID: 1, Count: 1})
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				s.applyPickedItem(item.Stack{ItemID: 1, Count: 1})
				s.applyPickedItem(item.Stack{ItemID: 2, Count: 1})
			}
		}()
	}
	wg.Wait()
}
