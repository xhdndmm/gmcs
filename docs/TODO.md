# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。
>
> 2026-12-28 整理：已完成条目归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95–§1.96；纯外部客户端视觉/手感、人工对测与长时 soak 验证类条目已删除。已合并外部 1.21.11 审计清单并去重分类至 §2.7。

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
      `TestFluidTickContinuesSpreadAfterLevelUpdate`；下雨/降雪对炼药锅（水/细雪分级与遮挡校验）、积雪与水面结冰方块光 `<10` 限制、结冰触发邻格流体衰减更新及细雪暴露规则已补齐（`TestPrecipitationFreezeSchedulesAdjacentFluidDecay`、`TestPrecipitationBlockLightPreventsFreezeAndSnow`、`TestPrecipitationRainAndSnowCauldronExposureAndTypes`、`TestPrecipitationPowderSnowDoesNotAccumulateSnowLayer`）。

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

- [x] 甘蔗：支撑/邻水放置校验（水必须在支撑方块同层 y-1 且下方为 #dirt/#sand/甘蔗）、
      随机刻 age 增长、三格高度限制、骨粉追加顶格、完整 1.21.11 掉落表（固定 1 个
      `minecraft:sugar_cane`，不受 age/工具/时运/精准采集影响）及破坏/失支撑/失水整列掉落物
      实体生成已补齐并有回归测试（`TestSugarCaneLosesWater`、`TestSugarCaneWaterMustBeAdjacentToSupport`、
      `TestSugarCaneLootTableToolEnchantAndAge`、`TestSugarCaneColumnDropEntitiesOnWaterAndSupportLoss`）。

#### 2.2.3 生物（友好/敌对/中立）

- [~] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`）；仍需所有生物间目标选择器的逐项对拍。

- [~] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；非玩家 LivingEntity 水下氧气模型（入水消耗、离水 +4/tick 恢复、
      20 tick 溺水伤害、头盔水下呼吸附魔上限、水肺/潮涌能量及 `#can_breathe_under_water` 豁免、
      Entity Data 索引 1 同步与 `air_ticks` 持久化）已补齐（`TestMobAir*`）；状态效果粒子逐项验证仍待。

#### 2.2.5 协议、命令、网络与代码标记

- [~] 代码标记审计（2026-12-28，HEAD `72807161`）：`git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 命中 **71/1459** 个 Go 文件（非测试 56、测试 15）；旧 2026-12-13 文件级表见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95。逐项复核含标记的非测试 Go 文件并登记结论，已明确的缺口任务分类到 §2.7。

#### 2.2.7 工程质量与文档

- [~] 清理代码中过期的“未实现”注释：已修正活塞动画、漏斗矿车、载具攻击、随机刻、投掷物等；继续复核 `entity.go`、`mining.go`、`session_part3.go` 等文件的真实限制与过期说明。

### 2.4 世界生成待办

- [ ] **原版区块生成器移植残余**：
  - [~] 雕刻器逐方块对比：cave/canyon/cave_extra 单类参考已对齐，多类交互残差尚未收敛。
  - [~] 结构运行时：地下结构覆盖面、Beardifier 逐结构残差与 carver 多类交互残差仍待。
  - [~] 地物与结构逐方块对齐：森林/村庄等完整参考残差未收敛；树木树冠/成功位置/region 合并顺序、结构起点模板与 bell 位置、模板材料、跨区块 FeaturePool 写入仍待；geode/iceberg/end spike/monster room/root system/折跃门外岛结构等仍待逐方块对拍验证。
- [x] 其他配方结果组件：已补齐原版 1.21.11 常见结果组件（`suspicious_stew_effects`/`custom_name`/`damage`/`repair_cost`/`potion_contents`/`dyed_color`/`ominous_bottle_amplifier`/`trim`/`enchantments`）的解析、合并应用与槽位/存档序列化验证（`TestParseRecipeResultComponents*`、`TestRecipeResultComponentsApplyAndRoundTrip`）；未支持的组件键明确拒绝（官方 1.21.11 内置 1470 条配方中目前实际仅 `suspicious_stew_effects` 出现于 result.components）；`tools/genregistries/recipes.go` 跳过的生成字段继续按需补全。
- [~] 更多生物：2026-12-26 已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`）；其余特殊生物行为按各自条目继续收敛。

- [ ] 更换 `world_seed` 后重建已有区块的语义与新旧地形接缝处理。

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

