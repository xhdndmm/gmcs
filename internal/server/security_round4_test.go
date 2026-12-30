//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestSecurityRound4SnapshotIDValidation(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../escape", "a/b", `a\b`} {
		if isSafeSnapshotID(bad) {
			t.Fatalf("expected isSafeSnapshotID(%q) == false", bad)
		}
	}
	for _, good := range []string{"snap-1", "2026_12_30_backup", "v1.2"} {
		if !isSafeSnapshotID(good) {
			t.Fatalf("expected isSafeSnapshotID(%q) == true", good)
		}
	}
}

func TestSecurityRound4TellrawDepthLimit(t *testing.T) {
	node := map[string]any{"text": "leaf"}
	for i := 0; i < 64; i++ {
		node = map[string]any{"text": "a", "extra": []any{node}}
	}
	s := &Server{}
	if _, err := s.resolveTellrawValue(node, nil, commandSource{}, nil); err == nil {
		t.Fatal("expected resolveTellrawValue to reject nesting depth > 16")
	}
}

func TestSecurityRound4RateLimiterEvictsHealthyBeforeExhausted(t *testing.T) {
	tbl := newIPBucketTable(1, 1)
	now := time.Now()
	tbl.mu.Lock()
	tbl.buckets["attacker"] = &ipTokenBucket{tokens: 0, lastTime: now}
	for i := 0; i < maxTrackedRateLimitIPs-1; i++ {
		tbl.buckets[fmt.Sprintf("healthy-%d", i)] = &ipTokenBucket{
			tokens:   1,
			lastTime: now.Add(-time.Duration(i+1) * time.Second),
		}
	}
	tbl.mu.Unlock()

	_ = tbl.allow("newcomer", now)
	tbl.mu.Lock()
	_, attackerStillTracked := tbl.buckets["attacker"]
	tbl.mu.Unlock()
	if !attackerStillTracked {
		t.Fatal("expected exhausted attacker bucket to survive eviction")
	}
}

func TestSecurityRound4ResourcePackAndServerLinksURLValidation(t *testing.T) {
	s := &Server{}
	if err := s.SetResourcePack(&ResourcePack{URL: "javascript:alert(1)"}); err == nil {
		t.Fatal("expected SetResourcePack to reject javascript: URL")
	}
	if err := s.SetResourcePack(&ResourcePack{URL: "https://example.com/pack.zip", Hash: "not-a-sha1"}); err == nil {
		t.Fatal("expected SetResourcePack to reject non-40-hex SHA-1 hash")
	}
	if err := s.SetResourcePack(&ResourcePack{
		URL:  "https://example.com/pack.zip",
		Hash: "0123456789abcdef0123456789abcdef01234567",
	}); err != nil {
		t.Fatalf("expected valid resource pack to succeed, got %v", err)
	}

	if _, err := serverLinkEntries([]config.ServerLink{{Label: "Bad", URL: "file:///etc/passwd"}}); err == nil {
		t.Fatal("expected serverLinkEntries to reject file:// URL")
	}
}

func TestSecurityRound4DialogInlineNBTStringTruncation(t *testing.T) {
	longTitle := strings.Repeat("A", 70000)
	raw := encodeDialogInlineNBT(dialogDefinition{
		ID:    "test:long",
		Type:  "minecraft:notice",
		Title: []byte(longTitle),
	})
	if len(raw) > 40000 {
		t.Fatalf("expected truncated inline NBT, got %d bytes", len(raw))
	}
}
