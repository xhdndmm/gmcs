package world

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReadNoFollowHardening(t *testing.T) {
	if _, err := openReadNoFollow(""); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("expected os.ErrInvalid for empty path, got %v", err)
	}
	dir := t.TempDir()
	if f, err := openReadNoFollow(dir); err == nil {
		_ = f.Close()
		t.Fatalf("expected error when opening directory %q", dir)
	}
	target := filepath.Join(dir, "target.dat")
	if err := os.WriteFile(target, []byte("ok"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	f, err := openReadNoFollow(target)
	if err != nil {
		t.Fatalf("expected regular file open to succeed, got %v", err)
	}
	_ = f.Close()

	link := filepath.Join(dir, "link.dat")
	if err := os.Symlink(target, link); err == nil {
		if lf, err := openReadNoFollow(link); err == nil {
			_ = lf.Close()
			t.Fatalf("expected symlink open to fail")
		}
	}
}

func TestAbsMinIntOverflow(t *testing.T) {
	if got := abs(math.MinInt); got != math.MaxInt {
		t.Fatalf("abs(math.MinInt) = %d, want %d", got, math.MaxInt)
	}
	if got := abs(-42); got != 42 {
		t.Fatalf("abs(-42) = %d, want 42", got)
	}
	if got := abs(42); got != 42 {
		t.Fatalf("abs(42) = %d, want 42", got)
	}
}

func TestNilGuardsR15(t *testing.T) {
	var w *World
	if snap, ok := w.VanillaChunkSnapshot(0, 0); ok || snap != nil {
		t.Fatalf("expected nil, false for nil World snapshot, got %v, %v", snap, ok)
	}
	if got := EncodeChunkPayload(nil); got != nil {
		t.Fatalf("expected nil for EncodeChunkPayload(nil), got %v", got)
	}
	var g *VanillaGenerator
	if !g.SpawnHint(0, 0) {
		t.Fatalf("expected nil VanillaGenerator.SpawnHint to return true")
	}
	if got := g.SurfaceY(0, 0); got != FlatGroundLevel {
		t.Fatalf("expected nil VanillaGenerator.SurfaceY to return %d, got %d", FlatGroundLevel, got)
	}
	if got := g.Dimension(); got != DimensionOverworld {
		t.Fatalf("expected nil VanillaGenerator.Dimension to return %v, got %v", DimensionOverworld, got)
	}
	if chunk := g.GenerateChunk(0, 0); chunk == nil {
		t.Fatalf("expected nil VanillaGenerator.GenerateChunk to return fallback chunk")
	}
}

func TestGeneratedIntsRejectsNonFiniteFloat(t *testing.T) {
	for _, val := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got, ok := generatedInts([]any{1, val}); ok || got != nil {
			t.Fatalf("expected non-finite float %v to be rejected, got %v, %v", val, got, ok)
		}
	}
	got, ok := generatedInts([]any{int32(1), int64(2), 3, float64(4)})
	if !ok || len(got) != 4 || got[0] != 1 || got[1] != 2 || got[2] != 3 || got[3] != 4 {
		t.Fatalf("unexpected generatedInts result: %v, %v", got, ok)
	}
}

func TestTuningForLevelBounds(t *testing.T) {
	for _, level := range []PerformanceLevel{PerformanceLow, PerformanceMid, PerformanceHigh} {
		tuning := tuningForLevel(level, 0)
		if tuning.PrefetchQueue < 1 {
			t.Fatalf("level %v returned PrefetchQueue=%d < 1", level, tuning.PrefetchQueue)
		}
		if tuning.PrefetchWorkers < 1 {
			t.Fatalf("level %v returned PrefetchWorkers=%d < 1", level, tuning.PrefetchWorkers)
		}
	}
}
