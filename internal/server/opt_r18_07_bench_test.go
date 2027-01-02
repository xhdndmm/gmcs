package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1807LeafLitterSupport(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("stone state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1807IsLeafLitterSupportState(stone)
		_ = r1807IsLeafLitterSupportState(world.AirBlock)
	}
}

func BenchmarkR1807MossReplaceable(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("stone state missing")
	}
	table := r1807MossReplaceableTable()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r1807IsMossReplaceableWithTable(table, stone)
		_ = isMossReplaceable(stone)
	}
}

func BenchmarkR1807CandleLookup(b *testing.B) {
	candle, ok := registry.BlockStateWithProps("minecraft:red_candle", map[string]string{
		"candles": "1", "lit": "false", "waterlogged": "false",
	})
	if !ok {
		b.Skip("red_candle state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1308LookupCandleLit(candle)
	}
}

func BenchmarkR1807BedLookup(b *testing.B) {
	table, ok := registry.PlacementBeds["minecraft:red_bed"]
	if !ok {
		b.Skip("red_bed missing")
	}
	state := table[0][0]
	beds := r1807BedStateTable()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = r1807LookupBed(beds, state)
	}
}

func BenchmarkR1807CopperOxLookup(b *testing.B) {
	state, ok := registry.BlockStateIDs["minecraft:copper_block"]
	if !ok {
		b.Skip("copper_block state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isOxidizableCopperState(state)
	}
}

func BenchmarkR1807CoralLookup(b *testing.B) {
	state, ok := registry.BlockStateIDs["minecraft:tube_coral_block"]
	if !ok {
		b.Skip("tube_coral_block state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = coralNameOfState(state)
	}
}

func BenchmarkR1807BlockSpreadFlags(b *testing.B) {
	grass, ok := registry.BlockStateIDs["minecraft:grass_block"]
	if !ok {
		b.Skip("grass_block state missing")
	}
	dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		b.Skip("dirt state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = spreadingDirtName(grass)
		_ = spreadingDirtCanSurviveAbove(dirt)
	}
}

func BenchmarkR1807NoteBlockLookup(b *testing.B) {
	nb, ok := registry.BlockStateWithProps("minecraft:note_block", map[string]string{
		"instrument": "harp", "note": "0", "powered": "false",
	})
	if !ok {
		b.Skip("note_block state missing")
	}
	t := r1807NoteBlockTable()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isNoteBlockState(nb)
		_, _ = r1807LookupNoteBlock(t, nb)
	}
}

func BenchmarkR1807RedstoneSoundLookup(b *testing.B) {
	leverOff, ok := registry.BlockStateWithProps("minecraft:lever", map[string]string{
		"face": "wall", "facing": "north", "powered": "false",
	})
	if !ok {
		b.Skip("lever off state missing")
	}
	leverOn, ok := registry.BlockStateWithProps("minecraft:lever", map[string]string{
		"face": "wall", "facing": "north", "powered": "true",
	})
	if !ok {
		b.Skip("lever on state missing")
	}
	var srv Server
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.playRedstoneComponentSound(world.DimensionOverworld, [3]int{0, 64, 0}, leverOff, leverOn)
	}
}

func BenchmarkR1807SpecialSupportFlags(b *testing.B) {
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		b.Skip("stone state missing")
	}
	vine, ok := registry.BlockStateIDs["minecraft:cave_vines"]
	if !ok {
		b.Skip("cave_vines state missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = isCaveVinesState(vine)
		_ = sturdyBottomFace(stone)
		_, _ = bigDripleafNameOfState(stone)
	}
}
