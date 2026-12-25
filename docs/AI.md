# 生物 AI 现状

本文件记录 gmcs 1.21.11 生物 AI 的目标选择、寻路、特殊行为与验证状态。
`docs/TODO.md` 是总清单；本文件只描述 AI 的实现边界，不把近似实现写成完整对齐。

> Goal/Selector 架构、上下文安全边界与迁移清单见
> [AI_ARCH.md](./AI_ARCH.md)。Phase 1–6 迁移完成：除 `mobArmorStand`/`mobMannequin`
> 静态实体外，所有 `mobKind` 均已注册 Goal/Selector 或 Brain/Activity；
> `tickMobs` 内联 legacy AI 大分支已删除，仅保留共享 pre-AI 与静态分支。

## 2026-12-18 阶段 D1/D3/D4：AI 残余收口

### D1 Illusioner 镜像与法术

- 核对原版：镜像分身是客户端在 `isInvisible()` 时本地渲染的 4 个偏移副本
  （受伤/1200 tick 刷新），不存在服务端假实体；服务端不生成假实体，只同步
  隐身效果与 Entity shared flags。
- 实现 `SpellcasterIllager` 状态机：Mirror（DISAPPEAR=4，冷却 340）优先，
  Blindness（BLINDNESS=5，冷却 180，仅 Hard 且目标 ID 变化）其次；施法
  warmup 10（`adjustedTickDelay(20)`）、总时长 20；`DATA_SPELL_CASTING_ID`
  （索引 17，Byte）开始/结束及迟到跟踪同步，施法期间停止走位/攻击并看向目标。
- `f81_ai_phase4_illusioner_test.go` 重写并新增 `illusioner_mirror` trace。

### D3 全 Brain 家族 trace 与 benchmark

- `mobTraceScenarios()` 统一汇总 `TestMobAITrace`；新增 41 个场景，覆盖全部
  28 个 Brain 家族至少 2 个 trace（IDLE/FIGHT/PANIC/HUNT/WORK/PLAY/
  PLAY_DEAD/CORE），`TestBrainFamilyTraceCoverage` 守卫家族映射与数量。
- 新增 `BenchmarkBrainFamilyMatrix`（28 家族代表生物、每家族 32 只）；
  `docs/PERFORMANCE.md` 记录命令与基线 ns/op、B/op、allocs/op。
- 本轮只记录基线，优化前后差值留给 E2。

### D4 复杂 AI 定向对拍

- Warden：`TestD4WardenSonicBoomIgnoresWall` 验证穿墙声波，
  `TestD4WardenSonicBoomAppliesKnockback` 验证命中后按方向单位向量施加
  `2.5/0.5` 击退；既有振动/愤怒与蓄力/冷却测试见 `f22`、
  `entities_warden_sonic_test.go`。
- Breeze：`TestD4BreezeCloseRangeLeap` 验证贴脸跳跃后撤（冷却 40、Y+1.5）；
  风弹/直接命中见 `entities_breeze_test.go`；
  `TestD4BreezeWindChargeBurstKnocksBackNearbyPlayer` 验证命中点半径 3.0 的
  范围击退（只击退不造成范围伤害）与音效/粒子包。客户端风弹动画/天气交互未验证。
- 女巫：自饮与远程虚弱分支改用真实 `nextFloat()` 24-bit 阈值比较；迅捷自饮
  在目标 `distanceToSqr > 121` 时触发（已有 `f21` 回归）。
- 幻术师：在镜像/失明法术之外补 `BowAttackGoal(1.0, 20, 15.0f)`，射速 1.6、
  基础伤害 2，施法期间停止射击；`TestD4IllusionerBowAttackGoal` 覆盖。
- 劫掠兽：按原版 `blockedByItem`/`attackTick=10`/`stunnedTick=40`/
  `roarTick=20`（降到 10 时执行）状态机实现近战被盾牌格挡后的 50% 眩晕、
  否则强击退，以及受击盒 `inflate(4.0)` 的 6 点咆哮与击退；
  `TestD4RavagerBlockedByShieldTriggersStunAndRoar`、`f29`/`f46` 覆盖。
- SnowGolem/Llama：移除 legacy switch fallthrough（不再误走 Warden/Vex/Bee
  分支）；按原版 `RangedAttackGoal` 使用 10 格/20 tick 与 20 格/40 tick，
  超出射程/无视线时地面寻路；`TestD4SnowGolemAndLlamaRangedAttackGoal`。
- 鱼群：`fishIdleTick` 接入 `FollowFlockLeaderGoal` 版聚合（8 格、容量
  Cod/TropicalFish=4、Salmon=5、11 格解除、5 tick 重新寻路、领队 1/200 清理）；
  Salmon 生成权重 30/50/15 并同步 `DATA_TYPE`（索引 17，VarInt）；测试
  `TestD4FishSchoolingLeaderAndRange`、`TestD4SalmonVariantMetadata`。
- Piglin 家族、Raider 家族、Wither/EnderDragon 由既有定向测试与 D3 trace
  覆盖，索引见 `docs/TODO.md` §2.5 D4（已完成说明见 `docs/TODO_ARCHIVE.md` §1.91）。

