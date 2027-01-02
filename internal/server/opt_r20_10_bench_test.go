package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR2010RedstoneStateLookups(b *testing.B) {
	s := &Server{}
	stoneID := registry.BlockStateIDs["minecraft:stone"]
	wireID := registry.BlockStateIDs["minecraft:redstone_wire"]
	repeaterID := registry.BlockStateIDs["minecraft:repeater"]
	lampID := registry.BlockStateIDs["minecraft:redstone_lamp"]
	r2010InitPropTables()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.shouldConnectWireTo(repeaterID, "north")
		_ = s.shouldConnectWireTo(wireID, "east")
		_ = s.faceSturdy(stoneID, "up")
		_, _ = r2010LampLitState(lampID)
	}
}

func BenchmarkR2010FluidSpreadContext(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	origin := [3]int{0, 64, 0}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ctx := acquireFluidSpreadContext(s, w)
		ctx.r2010SetOrigin(origin)
		_ = ctx.blockState([3]int{1, 64, 0})
		_ = ctx.blockState([3]int{1, 64, 1})
		_ = ctx.isHole([3]int{2, 64, 0})
		releaseFluidSpreadContext(ctx)
	}
}

func BenchmarkR2010HopperInsertChest(b *testing.B) {
	items := make([]item.Stack, 27)
	diamond, _ := item.FromName("minecraft:diamond", 1)
	items[0] = item.Stack{ItemID: diamond.ItemID, Count: 64}
	items[1] = item.Stack{ItemID: diamond.ItemID, Count: 32}
	t := &transferTarget{
		kind:  transferChest,
		items: items,
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		items[1].Count = 32
		t.touched = t.touched[:0]
		_ = t.insert(diamond, "up")
	}
}

func BenchmarkR2010ContainerSlotEncodeScratch(b *testing.B) {
	diamond, _ := item.FromName("minecraft:diamond", 1)
	const n = 63
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sc := r2010AcquireSlotEncodeScratch(n)
		buf := sc.buf
		ranges := sc.ranges
		for j := 0; j < n; j++ {
			start := len(buf)
			buf = diamond.AppendSlot(buf)
			ranges[j] = [2]int{start, len(buf)}
		}
		sc.buf = buf
		slots := sc.slots
		for j, r := range ranges {
			slots[j] = buf[r[0]:r[1]]
		}
		r2010ReleaseSlotEncodeScratch(sc)
	}
}

func BenchmarkR2010LootSelectPoolLuck0(b *testing.B) {
	raw := []byte(`{
		"type": "minecraft:chest",
		"pools": [{
			"rolls": 1,
			"entries": [
				{"type": "minecraft:item", "name": "minecraft:iron_ingot", "weight": 10},
				{"type": "minecraft:item", "name": "minecraft:gold_ingot", "weight": 5},
				{"type": "minecraft:item", "name": "minecraft:diamond", "weight": 1},
				{"type": "minecraft:item", "name": "minecraft:coal", "weight": 20},
				{"type": "minecraft:item", "name": "minecraft:stick", "weight": 15}
			]
		}]
	}`)
	table, err := parseLootTable(raw)
	if err != nil {
		b.Fatalf("parseLootTable: %v", err)
	}
	s := &Server{}
	ctx := lootRollContext{Luck: 0}
	pool := &table.Pools[0]
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = r2010SelectLootEntryFromPool(s, pool, ctx)
	}
}
