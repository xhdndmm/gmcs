//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Package gmcs 提供 gmcs 1.21.11 服务端引擎的稳定公开 Go SDK，
// 支持以零反射、零插件运行时开销的方式构建自定义大厅、小游戏或离线仿真服务。
package gmcs

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/server"
	"gmcs/internal/world"
)

var (
	errNilServer   = errors.New("gmcs: server is nil")
	errNilListener = errors.New("gmcs: listener is nil")
)

// Dimension 表示世界维度标识。
type Dimension = world.Dimension

// 公开维度常量。
const (
	DimensionOverworld = world.DimensionOverworld
	DimensionNether    = world.DimensionNether
	DimensionEnd       = world.DimensionEnd
)

// BlockState 表示原版全局方块状态 ID。
type BlockState = uint16

// Config 是公开服务端配置类型。
type Config = config.Config

// MemorySnapshot 是零磁盘 I/O 确定性内存世界快照句柄。
type MemorySnapshot = server.MemorySnapshot

// DiskSnapshotInfo 描述一次磁盘增量世界快照的元数据。
type DiskSnapshotInfo = server.WorldSnapshotInfo

// DefaultConfig 返回经过校验的默认服务端配置。
func DefaultConfig() Config {
	return config.Default()
}

// BlockStateByName 将方块注册表名称（如 "minecraft:stone"）转换为默认方块状态 ID。
func BlockStateByName(name string) (BlockState, error) {
	return registry.BlockStateID(name)
}

// BlockNameByState 将方块状态 ID 转换回方块名称。
func BlockNameByState(state BlockState) string {
	name, _ := registry.BlockNameByState(state)
	return name
}

// WorldView 是面向 SDK 调用方的只读/写入世界视图接口。
type WorldView interface {
	Dimension() Dimension
	BlockAt(x, y, z int) BlockState
	SetBlock(x, y, z int, state BlockState) bool
	LoadedChunks() int
}

type worldViewAdapter struct {
	dim Dimension
	w   *world.World
}

func (a worldViewAdapter) Dimension() Dimension { return a.dim }
func (a worldViewAdapter) BlockAt(x, y, z int) BlockState {
	if a.w == nil {
		return world.AirBlock
	}
	return a.w.BlockAt(x, y, z)
}
func (a worldViewAdapter) SetBlock(x, y, z int, state BlockState) bool {
	if a.w == nil {
		return false
	}
	return a.w.SetBlock(x, y, z, state)
}
func (a worldViewAdapter) LoadedChunks() int {
	if a.w == nil {
		return 0
	}
	return len(a.w.LoadedChunkPositions())
}

// Server 是 gmcs 公开 SDK 服务端实例。
type Server struct {
	inner      *server.Server
	listenAddr string
	events     *EventBus
	commands   *CommandRegistry
	scheduler  *Scheduler
}

// New 使用给定配置创建一个标准可联网 gmcs 服务器实例。
func New(cfg Config) (*Server, error) {
	inner, err := server.New(cfg)
	if err != nil {
		return nil, err
	}
	return wrapServer(inner, cfg.ListenAddress), nil
}

// NewHeadless 创建一个禁用 50ms 墙钟 Tick 且具备确定性随机流的无头仿真服务器实例。
func NewHeadless(cfg Config, seed uint64) (*Server, error) {
	inner, err := server.NewHeadless(cfg, seed)
	if err != nil {
		return nil, err
	}
	return wrapServer(inner, cfg.ListenAddress), nil
}

func wrapServer(inner *server.Server, listenAddr string) *Server {
	return &Server{
		inner:      inner,
		listenAddr: listenAddr,
		events:     NewEventBus(),
		commands:   NewCommandRegistry(),
		scheduler:  NewScheduler(),
	}
}

// Events 返回强类型同步事件总线。
func (s *Server) Events() *EventBus {
	if s == nil {
		return nil
	}
	return s.events
}

// Commands 返回自定义命令注册表。
func (s *Server) Commands() *CommandRegistry {
	if s == nil {
		return nil
	}
	return s.commands
}

// Scheduler 返回基于游戏刻的任务调度器。
func (s *Server) Scheduler() *Scheduler {
	if s == nil {
		return nil
	}
	return s.scheduler
}

