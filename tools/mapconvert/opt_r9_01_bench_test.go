package main

import (
	"path/filepath"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func makeBenchChunk(dim world.Dimension) *world.Chunk {
	chunk := world.NewChunkDim(3, -2, dim)
	stone, _ := registry.BlockStateID("minecraft:stone")
	dirt, _ := registry.BlockStateID("minecraft:dirt")
	grass, _ := registry.BlockStateID("minecraft:grass_block")
	oakLog, _ := registry.BlockStateID("minecraft:oak_log")
	for y := 0; y < 32; y++ {
		state := stone
		if y == 30 {
			state = dirt
		} else if y == 31 {
			state = grass
		}
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				if (x+z)%7 == 0 && y == 31 {
					chunk.SetBlockState(x, y, z, oakLog)
				} else {
					chunk.SetBlockState(x, y, z, state)
				}
			}
		}
	}
	var grid [16]uint16
	plains := plainsBiomeID()
	for i := range grid {
		grid[i] = plains
	}
	chunk.SetBiomeGrid(grid)
	return chunk
}

func BenchmarkOptR901_BuildVanillaChunk(b *testing.B) {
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

func BenchmarkOptR901_EncodeNBT(b *testing.B) {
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

func BenchmarkOptR901_DecodeNBT(b *testing.B) {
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

func BenchmarkOptR901_ConvertVanillaChunk(b *testing.B) {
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

func BenchmarkOptR901_RegionRoundTrip(b *testing.B) {
	chunk := makeBenchChunk(world.DimensionOverworld)
	root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
	if err != nil {
		b.Fatal(err)
	}
	raw, err := encodeNBT(root)
	if err != nil {
		b.Fatal(err)
	}
	payloads := make(map[int][]byte, 8)
	for i := 0; i < 8; i++ {
		payloads[i] = raw
	}
	path := filepath.Join(b.TempDir(), "r.0.0.mca")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeRegion(path, payloads); err != nil {
			b.Fatal(err)
		}
		got, err := readRegion(path)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(payloads) {
			b.Fatalf("got %d chunks, want %d", len(got), len(payloads))
		}
	}
}

func BenchmarkOptR901_EncodePalette(b *testing.B) {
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
