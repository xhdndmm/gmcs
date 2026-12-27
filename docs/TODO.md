# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。

## 待完成

### 2.1 优先级路线图

#### P0：可玩性、稳定性与验证门禁

##### P0-1 CI 与回归门禁

- [~] Linux `go test -race -count=1 -timeout=20m ./...`：`030efee` 与
  本批最终代码各全量通过一次（2026-12-05，约 549 s / 338 s server 段）；
  仍待“同一提交连续两次”。

**验收**：同一提交连续两次 Linux race 全量通过；失败日志能直接定位到用例。

##### P0-2 真实客户端区块流式加载回归

- [!] 固定测试矩阵：`view_distance=2/6/10/16`，出生、直走、斜走、高速飞行、
      掉线重连、跨维度、死亡重生（需要可运行客户端）

- [~] 记录首次进入世界的 7×7 中心区块铺满时间：服务器侧指标已就绪
      （`ChunkFillSamples/LastNanos/MaxNanos`），可在 `gmcsload`/真实客户端
      登录后从 `/debug/metrics` 采样；本机尚未记录代表性数值

- [~] 记录连续移动时前方区块追平时间与最大空洞数：服务器侧指标已就绪
      （`ChunkStreamHoles*`、`ChunkStreamCatchUp*`），数值记录仍待

- [x] 验证区块边界处方块、光照、实体不闪烁、不重复、不丢失（2026-12-27）：新增 `TestChunkBoundaryBlockLightAndEntityConsistency` 覆盖跨区块火把光照传播与移除回落、实体跨边界移动不重复发送/不误移除，并顺带修复 `internal/world/light.go` 移除队列由 LIFO 改为 FIFO BFS 以消除火把/萤石移除后的残留光照。

**验收**：`view_distance=10` 下沿直线移动 512 格无可见空洞；断线重连不出现
永久空洞；区块队列与内存不持续增长。

##### P0-3 长时稳定性与故障恢复

- [ ] 2 小时以上单玩家/多玩家在线，含跑图、爆炸、容器、战斗、天气

- [~] 反复重连 100 次（2026-12-07）：10 轮 × 10 离线客户端、随机漫游 2 秒；
      空闲 35 秒后 goroutine 从基线 16 → 峰值 24 → 回落到 16，RSS
      336 MiB → 48 MiB，日志无 error/panic。未单独统计 fd 数量与实体表
      峰值，长时间 soak 仍未做。

- [~] 自动保存与手动 `/save-all` 并发时的一致性：新增
      `TestSaveAllWorldsConcurrent`（8 个并发保存 + 20 帧 tick）；
      各子系统锁与原子写路径已覆盖，race 检测依赖 Linux CI。

- [~] 观察 30s/2m/5m/15m 空闲释放阶段是否真正释放内存与句柄：阶段 1 的
      区块/运行时缓存释放与 RSS 回落已用 8 客户端 loopback 观测（约
      252 MiB → 109 MiB）；阶段 2–4 仍以定向测试（`TestIdleReleaseStages`）
      为准，未做长时间连续观测。

**验收**：2 小时 RSS 曲线无单调增长；强杀重启后无区块/玩家数据丢失；
异常 IO 不导致 panic 或静默丢档。

##### P0-4 性能回归与可观测性

- [~] P50/P95/P99 tick：`MetricsSnapshot` 已提供最近 1024 帧的
      P50/P95/P99（环形原子样本）；空世界测试与单玩家/10/20 玩家轻量会话
      矩阵已记录（`TestTickLatencyPlayerMatrix`，不含真实网络/客户端负载）。
      tick 循环已改为固定目标时刻追帧（落后 >2 s 重置），不再因
      `time.Ticker` 丢帧导致长期 TPS 下降（`TestAdvanceTickDeadline`/
      `TestTickLoopRunsAtConfiguredRate`）。

- [~] `MetricsSnapshot.ChunkQueue` 已汇总每玩家待发送区块队列，
      `ChunkCacheSize` 提供帧缓存条目数；`pprof_address` 启用时
      `/debug/metrics` 以 JSON 暴露快照（只绑回环）。区块帧压缩 CPU 时间
      已通过 `CompressCalls/Nanos/MaxNanos` 与分位数暴露。

**验收**：每个性能 PR 都有前后 benchmark；常见负载下 tick P99 不出现
秒级尖峰。

#### P1：原版世界生成完全对齐

##### P1-1 阶段 5 地物与树木逐方块收敛

- [~] **FeatureSorter/BeehiveDecorator 对拍修正（2026-12-06）**：
      FeatureSorter 仅在同一个 generation step 内连边；BeehiveDecorator 改为
      原版的日志/树叶最低层、EAST/SOUTH/WEST 候选、Util.shuffle 与
      south 朝向。单地物隔离（仅 `trees_birch_and_oak_leaf_litter`，count=1）
      残差已降到 5 个原木方块，说明装饰器/后续随机流仍是主要差异；
      历史完整森林窗口 **15,593 / 1,572,864**（16 区块；该数字为当时快照）。

- [~] 树木成功放置位置与随机数消费顺序对拍：2026-12-19 已按反编译对齐
      TreeFeature 采样顺序、isFree+vine、min_clipped_height、provider 逐次采样与
      Java HashSet 顺序；以下为历史实验记录。
      已按反编译修正直树干
      foliageHeight/radius 与 fancy offset 顺序（残差未变，providers 为常量）；
      暗橡/巨树/巨型丛林/弯曲/樱花/金合欢仍在 placeTrunk 前采样 offset，
      `treeFits` 仍用 air/leaves 而非原版 `isFree + vine` 语义，需逐类修正。
      单独替换 `treeFits` 为 isFree 会使森林残差 8,349→8,363、(7,36) 原木
      32→36，已回退；必须与候选位置/树干几何一起修正（WORLDGEN_AUDIT 10.3）。
      2026-12-07 已让树/装饰器读取 3×3 邻域，森林 8,349→8,216；(7,36)
      原木仍 32（WORLDGEN_AUDIT 10.4）。孤立单树 count=1 参考证明
      BlobFoliage 顶层四角都消耗 nextInt(2)；只在 radius=1 层启用四角规则后，
      完整森林降到 7,315、叶落降到 1,494，radius=2 层仍保留正方向角点规则，
      继续对拍装饰器随机流。

- [~] 跨区块树冠冲突顺序与 region feature 合并顺序对齐原版：
      固定 raster R0/R1/R2 与 8 种邻区升降顺序均无法复现官方并行 worker 的
      跨区块 feature 顺序；作为已知限制记录。2026-12-26 已把内层 placed_feature
      的 placement 链统一按原版逐位置递归执行（旧实现按 modifier 批量处理会
      改变随机消费顺序），并让树干/树冠谓词直接查询 #minecraft:replaceable_by_trees
      标签、移除 treeFits 对原木的错误放行、修正 cherry placeDirt 采样顺序；
      回归 `TestTreeReplaceableByTreesUsesOfficialTag`、
      `TestTreeFitsRejectsLogsAndAcceptsLeaves`。

- [~] `place_on_ground`、`attached_to_leaves`、`alter_ground`、`beehive`、
      `pale_moss`、`creaking_heart` 装饰器逐项对拍：已按反编译实现并加单测，
      仍缺独立官方逐装饰器参考快照。

- [ ] geode、iceberg、dripstone、sculk patch、root system、monster room、
      end spike 建立单地物参考（iceberg/sculk/root/monster room/end spike 仍待）

- [~] 矿石 `discard=0`（iron/copper/redstone）定位残差；海草/海带位置偏差；
      苔藓 patch 剩余一半；滴水石簇/树木/试炼密室尚未对齐。2026-12-26 已按
      反编译 `eys` 修正 visited 闭区间索引容量与“先标记 visited 再检查
      WorldGenRegion.ensureCanWrite”的顺序；2026-12-27 修复 `MonsterRoomFeature`
      无支撑边界墙误写圆石（改为 `minecraft:cave_air`）、非实心边界守卫改为
      `!isSolidBlock` 及地牢箱子 `facing` 朝向，并修复 `geodeWaterSource`
      将岩浆误判为水源（回归 `TestMonsterRoomUnsupportedBoundaryClearsToCaveAirAndOrientsChest`、
      `TestGeodeWaterSourceRejectsLava`）；本地冻结参考 `r.0.0.mca`（seed 4321，
      `0..7 × 0..7` 64 区块）残差从 `577` 降至 `572 / 6,291,456`（`chunk (7,1)`
      从 `6 → 1`），剩余以跨区块海带/海草/矿石/圆盘合并顺序为主。

- [~] `OCEAN_FLOOR_WG` 高度门槛导致的矿石/团块残差单独定位：2026-12-26
      修正 `GeneratedChunk` 增量高度图与 `RecalculateHeights` 使用官方
      `BlockState.blocksMotion` 谓词（此前把雪层/花草等计为地板），回归
      `TestOceanFloorHeightIgnoresNonBlocksMotionStates`；未取得官方参考世界复跑。

**验收**：森林 4×4 树方块参考为 0；单地物参考全部有记录；没有“类型已接入
但从未对拍”的地物。

##### P1-2 结构、jigsaw 与地形适配

