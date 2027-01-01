package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// NBT encoding helpers for synthetic benchmark fixtures.
type nbtWriter struct {
	buf bytes.Buffer
}

func (w *nbtWriter) u8(v byte) {
	w.buf.WriteByte(v)
}

func (w *nbtWriter) i16(v int16) {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], uint16(v))
	w.buf.Write(b[:])
}

func (w *nbtWriter) i32(v int32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	w.buf.Write(b[:])
}

func (w *nbtWriter) i64(v int64) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	w.buf.Write(b[:])
}

func (w *nbtWriter) str(s string) {
	w.i16(int16(len(s)))
	w.buf.WriteString(s)
}

func (w *nbtWriter) namedString(name, val string) {
	w.u8(tagString)
	w.str(name)
	w.str(val)
}

func (w *nbtWriter) namedByte(name string, val byte) {
	w.u8(tagByte)
	w.str(name)
	w.u8(val)
}

func (w *nbtWriter) namedInt(name string, val int32) {
	w.u8(tagInt)
	w.str(name)
	w.i32(val)
}

func (w *nbtWriter) namedLongArray(name string, vals []int64) {
	w.u8(tagLongArr)
	w.str(name)
	w.i32(int32(len(vals)))
	for _, v := range vals {
		w.i64(v)
	}
}

func buildSyntheticChunkNBT() []byte {
	var w nbtWriter
	w.u8(tagCompound)
	w.str("") // root name

	w.namedString("Status", "minecraft:full")
	w.namedInt("xPos", 0)
	w.namedInt("zPos", 0)

	// Heightmaps compound (skipped by biome reader, parsed by full reader).
	w.u8(tagCompound)
	w.str("Heightmaps")
	hmLongs := make([]int64, 37)
	for i := range hmLongs {
		hmLongs[i] = int64(i * 1234567)
	}
	w.namedLongArray("MOTION_BLOCKING", hmLongs)
	w.namedLongArray("WORLD_SURFACE", hmLongs)
	w.u8(tagEnd)

	// sections list (24 sections from Y=-4 to Y=19).
	w.u8(tagList)
	w.str("sections")
	w.u8(tagCompound)
	w.i32(24)

	paletteNames := []string{
		"minecraft:air",
		"minecraft:stone",
		"minecraft:deepslate",
		"minecraft:dirt",
		"minecraft:grass_block",
		"minecraft:water",
		"minecraft:oak_leaves",
		"minecraft:oak_log",
		"minecraft:gravel",
		"minecraft:sand",
		"minecraft:granite",
		"minecraft:diorite",
		"minecraft:andesite",
		"minecraft:tuff",
		"minecraft:coal_ore",
		"minecraft:iron_ore",
		"minecraft:copper_ore",
		"minecraft:bedrock",
	}
	// 18 palette entries -> 5 bits per block -> 12 per long -> 342 longs.
	const bits = 5
	const perLong = 64 / bits
	const nLongs = (4096 + perLong - 1) / perLong
	blockData := make([]int64, nLongs)
	for i := 0; i < 4096; i++ {
		val := uint64(i % len(paletteNames))
		word := i / perLong
		shift := uint((i % perLong) * bits)
		blockData[word] |= int64(val << shift)
	}

	biomeNames := []string{
		"minecraft:plains",
		"minecraft:forest",
		"minecraft:river",
		"minecraft:birch_forest",
	}
	// 4 biome entries -> 2 bits per cell -> 32 per long -> 2 longs for 64 cells.
	biomeData := make([]int64, 2)
	for i := 0; i < 64; i++ {
		val := uint64(i % len(biomeNames))
		word := i / 32
		shift := uint((i % 32) * 2)
		biomeData[word] |= int64(val << shift)
	}

	for s := 0; s < 24; s++ {
		sectionY := byte(int8(s - 4))
		w.namedByte("Y", sectionY)

		// block_states compound
		w.u8(tagCompound)
		w.str("block_states")
		w.u8(tagList)
		w.str("palette")
		w.u8(tagCompound)
		if s >= 16 {
			// Upper sections: single-entry uniform air palette.
			w.i32(1)
			w.namedString("Name", "minecraft:air")
			w.u8(tagEnd)
		} else {
			w.i32(int32(len(paletteNames)))
			for _, name := range paletteNames {
				w.namedString("Name", name)
				if name == "minecraft:oak_leaves" {
					w.u8(tagCompound)
					w.str("Properties")
					w.namedString("distance", "3")
					w.namedString("persistent", "false")
					w.namedString("waterlogged", "false")
					w.u8(tagEnd)
				}
				w.u8(tagEnd)
			}
			w.namedLongArray("data", blockData)
		}
		w.u8(tagEnd) // block_states

		// biomes compound
		w.u8(tagCompound)
		w.str("biomes")
		w.u8(tagList)
		w.str("palette")
		w.u8(tagString)
		w.i32(int32(len(biomeNames)))
		for _, b := range biomeNames {
			w.str(b)
		}
		w.namedLongArray("data", biomeData)
		w.u8(tagEnd) // biomes

		w.u8(tagEnd) // section
	}

	w.u8(tagEnd) // root
	return w.buf.Bytes()
}