### 2.7 外部审计清单整合（1.21.11 协议 / 玩法 / 内容 / 技术债）

> 来源：外部 `todo-checklist.md` 与现有 TODO/TODO_ARCHIVE 去重分类。已剔除重复的世界生成残差项、真实客户端人工验证与长时 soak 类条目。

#### P0 协议兼容与崩溃防线

##### 游戏规则（1.21.11 注册表化）

- [x] 将 `/gamerule` 迁移至 `minecraft:` 命名空间 + `snake_case` 名称。
- [x] 兼容旧 camelCase 名称（`/gamerule` 按原版 1.21.11 拒绝并提示迁移名；`level.json`/`level.dat` 持久化加载按 `GameRuleRegistryFix` 迁移）。
- [x] 实现 3 条语义反转规则：`raids`、`elytra_movement_check`、`player_movement_check`。
- [x] `max_command_sequence_length` 下限由 1 修正为 0。
- [x] `spawn_mobs=false` 同时阻断区块生成刷怪。
- [x] `fire_spread_radius_around_player` 补齐 0 禁用边界测试。
- [x] 补齐缺失规则：`players_sleeping_percentage`、`random_tick_speed`、`max_snow_accumulation_height`、`respawn_radius`、`immediate_respawn`、`limited_crafting`、`max_entity_cramming`、`max_block_modifications`、`max_command_forks`、`players_nether_portal_creative_delay`、`players_nether_portal_default_delay`、`command_blocks_work`、`show_advancement_messages`、`spawn_patrols`、`spawn_wandering_traders`、`spawn_wardens`、`spawner_blocks_work`、`spread_vines`、`locator_bar`。
- [x] 补齐规则：`fall_damage`、`drowning_damage`、`fire_damage`、`freeze_damage`、`pvp`、`tnt_explodes`、`ender_pearls_vanish_on_death`、`allow_entering_nether_using_portals`、`command_block_output`、`spawn_monsters`、`global_sound_events`、`reduced_debug_info`、实验性 `max_minecart_speed`。
- [x] 随机刻绑定可调 `random_tick_speed`（不再硬编码 3/4096）。
- [x] 以官方 1.21.11 jar 数据核对 `show_death_messages` 注册表名（确认为 `minecraft:show_death_messages`）。
- [x] 统一数值规则的上下限校验。

##### 命令与世界生成崩溃防线

- [x] `/worldborder` 时间单位改为默认 tick，支持 `t`/`s`/`d` 后缀（补齐解析与命令回归测试）。
- [x] 消除 `internal/world/vanilla/density.go` 显式 `panic`（改为记录错误并返回 `NaN`，新增 `EvaluateChecked`/`Err`）。
- [x] 消除 `internal/world/vanilla/noise.go` 正八度 Perlin 显式 `panic`（补齐正八度采样与边界测试）。
- [x] 处理 `features.go` 未知地物类型的 `unsupported` 路径（保留 `feature index` 并记录 `unsupportedReason` 与诊断接口）。

##### serverbound 包补齐

- [x] `set_slot_state`（合成器 Crafter 槽位禁用/启用同步）。
- [x] `pick_item_from_block`（交互距离与区块校验、方块→物品映射与快捷栏/创造模式写入；`includeData` 方块实体组件复制暂未实现）。
- [x] `pick_item_from_entity`（同维度实体交互距离校验、刷怪蛋/载具/展示框/画作选取；`includeData` 实体 NBT 复制暂未实现）。
- [x] `advancement_tab`（根进度页签校验、状态记录与 `Select Advancements Tab` 0x53 回包）。
- [x] `configuration_acknowledged`（接入 `Start Configuration` 0x74 发起的运行时重配置确认）。
- [x] `pong`（已接入 `handlePingResponse` 并补齐网络往返回归测试与审计表登记）。
- [x] 复核 serverbound 审计表其余未完整处理项（补齐 `SetDifficulty`/`LockDifficulty` 与上述 6 个包的审计状态、布尔/长度恶意输入校验）。

##### 协议与数据审计

