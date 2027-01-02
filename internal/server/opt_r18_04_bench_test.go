//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func BenchmarkR1804BrainActivityString(b *testing.B) {
	activities := [...]brainActivity{
		brainActivityNone,
		brainActivityCore,
		brainActivityIdle,
		brainActivityWork,
		brainActivityPlay,
		brainActivityRest,
		brainActivityPanic,
		brainActivityFight,
		brainActivityHunt,
		brainActivityPlayDead,
	}
	var sink string
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = activities[i%len(activities)].String()
	}
	_ = sink
}

func BenchmarkR1804ValidateBrainSpec(b *testing.B) {
	noop := func(*aiContext) {}
	spec := &brainSpec{
		activities: []brainActivitySpec{
			{activity: brainActivityCore, priority: 0, tick: noop},
			{activity: brainActivityFight, priority: 1, tick: noop},
			{activity: brainActivityPanic, priority: 2, tick: noop},
			{activity: brainActivityHunt, priority: 3, tick: noop},
			{activity: brainActivityWork, priority: 4, tick: noop},
			{activity: brainActivityRest, priority: 5, tick: noop},
			{activity: brainActivityPlay, priority: 6, tick: noop},
			{activity: brainActivityIdle, priority: 7, tick: noop},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := validateBrainSpec(spec); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1804HoldsTrident(b *testing.B) {
	id, ok := registry.ItemIDs["minecraft:trident"]
	if !ok {
		b.Skip("minecraft:trident missing from registry")
	}
	m := &mob{Kind: mobDrowned}
	m.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: id, Count: 1}
	var sink bool
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = r1804HoldsTrident(m)
	}
	_ = sink
}

func BenchmarkR1804TamableLookup(b *testing.B) {
	kinds := [...]mobKind{mobWolf, mobCat, mobParrot, mobZombieNautilus, mobCow, mobZombie}
	table := r1804TamableNotZombieNautilus()
	var sink bool
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = table[kinds[i%len(kinds)]]
	}
	_ = sink
}

func BenchmarkR1804ResolveZombieTargets(b *testing.B) {
	ctx := &aiContext{
		m:     &mob{Kind: mobZombie, X: 10, Y: 64, Z: 10},
		stats: mobStats{followRange: 35},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p, d, prey := resolveZombieTargets(ctx)
		if p != nil || d != 0 || prey != nil {
			b.Fatal("unexpected target")
		}
	}
}

func BenchmarkR1804BlockStateWithPropsCheck(b *testing.B) {
	state, ok := registry.BlockStateWithProps("minecraft:red_bed", nil)
	if !ok {
		b.Skip("minecraft:red_bed missing from registry")
	}
	flags := getAIStateFlags()
	flagsLen := len(flags)
	var sink bool
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = int(state) < flagsLen && flags[state]&aiStateFlagBed != 0
	}
	_ = sink
}
