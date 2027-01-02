package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2405BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatalf("world.Open: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	// Ensure chunks around origin are loaded.
	for cx := -2; cx <= 2; cx++ {
		for cz := -2; cz <= 2; cz++ {
			if _, err := w.Chunk(cx, cz); err != nil {
				b.Fatalf("load chunk (%d,%d): %v", cx, cz, err)
			}
		}
	}
	s := &Server{
		worlds: map[world.Dimension]*world.World{world.DimensionOverworld: w},
	}
	cache := [3]*world.World{world.DimensionOverworld: w}
	s.worldsCache.Store(&cache)
	return s, w
}

func BenchmarkR2405FluidGetSpread(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		b.Fatal("water source state missing")
	}
	// Build flat stone platform at y=63, water source at (0,64,0), hole at (3,63,0).
	for x := -6; x <= 6; x++ {
		for z := -6; z <= 6; z++ {
			w.SetBlockLoaded(x, 63, z, stone)
			w.SetBlockLoaded(x, 64, z, world.AirBlock)
		}
	}
	w.SetBlockLoaded(3, 63, 0, world.AirBlock)
	w.SetBlockLoaded(0, 64, 0, water)
	info, _ := fluidInfoOf(water)
	var buf [4]fluidSpreadEntry
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.fluidGetSpreadInto(w, world.DimensionOverworld, [3]int{0, 64, 0}, water, info, buf[:0])
	}
}

func BenchmarkR2405FluidShouldSpreadLava(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		b.Fatal("lava source state missing")
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				w.SetBlockLoaded(dx, 64+dy, dz, stone)
			}
		}
	}
	w.SetBlockLoaded(0, 64, 0, lava)
	info, _ := fluidInfoOf(lava)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.fluidShouldSpread(w, world.DimensionOverworld, [3]int{0, 64, 0}, lava, info)
	}
}

func BenchmarkR2405FluidFlowVector(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	water, _ := fluidFlowingState(waterBlockName, 6)
	waterNext, _ := fluidFlowingState(waterBlockName, 5)
	for x := -2; x <= 2; x++ {
		for z := -2; z <= 2; z++ {
			w.SetBlockLoaded(x, 63, z, stone)
			w.SetBlockLoaded(x, 64, z, world.AirBlock)
		}
	}
	w.SetBlockLoaded(0, 64, 0, water)
	w.SetBlockLoaded(1, 64, 0, waterNext)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = s.fluidFlowVector(w, [3]int{0, 64, 0})
	}
}

func BenchmarkR2405DecayLeavesAround(b *testing.B) {
	s, w := newR2405BenchServer(b)
	oakLog := registry.BlockStateIDs["minecraft:oak_log"]
	oakLeaves := registry.BlockStateIDs["minecraft:oak_leaves"]
	// Clear canopy area and place a dense natural leaf cluster supported by logs at edge.
	for x := -8; x <= 8; x++ {
		for y := 60; y <= 76; y++ {
			for z := -8; z <= 8; z++ {
				w.SetBlockLoaded(x, y, z, world.AirBlock)
			}
		}
	}
	for y := 62; y <= 68; y++ {
		w.SetBlockLoaded(2, y, 0, oakLog)
		w.SetBlockLoaded(-2, y, 0, oakLog)
	}
	for x := -4; x <= 4; x++ {
		for y := 64; y <= 68; y++ {
			for z := -4; z <= 4; z++ {
				if (x == 2 || x == -2) && z == 0 {
					continue
				}
				w.SetBlockLoaded(x, y, z, oakLeaves)
			}
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.decayLeavesAround(world.DimensionOverworld, w, 0, 66, 0, oakLog)
	}
}

func BenchmarkR2405TriggerBigDripleafTiltNonLeaf(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				w.SetBlockLoaded(x, 64+y, z, stone)
			}
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.triggerBigDripleafTilt(world.DimensionOverworld, [3]int{0, 64, 0})
	}
}

func BenchmarkR2405SpreadDirtTargetMiss(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlockLoaded(0, 64, 0, stone)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.spreadDirtTarget(w, world.DimensionOverworld, grassBlockName, 0, 64, 0)
	}
}

func BenchmarkR2405FireTickUnfueled(b *testing.B) {
	s, w := newR2405BenchServer(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	fireState, ok := fireStateForAge(fireBlockName, 1)
	if !ok {
		b.Fatal("fire state missing")
	}
	for x := -3; x <= 3; x++ {
		for y := -3; y <= 5; y++ {
			for z := -3; z <= 3; z++ {
				w.SetBlockLoaded(x, 64+y, z, world.AirBlock)
			}
		}
	}
	w.SetBlockLoaded(0, 63, 0, stone)
	w.SetBlockLoaded(0, 64, 0, fireState)
	tbl := r1607FireTables()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		w.SetBlockLoaded(0, 64, 0, fireState)
		s.r1607FireTickBodyAge(w, world.DimensionOverworld, [3]int{0, 64, 0}, 1, tbl)
	}
}
