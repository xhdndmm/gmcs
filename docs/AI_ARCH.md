# 生物 AI 架构（Goal/Selector 与 Brain/Activity）

> 状态：Phase 1–6 迁移完成。Goal/Selector、Brain/Activity、感知、上下文与
> 注册表已就绪；除 `mobArmorStand`/`mobMannequin` 静态实体外，所有 `mobKind`
> 已注册 Goal 或 Brain。`tickMobs` 内联 legacy AI 分支已删除，仅保留共享
> pre-AI 逻辑与静态实体分支。

## 为什么保留 pre-AI / 共享前置逻辑

`tickMobs` 是一个约 2550 行的单循环，所有特殊 AI 曾用 `if Kind == ...` + `continue`
内联，并通过 `pending*` 切片排队副作用。一次性重写会同时改变目标选择、移动、
攻击、掉落和 RNG 消耗顺序，风险不可控。

因此采用 **opt-in 覆盖**，并在全部家族迁移后删除内联 legacy AI：

- `mobAISpecs[kind].tick != nil`：该 kind 完全由 Goal/Selector 或 Brain/Activity
  接管；副作用通过 `aiContext` 排队。
- `mobAISpecs[kind].tick == nil`：仅剩 `mobArmorStand`/`mobMannequin` 静态实体，
  在共享前置阶段按无 AI 处理；`TestAllMobKindsRegisteredOrStatic` 守卫。
- 反弃用、模拟距离、目标快照、环境/流体/气泡柱、NoAI、繁殖与生物专属 pre-AI
  行为仍先于挂接点执行，保证迁移后的行为与 RNG 顺序不变。

## 文件

| 文件 | 作用 |
|---|---|
| `internal/server/ai_core.go` | `goalFlags`、`aiGoal`、`goalSpec`、`tickGoalSelector` |
| `internal/server/ai_registry.go` | `mobAIState`、`mobAISpec`、按 `mobKind` 的注册表、`tickGoalMob` |
| `internal/server/ai_context.go` | 复用的 `aiContext`、副作用队列、导航/转向/攻击/射箭 helper |
| `internal/server/ai_sensing.go` | `aiSenses` 与 `senseMob`（目标扫描的 Goal 版本） |
| `internal/server/ai_trace_test.go` | 行为轨迹 golden（重构前录制，逐 tick 哈希） |
| `internal/server/ai_bench_test.go` | `BenchmarkMobAITick`（128 僵尸 + 1 玩家，隔离 `tickMobs`） |
| `internal/server/ai_goal_test.go` | selector 的优先级/flag/抢占/目标分离/NoAI 测试 |
| `internal/server/ai_registry_test.go` | 注册表与 goal bit 校验 |

## Goal

```go
type aiGoal interface {
    Priority() int      // 越小优先级越高
    Flags() goalFlags   // goalMove / goalLook / goalJump / goalTarget
    CanUse(*aiContext) bool
    CanContinue(*aiContext) bool
    Start(*aiContext)
    Tick(*aiContext)
    Stop(*aiContext)
}
```

- Goal 实例是**每 kind 静态单例**，不要在 goal 里保存每生物状态；状态放在 `mob`
  字段里（与 legacy 风格一致），这样不会给每只生物分配 goal 对象。
- 同一 flag 同时只允许一个 goal 占用；高优先级 goal 可以抢占低优先级 goal。
- `goalTarget` 只能出现在 target selector；behavior selector 会排除它。
- `CanUse` 应为只读判断；带副作用的逻辑放 `Start`。
- 新启动的 goal 不在本 tick 再 `Tick`（与原版一致）。

## 每生物状态

```go
type mobAIState struct {
    goalRunning   uint32
    targetRunning uint32
}
```

`mob.AI` 只占 8 字节；bit 与 `goalSpec.bit` 对应，最多 32 个 goal/selector。
静态实体（ArmorStand/Mannequin）没有 AI，永远为 0；全部非静态 mobKind 已迁移，
已无 legacy AI 生物。

## 上下文与副作用边界

所有 goal 回调都在 `entityMu` 内执行，**不得**直接：
广播包、写方块、生成实体/掉落、调用会加锁的世界 API。

只能使用 `aiContext` 的 helper，把动作 append 到本 tick 的 pending 队列：

- `ctx.navigate(x,y,z,speed)` / `ctx.moveAway(...)`
- `ctx.lookAt(x,y,z)`
- `ctx.attackPlayer(player, damage)`
- `ctx.shootArrow(pendingArrow)`
- `ctx.queueEnv(mobEnvironment)`
- `ctx.random()` / `ctx.nextInt(n)`

`aiContext` 复用 `tickScratch.ai`，每只迁移后的生物重置一次；队列以值切片保存，
`spec.tick` 后拷回 `tickMobs` 的局部切片，再由原有 flush 逻辑统一结算。
静态实体不会触碰 `tickScratch.ai`。

## 感知

`tickGoalMob` 的顺序与原版一致：

1. `senseMob`：玩家快照 → nearestPlayer / nearest / retained / attacker / owner 目标。
2. target selector。
3. behavior selector。

`ai_sensing.go` 是目标感知的 Goal/Brain 版本；`tickMobs` 仍保留共享前置玩家
扫描（反弃用、pre-AI 行为与目标快照），`senseMob` 为迁移路径提供独立解析。

## 注册一个 Goal 生物

```go
func init() {
    registerGoalMob(mobSkeleton,
        []aiGoal{
            &goalSkeletonBow{...},
            &goalRandomStroll{...},
        },
        []aiGoal{
            &goalNearestAttackablePlayer{...},
        },
    )
}
```

注册时会校验 bit 唯一/非零、goal 非 nil、数量不超过 32；重复注册或校验失败直接
panic。`init` 顺序不影响校验，因为校验发生在 `registerGoalMob` 内。

## 迁移清单

迁移一个 kind 前必须：

