# 生物 AI Goal/Selector 迁移 TODO（Phase 2–5）

> 来源：fork 仓库 `ziyuan77-gev/gmcs` PR #1
> `refactor(server): 生物 AI Goal/Selector 架构（Phase 1）`
> head: `HYLi360/gmcs` 分支 `ai/goal-selector-phase1`
> commit: `9e9d3fb7`（2026-12-16）
>
> 说明：Phase 1 只建立 Goal/Selector、感知、上下文、注册表、轨迹测试和基准，
> **没有迁移任何生产生物**。下面把 Phase 2–5 拆成可执行 TODO；实际开工前先把
> Phase 1 合入目标分支，或把该分支 rebase/cherry-pick 到最新 `main`，再按本清单
> 逐家族迁移。不要一次性重写整个 `tickMobs`。

> **当前进度（2026-12-20 复核）**
> - Phase 1–6 家族迁移均已合入 `ziyuan77-gev/gmcs` main；除
>   `mobArmorStand` / `mobMannequin` 静态实体外，所有 `mobKind` 已注册
>   Goal/Selector 或 Brain/Activity（`TestAllMobKindsRegisteredOrStatic`）。
> - Phase 3 完成清理：`tickMobs` 内联 legacy AI 大分支及死 pre-hook 守卫已删除，
>   仅保留共享 pre-AI 与静态实体分支；文档勾选与实现同步。
> - Phase 4.2.1 全部敌对/下界生物已迁移（PR #40–#46）；4.1 结构化 sensors、
>   `doActivity`、完整 Activity 序列与通用 trace memory 已完成。
> - Phase 4.3/4.4 的 Brain 全家族 trace/benchmark 验证清单见下方。
> - Phase 5 的 5.1–5.6 已完成（PR #35–#39）。

> **阅读提示（2026-12-19 清扫）**：本文件是 Phase 2–6 迁移前的执行清单，
> 不是当前待办的独立来源。下面未勾选的 `[ ]` 多数是当时每个迁移 PR 的
> 前置/过程项（录 golden、benchmark、文档同步），已在 PR #2–#81 中执行；
> 当前实际残余以 `docs/AI_ARCH.md`、`docs/AI.md` 和文末“已知残余”为准。
> 若要重新启用某项，请在 `docs/TODO.md` 建独立任务并补证据，不要直接把
> 历史计划勾选当作完成。

---

## 0. 所有 Phase 的共同前置规则

每个生物/家族迁移都必须遵守：

- [x] **只迁移一个家族**：一次 PR 只迁移一组相关 `mobKind`，不同时改未迁移
      生物的 legacy 行为（Phase 2.3 PR #2 已按此执行）。
- [ ] **先录制 legacy golden**：在 `ai_trace_test.go` 添加该生物场景，用
      `UPDATE_AI_TRACE=1` 生成/更新 `internal/server/testdata/ai_trace.golden`。
- [ ] **确认性能不回归**：在 `BenchmarkMobAITick` 或新增 benchmark 中比较迁移前后
      `ns/op`、`allocs/op`；legacy 生物必须保持零额外分配。
- [ ] **不改变随机数消费顺序**：Goal 内只能用 `ctx.random()` / `ctx.nextInt(n)`，
      保持与原内联分支相同的 `s.nextRandom()` 调用次数和顺序。
- [ ] **Goal 不直接产生副作用**：不能用 `entityMu` 内直接广播包、写方块、生成实体/
      掉落、调用会加锁的世界 API；只能使用 `aiContext` 的 pending helper。
- [x] **删除或封锁 legacy 分支**：迁移后将对应 `if Kind == ...` 分支删除，或改成
      `panic` 防止双路径；2026-12-18 已删除 `tickMobs` 内的内联 legacy AI 大分支
      及 pre-hook 死守卫，仅保留共享 pre-AI 与静态实体分支。
- [x] **回滚方式**：全部非静态 kind 已迁移并删除 legacy 回退分支；回滚需回退
      对应 commit，而不是删注册后悄悄退回旧内联逻辑。
- [ ] **测试通过**：
      - `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`
      - 对应生物既有测试
      - `go vet ./internal/server`
      - 最终全量 `go test ./internal/server -count=1`
- [ ] **文档同步**：更新 `docs/AI_ARCH.md` 的迁移清单、`docs/AI.md` 的实现现状与
      已知限制。

---

## Phase 2：敌对基础生物（僵尸 / 骷髅 / 苦力怕 / 蜘蛛）

目标：把最常用、行为相对独立的四类敌对生物迁移到 Goal/Selector，验证框架能承载
“目标选择 → 移动 → 攻击/特殊状态”的完整链路。

### 2.1 迁移前准备

- [ ] 确认 Phase 1 的 `ai_core.go`、`ai_registry.go`、`ai_context.go`、
      `ai_sensing.go` 已存在并能在当前 `main` 编译。
- [ ] 为以下场景先在 legacy 路径录制 trace golden：
  - [ ] `zombie_wall`：玩家隔墙，验证目标选择与寻路绕墙。
  - [ ] `skeleton_bow`：骷髅在射程内拉弓/射箭与侧向走位。
  - [ ] `creeper_cat`：猫/豹猫靠近时苦力怕躲避且不追击玩家。
  - [ ] `spider_day`：蜘蛛昼伏夜出/攀爬。
  - [ ] 可补充 `zombie_door`：困难难度破门；`creeper_swell`：膨胀/衰减/爆炸。
- [ ] 为僵尸、骷髅、苦力怕、蜘蛛各记录基线 `BenchmarkMobAITick` 数据。

### 2.2 公共 Goal 组件

- [ ] 在 `ai_core.go` 或新增 `ai_goals_common.go` 中实现可复用 Goal：
  - [ ] `goalNearestAttackablePlayer`：使用 `ai_sensing.go` 的可见玩家目标，保留
        `TargetName` 保留策略、`mustSee` 视线与隐身 2 格内规则。
  - [ ] `goalHurtBy`：处理 `HurtByName` / `HurtByMobID` 与 10 秒失效。
  - [ ] `goalRandomStroll`：没有目标时游荡，复用现有 `WanderX/Y/Z`、
        `WanderTicks`，保持随机数消费次数。
  - [ ] `goalMeleeAttack`：贴近后按现有 `mobAttackWindupTicks` /
        `mobAttackCooldown` 与 `pendingAttack` 结算。
  - [ ] `goalLookAtPlayer`：仅在未移动时转向，复用 `tickMobLook`。
- [ ] 确认 `aiContext` 的 pending 队列能覆盖：
  - [ ] `pendingAttack`
  - [ ] `pendingMove`
  - [ ] `mobEnvironment`（音效/粒子/动画事件）
  - [ ] 世界方块变更（如僵尸破门、苦力怕爆炸）对应的 pending 结构
- [ ] 为 selector 补充测试：
  - [ ] 同 flag 互斥（移动类 Goal 不能同时运行两个）。
  - [ ] 高优先级抢占低优先级并能正确 `Stop`。
  - [ ] `CanContinue` 失败后正确重新选择。
  - [ ] `NoAI` 下所有 goal 不启动、不消费随机数、不排队副作用。
  - [ ] `goalTarget` 只能进入 target selector。

### 2.3 僵尸家族（主批次已完成；扩展变体已由后续 PR 迁移）

> 状态：**主批次已完成**，fork PR #2（合并提交 `5891dd1a`）。
> 只迁移 `zombieFamily` 一组：`mobZombie`、`mobHusk`、`mobDrowned`、
> `mobZombieVillager`；未同时迁移其他家族或修改未迁移生物的 legacy 行为。

实现位置：`internal/server/ai_zombie.go`、`ai_context.go`、`entity.go`。

- [x] 注册目标（`goalZombieTarget`，target selector）：
  - [x] 玩家目标：复用 `senseMob`，最近可见玩家；保留 `TargetName` 不抖动。
  - [x] `HurtByName` 攻击者覆盖（在 followRange 内）；保留目标覆盖。
  - [x] 成年僵尸猎物：村民/流浪商人/铁傀儡/雪傀儡（`nearestZombiePreyLocked`）；
        玩家更近时让位给玩家目标；幼年不选猎物。
  - [x] 中立/被动/创造/旁观/隐身规则复用 `senseMob` 与 `mobNeutralUntilProvoked`
        过滤。
