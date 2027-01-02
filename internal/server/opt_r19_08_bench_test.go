//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func BenchmarkR1908RespawnAnchorMeta(b *testing.B) {
	state, _ := registry.BlockStateWithProps(respawnAnchorName, map[string]string{"charges": "2"})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		meta := r1908RespawnAnchorMetaCache()
		for c := 0; c <= 4; c++ {
			if meta.valid[c] && meta.states[c] == state {
				break
			}
		}
	}
}

func BenchmarkR1908EndCrystalBaseState(b *testing.B) {
	obsState, _ := registry.BlockStateIDs["minecraft:obsidian"]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isEndCrystalBaseState(obsState)
	}
}

func BenchmarkR1908PiglinBarterEntryForRoll(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = piglinBarterEntryForRoll(i % piglinBarterTotalWeight)
	}
}

func BenchmarkR1908OpenableSoundGroupOf(b *testing.B) {
	names := []string{
		"minecraft:oak_door",
		"minecraft:iron_door",
		"minecraft:waxed_weathered_copper_door",
		"minecraft:bamboo_trapdoor",
		"minecraft:crimson_door",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = openableSoundGroupOf(names[i%len(names)])
	}
}

func BenchmarkR1908GossipTypeByID(b *testing.B) {
	ids := []string{"major_negative", "minor_negative", "minor_positive", "major_positive", "trading"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = gossipTypeByID(ids[i%len(ids)])
	}
}

func BenchmarkR1908HopperCommitShared(b *testing.B) {
	var st hopperState
	backing := hopperSlotBacking{state: &st}
	before := make([]item.Stack, hopperSlots)
	working := make([]item.Stack, hopperSlots)
	working[0] = item.Stack{ItemID: 1, Count: 16}
	working[2] = item.Stack{ItemID: 2, Count: 8}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st.slots = [hopperSlots]item.Stack{}
		_, _ = backing.commitShared(before, working)
	}
}