1. 用 `ai_trace_test.go` 加一个该 kind 的场景，先录 legacy golden。
2. 在 `BenchmarkMobAITick` 或新增基准里确认迁移后 ns/op、allocs/op 不回归。
3. 把该 kind 的 legacy `if Kind == ...` 分支删除或改成 `panic`（防止双路径）。
4. 迁移后的 goal 只用 `aiContext` helper；不改变 `s.nextRandom()` 的调用顺序。
5. 跑 `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector'` 和全量
   `go test ./internal/server`。

建议顺序：

- **Phase 2**：僵尸/骷髅/苦力怕/蜘蛛（已有 `creeperSwellStep`、
  `skeletonStrafeStep`、`spiderClimbStep` helper，先接线再迁 goal）。
- **Phase 3**：被动/中立生物（panic、breed、follow parent、random stroll、look）。
- **Phase 4**：Brain/Activity 生物（猪灵、疣猪兽、监守者、美西螈、悦灵等）；
  `mobAISpec.brain` 是预留扩展点。
- **Phase 5**：1.21.11 新生物（鹦鹉螺/僵尸鹦鹉螺、干尸、骆驼尸壳、僵尸马、
  假人、SpearUseGoal）。

## 验证基线

- `TestMobAITrace`：zombie_wall / skeleton_bow / enderman_gaze / creeper_cat /
  spider_day，逐 tick 哈希 `tickMobs` 后的生物状态。golden 在
  `internal/server/testdata/ai_trace.golden`；用 `UPDATE_AI_TRACE=1` 更新。
- `BenchmarkMobAITick`：Phase 1 前后约 340–660µs/op、15–17 allocs/op（128 僵尸，
  受机器负载影响）。legacy 路径不得因新框架增加分配。
- 现有 `TestZombie*`、`TestCreeper*`、`TestSkeleton*`、`TestEnderman*`、
  `TestMobNav*` 必须保持通过。

## Phase 2.3 已迁移：僵尸家族（2026-12-17）

本 PR 严格只迁移 `zombieFamily` 一组 `mobKind`：
`mobZombie`、`mobHusk`、`mobDrowned`、`mobZombieVillager`；不改动其
legacy 行为，也不迁移其他家族（骷髅/苦力怕/蜘蛛及 2.3 扩展变体留待后续 PR）。

- [x] 新增 `internal/server/ai_zombie.go`：
  - `goalZombieTarget`（target selector）：复用 `senseMob` 的最近可见玩家、
    保留目标（`TargetName`）、`HurtByName` 攻击者覆盖，以及成年僵尸对
    村民/流浪商人/铁傀儡/雪傀儡的猎物选择（玩家更近时让位给玩家目标）。
  - `goalZombieCore`（behavior selector）：猎物 → 玩家近战 / Drowned
    三叉戟远程 → 无目标游荡；保留破门进度、幼年跟随、卡住侧移、
    `tickMobLook` 与位置/朝向同步顺序。`Start`/`Tick` 同帧执行以匹配
    legacy 首帧行为。
- [x] `aiContext` 增加破门队列字段、目标字段、`navigateCore` /
  `moveAwayCore` / `sideStepCore` / `queueLookSync`。
- [x] Goal 挂接点从公共前置逻辑之前移到之后：迁移生物仍经过反弃用、
  模拟距离、环境/流体/气泡柱与 `NoAI` 等共享结算。
- [x] 保留 legacy `tickZombiePrey` / `zoglin` / 其他家族代码，不改变未迁移
  生物的 legacy 行为；trace golden 中 pre-existing 场景保持不变。
- [x] 测试：`TestPhase23ZombieFamilyGoalRegistered`、
  `TestPhase23ZombieGoalTargetResolution`，以及既有僵尸破门、增援、
  僵尸村民、溺尸、尸壳、trace golden 测试。

## Phase 2.4 已迁移：骷髅家族（2026-12-17）

本 PR 严格只迁移 `minecraft:skeletons` 相关一组 `mobKind`：
`mobSkeleton`、`mobStray`、`mobBogged`、`mobWitherSkeleton`；不改动其他家族
与扩展变体（`mobParched`、`mobPillager` 当时仍走 legacy，随后在 Phase 4 迁移）。

- [x] 新增 `internal/server/ai_skeleton_goal.go`：
  - `goalSkeletonTarget`（target selector）：复用 `senseMob` 最近可见玩家、
    `TargetName` 保留目标与 `HurtByName` 攻击者在 followRange 内覆盖；
    中立/被动规则保留。
  - `goalSkeletonCore`（behavior selector）：
    - 弓骷髅（骷髅/流浪者/沼骸）：3–16 格且视线通畅时射击，保留 40 tick
      冷却、`pendingArrow` 的药剂/中毒字段与贴脸后退；接线 `skeletonStrafeStep`
      侧向走位（走位落点不能离开当前站立面）。
    - 凋灵骷髅：近战追击/抬手/冷却与 `pendingAttack`。
    - 无目标：legacy 游荡、卡住侧移、`tickMobLook` 与位置/朝向同步顺序。
    - `Start`/`Tick` 同帧执行，保持首帧行为。
- [x] 迁移导致 `skeleton_bow` trace golden 因新增侧向走位而按预期更新；
      其余 trace 场景哈希保持不变。
- [x] 测试：`TestPhase24SkeletonFamilyGoalRegistered`、
      `TestPhase24SkeletonGoalTargetResolution`、
      `TestPhase24SkeletonGoalShotAndStrafe`、`TestPhase24WitherSkeletonGoalMelee`，
      以及既有骷髅/流浪者/沼骸/凋灵骷髅/箭矢测试。

## Phase 2.5 已迁移：苦力怕（2026-12-17）

本 PR 严格只迁移 `mobCreeper` 一个 `mobKind`。

