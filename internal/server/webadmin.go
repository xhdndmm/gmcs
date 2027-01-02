//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gmcs/internal/world"
)

//go:embed webadmin/index.html
var webAdminFS embed.FS

type webAdminStatusDTO struct {
	TPS                float64 `json:"tps"`
	Ticks              int64   `json:"ticks"`
	TickOverruns       int64   `json:"tick_overruns"`
	MSPTP50MS          float64 `json:"mspt_p50_ms"`
	MSPTP95MS          float64 `json:"mspt_p95_ms"`
	MSPTP99MS          float64 `json:"mspt_p99_ms"`
	MSPTMaxMS          float64 `json:"mspt_max_ms"`
	Players            int     `json:"players"`
	LoadedChunks       int     `json:"loaded_chunks"`
	PendingChunks      int     `json:"pending_chunks"`
	Mobs               int     `json:"mobs"`
	Items              int     `json:"items"`
	Goroutines         int     `json:"goroutines"`
	HeapAllocBytes     uint64  `json:"heap_alloc_bytes"`
	GCCycles           uint32  `json:"gc_cycles"`
	Hibernating        bool    `json:"hibernating"`
	ActiveRegions      int     `json:"active_regions"`
	RegionMaxMSPTMS    float64 `json:"region_max_mspt_ms"`
	RegionPendingTasks int     `json:"region_pending_tasks"`
	RegionTasksDrained uint64  `json:"region_tasks_drained"`
}

type webAdminRegionDTO struct {
	ID           uint64  `json:"id"`
	Dimension    string  `json:"dimension"`
	Chunks       int     `json:"chunks"`
	LastTickMS   float64 `json:"last_tick_ms"`
	TickCount    uint64  `json:"tick_count"`
	PendingTasks int     `json:"pending_tasks"`
	DroppedTasks uint64  `json:"dropped_tasks"`
}

