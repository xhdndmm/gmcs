//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func r2002MakeTestWorldForSnapshot() *World {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	// Populate a chunk with mixed non-air sections to exercise palette and uniform paths.
	c := NewChunkDim(0, 0, DimensionOverworld)
	// Section 0: flat generator layers (bits=2 palette).
	s0 := &section{
		storage: sectionStorage{
			palette: []uint16{AirBlock, BedrockBlock, DirtBlock, GrassBlock},
			data:    make([]uint64, SectionVolume*2/64),
			bits:    2,
		},
		nonAir: 4 * SectionSize * SectionSize,
	}
	for i := 0; i < 8; i++ {
		s0.storage.data[i] = 0x5555555555555555
		s0.storage.data[8+i] = 0xAAAAAAAAAAAAAAAA
		s0.storage.data[16+i] = 0xAAAAAAAAAAAAAAAA
		s0.storage.data[24+i] = 0xFFFFFFFFFFFFFFFF
	}
	c.sections[0] = s0
	// Section 1: uniform non-air section (bits=0).
	c.sections[1] = &section{
		storage: sectionStorage{
			uniform: StoneBlock,
			bits:    0,
		},
		nonAir: SectionVolume,
	}
	// Section 2: bits=4 mixed palette.
	s2 := &section{
		storage: sectionStorage{
			palette: []uint16{AirBlock, StoneBlock, DirtBlock, GrassBlock, BedrockBlock},
			data:    make([]uint64, SectionVolume*4/64),
			bits:    4,
		},
		nonAir: SectionVolume / 2,
	}
	for i := range s2.storage.data {
		s2.storage.data[i] = 0x0403020104030201
	}
	c.sections[2] = s2
	w.chunks[ChunkPos{X: 0, Z: 0}] = c
	return w
}

func BenchmarkR2002VanillaChunkSnapshot(b *testing.B) {
	w := r2002MakeTestWorldForSnapshot()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap, ok := w.VanillaChunkSnapshot(0, 0)
		if !ok {
			b.Fatal("expected snapshot")
		}
		snap.Release()
	}
}

func BenchmarkR2002NoiseUtilAbs(b *testing.B) {
	var sink int
	for i := 0; i < b.N; i++ {
		sink += abs(i - 50000)
	}
	if sink == -1 {
		b.Fatal("unreachable")
	}
}
