//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func buildBenchNBT(gzipped bool) []byte {
	var buf bytes.Buffer
	writeStr := func(s string) {
		var lenBuf [2]byte
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(s)))
		buf.Write(lenBuf[:])
		buf.WriteString(s)
	}
	writeI32 := func(v int32) {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(v))
		buf.Write(b[:])
	}
	writeI64 := func(v int64) {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(v))
		buf.Write(b[:])
	}
	// Root compound
	buf.WriteByte(nbtTagCompound)
	writeStr("")

	// size: int list [16, 12, 16]
	buf.WriteByte(nbtTagList)
	writeStr("size")
	buf.WriteByte(nbtTagInt)
	writeI32(3)
	writeI32(16)
	writeI32(12)
	writeI32(16)

	// int array (256 ints)
	buf.WriteByte(nbtTagIntArray)
	writeStr("height_data")
	writeI32(256)
	for i := int32(0); i < 256; i++ {
		writeI32(i * 3)
	}

	// long array (64 longs)
	buf.WriteByte(nbtTagLongArray)
	writeStr("states")
	writeI32(64)
	for i := int64(0); i < 64; i++ {
		writeI64(i * 0x0102030405060708)
	}

	// blocks list (200 compounds)
	buf.WriteByte(nbtTagList)
	writeStr("blocks")
	buf.WriteByte(nbtTagCompound)
	writeI32(200)
	for i := int32(0); i < 200; i++ {
		buf.WriteByte(nbtTagInt)
		writeStr("state")
		writeI32(i % 16)
		buf.WriteByte(nbtTagList)
		writeStr("pos")
		buf.WriteByte(nbtTagInt)
		writeI32(3)
		writeI32(i & 15)
		writeI32((i >> 4) & 15)
		writeI32((i >> 8) & 15)
		buf.WriteByte(nbtTagEnd)
	}

	buf.WriteByte(nbtTagEnd)
	if !gzipped {
		return buf.Bytes()
	}
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write(buf.Bytes())
	_ = w.Close()
	return gz.Bytes()
}

func BenchmarkOptR603ParseNode(b *testing.B) {
	data := &Data{
		Functions: map[string]json.RawMessage{
			"minecraft:base_offset": json.RawMessage(`{"type":"minecraft:add","argument1":{"type":"minecraft:mul","argument1":0.64,"argument2":{"type":"minecraft:y_clamped_gradient","from_y":-64,"to_y":320,"from_value":1.5,"to_value":-1.5}},"argument2":{"type":"minecraft:spline","spline":{"coordinate":"minecraft:y","points":[{"location":-64,"value":0.0,"derivative":0.0},{"location":64,"value":1.0,"derivative":0.01},{"location":320,"value":0.0,"derivative":-0.01}]}}}`),
		},
		Noises: map[string]NoiseParameters{},
	}
	raw := json.RawMessage(`{"type":"minecraft:clamp","input":"minecraft:base_offset","min":-1.0,"max":1.0}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		node, problems := parseNode(data, "bench", raw)
		if node == nil || len(problems) != 0 {
			b.Fatalf("parseNode failed: %v", problems)
		}
	}
}

func BenchmarkOptR603OrderTerrainFluids(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	for y := 60; y < 68; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				if (x+y+z)%3 == 0 {
					chunk.markTerrainFluid(x, y, z)
				}
			}
		}
	}
	orig := append([]uint32(nil), chunk.terrainFluids...)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk.terrainFluids = append(chunk.terrainFluids[:0], orig...)
		chunk.orderTerrainFluids(4)
	}
}

func BenchmarkOptR603TerrainFluidLevelAndPlace(b *testing.B) {
	water := terrainFluid{name: "minecraft:water", dropOff: 1, slopeLimit: 4}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	world := &featureWorld{source: chunk, overlay: make(map[biomeKey]uint16)}
	world.chunks[1][1] = chunk
	state := SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "3"}}
	b.ReportAllocs()
	b.ResetTimer()
	sink := 0
	for i := 0; i < b.N; i++ {
		lvl, ok := water.level(state)
		if ok {
			sink += lvl
		}
		water.place(world, i&15, 64, (i>>4)&15, i&7)
	}
	_ = sink
}

func BenchmarkOptR603DecodeNBTRaw(b *testing.B) {
	raw := buildBenchNBT(false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := decodeNBT(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR603DecodeNBTGzip(b *testing.B) {
	raw := buildBenchNBT(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := decodeNBT(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR603BlockEntityFromNBT(b *testing.B) {
	signData := nbtCompound{
		"is_waxed": int8(1),
		"front_text": nbtCompound{
			"color":            "black",
			"has_glowing_text": int8(0),
			"messages": []any{
				`{"text":"Hello World"}`,
				`"Line Two"`,
				nbtCompound{"text": "Plain NBT"},
				nbtCompound{"text": "A", "extra": []any{nbtCompound{"text": "B"}}},
			},
		},
		"back_text": nbtCompound{
			"color":            "white",
			"has_glowing_text": int8(1),
			"messages": []any{
				`{"text":"Back"}`,
				"",
				"",
				"",
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := generatedBlockEntityFromNBT("minecraft:oak_sign", signData); !ok {
			b.Fatal("expected sign entity")
		}
	}
}

func BenchmarkOptR603LootItems(b *testing.B) {
	data, err := LoadStructureData()
	if err != nil {
		b.Fatal(err)
	}
	rng := newLegacyRandom(123456789)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items := data.LootItems("minecraft:chests/end_city_treasure", rng)
		if i == 0 && len(items) == 0 {
			// ensure table actually loaded
		}
	}
}

func BenchmarkOptR603RefreshTemplateShape(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	wall := SurfaceBlock{
		Name: "minecraft:cobblestone_wall",
		Properties: map[string]string{
			"north": "low", "east": "none", "south": "low", "west": "none", "up": "false", "waterlogged": "false",
		},
	}
	chunk.SetBlock(8, 64, 7, stone)
	chunk.SetBlock(8, 64, 9, stone)
	chunk.SetBlock(8, 64, 8, wall)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		refreshTemplateShape(chunk, chunk, 8, 64, 8)
	}
}
