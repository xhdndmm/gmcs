//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR2006PatrolNearVillagePOI(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 512),
	}
	for i := int32(1); i <= 500; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobZombie,
			Dim:  world.DimensionOverworld,
			X:    float64(i * 2),
			Z:    float64(i * 2),
		}
	}
	for i := int32(501); i <= 504; i++ {
		s.mobs[i] = &mob{
			ID:         i,
			Kind:       mobVillager,
			Dim:        world.DimensionOverworld,
			X:          200 + float64(i-501)*4,
			Z:          200,
			HasJobSite: true,
		}
	}
	s.entityMu.Lock()
	_ = s.ensureMobQueryIndexLocked()
	s.entityMu.Unlock()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.isNearVillagePOI(world.DimensionOverworld, 0, 0, patrolVillageAvoidRadius)
	}
}

func BenchmarkR2006PlayerKnockback(b *testing.B) {
	s := &Server{}
	target := &session{entityID: 1, writer: io.Discard}
	target.gameMode.Store(0)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.applyPlayerKnockback(target, 3.5, -2.1, 0.4)
	}
}

func BenchmarkR2006FoxPounceScan(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 256),
	}
	fox := &mob{ID: 1, Kind: mobFox, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	s.mobs[1] = fox
	for i := int32(2); i <= 200; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobCow,
			Dim:  world.DimensionOverworld,
			X:    float64(i),
			Z:    float64(i),
		}
	}
	for i := int32(201); i <= 205; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobChicken,
			Dim:  world.DimensionOverworld,
			X:    20 + float64(i-201)*3,
			Z:    20,
		}
	}
	w := &world.World{}
	var moves []pendingMove
	var envs []mobEnvironment

	s.entityMu.Lock()
	_ = s.ensureMobQueryIndexLocked()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.tickFoxPounce(w, fox, &moves, &envs)
	}
	s.entityMu.Unlock()
}

func BenchmarkR2006WitherBreakTargets(b *testing.B) {
	s := &Server{}
	w := &world.World{}
	m := &mob{ID: 1, Kind: mobWither, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	_ = r1305WitherBreakableStates()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.witherBreakTargets(w, m)
	}
}

func BenchmarkR2006WardenSonicBoomRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = wardenSonicBoomInRange(10.5, 4.0)
	}
}

func BenchmarkR2006WolfTailAngle(b *testing.B) {
	m := &mob{ID: 1, Kind: mobWolf, Tamed: true, Health: 30}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = wolfTailAngle(m)
	}
}