- [~] jigsaw 连接展开顺序、`selection_priority`、池元素权重与失败重试：
      已按原版洗牌算法、目标 jigsaw selection priority、4 个旋转随机顺序
      与 placement priority 队列修正；目标池元素逐个尝试仍为近似。

- [ ] 结构片段包围盒与跨区块写入顺序对齐

- [~] 实现并验证 `Beardifier` 的 `ground_level_delta`：模板片段写入
      `groundLevelDelta=1`，Beardifier 单元测试通过；逐结构残差对拍仍待。

- [~] 展开结构片段的完整子盒，不再按整块近似：2026-12-26 专用生成器
      （矿洞/要塞）记录 fill 子盒并持久化 `beard_boxes`，片段 origin 修正为
      实际最小角；Beardifier 对每个子盒生成 rigid，池片段仅 projection=rigid
      参与，专用片段 ground_level_delta=0，stronghold 带入 terrain_adaptation
      `minecraft:bury`。回归 `TestStrongholdMineshaftBeardifierSubBoxes`；
      完整官方逐方块残差复跑仍待参考世界。

- [ ] 对比启用/禁用 Beardifier 的残差，确认每个结构家族都变好

- [~] 建立结构家族参考矩阵：村庄、矿洞、要塞、海底神殿、林地府邸、
      远古城市、试炼密室、堡垒遗迹、下界要塞、末地城、折跃门
      （`docs/STRUCTURE_MATRIX.md` 已含家族 vancmp 残差与
      `testdata/structure_reference_matrix.txt` 固定摘要矩阵）

**验收**：村庄 16 区块参考显著下降并最终为 0；每个结构家族至少有一个官方
参考；Beardifier 改动不再出现“启用后残差反而增大”。

##### P1-3 基础地形、雕刻器与远区边界

- [~] 历史 forceload 边界 **1,239 / 1,572,864** 来源与旧快照成因仍未确认；
      2026-12-19 新生成 4×4 窄窗口与 12×12 扩圈参考在 `-halo 0/1/3` 下均为
      **0 / 1,572,864**，当前不再用旧数字作为验收阻塞

- [ ] 用“非边界+新生成+未 tick”三层对照排除参考伪差

**验收**：主世界纯地形、三组雕刻器及远区边界的对应样本保持 0，继续扩展种子和范围。

#### P2：功能与协议完整性

##### P2-1 完整移动物理与载具

- [~] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接

- [~] 玩家移动细节：潜行边缘、梯子/藤蔓/脚手架、跳跃提升、飘浮、
      气泡柱上升豁免、游泳/滑翔/潜行/爬行 Pose 元数据、气泡柱服务端
      重力豁免已接入；爬行/潜行动态服务端碰撞盒（0.6/1.5）、姿态眼睛
      高度（1.62/1.27/0.4）与缓降重力已接入；激流弹射已接入；真实客户端
      爬行/游泳动画仍待。

- [~] 客户端预测回滚：传送确认窗口仍由 `teleportPending` 跟踪；骑乘/下马
      会清空移动速度、悬空累计与最近移动时钟；新增最近 16 个已接受位置的
      历史窗口，当前位置嵌入方块且无法 unstick 时回滚到最近可站立位置；
      真实客户端完整回滚窗口仍待。

- [~] 移动校验与反作弊阈值逐项对照原版：已有潜行边缘、悬空上升阈值、
      气泡柱/攀爬/漂浮豁免、1mm 浮点容差；逐状态阈值仍未对拍。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

##### P2-2 生物 AI、生成与状态效果

- [~] 90 种生物基础类型（`mobKindCount=90`；静态 ArmorStand/Mannequin 无 AI），
      已全部注册 Goal/Selector 或 Brain/Activity；完整原版行为对拍仍未完成

- [~] 生成循环对齐：区块选点、群系/光照/高度已有基础；主世界地表/洞穴
      敌对池与被动池已拆分；官方 `MobCategory`、和平难度清理、距离/随机
      despawn 已接入。per-chunk 密度、类别独立计时与结构专属刷怪已有
      `TestF46Spawn*` 验证；2026-12-24 结构专属刷怪改为按区块级片段包围盒
      （`StructureIntersectsChunk`）判定，测试平坦生成器保留回退采样。

- [~] 敌对/被动/水生/下界/末地生成配额与结构生成：主世界主要群系与五个
      下界群系的基础池已拆分；类别映射与模拟距离已接入，per-chunk 密度、
      per-category 计时与结构专属刷怪已由 `TestF46Spawn*` 验证；
      结构识别优先使用区块级片段包围盒，旧生成器回退特征方块扫描。

- [~] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退
      已接入；地面洞穴三维与完整门前路径覆盖仍待。

- [~] 状态效果包与客户端可见同步：Update/Remove Mob Effect 包已发送并有
      布局测试；真实客户端粒子/HUD 仍待。

- [~] 繁殖/成长/求偶/幼年变体目标选择：成年同类求偶、600 tick 求偶、
      6000 tick 冷却、幼年成长/喂食加速与 8 格同类成年跟随已接入
      （`TestBreedTwoCowsSpawnsBaby`、`TestFeedBabyCowSpeedsGrowth`、
      `TestBabyFollowsParent`、`TestBreedPartnerPriorityFilters`）；熊猫双基因
      继承、猪灵/疣猪兽幼年变体，以及 Axolotl 蓝色 1/1200 与父母随机、
      Mooshroom 红/棕 1/1024 翻转与父母随机、Llama 强度
      uniform(1..max)+3%+1 已实现并测试；2026-12-21 补齐 Cow/Pig/Chicken/
      Cat/Wolf/Rabbit/Parrot 变体生成/遗传/元数据/持久化与 Sheep 颜色
      （含染色、剪毛掉落对应羊毛、染料混合配方与繁殖继承）、Cat 的
      swamp_hut/满月 all_black 生成条件，以及逐物种目标来源优先级表
      （`aiTargetPriorityByKind` + `selectAITargetPlayer`）。

- [x] 坐骑/乘客/载具与 AI 的互斥和清理路径：死亡坐骑会在下一 Tick
      解除乘客、清零 `mountedVehicle` 并同步一次 Set Passengers；
      测试 `TestPigDeathDismountsRider`。2026-12-27 补齐双人船与双人骆驼并发断线/死亡清理竞态回归（`TestMultiPassengerVehicleAndMobDisconnectDeathRace`），确认乘客前移与 `mountedVehicle` 归零无竞态。

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

##### P2-3 方块、物品、容器与红石

- [~] 含水方块状态：waterlogged 状态查询/环境判定/桶取放与基础切换、
      桶填充/取出已接入；含水方块按水源参与流体 tick 的相邻源计数/水位重算/
      下落判定/流向与实体推动，破坏/放置经邻居更新联动（`TestFluid*`/
      `TestWaterlogged*`）。

- [~] 流体高度/水位/流动衰减完整化：含水方块按常量水源参与相邻源计数/
      水位/下落与流向；共享面遮挡改用碰撞形状近似 `canPassThroughWall`；
      `fluidSurfaceHeight` 含水方块为 8/9（上方流体 1.0），找坡不再穿过源；
      实体入水/推动/碰撞盒按流体顶面判定。新增 `TestC2FluidDecayAndSlopeMatrix`
      与 `TestC2LavaOverworldSpreadDecay` 覆盖水/岩浆（主世界/下界）
      delay/dropOff/slope 与实际等级衰减。2026-12-26 补齐 `tickFluid` 在
      水位重算后同 tick 继续 spread、LavaFluid 高度回升 1/4 概率 ×4 延迟、
      `fluidBlocksMotion`/无限水下方支撑改用官方 blocksMotion，回归
      `TestFluidTickContinuesSpreadAfterLevelUpdate`。仍缺：真实客户端水面
      视觉与下雨/细雪等外部更新。

- [~] 三叉戟附魔：忠诚（命中后返回并保留附魔/组件）、引雷（雷暴命中生成
      指定位置闪电）、穿刺（对 `sensitive_to_impaling` 目标每级 +2.5）、
      激流（水中/雨中释放沿视线弹射且不消耗三叉戟）已接入；
      新增 `channeled_lightning`、`shot_crossbow`、附魔台 `enchant_item`
      （物品谓词/levels 区间，`TestC2AdvEnchantItemTrigger`）与 `filled_bucket`
      （`TestC2AdvFilledBucketTrigger`）进度触发器；
      物品生命周期统计 `broken/picked_up/dropped` 与 custom_stats
      `leave_game/play_time/drop/enchant_item/mob_kills/player_kills/fish_caught/traded_with_villager/eat_cake_slice/sleep_in_bed/bell_ring/raid_trigger/raid_win`
      已接入并修复物品注册表统计 ID 解析
      （`TestStatsItemLifecycleBrokenPickedUpDropped`）；补齐
      三叉戟 throw/return/hit/hit_ground/riptide_1..3 音效（修复激流音效
      查询不存在条目）；盾牌格挡改为原版水平 yaw 点积（俯仰不参与）；
      横扫之刃已有附魔/无附魔/条件测试；弩已按原版两段式使用并建模
      `minecraft:charged_projectiles` 组件（ID 47，装填/发射/多重射击/
      玩家记录持久化测试 `TestC2Crossbow*`）；2026-12-23 补客户端可见
      音效/粒子网络回归（`TestClientVisibleFarmingAndFluidPackets` 等），
      真实客户端视觉仍待。

