//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
)

func BenchmarkR2108CloneMerchantOffers(b *testing.B) {
	buyB := item.Stack{ItemID: 1, Count: 2}
	offers := []merchantOffer{
		{Buy: item.Stack{ItemID: 1, Count: 1}, BuyB: &buyB, Sell: item.Stack{ItemID: 2, Count: 1}, MaxUses: 12, XP: 2},
		{Buy: item.Stack{ItemID: 3, Count: 4}, Sell: item.Stack{ItemID: 4, Count: 1}, MaxUses: 16, XP: 5},
		{Buy: item.Stack{ItemID: 5, Count: 1}, BuyB: &buyB, Sell: item.Stack{ItemID: 6, Count: 2}, MaxUses: 8, XP: 10},
		{Buy: item.Stack{ItemID: 7, Count: 3}, BuyB: &buyB, Sell: item.Stack{ItemID: 8, Count: 1}, MaxUses: 12, XP: 15},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = cloneMerchantOffers(offers)
	}
}

func BenchmarkR2108EncodeMerchantOffersPacket(b *testing.B) {
	buyB := item.Stack{ItemID: 1, Count: 2}
	offers := []merchantOffer{
		{Buy: item.Stack{ItemID: 1, Count: 1}, BuyB: &buyB, Sell: item.Stack{ItemID: 2, Count: 1}, MaxUses: 12, XP: 2},
		{Buy: item.Stack{ItemID: 3, Count: 4}, Sell: item.Stack{ItemID: 4, Count: 1}, MaxUses: 16, XP: 5},
		{Buy: item.Stack{ItemID: 5, Count: 1}, BuyB: &buyB, Sell: item.Stack{ItemID: 6, Count: 2}, MaxUses: 8, XP: 10},
		{Buy: item.Stack{ItemID: 7, Count: 3}, Sell: item.Stack{ItemID: 8, Count: 1}, MaxUses: 12, XP: 15},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r2108EncodeMerchantOffersPacket(1, offers, 0, 0, 2, 10, true)
	}
}

func BenchmarkR2108SignColorNameAndIndex(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		name := signColorName(uint8(i & 15))
		_, _ = signColorIndex(name)
	}
}

func BenchmarkR2108EncodeSignBlockEntityData(b *testing.B) {
	front := [4]string{"Line 1", "Line 2", "Line 3", "Line 4"}
	var back, filtered [4]string
	st := signState{
		front: signTextMeta{color: 15, glowing: false},
		back:  signTextMeta{color: 15, glowing: false},
	}
	pos := [3]int{10, 64, -20}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = encodeSignBlockEntityData(7, pos, front, back, filtered, filtered, st)
	}
}

func BenchmarkR2108OrientHopperPlacement(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = orientHopperPlacement(i % 6)
	}
}

func BenchmarkR2108ParseSNBTFlatMap(b *testing.B) {
	src := "{facing:north,half:bottom,open:false,powered:false,waterlogged:false}"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = parseSNBTFlatMap(src)
	}
}

func BenchmarkR2108FurnaceSmeltLoot(b *testing.B) {
	fn := lootFunction{Type: lootFunctionFurnaceSmelt}
	stack := item.Stack{ItemID: 1, Count: 1}
	var ctx lootRollContext
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = applyLootFunctionExtended(nil, fn, stack, ctx)
	}
}
