package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkR1708GossipKeyFromUUID(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = gossipKeyFromUUID(uuid)
	}
}

func BenchmarkR1708GossipTotalReputation(b *testing.B) {
	var g gossipContainer
	g.add("u:00000000000000000000000000000001", gossipMajorPositive, 20)
	g.add("u:00000000000000000000000000000001", gossipTrading, 10)
	g.add("u:00000000000000000000000000000002", gossipMinorNegative, 25)
	g.add("u:00000000000000000000000000000003", gossipMajorNegative, 15)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = g.totalReputation()
	}
}

func BenchmarkR1708BuildVillagerOffer(b *testing.B) {
	trade := villagerTrade{
		buy:       "minecraft:emerald",
		buyCount:  1,
		sell:      "minecraft:pumpkin_pie",
		sellCount: 4,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = buildVillagerOffer(trade)
	}
}

func BenchmarkR1708SelectVillagerTradesInto(b *testing.B) {
	pool := villagerProfessionLevelTrades[villagerProfessionFarmer][2]
	var dst [16]villagerTrade
	randFn := func(n int) int { return 0 }
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r1708SelectVillagerTradesInto(dst[:0], pool, 2, randFn)
	}
}

func BenchmarkR1708SpecialCraftingMiss(b *testing.B) {
	var grid [9]item.Stack
	if id, err := registry.ItemID("minecraft:cobblestone"); err == nil {
		grid[0] = item.Stack{ItemID: id, Count: 1}
		grid[1] = item.Stack{ItemID: id, Count: 1}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = specialCrafting(grid[:])
	}
}

func BenchmarkR1708BrushDustedOf(b *testing.B) {
	state, ok := brushDustedState("minecraft:suspicious_sand", 2)
	if !ok {
		b.Skip("suspicious_sand unavailable in registry")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = brushDustedOf(state)
	}
}

func BenchmarkR1708VaultStateOf(b *testing.B) {
	start, _, ok := vaultStateRange()
	if !ok {
		b.Skip("vault unavailable in registry")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = vaultStateOf(start)
	}
}

func BenchmarkR1708ComposterLevelOf(b *testing.B) {
	state, ok := composterStateWithLevel(5)
	if !ok {
		b.Skip("composter unavailable in registry")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = composterLevelOf(state)
	}
}

func BenchmarkR1708ShelfStateOf(b *testing.B) {
	state, ok := shelfState("minecraft:oak_shelf", "north", "unconnected", false, false)
	if !ok {
		b.Skip("oak_shelf unavailable in registry")
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = shelfStateOf(state)
	}
}
