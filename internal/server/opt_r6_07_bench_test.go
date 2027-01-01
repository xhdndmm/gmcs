//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR607_TickDragonBreathIdle(b *testing.B) {
	s := &Server{}
	players := []*session{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickDragonBreath(players)
	}
}

func BenchmarkOptR607_TickDragonBreathActive(b *testing.B) {
	s := &Server{}
	d := &dragonEntity{
		ID: 1,
		BreathClouds: []*dragonBreathCloud{
			{
				ID:            10,
				dim:           world.DimensionEnd,
				x:             0,
				y:             64,
				z:             0,
				radius:        4.0,
				age:           20,
				remaining:     600,
				configured:    true,
				maxRadius:     7.0,
				radiusPerTick: dragonBreathCloudRadiusPerTick,
				waitTicks:     20,
				reapplyTicks:  20,
				damage:        6,
			},
		},
	}
	s.dragon = d
	s.mobs = make(map[int32]*mob, 16)
	for i := int32(1); i <= 16; i++ {
		s.mobs[i] = &mob{
			ID:     i,
			Kind:   mobZombie,
			Dim:    world.DimensionEnd,
			X:      float64(i) * 3.0,
			Y:      64,
			Z:      0,
			Health: 20,
		}
	}
	players := []*session{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.BreathClouds[0].remaining = 600
		d.BreathClouds[0].age = 39
		d.BreathClouds[0].radius = 4.0
		s.tickDragonBreath(players)
	}
}

func BenchmarkOptR607_TickMobEnvironment(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	m := &mob{
		ID:     1,
		Kind:   mobPig,
		Dim:    world.DimensionOverworld,
		X:      0,
		Y:      64,
		Z:      0,
		Health: 10,
	}
	box := mobBox(m.X, m.Y, m.Z)
	var blocks environmentBlocks
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickMobEnvironmentWithBlocksState(w, m, box, blocks, false, false, world.AirBlock)
	}
}

func BenchmarkOptR607_WalkNeighborDangerMalus(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	b.ReportAllocs()
	b.ResetTimer()
	var sum float64
	for i := 0; i < b.N; i++ {
		sum += walkNeighborDangerMalus(w, 0, 64, 0, false)
	}
	_ = sum
}

func BenchmarkOptR607_FlyPathTypeAt(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	b.ReportAllocs()
	b.ResetTimer()
	var sum pathType
	for i := 0; i < b.N; i++ {
		sum += flyPathTypeAt(w, 0, 80, 0)
	}
	_ = sum
}

func BenchmarkOptR607_DragonTakeoffTarget(b *testing.B) {
	s := &Server{}
	d := &dragonEntity{
		ID:      1,
		X:       0,
		Y:       64,
		Z:       0,
		HeadYaw: 0,
		Phase:   dragonPhaseTakeoff,
	}
	d.ensureDragonNodes(nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.dragonTakeoffTargetLocked(d)
	}
}

func BenchmarkOptR607_TickDolphinGuideMove(b *testing.B) {
	s := newTestHeadlessServer(b, 1)
	w := s.worldFor(world.DimensionOverworld)
	m := &mob{
		ID:   1,
		Kind: mobDolphin,
		Dim:  world.DimensionOverworld,
		X:    0,
		Y:    62,
		Z:    0,
	}
	m.dolphinState().GuideTicks = 100000
	m.dolphinState().GuideX = 100
	m.dolphinState().GuideZ = 100
	ctx := &aiContext{s: s, w: w, m: m, players: []*session{}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.dolphinState().GuideTicks = 100000
		m.X, m.Z = 0, 0
		s.tickDolphinGuideMove(ctx, 0.2)
	}
}