## 2026-12-18 Phase 3 清理与 Phase 4.1 trace memory

- 清理 `tickMobs` 挂接点后的内联 legacy AI 分支及 pre-hook 铁傀儡/雪傀儡/狼
  死分支；新增 `TestAllMobKindsRegisteredOrStatic` 守卫所有非静态 mobKind 注册。
- 新增通用 `aiBrainMemory` 快照（`brainSpec.memory` 返回 state/timer/targetID/
  cooldown）；`hashMobTrace` 不再为单个生物追加专用字段，Frog/Pufferfish 已接入，
  `TestBrainTraceMemorySnapshot` 覆盖；pufferfish 场景 golden 随 schema 更新。
- Phase 4.2.1 全部敌对/下界候选（Piglin/PiglinBrute/Hoglin/Zoglin/Warden/
  Breeze/Evoker/Vex/Ravager/Giant/Illusioner/CamelHusk/Parched/Pillager）已在
  PR #40–#46、#53、#54 迁移；`BenchmarkBrainMobAITick`（128 Frog 约 `3.99ms/op`、
  `70 allocs/op`）与特殊 AI 测试通过；4.3/4.4 的全家族 2 trace 验证已由下方
  2026-12-18 阶段 D3 补齐。

## 2026-12-18 阶段 D2：Phantom 精确盘旋路径点

- 按原版 `PhantomAttackStrategyGoal` / `PhantomCircleAroundAnchorGoal` /
  `PhantomSweepAttackGoal` 实现锚点盘旋：半径 5–15、高度 -4..5、每 tick
  15° 步进，随机高度/半径/角度刷新延迟（350/250/450 半速率），目标上方
  20–39 格锚点，初始 5 tick sweep、后续 80–110 tick 周期。
- 无目标/IDLE 也绕锚点盘旋；俯冲把 moveTargetPoint 设为玩家并保留既有攻击
  窗口与冷却；命中后回到 CIRCLE。日光燃烧与受击 PANIC 保留。
- `f63` 覆盖盘旋目标点几何/半径/高度、俯冲切换、命中回 CIRCLE 与无目标
  IDLE；`f84` 通过；`phantom_swoop` trace golden 按新精确路径更新。

## 2026-12-17 Phase 4.2.2 / 4.2.3：Brain 迁移

- 迁移 Allay、Guardian/ElderGuardian、Shulker、Wither 到 Brain/Activity；
  EnderDragon 使用独立 `dragonBrainState` 适配器（ORBIT/DIVE/PERCH/TAKEOFF
  与 12 点环形路径点），不修改 `mob` 结构。
- Axolotl 增加 HUNT（axolotl_always_hostiles / hunt_targets）；GlowSquid
  受击改用 glow_squid_ink 粒子与音效。
- 测试：`f54`–`f59`；当时记录的 Dolphin 水面换气/引路、Guardian 尖刺反弹
  已由后续 PR #49/#54 补齐（见下文 2026-12-17 Phase 4 残余补全）。
- CI 触发优化：仅 main push 与 PR 触发，并启用 concurrency 取消旧运行。

## 2026-12-17 Phase 6.1：鱼群与河豚 Brain 迁移

- Cod/Salmon/TropicalFish 迁移到 Brain IDLE，复用三维游动与受击 panic，
  新增离水窒息；Pufferfish 迁移到 PANIC/IDLE，补齐 DATA_PUFF_STATE 状态机、
  中毒队列与接触伤害。
- trace 新增 `fish_idle`、`fish_panic`、`puffer_inflate`；新增 f60 测试。

## 2026-12-17 Phase 6.2：下界/末地/洞穴敌对 Brain 迁移

- 迁移 Silverfish/Endermite、Blaze/Ghast、Phantom、Slime/MagmaCube 到
  Brain/Activity；Slime/MagmaCube 共用跳跃并按体型初始化生命/伤害/元数据，
  Phantom 增加周期俯冲；新增通用 `ai_brain_melee.go`。
- trace 新增 slime/magma、silverfish/endermite、blaze、ghast、phantom 场景；
  新增 f61–f64 测试。已知残余：Slime/Magma 跳跃音效/粒子、Phantom 受击逃跑
  与精确昼夜/路径点。

## 2026-12-17 Phase 3.1：通用被动陆生动物

- 迁移牛/猪/羊/鸡/蘑菇牛/马/驴/骡/骷髅马/僵尸马/骆驼/炽足兽/兔到
  `internal/server/ai_passive.go` 的 `goalPassiveCore`。
- 覆盖 panic、幼年跟随成年同类、随机游荡、坐下/跳跃暂停、卡住侧移、
  看向玩家与位置/朝向同步；保留炽足兽寒冷速度与兔子跳跃。
- 繁殖仍是 tickMobs 的共享前置逻辑，迁移后先于 Goal 执行；产仔轨迹与
  legacy 一致。
- Phase 3.2 未覆盖的驯服/中立/防御型家族（猫/狼/豹猫/鹦鹉/熊猫/山羊/
  羊驼/蜜蜂/傀儡/末影人等）随后在 Phase 3.3a–c/Phase 4 完成；详见 `docs/AI_ARCH.md`。

