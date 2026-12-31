//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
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

// V-02: tellraw encoder depth-reset via hover_event / separator / extra and byte budget.
func TestSecurityTellrawHoverDepthAndSizeBudget(t *testing.T) {
	// Build a deeply nested hover_event.show_text chain > maxTellrawDepth.
	var node any = map[string]any{"text": "leaf"}
	for i := 0; i < maxTellrawDepth+2; i++ {
		node = map[string]any{
			"text": "x",
			"hover_event": map[string]any{
				"action": "show_text",
				"value":  node,
			},
		}
	}
	if _, err := appendTellrawValue(nil, node, true); err == nil {
		t.Fatal("expected appendTellrawValue to reject deeply nested hover_event")
	}

	// Build a deeply nested hover_event inside resolveTellrawValue.
	srv, _, _ := newBossBarCommandTest(t)
	if _, err := srv.resolveTellrawValue(node, nil, commandSource{}, nil); err == nil {
		t.Fatal("expected resolveTellrawValue to reject deeply nested hover_event")
	}

	// Exceed maxTellrawEncodedBytes using multiple NBT strings (single TAG_String is capped at uint16).
	chunk := strings.Repeat("a", 60000)
	extras := make([]any, 0, 6)
	for i := 0; i < 6; i++ {
		extras = append(extras, map[string]any{"text": chunk})
	}
	huge := map[string]any{"text": "", "extra": extras}
	if _, err := appendTellrawValue(nil, huge, true); err == nil {
		t.Fatal("expected appendTellrawValue to reject payload exceeding maxTellrawEncodedBytes")
	}
}

func newAuditTestSession(srv *Server, name string, id byte) (*session, *lockedBytesBuffer) {
	buf := &lockedBytesBuffer{}
	uuid := [16]byte{0xA0, id}
	p := &session{server: srv, writer: buf, name: name, uuid: uuid}
	p.joined.Store(true)
	p.pose.Store(&playerPose{dim: world.DimensionOverworld})
	return p, buf
}

// V-04 & V-39: OP level ceiling in /op, /deop, and /kick.
func TestSecurityOpAndKickCeiling(t *testing.T) {
	srv, admin, _ := newBossBarCommandTest(t)
	// Add a level-3 op and a level-4 op.
	srv.handleCommand(admin, "/op Level3Op 3")
	srv.handleCommand(admin, "/op Level4Op 4")
	if got := srv.opLevel("Level3Op"); got != 3 {
		t.Fatalf("Level3Op level = %d, want 3", got)
	}
	if got := srv.opLevel("Level4Op"); got != 4 {
		t.Fatalf("Level4Op level = %d, want 4", got)
	}

	mod, modBuf := newAuditTestSession(srv, "Level3Op", 2)
	// Level-3 op cannot grant level 4.
	srv.handleCommand(mod, "/op EscalateTarget 4")
	if got := srv.opLevel("EscalateTarget"); got != 0 {
		t.Fatalf("level-3 op escalated EscalateTarget to %d, want 0", got)
	}
	// Level-3 op omitting level gets capped to 3 (not 4).
	srv.handleCommand(mod, "/op DefaultTarget")
	if got := srv.opLevel("DefaultTarget"); got != 3 {
		t.Fatalf("level-3 op default /op granted level %d, want 3", got)
	}
	// Level-3 op cannot deop level-4 op.
	srv.handleCommand(mod, "/deop Level4Op")
	if got := srv.opLevel("Level4Op"); got != 4 {
		t.Fatalf("level-3 op deopped level-4 op, got level %d", got)
	}
	// Level-3 op cannot kick level-4 op.
	highTarget, highBuf := newAuditTestSession(srv, "Level4Op", 3)
	srv.mu.Lock()
	srv.players[highTarget.uuid] = highTarget
	srv.mu.Unlock()
	modBuf.Reset()
	highBuf.Reset()
	srv.handleCommand(mod, "/kick Level4Op nope")
	if highBuf.String() != "" {
		t.Fatalf("level-3 op sent kick packet to level-4 op: %q", highBuf.String())
	}
	if !strings.Contains(modBuf.String(), "权限不足") {
		t.Fatalf("expected permission denied message for mod, got %q", modBuf.String())
	}
	// Console /op foo without explicit level still grants level 4.
	if out, stop := srv.ExecuteConsoleCommand("op ConsoleFoo"); stop || out == "" {
		t.Fatalf("console op failed: out=%q stop=%v", out, stop)
	}
	if got := srv.opLevel("ConsoleFoo"); got != 4 {
		t.Fatalf("console default /op granted level %d, want 4", got)
	}
}

