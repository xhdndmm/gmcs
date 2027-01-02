//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Package config 提供服务器的配置结构与 JSON 文件持久化。
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// ServerLink 是服务器列表界面展示的一条链接。
//
// Type 为原版已知链接类型（bug_report、community_guidelines、support、
// status、feedback、community、website、forums、news、announcements）时
// 客户端使用本地化名称；Type 为空时使用 Label 作为自定义名称。
// URL 是点击后打开的地址。
//
// JSON 示例：
//
//	"server_links": [
//	  {"type": "bug_report", "url": "https://example.com/bugs"},
//	  {"label": "Community", "url": "https://example.com/community"}
//	]
//
// 配置项在服务器启动时校验，不合法时服务器拒绝启动（避免客户端收到
// 无法解析的链接列表）。
type ServerLink struct {
	Type  string `json:"type,omitempty"`
	Label string `json:"label,omitempty"`
	URL   string `json:"url"`
}

// StringList 是一个字符串列表，允许在 JSON 中写成数组或单个字符串。
// 例如 "ops": "Alice" 等价于 "ops": ["Alice"]，
// 避免把单个值写成字符串导致服务器无法启动。
type StringList []string

// UnmarshalJSON 接受字符串数组、单个字符串或 null。
func (l *StringList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || (len(trimmed) == 4 && string(trimmed) == "null") {
		*l = nil
		return nil
	}
	if trimmed[0] == '"' {
		if len(trimmed) >= 2 && trimmed[len(trimmed)-1] == '"' {
			inner := trimmed[1 : len(trimmed)-1]
			plain := true
			for _, b := range inner {
				if b < 0x20 || b == '"' || b == '\\' || b >= 0x80 {
					plain = false
					break
				}
			}
			if plain {
				if cap(*l) >= 1 {
					*l = (*l)[:1]
					(*l)[0] = string(inner)
				} else {
					*l = StringList{string(inner)}
				}
				return nil
			}
		}
		var single string
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return err
		}
		if cap(*l) >= 1 {
			*l = (*l)[:1]
			(*l)[0] = single
		} else {
			*l = StringList{single}
		}
		return nil
	}
	var list []string
	if cap(*l) > 0 {
		list = (*l)[:0]
	}
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return err
	}
	*l = list
	return nil
}

// ConnectionRateLimitConfig 控制连接阶段的单 IP 速率限制与预认证连接配额。
// 默认值与 internal/server/rate_limit.go 的安全基线一致；管理接口鉴权失败
// 限流不在此配置范围内，始终启用。
type ConnectionRateLimitConfig struct {
	// Enabled 是客户端握手/登录限流与每 IP 预认证配额的总开关。
	Enabled bool `json:"enabled"`
	// HandshakeBurst 与 HandshakePerSec 控制握手阶段令牌桶（<=0 表示该级不限流）。
	HandshakeBurst  float64 `json:"handshake_burst"`
	HandshakePerSec float64 `json:"handshake_per_sec"`
	// LoginBurst 与 LoginPerSec 控制登录阶段令牌桶（<=0 表示该级不限流）。
	LoginBurst  float64 `json:"login_burst"`
	LoginPerSec float64 `json:"login_per_sec"`
	// MaxPreAuthPerIP 限制单 IP 同时处于握手/登录/配置阶段的连接数；
	// 0 表示不限制。
	MaxPreAuthPerIP int `json:"max_pre_auth_per_ip"`
}

