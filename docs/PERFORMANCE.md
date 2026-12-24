# 性能基准

本文件记录 gmcs 关键路径的 Go micro-benchmark 与端到端 loopback 压测数据，
并保留历次优化记录用于追溯。它是性能数字的唯一来源：README 只放结论摘要。

## 如何阅读本文

| 部分 | 内容 | 引用方式 |
| --- | --- | --- |
| [1. 环境与复现](#1-环境与复现) | 机器、Go 版本、复现命令 | 复现前先读 |
| [2. 当前基准快照](#2-当前基准快照实测) | **当前快照**，始终对应最新代码 | 引用性能数字只引这里 |
| [3. 优化记录](#3-优化记录历史) | 历史优化记录（含当时环境与数字） | 追溯“为什么这么改” |
| [4. 尚未覆盖与已知限制](#4-尚未覆盖与已知限制) | 结论的边界 | 判断是否可外推 |
| [附录](#附录补充验收与历史实验记录) | 未编号的补充验收与观测 | 补充证据 |

约定：

- 第 2 节是最新基线；第 3 节数字反映当时版本，**不能**与第 2 节混用。
- 第 3 节按时间顺序编号，编号用于外部引用（如 `PERFORMANCE §3.75`），
  一经发布不再变更；同一批次追加的独立记录使用字母后缀（`3.68b`、`3.70b`）。
- 单次观测、短测与手工测量会明确标注，不当作稳定基准。
- “未取得”表示没有同口径数据，不是 0。
- internal 包 benchmark 未启用 PGO；PGO 只影响主程序构建（见 §3.3）。

## 目录

- [1. 环境与复现](#1-环境与复现)
- [2. 当前基准快照（实测）](#2-当前基准快照实测)
  - [2.1 三档性能模式与 Tick/世界生成优化（2026-12-13，最新）](#21-三档性能模式与-tick世界生成优化2026-12-13最新)
  - [2.2 官方服务器对照验收（2026-12-12）](#22-官方服务器对照验收2026-12-12)
  - [2.3 2026-12-11 验收与 Tick A/B（历史）](#23-2026-12-11-验收与-tick-ab历史)
  - [2.4 地图存储数据（v13，最近一次记录）](#24-地图存储数据v13最近一次记录)
  - [2.5 其他关键路径（最近一次记录）](#25-其他关键路径最近一次记录)
  - [2.6 群系采样缓存紧凑化（2026-12-04）](#26-群系采样缓存紧凑化2026-12-04)
  - [2.7 全维度并发区块吞吐与内存（2026-12-04）](#27-全维度并发区块吞吐与内存2026-12-04)
  - [2.8 区块冷加载（2026-12-04）](#28-区块冷加载2026-12-04)
  - [2.9 全维度并发复测与头部旋转优化（2026-12-05）](#29-全维度并发复测与头部旋转优化2026-12-05)
  - [2.10 默认 400 MiB 内存上限与三维度复测（2026-12-05）](#210-默认-400-mib-内存上限与三维度复测2026-12-05)
  - [2.11 启动时自动内存模式（2026-12-07）](#211-启动时自动内存模式2026-12-07)
  - [2.12 地图存储算法（v13）](#212-地图存储算法v13)
  - [2.13 世界生成器深度优化与官方 1.21.11 区块生成对照（2026-12-15）](#213-世界生成器深度优化与官方-12111-区块生成对照2026-12-15最新)
  - [2.14 当前代码固定入口基线（2026-12-20，单次复测）](#214-当前代码固定入口基线2026-12-20单次复测)
- [3. 优化记录（历史）](#3-优化记录历史)
  - [完整条目索引](#完整条目索引)
- [4. 尚未覆盖与已知限制](#4-尚未覆盖与已知限制)
- [附录：补充验收与历史实验记录](#附录补充验收与历史实验记录)

## 1. 环境与复现

- 环境：Linux amd64，12th Gen Intel(R) Core(TM) i7-12700F（20 逻辑核心），Go 1.27
  （§2.13 / §3.83 世界生成专项基准与官方 1.21.11 对照在 13th Gen Intel(R)
  Core(TM) i7-13700HX（24 逻辑核心）、Go 1.27.1 上同机实测，已在对应小节单列）
- **更新于 2026-12-20**：文档核对与 2026-12-20 全量测试（`go test ./...`、
  `go test -race ./...`，Linux amd64 / i7-12700F / Go 1.27.5）见
  [TODO.md §2.0](TODO.md#20-当前快照审计基线与验收入口)；新增第 2.14 节
  2026-12-20 当前代码固定入口单次复测（含 `-count=1` 单次观测，不是稳定
  基准）。其它性能数字沿用最近一次同口径实测（第 2.13 节 2026-12-15 世界生成
  对照、第 2.1 节 2026-12-13 三档 loopback、第 2.2 节 2026-12-12 官方同屏
  对照、第 2.3 节 2026-12-11 历史 A/B、第 2.4 节 v13 地图存储、第 2.5 节更早
  关键路径记录）。历史记录保留原始测量条件，不应与当前数据混用。
- internal 包基准未启用 PGO（内置 PGO 配置 `cmd/gmcs/default.pgo` 仅影响
  主程序构建）；PGO 对照见第 3.3 节。
- 所有 benchmark 均为单进程、单线程逻辑（`-cpu` 未指定），数字随硬件与
  系统负载波动，同机对比时请保证条件一致。

复现命令：

```bash
scripts/test.sh --bench          # 全部基准
# 等价于：
go test -run=^$ -bench=. -benchmem ./...
```

单基准模板：`go test -count=6 -run '^$' -bench=基準名 ./内部包 -benchmem`。

## 2. 当前基准快照（实测）

本节始终对应最新代码；各次优化的历史过程见第 3 节。旧版 `legacy` 生成器
已移除，下文历史数据中的“种子地形”基准为旧实现记录；生产主世界区块基准见
`BenchmarkVanillaGeneratorChunk`（3.45）。

### 2.1 三档性能模式与 Tick/世界生成优化（2026-12-13，最新）

本批把内存模式扩展为 **低/中/高三档**（`low`/`mid`/`high`），并按逻辑 CPU
数缩放 worker、缓存与队列（见
[CONFIG_AND_TOOLS.md §1.1.1](CONFIG_AND_TOOLS.md#111-内存模式memory_mode--memory_limit_mib)）。
档位只影响并发与缓存容量，不改变方块、协议或游戏规则。

#### Tick 路径

2026-12-13 的 300 客户端 loopback（全新世界、`view_distance=10`、45 s、
`max_mobs=20`）在改动前为 **P50 2.9 ms / P99 26.8 ms / 最大 379 ms**，
改动后同类 300 人样本为 **P50 2.1 ms / P95 5.1 ms / P99 7.7 ms**，
首帧最大 424 ms 的尖峰来自巡逻队在 Tick 线程同步生成区块，已改为只在
已加载区块取点（同批还改了袭击波次、唤魔者尖牙、闪电落点）。

改动项（均不改变游戏规则）：

1. **随机刻 section 抽样**：草方块/作物/藤蔓/洞穴藤蔓/甘蔗/菌岩等改为
   “每个 section 3 个随机位置”（原版模型）。section 注册表保存区块指针，
   每 section 只取一次读锁；同时去掉每 section × 每玩家的距离比较，改用
   每 10 tick 重建的合并包围盒粗筛。改动前 300 人 tickCrops 约 1.5–4.7 ms/
   tick，改动后约 0.1–0.26 ms/tick。
2. **稀有方块扫描缓存**：铁傀儡搭建（每 tick 扫描 3×3 区块）与鸣骇者心脏
   （每 20 tick 扫描 5×5 区块）改为按区块 revision 缓存扫描结果
   （`internal/server/rare_scan.go`）。tickIronGolemBuilds 约 1.3 → 0.06 ms/
   tick，tickMobs 中鸣骇者部分约 1.1 → 0.25 ms/tick。
3. **方块/光照更新压缩一次共享**：同一帧对所有观察者字节相同的 Block
   Update / Light Update 只做一次 zlib，再共享给各会话入队。
4. **`nextRandom` 改为单次 atomic.Add**：与 CAS 重试循环产生相同 counter
   序列，高并发下不再在同一 cache line 上反复冲突。
5. **Tick 线程不再同步生成区块**：巡逻队、袭击波次、唤魔者尖牙、闪电落点
   改用 `GroundYLoaded`/`BlockAtNoLoad`（只在已加载区块上取点）。生产环境
   这些区块由视距流送保证已加载。

#### 世界生成

同机（i7-12700F，Go 1.27.5）`internal/world/vanilla` 基准，`-benchtime=20x`：

| Benchmark | 改动前 | 改动后 | 变化 |
| --- | ---: | ---: | ---: |
| `BenchmarkGenerateChunkSequential` | 96.2 ms/op | **55 ms/op** | 约 −43% |
| 同上 B/op | 16.9 MB/op | 13.6 MB/op | 约 −20% |
| 同上 allocs/op | 12,344 | **4,300** | 约 −65% |
| `BenchmarkGenerateBaseChunk` | 19.5 ms/op | **17.5 ms/op** | 约 −10% |
| 同上 allocs/op | 1,943 | **1,118** | 约 −42% |
| `BenchmarkBiomeTreeQuery` | 2.70 µs/op | **2.38 µs/op** | 约 −12% |

改动项：

- 插值密度网格改为按 `Node.GridSlot` 切片直取（原先每方块一次
  `map[*Node]` 哈希）；
- `baseChunk` 调色板键改为 64 位哈希 + `Equal` 复核，不再为带属性方块
  拼接排序字符串（alloc_space 中曾占 14%）；
- 群系采样缓存跨区块保留（上限随档位 32k/200k/400k），3×3 邻域共享邻居列；
  k-d 树节点内联参数点跨度，减少一次随机内存访问；
- 区块负载解压/压缩读缓冲改为对象池（`io.ReadAll` 曾在 alloc_space 中占 9%）；
- `GenerateChunk` 结束后把独占的 `SurfaceBlock` 数组（约 2.36 MiB/区块）
  归还复用池。

#### 三档验收（loopback，同机模拟低配 CPU / 内存软上限）

测试方式：`GOMAXPROCS` 模拟 CPU 核数，`memory_limit_mib` 模拟目标机器的
内存软上限（本机真实内存 31 GiB，因此不是真实低配虚拟机）；客户端持续
随机移动 40–90 s。全新世界、`max_mobs=0`（20 / 5 人档）或 20（100 / 500
人档）、种子 4321。

| 场景 | 进入世界 | Tick P50 | P95 | P99 | 单帧最大 | 超时帧 | 峰值 RSS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 500 人 / 20 逻辑核 / high 6 GiB | 500/500 | 4.45 ms | 7.6 ms | 11.5 ms | 58.7 ms | 1/80 s | 2.09 GiB |
| 100 人 / 4 核 / mid 2 GiB | 100/100 | 0.65 ms | 1.4 ms | 4.5 ms | 28.6 ms | 0 | 887 MiB |
| 20 人 / 2 核 / low 256 MiB | 20/20 | 0.16 ms | 0.30 ms | 0.47 ms | 3.4 ms | 0 | 279 MiB |
| 5 人 / 1 核 / low 200 MiB | 5/5 | 0.15 ms | 0.26 ms | 0.34 ms | 29 ms | 0 | 227 MiB |

说明与限制：

- 500 人样本的 P50/P95/P99 是第 70–80 s（登录完成、区块已铺满）的快照；
  登录阶段（前 50 s）P99 为 23–28 ms，1 次超时（>50 ms）落在该阶段：
  500 名客户端在 4 s 内陆续进入世界，需要生成 1000+ 个区块。最大 84 ms 的
  单帧来自冷启动区块生成与 GC 叠加，未定位到单一事件。
- 本批把登录/冷启动的两处批量工作改为“整批一次加锁 + 单 tick 上限”：
  `World.Prefetch`/`PrefetchPriority` 一次登记整批位置（原先逐位置加世界写锁），
  `registerLoadedChunkBlocks` 每 tick 最多处理 16 个新加载区块，其余放回队列
  （原先一次加载数百区块会让 Tick 线程连续做 7×N 次 section 扫描）。
  同机 500 人 80 s 的实测超时次数由 27 降到 1，登录期 P99 由 55 ms 降到 23–28 ms；
  峰值 RSS 2.09 GiB（本轮生成的区块更多：1,587 个），玩家退出 45 s 后回落到 677 MiB。
- 100/20/5 人场景的 RSS 包含 peak（VmHWM），空闲回落明显小于峰值；数值
  受内存软上限与缓存档位共同影响。
- 这些数字是 loopback 短测（40–90 s），不是真实客户端渲染、真实网络、
  数小时 soak 或真实 1 GiB / 512 MiB 虚拟机验收；不能据此宣称“与原版
  帧率一致”。
- 区块生成吞吐仍受噪声求值限制；本批帧内 P99 改善主要来自 Tick 路径与
  日志/缓存改动。

### 2.2 官方服务器对照验收（2026-12-12）

> 本节是与官方 1.21.11 服务端同机对照的完整数据。根目录
> [README.md](README.md#性能对比实测) 只摘录结论；这里保留完整参数、原始
> 指标和限制。更新的 2026-12-13 三档数据见 §2.1，旧版 12-11 数据见
> §2.3。

#### 环境

- Linux amd64，i7-12700F（20 逻辑核），32 GiB 内存，Go 1.27.5；
- gmcs：全新世界，种子 `12345`，`view_distance=10`、`max_players=400`、
  `max_connections=512`、high 内存模式、`max_mobs=0`、创造模式、和平难度；
- 官方：Minecraft Java Edition 1.21.11 官方服务端（无插件），Java 21，
  `-Xms4G -Xmx4G`；`view-distance=10`、`simulation-distance=10`、
  `max-players=400`、`online-mode=false`、创造模式、和平难度、
  `spawn-monsters=false`、`generate-structures=true`、`max-tick-time=-1`；
- 两边均从全新世界启动；结构开启；gmcs 的 `max_mobs=0` 与官方
  `spawn-monsters=false` 均用于关闭自然生物干扰。

#### 压测方法

使用仓库内的 `cmd/gmcsload` 客户端，在 loopback 上模拟：

```bash
go build -o /tmp/gmcs ./cmd/gmcs
go build -o /tmp/gmcsload ./cmd/gmcsload
/tmp/gmcsload -addr <地址> -players 100 -duration 40s -ramp 20ms \
  -move-interval 50ms -move-radius 256 -speed 5.6
```

（`-random-move` 目前默认为开：每个客户端按序号均匀分布出发方向，在半径内随机
换向；需要复现早期“沿 +X 直线”的数据时显式加 `-random-move=false`。）

- 每 50 ms 一个移动包，随机游走半径 256 格，所有客户端集中在出生点
  附近，是实体广播的同屏压力场景；
- 100 / 300 两组各自使用全新世界；客户端全部进入后持续运动 40 s；
- CPU：每 0.5 s 读取 `/proc/<pid>/stat` 的 utime+stime 计算区间占用，
  **100% = 1 个逻辑核**；RSS 读取 `/proc/<pid>/status` 的 `VmRSS`；
- gmcs Tick：`GET /debug/metrics` 的最近 1024 帧 P50/P95/P99 与最大帧；
- 官方 Tick：每 2 s 通过 RCON 执行 `/tick query`，记录最后可用样本。
  300 人负载约 8.5 s 后 RCON 查询开始超时，后续只剩服务端日志；
- “加入世界 p95”来自压测客户端自身记录，不是服务端 tick 指标。

#### 100 名玩家

| 指标 | gmcs | 官方 1.21.11 |
| --- | ---: | ---: |
| 成功进入 | 100 / 100 | 100 / 100 |
| 加入世界 p95 | **2 ms** | 2,525 ms |
| Tick P50 / P95 / P99 | **2.08 / 6.71 / 9.94 ms** | 22.6 / 27.1 / 31.8 ms |
| 单帧最大 Tick | **14.87 ms** | 未取得 |
| CPU 平均 / 峰值 | **323.9% / 785.5%** | 532.9% / 1,291.1% |
| 峰值 RSS | **1,290,084 KiB（1.23 GiB）** | 3,744,824 KiB（3.57 GiB） |
| loopback 流量 | 3,720 MiB | 1,255 MiB |

官方 `/tick` 最后样本在负载约 38 s 时取得，平均 22.9 ms；
100 人下官方未出现 “Can't keep up”。

#### 300 名玩家（同屏压力）

| 指标 | gmcs | 官方 1.21.11 |
| --- | ---: | ---: |
| 成功进入 | 300 / 300 | 300 / 300 |
| 加入世界 p95 | **4 ms** | 2,355 ms |
| Tick P50 / P95 / P99 | **4.09 / 17.60 / 28.61 ms** | 14.2 / 123.7 / 253.2 ms（最后可用样本） |
| 单帧最大 Tick | **55.45 ms** | 未取得 |
| >50 ms Tick | **1 次 / 40 s** | 未取得 |
| CPU 平均 / 峰值 | 491.7% / **861.5%** | 485.8% / 1,346.8% |
| 峰值 RSS | **1,453,740 KiB（1.39 GiB）** | 3,904,020 KiB（3.72 GiB） |
| loopback 流量 | 13,317 MiB | 1,253 MiB |
| 服务端落后 | **0 次** | 日志：40 tick（2.045 s），随后 386 tick |

官方 300 人的最后可用 `/tick` 样本在负载约 8.5 s 取得（平均 27.0 ms）；
之后 `/tick query` 超时，服务端日志在 40 s 附近记录
`Running 2045ms or 40 ticks behind`。因此官方的 P99 数字**很可能是
乐观值**，不能理解为它只比 gmcs 差一个固定倍数；这是官方主线程在
同屏压力下失去响应能力的证据。

#### 10 玩家低配模拟（gmcs）

`GOMAXPROCS=2`、`memory_mode=low`（400 MiB Go 软上限）、
`view_distance=10`、`max_mobs=0`、60 秒：

| 指标 | 结果 |
| --- | ---: |
| 成功进入 | **10 / 10** |
| Tick P50 / P95 / P99 | 0.79 / 1.68 / **2.50 ms** |
| 单帧最大 Tick | **31.53 ms** |
| Tick 超时（>50 ms） | **0 次 / 60 s** |
| 峰值 RSS | **417,876 KiB（408 MiB）** |
| CPU 峰值 | 115%（2 核的 57.5%） |

#### 结论与限制

- 100 人：gmcs 的 tick 延迟、内存和加入耗时明显更低；官方仍可运行。
- 300 人：gmcs 保持 P99 约 29 ms、40 秒内 1 次超过 50 ms；官方最后
  可用样本 P99 253 ms，随后主线程忙到查询超时并落后 40 tick。
- 300 人平均 CPU 接近（约 490%），gmcs 的主要优势是更平滑的 tick、
  更低峰值 CPU 和约 1/2.7 的 RSS；不能声称所有指标都更低。
- gmcs 的 loopback 流量更高：玩家移动使用完整 Entity Position Sync，
  官方对小位移使用更紧凑的移动包；流量列不能解读为 gmcs 网络效率更高。
- 这些是服务端 loopback 压测，不是真实客户端渲染、真实公网或长时间
  soak；没有与原版逐客户端画面/实体状态对拍。官方在 300 人下失去可
  查询的 Tick 指标，因此 300 人 P99 的采样窗口并不完全对称。

> 以下数字属于 2026-12-11 的历史快照，不是当前最新验收；保留用于追溯。

### 2.3 2026-12-11 验收与 Tick A/B（历史）

环境：Linux amd64，i7-12700F（20 逻辑核），32 GiB 内存，Go 1.27.5；
压测客户端为 `cmd/gmcsload` loopback（无真实客户端渲染）。世界为全新种子
（300 玩家 seed 12345，10 玩家 seed 4321），客户端随机移动半径 256 格、
速度 5.6 格/秒、每 50 ms 一个移动包。**这些是服务端侧/客户端侧 loopback
观测，不是真实网络、真实客户端 FPS 或长时间 soak 的验收。**

300 玩家（`view_distance=10`，`max_players=400`，high 内存模式 4096 MiB，
40 秒）：

| 指标 | 结果 |
| --- | ---: |
| 成功进入世界 | **300 / 300**，0 个客户端错误 |
| Tick P99（负载期间） | 约 **27.8–33 ms** |
| 单帧最大 Tick | **37–52 ms**（三次全新世界样本） |
| Tick 超时（>50 ms） | **0–1 次 / 40 s** |
| 峰值 RSS | 约 **1.28–1.40 GiB** |
| 进程 CPU | 峰值约 **610%**（20 逻辑核的 **30.5%**） |
| 2 秒以上 Tick 停顿 | 无（修复前冷启动实测曾达 24 s） |

10 玩家低配模拟（`GOMAXPROCS=2`，`memory_mode=low` 即 400 MiB Go 软上限，
`view_distance=10`，60 秒）：

| 指标 | 结果 |
| --- | ---: |
| 成功进入世界 | **10 / 10**，0 个客户端错误 |
| Tick P99（负载期间） | 约 **0.3–4.2 ms**（含启动阶段样本） |
| 单帧最大 Tick | **18.7–55.0 ms**（多次样本；55 ms 为单次异常帧） |
| Tick 超时 | **0–1 次 / 60 s** |
| 峰值 RSS | 约 **392–430 MiB**（最高采样 429,680 KiB） |
| 进程 CPU | 峰值约 **121%**（2 逻辑核的 60.5%） |

限制：没有真实 2 核/1 GiB 虚拟机，低配数据来自 `GOMAXPROCS=2` + Go 内存
上限的进程内模拟；不能替代真实 1 GiB 机器的内核、网络与磁盘行为。

同机 A/B micro-benchmark（HEAD `00e15ee` 与本次工作树，`-count=3` 中位数；
两边使用同一台机器、同一命令）：

| Benchmark | 修改前 | 修改后 | 变化 |
| --- | ---: | ---: | ---: |
| `BenchmarkServerTick` | 287.7 µs/op | 69.4 µs/op | **−75.9%** |
| `BenchmarkServerTickManyPlayers` | 15.0 ms/op | 178.3 µs/op | **−98.8%** |
| 同上 B/op | 895,289 B/op | 83,963 B/op | **−90.6%** |
| 同上 allocs/op | 781 | 17 | **−97.8%** |
| `BenchmarkCropTick256` | 28.5 µs/op | 5.14 µs/op | **−82.0%** |
| `BenchmarkCropTick` | 166 ns/op | 95 ns/op | **−42.8%** |
| `BenchmarkEntityTracking` | 1.90 µs/op | 1.97 µs/op | 同量级（未优化） |

`ServerTick` 的玩家数为 0（32 只蜘蛛），`ManyPlayers` 为 100 玩家 + 32 个
静止盔甲架。两者仍是 micro-benchmark，不代表真实客户端负载。

### 2.4 地图存储数据（v13，最近一次记录）

v13 把 section 从旧的 4096 × u16 改为调色板 + 连续位流。真实主世界区块抽样
（区块坐标、种子 1234）：

| 区块 | v12 未压缩 | v12 zlib | **v13 未压缩** | **v13 zlib** | zlib 变化 |
| --- | ---: | ---: | ---: | ---: | ---: |
| (0,0) | 65,655 B | 3,031 B | 15,612 B | 2,322 B | -23.4% |
| (62,62) | 188,535 B | 25,229 B | 51,913 B | 21,101 B | -16.4% |
| (63,63) | 180,343 B | 22,510 B | 46,712 B | 18,635 B | -17.2% |
| (100,-100) | 65,655 B | 3,234 B | 15,619 B | 2,532 B | -21.7% |
| **合计** | **500,188 B** | **54,004 B** | **129,856 B** | **44,590 B** | **-17.4%** |

未压缩负载合计减少 **74.0%**。存储路径基准：

| Benchmark | 耗时 | 内存 | 分配 |
| --- | ---: | ---: | ---: |
| `BenchmarkEncodeChunkPayload`（超平坦） | ≈0.39 µs/op | 1,280 B/op | 1 |
| `BenchmarkEncodeCompressedChunkPayload`（超平坦） | ≈4.5 µs/op | ≈1.4 KB/op | 2 |
| `BenchmarkEncodeGeneratedChunkPayload`（真实区块） | ≈11.2 µs/op | 57,344 B/op | 1 |
| `BenchmarkCompressGeneratedChunkPayload`（真实区块） | ≈530 µs/op | ≈22 KB/op | 1 |
| `BenchmarkSaveChunkPayload` | ≈27 µs/op | ≈32 KB/op | 48 |
| `BenchmarkLoadChunkPayload` | ≈22.5 µs/op | ≈45 KB/op | 23 |

### 2.5 其他关键路径（最近一次记录）

> 本节是更早的关键路径记录；本轮（2026-12-11）的 `ServerTick` /
> `ManyPlayers` / `CropTick` 等当前值见 §2.2，二者不要混用。

| Benchmark | 包 | 耗时 | 内存 | 分配次数 |
| --- | --- | --- | --- | --- |
| `BenchmarkEncodeChunkDataPacket` | world | ≈29.2 µs/op | ≈66 KB/op | 1 alloc |
| `BenchmarkAppendChunkDataPacketReuse` | world | ≈18.1 µs/op | 0 B/op | 0 allocs |
| `BenchmarkEncodeChunkPayload` | world | ≈0.39 µs/op | 1,280 B/op | 1 alloc |
| `BenchmarkEncodeCompressedChunkPayload` | world | ≈4.5 µs/op | ≈1.4 KB/op | 2 allocs |
| `BenchmarkEncodeEntityPositionSync` | protocol | ≈6.7 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkEncodeAddEntity` | protocol | ≈53.7 ns/op | 80 B/op | 1 allocs/op |
| `BenchmarkWritePacketWithCompression`（60 KB） | protocol | ≈70–75 µs/op | 17–250 B/op | 1 allocs/op |
| `BenchmarkServerTick`（32 生物） | server | ≈14.2 µs/op | 97 B/op | 1 alloc |
| `BenchmarkServerTickManyPlayers`（32 静止盔甲架 + 100 玩家） | server | ≈310 µs/op | ≈1.2 KB/op | 10 allocs |
| `BenchmarkItemTick`（128 掉落物） | server | ≈27.5 µs/op | 28 B/op | 1 alloc |
| `BenchmarkItemMergeScan`（256 掉落物） | server | ≈62.3 µs/op | 46 B/op | 1 alloc |
| `BenchmarkEntityInsideBlocks`（32 包围盒） | server | ≈1.35 µs/op | 0 B/op | 0 allocs/op |
| `BenchmarkHopperTick`（64 漏斗，持续搬运） | server | ≈37.4 µs/op | ≈48.6 KB/op | 50 allocs |
| `BenchmarkHopperChunkScan`（1 区块 16 漏斗） | server | ≈33.7 µs/op | 720 B/op | 4 allocs |
| `BenchmarkHopperScan`（64 漏斗全量扫描） | server | ≈135 µs/op | 3.0 KB/op | 7 allocs |
| `BenchmarkFindPath`（绕墙 ≈32 步） | world | ≈7.7 µs/op | 769 B/op | 1 alloc |
| `BenchmarkFindPathUnreachable`（512 节点耗尽） | world | ≈16.6 µs/op | 0 B/op | 0 allocs |
| `BenchmarkCollides`（单盒相交检测） | world | ≈50 ns/op | 0 B/op | 0 allocs |
| `BenchmarkClipMove`（单轴扫掠裁剪） | world | ≈94 ns/op | 0 B/op | 0 allocs |
| `BenchmarkLightningTickClear`（非雷暴） | server | ≈20.7 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkLightningTickThunder`（4 玩家雷暴） | server | ≈74.7 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkImprovedNoise`（单个 perlin 八度） | vanilla | ≈32.8 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkNormalNoiseValue`（continentalness，18 个八度） | vanilla | ≈948 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkNoiseRegistryLookup`（缓存命中） | vanilla | ≈10.5 ns/op | 0 B/op | 0 allocs/op |
| `BenchmarkBlendedNoiseValue`（old_blended_noise，24 个八度） | vanilla | ≈1.15 µs/op | 0 B/op | 0 allocs/op |

注：`BenchmarkServerTickManyPlayers` 自 2026-12-09 起使用 32 个静止盔甲架，
避免旧蜘蛛场景中玩家死亡和移动广播导致长时间口径漂移；历史蜘蛛数据不可直接
与当前行混作 A/B。区块类基准的数据量随地形批次增长（洞穴/矿物/24 群系
使单个区块从 ≈9.4 KB
增至 ≈22.6 KB，编码输出从 ≈66 KB 增至 ≈160 KB），耗时上升主要是内容量而非算法退化；
实体包与压缩路径与上一批持平。server 包多行为 2026-10-17 复测（见 3.25/3.26）：
其中 `ItemMergeScan` 的扫描节奏在 3.24 随掉落物物理对齐调整（见 3.24 的
≈224 µs 记录），`HopperTick` 为 64 漏斗持续搬运口径（≈0.56 µs/漏斗/tick，
含每次搬运的槽位数组拷贝，与 3.16 正文的 36.0 µs/50 allocs 一致；旧行
18.8 µs/557 B 为更早的空闲路径口径）。

各基准覆盖的内容：

- `BenchmarkFlatGenerateChunk`：测试用超平坦区块的生成成本，不代表生产主世界。
- `BenchmarkEncodeChunkDataPacket`：把已生成区块编码为 1.21.11 Chunk Data and Update
  Light 包（调色板容器 + heightmap + 真实天空光/方块光 nibble 与掩码）。
- `BenchmarkAppendChunkDataPacketReuse`：复用输出缓冲连续编码（进入世界/移动时
  区块流式发送的实际路径，与上者相同，含 heightmap）。
- `BenchmarkEncodeChunkPayload` / `BenchmarkEncodeCompressedChunkPayload`：区块
  存储负载（未压缩 / zlib 压缩）的编码，对应 Flush/UnloadFar 的保存路径（见 3.8）。
- `BenchmarkWritePacketWithCompression`：60 KB 大包的压缩发送路径
  （长度前缀 + zlib + 帧写出）。
- `BenchmarkEncodeEntityPositionSync` / `BenchmarkEncodeAddEntity`：高频实体包的编码成本
  （含 LpVec3）。
- `BenchmarkServerTick`：`Server.tick()` 一次，含 32 只生物的游荡移动、受阻时的
  A* 寻路（4 邻接地表网格，512 节点上限，复用搜索工作区）与广播筛选，以及实体
  进入方块（压力板）扫描与经验球 Tick；场景中无玩家（走游荡分支、无经验球）。
  基准使用**蜘蛛**并固定为夜晚：僵尸/骷騷在白天阳光下会持续着火并死亡（原版行为），
  长时间基准的剩余生物数会漂移。
  开阔地形走直线（与寻路引入前同量级成本），每帧仅 1 次分配（寻路返回的路径）；
  按 20 TPS 折算 32 生物约 0.24 ms/s。**不覆盖**追击/攻击分支、区块加载/保存、
  玩家会话与网络发送。
- `BenchmarkItemTick`：`Server.tick()` 一次，含 128 个掉落物的年龄/拾取延迟、
  重力与摩擦、合并扫描（每 4 tick 一轮，空间索引）与拾取判定；场景中无玩家
  （走不拾取分支）。
- `BenchmarkEntityInsideBlocks`：对 32 个生物包围盒各调用一次实体进入方块扫描
  （普通地表、无压力板），覆盖区块解析、按列批量读取与状态数组过滤的常见路径
  （≈46 ns/包围盒、零分配）。
- `BenchmarkHopperTick`：64 个漏斗（每个下方有箱子）持续搬运（基准内每
  512 tick 补充物品并清空箱子，否则漏斗排空/箱满后只会测到空闲路径），
  覆盖冷却递减、搬运、写回方块实体与冷却持久化（≈0.56 µs/漏斗/tick；
  含按位置排序的确定推进顺序；场景中无玩家，广播走“无接收者”分支）。
- `BenchmarkHopperChunkScan`：区块加载时的增量注册路径（单区块扫描 +
  16 个漏斗逐个注册），成本与新增区块数成正比（≈36.4 µs/区块）。
- `BenchmarkHopperScan`：600 tick 一次的全量扫描兜底（64 漏斗 + 64 箱子场景），
  按 20 TPS 折算均值 ≈0.42 µs/tick（见 3.16）。
- `BenchmarkItemMergeScan`：256 个掉落物按 0.5 格间距密集排布（同类型间距
  1.0 格超出合并半径，种群稳定不合并），覆盖“密集物品”下每 4 tick 一轮的
  合并扫描（空间索引重建 + 逐物品邻桶扫描），见 3.17。
- `BenchmarkFindPath` / `BenchmarkFindPathUnreachable`：A* 寻路的单次成本
  （绕墙 ≈32 步；目标不可达时 512 节点耗尽的最坏情形），见 3.17。
- `BenchmarkPlayerEquipmentSnapshot`：装备快照刷新（会话读循环每收到一个数据包
  刷新一次，用于 Set Equipment 变更检测）≈126 ns/op、零分配；按每玩家 ~40 包/s
  与 100 玩家折算约 0.5 ms/s（见 3.19）。
- `BenchmarkCollides` / `BenchmarkClipMove`：单个实体碰撞盒的相交检测与
  单轴扫掠裁剪（普通地表），见 3.17。

推算（基于上表，仅供规划参考）：视距 10 进入世界需发送 21×21＝441 个区块，
按编码 49 µs/区块计算约 22 ms 纯编码时间（不含地形生成与网络 IO）。

### 2.6 群系采样缓存紧凑化（2026-12-04）

`BiomeSource` 的缓存键从 24 字节的 `struct{x,y,z int}` 改为 8 字节
`uint64` 打包坐标，缓存值从 `string` 改为参数点索引 `uint16`；末地仍使用
独立字符串缓存。`BenchmarkWorldPrefetch49` 冷加载时间保持约 5.1–5.3 秒，
`-benchmem` 分配量从约 1.25 GB 降到约 1.18 GB。

### 2.7 全维度并发区块吞吐与内存（2026-12-04）

验证目标：

```text
全维度区块生成 > 8 区块/s
服务器 Working Set < 500 MiB
```

场景：Windows amd64，固定种子 4321，全新世界，视距 10，每维度 4 个
`gmcsload` 客户端，共 12 客户端；下界/末地客户端进入世界后发送
`/dimension the_nether` / `/dimension the_end`，随机漫游 20 秒。

| 维度 | ChunkData | 运行时间 | 吞吐 | 备注 |
| --- | ---: | ---: | ---: | --- |
| 主世界 | 279 | 20 s | ≈14.0 区块/s | 4 客户端 |
| 下界 | 276 | 20 s | ≈13.8 区块/s | 4 客户端，切换维度 |
| 末地 | 282 | 20 s | ≈14.1 区块/s | 4 客户端，切换维度 |
| **合计** | **837** | **20 s** | **≈41.9 区块/s** | 12 客户端并发 |

进程 Working Set 峰值：**321,384,448 B ≈ 306.5 MiB**；结束时约 307 MiB。

本次优化：

- 无玩家维度宽限从 30 s 缩短到 5 s，避免跨维度切换时旧维度区块长期占用内存。
- 空闲维度释放区块后调用 `World.ReleaseCaches()`，清空生成器基础地形/地物缓存。
- 维度释放后调用 `debug.FreeOSMemory()`，把已释放堆页归还 OS。

复现命令（服务器 `view_distance=10`、`max_mobs=0`、离线模式）：

```bash
./gmcs -config gmcs.json -listen 127.0.0.1:25567
./gmcsload -addr 127.0.0.1:25567 -players 4 -prefix Ow     -duration 20s ... 
./gmcsload -addr 127.0.0.1:25567 -players 4 -prefix Nether -duration 20s ... -command '/dimension the_nether'
./gmcsload -addr 127.0.0.1:25567 -players 4 -prefix End    -duration 20s ... -command '/dimension the_end'
```

结论：本次实测满足 `>8 区块/s` 与 `<500 MiB` 目标。该数据是本地 loopback
压测；真实网络和长时间运行仍需单独复测。

### 2.8 区块冷加载（2026-12-04）

生产主世界 7×7 / 21×21 全新区块优先级预取，Windows i5-10210U、Go 1.27，
16 GiB 内存；数字是单次手工测量，受 CPU 温度和系统负载影响。

| 场景 | 优化前 | 优化后 | 变化 |
| --- | ---: | ---: | ---: |
| 7×7 全新区块 | ≈13.5 s | ≈4.6–4.8 s | 约 -65% |
| 21×21 全新区块 | ≈107.7 s | ≈38.3 s | 约 -64% |

本次改动：

- 异步预生成 worker 从 2 提到 3；`genSem` 从 1 提到 3，允许三个完整区块
  生成会话并行。
- 基础地形缓存从 FIFO 28 块改为 **LRU 160 块**，避免 5×5 地物邻域在扫动
  时反复重算；正在生成的条目不会被淘汰。
- 基础地形缓存改为 **调色板 + uint16 下标** 的紧凑快照；需要执行地物的中心
  区块才展开成完整 `GeneratedChunk`。缓存容量保持 128，但常驻内存大幅下降。
- 地物邻域基础地形预取 worker 从 2 提到 4；3×3 地物结果并行 worker 从 2
  提到 3。
- 密集插值网格索引使用行/平面步长；地物 `featureWorld` 的 3×3 邻域从
  map 改成固定数组。

21×21 测试进程 heap 约 273 MiB，sys 约 349 MiB；对比完整缓存方案约
320 MiB heap/501 MiB sys，紧凑快照在保留 160 块 LRU 的同时降低了常驻
内存。空闲释放阶段会调用 `ClearCaches` 清空基础地形与地物缓存。复现基准：

```bash
go test ./internal/world -run '^$' -bench BenchmarkWorldPrefetch49 -benchtime=1x
```

实际服务端验证（`cmd/gmcsload`，无 UI 客户端，view distance 10）：

| 场景 | 时间 | ChunkData | 吞吐 | 进程 Working Set 峰值 |
| --- | ---: | ---: | ---: | ---: |
| 4 客户端随机漫游 | 30 s | 545 | ≈18.2 区块/s | ≈386 MiB |

测试命令：

```bash
go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 4   -duration 30s -move-interval 50ms -random-move -move-radius 512   -sprint -speed 5.6
```

### 2.9 全维度并发复测与头部旋转优化（2026-12-05）

场景与 2.2.1 相同，但运行 30 秒，代码为 `f43b8b7`：

| 维度 | ChunkData | 运行时间 | 吞吐 |
| --- | ---: | ---: | ---: |
| 主世界 | 425 | 30 s | ≈14.2 区块/s |
| 下界 | 424 | 30 s | ≈14.1 区块/s |
| 末地 | 421 | 30 s | ≈14.0 区块/s |
| **合计** | **1,270** | **30 s** | **≈42.3 区块/s** |

进程 Working Set 峰值：**410,619,904 B ≈ 391.6 MiB**；12/12 客户端进入世界
成功，无 ERROR 日志。

本次优化：

- `broadcastPlayerMove` 不再每个位置包都补发 `Entity Head Rotation`；只在
  偏航角变化时发送。位置同步包已携带身体朝向，直走时头部朝向不变。
- 实测每个维度 `EntityHeadRotation` 从约 11,200 个降到 0，实体广播包总量
  明显下降，区块吞吐和峰值内存保持在同一量级。

结论：仍满足 `>8 区块/s` 与 `<500 MiB`。

### 2.10 默认 400 MiB 内存上限与三维度复测（2026-12-05）

为满足“区块生成吞吐 > 8/s、常驻内存 < 500 MiB”的目标，生产入口新增
`memory_limit_mib`（默认 400），在未显式设置 `GOMEMLIMIT` 时调用
`debug.SetMemoryLimit`。这是 Go 堆的软上限，不替代对象生命周期优化。

复测场景：Linux amd64，全新世界，种子 4321，视距 10，`max_mobs=0`，
12 个 `gmcsload` 客户端，4/4/4 分布到主世界、下界、末地，随机漫游 30 秒。

| 维度 | ChunkData | 运行时间 | 吞吐 |
| --- | ---: | ---: | ---: |
| 主世界 | 394 | 30 s | ≈13.1 区块/s |
| 下界 | 2,197 | 30 s | ≈73.2 区块/s |
| 末地 | 2,257 | 30 s | ≈75.2 区块/s |
| **合计** | **4,848** | **30 s** | **≈161.6 区块/s** |

进程峰值 RSS：**416,484 KiB ≈ 406.7 MiB**；12/12 客户端进入成功，ERROR 0。

结论：满足 `>8 区块/s` 与 `<500 MiB`。该压测为单机 loopback，真实网络 /
长时间运行仍需单独验证。

### 2.11 启动时自动内存模式（2026-12-07）

历史基准中的“默认 400 MiB”是引入 `memory_mode` 之前的固定值。当前
`memory_mode=auto`：启动时读取系统空闲内存，< 2 GiB → `low`、2–8 GiB →
`mid`、≥ 8 GiB → `high`（三档参数见 §2.1 与
[CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §1.1.1）。

下面的两档（low/high）实现与 A/B 数据属于本节的历史记录，**历史数据，当前
档位见 §2.1**：

| 条件（2026-12-07 两档实现） | 模式 | Go 软上限 | 预生成 worker | 预取队列 |
| --- | --- | ---: | ---: | ---: |
| 空闲 ≥ 2 GiB | high | 3584 MiB | 最多 4（不超过 GOMAXPROCS） | 8192 |
| 空闲 < 2 GiB / 检测失败 | low | 400 MiB | 最多 3（原默认） | 4096 |

当时 high 模式同时把基础地形 LRU 从 160 扩大到 512、地物结果缓存从 32 扩大到
96、prepared 区块缓存从 16 扩大到 32；它不改变视距、tick 频率、密度/雕刻器/
地物算法或方块结果。优先级（`GOMEMLIMIT` > `memory_limit_mib` > 模式默认）、
显式 `memory_mode` 的影响与内存探针细节见
[CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §1.1.1。

参考 A/B（49 个冷区块，`-benchtime=1x`，单次结果仅用于方向判断）：

| 环境 | 维度 | low chunks/s | high chunks/s | 变化 |
| --- | --- | ---: | ---: | ---: |
| Windows i5-10210U | 主世界 | 7.37 | 8.65 | +17% |
| Windows i5-10210U | 下界 | 22.59 | 27.63 | +22% |
| Windows i5-10210U | 末地 | 70.79 | 76.63 | +8% |
| mi i5-8250U | 主世界 | 11.52–11.64 | 11.10–11.39 | 约 −2%（噪声范围） |
| mi i5-8250U | 下界 | 28.79–29.09 | 32.91–33.03 | +13% |
| mi i5-8250U | 末地 | 80.97–87.21 | 95.78–100.9 | +16% |

主世界额外 worker 收益被内部地物并行抵消，因此 high 不增加内部 3×3/5×5
worker；下界/末地收益更明显。低内存路径仍是 `>8 区块/s、RSS<500 MiB` 的
已验证基线；high 路径尚未在真实 4 GiB 满载机器上做长时间 soak，不能把
3.5 GiB 软上限当成 RSS 保证。

### 2.12 地图存储算法（v13）

#### 运行时 section 存储

`internal/world/section.go` 不为每个方块分配对象，也不使用固定的 8 KiB
`[]uint16`：

- **单值（bits=0）**：整个 16³ section 是同一种方块，零数组分配；
- **调色板 + 位流（bits=1/2/4/8）**：只保存用到的方块状态，索引按 1/2/4/8
  位紧密打包到 `[]uint64`；
- **直接存储（bits=16）**：调色板超过 256 项时存全局状态 ID。

位宽只在调色板容量不足时增长；8 位满时先清理未使用调色板项，避免无谓升级。
方块修改增量维护非空气计数，网络编码与磁盘编码都直接读取该表示。

#### 区域文件（`.mca`）布局

`internal/world/storage.go` 使用与原版区域文件兼容的外层布局：

```text
r.<regionX>.<regionZ>.mca
├─ 4 KiB 位置表     1024 × (24-bit 扇区偏移 + 8-bit 扇区数)
├─ 4 KiB 时间戳表   1024 × Unix 秒
└─ 4 KiB 对齐的区块负载（zlib，压缩类型 2）
```

- 只读取目标槽位的位置表项和对应扇区，不整区解压；
- 保存采用 **copy-on-write + sidecar 日志**：新负载写入旧头部未引用的空闲
  扇区或文件末尾，完整新头部/写入列表/最终大小先写入 `.journal`（临时文件 +
  fsync + rename），再按“数据 → 头部 → truncate”修改区域文件，最后删除日志；
- 崩溃后若日志存在，下次读取/保存先幂等重放；旧头部在提交前仍指向旧扇区，
  因此不会读到半写数据；
- 旧槽位释放的扇区会在后续保存中优先复用；提交后若最大已用扇区下降，
  文件会被 truncate 回收尾部空间；
- 不同区域文件最多 4 路并行重写（`maxConcurrentRegionSaves`），同一区域
  的读写用分片锁串行化；
- 区域文件句柄有 32 项 LRU 缓存，引用计数保证淘汰/替换时不关闭正在读取的
  句柄，空闲释放会真正关闭 fd 而不是等待 GC。

#### GMCS 区块负载 v13

```text
"GMCS" | version=13 u16 | x i32 | z i32
24 × section:
  flags u8（bit0 = 有方块）| biome u16
  if flags&1:
    bits u8
      bits=0 : state uvarint（单值）
      bits≤8 : paletteCount uvarint
               paletteCount × state uvarint
               ceil(4096 × bits / 64) × u64（小端连续位流）
      bits=16: ceil(4096 × 16 / 64) × u64
16 × u16 群系网格（4×4 列，32 B）
blockEntityCount uvarint | 方块实体数据
```

调色板条目使用 uvarint；单值 section 不写位流；v1–v12 旧地图仍可读取。
zlib 使用标准库默认级别，复用 writer/buffer 对象池，优先稳定压缩率。

#### 原版 Anvil 转换

`tools/mapconvert` 只转换区块，不复制完整存档：

1. 读取 Anvil 位置表/扇区，按 gzip、zlib 或未压缩类型解压；
2. 解析 NBT，读取 `sections[].block_states` 与 `biomes` 调色板容器；
3. 将方块状态映射到 gmcs 注册表 ID，写入 `world.Chunk`；
4. 写回时用 gmcs v13 编码 + zlib，并通过 `world.SavePayloads` 合并区域文件；
5. 反向转换按 Anvil 调色板容器写回 `block_states`、`biomes` 和基础方块实体。

未转换：`level.dat`、POI、实体、玩家数据、结构引用、3D 群系、光照和完整
物品 NBT 组件。详细字段与目录规则见 [`MAP_CONVERT.md`](MAP_CONVERT.md)。

### 2.13 世界生成器深度优化与官方 1.21.11 区块生成对照（2026-12-15，最新）

> 本节在合并至 `639541f`（地物顺序与结构起点对齐）后的最终代码上实测；
> 优化明细与剖面依据见 [§3.83](#383-世界生成器深度优化2026-12-15)。

#### 环境与口径

- 机器：Linux amd64，13th Gen Intel(R) Core(TM) i7-13700HX（24 逻辑核），Go 1.27.1；
- 官方参考：Minecraft Java Edition 1.21.11（`net.minecraft.server.Main --nogui`），
  OpenJDK 25，`-Xms2G -Xmx4G`，`level-seed=4321`、`generate-structures=true`、
  `online-mode=false`、`view-distance=10`、`simulation-distance=10`、
  `max-tick-time=-1`；使用热 JIT 后的 `forceload add` + `save-all flush` 计时；
- gmcs：同机、同种子 `4321`、默认开启结构（`structuresEnabled=true`）；
  微基准使用 `-benchtime=30x -count=3` 取中位数，区块冷预取（49 / 256 块）为
  `-benchtime=1x` 单次观测（受笔记本睿频波动影响）。

复现命令：

```bash
go test ./internal/world/vanilla -run '^$' \
  -bench 'BenchmarkBiomeTreeQuery|BenchmarkGenerateBaseChunk$|BenchmarkGenerateChunkSequential$|BenchmarkGenerateChunkSequentialNoStructures$' \
  -benchtime=30x -count=3 -benchmem

go test ./internal/world -run '^$' \
  -bench 'BenchmarkWorldPrefetchDimensions|BenchmarkWorldPrefetchHighPerformance|BenchmarkWorldPrefetch256' \
  -benchtime=1x -benchmem
```

#### 与官方 1.21.11 区块生成吞吐对照（主世界、seed 4321、开启结构）

| 场景 | 官方 1.21.11（热 JIT） | gmcs 改动前（同机） | gmcs 改动后（Low 档） | gmcs 改动后（High 档） |
| --- | ---: | ---: | ---: | ---: |
| 16×16（256 区块 + Flush，坐标 `100..115`） | 7,339 ms（34.9 chunks/s） | 未取得 | **2,850 ms（89.8 chunks/s）** | **1,197 ms（213.7 chunks/s）** |
| 其中纯生成耗时（不含 Flush） | 未取得 | 未取得 | 2,742 ms | 1,084 ms |
| 7×7（49 区块冷生成） | 2,654 ms（18.5 chunks/s，含 save） | 3,040 ms（16.1 chunks/s，Low）<br>865 ms（56.6 chunks/s，High） | **405 ms（120.9 chunks/s）** | **212 ms（230.2 chunks/s）** |

#### 微基准与全维度 7×7 预取（同机前后对照）

| Benchmark | 改动前 | 改动后 | 内存 / 分配变化 |
| --- | ---: | ---: | --- |
| `BenchmarkGenerateChunkSequential`（30x 中位数） | 127.76 ms/op | **18.76 ms/op**（18.44–19.55 ms） | 21.98 MB → **5.14 MB/op**（−76.6%），9,051 → **3,304 allocs** |
| `BenchmarkGenerateChunkSequentialNoStructures`（30x 中位数） | 63.01 ms/op | **17.90 ms/op**（17.89–18.82 ms） | 15.14 MB → **5.26 MB/op**（−65.3%） |
| `BenchmarkGenerateBaseChunk`（30x 中位数） | 20.66 ms/op | **6.27 ms/op**（6.07–6.32 ms） | 2.63 MB → **359 KB/op**（−86.4%） |
| `BenchmarkBiomeTreeQuery/tree`（纯随机 6D 点，中位数） | 10,354 ns/op | **1,208 ns/op**（1,159–2,847 ns） | 0 B/op，0 allocs |
| `BenchmarkWorldPrefetchDimensions/overworld`（49 块，Low） | 3,040 ms（16.1 chunks/s） | **405 ms（120.9 chunks/s）** | 819 MB → **205 MB**，2.26M → **193k allocs** |
| `BenchmarkWorldPrefetchHighPerformance/overworld`（49 块，High） | 865 ms（56.6 chunks/s） | **212 ms（230.2 chunks/s）** | 535 MB → **159 MB**，2.08M → **104k allocs** |
| `BenchmarkWorldPrefetchDimensions/nether`（49 块，Low） | 501 ms（97.8 chunks/s） | **375 ms（130.5 chunks/s）** | 632 MB → **327 MB** |
| `BenchmarkWorldPrefetchHighPerformance/nether`（49 块，High） | 未取得 | **171 ms（285.5 chunks/s）** | 204 MB |
| `BenchmarkWorldPrefetchDimensions/end`（49 块，Low） | 205 ms（238.9 chunks/s） | **127 ms（385.5 chunks/s）** | 84.7 MB → **64.5 MB** |
| `BenchmarkWorldPrefetchHighPerformance/end`（49 块，High） | 未取得 | **57 ms（854.5 chunks/s）** | 60.7 MB |

说明与限制：

- 官方 1.21.11 的 `forceload 16×16 + save-all flush` 同时生成周围边界
  proto-chunk 并以 Anvil NBT 格式写盘，而 `BenchmarkWorldPrefetch256` 使用
  gmcs 的 5×5 基础地形 / 3×3 地物邻域与 v13 `.mca` 存储格式；两者端到端
  口径接近但磁盘格式与边界阶段不完全等价。
- 49 / 256 块预取为单次 `-benchtime=1x` 观测，受 CPU 睿频与系统负载影响，
  仅用于同机量级对比；本轮未重跑 100/300 人 loopback 压测。

### 2.14 当前代码固定入口基线（2026-12-20，单次复测）

> 本节是 2026-12-20 对当前代码基线 `24be89bd` 的复测，**`-count=1` 单次观测**，
> 不是稳定基准；不能与 §2.1/§2.13 的中位数或官方同机对照直接做严格 A/B。
> 记录目的：给后续优化一个当前代码的可复现起点。

环境：Linux amd64，12th Gen Intel(R) Core(TM) i7-12700F（20 逻辑核），
Go 1.27.5，`internal` 包未启用 PGO。

命令与结果：

```bash
bash scripts/bench-baseline.sh 1
```

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkGenerateChunkWarm` | 12,763,082（12.76 ms） | 3,400,111 | 16,190 |
| `BenchmarkGenerateChunk` | 18,124,683（18.12 ms） | 7,078,360 | 22,828 |
| `BenchmarkEncodeChunkPayload` | 9,789（9.79 µs） | 106,496 | 1 |
| `BenchmarkSaveChunkPayload` | 24,297（24.30 µs） | 31,805 | 45 |
| `BenchmarkLoadChunkPayload` | 20,232（20.23 µs） | 43,601 | 17 |
| `BenchmarkServerTick` | 66,337（66.34 µs） | 168 | 2 |
| `BenchmarkServerTickManyPlayers` | 207,076（207.08 µs） | 3,458 | 26 |
| `BenchmarkEntityTracking` | 1,792（1.79 µs） | 0 | 0 |

世界生成专项（`-benchtime=20x -count=1`，与 §2.1 使用相同 benchmark 名称）：

```bash
go test ./internal/world/vanilla -run '^$' \
  -bench 'BenchmarkGenerateChunkSequential$|BenchmarkGenerateBaseChunk$|BenchmarkBiomeTreeQuery$' \
  -benchtime=20x -benchmem -count=1
```

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkGenerateChunkSequential` | 41,901,824（41.90 ms） | 29,407,843 | 21,736 |
| `BenchmarkGenerateBaseChunk` | 5,065,986（5.07 ms） | 365,255 | 620 |
| `BenchmarkBiomeTreeQuery/tree` | 1,310（1.31 µs） | 0 | 0 |
| `BenchmarkBiomeTreeQuery/linear` | 48,694（48.69 µs） | 0 | 0 |

说明：`BenchmarkGenerateChunkSequential` 的当前单次值（41.9 ms / 29.4 MB /
21,736 allocs）明显高于 §2.13 记录的 2026-12-15 中位数（18.76 ms / 5.14 MB /
3,304 allocs）。两者之间包含 B3 树木/装饰器语义对齐及后续地物实现变化；
本轮未做定位或回归归因，不能直接断言为性能回退或改进，也不能把 2026-12-15
数字当作 2026-12-20 当前代码值。后续性能改动应以同一 benchmark 的前后同条件
对照为准。

## 3. 优化记录（历史）

本节按时间顺序记录每次性能相关改动的动机、环境、前后数字与限制。
数字反映当时版本，不能与第 2 节混用。编号用于外部引用，字母后缀表示
同一批次追加的独立记录。

### 完整条目索引

| 编号 | 记录 |
| --- | --- |
| [3.1](#31-区块编码重构c58bd09当时实测) | 区块编码重构（c58bd09，当时实测） |
| [3.2](#32-内存与热路径优化fbf619a实测) | 内存与热路径优化（fbf619a，实测） |
| [3.3](#33-构建优化pgo-与产物体积502ce61数据复测于最新代码) | 构建优化：PGO 与产物体积（502ce61，数据复测于最新代码） |
| [3.4](#34-区块缓存内存卸载d49dd70手工测量) | 区块缓存内存卸载（d49dd70，手工测量） |
| [3.5](#35-区块-heightmapa59a859实测) | 区块 heightmap（a59a859，实测） |
| [3.6](#36-掉落物实体与区块批量本批) | 掉落物实体与区块批量（本批） |
| [3.7](#37-单机负载压测gmcsload单次实测) | 单机负载压测（gmcsload，单次实测） |
| [3.8](#38-区块紧凑存储与存储管线本批实测) | 区块紧凑存储与存储管线（本批，实测） |
| [3.9](#39-移动广播零分配本批实测) | 移动广播零分配（本批，实测） |
| [3.10](#310-碰撞形状查询本批实测) | 碰撞形状查询（本批，实测） |
| [3.11](#311-地形群系生成与形状级掉落物碰撞本批实测) | 地形/群系生成与形状级掉落物碰撞（本批，实测） |
| [3.12](#312-多玩家共享内存与帧缓存本批50-玩家实测) | 多玩家共享内存与帧缓存（本批，50 玩家实测） |
| [3.13](#313-地形维度批次与异步预生成本批实测) | 地形/维度批次与异步预生成（本批，实测） |
| [3.14](#314-生物-a-寻路与移动成本本批实测) | 生物 A* 寻路与移动成本（本批，实测） |
| [3.15](#315-压力板与实体进入方块扫描本批实测) | 压力板与实体进入方块扫描（本批，实测） |
| [3.16](#316-漏斗传输的注册与-tick-成本本批实测) | 漏斗传输的注册与 Tick 成本（本批，实测） |
| [3.17](#317-tick-热路径寻路列读取切片复用与合并索引本批实测) | Tick 热路径：寻路、列读取、切片复用与合并索引（本批，实测） |
| [3.18](#318-复测100-玩家-loopback-负载与稳定性本批实测) | 复测：100 玩家 loopback 负载与稳定性（本批，实测） |
| [3.19](#319-玩家装备同步的成本本批实测) | 玩家装备同步的成本（本批，实测） |
| [3.20](#320-火焰蔓延的成本本批实测) | 火焰蔓延的成本（本批，实测） |
| [3.21](#321-生物环境燃烧的成本本批实测) | 生物环境燃烧的成本（本批，实测） |
| [3.22](#322-水流推动掉落物的成本本批实测) | 水流推动掉落物的成本（本批，实测） |
| [3.23](#323-实体跟踪-tick-的成本本批实测) | 实体跟踪 Tick 的成本（本批，实测） |
| [3.24](#324-掉落物物理对齐与环境判定改造的成本本批实测) | 掉落物物理对齐与环境判定改造的成本（本批，实测） |
| [3.25](#325-注册表热路径玩家状态原子化与写批处理本批基准-loopback-压测) | 注册表热路径、玩家状态原子化与写批处理（本批，基准 + loopback 压测） |
| [3.26](#326-内存装载释放预加载与并发编码合并本批压测实测) | 内存装载/释放、预加载与并发编码合并（本批，压测实测） |
| [3.27](#327-护甲附魔数值效果与掉落表本批实测) | 护甲/附魔数值效果与掉落表（本批，实测） |
| [3.28](#328-玩家弓与盾牌本批实测) | 玩家弓与盾牌（本批，实测） |
| [3.29](#329-耐久原子化快捷栏槽位持久化与箭矢扫掠基准本批实测) | 耐久原子化、快捷栏槽位持久化与箭矢扫掠基准（本批，实测） |
| [3.30](#330-环境状态原子化与持久化本批实测) | 环境状态原子化与持久化（本批，实测） |
| [3.31](#331-作物掉落表本批实测) | 作物掉落表（本批，实测） |
| [3.32](#332-剩余植物掉落与双格植物判定本批) | 剩余植物掉落与双格植物判定（本批） |
| [3.33](#333-农业随机刻本批实测) | 农业随机刻（本批，实测） |
| [3.34](#334-放置形态农业可开合方块批次后的复测) | 放置形态/农业/可开合方块批次后的复测 |
| [3.35](#335-天气系统本批实测) | 天气系统（本批，实测） |
| [3.36](#336-地形观感批次本批实测) | 地形观感批次（本批，实测） |
| [3.37](#337-死亡界面与雷暴闪电本批实测) | 死亡界面与雷暴闪电（本批，实测） |
| [3.38](#338-原版噪声perlinnormalnoise采样开销基线本批实测) | 原版噪声（Perlin/NormalNoise）采样开销基线（本批，实测） |
| [3.39](#339-旧版混合噪声old_blended_noise采样开销本批实测) | 旧版混合噪声（old_blended_noise）采样开销（本批，实测） |
| [3.40](#340-区块级密度填充本批实测-profile) | 区块级密度填充（本批，实测 + profile） |
| [3.41](#341-含水层逐方块判定本批实测) | 含水层逐方块判定（本批，实测） |
| [3.42](#342-完整区块生成密度-含水层-表面规则) | 完整区块生成（密度 + 含水层 + 表面规则） |
| [3.43](#343-官方服务端逐方块对拍正确性不是性能) | 官方服务端逐方块对拍（正确性，不是性能） |
| [3.44](#344-群系降水抽样本批实测) | 群系降水抽样（本批，实测） |
| [3.45](#345-原版生成器接线与雕刻器修正本批单次测量不是稳定基线) | 原版生成器接线与雕刻器修正（本批，单次测量，不是稳定基线） |
| [3.46](#346-featuresorter-与地表群系采样本批单次测量) | FeatureSorter 与地表群系采样（本批，单次测量） |
| [3.47](#347-原版结构地物对齐后的区块生成性能) | 原版结构/地物对齐后的区块生成性能 |
| [3.48](#348-区块生成缓存复用与登录分块发送2026-11-16实测) | 区块生成缓存复用与登录分块发送（2026-11-16，实测） |
| [3.49](#349-复杂树木放置器与真实-gmcsload-压测2026-11-16) | 复杂树木放置器与真实 gmcsload 压测（2026-11-16） |
| [3.50](#350-实际测试中的悬空方块与空闲内存释放修复2026-11-17) | 实际测试中的悬空方块与空闲内存释放修复（2026-11-17） |
| [3.51](#351-区块生成吞吐与预取优先级2026-11-18) | 区块生成吞吐与预取优先级（2026-11-18） |
| [3.52](#352-光照引擎2026-11-20) | 光照引擎（2026-11-20） |
| [3.53](#353-配方生物移动与结构处理器补全2026-11-20) | 配方、生物、移动与结构处理器补全（2026-11-20） |
| [3.54](#354-难度游戏规则与状态效果2026-11-21) | 难度、游戏规则与状态效果（2026-11-21） |
| [3.55](#355-吸收效果与落叶支撑修复) | 吸收效果与落叶支撑修复 |
| [3.56](#356-gmcsload-行为模拟扩展) | gmcsload 行为模拟扩展 |
| [3.57](#357-苍白花园树装饰器) | 苍白花园树装饰器 |
| [3.58](#358-异步会话写队列与安全加固) | 异步会话写队列与安全加固 |
| [3.59](#359-移动类状态效果) | 移动类状态效果 |
| [3.60](#360-官方逐状态光照数据2026-11-29) | 官方逐状态光照数据（2026-11-29） |
| [3.61](#361-光照玩法判定与海平面数据化2026-11-29) | 光照玩法判定与海平面数据化（2026-11-29） |
| [3.62](#362-配方书-craftingrequirements-与蜂蜜瓶) | 配方书 craftingRequirements 与蜂蜜瓶 |
| [3.63](#363-药箭配方与命中效果) | 药箭配方与命中效果 |
| [3.64](#364-区块生成-3×3-邻域并行2026-12-03实测) | 区块生成 3×3 邻域并行（2026-12-03，实测） |
| [3.65](#365-基础地形缓存与邻域预取2026-12-03实测) | 基础地形缓存与邻域预取（2026-12-03，实测） |
| [3.66](#366-地图boss-血条补全热路径优化2026-12-03实测) | 地图/Boss 血条/补全热路径优化（2026-12-03，实测） |
| [3.67](#367-实体跟踪集合索敌快照与密度节点数值化2026-12-05实测) | 实体跟踪集合、索敌快照与密度节点数值化（2026-12-05，实测） |
| [3.68](#368-共享-blendednoise-与随机属性-map-竞态修复2026-12-05实测) | 共享 BlendedNoise 与随机属性 map 竞态修复（2026-12-05，实测） |
| [3.68b](#368b-世界生成-legacy模糊群系修正的基准代价2026-12-07) | 世界生成 legacy/模糊群系修正的基准代价（2026-12-07） |
| [3.69](#369-2026-12-07-下界地物形状修正的-ab) | 2026-12-07 下界地物形状修正的 A/B |
| [3.70](#370-协议解压压缩帧与区域保存2026-12-07实测) | 协议解压、压缩帧与区域保存（2026-12-07，实测） |
| [3.70b](#370b-空闲服务器停止实体方块实体抖动2026-12-07) | 空闲服务器：停止实体/方块实体抖动（2026-12-07） |
| [3.70c](#370c-可观测性指标2026-12-07) | 可观测性指标（2026-12-07） |
| [3.70d](#370d-100-次重连与空闲回落2026-12-07观测) | 100 次重连与空闲回落（2026-12-07，观测） |
| [3.70e](#370e-tick-循环追帧2026-12-07) | tick 循环追帧（2026-12-07） |
| [3.71](#371-2026-12-08-世界生成递归实验回退历史) | 2026-12-08 世界生成递归实验回退（历史） |
| [3.72](#372-实体跟踪会员判定位图2026-12-09) | 实体跟踪会员判定位图（2026-12-09） |
| [3.73](#373-实体存活直接索引平方距离与稳定多人基准2026-12-09) | 实体存活直接索引、平方距离与稳定多人基准（2026-12-09） |
| [3.74](#374-空闲帧缓存清理2026-12-09) | 空闲帧缓存清理（2026-12-09） |
| [3.75](#375-区块流送服务端指标p0-22026-12-09) | 区块流送服务端指标（P0-2，2026-12-09） |
| [3.76](#376-结构默认开启的生成代价2026-12-10单次观测) | 结构默认开启的生成代价（2026-12-10，单次观测） |
| [3.77](#377-第三批遗留的-region-复用与-tick-批处理2026-12-10短测) | 第三批遗留的 region 复用与 tick 批处理（2026-12-10，短测） |
| [3.78](#378-300-玩家冷启动停顿随机刻与登录突发2026-12-11实测) | 300 玩家冷启动停顿、随机刻与登录突发（2026-12-11，实测） |
| [3.79](#379-高低配分离的第二轮算法优化2026-12-11) | 高/低配分离的第二轮算法优化（2026-12-11） |
| [3.80](#380-群系参数查询六维展开2026-12-12) | 群系参数查询六维展开（2026-12-12） |
| [3.80b](#380b-streamwriter-加密写缓冲复用2026-12-12) | StreamWriter 加密写缓冲复用（2026-12-12） |
| [3.81](#381-广播写聚合与秒级写截止时间2026-12-12) | 广播写聚合与秒级写截止时间（2026-12-12） |
| [3.82](#382-巡逻生成遵守-max_mobs02026-12-12) | 巡逻生成遵守 max_mobs=0（2026-12-12） |
| [3.83](#383-世界生成器深度优化2026-12-15) | 世界生成器深度优化（2026-12-15） |
| [3.84](#384-实体流体盒查询批量读取2026-12-24) | 实体流体盒查询批量读取（2026-12-24） |
| [3.85](#385-世界生成高度查询复用现有高度图2026-12-24) | 世界生成高度查询复用现有高度图（2026-12-24） |

### 3.1 区块编码重构（c58bd09，当时实测）

对 `EncodeChunkDataPacket` 做了一次针对热路径的重构，同机前后对比如下
（注：本小节为当时记录；其“优化后”数字已由后续 3.2 节进一步改进，
当前值见第 2 节）：

| 指标 | 优化前 | 优化后 | 变化 |
| --- | --- | --- | --- |
| 耗时 | 889.8 µs/op | 69.5 µs/op | ≈12.8× 更快 |
| 内存 | 281,218 B/op | 71,680 B/op | ≈3.9× 更少 |
| 分配次数 | 50 allocs/op | 4 allocs/op | 12.5× 更少 |

优化内容（协议格式与输出字节不变）：

1. **调色板构建去 map 化**：原实现为每个 section 构建 `map[uint16]int` 并生成与
   section 等长的中间索引数组（4096 × uint16）；新实现用栈上局部数组（≤256 条目）
   做线性查找，典型调色板 ≤16 种方块时查找开销远低于 map。
2. **内联紧密位流打包**：新增 `packIndirect` 直接把方块写进 long 数组，省掉中间索引
   数组；原 `packBits` 保留为测试参考实现，并由 `TestPackBitsRoundTrip`
   验证两者输出逐字节一致。
3. **包缓冲一次预分配**：`Chunk Data` 包当前按 128 KiB 预分配（区块数据 + 最多
   26 个 section 的天空光/方块光数组），消除 append 增长造成的反复拷贝。

正确性验证：`internal/world` 全部单元测试通过（含调色板/位流 round-trip 测试），
`go test -race ./...` 通过。

### 3.2 内存与热路径优化（fbf619a，实测）

来自 CPU/分配 profile 的三处热点与对应处理（同机会话内对比，`-count=6` 中位数；
本表为当时的同窗对照，最新快照见第 2 节——编码 ≈57.4 µs、压缩 ≈74.3 µs、Tick ≈8.1 µs）：

| 指标 | 优化前 | 优化后 | 变化 |
| --- | --- | --- | --- |
| 区块编码 `BenchmarkEncodeChunkDataPacket` | 67.5 µs/op；71,680 B/op（4 次） | 57.1 µs/op；6,150 B/op（3 次） | ≈ -15%；分配 ≈ -91% |
| 大包压缩发送 `BenchmarkWritePacketWithCompression` | 200.4 µs/op；1,076,443 B/op（20 次） | 75.7 µs/op；50 B/op（1 次） | ≈ -62%；分配 ≈ -99.99% |
| 服务器 Tick `BenchmarkServerTick`（32 生物） | 36.8 µs/op | 8.0 µs/op | ≈ -78% |

优化内容：

1. **协议压缩路径对象池**（internal/protocol/frame.go）：此前每个 ≥256 字节的包
   都新建 `zlib.Writer`（窗口与哈希表合计约 1 MB 分配）与两个缓冲；现在复用
   writer/buffer，并把帧分三次顺序写出，省去压缩数据的整段拷贝。
2. **区块发送缓冲复用**（internal/world/chunk.go、internal/server/chunks.go）：
   新增 `AppendChunkDataPacket`，会话流式发送区块时复用同一 64 KB 缓冲
   （写出同步，可安全覆盖）；section 数据暂存改用 `sync.Pool`。
3. **列高度缓存**（internal/world/chunk.go `Column`/`ColumnAt`、
   internal/server/entity.go）：此前生物每步移动要做 2 次×约 380 格的整列
   扫描（`TopBlock` + `TopSolidY`）；现在一次查询获得两者，结果按列缓存，
   `SetBlockState` 自动失效（内存开销：仅在被查询过的区块上约 1 KB/区块）。
4. **试过但回退**：直接追加的融合位流打包（`appendPackedIndirect`）实测比
   `packIndirect` 慢约 25%（寄存器内累积的循环依赖），按“不为微小分配
   牺牲 CPU”的原则保留原实现。

推算（仅供规划参考）：进入世界（视距 10，441 区块）的编码+压缩耗时
≈118 ms → ≈58 ms；每区块临时分配 ≈1.15 MB → ≈6 KB（整次进入
≈507 MB → ≈2.7 MB，显著降低 GC 压力）。

复现命令：

```bash
go test -count=6 -run '^$' -bench=BenchmarkEncodeChunkDataPacket ./internal/world -benchmem
go test -count=6 -run '^$' -bench=BenchmarkServerTick ./internal/server -benchmem
go test -count=3 -run '^$' -bench=BenchmarkWritePacketWithCompression -benchtime=2s ./internal/protocol -benchmem
```

### 3.3 构建优化：PGO 与产物体积（502ce61，数据复测于最新代码）

构建脚本（`scripts/build.sh`）的发布参数：

| 参数 | 作用 |
| --- | --- |
| `CGO_ENABLED=0` | 纯 Go 静态二进制，无系统库依赖 |
| `-trimpath` | 去除本机构建路径（可复现构建，略减小体积） |
| `-ldflags "-s -w -buildid="` | 剥离符号表与 DWARF、去除构建 ID |
| `-pgo=auto` | 自动使用 `cmd/gmcs/default.pgo`（随仓库提交的 PGO 配置） |

#### 产物体积（linux/amd64）

| 参数组合 | 体积 |
| --- | --- |
| `-trimpath -ldflags "-s -w"`（旧链接参数，PGO=off） | 7,794,848 B（7.43 MiB） |
| `-trimpath -ldflags "-s -w -buildid="`、`PGO=off` | 7,794,812 B |
| 新参数（含 PGO，旧 `default.pgo` 24,131 B） | 7,852,156 B（7.49 MiB，+0.74%） |

说明：剥离符号（`-s -w`）与 `-trimpath` 之前已在使用；`-buildid=` 对体积影响可忽略
（主要用于可复现构建），PGO 因内联/去虚拟化会小幅增加体积。需要最小体积时用
`PGO=off scripts/build.sh`。

#### PGO 前后 benchmark 对比

`cmd/gmcs/default.pgo` 由 `scripts/genpgo.sh` 从世界生成/编码、实体包、服务器
Tick 的 benchmark 采样并合并生成。2026-12-12 因近期世界生成/区块编码/会话
写路径变化重新采样，profile 从 86,685 B 增至 167,996 B；旧对照表保留为历史
数据，未按新 profile 全部重测。当前代码的旧对照如下（`-count=6` 中位数，
Go 1.27，i7-12700F）：

| Benchmark | `-pgo=off` | PGO | 变化 |
| --- | --- | --- | --- |
| `BenchmarkGenerateChunk` | ≈732 µs/op | ≈729 µs/op | ≈ -0.4% |
| `BenchmarkEncodeChunkDataPacket` | ≈63.0 µs/op | ≈61.1 µs/op | ≈ -3.1% |
| `BenchmarkEncodeEntityPositionSync` | ≈68.7 ns/op | ≈68.6 ns/op | ≈ -0.2%（噪声范围） |
| `BenchmarkEncodeAddEntity` | ≈104.3 ns/op | ≈99.0 ns/op | ≈ -5.1% |
| `BenchmarkServerTick`（32 生物） | ≈8.0 µs/op | ≈7.5 µs/op | ≈ -5.7% |

本次重新采样后的抽查（`-count=3`，同一台 i7-12700F，非严格 A/B）：
`BenchmarkEncodeAddEntity` 在 PGO 下约 31 ns/op（off 约 56 ns/op）；
`BenchmarkVanillaGeneratorChunk` 新 profile 中位数约 54.5 ms/op（旧 profile
约 56 ms/op，off 约 62 ms/op）；`BenchmarkServerTick` 约 66.1 µs/op
（旧 profile 约 66.7 µs/op）。世界生成基准的 allocs/op 在新 profile 下
上升到约 298k，不能据此单独宣称内存优化；300 玩家实际验收仍需重新跑。
结论：旧表收益约 0.2%–5.7%；`EncodeEntityPositionSync` 的 -0.2%（约 0.1 ns）在噪声
范围内。注：列高度缓存（3.2）消除了原先占 Tick 大半的整列扫描热点，Tick 的
PGO 增益从首次引入时的 ≈ -20.5%（当时热点仍在，见提交 502ce61）缩小到
≈ -5.7%；本轮 heightmap（3.5）引入后已重新生成 `default.pgo` 并复测；掉落物批次（3.6）
后再次重新采样（对照表数字仍为上一轮实测）。
以上为单机 micro-benchmark，不代表真实服务器吞吐；真实负载验证仍在计划中
（见第 4 节）。

#### 重新生成 PGO 配置

```bash
scripts/genpgo.sh                 # 默认 benchtime 1s
scripts/genpgo.sh --benchtime=3s  # 更长采样，数值更稳
```

建议在热路径代码明显变化或升级 Minecraft/协议版本后重新生成并提交。

复现 PGO 对比：

```bash
go test -count=6 -run '^$' -bench=. -pgo=off ./internal/world ./internal/protocol ./internal/server
go test -count=6 -run '^$' -bench=. -pgo=cmd/gmcs/default.pgo ./internal/world ./internal/protocol ./internal/server
```

### 3.4 区块缓存内存卸载（d49dd70，手工测量）

区块内存缓存过去只增不减：玩家跑图经过的每个区块都会常驻内存。现在服务器每
5 秒把距所有玩家都超过 `view_distance + 4` 的区块移出缓存（未保存的先写盘），
缓存大小只与“当前活跃区域 + 一个扫描周期内的移动距离”有关。

测量方法（默认跳过，避免依赖 GC 时序的测量进入常规测试）：

```bash
GMCS_MEM_DEMO=1 go test -count=1 -run TestChunkMemoryDemo -v ./internal/world/
```

一次实测（2026-10-05，紧凑存储上线后）：生成并缓存 40×40 = 1600 个区块后
`HeapAlloc ≈ 12.3 MiB`（约 7.9 KiB/区块）；调用卸载（保留中心 11×11 = 121
个区块）并 GC 后 `HeapAlloc ≈ 1.7 MiB`，即区块数据被真正回收（约 10.6 MiB 回落）。
紧凑存储之前的对应数字为 `≈111.9 MiB` / `≈9.2 MiB`（约 70 KiB/区块），
见 3.8。

注意：这一数字是单次手工测量，仅作量级参考；Go 运行时不保证把已回收的堆立即
归还操作系统，进程 RSS 可能下降较慢，但区块数据本身不再被引用。

### 3.5 区块 heightmap（a59a859，实测）

Chunk Data 包此前发送空 heightmaps；现在发送客户端渲染/光照所需的
WORLD_SURFACE（1）与 MOTION_BLOCKING（4）：9 位/列、每 long 7 个值、
37 个 long，两份共用同一份打包数据。本世界的方块非固体即流体，两者取值
一致（列最高非空气方块 y - WorldMinY + 1）。

编码开销（同一台机器交叉复测的 `-count=8` 中位数，Go 1.27，i7-12700F；
对比对象为引入 heightmap 前的提交 6cef070）：

| 指标 | 引入前 | 引入后 | 变化 |
| --- | --- | --- | --- |
| `BenchmarkEncodeChunkDataPacket` | ≈56.7 µs/op | ≈62.6 µs/op | ≈ +10.4% |
| 每区块分配 | 6,150 B/op（3 次） | 6,473 B/op（4 次） | +323 B |

说明：高度扫描逐列进行且不写列高度缓存（编码持读锁，写缓存需要写锁，保持
无状态避免锁升级）；按视距 10（441 区块）推算，整次进入世界的纯编码增量
约 +2.6 ms（≈25→28 ms），相对地形生成与网络 IO 可忽略。引入后已重新生成
`default.pgo`（见 3.3）。

### 3.6 掉落物实体与区块批量（本批）

本批新增掉落物系统（丢弃/拾取/物理/持久化）与区块批量协议，Tick 路径新增
`tickItems`（遍历掉落物：年龄与拾取延迟、重力与摩擦、合并扫描、拾取判定）。

- 新增 `BenchmarkItemTick`（128 个掉落物、无玩家）：≈9.5 µs/op、≈1 B/op、0 allocs/op
  （`-count=5` 中位数，含 `Server.tick()` 固定开销）。
- 批次后复测 `BenchmarkServerTick`（32 生物、无掉落物）：≈8.1 µs/op、
  ≈3,190 B/op、64 allocs/op，与 3.2 记录的 ≈8.0 µs/op、64 allocs/op 一致
  （单次运行波动约 ±3%，差异在噪声范围内）。
- 掉落物列表为空时 `tickItems` 仅一次 map 遍历，不产生分配。
- `cmd/gmcs/default.pgo` 已在本批后重新采样生成（采样包含新基准）。

### 3.7 单机负载压测（gmcsload，单次实测）

新增 `cmd/gmcsload`（离线模式模拟客户端：登录 → 配置 → 进入世界 → 持续移动）
与 `pprof_address` 诊断监听，并在本机（i7-12700F，Linux，loopback）做了一次
单机压测：**50 个并发客户端、20 秒、每客户端 4 格/秒水平移动**，服务器配置为
视距 6、无生物、无边界。命令：

```bash
go run ./cmd/gmcsload -addr 127.0.0.1:25599 -players 50 -duration 20s -ramp 20ms
```

实测结果（客户端侧统计 + `/proc/<pid>` 服务器侧计数）：

| 指标 | 实测值 |
| --- | --- |
| 成功进入世界 | 50/50（进入世界耗时：平均 1 ms、p95 2 ms、最长 2 ms） |
| 收包总数 / 流量 | 128,015 个包 / 506 MiB（约 517 KiB/s/客户端） |
| 包类型（数量） | EntityPositionSync 43.9%、EntityHeadRotation 43.9%、ChunkData 6.9%、PlayerInfoUpdate 2.0%、AddEntity 1.9% |
| 包类型（字节） | ChunkData 99.3%（其余包合计 <1%） |
| 服务器 CPU | 20 秒内 2.15 s CPU（约单核 11%） |
| 服务器内存 | VmRSS ≈ 78 MB（50 玩家在线） |

结论与局限：

- 流量几乎全部是区块流式发送（字节占 99.3%），压缩是主要 CPU 热点
（同一时段 CPU profile 中 `compress/flate` 约占 32% 采样、区块序列化约占
20%）；实体同步与头部朝向占包数 88% 但字节可忽略。
- 进入世界几乎瞬时（视距 6 共 169 区块），未出现登录风暴拥塞；此结论**不适用**于
更大的视距与更多并发（区块发送仍为同步批量，见已知限制）。
- 本数据为**单机 loopback** 结果，客户端与服务端共享同一台机器的 CPU/内存，
不代表真实网络环境；长期运行与更多玩家数已在本批补测（100 玩家 5 分钟，
见 3.13），真实客户端渲染仍未验证（仍见第 4 节）。
- 复跑（同一命令、当前构建含新 PGO）：117,349 个包 / 487 MiB、服务器 CPU 2.22 s/20 s、
VmRSS ≈ 74 MB（与上表差异在 ±10% 以内，属单次运行波动）。

### 3.8 区块紧凑存储与存储管线（本批，实测）

本轮针对“内存占用、释放与缓存”做了两处结构性优化。

**1. section 紧凑存储（internal/world/section.go）**

旧实现为每个已分配的 16×16×16 section 恒定分配 `4096 × uint16` = 8 KiB 数组；
种子地形单个区块约 9 个非空 section，即 ≈72 KiB，其中绝大多数位置是少数几种
方块（石头/泥土/水/空气）。新实现改为与原版同思想的“调色板 + 位流”：

- 全同方块（uniform）不分配数组（零值 = 全空气）；
- 1–4 种方块用 1–2 位索引（512 B–1 KiB/section）；
- 最多 256 种用 4–8 位；超过时退化为 16 位直接存储；
- 调色板满 256 项时先压缩掉历史未使用条目，仍放不下才升级到直接存储；
- 方块被全部挖空后回退为零值全空气（释放数组）。

磁盘格式**不变**（仍是每方块 2 字节的 v1 负载，兼容已有存档），网络协议
格式也不变。网络编码直接从紧凑存储按协议位宽重新打包（不再构建中间调色板/
索引数组），并对“所有位置同一种方块”的 section 走单值调色板（紧凑存储可能
保留历史未使用条目，不能只看位宽）。

**2. 存储管线（internal/world/storage.go、world.go）**

- 加载单个区块只读取目标槽位（`ReadAt`），不再把整个区域文件（最多 1024 个
  区块）全部解压进内存；
- 保存区域文件时，未更新的槽位按原始压缩数据原样复制（不解压、不重新压缩）；
- zlib 压缩器与缓冲区使用 `sync.Pool`（此前每个区块新建 writer，分配数百 KB）；
- 区块负载大小可精确计算，一次分配后按偏移写入（消除 append 增长反复拷贝）；
- 生成器改为生成期无锁写入（区块在 `World.Chunk` 锁内生成、尚未发布），
  消除了旧实现每个方块一次加解锁的开销。

**实测（同机 `-count=3` 中位数，Go 1.27，i7-12700F）**

| Benchmark | 优化前 | 优化后 | 变化 |
| --- | --- | --- | --- |
| `BenchmarkGenerateChunk` | 730 µs/op；72,766 B/op；18 allocs | 222 µs/op；9,444 B/op；33 allocs | 3.3× 更快；分配字节 7.7× 更少 |
| `BenchmarkEncodeChunkDataPacket` | 72.5 µs/op；72,108 B/op；5 allocs | 40.5 µs/op；65,870 B/op；1 alloc | 1.8× 更快 |
| `BenchmarkAppendChunkDataPacketReuse` | 61.9 µs/op；6,477 B/op；4 allocs | 30.3 µs/op；0 B/op；0 allocs | 2.0× 更快；零分配 |
| `BenchmarkEncodeChunkPayload` | 41.1 µs/op；315,264 B/op；9 allocs | 50.4 µs/op；81,920 B/op；1 alloc | 分配字节 3.8× 更少（展开紧凑存储略慢） |
| `BenchmarkEncodeCompressedChunkPayload` | 355 µs/op；1,393,123 B/op；29 allocs | 190 µs/op；125,678 B/op；3 allocs | 1.9× 更快；分配字节 11× 更少 |

> 注：`BenchmarkEncodeChunkDataPacket` 本轮加入了全局 sink（防止编译器把丢弃
> 结果的编码调用当作死代码消除），优化前列按同一加 sink 口径复测。

区块内存（`GMCS_MEM_DEMO=1`，1600 区块）：`HeapAlloc ≈ 111.9 MiB → ≈ 12.3 MiB`
（约 70 KiB/区块 → 约 7.9 KiB/区块）；卸载后 `9.2 MiB → 1.7 MiB`。

正确性验证：新增/更新测试包括 `TestSectionStorageSequence`（30 万次随机写入
对比参考模型，覆盖全部位宽增长与清空回退）、`TestAppendBlockStatesPacking`
（多种调色板规模 / 网络位宽的逐方块校验）、`TestSectionStorageUniformNetwork`
（单值调色板回归）、`TestChunkPayloadRoundTripSeeded`（种子地形逐方块编解码
校验）、`TestChunkStorageFootprint`（确定性内存回归断言：种子地形平均
<16 KiB/区块、超平坦 <4 KiB/区块）；`scripts/test.sh`（gofmt/build/vet/test/
race）全部通过。已按热路径变化重新生成 `cmd/gmcs/default.pgo`（24,131 B →
≈32 KB，本次 31,980 B），第 3.3 节 PGO 对照表未重测。

已知取舍：

- 紧凑存储的调色板是追加式的：方块类型被完全替换后条目可能残留。网络编码对
  全同 section 会退化为单值调色板；8 位满时会先压缩再升级直接存储，残留不会
  无界增长。
- 未压缩存储负载编码比旧实现略慢（需把紧凑存储展开为每方块 2 字节）；但生产
  保存路径是压缩编码，整条路径由 ≈396 µs/区块 降至 ≈240 µs/区块（1.65×）。

### 3.9 移动广播零分配（本批，实测）

pprof（`BenchmarkServerTick`，alloc_objects）显示 tick 分配的 ≈95% 来自
`EncodeEntityPositionSync`：从 nil slice 起 `append` 倍增扩容（每次 4 个分配、
120 B，每 tick 每移动生物一次）。

优化内容：

1. **编码预分配**：`EncodeAddEntity` / `EncodeEntityPositionSync` /
   `EncodeEntityDestroy` / 未压缩帧 payload 按固定布局精确预分配容量，
   消除倍增扩容（4 allocs → 1 allocs）。
2. **Append 变体 + 池缓冲**：新增 `AppendEntityPositionSync` /
   `AppendEntityHeadRotation`（追加到调用方缓冲）；`tickMobs` 与
   `broadcastPlayerMove` 的移动广播改用 `sync.Pool` 缓冲顺序复用
   （包写入是同步的（writePacket 持写锁完成），广播完成即归还），
   并把 `pendingMove` 从"已编码包"改为参数快照，广播时才编码。
3. **未压缩帧路径预分配**：`WritePacketWithCompression` 阈值下的
   payload 按 5+包长一次成型。

实测对比（同一机器，`-benchtime=300ms`）：

| Benchmark | Before | After | 变化 |
| --- | --- | --- | --- |
| `EncodeEntityPositionSync` | 66.96 ns/op，120 B，4 allocs | 6.68 ns/op，0 B，0 allocs | ≈10× 提速，零分配 |
| `EncodeAddEntity` | 102.4 ns/op，176 B，4 allocs | 53.7 ns/op，80 B，1 allocs | ≈1.9× 提速 |
| `ServerTick`（32 生物） | 7907 ns/op，3127 B，65 allocs | 6212 ns/op，1277 B，5 allocs | ≈1.27× 提速，分配 −92% |

正确性验证：`go test ./...`、`go test -race ./...` 全部通过
（含 `TestEncodeEntityMetadataSkinParts`、`TestMobCombatFlow` 等实体广播路径测试）。

已知取舍：

- 池缓冲在"构造→同步广播→归还"的顺序中复用同一 `[]byte`：若未来把网络写改为
  异步队列，必须先改为每包独立缓冲或引用计数，否则会破坏包内容。
- `BenchmarkEncodeAddEntity` 仍有 1 次分配（返回的包被持有跨多个玩家的同步写出）；
  进一步归零需要调用方传入缓冲，收益低于复杂度，未做。

### 3.10 碰撞形状查询（本批，实测）

本批引入方块碰撞形状表与共享 AABB 查询（`internal/world/collision.go`）：
玩家防穿墙/站立检测与掉落物逐轴移动从“点采样/0.05 步长近似”改为形状级
扫描裁剪（半砖/台阶/栅栏/门等非完整碰撞体参与碰撞）。

| 基准 | 结果 |
| --- | --- |
| `BenchmarkCollides`（玩家碰撞盒） | 151 ns/op，0 B/op，0 allocs/op |
| `BenchmarkClipMove`（逐轴扫描裁剪） | 294 ns/op，0 B/op，0 allocs/op |
| `BenchmarkServerTick`（32 生物，复测） | 6335 ns/op，1277 B/op，5 allocs/op（与 3.9 基本持平） |

正确性验证：`go test ./...`、`go test -race ./...` 全部通过
（含新增 `internal/world/collision_test.go`、`internal/registry/block_shapes_test.go`）。

### 3.11 地形/群系生成与形状级掉落物碰撞（本批，实测）

本批重写地形生成（大陆度/山脊/丘陵/细节噪声 + 群系与植被）并修复
`ChunkLoaded` 坐标语义（掉落物在非原点区块被误判未加载而冻结）。

| 基准 | 变化 |
| --- | --- |
| `BenchmarkGenerateChunk` | 213 → 231 µs/op，9.5 → 9.7 KB/op（多一层群系/装饰，约 +8%） |
| `BenchmarkCollides` | 153 ns/op，0 alloc（与 3.10 持平） |
| `BenchmarkItemTick`（128 掉落物） | ≈9.5 µs → ≈75 µs/op（形状级碰撞替换步进近似；
  绝对成本仍 <0.2% CPU（128 掉落物 × 20 TPS ≈ 1.5 ms/s），暂不做微优化） |
| `BenchmarkServerTick`（32 生物） | ≈5.0 µs/op（地形内容不同，与 3.9/3.10 同量级） |

已知取舍：碰撞查询每次按格取区块（w.Chunk + chunk.RLock），比点采样多锁开销；
如未来掉落物规模显著增大，可改为按区块批量查询摊薄锁成本（当前收益低于复杂度）。

### 3.12 多玩家共享内存与帧缓存（本批，50 玩家实测）

本批针对多玩家场景做共享/复用优化（gmcsload 50 玩家、视距 10、20 秒、
同种子同配置对比，均为单机 loopback 实测）：

- **共享压缩帧**：区块数据包压缩一次后跨连接共享（`protocol.CompressPacketFrame`），
  免去逐玩家重复编码与 zlib 压缩；配置阶段的注册表/标签包同样预构造共享。
- **区块包缓存**：2048 项 LRU（压缩帧约 0.5–2 KiB/项），按 `*Chunk` 指针 +
  修改计数（revision）失效；编码缓冲走 sync.Pool。同区域多玩家近 100% 命中
  （单元测试断言每区块只编码一次）。
- **保存编码移出世界锁**：Flush 先快照脏区块列表再在锁外压缩，避免保存
  阻塞方块查询/移动碰撞；区域文件句柄 LRU 缓存（32 个）省去反复 open/close。
- **安全限流**：会话级令牌桶（聊天/命令 2/s、移动 60/s、交互 50/s，含突发），
  防止单客户端包洪泛放大广播成本。

| 指标（50 玩家 20s） | 优化前 | 优化后 | 变化 |
| --- | --- | --- | --- |
| 服务器峰值内存 VmHWM | 60.5 MB | 44.5 MB | −26% |
| 常驻内存 VmRSS | 60.5 MB | 37.7 MB | −38% |
| 进程 CPU 时间 | 4.41 s | 1.41 s | −68% |
| `BenchmarkChunkPacketCacheHit` | 27 µs/op（每次编码+压缩） | 23 ns/op 0 alloc | ≈1100× |

正确性验证：`go test ./...`、`go test -race ./...` 全部通过（新增缓存共享/失效、
命中率、限流与注册表共享测试）。

### 3.13 地形/维度批次与异步预生成（本批，实测）

本批大幅扩展了游戏内容（洞穴/矿物/24 群系/河流/深板岩、下界与末地、四种生物、
红石、命令与日志），因此分为“内容量驱动的变化”与“结构性优化”两类记录。

**1. 异步区块预生成（internal/world）**

进入世界/跨区块发送前，`syncChunks` 先把待发送区块坐标交给预生成队列：

- 8 个 worker（当时上限为 `AsyncPrefetchWorkers`，受 GOMAXPROCS 限制；历史数值，
  当前按档位为 `min(CPU/2, 3/4/8)`，见 [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §1.1.1）；
- 请求去重：同一坐标只排队/生成一次（`pending map[ChunkPos]*chunkFuture`）；
- 主流程对每个区块等待 future 后取回，异步与同步生成结果逐格一致（有单测断言）；
- `Close` 会解析悬挂请求，避免关闭时等待死锁。

效果：区块生成从发送临界路径旁移（并发填满多核），首次进入大地形世界
不再串行等待；50/100 玩家压测中进入世界耗时保持 1 ms（p95 1 ms）。

**2. 区块编码快路径（内容量增长后的回归修复）**

洞穴/矿物/深板岩使用大量新方块状态，调色板变深、位宽变大。编码器新增快路径：
当 section 存储位宽与网络位宽一致且 64%bits == 0 时直接按 word 复制，
避免逐格 unpack→pack（此时编码输出从 158 KB 量级回到 ≈82 µs/op、2 allocs/op）。

**3. 单机压测（loopback，视距默认 10）**

| 场景 | CPU 时间 | VmHWM | VmRSS | 流量 | 收包 |
| --- | --- | --- | --- | --- | --- |
| 优化前基线 50 玩家 60 s（旧地形） | 3.47 s | 55.4 MB | 44.9 MB | 1353.9 MiB | 885,737 |
| 本批 50 玩家 60 s | 4.05 s | 59.6 MB | 59.6 MB | 1614.6 MiB | 933,109 |
| 本批 100 玩家 5 分钟 | 88.6 s | 63.0 MB | 56.1 MB | 4050.5 MiB | 32,871,919 |

说明：

- 50 玩家场景流量 +19%（区块内容变大，属内容量驱动）；CPU +17%（编码/压缩
  数据量变大 + 生物/红石 tick），内存 +7.6%（区块存储内容变多）。
- 100 玩家 5 分钟：全部 100 个客户端成功进入世界（平均 1 ms、p95 1 ms），
  无失败断开；服务器平均 CPU ≈0.30 核（88.6 s / 300 s），峰值内存 63 MB，
  常驻 56 MB、线程 35；流量 4.0 GiB（约 13.8 MB/s）。
- 包类型（字节）：ChunkData 75.9%、EntityPositionSync 22.6%；包数上实体同步
  与头部朝向占 99%。
- 仍为单机 loopback（客户端与服务端共享 CPU/内存），不代表真实网络环境。

### 3.14 生物 A* 寻路与移动成本（本批，实测）

本批把“直线追击 + 被挡侧移”升级为 A* 地表寻路（`internal/world/pathfind.go`，
4 邻接、512 节点/48 格上限、上跳 1 格/下落 ≤3 格），并针对 Tick 成本做了两轮实测：

| 实现 | `BenchmarkServerTick`（32 生物） |
| --- | --- |
| 寻路前（直线 AI） | ≈6.3 µs/op（历史值，见 3.10） |
| 朴素 A*（每 10 tick 无条件重算） | 304.3 µs/op，155 KB/op，1784 allocs/op |
| 直线优先 + 路径跟随（最终） | 18.8 µs/op，8.6 KB/op，75 allocs/op |

优化手段（均有 pprof 依据，热点为 `FindPath` → `ColumnAt` 的区块锁与列查询）：

- **直线优先**：开阔地形先按旧方式直线移动，只有移动被挡住时才做 A*；
  墙后等受阻场景由路径接手。
- **路径跟随至完成**：路径不再按时间过期（时间过期 + 直线回退会造成障碍
  边缘的往返振荡，曾使绕墙测试失败）；目标移动超过 2 格才重算。
- **失败冷却**：搜索失败（不可达）后 `mobPathRefreshTicks` 内不重复搜索。

按 20 TPS 折算，32 只生物约 0.38 ms/s（<0.1% CPU）；受阻场景（绕墙测试）
在 1500 tick 内完成绕行。

### 3.15 压力板与实体进入方块扫描（本批，实测）

压力板要求“实体进入方块”检测（原版 `Entity.checkInsideBlocks`）：玩家移动、
生物/掉落物/经验球位置推进后都要扫描实体包围盒覆盖的方块。朴素实现
（逐格 `World.BlockAt` + map 查表）在 `BenchmarkServerTick`（32 只持续移动的
僵尸）使 Tick 从 20.1 µs 涨到 29.4 µs（pprof：`entityInsideBlocks` 占 26.9%，
其中 75% 在 `BlockAt`）。优化分三层，全部保持语义等价：

| 版本 | `BenchmarkServerTick` |
| --- | --- |
| 本批基线（无压力板扫描；stash 复测） | 20.1 µs/op，9.7 KB/op，89 allocs/op |
| 朴素扫描（逐格 `BlockAt` + map 过滤） | 29.4 µs/op，12.5 KB/op，86 allocs/op |
| 数组查表 + 复用已解析世界 | 26.5 µs/op，12.6 KB/op，77 allocs/op |
| 再叠加按列批量读取（最终） | 25.5 µs/op，13.1 KB/op，83 allocs/op |

- **状态数组查表**：压力板状态表（`plateStateTable`）额外构建一个
  `[65536]uint8` 过滤表（`plateStateFast`，64 KB 只读），热路径一次数组访问
  即可排除空气/石头等全部非压力板状态，省掉每格一次 map 查询。
- **复用已解析的世界**：`entityInsideBlocks` 接收调用方已解析的 `*world.World`
  （生物/掉落物/经验球/玩家都在自己的推进路径里已有世界指针），去掉每次扫描的
  `worldFor` 取世界开销。
- **按列批量读取**：世界层新增 `World.LoadedColumn` / `Chunk.CopyColumn`
  （区块只解析一次、加锁一次，一列连续 y 一次读完），扫描改为
  x→z→y 的列优先遍历；未加载区块直接跳过（与原版一致：未加载区块不触发
  实体进入方块，也避免实体扫描意外生成区块）。
- **区块读取快路径**（同时惠及其他逐格读取路径）：`World.BlockAt` 在区块
  已加载时用读锁查询（`sync.RWMutex`），不再每格走 `Chunk()` 的排他锁与
  加载/生成分支；`Chunk.GetBlockState` 去掉 defer 解锁。

最终净成本：32 只持续移动的僵尸下 Tick +5.4 µs（≈0.11 ms/s，20 TPS 折算），
其中扫描约 3.5 µs；新增微基准 `BenchmarkEntityInsideBlocks`（32 个生物包围盒
一次扫描）为 1.46 µs/op、0 allocs/op，即约 **46 ns/包围盒**（普通地表、无压力板
的常见路径）。

### 3.16 漏斗传输的注册与 Tick 成本（本批，实测）

漏斗是方块级状态（无实体），需要两件事：**找到已加载区块里的漏斗**（注册）
与**每 tick 推进已注册漏斗**。

注册策略（避免每 20 tick 扫全世界的方块）：

| 方案 | 成本 | 说明 |
| --- | --- | --- |
| 每 20 tick 全量扫描（初版） | 257 µs/扫描（本基准场景） | 与区块总体积成正比，大视距下会成为周期尖峰 |
| 新加载区块增量注册（最终） | 36.4 µs/新增区块 | 只在区块进入内存时扫描该区块一次 |
| 全量扫描（600 tick 兜底，最终保留） | 251 µs/600 tick ≈ 0.42 µs/tick | 覆盖命令等非交互写入路径与极端溢出 |

- 增量路径靠世界层新增的区块加载跟踪：`World.EnableChunkLoadTracking` +
  `TakeLoadedChunks`（在 `Chunk()` 同步加载与预生成 worker 发布结果时记录，
  队列上限 8192 项且有低频全量扫描兜底），服务器每 tick 取走新加载区块并用
  `World.ChunkBlockStatePositions`（单区块、共享 section 调色板预筛）注册其中的漏斗。
- 区块卸载时（`UnloadFar`/`UnloadAll` 返回值）丢弃对应注册，避免注册表随跑图增长；
  内容与传送冷却已在每次变更后写回方块实体，卸载时无需再写盘。
- `BenchmarkHopperTick`（64 漏斗，持续搬运；基准内每 512 tick 重置物品与箱子，
  使冷却/搬运/写回路径在测量区间内保持活跃）：
  **本批代码前（`git` HEAD，无冷却持久化）29.6 µs/op ≈ 0.46 µs/漏斗/tick**，
  本批为 **36.0 µs/op ≈ 0.56 µs/漏斗/tick**（+22%）；按位置排序（保证推进顺序
  确定，不随 map 迭代顺序变化）约占 2 µs/op。差值即下一条的冷却持久化成本。
- **冷却持久化成本（本批新增，实测）**：为对齐原版 `TransferCooldown` 的持久化
  语义（重启/重载后从剩余冷却继续，而不是按 0 重新计时），冷却每 tick 递减时
  就地写回方块实体（`World.SetTransferCooldown`：一次世界锁内完成“查区块 + 改字段
  + 标脏”，区块锁只取一次；不重建槽位数组、无新增分配）。同一基准
  29.6 → 36.0 µs/op（+6.4 µs/op ≈ +0.10 µs/漏斗/tick；处于冷却期的漏斗占 7/8 的
  tick，即每次写回 ≈0.11 µs），分配数保持 50 allocs/op。绝对开销按 1000 个活跃
  冷却漏斗折算约 0.10 ms/tick（50 ms tick 预算的 0.2%）。
- `BenchmarkServerTick`（32 僵尸、无漏斗场景）在插入漏斗 Tick（空注册表：一次取
  队列 + 一次 map 迭代）前后 5 次采样区间重叠（基线 26.6–28.2 µs，本批 25.8–29.8 µs），
  差异在当前测量噪声范围内。

### 3.17 Tick 热路径：寻路、列读取、切片复用与合并索引（本批，实测）

本批以 CPU + 分配 profile 定位（当前代码未优化前：`FindPath` 占服务器 Tick CPU
的 50%，`tickMobs` 占分配的 49.6%，`mergeItems` 全表扫描与逐格 `BlockAt` 的
锁竞争次之），做了四组独立优化。同机、同基准、`-count=3` 中位数对照（基线
=34fad95）：

| 基准 | 优化前 | 优化后 | 变化 |
| --- | --- | --- | --- |
| `BenchmarkFindPath` | 78.0 µs/op，969 allocs | 7.6 µs/op，1 allocs | ≈10.2× |
| `BenchmarkFindPathUnreachable` | 171.7 µs/op，2028 allocs | 16.5 µs/op，0 allocs | ≈10.4× |
| `BenchmarkServerTick`（32 生物） | 25.8 µs/op，82–95 allocs | 11.6 µs/op，1 allocs | ≈2.2× |
| `BenchmarkItemTick`（128 掉落物） | 77.9 µs/op | 34.1 µs/op | ≈2.3× |
| `BenchmarkItemMergeScan`（256 掉落物） | 243.5 µs/op，232 allocs | 87.5 µs/op，214 allocs | ≈2.8× |
| `BenchmarkHopperTick`（64 漏斗） | 21.1 µs/op | 18.8 µs/op | ≈11% |
| `BenchmarkCollides` | 136.8 ns/op | 50.1 ns/op | ≈2.7× |
| `BenchmarkClipMove` | 269.4 ns/op | 94.2 ns/op | ≈2.9× |

1. **A* 寻路重写**（`internal/world/pathfind.go`）：原实现每节点分配
   `*pathInfo`（map 指针值）+ `container/heap` 接口装箱（Pop/Push 经由 `any`），
   不可达情形单次搜索分配 169 KB。新实现：
   - 用 `sync.Pool` 复用搜索工作区（开放寻址哈希表 + 显式二叉堆，无接口装箱）；
   - 表按 (x, z) 索引——网格对同一列总是返回同一个脚部 Y，因此每列（含不可行走
     的列）每次搜索最多查询一次网格，消除了扩展时对同一列的重复 `ColumnAt`；
   - 世代号区分两次搜索的表内容，避免每次清零；容量按最大插入量推导，
     保证探测不会遇到满表；
   - 返回路径仍为新分配切片（调用方持有），单次搜索 1 allocs。
2. **区块读取快路径**：`Chunk.Column` 缓存命中改走读锁（原先逐次排他锁）；
   `World.ChunkLoaded` 改读锁；`World.worldFor` 增加已创建维度的读锁快路径
   （原先每实体每帧一次排他锁 + map）——三者都在 tick 热路径上（寻路网格、
   掉落物/经验球的区块冻结检查、逐实体取世界）。
3. **Tick 临时切片复用**：`tickMobs`/`tickItems`/`tickXPOrbs` 的 pending 切片
   （移动/移除/拾取/压力板通知等）原为每帧重新分配，现改为 `Server.tickScratch`
   复用缓冲（入口截断、退出写回；tick 由单 goroutine 驱动）。
4. **掉落物/经验球合并空间索引**：`mergeItems` 原为每物品全表 `for range s.items`
   扫描（O(n²)，且 map 迭代本身开销高于实际合并判定）。改为桶格 2×2 的空间
   索引：每合并帧重建一次（桶切片跨帧复用，映射膨胀时换新防无界增长），
   扫描时按 3×3 邻桶取候选；索引是建桶时刻快照，已被合并掉的条目通过
   “仍在本表”校验跳过。桶格 2 格 + 邻域 1 格保证相对水平位移远小于 3 格/帧
   的候选不会漏检。经验球合并（`mergeXPOrbs`）同策略改造。
5. **碰撞/物理按列批量读取**：`Collides`/`ClipMove`/`SurfaceBelow` 原逐格
   `BlockAt`（每格两次 RWMutex + 一次 map 哈希），改为按 (x, z) 列一次
   `LoadedColumn`（区块解析一次、单次加锁、连续 y 读取）；区块不在内存时
   回退逐格查询，保持按需加载语义。另将掉落物 Tick 中破坏性方块与水中
   判定合并为同一次读取。

正确性：`./scripts/test.sh`（gofmt/build/vet/test/race）全绿；新增三个合并
回归测试（`TestItemMergeAcrossBuckets`、`TestItemMergeStableWithFullStack`、
`TestXPOrbMergeAcrossBuckets`）与两组寻路基准；协议输出与游戏行为不变。

### 3.18 复测：100 玩家 loopback 负载与稳定性（本批，实测）

本批改动（切石机选择语义、漏斗冷却持久化、区块负载 v9）后用 `cmd/gmcsload`
复测单机 loopback 负载。环境与前文一致（i7-12700F / 20 线程、Linux、本机 loopback，
客户端与服务端共享 CPU）；服务器为默认配置（视距 10、生成敌对生物、离线模式），
全新世界（首次运行随机种子），二进制为 PGO 构建。

**A. 100 玩家 × 3 分钟（稳定性）**

```bash
./gmcsload -addr 127.0.0.1:25599 -players 100 -duration 3m -ramp 20ms
```

| 指标 | 实测值 |
| --- | --- |
| 进入世界 | 100/100，失败 0；最短 1 ms、平均 1 ms、p95 2 ms、最长 3 ms |
| 运行 | 3m0.001s，全部客户端正常结束（无错误断开） |
| 收包 | 61,700,428 个；流量 4949.4 MiB（均值约 27.5 MiB/s） |
| 包类型（数量） | EntityPositionSync 51.3%、EntityHeadRotation 48.1%、SyncPlayerPos 0.5%、ChunkData 0.1%、Update Time 0.03% |
| 包类型（字节） | ChunkData 61.8%、EntityPositionSync 36.0%、EntityHeadRotation 1.7% |
| 服务器日志 | 全程 0 条 ERROR/WARN；玩家退出后空闲区块释放（441 + 5 + 7 区块）正常触发 |

**B. 100 玩家 × 60 秒（服务器资源采样）**

```bash
# 采样 /proc/<server-pid>/stat 的 utime+stime 差值
./gmcsload -addr 127.0.0.1:25599 -players 100 -duration 60s -ramp 20ms
```

| 指标 | 实测值 |
| --- | --- |
| 进入世界 | 100/100，失败 0；平均 2 ms、p95 3 ms、最长 4 ms |
| 收包 | 22,889,663 个；流量 3784.7 MiB（≈63 MiB/s） |
| 包类型（字节） | ChunkData 80.9%、EntityPositionSync 17.8% |
| 服务器 CPU | 60 s 内 67.4 s ≈ **1.12 核**（20 线程机器的 5.6%） |
| 服务器内存 | VmHWM（峰值）76.6 MB、结束后 VmRSS 60.9 MB、线程 33 |

结论与局限：

- 双次运行均无异常、无断开、无 ERROR/WARN；100 玩家同时进入世界的区块流式发送
  仍由同步批量完成（ChunkData 占字节的 62–81%），是 CPU 的主要去向。
- 60 秒窗口实际测的是“开局峰值阶段”（100 名玩家各自流式接收 441 个区块，
  与 3 分钟运行的前一分钟同量级：22.9M vs 61.7M 包），**不代表稳态**；
  3 分钟运行的后段 ChunkData 字节占比明显下降，与前文 3.13“100 玩家 5 分钟
  平均 0.30 核”并不矛盾（统计窗口与阶段不同，如需稳态数据应延长采样窗口）。
- 内存峰值 76.6 MB（3 分钟运行含 100 名玩家实体同步与 441 区块驻留），
  玩家全部退出后区块随空闲释放回落（VmRSS 60.9 MB，含 Go 运行时不归还的堆）。
- 仍为单机 loopback（客户端与服务端共享 CPU），不代表真实网络环境；
  真实客户端渲染仍未验证（见第 4 节）。

### 3.19 玩家装备同步的成本（本批，实测）

本批新增玩家装备同步（Set Equipment 0x64：主手/副手/盔甲，变更时广播给
64 格内玩家）。成本分两部分：

- **变更检测**：物品栏由会话串行访问，因此快照在会话读循环里刷新（每收到一个
  数据包刷新一次 6 个槽位并与上次快照比较）。`BenchmarkPlayerEquipmentSnapshot`
  实测 **≈126 ns/op、0 allocs/op**；按每玩家 ~40 包/s、100 玩家折算约
  0.5 ms/s（可忽略）。
- **广播**：仅在快照变化时发包（一次发全 6 个槽位，含 count=0 的空槽，约
  50 字节/次），并复用既有的 64 格附近广播路径；未变化时 `tick` 不做任何发送
  （有测试断言不产生待广播标记）。

正确性：`./scripts/test.sh`（gofmt/build/vet/test/race）全绿；
`TestSetEquipmentEncodingMatchesVanilla` 逐字节对照官方服务端抓包
（`64 56 80 01 a8 07 00 00 05 01 ca 07 00 00`），另有双向可见性
（加入时下发/切快捷栏/穿盔甲/空槽清空）的端到端测试。

### 3.20 火焰蔓延的成本（本批，实测）

本批把火焰从“只推进 age”升级为原版 `FireBlock.tick` 的完整实现：一次推进含 6 次
燃烧判定（每次 1 次方块状态读取 + 均匀随机数）与 3×3×6 空气蔓延候选（每个候选
最多 6 次邻域方块读取）。`BenchmarkFireTick` 的布局为石质地面上的火 + 一块相邻
橡木木板（保证火焰不会自行熄灭且蔓延循环命中目标），每次迭代重置火焰与木板，
并直接调用 `fireTickBody` 以跳过玩家半径门控（无玩家时门控会直接返回，测不到
推进成本）。实测（`-count=5`）：

| 指标 | 数值 |
| --- | --- |
| 时间 | ≈13.5 µs/op（5 次采样 13.53–13.72 µs/op） |
| 内存 | 152 B/op、2 allocs/op |

折算：火焰每 30–39 tick 推进一次；若 128 格内玩家附近同时存在 200 处火焰，
约 200 × 13.5 µs / 35 ≈ 77 µs/tick（≈0.15% 的 50 ms tick），可接受。

门控：与原版 1.21.11 一致，`tickFire` 先检查区块是否加载，再做玩家半径检查
（`ServerLevel.canSpreadFireAround`，默认 128 格）；半径外或未加载区块的火焰
只重新排程，不推进也不蔓延，因此远离玩家的火区不会持续产生 tick 成本
（这与原版引入该规则的目的相同）。

正确性：`./scripts/test.sh`（gofmt/build/vet/test/race）全绿。`internal/server/fire_test.go`
覆盖放置规则（必须是空气、灵魂火选择）、无燃料熄灭的 age 边界（age ≤ 3 保留）、
可燃判定（`isNearFuel`/`getIgniteOdds` 对照数值表）、燃烧相邻燃料、TNT 被点燃、
蔓延到空气的路径、无燃料时不会点燃空气、玩家半径与旁观者排除、维度永燃标签，
以及经计划刻队列的端到端路径（玩家附近的木质平台在 600 tick 内被烧掉）；
`internal/registry/fire_flammables_test.go` 校验 206 项数值表与方块标签查询。
尚未验证：与原版服务端的真实局面（点燃一片森林后逐 tick 对比世界状态）未做。

### 3.21 生物环境燃烧的成本（本批，实测）

本批新增：玩家与生物站在火/灵魂火/岩浆中被点燃、着火每秒伤害、入水熄灭，
着火标志经 Set Entity Data 同步（变化时才发包）并随 entities.json 持久化。
每个生物每 tick 新增的工作是：一次 `World.LoadedColumn`（一次加锁读脚部与
上方一格的方块状态）与 6 次状态判定（水/岩浆/火的区间判定），不产生分配。

同机同会话实测（`go test -count=6 -run '^$' -bench=BenchmarkServerTick ./internal/server -benchmem`，
32 只僵尸）：

| 版本 | 时间 | 内存 |
| --- | --- | --- |
| 本批前（同会话较早测得基线） | 13.4–13.9 µs/op | 50–60 B/op、1 alloc/op |
| 本批后 | 15.8–16.4 µs/op | 50–54 B/op、1 alloc/op |

即每只生物每 tick 约 +70 ns（32 只合计约 +2.3 µs/op），分配数不变。折算：
1000 只生物的服务器约 +70 µs/tick（≈0.14% 的 50 ms tick），可接受；这也是
把“是否处于火/水/岩浆”与“是否着火”检查放在同一个读锁下的原因。

实现过程中的两次修正（均用该基准验证，见提交记录）：

- 初版每帧无条件构造结果结构（指针返回）→ 32 allocs/op、23.2 µs/op；
  改为按值返回（无需广播时不分配）后回到 1 alloc/op、≈16.5 µs/op；
- 初版每只生物两次 `World.BlockAt`（两次加锁）并用方块名二分查找火方块 →
  改为一次 `LoadedColumn` + 状态区间判定后降到 15.8–16.4 µs/op。

正确性：`./scripts/test.sh`（含 `-race`）全绿；`mob_fire_test.go` 覆盖火中点燃
（时长、标志包、伤害）、入水熄灭、岩浆点燃与无敌帧、烧死掉落与标志清除、
`fire_ticks` 存档往返，以及“玩家站在火中被点燃并受伤、入水熄灭”。
尚未验证：与原版服务端逐 tick 对比生物着火时长与伤害序列未做。

### 3.22 水流推动掉落物的成本（本批，实测）

每个处于水中的掉落物每 tick 增加一次水流推动计算：`itemWaterFlowPush` 遍历
碰撞盒覆盖的方块（0.25×0.25 的盒最多 2×2 个），对每个水方块调用
`fluidFlowVector`（原版 `FlowingFluid.getFlow` 的移植，每格 4 次邻域读取）。
`BenchmarkItemWaterFlowPush`（2×2 上坡水道，含“多方块求平均”的常见情形）实测：

| 指标 | 数值 |
| --- | --- |
| 时间 | ≈0.39 µs/op（5 次采样 0.387–0.400 µs/op） |
| 内存 | 0 B/op、0 allocs/op |

只有在水中的掉落物才付出这份成本（干燥掉落物走早退分支，路径不变）：
100 个水中掉落物约 +39 µs/tick（≈0.08% 的 50 ms tick）。

正确性：`./scripts/test.sh`（含 `-race`）全绿；`fluid_flow_test.go` 校验流向
（空气/静水为零、坡面指向低处、受阻下落水流向下）以及“水道中的掉落物在
120 tick 内持续向下游漂移”。尚未验证：与原版服务端逐 tick 对比掉落物在水道
中的漂移轨迹未做。

### 3.23 实体跟踪 Tick 的成本（本批，实测）

实体跟踪（`internal/server/entity_tracking.go`）每 tick 为每名玩家做增量同步：
建立存活索引（各维度 id → 水平位置）→ 供加入判定与“已销毁”清理；随后
实体表 × 玩家表的两两距离检查（先做盒式粗筛，再做平方距离），
只对“未跟踪且进入 64 格”/“已跟踪且离开 80 格”的组合编码数据包。
数据包编码在 `entityMu` 内完成，发送在锁外；Play 阶段 `tryWrite` 只把
压缩帧放入会话有界队列，网络写由独立 writer goroutine 完成，Tick 不执行网络 I/O。

`BenchmarkEntityTracking`（1 名玩家 + 128 个掉落物 + 16 只生物，全部在 64 格内，
稳态无新增/移除）实测：

| 指标 | 数值 |
| --- | --- |
| 时间 | ≈4.7 µs/op（3 次采样 4.704–4.749 µs/op） |
| 内存 | 0 B/op、0 allocs/op |

对既有基准的影响（同机复测，`-count=3`）：

| 基准 | 引入实体跟踪前（3.21/3.22 记录） | 现在 |
| --- | --- | --- |
| `BenchmarkServerTick`（32 生物、无玩家） | 15.8–16.4 µs/op | 16.4–17.0 µs/op（+≈0.6 µs，+4%） |
| `BenchmarkItemTick`（128 掉落物、无玩家） | 本次未单列旧值 | ≈40 µs/op（含跟踪存活索引构建） |

开销主要来自每 tick 的存活索引构建（与实体总数线性，Map 复用、零分配）与
实体 × 玩家距离检查；100 玩家 + 数百实体时约 0.1–0.5 ms/tick 量级（线性估计，
未在 100 玩家压测中单独采样）。若未来实体总量显著增大，可改为按区块分桶查询。

正确性：`./scripts/test.sh`（含 `-race`）全绿；6 个新测试覆盖
“靠近补发/离开移除/多人互见/玩家实体补发/重生补发/维度切换补发”。
尚未验证：真实正版客户端的多人可见性肉眼验证与 100 玩家 loopback 压测的
重跑（代码路径不涉及协议格式变化，协议内容与既有 Add/Remove 包一致）。

### 3.24 掉落物物理对齐与环境判定改造的成本（本批，实测）

掉落物运动改为逐轴 `ClipMove` 后直接取裁剪速度（原版 `Entity.move` 语义），
不再需要“下一 tick 是否贴地”的额外 `Collides` 探测（原实现每 tick 多一次
包围盒形状查询）；合并检查也从“固定每 4 tick”改为原版节奏（跨方块边界移动时
每 2 tick、静止时每 40 tick），静止掉落物的合并扫描次数下降到原来的 1/10。

| 基准 | 改造前（3.23 记录） | 现在 |
| --- | --- | --- |
| `BenchmarkItemTick`（128 掉落物、无玩家） | ≈40 µs/op | ≈31 µs/op（约 -22%） |
| `BenchmarkItemWaterFlowPush`（水道推动） | ≈0.39 µs/op | ≈0.41 µs/op（噪声级） |
| `BenchmarkItemMergeScan` | 未单列旧值 | ≈224 µs/op（扫描规模与场景相关） |

环境判定（火/水/岩浆）从“单列两格 `BlockAt`”改为“碰撞盒覆盖方块按列批量读取”
（玩家 1.8 高、0.6 宽：盒在位内时 1 列 2–3 层，贴在方块边缘时最多 2×2 列），
常见情形读取量与原先相当，边缘情形少量增加（每实体每 tick 至多几次列读取）。

正确性：`./scripts/test.sh`（含 `-race`）全绿；新增
`TestItemWaterMotionVanilla`（水中水平 0.99×0.98、垂直 5.0E-4×0.98、超阈值
不加浮力）、`TestItemBounceAndSettleVanilla`（落地反弹后静止于地面）、
`TestItemFrictionOnIceVanilla`（冰面明显比石面滑）、
`TestEnvironmentBoxOverlapIgnites`/`TestEnvironmentBoxDoesNotOverreach`
（盒子边缘相交点燃、不重叠不点燃）。尚未验证：与原版服务端逐 tick 对比
掉落物轨迹与合并时序未做。

### 3.25 注册表热路径、玩家状态原子化与写批处理（本批，基准 + loopback 压测）

本批以 `BenchmarkServerTick` 的 CPU profile（`environmentInBox` 占 33% cum、
其中字符串 map 查找约 28%）与端到端压测定位，做了五组改动。

**1. 方块状态类别位表（registry/states.go）**

生物环境扫描对每个方块状态最多做 3 次“水/岩浆/火”字符串 map 查找
（`IsPropertyBlockState`）。新增按状态 ID 索引的类别位表 `StateKindOf`
（约 26 KiB，包初始化时构建），`isWaterState`/`isLavaState`/
`registry.IsFireState` 与 `environmentInBox` 的逐格判定退化为一次数组访问。

**2. 玩家状态的原子快照（session/entity）**

实体 Tick 按“每个 mob × 每个玩家”读取位置/维度/可攻击状态，原实现经
`stateMu` 独占锁（100 玩家 + 32 生物时每次 tick 约 6400 次加解锁）。
`playerPose`（位置/朝向/维度）改为不可变快照 + `atomic.Pointer` 发布
（写者持 `stateMu` 读改写），`dead`/`gameMode` 原子存储，读路径无锁。
同时 `mobKinds` 由 map 改为按枚举索引的数组，`worldFor` 增加无锁读快照
（`Server.worldsCache`，创建维度时重建）。

**3. 会话写批处理与共享广播帧（session/server/entity）**

`session.writer` 包装 8 KiB `bufio` 写缓冲：`tryWrite`（广播）、
`writeFrame`（区块/注册表）与 `writePackets`（成串发送）写入缓冲，
由固定时机批量刷出——服务器 Tick 结尾（`drainPlayerWrites`，遍历在线玩家
无锁快照，只对有写入的会话取锁）、读循环每个数据包处理完后、进入世界
流程结束、`unregisterPlayer`、Keep Alive（即时）；交互响应 `writePacket`
保持即时刷出。后台 Tick 被禁用时（测试）`Serve` 启动 5 ms 刷出循环。
多目标广播（`broadcastToNearby`/`broadcastPacketExcluding`/
`writeToNearbyPlayers`）改为**压缩帧惰性构造一次、范围内玩家共享**
（与区块帧缓存同思路）；无目标时不产生压缩与分配。

**4. 区块同步加载移出世界锁（world）**

`World.Chunk` 的同步路径原先在 `w.mu` 写锁内读盘/生成地形，一次慢盘
IO 会阻塞所有实体 Tick 与世界查询；缓存命中路径原先也取写锁。现在缓存
命中只取读锁；缺失时注册请求（与 `Prefetch` 共用去重表）并在锁外完成
`LoadChunk`/`GenerateChunk`，经 `publishChunkLoad` 统一发布（与预生成
worker 共用），并发请求同一区块共享同一结果。行为保留：关闭时解决
悬挂请求并返回错误（`TestCloseWaitsForInFlightPrefetch`）。

**5. 安全性**

- 人数上限强制执行：超过 `max_players` 的新玩家收到
  `multiplayer.disconnect.server_full`（同 UUID 重连仍允许替换加入）；
- 容器点击 / 创造模式物品操作 / Tab 补全加入令牌桶限流（与移动/聊天
  一致的策略），防止包洪泛放大（每次点击触发槽位校验与广播、每次补全
  构造命令树响应）。

**基准（同机 `-count=3` 中位数，`-benchtime=2s`，Go 1.27，i7-12700F；
对比为同一工作区 HEAD 构建）**

| Benchmark | 优化前（HEAD） | 优化后 | 变化 |
| --- | --- | --- | --- |
| `BenchmarkServerTick`（32 生物） | ≈23.7 µs/op | ≈17.2 µs/op | -27%（1 alloc/op 不变） |
| `BenchmarkServerTickManyPlayers`（32 生物 + 100 玩家，本批新增） | ≈496 µs/op；≈53 KB/op；≈826 allocs/op | ≈325 µs/op；≈3.6 KB/op；≈23 allocs/op | -34%；分配字节 -93%、次数 -97% |
| `BenchmarkItemTick`（128 掉落物） | ≈31.4 µs/op | ≈30.9 µs/op | 噪声范围 |

**单机 loopback 压测（`cmd/gmcsload` + `/proc` 计数；新旧二进制同机构建）**

| 场景 | 指标 | 旧 | 新 | 变化 |
| --- | --- | --- | --- | --- |
| A：100 玩家、视距 6、30 s 移动 | 服务器 CPU（utime+stime） | 4.33 s | 2.08 s | **-52%** |
| A：同场景（反向顺序复测） | 服务器 CPU | 4.34 s | 2.07 s | -52%（复现） |
| B：50 玩家、视距 10、30 s 移动 | 服务器 CPU | 5.80 s | 5.30 s | -8.6% |
| A：进入世界耗时 / 流量 | gmcsload 统计 | 平均 1 ms / 1289.4 MiB | 平均 1 ms / 1289.3 MiB | 一致 |
| A：内存（100 玩家 10 s 后静态 70 s 观测） | 稳态 RSS | 48.2 MB | 48.2 MB | 持平 |
| A：同场景 | VmHWM | 65.9 MB | 63.9 MB | -3% |

说明：场景 A 的收益主要来自写批处理与共享广播帧（实体同步包占收包数
95%、每客户端约 439 KiB/s）；场景 B 中区块字节占 99.4%，区块编码/压缩
成本不变，故收益较小。流量与进入世界耗时新旧一致，协议行为无变化。
（压测结束后瞬间的 RSS 受 GC 时序影响会有约 ±10 MB 波动，稳态驻留与
峰值以上表为准。）

正确性验证：`go test ./...`、`go test -race ./...` 全绿；新增
`TestWorldConcurrentChunkAccess`（并发访问/缓存一致性）、`TestCloseWaitsForInFlightPrefetch`（Prefetch 与关闭/同步请求
并发去重）；本批后重新生成 `cmd/gmcs/default.pgo` 并复测基准。
尚未验证：真实网络与真实客户端的多玩家负载（loopback 不覆盖网络栈
差异）；`writeDrainLoop` 仅在测试模式（后台 Tick 禁用）运行，生产
路径由 Tick 结尾刷出覆盖。

### 3.26 内存装载/释放、预加载与并发编码合并（本批，压测实测）

**背景与缺口**：内存释放此前只有“几何阈值”（区块距所有玩家超过
视距+4 才卸载、每 5 秒扫描一次），存在两个缺口：

1. 玩家在卸载边界来回移动时，区块会“卸载 → 重新加载（读盘/生成）→
   再次卸载”，脏区块还会反复写盘；
2. 玩家切维度后，旧维度（已打开、无玩家）的区块永不释放，直到服务器
   彻底空闲（`unloadAllChunks` 只在完全无玩家时触发）。

另外进入风暴下同一区块会被多个会话**并发重复编码+压缩**（各自缓存
未命中），且帧缓存上限（2048）在视距 10 时远不足以覆盖并发玩家的
活跃区块集合（50 玩家 × 441 区块 ≈ 2.2 万）。

**改动**：

1. **卸载宽限（防抖）**：`World.UnloadFar` 新增 grace 参数——区块首次
   判定“远离所有玩家”后只记录计时起点并保留，持续超出宽限（服务器
   默认 15 秒，约 3 个扫描周期）才真正卸载；期间重新变近会清零计时，
   距今超过宽限的旧计时不会沿用。玩家在边界来回移动不再触发
   “卸载 → 重加载 → 写盘”的循环。
2. **无玩家维度的延迟释放**：已打开但当前没有任何已加入玩家的维度，
   空闲超过 `dimensionIdleGrace`（默认 30 秒）后释放全部区块（脏区块
   先写盘，帧缓存与漏斗注册同步清理），快速切回维度无需重建。
3. **预加载多一圈**：`syncChunks` 的异步预取范围从“视距内”扩大为
   “视距+1”：玩家跨区块时，下一批要发送的区块已在后台加载/生成完毕，
   发送路径无需等待磁盘与生成器。预取范围仍在卸载半径（视距+4）内，
   不会被反复卸载/加载。
4. **并发编码合并（singleflight）**：`chunkPacket` 对同一区块的并发
   缓存未命中只编码一次，其余调用者等待并领取同一份共享帧——同时
   进入世界的多名玩家不再对同一区块重复编码+压缩；帧缓存上限
   2048 → 4096（压缩帧约 0.5–2 KiB/项，上限约 4–8 MiB）。
5. **卸载编码移出世界锁**：`unloadChunks` 的 zlib 编码（单区块数百
   微秒）从世界锁内移到锁外（与 `Flush` 相同的快照模式），批次卸载
   不再长时间阻塞实体 Tick 与方块查询。

**压测（gmcsload 单机 loopback，新旧二进制同机构建，30 秒移动；
两组为交替复测）**

| 场景 | 指标 | 旧 | 新 | 变化 |
| --- | --- | --- | --- | --- |
| B：50 玩家、视距 10 | 服务器 CPU | 5.24 s / 5.04 s | 1.07 s / 1.05 s | **-80%** |
| B：同场景 | VmHWM | 108.8 / 108.5 MB | 72.9 / 84.6 MB | 约 -30% |
| B：同场景 | 进入世界耗时（平均 / p95） | 4 ms / 10 ms | 3 ms / 6 ms | 更快 |
| A：100 玩家、视距 6 | 服务器 CPU | 2.16 s / 2.16 s | 2.13 s / 2.14 s | 持平 |
| A：同场景 | VmHWM | 82.6 / 78.5 MB | 72.2 / 74.2 MB | -5%~-12% |

说明：视距 10 时 50 名玩家的活跃区块集合远超原帧缓存上限，进入风暴
与移动中同一区块被多个会话重复编码/压缩（单区块约 170 µs）是 CPU 的
主要来源；singleflight 与更大的缓存消除该重复后 CPU 下降约 80%（复测
复现），并发编码的临时缓冲（每区块约 100–300 KB）峰值也随之消失，
峰值内存下降约 30%。视距 6 时活跃区块少、缓存命中率高，故 A 场景
CPU 持平、内存小幅下降。两场景的收发包总量与流量基本一致（±0.2%），
协议行为无变化。

正确性验证：`go test ./...`、`go test -race ./...` 全绿；新增
`TestUnloadFarGraceKeepsRecentlyFarChunks`/`TestUnloadFarGraceResetsWhenNear`
（宽限保留与计时清零）、`TestChunkUnloadGraceWindow`、
`TestIdleDimensionReleasedAfterGrace`（空闲维度释放与按需重载）、
`TestChunkPrefetchExtraRing`（视距+1 环带被预取）、
`TestChunkPacketSingleflight`（并发未命中只编码一次且领取共享帧）；
本批后重新生成 `cmd/gmcs/default.pgo`。尚未验证：宽限 15 秒 / 维度空闲
30 秒的实际手感（真实客户端长时间游玩）与真实网络负载。

复现方式：`git worktree add /tmp/gmcs-base <旧提交>` 后各自
`go build -o gmcs-<tag> ./cmd/gmcs`，用同一 `cmd/gmcsload` 依次运行
（本批场景：`-players 50 -duration 30s -ramp 10ms`，视距 6/10 两套
配置；每轮先预热 50 玩家 10 秒生成沿途地形再正式测量），服务器 CPU 取
运行前后 `/proc/<pid>/stat` 的 utime+stime 差值、内存取
`/proc/<pid>/status` 的 VmHWM/VmRSS。

### 3.27 护甲/附魔数值效果与掉落表（本批，实测）

本批新增的护甲减伤与附魔数值计算不在 Tick 热路径（只在受伤/挖掘/破坏方块时
发生），但仍补充了基准以防后续把它们移入热路径或退化为重量级实现。
环境：Linux amd64，Go 1.26，`-count=3` 取中位数。

| 基准 | 结果 | 说明 |
| --- | --- | --- |
| `BenchmarkPlayerDamageMitigation` | 336 ns/op，0 B/op，0 allocs/op | 4 件附魔钻石护甲 + 保护 IV 的护甲/EPF 计算（含 4 次物品栏读取） |
| `BenchmarkBlockDropsFortune` | 60.5 ns/op，24 B/op，1 allocs/op | 时运 III 煤矿石掉落（返回单元素切片） |
| `BenchmarkServerTick` | 17.3–17.5 µs/op，1 allocs/op | 与 3.25 的 17.2 µs 持平 |
| `BenchmarkServerTickManyPlayers` | 327 µs/op，32 allocs/op | 与 3.25 的 325 µs 持平（差值在噪声范围；分配数受生物行为路径影响） |

实现要点与避免回退的措施：

- 附魔 ID 通过 `sync.OnceValue` 解析一次，运行时只做堆栈内附魔切片的线性查找
  （通常 0–5 项）；
- 伤害类型/实体类型标签在首次使用时构建 `map[int32]struct{}` 索引，
  受伤路径只做 O(1) 查询；
- 呼吸附魔的氧气上限缓存在会话的 `atomic.Int32`（读循环在装备快照刷新时更新），
  避免 Tick 环境结算每玩家每帧读取物品栏（本项目此前在 `BenchmarkServerTickManyPlayers`
  上测到过每玩家每帧加锁的可见成本）；
- 精准采集/时运的掉落返回小切片；普通单物品掉落仍可走原有路径。

验证：`go test ./...`、`go test -race ./internal/server ./internal/world ./internal/protocol`
全绿；新增测试覆盖护甲公式、EPF、护甲耐久、不灭概率、效率、近战附魔、
经验修补、绑定/消失诅咒、精准采集/时运/剪刀掉落。尚未验证：与原版服务端的
逐伤害数值对照（公式来自官方数据与字节码，但未做端到端对拍）。

### 3.28 玩家弓与盾牌（本批，实测）

远程武器/盾牌逻辑只在 Use Item、释放使用键与受伤时运行，不在实体 Tick 热路径；
`tickArrows` 新增生物命中扫描，但仅在存在飞行箭矢时执行，现有基准场景不含箭矢。
复测（`-count=3` 中位数）：`BenchmarkServerTick` 16.8 µs/1 alloc、
`BenchmarkServerTickManyPlayers` 321 µs/32 allocs、`BenchmarkEntityTracking`
5.1 µs/0 alloc，与 3.27 及此前记录持平（差值在噪声范围）。

正确性验证：`go test ./...` 全绿；新增 `TestParseUseItem`、`TestBowFiresArrow`、
`TestBowRequiresArrow`、`TestBowInfinityKeepsArrow`、`TestShieldBlocksFrontDamage`、
`TestShieldDoesNotBlockBypassingDamage`；`go test -race` 覆盖弓/盾牌/进食/骷髅箭矢路径。
尚未验证：真实客户端拉弓动画/格挡动画与逐 tick 伤害数值对拍；弩/三叉戟未实现。

### 3.29 耐久原子化、快捷栏槽位持久化与箭矢扫掠基准（本批，实测）

改动内容与成本：

- 物品栏耐久/经验修补从 `Get` → 修改 → `Set` 改为 `Inventory.Damage` /
  `Inventory.Repair`（内部互斥锁内一次完成）。只影响受伤、挖掘完成与经验拾取
  路径，不在每 tick 的实体循环里；没有新增分配（两个方法均不逃逸）。
  回归测试 `TestInventoryDamageConcurrentAccumulates` 用 8 goroutine × 25 次
  并发扣耐久，验证总量不丢失（旧实现会丢更新）。
- 选中快捷栏槽位从 `int` 改为 `atomic.Int32`。读循环之外的读取者是每 30 秒的
  周期自动保存（后台 goroutine）与 `players.json` 快照；改前这些路径不读该字段，
  改后必须原子化才能避免数据竞争。原子 load/store 的成本在
  `BenchmarkServerTick` 噪声内（见下）。
- 新增 `BenchmarkArrowSweepAgainstMobs`：每次循环对 32 个扩张包围盒执行
  “线段 vs AABB”（`tickArrows` 的核心判定，线段长 1.2 格）：

```text
BenchmarkArrowSweepAgainstMobs-20   121.8 ns/op   0 B/op   0 allocs/op
BenchmarkArrowSweepAgainstMobs-20   123.4 ns/op   0 B/op   0 allocs/op
BenchmarkArrowSweepAgainstMobs-20   121.4 ns/op   0 B/op   0 allocs/op
```

折算约 3.8 ns/目标；箭矢数量较少时该扫描不构成 tick 热点（只有存在飞行箭矢时
才执行）。注意这是判定函数本身的微基准，不包含伤害结算、广播与掉落。

复测（`-benchtime=0.5s -count=3`）：

```text
BenchmarkServerTick-20       15892 / 16058 / 15381 ns/op   1 alloc/op
BenchmarkEntityTracking-20    4895 /  4691 /  4713 ns/op   0 allocs/op
```

与 3.27（17.3–17.5 µs）、3.28（16.8 µs）及上一批（15.8–16.3 µs）相比处于噪声
范围，未见回退。

正确性验证：`go test ./...` 全绿；新增 `TestInventoryDamageBreaksItem`、
`TestInventoryDamageRejectsNonDamageable`、`TestInventoryRepair`、
`TestInventoryDamageConcurrentAccumulates`、`TestEncodeSetHeldSlot`、
`TestSelectedHotbarSlotPersists`；`go test -race ./...` 覆盖周期保存读取
选中槽位的路径。尚未验证：真实客户端重启后快捷栏选中的视觉效果
（包 ID 与 VarInt 字段已对照官方 `packets.json` 与 1.21.11 服务端字节码）。

### 3.30 环境状态原子化与持久化（本批，实测）

`fireTicks`/`air` 从 Tick goroutine 独占的 `int` 改为 `atomic.Int32`，使每 30 秒的
后台自动保存可以读取它们而无需加锁；`exhaustion`/`foodTimer` 原本就受
`stateMu` 保护，保存时与生命/饥饿值在同一临界区内读取。环境 Tick 每玩家每帧新增
约 6 次原子 load/store（x86-64 上是普通内存操作，无锁前缀），无新增分配。

复测（`-benchtime=0.5s -count=3`）：

```text
BenchmarkServerTick-20             15547 / 15492 / 15853 ns/op   1 alloc/op
BenchmarkServerTickManyPlayers-20 311138 / 308270 / 311579 ns/op
                                   46–47 allocs/op
BenchmarkEntityTracking-20          4823 /  4740 /  4788 ns/op   0 allocs/op
```

`BenchmarkServerTickManyPlayers`（32 生物 + 100 玩家，包含每玩家环境 Tick）为
308–312 µs，与上一批记录（321–327 µs）相比在噪声范围内甚至略低；单生物
Tick 与实体跟踪同样持平。

正确性验证：`go test ./...` 全绿；新增 `TestEnvironmentStatePersists`
（保存 `air=120`/`fire_ticks=45`/`exhaustion=2.5`/`food_timer=33` 后重连恢复）；
既有环境测试（岩浆点燃、入水熄灭、每秒火焰伤害、溺水、判定盒范围）全部改为
原子访问后继续通过。尚未验证：与原版 playerdata 的 Air/Fire 数值逐项对拍
（字段语义来自原版 `Player` 存档字段，未做端到端存档对照）。

### 3.31 作物掉落表（本批，实测）

作物掉落只在方块被破坏时计算一次，不在 Tick 热路径。实现上先在方块名上做
switch（只有 7 个作物会进入后续的 `BlockStateAge` 区间二分），因此非作物方块
只多一次字符串比较。

复测 `BenchmarkBlockDropsFortune`（煤矿 + 时运 3，`-count=3`）：

```text
BenchmarkBlockDropsFortune-20   67.35 / 67.46 / 66.31 ns/op   24 B/op   1 alloc/op
```

与 3.27 记录的 60.5 ns/op 相差约 6 ns（多出的分支与测量波动）；相对一次方块
破坏的毫秒级耗时（含世界锁、广播与掉落物生成）可以忽略，按 AGENTS §4.2 不做
进一步微优化。行为正确性由 `TestBlockDropsCrops`（成熟度/时运/精准采集）与
`TestBlockStateAge`（区间推导边界）覆盖。

### 3.32 剩余植物掉落与双格植物判定（本批）

新增可可豆/海泡菜/瓜类茎/瓶子草掉落，并把双格植物上半格判定从
`StateProps`（未收录这些属性状态）改为状态区间推导；破坏双格植物任一半时
额外做一次 ±1 格查询与移除。每次方块破坏只会多一次二分查找与取模；没有新增
分配，也没有进入 Tick 路径，因此未新增基准。`BenchmarkBlockDropsFortune`
实测 71 ns/op、24 B/op、1 alloc（与 3.31 的 66–67 ns/op 同量级）；
`BenchmarkServerTick` 16.2 µs/op、61 B/op、1 alloc，
`BenchmarkServerTickManyPlayers` 303 µs/op、4904 B/op、31 alloc，均与上一批一致。

正确性验证：`TestBlockStateAge`、`TestBlockStateHalfUpper`、
`TestBlockStateCropUpperHalf`、`TestBlockStatePickleCount`、
`TestBlockDropsCrops`、`TestRemoveDoublePlantPair` 均通过；区间顺序
（可可豆 age×facing、海泡菜 pickles×waterlogged、瓶子草 age×half、
双格植物 upper→lower）逐一对照官方 `reports/blocks.json` 的状态列表核对；
双格植物的掉落语义对照 1.21.11 服务端 `DoublePlantBlock.playerWillDestroy`
（非创造模式按被破坏状态结算战利品表，创造模式调用
`preventDropFromBottomPart` 移除另一半）与官方方块战利品表得出。
尚未验证：未在原版服务器上逐方块实测掉落数量分布。

### 3.33 农业随机刻（本批，实测）

作物与耕地采用“逐登记位置掷骰”的随机刻：每个位置每 tick 以 3/4096 的概率
被选中（与原版“每 section 3 个随机位置”的期望一致），命中后才读取方块、
按 `CropBlock.getGrowthSpeed` 决定是否生长。因此绝大多数 tick 只消耗一次
`nextRandom()` 与一次 `ChunkLoaded` 查询。

基准（`-count=3`，日志不参与计时）：

```text
BenchmarkCropTick-20       143–148 ns/op    0 B/op   0 allocs/op   （1 作物 + 1 耕地）
BenchmarkCropTick256-20    26.5 µs/op       5 B/op   0 allocs/op   （256 作物 + 256 耕地）
BenchmarkServerTick-20     15.9 µs/op      51 B/op   1 alloc/op    （无作物，与上批一致）
```

即约 52 ns / 登记位置 / tick（线性），16×16 农田每 tick 约 26.5 µs（占 50 ms
tick 预算的 0.05%），64×64 农田按线性外推约 0.42 ms（0.8%）。没有新增分配，
`BenchmarkServerTick` 与上一批（15.4–16.1 µs）一致。

设计取舍：原版用“每 section 随机位置 → 查方块”的方式，成本与作物数量无关；
gmcs 逐个已登记位置掷骰，实现简单且不持有逐 section 的方块索引，但成本随农田
规模线性增长。在当前实测规模下开销可忽略，按 AGENTS §4.2 不做进一步的
per-section 索引（需要额外的位置→作物索引结构与其失效维护）。

正确性验证：`TestHoeTillsSoil`、`TestHoeTillingRequiresAirAbove`、
`TestHoeTillsCoarseAndRootedDirt`、`TestPlantCropOnFarmland`、
`TestPlantCropRequiresFarmland`、`TestPlantCropRequiresSkyLight`、
`TestBoneMealGrowsCrop`、`TestNetherWartPlantAndGrowth`、
`TestCropRandomTickGrowth`、`TestCropGrowthSpeed`、
`TestFarmlandMoistureNearWater`、`TestFarmlandWithCropStaysFarmland`、
`TestTrampleFarmland`，以及 registry 的 `TestFarmlandMoistureStates`、
`TestBlockStateAgeRoundTrip`。语义逐条对照 1.21.11 字节码
（`HoeItem`/`CropBlock`/`NetherWartBlock`/`FarmBlock`/`BoneMealItem`）实现；
尚未验证：未在真实客户端中观察生长动画与骨粉粒子，也未与原版服务器逐 tick
对拍生长分布。

### 3.34 放置形态/农业/可开合方块批次后的复测

本批（农业随机刻、方块放置形态、门/栅栏门与红石联动）只在交互路径与随机刻
路径增加工作；Tick 主循环新增的只有 `tickCrops()`（见 3.33）。复测关键基准
（`-count=3`，取三次范围）：

```text
BenchmarkServerTick-20            16032–16149 ns/op    50–56 B/op    1 alloc/op
BenchmarkServerTickManyPlayers-20   311.1–311.6 µs/op  ~4.6–5.0 KB   30–32 allocs/op
BenchmarkEntityTracking-20        4.79–4.87 µs/op      0 B/op        0 allocs/op
BenchmarkCropTick-20              143.1–145.7 ns/op    0 B/op        0 allocs/op
BenchmarkCropTick256-20           26.2–26.4 µs/op      5 B/op        0 allocs/op
```

`ServerTick`（16.1 µs）与 3.32 的 16.2 µs、`ManyPlayers`（311 µs）与 3.32 的
303–312 µs 同量级，未观察到本批引入的 Tick 回归。

放置形态与可开合方块的实现没有进入 Tick 热路径：红石开合只在
`refreshRedstoneConsumers` 命中门/活板门/栅栏门时执行（需要一次
`bestNeighborSignal` 与状态查表，均为低频事件）；生成表只保存放置用到的
组合（约 2.8 千个状态 ID ≈ 6 KiB 数据 + map 开销，源码约 45 KiB），
没有把台阶/半砖的全部 5–6 千个属性状态加入 `BlockPropertyStates`，
避免启动内存膨胀。

正确性验证：本批新增测试见 docs/TODO.md（放置形态、门/栅栏门、红石开合、
农业随机刻）；`go test ./...` 与 `go test -race ./internal/server` 均通过。
尚未验证：未在真实客户端观察放置/开合/生长表现，也未与原版服务器逐项对拍。

### 3.35 天气系统（本批，实测）

天气进入 Tick 主循环（`tickWeather`）并新增两条**逐实体**判定：
`Entity.baseTick` 语义的雨中灭火会为每个玩家与每只生物各查询一次
`isRainingAt`。为避免在非雨天付出锁开销，`isRaining()` 改为读取
`atomic.Bool` 快照（`rainingFlag`），`isRainingAt` 在未下雨时提前返回。

专用基准（`-count=3`，取范围）：

```text
BenchmarkWeatherTick-20             13.7 ns/op     0 B/op     0 allocs/op   （稳态：计时递减 + 强度推进 + 一次锁）
BenchmarkWeatherTickTransition-20   69.6 ns/op    32 B/op     4 allocs/op   （状态翻转：编码 3 个 Game Event 包）
```

主循环复测：本批提交（当前 `HEAD`）与父提交在不同时刻测量会有 5–10% 的
整机漂移，因此用 `git worktree add /tmp/gmcs-base <父提交>` 在同一时段做 A/B
（两组都 `-count=5`）：

```text
                                 父提交（64cf49e）          本批（天气）
BenchmarkServerTick-20           16.92–17.36 µs/op        17.09–17.89 µs/op
BenchmarkServerTickManyPlayers   331–336 µs/op            325–399 µs/op（中位 ~327，两次数值为系统噪声）
BenchmarkEntityTracking-20       5.11–5.22 µs/op          5.08–5.21 µs/op
BenchmarkCropTick256-20          28.2–29.4 µs/op          28.5–30.0 µs/op
```

结论：`ServerTick` 增加约 0.2–0.5 µs（32 只生物 + 1 名玩家各一次
`isRainingAt` 的无锁快速返回，约 10–20 ns/实体），在 50 ms 的 tick 预算中是
0.001% 量级；`EntityTracking`/`CropTick` 与天气无关，差异属测量噪声。
天气状态机本身每 tick 固定 13.7 ns、零分配；只有下雨状态翻转的那一 tick
才编码 3 个包（69.6 ns），强度平滑期间每 tick 最多 2 个包。

正确性验证：`weather_test.go` 10 个测试覆盖周期推进、强制放晴、广播顺序、
加入同步、耕地滋润、火焰与实体浇灭、`/weather` 参数、天空暴露判定与关闭
天气；`go test ./...`（`internal/server` 19.0 s）与
`go test -race ./internal/server ./internal/world ./internal/registry` 通过。
尚未验证：未与原版服务器逐 tick 对拍天气序列，也未在真实客户端观察降雨
渲染；闪电已在后续批次实现（见 3.37），炼药锅/积雪仍未实现（见 docs/TODO.md
天气限制）。

### 3.36 地形观感批次（本批，实测）

本批修改地形生成（洞穴阈值/隧道规模、河流带宽与河岸曲线、第二层丘陵噪声、
跨区块树冠）与 Tick 路径（仙人掌状态位表、日光燃烧判定、海洋生物）。
基准在同一台机器上用 `git worktree add /tmp/gmcs-base HEAD` 做 A/B
（`-count=3`，`-benchtime=2s`）：

```text
                              父提交（059e4b6）           本批
BenchmarkGenerateChunk        527–600 µs/op               443–450 µs/op
                              24,651–24,665 B/op          25,574–25,916 B/op
                              51 allocs/op                52–53 allocs/op
BenchmarkServerTick           18.51–18.89 µs/op           18.52–19.15 µs/op
BenchmarkServerTickManyPlayers 332.0–334.3 µs/op          331.0–333.7 µs/op
```

- `GenerateChunk` 反而快了约 15%：洞穴噪声阈值提高后粗网格“整格跳过”的比例
  大幅上升、蠕虫隧道减半，抵消了新增的丘陵噪声与区块外扩 3 格的树冠扫描；
  分配字节 +1.2 KB（树冠扫描的临时状态，未新增堆对象之外的规模变化）。
- `ServerTick` / `ManyPlayers` 在相同地形与相同基准（蜘蛛、夜晚）下无回归；
  日光燃烧只在僵尸/骷髅且**白天**时查询一次天空暴露（`ColumnAt` + 列读取），
  夜晚/其他生物直接跳过。

**基准口径变化**：`BenchmarkServerTick`/`ManyPlayers` 改用**蜘蛛**并把世界时间
固定为夜晚——僵尸/骷髅在白天阳光下会持续着火并死亡（原版行为），长时间基准
的剩余生物数会漂移，导致新旧数值不可比（同一提交在不同 benchtime 下可相差 2 倍以上）。

正确性验证：`go test ./...`（server 19.6 s、world 1.2 s）与
`go test -race ./internal/server ./internal/world`（202 s / 8 s）通过。
未验证：未与真实客户端观察新地形观感（洞穴密度/河岸/树冠），也未与原版
逐区块对拍地形。

### 3.37 死亡界面与雷暴闪电（本批，实测）

本批新增两条服务端路径：死亡时下发 `Player Combat Kill`（0x42，常量编码），
以及每 tick 的闪电推进（`tickLightning`，仅在 `thundering` 时掷骰）。
闪电的判定放在 `tickWeather` 之后、玩家写缓冲刷出之前，沿用同一帧的
广播聚合。

专用基准（`-count=3`，`-benchtime=1s`，`internal/server`）：

```text
BenchmarkLightningTickClear-20        约 20.7 ns/op     0 B/op   0 allocs/op
   （非雷暴：一次 atomic 读取 + isThundering 的锁 + 空 map 检查）
BenchmarkLightningTickThunder-20      约 74.7 ns/op     0 B/op   0 allocs/op
   （雷暴：4 名玩家各掷一次骰子，无落雷时的常态开销）
```

按 50 ms tick 预算计算，4 名玩家 / 100 名玩家的雷暴常态开销分别约为
0.00015% / 0.0037%；真正的落雷（平均每 200–500 tick 一次）才会发生
实体广播、AABB 扫描与伤害结算，属于稀有事件。
`Player Combat Kill` 只在玩家死亡时编码一次（≈ msg 长度 + 少量字节），
不在热路径上。

正确性验证：`internal/protocol/combat_test.go` 逐字段校验包布局；
`internal/server/death_screen_test.go` 与 `internal/server/lightning_test.go`
覆盖死亡界面下发（含自定义死亡模板）、落雷的完整效果（实体/点火/生物
伤害与点燃/玩家伤害与点燃/2 tick 后移除）、非雷暴时掷骰频率量级。
未验证：未在真实客户端观察死亡界面与闪电渲染，也未与原版逐 tick 对拍
落雷序列（概率模型为等效近似，见 docs/TODO.md 天气限制）。

### 3.38 原版噪声（Perlin/NormalNoise）采样开销基线（本批，实测）

这是原版区块生成器的地基：`final_density` 及其上游全部密度函数最终都由
`NormalNoise` 取值驱动，因此先把单次采样的成本量出来，作为后续地形采样的
优化基线。

```text
BenchmarkImprovedNoise-20            约 32.8 ns/op     0 B/op   0 allocs/op
   （单个八度：8 角梯度点积 + 三轴五次插值）
BenchmarkNormalNoiseValue-20         约 948 ns/op      0 B/op   0 allocs/op
   （continentalness：2 份 Perlin × 9 个八度 = 18 次 ImprovedNoise）
BenchmarkNoiseRegistryLookup-20      约 10.5 ns/op     0 B/op   0 allocs/op
   （噪声实例按资源名缓存，命中路径只是一次 map 读）
```

18 次 `ImprovedNoise` 的理论下限约 590 ns，实测 948 ns，差额来自
`PerlinNoise.Value` 的八度循环与 `wrap` 调用。后续做区块级别的批量采样时
（同一八度连着算很多点）可以在外层缓存八度偏移与因子，进一步压到接近下限；
本批不提前优化，先保证与原版逐值一致。

正确性验证：`TestNormalNoiseMatchesVanilla`、`TestNormalNoiseLegacyMatchesVanilla`、
`TestNormalNoiseDetailMatchesVanilla`、`TestNormalNoiseLegacyStateMatchesVanilla`
（2 种噪声 × 4 种子 × 5 点，误差 < 1e-12；并逐八度校验 xo/yo/zo 的派生链）。

### 3.39 旧版混合噪声（old_blended_noise）采样开销（本批，实测）

`minecraft:overworld/base_3d_noise` 用的就是 `BlendedNoise`：3 个 legacy
`PerlinNoise`（2×16 个八度 + 8 个八度），单点采样最多做 8+16+16 = 40 次
`ImprovedNoise`。这是目前单次调用最贵的密度函数。

```text
BenchmarkBlendedNoiseValue-20        约 1.15 µs/op     0 B/op   0 allocs/op
```

它位于 `final_density` 的上游，每个区块只在一个 4×8×4 的粗网格上采样一次
（见 `interpolated`），因此单区块开销量级在百微秒以内；真正需要优化时，
优先看 `interpolated` 的网格复用而不是单次采样。

正确性验证：`TestOldBlendedNoiseParameters`（5 个参数落到正确字段）、
`TestNoiseSmearedWithZeroScale`（yScale=0 退化为普通采样）、
`TestBlendedNoiseDeterministic`（同种子逐点一致、不同种子不同、不超过上界）。
未验证：尚未与原版逐值对拍（缺少该节点的官方真值），将在阶段 5 用官方
服务端同种子区块对比覆盖。

### 3.40 区块级密度填充（本批，实测 + profile）

新增 `ChunkSampler`：每个 `interpolated` 节点一次算出整块 lattice，逐方块只做
索引取值 + 三线性插值（与逐点求值逐位相同，有测试保证）。

```text
BenchmarkChunkSamplerFillChunk-20     约 20.3 ms/区块   788 KB   107 allocs
   （16×384×16 = 98304 格，含 lattice 预计算）
```

过程记录：第一版四种 cache 节点全是直通，实测 67 ms/区块。`-cpuprofile` 显示
`PerlinNoise.Value` 累计占 35%、`evaluateSpline` 占 37%，原因是 `flat_cache`
包着的 `shift_a`/`shift_b`/`offset` 被**逐方块**重算。按 `euu$g`/`euu$d` 的字节码
把它们改成按 (x, z) 缓存后降到 20.3 ms（约 3.3×）。

剩余开销主要是每区块的 lattice 计算（5 个 `interpolated` 节点 × 1225 点）。

**缓存语义对齐（本批）**：按 1.21.11 客户端字节码反编译 `euu$d/e/f/g` 逐条核对后，
四种缓存现在都与原版一致：

| JSON 类型 | 原版类 | 缓存范围 | 采样坐标 |
| --- | --- | --- | --- |
| `flat_cache` | `euu$g` | 每 4 格石英列（区块内 5×5 数组） | x/z 向下对齐到 4，y=0 |
| `cache_2d` | `euu$d` | 最近一个精确 (x,z) | 当前坐标 |
| `cache_once` | `euu$f` | 当前 NoiseChunk 求值格点（单值） | 当前坐标 |
| `cache_all_in_cell` | `euu$e` | 当前单元格全部方块（4×8×4） | 格内逐方块 |

求值器逐点工作，因此 `cache_once` 用完整坐标校验单值缓存，`cache_2d` 保留整块
列地图以适配 `buildGrid` 的 y→x→z 遍历顺序（结果与原版“最近一列”一致）。
`flat_cache` 修正了此前的两处偏差：没有按 4 格 QuartPos 量化，以及在首个
调用高度而不是 y=0 求值；主世界 lattice 恰好都在 4 的倍数上，所以官方密度
快照（`TestDensityMatchesOfficialSnapshot`）前后都是 0 差异。

同一台开发机（i5-10210U，`-benchtime=100x -count=3`）改前/改后分别约
32–38 ms 与 32–39 ms/区块，差异在噪声范围内；本批目标是语义正确性与缓存
生命周期（每区块 `ResetInterpolationCache` 清空），不是吞吐提升。新增测试：
`TestFlatCacheMatchesQuartGrid`、`TestCacheOnceRevalidatesOnCoordinateChange`、
`TestCacheAllInCellMatchesPointwise`。

### 3.41 含水层逐方块判定（本批，实测）

`Aquifer.ComputeSubstance` 在密度采样之上补齐原版 `NoiseBasedAquifer` 的
流体格判定（315 个格、最近 4 格压力插值、barrier 噪声），`ChunkSampler.Substance`
把两者串起来。基准同机同种子（`-count=1`，16×384×16 = 98304 格）：

```text
BenchmarkChunkSamplerFillChunk-20    20.2 ms/区块    788 KB    109 allocs
BenchmarkAquiferFillChunk-20         22.7 ms/区块   1295 KB    154 allocs
```

即含水层额外开销约 2.5 ms/区块（+12%），分配增加约 500 KB（未逐项归因，
已知其中约 5 KB 是 315 项 `FluidStatus`/`bool`/`int64` 格缓存，
其余主要落在求值器按列缓存随 `preliminary_surface_level` 扫描产生的条目上）。

`-cpuprofile`（120 次迭代，总样本 3.09 s）里含水层自身的累计占比：
`preliminarySurfaceLevel` + `preliminarySurfaceLevelRange` ≈ 6.8%
（其中 `evaluateFindTopSurface` 6.8%，`newAquifer` 4.85%），
`ComputeSubstance` ≈ 2.6%、`computeFluid` ≈ 2.3%。也就是说额外开销主要来自
**每区块 121 列的 `find_top_surface` 扫描**：每列要用步长 8 从粗上界向下扫到
首个密度 > 0 的高度。这与原版 `NoiseChunk.preliminarySurfaceLevel` 的按列缓存
行为一致，目前没有 profile 证据支持引入额外近似（AGENTS §4.1）。

### 3.42 完整区块生成（密度 + 含水层 + 表面规则）

`Router.GenerateChunk` 把三个阶段串起来。同机同种子（区块 62,62）：

```text
BenchmarkGenerateChunk-20    38.3 ms/区块    7.99 MB/op    10517 allocs/op
```

分解（前两节实测）：密度 lattice ≈ 20.2 ms、含水层 ≈ +2.5 ms，
剩余 ≈ 15 ms 是表面规则（逐方块条件求值 + 群系查询 + 恶地/冰山扩展）。

内存主要来自 `GeneratedChunk` 的方块数组：98304 个 `SurfaceBlock`
（注册名 string + 属性 map，24 B/个 ≈ 2.4 MB），其余是求值器的按列/按格缓存
（区块生命周期内复用）。

一次优化已做：`BiomeSource` 原本每次生成区块都重新解析 7593 点的参数表
（+8 MB / +15 ms），改为缓存在 `Router` 上后降到 38 ms / 8 MB。

未做（暂无证据支持）：表面规则的条件求值没有像原版那样按"上下文更新计数"
缓存 `temperature`/`steep`/`hole`；这些条件是纯函数，缓存只影响性能不影响结果。

### 3.43 官方服务端逐方块对拍（正确性，不是性能）

用 `tools/vancmp` 读取官方 1.21.11 服务端（种子 4321）生成的区域文件，
与 `Router.GenerateChunk` 逐方块比较（官方世界配合"纯地形"数据包：
清空群系 `features`/`carvers`、关闭 `ore_veins_enabled`）：

```text
区块 (0,0)  密度符号      0 / 98304     不一致（完全一致）
区块 (-4..3,-4..3) 端到端  0 / 6291456  完全一致（修复含水层 bestSurface 后）
（历史数据：修复前 (0,0) 为 5/98304、(2,0) 70/98304、(5,0) 184/98304）
```

发现并修复：`BlendedNoise` 误用 `PerlinNoise` 的 legacy 路径
（按 `octave_n` 派生独立随机流），而官方传入的 legacy 标志是 `false`，
三个 `PerlinNoise` 顺序消耗同一随机源。修复前区块 (0,0) 有 2086 个方块不一致。

对拍方法（可复用）：
1. `default_block=stone` / `default_fluid=air` / `sea_level=-65` / 关闭含水层 /
   `surface_rule` 恒为石头 → 官方方块 = `final_density` 的符号；
2. 把子节点放大 N 倍再叠加 `y_clamped_gradient`，即可把节点**数值**编码成
   "地形高度"（每格 1/N 的分辨率），用来逐个节点定位误差。

剩余残差（每区块 0~450 个方块）集中在洞穴/含水层边界与表面规则边缘，尚未逐个定位。

### 3.44 群系降水抽样（本批，实测）

`Server.tickPrecipitation` 每 tick 固定抽样 64 个方块列（跨玩家轮转，与在线
人数无关），只在降雨时工作：

```text
BenchmarkTickPrecipitationClear-20        2.75 ns/op     0 B/op   0 allocs/op   （晴天早退）
BenchmarkTryPrecipitationNoSnow-20       51.14 ns/op     0 B/op   0 allocs/op   （单列：不降水的群系）
```

降雨时每 tick 的固定开销约 64 × 51 ns ≈ 3.3 µs（全部落在不降水的群系；
落雪/结冰的单列开销更高，包含一次 SetBlock 与广播，但每列最多堆积到 8 层
后不再变化）。与原版“每区块每 tick 一列（视距 10 约 441 列/tick）”相比，
抽样量为 1/7，因此积雪/结冰更慢——这是刻意的性能取舍，不是遗漏。

### 3.45 原版生成器接线与雕刻器修正（本批，单次测量，不是稳定基线）

本批没有做性能优化，只记录当前数据，避免把“能跑”当成“性能结论”。

`BenchmarkVanillaGeneratorChunk`（种子 4321，`internal/world` 的
`VanillaGenerator`，包含密度/含水层/表面规则/carver 与方块状态映射）：

```text
BenchmarkVanillaGeneratorChunk-20    21    54,891,047 ns/op    8,076,079 B/op    55,053 allocs/op
```

仅运行一次（`-count=1`），未做 warmup/多轮统计；该数字不能与旧的
`BenchmarkGenerateChunk`（38 ms）直接比较，因为后者不含 carver、方块状态映射
与并发会话池。

正确性侧（种子 4321，官方 1.21.11 区域文件，`tools/vancmp`）：

```text
仅 cave：   (0,0) 47 / 98304   (1,0) 180 / 98304   (2,0) 552 / 98304
           (0..5,0) 合计 1133 / 589824
仅 extra：  (0..5,0) 合计 340 / 589824
仅 canyon： (0..5,0) 合计 280 / 589824
全部 carver（旧参考世界）：(0,0) 1506 / 98304  (1,0) 1844 / 98304  (2,0) 2455 / 98304
（新“仅雕刻器”参考世界、种子 4321：区块 (0,0) 约 1465 / 98304，仍未收敛）
           (0..5,0) 合计 8204 / 589824
```

上表已通过 `tools/vancmp` 的 full 状态过滤，只比较官方已经生成到
`minecraft:full` 的区块；此前的部分“全 carver 大面积差异”来自把尚未生成完的
官方区块当成空气，已排除。

本批按反编译源码修正了 cave 数量/长度、LegacyRandomSource、canReach 半径、
椭球 `y-0.5` 中心、canyon 采样顺序/垂直半径/skip 公式，以及
`NOISE → SURFACE → CARVERS` 的顺序。最新一次源码核对把 canyon 垂直半径的
`progress` 从线性插值改为原版的 `1 - floor(0.5 - step/length) * 2`（vanilla 的
center factor 为 0，因此默认数据下数值不变，但自定义 carver 会受影响）。

单类雕刻器残差已经较小，但**三类同时启用时仍有约 8,204 / 589,824 的残差**，
远大于单类残差之和；这说明多个 carver 同源区块上的起始索引/mask 交互仍未
完全对齐。残差仍集中在 `water → stone`（gmcs 少雕出含水洞穴）与
`air → deepslate`（少雕出洞穴）。目前**不声称与原版完全一致**。

旧版 `legacy` 生成器已移除，主世界固定使用原版算法生成器。当前执行
ore/scattered_ore、部分树形（straight trunk + blob/spruce/pine foliage）、
花草 patch、spring、海草、岩浆湖、植被 patch、方块堆、圆盘与竹子；并使用
原版 FeatureSorter 全局顺序；下界与末地也已接入原版噪声/表面/地物数据。
geode、其他树形、末地结构与全部结构尚未实现。

### 3.46 FeatureSorter 与地表群系采样（本批，单次测量）

原版 `FeatureSorter` 需要“全部群系”的全局顺序；按官方实现，若每个区块对
3×3 邻域的每个 section 都采样 4×4×4 群系，单区块会额外产生约 13,824 次气候
噪声求值，开发机上使 `BenchmarkGenerateChunk` 从约 13 ms 升到约 50 ms。

当前实现保留 FeatureSorter 全局顺序，但把群系集合采样收敛为 3×3 区块的
`y=64` 地表 4×4 网格（当前执行的地物以地表/浅层为主），并缓存每区块群系集合。
同机单次测量：

```text
BenchmarkGenerateChunk-20           ~37 ms/op    8.4 MB/op    10,755 allocs/op
BenchmarkVanillaGeneratorChunk-20   ~62 ms/op    8.3 MB/op    52,784 allocs/op
```

这只是开发机单次/双次测量，不是稳定基线；地下群系地物（洞穴植被、深暗等）
尚未执行，因此这种采样不会改变当前已实现地物的集合。后续若补齐地下地物，
需要重新评估采样策略与 FeatureSorter 索引一致性。


### 3.47 原版结构/地物对齐后的区块生成性能

- 2026-11-15，种子 4321，`BenchmarkGenerateChunk`：约 55 ms/区块、
  16.5 MB/op、84k allocs/op。
- 相比 y=64 近似群系采样时的约 38 ms，增加主要来自：
  3×3 邻域逐 section 的 4×4×4 群系采样，以及全部群系地物执行；
  群系参数最近点查询已改为 6 维 KD 树，避免 7593 点线性扫描。
- 纯地形对拍（种子 4321，区块 (0,0)，关闭地物/雕刻器/结构）：
  修复含水层后纯地形为 0/6291456；开启雕刻器后仍有约 1465/98304（区块 0,0），
  仍存在 carver 残差。

- 原版矿脉接入后，`BenchmarkGenerateChunk` 仍约 55 ms/区块（矿脉密度函数复用
  区块插值 lattice）；与官方纯矿脉参考世界对比约 93/196608 方块不一致。
- 结构方块实体/战利品表、矿洞/要塞、2×2 树干接入后，当前完整生成基准
  约 112 ms/区块（10 次采样；首次运行含 3×3 邻域地物缓存构建，单次可超过
  500 ms；`BenchmarkGenerateChunkWarm` 热路径约 54 ms/区块、16 MB/op）。
  地物跨区块缓存可通过 `Router.SetRegionFeaturesEnabled(false)` 关闭用于诊断。
  结构 start 持久化目录由 `VanillaGenerator.SetStructureCacheDir` 配置；文件为
  gmcs 自有 JSON，不是 Anvil 区块。处理器依赖随机流的结构会把处理后的方块
  物化保存，文件可能较大。
  冷路径内存约 29 MB/op；这是性能回归，仍需后续 profile 优化。
  连续相邻区块生成会复用已计算的地物结果，真实区域生成的平均成本低于单区块
  冷启动基准。
- 晶洞使用独立 LegacyRandomSource NormalNoise；已加入分层/裂缝/晶芽放置测试。

### 3.48 区块生成缓存复用与登录分块发送（2026-11-16，实测）

本批针对“登录慢、进入世界后 CPU/内存异常”做了两类修改：

1. **生成热路径复用缓存**：
   - `Evaluator.ResetInterpolationCache` 改为 `clear` 复用 map；interpolated
     的 `denseGrid` 按节点复用缓冲区；
   - 内嵌 `configured_feature`、`simple_random_selector`、
     `random_boolean_selector` 的 JSON 解析结果按原始 JSON 缓存；
   - `surface_rule` 每个噪声设置只解析一次，不再每区块重新解码/构建规则树；
   - 结构 start 全局缓存限制为 256 项，结构高度用的基础地形缓存限制为
     16 个区块，避免探索时无限增长。

种子 4321（与旧记录同机对比）：

```text
BenchmarkGenerateChunk-20           86 ms/op    10.6 MB/op    18,369 allocs/op
BenchmarkGenerateChunkWarm-20       39 ms/op     4.8 MB/op     9,550 allocs/op
BenchmarkVanillaGeneratorChunk-20  170 ms/op    20.5 MB/op    58,869 allocs/op
```

旧记录为热路径约 55 ms、16 MB/op、84k allocs/op；冷路径约 363 ms、82 MB/op。
注意 `BenchmarkVanillaGeneratorChunk` 仍逐个生成不同坐标，包含首次邻域地物
构建成本；这些数字是本次单机测量，不是稳定基线。

2. **登录分块发送**：视距 > 3 时 `syncChunks` 只同步发送中心 3 环（7×7）区块，
其余区块放入后台 `streamChunks` 队列，按 Chunk Batch 分批发送；预取窗口
限制为“立即发送数 + 64”，避免登录瞬间把整个视距一次性压入生成队列。
小视距（≤3，测试路径）保持一次性发送。
3. **出生点搜索**：`FindSpawn` 不再对每个候选列调用完整 `SurfaceY`。原版生成器
提供基于群系源的 `SpawnHint`，先跳过海洋/河流候选；种子 4321 下搜索从
48.8 秒降到 1.7 秒（临时测量，生成区块 4 个）。`spawnPositionFor` 也不再
持有 `worldMu` 进行搜索，慢搜索不会阻塞其他维度/区块加载。

正确性侧：纯密度符号与官方地形 datapack 世界对比仍为 0/884736 不一致；
关闭地物/雕刻器/结构后的地表规则残差约 226/884736。完整世界（含官方地物、
矿脉、雕刻器、结构）仍有明显残差，本批没有改变这一事实。

### 3.49 复杂树木放置器与真实 gmcsload 压测（2026-11-16）

本批把 fancy/forking/dark oak/giant/mega jungle/cherry/mangrove 等复杂树木
树干与树冠放置器按 1.21.11 反编译实现，并将随机数消费顺序改为原版
`height → foliageHeight → foliageRadius → trunk → foliage`。新增
`TestComplexTreePlacersProduceCanopy`；仍在 `go test ./...` 与 `-race` 中通过。

生成基准（种子 4321，同机单次）：

```text
BenchmarkGenerateChunkWarm-20   约 39 ms/op   4.9 MB/op   9.5k allocs/op
BenchmarkGenerateChunk-20       约 86 ms/op   10.8 MB/op  18.3k allocs/op
```

真实 `cmd/gmcsload` loopback（服务器 `view_distance=6`、离线模式、固定种子 4321、
全新世界；移动间隔 50 ms，视距区块持续增量发送）：

| 客户端 | 成功进入 | 压测时长 | RSS 峰值 | 结果 |
| ---: | ---: | ---: | ---: | --- |
| 20 | 20/20 | 20 s | 约 252 MB | 无断线/错误日志 |
| 50 | 50/50 | 25 s | 约 257 MB | 无断线/错误日志 |

这是单机 loopback 观测值，不代表公网延迟、真实客户端渲染或长时间运行；
压测结束后空闲释放按阶段回落到约 43–64 MB。

正确性侧仍未收敛：carver 与官方“仅 cave”参考世界仍有约 1.5% 方块差异；
完整官方世界残差约 8.6%（含官方地物/矿脉/雕刻器/结构）。本批没有声称
“区块生成已与原版完全一致”。


### 3.50 实际测试中的悬空方块与空闲内存释放修复（2026-11-17）

实际进入世界后观察到地表上方出现大量不属于原版地形的方块，并伴随退出后
内存不回落。逐项定位后修复了以下问题：

1. **sculk patch 悬空生成**：`sculkReplaceable(air)` 曾返回 true，且没有
   `SculkPatchFeature.canSpreadFrom` 检查；`height_range` 在 y=0..256 随机
   选点后，空气也会被写成 sculk。现在空气/水之外还需有完整碰撞面，且
   催化剂/稀有生长物必须有下方支撑；回归测试
   `TestSculkPatchDoesNotReplaceAir`。在种子 4321、225 个区块的扫描中，
   该修复移除了约 12.6 万个悬空 sculk 方块。
2. **滴水石悬空柱**：`large_dripstone`/`dripstone_cluster` 原先直接从随机
   高度向上堆方块；现在要求起点是空气/水，并用
   `findDripstoneSupport` 找到洞穴顶/底，只在支撑面之间生成；`pointed_dripstone`
   也必须有贴附面。新增 `TestLargeDripstoneDoesNotFloatInAir`。
3. **草/花等 simple block 缺少 canSurvive**：`SimpleBlockFeature` 原版会检查
   目标方块的支撑；此前只检查目标位置是空气，导致 `random_patch` 从高地形
   向低地形扩散时在空气中生成草、花、矮植物。现在对常见地表植物检查
   下方草/土/沙等支撑，并补齐双格植物上半部分；新增
   `TestSimpleBlockRequiresGroundSupport`。同一 225 区块扫描中，悬空草/花
   从约 2600 个降为 0，剩余高于基础地形的方块均为树木/树叶/蜂巢等树木地物。
4. **高度图只增不减**：`GeneratedChunk.SetBlock` 清空最高方块时现在会同步
   降低高度图；否则后续 `heightmap` 地物会按已经不存在的高点放置。新增
   `TestSetBlockAirLowersHeightmap`。
5. **空闲内存释放**：
   - `featureResultCache` 增加 `clear()`；`Router.ClearCaches()` 清空地物结果
     和区块级临时缓存；
   - `VanillaGenerator.ReleaseCaches()` 清空 `heights` 与共享地物缓存，
     `unloadAllChunks` 在每个空闲世界卸载后调用；
   - 结构高度缓存从“16 个完整 `GeneratedChunk`（每块约 3 MB）”改为
     “64 个 16×16 高度图（每块约 2 KB）”；
   - 每个生成会话结束调用 `ClearTransientCaches()`，不再让 `sync.Pool`
     长期持有结构高度图/群系集合；
   - 空闲阶段 1/4 调用一次 `debug.FreeOSMemory()`，把已释放堆页归还 OS。

实测（`cmd/gmcsload`，20 客户端、10 秒、全新世界、`view_distance=6`）：

```text
压测结束 RSS 峰值       约 242 MB
退出后 ~30 秒（阶段 1） 约 55 MB
之后 2 分钟稳定在       约 55 MB
```

该测量是单机 loopback，不是公网/真实客户端长时间测试；但确认空闲释放
不再停留在生成峰值。

仍需强调的是：上述修复针对“悬空且不属于原版地形”的方块；复杂树木的
跨区块树冠顺序、树叶 `distance` 更新和部分装饰器仍未逐方块对齐，
carver/结构/矿脉残差也仍然存在。

### 3.51 区块生成吞吐与预取优先级（2026-11-18）

针对“生成器占用高、快速移动时生成跟不上”的一轮优化：

1. **复用邻域地物完整结果**：`featureResult` 现在缓存中心区块的完整写入
   （包括自身），中心区块再次生成时直接重放，不再重复执行全部 204 个
   地物；同时保留最多 16 个已应用自身地物的 `prepared` 区块，供邻域结果
   变为中心时直接复用，省掉一次完整基础地形生成。地物结果缓存从 96 降到
   32 项，降低常驻 map 内存。
2. **地物/群系缓存**：跨会话共享区块群系集合，避免 8 个预生成 worker
   对同一区块重复采样约 1500 个 quart 点；空闲时一并清理。
3. **噪声热路径**：
   - 在 Router 构造时把 `NormalNoise` 指针绑定到节点，移除每个采样点的
     `NoiseRegistry` 全局 mutex；
   - 每个 Evaluator 增加本地无锁噪声缓存；
   - `wrap` 对 ±33554432 内的坐标走恒等快路径；梯度表改为 float64；
   - `ImprovedNoise` 的 blendXYZ 路径展开为直接三次插值，避免闭包/数组；
   - spline 控制点查找改为二分。
4. **地形高度图**：`GeneratedChunk` 增量维护 OCEAN_FLOOR_WG 高度图，
   矿石 `validColumn` 不再逐列扫描 384 格；移除生成过程中冗余的全量
   `RecalculateHeights`（SetBlock 已同步维护）。
5. **预取优先级**：`World` 增加高优先级队列，`PrefetchPriority` 用于当前
   可见/即将进入的区块；预生成 worker 先消费高优先级队列。跨区块移动时
   新环带不会再排在旧远景预取之后。
6. **接线层**：`ForEachNonAir` 跳过空气方块，减少区块转换时的注册表查询。

同机单次基准（种子 4321/1234，非稳定基线）：

```text
BenchmarkGenerateChunkWarm-20       约 24 ms/op   2.6 MB/op   2.8k allocs/op
BenchmarkGenerateChunk-20           约 43 ms/op   6.4 MB/op   7.4k allocs/op
BenchmarkVanillaGeneratorChunk-20   约 81–84 ms/op（连续路径）  14 MB/op
```

优化前同口径约为 warm 39–43 ms、cold 52–86 ms、连续
`VanillaGeneratorChunk` 200 ms 左右（不同 benchtime 下不可直接比较）。
真实 20 客户端、`view_distance=10`、20 秒 loopback 登录风暴 RSS 峰值约
390 MB（优化前约 425 MB），无断线/ERROR。

根据真实 pprof（20 客户端、视距 10）：
`runtime.procyieldAsm` 曾占约 16.9%（`NoiseRegistry.Noise` 全局锁竞争），
本地噪声指针缓存后该热点不再出现；剩余主要成本是密度/噪声、群系 KD 树
与地物执行。这里没有宣称生成器已追平原版或所有移动场景都不会等待；
真实客户端渲染、不同网络和长时间跑图仍需继续观测。

### 3.52 光照引擎（2026-11-20）

本批加入区块天空光/方块光引擎与 Light Update 下发：

1. **存储与属性**：`Chunk` 按 section 保存 nibble 天空光/方块光数组；
   `light.go` 建立方块状态 `emission/opacity` 表。普通不透明方块按碰撞形状
   遮挡，水/树叶/细雪等使用显式近似；常见光源（火把、萤石、岩浆、营火、
   蜡烛、发光地衣、紫水晶簇、铜灯、熔炉族等）按状态 `lit`/浆果属性发光。
2. **初始化**：天空光按列从世界顶部向下衰减，下界/末地没有天空光；方块光
   从所有发光方块做 BFS。开阔天空区块跳过水平 BFS，避免无意义的邻域扫描。
3. **增量更新**：方块修改只在新旧 `opacity/emission` 变化时进入 BFS；
   移除旧光后从边界/邻居重新播种，跨区块更新已加载邻居；无光照影响的红石/
   门类状态变更直接返回。
4. **协议**：区块数据发送真实 sky/block light mask、empty mask 与数组；
   方块修改广播 Block Update 后，若该区块有 dirty light section，追加发送
   `Light Update`（0x2F，仅变化的 section）。下界/末地天空光掩码为空。
5. **玩法联动**：自然刷怪与结构刷怪笼检查局部 sky/block light；敌对生物
   需要 ≤7、被动生物需要 ≥9，夜晚天空光按 skyDarken=11 折算。
6. **加载边界**：新区块加载后与已加载四邻域交换边界光照，只对光照不同的
   格子播种；平坦地形不会产生额外队列。

测试：
`TestChunkLocalLightSkyAndBlock`、`TestWorldIncrementalLight`、
`TestWorldLightCrossesChunkBoundary`、`TestWorldLightPropagatesWhenNeighborLoads`、
`TestNetherHasNoSkyLight`、`TestBlockUpdateSendsLightUpdate`、
`TestConcurrentPlayersReceiveLightUpdates`，以及原始区块数据包结构测试。

基准（同机、单次采样的非稳定基线）：

```text
BenchmarkVanillaGeneratorChunk-20        约 96.8 ms/op
BenchmarkChunkEnsureLightVanilla-20      约 99.5 ms/op   # 含生成，光照约 2.7 ms/区块
BenchmarkEncodeChunkDataPacket-20        约 0.65 ms/op   # 60+ allocs，含真实光照
```

真实压测（`cmd/gmcsload`，20 客户端、视距 8、60 秒随机漫游、loopback）：

```text
成功进入世界 20/20，失败 0，服务器无 ERROR/panic
RSS 峰值约 464 MB（测试机，含初始视距区块与光照数组）
```

当时的已知限制：光照属性表不是官方逐状态数据（特殊形状/树叶/水生植物
仍需校准）；光照数组未持久化，重载时重新计算；Light Update 同步执行。
其中前两项已在后续批次解决：2026-12-10 前后已用官方 BlockLight/BlockMotion
快照替换并逐状态对拍，光照 nibble 数组随区块负载 v14 持久化；Light Update
的超大范围红石/爆炸更新与 tick 预算仍未完全解耦，真实客户端视觉与长时间
跨维度跑图仍需验证。

### 3.53 配方、生物、移动与结构处理器补全（2026-11-20）

本批在不改变既有协议路径的前提下补齐若干原版行为：

1. **配方**：
   - 从 1.21.11 数据包新增 32 个 `crafting_transmute`（16 色 bundle / 潜影盒 +
     对应染料），生成表见 `internal/registry/recipes_transmute_generated.go`；
   - 合成格新增 `crafting_special_repairitem`：两件同类、数量 1 的可损坏物品
     按原版公式合并剩余耐久（额外 5% 最大耐久），附魔取较高等级；
   - 切石/锻造/烹饪/有序/无序路径不变。
2. **生物**：新增鸡、兔；使用现有被动生物游荡/逃跑/持久化框架，加入自然生成、
   刷怪蛋、音效、掉落（羽毛/鸡肉、兔皮/兔肉/兔脚）和实体跟踪。
3. **移动**：服务端上升校验对 `minecraft:climbable`（梯子/藤蔓/脚手架）豁免，
   不再把沿梯子连续上升误判为飞行。
4. **结构生成**：processor_list 新增 `capped(rule)`，按 `limit` 限制改写数量，
   覆盖 trail ruins 等数据包的 capped archaeology processor；仍不处理
   block_entity_modifier 与完整嵌套 delegate。

测试新增：
`TestMatchCraftingTransmute`、`TestRepairCraftingResult`、
`TestClimbableAllowsSustainedRise`、`TestCappedRuleProcessorLimitsChanges`，
并更新生物种类数量断言。

验证：`go test ./...`、`go test -race ./...`、`./scripts/test.sh --no-race` 通过。
未验证：真实客户端对新增配方书显示/染色 NBT 的视觉行为，以及鸡/兔的完整
原版 AI（产蛋、兔子跳跃、幼年变体）尚未实现。

### 3.54 难度、游戏规则与状态效果（2026-11-21）

本批不改变区块/实体编码热路径，新增协议与状态机；没有性能基准意义上的
吞吐提升声明。设计要点：

- **难度**：`Server.difficulty`/`difficultyLocked` 使用原子字段；Change Difficulty
  包在 Join、Respawn 与跨维度 teleport 后发送。和平难度在 `tickMobs` 中直接
  移除敌对生物（不再进入 AI 热路径），自然刷怪选择改为被动生物。
- **游戏规则**：7 条规则使用 atomic 字段，不进入热循环锁；`/gamerule` 查询/设置
  与 `level.json` 持久化（JSON RawMessage，旧存档缺省默认值）。
- **状态效果**：固定 40 槽数组（`[40]mobEffectInstance`）而非每个玩家 map；
  效果查找/更新受既有 `stateMu` 保护；tick 只做整数倒计时和少量周期结算，
  不产生每 tick 堆分配。毒/凋零伤害在解锁后走既有 `damagePlayer` 路径，
  抗性倍率在 `stateMu` 内直接读取，避免额外锁。
- 效果 ID 来自官方 `reports/registries.json` 的 `minecraft:mob_effect`
  protocol_id；持续时间/等级来自 1.21.11 `Potions` 构造；燃烧/饥饿公式见
  `FireBlock`/`FoodData` 反编译。

新增测试：`TestEncodeChangeDifficulty`、`TestJoinSendsChangeDifficulty`、
`TestPeacefulRemovesHostileMobs`、`TestHungerDifficultyRules`、
`TestGameRuleCommandAndPersistence`、`TestDoDaylightCycleStopsWorldAge`、
`TestKeepInventoryPreventsDeathDrops`、`TestMobGriefingPreventsCreeperBlockDamage`、
`TestGameRuleCompletion`、`TestPotionEffectApplyTickAndRemove`、
`TestDrinkPotionAppliesEffects`、`TestFireResistanceBlocksFireDamage`、
`TestMilkClearsEffects`、`TestEffectPersistenceRoundTrip`。

验证：`go test ./...`、`go test -race ./internal/protocol ./internal/server` 通过；
oracle 对 Change Difficulty/Update/Remove Mob Effect 通过。

已知限制：效果只覆盖玩家，未覆盖生物；吸收/生命提升/跳跃提升/飘浮等属性修饰
未接入；喷溅/滞留药水与药箭未实现；Gamerules 只覆盖 7 条，未实现的原版规则
不会出现在 `/gamerule` 补全中且显式报错；`doDaylightCycle=false` 当前同时冻结
`worldAge`（未拆分 gameTime/dayTime），这是已知近似。

### 3.55 吸收效果与落叶支撑修复

- 吸收值保存在 `session.absorption`（受既有 `stateMu` 保护），伤害路径在
  同一把锁内先扣除吸收再扣生命，不增加热路径锁次数；吸收值随玩家记录
  `Absorption` 字段保存，旧记录缺省为 0。
- `leaf_litter` 生成继续使用 `simpleBlockCanSurvive`；新增支撑移除和玩家
  放置检查，避免地面被破坏或放置在空中后留下悬空落叶。
- 新增 `TestAbsorptionShieldsGoldenAppleDamage`、
  `TestLeafLitterDropsWhenSupportRemoved`。

没有性能提升声明；吸收检查只在伤害路径执行，落叶检查只在方块破坏/放置
路径执行，不在 Tick 热循环中扫描全图。

### 3.56 gmcsload 行为模拟扩展

`cmd/gmcsload` 在原有登录、移动、Keep Alive 与 Chunk Batch 应答之外，新增：

- 周期发送 Client Tick End（默认 20 Hz）、Player Input（疾跑/潜行）、视角旋转；
- 近似原版跳跃弧线（初速度 0.42、重力 0.08、阻力 0.98）；
- 跟踪 Add Entity / Entity Position Sync / Remove Entities，攻击最近的 4.5 格内实体；
- 周期挥手、离线未签名聊天与重复命令；
- 跟踪 Update Health / Player Combat Kill，死亡后自动发送重生请求；
- 报告死亡、重生、攻击、聊天/命令次数。

这些是行为覆盖扩展，不代表吞吐基线变化；原 3.7 的 50 玩家数据仍对应旧行为。
新增单元测试覆盖聊天编码、Add Entity/Position/Remove 解析、跳跃弧线与最近实体选择。

### 3.57 苍白花园树装饰器

- `parseTreeConfiguration` 补充 `ground_probability` / `leaves_probability` /
  `trunk_probability`，并实现 `minecraft:pale_moss` 树装饰器：
  - 原版先按 ground_probability 执行地面 patch；gmcs 保留该随机消费顺序，
    地面苔藓仍由群系 `pale_moss_patch` 地物负责；
  - 对树干/树叶下方按概率向下挂 `pale_moss_carpet`（`bottom=false/true`）。
- 实现 `minecraft:creaking_heart`：打乱树干原木位置，选择六邻域全为原木的
  中心替换为 `creaking_heart`（dormant、axis=y）。
- 新增单元测试 `TestPaleMossDecoratorPlacesHangingCarpet`、
  `TestCreakingHeartDecoratorReplacesInteriorLog`。
- 临时扫描种子 4321 的 pale garden 区域，生成的区块中出现
  `pale_moss_carpet`、`creaking_heart` 与 `leaf_litter`，未发现 panic。

未声称 pale moss 地面 patch 的逐方块形状已与官方完全一致。

### 3.58 异步会话写队列与安全加固

- Play 阶段为每个会话启动 writer goroutine，队列容量 1024 帧；Tick/广播只
  非阻塞入队。队列满或单次写/Flush 超过 5 秒即关闭连接。
- 写截止时间覆盖 `Write` 与 `Flush`；主动断连帧通过队列末尾的 close 标记
  写出，避免“先写断连包、随后立即 Close”导致包丢失。
- 配置阶段使用不可续期的 60 秒绝对截止时间，并限制每 IP 预认证连接数。
- 压缩帧在归还池化 buffer 前完成最终复制。
- 这些改动没有声称改变正常客户端吞吐；尚未对真实慢客户端做带宽/延迟矩阵
  测试，只有单元测试验证入队不阻塞与队列边界。

### 3.59 移动类状态效果

- `movementSpeedMultiplier`：速度每级 +20%，缓慢每级 -15%，合计下限 1%；
  接入 `acceptMove` 的逐 tick 位移上限。
- `jumpRiseLimit`：跳跃提升每级增加 0.35 格腾空上升预算；飘浮期间跳过
  普通跳跃的飞行检测（客户端效果负责上升）。
- 缓降期间 `updateFallState` 直接清除下落跟踪，不累计摔落伤害；效果结束
  后从当前高度重新开始判定。
- 新增 `TestMovementEffectModifiers`，覆盖速度 II、缓慢 III、跳跃提升 II
  与缓降短路。
- 未实现生命提升属性 / 客户端属性同步、喷溅与滞留药水、药箭和效果粒子。

### 3.60 官方逐状态光照数据（2026-11-29）

- 新增 `tools/vgoracle/BlockLight.java`：对官方 1.21.11 服务端 jar 执行
  bootstrap 后，反射读取 `Block.BLOCK_STATE_REGISTRY`，逐状态调用
  `BlockStateBase.getLightEmission()` / `getLightBlock()`，导出
  `id emission block` 快照。
- `tools/genregistries` 新增 `-light <snapshot>`：读取快照并生成
  `internal/registry/light_generated.go`，按状态 ID 交错保存两个
  `[]uint8` 值；运行时 `BlockLightAttributes(state)` 只做一次边界检查和
  两次下标访问，不再做字符串/属性匹配。
- 规模：29671 个方块状态，运行时表 59342 字节（约 58 KiB），生成源码约
  180 KiB；官方快照 gzip 后约 71 KiB，放在
  `internal/registry/testdata/block_light_1.21.11.txt.gz`。
- 正确性：`TestBlockLightMatchesOfficialSnapshot` 对全部 29671 个状态逐项
  比对快照，并断言表长度 = 方块状态总数；`TestBlockLightSpecialStates`
  覆盖树叶、水、单/双台阶、积雪层、冰、黏液块、屏障、火把、萤石、
  海晶灯、末地传送门、光源方块，以及熔炉/红石矿/红石灯/铜灯/蜡烛/营火的
  lit/unlit 状态。
- 基准（`BenchmarkChunkEnsureLightVanilla`，同机、`-benchtime=5x`、
  两个样本，包含区块生成 + 光照初始化）：

  | 版本 | ns/op | B/op | allocs/op |
  |---|---:|---:|---:|
  | 手工表（HEAD 基线） | 727,472,358 / 727,940,692 | 108,604,708 / 108,529,972 | 151,076 / 150,877 |
  | 官方逐状态表 | 720,683,249 / 723,790,949 | 108,509,161 / 108,500,433 | 151,064 / 150,874 |

  差异在测量噪声范围内，没有观察到回退；该 benchmark 的主要成本仍是区块
  生成，不用于宣称光照传播本身的加速。
- 测试基础设施：`expectPlayPacket` 的等待上限从 5 秒调整为 20 秒。race
  模式下首次生成主世界/下界区块可能超过 10 秒，原上限会把正常生成误判为
  丢包；该调整只影响测试等待，不改变生产代码路径。
- 已知限制：官方数据只替换了方块状态的 `lightEmission`/`lightBlock`；
  光照数组持久化、异步限流调度和真实客户端视觉验证仍按 TODO 光照引擎
  条目中的剩余项处理。

### 3.61 光照玩法判定与海平面数据化（2026-11-29）

- **农业光照**：`cropLightLevel` 从“上方整列无方块”改为原版
  `Level.getRawBrightness(pos,0) = max(blockLight, skyLight)`；新增
  `World.RawBrightnessAt`，一次区块查找同时读取两个 nibble 数组，避免
  每株作物两次 `World.LightAt`。区块未加载/光照未就绪时返回 0，作物不生长。
- **阳光燃烧**：僵尸/骷髅的 `Mob.isSunBurnTick` 天空判定从“头顶有碰撞方块”
  改为光照引擎 `canSeeSky`（天空光 15）。石头/树叶降低天空光时不点燃；
  玻璃 lightBlock=0，天空光仍为 15，因此玻璃屋顶下仍会点燃。
- **自然刷怪**：敌对生成改为 `Monster.isDarkEnoughToSpawn` 语义：
  `monster_spawn_block_light_limit`、`monster_spawn_light_level`
  （`IntProvider` 采样）、天空光随机门槛、雷暴时 skyDarken=10；参数来自
  官方 `data/minecraft/dimension_type/*.json`，已加入
  `internal/world/vanilla/data/worldgen.json.gz` 的 `dimension_types`。
- **海平面**：各维度 `sea_level` 直接读取 `noise_settings`：
  overworld 63（最高水方块 62）、nether 32、end 0；`world.SeaLevel` 改为 63，
  Login/Respawn 的 `SpawnInfo.SeaLevel` 按维度调用 `Dimension.SeaLevel()`。
- 测试：`TestPlantAndGrowCropWithTorchLight`、`TestCropDoesNotGrowInDarkRoom`、
  `TestCropLightUnloadedChunkConservative`、`TestSunBurnUsesSkyLight`、
  `TestSpawnLightUsesDimensionLimits`、`TestSpawnLightUnloadedChunkConservative`、
  `TestDimensionSeaLevelsFromData`、`TestSpawnInfoSeaLevelPerDimension` 等。
- Benchmark（同机，`-count=3`；基线与当前工作树分两次运行）：

  | 基准 | HEAD 基线 | 本批 |
  |---|---:|---:|
  | `BenchmarkCropTick256` | 26,583 / 26,727 / 26,550 ns/op | 26,473 / 26,437 / 26,498 ns/op |
  | `BenchmarkServerTick` | 16,316 / 16,971 / 16,768 ns/op | 16,048 / 18,030 / 17,738 ns/op |

  `CropTick256` 未回退；`ServerTick` 的样本波动较大，均值与基线同量级，
  未观察到稳定回退。两者 `allocs/op` 均保持 0/1。
- 已知限制：`skyDarken` 仍用昼/夜二值近似（白天 1、夜晚 11），未读取
  原版 timeline 的连续 `sky_light_level`；自然刷怪候选点仍在地表附近，
  未实现完整洞穴刷怪循环。

### 3.62 配方书 craftingRequirements 与蜂蜜瓶

- Recipe Book Add 的每条条目现在携带 `craftingRequirements`
  （`Optional<List<Ingredient>>`）：
  - 有序配方按 `Cells` 展开每个原料格，重复原料也按次数列出；
  - 无序配方使用完整原料列表；
  - 烹饪配方使用单条原料集合；
  - 锻造升级配方使用模板/基底/添加物。
  客户端据此用 `StackedItemContents` 计算配方是否可合成，改善配方书高亮/过滤。
- 协议新增 `EncodeRecipeBookAdd` 的 optional/HolderSet 编码与测试：
  `TestEncodeRecipeBookAddCraftingRequirements`；
  客户端逐字段解码测试也覆盖 requirements 列表。
- 新物品功能：蜂蜜瓶可饮用，恢复饥饿/饱和度、清除中毒效果，并把物品替换为
  玻璃瓶；新增 `TestHoneyBottleClearsPoisonAndReturnsBottle`。
- 数据包体积增加发生在登录/配方书一次性下发，不在 Tick 热路径；未新增可观测
  Tick 开销。未做真实客户端视觉验证。
- 已知限制：配方书仍默认全部解锁，没有进度/解锁与通知/高亮事件；
  Place Recipe 仍只处理合成配方。

### 3.63 药箭配方与命中效果

- 新增 `crafting_special_tippedarrow`：合成格为 3×3、中心为滞留药水、其余
  8 格为普通箭时，产出 8 支 `minecraft:tipped_arrow`，并复制中心药水的
  `PotionID`（现有 `minecraft:potion_contents` 组件）。
- 弓现在识别普通箭与药箭；发射时把箭矢物品的药水 ID 写入飞行实体，
  命中玩家后通过既有 `applyPotionEffects` 施加对应效果。
- 药箭 ID 随飞行箭矢持久化（`arrowRecord.potion`，旧 JSON 缺省为 0），
  不改变区块存储版本。
- 测试：`TestTippedArrowCraftingRecipe`、`TestBowFiresTippedArrow`、
  `TestTippedArrowHitAppliesPotion`。
- 已知限制：药箭命中生物暂不施加效果（生物状态效果模型未实现）；
  喷溅/滞留药水已实现直接投掷，滞留效果云暂未发送客户端粒子。

### 3.64 区块生成 3×3 邻域并行（2026-12-03，实测）

- 冷启动每区块需要生成中心 + 8 个邻域 base chunk 与地物；此前串行执行。
- 现在为 8 个邻域各自创建 `Router.NewSession()` 并行生成，合并时按固定
  `dz → dx` 顺序 replay，保证重叠写入覆盖顺序与串行结果一致。
- `BiomeSource.cloneFor` 共享只读参数点/KD 树/气候表，复制会话缓存；
  `featureCache` 继续使用内部锁共享，避免并发写群系缓存。
- 开发机 i5-10210U：

```text
BenchmarkGenerateChunk（单次冷启动）：5.3 s → 2.8 s
BenchmarkGenerateChunk（3 次平均）：约 1.0 s
BenchmarkVanillaGeneratorChunk（单次）：1.67 s
BenchmarkVanillaGeneratorChunk（3 次平均）：约 0.99 s
热路径区块生成：约 60–70 ms
```

- 代价：并行冷启动峰值内存约 400 MB；后续可继续降低邻域并行度/复用 base
  区块以减少峰值。

### 3.65 基础地形缓存与邻域预取（2026-12-03，实测）

- 问题：3×3 地物的 `featureWorld.chunkAt` 为越界查询按需生成基础地形，
  同一邻域在中心地物执行与邻域地物执行两条路径被重复计算；结构起点
  高度图也会再次生成同一区块。
- 新增共享 `baseChunkCache`：保存只含密度/含水层/表面/雕刻器的
  `GeneratedChunk` 快照，按 FIFO 限量 28 块；同一区块用 `sync.Once`
  单飞，避免 8 个邻域会话同时为同一坐标运行密度函数。
- 中心区块执行地物前并行预取 5×5 基础地形（每个邻域地物还会读取
  自己的 3×3）；固定数量 worker 复用求值会话，`ensureFeatureResult`
  复用快照的副本，结构 `startHeight` 复用快照计算高度图。
- 地物结果缓存按实际 3×3/环形预取访问收敛到 32，prepared 区块缓存 16；
  `VanillaGenerator` 的 worker 会话不再每区块清空 transient 缓存，
  structureTerrain/biomeSetCache 在 `ReleaseCaches` 时统一释放。
- 开发机 i5-10210U（4 核 8 线程）：

```text
连续生成相邻区块（BenchmarkGenerateChunkSequential，20 次）：
  优化前 663.7 ms/区块  → 约 394 ms/区块（约 2.5 区块/s）
  分配 93.0 MB/op       → 约 43.1 MB/op
冷启动单区块（BenchmarkGenerateChunk，1 次，新 Router）：
  约 1.78–1.89 s         → 约 1.16–1.22 s
温路径单区块（BenchmarkGenerateChunkWarm）：
  约 79 ms/op（约 12.7 区块/s）
```

- 运行时全局串行完整区块生成，单区块内邻域/基础地形预取各限 2 个
  worker；异步预取 worker 8→2。生产视距登录只同步中心区块，其余流式
  发送，避免登录时串行生成数十个冷区块。
- 单玩家 loopback 压测（view_distance=10）：峰值 RSS 约 341 MB（此前
  用户实测约 1 GB），最终约 197 MB；CPU 约 3.2 核（i5 8 线程）。
- 60 个连续区块后保留堆随缓存收敛进一步下降；基础地形快照 28 块，
  prepared 16 块，地物结果 32 条；运行时峰值 RSS 约 341 MB。
- 代价与收益：缓存容量按实际 5×5 预取与环形访问收敛，内存下降近四成；
  连续生成吞吐保持并略有提升，冷启动约 1.2 s；分配量约减半，降低后台
  预生成与 Tick 线程争抢 CPU/触发 GC 的概率。
- 缓存 map/淘汰序列按容量预分配，中立生物判定改为查表；顺序生成
  218–221 ms/区块，保留堆仍约 195 MB。
- 测试：`TestBaseChunkCacheSingleFlight`、`TestRegionFeatureCacheDeterministic`；
  连续生成基准见 `BenchmarkGenerateChunkSequential`。

### 3.66 地图/Boss 血条/补全热路径优化（2026-12-03，实测）

- **Boss 血条**：`tickMobs` 每 tick 会为每个玩家同步 Boss 条。无 Boss 时原实现
  仍分配 `map`/切片；现在快照在 `mobs` 与末影龙都为空时直接返回，单玩家无
  Boss 情况下 `syncBossBars` 不再分配候选 map。
- **地图颜色**：128×128 采样原先逐像素执行 `BlockNameByState` 二分查找与
  字符串前缀匹配；新增按方块状态 ID 缓存 MapColor 基色（首次约 3 万项，
  之后 O(1)）。
- **地图刷新**：完整采样一次约 1.2 ms；周期从 2 秒调整为 5 秒，避免大量
  玩家同时手持地图时把刷新集中到同一 Tick。
- **命令补全**：物品名与方块名补全列表改为 `sync.OnceValue` 有序快照，
  Tab 请求不再每次遍历并排序注册表。
- **生物水流漂流**：先用碰撞盒覆盖方块的快速水检查排除干燥环境，再进入
  完整 `fluidFlowVector`；陆地生物每 tick 不再承担完整流向计算。

开发机 i5-10210U（单次运行，非稳定基线）：

```text
BenchmarkServerTick：48.8 µs/op, 339 B/op, 2 allocs/op
                 → 40.4 µs/op, 225 B/op, 1 alloc/op
BenchmarkMapRender：1.38 ms/op, 9.7 KB/op, 0 allocs/op
                 → 1.19 ms/op, 9.7 KB/op, 0 allocs/op
BenchmarkServerTickManyPlayers：713 µs/op → 699 µs/op
```

- 测试：`BenchmarkMapRender`；现有 Boss/地图/补全/水流测试保持通过。
- 说明：以上为 micro-benchmark，真实玩家地图持有率、Boss 数量与客户端
  渲染仍是不同负载；不以单次数字声称生产吞吐提升。

### 3.67 实体跟踪集合、索敌快照与密度节点数值化（2026-12-05，实测）

本批不改变协议与游戏行为，只优化 tick/区块生成热路径，并顺手修复两处
健壮性问题。测量环境：i7-12700F（20 线程）、Go 1.27.4、Linux；修改前后
使用同一台机器与同一组基准命令。

**改动**

1. **实体跟踪集合改为“map 下标 + 切片遍历”**（`trackedIDSet`）：
   之前每 tick 对每名玩家直接 `for id := range tr.ids` 遍历 map，再做
   `alive` map 查找。100 名玩家同处 64 格时，单 tick 约 1.3 万次 map 迭代。
   现在成员判定仍是 O(1) map，顺序遍历改为连续切片；删除采用交换到末尾
   并在 O(1) 内维护下标。下标值用 `int32`（比 `int` 少一半值内存）。
2. **生物索敌的玩家快照**：`tickMobs` 原先在“生物 × 玩家”内层循环里逐次
   读取玩家维度/位置/可攻击性，并对每个组合取 `stateMu` 查隐身效果
   （100 玩家 × 32 生物 = 3200 次加锁/tick）。现在每帧只构建一次玩家快照
   （位置、维度、可攻击、隐身），金盔甲对猪灵懒计算（无猪灵时零成本），
   并把距离判断提前到最外层短路。没有生物也没有末影龙时直接跳过快照构建，
   避免空服务器为每名玩家做无意义的 `stateMu` 加锁。
3. **密度函数节点数值化**：`Node.Kind nodeKind` 在解析阶段一次性编码，
   `Evaluator.Evaluate` 的字符串 `switch` 改为整数跳转；测试里手工构造的
   节点未设置 Kind 时回退按 Type 解析，不改变语义。
4. **NBT 深度上限**（安全，非性能）：`SkipNBT`/`skipNBTValue` 限制嵌套
   512 层（与原版 NbtAccounter 默认值一致），避免恶意深层 Compound/List
   导致递归栈溢出。新增 `TestSkipNBTDepthLimit`、`TestSkipNBTDeepList`。
5. **日志轮转失败恢复**（可靠性）：`RotatingWriter.rotate` 先关闭文件再
   重命名；此前删除备份/重命名失败会把日志永久写向已关闭句柄。现在失败
   路径会尽力重新打开原路径，写路径也对 `w.file == nil` 返回错误而不是
   崩溃。新增 `TestRotatingWriterSurvivesRotationFailure`。

**基准（修改前 → 修改后）**

修改前后用 `git worktree` 在**同一时刻、同一台机器**分别构建 030efee 与
工作树，避免 CPU 频率/后台负载造成跨时段偏差。删除 worktree 后数据仍可
由相同命令复现。

`internal/server`（两侧均 `-count=3`，同一时段连续运行）：

```text
BenchmarkServerTick            25,797 ns/op  →  24,588 ns/op   (−4.7%)
BenchmarkServerTickManyPlayers 359,259 ns/op → 247,141 ns/op   (−31.2%)
BenchmarkEntityTracking         5,032 ns/op  →   4,158 ns/op   (−17.4%)
allocs/op（ManyPlayers）        30           →  23–25
```

`BenchmarkServerTick` 的玩家数量为 0（32 只生物）：实体跟踪在无会话时
整帧跳过，因此也有约 5% 的收益。此前跨时段测得的 −9% 是 CPU 频率波动，
已从结论中移除。

`internal/world/vanilla`（`-benchtime=150x -count=3`，两次独立 A/B 方向一致）：

```text
BenchmarkGenerateChunkWarm   24.69 ms/op  →  24.10 ms/op   (−2.2%)
                             2.607 MB/op  →  2.607 MB/op   （不变）
                             3,167 allocs →  3,167 allocs  （不变）
```

整数分派只影响 `Evaluate` 的每点开销，收益约 2%；没有新增分配。

**同机当前基线（单次/少量采样，不是稳定 SLO）**

```text
BenchmarkGenerateChunkSequential       96.2–96.5 ms/op    62.4 MB/op  245.8k allocs
BenchmarkGenerateBaseChunk             20.9–21.1 ms/op     5.29 MB/op   6,958 allocs
BenchmarkVanillaGeneratorChunk        123.2–126.1 ms/op   78.4 MB/op  346.7k allocs
BenchmarkEncodeChunkDataPacket        88.8–122.3 µs/op    185–187 KB      32–33 allocs
BenchmarkSaveChunkPayload             32.9–52.7 µs/op     32 KB/op        48 allocs
BenchmarkLoadChunkPayload             22.2–26.3 µs/op     45 KB/op        23 allocs
BenchmarkEncodeEntityPositionSync     13.6 ns/op          0 B/op           0 allocs
BenchmarkEncodeAddEntity              55.8–56.9 ns/op     80 B/op          1 alloc
BenchmarkWritePacketWithCompression   69.4–69.6 µs/op     863 MB/s         3 allocs
```

以上数值来自本机无后台负载时的批量运行；`EncodeChunkDataPacket` 与
`SaveChunkPayload` 的采样波动较大，不作为性能声明，只用于记录当前量级。

**验证**

- 最终代码 `go test -count=1 ./...` 全部通过（server 44.2 s、
  world/vanilla 16.5 s）；`go test -race -count=1 ./...` 全量通过
  （server 338.6 s、world/vanilla 193.0 s，0 个 data race）。
- 本机 loopback（`cmd/gmcsload`，20 客户端、`view_distance=6`、20 s，
  随机移动/疾跑/跳跃/视角/挥手/攻击/基础聊天命令）：20/20 成功进入，
  0 失败，服务端日志 0 ERROR/WARN；观测峰值 RSS 约 394 MiB
  （VmHWM 463 MiB，包含前一轮负载的历史峰值），空闲阶段 2 后回落到
  约 60–77 MiB。这是 loopback 观测，不代表真实网络/客户端渲染。
- 空闲观测：最后一名玩家退出后，卸载扫描每 5 s 释放 3–5 个区块；由于
  生物仍在 tick，其所在区块会被重新加载，直到空闲阶段 2（2 分钟）释放
  实体后完全停止。这是现有“空闲卸载 + 实体 tick”的交互，本批没有改变
  行为，记录为后续可优化点。
- 本批没有启动真实客户端；渲染/手感/长时间在线仍未验证。
- 实体跟踪、索敌与密度求值的语义均由现有测试（`entity_tracking_test.go`、
  `effects_test.go`、`density_test.go`、官方密度快照）覆盖；未新增逐客户端
  行为对比。

### 3.68 共享 BlendedNoise 与随机属性 map 竞态修复（2026-12-05，实测）

**改动**

1. **跨求值会话共享 `BlendedNoise`**：`old_blended_noise` 的
   `BlendedNoise` 只依赖世界种子、节点参数与
   `minecraft:terrain` 派生随机流，构造后完全只读。此前每个 `Evaluator`
   （每个 Router 会话一个）都按节点重新构造
   `minLimit`/`maxLimit`/`main` 三棵 Perlin 树（16+16+8 个八度，
   约 70 KB/节点）。3×3 邻域地物并行时会同时存在多个会话，49 区块冷预取
   的 memory profile 中 `NewImprovedNoise` 占约 **29 MB**。现在由
   `NoiseRegistry` 按 `*Node` 缓存只读实例，`Evaluator` 仍保留本地指针
   缓存以避免每次采样加锁。

2. **`randomized_property` 数据竞争**：`stateProvider.sample` 在
   `randomized_property` 非空时直接写 `state.Properties[...]`，而该 map
   来自共享的已解析配置。多个预生成 worker 会并发写同一 map，并且后续
   放置会看到上一次的随机值。现改为复制 map 后再写；新增
   `TestStateProviderRandomizedPropertyDoesNotMutateSharedState`。这不是
   性能优化，但消除了 `-race` 下的潜在数据竞争与不可复现的装饰方块差异。

**基准（`BenchmarkWorldPrefetch49`，`-benchtime=1x -count=3`）**

该基准每次迭代都会重新构造生成器（在计时器外），因此内存数字包含地物/
结构数据解析；49 区块生成路径本身的波动也较大。这里只把“共享 BlendedNoise
减少了约 29 MB 的噪声构造分配”作为可归因结论。

```text
修改前：1,005–1,019 ms/49chunks   1,128–1,149 MB/op   5.214–5.227M allocs/op
修改后：1,014–1,028 ms/49chunks   1,109–1,142 MB/op   5.200–5.236M allocs/op
```

修改后的 memory profile 中 `NewImprovedNoise` 不再出现在 top 分配列表；
耗时差异落在噪声范围内，**不宣称吞吐提升**。`BenchmarkServerTick` 与
`BenchmarkGenerateChunkWarm` 未观察到分配或耗时回归。

**验证**

- `go test -count=1 ./internal/server ./internal/world/vanilla
  ./internal/world ./internal/protocol` 通过。
- 全量 `go test -race -count=1 ./...` 通过（server 378.2 s、world 21.5 s、
  vanilla 200.8 s，0 个 data race）。其中 `TestMerchantOpenTradeAndRestock`
  暴露了测试直接调用容器处理器与断开路径 `closeContainer` 之间的
  `session.openContainer` 竞争，已通过 `windowMu` 访问器修复。
- 真实客户端渲染、2 小时 soak、100 次重连仍未执行。

### 3.68b 世界生成 legacy/模糊群系修正的基准代价（2026-12-07）

本批为兼容性修正了 legacy 维度随机流、MultiNoise 平方 fitness、SurfaceSystem
模糊群系与末地黑曜石柱。它们不在区块生成的密度热点上，但模糊群系会在
表面规则中增加 `BiomeManager` 的 8 角点距离计算。使用同一台 i7-12700F、
Go 1.27.4，HEAD 与修正后代码在同一 worktree 中分别运行：

```bash
go test ./internal/world/vanilla -run '^$' \
  -bench 'BenchmarkGenerateBaseChunk$|BenchmarkGenerateChunkWarm$' \
  -benchmem -benchtime=1s -count=5
```

| Benchmark | 修正前 | 修正后 | 变化 |
| --- | ---: | ---: | ---: |
| `BenchmarkGenerateBaseChunk` | 19.63 ms/op | 21.21 ms/op | +8.0% |
| `BenchmarkGenerateChunkWarm` | 26.16 ms/op | 26.78 ms/op | +2.4% |
| 分配（BaseChunk） | 约 549 allocs/op | 约 385 allocs/op | 约 −164 allocs/op |
| 分配字节（BaseChunk） | 2.84 MB/op | 2.71 MB/op | 约 −4.6% |

基础区块 +8% 是**正确性代价**，不是优化结论：修正前下界基础地形 8×8
残差为 `251,384 / 2,097,152`（更早版本更高），修正后为 0；末地完整生成
从 `8,269 / 2,097,152` 降到 0（黑曜石柱修正后）。同时把 BiomeSource
从首个区块的惰性构造移到 Router 初始化，抵消了一部分分配（−164
allocs/op）。后续可将模糊群系的结果按 quart 角点缓存、或把表面规则的
biome 查询移到规则树真正需要的位置，但必须有逐方块参考与 benchmark
同时证明不改变结果。

### 3.69 2026-12-07 下界地物形状修正的 A/B

本轮修正 `ReplaceBlobsFeature`、`DeltaFeature`、`BasaltColumnsFeature`
与 `BasaltPillarFeature` 后，用同一台 Windows 机器在
`BenchmarkWorldPrefetchDimensions` 上跑 1 次 49 区块冷预取：

```text
修正前（基线 41f2b43）：主世界 8.94 chunks/s，下界 27.34，末地 69.49
修正后：               主世界 8.99 chunks/s，下界 27.22，末地 78.76
```

主世界/下界在 1 次 `-benchtime=1x` 的运行噪声内没有变化，末地略有提高但
不作为优化结论。下界分配字节从 621 MB 降到 604 MB（约 −2.7%），
主要来自 ReplaceBlobs 由立方体改为曼哈顿球后的写入量减少。该基准只
证明没有明显负优化，最终吞吐仍以 mi 的 10.84/28.27/76.14 chunks/s
表格为准。

### 3.70 协议解压、压缩帧与区域保存（2026-12-07，实测）

环境：Windows 10，Intel i5-10210U（8 逻辑核），Go 1.27.4，未启用 PGO。
对比基线为同一 worktree 的 `36efd41`（未含本轮改动），两组命令交替执行，
以降低热降频/系统负载漂移的影响。

#### 协议读取：入站压缩包

新增 `BenchmarkReadPacketWithCompression`（1200 B 包，threshold=256）：

| 指标 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 耗时（3 次中位数） | 19.2 µs/op | 2.5 µs/op |
| 内存 | 43,692 B/op | 1,387 B/op |
| 分配 | 14 allocs/op | 5 allocs/op |

实现要点：

- zlib 解压器改为 `sync.Pool` 复用（`zlib.Resetter.Reset`）。此前每个入站
  包都新建解压器，flate 窗口/状态约占 40 KiB，多人服务器在每 tick 的移动
  包上会制造大量 GC 压力。
- 解压长度已在包头声明，改为按声明长度精确分配 + `io.ReadFull`，再用一个
  字节探测“声明长度之后是否还有数据”；替代 `io.ReadAll(LimitReader)` 的
  扩容复制。
- 未压缩路径保持 1 alloc；协议错误语义不变（长度不匹配、压缩流截断、
  超过 `MaxPacketSize` 均拒绝）。

#### 协议写入：压缩帧单次分配

`CompressPacketFrame` 改为一次精确分配完整帧（帧长度 VarInt + 数据长度
VarInt + 压缩数据），不再构造中间 `frame`/`frameLen` 切片。60 KB 包：

| 指标 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 分配 | 3 allocs/op | 1 allocs/op |
| 内存 | 261–722 B/op | 128–549 B/op |
| 耗时 | 194 µs/op（5 次中位数） | 192 µs/op（同轮中位数） |

耗时在 Windows 笔记本的 zlib/降频噪声内没有可分离的变化，**不能声称更快**；
可确认的是每次压缩少 2 次分配、少一次中间切片拷贝。低于阈值的未压缩帧
同样从 2 次分配降为 1 次。

#### 区域保存：减少 fsync 次数

`SavePayloads` 先写 sidecar 日志（tmp fsync + rename + 目录同步），再应用
区域文件。日志已持久化，崩溃恢复依赖日志重放，因此应用阶段的“数据 fsync →
头部 fsync → truncate fsync”可以合并为最后一次 fsync；日志删除后也不再
同步目录（残留日志的重放是幂等的）。每个区域保存的 fsync 从 4 次降到 1 次，
目录 fsync 从 2 次降到 1 次。

Windows 上 `BenchmarkSaveChunkPayload`（单区块、区域日志 + fsync + rename）
六组交替采样：

| 指标 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 耗时（9 次采样中位数） | 24.3 ms/op | 19.2 ms/op |
| 分配 | 52 allocs/op | 47 allocs/op |

Windows 的 fsync 延迟波动很大（同组 16–41 ms），因此只记录中位数趋势；
Linux CI 的绝对数值以第 2 节历史记录为准。崩溃一致性由
`TestRegionJournalRecovery`（日志已落盘、区域文件被破坏后重放）继续覆盖。

### 3.70b 空闲服务器：停止实体/方块实体抖动（2026-12-07）

无玩家时的后台 tick 改为 `tickBackground`：跳过生物/投射物/掉落物/载具/
刷怪器/实体跟踪等需要“实体 ticking chunk”的模拟；方块实体（熔炉/酿造台）、
红石/流体计划刻也只在有玩家时推进。测试仍然调用 `tick()` 保留确定性实体
推进，因此既有 AI/战斗测试语义不变。

同时：

- `World.CancelPrefetch` 在空闲卸载前取消排队中的后台预生成，避免 worker
  继续生成并把刚卸载的区块重新发布回内存；同步 `Chunk` 遇到被取消的预取
  会自行加载，不向会话层暴露取消错误。
- 区块卸载后丢弃该区块的熔炉/酿造台/堆肥桶到期项/红石与流体计划刻；
  熔炉/酿造台 tick 对已卸载区块直接丢弃缓存，不触发重新加载。
- `World.Close` 等待预生成 worker 退出后再释放区域文件句柄，修复 Windows
  上 `TestDuplicateLoginReplacesOldSession`、`tools/mapconvert` 与
  `BenchmarkLoadChunkPayload` 的临时目录清理失败。

8 客户端、45 秒随机漫游、视距 4 的单机 loopback 观测（非稳定基准）：

```text
修改前：退出后 14 秒 RSS 约 252 MiB，每 3–5 秒仍有 1 个区块 unload→load 日志
修改后：退出后 30 秒 RSS 约 109 MiB，仅 10 秒时结算一个在途预取，之后稳定
```

单次观测不能当成长时间 soak 结论；2 小时稳定性、100 次重连与真实客户端
流送仍未验证。

### 3.70c 可观测性指标（2026-12-07）

`Server.MetricsSnapshot` 新增：

- `MaxTickNanos`、`TickOverruns`：单帧峰值与超过目标 tick 间隔的次数；
- `ChunkDiskLoads` / `ChunkDiskLoadNanos`、`ChunkDiskMisses`、
  `ChunkGenerations` / `ChunkGenerateNanos`：区块磁盘读取、磁盘未命中与
  地形生成的次数/累计耗时；
- `PrefetchQueued` / `PrefetchHit` / `PrefetchCancel`：后台预取入队、命中
  （已在缓存或进行中）与空闲取消数。

`WorldStats` 位于 world 包，便于 benchmark 或工具直接读取。tick 分位数
使用最近 1024 帧的原子环形样本计算（快照时排序），样本不足时按已有帧
计算；开销为每帧一次原子写。

### 3.70d 100 次重连与空闲回落（2026-12-07，观测）

Windows 本机、8 核 i5-10210U、单机 loopback、视距 4：启动完成空闲基线
16 goroutine / 约 98 MiB RSS；随后执行 10 轮 × 10 个 gmcsload 离线客户端
（每轮 2 秒随机漫游，共 100 次登录/断连），再空闲 35 秒：

| 时刻 | goroutine | RSS |
| --- | ---: | ---: |
| 启动完成 | 16 | 98 MiB |
| 100 次重连后立即 | 24 | 337 MiB |
| 空闲 35 秒后 | 16 | 48 MiB |

日志无 `error`/`panic`，空闲扫描把区块全部释放并进入阶段 1。该观测验证
goroutine 与进程内存能回落到基线，但未单独统计 fd、实体表峰值，也不能
替代 2 小时 soak 与真实客户端验证。

### 3.70e tick 循环追帧（2026-12-07）

旧实现用 `time.Ticker(50ms)` 驱动 tick：一次慢帧后，Ticker 会丢弃已经
错过的 tick，服务器长期速率低于 20 TPS。新实现维护“下一帧目标时刻”：
正常在目标上累加 50 ms，慢帧后立即开始下一帧追回；落后超过 2 s 时像
原版 `MinecraftServer` 一样重置到当前时刻，避免连续补帧雪崩。该改动
不改变单帧内容，只改变调度；空世界/测试仍通过显式 `tick()` 驱动。

### 3.71 2026-12-08 世界生成递归实验回退（历史）

`7a78585` 的 depth-12 前序邻居递归把单个中心区块扩展为 247 个不同区块的
地物计算（4 个前序邻居逐层递归；feature 缓存 32/96 与基础地形缓存 160
均小于工作集），单区块 `TestRegionFeatureCacheDeterministic` 超过 10 分钟
未完成，`TestOreFeaturesGenerated` 等真实区块测试同样超时。已回退
`feature_region.go` 到 `sync.Once` 路径，并修复并发生成同一区块时中心
地物丢失的问题（`applyRegionFeatures` 在非 prepared 的 center 结果为空
时重放 `ensureFeatureResult` 的返回结果）。

同机 Windows、Go 1.27.4、`BenchmarkGenerateChunkSequential`、
`-benchmem -benchtime=5x -count=1`：

```text
HEAD^（回退前，3 次中位数）： 387.7 ms/op  60.1 MB/op  219,465 allocs/op
回退后（3 次中位数）：          385.7 ms/op  60.1 MB/op  219,463 allocs/op
```

两者使用同一 workload；回退解除病态路径后时间略低，分配基本不变。
该记录只证明没有性能回退，不把单次 5x 样本当作稳定吞吐承诺。完整测试与
`-race` 由 Linux CI 覆盖；本机无 CGO。

### 3.72 实体跟踪会员判定位图（2026-12-09）

`trackedIDSet.has` 是 `tickEntityTracking` 的最热路径之一（每实体×每玩家一次）。
原实现只查 `map[int32]int32`；本轮为 ID < 65536 增加精确位图，
高 ID 仍回退到 map，切片顺序遍历与删除交换逻辑不变。位图首次 add 时按需
分配 8 KiB，维度切换/clear 复用同一块内存。

同机 Windows、Go 1.27.4、`BenchmarkServerTickManyPlayers`、
`-benchmem -benchtime=1s -count=1` 连续 3 次：

```text
HEAD^（map）：      693.1 / 638.5 / 766.1 µs/op
                  5.34–6.38 KB/op, 32–36 allocs/op
仅位图：            574.3 / 604.1 / 505.1 µs/op
                  5.05–5.16 KB/op, 29 allocs/op
位图 + 平方范围：   510.8 / 581.2 / 471.4 µs/op
                  4.57–4.90 KB/op, 27–28 allocs/op
```

3 次中位数约 **693 → 511 µs/op（约 −26%）**；分配也下降。`inTrackingRange`
改为调用方预计算 `range*range` 的平方比较，去掉了每次的盒式粗筛与 limit 乘法。
该结果只代表本机基准，不作为稳定吞吐承诺。额外常驻内存约 8 KiB/玩家
（首次低 ID add 后分配）；100 名玩家约 800 KiB。
`TestTrackedIDSetMaintainsIndex` 覆盖低 ID、高 ID 回退与 clear 复用。

### 3.73 实体存活直接索引、平方距离与稳定多人基准（2026-12-09）

本轮先用 CPU profile 确认热点，再修改数据结构。原
`BenchmarkServerTickManyPlayers` 的 profile 中
`tickEntityTracking` 约占 58% 样本，`runtime.mapaccess2_fast32` 约占 22%；
清理阶段会对每个“玩家 × 已跟踪实体”查询一次按维度的存活 map。

改动：

- `tickScratch.trackAlive` 的低 ID 路径改为直接索引；ID < 65536 使用
  存在位图和紧凑位置槽，高 ID 仍回退按维度 map。切片跨 tick 复用，不产生
  逐帧分配。位置槽从 1024 项几何扩容，小服务器约 24 KiB；最大
  65536 项时约 1.5 MiB，另加 8 KiB 存在位图。
- `tickMobs` 玩家目标选择先使用平方距离，选出最近目标后再开方；避免每只
  生物对内层每个玩家重复调用 `math.Hypot`。
- 多人基准从蜘蛛改为静止盔甲架：保留 100 玩家 × 32 实体的跟踪/环境扫描，
  但避免长时间运行时玩家死亡、生物移动广播和攻击状态改变口径。

同一 workload、同机 A/B（Windows，i5-10210U，Go 1.27.4，未启用 PGO，
`-benchmem -benchtime=3s -count=3`）：

```text
修改前：
  716.5 / 747.4 / 585.9 µs/op
  4.1–4.7 KB/op，47–49 allocs/op

修改后：
  344.9 / 309.9 / 277.1 µs/op
  1.2–1.4 KB/op，10–11 allocs/op
```

三次中位数约 **493 → 310 µs/op（约 −37%）**，分配约 **12 → 10 allocs/op**。
修改后的 profile 中 map 哈希已不再进入主要热点；常驻内存代价是每服务器约
24 KiB 到 1.5 MiB（随最高低实体 ID 扩容）。

按需扩容版本复测（同条件）：

```text
基线：    481.8 / 460.6 / 419.8 µs/op
修改后：  309.5 / 292.2 / 272.2 µs/op
```

中位数约 **461 → 292 µs/op（约 −37%）**。

单玩家静态场景 `BenchmarkEntityTracking`（1 玩家 + 128 掉落物 + 16 生物）
同机 `-benchtime=2s -count=3` 为 **4.385 / 4.370 / 3.959 µs/op**，
中位数约 4.37 µs、0 B/op、0 allocs/op，与历史 4.7–4.9 µs 同量级且没有
分配回退。

该数据只代表本机短时间微基准，不替代真实客户端、长时间 soak 或 CI
`-race`。对应行为测试为 `TestTrackedAliveIndexLowHighAndReset`、
现有实体进入/离开范围、重生重发与维度切换测试。

### 3.74 空闲帧缓存清理（2026-12-09）

`unloadAllChunks` 原先只驱逐 `UnloadAllExcept` 本次返回的区块位置；如果有
区块已由其他卸载路径提前释放，其帧缓存条目仍会留在 LRU 中。空闲服务器
因此可能在 `ChunkCount()==0` 后继续持有 26 条左右的旧 `Chunk` 指针。

修复后在无玩家阶段统一清空帧缓存 `entries/order`；在途编码仍通过
`chunkCacheGeneration` 与 `chunkCacheIdle` 拒绝迟到帧。若卸载期间有新玩家
加入，则保留活跃缓存。该修复不增加热路径工作，回归测试
`TestIdleServerReleasesChunks` 已验证空闲后缓存为 0。

实体跟踪的 `trackAddOp` 保留 3 个主包槽位，溢出部分只保存指向已构造
元数据切片的 slice header，不为每个跟踪项复制/分配新包；用于 Mannequin
的多元数据与 item frame 的 item/direction/rotation 四包，常规实体保持
主槽位路径。
`TestMannequinLateTrackingSendsAllMetadata` 与
`TestFrameTrackingSendsAllMetadata` 覆盖该路径。
### 3.75 区块流送服务端指标（P0-2，2026-12-09）

区块流送的三个关键现象——首次进入世界 7×7 中心区块铺满时间、连续移动时前方
区块的追平时间与最大空洞数、预取/流送积压规模——此前只能靠人工截图与客户端
目视观察。本次把它们做成服务端侧可查询指标：`Server.MetricsSnapshot()` 新增
字段，`pprof_address` 启用后由既有 `/debug/metrics` 直接以 JSON 返回，无需改动
协议或发送策略。

新增字段与口径：

- `ChunkFillSamples` / `ChunkFillLastNanos` / `ChunkFillMaxNanos`：进入世界
  （含重生、维度切换）到“中心窗口铺满”的耗时样本（纳秒）。起点为
  `resetChunkTracking` 时刻；首次登录不经过 `resetChunkTracking`，退化为首次
  `syncChunks` 的开始时刻。终点为中心窗口（半径 `min(3, viewDistance)` 的
  `(2r+1)²` 个区块）全部写入该会话发送队列的时刻。
- `ChunkStreamHolesLast` / `ChunkStreamHolesMax`：玩家区块中心变化那一刻
  （`syncChunks` 入口、尚未发送新区块前）中心窗口内尚未发送的区块数及历史最大
  值。窗口补满后该值不会回写为 0：它衡量“这次跨区块需要同步补发多少区块”，
  不是当前剩余空洞。
- `ChunkStreamCatchUpSamples` / `ChunkStreamCatchUpLastNanos` /
  `ChunkStreamCatchUpMaxNanos`：中心变化 → 新中心窗口补满的耗时样本（纳秒），
  起点是中心变化的 `syncChunks` 入口。
- `ChunkStreamQueueLast` / `ChunkStreamQueueMax`：每次中心变化后交给后台流
  worker 的待发送区块数（该会话 `chunkQueue` 长度）及历史最大值，用于观测
  预取/流送积压规模（不代表发送速率）。

采集方式：

```bash
curl -s http://127.0.0.1:6060/debug/metrics
```

端口取配置中的 `pprof_address`（该监听只绑定回环地址）。每次进入世界或跨区块
移动后采样一次即可；`ChunkFillSamples` / `ChunkStreamCatchUpSamples` 是跨全部
玩家累计的样本数，`Last`/`Max` 是最近一次与历史最大值，单位均为纳秒。

实现与开销：窗口空洞只在每次中心变化时统计一次（最多 `(2·min(3, viewDistance)+1)²`
次 map 查表，视距 ≥3 时为 49 次）；补满检测在每个区块首次标记已发送时做一次
O(1) 计数递减；样本写入只用 `atomic.Int64` 与 CAS 最大值更新。因此不新增锁，
也不在每区块热路径上分配内存。会话侧窗口状态（中心、起点、剩余空洞、完成标志）
由既有 `chunkMu` 保护；`resetChunkTracking`（重生/维度切换）会作废旧窗口，
旧 generation 的流 worker 仍由既有 `markChunkSentIf` 的 generation 校验挡住，
不会推进新窗口。

口径边界（重要）：这些是**服务端发送侧代理指标**。终点是“写入会话发送队列”，
不含网络传输、客户端解码与渲染时间，也不等于客户端实际可交互/画面补全时间。
真实客户端视觉验证仍然待做，不能据此声称与原版一致，也不要把这些数字当作
客户端帧时间或“玩家感知延迟”。

测试：`TestChunkStreamWindowHoles`（窗口边界与视距裁剪）、
`TestChunkStreamWindowFillSample`（进入世界铺满 + 跨区块追平样本）、
`TestChunkStreamWindowStaleGeneration`（重置/generation 切换不污染新窗口）、
`TestChunkStreamWindowSessionsIndependent`（多玩家窗口互不推进）、
`TestChunkStreamMetricsEndToEnd`（真实登录 → 轮询 ≤5s 等到 fill 样本 →
跨区块移动 → `ChunkStreamHoles*` / `ChunkStreamCatchUp*` 更新）。
以上均为断言“样本出现且 Max ≥ Last”，不断言精确耗时数值。

已知限制：Windows 上 `time.Now()` 粒度约 50µs，纯内存模拟路径（单测里 25 次
标记发送）会得到 0 耗时，因此单测用人为提前 5ms 的起点验证“确实从起点计时”；
真实登录/移动路径的区块生成耗时远大于该粒度。本节不记录未经实测的性能数字。

### 3.76 结构默认开启的生成代价（2026-12-10，单次观测）

`structuresEnabled` 此前默认 false，生产服务器不展开结构；修复后默认开启
（含 Beardifier）。本机单次、非 benchmark 观测（种子 4321、区块 (0,0)）：
结构关闭 1.78s → 开启 2.51s（约 +41%）；`newServer`（出生点搜索会生成多个
区块）10.6s。该数字只用于说明“结构不是零成本”，不能作为稳定基准；
正式结论需在固定环境用 `BenchmarkGenerateChunk` /
`BenchmarkVanillaGeneratorChunk` 复跑。结构启用属于原版兼容修复：此前
生产服务器不放置村庄等结构，`<WorldDir>/structure_starts` 也从未创建。

### 3.77 第三批遗留的 region 复用与 tick 批处理（2026-12-10，短测）

- R2（entity tick 批处理）：在 `78ff64a` 与改动分支上分别跑
  `BenchmarkServerTickManyPlayers -benchtime=10000x -count=1` 各 3 次
  （本机 8 核 Windows，Go 1.27.4）。基线中位约 **556µs/op**，改动后约
  **204µs/op**（约 −63%），allocs/op 均为 10。只是短 benchmark，不是长时间
  soak，也不代表真实客户端负载。
- R1（worldgen plain base 复用）：mi 上的背景观测 `BenchmarkGenerateChunkWarm`
  约 **58ms → 2.7ms**；冷路径与完整同机前后 A/B 尚未完成，不能把该数字
  当成稳定基线。正确性由 `TestMaterializeCachedBase*`、
  `TestGenerateChunkWithWarmBaseMatchesCold`、density/feature golden 覆盖。
- 两项都未在真实客户端/长时间运行下验证；结构默认开启后的冷路径成本仍以
  §3.76 的单次观测为准，需要正式 benchmark。

### 3.78 300 玩家冷启动停顿、随机刻与登录突发（2026-12-11，实测）

本批首先用 `go test -bench`、`go tool pprof` 与 Tick 看门狗复现了 300 人
冷启动时的单帧停顿：一次洞穴藤蔓随机刻把浆果从 0 改为发光值 14，触发的
方块光 BFS 在旧实现中产生 **103,143,101** 条队列项，单次 `flush` 耗时
37.4 秒；另有多个 Tick 线程路径通过 `World.BlockAt`/`BlockAt` 回退路径
同步加载/生成区块（例如 `SurfaceBelow`、`standingLavaCauldron`、藤蔓扩散、
红石观察者），在 2 核模拟下造成 1–9 秒卡顿。修复后 300 人 40 秒负载
（`view_distance=10`，全新世界）**300/300 进入，0 客户端错误，P99 33–35 ms，
最大 63.6 ms，1 次 >50 ms，未再出现 2 秒以上停顿**。

#### 改动

1. **草方块随机刻改为 section 抽样**：旧实现把每个草方块放入
   `crops map[containerKey]struct{}`，每 tick 遍历全表并逐键查询世界/区块。
   草地表的规模随已加载面积线性增长。现在只登记含草方块的 section
   （`grassSections`），每 tick 每个 section 抽 3 个随机位置，与原版
   “每 section 3 个随机位置”的期望一致；其余作物/耕地/铜仍逐位置登记。
   同时把随机刻的 `w.BlockAt`/`w.SetBlock` 换成
   `BlockAtLoaded`/`BlockAtNoLoad`/`SetBlockLoaded`，随机刻不会再触发
   区块加载或地形生成。
2. **Tick 线程方块查询不再隐性生成区块**：`BlockAtNoLoad` 只在内存区块上
   读取；`SetBlockLoaded` 只在已加载区块写入。`collision.go` 的碰撞回退、
   `SurfaceBelow`、玩家/生物环境扫描、藤蔓/树苗/仙人掌/珊瑚/甘蔗/红石/
   流体/传送门/载具等运行期路径改用只读查询；`ColumnAt`/`TopBlock` 也新增
   了 `ColumnAtLoaded`/`TopBlockLoaded` 只读版本，地图渲染、天气判定与
   刷怪选点不再因边界列生成区块。末影人传送例外，它显式加载目标区块
   （原版传送语义）。
3. **光照 BFS 不在 Tick 线程补算未就绪区块**：`lightUpdater.chunkAt` 不再
   调用 `EnsureLight`；`setLight` 在数组长度与 section 布局不一致时返回
   false，而不是“写入成功”后让 BFS 反复把同一格入队。未就绪区块由加载
   worker 的 `seedChunkBoundaryLight` 在本地光照算完后继续传播。
4. **登录突发合并为一次入队**：`session.writePackets` 在 Play 阶段把同一批
   压缩帧拼成一个缓冲后只入队一次。300 人同点登录时玩家列表/实体/配方书
   突发可达上千帧，旧实现逐帧写入 1024 项队列会在 `write-join-packets`
   被判定为慢客户端并断开。生产视距 >3 时登录也不再同步发送 7×7 区块，
   全部交给后台流 worker；此前同步生成这 49 个冷区块会把登录阻塞在区块
   生成上。
5. **低核数生成并行度缩放**：`GOMAXPROCS<=2` 时预生成 worker 降为 1，
   区块内部 3×3/5×5 worker 降为 1；`<=4` 时降为 2。输出仍由同一套确定性
   算法产生，只改变并行度。2 核模拟下 Tick P99 从约 35–40 ms 降到
   **0.4–1.1 ms**，代价是同一时间段的区块生成吞吐下降（冷启动铺区块更慢）。
6. **冗余清理**：删除 `internal/world/noiseutil.go` 中已无调用的 13 个
   噪声/哈希辅助函数（保留仍使用的 `abs`），合并
   `appendProtocolString` 到 `AppendString`，删除实体跟踪快照中未使用的
   `prevX/prevZ`。没有改变协议字节或游戏随机序列语义。

#### 复现

```bash
# micro-benchmark
go test -run '^$' -bench 'BenchmarkServerTick$|BenchmarkServerTickManyPlayers' \
  -benchmem -count=3 ./internal/server

# 300 玩家（需要 gmcs.json 中 max_players>=300、view_distance=10）
go build -o /tmp/gmcs ./cmd/gmcs
/tmp/gmcs -config gmcs.json &
go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 300 -duration 40s \
  -ramp 20ms -move-interval 50ms -random-move -move-radius 256 -speed 5.6

# 2 核低配模拟
GOMAXPROCS=2 /tmp/gmcs -config gmcs-low.json &
go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 10 -duration 60s \
  -ramp 100ms -move-interval 50ms -random-move -move-radius 256 -speed 5.6
curl -s http://127.0.0.1:6060/debug/metrics
```

#### 验证与限制

- `go test -count=1 ./...` 全部通过；`go vet ./...`、`gofmt`、文档链接检查通过。
- `go test -race -timeout 30m -count=1 ./internal/server ./internal/world
  ./internal/world/vanilla ./internal/protocol` 通过（server 699.6 s、
  world 20.1 s、vanilla 324.3 s、protocol 2.8 s，0 个 data race）。
- 新增回归：
  `TestGrassUsesSectionRandomTick`（草方块按 section 抽样且仍能扩散）、
  `TestBlockAtLoadedAndSetBlockLoadedDoNotGenerate`（只读/只写已加载 API
  不创建区块）；`TestSpiderNeutralDuringDay` 关闭自然回血后用生命值稳定
  断言蜘蛛夜间攻击。
- 300 玩家与 10 玩家数据均为 loopback 短测（40 s/60 s），不是真实客户端
  渲染、真实网络、长时间 soak 或真实 1 GiB 虚拟机验收。300 人峰值 RSS
  仍约 1.15 GiB；2 核低配的区块生成吞吐明显低于 20 核，但 Tick 稳定。
- 300 人测试中仍出现 1 次 63.6 ms 的尖峰（>50 ms），没有定位到具体的
  GC/调度事件；不能声称“零超时”。

### 3.79 高/低配分离的第二轮算法优化（2026-12-11）

本批针对两套运行配置分别优化，不改变方块、协议或游戏规则：

- **high 模式（300 玩家）**：保留大缓存/4 个预生成 worker（历史数值，当前 high
  档为 `min(CPU/2, 8)`，见 [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §1.1.1），优化世界生成
  分配与网络写批处理；
- **low 模式（2 核/10 玩家）**：保留 `GOMAXPROCS<=2` 时 1 个预生成 worker、
  1 个 region/base worker，并把同样的生成算法优化用于降低 CPU/分配。
- 没有通过降低视距、减少实体、限制玩家数量或为测试单独调低内存上限来
  规避工作量。高配保留现有 4096 MiB 安全上限，RSS 由算法降到约 1.40 GiB；
  低配使用仓库既有的 400 MiB `memory_mode=low` 制造内存压力，而不是把
  上限当作达标手段。

#### 算法改动

1. **生物群系 k-d 树查询去分支**（`internal/world/vanilla/biome.go`）：
   `biomeParameterSpan.distance` 与 `biomeTree.nodeLower` 改为
   `max(min-value, value-max, 0)` 的分支消除实现；`offset²`、
   `minAbsOffset²` 在构建树时预计算。查询结果与旧 switch 实现逐项一致，
   新增基准 `BenchmarkBiomeTreeQuery`。
2. **地物写入日志改为有序切片**（`feature_region.go` / `chunkgen.go`）：
   region feature 的方块写入不再维护 `map[[3]int]SurfaceBlock`，而是按执行
   顺序追加 `featureWrite`；重放时后写覆盖先写，最终方块与 map 的
   last-write-wins 相同。减少 map 哈希/扩容，热区块生成基准约减半。
3. **复用 region/prefetch 求值会话**（`router.go` / `feature_region.go`）：
   每个 3×3 邻域之前都 `NewSession()`，重复分配 Evaluator 的
   corners/cells/columns/flatColumns/once 等 map。新增 `sessionPool`，
   会话独占使用后 `resetForReuse()`：清空逐区块 evaluator/群系/结构高度
   缓存，保留 map 容量。方块输出不变；`BenchmarkGenerateChunkWarm` 的
   allocs/op 从 512 降到 389。
4. **网络写批处理**（`session_output.go` / `session_part2.go`）：
   每会话批次上限 64→256，写缓冲 8 KiB→32 KiB；writer 的
   `[]outboundMessage` 批次切片跨循环复用。减少系统调用与每批次分配，
   不改变帧顺序、压缩或超时语义。
5. **嵌套 feature 复用同一个 featureWorld**：随机 selector/patch/
   vegetation 嵌套地物此前每次 `applyFeatureRef` 都调用
   `newFeatureWorld`，并为 256 列复制 OCEAN_FLOOR 快照。现在把父级
   `featureWorld` 传入 selector/patch/vegetation/extra 链，嵌套地物共享
   同一个 WorldGenRegion 视图；越界写入继续进入同一 overlay，读取语义与
   原先逐 feature 新建世界一致（测试通过）。
6. **基础地形块数组池**：`GeneratedChunk` 的 `[]SurfaceBlock`（每块
   ~2.36 MiB）在 `baseChunkCache` 压缩后归还 `sync.Pool`；prepared
   feature 区块淘汰/清理时也归还。只回收已无引用的区块，仍被调用方或
   prepared 缓存持有的区块不受影响。
7. **结构自由空间 scratch**：`jigsawFreeSpace.contains/remove` 的
   fragment/next 切片改为对象内复用缓冲，`subtractJigsawShape` 改为追加到
  目标切片；避免每个结构候选的短命分配。

#### 分配剖面（300 玩家，40 秒，alloc_space）

同一压测路径下，总分配量从 **43.04 GB** 降到 **22.28 GB（约 −48%）**；
`newFeatureWorld`、`baseChunk.materialize` 已从 top 分配列表消失。
`jigsawFreeSpace.contains`、`NewGeneratedChunk` 的分配量也明显下降。
这不是 RSS 的等比例下降（Go 堆水位与缓存仍占 RSS），但直接减少了 GC
标记/清扫压力。

#### 同机 A/B

HEAD `d5e2e39` vs 本工作树，同一台 i7-12700F、Go 1.27.5：

| Benchmark | 修改前 | 修改后 | 变化 |
| --- | ---: | ---: | ---: |
| `BenchmarkBiomeTreeQuery` | 7.65 µs/op | 2.90 µs/op | **−62%** |
| `BenchmarkGenerateChunkWarm` | 1.25 ms/op | 0.63–0.65 ms/op | **约 −48%** |
| 同上 allocs/op | 512 | 386–389 | **约 −24%** |
| `BenchmarkGenerateChunkSequential` | 120.9 ms/op | 约 110–111 ms/op | 约 −8% |
| 同上 B/op | 73.7 MB/op | 约 42–50 MB/op | **约 −32%～−43%** |
| `BenchmarkGenerateBaseChunk` | 21.6 ms/op | 18.8–20.7 ms/op | 约 −4%～−13% |

`GenerateChunkWarm` 的耗时受 prepared/feature cache 命中影响，单次样本波动
较大；上表取同机同轮中位数，不能替代真实客户端生成吞吐。`BiomeTreeQuery`
为纯查询基准，线性扫描实现约 59 µs/op，说明 k-d 树仍是正确选择。

#### 验收快照

- 300 玩家、全新世界、`view_distance=10`、40 秒：**300/300 进入**，
  P99 **约 27.8–33 ms**，最大 **37–52 ms**，**0–1** 次 >50 ms，峰值 RSS
  **约 1.28–1.40 GiB**，CPU 峰值 **约 610% / 2000%（30.5%）**。
- 2 核模拟、`memory_mode=low`（400 MiB 软上限）、10 玩家、60 秒：
  P99 **0.3–4.2 ms**（含启动阶段），最大 **18.7–55.0 ms**，0–1 次超时，
  峰值 RSS **约 392–430 MiB**。
- `go test -count=1 ./...` 全部通过；`-race` 覆盖 server/vanilla/protocol
  （见本批验证日志）。

限制：仍为 loopback 短测；没有真实客户端渲染、真实 1 GiB 虚拟机或数小时
soak。300 人 CPU 百分比按 20 逻辑核计算；真实机器核数不同会改变百分比。

### 3.80 群系参数查询六维展开（2026-12-12）

`biomeParameterPoint.distance` 与 `biomeTree.nodeLower` 是群系查询的最内层
循环；在 300 玩家 CPU profile 中 `nodeLower` 约占 4.7s / 114s 样本。
将固定六维（温度、湿度、大陆性、侵蚀、深度、怪异度）手动展开，去掉
`range`/数组边界和中间函数调用；数值语义、`max(...,0)` 与平方和不变。

同一台 i7-12700F、Go 1.27.5：

| Benchmark | 展开前 | 展开后 | 变化 |
| --- | ---: | ---: | ---: |
| `BenchmarkBiomeTreeQuery/tree` | 2.90 µs/op | 2.67 µs/op | 约 −8% |
| 同上 allocs/op | 0 | 0 | 不变 |
| `BenchmarkGenerateChunkWarm` | 约 0.73 ms/op | 约 0.73 ms/op | 噪声范围内 |

该改动没有改变缓存命中率或区块输出；300 玩家端到端指标未重新采集，
因此不宣称端到端提升。

### 3.80b StreamWriter 加密写缓冲复用（2026-12-12）

正版登录后的 `protocol.StreamWriter.Write` 之前每个网络帧都分配一份
`len(frame)` 的临时切片用于 CFB8 加密。writer 由单会话写线程独占，
底层 `bufio.Writer`/`net.Conn` 在 Write 返回前会复制数据，因此可以复用
writer 自己的 scratch 缓冲。

`BenchmarkStreamWriterWrite`（1500 B，AES/CFB8，写 `io.Discard`）：

| 指标 | 修改前 | 修改后 | 变化 |
| --- | ---: | ---: | ---: |
| 耗时 | 约 19.3 µs/op | 约 18.9 µs/op | 约 −2% |
| 分配 | 1536 B/op，1 allocs/op | **0 B/op，0 allocs/op** | 消除每帧分配 |

该路径只影响加密会话；离线/测试会话不经过 CFB8。协议加解密语义和流状态
顺序未改变，`TestStreamReaderWriterRoundTrip` 等测试通过。

### 3.81 广播写聚合与秒级写截止时间（2026-12-12）

300 人压测中所有客户端随机游走在出生点附近，绝大多数玩家互相处于 64 格
广播范围内：每 tick 约 300 名移动玩家 × 300 名观察者 = 9 万条
`EntityPositionSync`。原来的异步 writer 只在队列非空时做一次无阻塞 drain；
各会话读循环产生的广播分散在整个 tick 内，writer 每次通常只拿到一帧，
仍然每帧触发一次 `Write`/`Flush` 系统调用。

本轮改动：

1. **短窗口聚合**（`session_output.go`）：writer 收到可聚合广播后，在
   1 ms 窗口内继续收集同一 tick 的帧，再一次性写入并 Flush；批次上限
   256 → 1024，每次 Write 覆盖整批。聊天、容器、区块等交互帧标记为
   `coalesce=false`，不进入等待窗口，避免额外延迟。
2. **写截止时间按秒刷新**：每次批次都调用 `SetWriteDeadline` 是额外的
   网络系统调用。writer 现在最多每秒刷新一次，慢客户端仍保留 4–5 秒的
   实际写超时上限。
3. 广播路径（玩家位置、附近生物动画）使用 `writeFrameCoalesced`；非广播
   帧继续走 `writeFrame` 的立即刷出路径，帧顺序与压缩语义不变。

#### 300 玩家 CPU profile 对照

同一台 i7-12700F，300 客户端、40 秒、全新世界、`view_distance=10`，
均采集 38 秒 CPU profile：

| 指标 | 修改前 | 修改后 | 变化 |
| --- | ---: | ---: | ---: |
| profile 总样本 | 234.3 s | 178.6 s | **约 −24%** |
| `Syscall6` 平摊 | 47.7 s | 19.6 s | **约 −59%** |
| `sessionOutput.loop` 累计 | 60.4 s | 25.3 s | **约 −58%** |
| `bufio.Writer.Flush` 累计 | 51.1 s | 19.1 s | **约 −63%** |

端到端压测：

| 指标 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 进入世界 | 300/300 | 300/300 |
| Tick P99 | 31.9 ms | 26.4–33.8 ms（多次样本） |
| 最大 Tick | 409–415 ms | 49–187 ms |
| Tick 超时（>50 ms） | 1–2 次 | 0–2 次 |
| 峰值 RSS | 约 1.40 GiB | 约 1.43 GiB |
| 进程 CPU 峰值 | 616% | 514–523% |

最终一次 40 秒验收为：300/300 进入，P99 31.8 ms，最大 49.4 ms，
0 次超时，峰值 RSS 1,468,432 KiB，CPU 514%。P99 仍受世界生成样本
影响；系统调用与写路径 CPU 的下降在多次 profile 中稳定复现。RSS 差异
在采样与全新世界缓存波动范围内，不宣称降低；每会话批次切片上限增加
约 24 KiB，在 300 会话下约 7 MiB。

10 玩家低配模拟（`GOMAXPROCS=2`、`memory_mode=low`、`max_mobs=0`，
60 秒）：10/10 进入，P99 2.5 ms，最大 Tick 31.5 ms，0 次超时，
峰值 RSS 417,876 KiB，CPU 峰值 115%。此前 1.286 s 的登录尖峰已由
3.82 的巡逻生成修复消除。

### 3.82 巡逻生成遵守 max_mobs=0（2026-12-12）

低配复测在 10 名玩家登录后出现一次约 **1.25 s** 的 tick 尖峰。分段计时
定位到 `tickPatrols`：`max_mobs=0` 已经在自然刷怪路径中表示“不生成
生物”，但巡逻队生成没有检查该配置，仍在玩家周围 24–48 格调用
`GroundY`/`BlockAt`，从而在 Tick 线程同步加载并生成新区块。

修复：巡逻生成与自然刷怪共用 `MaxMobs <= 0` 门槛。`max_mobs=0` 时不再
生成巡逻队；默认 `max_mobs=8` 的行为不变。新增
`TestPatrolDisabledWhenMaxMobsZero`。

| 指标（10 玩家、2 核模拟、`max_mobs=0`、60 秒） | 修复前 | 修复后 |
| --- | ---: | ---: |
| 最大 Tick | 1,267 ms | **31.5 ms** |
| Tick 超时 | 1 次 | **0 次** |
| Tick P99 | 2.4–2.9 ms | 2.5 ms |
| 峰值 RSS | 约 411 MiB | 约 408 MiB |

该修复只关闭了明确配置为“不生成生物”时的巡逻队；`max_mobs>0` 时巡逻
仍可能在 Tick 线程同步加载尚未生成的 24–48 格区块，这是后续可继续
优化的已知限制。

### 3.83 世界生成器深度优化（2026-12-15）

基于 `pprof` CPU/内存剖面（i7-13700HX，Go 1.27.1）定位并消除世界生成路径上的
七类主要瓶颈；全部改动保持既有原版密度/含水层/地表/群系/地物/结构测试通过：

1. **要塞同心环群系搜索惰性化**（原占冷启动总 CPU 约 68%）：
   `strongholds.json` 的 `preferred_biomes` 为 `#minecraft:stronghold_biased_to`，
   此前首次生成任意区块都会同步解析全部 128 个环原点（约 41.6 万次群系查询）。
   现拆分为 `ringStateFor`（纯数学计算原始原点与派生种子）与按单个原点 `sync.Once`
   惰性解析，新增 `ringOriginsNear` 利用 ±112 方块（±7 区块）偏移上界跳过远处原点，
   为 `LocateStructure` 新增按距离下界剪枝的 `nearestRingOrigin`，并修复环缓存未按
   `seed` 隔离的问题（`structures_special.go` / `structure_beard.go` / `structures.go`）。
2. **6D 群系 R-树与 2D/Y 分离气候采样**（原 `biomeTree` 占总 CPU 约 37%）：
   将二叉 k-d 树替换为 64 字节单缓存行节点的 6 叉 7D 最小周长 R-树，引入 `lastLeaf`
   + 全局距离下界无重叠快速返回、L1 直接映射缓存、2D 气候列缓存（主世界 5 维与
   下界 6 维免随 Y 重算，主世界 `depth` 线性展开）、`FuzzyBiomeAt` 8 角点抖动缓存与
   位掩码取模，并把 `chunkBiomeSet` 改为 `(quartX, quartZ)` 外层、`quartY` 内层遍历
   （`biome.go` / `features_part3.go`）。
3. **密度函数 DAG 共享与 Evaluator 零分配槽位缓存**（原 map 分配占 35%）：
   `parseNodeMemo` 在构造 `Router` 时按名称复用相同 `*Node`（消除重复的 `interpolated`
   / `flat_cache` / `cache_2d` 节点）；为 `flat_cache` / `cache_2d` / `cache_once`
   分配无指针定长槽位数组并用 `cacheGen++` 实现 O(1) 重置；预绑定 `BlendedRef`、
   预收集 `interpNodes`、内联 `evaluateSpline` 二分查找，并在 `nodeMul` 中增加 `0*x`
   短路（跳过主世界 `y ≥ 256` 与 `y = -64` 的 10 层无效地形噪声求值）。
4. **噪声热路径、延迟条件网格与单元格批量填充**：
   `ImprovedNoise` 改用 512 字节加倍 `uint8` 置换表与 `fastFloor`（保留无分支查表
   `gradDot`）；`PerlinNoise`/`BlendedNoise` 预展活跃八度并前置 `wrap` 范围检查；
   条件性 `interpolated` 网格（面条洞穴/矿脉）改为按角点延迟求值；新增
   `fastDensityPlan` + `fillBaseChunkCells` 按 4×8×4 单元格跳过地上全空气/地下全实心
   单元格并按 `y→z→x` 顺序增量三线性插值（覆盖主世界、下界与末地）；`oreVeinAt`
   前置 `y ∈ [-60, 50]` 范围过滤。
5. **紧凑 `uint16` 方块驻留存储**（原 `newBaseChunk` 占总 CPU 约 13%）：
   新增锁自由读的全局方块状态驻留表（`block_intern.go`），`GeneratedChunk` 与
   `baseChunk` 统一保存 `[]uint16`（192 KiB/区块，较 2.36 MiB 降 12× 且零 GC 指针），
   快照与展开退化为整块 `copy`；`VanillaGenerator.GenerateChunk` 通过
   `ForEachNonAirID` + 原子快照缓存跳过每方块注册表字符串/属性查询。
6. **地表系统、含水层与地物区域缓冲复用**：
   缓存 `SurfaceSystem` 静态噪声/粘土带与预驻留 `surfaceRule.applyID`，预计算区块
   四角 `preliminarySurfaceLevel`；会话内复用 `Aquifer` 切片与定长直接映射
   `prelimCache` 并消除 `barrier` 闭包；`featureResult` 改用 16 字节无指针
   `compactFeatureWrite`，`featureWorld.overlay` 改用打包坐标 `biomeKey` → `uint16`。
7. **回归测试与基准**：
   新增 `TestRingOriginsNearMatchesFull`、`TestBiomeTreeQueryWithHintMatchesBruteForce`、
   `TestFastDensityCellFillMatchesPointwise`、`TestBlockInternerConcurrentRoundTrip`
   （`internal/world/vanilla/worldgen_perf_test.go`）与 `BenchmarkWorldPrefetch256`
   （`internal/world/prefetch_bench_test.go`）。

前后实测数据与官方 1.21.11 对照见 [§2.13](#213-世界生成器深度优化与官方-12111-区块生成对照2026-12-15最新)。

### 3.84 实体流体盒查询批量读取（2026-12-24）

#### Profile 基线

Windows amd64 / Intel i5-10210U / Go 1.27.5，在 `0de4fe67` 上补充专项基准
后采集基线，再修改运行时函数。混合 profile 用以下命令复现。

```powershell
go test ./internal/server -run '^$' -bench '^(BenchmarkServerTick|BenchmarkServerTickManyPlayers|BenchmarkBrainFamilyMatrix)$' -benchmem -benchtime=300ms -count=1 '-cpuprofile=logs/perf-scout.cpu' '-o=logs/perf-server.test.exe'
go run cmd/pprof -top -nodecount=28 logs/perf-scout.cpu
```

在 AI 家族与 Tick 混合采样中，`fluidHeightForBox` 累计 CPU 样本占 14.17%。
其 `BlockAtNoLoad` 调用累计占总样本 10.11%，读取上方流体累计占 2.44%。
`BenchmarkFluidHeightForBox` 固定干燥/水/含水生物盒及高盒体作为专项基线。

#### 改动与结果

多格实体盒扫描改成 `LoadedColumn` 按列批量读取，使用栈上 9 状态缓冲区，
每批扫描 8 格并读取额外一格来判断连续流体顶面。单格盒复用原逐格查询函数。
返回高度、闭区间边界、未加载区块与高度范围语义由
`TestFluidHeightForBoxMatchesReference` 对原逐格参考算法验证。

专项基准前后使用以下相同命令，每项报告 6 次中位数。

```powershell
go test ./internal/server -run '^$' -bench '^BenchmarkFluidHeightForBox$' -benchmem -benchtime=500ms -count=6
```

| `BenchmarkFluidHeightForBox` 场景 | 前 ns/op | 后 ns/op | 前 B/op | 后 B/op | 前 allocs/op | 后 allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `dry_item` | 60.14 | 57.22 | 0 | 0 | 0 | 0 |
| `dry_mob` | 576.25 | 302.00 | 0 | 0 | 0 | 0 |
| `water_mob` | 1,280.50 | 467.95 | 0 | 0 | 0 | 0 |
| `waterlogged_mob` | 1,246.00 | 404.10 | 0 | 0 | 0 | 0 |
| `tall` | 8,315.50 | 2,209.50 | 0 | 0 | 0 | 0 |

现有 AI 家族基准固定 3000 次迭代，报告前后各 6 次中位数。

```powershell
go test ./internal/server -run '^$' -bench '^BenchmarkBrainFamilyMatrix/(aquatic_squid|allay|axolotl|frog)$' -benchmem -benchtime=3000x -count=6
```

| `BenchmarkBrainFamilyMatrix` | 前 ns/op | 后 ns/op | 前 B/op | 后 B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| `allay` | 215,607 | 201,662.5 | 0 | 0 | 0 |
| `axolotl` | 276,550 | 188,252.5 | 57 | 57 | 0 |
| `aquatic_squid` | 183,517 | 149,798 | 57 | 49 | 0 |
| `frog` | 98,581 | 86,957.5 | 3 | 76.5 | 0 |

该混合基准含世界/后台采样噪声，分配数字波动，不作为专项流体查询分配结论。
重新采集混合 CPU profile 时，`fluidHeightForBox` 累计样本约占 11.01%，
`BlockAtLoaded` 累计样本约占 25.64%。不同短 profile 的比例仅用于复核热点方向。
已知限制包括 Windows 短测的频率与后台采样波动，特别是 tall 基线样本为
7,497–9,406 ns/op。真实服务器负载收益与官方实体逐帧对拍仍待验证。

#### 验证记录

- [x] `gofmt`、`go vet ./...`。
- [x] `go test ./internal/item ./internal/protocol ./internal/world -count=1`。
- [x] `go test ./internal/server -run '(Fluid|Water|Environment|MobAITrace|NeutralMobAITrace|BrainFamilyTraceCoverage)' -count=1`。
- [x] `go test ./... -run '^$'`，全仓测试编译通过。
- [x] `scripts/test-groups.py --verify`，三个 suite 的 misc 均为 0。
- [x] `scripts/check_docs_links.py`。
- [ ] 本批完整 `go test ./... -count=1` 与 Linux/CGO race。
- [ ] 官方服务端实体物理逐帧对拍与真实服务器负载收益。

### 3.85 世界生成高度查询复用现有高度图（2026-12-24）

#### 依据与实现

Windows amd64 / i5-10210U / Go 1.27.5，`a016f303` 的
`BenchmarkGenerateChunkSequential` CPU profile 中，`chunkHeightmap` 累计占
3.72%。重复采样中占 4.65%。原实现每次从区块最高建造高度向下逐格扫描，
地物高度修饰器会重复扫描地表上方约 250 层空气。

`GeneratedChunk` 已经逐次维护 `heights`（WORLD_SURFACE_WG）。现在地表
高度查询直接读取该数组，OCEAN_FLOOR/MOTION_BLOCKING 查询从最高非空气格
开始，继续应用原有谓词。运行时只增加局部标量，复用既有数组。
本批资源配置、结构体与缓冲容量均沿用原值。

#### 完整区块吞吐与运存

前后二进制使用相同测试源码，分别运行独立进程。每组连续生成相同的 60 个
相邻区块，前后各 6 组，交替执行 A/B、B/A。各指标取六组中位数。

```powershell
go test ./internal/world/vanilla -c -o logs/worldgen-heightmap-after.test.exe
./logs/worldgen-heightmap-after.test.exe -test.run='^$' -test.bench='^BenchmarkGenerateChunkSequential$' -test.benchmem -test.benchtime=60x -test.count=1 -test.cpu=8
```

| GOMAXPROCS | 前 ns/op | 后 ns/op | 时间变化 | 前 B/op | 后 B/op | 前 allocs/op | 后 allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 8 | 95,548,955.5 | 89,342,541 | −6.50% | 24,946,349 | 24,906,882.5 | 16,860.5 | 16,863 |
| 2 | 127,702,431.5 | 118,631,576 | −7.10% | 23,561,881 | 23,425,238 | 16,687 | 16,510 |

使用 Windows `GetProcessMemoryInfo` 每 25ms 读取进程累计
`PeakWorkingSetSize` 与 `PeakPagefileUsage`。峰值工作集表示物理驻留，
峰值私有提交包括可能换出的私有页。以下为同一批进程的六组中位数，单位 MiB。

| GOMAXPROCS | 前峰值工作集 | 后峰值工作集 | 前峰值私有提交 | 后峰值私有提交 |
| --- | ---: | ---: | ---: | ---: |
| 8 | 165.885 | 162.174 | 197.100 | 193.418 |
| 2 | 177.568 | 173.787 | 204.461 | 204.029 |

六组中的最大峰值工作集，8 核为 169.254 → 167.945 MiB，2 核为
211.641 → 211.480 MiB。8 核最大私有提交为 200.395 → 200.410 MiB，
差约 16 KiB，2 核为 210.891 → 209.562 MiB。Go 并发生成、池与 GC 时序
使 B/op、allocs/op 和进程水位略有波动。

#### 专项查询

`BenchmarkChunkHeightmap` 每 op 查询同一地形的全部 256 列，前后各
`-test.benchtime=500ms -test.count=6 -test.cpu=8`，报告中位数。

| 查询 | 前 ns/op | 后 ns/op | 前/后 B/op | 前/后 allocs/op |
| --- | ---: | ---: | ---: | ---: |
| WORLD_SURFACE_WG | 326,907 | 954.4 | 0 / 0 | 0 / 0 |
| OCEAN_FLOOR_WG | 512,512.5 | 8,682 | 0 / 0 | 0 / 0 |
| MOTION_BLOCKING_NO_LEAVES | 613,999 | 3,863.5 | 0 / 0 | 0 / 0 |

`TestChunkHeightmapMatchesFullScan` 对原来的完整扫描做逐列比较，覆盖所有
高度图类型、空列、流体、树叶、花草、雪、空气变体、顶底边界、负坐标、越界
坐标，以及主世界/下界/末地完整生成区块。

本机笔记本短测存在 CPU 频率波动，2 核各组生成耗时为优化前 94.54–166.69 ms、
优化后 86.81–135.35 ms。真实跑图负载、Linux 运存与长期稳定水位仍待验证。

优化后 60 区块 CPU profile 中，`chunkHeightmap` 累计样本为 0.06%。
采样命令在上述二进制参数后追加 `-test.cpuprofile=logs/worldgen-heightmap-after.cpu`，
通过 `go run cmd/pprof -list=chunkHeightmap logs/worldgen-heightmap-after.cpu` 查看。
该短 profile 用于确认顶部空气扫描热点已消除。

#### 验证记录

- [x] `gofmt`、`go vet ./...`。
- [x] `go test ./internal/world/vanilla -count=1 -timeout=20m`，80.494s，通过全部地形、地物与结构测试。
- [x] `go test ./internal/world -count=1`。
- [x] `go test ./... -run '^$'`。
- [x] `scripts/test-groups.py --verify`，三个 suite 的 misc 均为 0。
- [x] `scripts/check_docs_links.py`。
- [ ] 本批 Linux/CGO race、真实跑图负载与长期运存水位。

### 3.86 分模式三维寻路代价基准（2026-12-24）

Windows amd64 / Intel i5-10210U / Go 1.27.5，
`go test ./internal/server -run '^$' -bench '^BenchmarkMobPath3DModes$' -benchtime=100ms -benchmem`：

| 基准 | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkMobPath3DModes/Water` | 588,571 | 2,968 | 0 |
| `BenchmarkMobPath3DModes/Flying` | 733,046 | 3,728 | 0 |
| `BenchmarkMobPath3DModes/Allay` | 108,816 | 553 | 0 |

场景为 16 格对角路径、复用的 `Path3DChecker` 与 `dst` 切片；水域为 33×33
水层，飞行场景使用 3×3 幽灵碰撞盒。水生/飞行因每节点回调与水体 malus /
大碰撞盒导致搜索节点显著多于 Allay，本表用于后续分模式优化基线，
不代表真实服务器负载或与原版逐帧对齐。

## 4. 尚未覆盖与已知限制

- **真实客户端**：所有端到端数据均来自 `cmd/gmcsload` loopback，没有真实
  客户端渲染、FPS、区块视觉卡顿或真实网络 RTT/丢包观测。
- **真实公网/长时间运行**：没有数小时 soak、真实 1 GiB 虚拟机、真实磁盘
  故障或高延迟网络下的验收；当前 300/10 人样本都是 40–60 秒短测。
- **官方对照的采样不对称**：官方 300 人在约 8.5 秒后 `/tick query` 超时，
  其 P99 是最后可用样本，不能与 gmcs 的 40 秒末指标完全同窗口比较。
- **世界生成差异**：见 [VANILLA_DIFF.md](VANILLA_DIFF.md)；性能数据不
  代表最终方块/群系/结构已逐项与原版一致。
- **区域文件并发写/长时间保存**：`BenchmarkSaveChunkPayload` 已覆盖单区块
  编解码，区域文件并发写与断电恢复仍可继续压测。
- **调度分析**：尚未做 `go tool trace` 的 goroutine 阻塞/抢占长时分析。
- **高密度掉落物/实体**：已有实体跟踪基准，但极端密度下的广播与内存增长
  仍需专项 soak。

## 附录：补充验收与历史实验记录

> 本附录保留不进入第 2、3 节编号序列的补充验收与观测：环境、样本时长
> 与当前基准不同，不能直接与第 2 节数据比较。按日期排列。

### A.1 2026-12-05 验收（历史）

无 UI 客户端、loopback、`view_distance=10`、全新世界、12 个 gmcsload
客户端随机移动 30 秒：

```text
gmcsload -players 12 -duration 30s -ramp 20ms \
  -move-interval 50ms -random-move -move-radius 512 -speed 5.6
```

结果：

| 指标 | 结果 |
| --- | ---: |
| 成功进入世界 | 12 / 12 |
| ChunkData | 1,164 / 30 s |
| 区块吞吐 | **≈38.8 区块/s** |
| 峰值 RSS | **408,404 KiB ≈399 MiB** |
| 包总量 | 58,177（71.96 MiB） |

配置：

```json
{
  "view_distance": 10,
  "spawn_monsters": false,
  "max_mobs": 0,
  "memory_limit_mib": 400
}
```

验收：

```text
> 8 区块/s
< 500 MiB
```

两项均满足；`Go memory limit enabled mib=400` 已生效。峰值 RSS 仍接近
400 MiB，后续若增加生成并发或视距，需要重新测量并保留 GOMEMLIMIT。

### A.2 在线玩家快照复用（HEAD `868ebb9`）

`playerSnapshot` 改为读取玩家注册/注销时维护的不可变 `playersSnap`，不再每个
Tick/广播调用重新分配玩家切片；无在线玩家时返回 nil，避免空切片分配。

同一 mi 环境、12 客户端、30 秒随机移动复测：

| 指标 | 结果 |
| --- | ---: |
| ChunkData | 1,487 / 30 s |
| 区块吞吐 | **≈49.6 区块/s** |
| 峰值 RSS | **402,464 KiB ≈393 MiB** |

仍满足：

```text
> 8 区块/s
< 500 MiB
```

全量普通测试通过；`go test -race ./internal/server` 通过（902.5s）。

### A.3 区块生成吞吐与 400 MiB 内存上限（2026-12-07）

测试机：mi（Linux，Intel i5-8250U，8 vCPU）。
命令：

```bash
GOMEMLIMIT=400MiB go test ./internal/world -run '^$' \
  -bench BenchmarkWorldPrefetchDimensions -benchtime=1x -count=1
```

7×7 区块冷预取：

| 维度 | 49 区块耗时 | 吞吐 |
| --- | ---: | ---: |
| 主世界 | 4,519 ms | 10.84 chunks/s |
| 下界 | 1,733 ms | 28.27 chunks/s |
| 末地 | 643 ms | 76.14 chunks/s |

进程最大 RSS：约 **214 MiB**。默认 `memory_limit_mib=400` 已启用 Go
软内存上限，三个维度均超过 8 chunks/s。下界从历史约 47 chunks/s 降到
约 28 chunks/s 是近期 legacy/下界地物兼容修正的代价；同机基线
`41f2b43` 也是约 27 chunks/s，因此不是本轮形状修正引入的回退。

同时 `ChunkSampler.Density` 对最终密度为 `minecraft:interpolated` 的区块
直接复用预计算 lattice，避免逐方块再次经过求值器节点分派；结果仍与
`K` 点采样一致（`TestChunkSamplerMatchesPointwise`）。

### 阶段 D3：Brain 家族 benchmark 基线（2026-12-18）

命令（本机 `-24` 并发，每家族 32 只，无玩家目标，夜间固定 RNG）：

```bash
go test ./internal/server -run '^$' \
  -bench '^BenchmarkBrainFamilyMatrix$' -benchmem -benchtime=100ms -count=1
```

本轮只采集基线；后续 E2 优化用同一命令/代表生物对比前后 CPU/alloc。

| 家族 | ns/op（32 只） | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| allay | 607,370 | 3,662 | 0 |
| axolotl | 395,137 | 30,350 | 3 |
| aquatic_squid | 338,460 | 16,259 | 2 |
| blaze | 75,177 | 9 | 0 |
| breeze | 84,295 | 7 | 0 |
| creaking | 84,454 | 7 | 0 |
| endermite | 86,770 | 7 | 0 |
| evoker | 81,060 | 8 | 0 |
| fish_cod | 360,322 | 19,704 | 2 |
| frog | 100,252 | 10 | 0 |
| ghast | 74,049 | 1 | 0 |
| giant | 68,991 | 8 | 0 |
| guardian | 305,264 | 21,790 | 2 |
| illusioner | 85,396 | 10 | 0 |
| nautilus | 169,940 | 21,118 | 2 |
| parched | 77,748 | 8 | 0 |
| phantom | 109,716 | 26,408 | 2 |
| pillager | 95,379 | 219 | 0 |
| pufferfish | 304,064 | 19,594 | 2 |
| ravager | 89,215 | 9 | 0 |
| shulker | 68,042 | 1 | 0 |
| silverfish | 151,271 | 17 | 0 |
| slime | 88,562 | 71 | 2 |
| tadpole | 361,897 | 24,113 | 3 |
| vex | 82,910 | 2 | 0 |
| warden | 75,316 | 9 | 0 |
| witch | 77,840 | 9 | 0 |
| wither | 71,334 | 11 | 0 |

注：水生/飞行家族（squid/dolphin、axolotl、fish、guardian、pufferfish、
nautilus、tadpole、phantom）存在 2–3 alloc/op，主要来自三维水生/飞行路径
缓冲；本轮不改变行为，仅作为 E2 优化基线。


### 阶段 A6：区块帧压缩指标（2026-12-18）

`Server.MetricsSnapshot` / `/debug/metrics` 新增区块数据包压缩观测字段：

- `CompressCalls` / `CompressNanos` / `CompressMaxNanos`：实际压缩调用数、
  累计耗时与单次最大耗时（纳秒）；命中共享帧缓存不重复计入。
- `CompressP50Nanos` / `CompressP95Nanos` / `CompressP99Nanos`：最近 1024 次
  压缩耗时的环形样本分位数。
- `CompressInputBytes` / `CompressOutputBytes`：累计压缩前/后字节数，可用于
  估算压缩比。

回归：`TestMetricsCompressionStats`、`TestCompressPercentilesRingWrap`。
该指标只覆盖区块帧实际压缩，不包含编码 NBT/调色板与网络写出耗时。

### 阶段 A6：单玩家/10/20 玩家 tick 延迟矩阵（2026-12-19）

环境：Windows amd64 开发机，Go 1.27.5。测试使用轻量内存会话（`writer=io.Discard`，
不经过网络），出生点附近 32 只静止盔甲架；先预热 10 tick，再以每 10 tick
批平均耗时作为单 tick 样本，共 100 个样本。Windows 定时器分辨率下单 tick
可能测成 0，因此批平均结果代表服务端逻辑 tick 成本，不含客户端渲染、真实
网络与磁盘 IO。

命令：

```bash
go test ./internal/server -run TestTickLatencyPlayerMatrix -count=1 -v
```

| 玩家数 | P50 | P95 | P99 | 最大批平均 |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 73.38 µs | 127.06 µs | 166.92 µs | 178.41 µs |
| 10 | 100.00 µs | 177.43 µs | 199.81 µs | 199.92 µs |
| 20 | 100.23 µs | 204.15 µs | 255.30 µs | 299.41 µs |

这是开发机上的一次运行记录，用于回归量级参考；测试断言仅防止 P99 超过
1 秒的数量级回退，不将绝对阈值作为 CI 性能门禁。

#### 固定入口基线（2026-12-19）

环境：Windows amd64，Intel i5-10210U @ 1.60GHz，Go 1.27.5。命令：

```bash
bash scripts/bench-baseline.sh 1
```

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkGenerateChunk` | 1,041,022,300 | 206,454,048 | 307,485 |
| `BenchmarkGenerateChunkWarm` | 31,769,573 | 3,404,896 | 16,192 |
| `BenchmarkEncodeChunkPayload` | 39,634 | 106,496 | 1 |
| `BenchmarkSaveChunkPayload` | 15,344,515 | 33,429 | 47 |
| `BenchmarkLoadChunkPayload` | 133,619 | 43,535 | 19 |
| `BenchmarkServerTick` | 140,098 | 347 | 1 |
| `BenchmarkServerTickManyPlayers` | 462,083 | 5,976 | 46 |
| `BenchmarkEntityTracking` | 5,020 | 0 | 0 |

`BenchmarkGenerateChunk` 首次运行包含测试内一次性初始化/冷缓存成本；本表
仅作为本机基线记录，后续性能改动使用同一命令补优化前后对比。

### 阶段 E1/E2：协议写与输出溢出缓冲（2026-12-19）

本轮在不改变协议字节与队列顺序的前提下做两项低风险分配优化：

- `protocol.WritePacketWithCompression` 同步写路径不再构造中间的完整
  `frame` 切片：VarInt 前缀在栈上编码，压缩负载直接写入调用方 writer，
  复用既有压缩缓冲池；`CompressPacketFrame` 的共享帧返回语义保持不变。
- `sessionOutput.loop` 从溢出缓冲取消息时直接追加到循环复用的批次切片
  （`appendSpill`），不再每批分配临时 `[]outboundMessage`；溢出 FIFO
  顺序由 `TestSessionOutputSpillKeepsOrder` 继续覆盖。

同机基准（Windows amd64，Intel i5-10210U，Go 1.27.5，
`go test ./internal/protocol -run '^$' -bench BenchmarkWritePacketWithCompression
-benchmem -benchtime=1000x`）：

| 版本 | ns/op | B/op | allocs/op | 说明 |
| --- | ---: | ---: | ---: | --- |
| 优化前 | 121,247–118,430 | 1,299 | 1 | 中间 frame 切片 |
| 优化后 | 121,247 | 1,099 | 1 | 栈上前缀 + 池化压缩缓冲 |

注：zlib 首次初始化仍有一次分配，计时受 Windows 抖动影响；本记录仅说明
移除中间 frame 复制后每包分配字节下降，不声称吞吐提升。E1 的完整 region
worker、零拷贝队列与 E2 的 AI/寻路分区并行仍待后续 profile 驱动推进。

### 阶段 E2：AI/实体 tick 与寻路分配优化（2026-12-22）

环境：Windows amd64，Intel i5-10210U @ 1.60GHz，Go 1.27.5。对比基线使用
`git worktree add --detach /tmp/gmcs_e2_before HEAD`（`3a20eb2f`，未包含本轮
E2 改动）与当前工作区，在同一命令下各跑 3 次取中位数：

```bash
go test ./internal/server -run '^$' \
  -bench '^(BenchmarkBrainFamilyMatrix|BenchmarkMobAITick|BenchmarkBrainMobAITick)$' \
  -benchmem -benchtime=200ms -count=3
```

profile 定位到的主要热点与对应改动：

- **同类目标/猎物 O(N²) 扫描**：128 僵尸互相扫描猎物、128 青蛙扫描史莱姆
  导致 `maps.(*Iter).Next` 与 `nearestZombiePreyLocked` 占 CPU 大头。新增
  `mobQueryIndex`（随 `tickScratch` 跨帧复用、tick 内首次查询时按需构建），
  预分桶 kind / 僵尸猎物 / 敌对 / 灾厄猎物 / 青蛙猎物；查询仍校验生物仍在
  `s.mobs` 以避免 tick 中删除的实体被误用；tick 外测试路径退回原扫描。
  同时把距离比较改为平方距离，并把 `findParentLocked` / `findBreedPartnerLocked`
  改用同 kind 桶。
- **环境方块重复扫描**：`tickMobs` 原来每只生物每 tick 分别调用
  `tickMobEnvironment`、`tickMobFreeze`、`tickMobSweetBerry`，各自扫描同一
  碰撞盒。现在一次 `environmentInBox` 结果（含甜浆果）在
  `tickMobEnvironmentWithBlocks` / `tickMobFreezeWithBlocks` /
  `tickMobSweetBerryWithBlocks` 间复用；末影人传送改变位置时重新扫描。
  `tickMobFreeze` 增加“无细雪且 ticksFrozen=0”快路径，跳过 `canFreeze` 的
  标签/装备检查。炼药锅脚部方块改为一次 `standingCauldrons` 同时判定。
- **流体热路径字符串解析**：`fluidInfoOf` 原来对每个候选方块调用
  `registry.StateProps` 且 `strconv.Atoi(level)`；新增状态表（水/岩浆
  source/falling/amount 预计算），`fluidInfoForFlow` 先查 O(1) `StateKindOf`
  位表；`fluidHeightForBox` 直接读取一次方块状态并复用已解析 fluidInfo，
  不再在 `fluidTopAboveBox` 里二次读取当前方块。
- **唱片机跳舞扫描**：`jukeboxPlayingNear` 从 7×7×7=343 次逐格
  `BlockAtNoLoad` 改为按 7×7 列 `LoadedColumn`（49 次批量读取，栈上缓冲）。
- **僵尸海龟蛋扫描**：3×3×3 扫描改为 9 列 `LoadedColumn` + 海龟蛋状态 ID
  区间快速过滤，不再对每个石头/空气做方块名二分查找。
- **三维 A* 分配**：`world.FindPath3D` 每次寻路分配 map/heap/返回切片，
  且调用方闭包逃逸。新增 `sync.Pool` 复用的 A* 临时表、
  `FindPath3DCheckerInto` 接口化节点检查（`mobPathCheck` 复用 Server 字段，
  不再生成闭包），以及 `mob.PathBuf` 复用路径切片容量（`clearPath` 清空
  `Path` 但保留底层数组）。水生/飞行/Allay 每 op 的 1–3 次分配降到 0。

前后中位数对比（32 只/家族；热家族与整体基准）：

| Benchmark | 前 ns/op | 后 ns/op | 前 allocs | 后 allocs | 前 B/op | 后 B/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkMobAITick`（128 僵尸） | 950,868 | 287,543 | 43 | 22 | 5,471 | 1,773 |
| `BenchmarkBrainMobAITick`（128 青蛙） | 1,078,550 | 359,795 | 0 | 0 | 198 | 64 |
| allay | 667,622 | 224,258 | 0 | 0 | 3 | 1 |
| axolotl | 481,919 | 253,858 | 3 | 0 | 29,117 | 192 |
| aquatic_squid | 448,412 | 207,268 | 1 | 0 | 16,113 | 113 |
| fish_cod | 503,738 | 225,909 | 1 | 0 | 12,977 | 128 |
| frog | 150,326 | 94,805 | 0 | 0 | 7 | 4 |
| guardian | 438,135 | 197,712 | 2 | 0 | 21,115 | 157 |
| nautilus | 251,373 | 111,013 | 2 | 0 | 20,704 | 66 |
| pufferfish | 448,162 | 211,529 | 2 | 0 | 18,863 | 149 |
| phantom | 193,988 | 141,375 | 3 | 0 | 28,907 | 266 |
| tadpole | 472,768 | 265,103 | 2 | 0 | 24,139 | 154 |
| parched | 118,270 | 93,671 | 0 | 0 | 5 | 3 |
| slime | 123,250 | 74,335 | 2 | 2 | 65 | 61 |

注：

- 表内 B/op 为测试进程（含后台世界保存/初始化）统计，部分 0 alloc/op 的
  条目仍可能出现几十至两百 B/op 的后台采样噪声；判断逐 op 分配以
  allocs/op 为准。
- `BenchmarkMobAITick` 剩余约 22 allocs/op 主要来自 128 僵尸攻击玩家时的
  `performMobAttack`/音效/协议压缩编码，不在目标选择与寻路路径。
- `slime` 每 op 仍有 2 次分配来自跳跃音效 `EncodeEntitySoundEffect` 编码。
- 本轮**未**实现跨生物 AI tick 分区/并行；目标选择、环境扫描与寻路仍由
  `tickMobs` 单 goroutine 驱动，仅消除了重复扫描、临时表/闭包/路径分配。
- 行为 trace golden（`TestMobAITrace` / `TestNeutralMobAITrace` /
  `TestBrainFamilyTraceCoverage`）保持不变；新增 `TestE2FluidStateTableMatchesProperties`、
  `TestE2MobQueryIndexFallsBackOutsideTick` 守卫预计算表与索引 tick 外回退。

### 阶段 E1：区块保存异步化与写合并（2026-12-22）

实现：

- `World.QueueFlushAsync`：自动保存循环只递增请求序号并唤醒单个后台
  `asyncSaveWorker`，不阻塞调用方；worker 等待 `asyncCoalesce` 聚合窗口
  （默认 20ms）后把窗口内所有 dirty 区块一次 `Flush`，同一区域只做一次
  region 读改写。窗口期间/保存期间新到的请求与修改进入下一批，不丢修改。
- `World.WaitAsyncSave` / `SaveStats` 用于测试与观测；`World.Close` 先
  `stopAsyncSaver`（可立即中断 coalesce 等待）再执行最终同步 `Flush`。
- `/save-all` 与 `saveAllWorlds` 保持同步 Flush（立即持久化、错误可返回），
  `autosaveLoop` 与 `World.Autosave` 改用 `QueueFlushAsync`。
- 崩溃恢复语义不变：异步路径仍调用同一个 `Flush` → `SavePayloads` →
  `saveRegion`（copy-on-write + journal/原子替换）；失败时 dirty 重新标记，
  由下一次保存/Close 重试。
- 回归：`TestE1AsyncFlushCoalescesDirtyChunks`（5 次请求 + 4 个同区域区块
  合并为 1 次保存批、Close 后重新加载内容一致）、
  `TestE1CloseDrainsPendingAsyncFlush`（coalesce 等待为 1h 时 Close 仍立即
  排空落盘）、`TestE1ServerAutosaveUsesAsyncCoalescedFlush`（服务端
  autosaveLoop 经异步队列写入并清空 dirty）。

同机基准（Windows amd64，Intel i5-10210U，Go 1.27.5，
`go test ./internal/world -run '^$' -bench '^(BenchmarkSavePayloadsCoalesced16|BenchmarkSavePayloadsSeparate16|BenchmarkAsyncFlushEnqueue|BenchmarkFlushDirtyChunkSync)$' -benchmem -benchtime=100x -count=1`）：

| Benchmark | ns/op | B/op | allocs/op | 说明 |
| --- | ---: | ---: | ---: | --- |
| `BenchmarkSavePayloadsCoalesced16` | 24,220,237 | 101,806 | 129 | 16 区块同区域合并为 1 次写盘 |
| `BenchmarkSavePayloadsSeparate16` | 438,352,138 | 536,572 | 755 | 同 16 区块逐个保存（16 次区域读改写） |
| `BenchmarkAsyncFlushEnqueue` | 59 | 5 | 0 | 异步保存提交调用方延迟（不含后台写盘） |
| `BenchmarkFlushDirtyChunkSync` | 12,293,182 | 183,180 | 50 | 同区块同步落盘延迟 |

合并后同一区域 16 区块写盘耗时约为逐个写盘的 1/18；自动保存提交从毫秒级
同步落盘变为约 59ns 入队。

### 阶段 A3：TestKickReason Windows flake 修复（2026-12-22）

根因：Play 阶段踢出时，异步 writer 写完断连帧后立即 `conn.Close()`；
Windows 上若套接字仍有未读入站数据/未完成发送，立即 closesocket 可能触发
RST，导致客户端读到 `wsarecv: An existing connection was forcibly closed`
而丢失断连包。修复：

- `sessionOutput.closeAfter` 与普通帧共用 FIFO/溢出队列（不再因主队列瞬时满
  直接关闭并丢弃断连帧），保证断连帧排在已入队帧之后。
- 写完断连帧并 Flush 后，对 TCP 连接先 `CloseWrite()`（发送 FIN）并保留
  50ms 排空窗口，再执行完整 `Close()`。
- 回归：`TestKickReason` 连续 20 次通过；`TestPrimedTntExplodesAndDestroysBlocks`
  连续 10 次通过（未发现需要修复的问题）。

### 阶段 A4：区块流送视距矩阵（2026-12-22，部分覆盖）

可复现入口：`go test ./internal/server -run '^TestA4ChunkStreamViewDistanceMatrix$' -count=1 -v`。
测试使用真实 loopback 会话与测试平坦生成器，按 `view_distance=2/6/10/16`
测量中心窗口铺满时间（`ChunkFillMaxNanos`）、跨区块追平时间
（`ChunkStreamCatchUpMaxNanos`）、最大空洞数（`ChunkStreamHolesMax`）、
流送队列峰值（`ChunkStreamQueueMax`）与缓存条目（`ChunkCacheSize`）；
视距 > 3 时移动距离取 `vd-2` 个区块，使新 7×7 中心窗口超出旧视距网格。

本机 Windows amd64 / i5-10210U / Go 1.27.5 单次结果：

| view_distance | 视距网格区块 | fillMax | catchUpMax | holesMax | queueMax | cacheSize |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 2 | 25 | 49.257 ms | 14.778 ms | 25 | 0 | 30 |
| 6 | 169 | 108.229 ms | 32.630 ms | 49 | 169 | 180 |
| 10 | 441 | 126.670 ms | 22.253 ms | 49 | 441 | 456 |
| 16 | 1089 | 117.865 ms | 21.421 ms | 49 | 1089 | 1024 |

真实服务端（`dist/gmcs` + `dist/gmcsload`）采样脚本：
`scripts/stream-matrix.sh --duration 10s --players 1 --out logs/stream-matrix`
（另可用 `--pprof` 采 goroutine/RSS；采样口径来自 `/debug/metrics`）。

- `gmcsload` 静止站桩 + 命令脚本测试（本次运行，真实生成器，loopback）：
  vd2 loadedMax=49 / queueMax=0 / chunksSent=50 / fillMax=1823 ms；
  vd6 loadedMax=129 / queueMax=148 / chunksSent=198 / fillMax=4636 ms；
  vd10 loadedMax=119 / queueMax=423 / chunksSent=212 / fillMax=5177 ms；
  vd16 loadedMax=67 / queueMax=1075 / chunksSent=118 / fillMax=9669 ms。
  该脚本当前移动阶段未稳定产生跨区块追平样本（`catchUpMax=0` 为未触发），
  因此追平结论以上述 Go 矩阵测试为准。
- 注意：Go 矩阵为测试平坦生成器、无客户端渲染，不等价于官方客户端视觉/
  操作手感；真实网络抖动与真实客户端视觉仍属外部人工验证阻塞项。
- 非直线场景覆盖：`TestA4ChunkStreamMovementScenarios`（2026-12-22 本机
  Windows/amd64，loopback）：
  - 斜向步行（vd6，+64/+64 格）：catchUpMax = 72.005 ms，holesMax = 49，
    queueMax = 169；队列最终排空。
  - 高速飞行（vd6，旁观者突发 10×8 格 = +80 格）：catchUpMax = 63.941 ms，
    chunksSent = 234（初始 169 + 新增 5 列 65），queueMax = 169；队列排空。
  - 掉线重连（vd6）：重连后再次铺满 169 区块，fillMax = 125.828 ms，
    chunksSent = 338（两轮各 169），queueMax = 169。
  - 跨维度（vd2，`/dimension the_nether`）：chunksSent = 50（旧 25 + 新 25），
    holesMax = 25，queueMax = 0；下界使用真实生成器故耗时约 3.7s。
  - 死亡重生（vd6，先传送到 +128/+128 再致死重生）：chunksSent = 383，
    holesMax = 49，queueMax = 169；重生后队列排空。

### 三维寻路代价模型基准（2026-12-24）

本机 Windows amd64 / i5-10210U / Go 1.27.5，
`go test ./internal/world -run '^$' -bench 'BenchmarkFindPath3DFlat' -benchmem -count=1`：

| 基准 | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| `BenchmarkFindPath3DFlat`（无代价） | 14,604 | 751 | 5 |
| `BenchmarkFindPath3DFlatWithCosts`（Terrain+Openable） | 34,604 | 744 | 5 |

说明：这是带可选回调的寻路接口对比，并非优化前后对照；带代价路径因每节点
调用 Terrain/Openable 回调约慢 2.37×，尚未做回调内联或缓存优化。

### 阶段 A5：短时 soak 与 100 次重连（2026-12-22，部分覆盖）

1. 30 秒短时 soak（非 2 小时长期结论）：
   `bash scripts/soak.sh --launch-config /tmp/a5/soak.json --duration 30s --interval 15 --players 2 --label a5soak --out logs/a5-soak --load-args "-random-move -move-radius 128 -move-interval 100ms -jump-interval 2s -attack-interval 1s -command-interval 5s -command '/weather rain'"`
   （view_distance=6、max_mobs=20、autosave=5s；日志见 `logs/a5-soak/`）。
   - RSS：215 → 峰值 344 → 末值 340 MiB（首末增长 125 MiB，处于世界/区块
     缓存建立阶段，未达到稳态，不能据此判断长期无增长）；
   - goroutine：35 → 峰值 35 → 末值 18；fd/句柄：191 → 峰值 193 → 末值 190；
   - tick P99 峰值 19.07 ms，单帧最大 27.37 ms，推导 TPS 19.27；
   - ChunkFillMax = 5443.32 ms，ChunkStreamCatchUpMax = 308.71 ms，
     ChunkStreamQueueMax = 169，末次实体 20 只生物、0 掉落物/经验球/载具；
   - 服务器错误/panic 日志 0。
2. 100 次重连压测：
   `bash scripts/reconnect-stress.sh --launch-config /tmp/a5/reconnect.json --connections 100 --players 20 --round-duration 2s --round-sleep 0 --settle 20 --out logs/a5-reconnect --client-args "-random-move -move-radius 32 -move-interval 100ms -ramp 10ms" --max-goroutine-delta 8 --max-fd-delta 32`
   - 5 轮 × 20 客户端全部进入世界：100/100，失败 0；
   - 空闲 20s 后 Players=0、LoadedChunks=0、ChunkQueue=0；
   - goroutine 17 → 末值 18（Δ1）；fd/句柄 168 → 末值 190（Δ22，上限 32）；
   - RSS 39 → 末值 254 MiB（世界/区块缓存尚未释放到基线，仅短时观测）；
   - 服务器日志 error/panic 行数 0。
   - 说明：首轮使用默认 gmcsload 起步节流 + 1s 轮时长时，末尾 3–4 个客户端
     在自身 1s 上下文截止前出现 `dial tcp ... i/o timeout`（起步过慢导致，
     非服务端拒绝）；改用 `-ramp 10ms -round-duration 2s` 后 100/100 通过。
3. 空闲释放阶段 1 真实进程观测（2026-12-22，`dist/gmcs` + `gmcsload`
   2 玩家 5s 跑图后断线，view_distance=6、spawn_monsters=false）：
   - 断线时 RSS 227 MiB / fd 191 / goroutine 35；
   - 空闲 12s：RSS 244 MiB / fd 189 / goroutine 22；
   - 空闲约 35s（`idleStage1Delay=30s`，日志出现
     `空闲服务器释放运行时缓存 stage=1`）：RSS 回落到 79 MiB / fd 189 /
     goroutine 18，Players=0、LoadedChunks=0、ChunkQueue=0、ChunkCacheSize=0。
   - 阶段 2/3/4 的真实 2m/5m/15m 内存/句柄回落尚未做实机观测；其阶段切换
     顺序由 `TestIdleReleaseStages`（注入纳秒级延迟）覆盖，不把该单测结果
     当成真实时长验证。
4. 自动保存与 `/save-all` 并发一致性：新增
   `TestE1AsyncAutosaveAndSaveAllConcurrent`（4 协程持续改区块 +
   autosaveLoop 异步队列 + 显式 `saveAllWorlds` 并发），`-count=3` 通过；
   停止后最后一次修改经异步队列落盘，重开世界读取一致。
5. 尚未完成（不作为已验证结论）：2 小时以上 soak 与 RSS 单调性、
   2m/5m/15m 真实空闲阶段、强杀/磁盘故障恢复（已有故障注入单测但未做
   真实进程强杀）；因此 `docs/NEXT_TODO.md` A5 仍保留未勾选的长期项。
