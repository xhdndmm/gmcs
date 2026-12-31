//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"io"
	"testing"
)

// BenchmarkEncodeEntityPositionSync 衡量实体位置同步包（高频生物移动）的编码成本。
func BenchmarkEncodeEntityPositionSync(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeEntityPositionSync(1, 1.5, 64, 2.5, 0, 0, 0, 90, 0, true)
	}
}

// BenchmarkEncodeAddEntity 衡量 Add Entity 包（含 LpVec3）的编码成本。
func BenchmarkEncodeAddEntity(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeAddEntity(1, uuid, 150, 1.5, 64, 2.5, 0.01, 0, -0.02, 90, 0)
	}
}

// BenchmarkWritePacketWithCompression 衡量大包（区块级，约 60 KB）的压缩
// 发送路径：数据长度前缀 + zlib 压缩 + 帧写出。
func BenchmarkWritePacketWithCompression(b *testing.B) {
	packet := make([]byte, 60000)
	for i := range packet {
		packet[i] = byte(i % 7)
	}
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := WritePacketWithCompression(io.Discard, packet, 256); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkReadPacketWithCompression 衡量客户端包解压读取路径：压缩帧
// （数据长度前缀 + zlib）解压到新的包缓冲。移动/交互包每 tick 到达，
// 该路径在多人服务器上是高频分配点。
func BenchmarkReadPacketWithCompression(b *testing.B) {
	packet := make([]byte, 1200)
	for i := range packet {
		packet[i] = byte(i % 13)
	}
	frame, err := CompressPacketFrame(packet, 256)
	if err != nil {
		b.Fatal(err)
	}
	reader := bytes.NewReader(nil)
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		reader.Reset(frame)
		got, err := ReadPacketWithCompression(reader, 256)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(packet) {
			b.Fatalf("长度 = %d, want %d", len(got), len(packet))
		}
	}
}

// BenchmarkReadPacketWithCompressionUncompressed 衡量低于阈值的未压缩包读取。
func BenchmarkReadPacketWithCompressionUncompressed(b *testing.B) {
	packet := make([]byte, 64)
	frame, err := CompressPacketFrame(packet, 256)
	if err != nil {
		b.Fatal(err)
	}
	reader := bytes.NewReader(nil)
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		reader.Reset(frame)
		got, err := ReadPacketWithCompression(reader, 256)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(packet) {
			b.Fatalf("长度 = %d, want %d", len(got), len(packet))
		}
	}
}

// BenchmarkCompressPacketFrame 衡量区块级大包（约 60 KB）构造完整压缩帧的耗时与分配。
func BenchmarkCompressPacketFrame(b *testing.B) {
	packet := make([]byte, 60000)
	for i := range packet {
		packet[i] = byte((i * 31) ^ (i >> 3))
	}
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		frame, err := CompressPacketFrame(packet, 256)
		if err != nil {
			b.Fatal(err)
		}
		if len(frame) == 0 {
			b.Fatal("empty frame")
		}
	}
}

// BenchmarkCompressPacketFramePooled 衡量池化零拷贝压缩帧（CompressPacketFramePooled）
// 在稳态复用下的吞吐与分配（预期 0 allocs/op）。
func BenchmarkCompressPacketFramePooled(b *testing.B) {
	packet := make([]byte, 60000)
	for i := range packet {
		packet[i] = byte((i * 31) ^ (i >> 3))
	}
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		pf, err := CompressPacketFramePooled(packet, 256)
		if err != nil {
			b.Fatal(err)
		}
		if len(pf.Bytes()) == 0 {
			b.Fatal("empty frame")
		}
		pf.Release()
	}
}

func BenchmarkWritePacket(b *testing.B) {
	packet := make([]byte, 256)
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := WritePacket(io.Discard, packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadPacket(b *testing.B) {
	packet := make([]byte, 256)
	var framed bytes.Buffer
	if err := WritePacket(&framed, packet); err != nil {
		b.Fatal(err)
	}
	data := framed.Bytes()
	reader := bytes.NewReader(nil)
	b.SetBytes(int64(len(packet)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		reader.Reset(data)
		got, err := ReadPacket(reader)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(packet) {
			b.Fatalf("len = %d, want %d", len(got), len(packet))
		}
	}
}

func BenchmarkEncodeEntityMetadataVillagerData(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeEntityMetadataVillagerData(42, EntityMetadataVillagerDataIndex, 2, 5, 3)
	}
}

func BenchmarkEncodeEntityMetadataEffectParticles(b *testing.B) {
	colors := []int32{-0x00EEDDCD, -0x00BBAA9A, -0x00887767}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeEntityMetadataEffectParticles(42, colors, false)
	}
}

func BenchmarkEncodeEntityHeadRotation(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeEntityHeadRotation(42, 90)
	}
}

func BenchmarkEncodeInitializeWorldBorder(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeInitializeWorldBorder(0, 0, 60000000, 60000000, 0, 29999984, 5, 15)
	}
}

func BenchmarkEncodeRespawn(b *testing.B) {
	spawn := SpawnInfo{
		DimensionTypeID:  0,
		DimensionName:    "minecraft:overworld",
		HashedSeed:       123456789,
		GameMode:         0,
		PreviousGameMode: 0xFF,
		SeaLevel:         63,
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeRespawn(spawn, 0)
	}
}

func BenchmarkEncodeLoginPlay(b *testing.B) {
	data := LoginPlayData{
		EntityID:            1,
		DimensionNames:      []string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"},
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  8,
		EnableRespawnScreen: true,
		Spawn: SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
			HashedSeed:       123456789,
			GameMode:         0,
			PreviousGameMode: 0xFF,
			SeaLevel:         63,
		},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeLoginPlay(data)
	}
}

func BenchmarkEncodePlayerInfoAddPlayer(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	props := []GameProfileProperty{
		{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6e319", Signed: true, Signature: "sigdata1234567890"},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodePlayerInfoAddPlayer(uuid, "Steve", props)
	}
}

func BenchmarkEncodePlayerInfoRemove(b *testing.B) {
	uuids := [][16]byte{{1}, {2}, {3}, {4}}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodePlayerInfoRemove(uuids)
	}
}

func BenchmarkEncodePlayerChatMessage(b *testing.B) {
	chat := PlayerChatData{
		GlobalIndex: 7,
		SenderUUID:  [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SenderIndex: 3,
		Message:     "Hello world, this is a benchmark message!",
		Timestamp:   1700000000000,
		Salt:        99999,
		DisplayName: "Steve",
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodePlayerChatMessage(chat)
	}
}

func BenchmarkEncodeSetDefaultSpawnPosition(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = EncodeSetDefaultSpawnPosition("minecraft:overworld", 0, 64, 0, 0, 0)
	}
}