- [x] 新增 `internal/server/ai_creeper_goal.go`：
  - `goalCreeperTarget`：最近可见玩家、保留目标与 `HurtByName` 攻击者覆盖。
  - `goalCreeperCore`：
    - 保留猫/豹猫 6 格躲避（已点燃不躲避）；
    - 接线 `creeperSwellStep`：3 格内开始/推进膨胀、3–7 格保持、
      >7 格或失去视线逐 tick 衰减、30 tick 触发 `pendingExplosion`；
      膨胀/保持期间站定，衰减/未膨胀时继续接近；
    - 爆炸在锁内只排队 `removals` / `pendingExplosion`，不直接结算。
- [x] `aiQueues` 增加 `removals` 并在 hook 中回写；`creeper_cat` trace 因
      新膨胀规则更新，新增 `creeper_swell` trace 场景；其他 trace 哈希不变。
- [x] 测试：`TestPhase25CreeperGoalRegistered`、
      `TestPhase25CreeperGoalSwellSemantics`、
      `TestPhase25CreeperGoalFelineAvoid`，以及既有苦力怕/避免猫测试。

## Phase 2.6 已迁移：蜘蛛家族（2026-12-17）

本 PR 严格只迁移 `mobSpider` 与 `mobCaveSpider` 一组 `mobKind`。

- [x] 新增 `internal/server/ai_spider_goal.go`：
  - `goalSpiderTarget`：最近可见玩家、保留目标与 `HurtByName` 攻击者覆盖；
    普通蜘蛛白天未激怒时保持中立，夜间/受激怒/洞穴蜘蛛主动索敌。
  - `goalSpiderCore`：近战追击、抬手/冷却与 `pendingAttack`；追击时先朝
    目标方向尝试 `spiderClimbStep` 贴墙攀爬，失败后恢复原朝向走地表 A*；
    无目标游荡、卡住侧移、`tickMobLook` 与移动/朝向同步保持 legacy 顺序。
  - 保留 legacy `tickEndermanLeaveBlockLocked` 参数求值带来的随机流消费，
    避免与同帧其它生物 RNG 顺序漂移。
- [x] 新增 `spider_climb` trace 场景；既有 `spider_day` trace 哈希保持不变。
- [x] 测试：`TestPhase26SpiderFamilyGoalRegistered`、
      `TestPhase26SpiderTargetNeutralByDay`、
      `TestPhase26SpiderGoalClimbsWallTowardTarget`，以及既有蜘蛛/洞穴蜘蛛测试。

## Phase 2.7 收尾：完成状态（2026-12-17）

- [x] Phase 2 四个家族均已迁移到 Goal/Selector：
  - 2.3 僵尸家族（`ai_zombie.go`）
  - 2.4 骷髅家族（`ai_skeleton_goal.go`）
  - 2.5 苦力怕（`ai_creeper_goal.go`）
  - 2.6 蜘蛛家族（`ai_spider_goal.go`）
- [x] 清理迁移生物的 legacy 专属分支：
  - 删除蜘蛛白天中立 legacy 分支、苦力怕猫躲避 legacy 调用、
    僵尸猎物 legacy 调用；
  - 删除 Drowned 远程 legacy case、Creeper legacy case，并移除
    Skeleton/Stray/Bogged 从 legacy 远程分支（保留 `mobPillager` /
    `mobParched` legacy 行为）；
  - 删除未再使用的 legacy `tickZombiePrey` 与旧苦力怕范围常量。
  - `if spec := mobAISpecs[m.Kind]; spec.tick != nil { ... continue }` 仍是
    唯一入口，迁移生物不会落入 legacy switch。
- [x] 僵尸目标解析缓存：`aiContext.targetsResolved` 避免 target selector
  每 tick 重复扫描 `s.mobs`（修正 O(n²) 回归）。
- [x] Benchmark（同机 i5-10210U，128 僵尸 + 1 玩家）：
  - Phase 1 基线：约 `1.08–1.57 ms/op`、`19–24 allocs/op`（机器负载波动）；
  - 收尾后：约 `0.71–0.74 ms/op`、`18 allocs/op`。
- [x] trace golden：`TestMobAITrace` 全部场景通过（含冻结的迁移前
  zombie/skeleton/creeper/spider 场景与新增 creeper_swell/spider_climb）。
- [ ] 完整 `go test ./internal/server -count=1` 由 CI 分片执行确认。

## Phase 3.1 已迁移：通用被动陆生动物（2026-12-17）

本 PR 迁移没有额外行为分支的被动陆生种类：

`mobCow`、`mobPig`、`mobSheep`、`mobChicken`、`mobMooshroom`、`mobHorse`、
`mobDonkey`、`mobMule`、`mobSkeletonHorse`、`mobZombieHorse`、`mobCamel`、
`mobStrider`、`mobRabbit`。

- [x] 新增 `internal/server/ai_passive.go`：`goalPassiveCore` 复刻 legacy
  `stats.passive` 分支与公共尾部：
  - `PanicTicks > 0` → `fleeMob` / `mobPanicSpeed`；
  - 幼年跟随 8 格内成年同类；否则 `WanderTicks` + `WanderX/Z` 随机游荡；
  - `m.Sitting` / 兔子跳跃 / 熊猫坐下/仰卧 / 女巫饮用速度分支保持；
  - 兔子 `tickRabbitHop`、炽足兽 `StriderCold` 速度倍率；
  - 卡住侧移、`HurtCooldown`/`AttackCooldown`、`tickMobLook` 与位置/朝向
    同步顺序不变。
- [x] **RNG 顺序**：legacy 尾部对所有生物都会调用
  `tickEndermanLeaveBlockLocked`，该函数在 kind 判断前先消耗一次
  `nextRandom()`；`goalPassiveCore` 保留 teleport/carry/leave 三个尾部调用，
  否则从迁移首 tick 起全局 RNG 序列就会错位。`cow_wander` golden 覆盖此点。
