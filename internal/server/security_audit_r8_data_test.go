package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

func TestSecurityR8TimelineNumericAndNilSafety(t *testing.T) {
	var nilSrv *Server
	nilSrv.ensureTimelinesLoaded()
	if ids := nilSrv.timelineActiveIDsForDimension(world.DimensionOverworld); ids != nil {
		t.Fatalf("expected nil timeline IDs on nil Server, got %v", ids)
	}
	if v, ok := nilSrv.timelineFloatAt("minecraft:day", envAttrSunAngle, 0, 42); ok || v != 42 {
		t.Fatalf("expected fallback on nil Server, got (%v, %v)", v, ok)
	}
	if b, ok := nilSrv.timelineBoolAt("minecraft:day", envAttrCreakingActive, 0, true); ok || !b {
		t.Fatalf("expected fallback bool on nil Server, got (%v, %v)", b, ok)
	}
	if s, ok := nilSrv.timelineStringAt("minecraft:moon", "minecraft:gameplay/moon_phase", 0, "fb"); ok || s != "fb" {
		t.Fatalf("expected fallback string on nil Server, got (%v, %v)", s, ok)
	}

	if got := applyTimelineEase("linear", math.NaN()); got != 0 {
		t.Fatalf("expected NaN ease progress to clamp to 0, got %v", got)
	}
	if got := applyTimelineEase("in_out_sine", math.Inf(1)); got != 1 {
		t.Fatalf("expected +Inf ease progress to clamp to 1, got %v", got)
	}

	// Extreme ticks must not overflow int64 or produce NaN/Inf progress.
	track := timelineTrack{
		Ease: "linear",
		Keyframes: []timelineKeyframe{
			{Ticks: math.MinInt64 / 2, Value: []byte("0")},
			{Ticks: math.MaxInt64 / 2, Value: []byte("1")},
		},
	}
	_, _, prog, ok := sampleTimelineTrack(math.MaxInt64, track, 0)
	if !ok || math.IsNaN(prog) || math.IsInf(prog, 0) || prog < 0 || prog > 1 {
		t.Fatalf("invalid progress from extreme keyframe ticks: prog=%v ok=%v", prog, ok)
	}
}

func TestSecurityR8EnvFloatModifierFinite(t *testing.T) {
	if got := applyEnvFloatModifier(10, math.NaN(), "override"); got != 10 {
		t.Fatalf("expected NaN arg to preserve base 10, got %v", got)
	}
	if got := applyEnvFloatModifier(1e308, 1e308, "add"); got != 1e308 {
		t.Fatalf("expected overflowing add to preserve base, got %v", got)
	}
	if got := applyEnvFloatModifier(1e200, 1e200, "multiply"); got != 1e200 {
		t.Fatalf("expected overflowing multiply to preserve base, got %v", got)
	}
}

func TestSecurityR8ScoreboardCriteriaBounds(t *testing.T) {
	if got := ceilToInt32(math.NaN()); got != 0 {
		t.Fatalf("expected NaN ceilToInt32=0, got %d", got)
	}
	if got := ceilToInt32(math.Inf(1)); got != math.MaxInt32 {
		t.Fatalf("expected +Inf ceilToInt32=MaxInt32, got %d", got)
	}
	if got := ceilToInt32(math.Inf(-1)); got != math.MinInt32 {
		t.Fatalf("expected -Inf ceilToInt32=MinInt32, got %d", got)
	}

	s := &Server{
		objectives: map[string]*scoreboardObjective{
			"kills": {name: "kills", criteria: "totalKillCount"},
		},
		scores: map[string]map[string]int32{
			"kills": {"alice": math.MaxInt32 - 1},
		},
	}
	s.incrementScoreboardCriteria("alice", "totalKillCount", 10)
	if got := s.scores["kills"]["alice"]; got != math.MaxInt32 {
		t.Fatalf("expected saturating MaxInt32, got %d", got)
	}
	s.scores["kills"]["alice"] = math.MinInt32 + 1
	s.incrementScoreboardCriteria("alice", "totalKillCount", -10)
	if got := s.scores["kills"]["alice"]; got != math.MinInt32 {
		t.Fatalf("expected saturating MinInt32, got %d", got)
	}
}

func TestSecurityR8AdvancementPacketSafety(t *testing.T) {
	if got := finiteFloat32OrZero(float32(math.NaN())); got != 0 {
		t.Fatalf("expected NaN coordinate sanitized to 0, got %v", got)
	}
	if got := finiteFloat32OrZero(float32(math.Inf(-1))); got != 0 {
		t.Fatalf("expected -Inf coordinate sanitized to 0, got %v", got)
	}
	// Nil advancement entry must not panic or miscount packet entries.
	pkt := encodeAdvancementUpdatePacket(true, []advancementPacketEntry{{advancement: nil}}, nil, true, 0)
	if len(pkt) == 0 {
		t.Fatal("expected non-empty encoded advancement packet")
	}
	// Direct call to appendAdvancementProgress with nil adv must not panic.
	if got := appendAdvancementProgress(nil, nil, nil, 0); len(got) != 0 {
		t.Fatalf("expected empty output for nil adv, got %d bytes", len(got))
	}
}
