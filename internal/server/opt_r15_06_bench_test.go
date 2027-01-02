package server

import (
	"testing"

	"gmcs/internal/world"
)

func r1506SampleStates(names ...string) []uint16 {
	states := []uint16{world.AirBlock}
	for _, name := range names {
		if r := computeBlockStateRange(name); r.valid {
			states = append(states, r.min)
		}
	}
	return states
}

func BenchmarkR1506FluidReplaceable(b *testing.B) {
	var s Server
	states := r1506SampleStates("minecraft:water", "minecraft:lava", "minecraft:stone", "minecraft:oak_planks")
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		sink = s.fluidReplaceable(states[i%len(states)])
	}
	_ = sink
}

func BenchmarkR1506PistonFlagsOf(b *testing.B) {
	states := r1506SampleStates("minecraft:stone", "minecraft:obsidian", "minecraft:piston", "minecraft:chest")
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		f, _ := r1506PistonFlagsOf(states[i%len(states)])
		sink ^= f
	}
	_ = sink
}

func BenchmarkR1506PistonResolverPool(b *testing.B) {
	var s Server
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := s.r1506AcquirePistonResolver(nil, [3]int{0, 64, 0}, "north", true)
		r1506ReleasePistonResolver(r)
	}
}

func BenchmarkR1506DispenserStateChecks(b *testing.B) {
	states := r1506SampleStates("minecraft:grass_block", "minecraft:tnt", "minecraft:stone")
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		st := states[i%len(states)]
		sink = r1506DispenserIsGrassBlock(st) || r1506DispenserIsTNT(st)
	}
	_ = sink
}

func BenchmarkR1506SculkBlockKindOf(b *testing.B) {
	states := r1506SampleStates("minecraft:sculk", "minecraft:sculk_vein", "minecraft:sculk_sensor", "minecraft:sculk_shrieker", "minecraft:sculk_catalyst", "minecraft:stone")
	b.ResetTimer()
	var sink sculkBlockKind
	for i := 0; i < b.N; i++ {
		sink = sculkBlockKindOf(states[i%len(states)])
	}
	_ = sink
}

func BenchmarkR1506FarmTickKindTable(b *testing.B) {
	table := r1506FarmTickKindTable()
	states := r1506SampleStates("minecraft:wheat", "minecraft:sugar_cane", "minecraft:grass_block", "minecraft:oak_sapling", "minecraft:cactus", "minecraft:stone")
	b.ResetTimer()
	var sink r1506FarmTickKind
	for i := 0; i < b.N; i++ {
		st := states[i%len(states)]
		if int(st) < len(table) {
			sink = table[st]
		}
	}
	_ = sink
}