- [x] 注册行为（`goalZombieCore`，behavior selector）：
  - [x] 猎物优先 → 玩家近战 → 无目标游荡；`Start`/`Tick` 同帧执行以匹配
        legacy 首帧。
  - [x] 近战攻击：保留 `mobAttackWindupTicks` / `mobAttackCooldown` /
        `m.WasInRange` / `pendingAttack`，以及攻击后的冷却递减顺序。
  - [x] 地形寻路：`navigateMob`；卡住 `StuckTicks` 侧移、`tickMobLook`、移动/
        朝向同步均保持 legacy 顺序。
  - [x] Drowned 三叉戟远程分支（3–10 格、速度 1.5、冷却与近战回退）；
        无三叉戟时走近战且不破门，与 legacy 一致。
  - [x] 木门交互：困难难度 + `mobGriefing` 下按 `BreakDoorGoal` 240 tick 破门，
        保留敲门事件/破坏进度包；`aiContext` 新增破门队列。
  - [x] 僵尸增援/群体仇恨保持原伤害路径（`alertZombieGroupWithReinforcementLocked`），
        未被迁移改变；既有增援测试通过。
  - [x] 幼年跟随（无目标且成年同类在 8 格内距离 >3 时跟随）。
  - [x] 僵尸踩海龟蛋（`ai_zombie_egg.go`）：已接入 `goalZombieCore`，
        破坏进度包经 `zombieEggBreaks`/年龄包队列解锁后结算（PR #56，
        `f83` 测试）。
- [x] 公共挂接点：Goal 挂接点移到反弃用、模拟距离、环境/流体/气泡柱与
      `NoAI` 等公共前置逻辑之后，迁移生物不绕过共享结算；未注册生物行为不变。
- [x] 删除 legacy 僵尸专属分支/调用：Phase 2.7（PR #6）已删除僵尸猎物
      legacy 调用与未使用的 `tickZombiePrey`；Goal 挂接为唯一入口。
- [x] 扩展同家族（后续随 PR #46 迁移完成）：
  - [x] `mobZoglin`（活体猎物 + 近战）
  - [x] `mobZombifiedPiglin`（未激怒中立 + 群体仇恨）
  - [x] `mobPiglinBrute`（敌对近战）
  - [x] `mobHusk`、`mobDrowned`、`mobZombieVillager` 已随主批次迁移。
- [x] 测试：
  - [x] 既有 `TestZombie*`、`TestZombiePathsAroundWall`、
        `TestZombieGroupRemembersAttacker`、破门/增援、
        `TestDrowned*`、`TestHusk*` 等通过。
  - [x] 迁移前 trace golden `zombie_wall` / `zombie_door` 保持不变。
  - [x] 新增 `TestPhase23ZombieFamilyGoalRegistered`、
        `TestPhase23ZombieGoalTargetResolution`。
  - [x] 新增 `zombie_attack_villager` trace 场景（PR #56）。
- [x] 验证：`go vet ./internal/server`、定向测试与
      `python scripts/test-groups.py --verify` 通过；CI 已由标签
      `ci-zombie-5891dd1a` 触发（运行 50042233191）。

### 2.4 骷髅家族（mobSkeleton / mobStray / mobBogged / mobWitherSkeleton）

> 状态：**已完成**，fork PR #3（提交 `2bcdb3fe`）。
> 实现文件：`internal/server/ai_skeleton_goal.go`；不改动 `mobParched` /
> `mobPillager` 与其他家族 legacy 行为。

- [x] 注册目标：
  - [x] 玩家目标（默认 16 格，可见性 + 保留目标）。
  - [x] 反击攻击者。
  - [x] 必要时保留 `NearestAttackableTargetGoal` 的仇恨与目标优先级。
- [x] 注册行为：
  - [x] 弓骷髅远程射击：复用 `ai_skeleton.go` 的 `skeletonStrafeStep`、
        射击冷却与箭矢生成；保持箭矢速度/伤害/药箭附加效果。
  - [x] 近战骷髅分支：`mobWitherSkeleton` 等走近战追击。
  - [x] 贴脸后退/侧向走位：保留 `ai_skeleton.go` 现有奇偶 ID 绕行方向作为
        过渡，逐步替换为状态化方向。
  - [x] 太阳下燃烧、火焰免疫与下界变体不改。
  - [x] `mobBogged` 药箭、`mobStray` 缓慢箭、`mobWitherSkeleton` 凋零效果
        保持现有 `arrows.go` 映射。
- [x] 测试：
  - [x] 原有 `TestAISkeleton*`、`TestSkeleton*`。
  - [x] trace：`skeleton_bow`。
  - [x] 新增 `TestGoalSkeletonStrafe`（走位方向/距离/速度）。
  - [x] 验证箭矢 RNG 消费顺序与 legacy 一致。

### 2.5 苦力怕（mobCreeper）

> 状态：**已完成**，fork PR #4（提交 `f8f74bc9`）。实现文件：
> `internal/server/ai_creeper_goal.go`。

- [x] 注册目标：
  - [x] 玩家目标（可见、近身追击）。
  - [x] 被攻击反击/保留目标按现有规则。
- [x] 注册行为：
  - [x] 躲避猫/豹猫：复用 `ai_creeper_avoid.go`，6 格内发现猫/豹猫远离，
        且本 tick 不追击玩家；已点燃不取消引信、不躲避。
  - [x] 追击与膨胀：复用 `creeperSwellStep`，实现 3 格内开始膨胀、
        3–7 格保持、>7 格衰减、30 tick 引信爆炸。
  - [x] 失去视线/离开范围时的膨胀保持与衰减。
  - [x] 爆炸副作用继续走 `pendingExplosion`，保留难度/生物破坏规则与
        死亡不掉落音乐唱片条件。
- [x] 测试：
  - [x] `TestAICreeper*`、`TestF38AICreeper*`。
  - [x] trace：`creeper_cat`、`creeper_swell`。
  - [x] 验证爆炸不会在 `entityMu` 内执行。

### 2.6 蜘蛛（mobSpider / mobCaveSpider）

> 状态：**已完成**，fork PR #5（提交 `268e9ff9`）。实现文件：
> `internal/server/ai_spider_goal.go`。

- [x] 注册目标：
  - [x] 白天/光照条件下不主动追击玩家，夜晚/暗处主动追击；保留洞穴蜘蛛
        与普通蜘蛛的差异。
  - [x] 被攻击反击/保留目标。
- [x] 注册行为：
  - [x] 近战追击与攻击。
  - [x] 攀爬：复用 `ai_spider.go` 的 `spiderClimbStep`（探测碰撞后抬升
        0.2 格并在墙顶停止）；保持 `Spider` 的攀爬碰撞/视线判定。
  - [x] 洞穴蜘蛛命中中毒效果（7 秒）走 `mobAttackEffectFor`。
- [x] 测试：
  - [x] `TestSpider*`、`TestF38AISpider*`。
  - [x] trace：`spider_day`、`spider_climb`。

### 2.7 Phase 2 完成标准

- [x] 僵尸、骷髅、苦力怕、蜘蛛均已 `registerGoalMob` 注册（PR #2–#5）。
- [x] 迁移生物 legacy 专属分支已清理/封锁：PR #6 删除蜘蛛白天中立、苦力怕
      躲避调用、僵尸猎物调用、Drowned/Skeleton/Creeper legacy case；保留
      `mobPillager`/`mobParched` 等未迁移 legacy。
- [x] 对应 trace golden 通过（`TestMobAITrace` 含 zombie_wall/zombie_door、
      skeleton_bow、creeper_cat/creeper_swell、spider_day/spider_climb 等）。
- [x] `BenchmarkMobAITick` 同机对比：Phase 1 基线约 `1.08–1.57 ms/op`、
      `19–24 allocs/op`，收尾后约 `0.71–0.74 ms/op`、`18 allocs/op`。
- [ ] 完整 `go test ./internal/server -count=1`：已由 PR #6 合并触发 CI
      run `50052066744`（排队中），待 CI 最终完成确认。
- [x] 更新 `docs/AI_ARCH.md` 迁移进度表，标记 Phase 2 完成。

---

## Phase 3：被动/中立生物

目标：迁移没有复杂 Brain 的普通动物、中立生物与可驯服生物，统一游荡、逃跑、
繁殖/成长、跟随主人/父母、随机看向玩家等行为。

### 3.1 公共被动 Goal

- [x] 公共被动行为落到 `ai_passive.go`，按共享 helper 组合而非每 kind 复制：
  - [x] `goalPassiveCore` + `passiveDefaultStep`：不动/坐下/幼年跟随成年同类/
        panic 逃跑/随机游荡；水生由 `goalAquaticCore` 复用三维游动。
  - [x] `passiveTail`：末影人 teleport/carry/leave（保持 leave 的 RNG 消费）、
        兔子跳跃、卡住侧移、冷却、看向玩家与位置/朝向同步。
  - [x] `goalTameable` 等驯服/跟随主人行为由猫/鹦鹉/狼的 core 与 pre-AI 保留；
        商队羊驼牵引由既有 `llama_caravan.go` pre-AI 保留。
  - [x] 公共躲避（豹猫 `tickOcelotAvoid`、猫/狼的目标过滤）迁入对应 core 或
        pre-AI，保持原优先级。
  - [x] 繁殖/成长保持共享 pre-AI 逻辑（`LoveTicks`/`BreedCooldown`/`findBreedPartner`/
        `ageTicks`）；喂食加速与幼年成长语义未改变，`goalBreed` 未拆成独立 Goal
        以免影响所有 ageable 生物。

### 3.2 普通陆生动物

覆盖：

