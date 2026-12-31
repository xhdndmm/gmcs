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
| `internal/protocol` | `BenchmarkEncodeEntityPositionSync` | 7.479 | 0 | 0 |
| `internal/protocol` | `BenchmarkEncodeAddEntity` | 54.53 | 80 | 1 |
| `internal/protocol` | `BenchmarkWritePacketWithCompression` | 20966 | 14 | 0 |
| `internal/protocol` | `BenchmarkReadPacketWithCompression` | 936.7 | 1311 | 3 |
| `internal/protocol` | `BenchmarkReadPacketWithCompressionUncompressed` | 36.87 | 64 | 1 |
| `internal/protocol` | `BenchmarkCompressPacketFrame` | 41527 | 21528 | 2 |
| `internal/protocol` | `BenchmarkCompressPacketFramePooled` | 36988 | 25 | 0 |
| `internal/protocol` | `BenchmarkStreamWriterWrite` | 17802 | 0 | 0 |
| `internal/server` | `BenchmarkMobAITick` | 195475 | 1879 | 22 |
| `internal/server` | `BenchmarkBrainMobAITick` | 165689 | 2095 | 16 |
| `internal/server` | `BenchmarkMobPath3DModes/Water` | 323242 | 43 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Flying` | 604821 | 79 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Allay` | 155670 | 21 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/allay` | 113644 | 450 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/axolotl` | 215983 | 575 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/aquatic_squid` | 142121 | 488 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/blaze` | 42514 | 549 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/breeze` | 41567 | 526 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/creaking` | 41231 | 535 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/endermite` | 41026 | 503 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/evoker` | 41709 | 516 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/fish_cod` | 207378 | 524 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/frog` | 42512 | 550 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ghast` | 28357 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/giant` | 39811 | 548 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/guardian` | 171167 | 507 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/illusioner` | 41747 | 533 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/nautilus` | 124597 | 497 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/parched` | 39582 | 526 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/phantom` | 260457 | 610 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pillager` | 42021 | 522 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pufferfish` | 162880 | 503 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ravager` | 78528 | 595 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/shulker` | 27636 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/silverfish` | 98181 | 591 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/slime` | 30669 | 488 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/tadpole` | 177679 | 512 | 5 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/vex` | 28582 | 448 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/warden` | 35974 | 501 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/witch` | 42670 | 516 | 4 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/wither` | 39732 | 536 | 4 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Serial_1Worker` | 177829078 | 964498 | 459 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Parallel_Default` | 26095172 | 292387 | 290 |
| `internal/server` | `BenchmarkPassiveMobAITick` | 181457 | 1997 | 16 |
| `internal/server` | `BenchmarkDragonPathfinding` | 119.6 | 128 | 1 |
| `internal/server` | `BenchmarkDragonPartsUpdate` | 99.07 | 0 | 0 |
| `internal/server` | `BenchmarkGossipPropagation` | 631.1 | 529 | 7 |
| `internal/server` | `BenchmarkMovementValidation` | 1928 | 117 | 2 |
| `internal/server` | `BenchmarkServerTick` | 46231 | 594 | 5 |
| `internal/server` | `BenchmarkServerTickManyPlayers` | 148483 | 2125 | 6 |
| `internal/server` | `BenchmarkPlayerEquipmentSnapshot` | 197.3 | 0 | 0 |
| `internal/server` | `BenchmarkItemTick` | 20139 | 62 | 1 |
| `internal/server` | `BenchmarkEntityTracking` | 2020 | 0 | 0 |
| `internal/server` | `BenchmarkEntityInsideBlocks` | 1384 | 0 | 0 |
| `internal/server` | `BenchmarkHopperTick` | 25386 | 536 | 0 |
| `internal/server` | `BenchmarkHopperScan` | 49855 | 3122 | 7 |
| `internal/server` | `BenchmarkHopperChunkScan` | 12368 | 720 | 4 |
| `internal/server` | `BenchmarkItemMergeScan` | 50037 | 72 | 1 |
| `internal/server` | `BenchmarkFireTick` | 4173 | 1352 | 3 |
| `internal/server` | `BenchmarkPlayerDamageMitigation` | 319.0 | 0 | 0 |
| `internal/server` | `BenchmarkBlockDropsFortune` | 82.70 | 24 | 1 |
| `internal/server` | `BenchmarkItemWaterFlowPush` | 202.9 | 0 | 0 |
| `internal/server` | `BenchmarkArrowSweepAgainstMobs` | 121.2 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick` | 84.36 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick256` | 3388 | 3 | 0 |
| `internal/server` | `BenchmarkChunkPacketCacheHit` | 55.05 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_item` | 50.84 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_mob` | 50.64 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/water_mob` | 106.8 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/waterlogged_mob` | 96.80 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/tall` | 109.4 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickClear` | 20.59 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickThunder` | 71.22 | 0 | 0 |
| `internal/server` | `BenchmarkMapRender` | 33982 | 0 | 0 |
| `internal/server` | `BenchmarkTryPrecipitationNoSnow` | 106.8 | 0 | 0 |
| `internal/server` | `BenchmarkTickPrecipitationClear` | 0.8362 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTick` | 16.37 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTickTransition` | 56.02 | 32 | 4 |
| `internal/server` | `BenchmarkAgentStepObserve` | 6786 | 317 | 2 |
| `internal/server` | `BenchmarkHeadlessStep1000` | 4375797 | 60939 | 1259 |
| `internal/server` | `BenchmarkHeadlessRestoreSnapshot` | 483.9 | 240 | 5 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/serial_1w` | 53877 | 0 | 0 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/parallel_gomaxprocs` | 19253 | 531 | 20 |
| `internal/world` | `BenchmarkSavePayloadsCoalesced16` | 37446 | 5706 | 62 |
| `internal/world` | `BenchmarkSavePayloadsSeparate16` | 293789 | 49391 | 656 |
| `internal/world` | `BenchmarkAsyncFlushEnqueue` | 11.00 | 0 | 0 |
| `internal/world` | `BenchmarkFlushDirtyChunkSync` | 24389 | 4008 | 44 |
| `internal/world` | `BenchmarkFlatGenerateChunk` | 10757 | 2000 | 6 |
| `internal/world` | `BenchmarkEncodeChunkDataPacket` | 27825 | 131845 | 1 |
| `internal/world` | `BenchmarkAppendChunkDataPacketReuse` | 14277 | 1 | 0 |
| `internal/world` | `BenchmarkEncodeChunkPayload` | 9292 | 106496 | 1 |
| `internal/world` | `BenchmarkEncodeCompressedChunkPayload` | 4010 | 68 | 1 |
| `internal/world` | `BenchmarkFindPath` | 16340 | 578 | 1 |
| `internal/world` | `BenchmarkFindPathUnreachable` | 51159 | 6 | 0 |
| `internal/world` | `BenchmarkSaveChunkPayload` | 18076 | 2923 | 41 |
| `internal/world` | `BenchmarkLoadChunkPayload` | 5041 | 2014 | 11 |
| `internal/world` | `BenchmarkCollides` | 26.48 | 0 | 0 |
| `internal/world` | `BenchmarkClipMove` | 33.09 | 0 | 0 |
| `internal/world` | `BenchmarkChunkEnsureLightVanilla` | 56274925 | 16730258 | 94845 |
| `internal/world` | `BenchmarkFindPath3DFlat` | 2915 | 384 | 1 |
| `internal/world` | `BenchmarkFindPath3DFlatWithCosts` | 9591 | 385 | 1 |
| `internal/world` | `BenchmarkWorldPrefetch49` | 1079438912 | 142128168 | 136116 |
| `internal/world` | `BenchmarkWorldPrefetch256/low` | 12916895212 | 1211419512 | 1084108 |
| `internal/world` | `BenchmarkWorldPrefetch256/high` | 2520828134 | 779547504 | 535442 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/overworld` | 1051583224 | 127410424 | 86551 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/nether` | 720659556 | 283003460 | 67885 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/end` | 80882930 | 56856463 | 19209 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/overworld` | 279707550 | 68894814 | 68271 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/nether` | 264586529 | 277775076 | 58676 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/end` | 28581668 | 44827549 | 10504 |
| `internal/world` | `BenchmarkVanillaGeneratorChunk` | 53910332 | 2975743 | 4123 |
| `internal/world/vanilla` | `BenchmarkAquiferFillChunk` | 8288484 | 1309 | 1 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/tree` | 613.0 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/linear` | 29299 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBlendedNoiseValue` | 454.1 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkSamplerFillChunk` | 6748753 | 906 | 1 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkWarm` | 99830853 | 10868306 | 6845 |
| `internal/world/vanilla` | `BenchmarkGenerateChunk` | 147500060 | 14232361 | 9945 |
| `internal/world/vanilla` | `BenchmarkNormalNoiseValue` | 282.6 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkImprovedNoise` | 15.38 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_Serial_1Worker` | 420478383 | 91396520 | 562444 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_RegionPool` | 304624954 | 17727794 | 22933 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/GenerateRegion_BatchPool` | 286068724 | 23139686 | 24311 |
| `internal/world/vanilla` | `BenchmarkNoiseRegistryLookup` | 16.51 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterFillChunk` | 8971409 | 12314 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterSolidColumn` | 411642 | 50 | 0 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequential` | 41825589 | 3896059 | 5487 |
| `internal/world/vanilla` | `BenchmarkGenerateBaseChunk` | 7556381 | 1058335 | 3077 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequentialNoStructures` | 38421667 | 3085146 | 3143 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkRings` | 43306896 | 6461709 | 3730 |
| `internal/world/vanilla` | `BenchmarkTemplateRuleProcessor` | 11474 | 23040 | 256 |
| `internal/world/vanilla` | `BenchmarkGravityHeightmapQuery` | 1141 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/WORLD_SURFACE_WG` | 546.6 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/OCEAN_FLOOR_WG` | 5724 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/MOTION_BLOCKING_NO_LEAVES` | 3471 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkEncodeGeneratedChunkPayload` | 13314 | 139264 | 1 |
| `internal/world/vanilla` | `BenchmarkCompressGeneratedChunkPayload` | 211081 | 8389 | 1 |

### 2.2 端到端三档内存 × 环境 × 玩家矩阵（2026-12-31）

环境与口径见 §1.3。表中 `join` 为成功进入世界数/请求数；`join p95` 来自
客户端记录的进入世界耗时 p95；Tick 指标为服务器 `/debug/metrics` 采样峰值；
RSS 为 1 秒采样峰值，CPU 峰值/均值为进程区间采样（100% = 1 逻辑核）。

#### 1c1g（GOMAXPROCS=1, memory_limit_mib=1024）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 120ms | 0.14 ms | 0.47 ms | 1.64 ms | 31.58 ms | 0 | 225 MiB | 101.1/98.7% | 1929 | 3989.11 ms |
| low | 50 | 45/50 | 137ms | 0.23 ms | 0.78 ms | 11.89 ms | 20.26 ms | 0 | 236 MiB | 100.7/96.3% | 8470 | 6152.54 ms |
| low | 100 | 60/100 | 119ms | 0.26 ms | 1.08 ms | 12.03 ms | 32.17 ms | 0 | 236 MiB | 100.7/95.1% | 10757 | 6476.91 ms |
| low | 300 | 122/300 | 121ms | 0.44 ms | 11.84 ms | 13.38 ms | 32.24 ms | 0 | 277 MiB | 100.7/90.8% | 20037 | 7439.98 ms |
| low | 500 | 107/500 | 138ms | 0.44 ms | 12.48 ms | 13.49 ms | 32.20 ms | 0 | 290 MiB | 100.3/89.6% | 24931 | 5804.59 ms |
| mid | 10 | 10/10 | 118ms | 0.37 ms | 1.13 ms | 2.00 ms | 12.30 ms | 0 | 393 MiB | 101.0/98.7% | 5104 | 2127.86 ms |
| mid | 50 | 45/50 | 119ms | 0.39 ms | 1.51 ms | 12.22 ms | 13.09 ms | 0 | 357 MiB | 100.7/96.1% | 19186 | 2666.29 ms |
| mid | 100 | 60/100 | 122ms | 0.44 ms | 1.43 ms | 12.30 ms | 20.92 ms | 0 | 365 MiB | 100.7/95.1% | 25888 | 2692.76 ms |
| mid | 300 | 122/300 | 119ms | 0.63 ms | 1.83 ms | 14.57 ms | 32.11 ms | 0 | 388 MiB | 100.2/90.6% | 48382 | 2635.64 ms |
| mid | 500 | 107/500 | 137ms | 0.61 ms | 12.61 ms | 21.39 ms | 67.56 ms | 1 | 399 MiB | 100.1/89.9% | 46948 | 2830.62 ms |
| high | 10 | 10/10 | 125ms | 0.51 ms | 1.67 ms | 2.54 ms | 3.16 ms | 0 | 453 MiB | 100.4/47.8% | 5261 | 2320.81 ms |
| high | 50 | 45/50 | 122ms | 0.65 ms | 1.72 ms | 12.11 ms | 31.54 ms | 0 | 466 MiB | 100.3/56.8% | 24158 | 2597.98 ms |
| high | 100 | 60/100 | 119ms | 0.69 ms | 1.97 ms | 12.36 ms | 21.26 ms | 0 | 496 MiB | 100.8/59.9% | 32312 | 2562.32 ms |
| high | 300 | 122/300 | 119ms | 0.91 ms | 2.62 ms | 14.35 ms | 24.82 ms | 0 | 550 MiB | 100.2/71.2% | 65404 | 2515.16 ms |
| high | 500 | 107/500 | 136ms | 0.89 ms | 2.42 ms | 13.83 ms | 22.71 ms | 0 | 561 MiB | 100.0/53.9% | 62591 | 2556.82 ms |

#### 4c4g（GOMAXPROCS=4, memory_limit_mib=4096）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.27 ms | 1.35 ms | 10.54 ms | 21.26 ms | 0 | 303 MiB | 252.4/238.5% | 3935 | 2674.83 ms |
| low | 50 | 45/50 | 1ms | 0.37 ms | 1.22 ms | 3.34 ms | 20.94 ms | 0 | 315 MiB | 258.1/243.7% | 16108 | 3517.19 ms |
| low | 100 | 60/100 | 1ms | 0.42 ms | 1.32 ms | 4.32 ms | 31.94 ms | 0 | 326 MiB | 257.5/245.5% | 21946 | 2712.12 ms |
| low | 300 | 121/300 | 8ms | 0.72 ms | 1.76 ms | 5.41 ms | 22.31 ms | 0 | 344 MiB | 267.5/249.7% | 42874 | 3324.44 ms |
| low | 500 | 107/500 | 9ms | 0.75 ms | 2.20 ms | 21.12 ms | 51.83 ms | 1 | 411 MiB | 262.8/250.1% | 51768 | 3243.57 ms |
| mid | 10 | 10/10 | 2ms | 0.57 ms | 1.78 ms | 2.60 ms | 3.70 ms | 0 | 412 MiB | 213.1/86.0% | 5381 | 2021.35 ms |
| mid | 50 | 45/50 | 1ms | 0.74 ms | 1.81 ms | 2.35 ms | 13.51 ms | 0 | 476 MiB | 240.6/129.3% | 24845 | 2315.90 ms |
| mid | 100 | 60/100 | 1ms | 0.71 ms | 1.92 ms | 2.72 ms | 7.55 ms | 0 | 492 MiB | 239.5/129.0% | 33790 | 2369.74 ms |
| mid | 300 | 121/300 | 3ms | 1.03 ms | 2.14 ms | 3.16 ms | 32.43 ms | 0 | 549 MiB | 249.3/183.1% | 66827 | 2364.71 ms |
| mid | 500 | 107/500 | 2ms | 1.02 ms | 2.19 ms | 3.35 ms | 13.25 ms | 0 | 570 MiB | 241.9/143.4% | 65911 | 2371.04 ms |
| high | 10 | 10/10 | 4ms | 0.58 ms | 1.97 ms | 2.80 ms | 4.00 ms | 0 | 458 MiB | 194.9/49.1% | 5450 | 1876.36 ms |
| high | 50 | 45/50 | 1ms | 0.68 ms | 2.11 ms | 2.78 ms | 3.68 ms | 0 | 539 MiB | 189.5/68.8% | 24808 | 2216.46 ms |
| high | 100 | 60/100 | 1ms | 0.77 ms | 1.86 ms | 3.05 ms | 5.33 ms | 0 | 541 MiB | 192.1/71.9% | 33772 | 2369.02 ms |
| high | 300 | 121/300 | 1ms | 1.03 ms | 2.26 ms | 2.93 ms | 6.01 ms | 0 | 593 MiB | 205.9/92.3% | 68901 | 2210.76 ms |
| high | 500 | 107/500 | 1ms | 0.98 ms | 2.23 ms | 3.38 ms | 3.96 ms | 0 | 618 MiB | 204.5/66.4% | 67827 | 2364.50 ms |

#### full（GOMAXPROCS=20, memory_limit_mib=0）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.39 ms | 1.35 ms | 1.84 ms | 2.59 ms | 0 | 388 MiB | 373.6/337.0% | 4880 | 2184.03 ms |
| low | 50 | 45/50 | 1ms | 0.45 ms | 1.41 ms | 2.20 ms | 3.51 ms | 0 | 372 MiB | 384.9/360.0% | 18402 | 2964.68 ms |
| low | 100 | 60/100 | 1ms | 0.51 ms | 1.46 ms | 1.95 ms | 2.66 ms | 0 | 389 MiB | 388.5/360.6% | 25070 | 3109.76 ms |
| low | 300 | 121/300 | 1ms | 0.75 ms | 1.59 ms | 2.38 ms | 3.26 ms | 0 | 403 MiB | 400.5/372.5% | 47767 | 2661.42 ms |
| low | 500 | 107/500 | 1ms | 0.85 ms | 1.88 ms | 2.43 ms | 3.05 ms | 0 | 406 MiB | 404.5/376.2% | 53248 | 3049.84 ms |
| mid | 10 | 10/10 | 2ms | 0.63 ms | 1.84 ms | 2.43 ms | 3.47 ms | 0 | 493 MiB | 319.8/89.1% | 5370 | 1914.32 ms |
| mid | 50 | 45/50 | 1ms | 0.70 ms | 2.12 ms | 2.64 ms | 3.38 ms | 0 | 579 MiB | 403.0/123.1% | 24938 | 2157.30 ms |
| mid | 100 | 60/100 | 1ms | 0.74 ms | 2.12 ms | 3.51 ms | 4.30 ms | 0 | 608 MiB | 375.3/129.7% | 33850 | 2161.87 ms |
| mid | 300 | 121/300 | 1ms | 1.00 ms | 2.51 ms | 3.33 ms | 4.73 ms | 0 | 648 MiB | 393.0/153.8% | 68550 | 2208.39 ms |
| mid | 500 | 107/500 | 1ms | 1.01 ms | 2.41 ms | 3.33 ms | 4.98 ms | 0 | 659 MiB | 351.4/120.1% | 67894 | 2365.19 ms |
| high | 10 | 10/10 | 1ms | 0.60 ms | 1.75 ms | 2.67 ms | 3.62 ms | 0 | 533 MiB | 283.2/47.8% | 5267 | 2015.13 ms |
| high | 50 | 45/50 | 1ms | 0.66 ms | 2.16 ms | 3.16 ms | 4.06 ms | 0 | 642 MiB | 468.7/76.1% | 25252 | 2215.33 ms |
| high | 100 | 60/100 | 1ms | 0.74 ms | 2.09 ms | 2.89 ms | 4.02 ms | 0 | 676 MiB | 487.8/83.3% | 33890 | 2109.31 ms |
| high | 300 | 121/300 | 1ms | 1.02 ms | 2.41 ms | 3.05 ms | 5.08 ms | 0 | 677 MiB | 478.7/109.3% | 68817 | 2209.70 ms |
| high | 500 | 107/500 | 1ms | 1.00 ms | 2.48 ms | 3.56 ms | 5.36 ms | 0 | 755 MiB | 478.7/88.7% | 67824 | 2365.54 ms |

#### 结果说明与限制

- **加入失败与单 IP 登录限流**：本轮各场景的成功进入数在三档环境下基本一致：
  10 人 10/10，50 人 45/50，100 人 60/100，300 人 121–122/300，
  500 人 107/500。失败客户端均为 `connection reset by peer`，对应场景
  `server.log` 无 ERROR/panic 行，`gmcsload.log` 的成功/失败记录与表中
  `join` 一致，`peak_players` 与成功数一致。该计数与当前默认单 IP 登录限流
  （`burst=30`、`15/s`）在现有 ramp 下的令牌量级一致（所有 loopback 客户端
  共享 `127.0.0.1`），但服务端未单独输出预认证限流计数，因此这是基于代码
  默认值与计数的推断，不是逐连接归因；本轮未修改安全限流逻辑，加入数不能
  与限流前口径直接比较。
- **1c1g（单核）**：CPU 峰值约 100.0%–101.1%。10 人三档全部进入、0 次
  >50 ms（P99 1.64/2.00/2.54 ms，`low`/`mid`/`high`，最大帧 3.16–31.58 ms）；
  50/100 人 P99 11.89–12.36 ms、0 次 >50 ms。300 人 `low`/`mid`/`high` P99
  13.38/14.57/14.35 ms、0 次 >50 ms（最大 24.82–32.24 ms）；500 人 P99
  13.49/21.39/13.83 ms，仅 `mid` 出现 1 次 >50 ms（最大帧 67.56 ms），
  `low`/`high` 最大帧 22.71–32.20 ms。峰值 RSS 225–561 MiB。
- **4c4g（4 核）**：`join p95` 1–9 ms。全部场景中仅 500 人 `low` 出现
  1 次 >50 ms（P99 21.12 ms、最大帧 51.83 ms）；其余场景均为 0 次 >50 ms，
  P99 2.35–10.54 ms（300 人三档 5.41/3.16/2.93 ms，500 人 `mid`/`high`
  3.35/3.38 ms），最大帧 3.68–32.43 ms。峰值 RSS 303–618 MiB，CPU 峰值
  189.5%–267.5%（平均 49.1%–250.1%）。
- **full（20 核）**：全部场景 0 次 >50 ms Tick。P99 1.84–3.56 ms，最大帧
  2.59–5.36 ms；10/50/100/300/500 人 P99 范围分别为 1.84–2.67、
  2.20–3.16、1.95–3.51、2.38–3.33、2.43–3.56 ms。峰值 RSS 372–755 MiB，
  CPU 峰值 283.2%–487.8%（20 核的 14%–24%），平均 47.8%–376.2%。`high`
  在 50–500 人平均 CPU 均低于同人数 `mid`（500 人 88.7% vs 120.1%），
  但峰值 CPU 高于 `mid`（500 人 478.7% vs 351.4%）；本轮未单独 profile
  归因，不能据此断言具体机制。与 §2.3 官方旧数据量级方向一致，但官方数据
  较旧且采样窗口不对称，不能与本次结果做严格同口径 A/B。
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
  （`GOMAXPROCS` + Go 软上限）与 60–90 秒 loopback 短测。所有 loopback
  客户端共享同一源 IP，本轮加入数受默认单 IP 登录限流影响（burst 30、
  15/s），因此 50 人以上场景未覆盖满员 100/300/500 在线压力。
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
