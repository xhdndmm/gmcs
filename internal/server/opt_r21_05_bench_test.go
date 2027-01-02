//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

func BenchmarkR2105_MobDoorAtMiss(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 63, 8, world.StoneBlock)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = s.mobDoorAt(w, 8, 8, 64)
	}
}

func BenchmarkR2105_MobFenceGateAtMiss(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 63, 8, world.StoneBlock)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = s.mobFenceGateAt(w, 8, 8, 64)
	}
}

func BenchmarkR2105_MobTrapdoorAtMiss(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 64, 8, world.AirBlock)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = s.mobTrapdoorAt(w, 8, 8, 64, 2)
	}
}

func BenchmarkR2105_WaterBodyAt(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 63, 8, world.StoneBlock)
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = s.waterBodyAt(w, 8.5, 64.2, 8.5)
	}
	if sink {
		b.Fatal("unexpected water")
	}
}

func BenchmarkR2105_MobOnStandableGround(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 63, 8, world.StoneBlock)
	w.SetBlock(8, 64, 8, world.AirBlock)
	w.SetBlock(8, 65, 8, world.AirBlock)
	m := &mob{X: 8.5, Y: 64.0, Z: 8.5}
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = mobOnStandableGround(w, m)
	}
	if !sink {
		b.Fatal("expected standable ground")
	}
}

func BenchmarkR2105_MobNodeClear(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlock(8, 64, 8, world.AirBlock)
	w.SetBlock(8, 65, 8, world.AirBlock)
	var sink bool
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = s.mobNodeClear(w, 8, 64, 8, mobZombie)
	}
	if !sink {
		b.Fatal("expected clear node")
	}
}

func BenchmarkR2105_PickSpawnKind(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.pickSpawnKind(world.DimensionOverworld, true)
	}
}

func BenchmarkR2105_PickAquaticKindForBiome(b *testing.B) {
	s := newTestHeadlessServer(b, 42)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.pickAquaticKindForBiome("minecraft:ocean", true)
	}
}

func BenchmarkR2105_CatCollarColorForStack(b *testing.B) {
	dye, err := item.FromName("minecraft:red_dye", 1)
	if err != nil {
		b.Fatalf("FromName red_dye: %v", err)
	}
	var sink uint8
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, ok := catCollarColorForStack(dye)
		if !ok {
			b.Fatal("expected dye match")
		}
		sink += c
	}
	if sink == 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2105_MobSaddleEquipmentPacket(b *testing.B) {
	var sink int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(mobSaddleEquipmentPacket(1))
	}
	if sink == 0 {
		b.Fatal("expected packet bytes")
	}
}