// Config 是服务器的全部配置。
// 字段与 JSON 中的 snake_case 名称一一对应；加载时缺失字段保留默认值。
type Config struct {
	// ListenAddress 是 TCP 监听地址。
	ListenAddress string `json:"listen_address"`
	// MOTD 是服务器列表中显示的消息。
	MOTD string `json:"motd"`
	// VersionName 是服务器列表中显示的版本名。
	VersionName string `json:"version_name"`
	// ProtocolVersion 是服务器列表中的协议号（同时用于拒绝不兼容客户端）。
	ProtocolVersion int32 `json:"protocol_version"`
	// MaxPlayers 是服务器列表显示的最大玩家数。
	MaxPlayers int `json:"max_players"`
	// MaxConnections 是允许的最大并发连接数。
	MaxConnections int `json:"max_connections"`
	// ViewDistance 是发送给客户端的视距（区块）。
	ViewDistance int `json:"view_distance"`
	// WorldDir 是地图数据目录。
	WorldDir string `json:"world_dir"`
	// MemoryMode 是启动时的内存/性能档位：
	//   auto（默认，按启动时系统空闲内存自动选择）
	//   low（<2 GiB 目标，紧凑堆与最小并发）
	//   mid（2–8 GiB 目标，常规并发）
	//   high（>8 GiB 目标，大缓存与高并发）
	// 档位只影响 worker/缓存/队列与 Go 软内存上限，不改变游戏行为。
	MemoryMode string `json:"memory_mode"`
	// MemoryLimitMiB 是显式 Go 运行时软内存上限（MiB）；0 表示由
	// MemoryMode 选择默认值。显式非 0 值时覆盖模式默认上限。
	MemoryLimitMiB int `json:"memory_limit_mib"`
	// WorldSeed 是地形生成种子：相同种子生成相同地形。
	// 首次运行（生成配置文件）时会写入一个随机值。
	WorldSeed int64 `json:"world_seed"`
	// WorldSeedChangePolicy 控制已有世界更换 world_seed 时的处理语义：
	// "reject"（默认拒绝启动）、"rebuild"（清理已有区域文件并用新种子重建区块）、
	// "blend"（保留已有区块并启用新旧地形交界平滑接缝混合）。
	WorldSeedChangePolicy string `json:"world_seed_change_policy,omitempty"`
	// WorldBorderSize 是世界边界的边长（方块，正方形，以 0,0 为中心）；
	// 0 表示不限制。启用后客户端显示边界，且生物不会生成/移动出边界。
	WorldBorderSize int `json:"world_border_size"`
	// SpawnProtectionRadius 是出生点保护半径（方块）；0 表示关闭。
	// 非 OP 玩家不能在此范围内破坏/放置方块。
	SpawnProtectionRadius int `json:"spawn_protection_radius"`
	// GameMode 是新玩家的游戏模式（survival、creative、adventure、spectator）。
	GameMode string `json:"game_mode"`
	// ForceGameMode 对应原版 server.properties 的 force-gamemode：开启时
	// 玩家登录一律使用配置的 game_mode 覆盖存档中的模式；关闭（默认）时
	// 沿用玩家存档里的模式。
	ForceGameMode bool `json:"force_gamemode"`
	// Difficulty 是世界难度（peaceful、easy、normal、hard）；默认 easy，
	// 与原版 server.properties 的 difficulty 默认值一致。
	Difficulty string `json:"difficulty"`
	// DifficultyLocked 表示客户端不能通过“难度锁定”界面修改难度；
	// 对应 Change Difficulty 包的 locked 标志。
	DifficultyLocked bool `json:"difficulty_locked"`
	// SpawnMonsters 控制是否在玩家附近生成敌对生物。
	SpawnMonsters bool `json:"spawn_monsters"`
	// MaxMobs 是同时存在的生物数量上限（0 表示不生成）。
	MaxMobs int `json:"max_mobs"`
	// AutosaveSeconds 是自动保存间隔（秒）；0 表示禁用自动保存。
	AutosaveSeconds int `json:"autosave_seconds"`
	// OnlineMode 启用正版验证（通过会话服务器确认玩家身份）。
	OnlineMode bool `json:"online_mode"`
	// EnforceSecureProfile 强制安全档案（原版 enforce-secure-profile）：
	// 开启且启用正版验证时，玩家的聊天消息必须携带有效的消息签名，
	// 否则断开连接（与原版一致，离线模式忽略该选项）。
	EnforceSecureProfile    bool `json:"enforce_secure_profile"`
	FunctionPermissionLevel int  `json:"function_permission_level"`
	// SessionServerURL 是会话验证服务基地址（在线模式使用）。
	SessionServerURL string `json:"session_server_url"`
	// StartingItems 是新玩家进入世界时获得的物品（命名空间 ID）。
	// JSON 中可写数组或单个字符串。
	StartingItems StringList `json:"starting_items"`
	// ServerLinks 是服务器列表界面展示的链接（原版 Server Links 包）。
	// 空列表表示不发送该包。
	ServerLinks []ServerLink `json:"server_links,omitempty"`
	// Ops 是管理员玩家名列表：名单中的玩家可以使用管理命令（按权限等级
	// 过滤）。列表项支持 "name"（等价 name:4，与原版 /op 相同）与
	// "name:level"（level 1–4，例如 "Alice:2"），命令要求等级见
	// internal/server/commands.go。JSON 中可写数组或单个字符串。
	Ops StringList `json:"ops"`
	// Permissions 是细粒度命令权限节点（按玩家名，大小写不敏感）。
	// 键为玩家名（"*" 表示所有玩家），值为节点列表，例如：
	//
	//	"permissions": {
	//	  "Alice": ["gmcs.command.gamemode", "gmcs.command.*"],
	//	  "*": "gmcs.command.spawn"
	//	}
	//
	// 支持精确节点、前缀通配（"gmcs.command.*"）与全通配（"*"）。
	// 拥有节点即可使用对应命令，无需管理员等级；内建节点见
	// internal/server/commands.go 的命令表。
	Permissions map[string]StringList `json:"permissions"`
	// PprofAddress 是 pprof 诊断监听地址（如 "127.0.0.1:6060"）；
	// 空值表示不启用。启用后在该地址上提供 /debug/pprof/*（CPU/内存/
	// goroutine 分析）。仅用于本地诊断，不要暴露到公网。
	PprofAddress string `json:"pprof_address"`
	// LogFile 是服务器日志文件路径（相对路径基于工作目录）；
	// 空表示只输出到标准错误。日志按 LogMaxSizeMB 轮转（备份为 <路径>.1）。
	LogFile string `json:"log_file"`
	// LogLevel 是日志级别（debug、info、warn、error）。
	LogLevel string `json:"log_level"`
	// LogMaxSizeMB 是单个日志文件的大小上限（MiB；0 表示默认 16）。
	LogMaxSizeMB int `json:"log_max_size_mb"`
	// AuditLogFile 是审计日志路径（聊天/命令/玩家进出，JSONL 格式）；
	// 空表示禁用审计日志。
	AuditLogFile string `json:"audit_log_file"`
	// RCONEnabled 控制是否启用 Source RCON 远程控制台协议（默认关闭）。
	RCONEnabled bool `json:"rcon_enabled"`
	// RCONAddress 是 Source RCON TCP 监听地址（默认 127.0.0.1:25575）。
	RCONAddress string `json:"rcon_address"`
	// RCONPassword 是 Source RCON 认证密码（启用 RCON 时必须非空）。
	RCONPassword string `json:"rcon_password"`
	// QueryEnabled 控制是否启用 GameSpy4 UDP Query 状态查询协议（默认关闭）。
	QueryEnabled bool `json:"query_enabled"`
	// QueryAddress 是 GameSpy4 UDP Query 监听地址（默认 ":25565"）。
	QueryAddress string `json:"query_address"`
	// ManagementServerEnabled 控制是否启用 1.21.11 MSMP（Minecraft Server Management Protocol，默认关闭）。
	ManagementServerEnabled bool `json:"management_server_enabled"`
	// ManagementServerAddress 是 MSMP JSON-RPC over WebSocket/HTTP 监听地址（默认 127.0.0.1:25585）。
	ManagementServerAddress string `json:"management_server_address"`
	// ManagementServerSecret 是 MSMP Bearer 认证密钥（启用 MSMP 时必须非空）。
	ManagementServerSecret string `json:"management_server_secret"`
	// VelocityForwardingEnabled 控制是否启用 Velocity Modern Forwarding（默认关闭）。
	VelocityForwardingEnabled bool `json:"velocity_forwarding_enabled"`
	// VelocityForwardingSecret 是 Velocity 现代转发 HMAC-SHA256 共享密钥（启用时必须非空）。
	VelocityForwardingSecret string `json:"velocity_forwarding_secret"`
	// MetricsEnabled 控制是否启用 Prometheus /metrics HTTP 导出端点（默认关闭）。
	MetricsEnabled bool `json:"metrics_enabled"`
	// MetricsAddress 是 Prometheus /metrics 监听地址（默认 127.0.0.1:9100）。
	MetricsAddress string `json:"metrics_address"`
	// SnapshotEnabled 控制是否启用定时增量世界快照（默认关闭）。
	SnapshotEnabled bool `json:"snapshot_enabled"`
	// SnapshotIntervalSeconds 是定时快照间隔（秒，默认 3600）。
	SnapshotIntervalSeconds int `json:"snapshot_interval_seconds"`
	// SnapshotDir 是快照存放目录（相对路径基于世界目录的父目录，默认 "snapshots"）。
	SnapshotDir string `json:"snapshot_dir"`
	// SnapshotKeepCount 是最多保留的历史快照份数（默认 12；0 表示不自动清理）。
	SnapshotKeepCount int `json:"snapshot_keep_count"`
	// IdleHibernateSeconds 是零玩家空闲多少秒后自动进入休眠态（Scale-to-Zero；0 表示禁用）。
	IdleHibernateSeconds int `json:"idle_hibernate_seconds"`
	// WebAdminEnabled 控制是否启用单文件嵌入式轻量 Web 运维面板（默认关闭）。
	WebAdminEnabled bool `json:"web_admin_enabled"`
	// WebAdminAddress 是 Web 运维面板 HTTP 监听地址（默认 127.0.0.1:25586）。
	WebAdminAddress string `json:"web_admin_address"`
	// WebAdminSecret 是 Web 运维面板 Bearer 鉴权密钥（启用时必须非空）。
	WebAdminSecret string `json:"web_admin_secret"`
	// ConnectionRateLimit 控制客户端连接阶段的单 IP 限流与预认证配额；
	// 默认保持安全基线开启，压测/本地调试可显式关闭。
	ConnectionRateLimit ConnectionRateLimitConfig `json:"connection_rate_limit"`
}

