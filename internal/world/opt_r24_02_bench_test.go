package world

import (
	"testing"
)

func buildR2402BenchChunk() *Chunk {
	c := NewChunk(0, 0)
	// Fill bottom sections with stone (uniform), transition section with 2-bit palette (stone/dirt/grass/air),
	// add some torches and leaves for lighting and heightmap work.
	for y := WorldMinY; y < 0; y++ {
		for z := 0; z < SectionSize; z++ {
			for x := 0; x < SectionSize; x++ {
				c.setBlockStateDirect(x, y, z, StoneBlock)
			}
		}
	}
	for y := 0; y < 12; y++ {
		for z := 0; z < SectionSize; z++ {
			for x := 0; x < SectionSize; x++ {
				if y < 6 {
					c.setBlockStateDirect(x, y, z, StoneBlock)
				} else if y < 10 {
					c.setBlockStateDirect(x, y, z, DirtBlock)
				} else if y == 10 {
					c.setBlockStateDirect(x, y, z, GrassBlock)
				} else if (x+z)%7 == 0 {
					c.setBlockStateDirect(x, y, z, ShortGrassBlock)
				}
			}
		}
	}
	// Carve a small cave and place torches.
	for y := 2; y < 6; y++ {
		for z := 4; z < 12; z++ {
			for x := 4; x < 12; x++ {
				c.setBlockStateDirect(x, y, z, AirBlock)
			}
		}
	}
	c.setBlockStateDirect(8, 2, 8, TorchBlock)
	c.setBlockStateDirect(5, 2, 5, TorchBlock)
	// Small tree canopy above surface to force sky horizontal spread.
	for z := 2; z <= 6; z++ {
		for x := 2; x <= 6; x++ {
			c.setBlockStateDirect(x, 15, z, OakLeavesBlock)
			if (x+z)%2 == 0 {
				c.setBlockStateDirect(x, 16, z, OakLeavesBlock)
			}
		}
	}
	return c
}

func makeBenchStorage(bits uint8) *sectionStorage {
	paletteLen := 1 << bits
	palette := make([]uint16, paletteLen)
	states := []uint16{AirBlock, StoneBlock, DirtBlock, GrassBlock, SandBlock, WaterBlock, OakLogBlock, OakLeavesBlock}
	for i := range palette {
		palette[i] = states[i%len(states)]
	}
	data := make([]uint64, SectionVolume*int(bits)/64)
	mask := uint64(1)<<bits - 1
	perWord := 64 / int(bits)
	for w := range data {
		var word uint64
		for k := 0; k < perWord; k++ {
			val := uint64((w*perWord+k)%paletteLen) & mask
			word |= val << uint(k*int(bits))
		}
		data[w] = word
	}
	return &sectionStorage{
		palette: palette,
		data:    data,
		bits:    bits,
	}
}

func BenchmarkR2402AppendPackedIndices1To4(b *testing.B) {
	st := makeBenchStorage(1)
	dst := make([]byte, 0, 4096)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = appendPackedIndices(dst[:0], st, 4)
	}
}

func BenchmarkR2402AppendPackedIndices2To4(b *testing.B) {
	st := makeBenchStorage(2)
	dst := make([]byte, 0, 4096)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = appendPackedIndices(dst[:0], st, 4)
	}
}

func BenchmarkR2402AppendChunkDataPacket(b *testing.B) {
	c := buildR2402BenchChunk()
	c.EnsureLight()
	dst := make([]byte, 0, chunkDataPacketCapacity)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = AppendChunkDataPacket(dst[:0], c)
	}
}

func BenchmarkR2402ComputeLocalLight(b *testing.B) {
	base := buildR2402BenchChunk()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		base.computeLocalLight()
	}
}

