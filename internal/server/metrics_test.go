//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestMetricsSnapshot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	instance.addMob(world.DimensionOverworld, mobCow, 0.5, 100, 0.5)
	instance.tick()
	snapshot := instance.MetricsSnapshot()
	if snapshot.Ticks < 1 || snapshot.TickNanos <= 0 || snapshot.MaxTickNanos <= 0 {
		t.Fatalf("tick metrics = %+v", snapshot)
	}
	if snapshot.TickOverruns < 0 {
		t.Fatalf("tick overruns = %d", snapshot.TickOverruns)
	}
	if snapshot.TickP50Nanos <= 0 || snapshot.TickP99Nanos < snapshot.TickP50Nanos {
		t.Fatalf("tick percentiles p50=%d p95=%d p99=%d",
			snapshot.TickP50Nanos, snapshot.TickP95Nanos, snapshot.TickP99Nanos)
	}
	if snapshot.Mobs != 1 {
		t.Fatalf("mob metrics = %+v, want 1", snapshot)
	}
}

// TestMetricsSnapshotChunkStats 验证区块加载/生成与预取统计会汇总到
// MetricsSnapshot（用于诊断区块生成耗时与预取命中率）。
func TestMetricsSnapshotChunkStats(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	gameWorld := instance.testWorld()
	before := gameWorld.Stats()
	gameWorld.PrefetchPriority([]world.ChunkPos{{X: 3, Z: 3}})
	if _, err := gameWorld.Chunk(3, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := gameWorld.Chunk(3, 3); err != nil {
		t.Fatal(err)
	}
	after := gameWorld.Stats()
	snapshot := instance.MetricsSnapshot()
	if got := after.Generations - before.Generations; got != 1 {
		t.Fatalf("生成次数增量 = %d，期望 1", got)
	}
	if got := after.DiskMisses - before.DiskMisses; got != 1 {
		t.Fatalf("磁盘未命中增量 = %d，期望 1", got)
	}
	if got := after.DiskLoads - before.DiskLoads; got != 0 {
		t.Fatalf("磁盘命中增量 = %d，期望 0", got)
	}
	if snapshot.ChunkGenerations <= 0 || snapshot.ChunkGenerateNanos <= 0 {
		t.Fatalf("MetricsSnapshot 未汇总区块统计: %+v", snapshot)
	}
	if snapshot.PrefetchQueued < before.PrefetchQueued+1 {
		t.Fatalf("预取入队数未增长: before=%d snapshot=%d", before.PrefetchQueued, snapshot.PrefetchQueued)
	}
}

// TestTickPercentiles 验证环形样本的 P50/P95/P99 计算与写满后的环绕。
func TestTickPercentiles(t *testing.T) {
	var metrics serverMetrics
	for value := int64(1); value <= 100; value++ {
		index := metrics.tickSampleCount.Add(1) - 1
		metrics.tickSamples[index%tickDurationSamples].Store(value)
	}
	p50, p95, p99 := metrics.tickPercentiles()
	if p50 != 50 || p95 != 95 || p99 != 99 {
		t.Fatalf("分位数 = %d/%d/%d, want 50/95/99", p50, p95, p99)
	}
	// 再写入 1024 个更大的样本，确保只统计最近窗口。
	for value := int64(1000); value < 1000+tickDurationSamples; value++ {
		index := metrics.tickSampleCount.Add(1) - 1
		metrics.tickSamples[index%tickDurationSamples].Store(value)
	}
	p50, p95, p99 = metrics.tickPercentiles()
	if p50 < 1000 || p95 < 1000 || p99 < 1000 {
		t.Fatalf("环绕后仍包含旧样本: %d/%d/%d", p50, p95, p99)
	}
	if p50 > p95 || p95 > p99 {
		t.Fatalf("分位数未单调: %d/%d/%d", p50, p95, p99)
	}
}

// TestMetricsCompressionStats 验证区块数据包实际压缩会记入 MetricsSnapshot：
// 首次编码并压缩增加调用/字节/耗时与分位数，命中帧缓存不重复计入。
func TestMetricsCompressionStats(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	gameWorld := instance.testWorld()
	chunk, err := gameWorld.Chunk(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	pos := world.ChunkPos{X: 4, Z: 4}
	before := instance.MetricsSnapshot()
	if frame := instance.chunkPacket(world.DimensionOverworld, pos, chunk); len(frame) == 0 {
		t.Fatal("chunkPacket returned empty frame")
	}
	after := instance.MetricsSnapshot()
	if after.CompressCalls != before.CompressCalls+1 {
		t.Fatalf("CompressCalls = %d, want %d", after.CompressCalls, before.CompressCalls+1)
	}
	if after.CompressNanos < before.CompressNanos || after.CompressNanos < 0 {
		t.Fatalf("CompressNanos = %d, before=%d", after.CompressNanos, before.CompressNanos)
	}
	// Windows 计时器分辨率下极快的压缩可能测得 0ns；只校验统计一致性。
	if after.CompressMaxNanos < 0 || after.CompressMaxNanos > after.CompressNanos {
		t.Fatalf("CompressMaxNanos = %d, total=%d", after.CompressMaxNanos, after.CompressNanos)
	}
	if after.CompressInputBytes <= 0 || after.CompressOutputBytes <= 0 {
		t.Fatalf("compress bytes in=%d out=%d", after.CompressInputBytes, after.CompressOutputBytes)
	}
	if after.CompressP50Nanos < 0 || after.CompressP50Nanos > after.CompressP95Nanos ||
		after.CompressP95Nanos > after.CompressP99Nanos {
		t.Fatalf("compress percentiles not monotonic = %d/%d/%d",
			after.CompressP50Nanos, after.CompressP95Nanos, after.CompressP99Nanos)
	}
	// 命中帧缓存不应再次压缩。
	if frame := instance.chunkPacket(world.DimensionOverworld, pos, chunk); len(frame) == 0 {
		t.Fatal("cached chunkPacket returned empty frame")
	}
	cached := instance.MetricsSnapshot()
	if cached.CompressCalls != after.CompressCalls {
		t.Fatalf("cache hit incremented CompressCalls: %d -> %d", after.CompressCalls, cached.CompressCalls)
	}
}

// TestCompressPercentilesRingWrap 验证压缩耗时环形样本分位数与窗口环绕。
func TestCompressPercentilesRingWrap(t *testing.T) {
	var metrics serverMetrics
	for value := int64(1); value <= 100; value++ {
		metrics.observeCompression(value, 10, 5)
	}
	p50, p95, p99 := metrics.compressPercentiles()
	if p50 != 50 || p95 != 95 || p99 != 99 {
		t.Fatalf("分位数 = %d/%d/%d, want 50/95/99", p50, p95, p99)
	}
	for value := int64(1000); value < 1000+tickDurationSamples; value++ {
		metrics.observeCompression(value, 10, 5)
	}
	p50, p95, p99 = metrics.compressPercentiles()
	if p50 < 1000 || p95 < 1000 || p99 < 1000 || p50 > p95 || p95 > p99 {
		t.Fatalf("环绕后分位数 = %d/%d/%d", p50, p95, p99)
	}
	if metrics.compressCalls.Load() != 100+tickDurationSamples {
		t.Fatalf("compressCalls = %d", metrics.compressCalls.Load())
	}
}
