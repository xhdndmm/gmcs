<div align="center">


# gmcs

一个用 Go 语言编写的**高性能** Minecraft Java Edition 服务器实现（当前适配 1.21.11，协议 774）。

<p>
  <a href="https://github.com/xhdndmm/gmcs/stargazers"><img src="https://img.shields.io/github/stars/xhdndmm/gmcs" alt="GitHub Stars"></a>
  <a href="https://github.com/xhdndmm/gmcs/issues"><img src="https://img.shields.io/github/issues/xhdndmm/gmcs" alt="GitHub Issues"></a>
  <a href="https://github.com/xhdndmm/gmcs/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/xhdndmm/gmcs/release.yml?label=build&logo=github" alt="Build"></a>
  <a href="https://github.com/xhdndmm/gmcs/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xhdndmm/gmcs/ci.yml?label=check&logo=github" alt="Tests"></a>
  <a href="https://github.com/xhdndmm/gmcs"><img src="https://img.shields.io/badge/Github-repo-blue?logo=github" alt="Github Mirror">
  <a href="https://codeberg.org/xhdndmm/gmcs"><img src="https://img.shields.io/badge/Codeberg-mirror-blue?logo=codeberg" alt="Codeberg mirror">
  <br>
  <a href="../LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT License"></a>
  <a href="https://go.dev/dl/"><img src="https://img.shields.io/badge/Go-1.27%2B-blue" alt="Go 1.27+"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-lightgrey" alt="Platform">
  <a href="https://github.com/xhdndmm/gmcs/releases"><img src="https://img.shields.io/github/v/tag/xhdndmm/gmcs?label=release" alt="Latest Release"></a>
  <a href="https://github.com/xhdndmm/gmcs/releases"><img src="https://img.shields.io/github/downloads/xhdndmm/gmcs/total" alt="Downloads"></a>
</p>

</div>

> **状态与验证边界**：目标是在协议、世界生成和游戏行为上尽量兼容原版；
> 世界生成仍有已知差异（见 [VANILLA_DIFF.md](VANILLA_DIFF.md)），
> 不声称逐方块/逐实体完全一致。本文性能数据来自 loopback 压测，不是
> 真实客户端渲染或长时间公网 soak；正式部署前请用你的客户端、插件和
> 世界规模复测。

## 目录