- [~] 农业：随机刻按模拟距离过滤、无玩家测试/预热路径保留；
      蜜蜂授粉/作物交互、骨粉/双格瓶子草已接入；新增
      `TestC2CropRandomTickAndBoneMealMatrix`（小麦/胡萝卜/马铃薯/甜菜）、
      `TestC2PitcherBoneMealUpdatesBothHalves`、`TestC2BeePollinatesTorchflowerAndCaps`；
      2026-12-23 增加骨粉 BlockUpdate/WorldEvent 1505/音效网络断言；
      真实客户端随机刻验证仍待。

- [~] 天气/炼药锅/细雪/粉雪锅/积雪：雨水/雪水炼药锅、粉雪炼药锅、
      细雪覆盖与天气同步已有实现和测试；积雪融化（方块光 > 11）、
      生物/玩家粉雪冻结（140 tick、每 40 tick 1 点、免疫标签/皮革护甲，
      Entity Data 索引 7 同步）、融化掉落雪球、`TicksFrozen` 重载持久化、
      逐格融化均已接入并有回归测试（`TestPlayerPowderSnowFreeze*`、
      `TestSnowLayerMeltDropsSnowballs`、`TestPlayerFrozenTicksSaveAndRestore`、
      `TestTrySnowMeltAtMeltsCoveredSnow`）；2026-12-23 增加天气 GameEvent、
      流体扩散 BlockUpdate 等客户端可见网络断言；仍缺真实客户端视觉验证。

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；方块交互不再
出现服务器与客户端碰撞形状不一致导致的回拉。

##### P2-4 协议、命令与客户端解码 oracle

**验收**：每个新增包都有编码/解码测试；oracle 覆盖率可统计；命令补全与
错误消息不使客户端崩溃。

#### P3：内容扩展与长期优化

##### P3-1 内容覆盖

- [~] 生物覆盖矩阵：上述实体已全部接入基础类型/注册表/刷怪/掉落/持久化；
      村民交易基础窗口/消耗/补货已接入，13 个职业 1–5 级经济表与升级解锁已接入；
      2026-12-23 补齐动态报价：附魔书随机附魔、制图师探索地图（创建并锁定
      MapItemSavedData）、牧师/箭矢药水组件与报价组件持久化
      （`TestVillagerDynamicOffersComponentsAndPersistence`）；
      坐下/肩上海盗鹦鹉（`TestParrotShoulder*`）、青蛙/美西螈/蝌蚪 AI、
      马/骆驼骑乘、驯服 flags 与 body 装备槽均已接入；仍待原版逐项 AI 行为对拍

- [~] 结构内容：海底神殿、林地府邸、远古城市、试炼密室、堡垒遗迹已有内容覆盖
      测试（`TestStructureFamilyContentCoverage`）；海底神殿/林地府邸布局仍为
      程序化/模板近似，缺官方逐方块参考；

- [~] 世界边界、旁观模式、难度锁定等边角行为：`/difficulty` 运行时切换、
      Change Difficulty 广播、难度锁定标志持久化（level.json/level.dat）已接入；
      `/worldborder get|set|add|center|damage|warning`、指定秒数线性收缩、
      边界包广播、每秒边界伤害和持久化已接入；旁观移动/交互/红石忽略已有测试；
      真实客户端收缩动画、旁观视觉与难度锁定界面仍待。

##### P3-2 性能与内存

- [x] 区块生成 region worker 与邻域缓存，减少重复 3×3 生成（2026-12-10 完成
      邻域复用；2026-12-26 完成持久化 regionWorkerPool 与同机 A/B 基准）：
      在 `internal/world/vanilla/region_worker.go` 实现有界持久化工作窃取池
      `regionWorkerPool`（上限 16、每 worker 复用温热 `Router` 会话、空闲 2s
      回收、防重入死锁 `inRegionWorker` 守卫）与批量区域入口 `GenerateRegion`，
      消除每区块 3 次临时起停 goroutine 池。2 核同机冷路径 A/B（`BenchmarkRegionWorkerAB`，
      2×2 主世界区块，`-count=3` 中位）：串行 1091.1ms → `SingleChunk_RegionPool`
      655.0ms（1.67×，−40.0%），`GenerateRegion_BatchPool` 853.3ms（−21.8%）。

- [x] 区块编码/压缩/发送零拷贝或缓冲复用（2026-12-26 完成真正零拷贝池化帧）：
      `internal/protocol/frame.go` 通过 10 字节头部预留 + 内嵌 `frameSliceWriter`
      原地压缩回填 VarInt 前缀消除压缩后负载拷贝，新增原子引用计数池化帧
      `PooledFrame` / `CompressPacketFramePooled`（60 KB 稳态 **0 allocs/op**）；
      服务端 `chunkPacketPooled`、`sessionOutput`、`writeChunkFrame`、`streamChunks`、
      `light_schedule.go` 与 `idle.go` 全链路按引用计数共享与归还，并补齐
      `chunkEncodePool` 扩容回写；`BenchmarkChunkPacketCacheHit` 保持 84.6ns / 0 allocs/op。

- [x] 实体 tick 与 AI 的分区/批处理（2026-12-10 完成批处理；2026-12-26 完成
      跨生物 AI 分区并行）：新增有界复用工作池 `aiWorkerPool` 与每工作协程
      4 槽区块缓存 `aiChunkReader` + 单锁列探针 `SurfaceColumnProbe` /
      `SurfaceTerrainProbe`，并行预计算目标感知 + 3D DDA 视线、环境碰撞盒/
      炼药锅、成年僵尸海龟蛋扫描与地面 A*（含 3D 洞穴回退），串行阶段按
      世代号采纳结果以保持 100% 确定性与 RNG 顺序。2 核实测（`-count=3`）：
      `BenchmarkMobAITick` 中位 293.4→230.5µs（−21.4%，15 allocs/op 零新增），
      128 僵尸跨区绕障 A* `BenchmarkMobAIParallelPathfinding` 从 299.7→66.8ms
      （4.48× 加速，分配 651.7→246.0 KB/op，−62.3%）。

- [x] 每玩家/每区块内存基线（2026-12-26 自动化完成）：`TestChunkStorageFootprint`
      锁定每区块 section 存储上限；新增 `TestPerPlayerMemoryBaselineAndGrowth`
      验证单会话结构体（12,592 B）、主发送队列（40,960 B）及 3 轮 × 8 玩家
      进退后的 GC 堆漂移（实测 +256 B，零明显泄漏）。

- [x] 高并发登录/传送/爆炸压力测试（2026-12-27 自动化回归补齐）：除 2026-12-08 的 20 玩家 30 秒混合压测（20/20 进入、攻击 408、死亡/重生 39、RSS 峰值约 614 MiB）外，新增 `TestHighConcurrencyLoginTeleportExplosionStress` 并发驱动多客户端握手登录、跨区块传送与爆炸风暴并验证无 panic/死锁且断连后会话归零；长时 soak 仍单独记录于 P0-3/E3。

##### P3-3 工程质量与文档

- [~] 清理代码中过期的“未实现”注释（以当前实现为准）：已修正三叉戟激流、铜随机氧化、PlayerInput/快捷栏等过期说明；其余以实际限制为准保留。

### 2.2 审计补充待办

#### 2.2.1 世界生成与群系

- [~] 远区 forceload 边界：历史 `1,239 / 1,572,864` 在 2026-12-19 新生成的
  4×4 窄窗口与 12×12 扩圈参考上均未复现（`-halo 0/1/3` 均为 **0**）；旧快照
  中具体成因仍未确认，保留为历史记录，不再作为当前阻塞。

- [~] 森林 4×4 树方块（`mcref128ns`，区块 7..10×36..39，无结构）：
      2026-12-19 B3 对齐后橡木/白桦原木+树叶 **7,165 / 1,572,864**
      （全树种 10,378；树干 537、树叶 6,762、distance 1,718/3,470）。
      历史 7,686（2026-12-09）、8,067、8,216、8,349 等为旧参考/快照；
      强制 fancy-oak count=1 为 0/98,304；单树隔离参考见 VANILLA_DIFF §2.3。
      剩余差异来自官方并行跨区块 feature 执行顺序与树冠冲突，尚未收敛到 0。

- [~] 村庄 16 区块（官方 1.21.11 隔离包，seed 4321，区块 -136..-133 ×
      73..76，`-features=false -carvers=false -ore-veins=false -structures=true`）：2026-12-21
      复跑 **2 / 1,572,864**。174 个片段的模板名、位置、BB 尺寸、rotation
      已与官方 NBT 全量一致（`TestVillageJigsawMatchesVanillaAllPieces`）。
      剩余 2 处均涉及 `flower_plain`，其中一处跨区块。

- [ ] 204 个 placed_feature：为 32 个 `[~]` 近似项建立单地物官方参考：
      `amethyst_geode`、`dripstone_cluster`、`large_dripstone`、
      `pointed_dripstone`、`end_spike`、`iceberg_blue`、`iceberg_packed`、
      `monster_room`、`monster_room_deep`、`rooted_azalea_tree`、
      `sculk_patch_deep_dark`，以及 `trees_badlands`/`trees_birch`/
      `trees_birch_and_oak_leaf_litter`/`trees_cherry`/`trees_flower_forest`/
      `trees_grove`/`trees_jungle`/`trees_mangrove`/`trees_meadow`/
      `trees_old_growth_pine_taiga`/`trees_old_growth_spruce_taiga`/
      `trees_plains`/`trees_savanna`/`trees_snowy`/`trees_sparse_jungle`/
      `trees_swamp`/`trees_taiga`/`trees_water`/`trees_windswept_forest`/
      `trees_windswept_hills`/`trees_windswept_savanna`。