## 2026-12-17 Phase 3.4：完成状态

- Phase 3 覆盖通用被动、特殊被动、海龟/蝙蝠/快乐恶魂、流浪商人与商队羊驼、
  猫/豹猫/鹦鹉、中立陆生、蜜蜂/羊驼/傀儡/末影人；`TestPhase3PassiveNeutralCoverage`
  守卫覆盖面，延后项为 Phase 4/5/固定实体。
- 繁殖仍为共享 pre-AI；羊驼/雪傀儡 legacy fallthrough 原样保留并标记后续修复。
- `go test ./... -count=1`（internal 包）与 `go vet`、三类 trace golden 通过；
  128 牛 benchmark 130 allocs/op。

## 2026-12-17 Phase 3.3c：末影人/蜜蜂/傀儡/羊驼

- 新增 `goalBeeCore`、`goalIronGolemTarget`/`Core`、`goalSnowGolemTarget`/`Core`、
  `goalLlamaCore`；末影人复用 `goalNeutralTarget` + `neutralMeleeCore`。
- 保留铁傀儡/雪傀儡 pre-hook 敌对目标优先级与 legacy `continue` 尾部语义；
  保留羊驼/雪傀儡远程未命中后的 legacy fallthrough（注释标记后续独立修复）。
- `TestNeutralMobAITrace` 扩展到 11 场景，迁移前后 golden 一致。

## 2026-12-17 Phase 3.3b：中立陆生（熊猫/北极熊/山羊/狼）

- 新增 `ai_neutral.go`：`goalNeutralTarget` + 通用 `neutralMeleeStep`，
  `goalNeutralMeleeCore`（熊猫/北极熊）、`goalGoatCore`（保留冲撞事件与音效）、
  `goalWolfCore`（保留主人保护与驯服跟随）。
- 新增 `TestNeutralMobAITrace` 5 个场景，迁移前后 golden 一致。

## 2026-12-17 Phase 3.3a：猫 / 豹猫 / 鹦鹉

- 新增 `goalCatCore`（已驯服跟随主人 + 共享 passive 行为）、
  `goalOcelotCore`（未信任躲避，命中时保留 legacy `continue` 语义）、
  `goalParrotCore`（已驯服跟随主人 + 飞行盘旋）。
- 新增 `cat_follow`、`ocelot_avoid`、`parrot_tame` trace 场景，迁移前后
  golden 一致。

## 2026-12-17 Phase 3.2：被动特殊状态 / 水生 / 飞行

- 流浪商人、商队羊驼复用 `goalPassiveCore`；公共尾部抽成 `passiveTail`。
- 狐狸睡眠、嗅探兽、犰狳、村民日程、海龟、蝙蝠、快乐恶魂分别接入
  `goalFoxCore` / `goalSnifferCore` / `goalArmadilloCore` /
  `goalVillagerCore` / `goalAquaticCore` / `goalBatCore` /
  `goalFlyingHover`；普通鱼群与河豚保留 Phase 6.1 Brain（不重复注册）。
- `snifferDigs` 加入 `aiQueues` 队列；所有 Goal 保留 enderman 尾部 RNG 调用。
- `TestPassiveMobAITrace` 扩展到 16 个场景，迁移前后 golden 一致。

## 2026-12-17 Phase 6.3：女巫与卫道士迁移

- Witch 迁移到 Brain FIGHT/IDLE，保留 pre-AI 自饮与随机顺序；
  Vindicator 迁移到 Goal/Selector `goalVindicatorCore`，保留 raider prey
  pre-AI 并通过 `pendingAttack.disablesShield` 实现持斧破盾。
- trace 新增 `witch_attack`；新增 f65/f66 测试；已知残余：Johnny 行为。

## 2026-12-17 Phase 6.4–6.6 收尾

- 贡献者 PR #29/#33 完成 Phase 3 被动/中立家族（含 Fox/Bat/HappyGhast）；
  Creaking 迁移 Brain CORE（绑定/裂纹/注视/近战/游荡），NoAI 保留兼容
  pre-AI；新增 f67 与 ArmorStand 无 AI 回归测试。Phase 6 全部条目收口。

## 2026-12-17 Phase 5：1.21.11 新生物与 SpearUseGoal

- Nautilus/ZombieNautilus 迁移 Brain CORE；Parched 迁移 Brain；
  CamelHusk/CopperGolem 接入 Goal/Selector；Mannequin 静态无 AI 回归测试。
- 新增共享长矛判定、goalSpearUse 与玩家蓄力释放（距离/视线/冷却/骑乘）。
- f68–f71 测试与 6 个新 trace 场景；已知近似：长矛客户端前冲/lunge 动画、
  CopperGolem 3 秒检查/开箱客户端动画未建模。

## 2026-12-17 Phase 4.2.1 中级敌对/下界生物迁移

