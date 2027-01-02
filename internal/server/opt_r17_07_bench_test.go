package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR1707DragonCrystalBeamTargetsNear(b *testing.B) {
	crystals := make([]*endCrystal, dragonCrystalCount)
	for i := range crystals {
		crystals[i] = &endCrystal{
			ID:  int32(i + 1),
			Dim: world.DimensionEnd,
			X:   float64(i * 3),
			Y:   76,
			Z:   0,
		}
	}
	var buf [dragonCrystalCount]dragonCrystalBeamTarget
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := r1707DragonCrystalBeamTargetsNearBuf(crystals, 0, 76, 0, buf[:0])
		if len(out) == 0 {
			b.Fatal("expected crystal targets")
		}
	}
}

func BenchmarkR1707DragonCrystalBeamBroadcasts(b *testing.B) {
	targets := make([]dragonCrystalBeamTarget, dragonCrystalCount)
	for i := range targets {
		targets[i] = dragonCrystalBeamTarget{id: int32(i + 1), x: float64(i * 4), z: 0}
	}
	target := [3]int{0, 84, 0}
	var buf [dragonCrystalCount]dragonCrystalBeamBroadcast
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := r1707DragonCrystalBeamBroadcastsBuf(targets, &target, buf[:0])
		if len(out) != dragonCrystalCount {
			b.Fatal("unexpected broadcast count")
		}
	}
}

func BenchmarkR1707DragonBreathParticlePacket(b *testing.B) {
	cloud := &dragonBreathCloud{
		ID:            100,
		dim:           world.DimensionEnd,
		radius:        3.0,
		spawnParticle: "minecraft:dragon_breath",
		particlePower: 1.0,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if pkt := dragonBreathCloudParticlePacket(cloud); len(pkt) == 0 {
			b.Fatal("expected particle packet")
		}
	}
}

func BenchmarkR1707DragonBreathTick(b *testing.B) {
	s := &Server{}
	s.dragon = &dragonEntity{
		ID: 1,
		BreathClouds: []*dragonBreathCloud{
			{
				ID:            2,
				dim:           world.DimensionEnd,
				x:             0,
				y:             64,
				z:             0,
				radius:        3.0,
				age:           25,
				remaining:     595,
				configured:    true,
				maxRadius:     dragonBreathCloudMaxRadius,
				radiusPerTick: dragonBreathCloudRadiusPerTick,
				waitTicks:     dragonBreathCloudWaitTicks,
				reapplyTicks:  dragonBreathCloudReapplyTicks,
				damage:        dragonBreathCloudDamage,
				spawnParticle: "minecraft:dragon_breath",
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.dragon.BreathClouds[0].remaining = 595
		s.dragon.BreathClouds[0].age = 25
		s.tickDragonBreath(nil)
	}
}

func BenchmarkR1707PotionDistanceSqToBox(b *testing.B) {
	box := world.Box{MinX: 1, MinY: 64, MinZ: 1, MaxX: 2, MaxY: 66, MaxZ: 2}
	b.ReportAllocs()
	b.ResetTimer()
	var sink float64
	for i := 0; i < b.N; i++ {
		sink += potionDistanceSqToBox(3.5, 65.0, -0.5, box)
	}
	if sink == 0 {
		b.Fatal("unexpected zero distance")
	}
}

func BenchmarkR1707PotionCloudsTick(b *testing.B) {
	s := &Server{
		potionClouds: []*potionCloud{
			{
				dim:      world.DimensionOverworld,
				x:        0,
				y:        64,
				z:        0,
				potionID: 1,
				radius:   lingeringPotionRadius,
				age:      15,
				wait:     lingeringPotionWaitTicks,
				duration: lingeringPotionDurationTicks,
			},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.potionClouds[0].age = 15
		s.potionClouds[0].radius = lingeringPotionRadius
		s.tickPotionClouds(nil)
	}
}

func BenchmarkR1707EvokerFangTick(b *testing.B) {
	fang := &evokerFang{
		ID:        1,
		Dim:       world.DimensionOverworld,
		X:         0,
		Y:         64,
		Z:         0,
		Warmup:    5,
		Life:      evokerFangActiveTicks,
		Activated: false,
	}
	s := &Server{
		evokerFangs: map[int32]*evokerFang{1: fang},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fang.Warmup = 5
		fang.Life = evokerFangActiveTicks
		fang.Activated = false
		s.tickEvokerFangs(nil)
	}
}

func BenchmarkR1707SpearSoundLookup(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink int32
	for i := 0; i < b.N; i++ {
		id, _ := r1707SpearSoundID("minecraft:item.spear.hit")
		sink += id
	}
	_ = sink
}
