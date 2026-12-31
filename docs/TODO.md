# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 已完成批次、历史记录与本次移出的说明见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)。
>
> 2026-12-30 整理：已完成条目归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95–§1.106；纯外部客户端视觉/手感、人工对测与长时 soak 验证类条目已删除。世界生成逐方块残差/官方参考对拍类条目已归档并不再作为目标（不追求 0 残差）；外部 1.21.11 审计清单已去重分类至 §2.7。

## 待完成

### 2.6 生物 AI Phase 2–6 未完成项

#### 迁移约束（非独立 TODO，所有 AI 迁移必须满足）

- 先录制 legacy golden：在 `ai_trace_test.go` 添加场景并用 `UPDATE_AI_TRACE=1` 更新 `internal/server/testdata/ai_trace.golden`。
- 在 `BenchmarkMobAITick` 或新增 benchmark 中确认 `ns/op`、`allocs/op` 不回归；legacy 生物保持零额外分配。
- Goal 内只使用 `ctx.random()` / `ctx.nextInt(n)`，保持与 legacy 相同的 `s.nextRandom()` 调用次数和顺序。
- Goal 不直接产生副作用；只能使用 `aiContext` 的 pending helper。
- 通过 `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`、对应生物测试与 `go vet ./internal/server`，并同步 `docs/AI_ARCH.md`。

### 2.7 外部审计清单整合（1.21.11 协议 / 玩法 / 内容 / 技术债）

> 来源：外部 `todo-checklist.md` 与现有 TODO/TODO_ARCHIVE 去重分类。已剔除重复的世界生成残差项、真实客户端人工验证与长时 soak 类条目。

### 2.8 下一阶段战略路线图（P4+：无插件生态 / 多核并行 / 云原生 / SDK / AI 仿真）

> 定位：坚持纯 Go、单二进制、百兆级内存与高并发路线，不背负传统单线程插件运行时包袱；围绕无插件 Vanilla+ 生态、多线程区域化 Tick、云原生极简运维、`pkg/gmcs` 引擎 SDK 与高并发 AI 仿真底座五大方向展开。

#### 2.8.1 无插件生态：数据包（Datapack）、公网稳定性与自动化版本跟进

- [ ] **数据包自定义内容全链路**：支持 `data/<ns>/recipe/*.json`（自定义合成/熔炼/切石/锻造配方并同步配方书）、`data/<ns>/enchantment/*.json`（数据驱动附魔与效果组件）、`data/<ns>/worldgen/*`（自定义维度/群系/噪声/放置地物/结构集覆盖），以及 `/datapack list|enable|disable` 生命周期管理。
- [ ] **公网生产级稳定性与防崩服底座**：建立 7×24 小时自动化 Soak 压测（RSS 内存/goroutine 泄漏/GC 停顿基线）、弱网高延迟与断线重连回归、畸形/超大/高频协议包 Fuzz 与分阶段限流，以及异常退出时的区块/玩家/实体原子落盘（tmp+fsync+rename）与崩溃恢复校验。
- [ ] **官方 Anvil 存档双向无损互迁验证**：建立与官方 Vanilla 服务端存档的双向自动化互迁测试套件（`level.dat`、MCA 区块、方块实体、实体、玩家 `.dat`、进度与统计），验证“官方建档 → gmcs 运行 → 官方读回”及反向路径无数据丢失或损坏。
- [ ] **自动化版本跟进管线（面向 26.x+ 去混淆红利）**：串联 `tools/genregistries`、`tools/genworldgen`、`tools/genstructures` 与协议包 ID/字段差分提取脚本，建立从上游客户端/服务端 Jar 一键生成注册表、输出协议变更清单并执行编译/审计校验的升级管线。

#### 2.8.2 多线程区域化 Tick（Go 版 Folia）

- [ ] **架构前置解耦（治理上帝对象与锁爆炸）**：将 `internal/server` 中 `Server` 的 72 把锁按子系统边界归拢为独立 Manager（访问控制、进度、红石、MSMP/Dialogs、世界/实体），拆分 `mob` 物种专属子结构体指针与巨型 `tickMobs` 锁内阶段，消除跨区域隐式共享可变状态。
- [ ] **动态区域划分与独立 Tick 调度器**：按活跃玩家与强加载区块连通分量将世界动态划分为互不重叠的 `Region`，每个 Region 由独立 Goroutine 以 20 TPS 并行推进区块随机刻、红石、流体、实体与方块实体 Tick，并支持区域自动分裂（Split）与合并（Merge）。
- [ ] **跨区域安全通信与无阻塞异步存盘**：实现跨 Region 实体传送、投射物飞行与边界红石/方块更新的异步 Channel/消息队列传递（禁止跨区直接持锁访问），并将区块序列化与 MCA 写入移出 Region Tick 临界区，实现无阻塞后台存盘。
- [ ] **百人级多核扩展性基准验证**：构建多区域并发压测基准（模拟 100–300 名分布于不同区域的并发玩家与活跃生物），验证多核横向扩展下稳定维持 20 TPS / MSPT < 50ms，且通过 `go test -race` 竞态检测。

#### 2.8.5 高并发 AI Agent / 强化学习仿真底座
