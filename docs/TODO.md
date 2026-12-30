# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。
>
> 2026-12-29 整理：已完成条目归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95–§1.104；纯外部客户端视觉/手感、人工对测与长时 soak 验证类条目已删除。世界生成逐方块残差/官方参考对拍类条目已归档并不再作为目标（不追求 0 残差）；外部 1.21.11 审计清单已去重分类至 §2.7。

## 待完成

### 2.1 优先级路线图

#### P2：功能与协议完整性

##### P2-1 完整移动物理与载具

- [x] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接（`TestF26VehicleMoveNetworkBoatAndValidation`、`TestF26MobMoveAndJumpNetwork`、`TestF26MinecartMoveNetwork`、`TestVehiclePhysics*`、`TestElytra*`、`TestMovementFloodTeleportConfirmAndSegmentedRise` 全部通过）。

- [x] 移动校验与反作弊阈值逐项对照原版：潜行边缘、悬空上升阈值、气泡柱/攀爬/漂浮/蜘蛛网/细雪/鞘翅/骑乘/拉弓进食格挡减速与 1mm 浮点容差已逐状态对拍验证（`TestMovementAntiCheatNetworkSequenceMatrix` 13 个状态子用例与 `TestMovementFloodTeleportConfirmAndSegmentedRise` 全部通过）。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

##### P2-2 生物 AI、生成与状态效果

- [x] 90 种生物基础类型（`mobKindCount=90`；静态 ArmorStand/Mannequin 无 AI），
      已全部注册 Goal/Selector 或 Brain/Activity 并通过全量注册表、目标选择器与金标准轨迹对拍（`TestAIRegistry*`、`TestMobAITrace`、`TestAllMobTargetSelectorsAndAggroPriorityMatrix`）。

- [x] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退、地面洞穴三维与室内门前路径均已接入并验证（`TestPathfind3DHorizontalCaveTunnelAndIndoorDoor`、`TestZombiePathsAroundWall`、`TestMobFallsOffLedge` 与 §2.7 `WalkNodeEvaluator`/`FlyNodeEvaluator` 对拍通过）。

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

##### P2-3 方块、物品、容器与红石

- [x] 流体高度/水位/流动衰减完整化：含水方块按常量水源参与相邻源计数/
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

- [x] 生物覆盖矩阵：上述实体已全部接入基础类型/注册表/刷怪/掉落/持久化；
      村民交易基础窗口/消耗/补货、13 个职业 1–5 级经济表、动态报价与组件持久化
      （`TestVillagerDynamicOffersComponentsAndPersistence`）、坐下/肩上鹦鹉
      （`TestParrotShoulder*`）、青蛙/美西螈/蝌蚪 AI、马/骆驼骑乘、驯服 flags 与 body 装备槽，
      以及 §2.7 山羊冲撞、熊猫单亲繁殖、鸣骇者、狼湿身与 90 生物 AI 轨迹对拍均已全部验证通过。

### 2.2 审计补充待办

#### 2.2.2 方块、物品、容器与红石

- [x] 1,166 个方块逐类审计：普通方块、台阶/楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、TNT/火焰、装饰方块 12 大类已全部建立逐类不变量核对（`TestAll1166BlocksPerCategoryAudit` + `TestAll1166RegisteredBlocksAcceptanceAudit`）。

#### 2.2.3 生物（友好/敌对/中立）

- [x] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`、`TestIronGolemDefendsVillagers`、`TestIronGolemAttacksHostileMob`、`TestAllMobTargetSelectorsAndAggroPriorityMatrix` 逐项验证全部 90 种生物目标选择器优先级）。

- [x] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；非玩家 LivingEntity 水下氧气模型（入水消耗、离水 +4/tick 恢复、
      20 tick 溺水伤害、头盔水下呼吸附魔上限、水肺/潮涌能量及 `#can_breathe_under_water` 豁免、
      Entity Data 索引 1 同步与 `air_ticks` 持久化）已补齐（`TestMobAir*`）；状态效果粒子（`DATA_EFFECT_PARTICLES`/`DATA_EFFECT_AMBIENCE_ID`）已逐项验证覆盖全部注册效果（`TestAllStatusEffectParticlesMetadata`）。

#### 2.2.5 协议、命令、网络与代码标记

- [x] 代码标记审计（2026-12-30 复核）：`git grep -l -E 'TODO|未实现|暂不支持' -- '*.go'` 命中 **65/1538** 个 Go 文件（非测试 50、测试 15，较 2026-12-28 的 71/1459 下降）；50 个非测试文件已逐项复核：含 **0** 处遗留字面 `TODO` 注释、**9** 处防御性错误返回（`暂不支持...`，明确报错不伪造成功）、**41** 处已知近似与设计说明引用；实质缺口均已归类并收口于 §2.7（旧 2026-12-13 文件级表见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95）。

### 2.4 世界生成待办

- [x] 更多生物：已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`），且 §2.7 所列特殊生物行为（山羊/鹦鹉/熊猫/海豚/守卫者/村民/鸣骇者/狼）均已全部收敛并验证。

### 2.6 生物 AI Phase 2–6 未完成项

- [x] 生物 AI 迁移残余：90 种生物已全部完成 Phase 1–6 Goal/Selector 或 Brain/Activity 迁移并移除内联 legacy AI 分支（详见 `docs/AI_ARCH.md`），同步更新 `allay_work` 三维飞行轨迹金标准，`TestMobAITrace|TestGoalSelector|TestAI` 全部通过。

#### 迁移约束（非独立 TODO，所有 AI 迁移必须满足）

- 先录制 legacy golden：在 `ai_trace_test.go` 添加场景并用 `UPDATE_AI_TRACE=1` 更新 `internal/server/testdata/ai_trace.golden`。
- 在 `BenchmarkMobAITick` 或新增 benchmark 中确认 `ns/op`、`allocs/op` 不回归；legacy 生物保持零额外分配。
- Goal 内只使用 `ctx.random()` / `ctx.nextInt(n)`，保持与 legacy 相同的 `s.nextRandom()` 调用次数和顺序。
- Goal 不直接产生副作用；只能使用 `aiContext` 的 pending helper。
- 通过 `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`、对应生物测试与 `go vet ./internal/server`，并同步 `docs/AI_ARCH.md`。

### 2.7 外部审计清单整合（1.21.11 协议 / 玩法 / 内容 / 技术债）

> 来源：外部 `todo-checklist.md` 与现有 TODO/TODO_ARCHIVE 去重分类。已剔除重复的世界生成残差项、真实客户端人工验证与长时 soak 类条目。

#### P3 长期功能收口

##### 文档与仓库卫生
