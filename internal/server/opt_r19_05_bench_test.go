//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR1905DragonActivityString(b *testing.B) {
	activities := [...]dragonBrainActivity{
		dragonActivityNone,
		dragonActivityOrbit,
		dragonActivityDive,
		dragonActivityPerch,
		dragonActivityTakeoff,
		dragonActivityStrafe,
	}
	var sink string
	for i := 0; i < b.N; i++ {
		sink = activities[i%len(activities)].String()
	}
	_ = sink
}

func BenchmarkR1905DragonAdvanceAlongPath(b *testing.B) {
	d := &dragonEntity{X: 0, Y: 70, Z: 0}
	d.ensureDragonNodes(nil)
	path := make([]int, 0, dragonNodeCount)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(d.Brain.Path) == 0 {
			path = append(path[:0], 0, 1, 2, 3)
			d.Brain.Path = path
			d.X, d.Y, d.Z = 0, 70, 0
		}
		d.advanceAlongDragonPath()
	}
}

func BenchmarkR1905SlimeSizeAndDamage(b *testing.B) {
	m := &mob{Kind: mobMagmaCube, Size: 4}
	var sink float32
	for i := 0; i < b.N; i++ {
		m.Size = (i % 4) + 1
		sink += slimeAttackDamage(m)
	}
	_ = sink
}

func BenchmarkR1905RaiderPreyKind(b *testing.B) {
	kinds := [...]mobKind{mobVillager, mobWanderingTrader, mobIronGolem, mobZombie, mobPillager, mobWitch}
	var sink int
	for i := 0; i < b.N; i++ {
		if raiderPreyKind(kinds[i%len(kinds)]) {
			sink++
		}
	}
	_ = sink
}

func BenchmarkR1905WrapDegrees(b *testing.B) {
	inputs := [...]float32{-539.5, -181.25, -90.0, 0.0, 90.0, 180.5, 359.75, 539.5, 725.0}
	var sink float32
	for i := 0; i < b.N; i++ {
		sink += wrapDegrees(inputs[i%len(inputs)])
	}
	_ = sink
}

func BenchmarkR1905WitchCachedSplashPotionItemID(b *testing.B) {
	var sink int32
	for i := 0; i < b.N; i++ {
		sink += witchCachedSplashPotionItemID()
	}
	_ = sink
}

func BenchmarkR1905SenseShulkerFarTargets(b *testing.B) {
	w := &world.World{}
	m := &mob{ID: 1, Kind: mobShulker, Dim: world.DimensionOverworld, X: 0, Y: 64, Z: 0}
	targets := make([]mobTargetPlayer, 16)
	for i := range targets {
		targets[i] = mobTargetPlayer{
			attackable: true,
			dim:        world.DimensionOverworld,
			x:          float64(32 + i*4),
			y:          64,
			z:          float64(32 + i*4),
		}
	}
	ctx := &aiContext{w: w, m: m, targets: targets}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		senseShulker(ctx)
	}
}
