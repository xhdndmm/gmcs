//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"
)

const prometheusContentType = "text/plain; version=0.0.4; charset=utf-8"

var (
	r1903PromBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 4096)
			return &b
		},
	}
	r1903HealthzOK = []byte("ok\n")
)

func appendPromMetric(buf []byte, typ, name, help string, val float64) []byte {
	buf = append(buf, "# HELP "...)
	buf = append(buf, name...)
	buf = append(buf, ' ')
	buf = append(buf, help...)
	buf = append(buf, "\n# TYPE "...)
	buf = append(buf, name...)
	buf = append(buf, ' ')
	buf = append(buf, typ...)
	buf = append(buf, '\n')
	buf = append(buf, name...)
	buf = append(buf, ' ')
	buf = strconv.AppendFloat(buf, val, 'g', -1, 64)
	buf = append(buf, '\n')
	return buf
}

func r1903AppendPromMetricInt(buf []byte, typ, name, help string, val int64) []byte {
	buf = append(buf, "# HELP "...)
	buf = append(buf, name...)
	buf = append(buf, ' ')
	buf = append(buf, help...)
	buf = append(buf, "\n# TYPE "...)
	buf = append(buf, name...)
	buf = append(buf, ' ')
	buf = append(buf, typ...)
	buf = append(buf, '\n')
	buf = append(buf, name...)
	buf = append(buf, ' ')
	if val >= 0 && val < 1000000 {
		buf = strconv.AppendInt(buf, val, 10)
	} else {
		buf = strconv.AppendFloat(buf, float64(val), 'g', -1, 64)
	}
	buf = append(buf, '\n')
	return buf
}

func appendPromGauge(buf []byte, name, help string, val float64) []byte {
	return appendPromMetric(buf, "gauge", name, help, val)
}

func appendPromCounter(buf []byte, name, help string, val float64) []byte {
	return appendPromMetric(buf, "counter", name, help, val)
}

func escapePrometheusLabel(value string) string {
	if !strings.ContainsAny(value, "\\\"\n\r") {
		return value
	}
	var b strings.Builder
	b.Grow(len(value) + 8)
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			b.WriteString("\\\\")
		case '"':
			b.WriteString("\\\"")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		default:
			b.WriteByte(value[i])
		}
	}
	return b.String()
}

// RenderPrometheusMetrics 将服务器运行时指标与 Go 内存/GC 统计渲染为
// Prometheus Text Exposition 格式（零外部依赖）。
func (s *Server) RenderPrometheusMetrics() string {
	if s == nil {
		return ""
	}
	return string(s.renderPrometheusMetricsBytes())
}

func (s *Server) renderPrometheusMetricsBytes() []byte {
	if s == nil {
		return nil
	}
	return s.r1903RenderPrometheusMetricsInto(make([]byte, 0, 4096))
}

