//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func TestR18RateLimitIPv4MappedIPv6AndCanonicalization(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	table := newIPBucketTable(2, 0.1)

	variants := []string{
		"192.0.2.10",
		"::ffff:192.0.2.10",
		"::FFFF:192.0.2.10",
		"0:0:0:0:0:ffff:c000:020a",
		"[::ffff:192.0.2.10]:25565",
	}
	for _, v := range variants {
		if got := remoteIPKey(v); got != "192.0.2.10" {
			t.Fatalf("remoteIPKey(%q) = %q, want 192.0.2.10", v, got)
		}
	}
	if !table.allow(variants[0], now) {
		t.Fatal("first token should be allowed")
	}
	if !table.allow(variants[1], now) {
		t.Fatal("second token via mapped IPv6 should be allowed")
	}
	for _, v := range variants {
		if table.allow(v, now) {
			t.Fatalf("expected rate limit hit for IP variant %q", v)
		}
		if !table.isDepleted(v, now) {
			t.Fatalf("expected isDepleted=true for IP variant %q", v)
		}
	}
	if table.trackedCount() != 1 {
		t.Fatalf("expected 1 tracked bucket across mapped IP variants, got %d", table.trackedCount())
	}

	// Expanded/uppercase IPv6 should collapse to the same bucket.
	if got := remoteIPKey("[2001:0DB8:0:0:0:0:0:1]:25565"); got != "2001:db8::1" {
		t.Fatalf("unexpected canonical IPv6 key: %q", got)
	}
	table.configure(1, 0.1)
	if !table.allow("2001:0db8::1", now) {
		t.Fatal("first IPv6 token should be allowed")
	}
	if table.allow("2001:DB8:0:0:0:0:0:1", now) {
		t.Fatal("non-canonical IPv6 form should share the same depleted bucket")
	}

	// Non-finite burst/perSec must not mark bucket depleted in isDepleted.
	table.mu.Lock()
	table.burst = math.NaN()
	table.mu.Unlock()
	if table.isDepleted("192.0.2.10", now) {
		t.Fatal("isDepleted should return false for non-finite burst")
	}
}

func TestR18QueryHostKeyAndNULSanitization(t *testing.T) {
	addr := &net.UDPAddr{IP: net.ParseIP("::ffff:198.51.100.7"), Port: 44444}
	if got := queryHostKey(addr); got != "198.51.100.7" {
		t.Fatalf("queryHostKey(%v) = %q, want 198.51.100.7", addr, got)
	}

	var buf bytes.Buffer
	writeQueryCString(&buf, "hello\x00world\x00!")
	want := "helloworld!\x00"
	if buf.String() != want {
		t.Fatalf("writeQueryCString produced %q, want %q", buf.String(), want)
	}
}

func TestR18QueryNilGuards(t *testing.T) {
	var nilSrv *Server
	cs := newQueryChallengeStore()
	if got := nilSrv.handleQueryDatagram(cs, "127.0.0.1", []byte{0xFE, 0xFD, 0x09, 1, 2, 3, 4}, time.Now()); got != nil {
		t.Fatalf("expected nil reply for nil server, got %v", got)
	}
	srv := &Server{}
	if got := srv.handleQueryDatagram(nil, "127.0.0.1", []byte{0xFE, 0xFD, 0x09, 1, 2, 3, 4}, time.Now()); got != nil {
		t.Fatalf("expected nil reply for nil challenges, got %v", got)
	}
}

func TestR18NodeMatchesCaseInsensitive(t *testing.T) {
	if !nodeMatches("GMCS.COMMAND.GAMEMODE", "gmcs.command.gamemode") {
		t.Fatal("expected exact node match to be case-insensitive")
	}
	if !nodeMatches("GMCS.COMMAND.*", "gmcs.command.give") {
		t.Fatal("expected wildcard node match to be case-insensitive")
	}
	if nodeMatches("gmcs.command.give", "gmcs.command.stop") {
		t.Fatal("unexpected match for unrelated permission node")
	}
}

