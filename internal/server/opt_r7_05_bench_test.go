//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkOptR705_TickMobEffectsIdle(b *testing.B) {
	s := &Server{}
	m := &mob{
		ID:     1,
		Kind:   mobZombie,
		Dim:    world.DimensionOverworld,
		Health: 20,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.tickMobEffects(m)
	}
}

func BenchmarkOptR705_TickMobEffectsActive(b *testing.B) {
	s := &Server{}
	m := &mob{
		ID:     1,
		Kind:   mobZombie,
		Dim:    world.DimensionOverworld,
		Health: 20,
	}
	m.Effects[registry.MobEffectSpeed] = mobEffectInstance{active: true, duration: 1_000_000_000, amplifier: 1, nextTick: 0}
	m.Effects[registry.MobEffectPoison] = mobEffectInstance{active: true, duration: 1_000_000_000, amplifier: 0, nextTick: 1_000_000_000}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.tickMobEffects(m)
	}
}

func BenchmarkOptR705_FishSchoolTryJoin(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 128)}
	for i := int32(1); i <= 120; i++ {
		kind := mobZombie
		x := float64(i * 5)
		if i <= 6 {
			kind = mobCod
			x = float64(i)
		}
		s.mobs[i] = &mob{
			ID:   i,
			Kind: kind,
			Dim:  world.DimensionOverworld,
			X:    x,
			Y:    60,
			Z:    0,
		}
	}
	leader := s.mobs[1]
	ctx := &aiContext{s: s, m: leader}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for id := int32(1); id <= 6; id++ {
			s.mobs[id].FishSchoolLeaderID = 0
			s.mobs[id].FishSchoolSize = 0
			s.mobs[id].FishSchoolNextJoinTicks = 0
		}
		fishSchoolTryJoin(ctx)
	}
}

func BenchmarkOptR705_FishSchoolLeaderCleanup(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 128)}
	for i := int32(1); i <= 120; i++ {
		kind := mobZombie
		x := float64(i * 5)
		if i <= 4 {
			kind = mobCod
			x = float64(i)
		}
		s.mobs[i] = &mob{
			ID:   i,
			Kind: kind,
			Dim:  world.DimensionOverworld,
			X:    x,
			Y:    60,
			Z:    0,
		}
	}
	leader := s.mobs[1]
	leader.FishSchoolSize = 4
	ctx := &aiContext{s: s, m: leader}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fishSchoolLeaderCleanup(ctx)
	}
}

func BenchmarkOptR705_PhantomCircleTick(b *testing.B) {
	s := &Server{}
	m := &mob{
		ID:   1,
		Kind: mobPhantom,
		Dim:  world.DimensionOverworld,
		X:    0,
		Y:    80,
		Z:    0,
		Path: nil,
		NoAI: false,
	}
	ps := m.phantomState()
	ps.Flags = phantomFlagAnchorSet | phantomFlagOrbitActive
	ps.AnchorX, ps.AnchorY, ps.AnchorZ = 0, 80, 0
	ps.Distance = 10
	ps.Height = 0
	ps.Clockwise = 1
	ps.TargetX, ps.TargetY, ps.TargetZ = 10, 76, 0
	w, err := world.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	ctx := &aiContext{s: s, m: m, w: w, stats: mobKinds[mobPhantom]}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.X, m.Y, m.Z = 0, 80, 0
		m.PathCooldown = 100
		phantomCircleTick(ctx)
	}
}

func BenchmarkOptR705_RavagerStateTickIdle(b *testing.B) {
	s := &Server{}
	m := &mob{
		ID:   1,
		Kind: mobRavager,
		Dim:  world.DimensionOverworld,
	}
	ctx := &aiContext{s: s, m: m}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ravagerStateTick(ctx)
	}
}

func BenchmarkOptR705_DragonFindPath(b *testing.B) {
	d := &dragonEntity{
		Nodes:      dragonNodesFor(nil),
		NodesReady: true,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = d.dragonFindPath(0, 6, 0)
	}
}

func BenchmarkOptR705_DragonFindPathInner(b *testing.B) {
	d := &dragonEntity{
		Nodes:      dragonNodesFor(nil),
		NodesReady: true,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = d.dragonFindPath(12, 16, 12)
	}
}

func BenchmarkOptR705_MobFlyingNodeClear(b *testing.B) {
	s := &Server{}
	w, err := world.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.mobFlyingNodeClear(w, 0, 80, 0, mobPhantom)
	}
}
