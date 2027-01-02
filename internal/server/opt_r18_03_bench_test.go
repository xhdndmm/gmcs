//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1803RateLimitDisabledAndEmpty(b *testing.B) {
	disabled := newIPBucketTable(0, 0)
	empty := newIPBucketTable(defaultMgmtAuthBurst, defaultMgmtAuthPerSec)
	now := time.Now()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = disabled.allow("127.0.0.1", now)
		_ = empty.isDepleted("127.0.0.1", now)
	}
}

func BenchmarkR1803StatusBuildAndMarshal(b *testing.B) {
	s := &Server{
		config: config.Config{
			MOTD:            "gmcs benchmark",
			MaxPlayers:      100,
			VersionName:     "gmcs-" + minecraftVersion,
			ProtocolVersion: supportedProtocolVersion,
		},
		players: map[[16]byte]*session{
			{1}: {name: "Alice", uuid: [16]byte{1}},
			{2}: {name: "Bob", uuid: [16]byte{2}},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp := s.buildStatusResponse()
		if _, err := encodeStatusJSON(resp); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1803RingPercentiles(b *testing.B) {
	var m serverMetrics
	for i := 1; i <= tickDurationSamples; i++ {
		m.tickSamples[i-1].Store(int64(i * 1000))
	}
	m.tickSampleCount.Store(tickDurationSamples)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = m.tickPercentiles()
	}
}

func BenchmarkR1803LightResendEmptyPlayers(b *testing.B) {
	s := &Server{}
	_, _ = registry.BlockStateWithProps("minecraft:stone", nil)
	pos := world.ChunkPos{X: 0, Z: 0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.resendLightDirtyChunk(nil, world.DimensionOverworld, pos)
	}
}
