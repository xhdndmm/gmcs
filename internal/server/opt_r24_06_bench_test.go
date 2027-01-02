//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

func r2406NewBenchServer(b *testing.B) *Server {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		_ = s.worldFor(world.DimensionOverworld).Close()
	})
	return s
}

func BenchmarkR2406AISightSegmentClear(b *testing.B) {
	s := r2406NewBenchServer(b)
	w := s.worldFor(world.DimensionOverworld)
	for cx := -2; cx <= 2; cx++ {
		for cz := -2; cz <= 2; cz++ {
			_, _ = w.Chunk(cx, cz)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !aiTargetSightSegmentClear(w, 0.5, 65.5, 0.5, 24.5, 66.5, 18.5) {
			b.Fatal("expected clear line of sight")
		}
	}
}

func BenchmarkR2406MobTargetsFingerprint(b *testing.B) {
	targets := make([]mobTargetPlayer, 16)
	for i := range targets {
		targets[i] = mobTargetPlayer{
			dim:        world.DimensionOverworld,
			x:          float64(i * 4),
			y:          64,
			z:          float64(i * 3),
			player:     &session{},
			attackable: i%2 == 0,
			invisible:  i%5 == 0,
		}
	}
	var sink uint64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink ^= mobTargetsFingerprint(targets)
	}
	if sink == 0 {
		b.Log("zero fingerprint")
	}
}

func BenchmarkR2406MobFluidPushDry(b *testing.B) {
	s := r2406NewBenchServer(b)
	w := s.worldFor(world.DimensionOverworld)
	_, _ = w.Chunk(0, 0)
	m := &mob{
		ID:   1,
		Kind: mobZombie,
		Dim:  world.DimensionOverworld,
		X:    8.5,
		Y:    65.0,
		Z:    8.5,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.mobFluidPush(w, m)
	}
}

func BenchmarkR2406SpawnQuotaDensityScan(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 512),
	}
	for i := 1; i <= 512; i++ {
		dim := world.DimensionOverworld
		if i%4 == 0 {
			dim = world.DimensionNether
		}
		s.mobs[int32(i)] = &mob{
			ID:   int32(i),
			Kind: mobZombie,
			Dim:  dim,
			X:    float64((i%32)*16 + 8),
			Y:    64,
			Z:    float64((i/32)*16 + 8),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.naturalMobChunkDensityExceededLocked(world.DimensionOverworld, 1000, 1000, mobZombie)
	}
}

func BenchmarkR2406FurnaceBroadcastUpdate(b *testing.B) {
	s := &Server{}
	viewer := &session{name: "bench", windowID: 1, windowState: 1, writer: io.Discard}
	state := &furnaceState{
		dim:           world.DimensionOverworld,
		pos:           [3]int{0, 64, 0},
		burnRemaining: 200,
		burnTotal:     1600,
		cookProgress:  50,
		cookTotal:     200,
	}
	container := &containerState{
		dim:     world.DimensionOverworld,
		pos:     [3]int{0, 64, 0},
		furnace: state,
		slots:   state.slots[:],
		viewers: map[*session]struct{}{viewer: {}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state.cookProgress = int32(i % 200)
		s.broadcastFurnaceUpdate(container)
	}
}

func BenchmarkR2406ContainerClickSnapshot(b *testing.B) {
	s := &Server{}
	player := &session{name: "bench"}
	container := &containerState{
		dim:   world.DimensionOverworld,
		pos:   [3]int{0, 64, 0},
		slots: make([]item.Stack, 54),
	}
	backing := containerSlotBacking{server: s, player: player, container: container}
	var before [90]item.Stack
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		backing.snapshotInto(before[:])
	}
}

func BenchmarkR2406LootTableRoll(b *testing.B) {
	s := &Server{}
	const tableJSON = `{
		"type": "minecraft:entity",
		"pools": [
			{
				"rolls": 1,
				"entries": [
					{"type": "minecraft:item", "name": "minecraft:rotten_flesh", "weight": 10, "functions": [{"function": "minecraft:set_count", "count": {"type": "minecraft:uniform", "min": 0, "max": 2}}]},
					{"type": "minecraft:item", "name": "minecraft:iron_ingot", "weight": 2},
					{"type": "minecraft:item", "name": "minecraft:carrot", "weight": 1},
					{"type": "minecraft:item", "name": "minecraft:potato", "weight": 1}
				]
			},
			{
				"rolls": 1,
				"conditions": [{"condition": "minecraft:random_chance", "chance": 0.25}],
				"entries": [
					{"type": "minecraft:item", "name": "minecraft:bone", "weight": 3},
					{"type": "minecraft:item", "name": "minecraft:coal", "weight": 5}
				]
			}
		]
	}`
	table, err := parseLootTable([]byte(tableJSON))
	if err != nil {
		b.Fatal(fmt.Errorf("parse loot table: %w", err))
	}
	ctx := lootRollContext{KilledByPlayer: true, EntityType: "minecraft:zombie"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rollLootTable(s, table, ctx)
	}
}
