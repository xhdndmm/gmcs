//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR11BanIPsHardening(t *testing.T) {
	if got := normalizeIP("not-an-ip"); got != "" {
		t.Fatalf("expected empty for invalid IP, got %q", got)
	}
	if got := normalizeIP("203.0.113.10:25565"); got != "203.0.113.10" {
		t.Fatalf("expected 203.0.113.10, got %q", got)
	}
	if got := normalizeIP("198.51.100.42/24"); got != "198.51.100.0/24" {
		t.Fatalf("expected canonical CIDR 198.51.100.0/24, got %q", got)
	}
	if got := normalizeIP("198.51.100.999/24"); got != "" {
		t.Fatalf("expected empty for invalid CIDR, got %q", got)
	}
	if got := sanitizeBanIPReason("bad\x00\nreason"); got != "badreason" {
		t.Fatalf("expected control chars stripped, got %q", got)
	}
	if got := sanitizeBanIPReason(strings.Repeat("a", maxBanIPReasonLen+50)); len(got) != maxBanIPReasonLen {
		t.Fatalf("expected reason capped to %d, got %d", maxBanIPReasonLen, len(got))
	}

	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	s := &Server{config: cfg, bannedIPs: map[string]string{"198.51.100.0/24": "cidr"}}
	if err := s.saveBanIPs(); err != nil {
		t.Fatalf("saveBanIPs: %v", err)
	}
	info, err := os.Stat(s.bannedIPsPath())
	if err != nil {
		t.Fatalf("stat banned-ips.json: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("banned-ips.json perm = %o, want 0600", perm)
	}
	if !s.isIPBanned("198.51.100.77") || s.ipBanReason("198.51.100.77") != "cidr" {
		t.Fatalf("expected CIDR ban match for 198.51.100.77")
	}
	if s.isIPBanned("198.51.101.77") {
		t.Fatalf("did not expect CIDR ban match for 198.51.101.77")
	}

	// Refuse symlink reads in loadBanIPs.
	symDir := t.TempDir()
	target := filepath.Join(symDir, "real.json")
	if err := os.WriteFile(target, []byte(`{"ips":[]}`), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	cfg2 := config.Default()
	cfg2.WorldDir = symDir
	s2 := &Server{config: cfg2}
	if err := os.Symlink(target, s2.bannedIPsPath()); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := s2.loadBanIPs(); err == nil {
		t.Fatalf("expected loadBanIPs to reject symlink")
	}

	// Nil receiver guards.
	var nilSrv *Server
	if err := nilSrv.loadBanIPs(); err != nil {
		t.Fatalf("nil loadBanIPs: %v", err)
	}
	if err := nilSrv.saveBanIPs(); err != nil {
		t.Fatalf("nil saveBanIPs: %v", err)
	}
	if nilSrv.isIPBanned("192.0.2.1") || nilSrv.ipBanReason("192.0.2.1") != "" {
		t.Fatalf("nil server should not report bans")
	}
}

func TestSecurityR11AuthHardening(t *testing.T) {
	// Malformed UUID with misplaced hyphens must be rejected.
	if _, err := parseUndashedUUID("0-69a79f444e94726a5befca90e38aaf5"); err == nil {
		t.Fatalf("expected misplaced-hyphen UUID to be rejected")
	}
	if _, err := parseUndashedUUID("069a79f4-44e9-4726-a5be-fca90e38aaf5"); err != nil {
		t.Fatalf("expected canonical dashed UUID to pass: %v", err)
	}
	if _, err := parseUndashedUUID("069a79f444e94726a5befca90e38aaf5"); err != nil {
		t.Fatalf("expected undashed UUID to pass: %v", err)
	}

	// Redirect must not be followed.
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"069a79f444e94726a5befca90e38aaf5","name":"Player"}`)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()

	cfg := config.Default()
	cfg.SessionServerURL = origin.URL
	srv := &Server{config: cfg, httpClient: origin.Client()}
	if _, err := srv.verifySession("Player", "hash123"); err == nil {
		t.Fatalf("expected redirect response to fail verifySession")
	}
	if redirected {
		t.Fatalf("verifySession must not follow HTTP redirects")
	}

	// Non-HTTP(S) scheme rejected.
	cfg.SessionServerURL = "file:///etc/passwd"
	if _, err := srv.verifySession("Player", "hash123"); err == nil {
		t.Fatalf("expected non-http(s) scheme to be rejected")
	}

	// Control char or oversized username rejected.
	cfg.SessionServerURL = origin.URL
	if _, err := srv.verifySession("Bad\nName", "hash123"); err == nil {
		t.Fatalf("expected control char username to be rejected")
	}
	if _, err := srv.verifySession(strings.Repeat("a", maxSessionUsernameLen+1), "hash123"); err == nil {
		t.Fatalf("expected oversized username to be rejected")
	}
	var nilSrv *Server
	if _, err := nilSrv.verifySession("Player", "hash123"); err == nil {
		t.Fatalf("expected nil server error")
	}
}

func TestSecurityR11CookieHardening(t *testing.T) {
	sess := &session{name: "Tester", writer: io.Discard}
	longKey := "gmcs:" + strings.Repeat("k", maxCookieKeyLength)
	if sess.registerPendingCookie(longKey) {
		t.Fatalf("expected oversized cookie key to be rejected")
	}
	for i := 0; i < maxPendingCookies; i++ {
		if !sess.registerPendingCookie(fmt.Sprintf("gmcs:k%d", i)) {
			t.Fatalf("expected pending cookie %d to succeed", i)
		}
	}
	if sess.registerPendingCookie("gmcs:overflow") {
		t.Fatalf("expected pending cookie beyond cap to be rejected")
	}

	var nilSess *session
	nilSess.handleCookieResponse(nil)
	if nilSess.registerPendingCookie("gmcs:a") {
		t.Fatalf("nil session should not register pending cookie")
	}
	if _, ok := nilSess.cookie("gmcs:a"); ok {
		t.Fatalf("nil session should not return cookie")
	}
	var nilSrv *Server
	if err := nilSrv.RequestCookie("a", "gmcs:a"); err == nil {
		t.Fatalf("expected error from nil server RequestCookie")
	}
}

func TestSecurityR11ConsoleHardening(t *testing.T) {
	var nilSrv *Server
	if out, stop := nilSrv.ExecuteConsoleCommand("help"); stop || out == "" {
		t.Fatalf("unexpected nil server console response: %q, %v", out, stop)
	}
	srv := &Server{}
	if out, stop := srv.ExecuteConsoleCommand(strings.Repeat("x", maxConsoleCommandLen+1)); stop || !strings.Contains(out, "命令过长") {
		t.Fatalf("expected oversized console line rejection, got %q", out)
	}
	if out, _ := srv.ExecuteConsoleCommand("op bad\x00user"); !strings.Contains(out, "玩家名无效") {
		t.Fatalf("expected control char op username rejection, got %q", out)
	}
}

func TestSecurityR11CommandBlocksHardening(t *testing.T) {
	var nilSrv *Server
	nilSrv.tickCommandBlocks()
	nilSrv.refreshCommandBlock(nil, world.DimensionOverworld, [3]int{0, 64, 0}, 0)
	budget := 10
	nilSrv.executeCommandBlockChain(world.DimensionOverworld, [3]int{0, 64, 0}, 0, world.BlockEntity{}, nil, &budget)

	srv := &Server{}
	// Out-of-bounds Y must return cleanly without touching world.
	srv.executeCommandBlockChain(world.DimensionOverworld, [3]int{0, -1000, 0}, 0, world.BlockEntity{Command: "list"}, nil, &budget)
	if budget != 10 {
		t.Fatalf("expected out-of-bounds Y not to consume budget, got %d", budget)
	}
}

func TestSecurityR11RideHardening(t *testing.T) {
	var nilSrv *Server
	nilSrv.handleRideCommand(nil, commandSource{}, "a mount b")

	srv := &Server{}
	player := &session{server: srv, name: "Rider", entityID: 42, writer: io.Discard}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	// Nil player must not panic.
	srv.handleRideCommand(nil, commandSource{}, "@s dismount")
	// Short args must not panic.
	srv.handleRideCommand(player, commandSource{}, "")
}

func TestSecurityR11CoordsHardening(t *testing.T) {
	if src := commandSourceForSession(nil); src.x != 0 || src.y != 0 || src.z != 0 {
		t.Fatalf("expected zero commandSource for nil session, got %+v", src)
	}
	base := commandSource{x: 0, y: 64, z: 0, dim: world.DimensionOverworld}
	if _, _, _, err := parseCommandPositionFrom(base, "NaN", "64", "0"); err == nil {
		t.Fatalf("expected NaN coordinate error")
	}
	if _, _, _, err := parseCommandPositionFrom(base, "+Inf", "64", "0"); err == nil {
		t.Fatalf("expected +Inf coordinate error")
	}
	if _, _, _, err := parseCommandPositionFrom(base, "30000001", "64", "0"); err == nil {
		t.Fatalf("expected out-of-bounds coordinate error")
	}
	if _, _, _, err := parseCommandPositionFrom(commandSource{x: math.NaN()}, "~", "~", "~"); err == nil {
		t.Fatalf("expected non-finite source coordinate error")
	}
	if x, y, z, err := parseCommandPositionFrom(base, "30000000", "64", "-30000000"); err != nil || x != 30000000 || y != 64 || z != -30000000 {
		t.Fatalf("expected boundary coords to succeed, got (%v,%v,%v) err=%v", x, y, z, err)
	}
}

func TestSecurityR11TagsHardening(t *testing.T) {
	if isValidCommandTag("") || isValidCommandTag("!neg") || isValidCommandTag("a\x00b") || isValidCommandTag(strings.Repeat("t", maxCommandTagLen+1)) {
		t.Fatalf("expected invalid tags to be rejected")
	}
	if !isValidCommandTag("quest_stage_1") {
		t.Fatalf("expected valid tag to pass")
	}
	srv := &Server{}
	var id [16]byte
	many := make([]string, maxEntityTags+20)
	for i := range many {
		many[i] = fmt.Sprintf("t%d", i)
	}
	srv.setEntityTags(id, many)
	if got := srv.entityTagsOf(id); len(got) != maxEntityTags {
		t.Fatalf("expected tags capped to %d, got %d", maxEntityTags, len(got))
	}
	var nilSrv *Server
	if nilSrv.entityTagsOf(id) != nil {
		t.Fatalf("expected nil from nil server entityTagsOf")
	}
	nilSrv.setEntityTags(id, []string{"ok"})
	nilSrv.handleTagCommand(nil, commandSource{}, "")
}

func TestSecurityR11EnchantTickParseHardening(t *testing.T) {
	// Enchant nil guards.
	var nilSrv *Server
	nilSrv.handleEnchantCommand(nil, commandSource{}, "sharpness 1")

	// Tick accumulated overflow guard.
	srv := &Server{}
	player := &session{server: srv, name: "TickAdmin", writer: io.Discard}
	srv.handleTickCommand(player, "step 1000000")
	if got := srv.tickSteps.Load(); got != 1000000 {
		t.Fatalf("expected 1000000 queued steps, got %d", got)
	}
	srv.handleTickCommand(player, "step 1")
	if got := srv.tickSteps.Load(); got != 1000000 {
		t.Fatalf("expected accumulated tickSteps capped at 1000000, got %d", got)
	}
	nilSrv.handleTickCommand(nil, "query")

	// Command parse line & token caps.
	if _, err := splitCommandTokens(strings.Repeat("a", maxCommandLineLen+1)); err == nil {
		t.Fatalf("expected oversized command line error")
	}
	tooMany := strings.Repeat("a ", maxCommandTokens+1)
	if _, err := splitCommandTokens(tooMany); err == nil {
		t.Fatalf("expected too many tokens error")
	}
}

func TestSecurityR11PlaySoundHardening(t *testing.T) {
	if isNumericArgument("NaN") || isNumericArgument("+Inf") || !isNumericArgument("1.5") {
		t.Fatalf("isNumericArgument finite check failed")
	}
	for _, bad := range [][]string{
		{"NaN"},
		{"+Inf"},
		{"-1"},
		{"1001"},
		{"1", "NaN"},
		{"1", "0"},
		{"1", "2.1"},
		{"1", "1", "NaN"},
		{"1", "1", "1001"},
	} {
		if _, _, _, err := parsePlaySoundLevels(bad); err == nil {
			t.Fatalf("expected parsePlaySoundLevels(%v) to fail", bad)
		}
	}
	if _, _, _, _, ok := resolvePlaySoundForTarget(0, 64, 0, 10, 64, 0, float32(math.NaN()), 0); ok {
		t.Fatalf("expected NaN volume to return ok=false")
	}
	if _, _, _, _, ok := resolvePlaySoundForTarget(math.Inf(1), 64, 0, 10, 64, 0, 1, 0); ok {
		t.Fatalf("expected Inf coordinate to return ok=false")
	}
	var nilSrv *Server
	nilSrv.handlePlaySoundCommand(nil, commandSource{}, "minecraft:entity.experience_orb.pickup")
	_ = protocol.ValidIdentifier("minecraft:entity.experience_orb.pickup")
}