- Warden/Breeze/Evoker/Vex/Ravager/Pillager/Giant/Illusioner 迁移 Brain；
  Piglin/PiglinBrute/Hoglin/Zoglin/ZombifiedPiglin 迁移 Goal/Selector；
  保留猪灵交易/金甲、Hoglin 转化/排斥、Zoglin 猎物、Raider prey 等 pre-AI。
- 测试 f72–f78；除 ArmorStand/Mannequin 静态实体外所有 mobKind 已有 AI 注册。
- 已知残余：幻术师专属法术等原版细节仍为既有近似。

## 2026-12-17 Phase 4 残余补全

- Guardian/ElderGuardian 近战受击反弹 2 点尖刺伤害；Dolphin 增加 4800 tick
  氧气、水面换气与耗尽溺水；Vindicator 支持 Johnny 命名攻击非灾厄生物。
- f79/f80 测试通过；仍保留海豚引路、幻术师法术与 4.1/4.3 收尾残余。

## 2026-12-24 分模式三维寻路代价与 AI 矩阵复核（残差批次）

- 水生三维寻路使用专属 `mobPathWaterCost3D`：水体节点按原版
  `PathType.WATER` 加 8，不叠加地面甜浆果/灵魂沙 malus；飞行与 Allay
  使用 `mobPathFlightCost3D`：开放空气 0、水体 8，同样不叠加地面 malus；
  三者均不带开门代价。
- AI 矩阵复核确认：女巫目标 `distanceToSqr > 121` 自饮迅捷分支、箭矢命中
  僵尸在困难难度触发增援队列均已有实现与定向回归测试；未新增 AI 行为变化。
- 新增 `BenchmarkMobPath3DModes` 与 `TestP3MobPath3DCostModesIntegrated`；
  `ai_trace.golden` 与 `ai_passive_trace.golden` 均无变化。

## 2026-12-24 AI 矩阵核对与三维寻路代价全模式接入

- 核对特殊 AI 矩阵：女巫迅捷自饮在 `mob_ai.go` 已实现（矩阵旧文案已更新）；
  掠夺者与劫掠兽新增弩装填/冲撞条目；监守者/旋风人/唤魔者/凋灵/末影龙
  等条目与现有定向测试一致。
- 水生、飞行、Allay 三维寻路改走 `planMobPath3DWithCosts` +
  `mobPath3DCostForMode`，地面模式带地形+门代价，其余模式接入地形代价
  回调；新增 `TestP3MobPath3DCostModesIntegrated`。
- `ai_trace.golden` 保持上一批基线（未变化）。

## 2026-12-24 弩手/劫掠兽与 3D 寻路代价接入

- 掠夺者：新增 25 tick 弩装填状态 `PillagerCharge`，装填完成后发射并进入
  40 tick 装填间隔；冷却期间贴脸目标后退拉开距离。
- 劫掠兽：目标 4–16 格、视线畅通且冷却结束时进入 20 tick 冲撞（速度
  ×1.8），冲撞中命中使用普通近战冷却，结束设置 80 tick 冷却。
- 三维地面寻路：`FindPath3DCheckerWithCostsInto` 接入 `mobPathCheck`，
  附加地形 malus 与门/栅栏门开门代价；新增门/栅栏门 3D 代价测试。
- `ai_trace.golden` 已用仓库命令重新生成，仅 `pillager_fight` 与
  `ravager_fight` 变化，其余场景保持基线。

## 2026-12-24 三维寻路代价模型

- 新增 `Path3DCost`（`Terrain`、`Openable`、`OpenableCost`）与
  `FindPath3DWithCosts` / `FindPath3DWithCostsInto`；`cost == nil` 与既有
  `FindPath3D` 路径一致。代价只影响路线选择，不改变可通行性，与地表
  `PathCostFunc` / `OpenableCost` 语义一致。
- 当前已有水生/飞行/地面 AI 调用方尚未全部切换到带代价入口；新增测试
  `TestFindPath3DTerrainCostDetour`、`TestFindPath3DOpenableCostDetourAndCorridor`、
  `TestFindPath3DCostNilEquivalent` 与两个 benchmark（见
  `TODO_ARCHIVE.md §1.82`）。
- 本节记录的是服务端寻路代价接口扩展，不代表 Warden/Breeze/猪灵家族等
  AI 残余已全部与原版逐帧对齐。

## 2026-12-17 Phase 4.1 接口收尾

- 新增 `aiBrainSensors` 结构化环境/状态快照与 `doActivity` 执行入口；
  `TestBrainFullActivitySequence` 覆盖完整活动切换序列，新增传感器快照测试。

## 2026-12-17 Phase 4 残余继续收口

- Illusioner 增加失明/隐身法术轮换；Dolphin 支持喂食生鱼引路到最近
  buried_treasure（结构查询+引路记忆）。f81/f82 测试。

## 2026-12-17 最后残余收尾（PR #56）

- 僵尸海龟蛋破坏接入 Goal 与锁外队列；trace 新增 `zombie_attack_villager`。
- Slime/MagmaCube 跳跃音效；新增 128 Frog Brain benchmark（约 3.99ms/op、
  70 allocs/op）。

## 2026-12-17 Phase 6 残余继续（PR #58）

