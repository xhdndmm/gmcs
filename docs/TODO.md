# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。
>
> 2026-12-28 整理：已完成条目归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95；纯外部客户端视觉/手感、人工对测与长时 soak 验证类条目已删除。

## 待完成

### 2.1 优先级路线图

#### P1：原版世界生成完全对齐

##### P1-1 阶段 5 地物与树木逐方块收敛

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

- [ ] geode、iceberg、dripstone、sculk patch、root system、monster room、
      end spike 建立单地物参考（iceberg/sculk/root/monster room/end spike 仍待）

- [~] 主世界/下界地物逐方块残差：主世界 seed 4321 64 区块确定性残差 32/6,291,456（海带/海草两跳级联、边界 forceload 顺序、矿石/发光地衣）；下界 64 区块剩余确定性差异集中在 `basalt_deltas` 内部与边界邻区顺序，三路基准见历史归档。
- [ ] 使用官方参考世界复跑 `OCEAN_FLOOR_WG` 高度门槛修正后的矿石/团块残差。

**验收**：森林 4×4 树方块参考为 0；单地物参考全部有记录；没有“类型已接入
但从未对拍”的地物。

##### P1-2 结构、jigsaw 与地形适配

- [~] jigsaw 连接展开顺序、`selection_priority`、池元素权重与失败重试：
      已按原版洗牌算法、目标 jigsaw selection priority、4 个旋转随机顺序
      与 placement priority 队列修正；目标池元素逐个尝试仍为近似。

- [ ] 结构片段包围盒与跨区块写入顺序对齐

**验收**：村庄 16 区块参考显著下降并最终为 0；每个结构家族至少有一个官方
参考；Beardifier 改动不再出现“启用后残差反而增大”。

##### P1-3 基础地形、雕刻器与远区边界

- [ ] 用“非边界+新生成+未 tick”三层对照排除参考伪差

**验收**：主世界纯地形、三组雕刻器及远区边界的对应样本保持 0，继续扩展种子和范围。

#### P2：功能与协议完整性

##### P2-1 完整移动物理与载具

- [~] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接

- [~] 移动校验与反作弊阈值逐项对照原版：已有潜行边缘、悬空上升阈值、
      气泡柱/攀爬/漂浮豁免、1mm 浮点容差；逐状态阈值仍未对拍。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

##### P2-2 生物 AI、生成与状态效果

- [~] 90 种生物基础类型（`mobKindCount=90`；静态 ArmorStand/Mannequin 无 AI），
      已全部注册 Goal/Selector 或 Brain/Activity；完整原版行为对拍仍未完成

- [~] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退
      已接入；地面洞穴三维与完整门前路径覆盖仍待。

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

##### P2-3 方块、物品、容器与红石

- [~] 流体高度/水位/流动衰减完整化：含水方块按常量水源参与相邻源计数/
      水位/下落与流向；共享面遮挡改用碰撞形状近似 `canPassThroughWall`；
      `fluidSurfaceHeight` 含水方块为 8/9（上方流体 1.0），找坡不再穿过源；
      实体入水/推动/碰撞盒按流体顶面判定。新增 `TestC2FluidDecayAndSlopeMatrix`
      与 `TestC2LavaOverworldSpreadDecay` 覆盖水/岩浆（主世界/下界）
      delay/dropOff/slope 与实际等级衰减。2026-12-26 补齐 `tickFluid` 在
      水位重算后同 tick 继续 spread、LavaFluid 高度回升 1/4 概率 ×4 延迟、
      `fluidBlocksMotion`/无限水下方支撑改用官方 blocksMotion，回归
      `TestFluidTickContinuesSpreadAfterLevelUpdate`。仍缺：下雨/细雪等外部更新。

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；方块交互碰撞形状与服务端一致。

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

### 2.2 审计补充待办

#### 2.2.1 世界生成与群系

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