// ListenAndServe 启动 TCP 服务监听与全部已启用的后台运维循环，直到 ctx 取消。
func (s *Server) ListenAndServe(ctx context.Context) error {
	if s == nil || s.inner == nil {
		return errNilServer
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ln, err := net.Listen("tcp", s.listenAddr)
	if err != nil {
		return err
	}
	return s.inner.Serve(ctx, ln)
}

// Serve 在已有 net.Listener 上启动服务，直到 ctx 取消。
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	if s == nil || s.inner == nil {
		return errNilServer
	}
	if listener == nil {
		return errNilListener
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.inner.Serve(ctx, listener)
}

// ExecuteCommand 执行一条控制台命令；优先匹配 SDK 自定义命令，未命中时回退至内建命令系统。
func (s *Server) ExecuteCommand(line string) (string, bool) {
	if s == nil || s.inner == nil {
		return "", false
	}
	if s.commands != nil {
		if out, handled := s.commands.Dispatch("console", line); handled {
			return out, false
		}
	}
	return s.inner.ExecuteConsoleCommand(line)
}

// Step 在无头模式下同步推进 n 个完整游戏刻，并驱动 SDK Scheduler 定时回调。
func (s *Server) Step(n int) int {
	if s == nil || s.inner == nil || n <= 0 {
		return 0
	}
	for i := 0; i < n; i++ {
		s.inner.Step(1)
		if s.scheduler != nil {
			s.scheduler.Tick(s.inner.GameTick())
		}
	}
	return n
}

// StepUntil 最多推进 maxTicks 刻，直到 stop 返回 true。
func (s *Server) StepUntil(maxTicks int, stop func() bool) int {
	if s == nil || s.inner == nil || maxTicks <= 0 {
		return 0
	}
	for i := 0; i < maxTicks; i++ {
		s.inner.Step(1)
		if s.scheduler != nil {
			s.scheduler.Tick(s.inner.GameTick())
		}
		if stop != nil && stop() {
			return i + 1
		}
	}
	return maxTicks
}

// GameTick 返回累计游戏刻数。
func (s *Server) GameTick() int64 {
	if s == nil || s.inner == nil {
		return 0
	}
	return s.inner.GameTick()
}

// WorldAge 返回世界年龄（tick）。
func (s *Server) WorldAge() int64 {
	if s == nil || s.inner == nil {
		return 0
	}
	return s.inner.WorldAge()
}

// DeterministicStateHash 返回当前核心仿真状态的 64 位确定性哈希。
func (s *Server) DeterministicStateHash() uint64 {
	if s == nil || s.inner == nil {
		return 0
	}
	return s.inner.DeterministicStateHash()
}

// SaveMemorySnapshot 捕获零磁盘 I/O 内存级世界快照。
func (s *Server) SaveMemorySnapshot() *MemorySnapshot {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.SaveSnapshot()
}

// RestoreMemorySnapshot 毫秒级回滚至指定内存快照。
func (s *Server) RestoreMemorySnapshot(snap *MemorySnapshot) (int, error) {
	if s == nil || s.inner == nil {
		return 0, errNilServer
	}
	return s.inner.RestoreSnapshot(snap)
}

// CreateDiskSnapshot 创建一次基于硬链接去重的磁盘增量世界快照。
func (s *Server) CreateDiskSnapshot() (DiskSnapshotInfo, error) {
	if s == nil || s.inner == nil {
		return DiskSnapshotInfo{}, errNilServer
	}
	return s.inner.CreateWorldSnapshot()
}

// ListDiskSnapshots 列出所有已存在的磁盘快照。
func (s *Server) ListDiskSnapshots() ([]DiskSnapshotInfo, error) {
	if s == nil || s.inner == nil {
		return nil, errNilServer
	}
	return s.inner.ListWorldSnapshots()
}

// RestoreDiskSnapshot 将世界目录回滚至指定磁盘快照 ID。
func (s *Server) RestoreDiskSnapshot(id string) error {
	if s == nil || s.inner == nil {
		return errNilServer
	}
	return s.inner.RestoreWorldSnapshot(id)
}

// Hibernate 将无在线玩家的服务器切入低功耗 Scale-to-Zero 休眠态。
func (s *Server) Hibernate() (int, error) {
	if s == nil || s.inner == nil {
		return 0, errNilServer
	}
	return s.inner.Hibernate()
}

// Wake 从休眠态立即唤醒服务器。
func (s *Server) Wake() (bool, time.Duration, error) {
	if s == nil || s.inner == nil {
		return false, 0, errNilServer
	}
	return s.inner.Wake()
}

// IsHibernating 返回服务器是否处于休眠态。
func (s *Server) IsHibernating() bool {
	if s == nil || s.inner == nil {
		return false
	}
	return s.inner.IsHibernating()
}

// PrometheusMetrics 渲染 Prometheus Text Exposition 指标文本。
func (s *Server) PrometheusMetrics() string {
	if s == nil || s.inner == nil {
		return ""
	}
	return s.inner.RenderPrometheusMetrics()
}

// AgentHTTPHandler 返回面向 AI Agent / RL 训练的 HTTP JSON 控制接口。
// 当配置了 WebAdminSecret 时强制 Bearer 鉴权，否则仅允许本机回环地址访问。
func (s *Server) AgentHTTPHandler() http.Handler {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.AgentHTTPHandler()
}

// AgentHTTPHandlerWithSecret 返回强制使用指定 Bearer Token 鉴权的 Agent HTTP 控制接口。
func (s *Server) AgentHTTPHandlerWithSecret(secret string) http.Handler {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.AgentHTTPHandlerWithSecret(secret)
}

// World 返回指定维度的公开 WorldView 句柄。
func (s *Server) World(dim Dimension) WorldView {
	if s == nil || s.inner == nil {
		return worldViewAdapter{dim: dim}
	}
	return worldViewAdapter{dim: dim, w: s.inner.WorldByDimension(dim)}
}
