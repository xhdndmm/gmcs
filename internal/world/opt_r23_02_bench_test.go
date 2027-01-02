//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"path/filepath"
	"testing"

	"gmcs/internal/registry"
)

func newR2302BenchWorld(b *testing.B) *World {
	b.Helper()
	w := &World{
		chunks: make(map[ChunkPos]*Chunk),
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok || stone == AirBlock {
		stone = 1
	}
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok || dirt == AirBlock {
		dirt = stone
	}
	grass, ok := registry.BlockStateIDs["minecraft:grass_block"]
	if !ok || grass == AirBlock {
		grass = stone
	}
	fence, ok := registry.BlockStateIDs["minecraft:oak_fence"]
	if !ok || fence == AirBlock {
		fence = stone
	}
	for cx := -1; cx <= 1; cx++ {
		for cz := -1; cz <= 1; cz++ {
			c := NewChunk(cx, cz)
			for x := 0; x < SectionSize; x++ {
				for z := 0; z < SectionSize; z++ {
					for y := 0; y < 60; y++ {
						c.SetBlockState(x, y, z, stone)
					}
					for y := 60; y < 63; y++ {
						c.SetBlockState(x, y, z, dirt)
					}
					c.SetBlockState(x, 63, z, grass)
				}
			}
			// Place a few fences and a wall pillar in chunk (0,0) for mixed-shape tests.
			if cx == 0 && cz == 0 {
				c.SetBlockState(4, 64, 4, fence)
				c.SetBlockState(4, 64, 5, fence)
				c.SetBlockState(8, 64, 8, stone)
				c.SetBlockState(8, 65, 8, stone)
			}
			w.chunks[ChunkPos{X: cx, Z: cz}] = c
		}
	}
	return w
}

func BenchmarkR2302CollidesClear(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 1.7, MinY: 64.0, MinZ: 1.7, MaxX: 2.3, MaxY: 65.8, MaxZ: 2.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if w.Collides(box) {
			b.Fatal("unexpected collision")
		}
	}
}

func BenchmarkR2302CollidesUniformClear(b *testing.B) {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok || stone == AirBlock {
		stone = 1
	}
	c := NewChunk(0, 0)
	// Fill section containing y=48..63 uniformly with stone.
	si, _ := SectionIndex(63)
	c.sections[si] = &section{
		storage: sectionStorage{bits: 0, uniform: stone},
		nonAir:  SectionVolume,
	}
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	box := Box{MinX: 4.7, MinY: 64.0, MinZ: 4.7, MaxX: 5.3, MaxY: 65.8, MaxZ: 5.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if w.Collides(box) {
			b.Fatal("unexpected collision")
		}
	}
}

func BenchmarkR2302CollidesHit(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 7.7, MinY: 64.0, MinZ: 7.7, MaxX: 8.3, MaxY: 65.8, MaxZ: 8.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !w.Collides(box) {
			b.Fatal("expected collision")
		}
	}
}

func BenchmarkR2302CollidesFence(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 3.7, MinY: 64.0, MinZ: 3.7, MaxX: 4.3, MaxY: 65.8, MaxZ: 4.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.Collides(box)
	}
}

func BenchmarkR2302ClipMoveX(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 1.7, MinY: 64.0, MinZ: 1.7, MaxX: 2.3, MaxY: 65.8, MaxZ: 2.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.ClipMove(box, 0, 0.25)
	}
}

func BenchmarkR2302ClipMoveY(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 1.7, MinY: 64.05, MinZ: 1.7, MaxX: 2.3, MaxY: 65.85, MaxZ: 2.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.ClipMove(box, 1, -0.2)
	}
}

func BenchmarkR2302SurfaceBelow(b *testing.B) {
	w := newR2302BenchWorld(b)
	box := Box{MinX: 1.7, MinY: 64.0, MinZ: 1.7, MaxX: 2.3, MaxY: 65.8, MaxZ: 2.3}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, ok := w.SurfaceBelow(box, 0.1); !ok {
			b.Fatal("expected surface")
		}
	}
}

func BenchmarkR2302BlockAtLoaded(b *testing.B) {
	w := newR2302BenchWorld(b)
	b.ReportAllocs()
	b.ResetTimer()
	var sink uint16
	for i := 0; i < b.N; i++ {
		s, _ := w.BlockAtLoaded(i&15, 63, (i>>4)&15)
		sink ^= s
	}
	if sink == 0xFFFF {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2302SaveRegionIncremental(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "r.0.0.mca")
	// Seed a region file with 300 chunks so fileSectors > 256 (exceeds stack bool array).
	initial := make(map[int][]byte, 300)
	payload := make([]byte, 512)
	for i := range payload {
		payload[i] = byte(i)
	}
	for slot := 0; slot < 300; slot++ {
		initial[slot] = payload
	}
	if err := saveRegion(path, initial); err != nil {
		b.Fatalf("seed saveRegion: %v", err)
	}
	update := [1]regionSlotPayload{{slot: 10, payload: payload}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := saveRegionSlots(path, update[:]); err != nil {
			b.Fatalf("saveRegionSlots: %v", err)
		}
	}
}

func BenchmarkR2302LoadChunkPayload(b *testing.B) {
	dir := b.TempDir()
	w := newR2302BenchWorld(b)
	c := w.chunks[ChunkPos{X: 0, Z: 0}]
	raw := encodeChunkPayload(c)
	comp, err := zlibCompress(raw)
	if err != nil {
		b.Fatalf("zlibCompress: %v", err)
	}
	if err := SavePayloads(dir, map[ChunkPos][]byte{{X: 0, Z: 0}: comp}); err != nil {
		b.Fatalf("SavePayloads: %v", err)
	}
	dst := make([]byte, 0, len(raw))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := loadChunkPayload(dir, 0, 0, dst[:0])
		if err != nil || len(out) == 0 {
			b.Fatalf("loadChunkPayload: %v len=%d", err, len(out))
		}
		dst = out
	}
}