- [x] `mobCow`、`mobPig`、`mobSheep`、`mobChicken`、`mobRabbit`、`mobMooshroom`
- [x] `mobHorse`、`mobDonkey`、`mobMule`、`mobCamel`、`mobSkeletonHorse`、
      `mobZombieHorse`、`mobStrider`
- [x] `mobGoat`（Phase 3.3b；保留 `goatRamStep` 冲刺/冷却/强击退与贴身近战）
- [x] `mobSniffer`、`mobArmadillo`（保留嗅探挖掘、犰狳蜷缩/窥视/展开状态机）
- [x] `mobTurtle`（产卵/沙滩寻路）
- [x] `mobWanderingTrader`（夜晚隐身药水、白天牛奶、躲避敌对生物）
- [x] `mobVillager`（工作/休息日程、恐慌、交易交互）
- [x] `mobTraderLlama`（商队牵引 + 箱子/地毯交互不变）
- [x] Phase 3.2 补充：`mobFox`、`mobBat`、`mobHappyGhast`（`ai_passive.go` 的
      `goalFoxCore`/`goalBatCore`/`goalFlyingHover`）；`mobCod`、`mobSalmon`、
      `mobTropicalFish`、`mobPufferfish` 保留 Phase 6.1 Brain
      （`ai_brain_fish.go`，不与 Goal 重复注册）

每个动物按需组合 Goal，不要为每个 kind 复制一套：

- [x] 确认 `stats.passive` / `stats.ageable` / `stats.aquatic` / `stats.flying`
      对应分支替换为注册的 Goal（非静态 mobKind 覆盖率由
      `TestAllMobKindsRegisteredOrStatic` 守卫）。
- [x] 幼年跟随与繁殖、成长保持 `ageTicks` 现有语义。
- [x] 鸡下蛋/兔子跳跃/羊吃草/牛哞/猪骑乘等既有副作用继续通过 pending 队列。
- [x] 测试：`TestBreedTwoCowsSpawnsBaby`、`TestFeedBabyCowSpeedsGrowth`、
      `TestBabyFollowsParent`、`TestMobCategoryCaps`、山羊/熊猫/犰狳相关测试，
      以及 `TestPassiveMobAITrace` 16 场景（含 Phase 6.1 `cod_water`）。

### 3.3 中立/防御型生物

- [x] `mobWolf`
  - [x] 主人保护：主人被攻击时反击攻击者；主人攻击目标时协助（`senseMob`）。
  - [x] 10 格内敌对生物防御、坐下/跟随主人、驯服/项圈/狼铠。
  - [x] 离开水体抖水、尾巴角度同步保持不变。
- [x] `mobCat` / `mobOcelot`
  - [x] 未信任豹猫躲避玩家；信任后停止躲避。
  - [x] 猫对幻翼嘶嘶/躲避。
  - [x] 猫的坐下/跟随主人/起床（若有）。
- [x] `mobParrot`
  - [x] 模仿附近敌对生物音效与冷却。
  - [x] 肩乘/下肩、跳舞（客户端本地动画）、飞行游荡/跟随主人。
- [x] `mobPanda`
  - [x] 主/隐藏基因行为差异：lazy 仰卧、playful 翻滚、worried 雷雨坐下、
        weak 喷嚏、aggressive 主动攻击。
  - [x] 进食状态机与打喷嚏惊吓周围熊猫。
  - [x] 繁殖基因继承。
- [x] `mobPolarBear`
  - [x] 幼崽受击时成年个体同步仇恨；成年主动攻击玩家/其他 target 按原版。
- [x] `mobLlama`
  - [x] 商队牵引、箱子/地毯、强度决定箱子列数；羊驼唾液远程攻击。
- [x] `mobBee`
  - [x] 花朵扫描/授粉/归巢/停留/honey_level；飞行避障与蜇刺后死亡。
- [x] `mobIronGolem` / `mobSnowGolem`
  - [x] 敌对生物索敌与村民/主人保护；雪球远程；铁傀儡村庄巡逻。
  - [x] 铁傀儡修复/ OfferFlower 若后续实现，放独立子任务。
- [x] `mobEnderman`
  - [x] 玩家注视触发愤怒（保留 8°、24 格、视线判定）。
  - [x] 随机/受击传送、`endermanPickup`/`endermanLeaveBlock` 队列副作用。
  - [x] 携带方块 `canSurvive` 与实体碰撞校验。
- [x] `mobPiglin` / `mobHoglin`（同时属于 Phase 4.2.1）
  - [x] 金甲中立、群体仇恨、幼年避战、猪灵狩猎疣猪兽。
  - [x] 猪灵拾取金锭/交易（`tickPiglinBarterPickupLocked`）。
  - [x] 疣猪兽主世界 15 秒转化僵尸疣猪兽。
  - [x] 已在 PR #46 以 Goal/Selector 完成（`mobPiglin`、`mobPiglinBrute`、
        `mobHoglin`、`mobZoglin`、`mobZombifiedPiglin`）。
- [x] `mobDolphin`（Phase 4 已迁移 Brain）
  - [x] 水面换气、海豚优雅、玩家附近引路（PR #49/#54，Brain/Activity）。
- [x] 测试：每个迁移家族至少 1 个 trace golden + 既有行为测试；
      重点防止 RNG 消费顺序和坐下/驯服状态回归；`TestNeutralMobAITrace`
      11 场景、`TestPassiveMobAITrace` 16 场景通过。

### 3.4 Phase 3 完成标准

- [x] 所有 `stats.passive` 且非 Brain 生物通过 `registerGoalMob`
      （`TestPhase3PassiveNeutralCoverage` + `TestAllMobKindsRegisteredOrStatic`）。
- [x] 驯服/繁殖/成长/幼年跟随/逃跑/游荡均有 Goal 级测试/trace
      （繁殖仍为共享前置逻辑，由 `cow_breed` 等覆盖）。
- [x] legacy 被动大分支已删除：`tickMobs` 挂接点之后的 legacy AI 分支已移除，
      pre-hook 中铁傀儡/雪傀儡/狼的 `tick == nil` 死分支同步删除；仅保留共享
      pre-AI 与 `mobArmorStand`/`mobMannequin` 静态分支。
- [x] 全量 `go test ./internal/server -count=1` 与 benchmark 通过（见收尾记录）。

---

## Phase 4：Brain / Activity 生物

目标：为带原版 Brain/Activity 系统或复杂状态机的生物预留并落地 `mobAISpec.brain`
扩展点，把复杂目标选择/状态迁移到可测试的状态机，而不是继续堆叠 `if Kind ==`。

### 4.1 先定义 Brain 接口

> 状态：**接口与收尾已完成**（`ai_brain.go`，PR #8/#52 + 通用 trace memory）。
> - 已完成：`brainActivity` 枚举、`brainSpec`/`brainActivitySpec`、
>   `registerBrainMob`、优先级抢占与 stop 清理、默认 `senseMob` 传感器回调、
>   per-mob memory 使用 mob 字段（无每 tick map/闭包）、所有副作用走
>   `aiContext` pending 队列、`aiBrainSensors` 统一快照、`(*aiContext).doActivity`
>   入口、通用 `aiBrainMemory` trace 快照，以及抢占/stop/记忆过期/
>   IDLE→WORK→PLAY→REST→PANIC→IDLE 全序列测试。

- [x] 在 `mobAISpec` 中正式确定 `brain` 字段接口（Phase 1 仅预留）：
  - [x] `activities`：CORE / IDLE / WORK / PLAY / REST / PANIC / FIGHT / HUNT / PLAY_DEAD。
  - [x] `memory`：`mob` 上存放的简单枚举/计时字段，禁止每 tick 分配 map。
  - [x] `sensors`：新增 `aiBrainSensors` 结构化快照（玩家感知复用 `senseMob`，
        并记录主手物品/脚下方块/生命/仇恨/时间/天气/水域状态），默认在每个
        Brain tick 由 `senseBrainSensors` 填充；测试 `TestBrainSensorSnapshot`。
  - [x] `doActivity`：新增 `(*aiContext).doActivity` 统一执行入口，
        `tickBrainActivity` 通过它调用 Activity 低层 behavior。
  - [x] 所有世界副作用仍通过 `aiContext` 排队。
- [x] 为 Brain 增加 trace 支持（记录 activity、memory 关键字段、位置、目标）：
      `hashMobTrace` 记录 `brainActivity`，并通过 `brainSpec.memory` 读取通用
      `aiBrainMemory`（state/timer/targetID/cooldown）快照，不再为每个生物追加
      专用字段；Frog/Pufferfish 已接入，`TestBrainTraceMemorySnapshot` 覆盖。
- [x] 增加 Brain 单元测试：
  - [x] 活动切换顺序：`TestBrainFullActivitySequence` 覆盖
        IDLE → WORK → PLAY → REST → PANIC → IDLE 全序列及 Stop/Start。
  - [x] 记忆过期/刷新：`TestBrainActivityPriorityPreemptionAndMemoryExpiry`。
  - [x] 高优先级行为抢占与停止清理：同上。

