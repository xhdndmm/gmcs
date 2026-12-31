# 配置与工具参数参考

本文档是 gmcs 的**配置字段**与**命令行工具参数**的唯一维护副本：

- 服务器配置文件（`gmcs.json`）、世界运行时状态文件（`world/level.json`）、
  日志与审计文件、构建期 PGO 配置；
- `cmd/gmcs`（服务器）、`cmd/gmcsload`（压测客户端）与 `tools/` 下各工具的
  命令行参数；
- 游戏内命令表、Tab 补全/目标选择器规则与权限等级（§6）；
- `scripts/` 下脚本的参数摘要。

[README.md](README.md) 只保留快速开始、功能概览与使用说明，字段表与参数
列表不再重复。修改任何配置字段或命令行参数时，请同步更新本文档（并保留
脚本/工具 `-h` 输出中的用法说明）。

---

## 1. 配置文件

### 1.1 `gmcs.json`（服务器配置）

- 默认路径为工作目录下的 `gmcs.json`，可用 `-config` 指定其它路径。
- 文件不存在时服务器**自动生成**默认配置并写入一个随机 `world_seed`
  （生成后固定，除非手动修改）；随后正常启动。
- 文件存在时以「默认值 + 文件字段」合并：**缺失字段回退默认值**，
  因此升级后新增字段无需手改旧配置。
- 保存使用「写临时文件 + rename」的原子写入，避免部分写入。
- 启动时先执行 `internal/config.Validate`，再由 `cmd/gmcs` 检查
  `pprof_address` 必须为回环地址；不合法时服务器拒绝启动并打印原因，例如
  `view_distance` 越界、未知 `game_mode`、`server_links` 缺 `url`、非回环
  `pprof_address`。
- 命令行 `-listen` 覆盖文件中的 `listen_address`。

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `listen_address` | string | `":25565"` | TCP 监听地址；不能为空 |
| `motd` | string | `A gmcs 1.21.11 development server` | 服务器列表显示的 MOTD |
| `version_name` | string | `"gmcs-1.21.11"` | 服务器列表显示的版本名；不能为空 |
| `protocol_version` | int | `774` | 服务器列表协议号（1.21.11）；同时用于拒绝不兼容客户端 |
| `max_players` | int | `100` | 列表显示的最大玩家数（≥1） |
| `max_connections` | int | `256` | 最大并发 TCP 连接数（≥1，含未登录连接） |
| `connection_rate_limit` | object | 见下方说明 | 连接阶段单 IP 限流与预认证连接配额；默认保持安全基线开启 |
| `view_distance` | int | `10` | 发给客户端的视距（区块，2–32） |
| `world_dir` | string | `"world"` | 世界数据目录（区块/实体/玩家/level.json） |
| `memory_mode` | string | `"auto"` | 内存/性能档位：`auto` / `low` / `mid` / `high`，见 §1.1.1 |
| `memory_limit_mib` | int | `0` | 显式 Go 软内存上限（MiB）；0 表示按模式选默认；非 0 覆盖模式默认值 |
| `world_seed` | int64 | 首次生成时随机 | 地形生成种子；与 `world/level.json` 中记录不一致时拒绝启动 |
| `world_border_size` | int | `0` | 世界边界边长（方块，以 0,0 为中心的正方形）；0 不限制，非 0 必须 ≥16 |
| `spawn_protection_radius` | int | `0` | 出生点保护半径（方块）；非 OP 不能在此范围内破坏/放置；0 关闭 |
| `game_mode` | string | `"survival"` | 新玩家游戏模式：`survival`/`creative`/`adventure`/`spectator` |
| `force_gamemode` | bool | `false` | 开启时登录一律使用上面的 `game_mode` 覆盖玩家存档中的模式（原版 `server.properties` 的 `force-gamemode`）；关闭时沿用存档里的模式 |
| `difficulty` | string | `"easy"` | 世界难度：`peaceful`/`easy`/`normal`/`hard`；启动时覆盖 `level.json` 中的旧难度，`/difficulty` 的修改只在本次运行内有效 |
| `difficulty_locked` | bool | `false` | 锁定难度（Change Difficulty 包的 locked 标志） |
| `spawn_monsters` | bool | `true` | 是否在玩家附近生成敌对生物 |
| `max_mobs` | int | `8` | 同时存在的生物上限（0 表示不生成） |
| `autosave_seconds` | int | `300` | 自动保存间隔（秒）；0 禁用自动保存 |
| `online_mode` | bool | `false` | 启用正版验证（会话服务器校验账号） |
| `enforce_secure_profile` | bool | `true` | 强制安全档案：正版模式下校验聊天消息签名，失败按原版断开；离线模式忽略 |
| `session_server_url` | string | `"https://sessionserver.mojang.com"` | 会话验证服务基地址（`online_mode` 时必须非空） |
| `starting_items` | string / string[] | `["minecraft:stone"]` | 新玩家初始物品：`minecraft:stone` 或 `minecraft:stone*64`（数量上限 64）；按顺序放入快捷栏 |
| `server_links` | 对象数组 | `[]` | 服务器列表链接；空数组表示不发送 Server Links 包 |
| `ops` | string / string[] | `[]` | 管理员名单：`"Alice"`（等价 4 级）或 `"Alice:2"`（1–4 级） |
| `permissions` | object | `{}` | 细粒度命令权限节点，见 §1.1.2 |
| `pprof_address` | string | `""` | pprof/`/debug/metrics` 监听地址（如 `127.0.0.1:6060`）；空值关闭；**只允许回环地址** |
| `log_file` | string | `"logs/gmcs.log"` | 日志文件；空值只输出到标准错误；按大小轮转 |
| `log_level` | string | `"info"` | 日志级别：`debug`/`info`/`warn`/`error` |
| `log_max_size_mb` | int | `16` | 单个日志文件上限（MiB）；超过后当前文件重命名为 `<文件>.1` |
| `audit_log_file` | string | `"logs/audit.jsonl"` | 审计日志（JSONL）；空值禁用 |
| `rcon_enabled` | bool | `false` | 启用 Source RCON TCP 远程控制台协议（启用时 `rcon_address` 与 `rcon_password` 必须非空） |
| `rcon_address` | string | `"127.0.0.1:25575"` | Source RCON TCP 监听地址 |
| `rcon_password` | string | `""` | Source RCON 认证密码（常量时间校验，空密码禁止启用） |
| `query_enabled` | bool | `false` | 启用 GameSpy4 UDP Query 服务器状态查询协议 |
| `query_address` | string | `":25565"` | GameSpy4 UDP Query 监听地址（启用时必须非空） |

