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
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestAuditR12CommandsResultGuardsAndOverflow(t *testing.T) {
	var nilSrv *Server
	s := &Server{}
	p := &session{name: "Tester"}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld})
	src := commandSource{dim: world.DimensionOverworld}

	if res := nilSrv.executeCommandWithResult(p, p, src, "/seed"); res.success {
		t.Fatal("nil server should fail")
	}
	if res := s.executeCommandWithResult(nil, p, src, "/seed"); res.success {
		t.Fatal("nil executor should fail")
	}
	if res := s.executeCommandWithResult(p, nil, src, "/seed"); res.success {
		t.Fatal("nil player should fail")
	}
	nilSrv.writeUnknownCommand(p, p, "foo")
	s.writeUnknownCommand(p, nil, "foo")
	if res := nilSrv.executeSeedCommandResult(p, []string{"seed"}); res.success {
		t.Fatal("nil server seed should fail")
	}
	if res := nilSrv.executeDataCommandResult(p, src, "get entity @s"); res.success {
		t.Fatal("nil server data should fail")
	}

	if got := commandDataResultValue("1e308d", "x", 10); got != math.MaxInt32 {
		t.Fatalf("expected MaxInt32 on +Inf overflow, got %d", got)
	}
	if got := commandDataResultValue("-1e308d", "x", 10); got != math.MinInt32 {
		t.Fatalf("expected MinInt32 on -Inf overflow, got %d", got)
	}
}

func TestAuditR12AdvancementGuardsAndValidation(t *testing.T) {
	var nilSrv *Server
	s := &Server{}
	p := &session{name: "AdvTester", writer: io.Discard}
	src := commandSource{dim: world.DimensionOverworld}

	nilSrv.handleAdvancementCommand(p, src, "grant @s minecraft:story/root")
	s.handleAdvancementCommand(nil, src, "grant @s minecraft:story/root")
	s.handleAdvancementCommand(p, src, "grant @s "+strings.Repeat("a", protocol.MaxIdentifierLength+1))
	s.handleAdvancementCommand(p, src, "grant @s bad\x07id")
	s.handleAdvancementCommand(p, src, "grant @s minecraft:story/root only bad\ncriterion")
}

func TestAuditR12GameModeGuardsAndBounds(t *testing.T) {
	var nilSrv *Server
	s := &Server{}
	p := &session{name: "ModeTester", writer: io.Discard}

	nilSrv.changeGameMode(p, p, config.GameModeCreative, true)
	s.changeGameMode(nil, p, config.GameModeCreative, true)
	s.changeGameMode(p, nil, config.GameModeCreative, true)
	s.changeGameMode(p, p, config.GameMode(99), true)
	s.changeGameMode(p, p, config.GameMode(4), true)
	if got := p.gameModeID(); got != 0 {
		t.Fatalf("out-of-range gamemode should not mutate state, got %d", got)
	}
	nilSrv.handleChangeGameModePacket(p, 1)
	s.handleChangeGameModePacket(nil, 1)
	s.handleChangeGameModePacket(p, -1)
}

func TestAuditR12StopSoundValidation(t *testing.T) {
	var nilSrv *Server
	s := &Server{}
	p := &session{name: "SoundTester", writer: io.Discard}
	src := commandSource{dim: world.DimensionOverworld}

	nilSrv.handleStopSoundCommand(p, src, "@s master minecraft:entity.pig.ambient")
	s.handleStopSoundCommand(nil, src, "@s master minecraft:entity.pig.ambient")
	s.handleStopSoundCommand(p, src, "@s master invalid\x00sound")
	s.handleStopSoundCommand(p, src, "@s master "+strings.Repeat("a", protocol.MaxIdentifierLength+1))
	s.handleStopSoundCommand(p, src, "@s master bad!sound")
}

func TestAuditR12DifficultyGuardsAndValidation(t *testing.T) {
	var nilSrv *Server
	s := &Server{}
	s.difficulty.Store(uint32(config.DifficultyEasy))
	p := &session{name: "DiffTester", writer: io.Discard}

	nilSrv.handleDifficultyCommand(p, "hard")
	s.handleDifficultyCommand(nil, "hard")
	s.handleDifficultyCommand(p, strings.Repeat("a", 40))
	s.handleDifficultyCommand(p, "hard\x1b")
	if got := config.Difficulty(s.difficultyID()); got != config.DifficultyEasy {
		t.Fatalf("invalid difficulty input should not change state, got %v", got)
	}
}

func TestAuditR12SpawnpointAndWorldSpawnBounds(t *testing.T) {
	var nilSrv *Server
	s := &Server{
		spawns: make(map[world.Dimension]spawnPoint),
	}
	p := &session{name: "SpawnTester", writer: io.Discard}
	p.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0, y: 64, z: 0})
	src := commandSource{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}

	nilSrv.executeSpawnpointCommand(p, p, src, []string{"0", "64", "0"})
	s.executeSpawnpointCommand(p, nil, src, []string{"0", "64", "0"})
	s.executeSpawnpointCommand(p, p, src, []string{"30000001", "64", "0"})
	s.executeSpawnpointCommand(p, p, src, []string{"0", "400", "0"})
	s.executeSpawnpointCommand(p, p, src, []string{"0", "-100", "0"})
	if _, ok := p.bedSpawnSnapshot(); ok {
		t.Fatal("out-of-bounds spawnpoint should be rejected")
	}

	s.executeSpawnpointCommand(p, p, src, []string{"30000000", "64", "-30000000"})
	sp, ok := p.bedSpawnSnapshot()
	if !ok || sp.X != 30000000.5 || sp.Y != 64 || sp.Z != -29999999.5 {
		t.Fatalf("expected valid boundary spawnpoint, got %+v (ok=%v)", sp, ok)
	}

	nilSrv.executeSetWorldSpawnCommand(p, src, []string{"0", "64", "0"})
	s.executeSetWorldSpawnCommand(nil, src, []string{"0", "64", "0"})
	s.executeSetWorldSpawnCommand(p, src, []string{"30000001", "64", "0"})
	s.executeSetWorldSpawnCommand(p, src, []string{"0", "400", "0"})
	if _, exists := s.spawns[world.DimensionOverworld]; exists {
		t.Fatal("out-of-bounds world spawn should be rejected")
	}
	s.executeSetWorldSpawnCommand(p, src, []string{"30000000", "64", "-30000000"})
	ws, exists := s.spawns[world.DimensionOverworld]
	if !exists || ws.x != 30000000.5 || ws.y != 64 || ws.z != -29999999.5 {
		t.Fatalf("expected valid boundary world spawn, got %+v (exists=%v)", ws, exists)
	}
}