### 4.2 迁移候选与拆批

建议按复杂度拆成三个小 PR：

#### 4.2.1 中级敌对/下界生物

> 状态：**全部候选已迁移 Goal/Brain**（PR #40–#46）；部分原版专属法术/交互
> 仍按既有近似保留在已知残余中。`mobArmorStand`/`mobMannequin` 为静态实体
> 不注册 AI，其余 `mobKind` 均已注册 Goal 或 Brain。

- [x] `mobPiglin` / `mobPiglinBrute` / `mobHoglin` / `mobZoglin`
      （PR #46；`ai_piglin_family_goal.go`）
  - [x] 迁移到 Goal/Selector：`neutralTargetGoal` + `neutralMeleeCore`；
    Piglin 使用 `piglinCoreGoal` 先执行狩猎疣猪兽，再近战/游荡。
  - [x] 保留金甲中立过滤、以物易物 pre-AI、群体愤怒/增援、猪灵幼年跟随；
    Hoglin 15 秒主世界转化与排斥方块 pre-AI；Zoglin 猎物 pre-AI；
    ZombifiedPiglin 中立/群体仇恨、PiglinBrute 近战。
  - [x] 测试：`f78_ai_phase4_piglin_family_test.go` 与现有 Piglin/Hoglin/
        Zoglin 测试通过。
- [x] `mobWarden`（PR #40；`ai_brain_warden.go`）
  - [x] Brain FIGHT/IDLE：愤怒累积/黑暗脉冲、声波射程蓄力 34 tick/100 tick
        周期（穿墙目标支持 attacker/retained 回退）、近战/寻路。
  - [x] 测试：`f72_ai_phase4_warden_test.go`；全部 Warden 测试通过。
- [x] `mobBreeze`（PR #41；`ai_brain_breeze.go`）
  - [x] Brain FIGHT/IDLE：风弹冷却/射程、贴脸跳跃避障后撤、视线受阻滑行。
  - [x] 测试：`f73_ai_phase4_breeze_test.go`；全部 Breeze 测试通过。
- [x] `mobEvoker` / `mobVex`（PR #42；`ai_brain_evoker_vex.go`）
  - [x] Brain FIGHT/IDLE：尖牙冷却/召唤 3 只恼鬼/16 格 8 只上限、恼鬼飞行
        近战与盘旋；寿命/尖牙/召唤副作用走既有队列。
  - [x] 测试：`f74_ai_phase4_evoker_vex_test.go`；全部 Evoker/Vex 测试通过。
- [x] `mobRavager`（PR #43；`ai_brain_ravager.go`）
  - [x] Brain FIGHT/IDLE：2.2–8 格咆哮 6 伤害/击退、200 tick 冷却、灾厄免疫、
        全体玩家+nearby mobs，近战/寻路。
  - [x] 测试：`f75_ai_phase4_ravager_test.go`；全部 Ravager 测试通过。
- [x] `mobGiant` / `mobIllusioner` / `mobCamelHusk` / `mobParched`
      （PR #45、#37、#36）
  - [x] Giant/Illusioner 迁移 Brain FIGHT/IDLE 通用近战/游荡；保留 Illusioner
        Raider prey pre-AI；PR #53 补充幻术师 180 tick 失明/隐身法术轮换，
        `f81` 测试。已知残余：镜像分身实体仍未建模。
  - [x] CamelHusk 迁移 Goal（Phase 5.4），Parched 迁移 Brain（Phase 5.3）。
- [x] `mobPillager`（PR #44；`ai_brain_pillager.go`）
  - [x] 迁移 Brain FIGHT/IDLE：弩箭射程/冷却/贴脸后退/寻路，保留 Raider prey
        pre-AI；新增 `f76` 测试。

#### 4.2.2 水域/两栖与特殊交互

- [x] `mobAxolotl`（Brain 已迁移：PR #10、#21；`ai_brain_aquatic.go`）
  - [x] PLAY_DEAD 装死 200 tick、IDLE 水中/陆上移动、HUNT 8 格索敌并攻击
        `axolotl_always_hostiles` / `axolotl_hunt_targets`、
        对玩家持水桶交互。
- [x] `mobFrog` / `mobTadpole`（Brain 已迁移：PR #8；`ai_frog_brain.go`）
  - [x] 舌头捕食（10 格、6 tick 捕获、100 tick 冷却、酷似青蛙食物标签）、
        蝌蚪成长、青蛙变体与蛙明灯。
- [x] `mobAllay`（Brain 已迁移：PR #13；`ai_brain_allay.go`）
  - [x] WORK 取物/投递、PLAY/IDLE 跳舞与盘旋、复制/喜欢玩家记忆；
        保持现有三维飞行避障与装备同步。
- [~] `mobDolphin`（Brain 已迁移：PR #10、#49；`ai_brain_aquatic.go`）
  - [x] 海豚的恩惠效果（`dolphin.go`，周期性刷新附近水中玩家）。
  - [x] 水面换气：4800 tick 氧气、头部露出水面重置、耗尽后每 20 tick 2 点
        溺水伤害（PR #49，`f79` 测试）。
  - [x] 玩家附近引路：喂食生鳕鱼/生鲑鱼后查询最近 buried_treasure 并记录
        1200 tick 引路目标，水中游向目标（PR #54，`f82` 测试）；玩家离开/
        到达/冷却后清除。
- [x] `mobSquid` / `mobGlowSquid`（Brain 已迁移：PR #10、#21）
  - [x] 受击喷墨（普通鱿鱼 `squid_ink` / `squid.squirt`，发光鱿鱼
        `glow_squid_ink` / `glow_squid.squirt`）、方向游动；
        深海发光由客户端实体渲染自身发光（无需服务端状态）。
- [x] `mobGuardian` / `mobElderGuardian`（Brain 已迁移：PR #14、#15；
      `ai_brain_guardian.go`）
  - [x] 光束攻击（4/8 伤害）、远古守卫者挖掘疲劳；FIGHT/IDLE 与 followRange。
  - [x] 尖刺反弹：玩家近战命中守卫者/远古守卫者时反射 2 点伤害
        （PR #49，`f79` 测试）。
- [x] `mobShulker`（Brain 已迁移：PR #16；`ai_brain_shulker.go`）
  - [x] 开壳/闭壳 `DATA_PEEK_ID`（0–100）元数据同步、潜影贝弹射物、
        FIGHT/IDLE、受击传送/失支撑传送。

#### 4.2.3 Boss 级实体

- [x] `mobWither`（Brain 已迁移：PR #18、#19；`ai_brain_wither.go`）
  - [x] 阶段减伤、凋灵头颅齐射（阶段冷却 60/30/20）、半血召唤 3 只凋灵骷髅、
        每 20 tick 破坏周围低抗性方块、Boss 血条。
- [x] `mobEnderDragon`（独立 `dragonEntity`，不塞进 mobKind；PR #20）
  - [x] 独立 Brain 适配器 `ai_brain_dragon.go`：ORBIT 12 个环形路径点盘旋、
        DIVE 俯冲、PERCH 栖息/龙息、TAKEOFF 起飞；
        水晶治疗、龙火球/龙息云与 Boss 血条保持独立逻辑。
- [x] `mobElderGuardian` / `mobWarden` 等 Boss 血条/音乐/事件保持独立
      pending 通道（Wither/末影龙已有 `bossBarSnapshot`；守卫者光束走
      `aiQueues.sonicBooms`；凋灵破坏方块走 `aiQueues.witherBreaks`；
      未给无 Boss 血条的原版生物强加血条）。

### 4.3 Brain 迁移验证

- [ ] 每种 Brain 生物至少 2 个 trace 场景（正常活动 + PANIC/战斗切换）。
- [x] 性能测试：新增 `BenchmarkBrainMobAITick`（128 Frog，本机约
      3.99 ms/op、242 KB/op、70 allocs/op；字段式 memory 无 per-mob map）。
- [x] 现有所有特殊 AI 测试：
      `TestWarden*`、`TestBreeze*`、`TestEvoker*`、`TestVex*`、`TestRavager*`、
      `TestPiglin*`、`TestHoglin*`、`TestWither*`、`TestDragon*`、
      `TestFrog*`、`TestAxolotl*`、`TestShulker*`、`TestAllay*` 通过。

### 4.4 Phase 4 完成标准

- [x] `mobAISpec.brain` 接口落地并有真实生物使用（Frog/Tadpole/Aquatic 等）。
- [ ] 复杂生物的活动/记忆/传感器有单元测试和 trace golden（sensors/doActivity/
      通用 memory/benchmark/特殊 AI 测试已完成，仍缺全部 Brain 家族的 2 trace）。
- [x] 不存在每 tick 堆分配 Brain map/闭包（字段式 per-mob memory + aiQueues）。
- [x] 所有非静态 `mobKind` 已注册 Goal/Brain 或明确静态无 AI（Guardian/Dolphin
      等残余见对应条目）。

---

## Phase 5：1.21.11 新生物与专用 Goal