`StringList` 类型字段（`starting_items`、`ops` 及 `permissions` 的值）支持
两种写法：JSON 数组，或单个字符串（`"ops": "Alice"` 等价 `"ops": ["Alice"]`）。

`connection_rate_limit` 字段：

| 子字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `enabled` | bool | `true` | 客户端握手/登录限流与每 IP 预认证配额的总开关；`false` 时三项均跳过。管理接口鉴权失败限流不受此开关影响，始终启用 |
| `handshake_burst` | float | `120` | 握手阶段单 IP 令牌桶突发容量；`<=0` 表示该级不限流 |
| `handshake_per_sec` | float | `60` | 握手阶段单 IP 每秒补充令牌数；`<=0` 表示该级不限流 |
| `login_burst` | float | `30` | 登录阶段单 IP 令牌桶突发容量；`<=0` 表示该级不限流 |
| `login_per_sec` | float | `15` | 登录阶段单 IP 每秒补充令牌数；`<=0` 表示该级不限流 |
| `max_pre_auth_per_ip` | int | `16` | 单 IP 同时处于握手/登录/配置阶段的连接数上限；`0` 表示不限制；不能为负数 |

示例（仅用于本机压测/调试；所有客户端共享同一 loopback IP 时需关闭或调高，
**不要在生产公网配置中关闭**）：

```json
"connection_rate_limit": {
  "enabled": false
}
```

`server_links` 示例：

```json
"server_links": [
  {"type": "bug_report", "url": "https://example.com/bugs"},
  {"label": "Community", "url": "https://example.com/community"}
]
```

`type` 取原版已知类型（`bug_report`、`community_guidelines`、`support`、
`status`、`feedback`、`community`、`website`、`forums`、`news`、
`announcements`）时客户端显示本地化名称；`type` 为空时必须提供 `label`。
每项 `url` 不能为空。

最小可用配置：

```json
{
  "listen_address": ":25565",
  "world_dir": "world"
}
```

#### 1.1.1 内存模式（`memory_mode` / `memory_limit_mib`）

启动时读取系统空闲内存（Linux `/proc/meminfo` 的 `MemAvailable`；Windows
`GlobalMemoryStatusEx`；其它平台视为检测失败），分为三档。档位只影响
worker 数量、缓存容量、队列长度与 Go 软内存上限，**不改变任何方块、协议或
游戏规则**：三档生成的世界逐方块一致。

| 档位 | 目标内存 | Go 软上限 | 预生成 worker | 区块内部并行（3×3 邻域 / 5×5 预取） | 基础地形/地物缓存 |
| --- | --- | --- | --- | --- | --- |
| `low` | < 2 GiB | `max(192, min(空闲/2, 400))`；检测失败或显式 `low` 为 400 MiB | `min(CPU/2, 3)`，≤2 核为 1 | 1–3 / 1–4 | 96 / 16 |
| `mid` | 2–8 GiB | `min(空闲/2, 3584)`，最少 1536 MiB | `min(CPU/2, 4)`，≤2 核为 1 | 1–3 / 1–3（≥12 核为 4） | 320 / 48 |
| `high` | > 8 GiB | `min(空闲/2, 6144)`，最少 4096 MiB | `min(CPU/2, 8)`，≤2 核为 1 | 1–4 / 1–4 | 640 / 96 |

`auto` 按空闲内存选择档位：< 2 GiB → `low`，2–8 GiB → `mid`，≥ 8 GiB →
`high`；显式 `memory_limit_mib` 低于 1024 时仍选 `low`（小堆不放大生成并发）。

其他随档位调整的参数：

- 预生成队列容量：`low` 2048、`mid` 4096、`high` 8192；
- 跨玩家共享的区块数据包缓存：`low` 1024、`mid` 4096、`high` 8192 项；
- 群系采样缓存上限：`low` 32,768、`mid` 200,000、`high` 400,000 条。

worker 数同时受逻辑 CPU 数约束：2 核及以下（含 1 核极端环境）固定为 1 个
预生成 worker，避免生成与 Tick/GC 抢核；高核数机器才会提高并发。

“区块内部并行”是单个区块 3×3 地物邻域与 5×5 基础地形预取的并行会话数
（`vanilla.PerformanceProfileForLevel` → `ScaleForCPU`）。两者都按逻辑 CPU 数
收缩：≤2 核为 1、≤4 核为 2；其余核数下 `low` 为 3 / 4，`mid` 为 3 / 3
（≥12 核 4 / 4），`high` 为 4 / 4。

优先级：环境变量 `GOMEMLIMIT` > `memory_limit_mib` > 模式默认上限。
检测失败时保守回退到 `low`。实际选择结果在启动日志的
`memory mode enabled` / `memory mode selected` 行中可见（含
`performance_level` 与 `gomaxprocs`）。

#### 1.1.2 权限（`ops` / `permissions`）

- `ops` 项解析为等级：`"Alice"` 等价 `"Alice:4"`，也可写 `"Alice:1"`–`"Alice:4"`。
- `permissions` 的键是玩家名（大小写不敏感），`"*"` 表示所有玩家；值是节点
  列表或单个字符串，例如：

  ```json
  "permissions": {
    "Alice": ["gmcs.command.gamemode", "gmcs.command.*"],
    "*": "gmcs.command.spawn"
  }
  ```

- 节点支持精确匹配、前缀通配（`gmcs.command.*`）与全通配（`*`）。
  内建节点名为 `gmcs.command.<命令名>`，命令表与所需等级见 §6 与
  `internal/server/commands.go`。
- 离线模式下 `ops`/`permissions` 按玩家名匹配，玩家名可被冒充；启动日志会
  给出警告，公网部署应启用 `online_mode`。

### 1.2 `world/level.json`（世界运行时状态）

