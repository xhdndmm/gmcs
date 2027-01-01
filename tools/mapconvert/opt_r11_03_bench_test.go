package main

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR1103_BuildVanillaChunk(b *testing.B) {
	chunk := makeBenchChunk(world.DimensionOverworld)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
		if err != nil {
			b.Fatal(err)
		}
		if root == nil {
			b.Fatal("nil root")
		}
	}
}

func BenchmarkOptR1103_EncodeNBT(b *testing.B) {
	chunk := makeBenchChunk(world.DimensionOverworld)
	root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw, err := encodeNBT(root)
		if err != nil {
			b.Fatal(err)
		}
		if len(raw) == 0 {
			b.Fatal("empty nbt")
		}
	}
}

func BenchmarkOptR1103_DecodeNBT(b *testing.B) {
	chunk := makeBenchChunk(world.DimensionOverworld)
	root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
	if err != nil {
		b.Fatal(err)
	}
	raw, err := encodeNBT(root)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decoded, err := decodeNBT(raw)
		if err != nil {
			b.Fatal(err)
		}
		if decoded == nil {
			b.Fatal("nil decoded")
		}
	}
}

func BenchmarkOptR1103_EncodePalette4(b *testing.B) {
	states := make([]uint16, 4096)
	stone, _ := registry.BlockStateID("minecraft:stone")
	dirt, _ := registry.BlockStateID("minecraft:dirt")
	grass, _ := registry.BlockStateID("minecraft:grass_block")
	oakLog, _ := registry.BlockStateID("minecraft:oak_log")
	for i := range states {
		switch i & 3 {
		case 0:
			states[i] = stone
		case 1:
			states[i] = dirt
		case 2:
			states[i] = grass
		case 3:
			states[i] = oakLog
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		palette, data := encodePalette(states, 4)
		if len(palette) != 4 || len(data) == 0 {
			b.Fatalf("unexpected palette/data: %d/%d", len(palette), len(data))
		}
	}
}

func BenchmarkOptR1103_EncodePalette32(b *testing.B) {
	states := make([]uint16, 4096)
	names := []string{
		"minecraft:stone", "minecraft:dirt", "minecraft:grass_block", "minecraft:oak_log",
		"minecraft:granite", "minecraft:diorite", "minecraft:andesite", "minecraft:cobblestone",
		"minecraft:sand", "minecraft:gravel", "minecraft:clay", "minecraft:oak_planks",
		"minecraft:spruce_planks", "minecraft:birch_planks", "minecraft:jungle_planks", "minecraft:acacia_planks",
		"minecraft:dark_oak_planks", "minecraft:coal_ore", "minecraft:iron_ore", "minecraft:copper_ore",
		"minecraft:gold_ore", "minecraft:redstone_ore", "minecraft:emerald_ore", "minecraft:lapis_ore",
		"minecraft:diamond_ore", "minecraft:deepslate", "minecraft:tuff", "minecraft:calcite",
		"minecraft:bedrock", "minecraft:water", "minecraft:lava", "minecraft:air",
	}
	ids := make([]uint16, len(names))
	for i, n := range names {
		ids[i], _ = registry.BlockStateID(n)
	}
	for i := range states {
		states[i] = ids[i%len(ids)]
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		palette, data := encodePalette(states, 4)
		if len(palette) == 0 || len(data) == 0 {
			b.Fatalf("unexpected palette/data: %d/%d", len(palette), len(data))
		}
	}
}

func BenchmarkOptR1103_PackIndices(b *testing.B) {
	indices := make([]uint16, 4096)
	for i := range indices {
		indices[i] = uint16(i & 15)
	}
	b.Run("4bit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			out := packIndices(indices, 4)
			if len(out) != 256 {
				b.Fatal("unexpected len")
			}
		}
	})
	b.Run("5bit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			out := packIndices(indices, 5)
			if len(out) != 342 {
				b.Fatal("unexpected len")
			}
		}
	})
}

func BenchmarkOptR1103_DecodeVanillaChunk(b *testing.B) {
	chunk := makeBenchChunk(world.DimensionOverworld)
	root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
	if err != nil {
		b.Fatal(err)
	}
	raw, err := encodeNBT(root)
	if err != nil {
		b.Fatal(err)
	}
	decoded, err := decodeNBT(raw)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := convertVanillaChunk(decoded, world.DimensionOverworld)
		if err != nil {
			b.Fatal(err)
		}
		if c == nil {
			b.Fatal("nil chunk")
		}
	}
}

func BenchmarkOptR1103_SignTextNBT(b *testing.B) {
	lines := [4]string{"Hello world", "Line 2 \"quoted\"", "Line 3", ""}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := signTextNBT(lines)
		if c == nil {
			b.Fatal("nil")
		}
	}
}