目标：补齐 1.21.11 新加入/重做的生物与 `SpearUseGoal` 等新行为，并纳入新框架。

### 5.1 新生物类型与基础数据核对

- [x] 对照 1.21.11 注册表和实体元数据审计表，逐项确认当前 `mobKind`：
  - [x] `mobNautilus`（鹦鹉螺）
  - [x] `mobZombieNautilus`（僵尸鹦鹉螺）
  - [x] `mobParched`（干尸）
  - [x] `mobCamelHusk`（骆驼尸壳）
  - [x] `mobZombieHorse`（僵尸马，已有基础类型，补全特殊 AI）
  - [x] `mobMannequin`（假人）
  - [x] `mobCopperGolem`（已在 `copper_golem.go` 有部分实现，核对是否需迁移）
  - [x] 其他 1.21.11 新增实体：检查 entity_type 注册表是否已有常量
- [x] 对每个新生物确认：
  - [x] `mobKinds` 的 health / walkSpeed / followRange / damage / category。
  - [x] 实体元数据索引与默认值（`entity_metadata_audit_test.go`）。
  - [x] 音效、掉落表、刷怪蛋、存档序列化。
  - [x] 生成池/群系与结构专属生成（如适用）。

### 5.2 鹦鹉螺 / 僵尸鹦鹉螺 AI

- [x] 鹦鹉螺：
  - [x] 水下三维游动、受击逃跑、坐骑/鞍与骑乘控制。
  - [x] 冲刺（`NautilusDashCooldown`/`NautilusDashing`/速度场）。
  - [x] 骑手呼吸效果刷新（`NautilusRiderEffectTicks`，每 40 tick 刷新 60 tick）。
  - [x] 驯服/食物标签与交互。
  - [x] 僵尸鹦鹉螺：
    - [x] 敌对目标选择、骑乘/冲刺（如原版有）、与僵尸马类似的主世界攻击行为。
    - [x] 检查 `zombie nautilus hostility and riding` 既有逻辑是否需迁入 Goal。
- [x] 测试：`mob_variants_test.go` / 既有鹦鹉螺测试 + 新增 trace
  `nautilus_dash`、`zombie_nautilus_attack`。

### 5.3 干尸（Parched）与 SpearUseGoal

- [x] 干尸：
  - [x] 敌对目标选择（沙漠/干燥环境相关，如适用）。
  - [x] 远程/近战武器行为、火焰/阳光免疫或伤害特性。
  - [x] 与 `mobParched` 已有箭矢/效果逻辑（`arrows.go` 中 parched 弱化）核对。
- [x] `SpearUseGoal` / 长矛使用行为：
  - [x] 核对 1.21.11 长矛物品、攻击距离、蓄力/投掷、骑乘/步行分支。
  - [x] 新增 `goalSpearUse` 或动作 helper，所有副作用走 `aiContext`。
  - [x] 确认玩家与生物共用哪些武器判定，避免重复实现。
  - [x] 单元测试：距离边界、目标丢失、冷却、骑乘状态。

### 5.4 骆驼尸壳与僵尸马

- [x] `mobCamelHusk`
  - [x] 敌对/中立属性、目标选择、冲刺/坐骑行为与骆驼差异。
  - [x] 沙漠生成/持久化/掉落。
- [x] `mobZombieHorse`
  - [x] 敌对还是可骑乘、与骷髅马/僵尸马生成路径、骑乘控制。
  - [x] 冲刺/跳跃/水中行为如已有则保持。
- [x] 测试：现有 `mob_camel_dash_test.go`、`mob_bat_horse_test.go` + trace。

### 5.5 假人（Mannequin）与铜傀儡

- [x] `mobMannequin`：
  - [x] 确认是否为静态展示实体/非 AI 生物；若是静态实体则补：
        元数据、姿势、装备槽、交互、持久化，不注册 Goal 生物。
  - [x] 若为可行动实体：补基础 AI、碰撞与交互测试。
- [x] `mobCopperGolem`：
  - [x] 核对现有 `copper_golem.go`（拾取/投递/铜箱/氧化/雕像）是否已覆盖；
        将移动/目标选择迁入 Goal/Selector，保留现有副作用队列。
  - [x] 铜傀儡 3 秒检查动画/开箱动画等未实现项按原版数据决定是否纳入。

### 5.1 审计结论

- [x] 1.21.11 新增实体常量/属性/元数据已核对：`mobNautilus`、`mobZombieNautilus`、
      `mobParched`、`mobCamelHusk`、`mobZombieHorse`、`mobMannequin`、
      `mobCopperGolem` 均已在 `mobKinds` 与 `entity_metadata_audit_test.go` 中覆盖；
      刷怪蛋、掉落表、存档、刷怪池/结构来源由现有 `f23*`、`f24*`、`f25*`、
      `TestMobMetadataMatchesVanillaSchema`、`TestSpawnEggs`、`spawn_egg_test.go`
      与持久化测试覆盖。
- [x] 其余 1.21.11 实体类型常量（如 `mobCreaking`、`mobCamelHusk` 等）已确认
      存在于注册表/元数据审计表；没有新增未登记的 entity_type。

### 5.2/5.3/5.4/5.5 实现摘要

- [x] Phase 5.2（PR #35）：新增 `ai_brain_nautilus.go`，Nautilus/ZombieNautilus
      迁移 Brain CORE；保留冲刺/骑手呼吸/陆地窒息/交互与 ChargeAttack；
      trace `nautilus_dash`、`zombie_nautilus_attack`，测试 `f68`。
- [x] Phase 5.3（PR #36）：新增 `ai_brain_parched.go` 与 `spear.go`：
      Parched Brain FIGHT/IDLE（15 格/难度冷却/Weakness 箭）；
      `goalSpearUse` + 玩家蓄力释放共用锥形/距离/视线/冷却/骑乘判定；
      trace `parched_bow`，测试 `f69`。
      说明：1.21.11 长矛是 consumable 蓄力突刺而非独立投掷物；未建模客户端
      前冲位移与 lunge 附魔动画，服务端按共享判定结算。
- [x] Phase 5.4（PR #37）：`mobCamelHusk` 加入 `passiveLandKinds` 复用
      Goal/Selector，保留双乘客/鞍/冲刺/食物；`mobZombieHorse` 已由 Phase 3
      Goal 覆盖；trace `camel_husk_wander`、`zombie_horse_wander`，测试 `f70`。
- [x] Phase 5.5（PR #38）：新增 `ai_copper_golem_goal.go`，铜傀儡取物/投递/
      氧化/雕像/交互接入 Goal，事务经 `aiQueues.copper*`；`mobMannequin`
      静态实体不注册 AI 并加回归检查；trace `copper_golem_wander`，测试 `f71`。
      铜傀儡 3 秒检查/开箱动画为客户端表现，未建模；服务端状态机已核对。

### 5.6 Phase 5 完成标准

- [x] 所有 1.21.11 新生物在实体注册表、元数据审计、存档、掉落、刷新逻辑中
      有测试覆盖。
- [x] 每个新增 AI/Goal 都有 trace 或行为测试；SpearUseGoal 有玩家/生物共用边界测试。
- [x] `go test ./internal/server -count=1`、`go vet ./internal/server`、
      `python3 scripts/test-groups.py --verify` 全部通过。
- [x] 更新 `docs/AI_ARCH.md`、`docs/AI.md`、`docs/TODO.md` 与兼容性说明。

## Phase 6：文档缺项的其余既有生物 AI（新分组）

> 说明：本分组来自对桌面 `todo-ai.md` 与仓库 `docs/todo-ai.md` 的逐项核对
> （两者在本分组加入前完全一致）。以下 `mobKind` 存在于 `internal/server/entity.go`
> 的 `mobKinds`，但未出现在 Phase 2–5 的迁移清单中，且尚未迁移到 Goal/Brain
> 或仍有原版 AI 行为缺失。按“一次一个家族”拆 PR；已有 legacy 特殊行为必须保留
> 或拆成独立测试后再迁移。

### 6.1 普通水生鱼群与河豚

- [x] `mobCod` / `mobSalmon` / `mobTropicalFish`（PR #24；`ai_brain_fish.go`）
  - [x] 迁移到 Brain IDLE 活动，复用 `aquaticIdleTick` 三维游动、
        受击 PanicTicks 加速、水体边界与尾部同步；保留原随机流消费顺序。
  - [x] 离水窒息：AirTicks 300，离水耗尽后每 20 tick 2 点溺水伤害。
  - [x] 测试 `f60_ai_phase6_fish_test.go` 与 trace golden：
        `fish_idle`、`fish_panic`。
- [x] `mobPufferfish`（PR #24；`ai_brain_fish.go`）
  - [x] 迁移到 Brain：PANIC（5 格内玩家或已膨胀）/IDLE。
  - [x] DATA_PUFF_STATE（索引 17，VarInt 0–2）状态机：3 格内逐级膨胀、
        3–5 格保持、5 格外逐级回落；状态变化同步元数据。
  - [x] 2.5 格内每 100 tick 施加 60 tick 中毒（走 `aiQueues.pufferPoison`）；
        膨胀时 1.5 格内每 20 tick 造成 1+state 接触伤害；离水窒息。
  - [x] trace golden：`puffer_inflate`。

