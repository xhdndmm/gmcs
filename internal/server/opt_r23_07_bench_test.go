package server

import (
	"io"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func newR2307BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatalf("world.Open: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	srv := &Server{
		config:          config.Config{ViewDistance: 4, WorldBorderSize: 1000},
		worlds:          map[world.Dimension]*world.World{world.DimensionOverworld: w},
		defaultGameMode: uint8(config.GameModeSurvival),
		borderHalfSize:  500,
	}
	srv.publishWorldsCacheLocked()
	srv.rules.reset()
	return srv, w
}

func newR2307BenchSession(srv *Server, x, y, z float64) *session {
	s := &session{
		server:             srv,
		entityID:           1,
		writer:             io.Discard,
		sentChunks:         make(map[world.ChunkPos]struct{}),
		chunkStop:          make(chan struct{}),
		done:               make(chan struct{}),
		health:             maxPlayerHealth,
		food:               maxPlayerFood,
		saturation:         playerSaturation,
		envAirSynced:       maxPlayerAir,
		miningLastProgress: -1,
		miningAckSequence:  -1,
	}
	s.joined.Store(true)
	s.gameMode.Store(uint32(config.GameModeSurvival))
	s.pose.Store(&playerPose{x: x, y: y, z: z, dim: world.DimensionOverworld})
	s.conn, _ = net.Pipe()
	return s
}

func BenchmarkR2307PlayPacketWindowCheck(b *testing.B) {
	srv, _ := newR2307BenchServer(b)
	s := newR2307BenchSession(srv, 0.5, 4, 0.5)
	b.Cleanup(func() { _ = s.conn.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.hasAnyOpenWindow() {
			srv.closeWindowOutOfReach(s)
		}
		if s.hasAnyOpenWindow() {
			s.validateOpenWindow()
		}
	}
}

func BenchmarkR2307HandleMove(b *testing.B) {
	srv, w := newR2307BenchServer(b)
	_, _ = w.Chunk(0, 0)
	s := newR2307BenchSession(srv, 0.5, 4, 0.5)
	b.Cleanup(func() { _ = s.conn.Close() })
	now := time.Now()
	s.lastMoveTime = now
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(50 * time.Millisecond)
		x := 0.5 + float64(i&1)*0.15
		s.handleMove(x, 4, 0.5, 0, 0, false, now)
	}
}

func BenchmarkR2307HandleMoveAirborne(b *testing.B) {
	srv, w := newR2307BenchServer(b)
	_, _ = w.Chunk(0, 0)
	s := newR2307BenchSession(srv, 0.5, 10, 0.5)
	b.Cleanup(func() { _ = s.conn.Close() })
	now := time.Now()
	s.lastMoveTime = now
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(50 * time.Millisecond)
		s.airRise = 0
		s.airHoverTicks = 0
		s.pose.Store(&playerPose{x: 0.5, y: 10, z: 0.5, dim: world.DimensionOverworld})
		s.handleMove(0.6, 10.2, 0.5, 0, 0, false, now)
	}
}

func BenchmarkR2307FindPortalInteriorHit(b *testing.B) {
	_, w := newR2307BenchServer(b)
	// Build a standard 2x3 obsidian portal frame at x=1..2, y=10..12, z=0
	for x := 0; x <= 3; x++ {
		w.SetBlock(x, 9, 0, world.ObsidianBlock)
		w.SetBlock(x, 13, 0, world.ObsidianBlock)
	}
	for y := 10; y <= 12; y++ {
		w.SetBlock(0, y, 0, world.ObsidianBlock)
		w.SetBlock(3, y, 0, world.ObsidianBlock)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := findPortalInterior(w, true, 1, 9, 0); !ok {
			b.Fatal("expected valid portal interior")
		}
	}
}

func BenchmarkR2307FindPortalInteriorMiss(b *testing.B) {
	_, w := newR2307BenchServer(b)
	// Large obsidian wall with no valid interior (missing top beam, only 2 high unobstructed).
	for x := 0; x <= 10; x++ {
		w.SetBlock(x, 9, 0, world.ObsidianBlock)
	}
	for y := 10; y <= 18; y++ {
		w.SetBlock(0, y, 0, world.ObsidianBlock)
		w.SetBlock(10, y, 0, world.ObsidianBlock)
	}
	// Place a single obsidian blocker in the middle at y=12 (no top beam anywhere).
	w.SetBlock(5, 12, 0, world.ObsidianBlock)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := findPortalInterior(w, true, 5, 9, 0); ok {
			b.Fatal("unexpected portal interior")
		}
	}
}

func BenchmarkR2307TickPlayerPortalCooldown(b *testing.B) {
	srv, _ := newR2307BenchServer(b)
	s := newR2307BenchSession(srv, 0.5, 4, 0.5)
	b.Cleanup(func() { _ = s.conn.Close() })
	s.portalCooldown.Store(portalCooldownTicks)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.tickPlayerPortal(s)
	}
}