- Phantom 增加日光燃烧与受击 PANIC 飞行逃跑；Slime/MagmaCube 落地粒子。

## 2026-12-17 Phase 2.3：僵尸家族 Goal/Selector 迁移

- 仅迁移 `zombieFamily`：`mobZombie`、`mobHusk`、`mobDrowned`、
  `mobZombieVillager`；新增 `internal/server/ai_zombie.go`。
- `goalZombieTarget` 负责玩家目标（最近可见/保留/HurtByName）与成年僵尸
  猎物（村民/流浪商人/傀儡）；`goalZombieCore` 负责猎物优先、近战、
  Drowned 三叉戟远程、无目标游荡、破门、幼年跟随、卡住侧移、看向玩家与
  移动同步。
- 迁移前后 `zombie_wall` / `zombie_door` trace golden 保持一致；其他家族
  与扩展变体仍走 legacy，不在本 PR 范围内。

## 2026-12-17 Phase 2.4：骷髅家族 Goal/Selector 迁移

- 仅迁移 `mobSkeleton`、`mobStray`、`mobBogged`、`mobWitherSkeleton`；
  新增 `internal/server/ai_skeleton_goal.go`。
- 弓骷髅保留射击冷却/箭矢字段与贴脸后退，并接线既有侧向走位 helper；
  凋灵骷髅走 Goal 近战；无目标游荡、卡住侧移、看向玩家与同步顺序保持
  legacy 行为。
- `skeleton_bow` trace golden 因侧向走位更新，其余 trace 哈希不变；
  `mobParched` / `mobPillager` 与其他家族仍走 legacy。

## 2026-12-17 Phase 2.5：苦力怕 Goal/Selector 迁移

- 仅迁移 `mobCreeper`，新增 `internal/server/ai_creeper_goal.go`。
- 保留猫/豹猫 6 格躲避；接线 `creeperSwellStep`（3 格内开始、3–7 格保持、
  >7 格/失去视线逐 tick 衰减、30 tick 爆炸）；爆炸仅排队 `pendingExplosion`
  与移除，不持锁直接结算。
- trace 新增 `creeper_swell`；`creeper_cat` 因新膨胀规则按预期更新，其余
  trace 哈希不变。

## 2026-12-17 Phase 2.6：蜘蛛家族 Goal/Selector 迁移

- 仅迁移 `mobSpider`、`mobCaveSpider`，新增 `internal/server/ai_spider_goal.go`。
- 目标选择保留普通蜘蛛白天未激怒中立、夜间/受击敌对及洞穴蜘蛛常敌对；
  追击先探测贴墙攀爬再回退地表寻路；近战、游荡、卡住侧移与同步顺序保持
  legacy 一致，并保留同帧 RNG 消费顺序。
- 新增 `spider_climb` trace 场景；`spider_day` 哈希不变。

## 2026-12-17 Phase 2 收尾

- Phase 2 四个家族迁移完成：僵尸家族、骷髅家族、苦力怕、蜘蛛家族均有
  `registerGoalMob` 注册。
- 已清理迁移生物的 legacy 专属分支（蜘蛛白天中立、苦力怕躲避调用、
  僵尸猎物调用、Drowned/Skeleton 远程 legacy case、Creeper legacy case），
  保留 `mobPillager`/`mobParched` 等未迁移生物的 legacy 行为。
- 僵尸目标解析增加每 tick 缓存，避免 target selector 重复扫描 `s.mobs`；
  同机 benchmark 约 `0.71–0.74 ms/op`、`18 allocs/op`（Phase 1 基线约
  `1.08–1.57 ms/op`、`19–24 allocs/op`）。
- trace golden 全部通过；完整 server 测试由 CI 分片确认。

## 2026-12-17 Phase 4：Brain / Activity 骨架与 Frog/Tadpole 迁移

- 新增 `internal/server/ai_brain.go`：brainActivity 枚举、brainActivitySpec
  （priority/canUse/canContinue/start/tick/stop）、brainSpec、registerBrainMob、
  抢占/记忆过期测试与 trace 字段（brainActivity、青蛙舌头 memory）。
- 首批迁移 **Frog / Tadpole**（`ai_frog_brain.go`）：
  - Frog：HUNT（舌头状态机）→ IDLE（tickFrogEat/锁定目标、panic、幼年跟随、
    游荡与尾部结算）；Tadpole：IDLE（水生游动/Panic 加速/尾部结算）。
  - 删除 legacy 青蛙舌头调用分支；NoAI 特例保留。
- 新增 trace：`frog_idle`、`frog_hunt`、`tadpole_idle`、`tadpole_panic`；
  既有 trace 因 hash schema 扩展统一更新。
- 当时其余 Brain/Activity 候选（猪灵/疣猪兽/监守者/旋风人/唤魔者/悦灵/美西螈/
  海豚/守卫者/潜影贝/凋灵/末影龙等）随后由 PR #40–#55 迁移完成。

## 2026-12-17 Phase 4 第二批：水域/两栖 Brain