- [x] 逐项复核含 TODO/未实现/暂不支持标记的非测试 Go 文件并登记结论（2026-12-29 全仓扫描 `internal/`、`cmd/` 非测试 Go 文件共 73 处匹配，0 处遗留 `// TODO`：① 19 处为明确报错拒绝非法/不支持字段的 fail-closed 防护（选择器、NBT 路径、文本组件、容器组件、密度/样条校验）；② 7 处为可选接口/保守回退（战利品表未知条件/函数、树苗、容器槽位接口、未知地物保留 feature index）；③ 45 处为已登记的已知近似/后续 P1/P2 功能说明；④ 修正 2 处过时注释：`internal/world/vanilla/density.go` 已消除 panic、`internal/server/session_play.go` 已接入命令参数签名校验）。
- [x] 核对 clientbound 包数 146 vs `PACKET_ORACLE.md` 159 的 13 个差额（口径核实：159 为官方 Config+Play 唯一包 ID 数，现导出 149 个 `Encode*` 函数覆盖 108/159 个 Config+Play ID 与 4 个 Login ID，已更新 `PACKET_ORACLE.md` 与审计回归测试）。
- [x] 复核 1.21.6–1.21.11 新增数据包逐 ID（对照 1.21.11 官方包与 `PACKET_ORACLE.md` 补齐 `clear_dialog`/`show_dialog`/`code_of_conduct`/`game_test_highlight_pos`/`test_instance_block_status`/`waypoint` 等映射测试）。
- [x] 下发非同步世界生成注册表标签（`worldgen/structure`、`worldgen/world_preset`、`worldgen/flat_level_generator_preset` 合并进 `AllTags()` 并随配置阶段 `Update Tags` 下发）。

#### P1 1.21.11 核心玩法闭环

##### 长矛与武器数据组件

- [x] `minecraft:attack_range`（`min_range`/`max_range`/`hitbox_margin`/`mob_factor`）。
- [x] `minecraft:kinetic_weapon`。
- [x] `minecraft:piercing_weapon`。
- [x] `minecraft:damage_type`。
- [x] `minecraft:minimum_attack_charge`。
- [x] `minecraft:swing_animation`。
- [x] `minecraft:use_effects`。
- [x] Lunge 附魔 1–3 级（水平推进、饥饿消耗、耐久损耗、动画）。
- [x] 长矛客户端前冲位移同步。
- [x] 冲锋攻击（Charge）：基于相对速度的持续多段伤害与击落骑手。
- [x] 刺击（Jab）：按材料分档冷却与多目标命中。
- [x] 七种材料长矛配方完整性。
- [x] 金长矛吸引猪灵（Oh Shiny）。
- [x] 骷髅变种与溺尸不再拾取长矛。
- [x] 猪灵/僵尸猪灵持矛冲锋 AI。
- [x] 验证长矛不触发幽匿振动。
- [x] 验证刺穿箭漏击同格生物修复。
- [x] 验证多射弩次要弹射物提示行修复。
- [x] 下界合金马铠（锻造台：钻石马铠 + 模板 + 下界合金锭；19 护甲/3 韧性/免疫火焰岩浆）。
- [x] 更新 `tools/genregistries` 的 `smithing_transform` 条目。

##### 新生物与马匹重做

- [x] 僵尸马自然生成（黑暗处，平原/热带草原）并携带僵尸骑手，计入敌对刷怪上限，阳光下燃烧（穿马铠免晒）。
- [x] 僵尸马红蘑菇治疗与引诱、击杀掉 2–3 腐肉、骑手概率掉红蘑菇；玩家互动后转持久化；移除骑手后可拴绳。
- [x] 僵尸马 25 生命值与随机速度/跳跃力。
- [x] 暖水海洋珊瑚变种僵尸鹦鹉螺；溺尸骑乘僵尸鹦鹉螺自然生成；鹦鹉螺吸引溺尸与幼年生成。
- [x] 鹦鹉螺上鞍后 16 格游荡限制与剪刀取鞍；`#nautilus_bucket_food` 标签。
- [x] 鹦鹉螺铠 5 种材质与埋藏宝藏战利品来源；僵尸鹦鹉螺陆地阳光燃烧及亡灵伤害反转/免疫。
- [x] 持矛尸壳 + 干尸双骑骆驼尸壳自然生成；击杀骑手后驯服骆驼尸壳；`#camel_husk_food` 标签。
- [x] 干尸仅地表 0 光照生成（不进洞穴）且免疫阳光燃烧；亡灵伤害反转/激怒犰狳规则补全。
- [x] 马/驴/骡/骆驼/僵尸马/骆驼尸壳被玩家骑乘时水中不下沉（骷髅马仍下沉）；被生物控制时不恐慌；驯服马避开仙人掌与甜浆果丛。
- [x] 鹦鹉模仿僵尸鹦鹉螺/僵尸马/骆驼尸壳/干尸音效；蝙蝠 10/20–11/03 高刷期移除。
- [x] 潜行右键生物转移拴绳、防秒断重拴与 `leash_knot` 掉落返还；被生物骑乘时禁止拴绳（MC-304212）。

