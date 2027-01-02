package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

type r1507StubSlotBacking struct {
	slots []item.Stack
}

func (b r1507StubSlotBacking) SlotCount() int       { return len(b.slots) }
func (b r1507StubSlotBacking) Get(i int) item.Stack { return b.slots[i] }
func (b r1507StubSlotBacking) Set(i int, s item.Stack) {
	b.slots[i] = s
}
func (b r1507StubSlotBacking) Supported(int) bool { return true }

func BenchmarkR1507EncodeSlotBacking(b *testing.B) {
	slots := make([]item.Stack, 90)
	diamond, _ := item.FromName("minecraft:diamond", 16)
	stone, _ := item.FromName("minecraft:stone", 64)
	for i := range slots {
		switch i % 3 {
		case 0:
			slots[i] = diamond
		case 1:
			slots[i] = stone
		default:
			slots[i] = item.Empty()
		}
	}
	backing := r1507StubSlotBacking{slots: slots}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := r1507EncodeSlotBacking(backing)
		if len(out) != 90 {
			b.Fatalf("unexpected slot count: %d", len(out))
		}
	}
}

func BenchmarkR1507EncodeMerchantOffers(b *testing.B) {
	emerald, _ := item.FromName("minecraft:emerald", 12)
	diamond, _ := item.FromName("minecraft:diamond", 1)
	book, _ := item.FromName("minecraft:book", 1)
	offers := make([]merchantOffer, 8)
	for i := range offers {
		buyB := book
		offers[i] = merchantOffer{
			Buy:             emerald,
			BuyB:            &buyB,
			Sell:            diamond,
			MaxUses:         12,
			XP:              5,
			PriceMultiplier: 0.05,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := r1507EncodeMerchantOffers(offers, 1, 20)
		if len(out) != 8 {
			b.Fatalf("unexpected offer count: %d", len(out))
		}
	}
}

func BenchmarkR1507LootTableRoll(b *testing.B) {
	raw := []byte(`{
		"pools": [{
			"rolls": 2,
			"entries": [
				{"type": "minecraft:item", "name": "minecraft:diamond", "weight": 3},
				{"type": "minecraft:item", "name": "minecraft:iron_ingot", "weight": 5},
				{"type": "minecraft:item", "name": "minecraft:emerald", "weight": 2}
			]
		}]
	}`)
	table, err := parseLootTable(raw)
	if err != nil {
		b.Fatalf("parseLootTable: %v", err)
	}
	s := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rollLootTable(s, table, lootRollContext{})
	}
}

func BenchmarkR1507DatapackTagContains(b *testing.B) {
	s := &Server{}
	itemIDs := registry.SyncTagEntries("minecraft:item", "minecraft:planks")
	if len(itemIDs) == 0 {
		b.Skip("minecraft:planks tag empty in registry")
	}
	wantName, ok := registry.ItemName(itemIDs[0])
	if !ok {
		b.Skip("failed to resolve planks item name")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !s.datapackTagContains("minecraft:item", "#minecraft:planks", wantName) {
			b.Fatal("expected planks tag match")
		}
	}
}

func BenchmarkR1507MapYawDirection(b *testing.B) {
	yaws := []float32{-179, -90, 0, 45, 90, 179}
	b.ReportAllocs()
	b.ResetTimer()
	var sum int
	for i := 0; i < b.N; i++ {
		sum += int(r1507MapYawDirection(yaws[i%len(yaws)]))
	}
	if sum == -1 {
		b.Fatal("unreachable")
	}
}