- [ ] **矿石/大团块残差的下一步（2026-12-14 定位）**：`clay/gravel/iron ->
      tuff`、`coal_ore -> andesite|granite|diorite` 都是“后放地物盖掉前者”
      的下游现象；`tuff/clay/andesite/...` 总量与官方只差 1%~3%。由于
      `discard>0` 的矿石随机消耗次数取决于矿脉碰到的方块，剩余相位差与
      size 64 大团块的形状/跨区块写入顺序耦合。`-region-features=false` 会使
      矿石残差放大 7 倍，说明合并方向正确、**顺序**未对齐。详见
      `docs/VANILLA_DIFF_128.md` §8.6。

- [~] 远古城市逐方块对齐：2026-12-27 实测 `TestStructureFamilyVanillaJigsawPieces`
      （`ancient_city` 88/88、`trial_chambers` 273/273、`bastion_remnant` 81/81）
      全部通过，起点锚定与全部 88 个 jigsaw 片段位置/旋转/BB 已与官方 NBT
      100% 一致；完整区域逐方块对拍仍待官方参考世界。

- [ ] 34 个结构官方逐结构/逐方块参考矩阵：当前本地参考矩阵已建立，官方逐方块
      对照仍待（`[x]` 官方结构数为 0）：`ancient_city`、
      `bastion_remnant`、`buried_treasure`、`desert_pyramid`、`end_city`、
      `fortress`、`igloo`、`jungle_pyramid`、`mansion`、`mineshaft`、
      `mineshaft_mesa`、`monument`、`nether_fossil`、`ocean_ruin_cold`、
      `ocean_ruin_warm`、`pillager_outpost`、`ruined_portal*`（7 变体）、
      `shipwreck`、`shipwreck_beached`、`stronghold`、`swamp_hut`、
      `trail_ruins`、`trial_chambers`、`village_*`（5 变体）。当前
      `[x]` 结构数为 0。

- [ ] 结构专项：起点模板/旋转、jigsaw 连接顺序与权重、`selection_priority`、
      起点高度投影、片段子盒、processor、模板方块实体、战利品表、刷怪笼、
      告示牌、`Beardifier.ground_level_delta`。

- [~] 群系审计：数据完整性审计已通过；官方逐方块地表/温度降水边界与
      群系专属生成表/权重/类别上限模拟对拍仍待。

- [~] 维度审计（下界）：气候排序/群系、old_blended_noise 与 SHIFT 的
      legacy 随机流、below_top、模糊群系已修正；8×8 基础地形为
      `0 / 2,097,152`，`(8,64,0)` 与官方 basalt_deltas 对齐；但 8×8
      完整地物+结构已从 `426,635` 降至 `399,359 / 2,097,152`（修正
      ReplaceBlobs 曼哈顿球、DeltaFeature rim 水平偏移与 BasaltColumns
      随机列采样）；历史 128×128 数字 `1,213,725 / 2,097,152` 需按最新
      代码复跑；要塞逐段模板、堡垒 processor、废弃传送门变体仍待。

- [~] 紫颂植物：随机刻向上生长/水平分枝、成熟 age=5、植物六向连接状态、
      破坏连通结构与紫颂果/花掉落已接入；客户端视觉仍待。

- [~] 维度审计（末地）：EndIsland 种子、legacy blended noise、黑曜石柱
      已修正；8×8 基础地形与完整地物+结构（官方参考 seed 4321）均为
      `0 / 2,097,152`。历史 128×128 数字 `183,050 / 2,097,152` 未按
      最新代码复跑；龙路径点 AI、末地城逐方块、潜影贝弹射物、水晶光束
      视觉与真实客户端仍待。

- [~] 128×128 区块参考：2026-12-13 已完成 **16,384 个区块**全量生成与
      逐方块比较（缺失 0）。完整默认世界（结构/地物/雕刻器/矿脉）
      `19,712,962 / 1,610,612,736`（1.2239%）；无结构参考
      `15,336,072 / 1,610,612,736`（0.9522%）。目标 ≤500 尚未达到；
      详见 `docs/VANILLA_DIFF_128.md`，差异集中在矿脉、滴水石/晶洞、
      树木跨区块顺序、结构与含水层。

- [ ] 真实客户端区块边界、群系颜色/雾/天气、光照与结构视觉验证。

#### 2.2.2 方块、物品、容器与红石

- [~] 不把 1,166 个方块统称为完成；主世界方块审计表已建立，见
      历史方块审计记录；普通方块、台阶/
      楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、
      TNT/火焰、装饰方块）。

- [~] 流体 `level 1/9` 高度：`FlowingFluid.getHeight` 的“上方同种流体返回 1.0”
      已用于实体水流推动（`fluidSurfaceHeight`，测试
      `TestFluidSurfaceHeightAboveWater`）；含水方块已作为水源参与流向/推动/
      海水判定/相邻源计数/水位重算/岩浆凝固（`fluidInfoForFlow`，测试
      `TestFluidInfoForFlowWaterlogged`/`TestWaterloggedCountsAsSource`/
      `TestWaterloggedSourceRaisesAdjacentLevel`）；实体入水判定
      （掉落物/玩家/生物/环境盒）已按碰撞盒与流体顶面相交
      （`fluidHeightForBox`/`boxInWater`，测试 `TestFeetInWater*` 等），
      方块碰撞仍按方块重叠。
      `block_waterlogged_generated.go` 用全量 bitset 与 dry/wet 配对表识别
      10,488 个含水状态；水中放置任意 waterloggable 方块保留
      waterlogged=true，破坏含水方块恢复水源。

- [x] 落方块：沙/红沙/砂砾/混凝土粉末/铁砧/龙蛋在放置到空中或上方方块被破坏时会转成
      `falling_block` 实体并落地/入水结算；已持久化方块/位置/速度/年龄/受伤参数、加入实体跟踪，
      支撑移除时沿同列向上传播；空气方块更新统一触发上方重力方块。铁砧落地伤害与
      概率损坏（anvil→chipped→damaged→破碎不掉落，保留 facing）已接入并覆盖
      `TestFallingAnvilDegradeChanceFormula`、`TestFallingAnvilDegradeStatePreservesFacing`；
      2026-12-26 按原版 `FallingBlock.isFree` 支持空气/火/液体/#replaceable 穿过，
      沙/砂砾/铁砧/龙蛋可穿水落底，混凝土只在接触水时凝固、不再因岩浆凝固，
      并覆盖落地相邻水固化；回归 `TestFallingSandAndDragonEggPassThroughWater`、
      `TestFallingConcreteDoesNotHardenOnLava`。2026-12-27 补齐落方块起落/落地与坠落石钟乳
      触发 `refreshPaintingsAt` 联动画实体脱落，并验证长石钟乳按 `max(6, length)` 设置
      `hurtEntities`/`FallDamagePerDistance`（`TestFallingBlockAndPaintingInteractionAndStalactiteLength`）。

- [~] 甘蔗：支撑/邻水放置校验、随机刻 age 增长、三格高度限制、骨粉
      追加顶格、水源被移除后的整列掉落（`TestSugarCaneLosesWater`）
      已接入；2026-12-26 按原版修正水必须在支撑方块同层（y-1）且下方为
      #dirt/#sand/甘蔗，回归 `TestSugarCaneWaterMustBeAdjacentToSupport`；
      掉落表/客户端视觉仍待。

- [~] 脚手架：下方完整支撑/下方脚手架/水平相邻脚手架放置校验、放置时
  `distance`/`bottom`/`waterlogged` 计算、放置后邻居距离传播，以及支撑
  被移除后的整链掉落已完成；`minecraft:climbable` 标签下的持续上升与
  支撑移除均有回归测试。2026-12-26 修正 `bottom=distance>0 且下方不是
  脚手架`、支撑判定用 `isFaceSturdy(UP)`（顶半砖等），waterlogged 仅
  目标格为水源时成立，回归 `TestScaffoldingBottomAndSturdySupport`。洞穴藤蔓（上方同族/完整底面支撑）与大滴水叶/茎
  （下方 big_dripleaf/big_dripleaf_stem/big_dripleaf_placeable，茎另需上方
  茎/叶片）的支撑移除链已按反编译补齐（`TestCaveVinesDropWhenCeilingRemoved`、
  `TestCaveVinesKeepWhenSturdySlabAbove`、`TestBigDripleafChainDropsWhenGroundRemoved`、
  `TestBigDripleafStemsDropWhenLeafRemoved`）。滴水石锥支撑判定与坠落石钟乳也已接入：
  石笋支撑失效 1 tick 后破坏掉落，石钟乳支撑失效 2 tick 后转 falling_block（tip 带
  hurtEntities），落地 canSurvive 失败则掉落物品（`TestPointedDripstoneStalagmiteDropsWhenSupportRemoved`、
  `TestPointedDripstoneStalactiteFallsWhenSupportRemoved`、`TestFallingStalactiteDamageUsesHurtFields`）。
  滴水石锥厚度重算（tip/frustum/middle/base/tip_merge）、随机刻生长/合并、放置
  朝向与水中 waterlogged、高速弹射物破坏也已按反编译接入；回归：
  `TestPointedDripstoneThicknessCalculation`、`TestPointedDripstoneThicknessUpdatesOnNeighborChange`、
  `TestPointedDripstoneGrowthMergesAndGrows`、`TestPointedDripstonePlacementStateAndWaterlogged`、
  `TestPointedDripstoneBrokenByFastProjectile`；真实客户端视觉仍待。

