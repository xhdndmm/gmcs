package protocol

import (
	"testing"
)

func BenchmarkR2301EncodeAddEntity(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeAddEntity(42, uuid, 10, 128.5, 64.0, -32.25, 0.1, -0.05, 0.2, 45.0, -10.0)
	}
}

func BenchmarkR2301EncodeAddEntityZeroVel(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeAddEntity(1000, uuid, 10, 128.5, 64.0, -32.25, 0, 0, 0, 90.0, 0.0)
	}
}

func BenchmarkR2301EncodeEntityPositionSync(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEntityPositionSync(1024, 128.5, 64.0, -32.25, 0.1, -0.05, 0.2, 45.0, -10.0, true)
	}
}

func BenchmarkR2301EncodeEntityDestroy(b *testing.B) {
	ids := []int32{1, 2, 3, 42, 100, 127, 256, 1024, 4096, 65535}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEntityDestroy(ids)
	}
}

func BenchmarkR2301EncodeEntitySoundEffect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeEntitySoundEffect(50, SoundCategoryHostile, 42, 1.0, 1.2, 123456789)
	}
}

func BenchmarkR2301EncodeSoundEffect(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSoundEffect(50, SoundCategoryBlock, 128.5, 64.0, -32.25, 1.0, 0.8, 987654321)
	}
}

func BenchmarkR2301EncodeSynchronizePlayerPosition(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSynchronizePlayerPosition(7, 128.5, 64.0, -32.25, 0.0, 0.0, 0.0, 90.0, 0.0)
	}
}

func BenchmarkR2301EncodeBlockUpdate(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeBlockUpdate(128, 64, -32, 1)
	}
}

func BenchmarkR2301ParseInteractDetails(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDInteract)
	pkt = AppendVarInt(pkt, 42)
	pkt = AppendVarInt(pkt, InteractActionInteractAt)
	pkt = AppendFloat32(pkt, 0.5)
	pkt = AppendFloat32(pkt, 1.0)
	pkt = AppendFloat32(pkt, -0.25)
	pkt = AppendVarInt(pkt, 0)
	pkt = append(pkt, 1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseInteractDetails(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2301ParseUseItemOn(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDUseItemOn)
	pkt = AppendVarInt(pkt, 0)
	pkt = AppendInt64(pkt, PackPosition(128, 64, -32))
	pkt = AppendVarInt(pkt, 1)
	pkt = AppendFloat32(pkt, 0.5)
	pkt = AppendFloat32(pkt, 1.0)
	pkt = AppendFloat32(pkt, 0.5)
	pkt = AppendBool(pkt, false)
	pkt = AppendBool(pkt, false)
	pkt = AppendVarInt(pkt, 5)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseUseItemOn(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2301ParseSetCreativeSlotComponents(b *testing.B) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDSetCreativeSlot)
	pkt = AppendInt16(pkt, 36)
	pkt = AppendVarInt(pkt, 1)   // count
	pkt = AppendVarInt(pkt, 100) // itemID
	pkt = AppendVarInt(pkt, 3)   // added components
	pkt = AppendVarInt(pkt, 0)   // removed components
	// block_state (id=74) with 2 string properties
	pkt = AppendVarInt(pkt, 74)
	pkt = AppendVarInt(pkt, 2)
	pkt = AppendString(pkt, "facing")
	pkt = AppendString(pkt, "north")
	pkt = AppendVarInt(pkt, 6)
	pkt = append(pkt, "waterl"...)
	pkt = AppendString(pkt, "false")
	// lodestone_tracker (id=65)
	pkt = AppendVarInt(pkt, componentLodestoneTracker)
	pkt = append(pkt, 1)
	pkt = AppendString(pkt, "minecraft:overworld")
	pkt = AppendInt64(pkt, PackPosition(10, 64, -20))
	pkt = append(pkt, 1)
	// custom_model_data (id=17) with 2 strings
	pkt = AppendVarInt(pkt, componentCustomModelData)
	pkt = AppendVarInt(pkt, 0) // floats
	pkt = AppendVarInt(pkt, 0) // flags
	pkt = AppendVarInt(pkt, 2) // strings
	pkt = AppendString(pkt, "shiny")
	pkt = AppendString(pkt, "gold")
	pkt = AppendVarInt(pkt, 0) // colors
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSetCreativeSlot(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR2301DecodeComponentBlockState(b *testing.B) {
	var payload []byte
	payload = AppendVarInt(payload, 3)
	payload = AppendString(payload, "facing")
	payload = AppendString(payload, "north")
	payload = AppendString(payload, "half")
	payload = AppendString(payload, "upper")
	payload = AppendString(payload, "open")
	payload = AppendString(payload, "true")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeComponentPayload(payload, 0, 74); err != nil {
			b.Fatal(err)
		}
	}
}
