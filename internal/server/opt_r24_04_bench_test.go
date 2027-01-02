package server

import (
	"encoding/binary"
	"fmt"
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2404TestServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	w := s.worldFor(world.DimensionOverworld)
	b.Cleanup(func() { _ = w.Close() })
	for cx := -4; cx <= 4; cx++ {
		for cz := -4; cz <= 4; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk (%d,%d): %v", cx, cz, err)
			}
		}
	}
	s.xpOrbsEnabled = true
	s.arrowsEnabled = true
	return s, w
}

func newR2404TestSession(s *Server, id int32, x, y, z float64) *session {
	sess := &session{
		server:   s,
		entityID: id,
		name:     fmt.Sprintf("p%d", id),
		health:   maxPlayerHealth,
		food:     maxPlayerFood,
		writer:   io.Discard,
	}
	sess.pose.Store(&playerPose{
		dim: world.DimensionOverworld,
		x:   x,
		y:   y,
		z:   z,
	})
	sess.gameMode.Store(uint32(config.GameModeSurvival))
	sess.markJoined()
	var uid [16]byte
	binary.LittleEndian.PutUint64(uid[:8], uint64(id))
	binary.LittleEndian.PutUint64(uid[8:], 0x5232343034)
	s.mu.Lock()
	s.players[uid] = sess
	s.publishPlayersSnapshotLocked()
	s.mu.Unlock()
	return sess
}

func BenchmarkR2404TickXPOrbs(b *testing.B) {
	s, _ := newR2404TestServer(b)
	players := make([]*session, 16)
	for i := range players {
		players[i] = newR2404TestSession(s, int32(i+1), float64(i*4), 4, 0)
	}
	for i := 0; i < 200; i++ {
		id := int32(1000 + i)
		s.xpOrbs[id] = &xpOrb{
			ID:       id,
			Dim:      world.DimensionOverworld,
			Value:    3,
			Count:    1,
			X:        float64((i%20)*3 - 10),
			Y:        10,
			Z:        float64((i/20)*3 + 12),
			AgeTicks: i % 19,
			Grounded: true,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, orb := range s.xpOrbs {
			orb.AgeTicks = 1
			orb.Y = 10
			orb.VelY = 0
		}
		s.tickXPOrbs(players)
	}
}

func BenchmarkR2404TickArrows(b *testing.B) {
	s, _ := newR2404TestServer(b)
	players := make([]*session, 16)
	for i := range players {
		players[i] = newR2404TestSession(s, int32(i+1), float64(i*4), 4, -20)
	}
	for i := 0; i < 100; i++ {
		id := int32(2000 + i)
		s.mobs[id] = &mob{
			ID:     id,
			Dim:    world.DimensionOverworld,
			Kind:   mobZombie,
			Health: 20,
			X:      float64((i%10)*4 - 20),
			Y:      4,
			Z:      float64((i/10)*4 + 20),
		}
	}
	for i := 0; i < 32; i++ {
		id := int32(3000 + i)
		s.arrows[id] = &arrowEntity{
			ID:      id,
			Dim:     world.DimensionOverworld,
			X:       float64(i - 16),
			Y:       20,
			Z:       0,
			VelX:    0.1,
			VelY:    0.0,
			VelZ:    0.2,
			Damage:  2,
			OwnerID: 1,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, a := range s.arrows {
			a.AgeTicks = 1
			a.Y = 20
			a.Z = 0
			a.VelX = 0.1
			a.VelY = 0.0
			a.VelZ = 0.2
			a.Stuck = false
		}
		s.tickArrows(players)
	}
}

func BenchmarkR2404ReleaseChunkCaches(b *testing.B) {
	s, _ := newR2404TestServer(b)
	s.furnaces = make(map[containerKey]*furnaceState)
	s.brewings = make(map[containerKey]*brewingState)
	s.composterDue = make(map[composterKey]int64)
	s.redstoneTicks = make(map[scheduledTickKey]int)
	for i := 0; i < 16; i++ {
		key := containerKey{dim: world.DimensionOverworld, x: 500 + i*16, y: 64, z: 500}
		s.furnaces[key] = &furnaceState{}
		s.brewings[key] = &brewingState{}
		s.composterDue[composterKey{dim: key.dim, x: key.x, y: key.y, z: key.z}] = 100
		s.redstoneTicks[scheduledTickKey{containerKey: key, kind: "wire"}] = 100
	}
	unloaded := make([]world.ChunkPos, 16)
	for i := range unloaded {
		unloaded[i] = world.ChunkPos{X: i, Z: i}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.releaseChunkCaches(world.DimensionOverworld, unloaded)
	}
}

func BenchmarkR2404BuildEffectParticleColors(b *testing.B) {
	effects := []effectSnapshot{
		{ID: registry.MobEffectSpeed, Visible: true, Ambient: false},
		{ID: registry.MobEffectHaste, Visible: true, Ambient: true},
		{ID: registry.MobEffectStrength, Visible: true, Ambient: false},
		{ID: registry.MobEffectRegeneration, Visible: true, Ambient: false},
		{ID: registry.MobEffectResistance, Visible: true, Ambient: true},
		{ID: registry.MobEffectFireResistance, Visible: true, Ambient: false},
		{ID: registry.MobEffectWaterBreathing, Visible: false, Ambient: false},
		{ID: registry.MobEffectNightVision, Visible: true, Ambient: false},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		colors, _ := buildEffectParticleColors(effects)
		if len(colors) != 7 {
			b.Fatalf("expected 7 colors, got %d", len(colors))
		}
	}
}

func BenchmarkR2404LandedOnEntity(b *testing.B) {
	s, _ := newR2404TestServer(b)
	players := make([]*session, 16)
	for i := range players {
		players[i] = newR2404TestSession(s, int32(i+1), float64(i*4), 4, 0)
	}
	for i := 0; i < 100; i++ {
		id := int32(2000 + i)
		s.mobs[id] = &mob{
			ID:     id,
			Dim:    world.DimensionOverworld,
			Kind:   mobZombie,
			Health: 20,
			X:      float64((i%10)*4 + 10),
			Y:      4,
			Z:      float64((i/10)*4 + 10),
		}
	}
	self := players[0]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = self.landedOnEntity(0, 10, 0)
	}
}