- [~] 炼药锅滴水：已改为原版两阶段（found cauldron 后广播 1504 并调度
  50 + (tipY - cauldronY) tick 的炼药锅方块计划刻，到期重新验证锥尖/水源后
  增加水位；满锅仍调度但不改状态）。回归：`TestFillCauldronFromDripstoneRaisesLevel`、
  `TestCauldronDripRevalidatesAtScheduledTick`；真实客户端粒子/音效仍未验证。

- [x] 方块实体/物品组件持久化：自定义名、耐久、铁砧惩罚、附魔、纹饰、药水与
      已解析的原始组件随 players.json/entities.json/区块负载保存；`container`
      组件（潜影盒破坏保留内容至物品组件、放置还原方块内容，`takeShulkerBoxContents`/
      `restoreShulkerBoxContents`）与收纳袋 `bundle_contents` 存取 UI、
      `charged_projectiles` 弩装填组件均已接入并测试（`TestC2Crossbow*`）。

- [ ] 真实客户端放置、破坏、光照和红石行为验证。

#### 2.2.3 生物（友好/敌对/中立）

- [~] 敌对：攻击者记忆/仇恨优先级、僵尸攻击村民与傀儡、唤魔者召唤冷却、
      凋灵半血召唤凋灵骷髅、劫掠兽咆哮伤害/击退已接入；凋灵破坏方块
      （`TestWitherBreaksNearbyBlocks`）、潜影贝可见弹射物与漂浮
      （`TestShulkerBulletLevitation`）已接入；监守者/旋风人/猪灵仍为简化，
      末影龙路径点/阶段细节持续按前文回归测试对拍。

- [~] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`）；仍需所有生物间目标选择器的逐项对拍。

- [~] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；水下呼吸（生物无氧气模型）与状态效果粒子逐项验证仍待。

- [~] 自然生成：按怪物/被动/水生/飞行的类别上限与模拟距离跳过远处 AI 已接入；
      per-chunk 密度、类别独立刷怪配额与真实客户端验证仍待。

- [~] 寻路：八邻接对角移动、切角阻挡、三维水体 A*、村民木门开关与
      路径失败直线回退已接入；地面 3D 洞穴/飞行避障与完整跳跃代价仍待。

#### 2.2.4 非生物实体

- [x] 雪球/鸡蛋/光灵箭/末影之眼投掷已接入（消耗、视线轨迹、雪球对烈焰人 3 点伤害、
      鸡蛋 1/8 概率孵化幼年鸡；测试 `TestThrowSnowballConsumesAndSpawnsProjectile`、
      `TestSnowballOnlyDamagesBlaze`、`TestHatchEggSpawnsBabyChickens`）；
      光灵箭使用 `spectral_arrow` 实体/物品，命中生物/玩家施加 200 tick
      发光（`TestSpectralArrowAppliesGlowing`），发射器也生成光灵箭
      （`TestDispenserSpectralArrow`）；2026-12-27 末影之眼已接入真实 `minecraft:eye_of_ender` 飞行实体（80 tick 朝要塞引导轨迹、`EntityPositionSync` 同步、80% 掉落 / 20% 碎裂与 2003 粒子音效，`TestEyeOfEnderSpawnsFliesAndDropsOrShatters`）。

- [x] 潜影贝弹射物（`shulker_bullet.go`）、旋风风弹（箭矢 `WindCharge`
      路径）与末影龙火球（`dragon_fireball` 投射物、命中不破坏方块并生成原版
      `area_effect_cloud` 龙息区域云，`TestDragonFireballHitCreatesBreathCloud`）均已接入。

- [~] 钓鱼浮标（`fishing_bobber`）与钓鱼战利品：抛竿/收杆、浮标落水、
      100–599 tick 等待、20–80 tick 靠近与 20–40 tick 咬钩窗口、
      鱼/垃圾/宝藏三类战利品（原版 85/10/5 quality 权重）、经验球、
      鱼竿耐久、鱼饵/海之眷顾等级与钩住掉落物/生物/玩家已接入
      （`fishing.go`，测试 `TestFishing*`）；open_water 已按 1.21.11
      要求检查 5×5×4 水源与空碰撞形状（流动水和 waterlogged 固体不算）；
      雨量等待修正（`TestFishingWaitDecreasesFasterInRain`）、鱼群靠近粒子
      （`TestF45FxFishingSplashParticles` 与靠近阶段粒子路径）、宝藏随机附魔
      （`TestFishingTreasureEnchanted`、`TestF36FoodFishingBookEnchantLevels`）
      与收杆耐久分档（`TestFishingJunkDamage`/`TestFishingRodBreaksAfterReel`）
      均已接入；浮标漂浮阶段已补水流漂移/气泡柱，船水面已接水流推动，
      爆炸会摧毁船/矿车并 Set Passengers 清空，烟花按 hasEffects 组件过滤伤害并
      携带完整组件与随机寿命（2026-12-24）；真实客户端逐帧粒子轨迹仍待。

- [~] 尖牙实体 `evoker_fangs` 已接入（5 颗等距尖牙、20 tick 预警、
      6 点伤害、玩家/生物与召唤者跳过、测试 `TestEvokerFangs`/
      `TestEvokerFangsDamageMobs`）；不祥物品生成器
      `ominous_item_spawner` 已接入（倒计时后掉落物品，由试炼刷怪笼/宝库的
      不祥路径生成，测试 `TestOminousItemSpawner*`）。

- [x] 试炼密室垂直切片：`trial_spawner`（右键激活、1–3 只生物、清空冷却、
      不祥模式奖励、破坏清理、持久化与 `trial_spawner_state` 同步，测试 `TestTrialSpawner*`）、`vault`（试炼钥匙
      消耗、延迟弹出一份战利品、普通/不祥区分、按玩家 UUID 持久化与 `vault_state` 同步、破坏清理，测试
      `TestVault*`）与袭击系统（钟+不祥之兆触发、3 波 pillager/
      vindicator/ravager、清波胜利、离场/死亡失败、`BossEvent` 血条、袭击队长不祥旗帜头戴装备、
      劫掠兽 `mobGriefing` 破坏 `#minecraft:leaves` 及 `raids.json` 跨重启持久化与袭击者 UUID 重绑定，
      测试 `TestRaid*`、`TestRavagerBreaksLeavesWhenMobGriefingEnabled`、`TestActiveRaidPersistenceAndRaiderUUIDRebinding`）均已接入。

- [~] 显示/交互实体：`text_display`/`item_display`/`block_display` 已接入
      官方 1.21.11 元数据索引、完整变换/插值字段、`/summon`、`@e`、
      `/data get|merge|remove`、`/kill`、实体跟踪与 entities.json 持久化；
      测试 `TestDisplayMetadataLayout`、`TestDisplaySummonDataAndPersistence`、
      `TestDisplayEntitySummonDataGetAndKill`、
      `TestDisplayEntityTrackingLifecycle`、`TestIdleReleaseClearsAndReloadsDisplays`。
      `marker` 也已接入生成/跟踪/持久化；`interaction` 已接入生成、
      宽度/高度/response、攻击/交互记录、`/data`、跟踪与持久化；
      `mannequin` 已接入官方 hidden_layers/main_hand/pose/immovable/
      description 元数据与 entities.json 持久化，并支持对应的 `/data` 字段；
      攻击动作按非 LivingEntity 处理，不进入生命/掉落路径；profile 皮肤
      name/UUID/properties 列表或 map、`/data` 和 entities.json 持久化已接入
      （属性最多 16 项并按官方字符串长度上限校验），真实客户端视觉仍待验证。

- [~] 区域效果云已以独立 `minecraft:area_effect_cloud` 下发 Add Entity、
      半径/等待/粒子元数据，支持等待结束同步、持久化与玻璃瓶采集；粒子选项
      2026-12-27 已支持自定义 `custom_particle`/`Particle`（无负载粒子、`entity_effect`/`tinted_leaves` ARGB、`dust` RGB+scale、`dragon_breath`/`spell`/`instant_effect` power）的元数据编码与 `entities.json` 持久化（`TestAreaEffectCloudCustomParticlesAndPersistence`）；真实客户端视觉仍待。
      船/矿车攻击移除已接入（`tryAttackVehicle` 会卸下乘客、掉落载具与库存）；
      完整载具物理仍待。

#### 2.2.5 协议、命令、网络与代码标记

- [x] `/tellraw <目标> <JSON>`：支持 text/translate/color/格式布尔/font/
      insertion/keybind/type/shadow_color（ARGB 整数或 `[r,g,b,a]` 数组）/extra/with、
      服务端动态解析 `score`（含 `"*"` 按接收者解析）与 `selector`（含自定义 `separator`），
      `click_event` 全量 action + custom，以及 `hover_event` show_text/show_entity/show_item
      （含嵌套 `components` NBT 复合标签；`TestTellrawCommand`、`TestTellrawExtendedComponentsAndDynamicResolution`）。

