//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"io"
	"testing"

	"gmcs/internal/mcnbt"
)

func BenchmarkOptR1401WritePacket(b *testing.B) {
	payload := make([]byte, 256)
	for i := range payload {
		payload[i] = byte(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := WritePacket(io.Discard, payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1401EncodeDeclareCommands(b *testing.B) {
	cmds := []CommandDef{
		{Name: "help", Executable: true, ArgName: "command"},
		{Name: "say", ArgName: "message"},
		{Name: "gamemode", Args: []CommandArg{
			{Name: "mode", Parser: GameModeParser, Executable: true, Children: []CommandArg{
				{Name: "target", Parser: EntityParser, Properties: []byte{0x02}, Executable: true},
			}},
		}},
		{Name: "tp", Args: []CommandArg{
			{Name: "target", Parser: EntityParser, Properties: []byte{0x03}, Children: []CommandArg{
				{Name: "location", Parser: Vec3Parser, Executable: true},
			}},
		}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeDeclareCommands(cmds)
	}
}

func BenchmarkOptR1401EncodeEntityMetadata(b *testing.B) {
	pos := [3]int{10, 64, -20}
	colors := []int32{-0x00EEDDCC, -0x00BBAA99, 0x26778899}
	text := []byte{0x08, 0x00, 0x05, 'H', 'e', 'l', 'l', 'o'}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeEntityMetadataHumanoidArm(42, 15, 1)
		_ = EncodeEntityMetadataPose(42, 6, 5)
		_ = EncodeEntityMetadataBlockState(42, 8, 1234)
		_ = EncodeEntityMetadataOptionalBlockState(42, 16, 567)
		_ = EncodeEntityMetadataOptionalBlockPos(42, 8, &pos)
		_ = EncodeEntityMetadataVillagerData(42, 18, 1, 2, 3)
		_ = EncodeEntityMetadataOptionalText(42, 2, text)
		_ = EncodeEntityMetadataEffectParticles(42, colors, false)
	}
}

func BenchmarkOptR1401EncodeInitializeWorldBorder(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeInitializeWorldBorder(0, 0, 1000, 1000, 0, 29999984, 5, 15)
	}
}

func BenchmarkOptR1401ParseSetCreativeSlot(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDSetCreativeSlot)
	pkt = AppendInt16(pkt, 36)
	pkt = AppendVarInt(pkt, 1)
	pkt = AppendVarInt(pkt, 100) // item ID
	pkt = AppendVarInt(pkt, 3)   // 3 added components
	pkt = AppendVarInt(pkt, 0)   // 0 removed
	// damage (3)
	pkt = AppendVarInt(pkt, 3)
	pkt = AppendVarInt(pkt, 12)
	// repair_cost (19)
	pkt = AppendVarInt(pkt, 19)
	pkt = AppendVarInt(pkt, 3)
	// potion_contents (49)
	pkt = AppendVarInt(pkt, 49)
	pkt = append(pkt, 1, 13, 0, 0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSetCreativeSlot(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1401NBTEncodeRaw(b *testing.B) {
	root := mcnbt.Compound{
		"single": mcnbt.Compound{"id": "minecraft:stone"},
		"nested": mcnbt.Compound{
			"x": int32(12),
			"y": int32(64),
			"z": int32(-30),
		},
		"empty": mcnbt.Compound{},
		"arr":   []int32{1, 2, 3, 4, 5, 6, 7, 8},
		"flag":  true,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mcnbt.EncodeRaw(root); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1401NBTEncodeGzip(b *testing.B) {
	root := mcnbt.Compound{
		"Data": mcnbt.Compound{
			"LevelName": "world",
			"SpawnX":    int32(0),
			"SpawnY":    int32(64),
			"SpawnZ":    int32(0),
			"Time":      int64(123456),
			"raining":   int8(0),
			"version":   int32(19133),
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mcnbt.Encode(root); err != nil {
			b.Fatal(err)
		}
	}
}
