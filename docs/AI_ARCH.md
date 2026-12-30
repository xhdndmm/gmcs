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