- [x] **繁殖仍为共享前置逻辑**：`LoveTicks`/`BreedCooldown`/`findBreedPartner`
  /生崽排队在 tickMobs 的 Goal 挂接点之前执行，迁移后仍先于 `goalPassiveCore`
  运行；`cow_breed` trace 验证产仔与状态与 legacy 一致。把繁殖改成 Goal 会
  同时影响 Phase 2 僵尸等所有 ageable 生物，留作独立跨切面改造。
- [x] 测试：`TestPhase3PassiveFamilyGoalRegistered`、
  `TestPhase3PassiveTargetNameCleared`、`TestPassiveMobAITrace`（cow_wander /
  cow_panic / cow_follow / cow_breed / rabbit_hop / strider_cold），以及
  `BenchmarkPassiveMobAITick`。
- [x] 后续已迁移：驯服/中立/防御型（猫/豹猫/狼/鹦鹉/熊猫/北极熊/山羊/羊驼/
  蜜蜂/铁傀儡/雪傀儡/末影人）在 Phase 3.3a–c 完成；铜傀儡/1.21.11 新生物在
  Phase 5 完成。

## Phase 3.2 已迁移：被动特殊状态 / 水生 / 飞行（2026-12-17）

- [x] 公共尾部抽成 `passiveTail`：末影人 teleport/carry/leave（保持 leave 在
  kind 判断前的 RNG 消费）、兔子跳跃、卡住侧移、冷却、look 与同步。所有
  Phase 3 Goal 共用，避免每个 kind 重写尾部导致 RNG 顺序漂移。
- [x] 被动陆生补充：`mobWanderingTrader`、`mobTraderLlama` 复用
  `goalPassiveCore`。
- [x] 被动特殊状态：
  - `goalFoxCore`：`FoxSleeping` 时停止游荡（先于 panic 判断，匹配 legacy
    switch 顺序）；
  - `goalSnifferCore`：调用 `tickSniffer`，新增 `aiQueues.snifferDigs` 并在
    hook 回写；嗅探/挖掘期间原地不动；
  - `goalArmadilloCore`：非 idle 状态停止游荡/逃跑并递减 PanicTicks（状态机
    仍由 pre-AI `tickArmadillo` 驱动）；
  - `goalVillagerCore`：`PanicTicks==0` 时先跑 `tickVillagerSchedule`，未处理
    再回退 panic/游荡；`attemptedMove` 语义与 legacy 一致。
- [x] 水生被动：`goalAquaticCore` 覆盖 `mobTurtle`，保留 `swimMob` + panic 加速与尾部。
  `mobCod`、`mobSalmon`、`mobTropicalFish`、`mobPufferfish` 保留 Phase 6.1
  Brain/Activity（`ai_brain_fish.go`），不重复注册 Goal。
- [x] 飞行被动：`goalBatCore`（`tickBat` 移动/元数据包/休息与清醒盘旋）、
  `goalFlyingHover`（`mobHappyGhast` 的 `Yaw += 2` 与尾部）。
- [x] 轨迹：`TestPassiveMobAITrace` 扩展到 16 个场景（新增 fox_sleep /
  wandering_trader / trader_llama / turtle_swim / cod_water / bat_wake /
  happy_ghast / sniffer / armadillo / villager）；其中 `cod_water` 现由
  Phase 6.1 Brain 鱼群驱动，golden 随合并后的 Brain 实现更新，其余 15 个
  passive 场景与迁移前逐 tick 哈希一致。
- [x] 后续已迁移：驯服/中立/防御型（狼/熊猫/北极熊/山羊/羊驼/蜜蜂/铁傀儡/
  雪傀儡/末影人）、铜傀儡、1.21.11 新生物在 Phase 3.3a–c/Phase 4/5 完成。

## Phase 3.3a 已迁移：猫 / 豹猫 / 鹦鹉（2026-12-17）

- [x] `goalCatCore`：已驯服未坐下跟随主人（3 格内停止），再走共享 panic/default
  与 `passiveTail`；猫的礼物、幻翼嘶嘶仍在 pre-AI。
- [x] `goalOcelotCore`：未信任豹猫调用 `tickOcelotAvoid`，命中时按 legacy
  `continue` 语义只排队移动、递减冷却并跳过尾部；未命中回退 panic/default。
- [x] `goalParrotCore`：已驯服跟随主人，之后保留飞行分支的 `Yaw += 2` 与尾部。
- [x] trace：新增 `cat_follow`、`ocelot_avoid`、`parrot_tame`；与迁移前
  legacy golden 逐 tick 一致。
- [x] 后续已迁移：羊驼/蜜蜂/铁傀儡/雪傀儡/末影人（见 Phase 3.3c）；铜傀儡等
  在 Phase 5 完成。

## Phase 3.3b 已迁移：中立陆生（熊猫/北极熊/山羊/狼）（2026-12-17）

- [x] 新增 `ai_neutral.go`：`goalNeutralTarget` 复刻 legacy 目标覆盖顺序
  （nearest → retained → attacker → 中立清空/aggressive 熊猫 → 主人保护目标），
  行为 core 复刻默认近战、无目标游荡与公共尾部。
- [x] `goalNeutralMeleeCore` 覆盖 `mobPanda`、`mobPolarBear`；
  `goalGoatCore` 保留山羊冲撞 `goatRamStep`/`goatRamEvent`/`goatRamSound` 与
  无目标时结束冲撞；`goalWolfCore` 保留主人保护 `tickWolfDefense`（命中时
  按 legacy `continue` 只排队移动/递减 HurtCooldown）与已驯服跟随主人。
- [x] 迁移后删除 pre-hook 狼防御分支（已随 Phase 3 清理一并删除）。
- [x] trace：新增 `TestNeutralMobAITrace`（panda_aggressive / polar_bear_angry /
  goat_ram / wolf_angry / wolf_tamed），迁移前后 golden 一致。