// V-07: encodeQueryFullStat stays within queryMaxResponseBytes and preserves trailing NUL.
func TestSecurityQueryFullStatSizeCap(t *testing.T) {
	srv, _, _ := newBossBarCommandTest(t)
	srv.mu.Lock()
	for i := 0; i < 200; i++ {
		uuid := [16]byte{0xB0, byte(i >> 8), byte(i)}
		p := &session{server: srv, name: fmt.Sprintf("LongPlayerName_%03d", i), uuid: uuid}
		p.joined.Store(true)
		srv.players[uuid] = p
	}
	srv.mu.Unlock()
	resp := srv.encodeQueryFullStat([]byte{1, 2, 3, 4})
	if len(resp) > queryMaxResponseBytes {
		t.Fatalf("encodeQueryFullStat len=%d exceeds cap %d", len(resp), queryMaxResponseBytes)
	}
	if len(resp) < 2 || resp[len(resp)-1] != 0 {
		t.Fatalf("encodeQueryFullStat missing trailing NUL byte")
	}
}

// V-13: readStatusPacketLimited rejects oversized pre-auth packets.
func TestSecurityStatusPacketLimited(t *testing.T) {
	oversized := protocol.AppendVarInt(nil, maxStatusRequestPacketBytes+1)
	if _, err := readStatusPacketLimited(bytes.NewReader(oversized), maxStatusRequestPacketBytes); err == nil {
		t.Fatal("expected readStatusPacketLimited to reject oversized packet")
	}
	valid := protocol.AppendVarInt(nil, 1)
	valid = append(valid, 0x00)
	pkt, err := readStatusPacketLimited(bytes.NewReader(valid), maxStatusRequestPacketBytes)
	if err != nil || len(pkt) != 1 || pkt[0] != 0x00 {
		t.Fatalf("unexpected result for valid packet: pkt=%v err=%v", pkt, err)
	}
}

// V-14: readRCONPacket validates trailing two NUL bytes.
func TestSecurityRCONPacketTerminator(t *testing.T) {
	var buf bytes.Buffer
	bodyLen := int32(4 + 4 + 3 + 2)
	_ = binary.Write(&buf, binary.LittleEndian, bodyLen)
	_ = binary.Write(&buf, binary.LittleEndian, int32(1))
	_ = binary.Write(&buf, binary.LittleEndian, rconTypeExecCommand)
	buf.WriteString("say")
	buf.Write([]byte{0x00, 0x01}) // invalid second terminator byte
	if _, err := readRCONPacket(&buf); err == nil {
		t.Fatal("expected readRCONPacket to reject non-NUL terminator")
	}
}

// V-15: loadDatapackDialogs skips symlinks.
func TestSecurityDialogSymlinkRejected(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.json")
	_ = os.WriteFile(secret, []byte(`{"type":"minecraft:notice","title":"secret"}`), 0o644)
	dialogDir := filepath.Join(dir, "datapacks", "p1", "data", "test", "dialog")
	if err := os.MkdirAll(dialogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dialogDir, "evil.json")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	defs, _ := loadDatapackDialogs(dir)
	if _, ok := defs["test:evil"]; ok {
		t.Fatal("expected symlinked dialog file to be rejected")
	}
}

// V-20 & V-25 (recipe half): deep ingredient recursion and oversized result count capped.
func TestSecurityRecipeLimits(t *testing.T) {
	// Nested ingredient beyond maxRecipeIngredientDepth.
	raw := []byte(`"minecraft:stone"`)
	for i := 0; i < maxRecipeIngredientDepth+3; i++ {
		raw = []byte("[" + string(raw) + "]")
	}
	if ids := parseRecipeIngredient(raw); len(ids) != 0 {
		t.Fatalf("expected overly nested ingredient to return empty slice, got %v", ids)
	}

	// Result count capped at 64.
	resRaw := json.RawMessage(`{"id":"minecraft:diamond","count":9999}`)
	_, count, ok := parseRecipeResult(resRaw)
	if !ok {
		t.Fatal("expected parseRecipeResult to succeed")
	}
	if count != 64 {
		t.Fatalf("parseRecipeResult count=%d, want capped 64", count)
	}
}

