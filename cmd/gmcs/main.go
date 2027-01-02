//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/pprof"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/logging"
	"gmcs/internal/server"
	"gmcs/internal/world"
)

func main() {
	fmt.Println(`
 #####  #     #  #####   #####  
#     # ##   ## #     # #     # 
#       # # # # #       #       
#  #### #  #  # #        #####  
#     # #     # #             # 
#     # #     # #     # #     # 
 #####  #     #  #####   #####  

Welcome to gmcs 1.21.11!
https://github.com/xhdndmm/gmcs
	`)
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "gmcs.json", "配置文件路径（不存在时生成默认配置）")
	listen := flag.String("listen", "", "TCP 监听地址（覆盖配置文件）")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.ListenAddress = *listen
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("配置无效（%s）：%w", *configPath, err)
	}

	// 日志：控制台 + 可选文件（按大小轮转）。
	logMaxMB := cfg.LogMaxSizeMB
	if logMaxMB < 0 {
		logMaxMB = 0
	} else if logMaxMB > 1024 {
		logMaxMB = 1024
	}
	maxBytes := int64(logMaxMB) << 20
	logger, logCloser, err := logging.Setup(cfg.LogLevel, cfg.LogFile, maxBytes)
	if err != nil {
		return fmt.Errorf("初始化日志：%w", err)
	}
	slog.SetDefault(logger)
	defer func() { _ = logCloser.Close() }()

	// 内存模式：在打开世界前根据启动时系统空闲内存选择生成并发与 Go
	// 软内存上限。GOMEMLIMIT 环境变量优先于自动上限。
	freeBytes, memoryDetected := availableMemoryBytes()
	memoryMode, memoryLimitMiB := resolveMemoryMode(cfg, freeBytes, memoryDetected)
	world.SetPerformanceLevel(performanceLevelForMode(memoryMode))
	if memoryLimitMiB > 0 && os.Getenv("GOMEMLIMIT") == "" {
		limitBytes := int64(memoryLimitMiB)
		if limitBytes > math.MaxInt64>>20 {
			limitBytes = math.MaxInt64
		} else {
			limitBytes <<= 20
		}
		debug.SetMemoryLimit(limitBytes)
		slog.Info("memory mode enabled", "mode", memoryMode, "free_mib", freeBytes>>20,
			"detected", memoryDetected, "limit_mib", memoryLimitMiB,
			"performance_level", world.CurrentPerformanceLevel(),
			"gomaxprocs", runtime.GOMAXPROCS(0))
	} else {
		slog.Info("memory mode selected", "mode", memoryMode, "free_mib", freeBytes>>20,
			"detected", memoryDetected, "limit_mib", memoryLimitMiB,
			"gomemlimit_override", os.Getenv("GOMEMLIMIT") != "",
			"performance_level", world.CurrentPerformanceLevel(),
			"gomaxprocs", runtime.GOMAXPROCS(0))
	}

	if !cfg.OnlineMode && (len(cfg.Ops) > 0 || len(cfg.Permissions) > 0) {
		slog.Warn("离线模式配置了 ops/permissions：玩家名可被冒充，公网部署应启用正版验证或可信代理",
			"ops", len(cfg.Ops), "permission_players", len(cfg.Permissions))
	}
	if cfg.PprofAddress != "" && !isLoopbackAddress(cfg.PprofAddress) {
		return fmt.Errorf("pprof 只允许绑定回环地址，当前为 %q", cfg.PprofAddress)
	}

	instance, err := server.New(cfg)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", cfg.ListenAddress)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.ListenAddress, err)
	}
	// Serve 正常路径也会关闭 listener；这里兜底覆盖 Serve 之前的错误返回路径。
	defer func() { _ = listener.Close() }()

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	defer stopSignals()
	ctx, stopServer := context.WithCancel(signalCtx)
	defer stopServer()

	// 服务器控制台：接受可选前导 "/" 的命令；stop/end 通过取消 Serve
	// context 触发优雅关闭（Save/Close 由 Serve 的关闭路径完成）。
	startConsole(os.Stdin, os.Stdout, instance.ExecuteConsoleCommand, stopServer)

	// 可选：pprof 诊断监听（CPU/内存/goroutine 分析，默认关闭）。
	if cfg.PprofAddress != "" {
		stopPprof, err := startPprof(cfg.PprofAddress, instance.MetricsSnapshot)
		if err != nil {
			return err
		}
		defer stopPprof()
	}

	slog.Info("gmcs listening",
		"address", listener.Addr().String(), "version", cfg.VersionName, "world", cfg.WorldDir)
	return instance.Serve(ctx, listener)
}

// isLoopbackAddress 报告监听地址是否只绑定回环接口。解析失败时按非回环
// 处理，避免把无法确认的地址误判为安全。
func isLoopbackAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host == "localhost"
	}
	return ip.Unmap().IsLoopback()
}

type metricsWriter struct {
	buf bytes.Buffer
	enc *json.Encoder
}

var metricsWriterPool = sync.Pool{
	New: func() any {
		w := &metricsWriter{}
		w.buf.Grow(512)
		w.enc = json.NewEncoder(&w.buf)
		return w
	},
}

// diagnosticMux 构造 pprof + 指标快照的只读诊断路由；metrics 为 nil 时
// 不注册 /debug/metrics。单独拆出便于测试而不启动监听。
func diagnosticMux(metrics func() server.MetricsSnapshot) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	if metrics != nil {
		mux.HandleFunc("/debug/metrics", func(writer http.ResponseWriter, request *http.Request) {
			mw := metricsWriterPool.Get().(*metricsWriter)
			mw.buf.Reset()
			defer metricsWriterPool.Put(mw)
			if err := mw.enc.Encode(metrics()); err != nil {
				slog.Warn("metrics response", "error", err)
				return
			}
			writer.Header().Set("Content-Type", "application/json")
			writer.Header().Set("Cache-Control", "no-store")
			if _, err := writer.Write(mw.buf.Bytes()); err != nil {
				slog.Warn("metrics response", "error", err)
			}
		})
	}
	return mux
}

// startPprof 在 addr 上启动 /debug/pprof 与 /debug/metrics 监听，返回关闭函数。
func startPprof(addr string, metrics func() server.MetricsSnapshot) (func(), error) {
	mux := diagnosticMux(metrics)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("pprof listen on %s: %w", addr, err)
	}
	diagnostic := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := diagnostic.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("pprof listener stopped", "error", err)
		}
	}()
	slog.Info("pprof enabled", "address", listener.Addr().String())
	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := diagnostic.Shutdown(shutdownCtx); err != nil {
			slog.Warn("pprof shutdown", "error", err)
		}
		<-done
	}, nil
}
