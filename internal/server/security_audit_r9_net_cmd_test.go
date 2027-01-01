//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"math"
	"net"
	"strings"
	"testing"
	"time"
)

type r9NilAddrConn struct {
	net.Conn
}

func (r9NilAddrConn) RemoteAddr() net.Addr { return nil }

func TestSecurityR9ChatKeySignatureGuards(t *testing.T) {
	if err := verifyMojangPlayerKeySignature(&rsa.PublicKey{}, [16]byte{}, 1, []byte("k"), []byte("sig")); err == nil {
		t.Fatal("expected error for RSA key with nil modulus")
	}

	weakKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate weak key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&weakKey.PublicKey)
	if err != nil {
		t.Fatalf("marshal weak key: %v", err)
	}
	body, err := json.Marshal(map[string]any{
		"playerCertificateKeys": []map[string]string{
			{"publicKey": base64.StdEncoding.EncodeToString(der)},
		},
	})
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	if _, err := parseMojangPlayerCertificateKeys(body); err == nil {
		t.Fatal("expected 1024-bit RSA playerCertificateKey to be rejected")
	}

	if _, err := fetchMojangPlayerCertificateKeys(nil, "file:///etc/passwd"); err == nil {
		t.Fatal("expected non-http(s) URL scheme to be rejected")
	}
}

func TestSecurityR9RCONWritePayloadCap(t *testing.T) {
	var buf bytes.Buffer
	oversized := rconPacket{
		ID:      1,
		Type:    rconTypeResponse,
		Payload: strings.Repeat("a", rconMaxResponsePayload+1),
	}
	if err := writeRCONPacket(&buf, oversized); err == nil {
		t.Fatal("expected writeRCONPacket to reject oversized payload")
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no bytes written for oversized payload, got %d", buf.Len())
	}
}

func TestSecurityR9QueryResponseTruncation(t *testing.T) {
	s := &Server{}
	s.config.MOTD = strings.Repeat("M", 4000)
	s.config.VersionName = strings.Repeat("V", 500)
	s.config.WorldDir = strings.Repeat("W", 500)
	s.config.ListenAddress = "127.0.0.1:25565"

	basic := s.encodeQueryBasicStat([]byte{1, 2, 3, 4})
	if len(basic) > queryMaxResponseBytes {
		t.Fatalf("basic stat exceeded max response bytes: %d > %d", len(basic), queryMaxResponseBytes)
	}
	full := s.encodeQueryFullStat([]byte{1, 2, 3, 4})
	if len(full) > queryMaxResponseBytes {
		t.Fatalf("full stat exceeded max response bytes: %d > %d", len(full), queryMaxResponseBytes)
	}
	if got := truncateQueryString("abcde", 3); got != "abc" {
		t.Fatalf("truncateQueryString = %q, want %q", got, "abc")
	}
	if got := truncateQueryString("你好世界", 4); got != "你" {
		t.Fatalf("truncateQueryString UTF-8 boundary = %q, want %q", got, "你")
	}
}

func TestSecurityR9RateLimitNonFiniteGuards(t *testing.T) {
	now := time.Now()
	tbl := newIPBucketTable(math.NaN(), 1.0)
	if tbl.burst != 0 || tbl.perSec != 0 {
		t.Fatalf("expected NaN burst to normalize to 0/0, got %v/%v", tbl.burst, tbl.perSec)
	}

	tbl2 := newIPBucketTable(1.0, 0.001)
	tbl2.configure(math.Inf(1), 1.0)
	if tbl2.burst != 1.0 {
		t.Fatalf("expected configure(+Inf) to be ignored, got burst=%v", tbl2.burst)
	}
	tbl2.configure(math.NaN(), 1.0)
	if tbl2.burst != 1.0 {
		t.Fatalf("expected configure(NaN) to be ignored, got burst=%v", tbl2.burst)
	}
	if !tbl2.allow("198.51.100.1", now) {
		t.Fatal("expected first request to be allowed")
	}
	if tbl2.allow("198.51.100.1", now) {
		t.Fatal("expected second immediate request to be rate limited")
	}
}

func TestSecurityR9NetworkNilGuards(t *testing.T) {
	if got := remoteIP(nil); got != "" {
		t.Fatalf("remoteIP(nil) = %q, want empty", got)
	}
	if got := remoteIP(r9NilAddrConn{}); got != "" {
		t.Fatalf("remoteIP(nil addr) = %q, want empty", got)
	}
	s := &Server{}
	// Should not panic on nil sender.
	s.broadcastChatMessage(nil, playerChatMessage{content: "hello"})
}

func TestSecurityR9ResourcePackURLAndPromptGuards(t *testing.T) {
	s := &Server{}
	if err := s.SetResourcePack(&ResourcePack{URL: "https://user:pass@example.com/pack.zip"}); err == nil {
		t.Fatal("expected resource pack URL with embedded credentials to be rejected")
	}
	if err := s.SetResourcePack(&ResourcePack{URL: "https://example.com/pack.zip", Prompt: "ok\x00bad"}); err == nil {
		t.Fatal("expected resource pack prompt with control character to be rejected")
	}
}

func TestSecurityR9SpreadPlayersCoordAndFiniteGuards(t *testing.T) {
	if _, err := parseSpreadCoordinate(0, "1e30"); err == nil {
		t.Fatal("expected coordinate beyond world border to be rejected")
	}
	if _, err := parseSpreadCoordinate(0, "-30000001"); err == nil {
		t.Fatal("expected negative coordinate beyond world border to be rejected")
	}
	if v, err := parseSpreadCoordinate(0, "100"); err != nil || v != 100 {
		t.Fatalf("parseSpreadCoordinate(100) = (%v, %v), want (100, nil)", v, err)
	}
	s := &Server{}
	if _, ok := s.findSpreadPlacement(0, math.NaN(), 0, 10, 0, nil, nil); ok {
		t.Fatal("expected findSpreadPlacement to reject NaN center")
	}
	if _, ok := s.findSpreadPlacement(0, spreadplayersMaxCoord+1, 0, 10, 0, nil, nil); ok {
		t.Fatal("expected findSpreadPlacement to reject out-of-border center")
	}
}

func TestSecurityR9ParticleFloat32OverflowGuard(t *testing.T) {
	if _, err := parseParticleFloat("1e40"); err == nil {
		t.Fatal("expected float64 value overflowing float32 to be rejected")
	}
	if _, err := parseParticleFloat("-1e40"); err == nil {
		t.Fatal("expected negative float64 value overflowing float32 to be rejected")
	}
	if v, err := parseParticleFloat("1.5"); err != nil || v != 1.5 {
		t.Fatalf("parseParticleFloat(1.5) = (%v, %v), want (1.5, nil)", v, err)
	}
}