gmcs 自定义文件（**不是**原版 `level.dat`），保存世界时间、天气、游戏规则、
难度、世界边界与出生点；自动保存与关服时原子写盘。文件缺失时使用默认值。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `world_seed` | int64 | 创建世界时使用的种子；与 `gmcs.json` 的 `world_seed` 冲突时服务器拒绝启动（提示更换 `world_dir` 或删除旧世界） |
| `world_age` | int64 | 游戏刻计数（原版 gameTime）；负数按 0 处理 |
| `raining` | bool | 是否下雨 |
| `thundering` | bool | 是否雷暴 |
| `clear_ticks` | int32 | 剩余晴天刻数 |
| `rain_ticks` | int32 | 剩余降雨刻数 |
| `thunder_ticks` | int32 | 剩余雷暴刻数 |
| `gamerules` | object | 已实现游戏规则的持久化值；键为规则名，值为 JSON 原始类型。未知规则名会报错（不会静默忽略），支持范围见 `internal/server/gamerules.go` 与 `/gamerule` |
| `difficulty` | int | 运行时难度（0–3）；缺省时保留 `gmcs.json` 的 `difficulty`。由于配置文件启动时强制覆盖，该字段通常只反映本次运行内的 `/difficulty` 修改 |
| `difficulty_locked` | bool | 难度锁定标志（原版 level.dat DifficultyLocked）；配置未强制锁定时从存档恢复 |
| `border_center_x` / `border_center_z` | float | 世界边界中心（缺省时用配置/默认值） |
| `border_size` | float | 世界边界边长 |
| `border_damage_amount` | float | 边界外每方块伤害 |
| `border_damage_buffer` | float | 边界伤害缓冲距离 |
| `border_warning_blocks` | int32 | 边界警告距离（方块） |
| `border_warning_time` | int32 | 边界警告提前量（刻） |
| `spawns` | 数组 | `/setworldspawn` 设置的各维度出生点：`{"dimension": "minecraft:overworld", "x": .., "y": .., "z": ..}` |

> 该文件由服务器维护。手工编辑时请保持 JSON 合法；世界已生成的种子不要
> 在此处改动，否则会与 `gmcs.json` 冲突或产生区块接缝。
>
> 保存时同时把可表达字段镜像到原版 gzip NBT `level.dat`（保留已有文件中
> 未识别的原版字段，并写出完整 seed/三维度 `WorldGenSettings`）、`scoreboard.dat`
> 与 `playerdata/<uuid>.dat`（玩家基础状态/物品/效果/重生点，保留未知字段）；
> 当对应 JSON 文件不存在时，启动会尝试从原版文件读取。该兼容层覆盖 gmcs
> 支持的时间/天气/难度/锁定/规则/边界、记分板/队伍/显示槽与玩家记录，
> 仍不是完整的原版存档转换器。

### 1.3 世界目录下的其它 JSON 状态文件

这些文件都在 `world_dir` 下，由服务器原子写入，**不要手改**；格式与
原版同名文件不同（按玩家名而非 UUID）：

| 文件 | 格式 | 维护方式 |
| --- | --- | --- |
| `whitelist.json` | `{"enabled": bool, "players": ["name", ...]}` | `/whitelist on\|off\|add\|remove\|list\|reload`；文件缺失视为关闭且名单为空；名字小写比较 |
| `ops.json` | `{"ops": ["name", "name:level"]}` | `/op`、`/deop`；**存在时覆盖** `gmcs.json` 的 `ops`（空名单也会写文件，避免重启后又从配置文件恢复） |
| `banned-players.json` | `{"players": [{"name": "...", "reason": "..."}]}` | `/ban`、`/pardon`；兼容旧格式 `{"players": ["name", ...]}` |
| `banned-ips.json` | `{"ips": [{"ip": "...", "reason": "..."}]}` | `/ban-ip`、`/pardon-ip` |

玩家存档 `world/players.json`、实体存档 `world/entities.json` 与区块
数据文件属于数据文件（不是配置），详见 [README.md](README.md) 的「玩家数据」
一节。

### 1.4 日志与审计文件

- `log_file`：纯文本日志（slog TextHandler），控制台与文件同时输出；
  超过 `log_max_size_mb` 轮转为 `<文件>.1`（只保留一份备份）。
- `audit_log_file`：JSONL 审计日志（slog JSONHandler），事件名在 `msg`
  字段，其余为属性：

  | 事件 | 属性 |
  | --- | --- |
  | `join` | `player`、`uuid`、`dimension` |
  | `leave` | `player`、`uuid` |
  | `chat` | `player`、`message` |
  | `command` | `player`、`command` |
  | `kick` | `player`、`by`、`reason` |

  审计日志同样按 `log_max_size_mb` 轮转。

### 1.5 构建期配置（PGO）

- `cmd/gmcs/default.pgo` 是随仓库提交的 PGO 配置文件；`go build ./cmd/gmcs`
  与 `scripts/build.sh` 默认 `-pgo=auto` 自动应用它（文件缺失时自动忽略）。
- 关闭方式：`PGO=off scripts/build.sh`，或直接 `go build -pgo=off ./cmd/gmcs`。
- 重新生成：`scripts/genpgo.sh`（见 §5）。

---

## 2. 服务器程序（`cmd/gmcs`）

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-config` | `gmcs.json` | 配置文件路径；不存在时生成默认配置 |
| `-listen` | 空 | 覆盖配置中的 `listen_address` |

```bash
go run ./cmd/gmcs -config ./server/gmcs.json -listen 127.0.0.1:25565
```

- 控制台从标准输入读取命令（可带或不带 `/`），命令表见
  [README.md](README.md#服务器控制台)。
- 环境变量 `GOMEMLIMIT` 优先于配置的内存上限（见 §1.1.1）。

---

## 3. 压测客户端（`cmd/gmcsload`）

离线模式模拟客户端：握手 → 登录 → 配置 → 进入世界，随后持续移动并回复
Keep Alive / Chunk Batch Received。仅用于压测与观测，不参与服务器运行。

```bash
go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 50 -duration 20s
```

### 3.1 连接与规模

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `127.0.0.1:25565` | 服务器地址 |
| `-players` | `10` | 并发客户端数（≥1，用户名前缀 + 序号） |
| `-duration` | `20s` | 压测持续时间（>0） |
| `-ramp` | `50ms` | 相邻客户端启动间隔（0 表示全部同时启动） |
| `-prefix` | `LoadBot` | 用户名前缀 |
| `-protocol` | `774` | 握手用协议版本 |

### 3.2 移动

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-move-interval` | `50ms` | 位置包间隔（20 tick/秒；0 表示完全静止） |
| `-random-move` | `true` | 随机方向移动：每个客户端按序号均匀分布出发方向并在半径内换向；`=false` 时为沿 +X 匀速的确定性基线 |
| `-move-radius` | `64` | 距出生点（首次同步位置）的最大活动半径（方块）；0 不限 |
| `-random-turn` | `2s` | 平均换向间隔（实际在 0.5×–1.5× 间随机；0 表示每个位置包都换向） |
| `-move-seed` | `1` | 随机种子；第 i 个客户端使用 `seed + i*7919`，同一命令可复现 |
| `-speed` | `0` | 移动速度（方块/秒）；0 表示按状态取 1.3（潜行）/4.0（步行）/5.6（疾跑） |
| `-sprint` | `false` | 上报疾跑输入（会随位置包发送 Sprint 位）；与 `-sneak` 互斥 |
| `-sneak` | `false` | 上报潜行输入（Shift 位）；默认降低移动速度 |
| `-jump-interval` | `0` | 跳跃间隔（0 不跳）；按原版初速度 0.42、重力 0.08、阻力 0.98 的近似弧线 |