- 新增 `ai_brain_aquatic.go`，迁移 `mobAxolotl` / `mobSquid` /
  `mobGlowSquid` / `mobDolphin`：Axolotl PLAY_DEAD/IDLE，其余 IDLE 水生游动；
  删除 legacy Axolotl 装死停移动分支。
- 新增 `f53_ai_phase4_aquatic_test.go`。

## 2026-12-12 AI 残差批次

本批补四处可观察残差，均有定向测试：

- **初次索敌视线**：普通生物选择“最近玩家”时要求眼睛到眼睛的方块视线
  （3D DDA + 碰撞形状），被墙挡住的近处玩家不会成为目标；若更远处有可见
  玩家则选更远者。HurtByName、保留目标、主人保护目标仍不要求视线。
  对应 `ai_target_sight.go`、`TestAiTargetSight*`。
- **苦力怕怕猫/豹猫**：未点燃的苦力怕在 6 格内发现猫/豹猫时远离，且本
  tick 不追击玩家；已点燃的苦力怕保持引信。对应 `ai_creeper_avoid.go`、
  `TestAICreeper*`。
- **Allay 飞行碰撞**：朝掉落物飞行改为优先沿 3D 空气 A* 路径，斜向步进
  擦到门框时先沿单轴移动；无路径且下一步不净空时原地等待，不再直线穿墙。
  对应 `allay_delivery.go`、`TestAiAllay*`。
- **女巫远程药水**：按 1.21.11 `Witch.performRangedAttack` 反编译分支选择
  缓慢/中毒/虚弱/伤害药水，饮用自饮药水期间不投掷；目标距离 >11 喝迅捷的
  分支已实现并由 `TestF21AIWitchDrinksSwiftnessAtDistantTarget` 覆盖。
  对应 `mob_ai.go`、`TestAIWitch*`。
- **僵尸增援/破门**：困难难度下按 `spawn_reinforcements` 属性概率（生成时
  0–0.1，呼叫后 -0.05）尝试 50 次 7–40 格落点生成增援；普通/和平不生成。
  困难+`mobGriefing` 下累计 240 tick 破坏关闭木门，每 20 tick 敲门事件、
  进度变化发 Block Destruction，铁门不破。箭矢命中僵尸复用同一增援队列
  （锁内排队、解锁后生成），由 `TestF21AIArrowTriggersZombieReinforcementOnHard`
  覆盖普通/困难难度边界。
- **苦力怕**：1.21.11 `Creeper.java` 未发现其它未实现的随机概率行为；
  已实现闪电充能、猫/豹猫躲避与爆炸。


验证：`go build ./...`、`go vet ./internal/server`、定向测试通过；
`go test ./internal/server` 在跳过基线已有的 `TestPlaceStructureCommand`
后通过（该用例在 0d5f534 同样失败，与本批 AI 改动无关）。未运行完整
`-race`（本机 cgo/GCC 不可用）。

## 目标选择

每 tick 对已加载生物构建一次玩家快照（位置、维度、可攻击、隐身、金甲懒计算）。
玩家目标来源优先级按物种集中在 `aiTargetPriorityByKind`（`internal/server/ai_target_priority.go`）：
默认 attacker > retained > nearest；驯服狼 ownerAttacker > ownerTarget >
attacker > retained > nearest，zombie/skeleton/spider/creeper/neutral 等统一经
`selectAITargetPlayer` 选择。全局优先级从高到低：

1. 驯服狼：主人最近攻击者（玩家或生物）与主人附近 10 格敌对生物。
2. 生物自身的 `HurtByName`（近战/玩家箭矢）在 follow range 内。
3. 生物自身的 `HurtByMobID`（生物近战/雪球/箭矢）在 follow range 内。
4. 最近的、有方块视线的同维度可攻击玩家（近似原版
   `NearestAttackableTargetGoal` 的 `mustSee`；被墙挡住时继续找更远的可见
   玩家）。
5. 特殊种类：铁傀儡/雪傀儡的敌对生物、僵尸家族的村民/傀儡、末影人注视、
   蜘蛛昼夜、猪灵金甲、被动生物游荡等。

`HurtByName/HurtByTicks` 约 10 秒后失效；目标死亡、换维度或超出 follow range
自动回退。当前玩家目标会按 `TargetName` 保留到失效，避免每 tick 在多个玩家
之间抖动。创造/旁观玩家不会被索敌。隐身玩家 2 格内仍可被发现。

## 寻路

- 地表：八邻接 A*（对角、切角阻挡、上跳/下落代价、路径失败回退到直线移动）。
- 水体：`internal/world/pathfind3d.go` 三维 A*，只在脚部/身体均为水时成立；
  路径失效后回退到直接游动。
- 飞行：幻翼/恶魂使用三维空气 A*，相邻节点按生物身体高度/宽度检查
  碰撞盒净空（恶魂 3 格宽）；蜜蜂/鹦鹉等中立飞行生物也使用三维空气 A*
  （沿墙角单轴滑动避免卡死）；恼鬼保留可穿墙的直线飞行（原版 Vex 特性）。
  村民可打开木门，已打开的门对所有生物可通行。
- 地表失败回退：目标有明显高度差且地表 A* 无路时，尝试三维洞穴/多层地面
  A*，沿路径逐节点移动；路径与地形不符时清空并回退。
