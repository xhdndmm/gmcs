//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func buildBenchAdventurePayload(blockNames []string, tag string, props map[string]string) []byte {
	var buf []byte
	buf = protocol.AppendVarInt(buf, 1) // 1 predicate
	if tag != "" {
		buf = append(buf, 1) // has blocks
		buf = protocol.AppendVarInt(buf, 0)
		buf = protocol.AppendString(buf, tag)
	} else if len(blockNames) > 0 {
		buf = append(buf, 1) // has blocks
		buf = protocol.AppendVarInt(buf, int32(len(blockNames)+1))
		for _, name := range blockNames {
			id, ok := registry.StaticEntryID("minecraft:block", name)
			if !ok {
				panic("unknown block " + name)
			}
			buf = protocol.AppendVarInt(buf, id+1)
		}
	} else {
		buf = append(buf, 0) // wildcard
	}
	if len(props) > 0 {
		buf = append(buf, 1) // has state props
		buf = protocol.AppendVarInt(buf, int32(len(props)))
		for k, v := range props {
			buf = protocol.AppendString(buf, k)
			buf = append(buf, 1) // exact
			buf = protocol.AppendString(buf, v)
		}
	} else {
		buf = append(buf, 0)
	}
	buf = append(buf, 0) // hasNBT
	buf = append(buf, 0) // exactCount
	buf = append(buf, 0) // partialCount
	return buf
}

func BenchmarkR2201AdventureCanBreakBlockList(b *testing.B) {
	stoneState, err := registry.BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatal("stone state missing")
	}
	payload := buildBenchAdventurePayload([]string{"minecraft:dirt", "minecraft:cobblestone", "minecraft:stone"}, "", nil)
	s := Stack{
		ItemID:     1,
		Count:      1,
		Components: []RawComponent{{ID: ComponentCanBreak, Data: payload}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !s.AdventureCanBreak(stoneState) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR2201AdventureCanBreakTag(b *testing.B) {
	stoneState, err := registry.BlockStateID("minecraft:stone")
	if err != nil {
		b.Fatal("stone state missing")
	}
	payload := buildBenchAdventurePayload(nil, "minecraft:mineable/pickaxe", nil)
	s := Stack{
		ItemID:     1,
		Count:      1,
		Components: []RawComponent{{ID: ComponentCanBreak, Data: payload}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !s.AdventureCanBreak(stoneState) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR2201AdventureCanPlaceOnWithProps(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:farmland", map[string]string{"moisture": "7"})
	if !ok {
		b.Fatal("farmland state missing")
	}
	payload := buildBenchAdventurePayload([]string{"minecraft:farmland"}, "", map[string]string{"moisture": "7"})
	s := Stack{
		ItemID:     1,
		Count:      1,
		Components: []RawComponent{{ID: ComponentCanPlaceOn, Data: payload}},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !s.AdventureCanPlaceOn(state) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR2201InventoryAddMerge(b *testing.B) {
	var inv Inventory
	for i := 0; i < 18; i++ {
		inv.Set(i, Stack{ItemID: int32(100 + i), Count: 64})
	}
	inv.Set(18, Stack{ItemID: 1, Count: 10})
	add := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		inv.slots[18].Count = 10
		rem, _ := inv.Add(add)
		if rem != 0 {
			b.Fatalf("remaining %d", rem)
		}
	}
}

func BenchmarkR2201ApplyBlockStateProperties(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:farmland", map[string]string{"moisture": "0"})
	if !ok {
		b.Fatal("farmland state missing")
	}
	props := map[string]string{"moisture": "7"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, ok := ApplyBlockStateProperties(state, props)
		if !ok {
			b.Fatal("expected ok")
		}
	}
}
