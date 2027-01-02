//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

var r2101SinkBytes []byte
var r2101SinkInt int

func BenchmarkR2101EncodeAddEntity(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeAddEntity(42, uuid, 55, 10.5, 64.0, -20.25, 0, 0, 0, 90, -15)
	}
}

func BenchmarkR2101EncodeEntityDestroy(b *testing.B) {
	ids := []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityDestroy(ids)
	}
}

func BenchmarkR2101EncodeEntityMetadataByte(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataByte(42, EntityMetadataSharedFlagsIndex, 0x01)
	}
}

func BenchmarkR2101EncodeEntityMetadataBool(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataBool(42, EntityMetadataArrowInGroundIndex, true)
	}
}

func BenchmarkR2101EncodeEntityMetadataVarInt(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataVarInt(42, EntityMetadataSlimeSizeIndex, 2)
	}
}

func BenchmarkR2101EncodeEntityMetadataFloat(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataFloat(42, EntityMetadataHealthIndex, 20.0)
	}
}

func BenchmarkR2101EncodeEntityMetadataEffectParticles(b *testing.B) {
	colors := []int32{int32(-1), int32(0x7F00FF00)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataEffectParticles(42, colors, false)
	}
}

func BenchmarkR2101EncodeEntityMetadataItemAt(b *testing.B) {
	slot := []byte{1, 5, 0, 0}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataItemAt(42, EntityMetadataItemStackIndex, slot)
	}
}

func BenchmarkR2101EncodeEntityMetadataVillagerData(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeEntityMetadataVillagerData(42, EntityMetadataVillagerDataIndex, 2, 5, 3)
	}
}

func BenchmarkR2101EncodeHurtAnimation(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeHurtAnimation(42, 45.0)
	}
}

func BenchmarkR2101EncodeCollect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeCollect(42, 7, 1)
	}
}

func BenchmarkR2101EncodeSetHeldSlot(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeSetHeldSlot(3)
	}
}

func BenchmarkR2101EncodeRemoveEntities(b *testing.B) {
	ids := []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeRemoveEntities(ids)
	}
}

func BenchmarkR2101EncodeBlockUpdate(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeBlockUpdate(100, 64, -200, 1)
	}
}

func BenchmarkR2101EncodeSetPlayerInventory(b *testing.B) {
	slot := []byte{1, 5, 0, 0}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodeSetPlayerInventory(0, slot)
	}
}

func BenchmarkR2101EncodePlayerChatMessage(b *testing.B) {
	var uuid [16]byte
	chat := PlayerChatData{
		GlobalIndex: 1,
		SenderUUID:  uuid,
		SenderIndex: 1,
		Message:     "hello world",
		Timestamp:   1700000000000,
		Salt:        12345,
		DisplayName: "Steve",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r2101SinkBytes = EncodePlayerChatMessage(chat)
	}
}

func BenchmarkR2101DecodeComponentPayloadLeaf(b *testing.B) {
	payload := []byte{12}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		off, err := DecodeComponentPayload(payload, 0, 3)
		if err != nil {
			b.Fatal(err)
		}
		r2101SinkInt = off
	}
}