- 失败回退：直线受阻积累 `StuckTicks` 后侧移。

仍缺：完整门/活板门交互（村民木门之外）、部分直线飞行生物（如恼鬼按
原版穿墙、其它小型飞行生物）的完整碰撞盒、路径优先级与真实客户端验证。
三维地面寻路已接入地形 malus/门代价；水生使用专属水体 8 malus 模型，
飞行/Allay 使用专属空气 0/水体 8 模型（不叠加地面地形 malus），三者均
不带开门代价。对应 `mobPath3DCostForMode` 与 `BenchmarkMobPath3DModes`。

## 特殊 AI 矩阵

| 生物 | 当前实现 | 测试 |
| --- | --- | --- |
| 苦力怕 | 6 格内躲猫/豹猫，已点燃时不取消引信 | `TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer`、`TestAICreeperKeepsFuseWithNearbyFeline` |
| 女巫 | 自饮水肺/抗火/治疗/迅捷 + 远程缓慢/中毒/虚弱/伤害药水 | `TestWitchThrowsSplashPotion`、`TestAIWitchAttackPotion*`、`TestWitchWaterBreathingDrink` |
| 掠夺者 | 25 tick 弩装填、40 tick 装填冷却与贴脸后退 | `TestP3PillagerCrossbowChargeAndRetreat` |
| 监守者 | 声波/近战、愤怒累积、黑暗脉冲 | `TestWardenSonicBoom`、`TestWardenDarknessPulse` |
| 旋风人 | 风弹、贴脸跳跃后撤 | `TestBreezeFiresWindCharge`、`TestBreezeLeapsAwayWhenClose` |
| 唤魔者/恼鬼 | 尖牙 1.21.11 生命周期（warmup/事件4/第 -8 tick 伤害/22 tick 存活）、召唤冷却、恼鬼寿命 | `TestEvokerFangsExactLifecycle`、`TestEvokerFangsHitBox`、`TestEvokerFangs`、`TestEvokerSummonCooldown`、`TestVexLifetime` |
| 劫掠兽 | 近战击退、盾牌眩晕/咆哮、20 tick 冲撞 | `TestRavagerType`、`TestRavagerRoar`、`TestP3RavagerChargeStartsAndMoves` |
| 猪灵/疣猪兽 | 金甲中立、群体仇恨、幼年避战 | `TestPiglinGroupAnger`、`TestHoglinType` |
| 凋灵 | 阶段减伤、凋灵头颅、半血召唤、破坏方块 | `TestWitherSkull`、`TestWitherSummonsSkeletonsAtHalfHealth`、`TestWitherBreaksNearbyBlocks` |
| 末影龙 | 环绕/俯冲/栖息、龙息、水晶治疗与光束 | `TestDragonPerchAndBreath`、`TestDragonCrystalsSpawnAndHeal` |
| 远古守卫者 | 光束伤害与挖掘疲劳 | `TestElderGuardianBeam` |
| 幻翼 | 三维飞行接近与攻击 | `TestPhantomFlyingAttack` |
| 铁傀儡/雪傀儡 | 敌对生物索敌、雪球 | `TestIronGolemAttacksHostileMob`、`TestSnowGolemAttacksHostileMob` |
| 山羊 | 3–8 格冲刺冲撞、冲撞伤害/强击退、约 100 tick 冷却、贴身普通近战 | `TestGoatRamHitsHarderAndKnocksBack`、`TestGoatRamCooldownBlocksSecondRam`、`TestGoatMeleeWhenClose`、`TestGoatDoesNotRamInWater`、`TestGoatRamStepConditions` |

## 特殊 AI 摘要

- 苦力怕：6 格内猫/豹猫触发远离；已点燃的引信不因猫而取消（速度/音效未逐帧对拍）。
- 女巫：自饮水肺/抗火/治疗/迅捷；远程按目标生命、已有中毒/缓慢/虚弱和
  水平距离选药水；所有阈值使用原版 `nextFloat()` 比较（含虚弱 0.25 与
  迅捷 `distanceToSqr>121` 分支）。
- 监守者：声波/近战、愤怒累积与附近黑暗脉冲。
- 僵尸家族：村民/流浪商人/傀儡目标、16 格群体仇恨（远处 50% 概率）、
  半血凋灵召唤凋灵骷髅。
- 铁傀儡/雪傀儡：敌对生物索敌与生物攻击者优先。
- 驯服狼：主人保护、主人攻击目标、玩家/生物攻击者、跟随/坐下。
- 蜜蜂：花朵扫描、作物授粉、蜂巢归巢与停留、归巢后 honey_level=5。
- 北极熊：幼崽受击时成年个体同步仇恨。
- 山羊：目标在 3–8 格且视线畅通、站在可站立地面且不在水中时低头加速
  冲刺（移动速度 ×1.8）；冲刺命中造成 2 倍近战伤害并施加强击退（水平
  1.2–1.7、垂直 0.4–0.6，约为普通近战击退的两倍），随后进入约 100 tick
  冷却；冷却内或已经贴身时走普通近战。原版 RamAttackGoal 状态机、低头动画
  与冲撞音效未建模，距离/伤害/冷却均为近似值。