- [x] 后续已迁移：铜傀儡/新生物在 Phase 5 完成（猪灵/疣猪兽等由 Phase 4.2.1 完成）。

## Phase 3.3c 已迁移：末影人/蜜蜂/傀儡/羊驼（2026-12-17）

- [x] `mobEnderman` 复用 `goalNeutralTarget`（含注视激怒与 neutral 清除顺序）
  + `neutralMeleeCore`，尾部保留 enderman teleport/carry/leave 队列。
- [x] `goalBeeCore`：保留 `case mobVex, mobBee` 的 2.2 格蜇刺/抬手、
  `m.beeSting()`、飞行接近与无目标 `tickBee`/`Yaw += 2`。
- [x] `goalIronGolemTarget`/`goalIronGolemCore`：保留 pre-hook
  `ironGolemTargetLocked` 敌对生物目标（命中时按 legacy `continue` 只递减
  HurtCooldown、不排队移动同步），无目标走 `tickIronGolemPatrol`/游荡。
- [x] `goalSnowGolemTarget`/`goalSnowGolemCore`：保留
  `nearestHostileMobLocked` 敌对生物目标与玩家雪球；`goalLlamaCore` 保留
  羊驼唾液与 2–12 格射程。
- [x] `neutralRangedFallthroughStep` 原样保留 legacy 羊驼/雪傀儡未命中远程
  条件后的 WARDEN/VEX-BEE fallthrough 行为（含 sonic boom 队列与
  `WardenAnger` 副作用）；注释标记为后续独立 bugfix。
- [x] pre-hook 铁傀儡/雪傀儡目标分支已随 Phase 3 清理删除（Goal 接管后不重复执行）。
- [x] trace：`TestNeutralMobAITrace` 扩展到 11 场景（新增 bee_angry / bee_idle /
  iron_golem_angry / iron_golem_patrol / snow_golem_angry / llama_spit），
  与迁移前 legacy golden 一致；既有 `enderman_gaze` golden 保持不变。

## Phase 3.4 收尾：完成状态（2026-12-17）

- [x] 覆盖范围：Phase 3.1–3.3c 已迁移通用被动陆生、特殊被动（fox/sniffer/
  armadillo/villager）、海龟、蝙蝠、快乐恶魂、流浪商人/商队羊驼、猫/豹猫/
  鹦鹉、熊猫/北极熊/山羊/狼/蜜蜂/羊驼/铁傀儡/雪傀儡/末影人；`TestPhase3PassiveNeutralCoverage`
  守卫除明确延后列表外所有被动/中立生物均已注册。
- [x] 延后列表：`mobPiglin`/`mobZombifiedPiglin`（Phase 4 Brain）、`mobCamelHusk`
  （Phase 4/5 1.21.11）、`mobCopperGolem`/`mobNautilus`（Phase 5）、
  `mobArmorStand`/`mobMannequin`（固定实体无 AI）。
- [x] 繁殖仍为 tickMobs 共享 pre-AI 逻辑（不按 kind 重复）；`cow_breed` trace
  与既有繁殖测试覆盖。
- [x] 验证：`go test ./... -count=1` 中 `internal/server`（215s）、
  `internal/world`、`internal/world/vanilla`、`internal/registry` 全部通过；
  `go vet ./internal/server`；`TestMobAITrace`、`TestPassiveMobAITrace`
  （16 场景，含 Phase 6.1 Brain `cod_water` 更新）、`TestNeutralMobAITrace`
  （11 场景）通过；128 牛 `BenchmarkPassiveMobAITick` 约 544µs/op、
  130 allocs/op（无分配回归）。注：工作区未跟踪的 `tools/gmcsmcp` e2e 测试
  失败与本次无关（不在仓库分支内）。
- [x] legacy 被动大分支已删除：`tickMobs` 挂接点之后的 legacy AI 分支（被动/
  中立/敌对旧内联逻辑）已整体移除；pre-hook 铁傀儡/雪傀儡/狼死分支已删除；
  仅保留共享 pre-AI 与静态实体。`TestAllMobKindsRegisteredOrStatic` 守卫覆盖。
- 已知保留：羊驼/雪傀儡未命中 2–12 格远程条件时的 legacy WARDEN/VEX-BEE
  fallthrough 由 `neutralRangedFallthroughStep` 原样复刻，已在代码与文档
  标记为后续独立 bugfix。

## Phase 4：Brain / Activity 生物（2026-12-17）

### 4.1 Brain 接口落地

- [x] 新增 `internal/server/ai_brain.go`：
  - `brainActivity`：`CORE / IDLE / WORK / PLAY / REST / PANIC / FIGHT / HUNT / PLAY_DEAD`。
  - `brainActivitySpec`：`activity / priority / canUse / canContinue / start / tick / stop`，
    同优先级不抖动，高优先级抢占时先调用旧 Activity `stop` 清理。
  - `brainSpec`：`sensors (*aiContext)` + Activity 列表；默认复用 `senseMob`。
  - `registerBrainMob`：与 `registerGoalMob` 共用 `mobAISpec.tick` 挂接，校验
    唯一 activity、非负 priority、非 nil tick、上限 32；Activity 静态注册，
    per-mob memory 使用 mob 字段，不分配 map/闭包。
  - 进入新 Activity 时 `start` 后当帧即 `tick`，保持 legacy 首帧行为。
- [x] `mobAIState` 增加 `brainActivity` 字段（每生物 1 字节状态），未补
  per-mob map；`aiContext` 增加 `ageUps` / `froglightDrops` 队列并由 hook 回写。
- [x] trace 支持：`hashMobTrace` 通过 `brainSpec.memory` 读取通用
  `aiBrainMemory`（state/timer/targetID/cooldown）快照；Frog/Pufferfish 已接入，
  不再为新生物追加专用字段；`TestBrainTraceMemorySnapshot` 覆盖。