- [x] `/data get|merge|modify|remove`：实体 Tags/Health/FoodLevel/Saturation/
      Pos/Rotation 与方块容器 `Items`/`LootTable` 路径已接入
      （`TestDataMutationTagsAndHealth`、`TestDataBlockMutation`）；
      `prepend`/`insert`/`from` 已接入 `TestDataModifyTagsPrependInsertAndFrom`；
      Inventory/Items 列表语义按原版 loadAllItems 实现，更多实体 NBT 字段与
      通用嵌套路径已接入（`TestDataBlockItemsPrependInsert`、
      `TestDataInventoryPrependInsert`、`TestDataExtraEntityFields`、
      `TestDataNestedEntityGenericPaths`）；`/data get` 支持嵌套 Compound、数组下标与缩放系数；
      2026-12-27 补齐 `/data get|merge|modify|remove storage <id>` 及 `from storage` 来源与
      `data_storage.json` 跨重启持久化（`TestDataStorageGetMergeModifyRemoveAndPersistence`）；
      `/summon` 支持常用复合 NBT（含引号/逗号与显示实体/Mannequin 字段）。

- [~] 服务端消息签名链/确认窗口已有测试；2026-12-21 实现 Mojang 会话公钥
      KeySignature 验证（配置服务公钥后生效）与单元测试；自动拉取公钥、
      在线客户端对测与命令参数签名仍未校验。

- [~] 代码标记快照（2026-12-13，HEAD `12b06e8`）：
      `git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 为
      **71/1167** 个 Go 文件，其中非测试 **58** 个、测试 **13** 个。
      测试文件里的标记大多来自覆盖审计说明，不等于功能缺口；非测试文件也需
      区分“真缺口/保守错误分支/过期注释”。该数字是快照，不是完成率。

##### 文件级未完成标记（当前 HEAD 快照）

| 文件 | 标记行 | 当前判断 |
| --- | ---: | --- |
| `internal/server/commands_data_mutate.go` | 12 | 实体 Tags 与 Inventory/Items 已支持 `prepend/insert/from` 且列表语义按原版 loadAllItems；通用嵌套路径与刷怪笼（`Delay`/`MinSpawnDelay`/`MaxSpawnDelay`/`SpawnData`/`SpawnData.entity(.id)`）/末地折跃门（`ExactTeleport`/`exit_portal`）方块实体字段已支持（`TestDataBlockSpawnerAndEndGatewayFields`）；任意未识别 NBT 字段、部分方块实体/物品/Mannequin/ArmorStand 字段仍明确拒绝 |
| `internal/server/entity.go` | 4 | GameEvent.EAT 已接入（玩家进食/饮用与熊猫吃竹子）；部分动画/客户端行为仍为近似 |
| `internal/server/containers_part2.go` | 3 | `slotPicker/slotPlacer/slotLimiter` 的 nil 回退说明，属接口注释，不是独立功能缺口 |
| `internal/world/vanilla/density.go` | 3 | 未实现密度节点会 panic；属真实缺口，错误路径保守 |
| `internal/protocol/serverbound_f39c2s.go` | 0 | 已实现 Tag Query Response（clientbound `0x79` / `EncodeTagQueryResponse`）并接入 `Query Block NBT`（`0x01`）与 `Query Entity NBT`（`0x18`），覆盖 `TestNBTQueryBlockAndEntityResponse` |
| `internal/server/commands_entities.go` | 2 | 非玩家实体跨维度传送与 `/execute as` 非玩家 actor（`@s` 与 `@s[...]` 选项解析）已支持；其余复杂 NBT 路径仍按明确拒绝项处理 |
| `internal/server/loot.go` | 2 | 未知战利品条件/函数保守跳过，避免伪造成功 |
| `internal/server/mining.go` | 2 | 潮涌能量通过潮涌能量/水下呼吸/夜视/急迫效果与挖掘速度已实测（`TestF21ConduitPowerGameplayEffects`）；剩余标记为注释偏差 |
| `internal/server/sculk.go` | 2 | 部分 sculk 振动/扩散仍为近似 |
| `internal/server/session_part3.go` | 1 | 聊天命令参数签名未校验；2026-12-27 已补齐工作台/末影箱/切石机/锻造台/铁砧/砂轮机/附魔台/织布机/制图台专用窗口的收纳袋选中槽位映射（`TestBundleSelectionInSpecializedWindows`） |
| `internal/server/tellraw.go` | 0 | 已补齐 1.21.11 `nbt` 文本组件（`storage`/`entity`/`block` + `interpret`/`separator`/`source`）编码与服务端展开，覆盖 `TestTellrawNBTComponentEncoding` 与 `TestTellrawNBTResolutionStorageEntityAndBlock` |
| `internal/world/vanilla/features.go` | 2 | 未知/不支持地物类型标记 unsupported，保持 feature index |
| `internal/world/vanilla/noise.go` | 2 | 正八度 Perlin 噪声显式 panic，属真实缺口 |
| `tools/genregistries/recipes.go` | 2 | 生成器仍有近似/待补字段 |
| `tools/genregistries/shapes.go` | 2 | 少数装饰方块碰撞盒生成近似 |

#### 2.2.7 工程质量与文档

- [~] 清理代码中过期的“未实现”注释：已修正活塞动画、漏斗矿车、载具攻击、
  随机刻、投掷物等；审计表中剩余条目多为真实限制，仍需逐项甄别。

### 2.3 下一批 10 个可执行任务

- [~] 整理 forceload 边界 1,239 差异：2026-12-19 新参考为 0；保留旧快照
   成因记录，不作为当前阻塞。

- [ ] 真实客户端流送矩阵脚本化，至少覆盖 view_distance 10 直走。

- [ ] 2 小时 soak 测试并记录 RSS/goroutine/fd 曲线。

### 2.4 世界生成待办

- [ ] **原版区块生成器移植残余**：
  - [~] 区块 (0,0) 之外验证：远区内部区块基础地形 0 差异；forceload 边界少数区块仍有约 1,239 方块差异，尚未逐项定位。
  - [~] 雕刻器逐方块对比：cave/canyon/cave_extra 单类参考已对齐，多类交互残差尚未收敛。
  - [~] 结构运行时：仍缺 Beardifier 密度阶段精确偏移、地下结构覆盖面与 carver 多类交互残差。
  - [x] 末地城基础拼装与末影龙/折跃门持久化：2026-12-27 已在 `level.json` 持久化 `dragon_fight`（`TestDragonFightStatePersistenceAndFirstKillFlag`）并补齐 `level.dat` `Data.DragonFight`（`DragonKilled`/`PreviouslyKilled`/`Gateways` 兼容 `TagIntArray`/`TagList` 且保留未知原版字段）双向映射（`TestVanillaLevelDatDragonFightAndGatewaysRoundTrip`）。
  - [~] 地物与结构逐方块对齐：森林/村庄等完整参考残差未收敛；树木树冠/成功位置/region 合并顺序、结构起点模板与 bell 位置、模板材料、跨区块 FeaturePool 写入仍待；geode/iceberg/end spike/monster room/root system/折跃门外岛结构等仍待逐方块对拍验证。
  - [ ] 真实客户端渲染与数小时级运行验证。
- [~] 完整移动物理：真实客户端手感/动画仍待外部验证。
- [~] 其他配方类型：配方结果组件目前只接受 `minecraft:suspicious_stew_effects`，其他结果组件仍跳过。
- [~] 更多生物：2026-12-26 已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`）；其余特殊生物行为按各自条目继续收敛。
- [ ] 真实网络环境的负载与长时间稳定性测试（工具与单机 loopback 基线已有，见 PERFORMANCE.md）。

### 2.5 阶段 A–E 未完成项

##### 阶段 A：PR #75 合并与验证门禁（P0）

###### A1. 主仓库 PR #75 收尾

- [!] 跟踪 `xhdndmm/gmcs` PR #75 的 `checks`、`unit`、`race` 分片结果。

- [!] 若 CI 失败：按失败包/测试名使用 `scripts/rerun-tests.py` 区分 persistent 与 flaky；
      persistent 失败必须修复并推送到 `fork/main`。

###### A2. 同一提交连续两次 Linux race 全量通过

- [~] 2026-12-20 本地 Linux（i7-12700F/20 逻辑核，Go 1.27.5）已执行一次
      `go test -race -count=1 -timeout=20m ./...` 全量通过（0 data race；
      server 993.7s、world 27.5s、vanilla 311.2s）；连续第二次与 CI 记录仍待。

- [ ] 在 Linux CI 上对同一提交执行 `go test -race -count=1 -timeout=20m ./...`，连续两次全绿。

- [ ] 记录两次耗时与最慢分组，写入 `docs/PERFORMANCE.md` / CI 记录。

- [ ] 若出现失败：先定位是否为数据竞争、句柄泄漏或测试时钟 flake；
      修复后补 regression test。

###### A4. 区块流送服务端指标

- [ ] 真实客户端视觉/操作手感仍标记外部人工验证阻塞，不伪造结论。

###### A5. 长时稳定性与资源释放