func TestAuditR12ScoreboardSyncSafety(t *testing.T) {
	var nilSrv *Server
	p := &session{name: "BoardTester"}
	nilSrv.broadcastScoreboard(nil)
	nilSrv.syncScoreboard(p)

	s := &Server{
		teams: map[string]*scoreboardTeam{"broken": nil},
	}
	s.syncScoreboard(p)
	s.syncScoreboard(nil)

	comp := scoreboardDisplayComponent(strings.Repeat("x", maxScoreboardDisplayLen+100))
	if len(comp) == 0 || len(comp) > maxScoreboardDisplayLen+16 {
		t.Fatalf("expected capped NBT display component, got len=%d", len(comp))
	}
	if key := scoreboardDisplaySlotKey(protocol.ScoreboardSlotTeamBlack); key != "sidebar.team.black" {
		t.Fatalf("unexpected slot key %q", key)
	}
	if key := scoreboardDisplaySlotKey(999); key != "999" {
		t.Fatalf("unexpected fallback slot key %q", key)
	}
}

func TestAuditR12ServerLinksValidation(t *testing.T) {
	tooMany := make([]config.ServerLink, maxServerLinks+1)
	for i := range tooMany {
		tooMany[i] = config.ServerLink{Label: "L", URL: "https://example.com"}
	}
	if _, err := serverLinkEntries(tooMany); err == nil {
		t.Fatal("expected error for too many server links")
	}

	invalid := [][]config.ServerLink{
		{{Label: strings.Repeat("a", maxServerLinkLabelLen+1), URL: "https://example.com"}},
		{{Label: "bad\x00label", URL: "https://example.com"}},
		{{Label: "js", URL: "javascript:alert(1)"}},
		{{Label: "file", URL: "file:///etc/passwd"}},
		{{Label: "ctl", URL: "https://example.com/\n"}},
		{{Label: "long", URL: "https://example.com/" + strings.Repeat("a", maxServerLinkURLLen)}},
	}
	for _, links := range invalid {
		if _, err := serverLinkEntries(links); err == nil {
			t.Fatalf("expected error for invalid link %+v", links)
		}
	}

	var nilSrv *Server
	if nilSrv.serverLinksPacket() != nil {
		t.Fatal("expected nil packet for nil server")
	}
	nilSrv.sendServerLinks(&session{name: "LinkTester"})
	(&Server{}).sendServerLinks(nil)
}

func TestAuditR12CodeOfConductSafety(t *testing.T) {
	var nilSrv *Server
	if _, ok, err := nilSrv.codeOfConductForLocale("en_us"); err != nil || ok {
		t.Fatalf("expected empty result for nil server, got ok=%v err=%v", ok, err)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "codeofconduct")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Symlink should be skipped (not regular file).
	if err := os.Symlink(outside, filepath.Join(dir, "en_us.txt")); err != nil {
		t.Fatal(err)
	}
	store, err := loadCodeOfConductDir(root)
	if err != nil {
		t.Fatalf("expected symlink to be skipped cleanly, got %v", err)
	}
	if _, ok := store.Select("en_us"); ok {
		t.Fatal("symlinked code of conduct file should not be loaded")
	}

	// NUL byte should be rejected.
	if err := os.WriteFile(filepath.Join(dir, "fr_fr.txt"), []byte("bad\x00text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCodeOfConductDir(root); err == nil {
		t.Fatal("expected NUL byte in code of conduct file to fail")
	}
	_ = os.Remove(filepath.Join(dir, "fr_fr.txt"))

	// File count cap should be enforced.
	for i := 0; i <= maxCodeOfConductFiles; i++ {
		name := fmt.Sprintf("loc_%03d.txt", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loadCodeOfConductDir(root); err == nil {
		t.Fatal("expected error when code of conduct file count exceeds cap")
	}
}

func TestAuditR12IdleNilGuards(t *testing.T) {
	var nilSrv *Server
	nilSrv.resetIdleRelease()
	nilSrv.advanceIdleRelease(time.Now())
	if nilSrv.hasJoinedIdlePlayers() {
		t.Fatal("nil server should report no joined players")
	}
	nilSrv.releaseIdleRuntimeCaches()
	if err := nilSrv.releaseIdleEntities(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	nilSrv.releaseIdleWorldDimensions(true)

	s := &Server{
		players: map[[16]byte]*session{{1}: nil},
	}
	if s.hasJoinedIdlePlayers() {
		t.Fatal("nil session should not count as joined player")
	}
}