##### 进度体系

- [x] 新增 Mob Kabob（单次长矛冲锋命中 5 只生物）。
- [x] 更新 How Did We Get Here?、Best Friends Forever、The Parrots and the Bats、Two by Two、Monster Hunter、A Throwaway Joke、Take Aim、It Spreads、Oh Shiny。
- [x] 补触发器：`fall_from_height`、`ride_entity_in_lava`、`allay_drop_item_on_block`、`avoid_vibration`、`kill_mob_near_sculk_catalyst`、`thrown_item_picked_up_by_player`。

#### P2 技术栈与生态互通

##### 1.21.11 数据/资源包

- [x] 对齐 Data Pack `94.0` / Resource Pack `75.0`，并核实参考世界脚本的 `pack_format`（81 vs 94.0；官方 1.21.11 `version.json` 为 Data `94.1`/Resource `75.0`，需通过 `min_format`/`max_format` 声明，旧 `pack_format` 上限 81）。
- [ ] Timelines（`data/<ns>/timeline/<id>.json`）。
- [ ] Environment Attributes 迁移：维度 `ultrawarm`/`bed_works`/`respawn_anchor_works`/`cloud_height`/`piglin_safe`/`has_raids`/`natural`/`effects`→`skybox`/`cardinal_light`/`fixed_time`→`has_fixed_time`，群系 `minecraft:gameplay/*`、`visual/*`、`audio/*`。
- [x] 新增 `#can_glide_through` 方块标签（鞘翅穿藤蔓）。
- [x] 支持 `.zip` 数据包（进度/函数/战利品扫描）。
- [ ] 云层运动全服同步；资源包 `75.0` 协商。

##### 1.21.6 内容

- [x] `/stopwatch`（`create`/`query`/`restart`/`remove`）与 `execute if/unless stopwatch` 浮点范围比较。
- [x] `/waypoint list` / `modify <目标> color|style`。
- [ ] `waypoint_transmit_range` 属性与 Waypoint 网络包（定位条）。
- [ ] Dialogs 对话框系统（注册表定义、表单控件、内置对话框、暂停菜单快捷操作）。
- [x] `/datapack create`。
- [ ] `/place template`。
- [x] 喷溅药水统一范围效果强度（移除距离缩放）。
- [ ] 严格 JSON 解析全面启用。

##### 1.21.9 与运维协议

- [ ] MSMP（Minecraft Server Management Protocol）。
- [ ] Code of Conduct（`codeofconduct` 目录）。
- [ ] RCON。
- [ ] GameSpy4 UDP Query。

##### 其余命令与工程评估

- [ ] `/execute store bossbar|block|entity`。
- [ ] `/execute store score` holder 支持字面名以外目标、按原版计分。
- [ ] `/random` 命名随机序列。
- [x] `/loot` 修复空上下文导致实体条件永不命中。
- [x] `/loot` 溢出掉落位置（固定方块中心 → 原版行为）。
- [ ] `/spreadplayers` 支持非玩家实体并跑完整 `spawn_safety`。
- [x] `/playsound` `min_volume` 生效或核实 1.21.11 包字段（协议包无该字段；服务端按原版听觉半径 `max(1,volume)*16` 判定，超距时以 `min_volume` 在朝向声源 2 格处回退播放）。
- [ ] 评估 JFR 等价物（或记录以 pprof/metrics 替代的决策）。

#### P3 长期功能收口

##### 持久化与运行调度

- [ ] 持久化 `/schedule` 计划函数队列。
- [ ] 持久化流浪商人刷怪冷却与寿命；持久化蝌蚪成长计时；持久化豹猫信任；持久化蝙蝠倒挂状态；持久化鹦鹉肩乘状态。
- [ ] 持久化 Sculk Catalyst cursor；持久化珊瑚死亡计划刻；持久化冰霜行者霜冰老化。
- [ ] 末地水晶持久化补 `ShowBottom` 等字段；告示牌 `filtered_messages` 存完整组件样式。
- [ ] `players.json` 强杀丢失窗口（改 JSON 原子写或并入 level.dat）。
- [ ] 自定义 bossbar 存入 `level.dat`；`whitelist.json` 存 UUID。
- [ ] 区块卸载 5 秒周期扫描改即时卸载。
- [ ] 超大范围红石/爆炸延迟光照更新与重发策略复刻。
- [ ] 无玩家时出生点区块 ticking 行为对齐（spawn chunk ticking）。
- [ ] 评估原版 Anvil 互通（v25 自定义格式或工具链）。

