//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR10OpsValidationAndSymlink(t *testing.T) {
	if isValidOpName("") || isValidOpName("alice:4") || isValidOpName("bob\n") || isValidOpName(strings.Repeat("a", 65)) {
		t.Fatal("expected invalid op names to be rejected")
	}
	if !isValidOpName("Alice_123") {
		t.Fatal("expected valid op name to be accepted")
	}

	var nilSrv *Server
	if err := nilSrv.loadOps(); err != nil {
		t.Fatalf("nil loadOps error: %v", err)
	}
	if err := nilSrv.saveOps(); err != nil {
		t.Fatalf("nil saveOps error: %v", err)
	}
	if err := nilSrv.setOpLevel("Alice", 4); err == nil {
		t.Fatal("expected nil server setOpLevel to return error")
	}
	if got := nilSrv.callerOpLevel(nil); got != 0 {
		t.Fatalf("expected nil callerOpLevel 0, got %d", got)
	}

	tmp := t.TempDir()
	target := filepath.Join(tmp, "target.json")
	if err := os.WriteFile(target, []byte(`{"ops":["Alice"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(tmp, opsFileName)
	if err := os.Symlink(target, linkPath); err != nil {
		t.Fatalf("symlink unsupported: %v", err)
	}
	srv := &Server{config: config.Config{WorldDir: tmp}}
	if err := srv.loadOps(); err == nil {
		t.Fatal("expected symlink ops.json to be rejected")
	}

	// Verify oversized ops.json is rejected.
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linkPath, bytes.Repeat([]byte(" "), maxOpsFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := srv.loadOps(); err == nil {
		t.Fatal("expected oversized ops.json to be rejected")
	}

	// Verify valid save/load strips invalid entries and enforces level bounds.
	if err := srv.setOpLevel("Alice:4", 4); err == nil {
		t.Fatal("expected colon in op name to be rejected")
	}
	if err := srv.setOpLevel("Alice", 5); err == nil {
		t.Fatal("expected out-of-range op level to be rejected")
	}
	if err := srv.setOpLevel("Alice", 2); err != nil {
		t.Fatalf("setOpLevel valid failed: %v", err)
	}
	if err := srv.loadOps(); err != nil {
		t.Fatalf("loadOps valid failed: %v", err)
	}
	if got := srv.opLevel("Alice"); got != 2 {
		t.Fatalf("expected Alice op level 2, got %d", got)
	}
}

func TestSecurityR10DatapackZipSafety(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
	}{
		{"data/minecraft/function/tick.mcfunction", true},
		{"../escape.json", false},
		{"data/../escape.json", false},
		{"/abs/path.json", false},
		{"C:/win/path.json", false},
		{"data/ns/bad\x00name.json", false},
		{"", false},
	}
	for _, tc := range cases {
		_, ok := isSafeZipEntryPath(tc.name)
		if ok != tc.ok {
			t.Errorf("isSafeZipEntryPath(%q) = %v, want %v", tc.name, ok, tc.ok)
		}
	}

	tmp := t.TempDir()
	// Symlink zip path must be rejected.
	realZip := filepath.Join(tmp, "real.zip")
	f, err := os.Create(realZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("data/test/function/a.mcfunction")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("say ok\n"))
	_ = zw.Close()
	_ = f.Close()

	linkZip := filepath.Join(tmp, "link.zip")
	if err := os.Symlink(realZip, linkZip); err != nil {
		t.Fatalf("symlink unsupported: %v", err)
	}
	if err := walkZipDatapackFiles(linkZip, func(string, []byte) error { return nil }); err == nil {
		t.Fatal("expected symlink zip path to be rejected")
	}

	// Normal zip passes.
	seen := 0
	if err := walkZipDatapackFiles(realZip, func(string, []byte) error {
		seen++
		return nil
	}); err != nil {
		t.Fatalf("walkZipDatapackFiles valid zip failed: %v", err)
	}
	if seen != 1 {
		t.Fatalf("expected 1 file in valid zip, got %d", seen)
	}

	// Zip containing a symlink entry must be rejected.
	symEntryZip := filepath.Join(tmp, "symentry.zip")
	sf, err := os.Create(symEntryZip)
	if err != nil {
		t.Fatal(err)
	}
	szw := zip.NewWriter(sf)
	hdr := &zip.FileHeader{Name: "data/test/function/link.mcfunction", Method: zip.Store}
	hdr.SetMode(os.ModeSymlink | 0o777)
	sw, err := szw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sw.Write([]byte("/etc/hosts"))
	_ = szw.Close()
	_ = sf.Close()
	if err := walkZipDatapackFiles(symEntryZip, func(string, []byte) error { return nil }); err == nil {
		t.Fatal("expected zip with symlink entry to be rejected")
	}

	// Zip containing traversal entry must be rejected.
	travZip := filepath.Join(tmp, "trav.zip")
	tf, err := os.Create(travZip)
	if err != nil {
		t.Fatal(err)
	}
	tzw := zip.NewWriter(tf)
	tw, err := tzw.Create("../outside.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte("nope"))
	_ = tzw.Close()
	_ = tf.Close()
	if err := walkZipDatapackFiles(travZip, func(string, []byte) error { return nil }); err == nil {
		t.Fatal("expected zip with traversal path to be rejected")
	}
}

func TestSecurityR10RaidFileSafety(t *testing.T) {
	var nilSrv *Server
	if err := nilSrv.saveRaids(); err != nil {
		t.Fatalf("nil saveRaids error: %v", err)
	}
	if err := nilSrv.loadRaids(); err != nil {
		t.Fatalf("nil loadRaids error: %v", err)
	}

	tmp := t.TempDir()
	target := filepath.Join(tmp, "other.json")
	if err := os.WriteFile(target, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	raidLink := filepath.Join(tmp, raidsFileName)
	if err := os.Symlink(target, raidLink); err != nil {
		t.Fatalf("symlink unsupported: %v", err)
	}
	srv := &Server{config: config.Config{WorldDir: tmp}}
	if err := srv.loadRaids(); err == nil {
		t.Fatal("expected symlink raids.json to be rejected")
	}
}

func TestSecurityR10PrometheusEscapingAndHeaders(t *testing.T) {
	got := escapePrometheusLabel("over\"world\n\\test\r")
	want := "over\\\"world\\n\\\\test\\r"
	if got != want {
		t.Fatalf("escapePrometheusLabel = %q, want %q", got, want)
	}

	var nilSrv *Server
	if out := nilSrv.RenderPrometheusMetrics(); out != "" {
		t.Fatalf("expected empty metrics for nil server, got %q", out)
	}

	srv := &Server{}
	h := srv.prometheusHandler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected nosniff header on /metrics")
	}

	postReq := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /metrics, got %d", postRec.Code)
	}
}

func TestSecurityR10WindowValidityGuards(t *testing.T) {
	var nilSrv *Server
	var nilSession *session
	nilSession.validateOpenWindow()

	if nilSrv.containerStillValid(nil, nil) {
		t.Fatal("expected nil containerStillValid to be false")
	}
	if nilSrv.blockStillIs(world.DimensionOverworld, [3]int{0, 64, 0}, nil) {
		t.Fatal("expected nil blockStillIs to be false")
	}

	srv := &Server{}
	if srv.blockStillIs(world.DimensionOverworld, [3]int{0, -10000, 0}, func(uint16) bool { return true }) {
		t.Fatal("expected out-of-bounds Y blockStillIs to be false")
	}

	p := &session{writer: io.Discard}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: math.NaN(), y: 64, z: 0})
	if playerCanHoldWindow(p) {
		t.Fatal("expected NaN position player to be denied window")
	}
	p.setPlayerPosition(0, 64, 0, 0, 0)
	p.gameMode.Store(uint32(config.GameModeSpectator))
	if playerCanHoldWindow(p) {
		t.Fatal("expected spectator player to be denied window")
	}
	p.gameMode.Store(uint32(config.GameModeSurvival))
	p.dead.Store(true)
	if playerCanHoldWindow(p) {
		t.Fatal("expected dead player to be denied window")
	}
}

func TestSecurityR10CommandsDatapackDamageWorldBorder(t *testing.T) {
	if isValidDatapackID(".hidden") || isValidDatapackID("../bad") || isValidDatapackID("a/b") {
		t.Fatal("expected invalid datapack IDs to be rejected")
	}
	if isValidDatapackToggleName("file/../bad") || isValidDatapackToggleName("a\\b") || isValidDatapackToggleName("bad\x00") {
		t.Fatal("expected invalid datapack toggle names to be rejected")
	}
	if !isValidDatapackToggleName("file/mypack") {
		t.Fatal("expected valid file/mypack toggle name to be accepted")
	}

	var nilSrv *Server
	if res := nilSrv.handleDatapackCommand(nil, "list"); res.success {
		t.Fatal("expected nil server datapack command to fail")
	}
	nilSrv.handleDamageCommand(nil, commandSource{}, "a 1")
	nilSrv.handleWorldBorderCommand(nil, "get")

	if got := formatDamageAmount(float32(math.NaN())); got != "0.0" {
		t.Fatalf("expected NaN formatDamageAmount to be 0.0, got %q", got)
	}
	if _, ok := parseWorldBorderTimeTicks("NaNs"); ok {
		t.Fatal("expected NaNs worldborder time to be rejected")
	}
	if _, ok := parseWorldBorderTimeTicks("-5s"); ok {
		t.Fatal("expected negative worldborder time to be rejected")
	}
	if got, ok := parseWorldBorderTimeTicks("1e30d"); !ok || got != math.MaxInt32 {
		t.Fatalf("expected huge worldborder time clamped to MaxInt32, got %d (%v)", got, ok)
	}

	srv := &Server{}
	player := &session{writer: io.Discard}
	srv.handleDamageCommand(player, commandSource{}, "@a 1e9")
	srv.handleWorldBorderCommand(player, "center 1e9 0")
	srv.handleWorldBorderCommand(player, "damage amount 1e9")
}

func TestSecurityR10CombatRiptideAndEquipment(t *testing.T) {
	if got := riptideCollisionDamage(10000); got > maxRiptideDamage {
		t.Fatalf("riptide damage exceeded cap: %v", got)
	}
	if got := riptideCollisionReach(10000); got > maxRiptideReach {
		t.Fatalf("riptide reach exceeded cap: %v", got)
	}

	var nilSrv *Server
	var nilSession *session
	nilSrv.applyRiptideCollision(nil, 3, math.NaN(), 0, 0)
	nilSrv.applyPlayerKnockback(nil, math.NaN(), 1, 1)
	nilSrv.addPlayerArrowCount(nil)
	nilSession.refreshEquipmentSnapshot()
	if got := nilSession.attackStrengthScale(item.Stack{}); got != 0 {
		t.Fatalf("expected 0 scale for nil session, got %v", got)
	}
	if got := nilSrv.playerEquipmentPacket(nil); got != nil {
		t.Fatal("expected nil packet for nil player")
	}
	if got := encodeEquipmentPacket(1, nil); got != nil {
		t.Fatal("expected nil packet for nil stacks")
	}
	if got := equipmentAttributeModifiers(nil); got != nil {
		t.Fatal("expected nil modifiers for nil stacks")
	}

	srv := &Server{}
	p := &session{writer: io.Discard, entityID: 42}
	p.arrowCount.Store(maxPlayerArrowCount)
	srv.addPlayerArrowCount(p)
	if got := p.arrowCount.Load(); got != maxPlayerArrowCount {
		t.Fatalf("expected arrowCount capped at %d, got %d", maxPlayerArrowCount, got)
	}

	var out [protocol.EquipmentSlotCount]item.Stack
	p.selectedSlot.Store(99) // out-of-range hotbar slot
	p.inventory.Set(item.SlotOffhand, item.Stack{ItemID: 1, Count: -3})
	playerEquipmentStacks(p, &out)
	if !out[protocol.EquipmentMainHand].IsEmpty() {
		t.Fatal("expected out-of-range hotbar slot to produce empty mainhand")
	}
	if !out[protocol.EquipmentOffHand].IsEmpty() {
		t.Fatal("expected negative count offhand stack to be sanitized empty")
	}
}
