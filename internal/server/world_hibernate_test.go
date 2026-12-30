//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestWorldHibernateAndWake(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.IdleHibernateSeconds = 60
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New server: %v", err)
	}

	// Ensure at least one chunk is loaded before hibernation
	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatalf("load chunk (0,0): %v", err)
	}
	if snap := srv.MetricsSnapshot(); snap.LoadedChunks == 0 {
		t.Fatalf("expected loaded chunks > 0 before hibernate")
	}

	// Wake on non-hibernating server is a fast no-op
	if woke, _, err := srv.Wake(); err != nil || woke {
		t.Fatalf("Wake on active server = (%v, %v), want (false, nil)", woke, err)
	}

	// Hibernate unloads all chunks and enters hibernating state
	unloaded, err := srv.Hibernate()
	if err != nil {
		t.Fatalf("Hibernate: %v", err)
	}
	if unloaded == 0 {
		t.Fatalf("expected unloaded chunks > 0, got 0")
	}
	if !srv.IsHibernating() {
		t.Fatalf("expected IsHibernating() == true")
	}
	if snap := srv.MetricsSnapshot(); snap.LoadedChunks != 0 {
		t.Fatalf("expected 0 loaded chunks during hibernate, got %d", snap.LoadedChunks)
	}

	// Idempotent second Hibernate
	if unloaded2, err := srv.Hibernate(); err != nil || unloaded2 != 0 {
		t.Fatalf("second Hibernate = (%d, %v), want (0, nil)", unloaded2, err)
	}

	// Wake restores active state well within 2s
	woke, elapsed, err := srv.Wake()
	if err != nil {
		t.Fatalf("Wake: %v", err)
	}
	if !woke {
		t.Fatalf("expected Wake() to report woke=true")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Wake() took %v, expected < 2s", elapsed)
	}
	if srv.IsHibernating() {
		t.Fatalf("expected IsHibernating() == false after Wake")
	}
	// Reloading chunk (0,0) works seamlessly after wake
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatalf("reload chunk (0,0) after wake: %v", err)
	}
}
