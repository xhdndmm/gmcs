package main

import (
	"testing"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func BenchmarkOptR1301_ParseSetDifficulty(b *testing.B) {
	packet := []byte{protocol.PlayServerboundPacketIDSetDifficulty, 2}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d, err := protocol.ParseSetDifficulty(packet)
		if err != nil || d != 2 {
			b.Fatalf("d=%d err=%v", d, err)
		}
	}
}

func BenchmarkOptR1301_ParsePickItemFromBlock(b *testing.B) {
	var packet [10]byte
	packet[0] = protocol.PlayServerboundPacketIDPickItemFromBlock
	pos := protocol.PackPosition(12, 64, -34)
	posBytes := protocol.AppendInt64(packet[1:1], pos)
	_ = posBytes
	packet[9] = 1
	slice := packet[:]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		x, y, z, inc, err := protocol.ParsePickItemFromBlock(slice)
		if err != nil || x != 12 || y != 64 || z != -34 || !inc {
			b.Fatalf("got %d,%d,%d,%v err=%v", x, y, z, inc, err)
		}
	}
}

func BenchmarkOptR1301_ParseAdvancementTabClosed(b *testing.B) {
	packet := []byte{protocol.PlayServerboundPacketIDAdvancementTab, 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		action, tabID, err := protocol.ParseAdvancementTab(packet)
		if err != nil || action != 1 || tabID != "" {
			b.Fatalf("action=%d tab=%q err=%v", action, tabID, err)
		}
	}
}

func BenchmarkOptR1301_ParseAdvancementTabOpened(b *testing.B) {
	tab := "minecraft:story/root"
	packet := make([]byte, 0, 3+len(tab))
	packet = append(packet, protocol.PlayServerboundPacketIDAdvancementTab, 0)
	packet = protocol.AppendVarInt(packet, int32(len(tab)))
	packet = append(packet, tab...)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		action, tabID, err := protocol.ParseAdvancementTab(packet)
		if err != nil || action != 0 || tabID != tab {
			b.Fatalf("action=%d tab=%q err=%v", action, tabID, err)
		}
	}
}

func BenchmarkOptR1301_FlatGenerateChunk(b *testing.B) {
	var gen world.FlatGenerator
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := gen.GenerateChunk(i&63, (i>>6)&63)
		if c == nil {
			b.Fatal("nil chunk")
		}
	}
}

func BenchmarkOptR1301_RefreshLook(b *testing.B) {
	m := newMovementState(true, 64, 2*time.Second, 99)
	m.yawOffset = 0
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.dirX = 0.6
		m.dirZ = 0.8
		m.refreshLook()
	}
}
