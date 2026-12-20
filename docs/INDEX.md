# 文档索引

本文件是 gmcs 文档的地图：**按角色与任务说明每份文档回答什么问题、以谁为准、
什么时候需要更新**。仓库根 [README.md](../README.md) 是精简入口；项目说明与
快速开始见 [docs/README.md](README.md)。

## 1. 按角色阅读路径

| 你是… | 建议顺序 |
| --- | --- |
| 想先跑起来 | [README.md](README.md) 快速开始 → [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §1 配置 → [README.md](README.md) 功能概览 |
| 运维 / 部署 | [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md)（配置、日志、指标）→ [SECURITY.md](SECURITY.md) → [MIGRATION.md](MIGRATION.md)（带图迁移） |
| 想核对“到底实现了多少” | [README.md](README.md) 功能概览 → [TODO.md](TODO.md) §3 已知限制 → [VANILLA_DIFF.md](VANILLA_DIFF.md)（世界生成差异） |
| 想参与开发 | [CONTRIBUTING.md](CONTRIBUTING.md) → [NEXT_TODO.md](NEXT_TODO.md)（阶段 A–E 细化路线图）→ [TODO.md](TODO.md) §2 待完成 → [DOCS_CHECKLIST.md](DOCS_CHECKLIST.md)（提交前自查） |
| 做协议 / 客户端兼容 | [PACKET_ORACLE.md](PACKET_ORACLE.md)（Clientbound）→ [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md)（Serverbound）→ [UPGRADE.md](UPGRADE.md)（换版本） |
| 做世界生成对齐 | [VANILLA_DIFF.md](VANILLA_DIFF.md) → [worldgen-features-notes.md](worldgen-features-notes.md) → [VANILLA_DIFF_128.md](VANILLA_DIFF_128.md) → [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) |
| 关注性能 | [PERFORMANCE.md](PERFORMANCE.md) §2 当前快照 → 同名文档 §3 历史记录 → [TODO.md](TODO.md) §2.1 P0/P3 |
| 追溯历史批次 | [TODO_ARCHIVE.md](TODO_ARCHIVE.md)（编号 1.1–1.79，按时间倒序） |
| 让 AI Agent 改代码 | 仓库根目录 [AGENTS.md](../AGENTS.md) → 本索引 → 对应专题文档 |

## 2. 文档清单

### 2.1 使用与运维

| 文档 | 内容 | 权威范围 |
| --- | --- | --- |
| [README.md](README.md) | 项目定位、状态边界、快速开始、功能概览、性能结论摘要、测试与数据生成入口 | 功能“是否可用”的概述；细节以链接文档为准 |
| [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) | `gmcs.json` / `world/level.json` / 日志与审计文件字段，全部工具与脚本参数，内置命令表 | **唯一字段与参数来源**；其它文档不得复制字段表 |
| [MIGRATION.md](MIGRATION.md) | gmcs ↔ 原版服务器地图迁移步骤、会丢失什么、验证清单 | 迁移流程与已知丢失项 |
| [MAP_CONVERT.md](MAP_CONVERT.md) | `tools/mapconvert` 用法、gmcs 存储格式（v21）与转换范围 | 转换工具行为 |

### 2.2 开发与流程

| 文档 | 内容 | 权威范围 |
| --- | --- | --- |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 开发环境、测试要求、修改约定、文档分工、提交与 PR 流程 | 贡献流程与代码约定 |
| [DOCS_CHECKLIST.md](DOCS_CHECKLIST.md) | 发布 / PR 前的文档一致性自查（自动检查 + 手工检查） | 文档质量门禁 |
| [UPGRADE.md](UPGRADE.md) | 升级 Minecraft 版本时的协议常量、数据生成、存档与测试清单 | 版本升级步骤 |
| [PERFORMANCE.md](PERFORMANCE.md) | benchmark 方法与当前快照、历史优化记录、未覆盖范围 | **唯一性能数字来源**；README 只放摘要 |

### 2.3 兼容性与验证

| 文档 | 内容 | 权威范围 |
| --- | --- | --- |
| [PACKET_ORACLE.md](PACKET_ORACLE.md) | Clientbound 包清单、验证级别定义、逐项测试与 oracle 运行方式 | 下行包覆盖与验证级别 |
| [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md) | Serverbound 包解析覆盖、明确忽略项与 partial 缺口 | 上行包覆盖与已知缺口 |
| [VANILLA_DIFF.md](VANILLA_DIFF.md) | 与原版 1.21.11 的协议 / 世界生成差异复核、已修正项与未收敛主因 | 当前世界生成残差的主要叙述 |
| [VANILLA_DIFF_128.md](VANILLA_DIFF_128.md) | 128×128 区块参考对比的完整结果与差异分类 | 大范围参考基线 |
| [worldgen-features-notes.md](worldgen-features-notes.md) | 地物逐方块对拍的阶段记录、复跑命令与修复来源 | 地物级对拍历史与回归测试索引 |
| [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) | 各类官方结构的参考世界、残差与 blocked 项 | 结构覆盖与验证状态 |
| [AI.md](AI.md) | 生物 AI 的目标选择、寻路、特殊 AI 矩阵与验证边界 | 生物 AI 现状与残差 |
| [AI_ARCH.md](AI_ARCH.md) | Goal/Selector 与 Brain/Activity 架构、迁移清单与文件地图 | AI 架构与迁移状态 |
| [todo-ai.md](todo-ai.md) | Phase 2–6 迁移执行清单与历史过程记录（非当前待办来源） | AI 迁移历史过程；当前残余以 TODO/AI.md 为准 |

### 2.4 状态与计划

| 文档 | 内容 | 权威范围 |
| --- | --- | --- |
| [TODO.md](TODO.md) | 状态快照与验收入口、优先级路线图（P0–P3）、审计补充待办、已知限制 | **当前待办与限制的唯一来源** |
| [NEXT_TODO.md](NEXT_TODO.md) | PR #75 后的阶段 A–E 详细执行清单、验收标准与开工顺序 | 阶段性可执行路线图；总体待办仍以 TODO.md 为准 |
| [TODO_ARCHIVE.md](TODO_ARCHIVE.md) | 已完成批次 1.1–1.79 与早期功能明细（按时间倒序） | 历史记录，只增不改；数字反映当时版本 |

### 2.5 安全

| 文档 | 内容 | 权威范围 |
| --- | --- | --- |
| [SECURITY.md](SECURITY.md) | 已修复的安全问题、加固方式、剩余风险与验证方式 | 安全结论与剩余风险 |

## 3. 单一来源（写在哪）

同一事实只在一处维护，其它文档链接过去：

| 事实 | 维护位置 |
| --- | --- |
| 配置字段、默认值、校验规则 | CONFIG_AND_TOOLS.md §1 |
| 游戏内命令、控制台命令 | CONFIG_AND_TOOLS.md §6 / README 控制台小节 |
| 工具与脚本参数 | CONFIG_AND_TOOLS.md §3–§5 |
| 性能数字 | PERFORMANCE.md（README 只保留结论摘要） |
| 待完成项与已知限制 | TODO.md（阶段执行细化见 NEXT_TODO.md） |
| 已完成批次与历史结论 | TODO_ARCHIVE.md |
| 协议包覆盖 | PACKET_ORACLE.md / SERVERBOUND_COVERAGE.md |
| 世界生成残差 | VANILLA_DIFF.md（汇总）+ 对拍记录文档（明细） |

## 4. 状态标记与引用约定

- `[ ]` 未开始或未验证；`[~]` 有实现但有已知差异；`[x]` 有可复现测试或官方
  参考验证；`[!]` 被外部条件阻塞。
- 引用待办写 `TODO.md §2.2.5`，引用归档写 `TODO_ARCHIVE.md §1.51`，
  引用性能记录写 `PERFORMANCE §3.75`。章节编号一经发布不再变更。
- “当前值”与“历史记录”必须区分：性能数据、世界生成残差都标注日期与基线；
  单次观测明确写“单次观测”，缺失数据写“未取得”，不能当作 0。
- 删除审计/计划类文档时，在被引用处保留“已删除”说明并指向替代文档，
  不要留下指向不存在文件的链接（`scripts/check_docs_links.py` 会检查）。

## 5. 命名与归档约定

- 文件名：专题文档用大写 snake case（`VANILLA_DIFF.md`）；历史遗留的
  `worldgen-features-notes.md` 因被大量引用而保留原名。
- 大文件拆分：`TODO.md` 只放当前工作，已完成批次进 `TODO_ARCHIVE.md`；
  `PERFORMANCE.md` 用“第 2 节当前 / 第 3 节历史 / 附录补充”分段，
  不再继续在文件末尾追加新章节而不编号。
- 新增文档时同步更新：本索引、[README.md](README.md) 的文档导航、
  [CONTRIBUTING.md](CONTRIBUTING.md) §7 的文档分工表。
