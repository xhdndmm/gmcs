//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

func BenchmarkOptR704_TemplateEntitySNBT(b *testing.B) {
	raw := nbtCompound{
		"id":             "minecraft:zombie",
		"pos":            []any{1.5, 64.0, -3.5},
		"Health":         float32(20),
		"IsBaby":         true,
		"Age":            int32(0),
		"LootTableSeed":  int64(1234567890123),
		"HurtTime":       int16(0),
		"CanPickUpLoot":  int8(1),
		"CustomName":     "{\"text\":\"Guard\"}",
		"special:key":    "value",
		"UUID":           []int32{1, -2, 3, -4},
		"RawBytes":       []byte{1, 2, 3, 255},
		"LongList":       []int64{10, 20, 30},
		"ArmorDropRates": []any{float32(0.085), float32(0.085), float32(0.085), float32(0.085)},
		"Brain": nbtCompound{
			"memories": nbtCompound{
				"minecraft:home": nbtCompound{
					"dimension": "minecraft:overworld",
					"pos":       []int32{10, 64, 20},
				},
			},
		},
	}
	b.ResetTimer()
	var out string
	for i := 0; i < b.N; i++ {
		out = templateEntityNBTString(raw)
	}
	_ = out
}

func BenchmarkOptR704_DataNoiseSetting(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := data.NoiseSetting("minecraft:overworld")
		if err != nil || s.Height == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR704_DataDimensionType(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := data.DimensionType("minecraft:overworld")
		if err != nil || s.Height == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR704_DataBiomeClimates(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := data.BiomeClimates()
		if len(c) == 0 {
			b.Fatal("empty climates")
		}
	}
}

func BenchmarkOptR704_PoolAliasesResolve(b *testing.B) {
	def := structureDefinition{
		PoolAliases: []poolAliasBinding{
			{
				Type:   "minecraft:direct",
				Alias:  "minecraft:a",
				Target: "minecraft:b",
			},
			{
				Type:  "minecraft:random",
				Alias: "minecraft:r1",
				Targets: []poolAliasTarget{
					{Data: "minecraft:t1", Weight: 1},
					{Data: "minecraft:t2", Weight: 3},
					{Data: "minecraft:t3", Weight: 2},
				},
			},
			{
				Type: "minecraft:random_group",
				Groups: []poolAliasGroup{
					{
						Weight: 2,
						Bindings: []poolAliasBinding{
							{Type: "minecraft:direct", Alias: "minecraft:g1", Target: "minecraft:x1"},
							{Type: "minecraft:direct", Alias: "minecraft:g2", Target: "minecraft:x2"},
						},
					},
					{
						Weight: 1,
						Bindings: []poolAliasBinding{
							{
								Type:  "minecraft:random",
								Alias: "minecraft:g1",
								Targets: []poolAliasTarget{
									{Data: "minecraft:y1", Weight: 1},
									{Data: "minecraft:y2", Weight: 1},
								},
							},
						},
					},
				},
			},
		},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(int64(i))
		m := resolveStructurePoolAliases(def, rng)
		if len(m) == 0 {
			b.Fatal("empty aliases")
		}
	}
}

func BenchmarkOptR704_MonumentSnapshotRestore(b *testing.B) {
	layout := newMonumentLayout(4321, 0, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		disk := snapshotMonument(layout)
		restored, ok := restoreMonument(*disk)
		if !ok || restored == nil {
			b.Fatal("restore failed")
		}
	}
}

func BenchmarkOptR704_MonumentPlaceChunk(b *testing.B) {
	layout := newMonumentLayout(4321, 0, 0)
	piece := structurePiece{
		name:     "minecraft:ocean_monument",
		origin:   [3]int{layout.box.minX, layout.box.minY, layout.box.minZ},
		size:     [3]int{layout.box.width(), layout.box.height(), layout.box.depth()},
		monument: layout,
	}
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(4321)
		placeMonumentPiece(chunk, piece, rng, 63)
	}
}

func BenchmarkOptR704_SpecialBlockBuilder(b *testing.B) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	planks := planksState()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var sb specialBlockBuilder
		sb.fill(0, 0, 0, 7, 3, 7, stone)
		sb.fill(1, 1, 1, 6, 2, 6, airState)
		sb.fill(0, 0, 0, 7, 0, 7, planks)
		p := sb.piece("bench", [3]int{0, 0, 0})
		if len(p.blocks) == 0 {
			b.Fatal("empty piece")
		}
	}
}

func BenchmarkOptR704_OceanRuinPlaceChunk(b *testing.B) {
	rt, err := loadStructureRuntime()
	if err != nil {
		b.Fatal(err)
	}
	tmpl, err := rt.data.ParsedTemplate("minecraft:underwater_ruin/big_warm_4")
	if err != nil || tmpl == nil {
		b.Fatal(err)
	}
	piece := structurePiece{
		name:         "minecraft:underwater_ruin/big_warm_4",
		template:     tmpl,
		templateName: "minecraft:underwater_ruin/big_warm_4",
		origin:       [3]int{0, 40, 0},
		position:     [3]int{0, 40, 0},
		size:         tmpl.Size,
		rotation:     rotateNone,
		oceanRuin: &oceanRuinPieceData{
			templateName: "minecraft:underwater_ruin/big_warm_4",
			pos:          [3]int{0, 40, 0},
			rotation:     rotateNone,
			integrity:    0.9,
			isWarm:       true,
			isLarge:      true,
			seed:         4321,
		},
	}
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(4321)
		placeOceanRuinPiece(chunk, piece, rng, 63)
	}
}