// V-26 (commands half): execute if biome / if data block do not load unloaded chunks.
func TestSecurityExecuteUnloadedChunkGuard(t *testing.T) {
	srv, player, _ := newBossBarCommandTest(t)
	w := srv.worldFor(0)
	if w.ChunkLoaded(500, 500) {
		t.Fatal("precondition: chunk (500,500) should not be loaded")
	}
	src := commandSourceForSession(player)
	matched, ok, err := srv.executeCondition(player, src, []string{"if", "biome", "8000", "64", "8000", "minecraft:plains"}, false)
	if err != nil || !ok || matched {
		t.Fatalf("if biome on unloaded chunk: matched=%v ok=%v err=%v", matched, ok, err)
	}
	if w.ChunkLoaded(500, 500) {
		t.Fatal("if biome loaded unloaded chunk (500,500)")
	}
	matched, ok, err = srv.executeCondition(player, src, []string{"if", "data", "block", "8000", "64", "8000", "Items"}, false)
	if err != nil || !ok || matched {
		t.Fatalf("if data block on unloaded chunk: matched=%v ok=%v err=%v", matched, ok, err)
	}
	if w.ChunkLoaded(500, 500) {
		t.Fatal("if data block loaded unloaded chunk (500,500)")
	}
}

// V-35 & V-36: WebAdmin config upper bounds and HTTP security headers.
func TestSecurityWebAdminBoundsAndHeaders(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WebAdminSecret = "super-secret-token"
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.closeWorlds()
	handler := srv.webAdminHandler()

	// Security headers on root HTML response.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options header")
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing Content-Security-Policy header")
	}

	// Upper-bound rejections on /api/config.
	cases := []string{
		fmt.Sprintf(`{"motd":"ok","max_players":%d,"idle_hibernate_seconds":10}`, msmpMaxPlayersLimit+1),
		fmt.Sprintf(`{"motd":"%s","max_players":10,"idle_hibernate_seconds":10}`, strings.Repeat("x", msmpMaxMOTDBytes+1)),
		fmt.Sprintf(`{"motd":"ok","max_players":10,"idle_hibernate_seconds":%d}`, webAdminMaxIdleHibernateSeconds+1),
	}
	for i, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer super-secret-token")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("case %d: got status %d, want 400 (body=%s)", i, rec.Code, rec.Body.String())
		}
	}
}

// V-37: MSMP WebSocket rejects cross-origin browser requests while allowing empty/same-origin.
func TestSecurityMSMPOriginCheck(t *testing.T) {
	reqEmpty := httptest.NewRequest(http.MethodGet, "/", nil)
	reqEmpty.Host = "127.0.0.1:25585"
	if !isAllowedMSMPOrigin(reqEmpty) {
		t.Fatal("expected empty Origin to be allowed")
	}
	reqSame := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSame.Host = "127.0.0.1:25585"
	reqSame.Header.Set("Origin", "http://127.0.0.1:25585")
	if !isAllowedMSMPOrigin(reqSame) {
		t.Fatal("expected same-origin to be allowed")
	}
	reqCross := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCross.Host = "127.0.0.1:25585"
	reqCross.Header.Set("Origin", "https://evil.example")
	if isAllowedMSMPOrigin(reqCross) {
		t.Fatal("expected cross-origin to be rejected")
	}
}

// V-38: MSMP use_allowlist/set and gamerules/update persist to disk.
func TestSecurityMSMPPersistence(t *testing.T) {
	srv, _, _ := newBossBarCommandTest(t)
	resp1 := srv.dispatchMSMPPayload([]byte(`{"jsonrpc":"2.0","id":1,"method":"minecraft:serversettings/use_allowlist/set","params":{"use":true}}`))
	if strings.Contains(string(resp1), `"error"`) {
		t.Fatalf("use_allowlist/set failed: %s", resp1)
	}
	if _, err := os.Stat(srv.whitelistPath()); err != nil {
		t.Fatalf("expected whitelist file to be persisted: %v", err)
	}
	resp2 := srv.dispatchMSMPPayload([]byte(`{"jsonrpc":"2.0","id":2,"method":"minecraft:gamerules/update","params":{"key":"keep_inventory","value":true}}`))
	if strings.Contains(string(resp2), `"error"`) {
		t.Fatalf("gamerules/update failed: %s", resp2)
	}
	if _, err := os.Stat(filepath.Join(srv.config.WorldDir, levelFileName)); err != nil {
		t.Fatalf("expected level state file to be persisted: %v", err)
	}
}