移动细节：位置按 20 tick/秒推进，视线（yaw）对准行进方向，必要时发送
Position and Rotation；死亡期间暂停移动，重生后等待服务器
Synchronize Player Pos 再继续。

### 3.3 行为

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-rotate-interval` | `0` | 随机视角更新间隔（0 不转）；在行进方向上叠加 ±80° 内的偏移 |
| `-swing-interval` | `0` | 挥手间隔（0 不挥） |
| `-attack-interval` | `0` | 攻击最近的已追踪实体间隔（4.5 格内；先挥手再 Interact）；0 不攻击 |
| `-chat-interval` | `0` | 发送聊天消息间隔（0 不聊天） |
| `-chat` | `gmcsload` | 聊天消息内容 |
| `-command-interval` | `0` | 发送命令间隔（0 不发送） |
| `-command` | `/list` | 重复发送的命令（前导 `/` 可有可无） |
| `-tick-end` | `true` | 每 tick 发送 Client Tick End |
| `-auto-respawn` | `true` | 死亡后自动发送重生请求 |
| `-verbose` | `false` | 打印每个客户端的分阶段耗时与结束原因 |

### 3.4 输出与注意事项

结束时打印：

| 输出项 | 含义 |
| --- | --- |
| 成功进入世界 / 失败 | `failed` 统计连接或协议错误；被服务器断开单独计数 |
| 进入世界耗时 | 从建立连接到收到首个 Play 包（Login）的最短/平均/p95/最长 |
| 收包 / 流量 | 客户端收到的 Play 包数量与解压后字节数（含每客户端平均） |
| 包类型分布（前 5） | 按包 ID 统计数量占包总数、字节占总字节的比例 |
| 模拟行为 | 死亡、重生、攻击、聊天、命令的发送/观测次数 |

- 仅支持离线模式；`enforce_secure_profile=true` 的正版服务器会拒绝未签名聊天。
- 客户端通过回环连接时测量的是客户端侧观测值，不代表真实网络延迟。
- `-players` 较大时应配合 `-ramp`，避免瞬间打满 `max_connections`。

---

## 4. 数据生成与校验工具

### 4.1 `tools/genregistries`

从官方客户端 jar 与服务端 `--reports` 输出生成本仓库的注册表数据
（**不要手改生成文件**）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-jar` | 空 | Minecraft **客户端** jar 路径；非 `-states-only` 时必填 |
| `-reports` | 空 | `reports/registries.json` 路径；非 `-states-only` 时必填 |
| `-blocks` | 空 | `reports/blocks.json` 路径；**始终必填** |
| `-items` | 空 | `reports/items.json` 路径（食物数值与堆叠上限）；省略时不更新 |
| `-out` | `internal/registry/data_generated.go` | 主输出文件；其**所在目录**用于放置全部生成文件 |
| `-version` | `1.21.11` | 写入生成文件注释的版本标记 |
| `-light` | 空 | 官方 `BlockLight` 导出的光照快照（`.txt`/`.txt.gz`） |
| `-motion` | 空 | 官方 `BlockMotion` 导出的 `blocksMotion`/`solidRender` 快照（`.txt`/`.txt.gz`） |
| `-states-only` | `false` | 只从 `-blocks`（可配合 `-light`/`-motion`）重生成方块状态相关表，不需要 `-jar` 与 `-reports` |

- 快照生成方式见 §4.4；导出时不能省略 `solidRender`（OCEAN_FLOOR 与
  PlaceOnGround 谓词不能用碰撞形状代替）。
- 输出目录受 `-out` 的目录部分控制；仓库内默认输出到 `internal/registry/`。

### 4.2 `tools/genworldgen`

从官方服务端（或客户端）jar 提取世界生成数据（噪声设置、密度函数、噪声
参数、群系气候、三个维度的 `dimension_type`）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-jar` | 空（必填） | 服务端或客户端 jar 路径；支持 bundler 布局（`META-INF/versions/<ver>/`） |
| `-out` | `internal/world/vanilla/data/worldgen.json.gz` | 输出文件（gzip JSON） |
| `-version` | 空 | 版本标记；空表示从 jar 内 `version.json` 读取 |

### 4.3 `tools/genstructures`

从官方 jar 提取结构模板与结构数据（`worldgen/structure`、`structure_set`、
`template_pool`、`processor_list`、`structure`、`loot_table`）。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-jar` | 空（必填） | 服务端或客户端 jar 路径 |
| `-out` | `internal/world/vanilla/data/structures.tar.gz` | 输出 tar.gz |

### 4.4 `tools/vgoracle`（Java 数据导出）

用于从官方 jar 导出 `tools/genregistries` 需要的快照文件。需要 JDK 与官方
服务端 jar + 其 libraries：

```bash
javac -cp "" -d /tmp/vgoracle tools/vgoracle/BlockLight.java
java -cp "/tmp/vgoracle:<server.jar>:<official-libraries>/*" \
  oracle.BlockLight /tmp/block_light.txt

javac -cp "" -d /tmp/vgoracle tools/vgoracle/BlockMotion.java
java -cp "/tmp/vgoracle:<server.jar>:<official-libraries>/*" \
  oracle.BlockMotion /tmp/block_motion.txt
```

其余 `tools/vgoracle/*.java`（`Oracle`、`BiomeParameters`、`BlendedNoise`、
`DisplayEntityData` 等）是逐项对照用的诊断程序，参数见各文件头部注释。

### 4.5 `tools/mapconvert`

gmcs 存档与原版 Anvil 地图的双向转换工具，子命令 `gmcs2vanilla` 与
`vanilla2gmcs`。参数与限制的详细说明见 [MAP_CONVERT.md](MAP_CONVERT.md)：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-src` | 空（必填） | 源世界目录 |
| `-dst` | 空（必填） | 目标世界目录 |
| `-dimension` | `overworld` | `overworld` / `the_nether` / `the_end` |
| `-overwrite` | `false` | 覆盖已存在的目标区域文件（`gmcs2vanilla`） |
| `-seed` | `0` | 预留的 `level.dat` 种子参数；当前只保留参数值，不写 `level.dat` |

### 4.6 `tools/vancmp`

世界生成对拍工具：读取官方 1.21.11 区域文件，与 gmcs 生成结果逐方块比较。
除特别说明外，所有参数均可组合；使用 `-mca` 之外的模式（`-list`/`-dump`/
`-grid`）不需要区域文件。

**基本参数**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-mca` | 空 | 官方区域文件路径（`r.x.z.mca`）；对比模式必填 |
| `-seed` | `4321` | 世界种子 |
| `-dimension` | `overworld` | 维度：`overworld`/`nether`/`end` |
| `-limit` | `3` | 最多对比多少个区块 |
| `-names` | `false` | 只打印区块的方块名统计（不做对比） |
| `-top` | `12` | `-names` 模式打印多少种方块 |

