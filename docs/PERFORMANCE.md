# 性能基准

本文件记录 gmcs 的**运行环境与复现条件、最新性能数据与关键算法说明**。
历史优化记录、早期当前快照与补充验收观测拆分为
[PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md)。本文件与历史文件是性能
数字的维护处；[README.md](README.md) 只保留结论摘要。

## 如何阅读本文

| 部分 | 内容 | 引用方式 |
| --- | --- | --- |
| [1. 环境与复现条件](#1-环境与复现条件) | 机器、Go 版本、复现命令与口径 | 复现前先读 |
| [2. 最新性能数据](#2-最新性能数据) | 2026-12-31 全量 benchmark 与端到端矩阵，以及官方旧数据对照 | 引用当前性能数字只引这里 |
| [3. 算法说明](#3-算法说明) | 内存档位、Tick、世界生成、存储、网络与基准覆盖 | 理解“为什么快/边界在哪” |
| [4. 尚未覆盖与已知限制](#4-尚未覆盖与已知限制) | 结论的边界 | 判断是否可外推 |

约定：

- 第 2 节是最新数据；历史文件中的数字反映当时版本，**不能**与第 2 节混用。
- 单次观测、短测与手工测量会明确标注，不当作稳定基准。
- “未取得”表示没有同口径数据，不是 0。
- internal 包 benchmark 未启用 PGO；PGO 只影响主程序构建（见
  [PERFORMANCE_HISTORY.md §3.3](PERFORMANCE_HISTORY.md#33-构建优化pgo-与产物体积502ce61数据复测于最新代码)）。
- 历史优化记录按时间顺序编号，编号用于外部引用（如 `PERFORMANCE_HISTORY §3.75`）。

## 1. 环境与复现条件

### 1.1 最新测试环境（2026-12-31）

- Linux amd64，12th Gen Intel(R) Core(TM) i7-12700F（20 逻辑核心），31 GiB RAM，
  交换区 31 GiB；Go 1.27.5（`linux/amd64`），OpenJDK 21.0.13.1（仅作为系统信息记录，
  本轮未运行官方服务端）。
- `internal/*` 基准未启用 PGO（`cmd/gmcs/default.pgo` 只影响主程序构建）。
- 官方 1.21.11 对照数据沿用 2026-12-12（多人 loopback）与 2026-12-15
  （区块生成吞吐）的旧记录，见 §2.3/§2.4；本轮未重新启动官方服务端。
- 所有端到端数据均来自 `cmd/gmcsload` loopback 客户端，不是真实客户端渲染、
  真实公网或数小时 soak。

### 1.2 全量 micro-benchmark 复现

```bash
# 全部包、全部 benchmark（本轮命令）
go test -count=1 -run '^$' -bench=. -benchmem -timeout 30m ./...
# 等价的项目脚本：脚本会额外执行格式/链接/构建/vet/单测/race
scripts/test.sh --bench
# 固定入口基线（世界生成、存储、Tick、实体跟踪）
bash scripts/bench-baseline.sh 5
```

单个基准模板：`go test -count=5 -run '^$' -bench='^BenchmarkName$' -benchmem ./内部包`。
本轮 §2.1 表为 `-count=1` 的全量采集，用于确认所有基准可运行并给出当前量级；
严格优化前后对比请使用同一命令 `-count=3` 以上中位数。

### 1.3 三档内存 × 环境 × 玩家矩阵复现

```bash
# 45 个场景（主矩阵 27 + 100/300 补充 18）：
# env={1c1g,4c4g,full} × mode={low,mid,high} × players={10,50,100,300,500}
scripts/perf-matrix.sh --out logs/perf-matrix --players "10 50 100 300 500"
# 先构建 dist/gmcs 与 dist/gmcsload；脚本会为每个场景创建全新世界
# 仅主矩阵为：scripts/perf-matrix.sh --out logs/perf-matrix
# 仅补充 100/300 为：scripts/perf-matrix.sh --players "100 300"
```

脚本口径（见 `scripts/perf-matrix.sh`）：

- 环境模拟：`1c1g` = `GOMAXPROCS=1` + `memory_limit_mib=1024`；
  `4c4g` = `GOMAXPROCS=4` + `memory_limit_mib=4096`；`full` =
  `GOMAXPROCS=20` + `memory_limit_mib=0`（由 `memory_mode` 选择默认软上限）。
  **这是进程内模拟，不是真实 1 GiB/4 GiB 虚拟机或 cgroup 内存硬限制**；
  Go 软上限不阻止 RSS 短时超过上限。
- 服务器配置：`view_distance=10`、`max_players=600`、`max_connections=1024`、
  `max_mobs=0`、`spawn_monsters=false`、`online_mode=false`、创造模式、
  和平难度、`world_seed=4321`、`autosave_seconds=600`、全新世界目录。
- 客户端：`gmcsload -players N -duration 60s`（500 人为 `90s`）`-ramp 20ms`
  （10 人为 `100ms`，500 人为 `10ms`）`-move-interval 50ms -random-move
  -move-radius 256 -speed 5.6`，所有客户端集中在出生点附近、随机漫游。
- 采样：每秒读取 `/proc/<pid>/status` 的 `VmRSS`、`/proc/<pid>/stat` 的
  CPU tick 差值、`GET /debug/metrics` 的 Tick 分位数/过载次数/区块指标；
  峰值 RSS 为 1 秒采样峰值（非 `VmHWM` 内核峰值），CPU 为 1 秒区间平均的峰值，
  平均 CPU 为负载期间 1 秒样本均值；表中 Tick P50/P95/P99 为负载期间采样到
  的滚动 1024 帧分位数峰值（保守取最大），最大 Tick 为全程最大单帧。
- 本轮 100 / 300 玩家与 10 / 50 / 500 使用同一脚本单次全量采集（`--players "10 50 100 300 500"`），结果合并列于 §2.2 三张表。
- 由于 loopback 客户端共享 `127.0.0.1`，矩阵脚本为每个场景生成的临时配置
  显式关闭 `connection_rate_limit`（生产默认仍开启），否则单 IP 登录限流
  会限制 50 人以上场景的实际进入人数。
- 配置字段语义见 [CONFIG_AND_TOOLS.md §1.1.1](CONFIG_AND_TOOLS.md#111-内存模式memory_mode--memory_limit_mib)；
  三档只影响 worker、缓存、队列与 Go 软上限，不改变方块/协议/游戏规则。

## 2. 最新性能数据

### 2.1 全量 micro-benchmark（2026-12-31，`-count=1`）

命令：`go test -count=1 -run '^$' -bench=. -benchmem -timeout 30m ./...`。
本轮全量运行通过，共 137 条结果（92 个顶层 benchmark 函数，含子测试），
**单次样本，不是稳定基线**（相对上轮新增
`BenchmarkRegionSchedulerParallel100Players`，含 `serial_1w` 与
`parallel_gomaxprocs` 两个子测试）：

| 包 | Benchmark | ns/op | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: |
| `internal/protocol` | `BenchmarkEncodeEntityPositionSync` | 7.027 | 0 | 0 |
| `internal/protocol` | `BenchmarkEncodeAddEntity` | 56.34 | 80 | 1 |
| `internal/protocol` | `BenchmarkWritePacketWithCompression` | 20966 | 14 | 0 |
| `internal/protocol` | `BenchmarkReadPacketWithCompression` | 938.6 | 1311 | 3 |
| `internal/protocol` | `BenchmarkReadPacketWithCompressionUncompressed` | 37.25 | 64 | 1 |
| `internal/protocol` | `BenchmarkCompressPacketFrame` | 40823 | 21482 | 2 |
| `internal/protocol` | `BenchmarkCompressPacketFramePooled` | 36482 | 0 | 0 |
| `internal/protocol` | `BenchmarkStreamWriterWrite` | 17776 | 0 | 0 |
| `internal/server` | `BenchmarkMobAITick` | 196922 | 1882 | 22 |
| `internal/server` | `BenchmarkBrainMobAITick` | 173417 | 2046 | 16 |
| `internal/server` | `BenchmarkMobPath3DModes/Water` | 322821 | 44 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Flying` | 601893 | 3 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Allay` | 155323 | 21 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/allay` | 106308 | 450 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/axolotl` | 215384 | 526 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/aquatic_squid` | 143427 | 468 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/blaze` | 41902 | 555 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/breeze` | 41131 | 527 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/creaking` | 41510 | 521 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/endermite` | 40492 | 513 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/evoker` | 41127 | 548 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/fish_cod` | 907734 | 696 | 12 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/frog` | 42583 | 528 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ghast` | 28806 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/giant` | 41105 | 552 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/guardian` | 170698 | 516 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/illusioner` | 41846 | 519 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/nautilus` | 122977 | 497 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/parched` | 40589 | 528 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/phantom` | 297618 | 632 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pillager` | 41088 | 558 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pufferfish` | 156298 | 501 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ravager` | 77084 | 541 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/shulker` | 28093 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/silverfish` | 100189 | 593 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/slime` | 30684 | 488 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/tadpole` | 181655 | 513 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/vex` | 29253 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/warden` | 37006 | 509 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/witch` | 42081 | 495 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/wither` | 39678 | 518 | 4 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Serial_1Worker` | 178770495 | 957665 | 458 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Parallel_Default` | 25374153 | 289863 | 290 |
| `internal/server` | `BenchmarkPassiveMobAITick` | 175607 | 1992 | 16 |
| `internal/server` | `BenchmarkDragonPathfinding` | 118.4 | 128 | 1 |
| `internal/server` | `BenchmarkDragonPartsUpdate` | 98.29 | 0 | 0 |
| `internal/server` | `BenchmarkGossipPropagation` | 637.4 | 529 | 7 |
| `internal/server` | `BenchmarkMovementValidation` | 1891 | 117 | 2 |
| `internal/server` | `BenchmarkServerTick` | 44722 | 623 | 5 |
| `internal/server` | `BenchmarkServerTickManyPlayers` | 142933 | 2061 | 6 |
| `internal/server` | `BenchmarkPlayerEquipmentSnapshot` | 196.2 | 0 | 0 |
| `internal/server` | `BenchmarkItemTick` | 20101 | 62 | 1 |
| `internal/server` | `BenchmarkEntityTracking` | 2038 | 0 | 0 |
| `internal/server` | `BenchmarkEntityInsideBlocks` | 1395 | 0 | 0 |
| `internal/server` | `BenchmarkHopperTick` | 25428 | 536 | 0 |
| `internal/server` | `BenchmarkHopperScan` | 48740 | 3122 | 7 |
| `internal/server` | `BenchmarkHopperChunkScan` | 12189 | 720 | 4 |
| `internal/server` | `BenchmarkItemMergeScan` | 49392 | 72 | 1 |
| `internal/server` | `BenchmarkFireTick` | 4152 | 1353 | 3 |
| `internal/server` | `BenchmarkPlayerDamageMitigation` | 320.1 | 0 | 0 |
| `internal/server` | `BenchmarkBlockDropsFortune` | 81.39 | 24 | 1 |
| `internal/server` | `BenchmarkItemWaterFlowPush` | 202.2 | 0 | 0 |
| `internal/server` | `BenchmarkArrowSweepAgainstMobs` | 120.2 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick` | 83.47 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick256` | 3302 | 3 | 0 |
| `internal/server` | `BenchmarkChunkPacketCacheHit` | 54.84 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_item` | 50.45 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_mob` | 50.39 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/water_mob` | 105.7 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/waterlogged_mob` | 95.54 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/tall` | 108.1 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickClear` | 20.50 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickThunder` | 70.79 | 0 | 0 |
| `internal/server` | `BenchmarkMapRender` | 33579 | 0 | 0 |
| `internal/server` | `BenchmarkTryPrecipitationNoSnow` | 106.4 | 0 | 0 |
| `internal/server` | `BenchmarkTickPrecipitationClear` | 0.8314 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTick` | 16.13 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTickTransition` | 55.42 | 32 | 4 |
| `internal/server` | `BenchmarkAgentStepObserve` | 6741 | 317 | 2 |
| `internal/server` | `BenchmarkHeadlessStep1000` | 4334840 | 60939 | 1259 |
| `internal/server` | `BenchmarkHeadlessRestoreSnapshot` | 477.4 | 240 | 5 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/serial_1w` | 53552 | 0 | 0 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/parallel_gomaxprocs` | 18686 | 531 | 20 |
| `internal/world` | `BenchmarkSavePayloadsCoalesced16` | 37331 | 5694 | 62 |
| `internal/world` | `BenchmarkSavePayloadsSeparate16` | 282659 | 49313 | 656 |
| `internal/world` | `BenchmarkAsyncFlushEnqueue` | 10.93 | 0 | 0 |
| `internal/world` | `BenchmarkFlushDirtyChunkSync` | 23749 | 4041 | 44 |
| `internal/world` | `BenchmarkFlatGenerateChunk` | 10667 | 2000 | 6 |
| `internal/world` | `BenchmarkEncodeChunkDataPacket` | 27845 | 131847 | 1 |
| `internal/world` | `BenchmarkAppendChunkDataPacketReuse` | 14193 | 1 | 0 |
| `internal/world` | `BenchmarkEncodeChunkPayload` | 9689 | 106496 | 1 |
| `internal/world` | `BenchmarkEncodeCompressedChunkPayload` | 3991 | 72 | 1 |
| `internal/world` | `BenchmarkFindPath` | 16201 | 578 | 1 |
| `internal/world` | `BenchmarkFindPathUnreachable` | 50525 | 6 | 0 |
| `internal/world` | `BenchmarkSaveChunkPayload` | 17489 | 2922 | 41 |
| `internal/world` | `BenchmarkLoadChunkPayload` | 5023 | 2018 | 11 |
| `internal/world` | `BenchmarkCollides` | 26.40 | 0 | 0 |
| `internal/world` | `BenchmarkClipMove` | 33.03 | 0 | 0 |
| `internal/world` | `BenchmarkChunkEnsureLightVanilla` | 54940989 | 16740485 | 94851 |
| `internal/world` | `BenchmarkFindPath3DFlat` | 2885 | 384 | 1 |
| `internal/world` | `BenchmarkFindPath3DFlatWithCosts` | 9525 | 385 | 1 |
| `internal/world` | `BenchmarkWorldPrefetch49` | 1066415570 | 141993864 | 144107 |
| `internal/world` | `BenchmarkWorldPrefetch256/low` | 12797025611 | 1200658528 | 1082309 |
| `internal/world` | `BenchmarkWorldPrefetch256/high` | 2466426321 | 759818168 | 524651 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/overworld` | 1042946026 | 128330544 | 86757 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/nether` | 712324686 | 278692072 | 65292 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/end` | 81262615 | 56889728 | 19189 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/overworld` | 277826410 | 69026490 | 68294 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/nether` | 263716941 | 279628598 | 58841 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/end` | 28375620 | 44763817 | 10483 |
| `internal/world` | `BenchmarkVanillaGeneratorChunk` | 51692488 | 2910452 | 3992 |
| `internal/world/vanilla` | `BenchmarkAquiferFillChunk` | 8286643 | 1309 | 1 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/tree` | 608.2 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/linear` | 29198 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBlendedNoiseValue` | 450.5 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkSamplerFillChunk` | 6712451 | 902 | 1 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkWarm` | 98760865 | 10800265 | 6855 |
| `internal/world/vanilla` | `BenchmarkGenerateChunk` | 146260430 | 14249082 | 9948 |
| `internal/world/vanilla` | `BenchmarkNormalNoiseValue` | 281.7 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkImprovedNoise` | 15.37 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_Serial_1Worker` | 416629480 | 90869040 | 562412 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_RegionPool` | 300898276 | 17976614 | 22965 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/GenerateRegion_BatchPool` | 282666134 | 23401952 | 24302 |
| `internal/world/vanilla` | `BenchmarkNoiseRegistryLookup` | 16.47 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterFillChunk` | 8851250 | 12222 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterSolidColumn` | 412949 | 50 | 0 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequential` | 41935509 | 3789055 | 6115 |
| `internal/world/vanilla` | `BenchmarkGenerateBaseChunk` | 7563525 | 1057217 | 3077 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequentialNoStructures` | 38246627 | 2988933 | 3136 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkRings` | 41614805 | 6228170 | 3606 |
| `internal/world/vanilla` | `BenchmarkTemplateRuleProcessor` | 11306 | 23040 | 256 |
| `internal/world/vanilla` | `BenchmarkGravityHeightmapQuery` | 1137 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/WORLD_SURFACE_WG` | 544.7 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/OCEAN_FLOOR_WG` | 5710 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/MOTION_BLOCKING_NO_LEAVES` | 3466 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkEncodeGeneratedChunkPayload` | 13281 | 139264 | 1 |
| `internal/world/vanilla` | `BenchmarkCompressGeneratedChunkPayload` | 209509 | 8387 | 1 |

### 2.2 端到端三档内存 × 环境 × 玩家矩阵（2026-12-31）

环境与口径见 §1.3。表中 `join` 为成功进入世界数/请求数；`join p95` 来自
客户端记录的进入世界耗时 p95；Tick 指标为服务器 `/debug/metrics` 采样峰值；
RSS 为 1 秒采样峰值，CPU 峰值/均值为进程区间采样（100% = 1 逻辑核）。
本轮矩阵脚本在每个场景的临时配置中显式关闭 `connection_rate_limit`
（loopback 客户端共享同一 IP），因此所有场景均覆盖满员进入压力。

#### 1c1g（GOMAXPROCS=1, memory_limit_mib=1024）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 110ms | 0.13 ms | 0.48 ms | 1.34 ms | 31.97 ms | 0 | 230 MiB | 101.1/98.7% | 1964 | 5328.56 ms |
| low | 50 | 50/50 | 142ms | 0.23 ms | 0.81 ms | 11.92 ms | 31.76 ms | 0 | 257 MiB | 100.7/95.8% | 9098 | 7315.80 ms |
| low | 100 | 100/100 | 121ms | 0.36 ms | 1.17 ms | 12.60 ms | 13.41 ms | 0 | 269 MiB | 100.5/92.4% | 18306 | 5770.41 ms |
| low | 300 | 300/300 | 227ms | 1.29 ms | 23.01 ms | 92.50 ms | 459.01 ms | 21 | 316 MiB | 99.5/86.2% | 39518 | 11110.92 ms |
| low | 500 | 500/500 | 517ms | 2.81 ms | 36.42 ms | 146.43 ms | 597.95 ms | 39 | 526 MiB | 98.7/82.4% | 45876 | 17943.80 ms |
| mid | 10 | 10/10 | 112ms | 0.37 ms | 1.10 ms | 1.78 ms | 31.92 ms | 0 | 379 MiB | 101.4/98.4% | 4989 | 2209.16 ms |
| mid | 50 | 50/50 | 111ms | 0.43 ms | 1.52 ms | 12.28 ms | 20.27 ms | 0 | 365 MiB | 100.6/95.7% | 22034 | 2575.86 ms |
| mid | 100 | 100/100 | 120ms | 0.53 ms | 1.67 ms | 13.43 ms | 23.10 ms | 0 | 371 MiB | 100.4/92.3% | 40205 | 3063.76 ms |
| mid | 300 | 300/300 | 185ms | 1.41 ms | 10.54 ms | 66.19 ms | 199.80 ms | 16 | 451 MiB | 99.7/85.8% | 81231 | 2716.42 ms |
| mid | 500 | 500/500 | 417ms | 2.85 ms | 53.87 ms | 185.49 ms | 736.44 ms | 61 | 595 MiB | 98.7/82.3% | 77627 | 5887.10 ms |
| high | 10 | 10/10 | 117ms | 0.51 ms | 1.50 ms | 2.65 ms | 13.50 ms | 0 | 451 MiB | 100.8/41.5% | 5187 | 2317.17 ms |
| high | 50 | 50/50 | 122ms | 0.65 ms | 1.96 ms | 12.66 ms | 22.43 ms | 0 | 484 MiB | 100.4/58.4% | 27012 | 2468.28 ms |
| high | 100 | 100/100 | 119ms | 0.81 ms | 1.90 ms | 13.36 ms | 23.21 ms | 0 | 522 MiB | 100.3/64.6% | 53506 | 2505.65 ms |
| high | 300 | 300/300 | 171ms | 1.60 ms | 17.09 ms | 48.62 ms | 167.04 ms | 11 | 602 MiB | 99.2/86.0% | 142535 | 2496.80 ms |
| high | 500 | 500/500 | 523ms | 2.94 ms | 74.97 ms | 292.25 ms | 574.68 ms | 91 | 718 MiB | 98.7/81.9% | 146132 | 2509.20 ms |

#### 4c4g（GOMAXPROCS=4, memory_limit_mib=4096）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.27 ms | 1.38 ms | 11.81 ms | 29.54 ms | 0 | 307 MiB | 259.8/238.9% | 3895 | 2636.50 ms |
| low | 50 | 50/50 | 2ms | 0.39 ms | 1.37 ms | 8.52 ms | 20.59 ms | 0 | 315 MiB | 256.6/242.7% | 17433 | 3258.88 ms |
| low | 100 | 100/100 | 1ms | 0.55 ms | 1.52 ms | 5.09 ms | 25.87 ms | 0 | 340 MiB | 263.7/247.9% | 35953 | 3310.40 ms |
| low | 300 | 300/300 | 8ms | 1.69 ms | 3.50 ms | 7.62 ms | 54.15 ms | 1 | 447 MiB | 293.4/276.2% | 98535 | 3853.10 ms |
| low | 500 | 500/500 | 17ms | 3.78 ms | 18.00 ms | 39.12 ms | 88.93 ms | 10 | 601 MiB | 359.9/324.0% | 194300 | 4095.64 ms |
| mid | 10 | 10/10 | 2ms | 0.57 ms | 1.74 ms | 2.28 ms | 2.92 ms | 0 | 390 MiB | 210.4/73.3% | 5165 | 1914.66 ms |
| mid | 50 | 50/50 | 1ms | 0.72 ms | 1.83 ms | 2.66 ms | 12.06 ms | 0 | 483 MiB | 238.3/139.1% | 27800 | 2214.51 ms |
| mid | 100 | 100/100 | 1ms | 0.92 ms | 1.88 ms | 2.94 ms | 16.17 ms | 0 | 517 MiB | 245.7/169.5% | 55417 | 2370.09 ms |
| mid | 300 | 300/300 | 6ms | 2.04 ms | 3.54 ms | 4.74 ms | 27.86 ms | 0 | 638 MiB | 293.2/266.4% | 162831 | 2267.11 ms |
| mid | 500 | 500/500 | 15ms | 3.98 ms | 9.06 ms | 26.14 ms | 65.68 ms | 1 | 768 MiB | 361.3/326.5% | 282027 | 2591.83 ms |
| high | 10 | 10/10 | 8ms | 0.58 ms | 1.83 ms | 2.41 ms | 3.25 ms | 0 | 470 MiB | 178.5/47.5% | 5392 | 1966.12 ms |
| high | 50 | 50/50 | 1ms | 0.73 ms | 2.13 ms | 2.75 ms | 3.24 ms | 0 | 543 MiB | 201.5/74.0% | 27938 | 2320.04 ms |
| high | 100 | 100/100 | 1ms | 0.89 ms | 2.20 ms | 3.70 ms | 11.26 ms | 0 | 547 MiB | 207.4/83.7% | 56325 | 2215.89 ms |
| high | 300 | 300/300 | 4ms | 2.21 ms | 3.67 ms | 4.56 ms | 30.68 ms | 0 | 737 MiB | 269.9/166.1% | 171400 | 2212.06 ms |
| high | 500 | 500/500 | 11ms | 4.36 ms | 11.39 ms | 25.91 ms | 31.09 ms | 0 | 912 MiB | 367.5/247.0% | 311024 | 2358.22 ms |

#### full（GOMAXPROCS=20, memory_limit_mib=0）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.36 ms | 1.30 ms | 1.78 ms | 3.25 ms | 0 | 354 MiB | 384.8/342.4% | 4541 | 2214.86 ms |
| low | 50 | 50/50 | 1ms | 0.46 ms | 1.42 ms | 2.62 ms | 3.58 ms | 0 | 387 MiB | 386.0/359.8% | 20176 | 2768.26 ms |
| low | 100 | 100/100 | 1ms | 0.66 ms | 1.69 ms | 2.63 ms | 3.61 ms | 0 | 401 MiB | 399.4/367.9% | 39879 | 3352.96 ms |
| low | 300 | 300/300 | 2ms | 2.03 ms | 3.48 ms | 4.28 ms | 5.26 ms | 0 | 406 MiB | 466.4/440.5% | 112113 | 3095.56 ms |
| low | 500 | 500/500 | 7ms | 4.60 ms | 7.85 ms | 10.91 ms | 17.69 ms | 0 | 409 MiB | 626.3/571.1% | 213937 | 3563.65 ms |
| mid | 10 | 10/10 | 1ms | 0.61 ms | 1.92 ms | 3.24 ms | 5.26 ms | 0 | 458 MiB | 291.9/84.1% | 5287 | 1872.35 ms |
| mid | 50 | 50/50 | 1ms | 0.73 ms | 2.20 ms | 2.93 ms | 4.31 ms | 0 | 605 MiB | 365.0/121.6% | 27896 | 2115.98 ms |
| mid | 100 | 100/100 | 1ms | 0.93 ms | 2.45 ms | 3.62 ms | 5.44 ms | 0 | 644 MiB | 407.6/155.5% | 56325 | 2159.18 ms |
| mid | 300 | 300/300 | 3ms | 2.32 ms | 4.13 ms | 5.45 ms | 7.12 ms | 0 | 790 MiB | 500.9/276.1% | 170588 | 2163.79 ms |
| mid | 500 | 500/500 | 7ms | 5.37 ms | 9.37 ms | 11.76 ms | 17.46 ms | 0 | 955 MiB | 705.7/532.3% | 302288 | 2356.49 ms |
| high | 10 | 10/10 | 2ms | 0.65 ms | 1.87 ms | 2.94 ms | 4.09 ms | 0 | 540 MiB | 295.1/49.9% | 5225 | 2064.60 ms |
| high | 50 | 50/50 | 1ms | 0.74 ms | 2.16 ms | 3.32 ms | 3.98 ms | 0 | 682 MiB | 484.8/83.1% | 28103 | 2165.82 ms |
| high | 100 | 100/100 | 2ms | 0.92 ms | 2.80 ms | 3.92 ms | 5.76 ms | 0 | 653 MiB | 472.7/92.5% | 56862 | 2207.44 ms |
| high | 300 | 300/300 | 3ms | 2.26 ms | 4.33 ms | 5.44 ms | 6.00 ms | 0 | 842 MiB | 636.1/216.4% | 175360 | 2256.54 ms |
| high | 500 | 500/500 | 15ms | 5.41 ms | 10.47 ms | 15.10 ms | 17.89 ms | 0 | 1070 MiB | 724.3/337.2% | 318096 | 2354.74 ms |

#### 结果说明与限制

- **1c1g（单核）**：全部 15 个场景完整进入（最高 500/500），CPU 峰值约
  98.7%–101.4%。10/50/100 人三档均 0 次 >50 ms（P99：10 人
  1.34/1.78/2.65 ms，50 人 11.92/12.28/12.66 ms，100 人
  12.60/13.43/13.36 ms；最大帧 13.41–31.97 ms）。300 人三档均明显过载：
  P99 92.50/66.19/48.62 ms，21/16/11 次 >50 ms，最大帧
  459.01/199.80/167.04 ms。500 人 P99 146.43/185.49/292.25 ms，
  39/61/91 次 >50 ms，最大帧 597.95/736.44/574.68 ms。峰值 RSS
  230–718 MiB；500 人虽未超过 1 GiB 采样上限，延迟与超时已不适合作为
  可用容量。
- **4c4g（4 核）**：全部场景完整进入；`join p95` 1–17 ms。10–100 人三档
  均 0 次 >50 ms（P99 2.28–11.81 ms，最大帧 2.92–29.54 ms）。300 人仅
  `low` 出现 1 次 >50 ms（P99 7.62 ms、最大帧 54.15 ms），`mid`/`high`
  P99 4.74/4.56 ms、0 次 >50 ms。500 人 `low`/`mid`/`high` P99
  39.12/26.14/25.91 ms，超时 10/1/0 次，最大帧
  88.93/65.68/31.09 ms。峰值 RSS 307–912 MiB，CPU 峰值
  178.5%–367.5%（平均 47.5%–326.5%）。
- **full（20 核）**：全部场景完整进入且 0 次 >50 ms Tick。10–100 人 P99
  1.78–3.92 ms（最大帧 3.25–5.76 ms），300 人 `low`/`mid`/`high` P99
  4.28/5.45/5.44 ms（最大帧 5.26/7.12/6.00 ms），500 人 P99
  10.91/11.76/15.10 ms（最大帧 17.69/17.46/17.89 ms）。峰值 RSS
  354–1070 MiB，CPU 峰值 291.9%–724.3%（20 核的 15%–36%），平均
  49.9%–571.1%。`high` 在 10–500 人平均 CPU 均低于同人数 `mid`
  （500 人 337.2% vs 532.3%），但峰值 CPU 均高于 `mid`（500 人
  724.3% vs 705.7%）；本轮未单独 profile 归因，不能据此断言具体机制。
  与 §2.3 官方旧数据量级方向一致，但官方数据较旧且采样窗口不对称，
  不能与本次结果做严格同口径 A/B。
- `1c1g` / `4c4g` 是 `GOMAXPROCS` + `memory_limit_mib` 的进程内模拟，不是
  真实虚拟机或 cgroup 内存硬限制；RSS 为 1 秒采样，可能低估瞬时峰值。所有
  场景均为全新世界、60–90 秒 loopback 短测，不代表真实客户端渲染、真实网络/
  磁盘或长时间 soak。表中 Tick P50/P95/P99 是负载期间采样的滚动 1024 帧
  分位数峰值（保守取最大），不宜与其他口径数字直接严格 A/B；原始采样见
  `logs/perf-matrix/<env>_<mode>_<players>/`。

### 2.3 官方服务器对照（2026-12-12）

> 本节保留 2026-12-12 与官方 1.21.11 服务端的同机对照数据。**2026-12-31
> 未重新下载/启动官方服务端，以下为旧数据引用，不是本轮复测**；[README.md](README.md)
> 只摘录结论。2026-12-31 的 gmcs 最新数据见 §2.1/§2.2。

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


### 2.4 世界生成器与官方 1.21.11 区块生成对照（2026-12-15）

> 本节是 2026-12-15 在合并至 `639541f` 后的代码上的实测记录；**2026-12-31
> 未在同一口径下重新启动官方 1.21.11 复跑，以下为旧数据引用**。2026-12-31
> 当前代码的全量微基准见 §2.1；优化明细见
> [PERFORMANCE_HISTORY.md §3.83](PERFORMANCE_HISTORY.md#383-世界生成器深度优化2026-12-15)。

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

#### 微基准与全维度 7×7 预取（同机前后对照，当时记录）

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


## 3. 算法说明

> 本节描述当前代码的关键性能算法与约束；具体优化过程与历史前后数据见
> [PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md)。

### 3.1 内存档位与并发缩放

- `low` / `mid` / `high` 三档只调整 Go 软内存上限、预生成 worker 数、区块
  内部 3×3/5×5 并行会话数、预取队列、区块帧缓存与群系采样缓存容量；
  不改变方块、协议或游戏规则。完整档位参数与优先级（`GOMEMLIMIT` >
  `memory_limit_mib` > 模式默认上限）见
  [CONFIG_AND_TOOLS.md §1.1.1](CONFIG_AND_TOOLS.md#111-内存模式memory_mode--memory_limit_mib)。
- worker 数受逻辑 CPU 数约束：`GOMAXPROCS≤2` 时预生成 worker 与区块内部
  生成为 1，`≤4` 为 2；更多核心才放大并行度，避免低核数与 Tick/GC 抢核。
- 登录/冷启动批量：`World.Prefetch`/`PrefetchPriority` 一次登记整批位置
  （一次加锁），`registerLoadedChunkBlocks` 每 tick 最多处理 16 个新加载
  区块，其余放回队列，避免一次加载数百区块让 Tick 线程连续扫描 section。
- `generateChunk` 的并发只影响执行调度，同一确定性算法输出；三档生成世界
  逐方块一致（测试覆盖）。

### 3.2 Tick 路径

- **随机刻 section 抽样**：草方块/作物/藤蔓/洞穴藤蔓/甘蔗/菌岩等按原版
  “每个 section 3 个随机位置”抽样；section 注册表保存区块指针，每 section
  只取一次读锁，每 10 tick 重建合并包围盒粗筛，替代“每 section × 每玩家”
  的距离比较。
- **稀有方块扫描缓存**：铁傀儡搭建（3×3 区块）与鸣骇者心脏（5×5 区块）
  按区块 revision 缓存扫描结果（`internal/server/rare_scan.go`）。
- **Tick 线程不生成区块**：巡逻队、袭击波次、唤魔者尖牙、闪电落点只在
  已加载区块取点（`GroundYLoaded`/`BlockAtNoLoad`）；巡逻生成遵守
  `max_mobs=0` 门槛。
- **共享压缩**：同一帧对所有观察者字节相同的 Block Update / Light Update
  只做一次 zlib，再共享给各会话入队。
- **随机数**：`nextRandom` 使用单次 `atomic.Add`，保持与原 CAS 重试相同的
  counter 序列。
- **生物 AI 查询**：tick 内按需构建 `mobQueryIndex`（kind/猎物/敌对等分桶，
  跨 tick 复用），目标选择与繁殖配对使用平方距离和同 kind 桶；环境方块
  （冻结/甜浆果/炼药锅/唱片机/海龟蛋）一次扫描合并，不再重复扫描碰撞盒。
- **流体与寻路**：流体状态预计算表 + `fluidHeightForBox` 按列批量读取；
  3D A* 复用 `sync.Pool` 临时表、`FindPath3DCheckerInto` 避免闭包、
  `PathBuf` 复用路径切片。
- **实体与广播**：实体跟踪使用存活直接索引、平方距离与会员判定位图；
  玩家位置/附近生物动画走可聚合写路径（见 §3.5）。

### 3.3 世界生成算法

- **群系 6D 参数查询**：64 字节单缓存行节点的 6 叉 7D 最小周长 R-树替换
  二叉 k-d 树；缓存 `lastLeaf`、L1 直接映射缓存、2D 气候列缓存（主世界
  5 维、下界 6 维免随 Y 重算）、`FuzzyBiomeAt` 8 角点抖动缓存与位掩码取模；
  查询结果由 `TestBiomeTreeQueryWithHintMatchesBruteForce` 与旧实现对比。
- **要塞同心环惰性化**：`strongholds.json` 的 128 个环原点按需 `sync.Once`
  解析，`ringOriginsNear` 用 ±112 方块上界剪枝，`LocateStructure` 按距离
  下界跳过远处原点；环缓存按 `seed` 隔离。
- **密度函数 DAG**：`Router` 构造时按名称复用 `*Node`（共享 `interpolated`
  / `flat_cache` / `cache_2d`），`flat_cache`/`cache_2d`/`cache_once` 使用
  无指针定长槽位数组 + `cacheGen++` O(1) 重置；预绑定 `BlendedRef`、
  内联 spline 二分查找、`0*x` 短路跳过主世界 `y≥256`/`y=-64` 的无效地形层。
- **噪声与密度填充**：`ImprovedNoise` 512 字节加倍 `uint8` 置换表 +
  `fastFloor`；`PerlinNoise`/`BlendedNoise` 预展活跃八度；条件网格延迟求值；
  `fastDensityPlan` + `fillBaseChunkCells` 按 4×8×4 单元格跳过全空气/全实心
  单元格并按 `y→z→x` 增量三线性插值。
- **方块驻留存储**：锁自由读取的全局方块状态驻留表（`block_intern.go`），
  `GeneratedChunk`/`baseChunk` 保存 `[]uint16`（192 KiB/区块，较 2.36 MiB
  降 12× 且无 GC 指针）；快照展开退化为整块 `copy`。
- **地表/含水层/地物**：缓存静态噪声与粘土带、预驻留 surface rule ID、
  预计算区块四角初步地表高度；复用 `Aquifer` 切片与 `prelimCache`；
  `featureResult` 使用 16 字节无指针 `compactFeatureWrite`；地物写入日志
  使用有序切片（last-write-wins），region/prefetch evaluator 会话池复用；
  嵌套 selector/patch/vegetation 共享 `featureWorld`；结构自由空间 scratch
  复用缓冲。
- **高度图复用**：`chunkHeightmap` 直接读取 `GeneratedChunk` 已维护的
  `WORLD_SURFACE_WG` 高度数组，OCEAN_FLOOR/MOTION_BLOCKING 从最高非空气格
  继续应用谓词；`TestChunkHeightmapMatchesFullScan` 逐列验证。

#### 第二波世界生成专项优化（基于 `3242009d`，`BenchmarkGenerateChunkWarm -benchtime=500ms -benchmem`，3 次中位数）

测试环境：Windows amd64，Intel Core i5-10210U（同机前后对照，逐方块语义与浮点顺序完全不变）：

| 阶段 | 中位数耗时 | B/op | allocs/op | 结论 |
| --- | ---: | ---: | ---: | --- |
| 基线（`3242009d`） | 99.67 ms/op | 2,384,232 | 7,250 | 3 次样本：99.67 / 106.73 / 95.65 ms |
| 波次 2A：CPU 优化（`1d1c8449`，紧凑线性地表字节码 + 矿脉单元凸包剔除） | **56.51 ms/op**（**-43.3%**） | 2,608,304 | 7,266 | 3 次样本：56.51 / 52.94 / 61.91 ms；`BuildSurface` 线性字节码单独降至 87.70 ms（-12.0%），叠加 `fillBaseChunkCells` 的 `vein_toggle` 8 角点凸包剔除与 `oreVeinAt` 无闭包 RNG 后再降 35.6%；`Aquifer.ComputeSubstance` 步长改写未见收益已回退 |
| 波次 2B：内存优化（`captureCompact` 缓冲池 + 树木链去分配） | **42.60 ms/op**（较基线 **-57.3%**，较 2A **-24.6%**） | **1,351,480**（较 2A **-48.2%**） | **3,238**（较 2A **-55.4%**） | 3 次样本：66.45 / 42.60 / 37.89 ms，1,445,146 / 1,310,754 / 1,351,480 B/op，3,249 / 3,233 / 3,238 allocs/op；`captureCompact` 缓冲池单独将 B/op 降至 1,844,934（-29.3%），叠加 `setLeafDistance` 状态缓存、`finishTreePlacement`/`updateTreeVineEdges` 缓冲池与 `javaBlockPosHashSetOrder` 扁平侵入式链表池后 allocs/op 骤降 55.4%，严格保持 `HashSet` 迭代顺序与随机流不变 |


### 3.4 存储算法（v13）

#### 存储体积抽样（v13）

v13 把 section 从旧的 4096 × u16 改为调色板 + 连续位流。真实主世界区块抽样
（区块坐标、种子 1234）：

| 区块 | v12 未压缩 | v12 zlib | **v13 未压缩** | **v13 zlib** | zlib 变化 |
| --- | ---: | ---: | ---: | ---: | ---: |
| (0,0) | 65,655 B | 3,031 B | 15,612 B | 2,322 B | -23.4% |
| (62,62) | 188,535 B | 25,229 B | 51,913 B | 21,101 B | -16.4% |
| (63,63) | 180,343 B | 22,510 B | 46,712 B | 18,635 B | -17.2% |
| (100,-100) | 65,655 B | 3,234 B | 15,619 B | 2,532 B | -21.7% |
| **合计** | **500,188 B** | **54,004 B** | **129,856 B** | **44,590 B** | **-17.4%** |

未压缩负载合计减少 **74.0%**。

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


### 3.5 网络与实体路径

- **会话写批处理**：Play 阶段登录突发合并为一次入队；writer 批次上限 1024，
  写缓冲 32 KiB，批次切片跨循环复用；可聚合广播在 1 ms 窗口内收集后一次
  `Write`/`Flush`；写截止时间最多每秒刷新一次，慢客户端仍由实际写超时断开。
  交互帧（聊天、容器、区块等）标记 `coalesce=false` 不走等待窗口，帧顺序与
  压缩语义不变。
- **加密写缓冲复用**：`StreamWriter.Write` 复用 writer 自带 scratch 缓冲做
  CFB8 加密，消除每帧临时切片（`TestStreamReaderWriterRoundTrip` 覆盖语义）。
- **协议压缩/解压**：`WritePacketWithCompression` 在栈上编码 VarInt 前缀、
  复用压缩缓冲池，共享帧缓存命中时不重复压缩；入站 zlib reader/writer 池化。
- **区块缓存与流送**：跨玩家共享区块数据包帧缓存（容量随档位）；会话区块
  发送队列与后台流送 worker 分离；区块填满/跨区块追平/空洞/队列指标见
  `MetricsSnapshot`。
- **异步保存**：`World.QueueFlushAsync` 只递增请求序号并唤醒单个后台 worker，
  20 ms coalesce 窗口内合并 dirty 区块，同一区域只做一次 region 读改写；
  `WaitAsyncSave`/`SaveStats` 用于测试与观测，`Close` 先停止异步 worker 再
  最终同步 Flush；`/save-all` 保持同步可返回错误。

### 3.6 基准覆盖说明

- `internal/protocol`：实体位置/Add Entity 编码、压缩写与读写、CFB8 加密写。
- `internal/world`：平坦/真实区块生成、区块数据包编码、区块负载编码/压缩/
  存盘/加载、区域保存异步合并、A* 与 3D 寻路、碰撞检测、碰撞盒扫掠、光照。
- `internal/world/vanilla`：群系 R-树查询、噪声（Improved/Normal/Blended/
  Registry 查找）、密度路由填充、含水层、生成器分阶段（base/sequential/
  warm/rings/no-structures）、高度图查询、结构模板规则、生成区块负载编码压缩。
- `internal/server`：服务器 Tick（32 蜘蛛/100 玩家+32 静止盔甲架）、实体跟踪、
  掉落物、流体盒、漏斗、作物、火焰、天气、闪电、地图渲染、装备快照、伤害
  减免/掉落、AI 家族矩阵（28 类）、3D 寻路分模式、龙/移动校验等。
- 端到端：`scripts/perf-matrix.sh` 覆盖低/中/高三档 × 三环境 × 三玩家数；
  视距流送矩阵见 `scripts/stream-matrix.sh`；旧版长时/重连/阶段记录见
  [PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md) 附录 B。
- 这些基准均为服务端逻辑/loopback 观测，不覆盖客户端渲染、真实公网 RTT/
  丢包、磁盘故障与长时 soak。

## 4. 尚未覆盖与已知限制

- **真实客户端**：所有端到端数据均来自 `cmd/gmcsload` loopback，没有真实
  客户端渲染、FPS、区块视觉卡顿或真实网络 RTT/丢包观测。
- **真实公网/长时间运行**：没有数小时 soak、真实 1 GiB/4 GiB 虚拟机、真实
  磁盘故障或高延迟网络下的验收；§2.2 的 45 个场景是进程内模拟
  （`GOMAXPROCS` + Go 软上限）与 60–90 秒 loopback 短测。矩阵脚本为覆盖
  满员进入压力显式关闭了 `connection_rate_limit`，生产默认配置仍开启单 IP
  握手/登录限流（burst 120/60 与 30/15）与每 IP 预认证上限 16；因此 §2.2
  不代表开启限流时的公网并发接入能力。
- **官方对照的采样不对称**：§2.3 官方数据为 2026-12-12 旧记录（本轮未复跑），
  官方 300 人在约 8.5 秒后 `/tick query` 超时，其 P99 是最后可用样本，不能与
  gmcs 当前 60–90 秒窗口指标完全同窗口比较。
- **世界生成差异**：见 [TODO.md](TODO.md) §2.0 与 §2.4；性能数据不
  代表最终方块/群系/结构已逐项与原版一致。
- **区域文件并发写/长时间保存**：`BenchmarkSaveChunkPayload` 已覆盖单区块
  编解码，区域文件并发写与断电恢复仍可继续压测。
- **调度分析**：尚未做 `go tool trace` 的 goroutine 阻塞/抢占长时分析。
- **高密度掉落物/实体**：已有实体跟踪基准，但极端密度下的广播与内存增长
  仍需专项 soak。

## JFR 等价物评估与决策（pprof / runtime/trace / metrics）

原版 Java Edition 的 `/jfr start|stop` 依赖 JVM 内置的 Java Flight Recorder（`.jfr` 二进制事件流）采集 GC、线程调度、tick 耗时、区块生成与网络包统计。由于 gmcs 为纯 Go 实现，不存在 JVM 运行时，强行复刻 `.jfr` 二进制格式收益极低且无法对接 Go 生态分析工具。

**正式决策：以 Go 原生 `net/http/pprof`、`runtime/trace` 与 `/debug/metrics` 作为 JFR 的官方等价替代方案，不实现 `.jfr` 写入器。**

| 原版 JFR 维度 | gmcs 等价能力 | 入口 / 用法 |
| --- | --- | --- |
| CPU 采样与热点方法 | Go CPU Profile | `GET /debug/pprof/profile?seconds=30`（回环地址限制，见 `cmd/gmcs/main.go`） |
| 内存分配与 GC 压力 | Heap / Allocs Profile | `GET /debug/pprof/heap`、`GET /debug/pprof/allocs` |
| 线程调度与锁争用 | Execution Trace / Mutex / Block | `GET /debug/pprof/trace?seconds=5`、`GET /debug/pprof/goroutine` |
| Tick 耗时、区块与实体统计 | `server.MetricsSnapshot` JSON | `GET /debug/metrics`、`scripts/observe.sh`、游戏内 `/tick query` |

上述端点通过 `pprof_address`（默认关闭，强制仅允许回环地址）按需开启，在零常驻开销的前提下覆盖了原版 JFR 的全部核心诊断场景。