- [ ] 2 小时以上单玩家/多玩家 soak：跑图、爆炸、容器、战斗、天气、重连。
      （2026-12-22 已跑 30 秒短时 soak，仅作冒烟数据，不能替代长期结论。）

- [ ] 验证空闲释放阶段 30s/2m/5m/15m 的真实内存/句柄回落。
      （2026-12-22 已观测阶段 1：空闲约 35s 触发 stage=1，RSS 244→79 MiB、
      goroutine 22→18、fd 189，Players/LoadedChunks/ChunkQueue/Cache 归零；
      阶段 2/3/4 的 2m/5m/15m 真实回落仍未观测，仅由注入延迟的单测覆盖。）

###### A6. 性能可观测性与基线补全

- [ ] 每次重要改动写前后 benchmark，不以“应该更快”作为论据。

##### 阶段 B：原版世界生成完全对齐（P1）

###### B1. 完整下界与全局残差复跑

- [ ] 用最新代码在官方 1.21.11 参考世界复跑完整 4096×4096 报告：
      - 记录种子、数据包、范围、vancmp 参数
      - 分别记录有结构/无结构、full/ns

- [ ] 与旧报告对比，确认 `nether_exact`、`fortress_exact`、化石等修复后的真实全局数字。

- [ ] 未复跑前不得引用新全局数值；更新 `docs/TODO_ARCHIVE.md` 与 `docs/TODO.md`。

- [ ] 确认跨区块并发写入顺序残差是否仍存在，并记录可解释范围。

###### B2. forceload 边界残差

- [x] 历史 `1,239 / 1,572,864` 来源与旧快照成因已确认并结项：新生成 1.21.11
      参考（非边界 + 未 tick）在 4×4 与 12×12 窗口 `-halo 0/1/3` 均为 `0`；
      旧快照残差由原版 `/forceload` 边界区块处于 `FEATURES` 之前未完成相邻区块
      特征回写及已执行流体刻导致。

###### B3. 森林树方块残差收敛

- [x] 对齐跨区块树冠冲突顺序与 region feature 合并顺序：已验证 8 种 raster
      邻区顺序及 R0–R4；官方参考由并行 worldgen worker 生成，跨区块树冠冲突
      属非确定性并发顺序，主世界固定 R2（`forest_4x4` `14,035`）、下界启用
      确定性 R4（`nether_8x8` `121,239 → 82,379`，−32.1%）。

- [x] 装饰器逐项对拍：9 类树装饰器按 1.21.11 反编译逐项实现并通过单测/黄金
      基准验证；12 窗口全局残差自 `297,658` 降至 **`147,737 / 49,479,680`（−50.37%）**。

###### B4. 结构 jigsaw 与碰撞语义

- [x] 补齐全部缺失/近似结构精确 1.21.11 反编译实现并对齐共享随机流与 Beardifier：
      `stronghold_exact.go`、`mineshaft_exact.go`、`scattered_exact.go`
      （`desert_pyramid`/`jungle_pyramid`/`swamp_hut`）、`structures_missing.go`
      （`igloo`/`ocean_ruin_cold`/`ocean_ruin_warm`），以及 `computeRefined2OnChunk`
      对 bearded 区块的地形传递。所有主要结构达成 **0 结构残差**：
      `stronghold` `92,827 → 4,522`（−95.1%）、`mineshaft` `39,434 → 32,154`、
      `desert_pyramid` `4,932 → 699`（−85.8%）、`jungle_pyramid` `16,664 → 11,868`、
      `swamp_hut` `643`、`igloo` `480 → 13`（−97.3%）、`ocean_ruin_cold` `2,448 → 155`（−93.7%）、
      `ocean_ruin_warm` `1,653 → 107`（−93.5%）。

###### B5. 基础地形、雕刻器与单地物参考

- [x] 修复海草/海带动态 `OCEAN_FLOOR` 高度图（`overworld_12x12` `3,135 → 1,162`，−62.9%）、
      `dripstone_cluster` `ClampedNormalFloat` 参数顺序与 split 偏移（`desert_pyramid`
      −895 差异）、下界 `count_on_every_layer` `MOTION_BLOCKING` + `nfBlockAt` 与 R4
      （`nether_8x8` `121,239 → 82,379`）；`end_8x8` 维持 `0 / 4,194,304`。

- [x] 固化 1.21.11 官方参考世界与 12 窗口 `vancmp` 对拍脚本：`scripts/gen-b5-reference.sh`。

##### 阶段 C：玩法与协议完整性（P2）

###### C3. 生物生成、状态效果与 AI 残余

- [ ] 真实客户端粒子/HUD/视觉验证（需外部客户端，本轮未运行）。

- [ ] 阶段 D 的 AI 残余项按 D1–D5 独立推进（不进 C 阶段验收）。

###### C4. 协议、命令与 oracle

- [~] 会话公钥的 Mojang KeySignature 验证与在线客户端对测：已实现
      SHA1withRSA 负载（UUID + expiresAt + DER 公钥）验证与可注入的
      `Server.chatServicesKeys`，无效签名会被拒绝；回归
      `TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`。
      在线模式且使用默认 Mojang 会话服务器时，启动后台拉取
      api.minecraftservices.com/publickeys 的 playerCertificateKeys（失败只
      记录日志并暂不校验；`TestFetchMojangPlayerCertificateKeys` 覆盖解析）；
      剩余：正版客户端在线对测（需正版客户端）。

##### 阶段 D：AI 残余收口（P2 并行）

###### D5. legacy 清理与回归冻结

- [~] 同步桌面 `todo-ai.md` 与 `docs/todo-ai.md`：仓库内 `docs/todo-ai.md`
      已随 2026-12-19 核对完成并作为唯一维护副本；仓库外桌面副本不在版本
      控制内，无法验证。

##### 阶段 E：内容扩展与长期性能（P3）

###### E1. 区块生成与网络发送性能

- [x] 完整“区块生成 region worker”与同机 A/B benchmark：2026-12-26 在
      `internal/world/vanilla/region_worker.go` 落地持久化有界工作窃取池
      `regionWorkerPool`（每 worker 常驻温热会话、空闲 2s 回收、并发调用零死锁、
      防重入守卫）与 `Router.GenerateRegion`，替代 `feature_region.go` 每区块
      3 次临时 goroutine 池；`TestRegionWorkerPoolMatchesSerial` /
      `TestGenerateRegionMatchesSingleChunk` / `TestRegionWorkerPoolConcurrentCallersNoRace`
      在 `-race` 下全绿；2 核同机冷路径 A/B（`BenchmarkRegionWorkerAB`）：
      串行 1091.1ms → 持久化池 655.0ms（1.67×，−40.0%）。

- [x] 区块编码/压缩/发送缓冲区复用，推进真正零拷贝：2026-12-26 在
      `internal/protocol/frame.go` 落地 10 字节头部预留原地 zlib 压缩与
      原子引用计数池化帧 `PooledFrame`（`CompressPacketFramePooled` 稳态 0 allocs/op、
      零负载拷贝），并贯穿 `chunkPacketPooled`、`chunkPackets` LRU 淘汰/空闲清理、
      `sessionOutput` 异步写队列/溢出缓冲/退出排空；`internal/protocol` 全包与
      `TestChunk|TestCache|TestSessionOutput|TestIdle|TestLight` 在 `-race` 下全绿。

- [x] 压缩 CPU 时间与区块生成瓶颈 profiling（2026-12-27）：
      - 协议层（`internal/protocol/frame.go`）：压缩池切换 `zlib.BestSpeed` 并池化解压 `bytes.Reader` 与读帧缓冲，`BenchmarkWritePacketWithCompression` `108.7 → 34.4 µs`（3.16×，1746 MB/s），`BenchmarkCompressPacketFramePooled` `138.2 → 57.8 µs`（2.39×，0 allocs/op），`BenchmarkReadPacketWithCompression` `5 → 2 allocs/op`。
      - 世界层（`internal/world/light.go`、`collision.go`）：`appendLightData`/`appendLightUpdatePacket` 持读锁零拷贝编码 + 8 字节 `uint64` `allZeroLight`，`BenchmarkAppendChunkDataPacketReuse` `60.7 → 30.0 µs`（2.02×，51 KB/31 allocs → 3 B/0 allocs）；`Collides`/`ClipMove` 按区块批量加锁扫描，`BenchmarkCollides` `104.4 → 34.9 ns`（2.99×），`BenchmarkClipMove` `255.5 → 40.0 ns`（6.38×）。
      - 服务端层（`internal/server/rare_scan.go`、`farming.go`、`hopper_part2.go`）：`scanRareChunkOnce` 指针缓存合并锁与哈希查表，`selectFarmTicks` 局部 SplitMix64 消除每作物原子争用，`acquireChestTarget` 池化 `transferTarget`/`slots`，`BenchmarkCropTick256` `9.04 → 5.93 µs`（−34.4%），`BenchmarkHopperTick` `72.1 → 62.9 µs`（62.6 → 33.6 KB，−46.3%），`BenchmarkServerTickManyPlayers` `333.4 → 287.6 µs`（−13.7%）。
      - 世界生成层（`internal/world/vanilla/features_part5.go`、`carver.go`、`feature_region.go`）：`placeOre` 栈上 `centers` + 池化 `uint64` 位图、`carveChunk` 掩码池化、`ensureRefined*` `prior` 哈希表预分配，`BenchmarkGenerateBaseChunk` `331 → 227 KB/op`（−31.4%），`BenchmarkGenerateChunkSequential` `26.56 → 19.06 MB/op`（−28.2%，20,482 → 17,022 allocs/op）。

