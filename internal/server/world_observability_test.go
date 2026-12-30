//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestPrometheusMetricsEndpoint(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New server: %v", err)
	}

	h := srv.prometheusHandler()

	// GET /metrics
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("GET /metrics Content-Type = %q, want text/plain", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"gmcs_tps ",
		"gmcs_ticks_total ",
		"gmcs_tick_overruns_total ",
		`gmcs_mspt_milliseconds{quantile="0.5"} `,
		`gmcs_mspt_milliseconds{quantile="0.95"} `,
		`gmcs_mspt_milliseconds{quantile="0.99"} `,
		"gmcs_players_online ",
		"gmcs_chunks_loaded ",
		`gmcs_entities_loaded{type="mob"} `,
		"gmcs_go_goroutines ",
		"gmcs_go_heap_alloc_bytes ",
		"gmcs_go_gc_cycles_total ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics missing metric %q\nbody:\n%s", want, body)
		}
	}

	// HEAD /metrics
	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/metrics", nil))
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Fatalf("HEAD /metrics status=%d len=%d, want 200 and 0", headRec.Code, headRec.Body.Len())
	}

	// POST /metrics -> 405
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /metrics status = %d, want 405", postRec.Code)
	}

	// GET /healthz
	healthRec := httptest.NewRecorder()
	h.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if healthRec.Code != http.StatusOK || healthRec.Body.String() != "ok\n" {
		t.Fatalf("GET /healthz status=%d body=%q, want 200 ok\\n", healthRec.Code, healthRec.Body.String())
	}
}

func TestWorldSnapshotIncrementalPruneAndRestore(t *testing.T) {
	baseDir := t.TempDir()
	worldDir := filepath.Join(baseDir, "world")
	snapDir := filepath.Join(baseDir, "snapshots")
	if err := os.MkdirAll(filepath.Join(worldDir, "region"), 0o755); err != nil {
		t.Fatalf("mkdir region: %v", err)
	}

	staticFile := filepath.Join(worldDir, "region", "r.0.0.mca")
	mutFile := filepath.Join(worldDir, "region", "custom_state.dat")
	if err := os.WriteFile(staticFile, []byte("region-v1"), 0o644); err != nil {
		t.Fatalf("write staticFile: %v", err)
	}
	if err := os.WriteFile(mutFile, []byte("level-v1"), 0o644); err != nil {
		t.Fatalf("write mutFile: %v", err)
	}

	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SnapshotDir = snapDir
	cfg.SnapshotKeepCount = 2
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New server: %v", err)
	}

	// Snapshot 1: initial full copy
	snap1, err := srv.CreateWorldSnapshot()
	if err != nil {
		t.Fatalf("CreateWorldSnapshot #1: %v", err)
	}
	if snap1.Files < 2 || snap1.HardlinkedFiles != 0 || snap1.CopiedFiles != snap1.Files {
		t.Fatalf("unexpected snap1 stats: %+v", snap1)
	}

	// Modify level.dat with a distinct size & modtime; leave r.0.0.mca untouched
	time.Sleep(2 * time.Millisecond)
	if err := os.WriteFile(mutFile, []byte("level-v2-updated"), 0o644); err != nil {
		t.Fatalf("update mutFile: %v", err)
	}

	// Snapshot 2: untouched file should be hardlinked
	snap2, err := srv.CreateWorldSnapshot()
	if err != nil {
		t.Fatalf("CreateWorldSnapshot #2: %v", err)
	}
	if snap2.HardlinkedFiles < 1 || snap2.CopiedFiles < 1 {
		t.Fatalf("expected incremental hardlink + copy in snap2, got %+v", snap2)
	}
	fi1, err := os.Stat(filepath.Join(snapDir, snap1.ID, "region", "r.0.0.mca"))
	if err != nil {
		t.Fatalf("stat snap1 staticFile: %v", err)
	}
	fi2, err := os.Stat(filepath.Join(snapDir, snap2.ID, "region", "r.0.0.mca"))
	if err != nil {
		t.Fatalf("stat snap2 staticFile: %v", err)
	}
	if !os.SameFile(fi1, fi2) {
		t.Errorf("expected unchanged file to be hardlinked between snap1 and snap2")
	}

	// Snapshot 3: triggers retention pruning (keep=2 -> snap1 pruned)
	time.Sleep(2 * time.Millisecond)
	if err := os.WriteFile(mutFile, []byte("level-v3-corrupt"), 0o644); err != nil {
		t.Fatalf("update mutFile v3: %v", err)
	}
	snap3, err := srv.CreateWorldSnapshot()
	if err != nil {
		t.Fatalf("CreateWorldSnapshot #3: %v", err)
	}
	list, err := srv.ListWorldSnapshots()
	if err != nil {
		t.Fatalf("ListWorldSnapshots: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 retained snapshots, got %d (%+v)", len(list), list)
	}
	if list[0].ID != snap3.ID || list[1].ID != snap2.ID {
		t.Fatalf("unexpected retained snapshot order: %+v", list)
	}

	// Restore snap2 -> level.dat should roll back to "level-v2-updated"
	if err := srv.RestoreWorldSnapshot(snap2.ID); err != nil {
		t.Fatalf("RestoreWorldSnapshot(snap2): %v", err)
	}
	restored, err := os.ReadFile(mutFile)
	if err != nil {
		t.Fatalf("read restored mutFile: %v", err)
	}
	if string(restored) != "level-v2-updated" {
		t.Fatalf("restored mutFile = %q, want %q", string(restored), "level-v2-updated")
	}

	// Path traversal & invalid IDs must fail
	for _, badID := range []string{"", ".", "..", "../escape", `a\b`, "nonexistent-id"} {
		if err := srv.RestoreWorldSnapshot(badID); err == nil {
			t.Errorf("RestoreWorldSnapshot(%q) succeeded, want error", badID)
		}
	}
}
