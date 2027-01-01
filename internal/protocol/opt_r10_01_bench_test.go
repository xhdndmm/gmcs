//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func BenchmarkOptR1001_ParseHandshake(b *testing.B) {
	packet := []byte{
		0x00,       // packet ID
		0x86, 0x06, // protocol version 774
		0x09, // address length
		'l', 'o', 'c', 'a', 'l', 'h', 'o', 's', 't',
		0x63, 0xdd, // port 25565
		0x02, // next state: login
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hs, err := ParseHandshake(packet)
		if err != nil || hs.ServerPort != 25565 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseQueryBlockNBT(b *testing.B) {
	pos := PackPosition(123, 64, -456)
	packet := AppendVarInt(nil, PlayServerboundPacketIDQueryBlockNBT)
	packet = AppendVarInt(packet, 42)
	packet = AppendInt64(packet, pos)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, _, err := ParseQueryBlockNBT(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseSetDifficulty(b *testing.B) {
	packet := []byte{PlayServerboundPacketIDSetDifficulty, 0x02}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSetDifficulty(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseConfigurationAcknowledged(b *testing.B) {
	packet := []byte{PlayServerboundPacketIDConfigurationAcknowledged}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ParseConfigurationAcknowledged(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseSetSlotState(b *testing.B) {
	packet := []byte{PlayServerboundPacketIDSetSlotState, 0x05, 0x01, 0x01}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := ParseSetSlotState(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParsePickItemFromBlock(b *testing.B) {
	pos := PackPosition(-10, 70, 25)
	packet := AppendVarInt(nil, PlayServerboundPacketIDPickItemFromBlock)
	packet = AppendInt64(packet, pos)
	packet = append(packet, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, _, err := ParsePickItemFromBlock(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseAdvancementTab_Valid(b *testing.B) {
	tab := "minecraft:story/root"
	packet := AppendVarInt(nil, PlayServerboundPacketIDAdvancementTab)
	packet = AppendVarInt(packet, 0)
	packet = appendString(packet, tab)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := ParseAdvancementTab(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1001_ParseAdvancementTab_Invalid(b *testing.B) {
	tab := "minecraft:INVALID/TAB!"
	packet := AppendVarInt(nil, PlayServerboundPacketIDAdvancementTab)
	packet = AppendVarInt(packet, 0)
	packet = appendString(packet, tab)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := ParseAdvancementTab(packet); err == nil {
			b.Fatal("expected error")
		}
	}
}

func BenchmarkOptR1001_ParsePlayPong(b *testing.B) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDPong)
	packet = AppendInt32(packet, 123456)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParsePlayPong(packet); err != nil {
			b.Fatal(err)
		}
	}
}