- [x] 单元测试：`TestBrainActivityPriorityPreemptionAndMemoryExpiry`（IDLE→HUNT
  抢占/记忆过期→IDLE 与 stop 清理）、`TestBrainSpecValidation`。

### 4.2 已迁移真实家族：Frog / Tadpole（`mobFrog` / `mobTadpole`）

- [x] 新增 `internal/server/ai_frog_brain.go`：
  - Frog：`HUNT`（priority 0）推进舌头状态机；`IDLE`（priority 1）执行
    `tickFrogEat` 冷却/3 格即时吞食、`startFrogTongue` 10 格锁定、panic 逃跑、
    幼年跟随与游荡，并保持尾部冷却/看向/同步顺序。
  - Tadpole：`IDLE`（priority 0）保留水生游动、PanicTicks 加速与尾部结算。
  - 删除 legacy `tickFrogTongue` 调用分支；NoAI 青蛙的即时吞食特例保留。
- [x] 测试：`TestPhase4FrogTadpoleBrainRegistered`、
  `TestPhase4FrogBrainHuntAndReturnIdle`、`TestPhase4TadpoleBrainActivity`，
  既有 `TestFrog*`、`TestTadpole*` 全部通过。
- [x] trace 场景：`frog_idle`、`frog_hunt`、`tadpole_idle`、`tadpole_panic`
  已加入 golden。

### 4.3 其余 Brain/Activity 候选（已迁移，PR #40–#54）

以下候选已全部注册 Goal 或 Brain，不再走 legacy：

- 中级敌对/下界：`mobPiglin`、`mobPiglinBrute`、`mobHoglin`、`mobZoglin`、
  `mobWarden`、`mobBreeze`、`mobEvoker`、`mobVex`、`mobRavager`、
  `mobGiant`、`mobIllusioner`、`mobCamelHusk`、`mobParched`、`mobPillager`
- 水域/特殊：`mobAxolotl`、`mobAllay`、`mobDolphin`、`mobSquid`、
  `mobGlowSquid`、`mobGuardian`、`mobElderGuardian`、`mobShulker`
- Boss：`mobWither`、独立 `dragonEntity`（EnderDragon 路径点 AI）

### 4.3 已迁移水域/两栖家族（Axolotl / Squid / GlowSquid / Dolphin）

- [x] 新增 `internal/server/ai_brain_aquatic.go`：
  - Axolotl：`PLAY_DEAD`（priority 0）停止移动并清 panic/wander/path、递减冷却；
    `IDLE`（priority 1）保留水生游动与 panic 加速。
  - Squid / GlowSquid / Dolphin：`IDLE` 保留原 aquatic 三维游动、
    PanicTicks 加速、尾部冷却/看向/同步顺序；Dolphin 恩惠 pre-AI 逻辑保留。
  - 删除 legacy Axolotl 装死停移动分支。
- [x] 测试：`TestPhase4AquaticBrainRegistered`、
  `TestPhase4AxolotlBrainPlayDead`、`TestPhase4AquaticIdleTick`。

### 4.4 已迁移特殊交互：Allay / Guardian / Shulker（2026-12-17）

- [x] `mobAllay`（`ai_brain_allay.go`，PR #13）：
  - `WORK` 追赶/拾取/装备同步复用 `tickAllayChase`；`PLAY`/`IDLE` 原地盘旋。
  - pre-AI 继续维护投递/目标/跳舞元数据、复制冷却与喜欢玩家记忆。
  - `aiQueues` 增加 allayPickups/allayEquipmentPacket。
- [x] `mobGuardian` / `mobElderGuardian`（`ai_brain_guardian.go`，PR #14/#15）：
  - `FIGHT` 在 20 格视线畅通时发射光束（远古守卫者附带挖掘疲劳），
    否则水生游动；`IDLE` 复用 aquaticIdleTick；遵守 followRange。
  - 删除 legacy guardian case，避免旧 fallthrough 落入 Wither 分支。
  - `aiQueues` 增加 sonicBooms。
- [x] `mobShulker`（`ai_brain_shulker.go`，PR #16）：
  - 自定义 16 格视线传感器；`FIGHT` 开壳（DATA_PEEK_ID 0→100）/瞄准/射击，
    `IDLE` 闭壳；失支撑/受击传送复用 `tickShulkerTeleport`。
  - 新增 `protocol.EntityMetadataShulkerPeekIndex`；stationary Brain 生物允许
    进入统一 Brain 挂接点。

### 4.5 已迁移 Boss：Wither / EnderDragon（2026-12-17）

- [x] `mobWither`（`ai_brain_wither.go`，PR #18/#19）：
  - `FIGHT` 破坏方块（`aiQueues.witherBreaks` 解锁后结算）、阶段召唤一次
    3 只凋灵骷髅、阶段头颅冷却 60/30/20 与近战/寻路；`IDLE` 游荡。
  - 阶段减伤与 Boss 血条保持原逻辑。
- [x] `dragonEntity`（`ai_brain_dragon.go`，PR #20）：
  - 独立适配器活动：`ORBIT`（12 点环形路径点）/`DIVE`/`PERCH`/`TAKEOFF`；
    水晶治疗、龙息/火球云、Boss 血条不塞入 mob 结构。
- [x] 4.2.2 水域补全（PR #21）：
  - Axolotl `HUNT`：扫描 8 格内 axolotl_always_hostiles / hunt_targets，
    攻击 2 伤害、水中追踪、离水陆地游荡。
  - GlowSquid 受击改用 `glow_squid_ink` 粒子与 `glow_squid.squirt` 音效。

### 6.1 鱼群与河豚（2026-12-17）

- [x] `mobCod` / `mobSalmon` / `mobTropicalFish`（`ai_brain_fish.go`）：
  Brain IDLE 复用 `aquaticIdleTick`；新增离水窒息 AirTicks 300 +
  每 20 tick 2 点溺水伤害；trace `fish_idle`、`fish_panic`。