- [~] 维度审计（末地）：EndIsland 种子、legacy blended noise、黑曜石柱
      已修正；8×8 基础地形与完整地物+结构（官方参考 seed 4321）均为
      `0 / 2,097,152`。历史 128×128 数字 `183,050 / 2,097,152` 未按
      最新代码复跑；龙路径点 AI、末地城逐方块、潜影贝弹射物仍待。

- [~] 128×128 区块参考：2026-12-13 已完成 **16,384 个区块**全量生成与
      逐方块比较（缺失 0）。完整默认世界（结构/地物/雕刻器/矿脉）
      `19,712,962 / 1,610,612,736`（1.2239%）；无结构参考
      `15,336,072 / 1,610,612,736`（0.9522%）。目标 ≤500 尚未达到；
      详见 `docs/VANILLA_DIFF_128.md`，差异集中在矿脉、滴水石/晶洞、
      树木跨区块顺序、结构与含水层。

#### 2.2.2 方块、物品、容器与红石

- [~] 1,166 个方块逐类审计：普通方块、台阶/楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、TNT/火焰、装饰方块已建立审计表；仍需按类别继续核对实现差异。

- [~] 甘蔗：支撑/邻水放置校验、随机刻 age 增长、三格高度限制、骨粉
      追加顶格、水源被移除后的整列掉落（`TestSugarCaneLosesWater`）
      已接入；2026-12-26 按原版修正水必须在支撑方块同层（y-1）且下方为
      #dirt/#sand/甘蔗，回归 `TestSugarCaneWaterMustBeAdjacentToSupport`；
      掉落表仍待。

#### 2.2.3 生物（友好/敌对/中立）

- [x] 敌对：攻击者记忆/仇恨优先级、僵尸攻击村民与傀儡、唤魔者召唤冷却、
      凋灵半血召唤凋灵骷髅、劫掠兽咆哮伤害/击退、凋灵破坏方块
      （`TestWitherBreaksNearbyBlocks`）、潜影贝可见弹射物与漂浮
      （`TestShulkerBulletLevitation`）已接入；监守者（出土/嗅探增怒定位/振动调查/
      声波蓄力击退/60s 空闲钻地消失）、旋风人（弹射物反弹/射程侧移 Slide/长跳/风弹）、
      猪灵（灵魂火系排斥回避/金锭端详暂停/持弩远程射击与近身撤退/狩猎与幼崽骑乘）
      及末影龙 24 节点 11 阶段状态机与水晶摧毁受创/转扫射已补齐并接入回归测试
      （`mob_ai_behaviors_test.go`、`ai_trace_test.go`、`dragon_phase_trace_test.go`）。

- [~] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`）；仍需所有生物间目标选择器的逐项对拍。

- [~] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；水下呼吸（生物无氧气模型）与状态效果粒子逐项验证仍待。

- [x] 自然生成：per-chunk 单区块密度（含各原版 MobCategory 独立上限）、类别独立刷怪配额与计时、模拟距离过滤、持久化生物豁免自然 mobcap、和平难度跨模拟距离即时清理及结构专属刷怪已补齐并接入回归测试（`spawn_quota_f46_test.go`、`spawn_quota_density_test.go`）。

- [x] 寻路：八邻接对角移动、切角阻挡、三维水体/飞行 A* 防对角切角避障、地面 3D 洞穴 `GroundMode`（完整 `MaxStepUp`/`MaxFall`、跳跃/下跳代价、顶棚覆盖自动回退与室内门前路径覆盖）均已补齐并接入回归测试与基准校验（`pathfind3d_cave_test.go`、`pathfind_3d_cave_test.go`）。

#### 2.2.4 非生物实体

- [x] 载具完整物理：矿车坡道重力/自然阻力/容器满度阻力/动力铁轨加速与靠墙起步及断电制动/平轨碰撞停靠/载具间动量碰撞/命令方块矿车冷却/无人载具同步，以及船浮力与波浪/水下下沉与 60 tick 弹出/划桨角速度转向与衰减/陆地与冰面摩擦已补齐并接入回归测试（`vehicle_physics_test.go`）；船/矿车攻击移除与持久化兼容保持不回归。

#### 2.2.5 协议、命令、网络与代码标记

- [~] 代码标记审计（2026-12-28，HEAD `72807161`）：`git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 命中 **71/1459** 个 Go 文件（非测试 56、测试 15）。真实缺口/保守分支主要在 `density.go`/`noise.go` 未支持节点 panic、`sculk.go` 近似、`commands_data_mutate.go` 未识别 NBT 路径明确拒绝、`features.go` 未知地物标记 unsupported、`tools/genregistries` 生成近似；其余多为接口注释或保守错误返回。旧 2026-12-13 文件级表见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95。

