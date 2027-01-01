package world

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world/vanilla"
)

func BenchmarkOptR702_BlockEntityFromVanilla(b *testing.B) {
	entities := []vanilla.GeneratedBlockEntity{
		{
			Type: "minecraft:chest",
			Items: []vanilla.GeneratedItem{
				{Name: "minecraft:diamond", Count: 3},
				{Name: "minecraft:iron_ingot", Count: 12},
				{Name: "minecraft:bread", Count: 5},
			},
		},
		{
			Type:      "minecraft:oak_sign",
			FrontText: [4]string{"line1", "line2", "", ""},
		},
		{
			Type: "minecraft:bee_nest",
			Bees: []vanilla.GeneratedBee{
				{TicksInHive: 100, MinTicksInHive: 2400},
				{TicksInHive: 200, MinTicksInHive: 2400},
			},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = BlockEntityFromVanilla(entities[i%len(entities)])
	}
}

func BenchmarkOptR702_VanillaChunkSnapshot(b *testing.B) {
	stoneState := registry.BlockStateIDs["minecraft:stone"]
	dirtState := registry.BlockStateIDs["minecraft:dirt"]
	chunk := NewChunk(0, 0)
	// Fill 4 sections with typical runs of stone and dirt.
	for sec := 0; sec < 4; sec++ {
		baseY := WorldMinY + sec*SectionSize
		state := stoneState
		if sec == 3 {
			state = dirtState
		}
		for y := 0; y < SectionSize; y++ {
			for z := 0; z < SectionSize; z++ {
				for x := 0; x < SectionSize; x++ {
					chunk.SetBlockState(x, baseY+y, z, state)
				}
			}
		}
	}
	w := &World{chunks: map[ChunkPos]*Chunk{{X: 0, Z: 0}: chunk}}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		snap, ok := w.VanillaChunkSnapshot(0, 0)
		if !ok {
			b.Fatal("expected snapshot")
		}
		snap.Release()
	}
}
