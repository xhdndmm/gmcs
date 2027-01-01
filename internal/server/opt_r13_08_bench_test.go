//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR1308_BlockSoundForState(b *testing.B) {
	srv := &Server{}
	st, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		st = 1
	}
	_, _ = srv.r1308BlockSoundForState(st)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = srv.r1308BlockSoundForState(st)
	}
}

func BenchmarkOptR1308_ContainerSoundID(b *testing.B) {
	names := []string{
		"minecraft:chest",
		"minecraft:ender_chest",
		"minecraft:barrel",
		"minecraft:white_shulker_box",
		"minecraft:copper_chest",
		"minecraft:oxidized_copper_chest",
	}
	_ = r1308FXStaticTable()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1308ContainerSoundID(names[i%len(names)], i&1 == 0)
	}
}

func BenchmarkOptR1308_SpecialBookDisplays(b *testing.B) {
	itemID := func(name string) int32 {
		id, err := registry.ItemID(name)
		if err != nil {
			return 0
		}
		return id
	}
	_ = specialBookDisplays(itemID)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = specialBookDisplays(itemID)
	}
}

func BenchmarkOptR1308_MovingPistonBlockState(b *testing.B) {
	srv := &Server{}
	facings := []string{"north", "south", "east", "west", "up", "down"}
	_ = srv.movingPistonBlockState("north", false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.movingPistonBlockState(facings[i%len(facings)], i&1 == 0)
	}
}

func BenchmarkOptR1308_LookupCandleLitMiss(b *testing.B) {
	_, _ = r1308LookupCandleLit(1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1308LookupCandleLit(1)
	}
}

func BenchmarkOptR1308_RespawnAnchorCharges(b *testing.B) {
	t := respawnAnchorTable()
	st := t.states[2]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1308RespawnAnchorCharges(t, st)
	}
}

func BenchmarkOptR1308_ThrowDirection(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		x, y, z := r1308ThrowDirection(float32(i%360), float32((i%180)-90))
		sink += x + y + z
	}
	_ = sink
}

func BenchmarkOptR1308_EndermanTeleportPacket(b *testing.B) {
	_ = endermanTeleportParticlePacketF45(0, 64, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = endermanTeleportParticlePacketF45(float64(i&63), 64, float64(i&31))
	}
}

func BenchmarkOptR1308_SnowballHitParticle(b *testing.B) {
	_, _ = snowballHitParticleF45(world.DimensionOverworld, 0, 64, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = snowballHitParticleF45(world.DimensionOverworld, float64(i&63), 64, float64(i&31))
	}
}
