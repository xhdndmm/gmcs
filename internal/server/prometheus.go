//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"runtime"
	"runtime/metrics"
	"strings"
	"time"
)

const prometheusContentType = "text/plain; version=0.0.4; charset=utf-8"

// RenderPrometheusMetrics 将服务器运行时指标与 Go 内存/GC 统计渲染为
// Prometheus Text Exposition 格式（零外部依赖）。
func (s *Server) RenderPrometheusMetrics() string {
	snap := s.MetricsSnapshot()
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/gc/pauses:seconds"},
	}
	metrics.Read(samples)
	var heapAlloc, heapInuse, numGC uint64
	var pauseTotalSec float64
	if samples[0].Value.Kind() == metrics.KindUint64 {
		heapAlloc = samples[0].Value.Uint64()
	}
	if samples[1].Value.Kind() == metrics.KindUint64 {
		heapInuse = heapAlloc + samples[1].Value.Uint64()
	} else {
		heapInuse = heapAlloc
	}
	if samples[2].Value.Kind() == metrics.KindUint64 {
		numGC = samples[2].Value.Uint64()
	}
	if samples[3].Value.Kind() == metrics.KindFloat64Histogram {
		h := samples[3].Value.Float64Histogram()
		for i, c := range h.Counts {
			if c > 0 && i < len(h.Buckets) && !math.IsInf(h.Buckets[i], 0) && !math.IsNaN(h.Buckets[i]) {
				pauseTotalSec += float64(c) * h.Buckets[i]
			}
		}
	}

	tps := 20.0
	if snap.Ticks > 0 {
		avgNanos := float64(snap.TickNanos) / float64(snap.Ticks)
		if snap.TickP50Nanos > 0 {
			avgNanos = float64(snap.TickP50Nanos)
		}
		if avgNanos > float64(50*time.Millisecond) {
			tps = math.Min(20.0, float64(time.Second)/avgNanos)
		}
	}

	var b strings.Builder
	b.Grow(2048)

	writeGauge := func(name, help string, val float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", name, help, name, name, val)
	}
	writeCounter := func(name, help string, val float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s counter\n%s %g\n", name, help, name, name, val)
	}

	writeGauge("gmcs_tps", "Estimated server ticks per second (capped at 20).", tps)
	writeCounter("gmcs_ticks_total", "Total server ticks executed.", float64(snap.Ticks))
	writeCounter("gmcs_tick_overruns_total", "Total server ticks exceeding the 50ms budget.", float64(snap.TickOverruns))

	fmt.Fprintf(&b, "# HELP gmcs_mspt_milliseconds Server tick duration percentiles in milliseconds.\n")
	fmt.Fprintf(&b, "# TYPE gmcs_mspt_milliseconds gauge\n")
	fmt.Fprintf(&b, "gmcs_mspt_milliseconds{quantile=\"0.5\"} %.4f\n", float64(snap.TickP50Nanos)/1e6)
	fmt.Fprintf(&b, "gmcs_mspt_milliseconds{quantile=\"0.95\"} %.4f\n", float64(snap.TickP95Nanos)/1e6)
	fmt.Fprintf(&b, "gmcs_mspt_milliseconds{quantile=\"0.99\"} %.4f\n", float64(snap.TickP99Nanos)/1e6)
	writeGauge("gmcs_mspt_max_milliseconds", "Maximum observed single-tick duration in milliseconds.", float64(snap.MaxTickNanos)/1e6)

	writeGauge("gmcs_players_online", "Current number of connected players.", float64(snap.Players))
	writeGauge("gmcs_chunks_loaded", "Current number of loaded chunks across all dimensions.", float64(snap.LoadedChunks))
	writeGauge("gmcs_chunks_pending", "Current number of pending chunk loads or generations.", float64(snap.PendingChunks))
	writeCounter("gmcs_chunks_sent_total", "Total chunk packets sent to players.", float64(snap.ChunksSent))
	writeCounter("gmcs_chunks_generated_total", "Total chunks generated.", float64(snap.ChunkGenerations))

	fmt.Fprintf(&b, "# HELP gmcs_entities_loaded Current number of active entities by category.\n")
	fmt.Fprintf(&b, "# TYPE gmcs_entities_loaded gauge\n")
	fmt.Fprintf(&b, "gmcs_entities_loaded{type=\"mob\"} %d\n", snap.Mobs)
	fmt.Fprintf(&b, "gmcs_entities_loaded{type=\"item\"} %d\n", snap.Items)
	fmt.Fprintf(&b, "gmcs_entities_loaded{type=\"xp_orb\"} %d\n", snap.XPOrbs)
	fmt.Fprintf(&b, "gmcs_entities_loaded{type=\"vehicle\"} %d\n", snap.Vehicles)
	fmt.Fprintf(&b, "gmcs_entities_loaded{type=\"display\"} %d\n", snap.Displays)

	writeGauge("gmcs_regions_active", "Current number of active dynamic tick regions.", float64(snap.ActiveRegions))
	writeGauge("gmcs_region_mspt_max_milliseconds", "Maximum last-tick duration across active regions in milliseconds.", float64(snap.RegionMaxTickNanos)/1e6)
	writeGauge("gmcs_region_mailbox_pending", "Total pending cross-region mailbox tasks across active regions.", float64(snap.RegionPendingTasks))
	writeCounter("gmcs_region_mailbox_dropped_total", "Total dropped cross-region mailbox tasks due to capacity limits.", float64(snap.RegionDroppedTasks))
	writeCounter("gmcs_region_tasks_drained_total", "Total cross-region mailbox tasks drained and executed.", float64(snap.RegionTasksDrained))
	writeCounter("gmcs_region_reconciles_total", "Total dynamic region topology reconciliations.", float64(snap.RegionReconciles))
	writeCounter("gmcs_region_splits_total", "Total region split events.", float64(snap.RegionSplits))
	writeCounter("gmcs_region_merges_total", "Total region merge events.", float64(snap.RegionMerges))
	if len(snap.Regions) > 0 {
		fmt.Fprintf(&b, "# HELP gmcs_region_last_tick_milliseconds Last tick duration per active region in milliseconds.\n")
		fmt.Fprintf(&b, "# TYPE gmcs_region_last_tick_milliseconds gauge\n")
		for _, reg := range snap.Regions {
			fmt.Fprintf(&b, "gmcs_region_last_tick_milliseconds{region_id=\"%d\",dimension=\"%s\"} %.4f\n", reg.ID, reg.Dim.String(), float64(reg.LastTickNanos)/1e6)
		}
	}

	fmt.Fprintf(&b, "# HELP gmcs_rate_limited_connections_total Total connections rejected by staged IP rate limiting.\n")
	fmt.Fprintf(&b, "# TYPE gmcs_rate_limited_connections_total counter\n")
	fmt.Fprintf(&b, "gmcs_rate_limited_connections_total{stage=\"handshake\"} %d\n", snap.RateLimitedHandshakes)
	fmt.Fprintf(&b, "gmcs_rate_limited_connections_total{stage=\"login\"} %d\n", snap.RateLimitedLogins)

	writeGauge("gmcs_go_goroutines", "Current number of Go goroutines.", float64(runtime.NumGoroutine()))
	writeGauge("gmcs_go_heap_alloc_bytes", "Bytes of allocated heap objects.", float64(heapAlloc))
	writeGauge("gmcs_go_heap_inuse_bytes", "Bytes in in-use heap spans.", float64(heapInuse))
	writeCounter("gmcs_go_gc_cycles_total", "Total completed Go garbage collection cycles.", float64(numGC))
	writeCounter("gmcs_go_gc_pause_seconds_total", "Cumulative Go GC stop-the-world pause duration in seconds.", pauseTotalSec)

	return b.String()
}

func (s *Server) prometheusHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", prometheusContentType)
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(s.RenderPrometheusMetrics()))
		}
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}

func (s *Server) prometheusLoop(ctx context.Context) {
	listener, err := net.Listen("tcp", s.config.MetricsAddress)
	if err != nil {
		slog.Error("Prometheus /metrics 监听失败", "address", s.config.MetricsAddress, "error", err)
		return
	}
	srv := &http.Server{
		Handler:           s.prometheusHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	slog.Info("Prometheus /metrics 已启动", "address", listener.Addr().String())
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		slog.Error("Prometheus /metrics 服务异常退出", "error", err)
	}
}
