# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。
>
> 2026-12-29 整理：已完成条目归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95–§1.100；纯外部客户端视觉/手感、人工对测与长时 soak 验证类条目已删除。世界生成逐方块残差/官方参考对拍类条目已归档并不再作为目标（不追求 0 残差）；外部 1.21.11 审计清单已去重分类至 §2.7。

## 待完成

### 2.1 优先级路线图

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

### 2.2 审计补充待办

#### 2.2.2 方块、物品、容器与红石

- [~] 1,166 个方块逐类审计：普通方块、台阶/楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、TNT/火焰、装饰方块已建立审计表；仍需按类别继续核对实现差异。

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

- [x] 清理代码中过期的“未实现”注释：已复核并修正 `entity.go`、`mining.go`、`copper_golem.go` 中与已落地能力矛盾的过期说明（`session_part3.go` 已拆分移除）。

### 2.4 世界生成待办

- [~] 更多生物：2026-12-26 已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`）；其余特殊生物行为按各自条目继续收敛。

- [ ] 更换 `world_seed` 后重建已有区块的语义与新旧地形接缝处理。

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

#### P2 技术栈与生态互通

##### 1.21.11 数据/资源包

- [ ] Timelines（`data/<ns>/timeline/<id>.json`）。
- [ ] Environment Attributes 迁移：维度 `ultrawarm`/`bed_works`/`respawn_anchor_works`/`cloud_height`/`piglin_safe`/`has_raids`/`natural`/`effects`→`skybox`/`cardinal_light`/`fixed_time`→`has_fixed_time`，群系 `minecraft:gameplay/*`、`visual/*`、`audio/*`。
- [ ] 云层运动全服同步；资源包 `75.0` 协商。

##### 1.21.6 内容

- [ ] `waypoint_transmit_range` 属性与 Waypoint 网络包（定位条）。
- [ ] Dialogs 对话框系统（注册表定义、表单控件、内置对话框、暂停菜单快捷操作）。

##### 1.21.9 与运维协议

- [ ] MSMP（Minecraft Server Management Protocol）。

#### P3 长期功能收口

##### 持久化与运行调度

- [ ] 超大范围红石/爆炸延迟光照更新与重发策略复刻。

##### 方块/物品/容器/红石/配方

- [ ] 1,166 注册方块逐方块验收。
- [ ] `tools/genregistries/shapes.go` 少数装饰方块碰撞盒精确化。
- [x] 物品自定义名/耐久/铁砧惩罚等未列组件随槽位完整同步；展示框旧式 `tag` 全量组件映射（`spawnGeneratedFrame` 完整解析 `Item` 组件/旧式 `tag`，`applySNBTItemLegacyTag` 补齐 `StoredEnchantments`/`Potion`/`Trim`/`Fireworks` 及 `minecraft:custom_data` 映射）。
- [ ] `sculk.go` 覆盖全部 40 种 GameEvent、精确遮挡判定、事件玩家级警告。
- [ ] Sculk Catalyst 异步/无界模拟（覆盖玩家/盔甲架死亡、箭矢/爆炸经验抑制、bloom 动画、灵魂粒子、进度）。
- [x] 漏斗与矿车/箱子船传输改非快照事务（`acquireVehicleTransfer` 持锁原地读写 `container.slots`/`v.Storage`，消除快照覆盖窗口）。
- [ ] 活塞逐方块形状、楼梯转角、门铰链侧、特殊容器爆炸、非玩家头颅细粒度状态。
- [ ] `loot.go` 未知条件/函数、复杂 block tag/NBT 谓词、数据包自定义标签、`enchant_randomly` 数据包标签选项。

##### 生物 AI/战斗/传送门

- [ ] `WalkNodeEvaluator`/`FlyNodeEvaluator` 全部代价与特殊方块规则逐项对拍；寻路失败回退对齐（去直线/随机侧移）；飞行与 Allay 三维空气节点代价建模。
- [ ] 状态效果对寻路/攻击冷却/目标选择的完整模拟；反弃用细项（猫/豹猫年龄阈值、巡逻队例外、猪灵/僵尸村民持久化条件）。
- [ ] 海豚/守卫者/村民生成权重与结构来源。
- [x] 山羊完整 `RamAttackGoal` 状态机动画与音效；鹦鹉 `LandOnOwnersShoulderGoal` 自然落肩 + 20/100 tick 冷却 + 肩部环境音；熊猫单亲繁殖路径（补齐尖叫山羊冲撞音效/100–300 冷却/超时中止、`goalParrotCore` 自然落肩 + 20/100 tick 冷却 + 80 tick 肩部环境音，及 `pandaOffspringGenes(mother, nil)` 与刷怪蛋单亲繁殖）。
- [x] 村民完整 POI 重寻与职业方块变更动画；流浪商人与巡逻队村庄规避；狼湿身含雨水（已补齐 `reacquireVillagerJobSite` 与 Entity Event 14 广播、`isNearVillagePOI` 32 格规避及 `tickWolfShakeLocked` 雨水湿身判定）。
- [x] 鸣骇者 `HeartHealth=20`、受击无敌帧、近战转嫁伤害（按 1.21.11 原版语义：心脏无独立血量，受击经 8 tick 无敌帧 + 100 tick 裂纹转嫁并广播 Entity Event 66 sway 动画）。
- [x] 反作弊各状态阈值逐项对拍；深海探索者服务端权威游泳；荆棘生物护甲耐久（已补齐 `mobThornsReflectWithPackets` 2 点耐久损耗、碎裂清空与 `SetEquipment` 广播，并验证深海探索者与反作弊测试）。
- [x] 烟花伤害/爆炸击退精确化；床躺姿/朝向服务端建模；骑乘挽具与玩家 64/80 格动态元数据同步验证（`damageFireworkBurst` 对齐原版 `5+2*stars` 衰减公式、视线遮挡与爆炸击退；`startSleeping`/`setSleeping` 建模床头躺姿坐标/朝向及 `DATA_SLEEPING_POS_ID` 索引 14；`mobMetadataPackets` 补齐坐骑鞍具与 `SetPassengers` 并验证 64/80 格追踪同步）。
- [x] 下界传送门框架搜索顺序、出口相对位点/安全落点；末地出口平台逐项布局（`findExistingNetherPortal` 按整数距离平方 + 最低 Y 排序，`netherPortalExitPosition` 优先头脚 2 格畅通且有实体支撑侧，`ensureEndPlatform` 每次进入均补齐 5×5 黑曜石并清空上方 3 格）。

##### 文档与仓库卫生