**区块窗口**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-cx-min` / `-cx-max` | ±2^30 | 只对比区块 x 在该闭区间内的区块 |
| `-cz-min` / `-cz-max` | ±2^30 | 只对比区块 z 在该闭区间内的区块 |

**生成开关（决定 gmcs 侧执行哪些阶段）**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-aquifers` | `true` | 是否启用含水层（`false` 只验证密度函数） |
| `-carvers` | `true` | 是否运行雕刻器（`false` 验证密度/含水层/表面规则） |
| `-only-carver` | 空 | 只保留指定雕刻器（逗号分隔，用于逐类对比） |
| `-features` | `true` | 是否运行群系地物 |
| `-region-features` | `true` | 是否合并 3×3 邻域地物写入 |
| `-feature-filter` | 空 | 只执行名称包含该子串的群系地物（空表示全部） |
| `-feature-exact` | `false` | 把 `-feature-filter` 当作精确地物名（可带 `minecraft:` 前缀） |
| `-structures` | `true` | 是否运行结构 |
| `-beard` | `true` | 结构是否应用 Beardifier 密度偏移 |
| `-ore-veins` | `true` | 是否启用原版矿脉（`ore_veins_enabled`） |
| `-halo` | `0` | 生成目标区块前预生成多少圈邻区块（模拟官方 WorldGenRegion 边界） |

**输出与诊断**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-hist` | `false` | 打印按 Y 的差异直方图 |
| `-diff-out` | 空 | 把逐方块差异写入文件（`x y z 官方 gmcs`） |
| `-leaf-distance` | `false` | 额外统计同坐标、同名树叶的 `distance` 差异 |
| `-leaf-distance-out` | 空 | 启用树叶距离统计并导出差异（`x y z 官方距离 gmcs距离`） |
| `-only-block` | 空 | 只比较指定方块名（逗号分隔），用于隔离单个地物 |
| `-block-out` | 空 | 把 `-only-block` 选中方块的全部坐标写入文件 |
| `-dumpblock` | 空 | 打印指定方块在官方与生成结果中的前若干坐标 |
| `-pair` | `-1000` | 打印某个 y 的官方/gmcs 密度符号对照 |
| `-col` | 空 | 打印单个方块列（`x,z`）的官方与 gmcs 对比 |
| `-biome-at` | 空 | 比较指定坐标 `x,y,z` 的官方/gmcs 群系 |
| `-base-mca` | 空 | 纯地形参考区域文件；只统计基础地形一致的位置（隔离地物残差） |

**密度函数与网格**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-list` | `false` | 列出所有密度函数名（不需要 `-mca`） |
| `-dump` | 空 | 打印某个密度函数的 JSON 定义（不需要 `-mca`） |
| `-grid` | 空 | 打印某个密度函数在 16×16 网格上的取值（不需要 `-mca`） |
| `-gx` / `-gz` | `0` / `0` | 网格起点 x/z |
| `-gy` | `64` | 网格所在 y |
| `-density` | `false` | 对比密度符号（配合密度探针世界） |
| `-density-node` | 空 | 把 `final_density` 替换成给定的 JSON 表达式 |
| `-export` | 空 | 导出官方密度符号位图到该路径（配合 `-density`） |