### 6.2 下界 / 末地 / 洞穴敌对

- [x] `mobMagmaCube` / `mobSlime`（PR #28；`ai_brain_slime.go`）
  - [x] Brain FIGHT/IDLE：共用跳跃 AI（`PandaHopVelocity/GroundY` 弹道、
        按体型跳跃间隔、FIGHT 面向目标、IDLE 随机方向）、近战/冷却/同步。
  - [x] 体型初始化与战斗：Slime 最大生命 `size²`、伤害 `size`；
        MagmaCube 最大生命 `size²×4`、伤害 `2+size`；两者均同步
        `DATA_SIZE`（索引 16，VarInt）；死亡分裂沿用现有解锁后结算路径。
  - [x] 测试：`f64_ai_phase6_slime_test.go`、`TestMagmaCubeSplitsOnDeath`、
        `TestF32StorageSlimeSizeRoundTrip`；trace `slime_jump`、`magma_jump`。
- [x] `mobSilverfish`（PR #25；`ai_brain_cave.go`）
  - [x] Brain FIGHT/IDLE：followRange 内近战/寻路，空闲游荡；保留每 tick
        `nextRandom()%100` 藏身判定与 `silverfishCanHide` 移除逻辑。
  - [x] 受击唤醒计时继续由共享 pre-AI `tickSilverfishWake` 维护；保留
        `WakeUpFriendsGoal` 扫描/随机消费顺序。trace `silverfish_wander`。
- [x] `mobEndermite`（PR #25）
  - [x] Brain FIGHT/IDLE 迁移；保留末影珍珠生成（`arrows.go`）与既有
        近战/掉落/持久化行为。trace `endermite_wander`。
- [x] `mobBlaze`（PR #26；`ai_brain_nether_ranged.go`）
  - [x] Brain FIGHT/IDLE：4–24 格小火球、贴脸后退、地面寻路与冷却；
        保留投射物参数（type/flame/noDrop/speed/name）。trace `blaze_shoot`。
- [x] `mobGhast`（PR #26）
  - [x] Brain FIGHT/IDLE：8–32 格爆炸大火球、三维飞行避障与盘旋；
        保留投射物爆炸/火焰/不掉落。trace `ghast_shoot`。
- [x] `mobPhantom`（PR #27；`ai_brain_phantom.go`）
  - [x] Brain FIGHT/IDLE：三维飞行近战；阶段 D2 改为原版
        `PhantomAttackStrategyGoal` + `PhantomCircleAroundAnchorGoal` +
        `PhantomSweepAttackGoal` 语义：5–15 格半径、-4..5 高度偏移、15° 步进、
        5 tick 初始 sweep、80–110 tick 周期，无目标/IDLE 同样盘旋；
        保留夜间失眠生成与猫嘶嘶。trace `phantom_swoop`。
  - [x] 日光燃烧（burn_in_daylight）与受击 PANIC 飞行逃跑已补齐（PR #58）；
        精确盘旋路径点/半径/高度/俯冲节奏已补齐（阶段 D2，f63/f84/trace）。

### 6.3 灾厄 / 女巫

- [x] `mobWitch`（PR #31；`ai_brain_witch.go`）
  - [x] Brain FIGHT/IDLE：3–10 格视线畅通发射喷溅药水、距离 <=3 时按原版
        顺序在需要时消费 `nextInt(100)` 决定虚弱、<3 格后退、其余寻路接近；
        饮用期间移动倍率 0，自饮冷却照常重置。
  - [x] 自饮状态机 `tickWitchDrinking` 保留在共享 pre-AI，保留 NoAI 女巫
        饮用/结束饮用与原有随机消费顺序；移除 legacy `case mobWitch`。
  - [x] 测试：`f65_ai_phase6_witch_test.go`、`TestWitch*`、`TestF46AIWitch*`、
        `TestF21AIWitch*`；trace `witch_attack`。
- [x] `mobVindicator`（PR #32；`ai_vindicator_goal.go`）
  - [x] 迁移到 Goal/Selector：`goalVindicatorCore`（priority 0）负责
        followRange 内近战/寻路与无目标 `passiveDefaultStep` 游荡；
        统一经 `passiveTail` 保持尾部 RNG/look/同步顺序。
  - [x] 村民/商人/铁傀儡目标继续由 pre-AI `tickRaiderPrey` 处理；
        持斧命中正面格挡的玩家时通过 `pendingAttack.disablesShield`
        在扣血前调用 `disableShield()` 禁用盾牌 5 秒。
  - [x] 测试：`f66_ai_phase6_vindicator_test.go`、`TestVindicatorType`
        （装备/刷怪笼/掉落路径核对）。
  - [x] 原版命名 "Johnny" 卫道士攻击非灾厄生物：Goal 内扫描最近非灾厄
        活体并近战/寻路（PR #50，`f80` 测试）。

### 6.4 夜行 / 飞行 / 特殊被动与中立

- [x] `mobFox`（贡献者 PR #29 Phase 3.2；`ai_passive.go` 的 `goalFoxCore`）
  - [x] 既有睡眠/panic/游荡/幼年跟随/尾部已接入 Goal；扑击 `tickFoxPounce`、
        睡觉状态 `tickFoxSleep`、叼物品/信任交互仍在共享 pre-AI 保留；
        既有狐狸行为测试与 `TestPassiveMobAITrace` (`fox_sleep`) 覆盖。
- [x] `mobBat`（贡献者 PR #29 Phase 3.2；`goalBatCore`）
  - [x] `tickBat` 移动/元数据/休息状态迁移到 Goal；`BatResting` 元数据与
        持久化保持；trace `bat_wake` 通过。
- [x] `mobHappyGhast`（贡献者 PR #29 Phase 3.2；`goalFlyingHover`）
  - [x] 自主飞行 `Yaw += 2` 盘旋与尾部迁移 Goal；载具/挽具/座椅逻辑保留在
        `vehicles.go`，既有载具测试与 trace `happy_ghast` 通过。
- [x] `mobCreaking`（PR #34；`ai_brain_creaking.go`）
  - [x] Brain CORE 活动接管：心脏绑定校验、裂纹/无敌计时、注视激活/冻结、
        followRange 内近战（冷却 40 tick）与游荡；冻结时跳过移动/攻击/尾部。
  - [x] NoAI 鸣骇者保留兼容前置结算，保持既有裂纹/心脏联动测试；
        既有 `TestCreaking*`、`TestF24Creaking*` 与 `f67` 测试通过。

### 6.5 非生物 AI 固定实体

- [x] `mobArmorStand`
  - 当前为静止展示实体（无移动/目标 AI），已有姿势、装备、交互、持久化与
    命令数据逻辑；**不注册 Goal/Brain**。
  - [x] 新增 `TestPhase6ArmorStandNoAIBranch` 回归检查（`f67`），确认
        `mobAISpecs[mobArmorStand]` 无 tick/brain/goals/targetGoals。

### 6.6 Phase 6 完成标准

- [x] Phase 6 列出的每个 `mobKind` 均已明确标记为：已迁移 Goal/Brain、确认
      无 AI、或残余项已记录（6.1–6.5）。
- [x] 上述生物均有行为或 trace 测试：f60–f67 与贡献者 `TestPassiveMobAITrace`
      / `TestNeutralMobAITrace` 覆盖；迁移生物保持 RNG 顺序（trace golden）。
- [x] 不引入每 tick map/闭包分配；Brain 使用 mob 字段保存 memory；
      销毁/分裂/掉落/方块副作用走 `aiQueues` 或既有锁外队列。
- [x] 桌面与仓库 `todo-ai.md` 同步更新，且 `docs/AI_ARCH.md`、`docs/AI.md`、
      `docs/TODO.md` 同步记录 Phase 6 状态。

---

## 推荐执行顺序（总览）

1. **先合 Phase 1**（或 cherry-pick `9e9d3fb7`）并修复与当前 `main` 的冲突。
2. Phase 2 先迁移 **僵尸 → 苦力怕 → 骷髅 → 蜘蛛**，每迁一个家族单独提交，
   保持可回滚。
3. Phase 3 先做**普通动物公共 Goal**，再迁驯服/中立生物，最后处理熊猫/蜜蜂/
   猪灵等复杂状态。
4. Phase 4 先落 **Brain 接口 + 1 个最简单 Brain 生物**验证设计，再拆批迁移。
5. Phase 5 先核对 1.21.11 注册表/元数据缺口，再做新生物与 `SpearUseGoal`。
6. Phase 6 补齐文档缺项的既有生物：先做鱼群/史莱姆岩浆怪公共移动，
   再迁女巫/卫道士/幻翼/蝙蝠/狐狸/苦力怕相关特殊 legacy 行为。

