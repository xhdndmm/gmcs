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

func newOptR804TestServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = srv.closeWorlds() })
	w := srv.testWorld()
	w.SetBlock(8, 64, 8, world.AirBlock)
	return srv, w
}

func BenchmarkOptR804_SpawnerPredicates(b *testing.B) {
	carved := registry.BlockStateIDs["minecraft:carved_pumpkin"]
	iron := registry.BlockStateIDs["minecraft:iron_block"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, carved, iron}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		sink = sink != isIronGolemBuildPumpkinState(st)
		sink = sink != isIronGolemBuildBodyState(st)
	}
	_ = sink
}

func BenchmarkOptR804_RailDesiredShape(b *testing.B) {
	_, w := newOptR804TestServer(b)
	rail := registry.BlockStateIDs["minecraft:rail"]
	x, y, z := 8, 64, 8
	w.SetBlock(x, y, z, rail)
	w.SetBlock(x, y, z-1, rail)
	w.SetBlock(x+1, y, z, rail)
	b.ReportAllocs()
	b.ResetTimer()
	var sink string
	for i := 0; i < b.N; i++ {
		sink = desiredRailShape(w, x, y, z)
	}
	_ = sink
}

func BenchmarkOptR804_RailStatePredicates(b *testing.B) {
	rail := registry.BlockStateIDs["minecraft:rail"]
	powered := registry.BlockStateIDs["minecraft:powered_rail"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, rail, powered}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = sink != isRailState(states[i&3])
	}
	_ = sink
}

func BenchmarkOptR804_CopperOxidationTarget(b *testing.B) {
	srv, w := newOptR804TestServer(b)
	copper := registry.BlockStateIDs["minecraft:copper_block"]
	key := containerKey{dim: world.DimensionOverworld, x: 8, y: 64, z: 8}
	w.SetBlock(key.x, key.y, key.z, copper)
	w.SetBlock(key.x+1, key.y, key.z, copper)
	w.SetBlock(key.x-1, key.y, key.z, registry.BlockStateIDs["minecraft:exposed_copper"])
	// 找到一个让基础概率判定稳定通过并进入 9x9x9 邻域扫描的种子。
	var seed uint64
	for cand := uint64(0); cand < 10000; cand++ {
		srv.randState.Store(cand)
		if srv.nextRandomFloat24() < copperOxidationBaseChance {
			seed = cand
			break
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		srv.randState.Store(seed)
		_, ok := srv.copperOxidationTarget(w, key, "minecraft:copper_block")
		sink = sink != ok
	}
	_ = sink
}

func BenchmarkOptR804_CoralPredicates(b *testing.B) {
	coral := registry.BlockStateIDs["minecraft:tube_coral_block"]
	dead := registry.BlockStateIDs["minecraft:dead_tube_coral_block"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, coral, dead}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		_, ok := coralNameOfState(states[i&3])
		sink = sink != ok
	}
	_ = sink
}

func BenchmarkOptR804_CandleCakeLitOf(b *testing.B) {
	cake := registry.BlockStateIDs["minecraft:candle_cake"]
	redCake := registry.BlockStateIDs["minecraft:red_candle_cake"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, cake, redCake}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		lit, ok := candleCakeLitOf(states[i&3])
		sink = sink != (lit && ok)
	}
	_ = sink
}

func BenchmarkOptR804_MossBoneMeal(b *testing.B) {
	srv, w := newOptR804TestServer(b)
	moss := registry.BlockStateIDs["minecraft:moss_block"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	pos := [3]int{8, 64, 8}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for dx := -3; dx <= 3; dx++ {
			for dz := -3; dz <= 3; dz++ {
				w.SetBlock(pos[0]+dx, pos[1], pos[2]+dz, stone)
				w.SetBlock(pos[0]+dx, pos[1]+1, pos[2]+dz, world.AirBlock)
				w.SetBlock(pos[0]+dx, pos[1]+2, pos[2]+dz, world.AirBlock)
			}
		}
		w.SetBlock(pos[0], pos[1], pos[2], moss)
		_ = srv.applyMossBoneMeal(w, world.DimensionOverworld, pos)
	}
}

func BenchmarkOptR804_ComposterStateOps(b *testing.B) {
	comp := registry.BlockStateIDs["minecraft:composter"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, comp, comp}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		if isComposterState(st) {
			sink += composterLevelOf(st)
		}
		if next, ok := composterStateWithLevel(i % 9); ok {
			sink += int(next)
		}
	}
	_ = sink
}

func BenchmarkOptR804_RedstoneF42Bell(b *testing.B) {
	bell := registry.BlockStateIDs["minecraft:bell"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	states := []uint16{world.AirBlock, stone, bell, bell}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		st := states[i&3]
		if isBellState(st) {
			p, ok := bellStatePoweredOf(st)
			sink = sink != (p && ok)
		}
	}
	_ = sink
}

func BenchmarkOptR804_SpecialSupportAround(b *testing.B) {
	srv, w := newOptR804TestServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(8, 63, 8, stone)
	w.SetBlock(8, 65, 8, stone)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.updateSpecialSupportAround(world.DimensionOverworld, 8, 64, 8)
	}
}
