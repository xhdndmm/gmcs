package vanilla

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func r1703BuildBenchNBTPayload() []byte {
	var b bytes.Buffer
	writeByte := func(v byte) { b.WriteByte(v) }
	writeU16 := func(v uint16) {
		var tmp [2]byte
		binary.BigEndian.PutUint16(tmp[:], v)
		b.Write(tmp[:])
	}
	writeI32 := func(v int32) {
		var tmp [4]byte
		binary.BigEndian.PutUint32(tmp[:], uint32(v))
		b.Write(tmp[:])
	}
	writeF64 := func(v float64) {
		var tmp [8]byte
		binary.BigEndian.PutUint64(tmp[:], math.Float64bits(v))
		b.Write(tmp[:])
	}
	writeStr := func(s string) {
		writeU16(uint16(len(s)))
		b.WriteString(s)
	}

	// Root compound
	writeByte(nbtTagCompound)
	writeStr("")

	// size list
	writeByte(nbtTagList)
	writeStr("size")
	writeByte(nbtTagInt)
	writeI32(3)
	writeI32(16)
	writeI32(16)
	writeI32(16)

	// DataVersion
	writeByte(nbtTagInt)
	writeStr("DataVersion")
	writeI32(4671)

	// palette list (16 entries)
	writeByte(nbtTagList)
	writeStr("palette")
	writeByte(nbtTagCompound)
	writeI32(16)
	for i := 0; i < 16; i++ {
		writeByte(nbtTagString)
		writeStr("Name")
		if i%2 == 0 {
			writeStr("minecraft:stone_bricks")
		} else {
			writeStr("minecraft:oak_stairs")
		}
		writeByte(nbtTagCompound)
		writeStr("Properties")
		writeByte(nbtTagString)
		writeStr("facing")
		writeStr("north")
		writeByte(nbtTagString)
		writeStr("waterlogged")
		writeStr("false")
		writeByte(nbtTagEnd)
		writeByte(nbtTagEnd)
	}

	// blocks list (256 entries)
	writeByte(nbtTagList)
	writeStr("blocks")
	writeByte(nbtTagCompound)
	writeI32(256)
	for i := 0; i < 256; i++ {
		writeByte(nbtTagList)
		writeStr("pos")
		writeByte(nbtTagInt)
		writeI32(3)
		writeI32(int32(i & 15))
		writeI32(int32((i >> 4) & 15))
		writeI32(int32(i % 7))
		writeByte(nbtTagInt)
		writeStr("state")
		writeI32(int32(i & 15))
		if i%32 == 0 {
			writeByte(nbtTagCompound)
			writeStr("nbt")
			writeByte(nbtTagString)
			writeStr("id")
			writeStr("minecraft:chest")
			writeByte(nbtTagString)
			writeStr("LootTable")
			writeStr("minecraft:chests/igloo_chest")
			writeByte(nbtTagEnd)
		}
		writeByte(nbtTagEnd)
	}

	// entities list
	writeByte(nbtTagList)
	writeStr("entities")
	writeByte(nbtTagCompound)
	writeI32(4)
	for i := 0; i < 4; i++ {
		writeByte(nbtTagList)
		writeStr("pos")
		writeByte(nbtTagDouble)
		writeI32(3)
		writeF64(float64(i) + 0.5)
		writeF64(1.0)
		writeF64(2.5)
		writeByte(nbtTagCompound)
		writeStr("nbt")
		writeByte(nbtTagString)
		writeStr("id")
		writeStr("minecraft:villager")
		writeByte(nbtTagInt)
		writeStr("Age")
		writeI32(0)
		writeByte(nbtTagEnd)
		writeByte(nbtTagEnd)
	}

	// end root
	writeByte(nbtTagEnd)
	return b.Bytes()
}

func r1703GzipBytes(tb testing.TB, raw []byte) []byte {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(raw); err != nil {
		tb.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkR1703DecodeNBT(b *testing.B) {
	raw := r1703BuildBenchNBTPayload()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := decodeNBT(raw)
		if err != nil || len(res) == 0 {
			b.Fatalf("decodeNBT failed: %v", err)
		}
	}
}

func BenchmarkR1703DecodeNBTGzip(b *testing.B) {
	gz := r1703GzipBytes(b, r1703BuildBenchNBTPayload())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := decodeNBT(gz)
		if err != nil || len(res) == 0 {
			b.Fatalf("decodeNBT gzip failed: %v", err)
		}
	}
}