- [性能对比（实测）](#性能对比实测)
- [快速开始](#快速开始)
- [配置（gmcs.json）](#配置gmcsjson)
- [内置命令](#内置命令)
- [功能概览](#功能概览)
- [测试](#测试)
- [文档索引](#文档索引)
- [许可证](#许可证)

## 性能对比（实测）

下面是 **gmcs 与官方 Minecraft 1.21.11 服务端** 在同一台机器、同一批
`cmd/gmcsload` loopback 客户端下的 40 秒对照。完整参数与可复现步骤见
[PERFORMANCE.md](PERFORMANCE.md)；这里只放结论，避免在 README 里
堆叠历史样本。

**测试条件**：Linux amd64，i7-12700F（20 逻辑核），32 GiB 内存；
全新世界，种子 `12345`，`view_distance=10`、`simulation-distance=10`、
`max-players=400`、离线模式、创造模式、和平难度、结构开启；官方服务端
使用 Java 21 与 `-Xms4G -Xmx4G`，gmcs 使用 high 内存模式、`max_mobs=0`。
客户端每 50 ms 移动一次、随机游走半径 256 格，所有客户端集中在出生点
附近，属于“同屏”压力场景。官方服务端额外设置 `max-tick-time=-1`，避免
看门狗在过载时直接退出，以便记录落后量。CPU 为进程区间采样，
**100% = 1 个逻辑核**；Tick 指标来自 gmcs 内置指标 / 官方 `/tick query`。
数据采集于 2026-12-12，gmcs 代码基线为提交 `0a1dddd`。这是服务端
loopback 压测，不是真实客户端渲染、真实公网或长时间 soak 验收。

### 100 名玩家

| 指标 | gmcs | 官方 1.21.11 | 说明 |
| --- | ---: | ---: | --- |
| 成功进入世界 | **100 / 100** | 100 / 100 | 客户端 0 错误 |
| 加入世界 p95 | **2 ms** | 2,525 ms | gmcs 不做登录期同步区块生成 |
| Tick P50 | **2.08 ms** | 22.6 ms | 官方为最后可用 `/tick` 样本 |
| Tick P95 | **6.71 ms** | 27.1 ms | 同上 |
| Tick P99 | **9.94 ms** | 31.8 ms | 同上 |
| CPU 平均 / 峰值 | **324% / 785%** | 533% / 1,291% | 区间采样 |
| 峰值 RSS | **1.23 GiB** | 3.57 GiB | Java 进程使用 4 GiB 堆上限 |
| loopback 流量 | 3.63 GiB | 1.23 GiB | gmcs 位置同步包更大，见下方说明 |

### 300 名玩家（同屏压力）

| 指标 | gmcs | 官方 1.21.11 | 说明 |
| --- | ---: | ---: | --- |
| 成功进入世界 | **300 / 300** | 300 / 300 | 官方加入耗时明显更高 |
| 加入世界 p95 | **4 ms** | 2,355 ms | |
| Tick P50 | **4.09 ms** | 14.2 ms | 官方最后一次可响应样本（负载约 8.5 s） |
| Tick P95 | **17.60 ms** | 123.7 ms | 同上 |
| Tick P99 | **28.61 ms** | 253.2 ms | 同上；之后 `/tick query` 超时 |
| 单帧最大 Tick | **55.45 ms** | 未取得 | 官方日志记录落后 **40 tick（2.045 s）** |
| >50 ms Tick 次数 | **1 / 40 s** | 未取得 | |
| CPU 平均 / 峰值 | 492% / **862%** | 486% / 1,347% | 平均 CPU 接近，峰值与分布不同 |
| 峰值 RSS | **1.39 GiB** | 3.72 GiB | |
| loopback 流量 | 13.0 GiB | 1.22 GiB | 见下方说明 |

### 如何解读

- **100 人**：gmcs 的 tick 延迟、内存占用和加入世界耗时都明显更低；
  官方服务端仍能稳定运行，但在 loopback 同屏广播下 tick 已到约 20 ms。
- **300 人**：gmcs 仍保持 P99 约 29 ms、40 秒内仅 1 次超过 50 ms；
  官方服务端最后一次可响应的 `/tick` 样本 P99 为 253 ms（负载约 8.5 s），
  随后主线程忙到 RCON 查询超时，日志记录“Running 40 ticks behind”。
- 300 人时两者**平均 CPU 接近**（约 490%）；gmcs 的优势主要来自更平滑的
  tick 分布、更低的峰值 CPU 和约 1/2.7 的 RSS，而不是所有指标都更低。
- gmcs 的 loopback 流量更高：目前玩家移动使用完整的 Entity Position Sync，
  官方服务端会对小位移使用更紧凑的移动包。该差异是后续可优化项，不能把
  流量列解读为 gmcs 的网络效率更高。
- 官方服务端的最大 Tick、超时次数未提供与 gmcs 完全同口径的指标；表中
  用最后可用 `/tick` 样本和日志落后量代替，已明确标注“未取得”。

复现时请使用相同世界、视距、客户端移动参数与 JVM 堆参数；不要把本表与
历史版本的 benchmark 或真实公网服务器数据混用。

## 快速开始

### 从Github下载
你可以在[Releases](https://github.com/xhdndmm/gmcs/releases)页面下载编译好的版本，下载适用于你的系统及架构的版本后直接运行即可。

### 手动编译

```bash
scripts/build.sh            # 构建当前平台（产物在 dist/）
scripts/build.sh --all      # 交叉编译全部常用平台
go run ./cmd/gmcs           # 运行；首次启动生成 gmcs.json 与 world/
```

>构建产物为纯 Go 静态二进制（`CGO_ENABLED=0`、`-trimpath`、剥离符号）并默认启用
**PGO**（配置随仓库提交，`scripts/genpgo.sh` 可重新生成；`PGO=off` 可关闭）。
性能与产物体积数据见 [PERFORMANCE.md](PERFORMANCE.md)。

## 配置（gmcs.json）

首次运行自动生成；缺失字段回退默认值；命令行 `-listen` 可覆盖监听地址。

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `listen_address` | TCP 监听地址 | `:25565` |
| `motd` | 服务器列表消息 | `A gmcs 1.21.11 development server` |
| `version_name` | 列表中显示的版本名 | `gmcs-1.21.11` |
| `protocol_version` | 协议号（同时用于拒绝不兼容客户端） | `774` |
| `max_players` | 列表显示的最大玩家数 | `100` |
| `max_connections` | 最大并发连接数 | `256` |
| `view_distance` | 发送给客户端的视距（区块，2–32） | `10` |
| `world_dir` | 地图数据目录 | `world` |
| `memory_mode` | 内存模式：`auto`（按启动时空闲内存自动选择）、`low`（<500 MiB）、`high`（<4 GiB，提高生成并发） | `auto` |
| `memory_limit_mib` | 显式 Go 运行时软内存上限（MiB）；0 表示使用 `memory_mode` 选择的默认值；非 0 覆盖模式默认值 | `0` |
| `world_seed` | 地形生成种子（首次启动随机生成并固定） | 随机 |
| `world_border_size` | 世界边界边长（方块，正方形，以 0,0 为中心；0 不限制） | `0` |
| `game_mode` | 新玩家的游戏模式（survival/creative/adventure/spectator） | `survival` |
| `difficulty` | 世界难度（peaceful/easy/normal/hard；默认与原版 server.properties 一致为 easy）。与原版专用服一致：启动时该配置强制覆盖 `world/level.json` 中的旧难度，`/difficulty` 的修改只在本次运行内有效 | `easy` |
| `difficulty_locked` | 是否锁定难度（Change Difficulty 包的 locked 标志） | `false` |
| `spawn_monsters` | 是否在玩家附近生成敌对生物 | `true` |
| `max_mobs` | 同时存在的生物上限（0 表示不生成） | `8` |
| `autosave_seconds` | 自动保存间隔（秒，0 表示禁用） | `300` |
| `online_mode` | 启用正版验证（通过会话服务器确认账号） | `false` |
| `enforce_secure_profile` | 强制安全档案（正版模式下校验聊天消息签名，缺失或非法签名按原版断开连接；离线模式忽略） | `true` |
| `session_server_url` | 会话验证服务基地址（在线模式使用） | `https://sessionserver.mojang.com` |
| `starting_items` | 新玩家初始物品（命名空间 ID；`name` 或 `name*数量`，数量上限 64；可写数组或单个字符串） | `["minecraft:stone"]` |
| `ops` | 管理员玩家名列表（使用管理命令；项可写 `name`（等价 4 级）或 `name:level`（1–4）；可写数组或单个字符串） | `[]` |
| `permissions` | 细粒度命令权限节点（按玩家名，大小写不敏感；`"*"` 表示所有玩家；支持 `gmcs.command.*` 前缀通配与 `*` 全通配） | `{}` |
| `log_file` | 服务器日志文件（按大小轮转，空值只输出控制台） | `logs/gmcs.log` |
| `log_level` | 日志级别（debug/info/warn/error） | `info` |
| `log_max_size_mb` | 日志轮转大小（MiB；超过后当前文件重命名为 `<文件>.1`） | `16` |
| `audit_log_file` | 审计日志文件（JSONL：聊天/命令/加入退出/击杀等，空值禁用） | `logs/audit.jsonl` |
| `pprof_address` | pprof 诊断监听地址（如 `127.0.0.1:6060`，空值表示关闭；仅本地诊断，勿暴露公网） | `""` |

### 服务器控制台

服务器启动后从标准输入读取控制台命令，命令可带或不带前导 `/`：

| 命令 | 说明 |
| --- | --- |
| `help` / `?` | 显示控制台命令 |
| `list` | 列出在线玩家 |
| `seed` | 显示世界种子 |
| `say <消息>` | 向所有玩家广播服务器消息 |
| `save-all [flush]` | 保存世界、玩家、实体、地图与命令状态 |
| `stop` / `end` | 优雅停止服务器 |

标准输入关闭（EOF）时控制台读取线程退出，不影响服务器继续运行。
控制台命令不经过玩家权限检查；服务器控制台等价于最高权限来源。

启动时还会读取当前系统空闲内存：`auto` 模式在空闲内存 ≥ 2 GiB 时选择
`high`（Go 软上限 3584 MiB，预生成 worker 最多 4 个、基础地形/地物缓存扩大、预取队列加倍），
否则选择 `low`（Go 软上限 400 MiB，worker 最多 3 个）。Linux 使用
`/proc/meminfo` 的 `MemAvailable`，Windows 使用 `GlobalMemoryStatusEx`；
无法检测的平台保守回退到 `low`。显式 `memory_limit_mib` 或环境变量
`GOMEMLIMIT` 优先；`auto` 下显式上限低于 1024 MiB 时仍选 low，避免小堆
配合高生成并发。

## 内置命令

进入世界后可在聊天栏使用（已通过 Declare Commands 向客户端声明）：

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
| `/title <目标> title|subtitle|actionbar <JSON> / times ... / clear|reset` | 发送标题、副标题、动作栏、淡入淡出时间或清除标题（等级 2） |
| `/bossbar add|remove|list|get|set ...` | 创建/删除/查询/修改自定义 Boss 条；支持名称组件、颜色、样式、值、最大值、可见性与玩家列表（等级 2） |
| `/particle <粒子> [x y z [dx dy dz]] <speed> <count> [force|normal] [viewers]` | 发送无额外参数粒子；坐标支持 `~`/`^`，viewers 省略时发送给来源维度在线玩家（等级 2；block/dust/item 等带数据粒子暂不支持） |
| `/gamemode <模式> [玩家]` | 切换自己或指定玩家的游戏模式（survival/creative/adventure/spectator，等级 2） |
| `/setblock <x> <y> <z> <方块状态> [replace|keep|destroy]` | 设置单个方块；坐标支持 `~` 与 `^`，方块状态支持 `axis`、树叶、台阶/半砖、门/活板门/栅栏门、告示牌/梯子、栅栏/玻璃板/墙等完整放置属性；`destroy` 掉落旧方块，等级 2 |
| `/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态> [keep|replace [过滤方块]|destroy|hollow|outline]` | 填充区域（最大 32768 格）；坐标支持 `~` 与 `^`，支持 `replace` 过滤、`destroy` 掉落、`hollow` 外壳+内部空气与 `outline` 仅外壳，等级 2 |
| `/clone <x1> <y1> <z1> <x2> <y2> <z2> <destX> <destY> <destZ> [replace|masked|filtered <方块>]` | 复制区域（最大 32768 格），包含方块状态与方块实体数据；坐标支持 `~`/`^`，等级 2 |
| `/summon <实体> [x y z] [NBT]` | 生成已支持的生物或 `text_display`/`item_display`/`block_display`/`marker`/`interaction`/`mannequin`；坐标支持 `~`/`^`，支持引号/复合 NBT 的常用字段（等级 2） |
| `/effect give|clear <目标> <效果> [秒|infinite] [等级] [隐藏粒子]` | 给予或清除玩家状态效果；`infinite` 使用 -1 时长，隐藏粒子设置 visible flag；目标支持玩家名与 `@p/@a/@r/@s`（等级 2） |
| `/enchant [<目标>] <附魔> [等级]` | 给主手物品附加附魔；目标支持玩家名与选择器（等级 2） |
| `/tp <目标> [<目的地>|<x> <y> <z> [<yaw> <pitch>]]` | 传送自己/指定玩家到坐标或玩家；目标支持选择器，坐标支持 `~`/`^`，等级 2 |
| `/give <目标> <物品> [数量]` | 与原版一致的目标/物品顺序（兼容旧顺序 `/give <物品> [数量] [目标]`）；成功时返回 `Gave N [物品] to 目标`。物品带/不带 `minecraft:` 前缀均可，放不下时掉落，支持 `potion[potion_contents={potion:"minecraft:regeneration"}]`，目标支持选择器，等级 2 |
| `/time set <day\|noon\|night\|midnight\|tick>` / `/time add <tick>` / `/time query` | 查询/修改世界时间（等级 2） |
| `/weather <clear\|rain\|thunder> [秒]` | 设置天气（省略秒数时按原版区间随机，等级 2） |
| `/gamerule [规则] [值]` | 查看/设置已实现的游戏规则（等级 2） |
| `/xp add|set|query [数量] [目标]` | 增加/设置/查询经验值，目标支持玩家名与选择器（等级 2） |
| `/experience add|set|query [数量] [玩家]` | `/xp` 的原版别名（等级 2） |
| `/clear [目标] [物品\|*] [最大数量]` | 清空物品栏或指定物品；目标支持玩家名与选择器（等级 2） |
| `/kick <目标> [原因]` | 踢出在线玩家，目标支持玩家名与选择器；原因写入断开提示（等级 3） |
| `/kill [目标]` | 击杀玩家或 `@e` 匹配的生物/掉落物；玩家走正常死亡流程（等级 3） |
| `/damage <目标> <伤害> [伤害类型] [at <x y z>|by <实体>]` | 对玩家/生物造成伤害；默认 `minecraft:generic`，支持位置与来源实体（等级 2） |
| `/ride <目标> mount <载具>` / `/ride <目标> dismount` | 强制玩家骑乘可骑乘生物/载具或下坐骑；不要求鞍和距离（等级 2） |
| `/tick freeze|unfreeze|step [次数]|rate <1-10000>|query` | 冻结/恢复/单步/调整 Tick 速率并查询状态（等级 3） |
| `/random value <最小值> <最大值>` / `/random roll <最大值>` | 使用服务器确定性随机源生成随机数（等级 2） |
| `/forceload add|remove|query` | 强制加载/释放/查询区块；状态保存到 `forceload.json`，最多 256 区块（等级 2） |
| `/execute as\|at\|positioned\|rotated ... run <命令>` | 改变命令执行者/位置/朝向/维度后执行；`as` 支持玩家，`at` 支持玩家/生物/掉落物/箭矢/经验球/载具/TNT（等级 2） |
| `/data get\|merge\|modify\|remove entity\|block ...` | 读取或修改实体/方块实体数据；支持常用实体字段、显示实体变换/文本/物品/方块状态，以及容器 `Items`/`LootTable` 的简化 NBT 路径（等级 2） |
| `/locate biome <群系>` | 在附近有限范围内查找群系（等级 2） |
| `/tag <目标> add\|remove\|list [标签]` | 管理实体标签；标签可用于 `@e[tag=...]`（等级 2） |
| `/scoreboard objectives add\|remove\|modify\|list\|setdisplay ...` / `/scoreboard players set\|add\|remove\|operation\|get\|reset\|list ...` | 记分板管理（`command_state.json` 持久化，等级 2）；`modify` 支持 displayname/rendertype，显示槽含 `sidebar.team.<color>`；`health/food/air/armor/xp/level` 自动计分，死亡/击杀计数；`operation` 支持 `= += -= *= /= %= < > ><` |
| `/team add\|remove\|empty\|join\|leave\|list\|modify ...` | 队伍管理（`command_state.json` 持久化，等级 2）；支持颜色、前后缀、友伤、隐身可见性、名牌可见性与碰撞规则，Set Player Team 0x6B 下发 |
| `/op <玩家> [等级]` / `/deop <玩家>` | 授予/移除管理员权限；等级 1–4，名单保存到世界目录 `ops.json`（等级 3） |
| `/ban <玩家> [原因]` / `/pardon <玩家>` / `/banlist` | 封禁/解封玩家；名单保存到世界目录 `banned-players.json`，登录阶段拒绝封禁玩家（等级 3） |
| `/ban-ip <IP|玩家> [原因]` / `/pardon-ip <IP>` | 按远端 IP 封禁/解封玩家；保存到 `banned-ips.json`（等级 3） |
| `/whitelist on|off|add|remove|list|reload` | 管理世界目录下的 `whitelist.json`；开启后只允许名单内玩家登录（等级 3） |
| `/dimension <overworld\|the_nether\|the_end>` | 传送到目标维度出生点（等级 3） |
| `/save-all` | 立即保存世界、玩家、实体、地图、level/命令状态（等级 3） |
| `/stop` | 请求优雅关闭服务器；保存世界后退出（等级 4） |
| `/save-off` / `/save-on` | 关闭/开启自动保存；显式 `/save-all` 与关闭流程仍会保存（等级 4） |

>命令补全（Tab）覆盖命令名、`/gamemode`/`/time`/`/weather`/`/dimension` 参数与玩家目标（在线玩家名及 `@p`/`@a`/`@r`/`@s`；`@e` 用于 `/execute at`、`/kill`、`/tp` 的实体目标（玩家/生物/掉落物/箭矢/经验球/载具/TNT/显示实体）），聊天输入时还会补全在线玩家名；目标选择器支持 `name`、`tag`、`team`、`scores={objective=范围}`、顶层 `nbt={字段:值}` 与 `x/y/z`、`dx/dy/dz` 空间过滤，`name`/`tag`/`team` 支持 `!` 取反；
> 管理名单说明：`whitelist.json`、`banned-players.json`、`ops.json` 是 gmcs 自有 JSON 格式（按玩家名，不含 UUID），不等同于原版同名文件，不能直接互换；`ops.json` 存在时覆盖 `gmcs.json` 的 `ops`。

`ops` 名单项支持 `name`（等价 4 级）或 `name:level`（1–4 级），命令树按玩家等级过滤并在执行时再次校验
（`/say`、`/gamemode`、`/setblock`、`/fill`、`/clone`、`/title`、`/bossbar`、`/particle`、`/stopsound`、`/summon`、`/effect`、`/enchant`、`/seed`、`/tp`、`/give`、`/time`、`/weather`、`/xp`、`/clear`、`/damage`、`/ride`、`/random`、`/forceload`、`/execute`、`/data`、`/locate`、`/tag`、`/scoreboard`、`/team` 需 2 级，
`/kick`、`/kill`、`/dimension`、`/tick`、`/save-all`、`/whitelist`、`/ban`、`/pardon`、`/banlist`、`/ban-ip`、`/pardon-ip`、`/op`、`/deop` 需 3 级；`/stop`、`/save-off`、`/save-on` 需 4 级；`/help`、`/list`、`/spawn` 所有玩家可用）。
也可以不改 `ops`，而在 `permissions` 中按玩家授予权限节点（如
`"permissions": {"Alice": "gmcs.command.gamemode", "*": "gmcs.command.spawn"}`）：
拥有节点即可使用对应命令，节点形式为 `gmcs.command.<命令名>`。


## 功能概览

<details>
<summary>点击展开查看已实现能力</summary>

### 世界与地形

- **原版算法主世界**（`world_seed`）：主世界使用 `internal/world/vanilla` 的
  Noise Router、密度函数、含水层、表面规则、cave/canyon 雕刻器、全部群系地物
  与基础 jigsaw 结构；深层为深板岩、矿脉（铜/铁），海平面直接从噪声设置读取为 Y=63（最高水方块 Y=62），群系按原版多噪声群系源
  采样并随区块下发。同种子同坐标结果恒定。2026-12-07 对官方 1.21.11
  参考复跑：主世界密度探针、下界基础地形、末地基础地形与末地 8×8
  完整地物+结构均为 0；主世界含水层、下界完整地物/结构和森林/村庄仍有
  已知残差。现代树干/树冠放置器已按原版移植，树木/geode/dripstone 等
  仍有已记录的逐方块残差；矿洞/要塞已有专用运行时但尚未逐方块验证；
  旧版 gmcs 自研生成器已移除，旧存档不会自动转换。
  2026-12-10 修复：`structuresEnabled` 此前默认关闭，生产服务器实际不放置
  结构；现默认开启（新生成区块会放置村庄等结构与 Beardifier），已有区块
  不会回溯生成。结构展开有额外生成开销（单次观测约 +40%，非 benchmark，
  见 PERFORMANCE §3.76）。
- **出生点与恢复**：出生点在世界边界内搜索陆地（候选列要求玩家碰撞盒
  不与任何碰撞形状相交且脚下确有支撑面，栅栏/墙/箱子顶面之类的列会被跳过；
  恢复存档时若位置被方块占据，会先向上推、再就近寻找可站立空位）。
- **树叶衰减**：玩家放置的树叶为 `persistent=true`，永不衰减；自然树叶在原木
  或树叶被移除（含爆炸摧毁）时对周围 15³ 做一次“6 格内是否仍有原木”的判定，
  没有则按方块战利品表掉落（树苗/木棍等）并立即消失（原版用 `distance` 属性
  逐格扩散，最多约 14 tick，gmcs 表现为砍完即刻消失）。
- **矿石与部分植被**：已接入原版 generation step 6 的 ore/scattered_ore 地物
  （含煤矿、铜矿、铁矿、金矿、红石、钻石、青金石、绿宝石及深板岩变体），
  以及树木（straight/fancy/forking/dark oak/giant/mega jungle/cherry 等
  树干与树冠放置器已移植；pale garden 已接入 pale moss 悬挂地毯与
  creaking heart 装饰器）、花草/random patch、海草、岩浆湖、
  植被 patch、方块堆、圆盘（沙/黏土/沙砾）、竹子、海带、多面生长、geode、
  下界/末地地物、化石模板与倒木。
  使用当前维度的原版 FeatureSorter 顺序和 3×3 区块 section 群系集合；placed_feature 的
  count/in_square/height_range/heightmap/block_predicate_filter/biome/
  rarity_filter 顺序；跨区块边界的矿脉、树干和树冠部分会按当前区块裁切。
  204 个群系引用的 placed_feature 均已接入运行时；树木/geode/iceberg/
  dripstone/sculk/root system 等仍存在近似或残差，详见 docs/TODO.md。
- **多维度**：主世界/下界/末地三套独立世界，按需生成与持久化（主世界使用
  `world/`，下界/末地为 `world/the_nether/`、`world/the_end/` 子目录）：
  下界/末地均已接入原版噪声、表面规则、雕刻器与地物；末地结构/末影龙/
  折跃门仍不完整。玩家所在维度随
  `players.json` 持久化，重连恢复；跨维度切换用 `/dimension` 或下界/末地传送门。
- **传送门**：下界传送门（黑曜石框 2×3–21×21，打火石点燃；进入按 **1:8** 坐标缩放传送，
  到达侧无门时自动建造出口，带冷却与音效，回程双向）与末地传送门（12 个末地传送门
  框架 + 末影之眼激活后进入末地，第一次进入生成出口平台；从末地返回主世界出生点）；
  破坏框架会清除附近的传送门方块。
- **区块流式加载**：进入世界按由近到远发送视距内的区块；发送前用**后台预生成**
  （低内存 3 / 高性能 4 个 worker，按 GOMAXPROCS 收窄 + 请求去重 + 高优先级队列）
  并行准备区块，预取范围比发送范围多一圈（视距+1），跨区块移动时下一批区块
  已在后台就绪；跨区块移动时增量发送、超出 视距+2 卸载；每 5 秒把距所有玩家
  超过 视距+4 的区块移出内存（未保存先落盘），**连续超出 15 秒宽限后才真正
  卸载**（玩家在卸载边界来回移动不会反复加载/卸载/写盘）；无玩家的已打开维度
  空闲 30 秒后释放全部区块（脏区块先落盘）；**所有玩家退出后立即**取消排队中的
  后台预取、释放全部区块、区块帧缓存与区域文件句柄（未保存先落盘），并暂停
  实体与方块实体模拟。这是空闲卸载策略的取舍：原版在 spawn chunk 仍加载时
  会继续 ticking，gmcs 选择在最后一名玩家退出后暂停（见
  `REVIEW_2026-12-07.md` 的“未完成/风险/未验证”）。之后服务器按
  空闲时长逐级释放运行时缓存（30 秒）、持久化并清空实体表（2 分钟）、关闭
  非主世界维度（5 分钟），最终关闭包括主世界在内的全部维度（15 分钟，玩家再次
  加入时按需重建）；跑图与长时间空置都不会让内存持续增长。区块突发以
  Chunk Batch Start/Finished 标记，并按客户端 `Chunk Batch Received` 回报速率
  限制每 50 ms 窗口的发送量；慢客户端只会让队列积压或断开，不会阻塞 tick。
- **heightmap**：区块数据携带 WORLD_SURFACE/MOTION_BLOCKING 高度图（方块修改
  即时生效），供客户端渲染与光照使用。
- **世界边界**（`world_border_size`）：正方形、以 (0,0) 为中心；下发官方边界包，
  越界位置被拉回，生物不会生成或移动出边界。
- 更换 `world_seed` 不会重建已有区块，交界处可能出现地形突变；需要全新地形时
  换用新的 `world_dir`。

### 生物与战斗

#### 战斗与状态效果

- **难度与状态效果**：`difficulty` 配置（peaceful/easy/normal/hard）通过
  Change Difficulty 包同步；和平难度清除敌对生物且不因疲劳降低饥饿值，
  饥饿伤害与火焰蔓延公式按难度分支。已实现药水/金苹果/牛奶来源的状态效果，
  包含速度/缓慢移动乘数、跳跃提升上限、飘浮豁免与缓降摔落免疫
  （再生、中毒、凋零、瞬间治疗/伤害、饱和、抗性、火焰抗性、水下呼吸、
  急迫/挖掘疲劳），效果随 players.json 保存；吸收效果会先消耗黄心生命，
  剩余吸收值也随玩家数据保存；`/gamerule` 支持 12 条规则。
  创造模式物品栏中的 `potion_contents` 与 `/give` 的药水组件会保留；
  金苹果在饥饿值已满时仍可食用并施加吸收/再生；生命提升每级 +4 最大生命，
  到期/移除/牛奶时夹回上限。喷溅药水（4 格、距离衰减）与滞留药水（3 格、
  30 秒服务端效果云）已实现；滞留药水暂未发送客户端云粒子。
  主手/副手持有不死图腾时，致命伤害会消耗图腾、保留 1 点生命并施加 5 点吸收、
  再生 II 与抗火；图腾使用事件/音效已同步。

#### 生物生成与 AI

- **基础敌对生物**：**僵尸**（追踪 32 格、近战 2 点）、**骷髅**（保持 3–16 格距离射箭，
  箭矢 2 点伤害）、**苦力怕**（靠近 3 格点燃 1.5 秒引信后爆炸：半径 3 格摧毁方块，
  6 格内线性衰减最多 24 点伤害与击退）、**蜘蛛**（速度更快、近战 2 点）、
  **末影人**（40 点生命，被注视或受击后仇恨并随机瞬移，末地生成，掉落末影珍珠）。
- **扩展生物与行为**：尸壳、流浪者、洞穴蜘蛛、蠹虫、末影螨、溺尸、僵尸村民、
  凋灵骷髅、岩浆怪、僵尸疣猪兽、猪灵、猪灵蛮兵、疣猪兽、烈焰人、恶魂、沼骸、
  女巫、掠夺者、卫道士、监守者、旋风人、唤魔者、劫掠兽、凋灵、远古守卫者、
  幻翼、恼鬼；尸壳命中施加饥饿（时长按难度缩放），洞穴蜘蛛普通/困难难度中毒
  7/15 秒，凋灵骷髅命中施加 10 秒凋零，疣猪兽命中击退玩家，猪灵受击前保持中立
  且不攻击穿戴金甲的玩家，僵尸猪灵受击后 8 格内同类一起激怒，猪灵可用金锭以物易物，
  溺尸可投掷三叉戟，蠹虫可钻入 infested 方块并在方块被破坏时生成。
- **特殊 AI**：监守者声波造成 10 点伤害并施加黑暗，旋风人发射带击退的风弹，
  唤魔者施放 5 颗 20 tick 预警的 `evoker_fangs` 实体（对周围玩家/生物
  造成 6 点伤害）并召唤 2 只恼鬼，劫掠兽高生命并击退，远古守卫者光束施加
  挖掘疲劳；
  幻翼与恼鬼进行三维飞行近战；特殊 AI 的完整差距见 TODO。
- **中立与友好生物**：猪灵/疣猪兽自然生成幼年变体，幼年个体会跟随 8 格内的
  同类成年个体；铁傀儡、雪傀儡、蜜蜂、狐狸、山羊、羊驼、海豚、熊猫、北极熊与狼
  （中立/击退/雪球/唾液/水生/群体激怒等）已接入基础行为。
- **生成与成长**：可成长生物自然生成时有 5% 概率为**幼年个体**（元数据索引 16，
  20 分钟后成年；幼年动物不掉落战利品）；可用对应食物喂食幼年个体加速成长、
  喂食成年个体进入求偶并繁殖（600 tick 求偶、6000 tick 冷却、幼年后代 + 1–7 经验）；
  成年牛可用桶挤奶、成年鸡会定期下蛋；下界生成**凋灵骷髅**与**岩浆怪**（均火焰免疫），
  末地自然敌对生成只有**末影人**。
- **被动与海洋生物**：被动生物五种：**牛/猪/羊/鸡/兔**（白天地表草地方生成），
  受击后 5 秒内逃跑（原版 PanicGoal，速度 ×1.25）；鸡掉落羽毛/鸡肉，
  兔掉落兔皮/兔肉/兔脚；**海洋生物五种**：鳕鱼/鲑鱼/热带鱼/鱿鱼/海豚，
  只在海洋/河流的水下生成（白天夜晚都可，使用独立配额，不会占满陆地刷怪上限），
  并在水体内三维游动。僵尸/骷髅 20 点生命，蜘蛛 16 点。
- **刷怪与燃烧**：敌对生物在**夜晚**（世界时间 13000–23000）或下界/末地生成，
  玩家周围 24–36 格按权重生成，直至 `max_mobs`；距所有玩家超过 64 格清理
  （服务器无玩家时不清理）；**僵尸/骷髅在白天阳光下会持续着火**
  （原版 `Mob.isSunBurnTick` + `igniteForSeconds(8)`；使用光照引擎 `canSeeSky`
  （天空光 15）判定，雨中/水中不点燃，石头/树叶等降低天空光时不点燃，
  玻璃等天空光可穿透的方块下仍会点燃）；创造/旁观不参与索敌。
- **近战与寻路**：近战生物进入 1.9 格且视线无遮挡时先抬手 0.5 秒再造成伤害；
  无目标时游荡；**A* 寻路**（地表 4 邻接网格：绕开墙壁/地形障碍、上跳 1 格、
  下落最多 3 格，每 10 tick 重算；被完全堵住时随机侧移）；爆炸会摧毁半径内的方块
  （基岩/黑曜石等高抗性方块除外，方块按 1/power 概率掉落），并对范围内生物按距离结算伤害
  （可致死并走正常掉落）、击飞范围内的掉落物。

#### 时间、天气与光照

- **昼夜循环**：24000 tick（20 分钟）一天，进入世界与每 20 tick 同步世界时间；
  `/time set|add|query` 可查询与修改。世界时间与天气随 `world/level.json` 持久化
  （重启后继续原来的时间与天气，不会重置为白天）。光照引擎计算天空光/方块光
  （nibble 数组随区块负载 v14 持久化，重载不再重算；方块修改后增量 Light Update），
  自然刷怪按各维度 `dimension_type` 的 `monster_spawn_light_level` /
  `monster_spawn_block_light_limit` 与局部亮度组合判定（火把/发光方块会阻止
  敌对生物生成；雷暴使用 skyDarken=10）。
- **天气**：主世界按原版 `advanceWeatherCycle` 周期推进下雨与雷暴
  （下雨 3600–15600 tick、放晴 12000–180000 tick，雷暴同理），强度以 0.01
  步进平滑并广播 Game Event 1/2/7/8；`/weather clear|rain|thunder [秒]` 可手动
  指定。降雨只影响主世界：浇灭火焰、阻止火焰蔓延、清除玩家与生物身上的火、
  滋润耕地（`isRainingAt` = 下雨 + 看得到天空 + 上方无阻挡方块）。
  **雷暴会落雷**：按原版 `ServerLevel.tickChunk` 的概率（每区块每 tick 1/100000，
  gmcs 用“视距内区块数 / 100000”的等效单次掷骰）在玩家附近地表生成 Lightning
  Bolt 实体（客户端渲染闪电与雷声），雷击点会点火、3×6×3 范围内的生物与玩家
  受到 5 点闪电伤害并被点燃 8 秒（死亡消息 “was struck by lightning”）；
  只有下雨且雷击点可见天空时才落雷。雷电实体存活 2 tick 后移除。
  群系降水类型、降雨时炼药锅逐级接水、降雪填充细雪锅均已实现。雪层在
  方块光 > 11 时融化；生物在细雪中累计冻结（140 tick 后每 40 tick 1 点伤害，
  冻结免疫标签与皮革护甲生效）。

#### 数值、掉落与经验

- 数值：玩家 20 点生命；玩家攻击 4 点，下落中攻击为跳跃暴击（×1.5）；受击无敌帧
  0.5 秒与击退；掉落物：僵尸 0–2 腐肉与稀有铁锭/胡萝卜/土豆、骷髅骨头与箭、
  苦力怕火药、蜘蛛线/蜘蛛眼、末影人末影珍珠、牛皮革/牛肉、猪猪排、羊白色羊毛/羊肉；
  击杀获得的经验以经验球形式掉落（僵尸 5 点，按原版拆分表拆成 3+1+1 三个球）。
- **饥饿系统**（按 1.21.11 `FoodData.tick`）：疾跑/跳跃/攻击/受伤积累疲劳度，
  疲劳度 >4 时每 tick 最多消耗 1 点饱食度或饥饿值；饥饿值满且饱食度 >0 时每 0.5 秒
  快速恢复 `min(饱食度,6)/6` 点生命，否则饥饿值 ≥18 时每 4 秒恢复 1 点；
  饥饿值归零后每 4 秒按难度判定是否受 1 点饥饿伤害（Hard 可致死，该伤害无视护甲/抗性）；
  长按右键 1.6 秒完成进食（切换槽位/松开使用键中断），恢复饥饿与饱食度
  （数值来自官方物品数据，共 44 种食物）。
- **经验与经验球**：击杀生物掉落经验球（原版拆分表 2477/1237/…/3/1；同值经验球
  合并计数）；经验球有重力、水中上浮、岩浆弹跳与 8 格内追踪玩家（加速度方向
  归一化 × (1−√距离/8)² × 0.1），玩家靠近后自动拾取（拾取动画 + 经验条同步）；
  玩家死亡掉落 min(等级×7, 100) 点经验球；经验与未拾取的经验球
  （Value/Count/Age/速度）随玩家数据或维度目录的 `entities.json` 持久化，死亡清空（同原版）。
- 反馈完整：挥手/受伤闪红/死亡动画、Damage Event、音效、生命/饥饿/经验同步、头部朝向广播；
  玩家死亡时下发 **Player Combat Kill**（0x42）以显示客户端死亡界面（同时把死亡消息
  广播到聊天栏，与原版一致）。
- 生物持久化到各维度世界目录的 `entities.json`（主世界 `<世界目录>/entities.json`，
  下界/末地为 `the_nether/`、`the_end/` 子目录；位置/生命/朝向、掉落物与飞行中的
  箭矢（含速度/伤害）），重启后恢复。

#### 远程武器、护甲与附魔

- **远程武器与盾牌**：弓（主手/副手）蓄力 1 秒满蓄力，释放时按蓄力发射箭矢
  （箭速 3 格/tick、伤害 ceil(箭速×(2+0.5×力量))），消耗箭与 1 点耐久；
  力量/冲击/火矢/无限/不灭附魔生效，创造模式与无限附魔不消耗箭；
  药箭保留药水内容，命中玩家时施加对应效果；箭矢命中生物或其他玩家
  （跳过射手本人）并结算伤害、击退与点燃；弩需蓄力 1.25 秒，支持快速装填与多重射击（3 支扇形箭），穿透附魔按等级增加可命中实体数；
  玩家可投掷末影珍珠，命中后传送到落点并受到 5 点摔落伤害，5% 概率生成
  末影螨；可投掷雪球与鸡蛋（消耗 1 个、沿视线飞行），雪球只对烈焰人造成
  3 点伤害，鸡蛋有 1/8 概率生成 1 只幼年鸡（1/32 概率一次 4 只）；
  盾牌按住右键格挡正面、不穿透 `bypasses_shield` 的伤害，按 1+floor(伤害)
  损耗耐久（不灭可免除），盾牌损坏自动解除格挡。
- **护甲与附魔数值效果**：护甲值与韧性来自官方物品数据，近战/弹射/爆炸/火焰/摔落
  伤害按原版 `CombatRules` 结算（护甲吸收 + EPF 上限 20）；护甲每次受非穿甲伤害
  损耗 max(1, 伤害/4) 耐久；保护/火焰保护/爆炸保护/弹射保护/摔落保护、锋利/
  亡灵杀手/节肢杀手、击退、火焰附加、抢夺、效率、水下速掘、精准采集、时运、
  不灭、经验修补、绑定/消失诅咒均已生效（数值展开自 1.21.11 附魔数据）。

#### 生物与战斗限制

- 生物寻路为地表模型（不考虑头顶净空与水中游泳；末影人瞬移为随机尝试）、
  爆炸按 1/power 概率掉落被炸毁方块；方块光照 `lightEmission`/`lightBlock`
  已按官方 1.21.11 状态表生成并逐状态对拍；完整列表见 [TODO.md](TODO.md)。

### 方块交互与玩家物理

#### 方块交互与容器

- 生存/创造可破坏与放置方块：修改广播附近玩家并随区块保存；生存挖掘完成后生效、
  放置消耗物品；创造即时且不消耗；支持创造物品栏取放；冒险/旁观不可交互；无挖掘时间。
- **容器交互**：右键箱子/陷阱箱/木桶（27 槽）、发射器/投掷器（9 槽）、漏斗（5 槽）、
  酿造台（5 槽）与潜影盒（含 16 色）打开窗口；支持取放（左/右）、Shift 快速移动、数字键交换、
  创造复制、Q 丢弃、拖拽分发与双击收集；内容随区块持久化，破坏时内容掉落；潜行右键改为放置方块。
  窗口在方块被破坏/替换或玩家离开交互距离时自动关闭（原版 `stillValid` 每 tick 校验，
  含工作台/切石机/锻造台/铁砧/砂轮机/附魔台/讲台/织布机/制图台；gmcs 在每个入站数据包
  处理前校验，玩家走出交互距离后的下一个包即触发关闭）。
- **讲台 / 织布机 / 制图台**（对照 1.21.11 反编译的三个菜单逐条移植）：
  讲台右键放入成书（`lectern_books` 标签）后打开，支持翻页/跳页/创造模式取书，
  页码与书随区块持久化，破坏时掉出书，比较器按原版页码比例输出；
  织布机以旗帜+染料+图案物品（图案物品可选，缺省时列出 `no_item_required` 图案）
  选择图案并实时显示结果，6 层上限，取走各消耗 1 个；
  制图台支持地图复制（+空地图）、缩放（+纸，写 `map_post_processing`）与
  锁定（+玻璃板）；三者的输入槽关闭时归还背包、Shift 移动与放入校验按原版。
  限制：gmcs 尚无服务端地图数据（地图颜色/标记/真实锁定状态），制图台只做
  组件层面的操作。
- **漏斗传输**（对照 1.21.11 反编译的 `HopperBlockEntity`）：每游戏刻检查一次，
  把最左侧物品沿朝向推 1 个到前方容器（一次搬运后冷却 8 tick，向漏斗推送时为
  目标设置 7 tick 冷却错峰）；传送冷却随方块实体持久化（原版 `TransferCooldown`，
  重启后从剩余冷却继续）；上方是容器时从其抽取 1 个（按目标面规则：
  熔炉上方只能进原料槽、侧面只能进燃料槽、产物槽只出不进；酿造台上方只能进材料槽、
  侧面可进瓶子/燃料、下方可抽瓶子与玻璃瓶），否则收集
  吸入盒（方块本格 + 上方一格，下沿 11/16）内的掉落物（整个堆叠，每 tick 最多一个）；
  被红石供电时锁定（`enabled=false`，不推不吸但仍可被其他漏斗输入或抽取）；
  放置朝向按点击面反方向（竖直退化为向下）；内容随区块持久化，破坏时内容掉落。
- 破坏掉落：生存模式按方块掉落表生成掉落物（石头→圆石、草方块→泥土、矿石→原矿/宝石、
  黏土→黏土球、雪块→雪球、西瓜→西瓜片等）；**精准采集**保留玻璃/冰/树叶/
  草方块/矿石/西瓜/黏土/雪块等方块本身，**时运**影响矿石（ore_drops）、
  红石/青金石/西瓜与砂砾的燧石概率，**剪刀**可采集树叶/草类/枯灌木/藤蔓；
  作物按成熟度掉落（小麦/甜菜根未成熟只掉种子，胡萝卜/马铃薯未成熟掉 1 个，
  成熟时按原版二项分布叠加时运；下界疣/甜浆果丛/火把花/可可豆/瓜类茎/
  瓶子草与海泡菜也已按官方表实现；双格植物破坏任一半只掉落一次并移除另一半）；
  墙式告示牌/旗帜/火把掉落站立变体；创造模式不掉落。
  爆炸按 1/power 概率掉落被毁方块；生物头颅已覆盖凋灵骷髅与充能苦力怕
  炸死的僵尸/骷髅/苦力怕/凋灵骷髅/猪灵，骷髅射死苦力怕时也会掉落随机唱片；
  末影龙/玩家头等非普通战利品仍未覆盖，见 [TODO.md](TODO.md)。
- 掉落物与拾取：生存/创意下 Q 丢 1 个、Ctrl+Q 丢整组（沿视线抛出）；掉落物运动对照原版
  `ItemEntity`（重力 0.04、落地反弹 ×-0.5、水平阻尼 0.98、落地摩擦取脚下方块的
  slipperiness（普通方块 0.6×0.98、冰更滑）、逐轴 AABB 碰撞）；水中水平 ×0.99、
  缓慢上浮（5.0E-4/tick）并受水流推动；同类堆叠周期合并（跨方块边界移动时每 2 tick、
  静止时每 40 tick 检查，0.5 格内、不隔墙），走近 1 格内自动拾取（含拾取动画与音效）；
  5 分钟消失、掉入虚空/岩浆/火/仙人掌移除；死亡掉落整个物品栏；随 `world/entities.json` 持久化。
- 堆叠上限按物品数据（官方 `minecraft:max_stack_size`，如雪球 16、工具 1），
  背包合并/容器点击/创造物品栏/掉落物都按实际上限处理。

#### 物品栏、合成与配方

- **玩家装备槽**（对照 1.21.11 的 `InventoryMenu`/`ArmorSlot` 与官方
  `minecraft:equippable` 组件数据）：盔甲 4 槽只接受对应部位的装备
  （头颅/南瓜等可装备物品也行，槽位上限 1），副手槽不限物品；
  Shift 点击可装备物品在对应装备槽为空时会直接穿上，否则退回主背包 ↔ 快捷栏；
  右键不同物品的槽位按原版整栈交换；**绑定诅咒**在生存/冒险模式阻止从装备槽取出
  （创造模式可取出），**消失诅咒**在死亡时销毁物品；盾牌可在主手或副手格挡
  （见「远程武器与盾牌」）。
- **合成**：玩家物品栏 2×2 与工作台（右键打开）3×3 合成；配方数据驱动
  （官方 recipe JSON：706 有序、320 无序、116 烹饪、32 个 transmute 染色配方；
  支持标签原料），并逐条移植 crafting_special_*：repairitem（同类可损坏物品
  合并耐久、附魔取较高等级）、tippedarrow、armordye（染料混合）、
  bannerduplicate、shielddecoration、bookcloning（代数 +1，≥2 不可复制）、
  mapcloning/mapextending、firework_star/firework_star_fade/firework_rocket；
  书与地图复制按原版整栈消耗目标物品，不会产生复制漏洞；结果槽实时计算，
  取走产物消耗原料，支持 Shift 快速合成；关闭窗口合成格归还背包。
  数据组件的通用原始负载保存在 `Stack.Components`，随容器/玩家/掉落物持久化。
- **切石机与锻造台**：右键打开对应窗口；切石机支持全部 254 条原版切石配方
  （放入原料按原版不自动选中，点击配方列表项后才计算产物，重复取走保持选择、
  输入物品变化清空选择，取走产物消耗 1 个原料；选中下标经 Set Container Property
  同步给客户端高亮）；
  锻造台支持 12 条升级配方 + 18 条纹饰配方（模板+基底+添加物→产物，取走消耗三个输入各 1）：
  纹饰产物为基底副本 + `minecraft:trim` 组件（保留耐久/附魔等组件），
  相同图案与材质重复应用无产物（与原版 `SmithingTrimRecipe.applyTrim` 一致）；
  输入槽按原版属性集校验（模板槽只接受锻造模板、基底槽只接受可锻造物品、
  添加物槽只接受升级材料/纹饰材质）。两者的输入槽为窗口临时状态，
  关闭窗口时归还背包（放不下则掉落）。
- **配方书**：进入世界时发送原版配方属性集（Update Recipes：7 个属性集 +
  254 条切石机配方；属性集是客户端锻造槽位放入校验与配方书筛选的前提）
  并下发全部显示条目（Recipe Book Add，默认全部解锁），同时发送
  `craftingRequirements`（有序配方按每个原料格展开，无序/烹饪/锻造按原料列表），
  客户端可据此计算“可否合成”高亮与过滤；
  在物品栏/工作台点击配方会向服务端发送 Place Recipe，按原版 1.21.2+ 语义
  把原料放入合成格：单击每格放 1 个（合成格原本已摆好该配方时每格再补 1 个），
  **Shift 点击把背包里可用的原料尽可能多地放进合成格**（不自动合成，产物需
  自行取走）；原料不足时清空合成格并发送 Place Ghost Recipe（客户端显示幽灵
  配方），合成格原有物品必须先能全部退回背包。切石机 UI 的配方列表由切石机
  配方声明驱动。
- **熔炉家族**：熔炉/高炉/烟熏炉（右键打开）：原料+燃料熔炼，双进度条
  （Set Container Property），高炉/烟熏炉双倍速，熔炼获得经验，
  燃料槽只接受燃料（空桶例外），湿海绵烘干时空桶→水桶，
  燃烧与烹饪进度随区块保存（断线/重启后继续）；燃烧时方块 `lit` 属性置为
  true 并广播方块更新（原版 `setLit`），熄火后复位，因此熔炉会正常发光。
- **酿造台**（对照 1.21.11 反编译的 `BrewingStandBlockEntity`/`PotionBrewing`）：
  3 个瓶子槽 + 材料槽 + 燃料槽（烈焰粉，1 个 = 20 次）；400 tick 一轮酿造，
  完成时对每个瓶子应用配方（水瓶→粗制→效果→延长/强化/腐化，火药→喷溅，
  龙息→滞留）、材料消耗 1 个并播放完成音效与粒子（World Event 1035）；
  全部 63 条药水配方与 2 条容器配方逐条对照字节码移植；药水通过
  `potion_contents` 组件携带（颜色/效果由客户端从药水种类推导）；
  瓶子槽只接受药水类/玻璃瓶且必须为空、材料槽只接受酿造材料、燃料槽只接受烈焰粉；
  方块状态 `has_bottle_*` 随瓶子变化更新；进度随区块保存（存储格式 v5）。
- **铁砧**（对照 1.21.11 反编译的 `AnvilMenu.createResult` 逐字节码移植）：
  右键打开修复窗口（标题「Repair」），输入槽 2 个 + 结果槽 + 等级成本属性
  （Set Container Property）；支持材料修复（每个材料修复 min(当前损坏, 耐久上限/4)、
  成本 +1/个）、同物品合并（剩余耐久 + 12% 上限奖励、成本 +2）、附魔合并与重命名
  （custom_name 组件、成本 +1；名称与默认悬停名相同时不设组件；空白输入清除已有名字）。
  附魔合并（对照字节码 434-726）：逐个处理添加物附魔（附魔书取 stored_enchantments、
  其余物品取 enchantments）：同名附魔取较高等级、等级相同时 +1 并钳制到最大等级；
  附魔必须可作用于输入物品（supported_items；创造模式或输入本身是附魔书时豁免），
  与结果已有附魔冲突时该附魔不生效且每个冲突成本 +1，全部附魔都因冲突未生效时
  结果无效；生效附魔按 anvil_cost × 目标等级计入成本（附魔书减半、至少 1；
  输入堆叠数大于 1 时成本直接为 40）。
  成本 = 两输入累积惩罚（repair_cost）之和 + 操作成本，达到 40 级且非创造模式时
  无法取走（纯重命名封顶 39 级）；取走时扣经验等级（创造模式豁免）、消耗材料、
  清空输入与结果并播放音效（World Event 1030）；非创造模式 12% 概率损坏铁砧
  （anvil → chipped_anvil → damaged_anvil → 拆除，事件 1029/1030，朝向保留）。
  物品组件（damage/custom_name/repair_cost、附魔 enchantments/附魔书
  stored_enchantments 与纹饰 trim）随槽位网络编码下发并随区块与
  玩家数据持久化（存储格式追加字段均向后兼容读取）；输入槽为窗口临时状态，
  关闭窗口归还背包（放不下则掉落）；窗口有效性校验（方块仍是铁砧 + 8 格距离
  近似；原版为交互距离属性 4.5 + 4.0）。
  物品耐久由挖掘（按工具 `damage_per_block`）与护甲受伤消耗，不灭附魔按原版
  概率免除；经验修补在拾取经验时以 2 点耐久/点经验修复。
- **附魔台**（对照 1.21.11 反编译的 `EnchantmentMenu`/`EnchantmentTableBlock`
  逐字节码移植）：右键打开附魔窗口（标题「Enchant」），输入槽（至多 1 个）+
  青金石槽 + 三个随机选项与附魔线索（10 个数据槽：成本 3、附魔线索 3、
  等级线索 3、附魔种子）；书架提升选项等级（32 个偏移：外圈 x/z、y∈{0,1}，
  书架 + 中点透明方块（#replaceable）才计数，上限 15）；随机序列与
  `java.util.Random`（LegacyRandomSource 的 48 位 LCG，含拒绝采样）逐位一致
  （用 JDK 参考值验证）；附魔选取复刻 `EnchantmentHelper`（等级修正 ±15%、
  加权随机、互斥过滤、等级减半循环、书特例）；候选筛选按 supported_items 且
  primary_items 命中判定（5 个附魔限定主物品池，如锋利/亡灵杀手仅剑/矛可用、
  荆棘仅胸甲；铁砧与书不受 primary_items 限制）；附魔注册表与物品池由
  `tools/genregistries` 从数据包生成（ID = 文件路径字典序，已与外部数据源
  交叉验证）；普通书附魔为附魔书；附魔以 `minecraft:enchantments` 组件
  （非附魔书物品用 ID 13、附魔书用 stored_enchantments 41，注册表引用为裸 ID，
  经官方服务端抓包验证）随槽位发送并随区块与玩家数据持久化（存储格式追加字段
  向后兼容读取）；点击选项扣 id+1 级（创造豁免）并重播玩家附魔种子；
  缺口音效（block.enchantment_table.use）；关闭窗口归还输入。
  附魔的数值效果已生效（见「生物与战斗」的护甲与附魔段落）：
  锋利/亡灵杀手/节肢杀手、击退/火焰附加/抢夺、效率/水下速掘、保护类、
  摔落保护、呼吸、不灭、经验修补、精准采集/时运、绑定/消失诅咒。
  三叉戟忠诚/引雷/穿刺/激流已接入；钓鱼基础路径已接入（鱼竿抛竿/收杆、
  浮标落水、咬钩窗口、鱼/垃圾/宝藏战利品、经验与耐久；钩实体/雨量修正/
  逐项原版权重仍待）；已知限制：附魔统计/进度仍未实现；
  弓附魔（力量/冲击/火矢/无限）与横扫之刃已生效。
- **近战数值（1.9+）**：空手基础攻击伤害 1，主手武器按
  `minecraft:attribute_modifiers` 的 `attack_damage` 叠加（钻石剑 7、下界合金斧 10，
  数据由 `tools/genregistries` 从官方 `reports/items.json` 生成）；
  攻击按 `attack_speed` 计算冷却蓄力，伤害乘以 `0.2 + h²×0.8`，附魔加成按 `h` 缩放，
  蓄力不足 90% 不能暴击；横扫的触发条件是剑 + 蓄力 > 90% + 着地 + 未疾跑 + 未暴击，
  未附魔剑也造成 1 点基础横扫伤害（`1 + 攻击力×level/(level+1)`），范围以主目标
  受击（击退前）位置为中心向外膨胀 1.0×0.25×1.0 格。
- **击退与受击反馈**：玩家受击会收到 Set Entity Motion 击退（箭矢按水平速度 +
  冲击附魔），其他玩家能看到受击变红动画/音效与死亡倒地（Entity Event 3），
  死亡 20 tick 后移除尸体实体；生物按 `knockback_resistance` 衰减击退
  （铁傀儡/监守者免疫、劫掠兽 0.75、疣猪兽/僵尸疣猪兽 0.6）并同步插箭数量
  （`DATA_ARROW_COUNT_ID`，每 20 tick 递减）。
- **砂轮机**（对照 1.21.11 反编译的 `GrindstoneMenu` 逐字节码移植）：右键打开
  修复/祛魔窗口（标题「Repair & Disenchant」），输入槽 2 个 + 结果槽（39 槽）；
  输入槽只接受可损坏物品或带附魔物品；同物品合并（剩余耐久相加 + 5% 上限奖励，
  耐久上限取两者较大值）；祛魔移除全部非诅咒附魔（附魔书清空后变为普通书，
  诅咒无法移除，`repair_cost` 重置为与剩余诅咒数对应）；不可损坏的堆叠物品
  要求组件完全一致（结果为 2 个）；双方附魔书不可合并（原版 maxStackSize < 2）；
  取走时按两输入附魔的最低成本之和发放经验球（`ceil(total/2) + 随机(0, ceil/2)`）、
  播放世界事件 1042（砂轮机使用音效）、清空两个输入；输入槽为窗口临时状态，
  关闭窗口归还背包；窗口有效性校验（方块仍是砂轮机 + 8 格距离近似）。
- **堆肥桶**（对照 1.21.11 反编译的 `ComposterBlock` 逐字节码移植）：
  115 种可堆肥物品与成功率（从字节码提取，见 `internal/registry/compost.go`）；
  右键填入：空桶必定成功、其余按概率掷骰，结果通过世界事件 1500 同步
  （客户端播放音效与粒子），非创造模式消耗 1 个；level 7 时使用不填入不消耗；
  level 7 → 8 为 20 tick 定时转换（就绪音效）；满桶时使用弹出 1 个骨粉掉落物、
  重置为 0 并播放清空音效；level 随方块状态随区块持久化；漏斗交互按原版
  容器面规则（输入容器只允许上方插入、产出容器只允许下方抽出骨粉、
  level 7 无槽位）。
  定时转换本身不写入区块（原版存入区块的 scheduled tick）；区块加载时会
  立即扫描 level 7 并重新登记，另有周期全量扫描兜底。

#### 农业与功能方块

- **农业**（对照 1.21.11 反编译的 `HoeItem`/`CropBlock`/`FarmBlock`/
  `BoneMealItem` 逐字节码移植）：锄头把草方块/土径/泥土耕成耕地（砂土 → 泥土、
  缠根泥土 → 泥土并掉落垂滴根须；要求点击面不是底面且目标上方是空气），
  消耗 1 点耐久并播放 `item.hoe.till`；作物物品按原版放置规则种在耕地
  （下界疣只能种在灵魂沙），非创造模式消耗 1 个；作物随机刻按原版
  `CropBlock.getGrowthSpeed`（3×3 耕地含水量 + 行列/对角减半）与
  `nextInt(25/speed+1) == 0` 生长，下界疣按 1/10 概率生长；耕地随机刻在附近
  有水时升到湿度 7、无水时逐级衰减、湿度 0 且上方无 `maintains_farmland`
  方块时退化为泥土；玩家落到耕地上会按 `FarmBlock.fallOn` 踩踏退化；骨粉按
  `BoneMealItem.applyBonemeal` 催熟 2–5 级（满龄不消耗）并广播世界事件 1505。
  蜂蜜瓶作为可饮用食物：恢复饥饿、清除中毒，并返还玻璃瓶。
  作物存活/生长使用光照引擎的 `getRawBrightness(pos, 0)`（方块光与天空光取
  最大值），因此火把照明的室内农田可种植、可生长，封闭无光或树荫遮挡下不
  生长；区块未加载/光照未就绪时保守返回 0。`CropBlock` 没有覆写
  `neighborChanged`，原版不会因上方被方块盖住而自动破坏，gmcs 保持一致。
  雨天会通过 `isRainingAt(pos.above())` 把耕地湿度提升到 7。
- **床**：主世界右键设置重生点并随 `players.json` 持久化；夜间入睡，所有主世界
  玩家入睡满 100 tick 后跳过夜晚；死亡重生优先使用床点，床被破坏时回退世界出生点。
  床的 `occupied` 状态与实体 Pose 元数据（sleeping/standing）会随入睡/离床同步；
  完整客户端躺床位置/朝向仍由本地床交互表现。
- **末影箱**：右键打开按玩家独立的 27 槽空间（所有末影箱共享同一份内容），
  随玩家数据（`players.json` 的 `ender_inventory`）持久化。

#### 玩家表现与物理

- **玩家皮肤层**：其他玩家可见的皮肤层（披风/外衣/袖子/裤腿/帽子）按客户端
  Client Information 设置显示（实体元数据索引 16）。
- **玩家装备同步**：其他玩家可见的手持物品与盔甲（Set Equipment，0x64）：
  玩家实体出现在视野时下发全部 6 个装备槽（主手/副手/靴子/护腿/胸甲/头盔），
  此后变更时广播给附近（64 格内）玩家；空槽也会下发（count=0）以避免观察者
  保留旧物品。编码格式对照官方服务端抓包（`64 <实体> 80 <主手> 05 <头盔>`，
  槽位字节高位表示“后面还有条目”）。自然生成的僵尸/骷髅会随机装备武器/盔甲，
  生物装备随 `entities.json` 持久化，死亡时掉落；护甲参与生物减伤。
- **方块碰撞形状**：全部方块状态的碰撞盒表（半砖/台阶/栅栏/墙/栅栏门/门/活板门/
  雪层/仙人掌/蛋糕/耕地/床/箱子/压力板等，常量取自原版实现），玩家移动、摔落与
  掉落物物理统一使用形状级 AABB 碰撞（相触可贴面滑动）。
- **方块放置形态**（对照 1.21.11 反编译的 `StairBlock`/`SlabBlock`/
  `RotatedPillarBlock`/`HorizontalDirectionalBlock`/`TrapDoorBlock`/
  `LadderBlock`/`WallOrFloorItem`/`FaceAttachedHorizontalDirectionalBlock`）：
  台阶按玩家朝向放置并区分上下半格；
  半砖按点击面与点击高度决定上下半格，点击同种单半砖直接叠成双半砖；
  原木/玄武岩/锁链等柱状方块按点击面设置轴向；箱子/熔炉/南瓜灯/木桶/潜影盒/
  织布机/切石机/蜂箱/营火/讲台等朝向方块按玩家朝向放置（木桶与潜影盒含上下
  朝向）；活板门按点击面决定半格并可右键开合；梯子只能贴在侧面；
  火把点击侧面时放置墙式变体；拉杆与按钮按点击面决定附着面（floor/wall/
  ceiling）与朝向（墙式朝向决定它给哪个方块供电）；门需要上下两格空间，放置时
  同时创建两半，右键开合会把另一半同步为相同的 open 值，破坏任一半会移除
  另一半且只掉落 1 个门（只有下半格掉落，与原版战利品表一致），铁门不能手动
  开合；栅栏门按玩家朝向放置并可右键开合；门/活板门/栅栏门都会响应邻居红石
  信号（通电打开、断电关闭，门的两半同步，`powered` 位随之设置）；
  门/活板门/栅栏门开合时广播开合音效（按材质分组：木质/铁质/铜质/竹/
  樱花木/下界木，栅栏门统一 `block.fence_gate.*`，音量 1、音高 0.9–1.0）。
  放置形态表由
  `tools/genregistries` 生成，保存放置/形状刷新/含水转换需要的属性组合
  （约 140 KiB 源码；只生成状态 ID 表，不为所有方块建 map）。台阶按
  `StairsBlock.getStairsShape` 在前方/后方邻居台阶变化时更新
  straight/inner/outer shape；在水中放置任何支持 `waterlogged` 的方块会保留
  `waterlogged=true`，破坏含水方块会恢复水源。栅栏门的 `in_wall`
  （沿朝向轴两侧有墙时为 true）与门的铰链（邻居坚固面/相邻下半格门 + 点击位置
  回退，对齐 `DoorBlock.getHinge`）均按原版在放置时计算；放置位置或上方一格有
  红石信号时，门/栅栏门直接以打开（通电）状态放置。
- 摔落伤害：下落超过 3 格落地受伤，每多 1 格 1 点（`ceil(下落−3)`）；改由**服务器端
  支撑面检测**（脚底碰撞形状顶面）判定落地（不依赖客户端标志），落水/游泳中断下落；
  落在干草堆（×0.2）/床（×0.5）/粘液块/蜂蜜块/细雪上免伤或减伤；传送/重生/回拉后重置。
- 移动校验：拒绝 NaN/越界 Y、单包超过 100 格与**逐 tick 速度超限**（允许距离 ≤10×√tick 数，
  与原版一致）的位移，并检测**穿墙**（终点嵌入方块碰撞形状时拒绝并拉回）；
  **潜行边缘保护**（潜行不会走出支撑面边缘，沿边缘滑动）与**悬空上升限制**
  （一次腾空累计上升 ≤1.3 格，覆盖原版跳跃弧顶约 1.2522 格；生存/冒险模式的简易飞行检测）；
  支持走上台阶/半砖（≤1 格高差）与水中自由上游（水中不受上升限制）。
  位置校验带 1 毫米容差（避免浮点误差导致“站在地上却被判穿墙”）；若玩家已经
  被方块夹住（活塞推入、关闭的门/活板门、恢复存档等），下一次移动会先把玩家
  推出到最近空位而不是永久回拉。**旁观者可以穿过所有方块**（原版 noPhysics）。
- **环境效果**：接触岩浆受到 4 点/0.5 秒伤害并着火 15 秒（每秒 1 点火焰伤害，入水熄灭）；
  头部浸水 15 秒后每秒 2 点溺水伤害；站在岩浆块上每 0.5 秒 1 点伤害；
  接触**仙人掌**每 0.5 秒 1 点伤害（原版 `CactusBlock.entityInside`）
  （着火/氧气状态随 Set Entity Data 同步）。

#### 性能与安全

- 多玩家共享区块/注册表压缩帧（同区域近 100% 缓存命中；
  同一区块的并发请求合并为一次编码）、区块卸载/预取/宽限策略
  （见上“区块流式加载”）、保存与卸载编码不阻塞世界锁、区域文件
  copy-on-write 增量写入 + sidecar 日志崩溃恢复与句柄缓存；
  `players.json`/`entities.json` 同样走临时文件 fsync + rename 的原子写，
  崩溃窗口不会留下空文件/截断文件（`TestSaveCrash*`、`TestSaveEntitiesWritesCompleteFile`）；
  会话级令牌桶限流（聊天/命令、移动、交互、容器点击、创造模式物品操作、
  Tab 补全）抵御包洪泛；区块/区域/NBT 解压与长度均有上限（防压缩炸弹与
  恶意地图）；`max_players` 满员时按原版踢出
  （`multiplayer.disconnect.server_full`，同 UUID 重连允许替换加入）。

### 红石

- 电源：拉杆（右键切换）/按钮（按下后自动弹起：石质 20 tick、木质 30 tick）/红石块/
  红石火把（点亮时）；红石线在同一网络内按“电源 15、每格 -1”衰减（多电源取最大值，
  BFS 重算）；红石灯相邻电源或 power>0 的红石线时点亮；放置/破坏方块与切换开关后
  都重算相连网络并仅广播变化的方块。
- **组件按原版语义实现**（对照 1.21.11 官方 mappings 反编译的组件类）：
  中继器（朝向单向、右键 1–4 档延迟、每档 2 tick、侧向二极管可锁定）；
  比较器（比较/减法模式、右键切换、读取容器填充度与“穿过导体方块”的容器）；
  侦测器（面向方块变化输出 2 tick 脉冲）；红石火把（支撑方块被供电时熄灭，
  60 tick 内切换 8 次后熔断 160 tick）；活塞/粘性活塞（结构解算器：最多推 12 格、
  粘性链与分支、DESTROY 方块被破坏、BLOCK/不可推动方块阻挡、PUSH_ONLY 不可拉取、
  活塞头与基座联动、准连接 QC、推动实体）。
- **方块强充能与连接指向**：推反应/非导体表由 `tools/genregistries` 从反编译数据生成；
  中继器/比较器/拉杆/火把的 direct signal 可把导体方块强充能（“中继器 → 方块 →
  上方红石线”可用）；红石线的连接方向按原版 `getConnectionState` 计算（含直线贯通
  规则与“向机构方块供电需指向”），供电与客户端渲染同源。
- **压力板**：全部 16 种原版压力板（12 种木质 + 石质/抛光黑石 + 金/铁加权）。
  检测盒为方块坐标 (1/16–15/16, 0–4/16, 1/16–15/16)，与原版一致；
  木质检测全部实体（含掉落物与经验球），石质/抛光黑石检测生物，加权（金 15/铁 150）
  检测全部实体；加权信号 = ceil(min(数量, 上限) × 15 / 上限)（金 = 实体数、铁 ≈ 每 10 个 1 级）；
  松开延迟：轻型 20 tick、加权 10 tick；按下/弹起播放对应木质/石质/金属点击音效。
- **活塞动画**：推动/收回写入 `moving_piston` 方块状态、下发移动方块实体
  （2 tick 动画与 progress 更新）并在动画期间推开路径上的实体；动画结束落位后
  刷新邻接红石。已知差异：逐方块形状与真实客户端动画仍需对拍，失去支撑的
  非重力方块不会自动掉落（脚手架/落叶/重力方块/火焰有专门路径）。
- 计划刻已按 TickPriority 近似排序，但同 tick 结算顺序仍待逐项对拍；比较器已读取
  物品展示框 rotation（0–7）；绊线/阳光传感器等部分电源仍需继续扩展。红石灯点亮
  立即、熄灭有 4 tick 延迟（与原版一致）。详见 [TODO.md](TODO.md)。

### 火焰

- **放置**：打火石/发射器按原版 `BaseFireBlock.canBePlacedAt` 规则放置（目标必须是
  空气且能存活），下方为灵魂沙/灵魂土时放置灵魂火；每次推进重新排程 30 + rand(0..9) tick。
- **可燃数值表**：206 个方块的“鼓励值（蔓延）/燃烧速率（被烧）”机械提取自官方
  1.21.11 服务端 `FireBlock` 反汇编（`internal/registry/fire_flammables.go`），
  未列出的方块一概不可燃。
- **推进与蔓延**：age 每 tick 增加 0–1（上限 15）；六邻域内无可燃方块时，下方顶面
  完整且 age ≤ 3 才保留，否则熄灭；有可燃方块时 age 到 15 后每 tick 有 1/4 概率在
  下方不是可燃方块时熄灭；对六邻域按水平 300/垂直 250 的基数做燃烧判定，命中后
  点燃（`age + rand(0..4)/4`）或直接烧毁，命中 TNT 会点燃 TNT；以空气为目标的蔓延
  概率为 `(可燃度 + 40 + 难度 × 7) / (age + 30)`（群系 `increased_fire_burnout` 减半），
  越往上越难蔓延。
- **永燃与灵魂火**：下界岩/岩浆块按维度的 `infiniburn_*` 标签永燃（不下雨也不会熄）；
  灵魂火没有 tick（不推进、不蔓延、不自行熄灭），失去灵魂沙/灵魂土即消失。
- **玩家半径**：与原版 1.21.11 一致，火焰只在
  `fire_spread_radius_around_player` 规则指定的半径内（默认 128 格，-1 不限制）
  存有非旁观玩家时推进；区块未加载时同样只重新排程。
- 已知差异：含水方块状态未建模；雷暴闪电已接入，但尚未与真实客户端逐项
  对拍。详见 [TODO.md](TODO.md)。
- **着火（玩家与生物）**：站在火/灵魂火方块上点燃 8 秒（玩家在火中每 tick 额外
  +1…2 tick），接触岩浆点燃 15 秒并受 4 点岩浆伤害；着火每秒 1 点火焰伤害
  （受受伤无敌帧限制），入水/细雪/降雨立即熄灭，喷溅水瓶也会熄灭范围内实体；
  着火状态通过实体共享标志（Set Entity Data 索引 0 bit0，变化时才广播）同步，
  并随 entities.json 持久化。火/水/岩浆的相交按实体碰撞盒覆盖的方块判定
  （收缩 1e-7，与原版 `Entity.checkInsideBlocks` 的 AABB 处理一致），而不是只看
  脚部与上方一格。降雨时也会熄灭实体着火（`Entity.isInRain`）以及火焰方块
  （`FireBlock.tick` 的浇灭分支）。

### 日志与审计

- 服务器日志按 `log_file`/`log_level` 输出到控制台与文件，超过 `log_max_size_mb`
  时轮转为 `<文件>.1`（保留一份历史）。
- 审计日志（`audit_log_file`，JSONL）记录聊天/命令/加入退出/踢出/击杀等事件，
  便于事后排查；空值禁用。

### 多人

- 玩家以实体互相可见：加入/退出、移动与朝向在 64 格内同步；皮肤来自正版档案属性。
- **载具与重力**：船（含箱子船变体）和矿车可由物品右键放置，支持
  `Set Passengers`/`Move Vehicle`/`Paddle Boat` 上下船与基础浮力/重力；
  箱子船可打开 27 格库存并随 entities.json 持久化；无位置包时服务器会推进
  玩家下落并做预测回拉，水中/岩浆中发送水流速度；矿车已支持直轨/弯轨/坡道
  基础约束、自动连接、船桨动画、猪坐骑、鞘翅跳跃启动和传送确认跟踪；
  其他坐骑仍未实现。
- **实体跟踪**：每名玩家维护“客户端当前持有的实体集合”（生物/掉落物/箭矢/TNT/
  经验球/展示框/画/载具/显示实体/其他玩家），实体进入 64 格时补发
  Add Entity、离开 80 格时补发
  Remove Entities；维度切换与死亡重生后（客户端清空世界）自动重新下发范围内实体。
  加入时只发送 64 格内的既有实体。存活索引对低实体 ID 使用直接寻址、高 ID
  回退 map；反弃用按官方 MobCategory 使用 128 格（WATER_AMBIENT 64 格），
  命名/驯服/牵引/载客生物不按距离消失。
- **显示实体**：`text_display`、`item_display`、`block_display` 使用官方
  1.21.11 元数据索引 8–27，支持变换、插值、文本、物品、方块状态、
  `/data`、`@e`、实体跟踪和 `entities.json` 持久化；`marker` 支持生成、
  跟踪与持久化；`interaction` 支持官方宽度/高度/response 元数据、
  attack/interaction 玩家动作记录、`/data`、跟踪与持久化。
  `mannequin` 已支持官方模型层列表、主手、姿态、immovable 与描述元数据；
  profile 支持 name/UUID/properties 列表或 map、`/data` 与持久化（属性最多
  16 项并按官方字符串长度上限校验），真实皮肤视觉仍待客户端验证。
- 玩家实体攻击/交互距离对齐 `entity_interaction_range`：生存 3.0 格，
  创造模式按 `creative_mode_entity_range` 增加 2.0 格；生物骑乘/上鞍、
  载具容器与驯服宠物切换也使用该距离。
- 可攻击其他玩家：伤害/受伤动画/生命同步与生物战斗一致；挥空也播放挥手动画。

### 诊断与压测

- 位置校验的细节见「玩家表现与物理」；本节只保留诊断与压测工具。
- `pprof_address`：启用后在 `/debug/pprof/*` 提供 CPU/内存/goroutine 分析
  （`go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=20`），
  并在 `/debug/metrics` 返回 `MetricsSnapshot` JSON（tick 分位数、区块/预取/
  实体/队列统计；只绑定回环地址）。
- `Server.MetricsSnapshot()`：tick 数/累计耗时/单帧峰值/超时次数/最近 1024
  帧 P50/P95/P99、区块发送与
  帧缓存命中、区块磁盘读取/未命中/生成次数与累计耗时、预取入队/命中/取消、
  每玩家待发送区块队列、加载中/已加载区块、玩家/生物/掉落物/经验球/载具/漏斗
  数量、区块流送服务端指标（`ChunkFill*` 进入世界铺满、`ChunkStreamHoles*`
  中心变化窗口空洞、`ChunkStreamCatchUp*` 补满耗时、`ChunkStreamQueue*`
  待发送队列）；供测试、压测与诊断工具读取，启用 `pprof_address` 时由
  `/debug/metrics` 输出（只绑回环）。这些是服务端发送侧代理值，不是
  客户端渲染/可交互时间；口径见 [PERFORMANCE.md](PERFORMANCE.md) §3.75。
- `cmd/gmcsload`：离线模式负载压测客户端（登录 → 配置 → 进入世界 → 持续移动），
  输出进入世界耗时、收包量、流量、包类型分布与模拟行为统计；单机 loopback
  结果见 [PERFORMANCE.md](PERFORMANCE.md)。
  - `-random-move` 在 `-move-radius` 内随机换向，模拟分散探索；
  - `-sprint`/`-sneak` 发送 Player Input，`-speed` 控制移动速度；
  - `-jump-interval` 模拟跳跃弧线，`-rotate-interval` 模拟视角转动；
  - `-swing-interval` 挥手，`-attack-interval` 攻击最近的已追踪实体；
  - `-chat-interval` 发送离线未签名聊天，`-command-interval` 重复发送命令；
  - `-tick-end` 每 tick 发送 Client Tick End，`-auto-respawn` 死亡后自动重生。
  聊天/命令依赖离线未签名分支；开启 `enforce_secure_profile` 的服务器会拒绝。

### 玩家数据（players.json）

- 退出/关服与每 30 秒周期保存位置、生命/饥饿/饱和、疲劳度、氧气、着火时长、
  经验、游戏模式、物品栏与选中的快捷栏槽位，重连恢复且不重复发放
  `starting_items`；进入世界/跨维度传送/重生后发送 `set_held_slot` 同步客户端
  选中的槽位；死亡状态同样持久化（重连后保持死亡，发送重生请求后复活）；
  物品按命名空间 ID 存储，跨版本可读。
- gmcs 自定义格式（非原版 `playerdata`）；强杀或崩溃最坏丢失约 30 秒进度。

### 正版验证（online_mode）

- 启用后完成 AES-128/CFB8 加密握手并通过 `hasJoined` 验证账号，透传签名属性；
  服务器列表与游戏内标记 `enforcesSecureChat=true`，玩家列表携带皮肤。
- 聊天会话（`chat_session_update`）：服务器保存客户端上报的会话公钥，并通过 Player Info 的
  Initialize Chat 动作分发给其他玩家。
- 聊天消息签名（`enforce_secure_profile`）：保存会话后建立消息链，按原版校验每条
  聊天消息的 RSA-SHA256 签名（签名覆盖发送者 UUID、会话 UUID、链序号、盐、时间戳、
  消息与确认窗口）与消息确认窗口（offset/位图/校验和）；校验通过后把签名与确认列表
  转发给所有玩家（安全聊天标记），失败按原版组件断开连接
  （`chat.disabled.invalid_signature`、`chat.disabled.out_of_order_chat`、
  `multiplayer.disconnect.chat_validation_failed` 等）。
- 已知差异：gmcs 没有 Mojang 的会话服务公钥，因此不校验会话公钥的 Mojang 签名
  （原版会校验 `KeySignature`）；`ServerboundChatCommandSigned` 的命令参数签名也未校验。
- 默认离线模式：UUID 按原版离线规则由用户名推导，聊天按未签名消息广播
  （与原版离线服务器一致）。

</details>

## 测试

```bash
scripts/test.sh          # gofmt + build + vet + 单元测试 + race
scripts/test.sh --bench  # 附加 benchmark
go test -race ./...      # 仅数据竞争检测
python3 scripts/test-groups.py --verify
python3 scripts/test-groups.py --suite server --group world
python3 scripts/test-groups.py --suite vanilla --group terrain

go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 50 -duration 20s  # 负载压测
go run ./cmd/gmcsload -random-move -move-radius 128 -players 20 -duration 30s  # 随机漫游
go run ./cmd/gmcsload -sprint -speed 5.6 -jump-interval 2s -rotate-interval 500ms \
  -swing-interval 1s -attack-interval 1s -chat-interval 5s -command-interval 10s \
  -players 20 -duration 1m  # 更接近真实游玩的混合行为
```

关键路径的 benchmark 方法与实测数据见 [PERFORMANCE.md](PERFORMANCE.md)。
`-race` 需要 CGO 与受支持的平台（Windows 需安装 gcc）；Windows 上区域文件
句柄会按目录缓存，测试/工具使用临时世界目录后应调用
`world.ReleaseRegionHandlesUnder(dir)`，`internal/server` 的 `joinServer` 与
`World.Close` 已统一处理。

## 数据生成（升级 Minecraft 版本）

```bash
# 1. 用官方服务端 jar 生成数据报告（reports/registries.json、blocks.json、items.json 等）
java -DbundlerMainClass=net.minecraft.data.Main -jar server.jar --reports

# 2. 从官方服务端 jar 导出每个方块状态的 lightEmission / lightBlock，
#    生成光照表快照（.txt.gz 由 tools/genregistries 读取）
javac -cp "" -d /tmp/vgoracle tools/vgoracle/BlockLight.java
java -cp "/tmp/vgoracle:<server.jar>:<official-libraries>/*" \
  oracle.BlockLight /tmp/block_light.txt
gzip -n -c /tmp/block_light.txt > internal/registry/testdata/block_light_1.21.11.txt.gz

# 2b. 导出每个方块状态的 blocksMotion / solidRender（OCEAN_FLOOR 与
#     PlaceOnGround 地面谓词；不能用碰撞形状代替）
javac -cp "" -d /tmp/vgoracle tools/vgoracle/BlockMotion.java
java -cp "/tmp/vgoracle:<server.jar>:<official-libraries>/*" \
  oracle.BlockMotion /tmp/block_motion.txt
gzip -n -c /tmp/block_motion.txt > internal/registry/testdata/block_motion_1.21.11.txt.gz

# 3. 从官方客户端 jar 与报告生成本仓库的注册表/方块/物品/食物/堆叠上限/
#    方块光照与 blocksMotion 数据
go run ./tools/genregistries \
  -jar <client.jar> \
  -reports generated/reports/registries.json \
  -blocks generated/reports/blocks.json \
  -items generated/reports/items.json \
  -light internal/registry/testdata/block_light_1.21.11.txt.gz \
  -motion internal/registry/testdata/block_motion_1.21.11.txt.gz

# 仅重新生成方块形状/属性/光照表时（不需要客户端 jar 与 registries.json）：
go run ./tools/genregistries -states-only \
  -blocks generated/reports/blocks.json \
  -light internal/registry/testdata/block_light_1.21.11.txt.gz \
  -motion internal/registry/testdata/block_motion_1.21.11.txt.gz

# 4. 从官方服务端（或客户端）jar 提取原版世界生成数据（噪声设置、密度函数、
#    噪声参数、多噪声群系参数表、三个维度的 dimension_type），
#    压缩为 internal/world/vanilla/data/worldgen.json.gz
go run ./tools/genworldgen -jar <server.jar>
```

## 目录结构

```text
cmd/gmcs            服务器入口
cmd/gmcsload        负载压测客户端（离线模式模拟并发玩家）
internal/config     配置结构与 JSON 持久化
internal/protocol   协议包编解码（握手/登录/配置/Play、NBT、Slot 等）
internal/registry   生成的注册表、方块状态与物品 ID 数据
internal/world      区块模型、地形/维度生成、区域文件存储、世界管理器
internal/world/vanilla  原版算法区块生成的移植（数据加载、密度/含水层/表面/雕刻器、地物与基础结构）
internal/item       物品堆栈与玩家物品栏
internal/logging    日志文件轮转与审计日志（JSONL）
internal/server     服务器、会话生命周期、玩家列表与广播
tools/genregistries 数据生成器
tools/genworldgen   原版世界生成数据提取工具
scripts             跨平台构建与测试脚本
docs                文档（贡献指南、迁移指南、TODO、性能基准）
```

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [TODO.md](TODO.md) | 唯一执行路线图、当前基线与历史附录 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 贡献指南（开发环境、测试与提交流程） |
| [PERFORMANCE.md](PERFORMANCE.md) | 性能基准与复现方式 |
| [SECURITY.md](SECURITY.md) | 安全审计修复、验证与剩余风险 |
| [MIGRATION.md](MIGRATION.md) | gmcs 与原版服务器地图互迁教程 |
| [MAP_CONVERT.md](MAP_CONVERT.md) | gmcs 与原版 Anvil 区域地图转换工具 |
| [worldgen-features-notes.md](worldgen-features-notes.md) | 地物逐方块对拍记录 |
| [PACKET_ORACLE.md](PACKET_ORACLE.md) | Clientbound 包覆盖清单、验证级别表与 oracle 运行方式 |
| [VANILLA_DIFF.md](VANILLA_DIFF.md) | 与原版 1.21.11 的协议/世界生成差异复核与未收敛项 |
| [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md) | Serverbound 包解析覆盖、明确忽略项与 partial 缺口 |
| [DOCS_CHECKLIST.md](DOCS_CHECKLIST.md) | 发布/PR 前的文档一致性检查清单 |
| [UPGRADE.md](UPGRADE.md) | 升级 Minecraft 版本时的协议/数据/存档检查清单 |
| [AI.md](AI.md) | 生物 AI 目标选择、寻路与验证边界 |
| [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) | 结构覆盖矩阵 |

## 许可证
[MIT License](../LICENSE)
