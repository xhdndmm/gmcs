package item

import (
	"testing"
)

func BenchmarkR1801InventoryAddSplit(b *testing.B) {
	stack := Stack{ItemID: 1, Count: 64}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var inv Inventory
		inv.Set(0, Stack{ItemID: 1, Count: 50})
		inv.Set(1, Stack{ItemID: 1, Count: 50})
		inv.Set(2, Stack{ItemID: 1, Count: 50})
		_, _ = inv.Add(stack)
	}
}

func BenchmarkR1801InventoryGetSetDamage(b *testing.B) {
	var inv Inventory
	inv.Set(0, Stack{ItemID: 1, Count: 1})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inv.Set(0, Stack{ItemID: 1, Count: 1})
		_ = inv.Get(0)
		_, _ = inv.ConsumeMatching(0, 1, 1)
	}
}

func BenchmarkR1801AppendProfilePayload(b *testing.B) {
	var uid [16]byte
	uid[0] = 0x42
	profile := PlayerProfile{
		Name: "Alex",
		UUID: uid,
		Properties: []ProfileProperty{
			{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6e319", Signature: "c2lnbmF0dXJl"},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = AppendProfilePayload(nil, profile)
	}
}

func BenchmarkR1801ParseProfilePayload(b *testing.B) {
	var uid [16]byte
	uid[0] = 0x42
	profile := PlayerProfile{
		Name: "Alex",
		UUID: uid,
		Properties: []ProfileProperty{
			{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6e319", Signature: "c2lnbmF0dXJl"},
		},
	}
	payload := AppendProfilePayload(nil, profile)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := ParseProfilePayload(payload); !ok {
			b.Fatal("parse failed")
		}
	}
}
