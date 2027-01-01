//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR1303_AppendWitherBreakTargetsAir(b *testing.B) {
	w := openBenchWorld(b)
	m := &mob{Kind: mobWither, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5}
	var dst []pendingWitherBreak
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst = r1303AppendWitherBreakTargets(dst[:0], w, m)
	}
}

func BenchmarkOptR1303_WitherFightOutOfRange(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	p := &session{entityID: 1}
	p.setPlayerPosition(40.5, 64, 0.5, 0, 0)
	m := &mob{ID: 2, Kind: mobWither, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5, Health: 300, WitherBreakTicks: 20}
	ctx := &aiContext{
		s:      s,
		w:      w,
		m:      m,
		stats:  mobKinds[mobWither],
		senses: aiSenses{nearest: p, nearestDistance: 40, nearestDistanceSq: 1600},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.WitherBreakTicks = 20
		ctx.q.moves = ctx.q.moves[:0]
		witherFightTick(ctx)
	}
}

func BenchmarkOptR1303_ShulkerFightReuseLOS(b *testing.B) {
	w := openBenchWorld(b)
	s := &Server{}
	p := &session{entityID: 1}
	p.setPlayerPosition(6.5, 64, 0.5, 0, 0)
	m := &mob{ID: 2, Kind: mobShulker, Dim: world.DimensionOverworld, X: 0.5, Y: 64, Z: 0.5, ShulkerPeek: 100, ShootCooldown: 20}
	ctx := &aiContext{
		s:      s,
		w:      w,
		m:      m,
		stats:  mobKinds[mobShulker],
		senses: aiSenses{nearest: p, nearestDistance: 6, nearestDistanceSq: 36},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.ShootCooldown = 20
		m.ShulkerPeek = 100
		shulkerFightTick(ctx)
	}
}

func BenchmarkOptR1303_SlimeJumpSincos(b *testing.B) {
	var sink float64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		angle := float64(i%6283185) / 1000000
		sx, cz := math.Sincos(angle)
		sink += sx + cz
	}
	_ = sink
}