// Default 返回默认配置。
func Default() Config {
	return Config{
		ListenAddress:         ":25565",
		MOTD:                  "A gmcs 1.21.11 development server",
		VersionName:           "gmcs-1.21.11",
		ProtocolVersion:       774, // Minecraft Java Edition 1.21.11
		MaxPlayers:            100,
		MaxConnections:        256,
		ViewDistance:          10,
		WorldDir:              "world",
		MemoryMode:            "auto",
		MemoryLimitMiB:        0,
		WorldSeed:             0,
		WorldBorderSize:       0,
		SpawnProtectionRadius: 0,
		GameMode:              "survival",
		Difficulty:            "easy",
		SpawnMonsters:         true,
		MaxMobs:               8,
		AutosaveSeconds:       300, OnlineMode: false,
		EnforceSecureProfile:    true,
		FunctionPermissionLevel: 2,
		SessionServerURL:        "https://sessionserver.mojang.com", StartingItems: StringList{"minecraft:stone"},
		LogFile: "logs/gmcs.log", LogLevel: "info", LogMaxSizeMB: 16,
		AuditLogFile: "logs/audit.jsonl",
		RCONEnabled:  false, RCONAddress: "127.0.0.1:25575", RCONPassword: "",
		QueryEnabled: false, QueryAddress: ":25565",
		ManagementServerEnabled: false, ManagementServerAddress: "127.0.0.1:25585", ManagementServerSecret: "",
		VelocityForwardingEnabled: false, VelocityForwardingSecret: "",
		MetricsEnabled: false, MetricsAddress: "127.0.0.1:9100",
		SnapshotEnabled: false, SnapshotIntervalSeconds: 3600, SnapshotDir: "snapshots", SnapshotKeepCount: 12,
		IdleHibernateSeconds: 0,
		WebAdminEnabled:      false, WebAdminAddress: "127.0.0.1:25586", WebAdminSecret: "",
		ConnectionRateLimit: ConnectionRateLimitConfig{
			Enabled:         true,
			HandshakeBurst:  120,
			HandshakePerSec: 60,
			LoginBurst:      30,
			LoginPerSec:     15,
			MaxPreAuthPerIP: 16,
		},
	}
}