**对齐与随机流诊断**

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-dx` / `-dy` / `-dz` | `0` | 对比时给 gmcs 侧坐标加偏移 |
| `-swapxz` | `false` | 对比时交换 gmcs 的 x/z |
| `-feature-index-offset` | `0` | 诊断：给 `setFeatureSeed` 的 feature index 加偏移 |
| `-override-feature` | 空 | 诊断：覆盖指定的 placed_feature |
| `-override-count` | `-1` | 诊断：把 `-override-feature` 的第一个 count modifier 改为该值 |
| `-override-configured` | 空 | 诊断：用该 JSON 文件覆盖 `-override-feature` 的 configured_feature |

参考世界与固定参数脚本见 [TODO.md](TODO.md) §2.0 与本文 §5
（原 `worldgen-features-notes.md` 已删除）。

### 4.7 `tools/vandump`

临时抓包客户端：连接官方服务器，完成握手/登录/配置阶段，把 Play 阶段收到的
每个包（ID + 十六进制负载）追加写入文件，用于核对 gmcs 的编码。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `127.0.0.1:25565` | 服务器地址 |
| `-name` | `Dumper` | 玩家名（离线模式 UUID） |
| `-out` | `/tmp/vt/dump.hex` | 输出文件 |
| `-stop-after` | `0` | 收到该包 ID 后停止（默认 0，即收到包 ID 0x00 时停止）；`-1` 表示不按包 ID 停止，直到连接结束 |

协议版本固定为 774（1.21.11）；仅支持离线服务器。

### 4.8 `tools/packetoracle`

官方客户端 codec oracle（Java）与 Go 侧消费测试。运行方式、环境变量
（`GMCS_ORACLE`、`GMCS_CLIENT_JAR`、`GMCS_MINECRAFT_LIBS`）与覆盖清单见
[PACKET_ORACLE.md](PACKET_ORACLE.md)。

---

## 5. 脚本参数摘要

脚本头部的注释是完整用法；下表只列入口与主要参数。

| 脚本 | 用法 | 主要参数 / 环境变量 |
| --- | --- | --- |
| `scripts/build.sh` | 构建当前平台或交叉编译 | 位置参数 `<os>/<arch>`；`--all`、`--clean`；环境变量 `OUTPUT_DIR`、`VERSION`、`STRIP`、`PGO` |
| `scripts/test.sh` | 格式 + 构建 + vet + 单测 + 文档链接（+可选 race/bench） | `--no-race`、`--bench`；环境变量 `TESTFLAGS`、`RACEFLAGS`、`BENCHFLAGS` |
| `scripts/linux-race.sh` | 按 CI 分组矩阵跑 race（或全量） | `--full`、`--unit`、`--groups <名,名>`、`--run <正则>`、`--packages <列表>`、`--out <目录>`、`--timeout <时长>` |
| `scripts/test-groups.py` | 发现并按测试组隔离运行 `internal/server` 等大包 | `--list`、`--verify`、`--suite <套件>`、`--group <组>`、`--shard <i/n>` |
| `scripts/rerun-tests.py` | 运行 `go test -json`，汇总失败并对失败测试定向重跑 | `--run <正则>`、位置参数为包列表（默认 `./...`）；`TEST_TIMEOUT` 控制超时 |
| `scripts/bench-baseline.sh` | 固定 benchmark 入口（区块生成/编码/存档/Tick） | 位置参数 `[count]`（重复次数，默认 5） |
| `scripts/genpgo.sh` | 采样热路径 benchmark 并合并为 `cmd/gmcs/default.pgo` | `--benchtime=<时长>`；环境变量 `BENCHTIME` |
| `scripts/gen-reference-world.sh` | 用官方服务端生成可复现参考世界 | `<server.zip> <output-dir> [seed] [x1 z1 x2 z2]`；环境变量 `JAVA_BIN`、`JAVA_MEM`、`STARTUP_TIMEOUT`、`FORCELOAD_SETTLE_SECONDS`、`SAVE_SETTLE_SECONDS`、`GENERATE_STRUCTURES` |
| `scripts/vancmp-reference.sh` | 固定参数跑 4 个区域文件的 vancmp 对拍 | `<reference-world-dir> <output-dir> [seed]`（seed 默认 4321） |
| `scripts/compare-reference-128.py` | 128×128 区块窗口化对比并生成热力图 | `--ref`、`--out`、`--vancmp`、`--seed`、`--start`、`--end`、`--window`、`--jobs`、`--structures`、`--features`、`--carvers`、`--ore-veins` |
| `scripts/oracle-check.sh` | 无参数：oracle fixture + 协议/服务器相关测试冒烟 | 无 |
| `scripts/perf-matrix.sh` | 低/中/高三档内存 × 1c1g/4c4g/full 环境 × 10/50/500 玩家 loopback 矩阵采样 | `--out`、`--envs`、`--modes`、`--players`、`--duration`、`--duration-500`、`--addr`、`--pprof`、`--server-bin`、`--load-bin` |
| `scripts/observe.sh` | 启动 gmcsload 并采样服务器 RSS | `<server-pid> [address] [duration]`；环境变量 `GMCSLOAD`、`PLAYERS`、`INTERVAL` |
| `scripts/soak.sh` | 长时稳定性采样（tick/RSS/goroutine/fd/区块队列） | `--pid` 或 `--launch-config`、`--duration`、`--interval`、`--pprof`、`--addr`、`--players`、`--load-args`、`--load-bin`、`--out`、`--max-rss-growth-mib`、`--min-tps` |
| `scripts/reconnect-stress.sh` | 重复登录/断开的资源回收压测 | `--pid` 或 `--launch-config`、`--connections`、`--players`、`--round-duration`、`--round-sleep`、`--settle`、`--max-goroutine-delta`、`--max-fd-delta`、`--out` |
| `scripts/stream-matrix.sh` | 视距区块流送矩阵采样（fill/catch-up/holes/队列/RSS/goroutine） | `--views`、`--duration`、`--players`、`--out`、`--addr`、`--pprof`、`--server-bin`、`--load-bin` |
| `scripts/check_docs_links.py` | 检查 `docs/`、`README.md` 的相对链接目标是否存在 | 无 |
| `scripts/check_gofmt.py` | 从 stdin 读 `gofmt -l` 结果，区分 CRLF 噪声与真实格式问题 | 无（管道使用） |

`scripts/soak.sh` 与 `scripts/reconnect-stress.sh` 的 `--launch-config` 会由
脚本启动服务器（结束时发送 SIGTERM），因此需要可用的 `dist/gmcs` 与
`dist/gmcsload`（或通过 `--server-bin`/`--load-bin` 指定）。

---

## 6. 内置命令（游戏内）

进入世界后可在聊天栏使用（已通过 Declare Commands 向客户端声明）。命令表、
补全与目标选择器规则原先在 README 维护，现集中在本节（与 §1.1.2 的
`ops`/`permissions` 对应）：

| 命令 | 说明 |
| --- | --- |
| `/help` | 显示可用命令 |
| `/list` | 列出在线玩家 |
| `/spawn` | 传送回出生点 |
| `/spawnpoint [玩家] [x y z]` | 设置强制重生点（任意维度、不依赖床/锚；坐标支持 `~`/`^`，等级 2） |
| `/setworldspawn [x y z]` | 设置当前维度的世界出生点、广播 Set Default Spawn 并持久化到 `level.json`（等级 2） |
| `/playsound <声音> [source] [目标] [x y z] [音量] [音高] [最小音量]` | 在目标或指定坐标播放已注册声音；source 支持 11 个类别，坐标支持 `~`/`^`；`最小音量` 解析但不进入 1.21.11 Sound Effect 包（等级 2） |
| `/stopsound <目标> [source] [sound]` | 停止目标的声音；source 支持 master/music/record/weather/block/hostile/neutral/player/ambient/voice/ui（等级 2） |
| `/seed` | 显示世界种子（需要权限等级 2） |
| `/say <消息>` | 向所有玩家广播消息；支持 `"带 空格 的消息"` 引号与 `\` 转义（需要权限等级 2） |
| `/me <动作>` | 以 emote 聊天样式向所有玩家广播 `* 玩家 动作`；未签名服务器消息 |
| `/msg <玩家> <消息>` / `/tell` / `/w` | 私聊：目标收到 incoming 样式，发送者收到 outgoing 样式；玩家名大小写不敏感 |
| `/teammsg <消息>` / `/tm <消息>` | 只向同队在线玩家发送聊天（等级 0） |
| `/tellraw <目标> <JSON>` | 向目标发送富文本组件（text/translate/color/格式/extra/font）；支持 `click_event` 常见动作与 `hover_event` show_text/show_item |
| `/title <目标> title\|subtitle\|actionbar <JSON> / times ... / clear\|reset` | 发送标题、副标题、动作栏、淡入淡出时间或清除标题（等级 2） |
| `/bossbar add\|remove\|list\|get\|set ...` | 创建/删除/查询/修改自定义 Boss 条；支持名称组件、颜色、样式、值、最大值、可见性与玩家列表（等级 2） |
| `/particle <粒子> [x y z [dx dy dz]] <speed> <count> [force\|normal] [viewers]` | 发送无额外参数粒子；坐标支持 `~`/`^`，viewers 省略时发送给来源维度在线玩家（等级 2；block/dust/item 等带数据粒子暂不支持） |
| `/gamemode <模式> [玩家]` | 切换自己或指定玩家的游戏模式（survival/creative/adventure/spectator，等级 2） |
| `/setblock <x> <y> <z> <方块状态> [replace\|keep\|destroy]` | 设置单个方块；坐标支持 `~` 与 `^`，方块状态支持 `axis`、树叶、台阶/半砖、门/活板门/栅栏门、告示牌/梯子、栅栏/玻璃板/墙等完整放置属性；`destroy` 掉落旧方块，等级 2 |
| `/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态> [keep\|replace [过滤方块]\|destroy\|hollow\|outline]` | 填充区域（最大 32768 格）；坐标支持 `~` 与 `^`，支持 `replace` 过滤、`destroy` 掉落、`hollow` 外壳+内部空气与 `outline` 仅外壳，等级 2 |
| `/clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ> [replace\|masked\|filtered <方块>]` | 复制区域（最大 32768 格），包含方块状态与方块实体数据；坐标支持 `~`/`^`，等级 2 |
| `/summon <实体> [x y z] [NBT]` | 生成已支持的生物或 `text_display`/`item_display`/`block_display`/`marker`/`interaction`/`mannequin`；坐标支持 `~`/`^`，支持引号/复合 NBT 的常用字段（等级 2） |
| `/effect give\|clear <目标> <效果> [秒\|infinite] [等级] [隐藏粒子]` | 给予或清除玩家状态效果；`infinite` 使用 -1 时长，隐藏粒子设置 visible flag；目标支持玩家名与 `@p/@a/@r/@s`（等级 2） |
| `/enchant [<目标>] <附魔> [等级]` | 给主手物品附加附魔；目标支持玩家名与选择器（等级 2） |
| `/tp <目标> [<目的地>\|<x> <y> <z> [<yaw> <pitch>]]` | 传送自己/指定玩家到坐标或玩家；目标支持选择器，坐标支持 `~`/`^`，等级 2 |
| `/give <目标> <物品> [数量]` | 与原版一致的目标/物品顺序（兼容旧顺序 `/give <物品> [数量] [目标]`）；成功时返回 `Gave N [物品] to 目标`。物品带/不带 `minecraft:` 前缀均可，放不下时掉落，支持 `potion[potion_contents={potion:"minecraft:regeneration"}]`，目标支持选择器，等级 2 |
| `/item replace entity\|block ...` / `/item modify entity\|block ...` | 替换玩家槽位或容器槽位物品，或修改 `set_count`/`set_damage`/`set_name`；实体槽位支持 `hotbar.0-8`、`inventory.0-26`、`weapon.mainhand/offhand`、`armor.*` 与 0–40，方块容器仅数字槽位（等级 2） |
| `/loot give\|spawn\|insert\|replace block ...` | 按战利品表发放/生成/插入容器/替换方块槽位；表 ID 缺省补 `minecraft:`，支持数据包战利品表惰性加载（等级 2） |
| `/time set <day\|noon\|night\|midnight\|tick>` / `/time add <tick>` / `/time query` | 查询/修改世界时间（等级 2） |
| `/weather <clear\|rain\|thunder> [秒]` | 设置天气（省略秒数时按原版区间随机，等级 2） |
| `/difficulty [peaceful\|easy\|normal\|hard]` | 查询/切换世界难度，广播 Change Difficulty 并写入 `level.json`（等级 2） |
| `/worldborder get\|set\|add\|center\|damage\|warning ...` | 查询/设置边界尺寸与中心、线性收缩/扩展动画、边界伤害与警告距离/时间，并广播边界包/保存 `level.json`（等级 2） |
| `/gamerule [规则] [值]` | 查看/设置 13 条已实现规则：doWeatherCycle、doDaylightCycle、keepInventory、mobGriefing、fire_spread_radius_around_player、naturalRegeneration、doMobSpawning、showDeathMessages、doTileDrops、doMobLoot、doInsomnia、doEntityDrops、maxCommandChainLength（等级 2） |
| `/xp add\|set\|query [数量] [目标]` | 增加/设置/查询经验值，目标支持玩家名与选择器（等级 2） |
| `/experience add\|set\|query [数量] [玩家]` | `/xp` 的原版别名（等级 2） |
| `/clear [目标] [物品\|*] [最大数量]` | 清空物品栏或指定物品；目标支持玩家名与选择器（等级 2） |
| `/recipe give\|take <目标> <配方>` | 解锁/移除配方书条目（`*` 表示全部），覆盖写入玩家数据并在重连后重放（等级 2） |
| `/fetchprofile <玩家名\|UUID>` | 通过 Mojang 档案 API 查询玩家名/UUID（网络失败或未找到明确报错；等级 2） |
| `/kick <目标> [原因]` | 踢出在线玩家，目标支持玩家名与选择器；原因写入断开提示（等级 3） |
| `/kill [目标]` | 击杀玩家或 `@e` 匹配的生物/掉落物；玩家走正常死亡流程（等级 3） |
| `/damage <目标> <伤害> [伤害类型] [at <x y z>\|by <实体>]` | 对玩家/生物造成伤害；默认 `minecraft:generic`，支持位置与来源实体（等级 2） |
| `/ride <目标> mount <载具>` / `/ride <目标> dismount` | 强制玩家骑乘可骑乘生物/载具或下坐骑；不要求鞍和距离（等级 2） |
| `/tick freeze\|unfreeze\|step [次数]\|rate <1-10000>\|query` | 冻结/恢复/单步/调整 Tick 速率并查询状态（等级 3） |
| `/random value <最小值> <最大值>` / `/random roll <最大值>` | 使用服务器确定性随机源生成随机数（等级 2） |
| `/spreadplayers <x> <z> <spreadDistance> <maxRange> <respectTeams> <targets>` | 将玩家分散传送到目标区域；`respectTeams` 为 true 时同队玩家共享落点（等级 2） |
| `/forceload add\|remove\|query` | 强制加载/释放/查询区块；状态保存到 `forceload.json`，最多 256 区块（等级 2） |
| `/execute as\|at\|positioned\|rotated\|facing\|in\|anchored ... if\|unless ... store ... run <命令>` | 改变执行者/位置/朝向/维度/锚点，支持 `if`/`unless` 条件与 `store` 结果存储后再执行 `run`；`at` 支持玩家/生物/掉落物/箭矢/经验球/载具/TNT（等级 2） |
| `/function <命名空间:路径>\|<#标签> [JSON 宏参数]` | 执行世界 `datapacks` 中的 `.mcfunction` 或函数标签；支持宏参数、嵌套深度上限 8 与 `maxCommandChainLength` 预算（等级 2） |
| `/schedule function <函数\|#标签> <时间>` / `/schedule clear <函数\|#标签>` | 安排/取消延迟函数；时间支持 `t`/`s`/`d` 后缀（等级 2） |
| `/advancement grant\|revoke <目标> <进度> [only <条件>]` | 授予/撤销进度或单个条件；新完成时发放一次经验/配方/战利品奖励（等级 2） |
| `/attribute <目标> <属性> get\|base get\|base set\|<modifier ...>` | 查看/修改玩家属性基础值与修饰符（属性：max_health、movement_speed、attack_damage、armor、armor_toughness；等级 2） |
| `/data get\|merge\|modify\|remove entity\|block ...` | 读取或修改实体/方块实体数据；支持常用实体字段、显示实体变换/文本/物品/方块状态，以及容器 `Items`/`LootTable` 的简化 NBT 路径（等级 2） |
| `/locate biome <群系>` / `/locate structure <结构>` | 在附近有限范围内查找群系或 `random_spread` 结构起点（要塞等 `concentric_rings` 不在本命令扫描范围；等级 2） |
| `/tag <目标> add\|remove\|list [标签]` | 管理实体标签；标签可用于 `@e[tag=...]`（等级 2） |
| `/scoreboard objectives add\|remove\|modify\|list\|setdisplay ...` / `/scoreboard players set\|add\|remove\|operation\|get\|reset\|list ...` | 记分板管理（`command_state.json` 持久化，等级 2）；`modify` 支持 displayname/rendertype，显示槽含 `sidebar.team.<color>`；`health/food/air/armor/xp/level` 自动计分，死亡/击杀计数；`operation` 支持 `= += -= *= /= %= < > ><` |
| `/team add\|remove\|empty\|join\|leave\|list\|modify ...` | 队伍管理（`command_state.json` 持久化，等级 2）；支持颜色、前后缀、友伤、隐身可见性、名牌可见性与碰撞规则，Set Player Team 0x6B 下发 |
| `/op <玩家> [等级]` / `/deop <玩家>` | 授予/移除管理员权限；等级 1–4，名单保存到世界目录 `ops.json`（等级 3）；变更立即向该在线玩家下发权限等级事件（Entity Event 24–28），客户端 F3+F4 游戏模式切换无需重连 |
| `/ban <玩家> [原因]` / `/pardon <玩家>` / `/banlist` | 封禁/解封玩家；名单保存到世界目录 `banned-players.json`，登录阶段拒绝封禁玩家（等级 3） |
| `/ban-ip <IP\|玩家> [原因]` / `/pardon-ip <IP>` | 按远端 IP 封禁/解封玩家；保存到 `banned-ips.json`（等级 3） |
| `/whitelist on\|off\|add\|remove\|list\|reload` | 管理世界目录下的 `whitelist.json`；开启后只允许名单内玩家登录（等级 3） |
| `/dimension <overworld\|the_nether\|the_end>` | 传送到目标维度出生点（等级 3） |
| `/save-all` | 立即保存世界、玩家、实体、地图、level/命令状态（等级 3） |
| `/stop` | 请求优雅关闭服务器；保存世界后退出（等级 4） |
| `/save-off` / `/save-on` | 关闭/开启自动保存；显式 `/save-all` 与关闭流程仍会保存（等级 4） |
| `/reload` | 重新扫描世界 `datapacks` 并原子替换函数/标签注册表，重新执行 `#minecraft:load`；失败时保留旧注册表（等级 2） |
| `/version` | 显示服务端名称、Minecraft 1.21.11 与协议号（所有玩家） |
| `/fillbiome <x1> <y1> <z1> <x2> <y2> <z2> <群系>` | 按 x/z 矩形批量设置地表格 4×4 群系（Y 仅做世界范围校验），标记区块待保存（等级 2） |
| `/place feature\|structure <名称> [x y z]` / `/place jigsaw <起点池> <目标池> [x y z]` | 放置地物、结构或 jigsaw 结构片段，单次最多写入 1,048,576 个方块（等级 2） |
| `/transfer <主机> [端口]` | 向执行玩家发送 Transfer 包要求客户端连接目标地址（端口 1–65535，默认 25565；等级 3） |

