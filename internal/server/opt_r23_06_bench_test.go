package server

import (
	"encoding/binary"
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2306BenchServer(b *testing.B, mobCount int) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 6
	s, err := newServer(cfg, world.FlatGenerator{})
	if err != nil {
		b.Fatalf("newServer failed: %v", err)
	}
	w := s.worldFor(world.DimensionOverworld)
	b.Cleanup(func() { _ = w.Close() })

	// Preload a 6x6 chunk region around origin so benchmarks measure AI/pathing hot paths
	// without world generation noise.
	for cx := -3; cx <= 2; cx++ {
		for cz := -3; cz <= 2; cz++ {
			w.SetBlock(cx*16, -64, cz*16, world.StoneBlock)
		}
	}

	// Place a few open/closed doors, fence gates, and trapdoors to exercise openable checks.
	if table, ok := registry.PlacementDoors["minecraft:oak_door"]; ok {
		w.SetBlock(4, 1, 4, table[0][0][0])
		w.SetBlock(4, 2, 4, table[1][0][0])
	}
	if table, ok := registry.PlacementFenceGatesOpen["minecraft:oak_fence_gate"]; ok {
		w.SetBlock(6, 1, 4, table[0][0])
	}
	if table, ok := registry.PlacementTrapdoors["minecraft:oak_trapdoor"]; ok {
		w.SetBlock(8, 1, 4, table[0][0])
	}
	if table, ok := registry.PlacementTrapdoorsOpen["minecraft:oak_trapdoor"]; ok {
		w.SetBlock(10, 1, 4, table[0][0])
	}

	s.mobs = make(map[int32]*mob, mobCount)
	for i := 0; i < mobCount; i++ {
		id := int32(1000 + i)
		kind := mobZombie
		switch i % 4 {
		case 1:
			kind = mobCow
		case 2:
			kind = mobVillager
		case 3:
			kind = mobSkeleton
		}
		x := float64((i%8)*3-12) + 0.5
		z := float64((i/8)*3-12) + 0.5
		m := &mob{
			ID:     id,
			Kind:   kind,
			Dim:    world.DimensionOverworld,
			X:      x,
			Y:      1,
			Z:      z,
			Health: mobKinds[kind].health,
		}
		s.mobs[id] = m
	}
	return s, w
}

func BenchmarkR2306OpenableHelpers(b *testing.B) {
	var gateOpen, gateClosed uint16
	if t, ok := registry.PlacementFenceGatesOpen["minecraft:oak_fence_gate"]; ok {
		gateOpen = t[0][0]
	}
	if t, ok := registry.PlacementFenceGates["minecraft:oak_fence_gate"]; ok {
		gateClosed = t[0][0]
	}
	var trapOpen, trapClosedBot uint16
	if t, ok := registry.PlacementTrapdoorsOpen["minecraft:oak_trapdoor"]; ok {
		trapOpen = t[0][0]
	}
	if t, ok := registry.PlacementTrapdoors["minecraft:oak_trapdoor"]; ok {
		trapClosedBot = t[0][0]
	}
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = sink != fenceGateIsOpenState("minecraft:oak_fence_gate", gateOpen)
		sink = sink != fenceGateIsOpenState("minecraft:oak_fence_gate", gateClosed)
		sink = sink != trapdoorIsOpenState("minecraft:oak_trapdoor", trapOpen)
		sink = sink != trapdoorClosedBottom("minecraft:oak_trapdoor", trapClosedBot)
		sink = sink != s.mobOpenablePassable("minecraft:oak_fence_gate", gateOpen)
		sink = sink != s.mobOpenablePassable("minecraft:oak_trapdoor", trapOpen)
	}
	if sink && b.N < 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2306ChunkReaderAndGroundY(b *testing.B) {
	s, w := newR2306BenchServer(b, 4)
	m := s.mobs[1000]
	var reader aiChunkReader
	reader.reset(w)
	coords := [][2]int{
		{-1, -1}, {0, 0}, {1, 1}, {2, 2},
		{-2, 0}, {0, -2}, {1, -1}, {-1, 1},
		{4, 4}, {6, 4}, {8, 4}, {10, 4},
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		for _, c := range coords {
			_ = reader.chunkAt(c[0]>>4, c[1]>>4)
			gy, _ := s.mobGroundY(w, m, c[0], c[1], 2.0)
			sink += gy
		}
	}
	if math.IsNaN(sink) {
		b.Fatal("NaN")
	}
}

func BenchmarkR2306MobKindTables(b *testing.B) {
	kinds := [8]mobKind{mobZombie, mobHusk, mobCow, mobVillager, mobEnderman, mobHorse, mobWolf, mobCat}
	b.ReportAllocs()
	b.ResetTimer()
	var count int
	for i := 0; i < b.N; i++ {
		for _, k := range kinds {
			if zombieFamily(k) {
				count++
			}
			if isZombiePrey(k) {
				count++
			}
			if isRideableMob(k) {
				count++
			}
			if isTamableMob(k) {
				count++
			}
			count += mobBodyHeight(k)
			if mobFoodTag(k) != "" {
				count++
			}
			if mobTameFoodTag(k) != "" {
				count++
			}
		}
	}
	if count == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2306AIParallelBatch(b *testing.B) {
	s, _ := newR2306BenchServer(b, 64)
	defer s.aiPool.close()
	s.aiPool.setMaxWorkers(2)

	sess := &session{
		server:   s,
		name:     "BenchPlayer",
		writer:   io.Discard,
		entityID: s.entityIDs.Add(1),
		health:   1e9,
		food:     maxPlayerFood,
	}
	sess.pose.Store(&playerPose{
		dim: world.DimensionOverworld,
		x:   0.5,
		y:   1,
		z:   0.5,
	})
	sess.markJoined()
	var pid [16]byte
	binary.LittleEndian.PutUint64(pid[:8], 0x2306)
	s.mu.Lock()
	s.players[pid] = sess
	s.publishPlayersSnapshotLocked()
	s.mu.Unlock()

	var targets [tickDimensionBucketCount][]mobTargetPlayer
	targets[world.DimensionOverworld] = []mobTargetPlayer{{
		player:     sess,
		dim:        world.DimensionOverworld,
		x:          0.5,
		y:          1,
		z:          0.5,
		attackable: true,
	}}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.entityMu.Lock()
		_ = s.prepareMobAIBatchLocked(&targets, 64)
		s.entityMu.Unlock()
	}
}

func BenchmarkR2306AIPathScratchGrid(b *testing.B) {
	s, w := newR2306BenchServer(b, 4)
	m := s.mobs[1000]
	var ps aiPathScratch
	ps.prepare(s, w, m)
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		for x := -8; x <= 10; x += 2 {
			for z := -8; z <= 10; z += 2 {
				y, ok := ps.gridFn(x, z)
				if ok {
					sink += y
				}
			}
		}
	}
	if sink == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2306MobInteractDyeGuard(b *testing.B) {
	s, _ := newR2306BenchServer(b, 1)
	wheatID := registry.ItemIDs["minecraft:wheat"]
	stack := item.Stack{ItemID: wheatID, Count: 1}
	m := s.mobs[1000]
	b.ReportAllocs()
	b.ResetTimer()
	var hits int
	for i := 0; i < b.N; i++ {
		if m.Kind == mobCat && m.Tamed {
			if _, ok := catCollarColorForStack(stack); ok {
				hits++
			}
		} else if m.Kind == mobSheep && !m.Baby {
			if _, ok := catCollarColorForStack(stack); ok {
				hits++
			}
		}
	}
	if hits == -1 {
		b.Fatal("unreachable")
	}
}