type webAdminOnlinePlayerDTO struct {
	Name      string  `json:"name"`
	Dimension string  `json:"dimension"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
}

type webAdminChunkCoordDTO struct {
	X int `json:"x"`
	Z int `json:"z"`
}

type webAdminConfigDTO struct {
	MOTD                 string `json:"motd"`
	MaxPlayers           int    `json:"max_players"`
	Difficulty           string `json:"difficulty"`
	IdleHibernateSeconds int    `json:"idle_hibernate_seconds"`
}

type webAdminActionRequest struct {
	Action  string `json:"action"`
	Command string `json:"command,omitempty"`
}

func (s *Server) webAdminAuthorized(r *http.Request) bool {
	secret := s.config.WebAdminSecret
	if secret == "" {
		return false
	}
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.HasPrefix(auth, prefix) {
		return false
	}
	got := auth[len(prefix):]
	return subtle.ConstantTimeCompare([]byte(got), []byte(secret)) == 1
}

const (
	webAdminMaxIdleHibernateSeconds = 86400 * 30
	webAdminMaxCommandBytes         = 4096
	webAdminCSP                     = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'"
)

func setWebAdminSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", webAdminCSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

func isValidWebAdminMOTD(motd string) bool {
	for i := 0; i < len(motd); i++ {
		b := motd[i]
		if b >= utf8.RuneSelf {
			if !utf8.ValidString(motd[i:]) {
				return false
			}
			for _, r := range motd[i:] {
				if r < 0x20 || r == 0x7f {
					return false
				}
			}
			return true
		}
		if b < 0x20 || b == 0x7f {
			return false
		}
	}
	return true
}

var (
	webAdminIndexOnce sync.Once
	webAdminIndexHTML []byte
	webAdminIndexErr  error
	r1903JSONBufPool  = sync.Pool{
		New: func() any {
			return bytes.NewBuffer(make([]byte, 0, 512))
		},
	}
)

func loadWebAdminIndexHTML() ([]byte, error) {
	webAdminIndexOnce.Do(func() {
		webAdminIndexHTML, webAdminIndexErr = webAdminFS.ReadFile("webadmin/index.html")
	})
	return webAdminIndexHTML, webAdminIndexErr
}

func writeWebAdminJSON(w http.ResponseWriter, status int, payload any) {
	buf := r1903JSONBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	err := json.NewEncoder(buf).Encode(payload)
	if err != nil {
		if buf.Cap() <= 256*1024 {
			r1903JSONBufPool.Put(buf)
		}
		http.Error(w, "marshal error", http.StatusInternalServerError)
		return
	}
	data := buf.Bytes()
	if len(data) > 0 && data[len(data)-1] == '\n' {
		data = data[:len(data)-1]
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
	if buf.Cap() <= 256*1024 {
		r1903JSONBufPool.Put(buf)
	}
}

func (s *Server) webAdminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := loadWebAdminIndexHTML()
		if err != nil {
			http.Error(w, "dashboard unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	requireAuth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.mgmtAuthAllowed(r.RemoteAddr) {
				http.Error(w, "too many authentication failures", http.StatusTooManyRequests)
				return
			}
			if !s.webAdminAuthorized(r) {
				s.recordMgmtAuthFailure(r.RemoteAddr)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("/api/status", requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		snap := s.MetricsSnapshot()
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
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
		writeWebAdminJSON(w, http.StatusOK, webAdminStatusDTO{
			TPS:                tps,
			Ticks:              snap.Ticks,
			TickOverruns:       snap.TickOverruns,
			MSPTP50MS:          float64(snap.TickP50Nanos) / 1e6,
			MSPTP95MS:          float64(snap.TickP95Nanos) / 1e6,
			MSPTP99MS:          float64(snap.TickP99Nanos) / 1e6,
			MSPTMaxMS:          float64(snap.MaxTickNanos) / 1e6,
			Players:            snap.Players,
			LoadedChunks:       snap.LoadedChunks,
			PendingChunks:      snap.PendingChunks,
			Mobs:               snap.Mobs,
			Items:              snap.Items,
			Goroutines:         runtime.NumGoroutine(),
			HeapAllocBytes:     mem.HeapAlloc,
			GCCycles:           mem.NumGC,
			Hibernating:        s.IsHibernating(),
			ActiveRegions:      snap.ActiveRegions,
			RegionMaxMSPTMS:    float64(snap.RegionMaxTickNanos) / 1e6,
			RegionPendingTasks: snap.RegionPendingTasks,
			RegionTasksDrained: snap.RegionTasksDrained,
		})
	}))

	mux.HandleFunc("/api/players", requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		sessions := s.playerSnapshot()
		online := make([]webAdminOnlinePlayerDTO, 0, len(sessions))
		for _, p := range sessions {
			if p == nil || !p.isJoined() {
				continue
			}
			x, y, z, _, _ := p.playerPosition()
			online = append(online, webAdminOnlinePlayerDTO{
				Name:      p.name,
				Dimension: p.dimensionID().String(),
				X:         x,
				Y:         y,
				Z:         z,
			})
		}
		writeWebAdminJSON(w, http.StatusOK, struct {
			Online    []webAdminOnlinePlayerDTO `json:"online"`
			Allowlist []msmpPlayerDTO           `json:"allowlist"`
			Operators []msmpOperatorDTO         `json:"operators"`
			Bans      []msmpBanDTO              `json:"bans"`
		}{
			Online:    online,
			Allowlist: s.msmpGetAllowlist(),
			Operators: s.msmpGetOperators(),
			Bans:      s.msmpGetBans(),
		})
	}))

	mux.HandleFunc("/api/chunks", requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		s.worldMu.RLock()
		dims := make(map[string][]webAdminChunkCoordDTO, len(s.worlds))
		for dim, gw := range s.worlds {
			if gw == nil {
				continue
			}
			positions := gw.LoadedChunkPositions()
			slices.SortFunc(positions, func(a, b world.ChunkPos) int {
				if c := cmp.Compare(a.X, b.X); c != 0 {
					return c
				}
				return cmp.Compare(a.Z, b.Z)
			})
			coords := make([]webAdminChunkCoordDTO, len(positions))
			for i, pos := range positions {
				coords[i] = webAdminChunkCoordDTO{X: pos.X, Z: pos.Z}
			}
			dims[dim.String()] = coords
		}
		s.worldMu.RUnlock()
		writeWebAdminJSON(w, http.StatusOK, struct {
			Dimensions map[string][]webAdminChunkCoordDTO `json:"dimensions"`
		}{Dimensions: dims})
	}))

	mux.HandleFunc("/api/regions", requireAuth(func(w http.ResponseWriter, _ *http.Request) {
		snap := s.MetricsSnapshot()
		items := make([]webAdminRegionDTO, 0, len(snap.Regions))
		for _, r := range snap.Regions {
			items = append(items, webAdminRegionDTO{
				ID:           uint64(r.ID),
				Dimension:    r.Dim.String(),
				Chunks:       r.ChunkCount,
				LastTickMS:   float64(r.LastTickNanos) / 1e6,
				TickCount:    r.TickCount,
				PendingTasks: r.PendingTasks,
				DroppedTasks: r.DroppedTasks,
			})
		}
		writeWebAdminJSON(w, http.StatusOK, struct {
			Regions      []webAdminRegionDTO `json:"regions"`
			Reconciles   uint64              `json:"reconciles"`
			Splits       uint64              `json:"splits"`
			Merges       uint64              `json:"merges"`
			TasksDrained uint64              `json:"tasks_drained"`
		}{
			Regions:      items,
			Reconciles:   snap.RegionReconciles,
			Splits:       snap.RegionSplits,
			Merges:       snap.RegionMerges,
			TasksDrained: snap.RegionTasksDrained,
		})
	}))

	mux.HandleFunc("/api/config", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.msmpSettingsMu.RLock()
			dto := webAdminConfigDTO{
				MOTD:                 s.config.MOTD,
				MaxPlayers:           s.config.MaxPlayers,
				Difficulty:           s.config.Difficulty,
				IdleHibernateSeconds: s.config.IdleHibernateSeconds,
			}
			s.msmpSettingsMu.RUnlock()
			writeWebAdminJSON(w, http.StatusOK, dto)
		case http.MethodPost:
			if r.Body == nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			var patch webAdminConfigDTO
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&patch); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			if patch.MaxPlayers < 1 || patch.MaxPlayers > msmpMaxPlayersLimit {
				http.Error(w, fmt.Sprintf("max_players must be between 1 and %d", msmpMaxPlayersLimit), http.StatusBadRequest)
				return
			}
			if len(patch.MOTD) > msmpMaxMOTDBytes {
				http.Error(w, fmt.Sprintf("motd exceeds maximum length (%d bytes)", msmpMaxMOTDBytes), http.StatusBadRequest)
				return
			}
			if !isValidWebAdminMOTD(patch.MOTD) {
				http.Error(w, "motd contains invalid characters", http.StatusBadRequest)
				return
			}
			if patch.IdleHibernateSeconds < 0 || patch.IdleHibernateSeconds > webAdminMaxIdleHibernateSeconds {
				http.Error(w, fmt.Sprintf("idle_hibernate_seconds must be between 0 and %d", webAdminMaxIdleHibernateSeconds), http.StatusBadRequest)
				return
			}
			diff := strings.ToLower(strings.TrimSpace(patch.Difficulty))
			if diff != "" {
				switch diff {
				case "peaceful", "easy", "normal", "hard":
				default:
					http.Error(w, "invalid difficulty (must be peaceful, easy, normal, or hard)", http.StatusBadRequest)
					return
				}
			}
			s.msmpSettingsMu.Lock()
			s.config.MOTD = patch.MOTD
			s.config.MaxPlayers = patch.MaxPlayers
			s.config.IdleHibernateSeconds = patch.IdleHibernateSeconds
			if diff != "" {
				s.config.Difficulty = diff
			}
			s.msmpSettingsMu.Unlock()
			s.auditLog("webadmin_config", "remote", r.RemoteAddr, "max_players", patch.MaxPlayers, "difficulty", diff)
			writeWebAdminJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/action", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Body == nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		var req webAdminActionRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		switch req.Action {
		case "command":
			if len(req.Command) > webAdminMaxCommandBytes {
				http.Error(w, "command exceeds maximum length", http.StatusBadRequest)
				return
			}
			s.auditLog("webadmin_command", "remote", r.RemoteAddr, "command", req.Command)
			out, stop := s.ExecuteConsoleCommand(req.Command)
			writeWebAdminJSON(w, http.StatusOK, map[string]any{"output": out, "stop": stop})
			if stop {
				s.requestStop()
			}
		case "snapshot_create":
			info, err := s.CreateWorldSnapshot()
			if err != nil {
				slog.Error("webadmin snapshot create failed", "remote", r.RemoteAddr, "error", err)
				http.Error(w, "snapshot failed", http.StatusInternalServerError)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, info)
		case "snapshot_list":
			list, err := s.ListWorldSnapshots()
			if err != nil {
				slog.Error("webadmin snapshot list failed", "remote", r.RemoteAddr, "error", err)
				http.Error(w, "list snapshots failed", http.StatusInternalServerError)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, map[string]any{"snapshots": list})
		case "hibernate":
			unloaded, err := s.Hibernate()
			if err != nil {
				slog.Error("webadmin hibernate failed", "remote", r.RemoteAddr, "error", err)
				http.Error(w, "hibernate failed", http.StatusConflict)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, map[string]any{"hibernating": true, "unloaded_chunks": unloaded})
		case "wake":
			woke, elapsed, err := s.Wake()
			if err != nil {
				slog.Error("webadmin wake failed", "remote", r.RemoteAddr, "error", err)
				http.Error(w, "wake failed", http.StatusInternalServerError)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, map[string]any{"woke": woke, "elapsed_ms": elapsed.Milliseconds()})
		default:
			http.Error(w, "unknown action", http.StatusBadRequest)
		}
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setWebAdminSecurityHeaders(w)
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) webAdminLoop(ctx context.Context) {
	listener, err := net.Listen("tcp", s.config.WebAdminAddress)
	if err != nil {
		slog.Error("Web 运维面板监听失败", "address", s.config.WebAdminAddress, "error", err)
		return
	}
	srv := &http.Server{
		Handler:           s.webAdminHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 * 1024,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	slog.Info("嵌入式 Web 运维面板已启动", "address", listener.Addr().String())
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		slog.Error("Web 运维面板异常退出", "error", err)
	}
}