>命令补全（Tab）覆盖命令名、`/gamemode`/`/time`/`/weather`/`/dimension` 参数与玩家目标（在线玩家名及 `@p`/`@a`/`@r`/`@s`；`@e` 用于 `/execute at`、`/kill`、`/tp` 的实体目标（玩家/生物/掉落物/箭矢/经验球/载具/TNT/显示实体）），聊天输入时还会补全在线玩家名；目标选择器支持 `name`、`tag`、`team`、`scores={objective=范围}`、顶层 `nbt={字段:值}` 与 `x/y/z`、`dx/dy/dz` 空间过滤，`name`/`tag`/`team` 支持 `!` 取反；
> 管理名单说明：`whitelist.json`、`banned-players.json`、`ops.json` 是 gmcs 自有 JSON 格式（按玩家名，不含 UUID），不等同于原版同名文件；文件格式与优先级见 §1.3。

`ops` 名单项支持 `name`（等价 4 级）或 `name:level`（1–4 级，见
§1.1.2），命令树按玩家等级过滤并在执行时再次校验。所需等级以命令表每行
括号中的等级为准：2 级覆盖世界修改、物品/容器、消息/标题、传送、时间天气、
游戏规则、记分板/队伍、`/execute`、`/function`、`/schedule`、`/advancement`、
`/attribute`、`/data`、`/locate`、`/fillbiome`、`/place`、`/reload` 等；
3 级覆盖 `/kick`、`/kill`、`/dimension`、`/tick`、`/save-all`、`/whitelist`、
`/ban`、`/pardon`、`/banlist`、`/ban-ip`、`/pardon-ip`、`/op`、`/deop`、
`/transfer`；4 级为 `/stop`、`/save-off`、`/save-on`；`/help`、`/list`、
`/spawn`、`/me`、`/msg`、`/tell`、`/w`、`/teammsg`、`/tm`、`/version`
所有玩家可用。
也可以不改 `ops`，而在 `permissions` 中按玩家授予权限节点（如
`"permissions": {"Alice": "gmcs.command.gamemode", "*": "gmcs.command.spawn"}`）：
拥有节点即可使用对应命令，节点形式为 `gmcs.command.<命令名>`。

## 7. 维护规则

- 新增/修改配置字段：更新本文档 §1，并同步 `internal/config` 注释与
  `gmcs.json` 校验规则；README 不重复字段表。
- 新增/修改命令行参数：更新本文档 §2–§5，并保持工具 `-h` 输出一致。
- 新增脚本：在 §5 增加一行，并同步 CI（`.github/workflows/ci.yml`）。
- 新增/修改游戏内命令：更新 §6 命令表与权限等级，并保持
  `internal/server/commands.go` 的 Node/Level 与表格一致。
- 本文档与其它文档冲突时，以代码中的 `flag` 定义、默认值与
  `internal/config` 为准，并修正文档。