func TestR18CanUseCommandNilGuards(t *testing.T) {
	var nilSrv *Server
	if nilSrv.canUseCommand(nil, commandSpec{Name: "help"}) {
		t.Fatal("expected false for nil server")
	}
	srv := &Server{}
	if srv.canUseCommand(nil, commandSpec{Name: "help"}) {
		t.Fatal("expected false for nil player")
	}
}

func TestR18BanIPMatchesMappedKey(t *testing.T) {
	candidate := net.ParseIP("192.0.2.55")
	if !ipMatchesBanKey(candidate, "::ffff:192.0.2.55") {
		t.Fatal("expected IPv4 candidate to match IPv4-mapped IPv6 ban key")
	}
	mapped := net.ParseIP("::ffff:192.0.2.55")
	if !ipMatchesBanKey(mapped, "192.0.2.55") {
		t.Fatal("expected IPv4-mapped IPv6 candidate to match IPv4 ban key")
	}
	if ipMatchesBanKey(candidate, "192.0.2.56") {
		t.Fatal("unexpected match for different IP")
	}
}

func TestR18BanListRejectsSymlinkAndTooManyEntries(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{"players":["alice"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, bannedPlayersFileName)
	if err := os.Symlink(target, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	srv := &Server{config: config.Config{WorldDir: dir}}
	if err := srv.loadBanList(); err == nil {
		t.Fatal("expected loadBanList to reject symlinked banned-players.json")
	}

	// Verify entry count cap and control-character reason sanitization.
	dir2 := t.TempDir()
	srv2 := &Server{config: config.Config{WorldDir: dir2}}
	tooMany := make([]string, maxBannedPlayersEntries+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("p%d", i)
	}
	raw, err := json.Marshal(map[string]any{"players": tooMany})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, bannedPlayersFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := srv2.loadBanList(); err == nil {
		t.Fatal("expected loadBanList to reject excessive entry count")
	}

	validRaw := `{"players":[{"name":"Bob","reason":"bad\u0007\nreason"}]}`
	if err := os.WriteFile(filepath.Join(dir2, bannedPlayersFileName), []byte(validRaw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := srv2.loadBanList(); err != nil {
		t.Fatalf("unexpected error loading valid ban list: %v", err)
	}
	reason := srv2.banReason("bob")
	if strings.ContainsAny(reason, "\x07\n") {
		t.Fatalf("expected control characters stripped from ban reason, got %q", reason)
	}
}

func TestR18StatusFaviconRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "other.png")
	if err := os.WriteFile(target, []byte("not-a-real-png"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, serverIconFileName)
	if err := os.Symlink(target, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if got := loadServerFavicon(dir); got != "" {
		t.Fatalf("expected symlinked server-icon.png to be rejected, got %q", got)
	}
}

func TestR18NBTQueryNilServer(t *testing.T) {
	var nilSrv *Server
	if nilSrv.queryBlockNBTAt(world.DimensionOverworld, 0, 64, 0) != nil {
		t.Fatal("expected nil for nil server in queryBlockNBTAt")
	}
	if nilSrv.queryEntityNBTByID(world.DimensionOverworld, 1) != nil {
		t.Fatal("expected nil for nil server in queryEntityNBTByID")
	}
}

func TestR18TransferCommitBoundsSafety(t *testing.T) {
	srv := &Server{}
	target := &transferTarget{
		items:   []item.Stack{item.Empty()},
		touched: []int{-1, 99},
	}

	hCommit := &hopperTransferCommit{server: srv, state: &hopperState{}}
	hCommit.apply(target)

	fCommit := &furnaceTransferCommit{server: srv, state: &furnaceState{}}
	fCommit.apply(target)

	bCommit := &brewingTransferCommit{server: srv, state: &brewingState{}}
	bCommit.apply(target)
}
