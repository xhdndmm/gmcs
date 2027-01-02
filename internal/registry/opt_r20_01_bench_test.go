package registry

import "testing"

func BenchmarkR2001FireFlammability(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = FireFlammability(uint16(i))
	}
}

func BenchmarkR2001ItemCombatStat(b *testing.B) {
	id, ok := ItemIDs["minecraft:diamond_sword"]
	if !ok {
		id = 1
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = ItemCombatStat(id)
	}
}

func BenchmarkR2001ItemAttackDamage(b *testing.B) {
	id, ok := ItemIDs["minecraft:diamond_sword"]
	if !ok {
		id = 1
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ItemAttackDamage(id)
	}
}

func BenchmarkR2001ItemAttackSpeed(b *testing.B) {
	id, ok := ItemIDs["minecraft:diamond_sword"]
	if !ok {
		id = 1
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ItemAttackSpeed(id)
	}
}