- [x] `mobPufferfish`：PANIC/IDLE；DATA_PUFF_STATE（索引 17，VarInt）0–2
  膨胀/回落与元数据同步；2.5 格 100 tick 冷却中毒走 `aiQueues.pufferPoison`；
  膨胀接触伤害 1+state/20 tick；离水窒息；trace `puffer_inflate`。

### 6.2 下界/末地/洞穴敌对（2026-12-17）

- [x] `mobSilverfish` / `mobEndermite`（`ai_brain_cave.go`，通用
  `ai_brain_melee.go`）：Brain FIGHT/IDLE；Silverfish 保留 1% 藏身判定与
  `tickSilverfishWake` pre-AI，随机消费顺序保持一致。
- [x] `mobBlaze` / `mobGhast`（`ai_brain_nether_ranged.go`）：Brain FIGHT/IDLE；
  保留小火球/大火球参数、冷却、飞行避障与盘旋。
- [x] `mobPhantom`（`ai_brain_phantom.go`）：Brain FIGHT/IDLE；新增 20 格内
  30 tick 俯冲（速度×1.5、冷却100），无目标 Yaw+=2 盘旋。
- [x] `mobSlime` / `mobMagmaCube`（`ai_brain_slime.go`）：Brain FIGHT/IDLE 共用
  跳跃；Slime 生命 size²/伤害 size，MagmaCube 生命 size²×4/伤害 2+size；
  DATA_SIZE 同步与死亡分裂验证；trace 新增 7 个场景。

### 6.3 灾厄/女巫（2026-12-17）

- [x] `mobWitch`（`ai_brain_witch.go`，PR #31）：Brain FIGHT/IDLE 接管远程/
  后退/游荡；自饮 `tickWitchDrinking` 保留在 pre-AI，保留 NoAI 与
  `nextInt(100)` 随机消费顺序；移除 legacy case；trace `witch_attack`。
- [x] `mobVindicator`（`ai_vindicator_goal.go`，PR #32）：Goal/Selector
  `goalVindicatorCore` 接管近战/寻路/游荡并经 `passiveTail` 收尾；Raider
  prey 仍由 `tickRaiderPrey` pre-AI 处理；`pendingAttack.disablesShield`
  接入斧头破盾；f66 测试覆盖注册/战斗/破盾。
- [ ] 已知残余：Johnny 命名 Vindicator 攻击全部非灾厄生物未实现。

### 6.4–6.6 Phase 6 收尾（2026-12-17）

- [x] 贡献者 PR #29/#33：Fox/Bat/HappyGhast 迁移到 `ai_passive.go` Goal
  （`goalFoxCore`/`goalBatCore`/`goalFlyingHover`），Phase 3 覆盖守卫与
  中性/驯服家族收尾。
- [x] `mobCreaking`（`ai_brain_creaking.go`）：Brain CORE 接管心脏绑定校验、
  裂纹/无敌计时、注视冻结/激活、近战（冷却 40 tick）与游荡；NoAI 保留兼容
  pre-AI 结算；f67 与既有 Creaking 测试通过。
- [x] `mobArmorStand` 无 AI 分支回归测试（`TestPhase6ArmorStandNoAIBranch`）。
- [x] Phase 6.6 完成标准全部勾选；桌面与仓库 `todo-ai.md` 同步（已归档至 `docs/TODO_ARCHIVE.md` §1.90）。

## Phase 5：1.21.11 新生物与专用 Goal（2026-12-17）

- [x] 5.1 审计：Nautilus/ZombieNautilus/Parched/CamelHusk/ZombieHorse/
  Mannequin/CopperGolem 的 mobKinds/元数据/刷怪蛋/掉落/存档/生成来源均由
  现有审计与 f23/f24/f25 测试覆盖；无遗漏 entity_type 常量。
- [x] 5.2（PR #35）：`ai_brain_nautilus.go`；Nautilus/ZombieNautilus Brain
  CORE，保留冲刺/骑手 Breath/陆地窒息/交互驯服与 ChargeAttack；trace
  `nautilus_dash`、`zombie_nautilus_attack`；f68。
- [x] 5.3（PR #36）：`ai_brain_parched.go` + `spear.go`；Parched Brain
  FIGHT/IDLE；共享 `spearTargetInCone`/伤害/冷却/骑乘判定、`goalSpearUse`
  与玩家蓄力释放；trace `parched_bow`；f69。已知近似：无客户端前冲动画/
  lunge 动画；长矛为 consumable 突刺而非投掷物。
- [x] 5.4（PR #37）：CamelHusk 加入 passiveLandKinds（Goal），ZombieHorse
  已由 Phase3 Goal 覆盖；trace 两项；f70。
- [x] 5.5（PR #38）：`ai_copper_golem_goal.go` 金属傀儡 Goal + copper
  aiQueues；Mannequin 无 AI 回归检查；trace `copper_golem_wander`；f71。
  CopperGolem 3 秒检查/开箱动画为客户端表现，仅记录近似。
- [x] 5.6：测试、vet、test-groups verify 通过；文档已同步。

### 4.2.1 中级敌对/下界生物迁移（2026-12-17）

- [x] `mobWarden`（PR #40）：Brain FIGHT/IDLE，愤怒/黑暗/穿墙声波蓄力与近战；
  f72。
- [x] `mobBreeze`（PR #41）：Brain FIGHT/IDLE，风弹/贴脸跳跃避障/滑行；f73。
- [x] `mobEvoker` / `mobVex`（PR #42）：Brain FIGHT/IDLE，尖牙/召唤上限/恼鬼
  飞行近战与盘旋；f74。
- [x] `mobRavager`（PR #43）：Brain FIGHT/IDLE，咆哮全体玩家+nearby mobs/
  灾厄免疫/200 tick；f75。
- [x] `mobPillager`（PR #44）：Brain FIGHT/IDLE，弩箭射程/冷却/后退/寻路；f76。
- [x] `mobGiant` / `mobIllusioner`（PR #45）：Brain 通用近战/游荡；Illusioner
  Raider prey pre-AI 保留；f77；幻术师专属法术为既有近似。