###### E2. AI/实体 tick 性能

- [x] 基于 benchmark/profile 推进 AI 目标选择与寻路分区/并行：2026-12-26
      在 `internal/server/ai_parallel.go` 与 `internal/world/pathfind.go`
      落地有界工作池 `aiWorkerPool`（上限 16，空闲 2s 自动回收，调用线程执行
      第 0 分区）、每工作协程 `aiChunkReader`（4 槽直接映射 `*world.Chunk`
      缓存）与单锁列探针 `SurfaceColumnProbe` / `SurfaceTerrainProbe`；
      同步消除 `tickMobs` 与 `senseMob` 的重复目标感知，2 核实测
      `BenchmarkMobAITick` 中位 293.4→230.5µs（−21.4%，零新增分配），
      `BenchmarkMobAIParallelPathfinding` 128 僵尸绕障 A* 299.7→66.8ms（4.48×）。

- [x] 批处理实体环境/目标/路径更新，避免单线程 tick 阻塞：`prepareMobAIBatchLocked`
      按分区并行预计算只读目标感知与 3D DDA 视线、环境方块/炼药锅、僵尸海龟蛋
      与地面 A*（含栈上局部 `mobPathCheck` 的 3D 洞穴回退），并单线程预填充猪灵
      金甲缓存、按批次实际出现维度解析世界；串行阶段仅做确定性状态提交。

- [x] 保持 race 测试与行为 trace 一致：新增 `TestAIParallelBatchMatchesSerial`、
      `TestAIParallelTickMobsAdoptsPathsAndNoRace`、`TestAIParallelGround3DFallbackNoRace`、
      `TestAIWorkerPoolCloseIsIdempotent`；Linux 下 `go test -race` 全量覆盖
      `TestMobAITrace|TestGoalSelector|TestAI|TestE2|TestF38|TestF46Path|TestF87`
      零数据竞争、`ai_trace.golden` 完全一致。

###### E3. 内存与稳定性基线

- [x] 每玩家/每区块内存基线自动化与长时增长曲线测试（2026-12-26）：
      新增 `TestPerPlayerMemoryBaselineAndGrowth`（`-race` 实测 session=12,592 B、
      主发送队列=40,960 B、3 轮 × 8 玩家进退 HeapAlloc 漂移 +256 B）。

- [x] 高并发登录/传送/爆炸压力测试（2026-12-27）：新增 `TestHighConcurrencyLoginTeleportExplosionStress` 覆盖并发登录、跨区块传送与爆炸风暴及会话清理。

- [ ] 扩展 soak 矩阵并记录 RSS/goroutine/fd/实体峰值。

- [x] 持续更新 PGO 配置与收益记录（2026-12-27）：已基于优化后的 `world`/`protocol`/`server`/`world/vanilla` 热点重新生成 `cmd/gmcs/default.pgo`（54 KiB）并验证 PGO 构建通过。

###### E4. 工程质量与文档

- [~] 清理过期的“未实现”注释，以当前实现为准：已修正 patrol 队长旗帜、Allay DATA_CAN_DUPLICATE、AlterGround、Axolotl/Mooshroom 变体、`/data`、`weather.go` 持久化说明及 `session_part3.go` 专用窗口说明；其余代码注释仍按已知限制逐项核对。

- [~] 每个 PR 保持 `gofmt`/`go vet`/定向测试/benchmark 记录：本轮已运行
      gofmt、go vet、定向测试/race 与协议写基准。

- [~] 文档同步：TODO、VANILLA_DIFF、PERFORMANCE、AI_ARCH、README：
      2026-12-20 已核对并同步 TODO/INDEX/PACKET_ORACLE/
      SERVERBOUND_COVERAGE/CONFIG_AND_TOOLS/MIGRATION/MAP_CONVERT/README；
      多份文档中过期的协议计数、存储版本 v21、命令表、forceload/森林残差与
      pprof 校验说明已修正。

### 2.6 生物 AI Phase 2–6 未完成项

#### 0. 所有 Phase 的共同前置规则

- [ ] **先录制 legacy golden**：在 `ai_trace_test.go` 添加该生物场景，用
      `UPDATE_AI_TRACE=1` 生成/更新 `internal/server/testdata/ai_trace.golden`。

- [ ] **确认性能不回归**：在 `BenchmarkMobAITick` 或新增 benchmark 中比较迁移前后
      `ns/op`、`allocs/op`；legacy 生物必须保持零额外分配。

- [ ] **不改变随机数消费顺序**：Goal 内只能用 `ctx.random()` / `ctx.nextInt(n)`，
      保持与原内联分支相同的 `s.nextRandom()` 调用次数和顺序。

- [ ] **Goal 不直接产生副作用**：不能用 `entityMu` 内直接广播包、写方块、生成实体/
      掉落、调用会加锁的世界 API；只能使用 `aiContext` 的 pending helper。

- [ ] **测试通过**：
      - `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`
      - 对应生物既有测试
      - `go vet ./internal/server`
      - 最终全量 `go test ./internal/server -count=1`

- [ ] **文档同步**：更新 `docs/AI_ARCH.md` 的迁移清单、`docs/AI.md` 的实现现状与
      已知限制。

#### Phase 2：敌对基础生物（僵尸 / 骷髅 / 苦力怕 / 蜘蛛）

##### 2.1 迁移前准备

- [x] 确认 Phase 1 的 `ai_core.go`、`ai_registry.go`、`ai_context.go`、
      `ai_sensing.go` 已存在并能在当前 `main` 编译（2026-12-27 复验通过）。

- [x] 为以下场景先在 legacy 路径录制 trace golden（`ai_trace_test.go` +
      `testdata/ai_trace.golden`，2026-12-27 `TestMobAITrace` 全绿通过）：
  - [x] `zombie_wall`：玩家隔墙，验证目标选择与寻路绕墙。
  - [x] `skeleton_bow`：骷髅在射程内拉弓/射箭与侧向走位。
  - [x] `creeper_cat`：猫/豹猫靠近时苦力怕躲避且不追击玩家。
  - [x] `spider_day`：蜘蛛昼伏夜出/攀爬。
  - [x] 已补充 `zombie_door`（困难难度破门）与 `creeper_swell`（膨胀/衰减/爆炸）。

- [x] `BenchmarkMobAITick` 与矩阵基准已落地（`ai_bench_test.go`、`ai_brain_bench_matrix_test.go`）。

##### 2.2 公共 Goal 组件

- [x] Phase 2 基础敌对生物与 Goal/Selector 架构已落地（`ai_core.go`、`ai_context.go`、`ai_zombie.go`、`ai_creeper.go`、`ai_creeper_goal.go`、`ai_creeper_avoid.go`）。

- [x] selector 单元测试已补齐并通过（2026-12-27 `TestGoalSelector` 全绿）：
  - [x] 同 flag 互斥（`TestGoalSelectorPriorityAndFlags`）。
  - [x] 高优先级抢占低优先级并能正确 `Stop`（`TestGoalSelectorPreemption`）。
  - [x] 同优先级稳定排序与状态切换（`TestGoalSelectorStableSamePriority`）。
  - [x] `NoAI` 下所有 goal 不启动、不消费随机数、不排队副作用（`TestGoalSelectorNoAI`）。
  - [x] `goalTarget` 只能进入 target selector（`TestGoalSelectorTargetSeparated`）。

##### 2.7 Phase 2 完成标准

- [ ] 完整 `go test ./internal/server -count=1`：已由 PR #6 合并触发 CI
      run `50052066744`（排队中），待 CI 最终完成确认。

#### Phase 4：Brain / Activity 生物

##### 4.2 迁移候选与拆批

###### 4.2.2 水域/两栖与特殊交互

- [~] `mobDolphin`（Brain 已迁移：PR #10、#49；`ai_brain_aquatic.go`）

##### 4.3 Brain 迁移验证

- [x] 每种 Brain 生物至少 2 个 trace 场景（正常活动 + PANIC/战斗切换）：已由 `internal/server/ai_brain_family_trace_test.go` 的 `TestBrainFamilyTraceCoverage` 全量覆盖并校验通过（2026-12-27 复验通过）。

##### 4.4 Phase 4 完成标准

- [x] 复杂生物的活动/记忆/传感器有单元测试和 trace golden（sensors/doActivity/通用 memory/benchmark/特殊 AI 测试及全部 Brain 家族 >=2 trace 均已覆盖并通过 `TestBrainFamilyTraceCoverage`）。

#### 每个小 PR 的 PR 模板检查

- [ ] 迁移了哪些 `mobKind`？

- [ ] legacy 分支删除了吗？回滚方式是什么？

- [ ] 新增了哪些 trace 场景与 golden？

- [ ] benchmark 前后数据（ns/op、allocs/op）？

- [ ] RNG 消费顺序是否与 legacy 一致？如何证明？

- [ ] 是否引入了新的每 tick 分配或锁？

- [ ] `go test ./internal/server -count=1`、`go vet`、test-groups verify 是否通过？