func compressZlib(data []byte) []byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return buf.Bytes()
}

func writeSyntheticMCA(dir string, compressed []byte, chunkCount int) string {
	path := filepath.Join(dir, "r.0.0.mca")
	var region bytes.Buffer
	// 8KB header (4KB locations + 4KB timestamps).
	header := make([]byte, 8192)
	body := &bytes.Buffer{}
	sector := 2
	for i := 0; i < chunkCount; i++ {
		entryLen := 1 + len(compressed) // compression byte + payload
		paddedLen := ((4 + entryLen) + 4095) &^ 4095
		sectors := paddedLen / 4096
		loc := uint32(sector<<8) | uint32(sectors)
		binary.BigEndian.PutUint32(header[i*4:], loc)

		var lenBuf [5]byte
		binary.BigEndian.PutUint32(lenBuf[0:4], uint32(entryLen))
		lenBuf[4] = 2 // zlib
		body.Write(lenBuf[:])
		body.Write(compressed)
		if rem := paddedLen - (4 + entryLen); rem > 0 {
			body.Write(make([]byte, rem))
		}
		sector += sectors
	}
	region.Write(header)
	region.Write(body.Bytes())
	if err := os.WriteFile(path, region.Bytes(), 0o644); err != nil {
		panic(err)
	}
	return path
}

func BenchmarkOptR1008_DecompressZlib(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	compressed := compressZlib(raw)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out, err := decompress(2, compressed)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) != len(raw) {
			b.Fatalf("unexpected len: %d", len(out))
		}
	}
}

func BenchmarkOptR1008_DecodeChunk(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		names, status, err := decodeChunk(raw, -64, 384, nil)
		if err != nil {
			b.Fatal(err)
		}
		if status != "minecraft:full" || len(names) != 384*256 {
			b.Fatalf("unexpected result: status=%q len=%d", status, len(names))
		}
	}
}

func BenchmarkOptR1008_DecodeChunkLeafDistances(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	distances := make([]byte, 384*256)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		names, _, err := decodeChunk(raw, -64, 384, distances)
		if err != nil {
			b.Fatal(err)
		}
		if len(names) != 384*256 {
			b.Fatalf("unexpected len: %d", len(names))
		}
	}
}

func BenchmarkOptR1008_DecodeChunkBiomeAt(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		biome, err := decodeChunkBiomeAt(raw, 7, 64, 9)
		if err != nil {
			b.Fatal(err)
		}
		if biome == "" {
			b.Fatal("empty biome")
		}
	}
}

func BenchmarkOptR1008_ReadRegion4Chunks(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	compressed := compressZlib(raw)
	path := writeSyntheticMCA(b.TempDir(), compressed, 4)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		region, _, err := readRegion(path, -64, 384, 0, 3, 0, 0, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(region) != 4 {
			b.Fatalf("expected 4 chunks, got %d", len(region))
		}
	}
}

func BenchmarkOptR1008_ReadRegionBiomeAt(b *testing.B) {
	raw := buildSyntheticChunkNBT()
	compressed := compressZlib(raw)
	path := writeSyntheticMCA(b.TempDir(), compressed, 4)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		biome, err := readRegionBiomeAt(path, 7, 64, 9)
		if err != nil {
			b.Fatal(err)
		}
		if biome == "" {
			b.Fatal("empty biome")
		}
	}
}
