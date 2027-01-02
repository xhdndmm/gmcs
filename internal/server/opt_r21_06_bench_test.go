package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func r2106BenchBlockState(name string) uint16 {
	id, ok := registry.BlockStateIDs[name]
	if !ok {
		return 0
	}
	return id
}

func BenchmarkR2106ObserverInfo(b *testing.B) {
	observer := r2106BenchBlockState("minecraft:observer")
	stone := r2106BenchBlockState("minecraft:stone")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = r2106ObserverInfo(observer)
		} else {
			_, _ = r2106ObserverInfo(stone)
		}
	}
}

func BenchmarkR2106RepeaterInfo(b *testing.B) {
	repeater := r2106BenchBlockState("minecraft:repeater")
	stone := r2106BenchBlockState("minecraft:stone")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = r2106RepeaterInfo(repeater)
		} else {
			_, _ = r2106RepeaterInfo(stone)
		}
	}
}

func BenchmarkR2106ComparatorInfo(b *testing.B) {
	comparator := r2106BenchBlockState("minecraft:comparator")
	stone := r2106BenchBlockState("minecraft:stone")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = r2106ComparatorInfo(comparator)
		} else {
			_, _ = r2106ComparatorInfo(stone)
		}
	}
}

func BenchmarkR2106CauldronAnalogSignal(b *testing.B) {
	waterCauldron := r2106BenchBlockState("minecraft:water_cauldron")
	stone := r2106BenchBlockState("minecraft:stone")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_, _ = cauldronAnalogSignal(waterCauldron)
		} else {
			_, _ = cauldronAnalogSignal(stone)
		}
	}
}

func BenchmarkR2106PistonMetaAndBase(b *testing.B) {
	piston := r2106BenchBlockState("minecraft:piston")
	sticky := r2106BenchBlockState("minecraft:sticky_piston")
	obsidian := r2106BenchBlockState("minecraft:obsidian")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		switch i & 3 {
		case 0:
			_, _ = r2106PistonBaseInfo(piston)
		case 1:
			_, _ = r2106PistonBaseInfo(sticky)
		case 2:
			_, _ = r2106PistonMeta(obsidian)
		default:
			_, _ = r2106PistonMeta(piston)
		}
	}
}

func BenchmarkR2106PistonIsPushable(b *testing.B) {
	s := &Server{}
	stone := r2106BenchBlockState("minecraft:stone")
	obsidian := r2106BenchBlockState("minecraft:obsidian")
	pos := [3]int{0, 64, 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_ = s.pistonIsPushable(nil, stone, pos, "north", false, "north")
		} else {
			_ = s.pistonIsPushable(nil, obsidian, pos, "north", false, "north")
		}
	}
}

func BenchmarkR2106BlockBreakDenied(b *testing.B) {
	s := &Server{}
	player := &session{}
	stone := r2106BenchBlockState("minecraft:stone")
	cmdBlock := r2106BenchBlockState("minecraft:command_block")
	held := item.Stack{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_ = s.blockBreakDenied(player, held, stone)
		} else {
			_ = s.blockBreakDenied(player, held, cmdBlock)
		}
	}
}

func BenchmarkR2106BreakHasWindowHooks(b *testing.B) {
	s := &Server{}
	stone := r2106BenchBlockState("minecraft:stone")
	chest := r2106BenchBlockState("minecraft:chest")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_ = s.breakHasWindowHooks(stone)
		} else {
			_ = s.breakHasWindowHooks(chest)
		}
	}
}

func BenchmarkR2106BlockDrops(b *testing.B) {
	s := &Server{}
	stone := r2106BenchBlockState("minecraft:stone")
	dirt := r2106BenchBlockState("minecraft:dirt")
	held := item.Stack{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&1 == 0 {
			_ = s.blockDrops(stone, held)
		} else {
			_ = s.blockDrops(dirt, held)
		}
	}
}

func BenchmarkR2106BlockStateChecks(b *testing.B) {
	beacon := r2106BenchBlockState("minecraft:beacon")
	prismarine := r2106BenchBlockState("minecraft:prismarine")
	cake := r2106BenchBlockState("minecraft:cake")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		switch i & 3 {
		case 0:
			_ = isBeaconState(beacon)
		case 1:
			_ = isConduitFrameState(prismarine)
		case 2:
			_, _ = cakeBitesOf(cake)
		default:
			_, _ = jukeboxState(true)
		}
	}
}
