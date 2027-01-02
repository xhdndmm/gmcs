//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR2104MobCanBreatheUnderwater(b *testing.B) {
	skeletonID, _ := registry.StaticEntryID("minecraft:entity_type", "minecraft:skeleton")
	zombieID, _ := registry.StaticEntryID("minecraft:entity_type", "minecraft:zombie")
	mobs := []*mob{
		{Kind: mobSkeleton, TypeID: skeletonID},
		{Kind: mobZombie, TypeID: zombieID},
	}
	r1706InitFireCaches()
	b.ReportAllocs()
	b.ResetTimer()
	var count int
	for i := 0; i < b.N; i++ {
		if mobCanBreatheUnderwater(mobs[i&1]) {
			count++
		}
	}
	_ = count
}

func BenchmarkR2104ItemHazardAndFireResistant(b *testing.B) {
	s := &Server{}
	lavaState := registry.BlockStateIDs["minecraft:lava"]
	netherite, _ := item.FromName("minecraft:netherite_ingot", 1)
	_ = r2104ItemBlockFlags()
	_ = r2104FireResistantItems()
	b.ReportAllocs()
	b.ResetTimer()
	var destroyed int
	for i := 0; i < b.N; i++ {
		if s.itemDestroyedByHazard(lavaState, netherite) {
			destroyed++
		}
	}
	_ = destroyed
}

func BenchmarkR2104MinecartRailAt(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	railState := registry.BlockStateIDs["minecraft:rail"]
	w.SetBlock(0, 64, 0, railState)
	v := &vehicle{
		ID:       1,
		Kind:     vehicleMinecart,
		Dim:      world.DimensionOverworld,
		X:        0.5,
		Y:        64.0625,
		Z:        0.5,
		OnGround: true,
	}
	_ = r1704RailTable()
	b.ReportAllocs()
	b.ResetTimer()
	var hits int
	for i := 0; i < b.N; i++ {
		if _, ok := s.minecartRailAt(w, v); ok {
			hits++
		}
	}
	_ = hits
}

func BenchmarkR2104BoatIceFlags(b *testing.B) {
	iceState := registry.BlockStateIDs["minecraft:blue_ice"]
	flags := r2104BoatIceFlags()
	b.ReportAllocs()
	b.ResetTimer()
	var sum uint8
	for i := 0; i < b.N; i++ {
		sum += flags[iceState]
	}
	_ = sum
}
