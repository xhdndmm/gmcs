# 下一阶段 TODO（PR #75 合并后）

> 本文件维护 PR #75（全生物 AI 迁移）之后的阶段 A–E 详细执行路线图。
> 当前总体待办/已知限制以 [TODO.md](TODO.md) 为准；本文件是阶段 A–E 的
> 可执行细化清单。所有项目都标注验收标准与证据要求；未运行/未验证的
> 条目必须保持 `[ ]`，不得把“代码写完”写成“已验证”。
>
> 最近同步：2026-12-21（协议覆盖 146 个编码函数 / 64 行 serverbound，
> oracle 实际运行通过全部 146 个编码函数 + 服务端完整命令树；阶段 C/D
> 残余项收口；结构参考矩阵补充海底神殿/林地府邸官方参考与 list_pool_element
> 展开；世界生成残差以 2026-12-19 隔离复跑为准；本地全量单测记录见
> [TODO.md §2.0](TODO.md#20-当前快照审计基线与验收入口)）。

> 本清单是 PR #75（全生物 AI 迁移）合并后的执行顺序。每个阶段都给出：
> **目标、具体任务、验收标准、证据/命令**。原则：先门禁、再对齐、后扩展；
> 一次只改一个可验证变量；每个改动独立 PR，附回归测试/对拍数据与文档同步；
> 未运行或未验证的项目必须如实保持 `[ ]`。

### 阶段 A：PR #75 合并与验证门禁（P0）

**目标**：让 AI 大改动安全合入主仓库，并建立后续所有工作的稳定验证基线。

#### A1. 主仓库 PR #75 收尾

> 2026-12-19 核实：上游 `xhdndmm/gmcs` PR #75 已于 2026-12-18 **CLOSED，
> 未 merged**；fork 的 AI 迁移/修复已通过 `ziyuan77-gev/gmcs` PR #80、#81
> 合入 `fork/main`。因此原 A1 的“等待上游合并 PR #75”目标不再适用，
> 保留此记录用于追溯，不把它继续当作可执行门禁。

- [!] 跟踪 `xhdndmm/gmcs` PR #75 的 `checks`、`unit`、`race` 分片结果。
- [!] 若 CI 失败：按失败包/测试名使用 `scripts/rerun-tests.py` 区分 persistent 与 flaky；
      persistent 失败必须修复并推送到 `fork/main`。
- [x] 处理评审意见；不绕过 branch protection，不直接修改主仓库 `main`。
- [x] 合并后同步 `docs/TODO.md` 中过期的 AI 阶段表述（PR #80/#81 已同步）。

**验收**：上游 PR 状态已记录；fork 集成已完成；本文不再把上游合并作为未完成项。

#### A2. 同一提交连续两次 Linux race 全量通过

- [~] 2026-12-20 本地 Linux（i7-12700F/20 逻辑核，Go 1.27.5）已执行一次
      `go test -race -count=1 -timeout=20m ./...` 全量通过（0 data race；
      server 993.7s、world 27.5s、vanilla 311.2s）；连续第二次与 CI 记录仍待。
- [ ] 在 Linux CI 上对同一提交执行 `go test -race -count=1 -timeout=20m ./...`，连续两次全绿。
- [ ] 记录两次耗时与最慢分组，写入 `docs/PERFORMANCE.md` / CI 记录。
- [ ] 若出现失败：先定位是否为数据竞争、句柄泄漏或测试时钟 flake；
      修复后补 regression test。

**验收**：同一提交连续两次 race 全量通过，失败日志可直接定位用例。

#### A3. 本地 Windows 全量 flake 定位

- [x] 复跑完整 `go test ./internal/server -count=1`，确认当前结果：2026-12-22
      全量运行中仅命中 `TestKickReason`，其余测试通过。
- [x] 单独验证并定位：
      - `TestKickReason`：确认是生产关闭时序问题——Play 阶段异步 writer
        写完断连帧后立即 `conn.Close()`，Windows 上在有未读入站数据时可能
        触发 RST 丢弃断连包；已改为 FIFO closeAfter + `CloseWrite` 半关闭
        50ms 再 Close，`TestKickReason -count=20` 通过。
      - `TestPrimedTntExplodesAndDestroysBlocks`：`-count=10` 通过，未复现。
- [x] 已按真实 bug 修复并保留回归（`TestKickReason`），修复说明写入
      `docs/PERFORMANCE.md` 阶段 A3。

**验收**：Windows 本地全量测试或定向复跑结果可复现，flake 有明确结论。

#### A4. 区块流送服务端指标

- [x] 使用 `gmcsload` / `/debug/metrics` 记录 `view_distance=2/6/10/16`：
      - 7×7 中心区块铺满时间
      - 连续移动前方追平时间
      - 最大空洞数
      - 每玩家待发队列与缓存条目
      - RSS / goroutine 基线
      （2026-12-22 已记录：新增 `TestA4ChunkStreamViewDistanceMatrix` 矩阵
      与 `scripts/stream-matrix.sh` 真实进程采样，数据与口径见
      `docs/PERFORMANCE.md` 阶段 A4。）
- [x] 覆盖出生、直走、斜走、高速飞行、掉线重连、跨维度、死亡重生。
      （2026-12-22 新增 `TestA4ChunkStreamMovementScenarios` 覆盖全部服务端
      场景，数据见 `docs/PERFORMANCE.md` 阶段 A4；真实客户端视觉仍为外部项。）
- [x] 把采样命令、原始数据、结论写入 `docs/PERFORMANCE.md`。
- [ ] 真实客户端视觉/操作手感仍标记外部人工验证阻塞，不伪造结论。

**验收**：四个视距都有可复现服务端指标；队列/内存在长距离移动下不持续增长。

#### A5. 长时稳定性与资源释放

- [ ] 2 小时以上单玩家/多玩家 soak：跑图、爆炸、容器、战斗、天气、重连。
      （2026-12-22 已跑 30 秒短时 soak，仅作冒烟数据，不能替代长期结论。）
- [x] 记录 RSS 曲线、goroutine 数、实体/掉落物/载具数量、
      tick P50/P95/P99、日志 error/panic。
      （30 秒采样与 5 轮重连数据已写入 `docs/PERFORMANCE.md` 阶段 A5；
      长期 RSS 单调性仍未验证。）
- [ ] 验证空闲释放阶段 30s/2m/5m/15m 的真实内存/句柄回落。
      （2026-12-22 已观测阶段 1：空闲约 35s 触发 stage=1，RSS 244→79 MiB、
      goroutine 22→18、fd 189，Players/LoadedChunks/ChunkQueue/Cache 归零；
      阶段 2/3/4 的 2m/5m/15m 真实回落仍未观测，仅由注入延迟的单测覆盖。）
- [x] 重复 100 次重连与自动保存/手动 `/save-all` 并发一致性。
      （100 次重连 100/100 通过；新增 `TestE1AsyncAutosaveAndSaveAllConcurrent`
      覆盖异步 autosaveLoop 与 `saveAllWorlds` 并发写入并重开校验，
      `-count=3` 通过，见 `docs/PERFORMANCE.md` 阶段 A5。）

**验收**：2 小时 RSS 无单调增长；空闲后回落；强杀重启无数据损坏。

#### A6. 性能可观测性与基线补全

- [x] 补单玩家/10/20 玩家 tick P50/P95/P99 矩阵：新增可复现测试
      `TestTickLatencyPlayerMatrix`（轻量会话、出生点 32 只静止盔甲架，
      每 10 tick 批平均后取 100 个样本）；本机 Windows/amd64 记录见
      `docs/PERFORMANCE.md` 阶段 A6。该矩阵为无网络服务端 tick，不含
      客户端渲染与真实网络负载。
- [x] `MetricsSnapshot` 增加区块帧压缩指标：`CompressCalls/Nanos/MaxNanos`、
      `CompressP50/P95/P99Nanos` 与 `CompressInputBytes/OutputBytes`；首次
      编码压缩时计时，命中帧缓存不重复计入。回归：
      `TestMetricsCompressionStats`、`TestCompressPercentilesRingWrap`。
- [x] 用固定入口 `scripts/bench-baseline.sh 1` 记录本机当前基线（2026-12-19，
      Windows amd64 / i5-10210U / Go 1.27.5，见 `docs/PERFORMANCE.md` 阶段 A6）；
      后续重要改动需按同一入口补优化前后数据。
- [ ] 每次重要改动写前后 benchmark，不以“应该更快”作为论据。

**验收**：常见负载下 tick P99 无秒级尖峰；基准表可人工比较。

### 阶段 B：原版世界生成完全对齐（P1）

**目标**：把已知逐方块残差从“有数字”收敛到 0 或可解释边界；
所有对拍都基于固定参考世界、数据包、种子与 vancmp 参数。

#### B1. 完整下界与全局残差复跑

- [x] 主世界 2048×2048 有结构、无结构各复跑 16,384 区块，缺失 0。见 [复跑基线](VANILLA_DIFF.md#主世界-20482048-基线)。
- [ ] 用最新代码在官方 1.21.11 参考世界复跑完整 4096×4096 报告：
      - 记录种子、数据包、范围、vancmp 参数
      - 分别记录有结构/无结构、full/ns
- [ ] 与旧报告对比，确认 `nether_exact`、`fortress_exact`、化石等修复后的真实全局数字。
- [ ] 未复跑前不得引用新全局数值；更新 `docs/VANILLA_DIFF.md` 与 `docs/TODO.md`。
- [ ] 确认跨区块并发写入顺序残差是否仍存在，并记录可解释范围。

**验收**：最新完整报告可复现；文档数字与最新代码一致。

#### B2. forceload 边界残差

- [~] 历史 `1,239 / 1,572,864` 来源与旧快照成因：新参考未复现，仍需解释旧快照
      （官方参考边界未生成 / 流体 tick/后处理 / gmcs 邻区块依赖之一）以便追溯。
- [x] 用新生成的 4×4 窄窗口和 12×12 扩圈参考对拍。两份均在加载前冻结刻，`-halo 0/1/3` 均为 `0 / 1,572,864`。
- [x] 新参考边界残差为 0；保持新参考为当前验收值（历史 1,239 仅作背景）。

**验收**：新参考边界残差为 0；历史 1,239 已明确标注未复现及旧快照成因待查。

#### B3. 森林树方块残差收敛

同一无数据包官方快照（seed 4321，4×4 区块 7..10×36..39，无结构）复跑，
全部方块名残差从 `14,863` 降至 `14,293`，修复选择器内倒木后进一步降至
`13,782 / 1,572,864`。橡木/白桦原木和树叶为 `7,313 → 6,179`，全树种原木
和树叶为 `10,825 → 9,765`。独立藤蔓隔离参考为 `38 → 0`，倒木隔离参考中
原木、藤蔓及蘑菇坐标为 `371 → 0`。复现命令、第二份完整参考与树叶状态
结果见 [VANILLA_DIFF.md](VANILLA_DIFF.md#森林选择器内的倒木)。

历史 B3 复跑中，
森林橡木/白桦原木和树叶差异由 `7,521 / 1,572,864` 收敛到
`7,165 / 1,572,864`；全树种原木及树叶由 `11,709 / 1,572,864` 收敛到
`10,378 / 1,572,864`。树干类差异仅 `537`，其余主要在树叶/树冠及跨区块
合并。历史 `7,686 / 1,572,864` 与 `9,623 → 7,672` 来自先前参考/快照记录。
快照标识、命令和拆分见 [VANILLA_DIFF.md §2.2](VANILLA_DIFF.md#22-跨区块树冠和装饰器写入)
与 [§2.3](VANILLA_DIFF.md#23-b3-树木实现对齐与单树对拍)。

- [x] 按分类拆分残差，分别统计原木、树叶、同名树叶的 `distance` 和藤蔓坐标。
- [x] 对齐独立藤蔓的方向、支撑面和随机流，并按树木放置包围盒限制叶距传播、
      检查边缘藤蔓。隔离藤蔓坐标已逐项对齐。
- [x] 修复森林选择器子分派漏掉倒木和蘑菇装饰 provider 的问题，以隔离参考和
      共享随机流回归覆盖。
- [x] 对照单树参考逐类修正 `placeTrunk` 随机流与 `treeFits`：按反编译对齐
      `height → foliageHeight → foliageRadius → getFreeHeight` 顺序、
      `isFree = air || #replaceable_by_trees || #logs`、`ignore_vines` 与
      `min_clipped_height`；修正各 provider 按次采样及树叶/泥土写入用
      provider 采样。
- [x] 复杂树逐类单树对拍：官方隔离单树参考（configured tree 覆盖 +
      count=1）中 dark oak、giant（mega pine）、acacia 在 4 个测试区块内
      `0 / 393,216`；mega jungle、cherry、bending（azalea）在无相邻树冠
      干扰的 `(9,38)` 均 `0 / 98,304`，相邻区块重叠树冠的边界残差来自
      跨区块写入顺序/树藤树叶冲突。
- [~] 对齐跨区块树冠冲突顺序与 region feature 合并顺序：已试验 raster 的
      8 种 (x/z 升降) 邻区顺序、R0/R1/R2 与全邻区 prior；官方参考由并行
      worldgen worker 生成，同一快照的跨区块执行顺序不可由固定 raster 语义
      完全复现，剩余残差保留为已知限制。
- [~] 装饰器逐项对拍：`place_on_ground`、`attached_to_leaves`、`alter_ground`、
      `beehive`、`pale_moss`、`creaking_heart`、`trunk_vine`、`leave_vine`、
      `cocoa` 已按反编译逐项实现（含 hash 集合顺序、洗牌和逐次随机消费），
      并通过单测/单树参考验证；仍缺每个装饰器的独立官方参考世界快照。
- [x] 更新 `TestFeatureFamilyGolden` 与 `docs/VANILLA_DIFF.md`。

**验收进度**：森林 4×4 全部方块名 **13,782 / 1,572,864**，其中橡木/白桦
原木和树叶 **6,179 / 1,572,864**。树冠、跨区块放置与同名树叶 `distance`
仍待收敛。

#### B4. 结构 jigsaw 与碰撞语义

历史隔离参考为 `1,735 / 1,572,864`。在 `(-136,73)` 的新官方快照和当前 gmcs
中，村庄均有 174 个片段。[`STRUCTURE_MATRIX.md`](STRUCTURE_MATRIX.md) 记录本次布局校验与剩余差异。

关闭群系地物、雕刻器和矿脉的冻结刻隔离参考为 2 / 1,572,864（Beardifier 开启），
8,597 / 1,572,864（关闭）。

- [x] 按反编译复刻原版 jigsaw 碰撞/重叠语义与片段展开顺序；
      官方 174 片段的全量模板名/位置/BB 尺寸/rotation 已逐项一致
      （`TestVillageJigsawMatchesVanillaAllPieces`）。
- [x] 模板池元素权重展开、selection priority 稳定降序、旋转洗牌顺序与
      官方 `JigsawPlacement`/`SinglePoolElement` 语义对齐；`list_pool_element`
      现在按官方解析直接子元素数组、覆盖子元素 projection，并在放置阶段
      按顺序展开全部子模板（`TestListPoolElementChildrenMaterializeAndPlace`）。
- [x] 结构片段包围盒使用原版 1/4 方块精度自由空间（`jigsawFreeSpace`），
      `list_pool_element` 包围盒取全部子元素并集、连接点取首个子元素，
      不再把列表元素当空模板近似。
- [x] 为海底神殿、林地府邸和末地城实现原版布局生成。新增神殿方块集合、府邸
      565 片段与完整包围盒、末地城 41 片段及选中方块名的回归。
- [x] 扩充官方参考矩阵，登记远古城市、堡垒遗迹、要塞、末地城、试炼密室、
      下界要塞和矿洞的窗口、筛选列表及残差，补充折跃门命令放置参考。
- [x] 对比启用/禁用 Beardifier：村庄隔离参考开启 2 / 关闭 8,597
      （1,572,864 方块），见 `docs/STRUCTURE_MATRIX.md`。
- [~] 对齐 `StructureStart.placeInChunk` 共享随机流：只对与当前区块相交的
      片段执行；模板内当前区块带 NBT 的 `RandomizableContainer` 按模板顺序
      消耗一次 `nextLong`（LootTableSeed），修复后续 FeaturePoolElement
      随机流错位。回归：
      `TestTemplateSharedRandomConsumesRandomizableContainerOnce`、
      `TestPlaceStructurePiecesSkipsNonIntersectingPieceSharedRandom`；最新官方
      隔离参考复跑为 2 处 flower_plain 差异，其中一处涉及跨区块写入。
- [x] 结构内容覆盖：processor、模板方块实体、战利品表、刷怪笼、告示牌由
      `TestStructureContentCoverage*` 与 `TestStructureFamilyContentCoverage` 覆盖。

**当前验收结果**：村庄 16 区块残差降至 2。海底神殿、末地城、堡垒遗迹、试炼密室和
下界要塞的筛选集合在对应样本内无残差。府邸包围盒仍有 309 个状态差异，远古城市仍有
781 个筛选集合差异，要塞和矿洞仍需精确化。

#### B5. 基础地形、雕刻器与单地物参考

- [x] 2026-12-22 复跑官方 1.21.11、seed 4321、区块 `0..7 × 0..7` 的隔离参考。
      补齐含水层的生成后液体扩散后，纯地形方块名残差由 16 降到 **0 / 6,291,456**。
      `cave`、`cave + cave_extra`、三种雕刻器组合的残差分别由 16、20、20 降到 0。
- [x] 核对 `full` 前后的液体状态。纯地形旧差异有 2 个源水、14 个流动水，
      其中两处扩散来自相邻区块。`TestChunkTerrainFluidsVanilla` 覆盖这 16 个坐标的水位，
      复现命令见 [地形液体后处理](VANILLA_DIFF.md#地形液体后处理)。
- [ ] 补单地物参考：iceberg、sculk patch、root system、monster room、end spike。
- [ ] 定位矿石 `discard=0`（iron/copper/redstone）残差、海草/海带位置偏差、
      苔藓 patch 剩余一半、滴水石簇/树木/试炼密室尚未对齐。
- [ ] 扩展其他种子、下界和末地纯地形窗口，核对方块状态、待执行流体刻及跨区块写入顺序。
- [ ] 把参考世界步骤、数据包、seed、坐标写入固定脚本并随改动记录 vancmp 参数。

**当前验收**：主世界隔离样本及三组雕刻器样本的方块名残差均为 0。
启用地物的森林样本仍有植物差异，沿用 B3 的单树和跨区块地物参考继续收敛。

### 阶段 C：玩法与协议完整性（P2）

**目标**：从“主要路径可用”推进到“可观察行为与原版一致、协议可验证”。

#### C1. 移动物理、碰撞与载具

- [x] 逐方块精确碰撞形状：漏斗（按 facing 的 TOP/FUNNEL/漏斗嘴）、堆肥桶
      （底 2/16 + 四壁 2/16 厚至 16/16）、蜡烛 1–4 支、铁砧 X/Z 轴、
      砂轮 FACE/FACING、花盆与 potted_*、海龟蛋单/多颗、滴水石锥与末地烛
      默认状态已按 1.21.4/1.21.11 反编译常量精确化；
      `tools/genregistries/shapes.go` 同步生成常量，运行时由
      `internal/registry/block_shapes_exact.go` 覆盖表补齐；
      回归：`TestShapeExactDecorativeBlocks`。
- [x] 完整鞘翅滑翔：视线/pitch 迭代（俯冲/抬头/水平对齐/0.99/0.98 阻力）、
      烟花直接加速与消耗、撞墙 `fly_into_wall`（按损失水平速度）、
      落水/落地中断；回归：`TestF46Elytra*`、`TestPhysicsElytra*`。
- [x] 马/驴/骡/羊驼/骆驼/炽足兽：箱子 GUI（HorseInventoryMenu 3 列/5 列/
      羊驼 strength 列）、马跳跃蓄力与抬身窗口、多乘客座位（骆驼 +0.5/-0.7、
      快乐恶魂四座位）及乘客前移/断线清理；回归：`TestChested*`、
      `TestHorseJump*`、`TestF26CamelSecondSeatAndCleanup`、
      `TestF26MobMoveAndJumpNetwork`。
- [x] 完整 `RailState`：多段连接传播、上下层坡道、交叉直轨优先、
      四向组合与弯轨半径 0.5 的四分之一圆弧位置/切线速度插值；
      回归：`TestRail*`、`TestF26RailCurveInterpolationArc`、
      `TestF26RailCurveAllShapes`、`TestF26RailCrossPriority`。
- [x] 矿车变体：燃料矿车燃料标签/3600 tick/推力方向/持久化、TNT 矿车
      激活铁轨引信、漏斗矿车 5 格库存与激活铁轨禁用、箱子矿车库存持久化；
      回归：`TestFurnaceMinecartFuelAndPush`、`TestF26Vehicle*`、
      `Test*Minecart*`。
- [x] 船只完整物理：冰/浮冰/蓝冰滑行摩擦与速度上限、气泡柱灵魂沙上升/
      岩浆块下沉（垂直 ClipMove 防穿顶/穿底）、逐轴碰撞、双乘客座位与
      划桨同步；回归：`TestBoatIce*`、`TestF26BoatBubbleColumnVerticalPhysics`、
      `TestBoatPaddle*`、`TestF26VehicleBoatSecondPassengerSeat`。
- [x] 移动校验与反作弊阈值：Move Vehicle 按三维位移 100 格硬上限拒绝并
      回拉（含坐骑）、骑乘互斥、断线/死亡清理、潜行边缘/悬空上升/水中
      阈值与传送确认窗口；网络级回归：`TestF26VehicleMoveNetworkBoatAndValidation`、
      `TestF26MinecartMoveNetwork`、`TestF26MobMoveAndJumpNetwork`、
      `TestPaddleBoatServerboundWithoutEntityID`。

**验收**：每种载具至少一个网络级回归测试；常见移动不出现明显回拉。

#### C2. 方块、流体、容器与红石

- [x] 含水方块/流体高度/水位/流动衰减完整化，补流体碰撞顶面：
      `fluidLevels` 覆盖含水方块水源、水位重算、共享面遮挡与找坡不穿源；
      新增 `TestC2FluidDecayAndSlopeMatrix`、`TestC2LavaOverworldSpreadDecay`
      锁定水/岩浆（主世界/下界）delay/dropOff/slope 与实际扩散等级；实体
      碰撞盒/入水/水流推动统一走 `fluidSurfaceHeight`/`fluidHeightForBox`。
      真实客户端水面视觉与下雨/细雪等外部更新仍属客户端/外部验证项。
- [x] 计划刻优先级与同 tick 结算顺序逐项对拍：红石火把/二极管优先级与
      `TestRedstoneScheduledTickOrder`/`TestF26RedDiodeTickPriority`、
      流体 `fluidOrder` 稳定结算（`TestFluidTickOrderSequence`）已覆盖；
      新增 `TestC2ScheduledTickPriorityOverridesSubOrder`（同 tick 火把
      EXTREMELY_HIGH 先于 NORMAL 红石灯，先于调度序号）与
      `TestC2BlockTicksSettleBeforeFluidTicks`（对齐原版 ServerLevel 单 tick
      `blockTicks.tick` 先于 `fluidTicks.tick` 的顺序）。方块计划刻与流体计划刻
      各自执行原版 LevelTicks.tick 的 65536/tick 预算，超出预算的到期计划刻
      保留原优先级/调度顺序到下一 tick；回归：`TestC2BlockTickBudgetPreservesOverflow`、
      `TestC2FluidTickBudgetPreservesOverflow`。计划刻队列键补充类型名（对齐原版
      ScheduledTick type+pos）：同位置不同方块/流体类型计划刻可共存，换方块后旧类型
      到期因类型不匹配丢弃，流体同理；回归：`TestC2ScheduledTickStaleBlockTypeIgnored`、
      `TestC2ScheduledTicksOfDifferentBlockTypesCoexist`、`TestC2FluidTickTypeMismatchIgnored`。
- [x] 特殊方块碰撞与支撑链补齐：末地烛、滴水石锥、大滴水叶全状态碰撞形状按
      1.21.11 反编译常量写入 `block_shapes_exact.go`（`TestShapeAllStatesEndRodDripstoneBigDripleaf`）；
      洞穴藤蔓按上方同族藤蔓/完整底面支撑整链移除，大滴水叶按下方
      big_dripleaf/big_dripleaf_stem/big_dripleaf_placeable、茎按上下两端支撑
      整链移除（`TestCaveVinesDropWhenCeilingRemoved`、`TestCaveVinesKeepWhenSturdySlabAbove`、
      `TestBigDripleafChainDropsWhenGroundRemoved`、`TestBigDripleafStemsDropWhenLeafRemoved`、
      支撑被替换为非空气非支撑方块 `TestSpecialSupportBreaksWhenSupportReplacedByNonSupportBlock`）。
      滴水石锥支撑/坠落石钟乳按反编译补齐：石笋 1 tick 后破坏掉落、石钟乳 2 tick 后
      整段转 falling_block（tip/tip_merge 打开 hurtEntities，落地无法存活则掉落物品）；
      回归：`TestPointedDripstoneStalagmiteDropsWhenSupportRemoved`、
      `TestPointedDripstoneStalactiteFallsWhenSupportRemoved`、`TestFallingStalactiteDamageUsesHurtFields`。
      厚度重算、随机刻生长/合并、放置/含水与高速弹射物破坏由
      `TestPointedDripstoneThicknessCalculation`、`TestPointedDripstoneThicknessUpdatesOnNeighborChange`、
      `TestPointedDripstoneGrowthMergesAndGrows`、`TestPointedDripstonePlacementStateAndWaterlogged`、
      `TestPointedDripstoneBrokenByFastProjectile` 覆盖；真实客户端视觉仍未验证。
- [x] 大滴水叶原版多阶段倾斜：none→unstable(10t)→partial(10t)→full(100t)→none，
      红石信号复位，骨粉向上延伸，放置保留 facing/waterlogged；回归：
      `TestBigDripleafTiltsAfterStandingTicks`、`TestBigDripleafRedstoneSignalResetsTilt`、
      `TestBigDripleafBoneMealExtendsUpward`。
- [x] 容器持久化矩阵：`TestContainerBlockEntitiesPersistAcrossReopen` 覆盖保存、
      关闭世界、重新打开后的箱子/熔炉/酿造台/营火/堆肥桶/漏斗恢复与漏斗继续搬运。
- [x] 画/物品展示框交互边界：展示框支撑移除/占位侵入刷新与爆炸批量摧毁后刷新；
      回归：`TestItemFrameDropsWhenSupportRemoved`、`TestItemFrameDropsWhenSpaceOccupied`、
      `TestItemFramePlacementRejectsNonSolidSupport`、`TestExplosionRemovesPaintingsAndFramesWithSupport`。
- [x] 炼药锅滴水改为计划刻两阶段：找到锅后广播 1504 并调度
      50 + (tipY - cauldronY) tick 方块计划刻，到期重新验证上方锥尖/水源后
      增加水位，满锅仍调度但不改状态；回归：`TestFillCauldronFromDripstoneRaisesLevel`、
      `TestCauldronDripRevalidatesAtScheduledTick`。
- [x] 铁砧落地伤害补概率损坏：按原版
      `0.05 + ceil(fallDistance-1) × 0.05` 触发 anvil→chipped_anvil→damaged_anvil→
      破碎（不放置、不掉落），保留 FACING；回归：`TestFallingAnvilDegradeChanceFormula`、
      `TestFallingAnvilDegradeStatePreservesFacing`。
- [x] 物品组件持久化补充 `container` 等容器类组件：
      `TestShulkerComponentPersistsThroughPlayerRecord`、
      `TestShulkerComponentPersistsThroughItemEntity`、
      `TestBlockEntityRawComponentsRoundTrip`（world storage v15，含
      container/bundle_contents 嵌套负载逐字节往返）与潜影盒破坏/放置往返测试。
- [x] 三叉戟附魔统计/进度、横扫之刃、弩/盾牌细节逐项验证：
      新增 `shot_crossbow`、`channeled_lightning` 触发器与条件匹配测试
      （`TestC2AdvShotCrossbowTrigger`、`TestC2AdvChanneledLightningTrigger`）；
      修复盾牌格挡为原版水平 yaw 点积（忽略俯仰/垂直分量，
      `TestShieldBlockHorizontalViewCone`）；修复激流音效查询不存在条目并补
      三叉戟 throw/return/hit/hit_ground/riptide_1..3 音效测试；弩改为原版
      两段式装填/发射并建模 `minecraft:charged_projectiles` 组件
      （装填消耗弹药并持久化、再次使用发射；`TestC2Crossbow*`）。附魔台
      `enchant_item` 进度触发（item/levels 条件）与 `filled_bucket`
      进度触发已接入并由 `TestC2AdvEnchantItemTrigger`、
      `TestC2AdvFilledBucketTrigger` 覆盖；物品生命周期统计
      `broken/picked_up/dropped` 与 custom_stats
      `leave_game/play_time/drop/enchant_item/mob_kills/player_kills/fish_caught/traded_with_villager/eat_cake_slice/sleep_in_bed/bell_ring/raid_trigger/raid_win`
      （含记分板准则与物品注册表 ID 修复）由
      `TestStatsItemLifecycleBrokenPickedUpDropped`、
      `TestF35StatsCustomStatNames` 覆盖。
- [x] 农业随机刻/蜜蜂授粉/骨粉/双格植物完整统计与测试：
      新增 `TestC2CropRandomTickAndBoneMealMatrix`（小麦/胡萝卜/马铃薯/
      甜菜随机刻与骨粉到顶/满龄拒绝）、`TestC2PitcherBoneMealUpdatesBothHalves`
      （双格瓶子草上下半格同步与 age=4 上限）、`TestC2BeePollinatesTorchflowerAndCaps`；
      既有可可豆/茎/竹子/甘蔗/藤蔓/授粉测试保持通过。
- [x] 天气残余：玩家冻结、融化掉落雪球、`TicksFrozen` 重载持久化、逐格融化：
      `TestPlayerPowderSnowFreeze*`（Entity Data 7 同步与火/岩浆清零）、
      `TestSnowLayerMeltDropsSnowballs`（4 层雪融化掉 4 雪球）、
      `TestPlayerFrozenTicksSaveAndRestore`（重载限幅）、
      `TestTrySnowMeltColumnTopSnowMelts`/`TestTrySnowMeltAtMeltsCoveredSnow`
      （逐格融化）。真实客户端视觉仍未验证。
- [x] 补更多红石元件、方块实体与容器边界测试：
      `TestC2ComparatorContainerUsesStackMax`（不可堆叠物品填充度）、
      `TestC2PistonPreservesWaterloggedState`（活塞推动保留含水状态），
      以及上述方块实体组件持久化与既有容器边界套件。

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；
方块交互不存在服务器与客户端碰撞形状不一致导致的回拉。

#### C3. 生物生成、状态效果与 AI 残余

- [x] per-chunk 密度、类别独立计时与结构专属刷怪验证：
      `TestF46SpawnChunkDensityCap`、`TestF46SpawnCategoryTimerIndependence`、
      `TestF46SpawnSimulationDistanceFilter`、`TestF46SpawnVanillaMobCap`、
      `TestF46SpawnStructureSpawnSites`、`TestF46SpawnStructureMonumentSpawn`；
      结构专属刷怪仍是区块特征方块近似（未做结构包围盒查询）。
- [x] 状态效果对 AI 与网络同步的服务端验证：药箭/跳跃提升/水下呼吸/缓慢
      已有 `TestPotionEffectsApplyToMob` 等测试；Update/Remove Mob Effect 包有
      字节布局与 oracle 用例。
- [ ] 真实客户端粒子/HUD/视觉验证（需外部客户端，本轮未运行）。
- [x] 繁殖/成长/求偶已验证部分：求偶时长/冷却、幼年成长与喂食加速、8 格
      成年跟随、熊猫双基因继承、猪灵/疣猪兽幼年变体；新增
      `TestBreedPartnerPriorityFilters` 锁定同类成年最近求偶目标过滤。
- [x] 其余物种完整变体继承表与更细原版目标优先级：
      已按官方反编译补齐 Axolotl、Mooshroom、Llama，以及 2026-12-21 新增的
      Cow/Pig/Chicken（寒冷/温暖群系标签，50% 继承父母）、Cat（swamp_hut
      结构片段或满月亮度 >=0.9 生成 all_black，其余 10 个默认变体随机，
      50% 继承）、Wolf（群系变体 + 7 种随机声音变体，50% 继承）、
      Rabbit（群系随机 + 1/20 父母继承）、Parrot（5 变体随机，不可繁殖）、
      Sheep（群系权重表生成、1/500 粉色、染色/剪毛掉落对应羊毛、原版
      染料混合配方与异色 50/50 继承），全部同步注册表 Holder/VarInt 元数据
      并持久化；目标来源优先级表按物种集中到 `aiTargetPriorityByKind`
      （默认 attacker > retained > nearest，狼 ownerAttacker > ownerTarget >
      attacker > retained > nearest），zombie/skeleton/spider/creeper/neutral
      目标解析统一走 `selectAITargetPlayer`。回归：
      `TestMobVariantBiomeSelection`、`TestMobVariantMetadataAndPersistence`、
      `TestMobVariantInheritanceRules`、`TestSheepColorSpawnBreedingAndWool`、
      `TestCatSpawnVariantStructureAndMoon`、`TestAITargetPriorityTable`。
- [x] 复杂 AI 逐行为对拍：Warden/Breeze/Piglin/Hoglin/鱼群/鲑鱼变体已有
      `f60`/`f72`/`f73`/`f78` 等定向测试与 trace；2026-12-22 在 D4 补齐
      Warden 声波击退、Breeze 风弹范围击退、Ravager 盾牌格挡眩晕/咆哮状态机、
      Illusioner 弓箭 Goal、Witch 浮点随机序列、SnowGolem/Llama RangedAttackGoal
      并移除 legacy Warden/Vex/Bee fallthrough，回归见 `f87` 与更新后的 trace。
- [ ] 阶段 D 的 AI 残余项按 D1–D5 独立推进（不进 C 阶段验收）。

**验收**：生成数量/类别可用命令或日志统计；药箭/状态效果对 AI 生效；
主要敌对生物不再是单一“直线追击+近战”。

#### C4. 协议、命令与 oracle

- [x] 列出并登记全部已发送 clientbound 编码函数：**146** 个编码函数全部
      登记且全部为 oracle 级别（oracle 146 / layout 0）；覆盖统计入口见
      `docs/PACKET_ORACLE.md` 与 `TestClientboundPacketAuditCoversAllEncoders`。
- [x] 全部编码函数接入 `packetoracle` 并实际运行 oracle：ClientOracle 从
      客户端 jar 内嵌 vanilla 数据包加载动态注册表，并支持 login 阶段；
      `TestClientboundOracleAuditSamples` 官方客户端 StreamCodec 实际通过
      146 个编码函数。新增 `TestServerCommandTreeOracle` 用官方客户端解码
      服务端完整命令树（含 integer/float/double/time/bool/entity/block_pos/
      item_stack 等全部 parser 属性）。同时修复 oracle 发现的布局与语义
      差异：ClearTitles resetTimes、SetEntityLink 定长 int32、
      PlaceGhostRecipe RecipeDisplay、MerchantOffers ItemCost Holder/组件
      列表，以及 holderRegistry 变体/村民字段误用 ID+1；证据见
      docs/PACKET_ORACLE.md。
- [x] 服务端聊天消息签名链与确认窗口已有测试（`TestChatSessionUpdateBroadcast`、
      `chat_validation` 系列），消息签名/会话公钥格式可解析并下发。
- [~] 会话公钥的 Mojang KeySignature 验证与在线客户端对测：已实现
      SHA1withRSA 负载（UUID + expiresAt + DER 公钥）验证与可注入的
      `Server.chatServicesKeys`，无效签名会被拒绝；回归
      `TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`。
      在线模式且使用默认 Mojang 会话服务器时，启动后台拉取
      api.minecraftservices.com/publickeys 的 playerCertificateKeys（失败只
      记录日志并暂不校验；`TestFetchMojangPlayerCertificateKeys` 覆盖解析）；
      剩余：正版客户端在线对测（需正版客户端）。
- [x] `/execute` 核心链、`/data get|merge|modify|remove` 常用与嵌套路径、
      `/scoreboard` 自动 criteria 均已有回归测试（`TestF32CmdExecute*`、
      `TestExecuteStore*`、`TestDataNested*`、`TestScoreboard*`）。
- [x] 完整 Brigadier 参数范围与任意 NBT 路径写入：
      本轮补齐 `/data modify` 的 `prepend` / `insert <下标>` / `from`
      形式（实体 Tags 列表保持真实顺序，越界/负数/不支持路径明确报错），
      并确认既有整数参数范围（give/xp/effect/enchant/clear/random/tick/
      scoreboard/op/title 等）与执行端校验一致；2026-12-21 补齐
      Inventory/Items 的 prepend/insert 原版 `ContainerHelper.loadAllItems`
      语义（Slot 决定槽位、缺失 Slot=0、重复槽位列表靠后者覆盖、超容量 Slot
      忽略，不再移动其它条目槽位），以及掉落物/箭矢/经验球/TNT/载具/展示框的
      Motion/Age/PickupDelay/fuse/Item/Rotation、生物 Fire/PortalCooldown/
      TicksFrozen 与全部生物 Equipment 字段；新增通用嵌套路径修改
      （`profile.properties[0].value`、`Equipment.head.id`、`Pose.Head[0]`，
      复合键缺失时按 NbtPath getOrCreateTag 创建）。回归：
      `TestDataBlockItemsPrependInsert`、`TestDataInventoryPrependInsert`、
      `TestDataExtraEntityFields`、`TestDataNestedEntityGenericPaths`。
      Brigadier 参数树补齐 float/double/bool/time/rotation 等 parser 常量与
      属性编码，覆盖 weather/particle/damage/spreadplayers/worldborder/
      attribute/schedule/item set_damage 等数字与时间范围，并由
      `TestServerCommandTreeOracle` 用官方客户端完整解码验证。
- [x] 命令错误消息与权限过滤逐项测试：新增 `TestCommandPermissionContract`
      （全命令表 canUseCommand/命令树/拒绝消息一致）、
      `TestCommandPermissionDenialNoSideEffect` 与
      `TestCommandErrorMessages`（execute/data/scoreboard/team/gamemode/
      difficulty/worldborder 常见错误路径）。
- [x] 每次新增/修改包必须有编码/解码/layout 测试：`TestPacketAudit`、
      `TestServerboundAudit` 与 `go test ./internal/protocol -run`
      布局/oracle 套件保持通过，覆盖率可由审计表统计。

**验收**：每个新增包都有编码/解码测试；oracle 覆盖率可统计；
命令补全与错误消息不使客户端崩溃。

#### C5. 结构与元系统内容

- [x] 五个结构家族内容覆盖验证：海底神殿（方块/箱子战利品）、林地府邸
      （1x1 房间/走廊/入口/方块实体）、远古城市（jigsaw 展开/方块实体）、
      试炼密室（jigsaw/战利品）、堡垒遗迹（jigsaw/战利品）；
      回归：`TestStructureFamilyContentCoverage`。
- [x] 海底神殿/林地府邸官方逐方块参考与布局精确化：已用官方 1.21.11
      服务器生成 seed 4321 参考世界（海底神殿 `(-288,-288)`、林地府邸
      `(-1840,2800)`）并加入 `docs/STRUCTURE_MATRIX.md`。海底神殿筛选集合残差为
      0 / 4,816,896，林地府邸完整 BB 状态残差为 309 / 149,389。另修复 `list_pool_element`（掠夺者前哨站
      瞭望塔）解析与子模板放置（`TestListPoolElementChildrenMaterializeAndPlace`）。
- [x] 村民职业经济表：13 个职业 1–5 级报价池（2–5 级每级 2 条）、
      升级即时解锁新报价、双购买物报价支持、售罄安排补货与到期重置；
      回归：`TestVillagerEconomyLevelTables`、`TestVillagerLevelUpUnlocksOffers`、
      `TestMerchantRestockSchedulesAndResets`，既有消耗/窗口/折扣/需求测试保持通过。
      需要动态数据组件（附魔、探索地图、药水）的报价仍不在表内。
- [x] 装饰实体细节与持久化：画（多尺寸/朝向/完整矩形/攻击掉落/entities.json）、
      物品展示框/发光展示框（旋转/内容物/掉落/持久化）、盔甲架（装备/姿态/
      flags/DisabledSlots/持久化）、display 实体与 interaction 持久化；由既有
      `TestF25Painting*`、`TestItemFramePersistence`、`TestF25ArmorStand*`、
      `TestDisplay*` 覆盖；展示框支撑/占位与爆炸批量刷新由
      `TestItemFrameDropsWhenSupportRemoved`、`TestItemFrameDropsWhenSpaceOccupied`、
      `TestExplosionRemovesPaintingsAndFramesWithSupport` 覆盖。客户端视觉仍未验证。
- [x] 原版元系统：进度/统计已有 players.json 往返测试；新增 `internal/mcnbt`
      NBT 编解码与 `level.dat`/`scoreboard.dat` 兼容镜像：保存时写入原版
      字段并保留未知字段，JSON 缺失时从原版文件恢复；2026-12-21 新增
      玩家 `stats/<uuid>.json` 与 `advancements/<uuid>.json` 原版 JSON 镜像
      （players.json 缺字段时回退读取，未知注册条目跳过，进度条件时间戳
      写出为保存时刻）；回归 `TestVanillaPlayerStatsAndAdvancementsMirror`、
      `TestVanillaPlayerDataFallbackAndUnknownEntries`、
      `TestVanillaPlayerExtrasAbsentFiles`。
      回归：`TestNBTCompoundRoundTripAllTypes`、`TestNBTDecodeRejectsMalformed`、
      `TestVanillaLevelDatRoundTrip`、`TestVanillaScoreboardDatRoundTrip`。
- [x] 世界边界/旁观/难度锁定：难度锁定标志随 level.json 与 level.dat 持久化，
      难度/锁定变更后立即保存；旁观者移动/交互与边界收缩/伤害/夹取已有回归
      （`TestSpectatorMovesThroughBlocks`、`TestF26RedPistonSkipsSpectatorPlayer`、
      `TestWorldBorderCommand`、`TestF37Border*`、`TestF40C2SDifficultyFollowsOperatorAndLock`）。
      真实客户端边界收缩动画/难度锁定界面/旁观视觉仍属外部客户端验证项。

**验收**：内容家族有测试/参考；元系统可与原版存档格式互操作（有测试/对拍）。

### 阶段 D：AI 残余收口（P2 并行）

**目标**：在“全 mobKind 已注册 AI”基础上，把已知近似逐项收口到可验证状态。

#### D1. Illusioner 镜像分身

- [x] 核对原版：镜像分身是客户端根据 `isInvisible()` 与受伤/1200 tick 计时
      本地渲染的 4 个偏移副本，**不是服务端假实体**；服务端不生成假分身，
      通过隐身效果与共享 flags 同步让客户端渲染镜像，避免双份实体。
- [x] 失明/隐身法术各自独立冷却（180/340 tick）、20 tick 施法/10 tick
      warmup（`adjustedTickDelay(20)`）、Hard 难度与目标 ID 门控；
      `DATA_SPELL_CASTING_ID`（索引 17，Byte；DISAPPEAR=4/BLINDNESS=5）
      在开始/结束施法及迟到跟踪元数据中同步；施法期间停止走位/攻击并看向目标。
- [x] 重写 `f81_ai_phase4_illusioner_test.go` 覆盖 mirror→隐身→Hard 失明、
      Normal 无失明、隐身期间禁止重复 mirror、元数据索引/共享 flags；
      新增 `illusioner_mirror` trace。

**验收**：镜像分身具有独立生命周期与可验证行为测试（原版镜像为客户端
渲染偏移，服务端无假实体）。

#### D2. Phantom 精确盘旋路径点

- [x] 对照原版精确盘旋路径点、高度/半径与俯冲节奏：实现
      `PhantomAttackStrategyGoal` / `PhantomCircleAroundAnchorGoal` /
      `PhantomSweepAttackGoal` 常量与 RNG 顺序（5–15 半径、-4..5 高度、
      15° 步进、5 tick 初始 sweep、80–110 tick 间隔）。
- [x] 保留日光燃烧、受击 PANIC 逃跑、俯冲冷却与攻击窗口。
- [x] 更新 `f63`/`f84` 与 trace：`f63` 覆盖盘旋目标点/半径/高度、俯冲切换
      与命中后回到 CIRCLE；`f84` 日光燃烧/受击 PANIC 通过；
      `phantom_swoop` golden 更新。

**验收**：盘旋路径点不再是简化近似，相关测试通过。

#### D3. 全 Brain 家族 trace 与 benchmark

- [x] 为每个 Brain 家族至少补 2 个 trace 场景并更新 golden：
      `mobTraceScenarios()` 统一汇总，新增 41 个场景；`TestBrainFamilyTraceCoverage`
      校验 28 个 Brain 家族各 >=2 场景且所有已注册 Brain mobKind 均映射到家族。
- [x] 覆盖 IDLE/FIGHT/PANIC/HUNT/WORK/PLAY/PLAY_DEAD/CORE 等已实现活动：
      allay（idle/work/play）、axolotl（hunt/play_dead）、frog/tadpole、
      puffer/guardian/fish/aquatic、creaking/nautilus（core）及其他家族
      idle/fight 场景；`TestMobAITrace` golden 新增场景 42 行。
- [x] 建立统一 Brain benchmark 家族矩阵：
      `BenchmarkBrainFamilyMatrix` 覆盖 28 个家族代表生物（每家族 32 只），
      统一命令与基线表记录在 `docs/PERFORMANCE.md`。
- [x] 记录基准 CPU/alloc：见 `docs/PERFORMANCE.md` 阶段 D3 表；
      [ ] 优化前后差值（本轮只采集基线，待 E2 优化时补测）。

> 进度（2026-12-18）：PR #63 已接入通用 `aiBrainMemory` 与 `brainSpec.memory`
> trace 快照；本轮补齐全 Brain 家族 2 trace、活动覆盖与 benchmark 矩阵。

**验收**：每个 Brain 家族至少有 2 个 trace 场景与统一基准数据。

#### D4. 复杂 AI 逐行为对拍

- [x] Warden 振动/愤怒事件链、穿墙声波：`f22_ai_residual_test.go`（方块/
      投射物振动 anger）、`entities_warden_sonic_test.go`（蓄力/射程/黑暗/
      冷却）及 `TestD4WardenSonicBoomIgnoresWall`（无视线要求，穿墙命中）；
      `TestD4WardenSonicBoomAppliesKnockback` 覆盖原版 `2.5/0.5 × 方向单位向量`
      击退与伤害类型。
- [x] Breeze 服务端行为：`entities_breeze_test.go` 覆盖风弹/击退/不可拾取，
      `f73_ai_phase4_breeze_test.go` 覆盖 Brain，`TestD4BreezeCloseRangeLeap`
      覆盖贴脸跳跃后撤（LeapCooldown=40、Y+1.5）；`breeze_idle/fight` trace；
      `TestD4BreezeWindChargeBurstKnocksBackNearbyPlayer` 覆盖命中点半径 3.0
      的范围击退（damagesEntities=false，直接命中才 1 点伤害）与音效/粒子包。
      [ ] 客户端风弹动画视觉与天气交互仍待真实客户端外部验证。
- [x] Piglin/Hoglin/Zoglin/ZombifiedPiglin/PiglinBrute 目标细节：
      `f78_ai_phase4_piglin_family_test.go` 与 `entities_strider_hoglin_fox_test.go`
      / `entities_hoglin_conversion_test.go` 覆盖狩猎、交易/金甲、主世界转化、
      诡异菌排斥、群体仇恨与近战。
- [x] 鱼群合群游动、鲑鱼变体元数据：实现 `FollowFlockLeaderGoal` 版聚合
      （8 格、领队容量 Cod/TropicalFish=4、Salmon=5、11 格解除跟随、5 tick
      重新寻路）与 `AbstractSchoolingFish.tick` 1/200 清理；
      `TestD4FishSchoolingLeaderAndRange`；Salmon 生成权重 30/50/15 与
      `DATA_TYPE`（索引 17，VarInt）同步，`TestD4SalmonVariantMetadata`。
- [x] Witch/Vindicator/Evoker/Vex/Ravager/Pillager 细节：
      `f65`/`f66`/`f74`–`f76`/`f80` 与对应既有行为测试；D3 trace 补齐
      `witch_idle`、`evoker_*`、`vex_*`、`ravager_*`、`pillager_*`。
      - 女巫：自饮与远程虚弱分支改用真实 `nextFloat()` 24-bit 比较（0.15/0.15/
        0.05/0.5/0.25），不再用 `nextInt(100)` 近似；迅捷自饮 `>121`（含 Y）
        分支已有 `TestF21AIWitchDrinksSwiftnessAtDistantTarget`。
      - 幻术师：补 `BowAttackGoal(1.0, 20, 15.0f)`（1.6 速度、基础伤害 2），
        施法期间停止射击；`TestD4IllusionerBowAttackGoal` 覆盖射箭与冷却。
      - 劫掠兽：以原版 `blockedByItem`/`stunnedTick=40`/`roarTick=20`（第 10
        tick 执行）状态机替换按距离周期咆哮；`TestD4RavagerBlockedByShieldTriggersStunAndRoar`
        覆盖盾牌格挡、耐久损耗、眩晕→咆哮链，`f29`/`f46`/`mob_ai_test` 按新状态触发更新。
- [x] Wither/EnderDragon 阶段、路径点、破坏/召唤细节：
      `bossbar_test.go`（Wither 50%/25% 阶段）、`dragon_test.go`（环形路径点/
      栖息/龙息/水晶治疗）、`ai_brain_wither.go`/`ai_brain_dragon.go`；
      D3 `wither_idle/fight` trace。
- [x] SnowGolem/Llama 远程 Goal 原版对齐：移除 legacy switch fallthrough
      （原先会误执行 Warden/Vex/Bee 分支，错误累积监守者愤怒/发射声波/飞行移动）；
      按原版 `RangedAttackGoal` 使用 SnowGolem 10 格/20 tick、Llama 20 格/40 tick，
      超出射程或视线受阻时地面寻路；`TestD4SnowGolemAndLlamaRangedAttackGoal`
      覆盖射程、间隔与不再污染 WardenAnger，neutral trace golden 已更新。

**验收**：每个复杂家族至少有一组原版行为依据 + 定向测试/trace。

#### D5. legacy 清理与回归冻结

> 进度（2026-12-18）：PR #63 已删除 `tickMobs` 挂接点后的内联 legacy AI
> 大分支及 pre-hook 铁傀儡/雪傀儡/狼死分支；`doActivity`/完整 Activity 序列
> 与通用 trace memory 已完成，`docs/todo-ai.md` 已同步。

- [x] 清理已迁移生物遗留但已由 Goal/Brain hook 跳过的 legacy 分支（PR #63）。
- [x] 保留必要的 pre-AI（繁殖/特殊交互/RNG 消费顺序）并注释原因（PR #63）。
- [x] 更新覆盖守卫，保证静态实体无 AI、所有 mobKind 有注册
      （`TestAllMobKindsRegisteredOrStatic`，PR #63）。
- [~] 同步桌面 `todo-ai.md` 与 `docs/todo-ai.md`：仓库内 `docs/todo-ai.md`
      已随 2026-12-19 核对完成并作为唯一维护副本；仓库外桌面副本不在版本
      控制内，无法验证。

**验收**：legacy 专属路径可删除；覆盖守卫与 trace golden 通过。

### 阶段 E：内容扩展与长期性能（P3）

**目标**：在正确性与兼容性基础上，持续降低 CPU/内存/IO 瓶颈，并扩展内容。

#### E1. 区块生成与网络发送性能

- [~] 完整“区块生成 region worker”与同机 A/B benchmark：已有区块帧
      缓存/编码池与 chunk 生成并行预取；完整 region worker 尚未落地。
- [~] 区块编码/压缩/发送缓冲区复用，推进真正零拷贝：本轮移除
      `WritePacketWithCompression` 的中间 frame 复制（同步写路径栈前缀 +
      池化压缩缓冲），并移除 sessionOutput 溢出批次的临时切片分配；
      见 `PERFORMANCE.md` E1/E2 记录。网络队列帧仍由接收方拥有。
- [ ] 压缩 CPU 时间与区块生成瓶颈 profiling。
- [x] 保存 IO 异步化与写合并，保持崩溃恢复一致性：新增
      `World.QueueFlushAsync` 单 worker + coalesce 窗口、`WaitAsyncSave`、
      `SaveStats`；`autosaveLoop`/`World.Autosave` 改异步入队，`Close` 排空
      最终同步 Flush；`/save-all` 与 `saveAllWorlds` 仍同步保证立即持久化。
      回归 `TestE1AsyncFlushCoalescesDirtyChunks`、
      `TestE1CloseDrainsPendingAsyncFlush`、
      `TestE1ServerAutosaveUsesAsyncCoalescedFlush`；同区域 16 区块合并写盘
      24.2ms vs 逐个 438.4ms，提交延迟约 59ns，见 `PERFORMANCE.md` 阶段 E1。

**验收**：每项优化有前后 benchmark/profile；不增加回拉/协议风险。

#### E2. AI/实体 tick 性能

- [~] 基于 benchmark/profile 推进 AI 目标选择与寻路分区/并行：2026-12-22
      已按 profile 优化目标/猎物扫描（每 tick 复用的 `mobQueryIndex`，消除
      O(N²) 全表扫描）、环境方块扫描复用、流体状态表、海龟蛋/唱片机列读取、
      三维 A* scratch 池 + 无闭包 checker + 路径缓冲复用；跨生物 AI 分区/并行
      仍未实现（当前仅单 goroutine tick）。
- [x] 继续减少 per-mob map/闭包/临时分配：128 僵尸 43→22 allocs/op
      （940→约 300µs/op），128 青蛙 0 allocs 且 1.18ms→约 0.37ms/op；
      水生/飞行家族 1–3 allocs/op→0，见 `docs/PERFORMANCE.md` 阶段 E2。
- [~] 批处理实体环境/目标/路径更新，避免单线程 tick 阻塞：同 tick 内环境
      碰撞盒扫描与目标索引已合并/缓存，路径 A* 表复用；未引入异步/并行分区。
- [~] 保持 race 测试与行为 trace 一致：AI/neural trace golden 全部通过；
      race 由 GitHub Actions 最新提交验证（本地 Windows 缺 CGO/gcc）。

**验收**：目标路径有稳定 benchmark 前后数据，alloc/CPU 下降且 trace 不变。
2026-12-22 前后 3 次中位数见 `docs/PERFORMANCE.md` 阶段 E2；追踪 golden 不变。

#### E3. 内存与稳定性基线

- [ ] 每玩家/每区块内存基线自动化与长时增长曲线测试。
- [ ] 高并发登录/传送/爆炸压力测试。
- [ ] 扩展 soak 矩阵并记录 RSS/goroutine/fd/实体峰值。
- [ ] 持续更新 PGO 配置与收益记录。

**验收**：内存曲线有界；压力测试无 error/panic；PGO 收益有记录。

#### E4. 工程质量与文档

- [~] 清理过期的“未实现”注释，以当前实现为准：本轮已修正
      patrol 队长旗帜、Allay DATA_CAN_DUPLICATE、AlterGround、Axolotl/
      Mooshroom 变体与 /data 注释；其余代码注释仍按已知限制逐项核对。
- [~] 每个 PR 保持 `gofmt`/`go vet`/定向测试/benchmark 记录：本轮已运行
      gofmt、go vet、定向测试/race 与协议写基准。
- [~] 文档同步：TODO、VANILLA_DIFF、PERFORMANCE、AI_ARCH、README：
      2026-12-20 已核对并同步 TODO/NEXT_TODO/INDEX/PACKET_ORACLE/
      SERVERBOUND_COVERAGE/CONFIG_AND_TOOLS/MIGRATION/MAP_CONVERT/README；
      多份文档中过期的协议计数、存储版本 v21、命令表、forceload/森林残差与
      pprof 校验说明已修正。
- [x] 保持 `scripts/check_docs_links.py` 与测试分组检查通过：已将文档链接检查
      加入 CI checks（`python3 scripts/check_docs_links.py`），本地与测试分组
      完整性检查均通过。

**验收**：代码与文档无长期严重不一致；文档链接检查通过。

### 下一步建议（直接开工顺序，2026-12-20）

1. **A2**：取得同一提交连续两次 Linux race 全量通过，并记录耗时。
2. **A4/A5**：记录四个视距的区块流送指标，补 2 小时 soak 的 RSS/goroutine/
   tick 曲线。
3. **B5**：扩展纯地形零残差验证范围，补充剩余单地物参考。
4. **B4**：继续收敛村庄剩余 2 处 flower_plain 差异，精确化要塞和矿洞布局，并扩展结构家族参考矩阵。
5. **B3**：继续核对森林跨区块树冠冲突/执行顺序（全窗口 13,782，橡木/白桦原木和树叶 6,179）。
6. **B1**：复跑完整 4096×4096 主世界与下界报告，更新全局数字。
7. **C4**：带 1.21.11 客户端 jar 运行 packet oracle，推进 layout-only 包迁移。
8. **C3/C5**：补齐剩余生物变体继承、结构内容与元系统互操作。
9. **E1/E2**：基于 profile 推进区块生成/发送与 AI/实体 tick 优化。
10. **E3/E4**：持续维护内存基线、PGO 与文档一致性门禁。

