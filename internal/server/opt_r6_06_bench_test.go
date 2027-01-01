package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func benchSession(dim world.Dimension, x, z float64) *session {
	p := &session{}
	p.joined.Store(true)
	p.pose.Store(&playerPose{dim: dim, x: x, z: z})
	return p
}

func BenchmarkOptR606SpawnableMobChunkCount1Player(b *testing.B) {
	s := &Server{}
	s.config.ViewDistance = 10
	players := []*session{benchSession(world.DimensionOverworld, 0, 0)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.spawnableMobChunkCount(world.DimensionOverworld, players)
	}
}

func BenchmarkOptR606SpawnableMobChunkCount0Players(b *testing.B) {
	s := &Server{}
	s.config.ViewDistance = 10
	players := []*session{benchSession(world.DimensionNether, 0, 0)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.spawnableMobChunkCount(world.DimensionOverworld, players)
	}
}

func BenchmarkOptR606SpawnableMobChunkCount2Players(b *testing.B) {
	s := &Server{}
	s.config.ViewDistance = 10
	players := []*session{
		benchSession(world.DimensionOverworld, 0, 0),
		benchSession(world.DimensionOverworld, 64, 64),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.spawnableMobChunkCount(world.DimensionOverworld, players)
	}
}

func BenchmarkOptR606WithinMobSpawnDistance(b *testing.B) {
	s := &Server{}
	s.config.ViewDistance = 10
	players := []*session{
		benchSession(world.DimensionOverworld, 0, 0),
		benchSession(world.DimensionOverworld, 120, -80),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.withinMobSpawnDistance(world.DimensionOverworld, 32, 32, players)
	}
}

func BenchmarkOptR606EnvBoolAt(b *testing.B) {
	s := &Server{}
	s.ensureEnvironmentAttributesLoaded()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.envBoolAt(world.DimensionOverworld, "minecraft:plains", envAttrPiglinsZombify, 0)
	}
}

func BenchmarkOptR606EnvFloatAt(b *testing.B) {
	s := &Server{}
	s.ensureEnvironmentAttributesLoaded()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.envFloatAt(world.DimensionOverworld, "minecraft:plains", envAttrCloudHeight, 0)
	}
}

func BenchmarkOptR606EnvPiglinsZombify(b *testing.B) {
	s := &Server{}
	s.ensureEnvironmentAttributesLoaded()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.envPiglinsZombify(world.DimensionOverworld)
	}
}

func BenchmarkOptR606SpawnNaturalMobDensityReject(b *testing.B) {
	s := &Server{
		mobs: make(map[int32]*mob, 100),
	}
	for i := int32(0); i < 10; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobZombie,
			Dim:  world.DimensionOverworld,
			X:    4.5,
			Z:    4.5,
		}
	}
	for i := int32(10); i < 100; i++ {
		s.mobs[i] = &mob{
			ID:   i,
			Kind: mobCow,
			Dim:  world.DimensionOverworld,
			X:    float64(i * 16),
			Z:    0,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.spawnNaturalMob(world.DimensionOverworld, mobZombie, 4.5, 64, 4.5)
	}
}

func BenchmarkOptR606EquipmentPreventsFreeze(b *testing.B) {
	var stacks [protocol.EquipmentSlotCount]item.Stack
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = equipmentPreventsFreeze(&stacks)
	}
}
