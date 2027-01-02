//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func BenchmarkR1903RenderPrometheusMetrics(b *testing.B) {
	cfg := config.Default()
	cfg.ListenAddress = "127.0.0.1:25565"
	cfg.WorldDir = b.TempDir()
	srv, err := New(cfg)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.renderPrometheusMetricsBytes()
	}
}

func BenchmarkR1903PrometheusHTTPScrape(b *testing.B) {
	cfg := config.Default()
	cfg.ListenAddress = "127.0.0.1:25565"
	cfg.WorldDir = b.TempDir()
	srv, err := New(cfg)
	if err != nil {
		b.Fatal(err)
	}
	handler := srv.prometheusHandler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}
}

func BenchmarkR1903QueryBasicStat(b *testing.B) {
	cfg := config.Default()
	cfg.ListenAddress = "127.0.0.1:25565"
	cfg.MOTD = "A GMCS Server"
	cfg.MaxPlayers = 20
	cfg.VersionName = "1.21.11"
	cfg.WorldDir = b.TempDir()
	srv, err := New(cfg)
	if err != nil {
		b.Fatal(err)
	}
	sessionID := []byte{0x01, 0x02, 0x03, 0x04}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.encodeQueryBasicStat(sessionID)
	}
}

func BenchmarkR1903QueryFullStat(b *testing.B) {
	cfg := config.Default()
	cfg.ListenAddress = "127.0.0.1:25565"
	cfg.MOTD = "A GMCS Server"
	cfg.MaxPlayers = 20
	cfg.VersionName = "1.21.11"
	cfg.WorldDir = b.TempDir()
	srv, err := New(cfg)
	if err != nil {
		b.Fatal(err)
	}
	sessionID := []byte{0x01, 0x02, 0x03, 0x04}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.encodeQueryFullStat(sessionID)
	}
}

func BenchmarkR1903QueryChallengeVerify(b *testing.B) {
	store := newQueryChallengeStore()
	now := time.Now()
	token := store.issue("127.0.0.1", now)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store.verify("127.0.0.1", token, now)
	}
}

func BenchmarkR1903SplitRCONPayload(b *testing.B) {
	payload := make([]byte, 12000)
	for i := range payload {
		payload[i] = 'a'
	}
	text := string(payload)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = splitRCONPayload(text, rconMaxResponsePayload)
	}
}

func BenchmarkR1903CachedServerLinksPacket(b *testing.B) {
	links := []protocol.ServerLink{
		{KnownType: protocol.ServerLinkWebsite, URL: "https://example.com"},
		{KnownType: protocol.ServerLinkBugReport, URL: "https://example.com/bugs"},
	}
	_ = r1006CachedServerLinksPacket(links)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1006CachedServerLinksPacket(links)
	}
}

func BenchmarkR1903ParseUndashedUUID(b *testing.B) {
	const dashed = "550e8400-e29b-41d4-a716-446655440000"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = parseUndashedUUID(dashed)
	}
}

func BenchmarkR1903ValidateStrictJSON(b *testing.B) {
	data := []byte(`{"text":"hello","color":"green","bold":true,"extra":[{"text":" world","italic":false}]}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ValidateStrictJSON(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1903ScoreboardSlotID(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = scoreboardSlotID("sidebar")
	}
}

func BenchmarkR1903IsValidWebAdminMOTD(b *testing.B) {
	const motd = "Welcome to GMCS Minecraft 1.21.11 Server!"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isValidWebAdminMOTD(motd)
	}
}

func BenchmarkR1903IsLoopbackRemoteAddr(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isLoopbackRemoteAddr("127.0.0.1:45678")
	}
}
