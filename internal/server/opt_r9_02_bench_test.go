//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/world"
)

func BenchmarkOptR902_TickDeferredLightIdle(b *testing.B) {
	srv := &Server{}
	var cache [3]*world.World
	srv.worldsCache.Store(&cache)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.tickDeferredLight(nil)
	}
}

func BenchmarkOptR902_PendingLightResendCount(b *testing.B) {
	srv := &Server{}
	srv.lightResendCount.Store(7)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = srv.pendingLightResendCount()
	}
}

func BenchmarkOptR902_DrainLightResendBatchIntoEmpty(b *testing.B) {
	srv := &Server{}
	buf := make([]lightResendEntry, 0, lightDirtyChunksPerTick)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf = srv.drainLightResendBatchInto(buf[:0], lightDirtyChunksPerTick)
	}
}

func BenchmarkOptR902_EnqueueAndDrainLightResend(b *testing.B) {
	srv := &Server{}
	chunks := make([]world.ChunkPos, 16)
	for i := range chunks {
		chunks[i] = world.ChunkPos{X: i, Z: i * 2}
	}
	buf := make([]lightResendEntry, 0, lightDirtyChunksPerTick)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.enqueueLightResendChunks(world.DimensionOverworld, chunks)
		buf = srv.drainLightResendBatchInto(buf[:0], lightDirtyChunksPerTick)
	}
}

func BenchmarkOptR902_FlushMobTrailingPacketsIdle(b *testing.B) {
	srv := &Server{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.flushMobTrailingPackets(nil, nil, nil, nil, nil, nil, nil, nil, nil)
	}
}

func BenchmarkOptR902_VanillaPlayerFilePath(b *testing.B) {
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = vanillaPlayerFilePath("/tmp/world", vanillaPlayerStatsDir, uuid)
	}
}

func BenchmarkOptR902_VanillaCriterionCompleted(b *testing.B) {
	raw := json.RawMessage(`"2026-12-31 12:00:00 +0000"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = vanillaCriterionCompleted(raw)
	}
}

func BenchmarkOptR902_ScoreboardDisplayJSON(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayJSON("Player Kills")
	}
}

func BenchmarkOptR902_ScoreboardDisplayFromJSONPlain(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scoreboardDisplayFromJSON("Player Kills")
	}
}

func BenchmarkOptR902_ForgetRareScanEmpty(b *testing.B) {
	srv := &Server{}
	pos := world.ChunkPos{X: 1, Z: 2}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		srv.forgetRareScan(world.DimensionOverworld, pos)
	}
}
