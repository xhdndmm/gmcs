//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
)

func BenchmarkOptR1304_NearestRaiderPrey(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 128),
	}
	source := &mob{ID: 1, Kind: mobPillager, Dim: 0, X: 0, Y: 64, Z: 0}
	s.mobs[source.ID] = source
	for i := int32(2); i <= 64; i++ {
		m := &mob{
			ID:   i,
			Kind: mobVillager,
			Dim:  0,
			X:    float64(i%16) * 1.5,
			Y:    64,
			Z:    float64(i/16) * 1.5,
		}
		s.mobs[m.ID] = m
	}
	s.tickScratch.mobQuery.reset()
	s.ensureMobQueryIndexLocked()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.nearestRaiderPreyLocked(source) == nil {
			b.Fatal("expected prey")
		}
	}
}

func BenchmarkOptR1304_SkeletonStrafeStep(b *testing.B) {
	m := &mob{ID: 7, Kind: mobSkeleton, X: 0, Y: 64, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	var sum float64
	for i := 0; i < b.N; i++ {
		dx, dz := skeletonStrafeStep(m, 6.0, 4.0, 0.25)
		sum += dx + dz
	}
	if sum == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkOptR1304_JohnnyPrey(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 64),
	}
	v := &mob{ID: 1, Kind: mobVindicator, Dim: 0, X: 0, Y: 64, Z: 0, CustomName: "Johnny"}
	s.mobs[v.ID] = v
	for i := int32(2); i <= 48; i++ {
		m := &mob{
			ID:   i,
			Kind: mobZombie,
			Dim:  0,
			X:    float64(i%10) * 1.2,
			Y:    64,
			Z:    float64(i/10) * 1.2,
		}
		s.mobs[m.ID] = m
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.johnnyPreyLocked(v) == nil {
			b.Fatal("expected prey")
		}
	}
}

func BenchmarkOptR1304_RiptideSegmentDistSq(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sum float64
	for i := 0; i < b.N; i++ {
		sum += r1304SegmentDistanceSq(0, 65.62, 0, 0.6, 0.0, 0.8, 5.0, 3.0, 65.8, 3.5)
	}
	if sum < 0 {
		b.Fatal("negative distance")
	}
}

func BenchmarkOptR1304_AlertPiglinGroup(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 64),
	}
	src := &mob{ID: 1, Kind: mobPiglin, Dim: 0, X: 0, Y: 64, Z: 0}
	s.mobs[src.ID] = src
	for i := int32(2); i <= 48; i++ {
		m := &mob{
			ID:   i,
			Kind: mobPiglin,
			Dim:  0,
			X:    float64(i%8) * 1.5,
			Y:    64,
			Z:    float64(i/8) * 1.5,
		}
		s.mobs[m.ID] = m
	}
	s.tickScratch.mobQuery.reset()
	s.ensureMobQueryIndexLocked()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.alertPiglinGroupToAttackerLocked(src, mobPiglin, "Alex")
	}
}