##### 方块/物品/容器/红石/配方

- [ ] 1,166 注册方块逐方块验收。
- [ ] `tools/genregistries/shapes.go` 少数装饰方块碰撞盒精确化。
- [ ] `commands_data_mutate.go` 12 处、`commands_entities.go` 2 处未识别 NBT 字段支持。
- [ ] 冒险模式 `can_place_on`/`can_break` NBT/嵌套组件谓词。
- [ ] 物品自定义名/耐久/铁砧惩罚等未列组件随槽位完整同步；展示框旧式 `tag` 全量组件映射。
- [ ] `sculk.go` 覆盖全部 40 种 GameEvent、精确遮挡判定、事件玩家级警告。
- [ ] Sculk Catalyst 异步/无界模拟（覆盖玩家/盔甲架死亡、箭矢/爆炸经验抑制、bloom 动画、灵魂粒子、进度）。
- [ ] 漏斗与矿车/箱子船传输改非快照事务。
- [ ] 活塞逐方块形状、楼梯转角、门铰链侧、特殊容器爆炸、非玩家头颅细粒度状态。
- [ ] 蜂箱 `fillBeeHive` 释放 `entityMu` 后触发邻居更新修复比较器延迟；蛋糕蜡烛单独熄灭。
- [ ] 发光地衣骨粉合并单面；海带检查水面高度；死珊瑚保留 `waterlogged`；讲台区分原版命令方块权限。
- [ ] 铜傀儡 3 秒检查/开箱动画；发射器剪刀无目标保留槽位；树苗骨粉约 45% 生长概率。
- [ ] 天气降雪/结冰抽样率与温度随高度修正、`MOTION_BLOCKING` 天空暴露。
- [ ] `loot.go` 未知条件/函数、复杂 block tag/NBT 谓词、数据包自定义标签、`enchant_randomly` 数据包标签选项。
- [ ] `mob_drops=false` 覆盖 XP 与装备掉落。

##### 生物 AI/战斗/传送门

- [ ] `WalkNodeEvaluator`/`FlyNodeEvaluator` 全部代价与特殊方块规则逐项对拍；寻路失败回退对齐（去直线/随机侧移）；飞行与 Allay 三维空气节点代价建模。
- [ ] 状态效果对寻路/攻击冷却/目标选择的完整模拟；反弃用细项（猫/豹猫年龄阈值、巡逻队例外、猪灵/僵尸村民持久化条件）。
- [ ] 海豚/守卫者/村民生成权重与结构来源。
- [ ] 山羊完整 `RamAttackGoal` 状态机动画与音效；鹦鹉 `LandOnOwnersShoulderGoal` 自然落肩 + 20/100 tick 冷却 + 肩部环境音；熊猫单亲繁殖路径。
- [ ] 村民完整 POI 重寻与职业方块变更动画；流浪商人与巡逻队村庄规避；狼湿身含雨水。
- [ ] 鸣骇者 `HeartHealth=20`、受击无敌帧、近战转嫁伤害。
- [ ] 反作弊各状态阈值逐项对拍；深海探索者服务端权威游泳；荆棘生物护甲耐久。
- [ ] 烟花伤害/爆炸击退精确化；床躺姿/朝向服务端建模；骑乘挽具与玩家 64/80 格动态元数据同步验证。
- [ ] 下界传送门框架搜索顺序、出口相对位点/安全落点；末地出口平台逐项布局。

##### 归档矛盾清理

- [ ] 配方书解锁与持久化（核实是否按已解锁集合过滤）。
- [ ] 生物踩踏耕地（区分下落/行走）。
- [ ] `doMobLoot`/`mob_drops` 现状核实。
- [ ] 统一结构验收口径（结构本身 0 差 vs 整窗口 0 差）。

##### 文档与仓库卫生

- [ ] 更新 README / 架构 / 协议 / 兼容性文档。
