package vanilla

import "testing"

func BenchmarkR1504BuildMineshaft(b *testing.B) {
	rt, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	def := structureDefinition{MineshaftType: "normal"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := rt.buildMineshaft(12345+int64(i&7), 0, 0, def, nil)
		if start == nil || len(start.pieces) == 0 {
			b.Fatal("empty mineshaft")
		}
	}
}

func BenchmarkR1504BuildStronghold(b *testing.B) {
	rt, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := rt.buildStronghold(12345+int64(i&3), 64, 64, nil)
		if start == nil || len(start.pieces) == 0 {
			b.Fatal("empty stronghold")
		}
	}
}

func BenchmarkR1504ShuffledPoolElements(b *testing.B) {
	rt := &structureRuntime{
		pools: map[string]*templatePool{
			"minecraft:test_pool": {
				Elements: []templatePoolElement{
					{Weight: 4, Element: templatePoolElementDef{Type: "minecraft:single_pool_element", Location: "minecraft:a"}},
					{Weight: 3, Element: templatePoolElementDef{Type: "minecraft:single_pool_element", Location: "minecraft:b"}},
					{Weight: 2, Element: templatePoolElementDef{Type: "minecraft:single_pool_element", Location: "minecraft:c"}},
					{Weight: 1, Element: templatePoolElementDef{Type: "minecraft:empty_pool_element"}},
				},
			},
		},
	}
	rng := newLegacyRandom(42)
	var buf [16]templatePoolElementDef
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out := rt.r1504AppendShuffledPoolElements(buf[:0], "minecraft:test_pool", rng)
		if len(out) != 10 {
			b.Fatalf("unexpected len %d", len(out))
		}
	}
}

func BenchmarkR1504MaxPoolHeight(b *testing.B) {
	rt := &structureRuntime{
		pools: map[string]*templatePool{
			"minecraft:test_pool": {
				Elements: []templatePoolElement{
					{Weight: 1, Element: templatePoolElementDef{Type: "minecraft:feature_pool_element", Feature: "minecraft:oak"}},
				},
			},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if h := rt.maxPoolHeight("minecraft:test_pool"); h != 1 {
			b.Fatalf("unexpected height %d", h)
		}
	}
}

func BenchmarkR1504FinishTreePlacement(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	logID := internBlock(SurfaceBlock{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "y"}})
	leafID := internBlock(SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "7", "persistent": "false", "waterlogged": "false"}})
	logs := make([]featurePosition, 0, 5)
	for y := 64; y < 69; y++ {
		chunk.SetBlockID(8, y, 8, logID)
		logs = append(logs, featurePosition{8, y, 8})
	}
	leaves := make([]featurePosition, 0, 64)
	for y := 67; y <= 70; y++ {
		r := 2
		if y == 70 {
			r = 1
		}
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				if dx == 0 && dz == 0 && y < 69 {
					continue
				}
				chunk.SetBlockID(8+dx, y, 8+dz, leafID)
				leaves = append(leaves, featurePosition{8 + dx, y, 8 + dz})
			}
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		finishTreePlacement(chunk, nil, logs, leaves, nil)
	}
}