## 每个小 PR 的 PR 模板检查

- [ ] 迁移了哪些 `mobKind`？
- [ ] legacy 分支删除了吗？回滚方式是什么？
- [ ] 新增了哪些 trace 场景与 golden？
- [ ] benchmark 前后数据（ns/op、allocs/op）？
- [ ] RNG 消费顺序是否与 legacy 一致？如何证明？
- [ ] 是否引入了新的每 tick 分配或锁？
- [ ] `go test ./internal/server -count=1`、`go vet`、test-groups verify 是否通过？

---

## 已完成记录

### 2026-12-17：Phase 2.3 僵尸家族

- fork PR：#2 `feat(ai): 迁移僵尸家族到 Goal/Selector（Phase 2.3）`
- 合并提交：`5891dd1a`（fork `main`）
- 分支同步提交：`4357593f`（`ziyuan77-mod-ai`）
- 迁移 `mobKind`：`mobZombie`、`mobHusk`、`mobDrowned`、`mobZombieVillager`
- 新增文件：
  - `internal/server/ai_zombie.go`
  - `internal/server/f48_ai_phase23_test.go`
- 修改：
  - `internal/server/ai_context.go`（破门队列、目标字段、core helper）
  - `internal/server/entity.go`（Goal 挂接点移到公共前置逻辑之后）
  - `docs/AI_ARCH.md`、`docs/AI.md`、`docs/TODO.md`
- 测试：定向僵尸/破门/增援/溺尸/尸壳/Goal/trace golden 通过；
  `go vet ./internal/server`；`python scripts/test-groups.py --verify`。
- CI：<https://github.com/ziyuan77-gev/gmcs/actions/runs/50042233191>
- 未包含：2.3 扩展变体（zoglin/zombified piglin/piglin brute）、骷髅/
  苦力怕/蜘蛛迁移、海龟蛋接线。

### 2026-12-17：Phase 2.4 骷髅家族

- fork PR：#3 `feat(ai): 迁移骷髅家族到 Goal/Selector（Phase 2.4）`
- 提交：`2bcdb3fe`（已合并 fork `main`）
- 迁移 `mobKind`：`mobSkeleton`、`mobStray`、`mobBogged`、`mobWitherSkeleton`
- 行为：
  - `goalSkeletonTarget`：最近可见玩家、保留目标、`HurtByName` 攻击者覆盖；
  - `goalSkeletonCore`：弓骷髅 3–16 格射击、冷却/箭矢字段/贴脸后退、
    `skeletonStrafeStep` 侧向走位；凋灵骷髅近战；无目标游荡、卡住侧移、
    看向玩家与移动/朝向同步；
  - `skeleton_bow` trace golden 因侧向走位更新，其余 trace 哈希不变。
- 新增测试：`f49_ai_phase24_test.go`（注册、目标解析、射击+走位、凋灵骷髅近战）。
- 验证：定向测试、`go vet ./internal/server`、`test-groups.py --verify` 通过；
  完整 `go test ./internal/server` 未跑完。

### 2026-12-17：Phase 2.5 苦力怕

- fork PR：#4 `feat(ai): 迁移苦力怕到 Goal/Selector（Phase 2.5）`
- 提交：`f8f74bc9`
- 新增 `ai_creeper_goal.go`、`f50_ai_phase25_test.go`
- 猫/豹猫躲避保持；`creeperSwellStep` 接线（3–7 保持/逐 tick 衰减）；
  爆炸通过 `removals` / `pendingExplosion` 队列结算
- trace：新增 `creeper_swell`，`creeper_cat` 按新膨胀规则更新

### 2026-12-17：Phase 2.6 蜘蛛家族

- fork PR：#5 `feat(ai): 迁移蜘蛛家族到 Goal/Selector（Phase 2.6）`
- 提交：`268e9ff9`
- 迁移 `mobSpider`、`mobCaveSpider`
- 新增 `ai_spider_goal.go`、`f51_ai_phase26_test.go`
- 保留昼夜中立/敌对与贴墙攀爬；保留 legacy 随机流消费顺序
- trace：新增 `spider_climb`，`spider_day` 哈希不变

### 2026-12-17：Phase 2.7 收尾

- fork PR：#6 `refactor(ai): 收尾 Phase 2 并清理 legacy 专属分支`
- 提交：`bb42002c`（合并提交 `82ea075f`）
- 清理迁移生物 legacy 专属分支：蜘蛛白天中立、苦力怕躲避调用、僵尸猎物调用、
  Drowned/Creeper/Skeleton legacy case；保留 `mobPillager`/`mobParched` 等未迁移 legacy
- 修复僵尸目标解析重复扫描（`aiContext.targetsResolved` 每 tick 缓存）
- Benchmark（同机 128 僵尸 + 1 玩家）：
  - Phase 1 基线约 `1.08–1.57 ms/op`、`19–24 allocs/op`
  - 收尾后约 `0.71–0.74 ms/op`、`18 allocs/op`
- 验证：定向测试、`go vet ./internal/server`、`test-groups.py --verify` 通过；
  完整 server 测试由 CI 分片确认
- 清理：删除 fork 远端 merged 过程分支 `fix/ai-phase2-zombie` /
  `fix/ai-phase24-skeleton-pr` / `fix/ai-phase25-creeper-pr` /
  `fix/ai-phase26-spider-pr` / `fix/ai-phase2-cleanup` / `ziyuan77-mod-ai`，
  删除临时标签 `ci-zombie-5891dd1a` 与临时 worktree；保留主仓库 PR #73 的
  `fix/ai-flight-witch`

### 2026-12-17：Phase 4 Brain/Activity 骨架与 Frog/Tadpole

- fork PR：#8 `feat(ai): 落地 Brain/Activity 骨架并迁移青蛙与蝌蚪（Phase 4）`
- 提交：`4d85234b`
- 新增 `internal/server/ai_brain.go`：`brainActivity` 枚举、
  `brainActivitySpec`（priority/canUse/canContinue/start/tick/stop）、
  `brainSpec`、`registerBrainMob`、抢占/记忆过期/校验测试与 trace 字段。
- 新增 `internal/server/ai_frog_brain.go`：Frog HUNT/IDLE、Tadpole IDLE；
  删除 legacy 青蛙舌头分支；保留 NoAI 青蛙即时吞食。
- 测试：`f52_ai_phase4_brain_test.go`；trace 新增 `frog_idle`、
  `frog_hunt`、`tadpole_idle`、`tadpole_panic`，既有 trace golden 随
  hash schema 扩展更新。
- 验证：定向 Brain/Frog/Tadpole/Axolotl/trace/Goal 测试、`go vet`、
  `test-groups.py --verify` 通过。
- 后续：Phase 4.3 候选当时仍走 legacy；随后由 PR #40–#55 迁移完成。

### 2026-12-17：Phase 4 第二批水域/两栖 Brain

- fork PR：#10 `feat(ai): 迁移水域与两栖生物到 Brain/Activity（Phase 4）`
- 提交：`ce1702a9`
- 迁移 `mobAxolotl`、`mobSquid`、`mobGlowSquid`、`mobDolphin` 到
  `ai_brain_aquatic.go`；Axolotl PLAY_DEAD/IDLE，其余 IDLE 水生游动/panic。
- 测试：`f53_ai_phase4_aquatic_test.go`。

### 2026-12-17：Phase 4.2.2 / 4.2.3 迁移

- fork PR：#13 Allay、#14/#15 Guardian/ElderGuardian、#16 Shulker、
  #17 CI 触发优化、#18/#19 Wither、#20 EnderDragon 适配器、
  #21 Axolotl 狩猎/发光鱿鱼喷墨。
- 新增：`ai_brain_allay.go`、`ai_brain_guardian.go`、`ai_brain_shulker.go`、
  `ai_brain_wither.go`、`ai_brain_dragon.go`；扩展 `ai_brain_aquatic.go`。
- 测试：`f54`–`f59`；定向测试、`go vet ./...`、`test-groups.py --verify`
  通过（4.2.1 由协作者负责，未触碰）。
- CI：`ci.yml` 仅 main push 与 PR 触发，避免分支 push 与 PR 双跑；CI/Mirror
  增加 concurrency cancel-in-progress，防止连续提交堆积。
- 已知未完成：Dolphin 水面换气/引路完整行为、Guardian 尖刺反弹。

### 2026-12-17：Phase 6.1 鱼群与河豚

- fork PR：#24 `feat(ai): 迁移鱼群与河豚到 Brain/Activity（Phase 6.1）`
- 新增 `ai_brain_fish.go`：Cod/Salmon/TropicalFish IDLE 水生游动与离水窒息；
  Pufferfish PANIC/IDLE、DATA_PUFF_STATE 膨胀状态机、中毒/接触伤害与窒息。
- 测试：`f60_ai_phase6_fish_test.go`；trace 新增 `fish_idle`、`fish_panic`、
  `puffer_inflate`，既有 golden 不变。

### 2026-12-17：Phase 6.2 下界/末地/洞穴敌对

