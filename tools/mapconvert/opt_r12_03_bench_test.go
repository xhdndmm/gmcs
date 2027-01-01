//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/world"
)

func makeOptR1203Payloads(count int) map[int][]byte {
	chunk := makeBenchChunk(world.DimensionOverworld)
	root, err := buildVanillaChunk(chunk, world.DimensionOverworld)
	if err != nil {
		panic(err)
	}
	raw, err := encodeNBT(root)
	if err != nil {
		panic(err)
	}
	payloads := make(map[int][]byte, count)
	for i := 0; i < count; i++ {
		cp := make([]byte, len(raw))
		copy(cp, raw)
		payloads[i*17] = cp
	}
	return payloads
}

func BenchmarkOptR1203_ReadRegion(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "r.0.0.mca")
	payloads := makeOptR1203Payloads(16)
	if err := writeRegion(path, payloads); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := readRegion(path)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(payloads) {
			b.Fatalf("got %d chunks, want %d", len(got), len(payloads))
		}
	}
}

func BenchmarkOptR1203_WriteRegion(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "r.0.0.mca")
	payloads := makeOptR1203Payloads(8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writeRegion(path, payloads); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1203_ListRegions(b *testing.B) {
	dir := b.TempDir()
	for x := -4; x <= 4; x++ {
		for z := -4; z <= 4; z++ {
			name := fmt.Sprintf("r.%d.%d.mca", x, z)
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		regions, err := listRegions(dir)
		if err != nil {
			b.Fatal(err)
		}
		if len(regions) != 81 {
			b.Fatalf("got %d regions, want 81", len(regions))
		}
	}
}

func BenchmarkOptR1203_ZlibCompress(b *testing.B) {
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
		out, err := zlibCompress(raw)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) == 0 {
			b.Fatal("empty compressed output")
		}
	}
}
