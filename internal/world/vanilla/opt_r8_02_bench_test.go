package vanilla

import (
	"testing"
)

func BenchmarkOptR802_NoiseRegistryHit(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	reg := NewNoiseRegistry(data, 12345)
	_ = reg.Noise("minecraft:temperature")
	_ = reg.Noise("minecraft:vegetation")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if reg.Noise("minecraft:temperature") == nil {
			b.Fatal("nil noise")
		}
	}
}

func BenchmarkOptR802_StructureKey(b *testing.B) {
	name := "worldgen/structure/village_plains.json"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := structureKey(name, "worldgen/structure/", ".json")
		if len(k) == 0 {
			b.Fatal("empty key")
		}
	}
}

func BenchmarkOptR802_FillPieceBox(b *testing.B) {
	boundary := SurfaceBlock{Name: "minecraft:stone_bricks"}
	inside := SurfaceBlock{Name: "minecraft:air"}
	var placed int
	getBlock := func(x, y, z int) SurfaceBlock { return inside }
	placeBlock := func(x, y, z int, block SurfaceBlock) { placed++ }

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		placed = 0
		fillPieceBox(0, 0, 0, 15, 11, 15, boundary, inside, false, getBlock, placeBlock)
	}
}

func BenchmarkOptR802_TemplateNames(b *testing.B) {
	if _, err := TemplateNames(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		names, err := TemplateNames()
		if err != nil || len(names) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR802_StructureNames(b *testing.B) {
	if _, err := StructureNames(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		names, err := StructureNames()
		if err != nil || len(names) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR802_TemplatePoolNames(b *testing.B) {
	if _, err := TemplatePoolNames(); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		names, err := TemplatePoolNames()
		if err != nil || len(names) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR802_BlockChanges(b *testing.B) {
	writes := make([]featureWrite, 256)
	for i := range writes {
		writes[i] = featureWrite{x: i, y: 64, z: -i, block: SurfaceBlock{Name: "minecraft:stone"}}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		changes := blockChanges(writes)
		if len(changes) != 256 {
			b.Fatal("unexpected length")
		}
	}
}