- fork PR：#25 Silverfish/Endermite、#26 Blaze/Ghast、#27 Phantom、
  #28 Slime/MagmaCube。
- 新增 `ai_brain_cave.go`、`ai_brain_nether_ranged.go`、`ai_brain_phantom.go`、
  `ai_brain_slime.go` 与通用 `ai_brain_melee.go`。
- 测试：`f61`–`f64`；trace 新增 `slime_jump`、`magma_jump`、
  `silverfish_wander`、`endermite_wander`、`blaze_shoot`、`ghast_shoot`、
  `phantom_swoop`，既有 golden 按 Slime 体型生命/新增场景更新。
- #56：僵尸踩蛋接入 Goal、`zombie_attack_villager` trace、Slime/Magma
  跳跃音效排队、`BenchmarkBrainMobAITick`（3.99ms/op、70 allocs/op）。
- #58：Phantom 日光燃烧/受击 PANIC 逃跑；Slime 落地 `item_slime` 粒子、
  MagmaCube 落地 `flame` 粒子。
- 已知残余：部分音效细节未完全逐项对拍；Phantom 精确盘旋路径点已由阶段 D2
  收口。

### 2026-12-17：Phase 6.3 灾厄/女巫

- fork PR：#31 Witch、#32 Vindicator。
- 新增 `ai_brain_witch.go`、`ai_vindicator_goal.go`。
- 测试：`f65`、`f66`；trace 新增 `witch_attack`。
- Vindicator 持斧破盾通过 `pendingAttack.disablesShield` 接入
  `performMobAttack`；已知残余：Johnny 命名攻击全部生物行为未实现。

### 2026-12-17：Phase 6.4 / 6.5 / 6.6 收尾

- 贡献者 PR #29/#33 已完成 Phase 3 被动/中立生物（含 Fox/Bat/HappyGhast）
  的 Goal/Selector 迁移与覆盖守卫。
- fork PR #34：新增 `ai_brain_creaking.go`，将 Creaking 绑定/裂纹/注视/攻击
  迁移到 Brain CORE；NoAI 保留兼容 pre-AI；新增 `f67_ai_phase6_creaking_test.go`
  与 ArmorStand 无 AI 分支回归测试。
- Phase 6 全部条目已收口；已知残余已在对应条目中记录。

### 2026-12-17：Phase 5 完成

- fork PR：#35 Nautilus/ZombieNautilus、#36 Parched+SpearUseGoal、
  #37 CamelHusk/ZombieHorse、#38 CopperGolem/Mannequin。
- 新增 `ai_brain_nautilus.go`、`ai_brain_parched.go`、`spear.go`、
  `ai_copper_golem_goal.go`；测试 f68–f71；trace 新增
  `nautilus_dash`、`zombie_nautilus_attack`、`parched_bow`、
  `camel_husk_wander`、`zombie_horse_wander`、`copper_golem_wander`。
- 5.1–5.6 清单已核对并勾选；桌面与仓库 `todo-ai.md` 同步。

### 2026-12-17：Phase 4.2.1 中级敌对/下界生物迁移

- fork PR：#40 Warden、#41 Breeze、#42 Evoker/Vex、#43 Ravager、
  #44 Pillager、#45 Giant/Illusioner、#46 Piglin/Hoglin/Zoglin/ZombifiedPiglin/PiglinBrute。
- 新增 `ai_brain_warden.go`、`ai_brain_breeze.go`、`ai_brain_evoker_vex.go`、
  `ai_brain_ravager.go`、`ai_brain_pillager.go`、`ai_brain_giant_illusioner.go`、
  `ai_piglin_family_goal.go`；测试 f72–f78。
- 除 `mobArmorStand` / `mobMannequin` 两个固定静态实体外，所有 `mobKind`
  均已注册 Goal/Selector 或 Brain/Activity。
- 已知残余：幻术师法术、Guardian 尖刺、Dolphin 换气/引路、Warden/Breeze/
  Piglin 等原版细节仍按既有近似记录。

### 2026-12-17：Phase 4 残余补全

- fork PR：#49 守卫者尖刺反弹 + 海豚水面换气；#50 Johnny 卫道士。
- 新增 `f79_ai_residual_guardian_dolphin_test.go`、
  `f80_ai_residual_johnny_test.go`。
- #53 幻术师失明/隐身法术（f81）；#54 海豚喂食引路查询 buried_treasure（f82）。
- 已知残余（后续 2026-12-18 阶段 D1/D3/D4 已收口，见文末）：幻术师镜像
  同步、全 Brain 家族 trace/benchmark 基线。

### 2026-12-17：Phase 4.1 接口收尾

- fork PR：#52：新增结构化 `aiBrainSensors` 快照、`aiContext.doActivity` 入口、
  全 Activity 序列切换测试 `TestBrainFullActivitySequence` 与
  `TestBrainSensorSnapshot`；4.1 sensors/doActivity/活动序列勾选完成。

### 2026-12-17：Phase 4 残余继续收口

- fork PR：#53 幻术师失明/隐身法术轮换；#54 海豚喂食引路到最近埋藏宝藏。
- 新增 `f81_ai_phase4_illusioner_test.go`、
  `f82_ai_residual_dolphin_guide_test.go`。

### 2026-12-17：Phase 6 残余继续

- fork PR：#58 幻翼日光燃烧/受击逃跑 + 史莱姆/岩浆怪落地粒子。
- 新增 `f84_ai_phantom_slime_polish_test.go`，更新 f63 Phantom Activity 断言。

### 2026-12-18：阶段 D1/D3/D4 AI 残余收口

- D1：Illusioner 按原版修正为 Mirror（DISAPPEAR=4，340 tick）/Blindness
  （BLINDNESS=5，180 tick，Hard + 目标 ID 变化）状态机，warmup 10/施法 20；
  `DATA_SPELL_CASTING_ID`（索引 17）迟到同步；原版镜像由客户端在隐身时渲染
  4 个偏移副本，服务端不生成假实体；f81 重写 + `illusioner_mirror` trace。
- D3：新增 41 个 `TestMobAITrace` 场景覆盖全部 28 个 Brain 家族（各 >=2）；
  `TestBrainFamilyTraceCoverage` 守卫；新增 `BenchmarkBrainFamilyMatrix`
  28 家族基线（`docs/PERFORMANCE.md`）。
- D4：Warden 穿墙声波、Breeze 贴身跳跃测试；鱼群
  `FollowFlockLeaderGoal` 聚合/11 格解除/容量 4-5、Salmon 30/50/15 权重与
  `DATA_TYPE` 元数据（f86 测试）；其余复杂家族由既有测试 + D3 trace 索引。

### 2026-12-19：D5 仓库文档与残余核对

- D1–D4 的 Phase 4/5/6 迁移、legacy 清理与 trace/benchmark 状态已与仓库
  代码和 `docs/NEXT_TODO.md` 对齐；本文件作为仓库内唯一维护副本，桌面副本
  不在版本控制范围内。
- 本次残余清理同时对齐了 Axolotl/Mooshroom 变体元数据与繁殖继承、Llama
  强度遗传；AI 行为 trace 与既有 AI benchmark 基线未改变。

### 2026-12-22：D4 复杂 AI 残余逐行为补充

- Warden：`pendingSonicBoom` 增加原版 SonicBoom 命中击退（方向单位向量 ×
  `2.5/0.5`，乘 1-击退抗性）；`TestD4WardenSonicBoomAppliesKnockback`。
- Breeze：风弹命中点按 `BreezeWindCharge.explode` 半径 3.0 施加范围击退
  （`damagesEntities=false`，直接命中仍为 1 点伤害），并广播 wind_burst 音效
  与 gust 粒子；`TestD4BreezeWindChargeBurstKnocksBackNearbyPlayer`。
- Ravager：用原版 `blockedByItem`（盾牌格挡 50% 进入 `stunnedTick=40`，否则
  强击退）与 `attackTick=10`/`roarTick=20`（第 10 tick 咆哮）状态机替换按
  距离周期咆哮；围剿范围按碰撞盒 `inflate(4.0)`；f29/f46/mob_ai_test 与
  `TestD4RavagerBlockedByShieldTriggersStunAndRoar` 覆盖。
- Illusioner：补原版 `BowAttackGoal(1.0, 20, 15.0f)` 射箭（速度 1.6、基础
  伤害 2、施法期间停止射击）；`TestD4IllusionerBowAttackGoal`。
- Witch：自饮四分支与远程虚弱分支改为真实 `nextFloat()` 24-bit 阈值比较，
  移除 `nextInt(100)` 近似；`ai_witch_potion_test.go` 更新。
- SnowGolem/Llama：删除 legacy Warden/Vex/Bee switch fallthrough，按原版
  `RangedAttackGoal` 使用 SnowGolem 10 格/20 tick、Llama 20 格/40 tick，
  超程或遮挡改为地面寻路；`TestD4SnowGolemAndLlamaRangedAttackGoal`；
  neutral trace 与 AI trace golden 已按新行为更新。
