//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func newR2305BenchServer(b *testing.B) *Server {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, world.FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		s.worldFor(world.DimensionOverworld).Close()
	})
	return s
}

func newR2305BenchPlayer(s *Server, x, y, z float64) *session {
	sess := &session{
		server:   s,
		entityID: s.entityIDs.Add(1),
		health:   maxPlayerHealth,
		food:     maxPlayerFood,
		writer:   io.Discard,
	}
	sess.pose.Store(&playerPose{dim: world.DimensionOverworld})
	sess.markJoined()
	sess.setPlayerPosition(x, y, z, 0, 0)
	return sess
}

func BenchmarkR2305EntityTrackingSteady(b *testing.B) {
	s := newR2305BenchServer(b)
	spawnX, spawnY, spawnZ := s.spawnPositionFor(world.DimensionOverworld)
	w := s.worldFor(world.DimensionOverworld)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		x := float64(int(math.Floor(spawnX))+(i%15)*2-14) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/15)*2-10) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		e := s.spawnItem(world.DimensionOverworld, stack, x, groundY+1, z, 0, 0, 0, itemPickupDelayMining)
		if e == nil {
			b.Fatal("spawnItem returned nil")
		}
		e.AgeTicks = -1 << 30
	}
	for i := 0; i < 150; i++ {
		x := float64(int(math.Floor(spawnX))+(i%15)*2-14) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/15)*2-10) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		s.addMob(world.DimensionOverworld, mobSpider, x, groundY, z)
	}
	players := make([]*session, 20)
	for i := range players {
		players[i] = newR2305BenchPlayer(s, spawnX+float64(i%5)*4-8, spawnY, spawnZ+float64(i/5)*4-6)
	}
	// Warm up tracking sets so benchmark measures steady state.
	s.tickEntityTracking(players)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		s.tickEntityTracking(players)
	}
}

func BenchmarkR2305EntityTrackingSmallPlayers(b *testing.B) {
	s := newR2305BenchServer(b)
	spawnX, spawnY, spawnZ := s.spawnPositionFor(world.DimensionOverworld)
	w := s.worldFor(world.DimensionOverworld)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		x := float64(int(math.Floor(spawnX))+(i%15)*2-14) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/15)*2-10) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		e := s.spawnItem(world.DimensionOverworld, stack, x, groundY+1, z, 0, 0, 0, itemPickupDelayMining)
		if e == nil {
			b.Fatal("spawnItem returned nil")
		}
		e.AgeTicks = -1 << 30
	}
	for i := 0; i < 150; i++ {
		x := float64(int(math.Floor(spawnX))+(i%15)*2-14) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/15)*2-10) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		s.addMob(world.DimensionOverworld, mobSpider, x, groundY, z)
	}
	players := make([]*session, 4)
	for i := range players {
		players[i] = newR2305BenchPlayer(s, spawnX+float64(i)*3, spawnY, spawnZ)
	}
	s.tickEntityTracking(players)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		s.tickEntityTracking(players)
	}
}

func BenchmarkR2305ItemTick(b *testing.B) {
	s := newR2305BenchServer(b)
	spawnX, spawnY, spawnZ := s.spawnPositionFor(world.DimensionOverworld)
	w := s.worldFor(world.DimensionOverworld)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 256; i++ {
		x := float64(int(math.Floor(spawnX))+(i%16)*2-16) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/16)*2-16) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		e := s.spawnItem(world.DimensionOverworld, stack, x, groundY, z, 0, 0, 0, itemPickupDelayPlayer)
		if e == nil {
			b.Fatal("spawnItem returned nil")
		}
		e.AgeTicks = -1 << 30
		e.PickupDelayTicks = 1 << 30
	}
	players := make([]*session, 4)
	for i := range players {
		players[i] = newR2305BenchPlayer(s, spawnX+float64(i)*8-12, spawnY, spawnZ+60)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		s.tickItems(players)
	}
}

func BenchmarkR2305VehicleTick(b *testing.B) {
	s := newR2305BenchServer(b)
	spawnX, spawnY, spawnZ := s.spawnPositionFor(world.DimensionOverworld)
	w := s.worldFor(world.DimensionOverworld)
	for i := 0; i < 32; i++ {
		x := float64(int(math.Floor(spawnX))+(i%8)*3-12) + 0.5
		z := float64(int(math.Floor(spawnZ))+(i/8)*3-6) + 0.5
		groundY, ok := w.GroundY(int(x), int(z))
		if !ok {
			groundY = spawnY
		}
		v := s.spawnVehicleEntity(world.DimensionOverworld, "minecraft:oak_boat", vehicleBoat, x, groundY, z, 0, nil)
		if v == nil {
			b.Fatal("spawnVehicleEntity returned nil")
		}
		v.OnGround = true
	}
	players := make([]*session, 4)
	for i := range players {
		players[i] = newR2305BenchPlayer(s, spawnX+float64(i)*8-12, spawnY, spawnZ)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		s.tickVehicles(players)
	}
}

func BenchmarkR2305BroadcastToNearby(b *testing.B) {
	s := newR2305BenchServer(b)
	spawnX, spawnY, spawnZ := s.spawnPositionFor(world.DimensionOverworld)
	players := make([]*session, 64)
	for i := range players {
		players[i] = newR2305BenchPlayer(s, spawnX+float64(i%8)*12-40, spawnY, spawnZ+float64(i/8)*12-40)
	}
	packet := protocol.EncodeEntityPositionSync(1, spawnX, spawnY, spawnZ, 0.1, 0, 0.1, 0, 0, true)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		s.broadcastToNearby(world.DimensionOverworld, packet, spawnX, spawnZ, players)
	}
}
