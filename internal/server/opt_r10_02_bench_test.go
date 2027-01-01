//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR1002_WrapDegreesInRange(b *testing.B) {
	var sink float32
	for i := 0; i < b.N; i++ {
		sink += wrapDegrees(float32(i%359 - 179))
	}
	if sink == 123456789 {
		b.Fatal("unreachable")
	}
}

func BenchmarkOptR1002_SkeletonStrafeOutOfRange(b *testing.B) {
	m := &mob{ID: 1, Kind: mobSkeleton, X: 0, Z: 0}
	var sink float64
	for i := 0; i < b.N; i++ {
		dx, dz := skeletonStrafeStep(m, 30, 30, 0.25)
		sink += dx + dz
	}
	if sink != 0 {
		b.Fatalf("expected 0, got %v", sink)
	}
}

func BenchmarkOptR1002_SkeletonStrafeInRange(b *testing.B) {
	m := &mob{ID: 1, Kind: mobSkeleton, X: 0, Z: 0}
	var sink float64
	for i := 0; i < b.N; i++ {
		dx, dz := skeletonStrafeStep(m, 8, 6, 0.25)
		sink += dx + dz
	}
	if sink == 123456789 {
		b.Fatal("unreachable")
	}
}

func BenchmarkOptR1002_NautilusSaddleHomeInside(b *testing.B) {
	m := &mob{
		ID:            1,
		Kind:          mobNautilus,
		Saddle:        true,
		SaddleHomeSet: true,
		SaddleHomeX:   0,
		SaddleHomeZ:   0,
		X:             5,
		Z:             5,
	}
	ctx := &aiContext{m: m}
	for i := 0; i < b.N; i++ {
		if nautilusEnforceSaddleHome(ctx) {
			b.Fatal("expected inside saddle home")
		}
	}
}

func BenchmarkOptR1002_TargetSightSameVoxel(b *testing.B) {
	w, err := world.OpenDimension(b.TempDir(), world.FlatGenerator{}, world.DimensionOverworld)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !aiTargetSightSegmentClear(w, 10.2, 64.2, 10.2, 10.8, 64.8, 10.8) {
			b.Fatal("expected clear")
		}
	}
}

func BenchmarkOptR1002_CreeperAvoidFarCats(b *testing.B) {
	s := &Server{mobs: make(map[int32]*mob, 16)}
	creeper := &mob{ID: 1, Kind: mobCreeper, Dim: world.DimensionOverworld, X: 0, Z: 0}
	s.mobs[creeper.ID] = creeper
	for i := int32(2); i <= 16; i++ {
		cat := &mob{ID: i, Kind: mobCat, Dim: world.DimensionOverworld, X: float64(i * 10), Z: float64(i * 10)}
		s.mobs[cat.ID] = cat
	}
	s.tickScratch.mobQuery.reset()
	s.ensureMobQueryIndexLocked()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s.nearestCreeperFelineLocked(creeper) != nil {
			b.Fatal("expected nil")
		}
	}
}

func BenchmarkOptR1002_MobQueryResetEmpty(b *testing.B) {
	var idx mobQueryIndex
	for i := 0; i < b.N; i++ {
		idx.reset()
	}
}