func BenchmarkR1703SNBTFormat(b *testing.B) {
	entity := nbtCompound{
		"id":           "minecraft:villager",
		"pos":          []any{float64(1.5), float64(64.0), float64(-3.5)},
		"CustomName":   `{"text":"Guardian"}`,
		"Health":       float32(20.0),
		"Age":          int32(0),
		"Invulnerable": int8(0),
		"OnGround":     true,
		"Motion":       []any{float64(0.0), float64(-0.0784), float64(0.0)},
		"UUID":         []int32{1, 2, 3, 4},
		"Tags":         []any{"alpha", "beta", "gamma"},
		"Brain": nbtCompound{
			"memories": nbtCompound{
				"minecraft:home": nbtCompound{
					"value": nbtCompound{
						"dimension": "minecraft:overworld",
						"pos":       []int32{10, 64, -20},
					},
				},
			},
		},
		"special:key": "value with \"quotes\"",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := templateEntityNBTString(entity)
		if len(s) == 0 {
			b.Fatal("empty SNBT")
		}
	}
}

func BenchmarkR1703ParseIntProvider(b *testing.B) {
	inputs := []json.RawMessage{
		json.RawMessage(`7`),
		json.RawMessage(`{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":5}`),
		json.RawMessage(`{"min_inclusive":-3,"max_inclusive":1}`),
		json.RawMessage(`{"type":"minecraft:clamped","min_inclusive":0,"max_inclusive":8,"source":4}`),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseIntProvider(inputs[i&3]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1703ParseFeatureRef(b *testing.B) {
	strRef := json.RawMessage(`"minecraft:trees_plains"`)
	objRef := json.RawMessage(`{"feature":"minecraft:oak","placement":[{"type":"minecraft:in_square"},{"type":"minecraft:count","count":3}]}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw := strRef
		if i&1 == 1 {
			raw = objRef
		}
		if _, err := parseFeatureRef(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1703BlockStateName(b *testing.B) {
	strState := json.RawMessage(`"minecraft:stone"`)
	objState := json.RawMessage(`{"Name":"minecraft:deepslate","Properties":{"axis":"y"}}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw := strState
		if i&1 == 1 {
			raw = objState
		}
		if s := blockStateName(raw); s == "" {
			b.Fatal("empty state name")
		}
	}
}

func BenchmarkR1703ParseRotationMirror(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseTemplateRotationName("clockwise_90"); err != nil {
			b.Fatal(err)
		}
		if _, _, err := parseTemplateMirrorName("left_right"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1703PlaceOceanRuinPiece(b *testing.B) {
	palette := []SurfaceBlock{
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:sand"},
		{Name: "minecraft:mossy_stone_bricks", Properties: map[string]string{"waterlogged": "false"}},
		{Name: "minecraft:air"},
	}
	blocks := make([]templateBlock, 0, 128)
	for i := 0; i < 128; i++ {
		blocks = append(blocks, templateBlock{
			Pos:   [3]int{i & 7, (i >> 3) & 3, (i >> 5) & 3},
			State: i & 3,
		})
	}
	tmpl := &structureTemplate{
		Size:    [3]int{8, 4, 4},
		Palette: palette,
		Blocks:  blocks,
	}
	piece := structurePiece{
		name:     "minecraft:underwater_ruin/warm_1",
		template: tmpl,
		oceanRuin: &oceanRuinPieceData{
			templateName: "minecraft:underwater_ruin/warm_1",
			pos:          [3]int{0, 48, 0},
			rotation:     rotateClockwise90,
			integrity:    0.8,
			isWarm:       true,
			isLarge:      false,
			seed:         12345,
		},
	}
	chunk := &GeneratedChunk{
		ChunkX: 0, ChunkZ: 0,
		MinX: 0, MinZ: 0, MinY: -64, Height: 384,
		blocks: make([]uint16, 16*16*384),
	}
	rng := newLegacyRandom(42)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		placeOceanRuinPiece(chunk, piece, rng, 63)
	}
}