// Load 从 path 读取配置。文件不存在时写入默认配置并返回默认值；
// 首次生成配置文件时会分配随机世界种子（写入文件后固定）。
// 文件中的缺失字段保留默认值（以 Default 为基准合并）。
func Load(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("读取 %s：%w", path, err)
		}
		cfg := Default()
		cfg.WorldSeed = randomSeed()
		if err := Save(path, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}
	cfg := Default()
	if err := json.Unmarshal(content, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析 %s：%w", path, err)
	}
	return cfg, nil
}

// Save 原子地把配置写入 path（先写临时文件再重命名，避免部分写入）。
func Save(path string, cfg Config) error {
	var buf bytes.Buffer
	buf.Grow(2048)
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	content := buf.Bytes()
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(temp)
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		_ = os.Remove(temp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(temp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

// Validate 校验配置。
func (c Config) Validate() error {
	if c.ListenAddress == "" {
		return errors.New("listen address must not be empty")
	}
	if c.VersionName == "" {
		return errors.New("version name must not be empty")
	}
	if c.ProtocolVersion < 0 {
		return errors.New("protocol version must not be negative")
	}
	if c.MaxPlayers < 1 {
		return errors.New("max players must be positive")
	}
	if c.MaxConnections < 1 {
		return errors.New("max connections must be positive")
	}
	if c.ViewDistance < 2 || c.ViewDistance > 32 {
		return errors.New("view distance must be between 2 and 32")
	}
	if c.WorldDir == "" {
		return errors.New("world directory must not be empty")
	}
	switch c.MemoryMode {
	case "", "auto", "low", "mid", "high":
	default:
		return fmt.Errorf("unknown memory mode %q (want auto, low, mid or high)", c.MemoryMode)
	}
	if c.MemoryLimitMiB < 0 {
		return errors.New("memory limit must not be negative")
	}
	if c.AutosaveSeconds < 0 {
		return errors.New("autosave seconds must not be negative")
	}
	if c.MaxMobs < 0 {
		return errors.New("max mobs must not be negative")
	}
	if c.WorldBorderSize < 0 {
		return errors.New("world border size must not be negative")
	}
	if c.WorldBorderSize > 0 && c.WorldBorderSize < 16 {
		return errors.New("world border size must be at least 16 blocks")
	}
	if c.SpawnProtectionRadius < 0 {
		return errors.New("spawn protection radius must not be negative")
	}
	if _, ok := GameModeID(c.GameMode); !ok {
		return fmt.Errorf("unknown game mode %q", c.GameMode)
	}
	if _, ok := DifficultyID(c.Difficulty); !ok {
		return fmt.Errorf("unknown difficulty %q", c.Difficulty)
	}
	if c.OnlineMode && c.SessionServerURL == "" {
		return errors.New("session server URL must not be empty in online mode")
	}
	if c.OnlineMode {
		parsed, err := url.Parse(c.SessionServerURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("session server URL %q must be a valid http or https URL", c.SessionServerURL)
		}
	}
	for i, link := range c.ServerLinks {
		if link.URL == "" {
			return fmt.Errorf("server_links[%d] URL must not be empty", i)
		}
		parsed, err := url.Parse(link.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("server_links[%d] URL %q must be a valid http or https URL", i, link.URL)
		}
		if link.Type == "" && link.Label == "" {
			return fmt.Errorf("server_links[%d] must set type or label", i)
		}
	}
	if c.LogLevel != "" {
		switch c.LogLevel {
		case "debug", "info", "warn", "error":
		default:
			var level slog.Level
			if err := level.UnmarshalText([]byte(c.LogLevel)); err != nil {
				return fmt.Errorf("unknown log level %q", c.LogLevel)
			}
		}
	}
	if c.LogMaxSizeMB < 0 {
		return errors.New("log max size must not be negative")
	}
	if c.RCONEnabled {
		if c.RCONAddress == "" {
			return errors.New("rcon address must not be empty when rcon is enabled")
		}
		if c.RCONPassword == "" {
			return errors.New("rcon password must not be empty when rcon is enabled")
		}
	}
	if c.QueryEnabled && c.QueryAddress == "" {
		return errors.New("query address must not be empty when query is enabled")
	}
	if c.ManagementServerEnabled {
		if c.ManagementServerAddress == "" {
			return errors.New("management server address must not be empty when management server is enabled")
		}
		if c.ManagementServerSecret == "" {
			return errors.New("management server secret must not be empty when management server is enabled")
		}
	}
	if c.VelocityForwardingEnabled && c.VelocityForwardingSecret == "" {
		return errors.New("velocity forwarding secret must not be empty when velocity forwarding is enabled")
	}
	if c.MetricsEnabled && c.MetricsAddress == "" {
		return errors.New("metrics address must not be empty when metrics is enabled")
	}
	if c.SnapshotIntervalSeconds < 0 {
		return errors.New("snapshot interval seconds must not be negative")
	}
	if c.SnapshotKeepCount < 0 {
		return errors.New("snapshot keep count must not be negative")
	}
	if c.IdleHibernateSeconds < 0 {
		return errors.New("idle hibernate seconds must not be negative")
	}
	if c.ConnectionRateLimit.MaxPreAuthPerIP < 0 {
		return errors.New("max pre-auth connections per IP must not be negative")
	}
	rateChecks := [4]struct {
		name string
		val  float64
	}{
		{"handshake_burst", c.ConnectionRateLimit.HandshakeBurst},
		{"handshake_per_sec", c.ConnectionRateLimit.HandshakePerSec},
		{"login_burst", c.ConnectionRateLimit.LoginBurst},
		{"login_per_sec", c.ConnectionRateLimit.LoginPerSec},
	}
	for _, rc := range rateChecks {
		if math.IsNaN(rc.val) || math.IsInf(rc.val, 0) {
			return fmt.Errorf("connection_rate_limit.%s must be finite", rc.name)
		}
	}
	if c.WebAdminEnabled {
		if c.WebAdminAddress == "" {
			return errors.New("web admin address must not be empty when web admin is enabled")
		}
		if c.WebAdminSecret == "" {
			return errors.New("web admin secret must not be empty when web admin is enabled")
		}
	}
	return nil
}

// GameMode 是游戏模式（与原版 Game Type ID 一致）。
type GameMode uint8

// 游戏模式常量。
const (
	GameModeSurvival  GameMode = 0
	GameModeCreative  GameMode = 1
	GameModeAdventure GameMode = 2
	GameModeSpectator GameMode = 3
)

// Difficulty 是原版 Difficulty 枚举的序号（Peaceful=0/Easy=1/Normal=2/Hard=3）。
type Difficulty uint8

const (
	DifficultyPeaceful Difficulty = iota
	DifficultyEasy
	DifficultyNormal
	DifficultyHard
)

// DifficultyID 把配置中的难度名转换为原版枚举序号。
func DifficultyID(name string) (Difficulty, bool) {
	switch name {
	case "peaceful":
		return DifficultyPeaceful, true
	case "easy":
		return DifficultyEasy, true
	case "normal":
		return DifficultyNormal, true
	case "hard":
		return DifficultyHard, true
	}
	return 0, false
}

// DifficultyName 返回难度枚举的配置名。
func DifficultyName(difficulty Difficulty) (string, bool) {
	switch difficulty {
	case DifficultyPeaceful:
		return "peaceful", true
	case DifficultyEasy:
		return "easy", true
	case DifficultyNormal:
		return "normal", true
	case DifficultyHard:
		return "hard", true
	}
	return "", false
}

// GameModeID 把配置中的游戏模式名解析为 ID。
func GameModeID(name string) (GameMode, bool) {
	switch name {
	case "survival":
		return GameModeSurvival, true
	case "creative":
		return GameModeCreative, true
	case "adventure":
		return GameModeAdventure, true
	case "spectator":
		return GameModeSpectator, true
	}
	return 0, false
}

// GameModeName 返回游戏模式的配置名（GameModeID 的反向映射）。
func GameModeName(mode GameMode) (string, bool) {
	switch mode {
	case GameModeSurvival:
		return "survival", true
	case GameModeCreative:
		return "creative", true
	case GameModeAdventure:
		return "adventure", true
	case GameModeSpectator:
		return "spectator", true
	}
	return "", false
}

// randomSeed 生成非零随机世界种子（加密随机源；失败时回退到时间戳）。
func randomSeed() int64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		seed := time.Now().UnixNano()
		if seed == 0 {
			return 1
		}
		return seed
	}
	seed := int64(binary.LittleEndian.Uint64(buf[:]))
	if seed == 0 {
		return 1
	}
	return seed
}

const (
	WorldSeedPolicyReject  = "reject"
	WorldSeedPolicyRebuild = "rebuild"
	WorldSeedPolicyBlend   = "blend"
)
