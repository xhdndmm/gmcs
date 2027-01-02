package registry

import "testing"

func BenchmarkR1901DefaultSpearWeaponProfile(b *testing.B) {
	id, ok := ItemIDs["minecraft:diamond_spear"]
	if !ok {
		id = 1
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink SpearWeaponProfile
	for i := 0; i < b.N; i++ {
		sink, _ = DefaultSpearWeaponProfile(id)
	}
	_ = sink
}

func BenchmarkR1901FuelBurnTicks(b *testing.B) {
	coalID, ok := ItemIDs["minecraft:coal"]
	if !ok {
		coalID = 1
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink int32
	for i := 0; i < b.N; i++ {
		sink += FuelBurnTicks(coalID)
	}
	_ = sink
}
