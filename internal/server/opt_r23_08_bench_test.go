package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2308BenchServer(b *testing.B) (*Server, *world.World) {
	b.Helper()
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, world.FlatGenerator{})
	if err != nil {
		b.Fatalf("newServer failed: %v", err)
	}
	w := s.worldFor(world.DimensionOverworld)
	b.Cleanup(func() { _ = w.Close() })
	return s, w
}

func r2308MustState(b *testing.B, name string) uint16 {
	b.Helper()
	st, ok := registry.BlockStateIDs[name]
	if !ok {
		b.Fatalf("missing block state %q", name)
	}
	return st
}

func BenchmarkR2308BlockDropsCommon(b *testing.B) {
	s, _ := newR2308BenchServer(b)
	states := []uint16{
		r2308MustState(b, "minecraft:stone"),
		r2308MustState(b, "minecraft:dirt"),
		r2308MustState(b, "minecraft:oak_leaves"),
		r2308MustState(b, "minecraft:short_grass"),
		r2308MustState(b, "minecraft:glass"),
		r2308MustState(b, "minecraft:gravel"),
		r2308MustState(b, "minecraft:cobblestone"),
		r2308MustState(b, "minecraft:bedrock"),
	}
	held := item.Empty()
	b.ReportAllocs()
	b.ResetTimer()
	var total int
	for i := 0; i < b.N; i++ {
		drops := s.blockDrops(states[i&7], held)
		total += len(drops)
	}
	if total == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308BlockDropsSilk(b *testing.B) {
	s, _ := newR2308BenchServer(b)
	states := []uint16{
		r2308MustState(b, "minecraft:stone"),
		r2308MustState(b, "minecraft:glass"),
		r2308MustState(b, "minecraft:oak_leaves"),
		r2308MustState(b, "minecraft:ice"),
	}
	silkID, ok := registry.EnchantmentID("minecraft:silk_touch")
	if !ok {
		b.Fatal("missing silk_touch enchantment")
	}
	pick, err := item.FromName("minecraft:diamond_pickaxe", 1)
	if err != nil {
		b.Fatalf("item.FromName: %v", err)
	}
	pick.Enchantments = []item.EnchantmentEntry{{ID: silkID, Level: 1}}
	b.ReportAllocs()
	b.ResetTimer()
	var total int
	for i := 0; i < b.N; i++ {
		drops := s.blockDrops(states[i&3], pick)
		total += len(drops)
	}
	if total == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308RemoveDoublePlantPairFastPath(b *testing.B) {
	s, w := newR2308BenchServer(b)
	stone := r2308MustState(b, "minecraft:stone")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.removeDoublePlantPair(w, world.DimensionOverworld, 0, 64, 0, stone)
	}
}

func BenchmarkR2308PrecipitationMotionBlocking(b *testing.B) {
	states := []uint16{
		world.AirBlock,
		r2308MustState(b, "minecraft:stone"),
		r2308MustState(b, "minecraft:short_grass"),
		r2308MustState(b, "minecraft:water"),
		r2308MustState(b, "minecraft:snow"),
		r2308MustState(b, "minecraft:torch"),
		r2308MustState(b, "minecraft:oak_leaves"),
		r2308MustState(b, "minecraft:dirt"),
	}
	b.ReportAllocs()
	b.ResetTimer()
	var count int
	for i := 0; i < b.N; i++ {
		if isMotionBlockingPrecipitationBlock(states[i&7]) {
			count++
		}
	}
	if count == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308PrecipitationCanDripThrough(b *testing.B) {
	states := []uint16{
		world.AirBlock,
		r2308MustState(b, "minecraft:stone"),
		r2308MustState(b, "minecraft:water"),
		r2308MustState(b, "minecraft:iron_bars"),
		r2308MustState(b, "minecraft:cauldron"),
		r2308MustState(b, "minecraft:glass"),
		r2308MustState(b, "minecraft:torch"),
		r2308MustState(b, "minecraft:dirt"),
	}
	b.ReportAllocs()
	b.ResetTimer()
	var count int
	for i := 0; i < b.N; i++ {
		if canDripThroughState(states[i&7]) {
			count++
		}
	}
	if count == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308SculkVibrationOccluded(b *testing.B) {
	s, w := newR2308BenchServer(b)
	stone := r2308MustState(b, "minecraft:stone")
	for x := 0; x <= 12; x++ {
		w.SetBlock(x, 64, 0, stone)
	}
	w.SetBlock(6, 64, 0, world.AirBlock)
	b.ReportAllocs()
	b.ResetTimer()
	var occluded int
	for i := 0; i < b.N; i++ {
		if s.sculkVibrationOccluded(w, 0.5, 64.5, 0.5, 11.5, 64.5, 0.5) {
			occluded++
		}
	}
	if occluded == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308PistonIsPushable(b *testing.B) {
	s, w := newR2308BenchServer(b)
	states := []uint16{
		r2308MustState(b, "minecraft:stone"),
		r2308MustState(b, "minecraft:dirt"),
		r2308MustState(b, "minecraft:obsidian"),
		r2308MustState(b, "minecraft:chest"),
	}
	pos := [3]int{0, 64, 0}
	b.ReportAllocs()
	b.ResetTimer()
	var okCount int
	for i := 0; i < b.N; i++ {
		if s.pistonIsPushable(w, states[i&3], pos, "east", false, "east") {
			okCount++
		}
	}
	if okCount == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308CropRandomTick(b *testing.B) {
	s, w := newR2308BenchServer(b)
	wheat := r2308MustState(b, "minecraft:wheat")
	farmland := r2308MustState(b, "minecraft:farmland")
	w.SetBlock(0, 63, 0, farmland)
	w.SetBlock(0, 64, 0, wheat)
	b.ReportAllocs()
	b.ResetTimer()
	var grown int
	for i := 0; i < b.N; i++ {
		if _, ok := s.cropRandomTick(w, 0, 64, 0, wheat); ok {
			grown++
		}
	}
	if grown == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2308NetherWartRandomTick(b *testing.B) {
	s, _ := newR2308BenchServer(b)
	wart := r2308MustState(b, "minecraft:nether_wart")
	b.ReportAllocs()
	b.ResetTimer()
	var grown int
	for i := 0; i < b.N; i++ {
		if _, ok := s.netherWartRandomTick(wart); ok {
			grown++
		}
	}
	if grown == -1 {
		b.Fatal("unreachable")
	}
}
