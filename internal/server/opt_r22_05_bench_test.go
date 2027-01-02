//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var (
	r2205BenchBoolSink   bool
	r2205BenchUint16Sink uint16
	r2205BenchUint8Sink  uint8
	r2205BenchIntSink    int
)

func r2205BenchWorld(b *testing.B) (*Server, *world.World) {
	b.Helper()
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatalf("world.Open: %v", err)
	}
	b.Cleanup(func() { _ = w.Close() })
	s := &Server{
		worlds: map[world.Dimension]*world.World{world.DimensionOverworld: w},
	}
	cache := [3]*world.World{world.DimensionOverworld: w}
	s.worldsCache.Store(&cache)
	return s, w
}

func BenchmarkR2205FallingStateIsFree(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	water := registry.BlockStateIDs["minecraft:water"]
	grass := registry.BlockStateIDs["minecraft:short_grass"]
	states := [...]uint16{world.AirBlock, stone, water, grass}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = fallingStateIsFree(states[i&3])
	}
	r2205BenchBoolSink = sink
}

func BenchmarkR2205DegradeFallingAnvil(b *testing.B) {
	s := &Server{}
	anvil := registry.BlockStateIDs["minecraft:anvil"]
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		next, _, _ := s.degradeFallingAnvilState(anvil)
		sink = next
	}
	r2205BenchUint16Sink = sink
}

func BenchmarkR2205RailCanSurvive(b *testing.B) {
	s, w := r2205BenchWorld(b)
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 63, 0, stone)
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = s.railCanSurvive(w, 0, 64, 0)
	}
	r2205BenchBoolSink = sink
}

func BenchmarkR2205DesiredRailShapeIndex(b *testing.B) {
	_, w := r2205BenchWorld(b)
	rail := registry.BlockStateIDs["minecraft:rail"]
	w.SetBlock(0, 64, -1, rail)
	w.SetBlock(1, 64, 0, rail)
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		sink = desiredRailShapeIndex(w, 0, 64, 0)
	}
	r2205BenchUint8Sink = sink
}

func BenchmarkR2205FindLightningRodEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		_, _, _, sink = s.findLightningRod(world.DimensionOverworld, 0, 64, 0)
	}
	r2205BenchBoolSink = sink
}

func BenchmarkR2205FluidReplaceable(b *testing.B) {
	s := &Server{}
	stone := registry.BlockStateIDs["minecraft:stone"]
	grass := registry.BlockStateIDs["minecraft:short_grass"]
	water := registry.BlockStateIDs["minecraft:water"]
	states := [...]uint16{world.AirBlock, stone, grass, water}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = s.fluidReplaceable(states[i&3])
	}
	r2205BenchBoolSink = sink
}

func BenchmarkR2205RedstoneWireStateFor(b *testing.B) {
	s, w := r2205BenchWorld(b)
	wire := registry.BlockStateIDs[wireName]
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 63, 0, stone)
	w.SetBlock(1, 64, 0, wire)
	w.SetBlock(-1, 64, 0, wire)
	w.SetBlock(0, 64, 1, wire)
	pos := [3]int{0, 64, 0}
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		sink = s.wireStateFor(w, pos, i&15)
	}
	r2205BenchUint16Sink = sink
}

func BenchmarkR2205RedstoneBlockPriority(b *testing.B) {
	s, w := r2205BenchWorld(b)
	torch := registry.BlockStateIDs[redstoneTorchName]
	stone := registry.BlockStateIDs["minecraft:stone"]
	w.SetBlock(0, 64, 0, torch)
	w.SetBlock(1, 64, 0, stone)
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		sink += s.redstoneBlockPriority(world.DimensionOverworld, [3]int{i & 1, 64, 0})
	}
	r2205BenchIntSink = sink
}
