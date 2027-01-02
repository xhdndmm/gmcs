package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func BenchmarkR1406EquipmentAttributeModifiersStack(b *testing.B) {
	var stacks [protocol.EquipmentSlotCount]item.Stack
	var modBuf [9]equipmentAttributeModifier
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1406AppendEquipmentAttributeModifiers(modBuf[:0], &stacks)
	}
}

func BenchmarkR1406TickItemsEmpty(b *testing.B) {
	s := &Server{itemsEnabled: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickItems(nil)
	}
}

func BenchmarkR1406TickXPOrbsEmpty(b *testing.B) {
	s := &Server{xpOrbsEnabled: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickXPOrbs(nil)
	}
}

func BenchmarkR1406TickFallingBlocksEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickFallingBlocks()
	}
}

func BenchmarkR1406TickVehiclesEmpty(b *testing.B) {
	s := &Server{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickVehicles(nil)
	}
}

func BenchmarkR1406TickArrowsEmpty(b *testing.B) {
	s := &Server{arrowsEnabled: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.tickArrows(nil)
	}
}

func BenchmarkR1406AppendEntityPositionSyncPooled(b *testing.B) {
	buf := packetBufferPool.Get().(*[]byte)
	defer packetBufferPool.Put(buf)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		packet := protocol.AppendEntityPositionSync((*buf)[:0], 42, 10.5, 64.0, -20.25, 0.1, -0.04, 0.05, 90.0, 15.0, true)
		*buf = packet
	}
}

func BenchmarkR1406EntityBucketKey(b *testing.B) {
	var sink uint64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink += entityBucketKey(world.DimensionOverworld, entityBucketCoord(float64(i%128)), entityBucketCoord(float64((i/128)%128)))
	}
	_ = sink
}
