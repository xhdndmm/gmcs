package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1805AxolotlHuntsKind(b *testing.B) {
	kinds := [8]mobKind{
		mobDrowned, mobGuardian, mobCod, mobPufferfish,
		mobZombie, mobCreeper, mobPig, mobVillager,
	}
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		if axolotlHuntsKind(kinds[i&7]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR1805RavagerLeavesBitset(b *testing.B) {
	oakLeaves, _ := registry.BlockStateWithProps("minecraft:oak_leaves", nil)
	stone, _ := registry.BlockStateWithProps("minecraft:stone", nil)
	states := [4]uint16{world.AirBlock, oakLeaves, stone, oakLeaves}
	bs := r1805RavagerLeavesBitset()
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		if bs.has(states[i&3]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR1805WitherBreakableBitset(b *testing.B) {
	stone, _ := registry.BlockStateWithProps("minecraft:stone", nil)
	bedrock, _ := registry.BlockStateWithProps("minecraft:bedrock", nil)
	obsidian, _ := registry.BlockStateWithProps("minecraft:obsidian", nil)
	states := [4]uint16{world.AirBlock, stone, bedrock, obsidian}
	bs := r1805WitherBreakableBitset()
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		if bs.has(states[i&3]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR1805EndermanCarriedCanSurvive(b *testing.B) {
	poppy, _ := registry.BlockStateWithProps("minecraft:poppy", nil)
	dirt, _ := registry.BlockStateWithProps("minecraft:dirt", nil)
	stone, _ := registry.BlockStateWithProps("minecraft:stone", nil)
	soulSoil, _ := registry.BlockStateWithProps("minecraft:soul_soil", nil)
	pairs := [4][2]uint16{
		{poppy, dirt},
		{poppy, stone},
		{poppy, soulSoil},
		{stone, stone},
	}
	b.ReportAllocs()
	var hit int
	for i := 0; i < b.N; i++ {
		p := pairs[i&3]
		if endermanCarriedCanSurvive(p[0], p[1]) {
			hit++
		}
	}
	_ = hit
}

func BenchmarkR1805FishSchoolTryJoin(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 16)}
	for id := int32(1); id <= 12; id++ {
		s.mobs[id] = &mob{
			ID:   id,
			Kind: mobCod,
			Dim:  world.DimensionOverworld,
			X:    float64(id) * 0.5,
			Y:    62,
			Z:    0,
		}
	}
	m := s.mobs[1]
	ctx := &aiContext{s: s, m: m}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.FishSchoolLeaderID = 0
		m.FishSchoolSize = 0
		for id := int32(2); id <= 12; id++ {
			s.mobs[id].FishSchoolLeaderID = 0
			s.mobs[id].FishSchoolSize = 0
		}
		fishSchoolTryJoin(ctx)
	}
}