func BenchmarkR2402SeedChunkBoundaryLight(b *testing.B) {
	w := &World{chunks: make(map[ChunkPos]*Chunk)}
	for cz := -1; cz <= 1; cz++ {
		for cx := -1; cx <= 1; cx++ {
			if cx != 0 && cz != 0 {
				continue
			}
			c := buildR2402BenchChunk()
			c.X, c.Z = cx, cz
			c.EnsureLight()
			w.mu.Lock()
			w.chunks[ChunkPos{X: cx, Z: cz}] = c
			w.mu.Unlock()
		}
	}
	center := w.chunks[ChunkPos{X: 0, Z: 0}]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.seedChunkBoundaryLight(center)
	}
}

func BenchmarkR2402SurfacePathFeet(b *testing.B) {
	c := buildR2402BenchChunk()
	col := c.Column(8, 8)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.mu.RLock()
		_, _ = c.surfacePathFeetLocked(8, 8, col, false)
		c.mu.RUnlock()
	}
}

func BenchmarkR2402FindPathSurface(b *testing.B) {
	grid := func(x, z int) (int, bool) {
		if x == 10 && z >= 2 && z <= 18 {
			return 0, false
		}
		if x == 15 && z >= -5 && z <= 12 {
			return 0, false
		}
		return 64 + ((x + z) & 1), true
	}
	limits := DefaultPathLimits()
	from := PathNode{X: 0, Y: 64, Z: 5}
	goal := PathNode{X: 25, Y: 64, Z: 5}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FindPath(grid, from, goal, limits)
	}
}

func BenchmarkR2402FindPath3D(b *testing.B) {
	grid := func(x, y, z int) bool {
		if x == 8 && y >= 5 && y <= 14 && z >= 2 && z <= 14 {
			return false
		}
		return y >= 0 && y <= 20
	}
	limits := DefaultPath3DLimits()
	from := PathNode{X: 0, Y: 8, Z: 8}
	goal := PathNode{X: 16, Y: 10, Z: 8}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FindPath3D(grid, from, goal, limits)
	}
}

func BenchmarkR2402SectionAt(b *testing.B) {
	st := makeBenchStorage(2)
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := 0; j < SectionVolume; j += 4 {
			sink ^= st.at(j)
		}
	}
	_ = sink
}

func appendPackedIndicesRef(dst []byte, storage *sectionStorage, bits int) []byte {
	sourceBits := int(storage.bits)
	mask := uint64(1)<<uint(sourceBits) - 1
	valuesPerLong := 64 / bits
	longCount := (SectionVolume + valuesPerLong - 1) / valuesPerLong
	start := len(dst)
	out := make([]byte, longCount*8)
	var (
		current uint64
		filled  int
		shift   uint
	)
	ubits := uint(bits)
	srcPerWord := 64 / sourceBits
	usrcBits := uint(sourceBits)
	pos := 0
	for _, word := range storage.data {
		for k := 0; k < srcPerWord; k++ {
			value := (word >> (uint(k) * usrcBits)) & mask
			current |= value << shift
			filled++
			shift += ubits
			if filled == valuesPerLong {
				for b := 0; b < 8; b++ {
					out[pos+b] = byte(current >> uint(56-8*b))
				}
				pos += 8
				current, filled, shift = 0, 0, 0
			}
		}
	}
	if filled > 0 {
		for b := 0; b < 8; b++ {
			out[pos+b] = byte(current >> uint(56-8*b))
		}
	}
	return append(dst[:start], out...)
}

func TestR2402AppendPackedIndicesExact(t *testing.T) {
	for _, srcBits := range []uint8{1, 2} {
		st := makeBenchStorage(srcBits)
		// Mix in zero words, all-ones words, and pseudo-random words.
		st.data[0] = 0
		st.data[1] = ^uint64(0)
		for w := 2; w < len(st.data); w++ {
			x := uint64(w)*0x9E3779B97F4A7C15 + 0x123456789ABCDEF
			x ^= x >> 27
			st.data[w] = x
		}
		got := appendPackedIndices(nil, st, 4)
		want := appendPackedIndicesRef(nil, st, 4)
		if len(got) != len(want) {
			t.Fatalf("bits=%d len got=%d want=%d", srcBits, len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("bits=%d byte[%d] got=0x%02x want=0x%02x", srcBits, i, got[i], want[i])
			}
		}
	}
}
