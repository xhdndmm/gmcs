package server

import (
	"math"
	"testing"
)

func BenchmarkR2004NautilusEnforceSaddleHomeCorner(b *testing.B) {
	ctx := &aiContext{
		m: &mob{
			Saddle:        true,
			SaddleHomeSet: true,
			SaddleHomeX:   10,
			SaddleHomeZ:   10,
			X:             0,
			Z:             0,
		},
		stats: mobStats{walkSpeed: 0.08},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if nautilusEnforceSaddleHome(ctx) {
			b.Fatal("expected corner (10,10) inside radius 16 to return false")
		}
	}
}

func BenchmarkR2004NautilusEnforceSaddleHomeCornerOld(b *testing.B) {
	m := &mob{
		Saddle:        true,
		SaddleHomeSet: true,
		SaddleHomeX:   10,
		SaddleHomeZ:   10,
		X:             0,
		Z:             0,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dx := m.SaddleHomeX - m.X
		dz := m.SaddleHomeZ - m.Z
		if math.Abs(dx)+math.Abs(dz) <= 15.9999 {
			continue
		}
		if math.Hypot(dx, dz) > 16 {
			b.Fatal("expected corner (10,10) inside radius 16 to return false")
		}
	}
}

func BenchmarkR2004SincosWanderAngle(b *testing.B) {
	var sink float64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		angle := float64(uint64(i)%6283185) / 1000000
		sin, cos := math.Sincos(angle)
		sink += cos*6 + sin*6
	}
	if math.IsNaN(sink) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2004SeparateSinCosWanderAngle(b *testing.B) {
	var sink float64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		angle := float64(uint64(i)%6283185) / 1000000
		sink += math.Cos(angle)*6 + math.Sin(angle)*6
	}
	if math.IsNaN(sink) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2004CreakingAttackCooldownFast(b *testing.B) {
	m := &mob{Kind: mobCreaking}
	var sink int
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if m.Kind == mobCreaking {
			sink += creakingAttackIntervalTicks
		} else {
			sink += mobAttackCooldownFor(m, mobAttackCooldown)
		}
	}
	if sink == 0 {
		b.Fatal("unexpected zero")
	}
}

func BenchmarkR2004CreakingAttackCooldownOld(b *testing.B) {
	m := &mob{Kind: mobCreaking}
	var sink int
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cd := mobAttackCooldownFor(m, mobAttackCooldown)
		if m.Kind == mobCreaking {
			cd = creakingAttackIntervalTicks
		}
		sink += cd
	}
	if sink == 0 {
		b.Fatal("unexpected zero")
	}
}
