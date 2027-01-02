package protocol

import "testing"

func BenchmarkR1501ParsePlayerPosition(b *testing.B) {
	pkt := make([]byte, 0, 26)
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDPlayerPosition)
	pkt = AppendFloat64(pkt, 123.5)
	pkt = AppendFloat64(pkt, 64.0)
	pkt = AppendFloat64(pkt, -456.25)
	pkt = append(pkt, 0x01)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, _, err := ParsePlayerPosition(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1501ParsePlayerPositionRotation(b *testing.B) {
	pkt := make([]byte, 0, 34)
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDPlayerPositionRotation)
	pkt = AppendFloat64(pkt, 123.5)
	pkt = AppendFloat64(pkt, 64.0)
	pkt = AppendFloat64(pkt, -456.25)
	pkt = AppendFloat32(pkt, 90.0)
	pkt = AppendFloat32(pkt, -15.5)
	pkt = append(pkt, 0x01)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, _, _, _, err := ParsePlayerPositionRotation(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1501ParsePlayerRotation(b *testing.B) {
	pkt := make([]byte, 0, 10)
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDPlayerRotation)
	pkt = AppendFloat32(pkt, 90.0)
	pkt = AppendFloat32(pkt, -15.5)
	pkt = append(pkt, 0x01)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := ParsePlayerRotation(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1501EncodeLevelParticles(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeLevelParticles(10.5, 64.0, -20.25, 0.2, 0.3, 0.2, 0.05, 8, 15, true)
	}
}

func BenchmarkR1501EncodeSetContainerSlot(b *testing.B) {
	slot := []byte{1, 42, 0, 0}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetContainerSlot(1, 3, 12, slot)
	}
}

func BenchmarkR1501EncodeContainerSetContent(b *testing.B) {
	slots := make([][]byte, 36)
	for i := range slots {
		if i%3 == 0 {
			slots[i] = []byte{64, 1, 0, 0}
		} else {
			slots[i] = []byte{0}
		}
	}
	carried := []byte{0}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeContainerSetContent(0, 7, slots, carried)
	}
}

func BenchmarkR1501ParseContainerClick(b *testing.B) {
	pkt := make([]byte, 0, 16)
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDContainerClick)
	pkt = AppendVarInt(pkt, 1)
	pkt = AppendVarInt(pkt, 5)
	pkt = AppendInt16(pkt, 12)
	pkt = append(pkt, 0)
	pkt = AppendVarInt(pkt, ClickModePickup)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseContainerClick(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1501EncodeSetScore(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetScore("Steve", "kills", 42)
	}
}

func BenchmarkR1501EncodeSetPlayerTeam(b *testing.B) {
	params := TeamParameters{
		DisplayName:       "Red Team",
		Options:           TeamOptionFriendlyFire,
		NametagVisibility: 0,
		CollisionRule:     0,
		Color:             12,
		Prefix:            "[RED] ",
		Suffix:            "",
	}
	players := []string{"Alice", "Bob", "Charlie"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeSetPlayerTeam("red", TeamMethodAdd, params, players)
	}
}

func BenchmarkR1501EncodeMapItemData(b *testing.B) {
	colors := make([]byte, 128*128)
	patch := &MapPatch{Columns: 128, Rows: 128, X: 0, Z: 0, Colors: colors}
	icons := []MapIcon{
		{Type: 0, X: 10, Z: -10, Direction: 4},
		{Type: 1, X: -20, Z: 30, Direction: 8},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeMapItemData(1, 0, false, icons, patch)
	}
}

func BenchmarkR1501EncodeRecipeBookSettings(b *testing.B) {
	s := RecipeBookSetting{Open: true, Filtering: false}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodeRecipeBookSettings(s, s, s, s)
	}
}

func BenchmarkR1501EncodePongResponse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EncodePongResponse(1234567890)
	}
}

func BenchmarkR1501DecodeProfileComponent(b *testing.B) {
	// Full profile: bool(1) + 16-byte uuid + name("Steve") + 0 properties + 4 false skin patches
	payload := make([]byte, 0, 32)
	payload = append(payload, 1)
	payload = append(payload, make([]byte, 16)...)
	payload = AppendString(payload, "Steve")
	payload = AppendVarInt(payload, 0)
	payload = append(payload, 0, 0, 0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeComponentPayload(payload, 0, componentProfile); err != nil {
			b.Fatal(err)
		}
	}
}