- [x] 服务端消息签名链/确认窗口、Mojang 会话公钥 KeySignature 验证与后台拉取公钥、以及带签名命令（0x07）参数签名校验均已实现并补齐协议与会话测试（`TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`、`TestFetchMojangPlayerCertificateKeys`、`TestMarshalSignedChatCommandRoundTrip`、`TestSignedCommandArgumentSignatureVerification`、`TestSignedCommandDefaultMojangKeyAutoFetchPath`）。

#### 2.2.7 工程质量与文档

- [~] 清理代码中过期的“未实现”注释：已修正活塞动画、漏斗矿车、载具攻击、随机刻、投掷物等；代码标记审计中的剩余条目多为真实限制，仍需逐项甄别。

### 2.4 世界生成待办

- [ ] **原版区块生成器移植残余**：
  - [~] 雕刻器逐方块对比：cave/canyon/cave_extra 单类参考已对齐，多类交互残差尚未收敛。
  - [~] 结构运行时：地下结构覆盖面、Beardifier 逐结构残差与 carver 多类交互残差仍待。
  - [~] 地物与结构逐方块对齐：森林/村庄等完整参考残差未收敛；树木树冠/成功位置/region 合并顺序、结构起点模板与 bell 位置、模板材料、跨区块 FeaturePool 写入仍待；geode/iceberg/end spike/monster room/root system/折跃门外岛结构等仍待逐方块对拍验证。
- [~] 其他配方类型：配方结果组件目前只接受 `minecraft:suspicious_stew_effects`，其他结果组件仍跳过。
- [~] 更多生物：2026-12-26 已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`）；其余特殊生物行为按各自条目继续收敛。

### 2.5 原版世界生成全局残差复跑

###### B1. 完整下界与全局残差复跑

- [ ] 用最新代码在官方 1.21.11 参考世界复跑完整 4096×4096 报告（记录种子、数据包、范围、vancmp 参数，以及有结构/无结构、full/ns）。
- [ ] 与旧报告对比，确认 `nether_exact`、`fortress_exact`、化石等修复后的真实全局数字；未复跑前不得引用新全局数值。
- [ ] 确认跨区块并发写入顺序残差是否仍存在，并记录可解释范围。

### 2.6 生物 AI Phase 2–6 未完成项

- [~] 生物 AI 迁移残余：90 种生物已接入 Goal/Selector 或 Brain/Activity；仍待未迁移/简化生物按 Phase 2–6 逐项收敛，保持随机数消费顺序与行为确定性。

#### 迁移约束（非独立 TODO，所有 AI 迁移必须满足）

- 先录制 legacy golden：在 `ai_trace_test.go` 添加场景并用 `UPDATE_AI_TRACE=1` 更新 `internal/server/testdata/ai_trace.golden`。
- 在 `BenchmarkMobAITick` 或新增 benchmark 中确认 `ns/op`、`allocs/op` 不回归；legacy 生物保持零额外分配。
- Goal 内只使用 `ctx.random()` / `ctx.nextInt(n)`，保持与 legacy 相同的 `s.nextRandom()` 调用次数和顺序。
- Goal 不直接产生副作用；只能使用 `aiContext` 的 pending helper。
- 通过 `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`、对应生物测试与 `go vet ./internal/server`，并同步 `docs/AI_ARCH.md`。