func (s *Server) r1903RenderPrometheusMetricsInto(b []byte) []byte {
	snap := s.MetricsSnapshot()
	samples := [4]metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/gc/pauses:seconds"},
	}
	metrics.Read(samples[:])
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

	b = appendPromGauge(b, "gmcs_tps", "Estimated server ticks per second (capped at 20).", tps)
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_ticks_total", "Total server ticks executed.", snap.Ticks)
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_tick_overruns_total", "Total server ticks exceeding the 50ms budget.", snap.TickOverruns)

	b = append(b, "# HELP gmcs_mspt_milliseconds Server tick duration percentiles in milliseconds.\n# TYPE gmcs_mspt_milliseconds gauge\ngmcs_mspt_milliseconds{quantile=\"0.5\"} "...)
	b = strconv.AppendFloat(b, float64(snap.TickP50Nanos)/1e6, 'f', 4, 64)
	b = append(b, "\ngmcs_mspt_milliseconds{quantile=\"0.95\"} "...)
	b = strconv.AppendFloat(b, float64(snap.TickP95Nanos)/1e6, 'f', 4, 64)
	b = append(b, "\ngmcs_mspt_milliseconds{quantile=\"0.99\"} "...)
	b = strconv.AppendFloat(b, float64(snap.TickP99Nanos)/1e6, 'f', 4, 64)
	b = append(b, '\n')
	b = appendPromGauge(b, "gmcs_mspt_max_milliseconds", "Maximum observed single-tick duration in milliseconds.", float64(snap.MaxTickNanos)/1e6)

	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_players_online", "Current number of connected players.", int64(snap.Players))
	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_chunks_loaded", "Current number of loaded chunks across all dimensions.", int64(snap.LoadedChunks))
	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_chunks_pending", "Current number of pending chunk loads or generations.", int64(snap.PendingChunks))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_chunks_sent_total", "Total chunk packets sent to players.", int64(snap.ChunksSent))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_chunks_generated_total", "Total chunks generated.", int64(snap.ChunkGenerations))

	b = append(b, "# HELP gmcs_entities_loaded Current number of active entities by category.\n# TYPE gmcs_entities_loaded gauge\ngmcs_entities_loaded{type=\"mob\"} "...)
	b = strconv.AppendInt(b, int64(snap.Mobs), 10)
	b = append(b, "\ngmcs_entities_loaded{type=\"item\"} "...)
	b = strconv.AppendInt(b, int64(snap.Items), 10)
	b = append(b, "\ngmcs_entities_loaded{type=\"xp_orb\"} "...)
	b = strconv.AppendInt(b, int64(snap.XPOrbs), 10)
	b = append(b, "\ngmcs_entities_loaded{type=\"vehicle\"} "...)
	b = strconv.AppendInt(b, int64(snap.Vehicles), 10)
	b = append(b, "\ngmcs_entities_loaded{type=\"display\"} "...)
	b = strconv.AppendInt(b, int64(snap.Displays), 10)
	b = append(b, '\n')

	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_regions_active", "Current number of active dynamic tick regions.", int64(snap.ActiveRegions))
	b = appendPromGauge(b, "gmcs_region_mspt_max_milliseconds", "Maximum last-tick duration across active regions in milliseconds.", float64(snap.RegionMaxTickNanos)/1e6)
	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_region_mailbox_pending", "Total pending cross-region mailbox tasks across active regions.", int64(snap.RegionPendingTasks))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_region_mailbox_dropped_total", "Total dropped cross-region mailbox tasks due to capacity limits.", int64(snap.RegionDroppedTasks))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_region_tasks_drained_total", "Total cross-region mailbox tasks drained and executed.", int64(snap.RegionTasksDrained))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_region_reconciles_total", "Total dynamic region topology reconciliations.", int64(snap.RegionReconciles))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_region_splits_total", "Total region split events.", int64(snap.RegionSplits))
	b = r1903AppendPromMetricInt(b, "counter", "gmcs_region_merges_total", "Total region merge events.", int64(snap.RegionMerges))
	if len(snap.Regions) > 0 {
		b = append(b, "# HELP gmcs_region_last_tick_milliseconds Last tick duration per active region in milliseconds.\n# TYPE gmcs_region_last_tick_milliseconds gauge\n"...)
		for _, reg := range snap.Regions {
			b = append(b, "gmcs_region_last_tick_milliseconds{region_id=\""...)
			b = strconv.AppendUint(b, uint64(reg.ID), 10)
			b = append(b, "\",dimension=\""...)
			b = append(b, reg.Dim.String()...)
			b = append(b, "\"} "...)
			b = strconv.AppendFloat(b, float64(reg.LastTickNanos)/1e6, 'f', 4, 64)
			b = append(b, '\n')
		}
	}

	b = append(b, "# HELP gmcs_rate_limited_connections_total Total connections rejected by staged IP rate limiting.\n# TYPE gmcs_rate_limited_connections_total counter\ngmcs_rate_limited_connections_total{stage=\"handshake\"} "...)
	b = strconv.AppendUint(b, snap.RateLimitedHandshakes, 10)
	b = append(b, "\ngmcs_rate_limited_connections_total{stage=\"login\"} "...)
	b = strconv.AppendUint(b, snap.RateLimitedLogins, 10)
	b = append(b, '\n')

	b = r1903AppendPromMetricInt(b, "gauge", "gmcs_go_goroutines", "Current number of Go goroutines.", int64(runtime.NumGoroutine()))
	b = appendPromGauge(b, "gmcs_go_heap_alloc_bytes", "Bytes of allocated heap objects.", float64(heapAlloc))
	b = appendPromGauge(b, "gmcs_go_heap_inuse_bytes", "Bytes in in-use heap spans.", float64(heapInuse))
	b = appendPromCounter(b, "gmcs_go_gc_cycles_total", "Total completed Go garbage collection cycles.", float64(numGC))
	b = appendPromCounter(b, "gmcs_go_gc_pause_seconds_total", "Cumulative Go GC stop-the-world pause duration in seconds.", pauseTotalSec)

	return b
}

func (s *Server) prometheusHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", prometheusContentType)
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			bp := r1903PromBufPool.Get().(*[]byte)
			buf := s.r1903RenderPrometheusMetricsInto((*bp)[:0])
			_, _ = w.Write(buf)
			if cap(buf) <= 256*1024 {
				*bp = buf[:0]
				r1903PromBufPool.Put(bp)
			}
		}
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(r1903HealthzOK)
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
