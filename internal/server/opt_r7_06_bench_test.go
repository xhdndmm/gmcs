//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newOptR706TestServer(b *testing.B) *Server {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := New(cfg)
	if err != nil {
		b.Fatalf("New server: %v", err)
	}
	b.Cleanup(func() {
		if w := s.worldFor(world.DimensionOverworld); w != nil {
			_ = w.Close()
		}
	})
	return s
}

func BenchmarkOptR706_AllayTickIdle(b *testing.B) {
	s := newOptR706TestServer(b)
	s.itemsEnabled = true
	m := &mob{
		ID:   s.entityIDs.Add(1),
		UUID: newEntityUUID(),
		Kind: mobAllay,
		Dim:  world.DimensionOverworld,
		X:    0.5, Y: 64, Z: 0.5,
	}
	var gives []pendingAllayGive
	var equip []pendingPacket
	var pickups []pendingAllayPickup
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.AllaySearchCooldown = 0
		s.tickAllayTarget(m)
		s.tickAllayDelivery(m, nil, &gives, &equip)
		s.tickAllayChase(m, &pickups, &equip)
	}
}

func BenchmarkOptR706_AllayFollowPath(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	if _, err := w.Chunk(0, 0); err != nil {
		b.Fatalf("load chunk: %v", err)
	}
	// Clear a corridor at y=64..66
	for x := 0; x < 10; x++ {
		for y := 64; y <= 66; y++ {
			w.SetBlock(x, y, 0, world.AirBlock)
		}
	}
	m := &mob{
		ID:   s.entityIDs.Add(1),
		UUID: newEntityUUID(),
		Kind: mobAllay,
		Dim:  world.DimensionOverworld,
		X:    0.5, Y: 64, Z: 0.5,
		Path3D: true,
		Path: []world.PathNode{
			{X: 1, Y: 64, Z: 0},
			{X: 2, Y: 64, Z: 0},
			{X: 3, Y: 64, Z: 0},
		},
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.X, m.Y, m.Z = 0.5, 64, 0.5
		m.PathStep = 0
		s.followAllayPath(w, m, allayFlySpeed)
	}
}

func BenchmarkOptR706_BeeFindFlower(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk %d,%d: %v", cx, cz, err)
			}
		}
	}
	// Place a flower near the outer edge so scan runs extensively.
	if poppy, ok := registry.BlockStateIDs["minecraft:poppy"]; ok {
		w.SetBlock(8, 64, 8, poppy)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.findBeeFlower(w, 0.5, 64, 0.5)
	}
}

func BenchmarkOptR706_BeeFindHive(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk %d,%d: %v", cx, cz, err)
			}
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.findBeeHive(w, 0.5, 64, 0.5)
	}
}

func BenchmarkOptR706_BeePollinateCrops(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	for cx := -1; cx <= 0; cx++ {
		for cz := -1; cz <= 0; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk %d,%d: %v", cx, cz, err)
			}
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.pollinateNearbyCrops(w, world.DimensionOverworld, 0.5, 64, 0.5)
	}
}

func BenchmarkOptR706_CopperGolemScanContainer(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk %d,%d: %v", cx, cz, err)
			}
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.nearestCopperGolemBlock(w, 0.5, 64, 0.5, copperGolemDeliveryContainerBlock)
	}
}

func BenchmarkOptR706_CopperGolemWeatheringIdle(b *testing.B) {
	s := newOptR706TestServer(b)
	w := s.worldFor(world.DimensionOverworld)
	m := &mob{
		ID:   s.entityIDs.Add(1),
		UUID: newEntityUUID(),
		Kind: mobCopperGolem,
		Dim:  world.DimensionOverworld,
		X:    0.5, Y: 64, Z: 0.5,
		CopperWeatherState: copperGolemWeatherUnaffected,
		CopperWeatherAt:    1_000_000,
	}
	var envs []mobEnvironment
	var statues []pendingCopperGolemStatue
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickCopperGolemWeathering(w, m, 100, &envs, &statues)
	}
}

func BenchmarkOptR706_LeashTickIdle(b *testing.B) {
	s := newOptR706TestServer(b)
	s.entityMu.Lock()
	for i := 0; i < 64; i++ {
		id := s.entityIDs.Add(1)
		s.mobs[id] = &mob{
			ID:   id,
			UUID: newEntityUUID(),
			Kind: mobCow,
			Dim:  world.DimensionOverworld,
		}
	}
	s.entityMu.Unlock()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickLeashes(nil)
	}
}

func BenchmarkOptR706_LeashTickActivePlayer(b *testing.B) {
	s := newOptR706TestServer(b)
	player := &session{
		entityID: s.entityIDs.Add(1),
		uuid:     newEntityUUID(),
	}
	player.joined.Store(true)
	player.setDimension(world.DimensionOverworld)
	player.setPlayerPosition(0, 64, 0, 0, 0)
	s.entityMu.Lock()
	for i := 0; i < 64; i++ {
		id := s.entityIDs.Add(1)
		m := &mob{
			ID:   id,
			UUID: newEntityUUID(),
			Kind: mobCow,
			Dim:  world.DimensionOverworld,
			X:    float64(i % 4),
			Y:    64,
			Z:    float64((i / 4) % 4),
		}
		if i == 0 {
			m.LeashHolder = player.uuid
			m.LeashHolderID = player.entityID
		}
		s.mobs[id] = m
	}
	s.entityMu.Unlock()
	players := []*session{player}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickLeashes(players)
	}
}

func BenchmarkOptR706_TNTTickIdle(b *testing.B) {
	s := newOptR706TestServer(b)
	s.resolveTntRegistryIDs()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickTnts(nil)
	}
}

func BenchmarkOptR706_TNTTickActive(b *testing.B) {
	s := newOptR706TestServer(b)
	s.resolveTntRegistryIDs()
	w := s.worldFor(world.DimensionOverworld)
	if _, err := w.Chunk(0, 0); err != nil {
		b.Fatalf("load chunk: %v", err)
	}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 64; y <= 80; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}
	s.entityMu.Lock()
	for i := 0; i < 16; i++ {
		id := s.entityIDs.Add(1)
		s.tnts[id] = &primedTnt{
			ID:   id,
			UUID: newEntityUUID(),
			Dim:  world.DimensionOverworld,
			X:    float64(i) + 0.5,
			Y:    70,
			Z:    4.5,
			Fuse: 1_000_000,
		}
	}
	s.entityMu.Unlock()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickTnts(nil)
		s.entityMu.Lock()
		for _, t := range s.tnts {
			t.Y = 70
			t.VelY = 0
			t.Fuse = 1_000_000
		}
		s.entityMu.Unlock()
	}
}

func BenchmarkOptR706_EvokerFangsIdle(b *testing.B) {
	s := newOptR706TestServer(b)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickEvokerFangs(nil)
	}
}

func BenchmarkOptR706_EvokerFangLayout(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = evokerFangLayout(0.5, 16.0)
	}
}

func BenchmarkOptR706_PatrolTickCooldown(b *testing.B) {
	s := newOptR706TestServer(b)
	enablePatrolSpawner(s)
	s.patrolMu.Lock()
	s.patrolCooldown = 1_000_000_000
	s.patrolMu.Unlock()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickPatrols(nil)
	}
}

func BenchmarkOptR706_PatrolTargetPlayer(b *testing.B) {
	s := newOptR706TestServer(b)
	players := make([]*session, 16)
	for i := range players {
		p := &session{entityID: int32(i + 1), uuid: newEntityUUID()}
		p.joined.Store(true)
		players[i] = p
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.patrolTargetPlayer(players)
	}
}
