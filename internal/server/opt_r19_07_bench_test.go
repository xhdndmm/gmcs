//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1907SpongeAbsorbTable(b *testing.B) {
	water, _ := registry.BlockStateWithProps("minecraft:water", map[string]string{"level": "0"})
	table := r1907SpongeAbsorbTable()
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if int(water) < len(table) {
			sink += table[water]
		}
		if r1907IsWaterOrWaterlogged(water) {
			sink++
		}
	}
	_ = sink
}

func BenchmarkR1907ConcreteStateLookup(b *testing.B) {
	powder, _ := registry.BlockStateWithProps("minecraft:white_concrete_powder", nil)
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if st, ok := concreteStateForPowderState(powder); ok {
			sink += st
		}
	}
	_ = sink
}

func BenchmarkR1907GlowLichenFaceAndMerge(b *testing.B) {
	st, _ := glowLichenStateForFace("north")
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s1, ok := glowLichenStateForFace("east"); ok {
			sink += s1
		}
		if s2, ok := glowLichenMergeFace(st, "up"); ok {
			sink += s2
		}
	}
	_ = sink
}

func BenchmarkR1907MushroomTemplate(b *testing.B) {
	spec, ok := megaMushroomSpecFor(mushroomRedBlockName)
	if !ok {
		b.Fatal("red mushroom spec unavailable")
	}
	var sink int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if tmpl, ok := r1907MegaMushroomTemplateFor(spec); ok {
			sink += len(tmpl.blocks) + tmpl.maxDX
		}
	}
	_ = sink
}

func BenchmarkR1907CropStateLookups(b *testing.B) {
	eggSt, _ := turtleEggState(3, 1)
	caneSt, _ := registry.BlockStateWithProps("minecraft:sugar_cane", map[string]string{"age": "7"})
	kelpSt, _ := kelpStateWithAge(12)
	cactusSt, _ := cactusStateWithAge(8)
	bambooSt, _ := registry.BlockStateWithProps("minecraft:bamboo", map[string]string{"age": "1", "leaves": "none", "stage": "0"})
	var sink int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if eggs, hatch, ok := turtleEggStateInfo(eggSt); ok {
			sink += eggs + hatch
		}
		if isSugarCaneState(caneSt) {
			sink++
		}
		if age, ok := kelpAge(kelpSt); ok {
			sink += age
		}
		if age, ok := cactusAge(cactusSt); ok {
			sink += age
		}
		if age, ok := bambooAge(bambooSt); ok {
			sink += age
		}
	}
	_ = sink
}

func BenchmarkR1907PistonAndCopperBulb(b *testing.B) {
	var s Server
	bulbSt, _ := registry.BlockStateWithProps("minecraft:copper_bulb", map[string]string{"lit": "false", "powered": "false"})
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += s.movingPistonBlockState("north", true)
		if isCopperBulbState(bulbSt) {
			sink++
		}
	}
	_ = sink
}

func BenchmarkR1907MergeFarmSimBoxes(b *testing.B) {
	var src [24]farmSimBox
	for i := range src {
		src[i] = farmSimBox{
			dim:   world.DimensionOverworld,
			minCX: (23 - i) * 3,
			maxCX: (23-i)*3 + 1,
			minCZ: (i % 5) * 4,
			maxCZ: (i%5)*4 + 1,
		}
	}
	var buf [24]farmSimBox
	var sink int
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf = src
		merged := mergeFarmSimBoxes(buf[:])
		if farmSimBoxContains(merged, world.DimensionOverworld, 10, 4) {
			sink++
		}
	}
	_ = sink
}
