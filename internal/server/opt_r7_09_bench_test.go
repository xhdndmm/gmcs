package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

type stubTCPConn struct {
	net.Conn
	addr net.Addr
}

func (c stubTCPConn) RemoteAddr() net.Addr { return c.addr }

func BenchmarkOptR709_RemoteIP(b *testing.B) {
	conn := stubTCPConn{addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = remoteIP(conn)
	}
}

func BenchmarkOptR709_StatusPlayerID(b *testing.B) {
	id := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = statusPlayerID(id)
	}
}

func BenchmarkOptR709_EncodeStatusJSON(b *testing.B) {
	status := statusResponse{
		Version: statusVersion{Name: "1.21.11", Protocol: supportedProtocolVersion},
		Players: statusPlayers{
			Max:    100,
			Online: 4,
			Sample: []statusPlayer{
				{Name: "Alice", ID: "00000000-0000-0000-0000-000000000001"},
				{Name: "Bob", ID: "00000000-0000-0000-0000-000000000002"},
				{Name: "Charlie", ID: "00000000-0000-0000-0000-000000000003"},
				{Name: "Dave", ID: "00000000-0000-0000-0000-000000000004"},
			},
		},
		Description:        statusDescription{Text: "Welcome to gmcs Minecraft server"},
		EnforcesSecureChat: true,
		PreviewsChat:       false,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := encodeStatusJSON(status); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR709_EncodeStatusResponse(b *testing.B) {
	payload := []byte(`{"version":{"name":"1.21.11","protocol":774},"players":{"max":20,"online":0},"description":{"text":"gmcs server"},"enforcesSecureChat":false,"previewsChat":false}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := encodeStatusResponse(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR709_ExtractSignedCommandArguments(b *testing.B) {
	cmds := []string{
		"/say hello world everyone",
		"/msg Alice meet at spawn",
		"/me waves at the crowd",
		"/tp 0 64 0",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = extractSignedCommandArguments(cmds[i&3])
	}
}

func BenchmarkOptR709_ChatLastSeenApplyUpdateNoChecksum(b *testing.B) {
	v := newChatLastSeenValidator(protocol.ChatLastSeenWindow)
	sig := make([]byte, protocol.MaxChatSignatureLength)
	for i := range 20 {
		s := append([]byte(nil), sig...)
		s[0] = byte(i + 1)
		v.addPending(s)
	}
	msg := protocol.SignedChatMessage{
		Offset:       20,
		Acknowledged: [3]byte{0xFF, 0x03, 0x00},
		Checksum:     0,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Keep validator in a repeatable valid state for each iteration.
		vCopy := *v
		vCopy.tracked = make([]*chatPendingMessage, len(v.tracked))
		copy(vCopy.tracked, v.tracked)
		if _, err := vCopy.applyUpdate(msg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR709_RingPercentiles(b *testing.B) {
	var m serverMetrics
	for i := 0; i < tickDurationSamples; i++ {
		m.tickSamples[i].Store(int64((i*73)%1000 + 1))
	}
	m.tickSampleCount.Store(tickDurationSamples)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p50, p95, p99 := m.tickPercentiles()
		if p50 <= 0 || p95 < p50 || p99 < p95 {
			b.Fatalf("invalid percentiles: %d %d %d", p50, p95, p99)
		}
	}
}

func BenchmarkOptR709_RenderMapLocked(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.closeWorlds() })
	w := s.worldFor(world.DimensionOverworld)
	// Pre-load chunks covering a scale-0 (128x128) map centered at (0, 0).
	for cz := -4; cz < 4; cz++ {
		for cx := -4; cx < 4; cx++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatal(err)
			}
		}
	}
	state := &mapState{
		ID:        0,
		Scale:     0,
		Dimension: int(world.DimensionOverworld),
		CenterX:   0,
		CenterZ:   0,
		Colors:    make([]byte, mapFilePixels*mapFilePixels),
	}
	// Warm up mapBaseColorByState outside the measured loop.
	s.renderMapLocked(state)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.renderMapLocked(state)
	}
}

func BenchmarkOptR709_TimelineFloatAt(b *testing.B) {
	s := &Server{}
	s.ensureTimelinesLoaded()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, ok := s.timelineFloatAt("minecraft:day", "minecraft:gameplay/sky_light_level", int64(12500+(i&255)), 15.0)
		if !ok || v < 0 {
			b.Fatalf("unexpected value: %v %v", v, ok)
		}
	}
}

func BenchmarkOptR709_TimelineStringAt(b *testing.B) {
	s := &Server{}
	s.ensureTimelinesLoaded()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, ok := s.timelineStringAt("minecraft:moon", "minecraft:gameplay/moon_phase", int64(i*24000), "")
		if !ok || v == "" {
			b.Fatalf("unexpected value: %q %v", v, ok)
		}
	}
}

func BenchmarkOptR709_ParseDimensionName(b *testing.B) {
	names := []string{"minecraft:overworld", "minecraft:the_nether", "the_end", "overworld"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := parseDimensionName(names[i&3]); !ok {
			b.Fatal("expected ok")
		}
	}
}

func BenchmarkOptR709_ForceLoadSnapshotEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.forceLoadSnapshot()
	}
}
