//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func BenchmarkOptR810_RateLimitAllow(b *testing.B) {
	rl := newStagedRateLimiter()
	rl.handshake.configure(1e9, 1e9)
	now := time.Now()
	ips := []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.4"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !rl.AllowHandshake(ips[i&3], now.Add(time.Duration(i)*time.Millisecond)) {
			b.Fatal("unexpected rate limit")
		}
	}
}

func BenchmarkOptR810_RateLimitRemoteIPKey(b *testing.B) {
	addrs := []string{
		"192.0.2.10:25565",
		"[2001:db8::1]:25565",
		" 198.51.100.7:12345 ",
		"192.0.2.99",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if remoteIPKey(addrs[i&3]) == "" {
			b.Fatal("empty key")
		}
	}
}

func BenchmarkOptR810_PrometheusRender(b *testing.B) {
	srv := &Server{
		players: make(map[[16]byte]*session),
	}
	srv.metrics.ticks.Store(10000)
	srv.metrics.tickNanos.Store(250_000_000_000)
	srv.metrics.maxTickNanos.Store(45_000_000)
	srv.rateLimiter = newStagedRateLimiter()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := srv.RenderPrometheusMetrics()
		if len(out) == 0 {
			b.Fatal("empty metrics")
		}
	}
}

func BenchmarkOptR810_BossBarSync(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4}
	srv := &Server{
		mobs: map[int32]*mob{
			7: {ID: 7, UUID: uuid, Kind: mobWither, Dim: world.DimensionOverworld, Health: 300},
		},
	}
	player := &session{writer: io.Discard, server: srv}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld})
	players := []*session{player}
	srv.syncBossBars(players) // seed initial add
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.syncBossBars(players)
	}
}

func BenchmarkOptR810_WorldBorderTickDamage(b *testing.B) {
	srv := &Server{
		borderCenterX:      0,
		borderCenterZ:      0,
		borderHalfSize:     1000,
		borderDamageAmount: 0.2,
		borderDamageBuffer: 5,
	}
	player := &session{server: srv}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.worldAge.Store(int64(i))
		player.tickWorldBorderDamage(srv, 10, 10)
	}
}

func BenchmarkOptR810_IdleAdvanceNoop(b *testing.B) {
	now := time.Now()
	srv := &Server{
		idleSince:       now,
		idleStage:       0,
		idleStage1Delay: 30 * time.Second,
		idleStage2Delay: 2 * time.Minute,
		idleStage3Delay: 5 * time.Minute,
		idleStage4Delay: 15 * time.Minute,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.advanceIdleRelease(now.Add(5 * time.Second))
	}
}

func BenchmarkOptR810_SnapshotList(b *testing.B) {
	dir := b.TempDir()
	root := filepath.Join(dir, "snapshots")
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 8; i++ {
		ts := base.Add(time.Duration(i) * time.Minute)
		id := ts.Format("20060102T150405.000000000Z")
		snapDir := filepath.Join(root, id)
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			b.Fatal(err)
		}
		raw, err := json.Marshal(WorldSnapshotInfo{ID: id, CreatedAt: ts, Files: 10})
		if err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(snapDir, snapshotManifestName), raw, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	srv := &Server{
		config: config.Config{
			WorldDir:    filepath.Join(dir, "world"),
			SnapshotDir: "snapshots",
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snaps, err := srv.ListWorldSnapshots()
		if err != nil || len(snaps) != 8 {
			b.Fatalf("ListWorldSnapshots: %d, %v", len(snaps), err)
		}
	}
}

func BenchmarkOptR810_WindowValidate(b *testing.B) {
	srv := &Server{}
	player := &session{server: srv}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		player.validateOpenWindow()
	}
}

func BenchmarkOptR810_QueryHandshakeAndVerify(b *testing.B) {
	store := newQueryChallengeStore()
	now := time.Now()
	host := "192.0.2.1"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tok := store.issue(host, now)
		if !store.verify(host, tok, now) {
			b.Fatal("verify failed")
		}
	}
}

func BenchmarkOptR810_QueryBasicStat(b *testing.B) {
	srv := &Server{
		config: config.Config{
			ListenAddress: "127.0.0.1:25565",
			WorldDir:      "/tmp/world",
			MOTD:          "Bench Server",
			VersionName:   "1.21.11",
			MaxPlayers:    20,
		},
		players: make(map[[16]byte]*session),
	}
	sid := []byte{1, 2, 3, 4}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := srv.encodeQueryBasicStat(sid)
		if len(out) == 0 {
			b.Fatal("empty stat")
		}
	}
}

func BenchmarkOptR810_RCONReadWrite(b *testing.B) {
	var buf bytes.Buffer
	pkt := rconPacket{ID: 42, Type: rconTypeResponse, Payload: "There are 0 of a max of 20 players online:"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		if err := writeRCONPacket(&buf, pkt); err != nil {
			b.Fatal(err)
		}
		got, err := readRCONPacket(&buf)
		if err != nil || got.ID != 42 {
			b.Fatalf("readRCONPacket: %+v, %v", got, err)
		}
	}
}

func BenchmarkOptR810_ChatKeyVerify(b *testing.B) {
	serviceKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		b.Fatal(err)
	}
	playerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		b.Fatal(err)
	}
	encodedKey, err := x509.MarshalPKIXPublicKey(&playerKey.PublicKey)
	if err != nil {
		b.Fatal(err)
	}
	profileUUID := [16]byte{0x10, 0x20, 0x30, 0x40}
	expire := int64(1_800_000_000_000)
	payload := mojangPlayerKeySignaturePayload(profileUUID, expire, encodedKey)
	digest := sha1.Sum(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, serviceKey, crypto.SHA1, digest[:])
	if err != nil {
		b.Fatal(err)
	}
	srv := &Server{
		chatServicesKeys: []*rsa.PublicKey{&serviceKey.PublicKey},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := srv.verifyChatKeySignature(profileUUID, expire, encodedKey, sig); err != nil {
			b.Fatal(err)
		}
	}
}