- 熊猫：主/隐藏基因、元数据 20/22、翻滚/坐下/仰卧/进食/喷嚏与礼物表、
  lazy/playful 速度、weak 伤害、aggressive 主动索敌均已接入。
- 雪傀儡/羊驼：RangedAttackGoal 射程改用原版 3D 距离判定（水平在射程内但垂直过高不射击，改为接近）。
- 旋风人：风弹远程、玩家贴脸时跳跃后撤。
- 唤魔者：尖牙按 1.21.11 `EvokerFangs.tick` 对齐（`--warmupDelay < 0`
  广播实体事件 4、`warmupDelay == -8` 在宽 0.9×高 0.8 受击盒内结算 6 点
  伤害、激活后 22 tick 移除）；10 秒恼鬼召唤冷却；召唤的恼鬼有 60 秒寿命并持久化。
- 幻术师：镜像隐身/失明法术 + 15 格弓箭射击（施法期间停止射击）。
- 劫掠兽：盾牌格挡近战 50% 眩晕 40 tick 后经 20 tick 咆哮窗口（第 10
  tick）对 4 格受击盒内非灾厄活体造成 6 点伤害并击退。
- 凋灵：半血召唤 3 只凋灵骷髅、阶段伤害倍率、每 20 tick 破坏周围
  低抗性方块（保留黑曜石/基岩等）。
- 末影龙：水晶治疗每 10 tick 合计恢复 1 点、仅 32 格内水晶绘制治疗光束；环绕/俯冲/栖息与火球路径仍为近似。

## 状态效果对 AI

- 速度/缓慢影响移动；跳跃提升放宽台阶；力量/虚弱影响近战伤害；
  中毒/凋零/再生周期结算，中毒不致死；隐身影响索敌；抗性影响受伤；
  抗火免疫火焰/岩浆伤害。
- 生物没有氧气模型，水下呼吸暂无 AI 效果；药水粒子由客户端根据效果状态播放。
- 状态效果仍缺逐效果对寻路/攻击冷却/目标选择的完整原版模拟。

## 生成

- `MaxMobs` 总上限 + 怪物/被动/水生/飞行类别上限（按比例近似）。
- 官方 `MobCategory` 已与 AI 行为字段 `passive` 分离：蜜蜂、山羊、熊猫、
  北极熊、狼、傀儡、村民等不会被当作 MONSTER；和平难度只清理官方 MONSTER。
  `TestVanillaMobCategoriesMatch12111` 与
  `TestPeacefulRemovesOnlyMonsterCategory` 覆盖类别和和平难度行为。
- 模拟距离：视距换算、最低 32 格；超出模拟距离的生物跳过移动 AI，
  仍保留基础效果结算。
- 反弃用：多数类别 128 格、WATER_AMBIENT 64 格；命名、驯服、牵引、载客和
  官方 `removeWhenFarAway=false` 的生物不会被距离清理。远离 32 格超过 600 tick
  后按原版 1/800 概率随机消失。
- 仍缺 per-chunk 密度、类别独立刷怪计时与真实客户端生成配额验证。
- 反弃用细项仍有已知边界：猫/豹猫年龄阈值、巡逻队例外、Piglin/僵尸村民的
  持久化条件尚未逐实体对拍。

## 验证

已覆盖（mi Linux）：

```text
TestZombiePathsAroundWall / TestMobFallsOffLedge
TestFindPath* / TestFindPath3D*
TestZombieGroupRemembersAttacker / TestMobRemembersMeleeAttacker
TestTamedWolfDefendsOwnerFromZombie / TestPolarBearParentsProtectCub
TestBeePollinatesCrop / TestVillagerOpensWoodDoor
TestEvokerSummonCooldown / TestWitherSummonsSkeletonsAtHalfHealth
TestRavagerRoar / TestPandaVariantMetadataAndMovement
TestMobCategoryCaps / TestMobSimulationDistanceMinimum
TestVanillaMobCategoriesMatch12111 / TestPeacefulRemovesOnlyMonsterCategory
TestMobRemoveWhenFarAwayPolicy / TestMobDespawnDistanceAndPersistence
TestMobJumpBoostAllowsHigherStep / TestMobAttackDamageEffects
TestAiTargetSightBlocksZombieThroughWall / TestAiTargetSightSkipsWalledNearestPlayer
TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer / TestAICreeperKeepsFuseWithNearbyFeline
TestAiAllayFlightStopsBeforeSolidWall / TestAiAllayFlightRoutesThroughDoorway
TestAIWitchAttackPotion* / TestWitchThrowsSplashPotion
go test ./...
go test -race ./...（2026-12-06）
```

未完成：真实 Minecraft 客户端视觉/音效验证（当前执行环境禁止启动游戏客户端）、
完整目标选择器优先级矩阵、全特殊生物逐项对拍；Allay 速度/寻路参数与苦力怕
躲避速度尚未逐帧对拍。女巫随机数已改为真实 `nextFloat()` 阈值比较。
