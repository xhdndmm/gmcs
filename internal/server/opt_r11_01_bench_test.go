package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func BenchmarkOptR1101_MSMPDispatchStatus(b *testing.B) {
	srv := &Server{
		config: config.Config{
			VersionName:     "1.21.11",
			ProtocolVersion: 774,
		},
	}
	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"minecraft:server/status"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := srv.dispatchMSMPPayload(payload)
		if len(out) == 0 {
			b.Fatal("empty response")
		}
	}
}

func BenchmarkOptR1101_MSMPDispatchBatch(b *testing.B) {
	srv := &Server{
		config: config.Config{
			VersionName:     "1.21.11",
			ProtocolVersion: 774,
			MaxPlayers:      20,
			MOTD:            "bench server",
			Difficulty:      "normal",
		},
		bannedPlayers: map[string]string{"alice": "grief", "bob": "spam"},
		bannedIPs:     map[string]string{"192.0.2.1": "bot", "198.51.100.2": "flood"},
	}
	payload := []byte(`[
		{"jsonrpc":"2.0","id":1,"method":"minecraft:server/status"},
		{"jsonrpc":"2.0","id":2,"method":"minecraft:bans"},
		{"jsonrpc":"2.0","id":3,"method":"minecraft:ip_bans"},
		{"jsonrpc":"2.0","id":4,"method":"minecraft:operators"},
		{"jsonrpc":"2.0","id":5,"method":"minecraft:serversettings/max_players"},
		{"jsonrpc":"2.0","id":6,"method":"minecraft:serversettings/motd"},
		{"jsonrpc":"2.0","id":7,"method":"minecraft:serversettings/difficulty"},
		{"jsonrpc":"2.0","id":8,"method":"minecraft:players"}
	]`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := srv.dispatchMSMPPayload(payload)
		if len(out) == 0 {
			b.Fatal("empty response")
		}
	}
}

func BenchmarkOptR1101_MSMPAuthorize(b *testing.B) {
	srv := &Server{
		config: config.Config{
			ManagementServerSecret: "super-secret-token-for-bench",
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer super-secret-token-for-bench")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "keep-alive, Upgrade")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !srv.authorizeMSMPRequest(req) {
			b.Fatal("auth failed")
		}
	}
}

func BenchmarkOptR1101_WebAdminJSON(b *testing.B) {
	dto := webAdminStatusDTO{
		TPS:                20.0,
		Ticks:              123456,
		MSPTP50MS:          1.2,
		MSPTP95MS:          2.5,
		MSPTP99MS:          3.8,
		MSPTMaxMS:          6.1,
		Players:            12,
		LoadedChunks:       256,
		Mobs:               80,
		Items:              14,
		Goroutines:         32,
		HeapAllocBytes:     64 << 20,
		GCCycles:           42,
		ActiveRegions:      4,
		RegionMaxMSPTMS:    2.1,
		RegionPendingTasks: 3,
		RegionTasksDrained: 999,
	}
	rec := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec.Body.Reset()
		writeWebAdminJSON(rec, http.StatusOK, dto)
	}
}

func BenchmarkOptR1101_BanLookup(b *testing.B) {
	srv := &Server{
		bannedPlayers: map[string]string{
			"alice":   "reason1",
			"bob":     "reason2",
			"charlie": "reason3",
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !srv.isBanned("  Alice  ") {
			b.Fatal("expected banned")
		}
		if srv.isBanned("steve") {
			b.Fatal("unexpected banned")
		}
	}
}

func BenchmarkOptR1101_NormalizeIP(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if normalizeIP("192.0.2.42") != "192.0.2.42" {
			b.Fatal("bad ip")
		}
		if normalizeIP("192.0.2.42:25565") != "192.0.2.42" {
			b.Fatal("bad host:port")
		}
	}
}

func BenchmarkOptR1101_DataSignField(b *testing.B) {
	var state signState
	var entity world.BlockEntity
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = applyCommandSignField(&state, &entity, "  Front_Text.color ", "red", "set", -1)
		_, _ = applyCommandSignField(&state, &entity, "front_text.has_glowing_text", "true", "set", -1)
	}
}

func BenchmarkOptR1101_DataSetStackExtraNBT(b *testing.B) {
	stack := &item.Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stack.Components = stack.Components[:0]
		setStackExtraNBTField(stack, "CustomKey", "CustomValue123")
		setStackExtraNBTField(stack, "AnotherKey", "AnotherValue456")
	}
}

func BenchmarkOptR1101_IsWebSocketUpgrade(b *testing.B) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "keep-alive, Upgrade")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !isWebSocketUpgrade(req) {
			b.Fatal("expected websocket upgrade")
		}
	}
}

var _ = bytes.Buffer{}
