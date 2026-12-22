//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"testing"
	"time"

	"gmcs/internal/config"
)

// TestA4ChunkStreamViewDistanceMatrix 对 view_distance=2/6/10/16 测量服务端
// 区块流送指标：进入世界中心窗口铺满时间、跨一个区块边界后的追平时间、
// 最大空洞数、待发队列峰值与会话发送/缓存基线。使用测试平坦生成器与真实
// 网络 loopback 会话，不依赖客户端渲染；采样口径与 /debug/metrics 一致。
func TestA4ChunkStreamViewDistanceMatrix(t *testing.T) {
	if raceInstrumentation {
		t.Skip("A4 区块流送矩阵在 -race 下耗时过长；由非 race CI/本地运行")
	}
	for _, vd := range []int{2, 6, 10, 16} {
		vd := vd
		t.Run("vd"+strconv.Itoa(vd), func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, conn := joinServerWithViewDistance(t, cfg, "A4vd"+strconv.Itoa(vd), vd)
			player := findSession(t, instance, "A4vd"+strconv.Itoa(vd))
			grid := (2*vd + 1) * (2*vd + 1)
			arrivals := newPlayArrivals()
			readerDone := make(chan struct{})
			if err := conn.SetReadDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			go recordPlayPackets(conn, arrivals, readerDone)
			t.Cleanup(func() {
				_ = conn.Close()
				<-readerDone
			})

			// 等待整张视距网格发送完成，再确认服务端已记录中心窗口 fill 样本。
			waitForChunkArrivals(t, arrivals, grid)
			fill := waitForMetrics(t, instance, 30*time.Second, "vd 铺满样本", func(s MetricsSnapshot) bool {
				return s.ChunkFillSamples >= 1 && s.ChunksSent >= int64(grid)
			})
			windowRadius := min(3, vd)
			wantHoles := (2*windowRadius + 1) * (2*windowRadius + 1)
			if fill.ChunkFillMaxNanos <= 0 {
				t.Fatalf("vd=%d ChunkFillMaxNanos=%d, want > 0", vd, fill.ChunkFillMaxNanos)
			}
			if fill.ChunkStreamHolesMax != int64(wantHoles) {
				t.Fatalf("vd=%d 入世界空洞最大 = %d, want %d", vd, fill.ChunkStreamHolesMax, wantHoles)
			}
			if vd > 3 && fill.ChunkStreamQueueMax != int64(grid) {
				t.Fatalf("vd=%d 初始流送队列峰值 = %d, want 视距网格 %d", vd, fill.ChunkStreamQueueMax, grid)
			}

			// 连续跨区块移动：中心窗口半径为 min(3, vd)，视距较大时需移动
			// vd-2 个区块后新 7×7 窗口才会超出已发送的旧视距网格，产生补发
			// 空洞与 catch-up 样本。
			chunksToMove := max(1, vd-2)
			startX, _, startZ, _, _ := player.playerPosition()
			walkTo(t, conn, instance, startX+float64(chunksToMove*16), startZ)
			catch := waitForMetrics(t, instance, 60*time.Second, "vd 跨区块追平", func(s MetricsSnapshot) bool {
				return s.ChunkStreamCatchUpSamples >= 1
			})
			if catch.ChunkStreamCatchUpMaxNanos <= 0 {
				t.Fatalf("vd=%d ChunkStreamCatchUpMaxNanos=%d, want > 0", vd, catch.ChunkStreamCatchUpMaxNanos)
			}
			if vd > 3 && catch.ChunkStreamQueueMax < int64(2*vd+1) {
				t.Fatalf("vd=%d 跨区块队列峰值 = %d, want >= %d", vd, catch.ChunkStreamQueueMax, 2*vd+1)
			}
			if catch.ChunkStreamHolesMax < int64(wantHoles) {
				t.Fatalf("vd=%d 跨区块空洞最大 = %d, want >= %d", vd, catch.ChunkStreamHolesMax, wantHoles)
			}
			t.Logf("vd=%d grid=%d fillMax=%.3fms catchUpMax=%.3fms holesMax=%d queueMax=%d cacheSize=%d p99=%.3fms maxTick=%.3fms",
				vd, grid,
				float64(fill.ChunkFillMaxNanos)/1e6,
				float64(catch.ChunkStreamCatchUpMaxNanos)/1e6,
				catch.ChunkStreamHolesMax,
				catch.ChunkStreamQueueMax,
				catch.ChunkCacheSize,
				float64(catch.TickP99Nanos)/1e6,
				float64(catch.MaxTickNanos)/1e6)
			// 队列在追平后应回落，且不残留大量待发送区块。
			deadline := time.Now().Add(15 * time.Second)
			for {
				snap := instance.MetricsSnapshot()
				if snap.ChunkQueue == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("vd=%d 追平后 ChunkQueue = %d, want 0", vd, snap.ChunkQueue)
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
}