- [x] `mobPiglin` / `mobPiglinBrute` / `mobHoglin` / `mobZoglin` /
  `mobZombifiedPiglin`（PR #46）：Goal/Selector；Piglin 狩猎+近战，Hoglin/
  Zoglin pre-AI 保留；f78。
- 除 `mobArmorStand`/`mobMannequin` 静态实体外，所有 `mobKind` 已注册
  Goal 或 Brain。

### Phase 4 残余补全（2026-12-17）

- [x] 守卫者/远古守卫者近战尖刺反弹 2 点（PR #49；`f79`）。
- [x] 海豚 4800 tick 氧气/水面换气/耗尽溺水（PR #49；`f79`）。
- [x] Johnny 命名卫道士攻击非灾厄活体（PR #50；`f80`）。
- 已知残余：原记录的海豚引路、幻术师法术、4.1 收尾已由 PR #51–#55 收口；
  剩余的全家族 2 trace/benchmark 及 D1 幻术师镜像已由文末 D1–D4 收口。

### Phase 4.1 接口收尾（2026-12-17）

- [x] `aiBrainSensors`：Brain tick 结构化快照（时间/天气/水域/脚下方块/主手/
  生命/仇恨），复用 `ai_senses.go` 且不分配 map。
- [x] `(*aiContext).doActivity`：统一低层 behavior 执行入口。
- [x] 通用 trace memory：`brainSpec.memory` 返回 `aiBrainMemory`
  （state/timer/targetID/cooldown），Frog/Pufferfish 已接入。
- [x] 测试：`TestBrainFullActivitySequence`（IDLE→WORK→PLAY→REST→PANIC→IDLE）、
  `TestBrainSensorSnapshot`、`TestBrainTraceMemorySnapshot`。
- [x] Phase 4.3/4.4 全家族 2 trace 与 benchmark 基线已由 2026-12-18 阶段 D3
  补齐（`TestBrainFamilyTraceCoverage`、`BenchmarkBrainFamilyMatrix`）。

### Phase 4 残余继续收口（2026-12-17）

- [x] 幻术师（PR #53）：180 tick 法术轮换（失明目标 / 自身隐身），f81；
  后续 D1 已修正为原版独立冷却施法状态机；镜像为客户端 `isInvisible()`
  渲染偏移，无服务端假实体。
- [x] 海豚引路（PR #54）：喂食生鱼查询最近 buried_treasure，1200 tick 引路
  记忆与水中目标游动，f82。
- [x] 文档收口（PR #55）与 4.1 通用 trace memory（2026-12-18）。

### Phase 2/4/6 收尾（2026-12-17，PR #56）

- [x] 僵尸海龟蛋破坏接入 `goalZombieCore`（`zombieEggBreaks` 锁外结算，
  f83 测试）；trace 新增 `zombie_attack_villager`。
- [x] Slime/MagmaCube Brain 跳跃排队 `entity.slime.jump` /
  `entity.magma_cube.jump` 音效。
- [x] 新增 `BenchmarkBrainMobAITick`（128 Frog：约 3.99 ms/op、242 KB/op、
  70 allocs/op；无 per-mob map/闭包分配）。

### Phase 6 残余（2026-12-17，PR #58）

- [x] Phantom：`burn_in_daylight` 日光燃烧 + 受击/生物攻击 PANIC 飞行逃跑
  （BRAIN PANIC 优先级 0 > FIGHT 1 > IDLE 2）；f84 测试。
- [x] Slime/MagmaCube 落地粒子（item_slime / flame）；f84 测试。
- [x] Phantom 精确盘旋路径点（阶段 D2）：实现原版 AttackStrategy /
  CircleAroundAnchor / SweepAttack 的锚点、半径 5–15、高度 -4..5、15° 步进、
  5 tick 初始 sweep、80–110 tick 间隔；f63 覆盖盘旋/俯冲/命中回 CIRCLE，
  f84 日光燃烧与受击 PANIC 通过，`phantom_swoop` golden 更新。

### Phase 3 清理与 4.1 trace memory（2026-12-18）

- [x] 删除 `tickMobs` 挂接点后的内联 legacy AI 大分支及 pre-hook 铁傀儡/雪傀儡/
  狼死分支；保留共享 pre-AI 与静态实体分支。
- [x] 新增 `TestAllMobKindsRegisteredOrStatic` 守卫所有非静态 `mobKind` 已注册。
- [x] 通用 `aiBrainMemory` + `brainSpec.memory` trace 快照，
  `TestBrainTraceMemorySnapshot`；pufferfish 场景 golden 因 schema 收缩更新。

### 阶段 D1/D3/D4 AI 残余收口（2026-12-18）

- [x] D1 Illusioner：原版镜像为客户端 `isInvisible()` 偏移副本，无服务端假
  实体；服务端实现独立冷却的 Mirror/Blindness 施法状态机、Hard/目标 ID
  门控、`DATA_SPELL_CASTING_ID`（索引 17）与隐身/flags 同步；f81 重写、
  `illusioner_mirror` trace。
- [x] D3：`TestBrainFamilyTraceCoverage` + 新增 41 个 `TestMobAITrace` 场景，
  28 个 Brain 家族各 >=2；`BenchmarkBrainFamilyMatrix` 28 家族基线见
  `docs/PERFORMANCE_HISTORY.md`。
- [x] D4：Warden 穿墙声波、Breeze 贴脸跳跃、鱼群 `FollowFlockLeaderGoal`
  聚合与 Salmon `DATA_TYPE` 变体/权重；Piglin/Raider/Wither/Dragon 既有
  定向测试与 D3 trace 索引见 `docs/TODO_ARCHIVE.md` §1.91（未完成项见 `docs/TODO.md` §2.5）。
