# TODO

> 当前适配版本：1.21.11（协议 774）
>
> 最后整理：2026-12-24（归档 §1.89：区域效果云 DATA_WAITING 元数据同步与
> 独立云等待结束更新；地表/三维寻路支持真实支撑方块、空碰撞植物净空与
> 支撑格地形代价；§1.88：末地水晶/Passengers 持久化、告示牌
> filtered_messages 模板→方块实体→区块 v25 全链路保留与 /data 读写；
> §1.87：区域云玻璃瓶采集与持久化边界、非生物
> Passengers 写入 entities.json、模板告示牌样式归一化、水生/飞行/Allay 专属
> 三维代价模型与基准、破坏链附魔组合与钓鱼/烟花网络边界测试；
> §1.86：AEC 持久化/药水效果、告示牌样式写入区块 v24、painting 命令选择器
> 与非生物 Passengers、飞行/水生/Allay 三维寻路代价接入与 P1/P2 边界测试；
> §1.85：P5 `/summon` 剩余实体与展示框完整组件、
> 告示牌样式/蜂箱 bees `/data`、P3 掠夺者弩装填/劫掠兽冲撞/三维寻路代价
> 接入与 AI golden 更新；§1.84：世界生成高度查询复用高度图；
> §1.83：实体流体盒查询批量读取；§1.82：P5 命令树/补全与 `/summon` 展示框/末地
> 水晶、组件与地图 NBT 扩展、shelf/pot_decorations 容器边界；P2/P5
> `generic.luck` 属性与浮点钓鱼幸运；P3 三维寻路地形/开门代价模型与基准；
> 上一条 §1.81 保留 P1 方块实体/容器掉落与 `/data`、P2 浮标/船水流漂移与
> 烟花伤害/载具爆炸、P3 监守者/旋风人 Pose 与猪灵交易延迟、P5 `/summon`
> 复杂 NBT/block_state 组件/地图原版 NBT；
> §1.80 保留玩家头颅 profile、延迟光照调度、末影龙、AI 与烟花伤害；
> 2026-12-21 协议覆盖 146/64 行与 oracle 记录保留在正文，
> 下一阶段详细路线图仍见
> [NEXT_TODO.md](NEXT_TODO.md)，已完成批次移入 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 完成定义：有明确原版依据 + 回归测试或可复现参考残差 + `go vet`/`go build`/
> 相关定向测试通过 + 文档同步；不把“测试通过”扩大为“与原版完全一致”。
>
> 工作方式：一次只改一个可验证变量；世界生成改动附 `tools/vancmp` 前后残差；
> 修复 bug 必须带回归测试；性能改动先有 profile/benchmark 证据。

## 本文结构

| 章节 | 内容 | 什么时候看 |
| --- | --- | --- |
| [§2 待完成](#待完成) | 路线图（P0–P3）、审计补充待办、下一批任务 | 决定“接下来做什么” |
| [§3 已知限制](#已知限制) | 仍未解决或会改变可观察行为的条目 | 判断“能不能宣称完成” |
| [§2.0 状态快照与验收入口](#20-当前快照审计基线与验收入口) | 当前基线、审计来源、验收命令 | 需要复跑或引用数字 |
| [TODO_ARCHIVE.md](TODO_ARCHIVE.md) | 已完成批次 1.1–1.79 与早期功能明细 | 追溯“什么时候做过什么” |

引用约定：`TODO.md §2.2.5` 指本文件编号；已完成工作引用
`TODO_ARCHIVE.md §1.x`。章节编号保持不变，避免代码注释与历史文档中的引用失效。

## 当前未完成总表

按“先门禁、再对齐、后扩展”的顺序推进，细节见对应章节。

| 区域 | 内容 | 入口 |
| --- | --- | --- |
| 下一阶段路线图 | 按「门禁 → 世界生成 → 玩法/协议 → 性能扩展」推进 | [NEXT_TODO.md](NEXT_TODO.md) |
| P0 可玩性/稳定性/验证门禁 | CI 与回归门禁、真实客户端区块流送、长时稳定性、性能回归 | §2.1 |
| P1 原版世界生成完全对齐 | 地物/树木逐方块收敛、结构 jigsaw、基础地形与远区边界 | §2.1 |
| P2 功能与协议完整性 | 移动物理/载具、AI/生成/状态效果、方块物品容器红石、协议命令 oracle | §2.1 |
| P3 内容扩展与长期优化 | 内容覆盖、性能与内存、工程质量与文档 | §2.1 |
| 审计补充待办 | 世界生成/方块/生物/非生物/协议/性能/工程 7 类 | §2.2 |
| 下一批可执行任务 | 顺序执行的短清单，完成一项提交一次 | §2.3 |
| 世界生成历史技术记录 | 残差技术细节与实验记录 | §2.4 |
| 已知限制 | 不可忽略的行为边界 | §3 |

## 1.5 下一阶段路线图（2026-12-20 同步）

阶段 A–E 的详细任务、验收标准与执行顺序已拆分为独立文档
[NEXT_TODO.md](NEXT_TODO.md)；阶段 A 的上游 PR #75 已关闭并记录，保留验证门禁：

- **阶段 A**：Linux race 连续两次、区块流送指标、2 小时 soak、性能基线（A1 已记录上游 PR #75 CLOSED）
- **阶段 B**：完整下界/全局复跑、forceload 边界、森林树方块、村庄 jigsaw、雕刻器与单地物参考
- **阶段 C**：移动/载具/碰撞、流体/红石/容器、生成/状态效果、协议命令 oracle、结构与元系统
- **阶段 D**：Illusioner 镜像分身、Phantom 路径点、全 Brain trace/benchmark、复杂 AI 对拍、legacy 清理
- **阶段 E**：区块生成/发送性能、AI 分区并行、内存/soak 基线、工程质量与文档

修改/勾选阶段任务时同步维护 `NEXT_TODO.md`，不要把详细清单重新复制回本文件。

阶段 B 主世界 2048×2048 在 `543be63d` 的复跑结果为有结构 **0.5082%**、无结构
**0.2804%**，各 16,384 区块、缺失 0。4096×4096 主世界及下界仍待复跑。
参见 [阶段 B 复跑](VANILLA_DIFF.md#阶段-b-复跑)。

## 待完成

### 2.0 当前快照、审计基线与验收入口

#### 当前快照

- **可玩性基线**：登录/配置阶段、区块流送、核心世界与容器、命令、天气、
  战斗、农业、状态效果、床重生、主要生物、服务端地图与配方书均已可用。
- **生产结构放置（2026-12-10 修复）**：`structuresEnabled` 此前默认 false，
  服务器从未放置结构、`<WorldDir>/structure_starts` 从未创建；现默认 true，
  新生区块会放置结构与 Beardifier，已有区块不会回溯。单次观测区块 (0,0)
  种子 4321 生成 1.78s → 2.51s（非 benchmark，见 PERFORMANCE §3.76）。
- **世界生成基线**（官方 1.21.11 无界面服务端，种子 4321；以下除注明外
  均为历史记录，最新复跑与证据见 TODO_ARCHIVE.md §1.18 和 §2.2.1）：
  - 2026-12-22 官方隔离对拍，纯地形 64 区块 **0 / 6,291,456**，修复前 16
  - cave-only、cave+extra、三种雕刻器组合均为 **0 / 6,291,456**，修复前分别为 16、20、20
  - 远区内部区块基础地形：**0**；forceload 边界 2026-12-19 新生成 4×4 窄窗口与
    12×12 扩圈参考在 `-halo 0/1/3` 下均为 **0 / 1,572,864**；历史快照
    **1,239 / 1,572,864** 未在新参考复现（见 VANILLA_DIFF.md）
  - 主世界密度探针 8×8：**0 / 6,291,456**；下界基础地形 8×8：
    **0 / 2,097,152**；末地基础地形 8×8：**0 / 2,097,152**
  - 末地完整地物+结构 8×8：**0 / 2,097,152**；下界完整 8×8：
    **399,359 / 2,097,152**；主世界完整 8×8：**26,369 / 6,291,456**
    （2026-12-07 记录；2026-12-08 语义修正后未复跑）
  - 无结构森林 4×4 全部方块名 **13,782 / 1,572,864**，本轮修复前 14,293。
    橡木/白桦原木和树叶 **6,179**，全树种原木和树叶 **9,765**。
    参考与命令见 [森林选择器内的倒木](VANILLA_DIFF.md#森林选择器内的倒木)。
  - 村庄结构 16 区块：隔离参考 **2 / 1,572,864**（2026-12-21；174 片段布局
    已与官方 NBT 逐项一致）；默认含地物参考的历史 1,735 不能与隔离值混用
  - 试炼密室 jigsaw/内容已接入；旧文档“gmcs 未实现 trial_chambers”已过期
  - 主世界“基础地形 5,195”是含 `-ore-veins=true` 的旧记录，差异来自矿脉
    而非含水层；按 `-ore-veins=false` 复跑为 **0**（见 `WORLDGEN_AUDIT` 10，
    该文件已删除，复跑方法见 VANILLA_DIFF.md）。
- **移动物理**：船/矿车/猪/马/骆驼等骑乘、箱子船与箱子坐骑 GUI、船桨动画、
  矿车弯轨圆弧与坡道、鞘翅完整滑翔与烟花推进、传送确认跟踪、铁轨自动连接、
  装饰方块精确碰撞形状已接入；真实客户端手感仍待外部验证。
- **最近全量测试（2026-12-20，Linux amd64，i7-12700F/20 逻辑核，Go 1.27.5）**：
  - `scripts/test.sh --no-race` 通过（gofmt/vet/build/文档链接/测试分组/全量单测）：
    `internal/server 114.9s`、`internal/world 3.0s`、`internal/world/vanilla 24.5s`。
  - `go test -race -count=1 -timeout=20m ./...` 通过（0 data race）：
    `internal/server 993.7s`、`internal/world 27.5s`、`internal/world/vanilla 311.2s`。
  - 仓库规模：18 个包、1,305 个 Go 文件（798 个测试文件）、3,740 个顶层
    Test/Example、69 个 benchmark；测试分组 server 2,815 / world 134 /
    vanilla 367。
  - 说明：这是单次全量 race 通过，连续两次同提交 race 门禁仍待（见 NEXT_TODO A2）；
    官方客户端 packet oracle 与真实客户端/长时 soak 仍未运行。
- **历史测试记录**：2026-12-07 Windows 全量 `go test ./... -count=1` 通过；
  2026-12-05 `030efee` 与后续批次全量 `go test -race ./...` 各通过一次
  （0 data race）；连续两次同提交 race 门禁仍待。
- **2026-12-24 功能批次 §1.89 补充**：`minecraft:area_effect_cloud` 元数据
  补齐索引 9 `DATA_WAITING`（初始值按 `age < waitTime`，等待结束向附近
  玩家补发 false）；地表寻路改为从列顶向下找真实满顶面支撑方块，高草/花等
  空碰撞方块不抬高脚部、栅栏/墙等占据脚部的方块不可站立，生物身体按
  `mobBodyHeight` 检查空碰撞净空；三维地面代价同时检查脚部格与支撑格，
  修正灵魂沙/灵魂土/岩浆块在 y-1 时漏算 +0.5。
- **2026-12-24 功能批次 §1.88 补充**：末地水晶坐标/UUID/Passengers 写入
  `entities.json`（`end_crystals`）并在重载时恢复，末地开战仅在没有已恢复
  末地水晶时生成默认 10 颗，销毁/重生时解除乘客关系并保留其它维度水晶；
  结构模板告示牌 `filtered_messages` 进入 `GeneratedBlockEntity`、
  `world.BlockEntity`、方块实体合并、区块存储 v25、客户端 Block Entity
  Data 与 `/data` 读写，玩家重新编辑告示牌时清除该侧旧过滤文本。
- **2026-12-24 功能批次 §1.87 补充**：区域云玻璃瓶采集支持龙息云与独立
  区域云且持久化边界值 clamp；展示框/画/Display 的 Passengers 写入
  entities.json 并重载恢复；告示牌样式接入结构模板 NBT 合并，具体告示牌
  名称归一化为 sign/hanging_sign（`filtered_messages` 仍缺）；水生/飞行/
  Allay 使用专属三维代价模型并补充 benchmark；新增破坏链附魔组合、钓鱼
  入水网络包顺序与烟花 Explode 包边界测试。`ai_trace.golden` 与
  `ai_passive_trace.golden` 均无变化；末地水晶乘客仍未持久化。
- **2026-12-24 功能批次 §1.86 补充**：区域云支持药水效果与 `entities.json`
  持久化；告示牌颜色/发光/蜡封写入区块存储 v24 并可重载恢复；painting
  加入命令选择器与 `/data` Variant/Facing；展示框/画/水晶/Display 支持运行时
  Passengers 子生物跟随；飞行/水生/Allay 三维寻路接入地形代价回调。
- **2026-12-24 功能批次 §1.85 补充**：P5 新增 painting/firework_rocket/
  fishing_bobber/area_effect_cloud `/summon`、展示框完整物品组件与持久化、
  告示牌 front/back 颜色发光嵌套 `/data`、蜂箱 bees `/data`；P3 新增掠夺者
  25 tick 弩装填/装填冷却后退、劫掠兽 20 tick 冲撞与三维地面寻路地形/门
  代价接入；`ai_trace.golden` 仅 `pillager_fight` 与 `ravager_fight` 变化。
  完整 server/race/oracle 与真实客户端验证仍未完成。
- **2026-12-24 性能批次 §1.83/§1.84 补充**：实体流体盒多格查询改为按列
  批量读取（`LoadedColumn`）；世界生成 `chunkHeightmap` 复用 `GeneratedChunk`
  维护的 `WORLD_SURFACE_WG` 高度。基准与验证记录见
  `TODO_ARCHIVE.md §1.83/§1.84` 与 `PERFORMANCE.md §3.84/§3.85`；
  Linux/CGO race、真实服务器负载收益与官方逐帧/逐方块对拍仍未验证。
- **2026-12-24 批次 §1.82 补充**：命令树/补全、`/summon` 展示框与末地
  水晶、组件校验、地图 banners/frames 等 NBT 往返、shelf/
  `pot_decorations` 容器边界、`generic.luck` 属性与浮点钓鱼幸运、三维寻路
  地形/开门代价模型与基准已实现并有定向测试；以下路线图条目仍保持未完成/
  未验证标记，不因本批测试通过而视为与原版完全一致。
- **明确阻塞**：不允许启动游戏 UI 客户端，因此真实客户端渲染、操作手感与
  长时在线只能通过协议级/服务器级准备和外部人工验证推进。
- **性能基线**：2026-12-15 世界生成器深度优化后（i7-13700HX，Go 1.27.1，
  开启结构），顺序主世界区块生成中位数 **18.76 ms/块**（基础地形 **6.27 ms/块**），
  16×16（256 块含落盘）预取 Low 档 **89.8 chunks/s** / High 档 **213.7 chunks/s**
  （同机官方 1.21.11 热 JIT 为 34.9 chunks/s），详见 [PERFORMANCE.md §2.13](PERFORMANCE.md#213-世界生成器深度优化与官方-12111-区块生成对照2026-12-15最新)
  与 [§3.83](PERFORMANCE.md#383-世界生成器深度优化2026-12-15)；多人实体跟踪与
  100/300 人 loopback 压测见 [PERFORMANCE.md §2.1–2.2](PERFORMANCE.md#2-当前基准快照实测)。
  真实客户端流送与长时资源回归仍未验证。
- **当前代码单次基线（2026-12-20）**：`bash scripts/bench-baseline.sh 1` 与
  世界生成专项 `-benchtime=20x -count=1` 单次观测记录在
  [PERFORMANCE.md §2.14](PERFORMANCE.md#214-当前代码固定入口基线2026-12-20单次复测)：
  `BenchmarkGenerateChunkSequential` 41.9 ms / 29.4 MB / 21,736 allocs，
  `BenchmarkGenerateBaseChunk` 5.07 ms / 365 KB / 620 allocs；与 2026-12-15
  中位数差异未归因，不作为性能回退或改进结论。

#### 审计来源与基线

> **审计文件状态**：下表 10 个 `*_AUDIT.md`、`WORLDGEN_AUDIT.md` 与
> `REVIEW_2026-12-07.md` 已在 `030efee` 删除；表内结论只保留为历史基线，
> 不再作为当前证据。下文出现的 `WORLDGEN_AUDIT 10.x` 是当时的章节号，
> 只作背景。当前可复跑的依据是 [VANILLA_DIFF.md](VANILLA_DIFF.md)、
> [VANILLA_DIFF_128.md](VANILLA_DIFF_128.md)、
> [worldgen-features-notes.md](worldgen-features-notes.md)、
> [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) 与本文 §2.4；生物/方块结论以
> §2.2.2/2.2.3 与对应测试为准。

| 审计 | 基线 | 覆盖范围 | 关键结论 |
| --- | --- | --- | --- |
| `BIOME_AUDIT.md` | `bc8ba38` | 65 个群系（主世界 55 / 下界 5 / 末地 5） | 参数/地物运行时已覆盖，逐群系/逐方块未完成，全部 `[~]` |
| `BLOCK_AUDIT.md` | `3b743d8` | 1,166 个方块注册项 | 注册/state/碰撞/基础光照已覆盖；特殊行为按类别部分完成，不能称全部完成 |
| `DIMENSION_AUDIT.md` | `04b36d1` | 主世界/下界/末地 | 三个维度均 `[~]`；真实客户端/2 小时/100 次重连未验证 |
| `FEATURE_AUDIT.md` | `3404eb2` | 204 个被群系引用的 placed_feature | 运行时覆盖 `[x]` 172、`[~]` 32、`[ ]` 0；2026-12-10 严格审计（要求单地物/逐方块参考）为 executed 22 / approximate 48 / unverified 134 |
| `FILE_AUDIT.md` | `615c0dc` | 502 个 Go 文件 | 42 个文件仍含 TODO/未实现/暂不支持标记 |
| `FRIENDLY_MOBS_AUDIT.md` | `04b36d1` | 被动/友好/可交互生物 | 基础类型、掉落、部分繁殖/骑乘/剪毛/挤奶完成；完整交互未完成 |
| `HOSTILE_MOBS_AUDIT.md` | `e180309` | 敌对/危险生物 | 基础类型已补齐；完整目标选择/寻路/特殊 AI 未完成，0 个达到完整逐项验证 |
| `NEUTRAL_MOBS_AUDIT.md` | `e180309` | 中立生物 | 基础触发已覆盖；完整原版中立 AI 未完成 |
| `NON_MOB_ENTITIES_AUDIT.md` | `3b743d8` | 投射物/载具/显示实体等 | 主要投射物/载具路径已有；多种实体仍缺失，未完成 |
| `STRUCTURE_AUDIT.md` | `81d4ef6` | 34 个官方结构 | 34/34 有生成路径；`[x]` 0、`[~]` 34；没有结构通过完整逐方块参考验收 |
| `WORLDGEN_AUDIT.md` | `2026-12-10` | 地形/雕刻器/地物/结构/参考世界 | 主世界密度、下界/末地基础地形、末地 8×8 完整生成均为 0；下界完整 399,359、主世界完整 26,369、森林 4×4 7,686、村庄 1,735；含水层 5,195 旧记录为矿脉采样差异，`-ore-veins=false` 为 0；远区 forceload 边界仍非 0 |

> 审计基线较旧时，数字必须先按最新代码复跑再引用；本文件保留“历史记录”
> 与“当前待验证”两种表述，避免把旧数据当成最新结论。

#### 验收命令与基线

##### 本地快速验证

```bash
export PATH="/c/Users/ziyua/tools-go/go/bin:$PATH"
go vet ./...
go build ./...
go test ./internal/protocol ./internal/registry ./internal/world/vanilla -count=1
```

##### 服务端定向测试

```bash
go test ./internal/server -run '<targeted>' -count=1
```

##### CI 全量

```bash
go test -race -count=1 -timeout=20m ./...
```

Linux CI 为准；Windows 本地历史上的临时目录 `.mca` 清理噪声已由
`joinServer` 统一 `closeWorlds` 修复，定向测试可通过。若仍出现
`TempDir RemoveAll cleanup`，应先检查测试是否绕过了 `joinServer`，不要
直接当成功能失败。

##### 世界生成参考

参考世界、数据包、种子与坐标见 `docs/worldgen-features-notes.md`。
每次改动至少记录：

```text
种子：
区块范围：
数据包/开关：
vancmp 参数：
改动前残差：
改动后残差：
差异方向（官方有/gmcs 无，或反之）：
```

##### 当前验收基线

| 项目 | 当前值 | 目标 |
| --- | ---: | ---: |
| 纯地形 64 区块 | 0 / 6,291,456（2026-12-22 隔离复跑） | 保持 0 |
| cave / cave+extra | 两组均为 0 / 6,291,456（2026-12-22 隔离复跑） | 保持 0 |
| 远区内部基础地形 | 0 | 保持 0 |
| 远区 forceload 边界 | 0（2026-12-19 新参考；历史 1,239 未复现） | 保持 0 / 解释历史差异 |
| 森林 4×4 树方块（橡木/白桦原木和树叶） | 6,179 / 1,572,864 | 0 |
| 村庄 16 区块（隔离） | 2 / 1,572,864（2026-12-21） | 0 |
| Linux 全量/race | 2026-12-20：`go test ./...` 与 `go test -race -count=1 -timeout=20m ./...` 均通过（server 993.7s、world 27.5s、vanilla 311.2s，0 data race） | 连续两次同提交 race 仍待 |
| 三维度压测 | `e728b19`：12 客户端 30s，4,848 ChunkData ≈161.6/s，峰值 RSS 406.7 MiB | >8/s、<500 MiB |

> 注意：上表是 4×4 区块窗口。文档历史中的森林 4 区块窗口
> （`5,394 / 393,216`）来自已删除的旧参考，当前不再引用，也不与上表混用。

### 2.1 优先级路线图

#### P0：可玩性、稳定性与验证门禁

##### P0-1 CI 与回归门禁

- [x] 全量 Linux `-race` 中暴露的 `TestIdleReleaseStages` 时钟问题
- [x] 载具库存 `vehicle.Storage` 的竞争写回（`flushContainer` 使用 `entityMu`）
- [x] 测试直接调用 `closeContainer` 与读循环竞争
- [~] Linux `go test -race -count=1 -timeout=20m ./...`：`030efee` 与
  本批最终代码各全量通过一次（2026-12-05，约 549 s / 338 s server 段）；
  仍待“同一提交连续两次”。
- [x] 拆分 CI 门禁（2026-12-07）：`checks`（gofmt/vet/build）作为快速门禁，
      `unit` 与 `race` 按 server/world/protocol+registry/cmd/tools 五组矩阵并行，
      保留全仓覆盖并把 PR 等待时间降到最慢分组；`.github/workflows/ci.yml` 已更新。
- [x] 为 `go test` 建立失败重跑规则：`scripts/rerun-tests.py` 解析
      `go test -json`，首次失败后按包和测试名定向重跑一次，区分
      persistent 与 flaky；已用于 CI unit/race 矩阵。
- [x] 在 CI 记录测试耗时、失败用例与 race 摘要：脚本输出最慢 10 个包、
      失败包/测试与重跑结果，原始 JSON 事件写入 `logs/test-json.log`；
      race 矩阵通过 `GOFLAGS=-race` 复用同一流程。
- [x] 将 Windows 临时目录清理噪声单独标记，不再误判为断言失败：`joinServer` 在 Serve 停止后统一 `closeWorlds`，定向测试不再因仍打开的 `.mca` 句柄失败。
- [x] 继续消除同类句柄泄漏（2026-12-07）：`World.Close` 等待预生成 worker
      退出后再释放区域句柄（worker 可能在清理后重新 open）；`tools/mapconvert`
      测试与 `BenchmarkLoadChunkPayload` 显式释放目录句柄。回归测试：
      `TestCloseWaitsForInFlightPrefetch`，定向 `TestDuplicateLoginReplacesOldSession`、
      `TestConversionRoundTripDirectories`。

**验收**：同一提交连续两次 Linux race 全量通过；失败日志能直接定位到用例。

##### P0-2 真实客户端区块流式加载回归

> 阻塞：仓库环境禁止启动游戏 UI 客户端。以下视觉/手感项待外部人工验证；
> 服务器侧队列与内存指标可以先独立完成。

- [!] 固定测试矩阵：`view_distance=2/6/10/16`，出生、直走、斜走、高速飞行、
      掉线重连、跨维度、死亡重生（需要可运行客户端）
- [~] 记录首次进入世界的 7×7 中心区块铺满时间：服务器侧指标已就绪
      （`ChunkFillSamples/LastNanos/MaxNanos`），可在 `gmcsload`/真实客户端
      登录后从 `/debug/metrics` 采样；本机尚未记录代表性数值
- [~] 记录连续移动时前方区块追平时间与最大空洞数：服务器侧指标已就绪
      （`ChunkStreamHoles*`、`ChunkStreamCatchUp*`），数值记录仍待
- [ ] 验证区块边界处方块、光照、实体不闪烁、不重复、不丢失
- [x] 验证传送/重生/维度切换后旧区块卸载与新中心区块重发（2026-12-10）：
      同维度 /tp 保留 sentChunks（修复重复 ChunkData 与漏发 Forget），跨维度/
      重生仍重置；streamChunks 的 generation 校验与入队原子化。测试
      `TestTeleportChunkResend`/`TestRespawnChunkResend`/
      `TestDimensionSwitchChunkResend`/`TestChunkStreamStopsAfterGenerationChange`；
      mi `-race` 通过。真实客户端视觉仍待。
- [x] 验证预取队列积压时的降级策略（降低发送速率而不是阻塞 tick）（2026-12-10）：
      `TestPrefetchDegrade*` 与 `TestSessionChunkBacklogDegradesWithoutBlockingTick`；
      队列满丢弃/回退、tick 前进、rate=1 限速、队列有界并排空。未改生产代码。
- [x] 验证客户端 Chunk Batch Received 慢时不会无限堆积帧缓存（服务端按回报速率节流 + 有界帧缓存测试）
- [x] 把上述观测做成脚本或服务器侧指标，减少对人工截图依赖（2026-12-10）：
      `MetricsSnapshot` 新增 `ChunkFill*`、`ChunkStreamHoles*`、
      `ChunkStreamCatchUp*`、`ChunkStreamQueue*`，`/debug/metrics` 输出；
      测试 `TestChunkStreamWindow*`、`TestChunkStreamMetricsEndToEnd`；
      说明见 `docs/PERFORMANCE.md` §3.75。仍是服务端发送侧代理指标，
      不代表客户端渲染/可交互时间。

**验收**：`view_distance=10` 下沿直线移动 512 格无可见空洞；断线重连不出现
永久空洞；区块队列与内存不持续增长。

##### P0-3 长时稳定性与故障恢复

- [ ] 2 小时以上单玩家/多玩家在线，含跑图、爆炸、容器、战斗、天气
- [~] 反复重连 100 次（2026-12-07）：10 轮 × 10 离线客户端、随机漫游 2 秒；
      空闲 35 秒后 goroutine 从基线 16 → 峰值 24 → 回落到 16，RSS
      336 MiB → 48 MiB，日志无 error/panic。未单独统计 fd 数量与实体表
      峰值，长时间 soak 仍未做。
- [~] 自动保存与手动 `/save-all` 并发时的一致性：新增
      `TestSaveAllWorldsConcurrent`（8 个并发保存 + 20 帧 tick）；
      各子系统锁与原子写路径已覆盖，race 检测依赖 Linux CI。
- [x] 强杀进程后重启：region sidecar、players.json、entities.json、
      structures 数据不损坏（2026-12-10）：6 类 region journal 崩溃窗口、
      players/entities 临时文件残留与损坏文件、结构起点 store temp/损坏回退、
      保存后快照重开端到端；`TestRegionRecovery*`、`TestSaveCrash*`、
      `TestStructureStartStore*`。修复 `saveEntities` 未 fsync 的原子写缺陷
      （改用 `writeAtomicFile`）。崩溃现场用文件系统状态模拟，未在 Linux
      实机做 2 小时 soak。
- [x] 磁盘满/只读/压缩失败时的错误处理与可恢复性（2026-12-10）：
      `TestRegionIO*` 覆盖目录不可用、区域文件只读（journal 已落盘 → 恢复可写
      后重放）、journal 路径被占用、255 扇区超限、zlib 损坏；
      `TestSaveAllWorlds*`/`TestSavePlayerAndEntityFilesFailure*`/
      `TestAtomicFileFailure*` 验证 save-all 失败保留内存 dirty、tick 继续、
      旧文件完整、恢复后可保存。未直接注入 ENOSPC（用超限负载/只读作为等价
      故障）；Windows 上目录只读用例会 Skip，Linux CI 非 root 会实际执行。
- [x] 登录/配置阶段超时、半包、恶意压缩比与超大包的上限（2026-12-10）：
      协议层已覆盖超长帧、截断帧、声明长度不匹配、压缩炸弹与发送侧超大包；
      新增真实 TCP 用例 `TestLoginTimeoutClosesStalledConnection`（不发/半包）
      与 `TestConfigurationTimeoutClosesPartialFrame`（配置半包）：连接由读
      超时关闭、goroutine 回落到基线 +8；生产超时默认仍 30s。
- [~] 观察 30s/2m/5m/15m 空闲释放阶段是否真正释放内存与句柄：阶段 1 的
      区块/运行时缓存释放与 RSS 回落已用 8 客户端 loopback 观测（约
      252 MiB → 109 MiB）；阶段 2–4 仍以定向测试（`TestIdleReleaseStages`）
      为准，未做长时间连续观测。

**验收**：2 小时 RSS 曲线无单调增长；强杀重启后无区块/玩家数据丢失；
异常 IO 不导致 panic 或静默丢档。

##### P0-4 性能回归与可观测性

- [x] 固定基准入口 `scripts/bench-baseline.sh`：区块生成/暖缓存、编码、
      保存、实体 tick、服务端 tick。
- [~] P50/P95/P99 tick：`MetricsSnapshot` 已提供最近 1024 帧的
      P50/P95/P99（环形原子样本）；空世界测试与单玩家/10/20 玩家轻量会话
      矩阵已记录（`TestTickLatencyPlayerMatrix`，不含真实网络/客户端负载）。
      tick 循环已改为固定目标时刻追帧（落后 >2 s 重置），不再因
      `time.Ticker` 丢帧导致长期 TPS 下降（`TestAdvanceTickDeadline`/
      `TestTickLoopRunsAtConfiguredRate`）。
- [x] `Server.MetricsSnapshot` 指标快照：tick、区块发送、缓存命中/未命中、
      玩家/生物/掉落物/经验球/载具/漏斗数量。
- [x] `MetricsSnapshot` 已暴露区块队列长度、加载中请求数、内存区块数；
      2026-12-07 增补：区块磁盘读取/未命中/生成次数与累计耗时、预取
      入队/命中/取消数、单帧最大耗时与超时次数；压缩耗时环形样本
      `CompressP50/P95/P99Nanos` 与累计 `CompressCalls/Nanos/MaxNanos`、
      输入/输出字节数已接入（`TestMetricsCompressionStats`）
- [~] `MetricsSnapshot.ChunkQueue` 已汇总每玩家待发送区块队列，
      `ChunkCacheSize` 提供帧缓存条目数；`pprof_address` 启用时
      `/debug/metrics` 以 JSON 暴露快照（只绑回环）。区块帧压缩 CPU 时间
      已通过 `CompressCalls/Nanos/MaxNanos` 与分位数暴露。
- [x] pprof 入口只绑定本地，并验证不会暴露公网（`cmd/gmcs` 拒绝非回环地址）
- [x] 为性能回退设置可比较的基线表：`docs/PERFORMANCE.md` 第 2 节
      给出环境/命令/当前快照，`scripts/bench-baseline.sh` 固定入口；
      仍是人工对比，没有自动阈值门禁。

**验收**：每个性能 PR 都有前后 benchmark；常见负载下 tick P99 不出现
秒级尖峰。

#### P1：原版世界生成完全对齐

##### P1-1 阶段 5 地物与树木逐方块收敛

**2026-12-19 B3 对齐摘要**：官方 `mcref128ns` 快照森林 4×4 橡木/白桦
原木+树叶 7,521→7,165、全树种 11,709→10,378 / 1,572,864；树干差异 537。
TreeFeature 采样顺序/`isFree + vine`/`min_clipped_height`、provider 逐次采样、
Java HashSet 上下文顺序及复杂树干/树叶/装饰器已按反编译对齐；单树官方隔离
参考 dark oak/giant/acacia 为 0，mega jungle/cherry/bending 在无邻树干扰
区块为 0（边界残差为并行跨区块顺序）。完整森林仍非 0，见
`VANILLA_DIFF.md §2.2–2.3` 与 `NEXT_TODO.md B3`。

当前参考为 `mcref128ns`。森林 4×4 全部方块名 **13,782 / 1,572,864**，
橡木/白桦原木和树叶 **6,179**，全树种原木和树叶 **9,765**。独立藤蔓和
倒木隔离参考的目标方块坐标差异均为 **0 / 1,572,864**。完整参考同坐标
同名树叶的 `distance` 为 **1,783 / 3,451**。
历史 **7,686 / 1,572,864**（2026-12-09 fancy oak 修正后）、旧近似 7,677、
12-08 快照 8,067、`HEAD^` 7,315 与 4,399/5,394 来自旧参考或旧语义，保留为
历史数字，当前不再引用。
禁止把 `trees_*` 标记为完成，直到同一参考稳定为 0。

- [x] 固定参考世界生成脚本与 `vancmp` 命令：`scripts/gen-reference-world.sh`
      （官方服务端 zip → 无界面 forceload → save）与
      `docs/worldgen-features-notes.md` 的森林窗口命令；2026-12-05 复跑
      4×4 窗口（区块 7..10 × 36..39，种子 4321，完整地物、无结构）在
      FancyTrunkPlacer 挂点修正前为 **11,927 / 1,572,864**、修正后为
      **12,026 / 1,572,864**（log/leaves 过滤）。该窗口与历史 4,399
      不是同一组数据包/坐标，不能混用；差异清单可复现，但尚未收敛到 0。
- [~] **FeatureSorter/BeehiveDecorator 对拍修正（2026-12-06）**：
      FeatureSorter 仅在同一个 generation step 内连边；BeehiveDecorator 改为
      原版的日志/树叶最低层、EAST/SOUTH/WEST 候选、Util.shuffle 与
      south 朝向。单地物隔离（仅 `trees_birch_and_oak_leaf_litter`，count=1）
      残差已降到 5 个原木方块，说明装饰器/后续随机流仍是主要差异；
      历史完整森林窗口 **15,593 / 1,572,864**（16 区块；该数字为当时快照）。
- [x] 按“树干位置 / 树冠几何 / 树叶 distance / 跨区块合并”拆分残差
      （2026-12-19：树干 537、树叶 6,762、distance 1,718/3,470，详见 VANILLA_DIFF §2.3）。
      注意：`-feature-filter` 会跳过湖/花等地物，树对比应执行完整群系地物后
      只用 `-only-block` 统计原木（详见 WORLDGEN_AUDIT 10.1）；移除全部树
      装饰器后 (7,36) 原木仍有 32 个差异，说明不是单一装饰器问题。
- [x] fancy oak 大树冠几何：已按 1.21.11 `FancyTrunkPlacer` 实现
      `height+2` 主干、0.618 树枝基准、候选线段、随机流与挂点裁剪；并按
      `FancyFoliagePlacer` 的绝对半格平方规则修正树冠。强制 fancy-oak
      count=1 为 0 / 98,304（旧近似 96）。当时完整森林总残差 7,686
      （旧近似 7,677）；2026-12-19 B3 后为 7,165，剩余差异仍由 selector/
      跨区块合并顺序支配。
- [x] 复杂树（dark oak、giant、mega jungle、cherry、bending、acacia）单树对拍：
      dark oak/giant/acacia 隔离参考 0/393,216；mega jungle/cherry/bending 无邻树
      干扰区块 (9,38) 为 0/98,304，边界残差为并行跨区块顺序。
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
      跨区块 feature 顺序；作为已知限制记录。
- [~] `place_on_ground`、`attached_to_leaves`、`alter_ground`、`beehive`、
      `pale_moss`、`creaking_heart` 装饰器逐项对拍：已按反编译实现并加单测，
      仍缺独立官方逐装饰器参考快照。
- [x] **GeodeFeature 精确对齐（2026-12-14）**：改为 3×3 `featureWorld`
      读写，去掉越界采样点/写入丢失；同一官方 8×8 窗口晶洞相关差异
      1,625 → 64，单地物过滤下 1,625 → 0。回归
      `TestF35FeatGeodeUsesRegionWorld`。详见 `VANILLA_DIFF.md §9.1`。
- [x] **DripstoneCluster / LargeDripstone / PointedDripstone 精确对齐
      （2026-12-14）**：按反编译重写 Column 扫描、圆嵌入/风偏移、高度函数、
      湿度池、尖端合并与 pointed 扩散，接入 `featureWorld`；滴水石洞穴
      16 区块窗口 dripstone 类差异 98 / 1,572,864（均在窗口边界）。
      详见 `VANILLA_DIFF.md §9.2`。
- [x] **圆盘、矿石高度门槛、湖泊、多面生长与海带语义（2026-12-15）**：
  `DiskFeature` 改为 3×3 世界视图并移除错误的非 target break；`OreFeature`
  高度门槛修正 `getFirstAvailable = top+1` 的 off-by-one；`LakeFeature`
  外壳跨区块校验并移除额外支撑拒绝；`MultifaceGrowthFeature` 按反编译重写
  水logging/洗牌/放置/扩散语义；`KelpFeature` 世界视图与 canSurvive 对齐。
  8×8 区块冻结参考总残差 9,305→6,520；隔离 disk_sand/ore_gravel/glow_lichen
  残差归零。测试与 golden 已更新，详见 `VANILLA_DIFF.md §12`。
- [x] **顺序 refined 结果与怪物房/泉水世界视图（2026-12-15）**：
  保留 R0 独立地物结果，新增只依赖固定更早邻区 R0 的 R1（3×3 overlay）
  按顺序语义重放并缓存；`*_WG` 高度图改用冻结快照；MonsterRoomFeature /
  SpringFeature 接入 3×3 featureWorld；新增 `BlockNameInTag`。8×8 参考
  `structures=false` 6,520→2,205、`structures=true` 6,981→2,466；测试与
  vet/build 通过。代价：每区块多一遍地物执行（对比耗时约 1.5×），详见
  `VANILLA_DIFF.md §13`。
- [x] **二层顺序精炼 R2（2026-12-15）**：新增只依赖更早邻区 R1 的
  `refined2` 缓存并用于 3×3 合并，传播连续跨区块写入；`vancmp -feature-exact`
  支持逗号分隔多个 placed_feature。8×8 参考 `structures=false`
  2,205→1,575、`structures=true` 2,466→2,231；剩余主要为 tick 产物、
  异步参考顺序差异与窗口边界湖泊。代价：每区块多一遍地物执行，详见
  `VANILLA_DIFF.md §14`。
- [ ] geode、iceberg、dripstone、sculk patch、root system、monster room、
      end spike 建立单地物参考（iceberg/sculk/root/monster room/end spike 仍待）
- [x] **跨区块地物顺序、discard 六邻域语义、SurfaceRelativeThreshold 与
      UnderwaterMagma（2026-12-14）**：3×3 地物结果按来源区块 (x,z) 升序
      重放；OreFeature discard 改为检查六邻域空气；SurfaceRelativeThreshold
      改为 first-available 高度；UnderwaterMagma 按 ezl 重写（Column.scan
      水柱地板 + 3D betweenClosed 顺序 + 完全面检查）。冻结 8×8 参考窗口
      总差异 12,439→8,608；回归测试已更新。详见 `VANILLA_DIFF.md §11`。
- [x] **矿石 `discard_chance_on_air_exposure` 语义（2026-12-14）**：按反编译
      `eys`/`OreFeature.canPlaceOre` 修正——`0 < discard < 1` 时每个命中目标的
      方块都无条件消耗一次 `nextFloat`，空气判定看方块自身而不是六邻域。局部
      窗口（区块 0..7，64 区块）：coal 2,368→606、gold 1,921→148、
      diamond 911→75、lapis 182→106；`discard=0` 的 iron/copper/redstone 不变
      （374/559/62），仍有独立残差。回归测试
      `TestF35FeatOreTargetPlaceAllowed`。详见 `docs/VANILLA_DIFF_128.md` §8.1。
- [x] **`VegetationPatchFeature` 列扫描与随机消耗（2026-12-14）**：按反编译
      `ezm` 修正——边列只在 `extra_edge_column_chance != 0` 时抽随机数；
      `replaceable` 判定放回 `placeGround` 内部（先 `ground_state.sample`）；
      先查 `isEmptyBlock(cursor)`+`isFaceSturdy` 再采样 depth。局部窗口
      （区块 24..27，16 区块）：moss 1,148→596。详见 §8.2。
- [x] **`SeagrassFeature` `nextDouble` 顺序（2026-12-14）**：先抽概率再判
      `canSurvive`，并用水的 fluid tag 代替方块名；窗口残差无可测变化
      （1,797），主因仍是跨区块/群系合并，见 §8.3。
- [ ] 矿石 `discard=0`（iron/copper/redstone）定位残差；海草/海带位置偏差；
      苔藓 patch 剩余一半；滴水石簇/树木/试炼密室尚未对齐。
- [ ] `OCEAN_FLOOR_WG` 高度门槛导致的矿石/团块残差单独定位
- [x] 审计 204 个 placed_feature：区分“已执行”“近似”“未验证”（2026-12-10）：
      `TestFeatureCoverageAudit` 机器校验 executed 22 / approximate 48 /
      unverified 134；数据共 258 个地物，54 个未被群系引用；严格口径与旧
      “有运行时” `[x]172` 分开记录。
- [x] 为每个地物家族增加 golden/参考测试：`TestFeatureFamilyGolden` 按
      configured_feature type 为每个运行时家族选代表地物，固定地形/种子/
      位置记录写入摘要（`internal/world/vanilla/testdata/feature_family_golden.txt`）；
      官方逐方块参考仍由 vancmp/WORLDGEN_AUDIT 单独跟踪。

**验收**：森林 4×4 树方块参考为 0；单地物参考全部有记录；没有“类型已接入
但从未对拍”的地物。

##### P1-2 结构、jigsaw 与地形适配

当前参考为村庄 16 区块隔离参考 **2 / 1,572,864**（2026-12-21，官方 1.21.11，
seed 4321）。174 个片段布局已与官方 NBT 全量一致。复现命令与剩余坐标见
[结构参考矩阵](STRUCTURE_MATRIX.md)。
官方 bell `(-2172, 73, 1170)`，修正后 gmcs 也是 `(-2172, 73, 1170)`。

- [x] 修正村庄起点模板选择与旋转：结构随机流按结构集网格单元播种，
      起点 origin 使用区块最小角；参考起点为 `plains_fountain_01` NONE，
      bell 精确对齐。回归测试 `TestVillageStartTemplateAndBellPosition`。
- [x] 模板空气不再覆盖已有非空气地形；`structure_void` 仍无条件跳过。
      村庄 16 区块残差从 3,221 降至 1,735 / 1,572,864。
      回归测试 `TestTemplateAirDoesNotReplaceExistingTerrain`。
- [~] jigsaw 连接展开顺序、`selection_priority`、池元素权重与失败重试：
      已按原版洗牌算法、目标 jigsaw selection priority、4 个旋转随机顺序
      与 placement priority 队列修正；目标池元素逐个尝试仍为近似。
- [x] 起点高度与 `project_start_to_heightmap` 对齐：参考起点 origin y=71、
      bell y=73 已精确匹配。
- [x] `start_height` 支持 HeightProvider（2026-12-12）：除 `absolute`/
      `above_bottom` 外解析 `uniform`；trial_chambers 的 -40..-20 不再被丢弃后
      兜底到 y=65（此前 200+ 片段的试炼密室整座生成在地表）。
- [x] **结构起点随机流与 Jigsaw 高度（2026-12-14）**：结构集选择改用
      origin chunk 坐标；Jigsaw 单一 GenerationContext 随机流按
      start_height → 旋转 → 起点池 → 展开 消费；project_start_to_heightmap
      取起点片段中心并计入 ground_level_delta=1，修正 ancient_city /
      trial_chambers 整体偏高 1 格。试炼密室 8×8 窗口试炼类方块差异
      42,999→33,365、全量 100,588→88,566；jigsaw 展开/模板布局仍有残差。
      详见 `VANILLA_DIFF.md §10`。
- [x] 自定义结构生成器改为真实高度图投影（2026-12-12）：雪屋/沙漠神殿/
      丛林神庙/林地府邸/沼泽小屋/废弃传送门投影 `WORLD_SURFACE_WG`，
      海底神殿/海底废墟/沉船/埋藏宝藏投影 `OCEAN_FLOOR_WG`，删除固定
      64/50/48 与失效 clamp；回归测试 `TestCustomStructureGeneratorsProjectTerrain`。
- [x] 结构 start 缓存键加入维度（2026-12-12）：此前不同维度的同名
      `(set, cell)` 会复用彼此的起点，Beardifier 路径没有群系过滤。
      磁盘文件名改为 `<dimension>_<seed>_<set>_<x>_<z>.json`。
- [x] 末地区块高度（2026-12-16）：`noise_settings minecraft:end` 只有 128
      高，而 `dimension_type the_end` 为 256。`GeneratedChunk` 已改为按
      `dimension_type.height` 建块（下界/末地 256），密度、表面规则、雕刻
      与基岩顶仍限制在 `noise_settings.height`。回归测试
      `TestDimensionChunkHeightSeparatesNoiseAndDimensionHeight`；seed 4321
      末地中央岛 8×8 全 256 高 **0 / 4,194,304**，末地城区域已能写出
      y≥128 的紫珀块，剩余差异是末地城拼装近似。
- [x] `random_spread` 的 `spread_type`（2026-12-16）：林地府邸、海底神殿、
      末地城使用 `triangular`（每轴两次 nextInt 取平均），此前按 linear
      只消费一次 nextInt，末地城起点整体偏移。回归测试
      `TestRandomSpreadTriangularOrigin`：seed 4321 cell(-4,4) 官方起点
      (-77,84)，linear 为 (-79,85)。
- [x] `start_height` 投影分支的 `+1` 已按官方 `getFirstFreeHeight` 与
      `ground_level_delta=1` 对齐（2026-12-14）；trail_ruins 回归测试已更新。
- [ ] 结构片段包围盒与跨区块写入顺序对齐
- [~] 实现并验证 `Beardifier` 的 `ground_level_delta`：模板片段写入
      `groundLevelDelta=1`，Beardifier 单元测试通过；逐结构残差对拍仍待。
- [ ] 展开结构片段的完整子盒，不再按整块近似
- [ ] 对比启用/禁用 Beardifier 的残差，确认每个结构家族都变好
- [ ] 建立结构家族参考矩阵：村庄、矿洞、要塞、海底神殿、林地府邸、
      远古城市、试炼密室、堡垒遗迹、下界要塞、末地城、折跃门
- [x] 验证 processor、模板方块实体、战利品表、刷怪笼与告示牌（2026-12-10）：
      `TestStructureContentCoverage*` 覆盖全部 processor_type、1202 个模板方块
      实体、刷怪笼/告示牌往返、34 张战利品表；修复 NBT 文本组件告示牌被清空。
      未支持字段作为已知缺口列出。
- [x] 验证结构起点持久化与重启后不重复/不丢失（2026-12-10）：
      `TestStructureStartRestart*` 与 `TestWorldStructureStartCacheSurvivesRestart`；
      修复 `structuresEnabled` 默认 false 的生产缺口（服务器此前不放置结构），
      store 改为不可变以消除并发读写；`-race` 通过。
- [x] `/locate structure`：已支持 `random_spread` 与 `concentric_rings`
      （要塞）结构，按维度选择 noise setting；无 `structure` 注册表条目的
      近似结构在命令中只做有限范围搜索。

**验收**：村庄 16 区块参考显著下降并最终为 0；每个结构家族至少有一个官方
参考；Beardifier 改动不再出现“启用后残差反而增大”。

##### P1-3 基础地形、雕刻器与远区边界

- [~] 历史 forceload 边界 **1,239 / 1,572,864** 来源与旧快照成因仍未确认；
      2026-12-19 新生成 4×4 窄窗口与 12×12 扩圈参考在 `-halo 0/1/3` 下均为
      **0 / 1,572,864**，当前不再用旧数字作为验收阻塞
- [x] 下界/末地基础地形：legacy 随机流、below_top、模糊群系与
      EndIsland 种子修正后，8×8 清空地物/雕刻器/结构参考均为
      0 / 2,097,152（seed 4321）
- [x] 主世界密度探针 8×8：0 / 6,291,456；矿脉随机工厂已修正
- [x] 主世界基础地形含水层残差：2026-12-07 用 `refbase`（seed 4321，
      区块 -4..3×-4..3）复跑，`-features=false -carvers=false
      -structures=false -ore-veins=false`、aquifers 默认开启，合计
      **0 / 6,291,456**。旧记录 5,195 不适用于该参考；保留
      `-ore-veins=true` 会多出 4,483 个矿脉差异。详见 WORLDGEN_AUDIT 10。
- [ ] 用“非边界+新生成+未 tick”三层对照排除参考伪差
- [x] 2026-12-22 复跑三组雕刻器和纯地形隔离样本，方块名残差均为 0。
      修复及复现命令见 [地形液体后处理](VANILLA_DIFF.md#地形液体后处理)。
- [x] 把参考世界生成步骤、数据包、seed、坐标写入
      `scripts/vancmp-reference.sh`（固定 flag 与区域矩阵）。

**验收**：主世界纯地形、三组雕刻器及远区边界的对应样本保持 0，继续扩展种子和范围。

#### P2：功能与协议完整性

##### P2-1 完整移动物理与载具

- [~] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接
- [x] 完整鞘翅滑翔：滑翔烟花直接发送 Entity Velocity 加速并消耗烟花；
      落水安全中断，滑翔撞地按垂直速度结算保守 kinetic 伤害；
      客户端视线/俯仰/阻力与撞墙（按损失水平速度结算 fly_into_wall）
      已按反编译模型逐 tick 对拍（`TestF46Elytra*`）。
- [x] 骑马/驴/骡/羊驼/骆驼/炽足兽：通用鞍/骑乘/下马、马铠 body 装备槽、
      炽足兽鞍元数据、按种类乘客座位高度、驴/骡/羊驼箱子 GUI、
      马跳跃蓄力与抬身窗口、多乘客座位与前移/清理已接入并测试。
- [x] 完整 `RailState`：多段连接传播、上下层坡道、交叉直轨优先、弯轨
      半径 0.5 四分之一圆弧位置/切线插值、动力/探测/激活铁轨已接入；
      回归 `TestF26RailCurve*`、`TestRail*`。
- [x] 矿车变体：箱子/漏斗库存、动力铁轨加速、TNT 矿车激活铁轨爆炸、
      熔炉矿车燃料标签/3600 tick/推力方向/持久化均已接入并测试。
- [x] 船只完整物理：所有木材注册、冰面滑行、气泡柱上升/下沉与垂直碰撞、
      逐轴碰撞、乘客同步已接入；真实客户端冰面/气泡柱手感仍待外部验证。
- [~] 玩家移动细节：潜行边缘、梯子/藤蔓/脚手架、跳跃提升、飘浮、
      气泡柱上升豁免、游泳/滑翔/潜行/爬行 Pose 元数据、气泡柱服务端
      重力豁免已接入；爬行/潜行动态服务端碰撞盒（0.6/1.5）、姿态眼睛
      高度（1.62/1.27/0.4）与缓降重力已接入；激流弹射已接入；真实客户端
      爬行/游泳动画仍待。
- [x] 碰撞形状逐方块精确化（漏斗/堆肥桶/蜡烛/铁砧/砂轮/花盆/海龟蛋/滴水石锥/末地烛），减少“服务器回拉/穿过装饰方块”
- [~] 客户端预测回滚：传送确认窗口仍由 `teleportPending` 跟踪；骑乘/下马
      会清空移动速度、悬空累计与最近移动时钟；新增最近 16 个已接受位置的
      历史窗口，当前位置嵌入方块且无法 unstick 时回滚到最近可站立位置；
      真实客户端完整回滚窗口仍待。
- [~] 移动校验与反作弊阈值逐项对照原版：已有潜行边缘、悬空上升阈值、
      气泡柱/攀爬/漂浮豁免、1mm 浮点容差；逐状态阈值仍未对拍。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

##### P2-2 生物 AI、生成与状态效果

- [~] 90 种生物基础类型（`mobKindCount=90`；静态 ArmorStand/Mannequin 无 AI），
      已全部注册 Goal/Selector 或 Brain/Activity；完整原版行为对拍仍未完成
- [~] 生成循环对齐：区块选点、群系/光照/高度已有基础；主世界地表/洞穴
      敌对池与被动池已拆分；官方 `MobCategory`、和平难度清理、距离/随机
      despawn 已接入。per-chunk 密度、类别独立计时与结构专属刷怪已有
      `TestF46Spawn*` 验证；2026-12-24 结构专属刷怪改为按区块级片段包围盒
      （`StructureIntersectsChunk`）判定，测试平坦生成器保留回退采样。
- [~] 敌对/被动/水生/下界/末地生成配额与结构生成：主世界主要群系与五个
      下界群系的基础池已拆分；类别映射与模拟距离已接入，per-chunk 密度、
      per-category 计时与结构专属刷怪已由 `TestF46Spawn*` 验证；
      结构识别优先使用区块级片段包围盒，旧生成器回退特征方块扫描。
- [x] 官方 `MobCategory` 与反弃用规则：`vanillaMobCategories`、
      命名/驯服/牵引/载客持久化、128/64 格距离、32 格 no-despawn 区和
      1/800 随机消失；测试 `TestVanillaMobCategoriesMatch12111`、
      `TestMobRemoveWhenFarAwayPolicy`、`TestMobDespawnDistanceAndPersistence`。
- [~] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退
      已接入；地面洞穴三维与完整门前路径覆盖仍待。
- [x] 特殊 AI 矩阵：监守者、旋风人、唤魔者/恼鬼、劫掠兽、猪灵/疣猪兽、
      凋灵、末影龙、远古守卫者、幻翼、铁/雪傀儡均有实现与定向测试；
      2026-12-22 补齐 Warden 声波击退、Breeze 风弹范围击退、Ravager 盾牌
      格挡眩晕/咆哮状态机、Illusioner 弓箭 Goal、Witch 浮点随机与 SnowGolem/
      Llama RangedAttackGoal（移除 legacy fallthrough），见 `f87` 与 docs/AI.md
      矩阵；真实客户端视觉/音效仍属外部验证项。
- [x] 幻翼失眠生成：连续 3 天未睡觉、夜间生成 1–2 只并在睡觉后重置。
- [x] 生物状态效果：药箭命中、跳跃提升、水下呼吸、缓慢对 AI 的影响
      （`TestPotionEffectsApplyToMob`/`TestMobJumpBoostAllowsHigherStep`/
      `TestMobWaterBreathingPreventsDrowning`/`TestMobMovementMultiplier`）。
- [~] 状态效果包与客户端可见同步：Update/Remove Mob Effect 包已发送并有
      布局测试；真实客户端粒子/HUD 仍待。
- [x] 生物装备槽：马铠、狼铠、羊驼/商队羊驼地毯、猪鞍、快乐恶魂挽具
      （`TestMobBodyEquipmentSlot`/`TestWolfArmorBodySlot`/
      `TestLlamaCarpetBodySlot`）。
- [~] 繁殖/成长/求偶/幼年变体目标选择：成年同类求偶、600 tick 求偶、
      6000 tick 冷却、幼年成长/喂食加速与 8 格同类成年跟随已接入
      （`TestBreedTwoCowsSpawnsBaby`、`TestFeedBabyCowSpeedsGrowth`、
      `TestBabyFollowsParent`、`TestBreedPartnerPriorityFilters`）；熊猫双基因
      继承、猪灵/疣猪兽幼年变体，以及 Axolotl 蓝色 1/1200 与父母随机、
      Mooshroom 红/棕 1/1024 翻转与父母随机、Llama 强度
      uniform(1..max)+3%+1 已实现并测试；2026-12-21 补齐 Cow/Pig/Chicken/
      Cat/Wolf/Rabbit/Parrot 变体生成/遗传/元数据/持久化与 Sheep 颜色
      （含染色、剪毛掉落对应羊毛、染料混合配方与繁殖继承）、Cat 的
      swamp_hut/满月 all_black 生成条件，以及逐物种目标来源优先级表
      （`aiTargetPriorityByKind` + `selectAITargetPlayer`）。
- [~] 坐骑/乘客/载具与 AI 的互斥和清理路径：死亡坐骑会在下一 Tick
      解除乘客、清零 `mountedVehicle` 并同步一次 Set Passengers；
      测试 `TestPigDeathDismountsRider`。更多载具组合与断线竞态仍待审计。
- [x] Goal/Selector Phase 2.3：僵尸家族（僵尸/尸壳/溺尸/僵尸村民）迁移到
      `ai_zombie.go`；保留破门、增援、猎物与 Drowned 三叉戟行为。其他
      Phase 2 家族与扩展变体仍走 legacy。
- [x] Goal/Selector Phase 2.4：骷髅家族（骷髅/流浪者/沼骸/凋灵骷髅）
      迁移到 `ai_skeleton_goal.go`；弓骷髅接线侧向走位，凋灵骷髅走近战，
      其他家族仍走 legacy。
- [x] Goal/Selector Phase 2.5：苦力怕迁移到 `ai_creeper_goal.go`；
      保留猫/豹猫躲避，接线膨胀/保持/衰减/爆炸并排队副作用。
- [x] Goal/Selector Phase 2.6：蜘蛛家族（蜘蛛/洞穴蜘蛛）迁移到
      `ai_spider_goal.go`；保留昼夜中立/敌对与贴墙攀爬，Phase 2 家族迁移收尾。
- [x] Goal/Selector Phase 2 收尾：僵尸/骷髅/苦力怕/蜘蛛四家族均迁移；
      清理 legacy 专属分支，保留未迁移生物 legacy；僵尸目标解析缓存消除
      benchmark 回归；trace golden 通过。
- [x] Goal/Selector Phase 3.1：通用被动陆生动物（牛/猪/羊/鸡/蘑菇牛/马/驴/
      骡/骷髅马/僵尸马/骆驼/炽足兽/兔）迁移到 `ai_passive.go`；panic、
      幼年跟随、随机游荡、look 与 enderman 尾部 RNG 顺序保持一致；繁殖仍为
      共享前置逻辑；后续特殊被动/中立家族已在 Phase 3.2/3.3 完成。
- [x] Goal/Selector Phase 3.2：被动特殊状态/海龟/飞行迁移到 `ai_passive.go`
      （狐狸/嗅探兽/犰狳/村民/流浪商人/商队羊驼/海龟/蝙蝠/快乐恶魂）；
      鱼群/河豚保留 Phase 6.1 Brain。
- [x] Goal/Selector Phase 3.3：中立/防御型（狼/猫/豹猫/鹦鹉/熊猫/北极熊/
      山羊/羊驼/蜜蜂/铁傀儡/雪傀儡/末影人/铜傀儡延后）迁移完成；新增
      `ai_neutral.go` 与 11 场景 `ai_neutral_trace`；Phase 3.4 全量测试与
      覆盖守卫通过；繁殖仍共享 pre-AI。
- [x] Goal/Selector Phase 3.4 清理：`tickMobs` 内联 legacy AI 大分支及 pre-hook
      铁傀儡/雪傀儡/狼死分支已删除；`TestAllMobKindsRegisteredOrStatic` 守卫所有
      非静态 mobKind 注册；仅保留共享 pre-AI 与静态实体。
- [x] Goal/Selector Phase 4：`ai_brain.go` Brain/Activity 调度骨架落地；
      Frog/Tadpole 及其余 Brain/Activity 候选已按家族分批迁移完成；
      除静态 `mobArmorStand`/`mobMannequin` 外所有 `mobKind` 均已注册 AI。
- [x] Phase 4 第二批：Axolotl / Squid / GlowSquid / Dolphin 迁移到
      `ai_brain_aquatic.go`（PLAY_DEAD/IDLE 与测试）。
- [x] Phase 4.2.2/4.2.3：Allay/Guardian/ElderGuardian/Shulker/Wither 迁移到
      Brain；Axolotl HUNT 与 GlowSquid ink；EnderDragon 独立 Brain 适配器。
- [x] Phase 4.2.2 已知残余：Dolphin 水面换气/引路、Guardian 尖刺反弹
      （f79/f82）；剩余细节见「1.5 阶段 D」。
- [x] Phase 6.1：Cod/Salmon/TropicalFish/Pufferfish 迁移到 Brain，
      补齐河豚膨胀状态机/接触伤害与鱼类离水窒息。
- [x] Phase 6.2：Silverfish/Endermite、Blaze/Ghast、Phantom、Slime/MagmaCube
      迁移 Brain；补 Slime/Magma 跳跃/体型生命伤害/元数据与 Phantom 俯冲。
- [x] Phase 6.3：Witch 迁移 Brain、Vindicator 迁移 Goal；补 Vindicator
      斧头破盾与 Witch 远程/自饮随机顺序，f65/f66 测试。
- [x] Phase 6.4–6.6：贡献者 Phase 3 Goal 覆盖 Fox/Bat/HappyGhast；
      Creaking 迁移 Brain CORE；ArmorStand 回归检查；Phase 6 收尾。
- [x] Phase 5：1.21.11 新生物（Nautilus/Parched/CamelHusk/Mannequin/CopperGolem）
      Brain/Goal 迁移与 SpearUseGoal；f68–f71 测试与 6 个 trace 场景。
- [x] Phase 4.2.1：Warden/Breeze/Evoker/Vex/Ravager/Pillager/Giant/Illusioner
      迁移 Brain；Piglin/Hoglin/Zoglin/PiglinBrute/ZombifiedPiglin 迁移 Goal；
      除 ArmorStand/Mannequin 静态实体外所有 mobKind 均已注册 AI。
- [x] Phase 4 残余：Guardian 尖刺反弹、Dolphin 水面换气、Vindicator Johnny；
      f79/f80 测试。
- [x] Phase 4 残余继续：Illusioner 失明/隐身法术；Dolphin 喂食引路到埋藏宝藏；
      f81/f82 测试。
- [x] Phase 4.1 收尾：aiBrainSensors、doActivity、完整活动序列测试与通用
      `aiBrainMemory` trace memory（`TestBrainTraceMemorySnapshot`）。
- [x] Phase 2/4/6 收尾：僵尸踩蛋 Goal、zombie_attack_villager trace、
      Slime/Magma 跳跃音效、BenchmarkBrainMobAITick。
- [x] Phase 6 残余：Phantom 日光燃烧/受击 PANIC、Slime/Magma 落地粒子；f84。

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

##### P2-3 方块、物品、容器与红石

- [~] 含水方块状态：waterlogged 状态查询/环境判定/桶取放与基础切换、
      桶填充/取出已接入；含水方块按水源参与流体 tick 的相邻源计数/水位重算/
      下落判定/流向与实体推动，破坏/放置经邻居更新联动（`TestFluid*`/
      `TestWaterlogged*`）。
- [~] 流体高度/水位/流动衰减完整化：含水方块按常量水源参与相邻源计数/
      水位/下落与流向；共享面遮挡改用碰撞形状近似 `canPassThroughWall`；
      `fluidSurfaceHeight` 含水方块为 8/9（上方流体 1.0），找坡不再穿过源；
      实体入水/推动/碰撞盒按流体顶面判定。新增 `TestC2FluidDecayAndSlopeMatrix`
      与 `TestC2LavaOverworldSpreadDecay` 覆盖水/岩浆（主世界/下界）
      delay/dropOff/slope 与实际等级衰减。仍缺：真实客户端水面视觉与
      下雨/细雪等外部更新。
- [x] 活塞移动动画与 MOVING_PISTON 实体、收回推动实体：`piston_animation.go`
      写入 moving_piston 状态、下发移动方块实体（`progress` 2 tick 动画）并在
      动画期间推动实体；测试 `TestPistonAnimationUsesMovingPiston` 与既有活塞套件。
      逐方块形状/真实客户端动画对拍仍未完成（见 C3）。
- [x] 计划刻优先级与同 tick 结算顺序：红石计划刻按 TickPriority（火把
      EXTREMELY_HIGH、二极管三档、其余 NORMAL）再按调度序号稳定结算；流体
      按独立调度序号稳定结算；新增 `TestC2ScheduledTickPriorityOverridesSubOrder`
      与 `TestC2BlockTicksSettleBeforeFluidTicks` 覆盖同 tick 优先级与
      红石先于流体的跨类型顺序。方块/流体每类单 tick 预算 65536 已对齐原版
      `LevelTicks.tick`：超出预算的到期计划刻保留原优先级/顺序到下一 tick
      （`TestC2BlockTickBudgetPreservesOverflow`、`TestC2FluidTickBudgetPreservesOverflow`）。
      计划刻队列按“位置 + 方块/流体类型”作为去重键（对齐原版 ScheduledTick
      type+pos）：同位置不同类型计划刻可共存，换方块后旧类型到期因类型不匹配
      被丢弃；卸载区块仍清理计划刻。回归：
      `TestC2ScheduledTickStaleBlockTypeIgnored`、
      `TestC2ScheduledTicksOfDifferentBlockTypesCoexist`、
      `TestC2FluidTickTypeMismatchIgnored`。
- [x] 比较器读取物品展示框 `rotation`（0–7 → 1–8）、绊线与阳光传感器
- [x] 漏斗与实体容器（箱子矿车/箱子船/漏斗矿车）：漏斗→矿车、矿车→漏斗
      传输与矿车库存持久化已接入。
- [x] 物品组件持久化（自定义名、耐久、附魔、药水、纹饰与原始组件已接入；
      `container`/`bundle_contents` 容器类组件随玩家记录、实体与区块存储
      逐字节往返，详见 2.2.2；`TestShulkerComponentPersistsThroughPlayerRecord`/
      `TestShulkerComponentPersistsThroughItemEntity`/`TestBlockEntityRawComponentsRoundTrip`）
- [x] 特殊配方与配方书：已补装饰罐十字配方、切石机配方书显示/放置、锻造纹饰
      配方书放置；装饰罐 `pot_decorations`（旧称 `pottery_patterns`）组件已随
      合成、放置、破坏与区块存档 v18 保存（`TestDecoratedPotPlacementComponent`）。
- [~] 三叉戟附魔：忠诚（命中后返回并保留附魔/组件）、引雷（雷暴命中生成
      指定位置闪电）、穿刺（对 `sensitive_to_impaling` 目标每级 +2.5）、
      激流（水中/雨中释放沿视线弹射且不消耗三叉戟）已接入；
      新增 `channeled_lightning`、`shot_crossbow`、附魔台 `enchant_item`
      （物品谓词/levels 区间，`TestC2AdvEnchantItemTrigger`）与 `filled_bucket`
      （`TestC2AdvFilledBucketTrigger`）进度触发器；
      物品生命周期统计 `broken/picked_up/dropped` 与 custom_stats
      `leave_game/play_time/drop/enchant_item/mob_kills/player_kills/fish_caught/traded_with_villager/eat_cake_slice/sleep_in_bed/bell_ring/raid_trigger/raid_win`
      已接入并修复物品注册表统计 ID 解析
      （`TestStatsItemLifecycleBrokenPickedUpDropped`）；补齐
      三叉戟 throw/return/hit/hit_ground/riptide_1..3 音效（修复激流音效
      查询不存在条目）；盾牌格挡改为原版水平 yaw 点积（俯仰不参与）；
      横扫之刃已有附魔/无附魔/条件测试；弩已按原版两段式使用并建模
      `minecraft:charged_projectiles` 组件（ID 47，装填/发射/多重射击/
      玩家记录持久化测试 `TestC2Crossbow*`）；2026-12-23 补客户端可见
      音效/粒子网络回归（`TestClientVisibleFarmingAndFluidPackets` 等），
      真实客户端视觉仍待。
- [x] 双格植物覆盖：瓶子草可替换高草/大型蕨的上下两格
- [~] 农业：随机刻按模拟距离过滤、无玩家测试/预热路径保留；
      蜜蜂授粉/作物交互、骨粉/双格瓶子草已接入；新增
      `TestC2CropRandomTickAndBoneMealMatrix`（小麦/胡萝卜/马铃薯/甜菜）、
      `TestC2PitcherBoneMealUpdatesBothHalves`、`TestC2BeePollinatesTorchflowerAndCaps`；
      2026-12-23 增加骨粉 BlockUpdate/WorldEvent 1505/音效网络断言；
      真实客户端随机刻验证仍待。
- [~] 天气/炼药锅/细雪/粉雪锅/积雪：雨水/雪水炼药锅、粉雪炼药锅、
      细雪覆盖与天气同步已有实现和测试；积雪融化（方块光 > 11）、
      生物/玩家粉雪冻结（140 tick、每 40 tick 1 点、免疫标签/皮革护甲，
      Entity Data 索引 7 同步）、融化掉落雪球、`TicksFrozen` 重载持久化、
      逐格融化均已接入并有回归测试（`TestPlayerPowderSnowFreeze*`、
      `TestSnowLayerMeltDropsSnowballs`、`TestPlayerFrozenTicksSaveAndRestore`、
      `TestTrySnowMeltAtMeltsCoveredSnow`）；2026-12-23 增加天气 GameEvent、
      流体扩散 BlockUpdate 等客户端可见网络断言；仍缺真实客户端视觉验证。
- [x] 容器审计：马铠/狼铠/羊驼地毯 body 槽、讲台/织布机/制图台
      主路径和边界测试已接入；2026-12-10 新增 10 个容器边界用例，并修复
      讲台破坏时方块实体被 flush 重建的真实 bug（`TestContainerEdge*`）；
      2026-12-18 补充潜影盒 container 组件持久化、比较器不可堆叠物品填充度
      与活塞推动含水方块边界测试（`TestC2*`/`TestShulkerComponent*`）。
      客户端视觉仍未验证。

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；方块交互不再
出现服务器与客户端碰撞形状不一致导致的回拉。

##### P2-4 协议、命令与客户端解码 oracle

- [x] Play/Configuration/Login 剩余数据包接入 `packetoracle` 与
      `internal/protocol/oracle`：2026-12-21 准备真实 1.21.11 客户端 jar 与
      官方依赖后实际运行，新增 `TestClientboundOracleAuditSamples`；ClientOracle
      从客户端 jar 内嵌 vanilla 数据包加载动态注册表并支持 login 阶段，
      **146** 个编码函数全部通过官方 StreamCodec；新增
      `TestServerCommandTreeOracle` 用官方客户端解码完整命令树；oracle 发现并
      修复 ClearTitles/SetEntityLink/PlaceGhostRecipe/MerchantOffers 布局差异
      及 holderRegistry 变体/村民字段误用 ID+1 语义差异
- [x] 列出所有“已发送但未 oracle 验证”的包，逐个补布局测试：**146** 个
      编码函数全部登记且全部 oracle 验证（oracle 146 / layout 0，见
      `docs/PACKET_ORACLE.md` 验证级别表）
- [x] 列出所有“已接收但未完整解析”的 serverbound 包（2026-12-20 复核）：
      **64** 行覆盖表（full 44 / partial 5 / ignored 15）与 partial/ignored
      原因见 `docs/SERVERBOUND_COVERAGE.md`；补齐包 ID/尾部字节/SwingArm hand
      等解析校验
- [x] 区块批处理按客户端回报速率限流（`Chunk Batch Received` → 50ms 窗口预算）
- [x] 命令 Brigadier 语法（本批已补：引号/反斜杠转义；`@p/@a/@r/@s` 与
      `@e` 的 `distance/limit/sort/type/name` 过滤；`~`/`^` 坐标；`/execute`
      的 `as/at/positioned/rotated/run` 链；`/clear` 物品过滤与数量；
      Declare Commands 实体/方块/物品/维度参数类型与属性；`@e` 已覆盖
      玩家/生物/掉落物/箭矢/经验球/载具/TNT/展示框/末影龙/末地水晶；
      `/data get|merge|modify|remove` 实体与容器子集、`/locate biome`、`/tag`、
      内存 `/scoreboard`、`/team`、`/me`、`/msg|/tell|/w`、`/spawnpoint`、
      `/setworldspawn`、简化版 `/playsound` 已接入；补 float/double/bool/time
      parser 常量与属性编码（weather/damage/particle/spreadplayers/worldborder/
      attribute/schedule/item 等参数范围），完整命令树由官方客户端 oracle
      解码验证；记分板
      health/food/air/armor/xp/level 自动计分与 deathCount/playerKillCount 已接入）
- [x] `/execute`、`/data get|merge|modify|remove`、`/locate biome`、
      `/locate structure`、`/tag`、`/scoreboard`（含 setdisplay 与 players
      operation）、`/team` 基础已实现；实体与容器 `Items`/`LootTable` 写路径
      已接入，自动 criteria 已有 `TestScoreboardAutoCriteria*` 等测试，嵌套
      路径已有 `TestDataNested*`；`/data modify` 的 `prepend`/`insert <下标>`/`from` 已补齐
      （实体 Tags 列表保持顺序，越界/负数明确报错）；2026-12-21
      Inventory/Items prepend/insert 改为原版 ContainerHelper.loadAllItems
      语义（Slot 决定槽位、缺失 Slot=0、重复槽位后者覆盖、超容量忽略），
      更多实体字段与通用嵌套路径写入已补齐（`TestDataBlockItemsPrependInsert`、
      `TestDataInventoryPrependInsert`、`TestDataExtraEntityFields`、
      `TestDataNestedEntityGenericPaths`）；2026-12-23 补齐生物/玩家
      Motion/Rotation/Air/Fire/PortalCooldown/TicksFrozen/XpTotal 字段与
      任意未知顶层字段/嵌套路径（含列表下标删除/持久化），见
      `TestDataMoreEntityFieldsAndNestedLists`；Brigadier 参数范围已补齐并由
      `TestServerCommandTreeOracle` 验证
- [x] 权限节点/OP 等级与命令树过滤保持一致：`commands.go` 的 `opLevel`/`permissionIndex`/命令树过滤已有 `TestNodePermissions`、`TestOpLevels` 覆盖；新增 `TestCommandPermissionContract` 逐条校验命令表、命令树与拒绝消息。
- [x] 命令错误消息与权限拒绝无副作用：`TestCommandErrorMessages` 覆盖 execute/data/scoreboard/team/gamemode/difficulty/worldborder 错误路径，`TestCommandPermissionDenialNoSideEffect` 验证无权限不修改方块。
- [x] 聊天会话公钥包/消息签名链/确认窗口服务端测试已接入
      （`TestChatSessionUpdateBroadcast`、`chat_validation` 测试）；
      2026-12-21 实现 Mojang KeySignature（SHA1withRSA，UUID+expiresAt+
      DER 公钥）验证与可注入服务公钥列表（`TestMojangPlayerKeySignatureVerification`）；
      在线模式且使用默认 Mojang 会话服务器时启动后台拉取 publickeys；
      2026-12-23 新增在线模式服务公钥 + 两条连续签名聊天消息端到端
      `TestOnlineSignedChatChainWithServicePublicKey`（含错误服务签名断开）。
      真实 Mojang 客户端外部对测仍属外部验证项。
- [x] 版本升级清单：`docs/UPGRADE.md`（协议号、注册表、数据生成器、
      资源包格式、参考世界与存档迁移检查）

**验收**：每个新增包都有编码/解码测试；oracle 覆盖率可统计；命令补全与
错误消息不使客户端崩溃。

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
- [x] 原版元系统：记分板（objectives/players/operation/自动 criteria）与
      `/team` 基础队伍已接入；进度/统计随 players.json 持久化；新增 gzip NBT
      的 `level.dat`/`scoreboard.dat` 镜像读写（保留未知 level.dat 字段，JSON
      缺失时回退读取原版文件），有往返/畸形输入测试；2026-12-21 新增玩家
      原版 `stats/<uuid>.json` / `advancements/<uuid>.json` 镜像读写与
      players.json 缺字段回退（`TestVanillaPlayerStatsAndAdvancementsMirror`）；
      2026-12-23 补齐 `playerdata/<uuid>.dat` gzip NBT 双向镜像/回退（保留
      未知字段、Inventory/EnderItems/Effects/Spawn 等）及 full `WorldGenSettings`
      seed/dimensions/generator 结构保留与种子冲突检查，见
      `TestVanillaPlayerDataDatRoundTripAndFallback`、
      `TestVanillaWorldGenSettingsFullInterop`。
- [x] 装饰实体：物品展示框（放置/空手旋转/放入物品/攻击掉落/发光框/朝向与
      旋转元数据/entities.json）、画（多尺寸变体/完整矩形空间/追踪/攻击掉落/持久化）、
      盔甲架（装备/姿态/flags/DisabledSlots/持久化）、display/interaction 实体
      细节与持久化均有回归测试；客户端视觉仍属外部验证项。
- [x] 更多红石元件与方块实体（2026-12-23）：新增命令方块方块实体
      （`command_block`/`repeating_command_block`/`chain_command_block`）
      红石触发、auto 重复执行、连锁执行、`maxCommandChainLength` 预算、
      `/data block` Command/SuccessCount/TrackOutput/powered/auto 与区块存储 v22
      （`TestCommandBlockImpulseRepeatAndChain`、
      `TestCommandBlockBlockEntityStorageRoundTrip`）；模板方块实体支持
      command block 与 brushable_block；任意自定义实体数据字段持久化见
      `TestDataMoreEntityFieldsAndNestedLists`。
- [x] 出生点保护：`spawn_protection_radius`、非 OP 破坏/放置拦截与 OP 豁免
      （冒险模式 mayBuild 的完整物品组件语义仍待）。
- [~] 世界边界、旁观模式、难度锁定等边角行为：`/difficulty` 运行时切换、
      Change Difficulty 广播、难度锁定标志持久化（level.json/level.dat）已接入；
      `/worldborder get|set|add|center|damage|warning`、指定秒数线性收缩、
      边界包广播、每秒边界伤害和持久化已接入；旁观移动/交互/红石忽略已有测试；
      真实客户端收缩动画、旁观视觉与难度锁定界面仍待。

##### P3-2 性能与内存

- [~] 区块生成 region worker 与邻域缓存，减少重复 3×3 生成（2026-12-10 已完成
      邻域复用阶段）：plain 基础地形快照可复用，中心区块经
      `materializeCachedBase` 展开；8 个邻域地物与缺失 5×5 基础地形进同一
      region worker 池。测试/背景观测见 TODO_ARCHIVE.md §1.23；仍缺完整
      “区块生成 region worker”与冷路径基准的同机 A/B。
- [~] 区块编码/压缩/发送零拷贝或缓冲复用：区块编码缓冲池、共享压缩帧缓存、
      入站 zlib 解压器池与单次分配的压缩帧已接入（PERFORMANCE 3.70）；
      区块压缩发送仍是“压缩后复制进帧”，未做到真正零拷贝。
- [~] 实体 tick 与 AI 的分区/批处理（2026-12-10 已完成批处理阶段）：玩家目标
      按维度分桶、模拟距离缓存、trackedAlive 相邻帧比较跳过无变化清理、
      地面/水体列批量读取。隔离 benchmark 中位 556→204µs（−63%）；仍缺
      完整 AI 目标/寻路的分区与并行。
- [x] 保存 IO 异步化与写合并：每个区域保存的 fsync 从 4 次降到 1 次、
      目录同步从 2 次降到 1 次（依赖已持久化的 sidecar 日志，崩溃恢复到
      日志重放）；异步保存队列与 coalesce 窗口已接入
      （`World.QueueFlushAsync`、`TestE1ServerAutosaveUsesAsyncCoalescedFlush`、
      `internal/world/async_save_test.go`），关服/卸载时仍同步排空保证落盘。
- [~] 每玩家/每区块内存基线：`TestChunkStorageFootprint` 对每区块 section
      存储有确定性上限，`TestChunkMemoryDemo` 可手工测量 HeapAlloc；
      每玩家实体/队列内存与长时间增长曲线仍待自动化。
- [x] PGO 配置随代码更新并记录收益（`cmd/gmcs/default.pgo` + `scripts/genpgo.sh` + PERFORMANCE 记录）
- [~] 高并发登录/传送/爆炸压力测试：2026-12-08 完成 20 玩家 30 秒混合
      行为（登录/移动/攻击/死亡重生/聊天/命令），20/20 进入、攻击 408、
      死亡/重生 39、日志无 error/panic、RSS 峰值约 614 MiB；专项传送/
      爆炸风暴、真实网络与长时间稳定性仍待。

##### P3-3 工程质量与文档

- [~] 清理代码中过期的“未实现”注释（以当前实现为准）：已修正三叉戟激流、铜随机氧化、PlayerInput/快捷栏等过期说明；其余以实际限制为准保留。
- [x] 为 docs/README、PERFORMANCE、TODO 建立一致性检查清单
      （`docs/DOCS_CHECKLIST.md`；自动链接检查在 `scripts/test.sh`）
- [x] 把参考世界生成、`vancmp`、oracle 命令写成可复制脚本
      （`scripts/vancmp-reference.sh`、`scripts/oracle-check.sh`）。
- [x] 归档历史进度，保持 TODO 可读（历史审计文件已从仓库移除；
      已完成批次在 TODO_ARCHIVE.md，本文件只保留待完成与已知限制）。
- [x] 新增 AGENTS 要求的测试/文档同步检查
      （`scripts/check_docs_links.py`，已接入 `scripts/test.sh`）。

### 2.2 审计补充待办

> 以下条目来自各审计报告的“仍未完成/部分实现”部分，与 2.1 重复时以更具体
> 的条目为准；完成后把批次记录写入 TODO_ARCHIVE.md，并同步本文
> 「已知限制」与对应审计/参考文档。

#### 2.2.1 世界生成与群系

- [x] 2026-12-22 官方 1.21.11 隔离复跑，纯地形与三组雕刻器各为
      **0 / 6,291,456**，远区 forceload 窗口为 **0 / 1,572,864**。详见
      [地形液体后处理](VANILLA_DIFF.md#地形液体后处理)。
- [~] 远区 forceload 边界：历史 `1,239 / 1,572,864` 在 2026-12-19 新生成的
  4×4 窄窗口与 12×12 扩圈参考上均未复现（`-halo 0/1/3` 均为 **0**）；旧快照
  中具体成因仍未确认，保留为历史记录，不再作为当前阻塞。
- [x] vancmp 已加入 `-halo N` 诊断开关（预生成邻区块，丢弃结果），
      用于验证边界残差是否受邻区块生成影响。
- [~] 森林 4×4 树方块（`mcref128ns`，区块 7..10×36..39，无结构）：
      2026-12-19 B3 对齐后橡木/白桦原木+树叶 **7,165 / 1,572,864**
      （全树种 10,378；树干 537、树叶 6,762、distance 1,718/3,470）。
      历史 7,686（2026-12-09）、8,067、8,216、8,349 等为旧参考/快照；
      强制 fancy-oak count=1 为 0/98,304；单树隔离参考见 VANILLA_DIFF §2.3。
      剩余差异来自官方并行跨区块 feature 执行顺序与树冠冲突，尚未收敛到 0。
- [x] 修复 vancmp/区域地物的 `featureAllow`/`featureIndexOffset` 继承：
      `NewSession` 未复制过滤器，导致 `-feature-filter` 只过滤中心区块、
      邻域仍写回未过滤地物；修复后单地物官方参考可复现。
- [~] 村庄 16 区块（官方 1.21.11 隔离包，seed 4321，区块 -136..-133 ×
      73..76，`-features=false -carvers=false -ore-veins=false -structures=true`）：2026-12-21
      复跑 **2 / 1,572,864**。174 个片段的模板名、位置、BB 尺寸、rotation
      已与官方 NBT 全量一致（`TestVillageJigsawMatchesVanillaAllPieces`）。
      剩余 2 处均涉及 `flower_plain`，其中一处跨区块。
- [x] 地物家族 golden：`TestFeatureFamilyGolden` 覆盖 53 个已接入
      configured_feature 家族，固定地形/种子/位置与写入摘要；这是回归
      golden，不替代官方逐方块参考。当前固定地形下 4 个家族（block_column、
      freeze_top_layer、spring_feature、underwater_magma）未产生写入，仍需
      官方参考补齐。
- [x] 204 个 placed_feature 逐项运行时执行矩阵：2026-12-23 新增
      `TestPlacedFeatureMatrixExecutesAllReferenced`，在匹配地形上逐个执行
      全部 204 个被群系引用的 placed_feature 并断言至少写入一个方块；同时
      补齐 1.21.11 `noise_provider`/`dual_noise_provider`（此前
      `flower_flower_forest`/`flower_meadow` 静默无花）与选择器引用 placed
      feature 时完整 placement 链（`trees_grove` 的 pine/spruce_on_snow）。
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
- [x] **结构群系判定采样高度（2026-12-14）**：按原版 `Structure.isValidBiome`
      在生成点取 `getNoiseBiome`，带 `start_height` 的地下结构改用该 y 采样
      （此前固定 y=64）。`ancient_city` 因此重新进入生成路径：r.3.2 内城市方块
      0 → 11,884（官方 12,099），区域总残差 2,312,425 → 2,261,935。
- [ ] **矿石/大团块残差的下一步（2026-12-14 定位）**：`clay/gravel/iron ->
      tuff`、`coal_ore -> andesite|granite|diorite` 都是“后放地物盖掉前者”
      的下游现象；`tuff/clay/andesite/...` 总量与官方只差 1%~3%。由于
      `discard>0` 的矿石随机消耗次数取决于矿脉碰到的方块，剩余相位差与
      size 64 大团块的形状/跨区块写入顺序耦合。`-region-features=false` 会使
      矿石残差放大 7 倍，说明合并方向正确、**顺序**未对齐。详见
      `docs/VANILLA_DIFF_128.md` §8.6。
- [ ] 远古城市逐方块对齐：整城比官方高 1 格，jigsaw 片段布局只有 ~32% 重合；
      需要逐片段对齐模板选择/旋转/`ancient_city_*_degradation` 与
      `start_jigsaw_name` 锚定的 ground level。见 `docs/VANILLA_DIFF_128.md` §8.5。
- [x] 34 个结构本地逐结构参考矩阵：2026-12-23 新增
      `TestStructureReferenceMatrix` 与 `testdata/structure_reference_matrix.txt`，
      固定 seed=4321/origin=(0,0) 记录每个结构的片段数、模板方块数与片段摘要
      （`fortress` 等专用生成器同时检查可生成）；这是回归矩阵，不替代官方逐方块。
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
- [x] 地物家族 golden 空写入清零：`block_column`/`freeze_top_layer`/
      `spring_feature`/`underwater_magma` 均已产生非零写入。
- [x] 群系数据完整性审计：2026-12-23 新增 `TestBiomeAuditMatrix`，校验
      65 个群系气候/降水/冻结标志、主世界 54 + 下界 5 + 末地 5 + the_void
      的维度覆盖、参数区间合法性与群系 feature/carver 表齐备。
- [~] 群系审计：数据完整性审计已通过；官方逐方块地表/温度降水边界与
      群系专属生成表/权重/类别上限模拟对拍仍待。
- [~] 维度审计（下界）：气候排序/群系、old_blended_noise 与 SHIFT 的
      legacy 随机流、below_top、模糊群系已修正；8×8 基础地形为
      `0 / 2,097,152`，`(8,64,0)` 与官方 basalt_deltas 对齐；但 8×8
      完整地物+结构已从 `426,635` 降至 `399,359 / 2,097,152`（修正
      ReplaceBlobs 曼哈顿球、DeltaFeature rim 水平偏移与 BasaltColumns
      随机列采样）；历史 128×128 数字 `1,213,725 / 2,097,152` 需按最新
      代码复跑；要塞逐段模板、堡垒 processor、废弃传送门变体仍待。
- [~] 紫颂植物：随机刻向上生长/水平分枝、成熟 age=5、植物六向连接状态、
      破坏连通结构与紫颂果/花掉落已接入；客户端视觉仍待。
- [~] 维度审计（末地）：EndIsland 种子、legacy blended noise、黑曜石柱
      已修正；8×8 基础地形与完整地物+结构（官方参考 seed 4321）均为
      `0 / 2,097,152`。历史 128×128 数字 `183,050 / 2,097,152` 未按
      最新代码复跑；龙路径点 AI、末地城逐方块、潜影贝弹射物、水晶光束
      视觉与真实客户端仍待。
- [~] 128×128 区块参考：2026-12-13 已完成 **16,384 个区块**全量生成与
      逐方块比较（缺失 0）。完整默认世界（结构/地物/雕刻器/矿脉）
      `19,712,962 / 1,610,612,736`（1.2239%）；无结构参考
      `15,336,072 / 1,610,612,736`（0.9522%）。目标 ≤500 尚未达到；
      详见 `docs/VANILLA_DIFF_128.md`，差异集中在矿脉、滴水石/晶洞、
      树木跨区块顺序、结构与含水层。
- [ ] 真实客户端区块边界、群系颜色/雾/天气、光照与结构视觉验证。

#### 2.2.2 方块、物品、容器与红石

- [~] 不把 1,166 个方块统称为完成；主世界方块审计表已建立，见
      历史方块审计记录；普通方块、台阶/
      楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、
      TNT/火焰、装饰方块）。
- [x] 活塞移动动画、`MOVING_PISTON` 实体、收回推动实体：目标格改为
      `moving_piston` + 2 tick 计划动画（服务端最终状态不变），通过
      `Block Entity Data` 下发 NBT；收回路径推动实体已接入。
      完整逐 tick 进度与真实客户端视觉仍属待验证项。
- [x] 活板门放置读取目标位置的最近红石信号；供电时直接选择
      `open=true, powered=true` 状态，并保留 half/facing。
      回归测试 `TestPoweredTrapdoorPlacementState`、
      `TestPlacePoweredTrapdoorOpens`。
- [x] 生物移动落到耕地时按实际下落距离触发 `FarmBlock.fallOn`，
      回归测试 `TestMobFallingTramplesFarmland`。
- [x] `nbt={...}` 目标选择器支持嵌套 compound 的子集匹配；
      回归测试 `TestCommandNBTNestedFilter`。
- [x] 绊线/绊线钩电源：线路端点检测、实体进入/离开重算、10 tick 释放与
      绊线钩 15 信号已接入；比较器读取物品展示框 `rotation`（0–7）已精确。
- [x] 音符盒：右键循环 note 0–24 并按当前 instrument 播放
      `block.note_block.*`；放置时按上下方方块 instrument 设置音色；2026-12-10
      改为供电沿复用红石计划刻队列延迟 1 tick 播放（断电到点不播、重复邻居
      更新不重复调度）；测试 `TestNoteBlock*`。客户端音效未验证。
- [~] 流体 `level 1/9` 高度：`FlowingFluid.getHeight` 的“上方同种流体返回 1.0”
      已用于实体水流推动（`fluidSurfaceHeight`，测试
      `TestFluidSurfaceHeightAboveWater`）；含水方块已作为水源参与流向/推动/
      海水判定/相邻源计数/水位重算/岩浆凝固（`fluidInfoForFlow`，测试
      `TestFluidInfoForFlowWaterlogged`/`TestWaterloggedCountsAsSource`/
      `TestWaterloggedSourceRaisesAdjacentLevel`）；实体入水判定
      （掉落物/玩家/生物/环境盒）已按碰撞盒与流体顶面相交
      （`fluidHeightForBox`/`boxInWater`，测试 `TestFeetInWater*` 等），
      方块碰撞仍按方块重叠。
      `block_waterlogged_generated.go` 用全量 bitset 与 dry/wet 配对表识别
      10,488 个含水状态；水中放置任意 waterloggable 方块保留
      waterlogged=true，破坏含水方块恢复水源。
- [x] 计划刻优先级与同 tick 结算顺序：红石已有火把/二极管优先级与稳定
      排序；流体计划刻按 `fluidOrder/fluidSeq` 稳定结算；跨类型顺序与优先级
      已有回归测试（`TestC2ScheduledTickPriorityOverridesSubOrder`/
      `TestC2BlockTicksSettleBeforeFluidTicks`），方块与流体各自的
      65536/tick 预算及溢出保留已由 `TestC2BlockTickBudgetPreservesOverflow`/
      `TestC2FluidTickBudgetPreservesOverflow` 覆盖；计划刻键包含类型名，
      同位置不同类型可共存、换方块后旧类型丢弃（`TestC2ScheduledTickStaleBlockTypeIgnored`、
      `TestC2ScheduledTicksOfDifferentBlockTypesCoexist`、`TestC2FluidTickTypeMismatchIgnored`）。
- [x] 漏斗与实体容器（漏斗矿车/箱子矿车/箱子船）。
- [~] 落方块：沙/红沙/砂砾/混凝土粉末/铁砧/龙蛋在放置到空中或上方方块被破坏时会转成
      `falling_block` 实体并落地/入水结算；已持久化方块/位置/速度/年龄/受伤参数、加入实体跟踪，
      支撑移除时沿同列向上传播；空气方块更新统一触发上方重力方块。铁砧落地伤害与
      概率损坏（anvil→chipped→damaged→破碎不掉落，保留 facing）已接入并覆盖
      `TestFallingAnvilDegradeChanceFormula`、`TestFallingAnvilDegradeStatePreservesFacing`；
      坠落石钟乳（按锥体长度设置 hurtEntities）与画实体交互仍待补齐验证。
- [x] 铜氧化家族：蜜脾打蜡、斧头除蜡/刮氧化、音效与随机氧化：
      随机刻登记已加载/玩家放置的铜方块，按 ChangeOverTimeBlock 的
      3/4096 选中、0.05688889 基础概率与 4 格邻域比例推进；保留台阶/半砖
      朝向、含水等属性，氧化到 oxidized 后注销。回归测试见
      `TestCopperOxidationNames`、`TestCopperApplyOxidationPreservesProperties`。
- [x] 花盆放入/取出与掉落、蜡烛叠加/点燃/掉落已实现；末地烛、滴水石锥、
      大滴水叶全状态碰撞形状按 1.21.11 反编译补齐（`TestShapeAllStatesEndRodDripstoneBigDripleaf`），
      修复石笋/石钟乳与末地烛非默认状态无碰撞或截面错误；蘑菇、可可豆、
      甘蔗、竹子沿用原版 noCollission（仅形状判定不参与碰撞）。
- [~] 甘蔗：支撑/邻水放置校验、随机刻 age 增长、三格高度限制、骨粉
      追加顶格、同层水源被移除后的整列掉落（`TestSugarCaneLosesWater`）
      已接入；掉落表/客户端视觉仍待。
- [~] 脚手架：下方完整支撑/下方脚手架/水平相邻脚手架放置校验、放置时
  `distance`/`bottom`/`waterlogged` 计算、放置后邻居距离传播，以及支撑
  被移除后的整链掉落已完成；`minecraft:climbable` 标签下的持续上升与
  支撑移除均有回归测试。洞穴藤蔓（上方同族/完整底面支撑）与大滴水叶/茎
  （下方 big_dripleaf/big_dripleaf_stem/big_dripleaf_placeable，茎另需上方
  茎/叶片）的支撑移除链已按反编译补齐（`TestCaveVinesDropWhenCeilingRemoved`、
  `TestCaveVinesKeepWhenSturdySlabAbove`、`TestBigDripleafChainDropsWhenGroundRemoved`、
  `TestBigDripleafStemsDropWhenLeafRemoved`）。滴水石锥支撑判定与坠落石钟乳也已接入：
  石笋支撑失效 1 tick 后破坏掉落，石钟乳支撑失效 2 tick 后转 falling_block（tip 带
  hurtEntities），落地 canSurvive 失败则掉落物品（`TestPointedDripstoneStalagmiteDropsWhenSupportRemoved`、
  `TestPointedDripstoneStalactiteFallsWhenSupportRemoved`、`TestFallingStalactiteDamageUsesHurtFields`）。
  滴水石锥厚度重算（tip/frustum/middle/base/tip_merge）、随机刻生长/合并、放置
  朝向与水中 waterlogged、高速弹射物破坏也已按反编译接入；回归：
  `TestPointedDripstoneThicknessCalculation`、`TestPointedDripstoneThicknessUpdatesOnNeighborChange`、
  `TestPointedDripstoneGrowthMergesAndGrows`、`TestPointedDripstonePlacementStateAndWaterlogged`、
  `TestPointedDripstoneBrokenByFastProjectile`；真实客户端视觉仍待。
- [x] 大滴水叶多阶段倾斜与骨粉：none → unstable(10t) → partial(10t) → full(100t) → none，
  红石信号立即复位，骨粉把叶转为茎并在上方长出新叶，放置保留 facing/waterlogged；
  回归：`TestBigDripleafTiltsAfterStandingTicks`、`TestBigDripleafRedstoneSignalResetsTilt`、
  `TestBigDripleafBoneMealExtendsUpward`；真实客户端倾斜动画/视觉仍待。
- [x] 容器方块实体重启矩阵：新增 `TestContainerBlockEntitiesPersistAcrossReopen`
  覆盖保存→关闭世界→重开后箱子、熔炉、酿造台、营火、堆肥桶 level7 计时、
  漏斗内容/冷却与重开后继续搬运。
- [~] 炼药锅滴水：已改为原版两阶段（found cauldron 后广播 1504 并调度
  50 + (tipY - cauldronY) tick 的炼药锅方块计划刻，到期重新验证锥尖/水源后
  增加水位；满锅仍调度但不改状态）。回归：`TestFillCauldronFromDripstoneRaisesLevel`、
  `TestCauldronDripRevalidatesAtScheduledTick`；真实客户端粒子/音效仍未验证。
- [x] 装饰罐 `pot_decorations`（旧称 `pottery_patterns`）组件：合成、放置、
      破坏掉落与区块存档 v18 已接入。
- [~] 方块实体/物品组件持久化：自定义名、耐久、铁砧惩罚、附魔、纹饰、药水与
      已解析的原始组件随 players.json/entities.json/区块负载保存；`container`
      组件（潜影盒/收纳袋嵌套物品）已支持网络跳过、原始负载保存与往返转发；
      潜影盒方块内容→物品组件/收纳袋 UI 的完整转移仍待（`charged_projectiles`
      弩装填组件已接入，见 `TestC2Crossbow*`）。
- [ ] 真实客户端放置、破坏、光照和红石行为验证。

#### 2.2.3 生物（友好/敌对/中立）

- [x] 友好：村民/流浪商人交易 GUI、消耗与补货（固定报价；职业/等级经济表
      与真实客户端视觉待验证）；驯服后的坐下切换/跟随主人/
      肩上海盗鹦鹉；驴/骡/骆驼箱子与多层乘客、挽具；美西螈/青蛙/蝌蚪完整
      AI 与成长；海龟产卵、嗅探兽挖掘、犰狳翻滚；盔甲架装备/姿势、画实体；
      发光鱿鱼发光/变种、快乐恶魂挽具/骑乘；繁殖/成长/求偶完整目标。
- [~] 敌对：攻击者记忆/仇恨优先级、僵尸攻击村民与傀儡、唤魔者召唤冷却、
      凋灵半血召唤凋灵骷髅、劫掠兽咆哮伤害/击退已接入；凋灵破坏方块
      （`TestWitherBreaksNearbyBlocks`）、潜影贝可见弹射物与漂浮
      （`TestShulkerBulletLevitation`）已接入；监守者/旋风人/猪灵仍为简化，
      末影龙路径点/阶段细节持续按前文回归测试对拍。
- [x] 中立：铁傀儡/雪傀儡主动索敌敌对生物、驯服狼跟随并保护主人、
      蜜蜂找花授粉/归巢、北极熊幼崽受击时成年个体护幼、山羊远距离加速冲撞、
      羊驼商队/箱子（`TestLlamaChestContainerColumnsAndPersistence`）、
      熊猫翻滚/隐藏基因（`TestPandaRollMovesEntity`/
      `TestPandaHiddenGeneMetadataAndPersistence`）、
      末影人受击/弹射物/水伤害传送（`TestEndermanTeleport*`）均已接入并测试。
- [~] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`）；仍需所有生物间目标选择器的逐项对拍。
- [x] 生物专用装备槽（马铠/狼铠/羊驼地毯/快乐恶魂挽具）已接入 Set Equipment
      与 body 元数据；玩家实体同步范围 64/80 格的完整动态元数据仍待逐项验证。
- [~] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；水下呼吸（生物无氧气模型）与状态效果粒子逐项验证仍待。
- [~] 自然生成：按怪物/被动/水生/飞行的类别上限与模拟距离跳过远处 AI 已接入；
      per-chunk 密度、类别独立刷怪配额与真实客户端验证仍待。
- [~] 寻路：八邻接对角移动、切角阻挡、三维水体 A*、村民木门开关与
      路径失败直线回退已接入；地面 3D 洞穴/飞行避障与完整跳跃代价仍待。

#### 2.2.4 非生物实体

- [~] 雪球/鸡蛋投掷已接入（消耗、视线轨迹、雪球对烈焰人 3 点伤害、
      鸡蛋 1/8 概率孵化幼年鸡；测试 `TestThrowSnowballConsumesAndSpawnsProjectile`、
      `TestSnowballOnlyDamagesBlaze`、`TestHatchEggSpawnsBabyChickens`）；
      光灵箭使用 `spectral_arrow` 实体/物品，命中生物/玩家施加 200 tick
      发光（`TestSpectralArrowAppliesGlowing`），发射器也生成光灵箭
      （`TestDispenserSpectralArrow`）；末影之眼仍是方位提示而非投掷实体。
- [~] 潜影贝弹射物（`shulker_bullet.go`）、旋风风弹（箭矢 `WindCharge`
      路径）已接入；末影龙火球基础路径已接入（`dragon_fireball` 投射物、
      环绕期向末地玩家发射、命中走现有爆炸结算），但未实现原版龙息区域云、
      精确爆炸半径/伤害与完整客户端视觉。
- [x] 下落方块（`falling_block`，沙/砂砾/混凝土粉末/铁砧/龙蛋）基础路径。
- [x] 画（`painting`）与物品展示框：画放置/攻击/持久化已有测试；普通
      与发光展示框使用独立实体类型，支持旋转、内容物、攻击掉落和
      entities.json 持久化（`TestGlowItemFramePlacementAndDrop`、
      `TestItemFramePersistence`）；展示框已补支撑/占位复核与爆炸批量摧毁后的
      画/展示框刷新（`TestItemFrameDropsWhenSupportRemoved`、
      `TestItemFrameDropsWhenSpaceOccupied`、`TestItemFramePlacementRejectsNonSolidSupport`、
      `TestExplosionRemovesPaintingsAndFramesWithSupport`）。
- [~] 钓鱼浮标（`fishing_bobber`）与钓鱼战利品：抛竿/收杆、浮标落水、
      100–599 tick 等待、20–80 tick 靠近与 20–40 tick 咬钩窗口、
      鱼/垃圾/宝藏三类战利品（原版 85/10/5 quality 权重）、经验球、
      鱼竿耐久、鱼饵/海之眷顾等级与钩住掉落物/生物/玩家已接入
      （`fishing.go`，测试 `TestFishing*`）；open_water 已按 1.21.11
      要求检查 5×5×4 水源与空碰撞形状（流动水和 waterlogged 固体不算）；
      雨量等待修正（`TestFishingWaitDecreasesFasterInRain`）、鱼群靠近粒子
      （`TestF45FxFishingSplashParticles` 与靠近阶段粒子路径）、宝藏随机附魔
      （`TestFishingTreasureEnchanted`、`TestF36FoodFishingBookEnchantLevels`）
      与收杆耐久分档（`TestFishingJunkDamage`/`TestFishingRodBreaksAfterReel`）
      均已接入；浮标漂浮阶段已补水流漂移/气泡柱，船水面已接水流推动，
      爆炸会摧毁船/矿车并 Set Passengers 清空，烟花按 hasEffects 组件过滤伤害并
      携带完整组件与随机寿命（2026-12-24）；真实客户端逐帧粒子轨迹仍待。
- [~] 尖牙实体 `evoker_fangs` 已接入（5 颗等距尖牙、20 tick 预警、
      6 点伤害、玩家/生物与召唤者跳过、测试 `TestEvokerFangs`/
      `TestEvokerFangsDamageMobs`）；不祥物品生成器
      `ominous_item_spawner` 已接入（倒计时后掉落物品，由试炼刷怪笼/宝库的
      不祥路径生成，测试 `TestOminousItemSpawner*`）。
- [~] 试炼密室垂直切片：`trial_spawner`（右键激活、1–3 只生物、清空冷却、
      不祥模式奖励、破坏清理，测试 `TestTrialSpawner*`）、`vault`（试炼钥匙
      消耗、延迟弹出一份战利品、普通/不祥区分、一次性、破坏清理，测试
      `TestVault*`）与最小袭击系统（钟+不祥之兆触发、3 波 pillager/
      vindicator/ravager、清波胜利、离场/死亡失败，测试 `TestRaid*`）已接入。
      已知近似：运行时状态只在内存（不持久化），方块状态属性不随运行态同步，
      宝库简化为一次性而非按玩家记录，袭击无 Boss 血条与袭击者专属行为。
- [~] 显示/交互实体：`text_display`/`item_display`/`block_display` 已接入
      官方 1.21.11 元数据索引、完整变换/插值字段、`/summon`、`@e`、
      `/data get|merge|remove`、`/kill`、实体跟踪与 entities.json 持久化；
      测试 `TestDisplayMetadataLayout`、`TestDisplaySummonDataAndPersistence`、
      `TestDisplayEntitySummonDataGetAndKill`、
      `TestDisplayEntityTrackingLifecycle`、`TestIdleReleaseClearsAndReloadsDisplays`。
      `marker` 也已接入生成/跟踪/持久化；`interaction` 已接入生成、
      宽度/高度/response、攻击/交互记录、`/data`、跟踪与持久化；
      `mannequin` 已接入官方 hidden_layers/main_hand/pose/immovable/
      description 元数据与 entities.json 持久化，并支持对应的 `/data` 字段；
      攻击动作按非 LivingEntity 处理，不进入生命/掉落路径；profile 皮肤
      name/UUID/properties 列表或 map、`/data` 和 entities.json 持久化已接入
      （属性最多 16 项并按官方字符串长度上限校验），真实客户端视觉仍待验证。
- [~] 区域效果云已以独立 `minecraft:area_effect_cloud` 下发 Add Entity、
      半径/等待/粒子元数据，支持等待结束同步、持久化与玻璃瓶采集；粒子选项
      目前仍固定为 dragon_breath，完整自定义粒子选项与真实客户端视觉仍待。
      船/矿车攻击移除已接入（`tryAttackVehicle` 会卸下乘客、掉落载具与库存）；
      完整载具物理仍待。

#### 2.2.5 协议、命令、网络与代码标记

> Clientbound / Serverbound 协议覆盖清单与复核计数只维护在 §2.1 P2-4、
> [PACKET_ORACLE.md](PACKET_ORACLE.md) 与 [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md)，
> 本节不重复列出；下面只保留协议之外的命令、网络与代码标记待办。

- [x] `/execute if|unless block|blocks|entity|items|score|data|dimension|loaded|biome`
      条件已接入；`data` 支持
      `entity <目标> <路径>` 与 `block <x> <y> <z> <路径>`，完整 Brigadier
      参数类型仍待。
- [~] `/tellraw <目标> <JSON>`：支持常用 text/translate/color/格式布尔/
      extra/with 文本组件（`tellraw.go`，`TestTellrawCommand`）；`font`、
      `click_event` 常见 action + custom 与 `hover_event`
      show_text/show_item/show_entity 已支持；更深层的 NBT 类型仍待。
- [~] `/data merge|modify|remove`：实体 Tags/Health/FoodLevel/Saturation/
      Pos/Rotation 与方块容器 `Items`/`LootTable` 基础路径已接入
      （`TestDataMutationTagsAndHealth`、`TestDataBlockMutation`）；
      `prepend`/`insert`/`from` 已接入 `TestDataModifyTagsPrependInsertAndFrom`；
      Inventory/Items 列表语义按原版 loadAllItems 实现，更多实体 NBT 字段与
      通用嵌套路径已接入（`TestDataBlockItemsPrependInsert`、
      `TestDataInventoryPrependInsert`、`TestDataExtraEntityFields`、
      `TestDataNestedEntityGenericPaths`）；未识别字段仍明确报错；`/data get` 已支持嵌套 Compound 和数组下标
      （如 `profile.properties[0].value`）；`/summon` 已支持常用复合 NBT
      （含引号/逗号与显示实体/Mannequin 字段），更完整的任意路径仍待。
- [x] 命令参数按 Brigadier 声明并由官方客户端 oracle 验证：引号、目标选择器、
      数字/浮点/双精度/时间/布尔/坐标/物品等 parser 属性已补齐；
      玩家/`@e` 选择器已支持 `tag`（含 `!`）、`team`（含 `!`）与
      `scores={objective=范围}`、`x/y/z` 与 `dx/dy/dz` 空间过滤
      （`TestTargetSelectorTeamFilter` / `TestTagCommandAndSelector`）；
      `name` 按实体自定义名或玩家名匹配并支持 `!`，不再把实体类型名当作
      未命名实体名称（`TestTargetSelectorNameMatchesCustomName`）；
       `nbt={字段:值}` 已支持顶层实体数据过滤
      （`TestTargetSelectorNameMatchesCustomName`）；`nbt={...}` 的嵌套
      compound 子集匹配已接入并由 `TestCommandNBTNestedFilter` 覆盖。
      记分板 health/food/air/armor/xp/level 与 deathCount/playerKillCount 自动计分已接入，
      totalKillCount 覆盖玩家近战/横扫/箭矢与 PvP 击杀。
- [x] 权限节点/OP 等级与命令树过滤保持一致（见 4.2 节与 `TestNodePermissions`/`TestOpLevels`）。
- [~] 服务端消息签名链/确认窗口已有测试；2026-12-21 实现 Mojang 会话公钥
      KeySignature 验证（配置服务公钥后生效）与单元测试；自动拉取公钥、
      在线客户端对测与命令参数签名仍未校验。
- [x] 版本升级清单：`docs/UPGRADE.md`（协议号、注册表、数据生成器、
      资源包格式、参考世界与存档迁移检查）。
- [~] 代码标记快照（2026-12-13，HEAD `12b06e8`）：
      `git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 为
      **71/1167** 个 Go 文件，其中非测试 **58** 个、测试 **13** 个。
      测试文件里的标记大多来自覆盖审计说明，不等于功能缺口；非测试文件也需
      区分“真缺口/保守错误分支/过期注释”。该数字是快照，不是完成率。

##### 文件级未完成标记（当前 HEAD 快照）

> 本节不再维护 2026-12-05/12-10 的旧基线。下表是 2026-12-13 HEAD
> `12b06e8` 的实际标记统计，按标记行数排序，只列出前 15 个非测试文件；
> 其余 43 个非测试文件尚未逐项人工判定，不能据此宣称“只有这些缺口”。
>
> 生成命令：
>
> ```bash
> git grep -c -E 'TODO|未实现|暂不支持' HEAD -- '*.go' \
>   | sed 's/^HEAD://' \
>   | awk -F: '$1 !~ /_test\.go$/ {print $1" "$2}' \
>   | sort -k2,2nr -k1,1
> ```

| 文件 | 标记行 | 当前判断 |
| --- | ---: | --- |
| `internal/server/commands_data_mutate.go` | 12 | 实体 Tags 与 Inventory/Items 已支持 `prepend/insert/from` 且列表语义按原版 loadAllItems；通用嵌套路径已支持；任意未识别 NBT 字段、部分方块实体/物品/Mannequin/ArmorStand 字段仍明确拒绝 |
| `internal/server/entity.go` | 4 | GameEvent.EAT 已接入（玩家进食/饮用与熊猫吃竹子）；部分动画/客户端行为仍为近似 |
| `internal/server/containers_part2.go` | 3 | `slotPicker/slotPlacer/slotLimiter` 的 nil 回退说明，属接口注释，不是独立功能缺口 |
| `internal/world/vanilla/density.go` | 3 | 未实现密度节点会 panic；属真实缺口，错误路径保守 |
| `internal/protocol/serverbound_f39c2s.go` | 2 | NBT Query Response 未实现，查询包解析后忽略 |
| `internal/server/commands_entities.go` | 2 | 非玩家实体跨维度传送与 `/execute as` 非玩家 actor（`@s` 与 `@s[...]` 选项解析）已支持；其余复杂 NBT 路径仍按明确拒绝项处理 |
| `internal/server/loot.go` | 2 | 未知战利品条件/函数保守跳过，避免伪造成功 |
| `internal/server/mining.go` | 2 | 潮涌能量通过潮涌能量/水下呼吸/夜视/急迫效果与挖掘速度已实测（`TestF21ConduitPowerGameplayEffects`）；剩余标记为注释偏差 |
| `internal/server/sculk.go` | 2 | 部分 sculk 振动/扩散仍为近似 |
| `internal/server/session_part3.go` | 2 | 聊天命令参数签名未校验；铁砧/工作台专用窗口槽位布局不支持 |
| `internal/server/tellraw.go` | 2 | 深层文本组件字段与部分 hover action 不支持 |
| `internal/world/vanilla/features.go` | 2 | 未知/不支持地物类型标记 unsupported，保持 feature index |
| `internal/world/vanilla/noise.go` | 2 | 正八度 Perlin 噪声显式 panic，属真实缺口 |
| `tools/genregistries/recipes.go` | 2 | 生成器仍有近似/待补字段 |
| `tools/genregistries/shapes.go` | 2 | 少数装饰方块碰撞盒生成近似 |

#### 2.2.6 性能、稳定性与验证

以下条目与 P0-2/P0-3/P0-4/P3-2 重复，状态以上文为准，避免维护两份勾选状态：
真实客户端流送矩阵 → P0-2；2 小时 soak、100 次重连、强杀/磁盘故障、
登录/配置上限、空闲释放阶段 → P0-3；基准入口/指标 → P0-4；
区块生成 worker、实体 tick 分区、内存基线、高并发压力 → P3-2。

#### 2.2.7 工程质量与文档

- [~] 清理代码中过期的“未实现”注释：已修正活塞动画、漏斗矿车、载具攻击、
  随机刻、投掷物等；审计表中剩余条目多为真实限制，仍需逐项甄别。
- [x] 建立文档一致性检查清单：`docs/DOCS_CHECKLIST.md`，并说明自动检查
  （`scripts/check_docs_links.py` 已接入 `scripts/test.sh`）。
- [x] 参考世界生成、`vancmp`、oracle 命令已有可复制脚本：
  `scripts/vancmp-reference.sh`、`scripts/oracle-check.sh`、`scripts/gen-reference-world.sh`。
- [x] 本轮重要改动已同步 REVIEW/PERFORMANCE/TODO/WORLDGEN_AUDIT
      （REVIEW/WORLDGEN_AUDIT 现已删除，结论见 VANILLA_DIFF.md）。
- [x] AGENTS 要求的测试/文档同步检查已接入 `scripts/test.sh`。

### 2.3 下一批 10 个可执行任务

按顺序推进；完成一项就提交一次并更新本表。

1. [x] 等 `5288f2f` Linux `-race` 全量转绿；`030efee` 已全量通过一次
   （2026-12-05）。剩余：同一提交连续两次通过。
2. [x] 定位村庄 bell 位置偏移：已确认是起点模板位置偏移而非完全缺失；
   回归测试 `TestVillageStartTemplateAndBellPosition`，官方与 gmcs 均为
   `(-2172,73,1170)`。
3. [x] 单棵 fancy oak 树干/树冠逐方块对拍；强制 count=1 已为 0/98,304。
   完整森林仍需处理 selector 与跨区块 feature 合并顺序。
4. [x] 实现 `Beardifier.ground_level_delta`，用村庄参考验证残差方向；
   `bounds` 先并集后外扩 24 格，核函数按官方 `float[]` 舍入；
   2026-12-21 复跑村庄隔离参考，开启 Beardifier 为 **2 / 1,572,864**，关闭为
   **8,597 / 1,572,864**。174 片段布局全量一致。
5. [~] 整理 forceload 边界 1,239 差异：2026-12-19 新参考为 0；保留旧快照
   成因记录，不作为当前阻塞。
6. [x] 骑马最小闭环：鞍、乘客、移动、下马、持久化。
   `TestHorseRiding` 与 `entities.json` 装备/乘客路径已覆盖。
7. [x] 鞘翅完整滑翔第一阶段：视线方向与俯仰加速（2026-12-10，服务端近似）。
   `physics_elytra_test.go` 覆盖视线/俯仰/速度上限；客户端仍是位置权威，
   完整原版轨迹与真实客户端验证仍待。
8. [x] 完整 `RailState` 第一阶段：多段直轨/坡道连接传播；
   回归测试 `TestRailStateMultiSegmentPropagation`。
9. [ ] 真实客户端流送矩阵脚本化，至少覆盖 view_distance 10 直走。
10. [ ] 2 小时 soak 测试并记录 RSS/goroutine/fd 曲线。

### 2.4 世界生成与历史待办技术记录

> 本节保留逐方块残差的技术细节与实验结论。下文出现的 `WORLDGEN_AUDIT`
> 章节号来自已删除的审计文件，只作背景；当前参考复跑与残差基线以
> [VANILLA_DIFF.md](VANILLA_DIFF.md)、[VANILLA_DIFF_128.md](VANILLA_DIFF_128.md)、
> [worldgen-features-notes.md](worldgen-features-notes.md) 与
> [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) 为准。

- [ ] **原版区块生成器移植（分阶段，进行中）**：目标是把 `internal/world` 的
  自研生成器换成按原版算法（Noise Router + 密度函数 + 含水层 + 表面规则 +
  雕刻器 + 地物/结构）生成的区块。旧版自研生成器已移除；当前已完成地形、
  雕刻器、服务器接线与矿石地物，树木/植被/湖泊/结构等其他地物仍待完成：
  - [x] **阶段 1：数据管线与密度函数图校验**（本批）：新增
    `tools/genworldgen` 从官方 jar 提取 overworld 的噪声设置、全部密度函数、
    全部噪声参数与多噪声群系参数表，压缩为
    `internal/world/vanilla/data/worldgen.json.gz`（约 7 KB，仓库不存放原始数据包
    文件）；新增 `internal/world/vanilla` 包，把密度函数解析为带类型的节点图
    （`Node`/`Spline`），对未知节点类型、缺少必需字段、引用缺失的密度函数
    或噪声参数、引用内置坐标函数（`minecraft:x/y/z`、纯数字文件如
    `minecraft:zero`）等情形一律 fail-fast 校验；
    测试：`TestLoadData`、`TestOverworldRouterResolves`、
    `TestNoiseParametersShape`、`TestUnsupportedNodeTypeIsRejected`、
    `TestMissingNoiseReferenceIsRejected`。
    本阶段只完成数据管线，地形接线在后续阶段完成。
  - [x] **阶段 2a：随机源已与原版逐值对拍**（本批）：实现
    `Xoroshiro`（`internal/world/vanilla/random.go`），种子扩展按 1.21.11 服务端
    字节码核对（`RandomSupport.upgradeSeedTo128bit`：`low = seed ^ 0x6A09E667F3BCC909`、
    `high = low + 0x9E3779B97F4A7C15`，再各做一次 mixStafford13），`NextLong`
    为 xoroshiro128++；用 `tools/vgoracle`（反射调用官方 jar 的
    `XoroshiroRandomSource`）导出的 4 个种子 × 8 个 `nextLong` 逐位一致
    （`testdata/noise_oracle.json`、`TestXoroshiroMatchesVanilla`）。
    踩坑记录：1.21.11 的 `RandomSource.create(long)` 返回 **LegacyRandomSource**
    （LCG），世界生成使用的是 `XoroshiroRandomSource`，对拍必须直接构造后者。
  - [x] **阶段 2b：ImprovedNoise（Perlin）已完成并逐值对拍**：`noise.go` 实现
    `ImprovedNoise`（xo/yo/zo + 置换表 + 8 角梯度点积 + 三轴五次插值），
    与原版一致的细节均已确认：`fkh` 的 16 项梯度表（末 4 项非顺序重复）、
    点积无归一化、`fade = d*d*d*(d*(d*6-15)+10)`、三轴插值顺序为 x→y→z。
    同时修正了 `NextInt`：原版用 **nextLong 的低 32 位** 做 32×32→64 乘法并取
    高 32 位（Lemire 有界随机 + 无符号余数阈值重试），这与高位实现不同，
    也是置换表不对的根因；`nextInt(0)` 与原版一样 panic。
    测试：`TestImprovedNoiseStateMatchesVanilla`（xo/yo/zo 与 256 项置换表逐项
    相等）、`TestImprovedNoiseMatchesVanilla`（4 种子 × 5 点逐值相等）。
  - [x] **阶段 2c：NormalNoise 已完成并逐值对拍**：`noise.go` 增加
    `PerlinNoise`（八度叠加）与 `NormalNoise`（双 Perlin + 归一化），按 1.21.11
    字节码逐条复刻：
    - `PerlinNoise.create`：先无条件构造一个 `ImprovedNoise`（作为最低频八度
      复用），仅当最低频八度下标落在振幅表内且振幅非零时才使用它，否则这份
      随机数被丢弃；随后从 `最低频八度-1` 递减到 0，振幅非零则新建
      `ImprovedNoise`，振幅为零（或越界）则 `consumeCount(262)` 跳过
      （`ImprovedNoise` 恰好消耗 3 个 double + 256 个 int，按 32 位 int 计为 262）；
    - `lowestFreqInputFactor = 2^firstOctave`、
      `lowestFreqValueFactor = 2^(n-1)/(2^n-1)`、
      `valueFactor(v) = Σ amp_i · v · (lowestFreqValueFactor / 2^i)`；
    - `getValue` 用 `wrap(x) = x - floor(x/33554432 + 0.5)·33554432` 折回坐标；
    - `NormalNoise`：两份同参数 `PerlinNoise`，第二份按 `INPUT_FACTOR =
      1.0181268882175227` 缩放坐标；`valueFactor = (1/6)/(0.1·(1+1/(span+1)))`，
      `maxValue = (first.maxValue + second.maxValue)·valueFactor`。
    踩坑记录：原 oracle 用“参数个数 + 类型”挑 `NormalNoise.create`，会随机命中
    混淆名 `a`（非 legacy）或 `b`（`createLegacy`，走 `forkPositional` 派生每个
    八度的随机源），此前导出的数据实际来自 legacy 路径，导致对拍必然失败。
    现已改为**显式按名字取 `a`**，并新增 `normalNoiseDetail`（`valueFactor`、
    `maxValue`、两份 Perlin 各自取值）以便区分“归一化因子错”与“随机源推进错”。
    测试：`TestNormalNoiseMatchesVanilla`、`TestNormalNoiseDetailMatchesVanilla`、
    `TestNormalNoisePerlinValueConsistency`（continentalness / cave_cheese ×
    4 种子 × 5 点全部相等，误差 < 1e-12）。
  - [x] **阶段 2d：世界生成真实的 legacy 噪声路径已完成并逐值对拍**：确认
    `Noises.createNormalNoise` 调用的是 `NormalNoise.createLegacy`（混淆名 `b`），
    其 `PerlinNoise` **不走**顺序消费随机数的路径，而是：
    `random.forkPositional()`（连取两个 `nextLong`）→ 每个非零振幅八度用
    `fromHashOf("octave_" + (firstOctave+i))` 派生独立随机流。`fromHashOf` 的
    算法为 `MD5(name)` 前 16 字节按大端拆成两个 int64，再与工厂种子的 lo/hi
    分别异或（`RandomSupport.seedFromHashOf` + `Hashing.md5()`）。
    这意味着**噪声实例的创建顺序不影响结果**，可以安全地按需惰性构造。
    新增 `NewPerlinNoiseLegacy` / `NewNormalNoiseLegacy` /
    `Xoroshiro.ForkPositional` / `positionalRandomFactory.FromHashOf`。
    测试：`TestNormalNoiseLegacyMatchesVanilla`（取值）、
    `TestNormalNoiseLegacyStateMatchesVanilla`（逐八度 xo/yo/zo 派生链）。
  - [x] **阶段 3a：密度函数求值器（标量子集）已完成**：新增
    `internal/world/vanilla/density.go`，按 1.21.11 字节码逐类核对后实现
    `constant`、内置坐标 `x/y/z`、`add`/`mul`/`min`/`max`、
    `abs`/`square`/`cube`/`half_negative`/`quarter_negative`/`invert`/`squeeze`、
    `clamp`、`y_clamped_gradient`（`Mth.clampedMap`）、`noise`（
    `noise(x*xz, y*y, z*xz)`）、`shifted_noise`（坐标先乘缩放再加位移）、
    `shift`/`shift_a`/`shift_b`（`noise(p*0.25)*4`，三种只差坐标取法：
    `(x,y,z)`/`(x,0,z)`/`(z,x,0)`）、`weird_scaled_sampler`（
    `scale*|noise(p/scale)|`，`type_1`/`type_2` 的分段映射按 `eux$a` 的
    `a`/`b` 两个静态方法抄写）、`range_choice`（上界开区间）、
    `blend_alpha`=1、`blend_offset`=0、`blend_density` 恒等、四种 cache 节点直通。
    未实现的节点（`spline`/`interpolated`/`find_top_surface`/`old_blended_noise`/
    `end_islands`）**显式 panic**，不静默返回 0。
    顺带修正 `shift` 节点的参数类型：它与 `shift_a`/`shift_b` 一样是噪声参数名，
    不是密度函数引用。
    测试：`TestEvaluateArithmetic`、`TestEvaluateBuiltinCoordinates`、
    `TestYClampedGradient`、`TestShiftNoiseNodes`、`TestNoiseAndShiftedNoise`、
    `TestWeirdScaledSampler`、`TestRangeChoiceUpperBoundExclusive`、
    `TestUnsupportedNodePanics`、`TestOverworldRouterUnsupportedTypes`
    （后者枚举 overworld 路由树里仍未覆盖的节点类型，作为下一批清单）。
  - [x] **阶段 3b：spline（CubicSpline）已完成**：按 `bfe$e` 字节码复刻
    `CubicSpline.Multipoint.apply`：区间外按端点导数线性外推
    （`value + derivative*(f-location)`，导数为 0 时取端点值），区间内为
    `lerp(t, y0, y1) + t*(1-t)*lerp(t, a, b)`，其中
    `a = d0*(loc1-loc0) - (y1-y0)`、`b = -d1*(loc1-loc0) + (y1-y0)`。
    整条链路保持**单精度**：坐标密度函数先求值成 double 再窄化成 float，
    样条内部与嵌套子样条都用 float 运算，最后才转回 double（与 `euk$x` 一致）。
    控制点解析新增 `derivative`；**未实现**原版的缺省导数补全（省略 derivative
    时直接报数据校验错误）——1.21.11 原版数据 54 个控制点全部显式给出。
    测试：`TestSplineSinglePoint`、`TestSplineInterpolation`（区间内插值 +
    两端线性外推）、`TestSplineNested`（嵌套子样条）。
  - [x] **阶段 3c：old_blended_noise（BlendedNoise）已完成**：`minecraft:overworld/
    base_3d_noise` 用的就是它。按 `fkb` 字节码复刻：
    - 三个 legacy `PerlinNoise`：`min_limit`/`max_limit` 为八度 `-15..0`（16 个振幅 1），
      `main` 为 `-7..0`（8 个振幅 1）；随机源是 `RandomState` 给的
      `positional.fromHashOf("minecraft:terrain")`（由 `eve$a` 的 visitor 重建），
      所以**与世界种子相关**；
    - 采样：先由 `main` 的 8 个八度算出 `mix=(v/10+1)/2`；再对 16 个八度分别累加
      `min_limit`（`mix<1` 时）与 `max_limit`（`mix>0` 时），最后
      `clampedLerp(mix, min/512, max/512)/128`；
    - 新增 `ImprovedNoise.NoiseSmeared`（原版 5 参数 `noise(x,y,z,yScale,yMax)`）：
      沿 y 按 `floor(bound/yScale + 1e-7)*yScale` 量化后取角点，但插值系数仍用未
      量化的 y 小数部分；`yScale==0` 时退化为普通采样（有专门测试）。
    字段 `o`（= `min_limit.valueFactor(k+2)`）就是 `maxValue()`，`minValue()` 是其相反数。
    测试：`TestOldBlendedNoiseParameters`、`TestNoiseSmearedWithZeroScale`、
    `TestBlendedNoiseDeterministic`（同种子逐点一致、不同种子不同、取值不超过上界）。
  - [x] **阶段 3d：插值网格 / 顶面搜索**（已完成，详见下一条）：`interpolated`
    （`NoiseChunk` 的 4×8×4 网格与三线性插值）、`find_top_surface`。
  - [x] **阶段 3d：interpolated 与 find_top_surface 已完成**：
    - `interpolated` 按 `NoiseChunk.NoiseInterpolator` 语义实现：把子节点在
      `cellWidth×cellHeight×cellWidth` 的单元格角点上采样，再用方块在单元格内的
      相对偏移做**线性**三线性插值（`Mth.lerp2` 的嵌套顺序：x 最内、y 次之、z 最外）。
      单元格尺寸取自噪声设置的 `noise.size_horizontal/size_vertical` × 4
      （overworld 为 4×8），新增 `NewEvaluatorWithCells`；
    - `find_top_surface` 按 `euk$j` 实现：先 `floor(upper_bound/cell_height)*cell_height`
      对齐，再按 `cell_height` 步长向下找第一个 `density > 0` 的高度，找不到返回
      `lower_bound`；
    - 顺带修正 `find_top_surface` 的 `lower_bound`：它在 JSON 里是**整数**参数，
      原先被当成密度函数子节点。
    测试：`TestOverworldCellSize`、`TestInterpolatedReproducesLinearFunctions`
    （对 x/y/z 线性函数逐点还原）、`TestInterpolatedConstant`、
    `TestFindTopSurface`（正常/全实心/全空/上界低于下界）、`TestFloorDiv`。
    **`TestOverworldRouterEvaluatesEndToEnd` 现已通过**：overworld 路由表的每一项
    都能在多个坐标上求值且结果有限——密度函数这一层（阶段 3 求值部分）全部完成。
    已知限制：`interpolated` 目前是逐点重算 8 个角点（语义正确但比原版的网格复用慢），
    区块级填充时会另做一个"一次算一整格"的采样器。
  - [x] **阶段 3e：区块级地形填充**（种子 4321、区块 -4..3 共 64 区块逐方块 0 差异；远区内部区块也已验证）：
    - [x] 新增 `Router`（`router.go`）：把 `noise_router` 的每一项解析成密度函数图，
      并按世界种子绑定求值器；提供 `Field(name, ctx)`、`FinalDensity(ctx)`、
      `Solid(x,y,z)`（= `final_density > 0`）。
    - [x] `interpolated` 加了两级缓存（lattice 角点 + 整格 8 角点），
      同一格内 128 个方块只查一次表；`ResetInterpolationCache()` 每区块调用。
    - [x] 测试：`TestRouterFieldsEvaluable`、`TestRouterSeedAffectsFinalDensity`、
      `TestRouterSolidMatchesDensitySign`、`TestRouterHasSurface`（典型地形存在
      上实下空的过渡，证明 spline/offset/factor/jaggedness 链路在工作）、
      `TestInterpolationCacheReducesWork`、`TestResetInterpolationCacheKeepsResults`。
    - [x] 区块级 dense lattice 填充器（`chunk.go`）：每个 `interpolated` 节点按后序
      顺序一次性算出整块 lattice（x/z 各 5 点、y 49 点），之后逐方块只做索引取值 +
      三线性插值。`TestChunkSamplerMatchesPointwise` / `TestChunkSamplerAcrossCells`
      验证它与逐点求值**逐位相同**（含单元格边界）。
    - [x] **四种噪声缓存语义按 1.21.11 字节码/反编译对齐（`euu$d/e/f/g`）**：
      - `flat_cache`（`euu$g`）：按 **QuartPos 的 4 格** 对齐 x/z，子节点固定以
        `y=0` 预计算；同一 4×4 石英列所有方块共享结果。此前按精确 (x,z) 缓存，
        主世界 lattice 恰好都落在 4 的倍数上所以结果一致，但逐点语义与原版不同。
      - `cache_2d`（`euu$d`）：以精确 (x,z) 为键；求值器保留整块地图以适配
        区块采样时 z 为内层的遍历顺序（与原版“最近一列”单值缓存等价）。
      - `cache_once`（`euu$f`）：同一格点内只保留一个值；`TestCacheOnce...`
        验证同坐标复用、坐标变化后失效。
      - `cache_all_in_cell`（`euu$e`）：首次访问单元格时一次算完
        `cellWidth×cellHeight×cellWidth`（主世界 128）个方块，索引公式与字节码一致。
      - 这些缓存随 `ResetInterpolationCache` 每区块清空，避免随生成范围增长。
      测试：`TestFlatCacheMatchesQuartGrid`、`TestCacheOnceRevalidatesOnCoordinateChange`、
      `TestCacheAllInCellMatchesPointwise`；官方密度快照回归仍为 0 差异。
    - [x] **区块冷启动性能**：`BenchmarkGenerateChunk` 的 3×3 邻域冷启动
      从约 5.3 s/区块降到约 2.8 s/区块（开发机 i5-10210U），满足“≤3 s/区块”；
      实现方式是为 8 个邻域 base chunk + 地物各自创建独立求值会话并行生成，
      共享只读噪声/参数表与带锁的 featureCache；BiomeSource 用 cloneFor 复制
      轻量缓存，避免并发写同一张群系缓存。热路径仍约 60 ms/区块。
      仍在优化方向：降低并行冷启动的峰值内存（约 400 MB），以及减少
      interpolated lattice 的重复求值。
    - [x] 含水层（aquifer barrier/floodedness/spread/lava）与逐方块
      stone/water/lava/air 判定。
    - [x] **矿脉（OreVeinifier）**：按 `vein_toggle`/`vein_ridged`/`vein_gap`
      与 `PositionalRandomFactory.at` 生成铜脉（花岗岩外壳）和铁脉（凝灰岩外壳），
      含 raw copper/iron block 稀有中心；仅替换密度为正的默认石头。
      与官方纯矿脉参考世界对比：区块 (0..1,0) 约 93/196608 不一致。**类映射**：`euc` = `Aquifer` 接口
      （`create(NoiseChunk, ChunkPos, NoiseRouter, PositionalRandomFactory, minY, height,
      FluidPicker)`、`computeSubstance(FunctionContext, double) -> BlockState`、
      `shouldScheduleFluidUpdate()`）；`euc$c` = `NoiseBasedAquifer`
      （流体格网格 `FluidStatus[]` + `long[]` 键、压力插值、`getAquiferStatus`）；
      `euc$1` = 禁用版；`euc$a` = `FluidPicker`；`euc$b` = `FluidStatus`。
      下一步要读 `euc$c.a(euj$b, double)`（computeSubstance）与
      `a(int,int)`（压力插值）、`b(int,int,int)`（取格状态）等约 15 个私有方法。
      **已完成网格几何部分**（`aquifer.go`）：格尺寸
      （区块 → 3×35×3 = 315 格）、索引公式
      `((y-K)*sizeZ + (z-L))*sizeX + (x-J)`、压力函数
      `1 - (toY-fromY)/25`、方块↔格坐标换算，均有单元测试
      （`TestAquiferGridForChunk`/`TestAquiferGridIndex`/`TestAquiferPressure`/
      `TestAquiferGridRoundTrip`）。
      **已完成（`aquifer.go`，逐条对照 `euc$c` 字节码）**：
      - 全局流体选择器（`euv`/`eut.a(euv)`）：`lava = FluidStatus(-54, LAVA)`、
        `water = FluidStatus(sea_level, default_fluid)`，
        `y < min(-54, sea_level) ? lava : water`；IDE 调试分支不实现。
      - 静态常量 `m = aquiferPressure(100, 144) = -0.76`。
      - 表面采样偏移表 `O`（13 项，首项为 (0,0)）。
      - `preliminarySurfaceLevel(x,z)`：取 4 格对齐的列，求
        `preliminary_surface_level` 密度函数（`find_top_surface`，其返回值本身就是
        方块高度）并 `floor`，按列缓存；另有四参数重载（步长 4、取最大值）。
      - `computeFluid(x,y,z)`：保留状态缓存 `FluidStatus[]` + 位置缓存 `long[]`
        （`BlockPos.asLong` 打包），格位置由
        `positionalRandomFactory.at(gx,gy,gz)` 的 `nextInt(10)/nextInt(9)/nextInt(10)` 抖动。
      - `computeSurfaceLevel`（深暗之域判定 + `fluid_level_floodedness` +
        `Mth.lerp(Mth.inverseLerp(...))`）、`computeRandomizedFluidSurfaceLevel`
        （`fluid_level_spread` + `Mth.roundToward(d, 3)`）、
        `computeFluidType`（`|lava| > 0.3` 改为岩浆）。
      - `ComputeSubstance(x,y,z,density)`：密度为正 → 默认方块；高于 `maxGridY` →
        全局流体；否则在 2×3×2 邻域取最近 4 格、按 `aquiferPressure` 与
        `calculatePressure`（barrier 噪声 + NaN 缓存）插值，并维护
        `ShouldScheduleFluidUpdate()`。
      - `ChunkSampler.Aquifer()` / `ChunkSampler.Substance(x,y,z)` 完成接线，
        与 `Density` 共用同一个求值器（因此共享内插值网格）。
      - 测试：`TestMthGetSeedMatchesVanilla`、`TestMthRoundTowardMatchesVanilla`
        （参考值取自官方字节码反射调用）、`TestAquiferFluidPickerGlobal`、
        `TestAquiferSamplingOffsets`、`TestAquiferPreliminarySurfaceLevel`、
        `TestAquiferSubstanceFollowsDensity`、`TestAquiferSubstanceMarksFluidUpdate`、
        `TestAquiferDeterministic`、`BenchmarkAquiferFillChunk`。
      - **性能**：`BenchmarkAquiferFillChunk` ≈ 22.7 ms/区块
        （纯密度填充 ≈ 20.2 ms），即含水层额外开销约 2.5 ms（12%）。
      - **已验证**：官方纯地形参考世界（种子 4321、区块 -4..3 共 64 区块）
        逐方块 0 差异；远区内部区块也为 0。含水层算法与常量已有端到端证据，
        仅 forceload 边界区块仍待定位。
  - [x] **阶段 4a：表面规则（`surface_rule`）与多噪声群系源**：
    - [x] `surface.go`：解析并实现 overworld 规则树里的**全部 15 种节点**
      （4 种规则 `block`/`sequence`/`condition`/`bandlands`，11 种条件
      `above_preliminary_surface`/`biome`/`hole`/`noise_threshold`/`not`/`steep`/
      `stone_depth`/`temperature`/`vertical_gradient`/`water`/`y_above`）。
      未知类型/未知字段会显式报错，不会静默当成 false。
    - [x] `surfacesystem.go`：`SurfaceSystem`（`getMinSurfaceLevel`、
      `getSurfaceDepth`、粘土带 `getBand`、`vertical_gradient` 的按名随机流），
      以及 `SurfaceRules.Context` 的字段语义（`minSurfaceLevel` / `surfaceDepth` /
      `stoneDepthAbove` / `stoneDepthBelow` / 初步地表插值 `- 8`）。
    - [x] `surfacebuild.go`：`buildSurface` 主循环 + 侵蚀恶地柱状扩展 +
      冰冻海洋冰山扩展（`erodedBadlandsExtension` / `icebergExtension`）。
    - [x] `biome.go`：多噪声群系源。参数表是**代码内建**的，由
      `tools/vgoracle/BiomeParameters.java` 反射导出为
      `data/biome_parameters.json.gz`（7593 个参数点 / 54 个群系，33 KB）；
      采样语义按字节码：气候函数在 quart 坐标左移 2 后的**方块坐标**上求值，
      量化为 long 后按"六维距离之和 + |offset|"取最近点。
    - [x] `chunkgen.go`：`Router.GenerateChunk` 串起
      密度 → 含水层 → 表面规则，产出 `GeneratedChunk`（注册名 + 方块状态属性）。
    - [x] 数据：`tools/genworldgen` 新增群系气候提取
      （`temperature`/`downfall`/`has_precipitation`/`temperature_modifier`，65 个群系）。
    - [x] 测试：`TestOverworldSurfaceRuleParses`（15 种类型全覆盖）、
      `TestGenerateChunkTerrainLayers`（草→土→石、底部基岩）、
      `TestGenerateChunkOcean`（海平面以下是水、无草方块）、
      `TestGenerateChunkDeterministic`、`TestBiomeSourceMatchesTerrain`
      （陆地区块群系=plains、海洋区块群系=deep_lukewarm_ocean）、
      `TestBiomeSourceCoversAllBiomes`、`BenchmarkGenerateChunk`（≈38 ms/区块）。
    - [x] **阶段 4a-验证：与官方服务端逐方块对拍**（新增）。
      - 工具：`tools/vancmp`。直接读取官方 Anvil 区域文件（NBT/sections/
        paletted container 解码），与 `Router.GenerateChunk` 逐方块比较。
      - 参考世界：官方 1.21.11 服务端，种子 4321，配合"纯地形"数据包——
        全部群系 `features=[]`（11 步）、`carvers=[]`、
        `noise_settings.overworld` 关闭 `ore_veins_enabled`，
        从而官方区块只剩 **密度 + 含水层 + 表面规则** 的结果。
      - 另有"密度探针"数据包：`default_block=stone`、`default_fluid=air`、
        `sea_level=-65`、关闭含水层、`surface_rule` 恒为石头——
        此时官方方块等于 `final_density` 的**符号**，可单独校验整条密度图。
        配合 `y_clamped_gradient` 还能把某个子节点的数值放大若干倍后
        "编码成地形高度"，用于按节点定位误差。
      - **修复的 bug**：`BlendedNoise`（`old_blended_noise`）此前误用
        `PerlinNoise` 的 legacy 路径（按 `octave_n` 派生独立随机流）。
        官方 `fkf.a(RandomSource, IntStream)` 传给 `PerlinNoise` 构造器的
        legacy 标志是 **false**，因此三个 `PerlinNoise` 是**顺序消耗同一个
        随机源**建出来的。修复后 `base_3d_noise` 与官方完全一致。
      - **结果（种子 4321，区块 (0,0)）**：
        - 密度符号：`0 / 98304` 不一致（完全一致）；
        - 端到端（密度+含水层+表面规则）：修复含水层 `bestSurface` 重复 +8 的
          缺陷后，种子 4321、区块 (-4..3, -4..3)、共 6,291,456 个方块为
          **0 不一致**（纯地形参考世界，关闭雕刻器/地物/结构/矿脉）。
      - 回归测试：`TestDensityMatchesOfficialSnapshot`
        （`testdata/official_density_0_0.bin.gz` 为官方密度符号位图）。
    - [x] `temperature` 条件已补齐 `SimplexNoise` / `PerlinSimplexNoise`：
      复刻 2D/3D SimplexNoise、PerlinSimplexNoise 的八度随机流与
      `consumeCount`，并使用原版固定种子 1234/3456/2345 的
      `TEMPERATURE_NOISE` / `FROZEN_TEMPERATURE_NOISE` / `BIOME_INFO_NOISE`；
      实现 `Biome.getHeightAdjustedTemperature` 的 FROZEN 修正与海平面 +17
      高度修正。新增 `TestBiomeSimplexNoiseDeterministic` 与
      旧 `TestBiomeTemperatureModifierFrozen`；该测试已随重构删除，当前温度
      修饰由群系参数测试覆盖，仍待补逐群系断言。
    - [~] **区块 (0,0) 之外验证**：官方参考世界远区区块 (100..103,100..103)
      的内部区块基础地形为 0 差异；forceload 边界少数区块仍有约 1,239 个
      方块差异（stone/water→air 等），尚未逐项定位，因此暂不宣称全图 0 残差。
  - [x] **阶段 4b：雕刻器（cave / canyon）**（生成阶段已逐方块对齐；ticked 参考的水边差异属于服务器流体更新）；
    - [x] 数据提取：保存 configured_carver 定义与 overworld 群系 carver 引用；
      加载时校验引用完整，确认 cave/canyon 配置均存在。
    - [x] 随机基础：实现 LegacyRandomSource 与 WorldgenRandom 的
      setLargeFeatureSeed，并以 Java Random 序列和固定 seed 向量回归验证。
    - [x] 运行时初版：按 17×17 源区块遍历，接入 cave/canyon、共用 mask、
      含水层流体选择与 surface rules 前置顺序。
    - [x] **按 1.21.11 反编译源码（Vineflower）逐条校正 cave/canyon**：
      - cave 数量公式实为嵌套 `nextInt(nextInt(nextInt(15)+1)+1)`（此前误写为三次
        nextInt(15) 相加）；
      - `getRange()*2-1` 经 `SectionPos.sectionToBlockCoord` 转为 **112** 个方块，
        隧道长度为 `112 - nextInt(28)`（此前误写为 7）；
      - 隧道随机流使用 `RandomSource.create(seed)` = **LegacyRandomSource**
        （此前误用 Xoroshiro）；
      - `canReach` 的半径参数是 **thickness**，不是当前椭球半径；
      - 补上隧道分支的 pitch 衰减系数（branch 时 ×0.92，否则 ×0.7）；
      - 椭球纵向归一化坐标实为 `(blockY - 0.5 - centerY) / radiusY`
        （此前记录的 `+0.5` 不正确，已按反编译源码修正）；
      - 椭球 y 循环不包含 `minY` 边界；
      - cave 房间半径 = `1.5 + sin(pi/2) * roomRadius`，垂直半径再乘 `yScale`；
      - canyon 长度使用 `distanceFactor`（不是 horizontalRadiusFactor），
        采样顺序为 verticalRotation → yScale → thickness → distanceFactor；
      - canyon 垂直半径 = `(radius*yScale) * (default + center*f) *
        nextFloat(0.75,1)`，其中 `f = 1 - abs(0.5 - step/length) * 2`
        （不是线性插值；default/center 此前写反）；
      - canyon skip 公式为 `(nx² + nz²) * width + ny²/6 >= 1`（此前多加了 1）；
      - `vancmp` 新增 `-carvers=false`、`-only-carver=<name>[,<name>...]`，
        便于按层/按雕刻器隔离差异；并增加官方区块 `Status=full` 过滤，
        避免把未生成完的区块误当成空气；
      - 修正区块生成顺序为原版 `NOISE → SURFACE → CARVERS`（此前先 carver 后
        surface，会在雕刻后的洞穴口重新铺地表方块）。
      - 修正 cave 的 `floor_level` 跳过方向：官方 `CaveWorldCarver.shouldSkip`
        是 `y <= floorLevel || x²+y²+z² >= 1`，此前写成 `y > floorLevel`；
        用 1.21.11 反编译源码（CFR）核对。
      - **参考数据包格式修正**：1.21.11 服务端只接受 `pack_format: 81`；
        此前文档写的 94 会让服务端拒绝数据包，导致所谓的“隔离参考世界”实际
        仍运行原版全部 carver/feature。重新生成参考世界后会得到新的残差数据，
        旧隔离数字（尤其是 cave/canyon 单独对比）需作废重测。
      - 重新生成 cave+extra 参考世界（pack_format 81，features=[]，
        carvers=[cave,cave_extra_underground]，ore_veins=false）并完成分支
        随机流修正后，最终结果为下方 0 差异；此前 1,352/1,465 的记录来自
        未正确加载隔离数据包或旧随机流，已作废。
    - [~] **逐方块对比（cave 已对齐，2026-12-03）**：种子 4321，官方参考世界
      清空 features/structures、关闭 ore veins，仅保留雕刻器：
      - cave：区块 (0,0) 0 / 98,304；64 区块合计
        **0 / 6,291,456**。修复项：
        `CaveWorldCarver.shouldSkip` 的地板方向（官方 `ny <= floorLevel`
        跳过，此前写反），以及隧道分支按 Java 参数求值顺序先 `nextLong`
        再 `nextFloat`、分支厚度为 `nextFloat()*0.5+0.5` 且不乘父厚度；
      - canyon：0 / 98,304；
      - cave_extra_underground（单独）：0 / 98,304；
      - cave + cave_extra_underground：对“刚生成、未经过服务器 tick 的官方
        区块”做对比，区块 (0,0) 0 / 98,304，64 区块合计 **0 / 6,291,456**；
        此前 102 个 water→air 差异来自官方 forceload 后经过约 45 秒流体 tick，
        不是生成器差异。
      `configured_carver/minecraft:cave_extra_underground` 的 `type`
      实际是 `minecraft:cave`，因此不应套用 `ewv` 的特殊填充逻辑。
      **cave 与 cave+extra 的生成阶段均已逐方块对齐；ticked 参考中的
      102 个水边差异属于服务器流体更新，不应再计入生成器残差。**
    - [x] 新增回归测试：canyon 垂直半径分段函数、雕刻椭球使用 `y-0.5` 中心。
      `BenchmarkGenerateChunk` 冷路径约 112 ms，`BenchmarkGenerateChunkWarm`
      热路径约 54 ms；区域缓存首次邻域构建仍有明显冷启动成本。
  - [x] **下界原版生成**：复用 `Router` 的 noise settings / density / surface_rule /
    carver / feature 与 nether 多噪声群系参数表；基岩顶按维度边界补齐。
  - [x] **末地原版地形**：复用 end noise settings / density / surface_rule；
    实现 `end_islands` 密度函数与 TheEndBiomeSource 五群系选择。
    末地城/折跃门基础模板已接入；末影龙已有水晶/治疗/栖息/龙息/BossBar，
  但路径点 AI 与水晶光束仍为近似。
  - [x] **结构数据与模板解析基础**：新增 `tools/genstructures`，从官方 jar 提取
    `worldgen/structure`、`worldgen/structure_set`、`worldgen/template_pool` 与
    `structure/*.nbt`；实现 NBT（全部标签类型）、结构模板 palette/blocks、
    template_pool 元素与 jigsaw 方块实体元数据解析。
  - [~] **结构运行时**：已实现 `random_spread` 结构集、jigsaw 起点/连接展开、
    模板旋转/镜像、跨区块写入、基础 processor、jigsaw `final_state` 替换、
    按结构 `project_start_to_heightmap` 生成地形高度（通过无结构地形区块
    缓存）；已能生成 jigsaw 类结构（如村庄）。2026-12-04 已用官方村庄参考
    对拍 16 区块，残差 `12,671 / 1,572,864`；GenerationContext 随机流、
    结构集候选重试、起点高度和 jigsaw 顺序已修正；后续审计确认 bell 是位置偏移，不是完全缺失。
  - [~] **末地城基础拼装**：已加入 `end_city` 分支，用官方
    base_floor/second_floor_1/third_floor_1/third_roof 模板拼装；桥梁、
    塔楼递归、船已接入，末影龙/折跃门 NBT 仍未完整移植；末影龙已有
    基础环绕实体与近战受伤；2026-12-03 补齐水晶/治疗/栖息/龙息/BossBar。
    2026-12-04 补齐龙死后中心出口传送门、龙蛋与 20 个折跃门方块实体；
    检测到中心出口传送门后不再在重启/重新进入末地时重生末影龙。
    2026-12-05 补齐龙蛋受击瞬移、末地水晶物品放置、潜影贝开壳射击/
    漂浮效果与受击短距离传送；水晶新增 `BeamTarget` 元数据，客户端可绘制
    治疗光束；末影龙增加简化俯冲阶段，折跃门优先落在外岛地表而不是固定
    生成平台。
  - [~] **结构运行时剩余**：已加入矿洞/要塞专用生成器、`concentric_rings`
    结构集、矿洞 `legacy_type_3` 频率过滤、结构模板方块实体与基础战利品表、
    末地折跃门方块传送；已加入 `beard_thin/beard_box/bury` 的生成后支撑近似
    （不是原版 Beardifier 密度偏移）；结构 processor 新增 `capped(rule)` 限次
    改写，覆盖 trail ruins 等数据包。
    - [x] 内置数据包的 processor_type 全部覆盖（`TestProcessorListDataCoverage`）
    - [x] 结构 spawner/告示牌 NBT（`TestGeneratedBlockEntityParsesSpawnerAndSign`）
    - [x] 结构 start 持久化（`TestStructureStartStoreRoundTrip`）
    - [x] jigsaw 片段包围盒碰撞，包含无 template 的持久化片段
    - [x] 末地城 tower/bridge/ship 递归拼装（`TestEndCityRecursiveAssembly`）
    仍未完成：Beardifier 密度阶段精确偏移、地下结构覆盖面与 carver
    多类交互残差。
  - [~] **阶段 4c：地物（矿物/树木/植被/lakes）与结构**；
    - [x] 数据管线：提取 configured_feature、placed_feature 与群系 11 阶段
      地物引用；校验群系→放置地物→配置地物引用完整。
    - [x] 矿石地物运行时：按原版 generation step 6、decoration/feature seed、
      count/in_square/height_range/biome/rarity_filter 与 OreFeature 椭球算法
      生成 ore/scattered_ore；跨区块部分裁切到当前区块。
    - [x] 部分树木与植被：支持 `straight_trunk_placer` + `blob_foliage_placer`
      / `spruce_foliage_placer` / `pine_foliage_placer`（橡树/桦树/丛林树/
      云杉/松树），以及按 1.21.11 反编译逐条移植的 `forking` + acacia、
      `fancy` + fancy、`dark_oak` + dark oak、`giant` + mega pine、
      `mega_jungle` + mega jungle、`upwards_branching` + random spread、
      `bending` + random spread、`cherry` 树干/树叶放置器；随机流已按原版
      `TreeFeature` 的 height/foliage/trunk 顺序重构（仍有个别装饰器近似）；
      `random_selector`、`random_patch`、`flower`、
      `simple_block`、`spring_feature`、`seagrass`、`lake`、
      `vegetation_patch`/`waterlogged_vegetation_patch`、`block_pile`、`disk`、
      `bamboo`、`kelp`、`multiface_growth`、`fossil`（基础模板放置）、
      `fallen_tree`，以及 heightmap /
      block_predicate_filter / surface_water_depth_filter / weighted_list 等 placement。
    - [x] 按原版 FeatureSorter 为全部群系建立全局 step/feature index，并按
      3×3 区块 section 的群系集合执行；避免使用区块局部地表群系并集导致
      feature seed 偏移。
    - [x] **FeatureSorter/群系采样对齐**：`sources` 按当前维度
      `BiomeSource.possibleBiomes()` 构建（不再混入下界/末地群系）；
      3×3 邻域逐个 section 采样全部 4×4×4 群系，不再只采样 y=64 地表；
      用 6 维 KD 树做精确最近参数点查询，避免 7593 个参数点线性扫描导致的
      性能崩塌。新增 `TestBiomeTreeMatchesBruteForce`、
      `TestAllBiomeFeaturesHaveRuntime`、`TestFeatureAllowFilterKeepsOrderIndex`。
    - [x] **地物类型覆盖**：204 个被群系引用的 placed_feature 均已有运行时；
      新增 simple/random boolean selector、vines、glowstone、netherrack
      replace blobs、basalt columns/pillar、block column、huge fungus、
      nether forest vegetation、sea pickle、underwater magma、freeze top、
      forest rock、blue ice、ice spike、desert well、delta、twisting/weeping
      vines、chorus plant、end island/platform/spike/gateway、iceberg、
      monster room、geode、dripstone、sculk patch、root system（含悬挂根）、
      void start platform；支持 clamped/biased/very_biased/clamped_normal
      int provider、biased/very_biased height provider、count_on_every_layer、
      fixed_placement。
    - [x] **内嵌 selector/anonymous 地物**：补齐蘑菇岛 `huge_brown_mushroom` /
      `huge_red_mushroom`、暖水海洋 `coral_tree` / `coral_claw` /
      `coral_mushroom`，以及 `no_bonemeal_flower`；新增
      `TestHugeMushroomAndCoralNestedFeatures` 与
      `TestNestedBiomeFeatureReferencesHaveRuntime`，覆盖 65 个群系中
      selector / vegetation patch 的递归内嵌引用。
    - [~] **已知近似/残差**：
      - 树木已移植 fancy/forking/dark oak/giant/mega jungle/cherry/
        upwards branching/bending 的树干与树冠放置器，随机数消费顺序按
        `TreeFeature.doPlace` 对齐；并加入 `place_on_ground`、
        `attached_to_leaves`、`alter_ground`、`beehive`、`pale_moss` 与
        `creaking_heart` 的基础运行时。pale moss 的悬挂地毯和 creaking heart
        的树干中心替换已实现；`beehive` 装饰器现在会写入 2–3 只蜜蜂的
        `bees` NBT（`ticks_in_hive=nextInt(599)`、`min_ticks_in_hive=600`，
        随区块负载 v17 持久化并通过 Chunk Data 下发）；pale moss 的
        `ground_probability` 现在会直接执行 configured
        `minecraft:pale_moss_patch`（不套 placed 修饰符），位置取最低树干
        日志上方；仍缺跨区块树冠冲突顺序的逐方块对拍。
      - **树叶 `distance` 已按原版 `TreeFeature.updateLeavesDistance` 实现**：
        树冠放置完成后从树干日志（距离 0）做 6 邻域 BFS，树叶取
        `min(自身已有 distance, 邻居距离+1)`，上限 7；日志只作为通路。
        相邻树冠已有的 distance 也会接入 BFS。`TestComplexTreePlacersProduceCanopy`
        校验全部树叶都有 1–7 的 distance、贴日志的树叶为 1、d>1 的树叶存在
        d-1 邻居；已用官方完整地物森林参考对拍，4×4 区块残差
        **4,399 / 1,572,864**，剩余在树冠几何/位置与跨区块合并顺序。
      - geode 已移植分层阈值、裂缝、invalid_blocks、potential placements 与
        LegacyRandomSource NormalNoise；仍需逐方块对拍验证；
      - iceberg 已按 IcebergFeature 主流程重写（上下冰体、椭圆/密度边界、雪层），
        仍未逐方块对拍；dripstone/sculk patch 已加入支撑面检查，修复了实际
        测试中的大量悬空方块；`placeVegetationPatch` 的 floor/ceiling 扫描方向
        已对齐 `VegetationPatchFeature`（floor 向下、ceiling 向上），但复杂
        几何仍不完整；end spike、monster room
        仍需逐方块对拍；fancy foliage 角点规则已修正（2026-12-05）；root system
      已加入悬挂根/根柱但未逐方块对拍；折跃门已接入
        ExitPortal 方块实体与 v10 存储持久化；龙死后中心出口传送门/龙蛋/
        折跃门方块已生成，但折跃门外岛结构联动与逐方块对拍仍未完成；
      - **树木近期对拍与修复（2026-12-04；2026-12-08 修订）**：改为官方
        完整地物参考，实现在当前维度 `possibleBiomes()` 上构建
        FeatureSorter、`BiomeFilter`、`OCEAN_FLOOR` 使用
        `BlockStateBase.blocksMotion()`（树叶计入；花草/流体不计入，
        与官方 `euq$a`/`eog$a::d` 一致）、Blob 树冠半径方向、
        `PlaceOnGroundDecorator` 的最低树干包围盒/随机采样、地面使用官方
        `isSolidRender()`、当前树 log 上下文与树冠覆盖其他树叶。森林 4×4
        树方块 2026-12-09 fancy oak 修正后为 **7,686 / 1,572,864**
        （2026-12-08 为 8,067，`HEAD^` 7,315；历史 4,399/8,216/8,349
        均为旧参考或旧语义）；此前的 17,674 来自改变 feature index 的
        过滤数据包，已作废。剩余主要差异是 fancy oak 大树冠、部分树木
        成功位置和 region features 合并顺序。
      - **已对拍：ore_tuff 单地物**（数据包只保留该地物、carvers 为空、
        ore_veins 关闭）。种子 4321 / 12345 / 987654321，区块 -4..3：
        tuff 残差分别为 136 / 20 / 26，且全部是“官方 tuff / gmcs air”，
        归因于阶段 4a 基础地形残差；区块 (0,0) 的 tuff 快照为 0/997。
        已修复：Xoroshiro 地物随机源、方块坐标 decoration seed、placement
        惰性顺序、越界 y 的随机数消费、3×3 跨区块矿石写入、Mth.sin 查表。
        详细命令与残差见 `docs/worldgen-features-notes.md`。
      - UNDERGROUND_ORES 其他单地物已逐个对拍；大部分为 0，剩余非零残差
        集中在受 OCEAN_FLOOR_WG 高度门槛影响较大的矿石/团块（如
        ore_coal_lower、ore_dirt、ore_gravel、ore_iron_middle），
        基础地形残差会翻转 validColumn 并错位后续随机流；尚未宣称完全对齐。
      - 已新增区块地物结果缓存，执行中心区块及 3×3 邻域地物并合并越界写入；
        连续区块生成时复用结果。仍不是原版完整 region worker，且树冠写入的
        冲突顺序与官方不完全一致；首次邻域冷启动成本较高。
      - 复杂树干/树叶放置器的几何已移植；树叶 `distance` 已按原版 BFS
        更新（见上），但跨区块树冠冲突顺序与部分装饰器仍未与原版逐方块一致。
    - [x] `environment_scan`、`surface_relative_threshold_filter`、`random_offset`
      与复合 block predicate（all_of/any_of/not/inside_world_bounds）已实现；
      地下岩浆湖与部分洞穴植被不再被标记为 unsupported。
    - [x] `noise_threshold_count` / `noise_based_count` 已实现；海带与部分草地/花
      重新进入执行路径。
  - [~] **阶段 5：接线与验证**：
    - [x] **移除 `world_generator` 与旧版 `legacy` 生成器**：主世界固定使用
      原版算法生成器，初始化失败直接中止启动；下界与末地已接入原版噪声/
      表面/雕刻器数据，末地群系使用 TheEndBiomeSource 规则。
      服务器测试通过内部注入的固定地形生成器运行，不改变生产路径。
    - [x] `world.VanillaGenerator`：`sync.Pool` 为每个 worker 提供独立
      `Router` 会话（共享只读密度函数图/噪声实例，独立求值缓存与群系缓存），
      支持异步预生成并发；方块名/属性映射到 gmcs 状态 ID，4×4 群系网格按
      y=64 采样下发；`SurfaceY` 按区块生成一次并缓存，供出生点搜索。
    - [x] 工具链：`tools/vancmp` 读取官方 Anvil 区域文件逐方块对比；
      `tools/genworldgen` 提取原版数据；新增 `BenchmarkVanillaGeneratorChunk`。
    - [x] 文档：更新为“主世界固定原版生成器”；204 个 placed_feature 均已接入，
      矿石地物已逐方块对拍，其他地物/结构仍按各自已知近似继续收敛。
    - [~] **仍缺**：地物/结构的逐方块完全对齐。当前森林完整地物参考
      4,399/1,572,864、村庄结构 12,671/1,572,864；剩余为 fancy oak
      树冠/树木成功位置/region 合并顺序、结构起点模板与 bell 位置、
      Beardifier 密度阶段精确偏移、地下结构覆盖面。carver 多类交互残差
      尚未收敛；真实客户端渲染与数小时级运行验证未做。
      2026-12-09：Beardifier 的纯计算核心（`beardifier.go`）已按 1.21.11
      `eud` 复刻并加入单元测试；已接入 `ChunkSampler`，并在结构片段算出后
      重新生成基础地形（`structure_beard.go`）。`groundLevelDelta`、rigid
      piece 和 junction 子盒均参与计算；本次又修正了 bounds 的“先并集后
      外扩 24 格”语义与核函数 float32 舍入。官方村庄 NBT 的 174 个片段与
      gmcs 的位置、模板、旋转和地面高度差已对齐，但逐方块残差仍为
      `1,735 / 1,572,864`，不能标记为完成。模板材料、跨区块 FeaturePool
      写入和部分街道层仍然是剩余差异；`adaptStructureTerrain` 仍在无
      Beardifier 的路径保留。

- [x] 实际测试中的悬空 sculk/滴水石/草花已修复：sculk 增加 `canSpreadFrom`
  与支撑检查、滴水石增加洞穴支撑搜索、`simple_block` 增加地表支撑检查、
  `SetBlock` 清空顶部方块时同步降低高度图；具体见 `docs/PERFORMANCE.md` §3.50。
  树叶 `distance` 已按原版 BFS 更新，并已用官方完整地物参考对拍；树木仍有
  跨区块顺序、fancy oak 树冠和少量成功位置残差。
- [x] 空闲内存释放：清理生成器地物/高度缓存、结构高度缓存改为高度图、
  空闲阶段主动 `FreeOSMemory`；20 客户端压测退出后 RSS 从约 242 MB 回落到
  约 55 MB（单机 loopback，非公网长时间验证）。
- [x] 区块生成吞吐：地物完整结果/prepared 区块复用、共享群系集合、噪声
  无锁绑定、OCEAN_FLOOR 增量高度图、预取高优先级队列；同一连续路径 benchmark
  约 200 ms → 81 ms/区块（单机、非稳定基线）。真实客户端移动仍在继续验证。

- [~] 完整移动物理（碰撞形状/逐轴碰撞/潜行边缘保护/悬空上升限制/游泳/台阶、
  梯子/藤蔓/脚手架攀爬豁免已完成；已加入无位置包时的服务端重力推进、
  预测位置回拉、玩家流体速度推送、船/矿车放置与骑乘及下马、矿车弯轨/坡道、
  箱子船库存持久化、载具攻击移除、船桨动画、猪坐骑、传送确认跟踪与铁轨
  自动连接；滑翔烟花加速、激流弹射、爬行/潜行动态碰撞盒、缓降重力已接入；
  其他坐骑 GUI/跳跃蓄力、完整鞘翅滑翔与装饰方块精确碰撞已补齐；真实客户端手感/动画仍待外部验证）

- [x] 特殊界面容器（讲台/织布机/制图台）：其余处理型容器此前已完成
  （熔炉族/酿造台/切石机/锻造台/铁砧/附魔台/砂轮机/堆肥桶/发射器/投掷器）。
  本批按 1.21.11 反编译的 `LecternMenu` / `LoomMenu` /
  `CartographyTableMenu` / `LecternBlockEntity` 实现：
  - 讲台：右键放书（`minecraft:lectern_books` 标签）后再打开，或已有书时直接
    打开；1 个只取不放的书槽 + 页码数据槽；按钮 1/2 翻页、≥100 跳页、3 在创造
    模式取书；页码 clamp 到 `max(0, pages-1)`；书与页码随区块负载 v16 持久化；
    破坏时掉出书并清理方块实体；`has_book` 按状态位读写（讲台属性不在放置子集表
    中）；比较器输出按原版 `floor(page/(pages-1)*14) + (hasBook?1:0)`；
    窗口在方块被破坏/离开距离时关闭。
  - 织布机：旗帜/染料/图案物品 3 个输入 + 结果槽；可选图案按原版取自图案物品
    `provides_banner_patterns` 标签或 `no_item_required` 标签；自动选中唯一图案、
    保留原选择、6 层上限；Container Button Click 选择图案并通过 DataSlot 0 同步；
    取走消耗各 1 个；关闭归还输入；槽位放入校验按原版（旗帜标签/染料/图案物品）。
  - 制图台：地图（`map_id` 组件）/添加物/结果 3 槽；纸 → 缩放标记、玻璃板 →
    锁定标记、空地图 → 复制数量 2；取走消耗地图与添加物各 1；关闭归还输入。
  - 物品组件扩展：`Stack.Components` 保存原始网络负载（banner_patterns、
    base_color、written_book_content、map_id、map_post_processing、dyed_color、
    suspicious_stew_effects、fireworks/firework_explosion），Slot 编码按组件 ID
    升序写出；创造模式槽位解析支持上述组件（未知组件仍拒绝）；组件随容器
    （区块负载 v15）、`players.json`、`entities.json` 持久化；
    新增 `internal/item/components.go` 语义访问器。
  - 测试：`TestLecternWindowFlow`、`TestLoomStateResult`、`TestCartographyState`、
    `TestBannerLayersComponentRoundTrip`、`TestWrittenBookComponentRoundTrip`、
    `TestMapAndDyedColorComponents`、`TestFireworkComponents`、
    `TestParseSetCreativeSlotWithBannerPatterns`、`TestSkipNBT` 等。
  - 地图数据（`MapItemSavedData`）已实现基础颜色/玩家标记/缩放/锁定与
    `maps.json` 持久化；讲台不渲染
    书页（依赖客户端携带的成书组件），也不实现原版“命令方块权限”区分，
    取书仅按创造模式判定。

- [~] 其他配方类型：已实现 crafting_transmute（32 个 bundle/潜影盒染色配方）、
  crafting_special_repairitem（同类可损坏物品合并耐久、附魔取高等级）与
  crafting_special_tippedarrow（3×3 中心滞留药水 + 8 支箭 → 8 支药箭，
  复制药水内容；药箭命中玩家时施加对应效果）。本批按 1.21.11 反编译的
  `ArmorDyeRecipe` / `BannerDuplicateRecipe` / `ShieldDecorationRecipe` /
  `BookCloningRecipe` / `MapCloningRecipe` / `MapExtendingRecipe` /
  `FireworkRocketRecipe` / `FireworkStarRecipe` / `FireworkStarFadeRecipe`
  逐条移植到 `internal/server/special_recipes.go`：
  - 护甲染色（Tint：已有颜色与染料分量平均 + 最亮分量归一化）；
  - 旗帜复制（两面同底色旗帜、一有图案一空白，结果数量按原版为 1）；
  - 盾牌装饰（复制旗帜图案与底色）；
  - 书复制（成书 + N 本书与笔 → N 本代数 +1，代数 ≥2 不可复制）；
  - 地图复制（地图 + N 空地图 → N+1 份，复制耗尽整栈空地图）与地图缩放
    （3×3 纸包围地图，写 SCALE 后处理标记）；
  - 烟花之星（火药 + 染料 + 形状材料/萤石粉/钻石）、淡出颜色与烟花火箭
    （纸 + 1–3 火药 + 至多 7 个星 → 3 个火箭）。
  特殊配方带“每格消耗数量”（书/地图复制整栈消耗），修复了此前通用“每格消耗 1”
  会复制书与地图的漏洞；结果槽光标合并改用 `SameKind`，不同组件的物品不会合并。
  本批补齐**数据驱动的可疑炖菜**：`tools/genregistries` 不再丢弃配方的
  `result.components`（目前只接受 `minecraft:suspicious_stew_effects`，其他结果
  组件仍跳过），把效果名解析为客户端内置 `mob_effect` ID 后写入
  `ShapelessRecipe.StewEffects`；合成结果通过 `WithSuspiciousStewEffects`
  生成组件。16 条可疑炖菜配方（虞美人/各色郁金香/凋灵玫瑰等）进入配方表，
  无序配方 304 → 320。新增 `TestMatchCraftingSuspiciousStewEffects` 与
  `TestSuspiciousStewEffectsComponent`（含越界效果 ID 拒绝）。
  地图数据与特殊配方书显示已实现（见上方 P2 条目）；特殊配方现在也支持
  Place Recipe 自动摆放原料（使用 `specialTargets`；护甲染色接受任意皮革护甲，
  旗帜复制/盾牌装饰接受任意颜色旗帜）。
- [x] **配方收尾（本批）**：补齐 `crafting_special_decoratedpot` 十字配方
  （砖/陶片 → 装饰罐并保存 pot_decorations）、切石机配方书显示与
  `Place Recipe` 自动放入/选中、锻造纹饰配方书显示与三槽自动放置；配方书
  特殊条目 9→10，新增 `TestDecoratedPotRecipe` 和
  `TestPlaceStonecutterAndSmithingTrimBook`。后续补上修复/药箭/32 条 transmute
  的配方书显示，特殊条目 10→44，配方书总条目 1470。

- [x] **生物扩展审计（2026-12，已对照 GitHub 提交与代码）**：
  当时 mobKindCount=78（当前为 90），mobStats/测试/掉落/刷怪笼映射与文档一致；
  已完成末影珍珠、凋灵、监守者、旋风人、唤魔者、劫掠兽、远古守卫者、
  幻翼/恼鬼、铁傀儡/雪傀儡、蜜蜂/狐狸/山羊/羊驼/海豚/熊猫/北极熊/狼
  的基础类型或特性。各特性的近似范围记录在本节末尾。
- [~] 更多生物：新增鸡、兔（自然生成、掉落、刷怪蛋、持久化、被动游荡）。
  本批新增：
  - **幼年变体**：可成长生物（牛/猪/羊/鸡/兔/僵尸）自然生成时按原版
    `nextFloat() < 0.05` 判定幼年，AgeableMob 元数据索引 16 以 boolean
    下发；成长计时 24000 tick（20 分钟）后转为成年并广播元数据；
    幼年被动生物按原版战利品表 `is_baby` 条件不掉落物品；
    `entities.json` 新增 `baby`/`age_ticks` 字段（旧存档缺省为成年）；
    新增 `TestBabyMobMetadataAndPersistence`。
  - **凋灵骷髅**：下界敌对生物（近战 4 点、火焰免疫、骨头/煤炭/稀有头颅掉落），
    下界敌对生成列表改为凋灵骷髅；新增 `TestWitherSkeletonNetherMob`。
  本批继续补齐生物交互与新的下界/末地生成：
  - **喂食与繁殖**：按原版食物标签（`cow_food`/`pig_food`/`sheep_food`/
    `chicken_food`/`rabbit_food`）实现 Interact 交互；幼年喂食一次减少当前
    剩余成长的 10%，成年进入 600 tick 求偶（实体事件 18 爱心粒子）；
    两只同类求偶个体靠近后生成幼年个体、双方进入 6000 tick 冷却并掉落
    1–7 经验；求偶/冷却随 `entities.json` 持久化；新增
    `TestFeedBabyCowSpeedsGrowth`、`TestBreedTwoCowsSpawnsBaby`。
  - **挤奶**：成年牛 + 桶 → 奶桶并播放 `item.bucket.fill`；新增
    `TestMilkCowWithBucket`。
  - **鸡蛋**：成年鸡每 6000–12000 tick 在脚下生成鸡蛋掉落物，倒计时随
    `entities.json` 的 `egg_ticks` 持久化；新增 `TestChickenLaysEgg`。
  - **岩浆怪**：下界敌对生成、近战 4 点、火焰免疫、岩浆膏掉落；已实现
    死亡分裂、体型元数据与 entities.json 体型持久化。
  - **末地生成**：末地敌对自然生成改为末影人（不再错误生成主世界怪物）。
  - 协议：`ParseInteractDetails` 完整解析交互位置/手/潜行标志（此前只读
    实体 ID 与动作，交互动作被直接忽略）。
  已新增尸壳（不惧阳光的亡灵变体，自然生成、腐肉掉落）、流浪者
  （白天燃烧、骷髅箭矢/骨头掉落，复用骷髅远程 AI；箭矢附加缓慢）与洞穴蜘蛛
  （刷怪笼独立类型、命中施加 7 秒中毒）、蠹虫（刷怪笼独立类型）、末影螨（末地扩展生物基础类型）、溺尸（自然生成、腐肉/铜锭掉落）、僵尸村民（自然生成、幼年变体）、猪灵（下界自然生成、金粒/金锭掉落）与疣猪兽（下界自然生成、猪排/皮革掉落）。
  已实现矿车/船等实体载具与骑乘；繁殖仍没有喂食粒子/音效。尸壳/流浪者/洞穴蜘蛛/蠹虫/末影螨/溺尸/僵尸村民/猪灵/疣猪兽
  已加入基础类型、生成与掉落；尸壳/洞穴蜘蛛/凋灵骷髅命中效果、
  疣猪兽击退、猪灵以物易物/金甲中立/受击激怒、僵尸猪灵群体激怒、
  溺尸三叉戟投掷、蠹虫钻入 infested 方块、僵尸疣猪兽/猪灵蛮兵/
  烈焰人/恶魂基础类型与火球、恶魂火球爆炸、玩家弩、沼骸中毒药箭、
  猪灵/疣猪兽幼年变体、幼年个体 FollowParentGoal、玩家三叉戟投掷、
  女巫/掠夺者/卫道士、监守者声波/黑暗、旋风人风弹、唤魔者尖牙、
  劫掠兽高生命击退、末影珍珠投掷/传送、凋灵骷髅/凋零、远古守卫者
  光束/挖掘疲劳、幻翼与恼鬼三维飞行、唤魔者召唤恼鬼、铁傀儡/雪傀儡/
  山羊/羊驼/狼等中立与击退/雪球/唾液/群体激怒、弩穿透附魔均已实现；
  其余特殊行为仍按各自条目继续收敛。
- [x] 光照引擎（天空光/方块光传播与增量更新、Light Update 下发）：
  逐 section nibble 数组、按列天空光初始化 + 队列 BFS、方块光 BFS 增删光、
  跨区块边界传播、维度天空光差异（下界/末地无天光）、区块包真实掩码/数组、
  方块修改后的增量 Light Update、自然刷怪/刷怪笼光照门槛；
  新增 `TestChunkLocalLightSkyAndBlock`、`TestWorldIncrementalLight`、
  `TestWorldLightCrossesChunkBoundary`、`TestWorldLightPropagatesWhenNeighborLoads`、
  `TestConcurrentPlayersReceiveLightUpdates` 等。
  方块光照属性已精确化：以官方 1.21.11 服务端为数据源，由
  `tools/vgoracle/BlockLight.java` 逐状态导出 `lightEmission`/`lightBlock`，
  `tools/genregistries` 生成按状态 ID 索引、交错存放的 `[]uint8` 紧凑表
  （29671 个状态，运行时 59342 字节）；树叶、水、台阶、积雪、lit/unlit 状态
  均由官方数据决定。`TestBlockLightMatchesOfficialSnapshot` 逐状态对拍快照，
  `TestBlockLightSpecialStates` 覆盖特殊方块。
  玩法判定已接入光照引擎：作物使用 `getRawBrightness(pos,0)`（火把室内可种植，
  封闭无光/树荫不生长）；僵尸/骷髅使用 `canSeeSky`（天空光 15）判定阳光燃烧；
  敌对刷怪使用 `Monster.isDarkEnoughToSpawn` 的维度亮度参数与方块光/天空光组合。
  区块未加载/光照未就绪时统一保守回退（农业不生长、刷怪拒绝、阳光不点燃）。
  本批修复光照持久化的并发越界：编码前按“光照未就绪”只预留 1 字节，
  而光照可能在估算大小与写入之间完成计算，导致 `writeChunkLight` 越界
  panic；现在始终按最大光照数组长度预留。
  本批完成光照持久化（区块负载 v14）：天空光/方块光 nibble 数组随区块保存，
  重载直接恢复而不再重新计算；`chunkLight.settledRevision` 与区块 revision
  对齐，方块修改与光照更新之间取得的保存快照（可能过期）只写 0 标记、加载后重算。
  测试：`TestChunkLightStorageRoundTrip`（逐格往返）、
  `TestChunkLightStorageSkipsStale`（过期快照不落盘）。
  仍为近似/未完成：
  （1）原版 light block 的异步/限流调度、区块重发策略尚未完整复刻（当前方块
  修改同步更新光照，超大范围红石/爆炸仍可能在单 tick 内产生较多 BFS）；
  2026-12-24 修复 `/setblock light[level=N]` 属性解析与 7 级方块光发射
  （`TestLightBlockLevelEmitsLightAndUpdate`）；
  （2）真实客户端视觉验证、超大规模红石/爆炸光照更新压测仍待做。

- [ ] 真实网络环境的负载与长时间稳定性测试（工具与单机 loopback 基线已有，
  见 PERFORMANCE.md）

- [x] **TNT 爆炸后客户端断线（已定位并修复）**：用户报告“TNT 点燃爆炸后丢失连接，
  提示网络协议错误”。后续用真实客户端日志定位到两项根因：
  （1）TNT 的 `block_state` 元数据误用了 integer 序列化器，客户端解析报
  “Invalid entity data item type”；已改为 block_state（序列化器 14）。
  （2）`UseItemOn` 的 sequence 未解析、服务端未回 `Block Changed Ack`，
  客户端保留本地预测的 TNT 方块，表现为点燃后幽灵方块。已解析并确认。
  爆炸路径报文仍按 1.21.11 客户端映射逐字节核对：
  - `Explode`（0x24）：客户端 `ClientboundExplodePacket` 的 7 个字段顺序与类型
    完全一致（Vec3、f32 power、**i32** blockCount、optional<Vec3>、
    `ParticleTypes.STREAM_CODEC`、`Holder<SoundEvent>`、`List<ExplosionParticleInfo>`），
    已加回归测试 `TestEncodeExplosionLayout`；
  - `Block Update`（0x08）、`Sound`（0x73）、`Set Entity Motion`（0x63，
    含 `LpVec3` 位布局与客户端 `xe` 类一致）、`Remove Entities`（0x4B，
    VarInt 数组）、`Add Entity`（0x01，字段含三个角度字节）、
    `Set Entity Data`（0x61）、`Entity Position Sync`（0x23）、`Respawn`（0x50，
    含 1.21.9+ 新增的 `seaLevel` 字段）字段与 ID 均与客户端一致；
  - 未验证/待排查方向：需要客户端侧完整断线文本或服务器日志（是否是 tick
    goroutine panic 导致连接被关闭、是否只在特定方块被炸毁时出现）。
    （原先记录的 “未发送 Player Combat Kill（0x42）” 缺口已在本批补齐，
    见下方“玩家死亡界面与雷暴闪电”条目。）

- [x] **命令系统完善与 F3+F4 游戏模式切换（本批）**：Declare Commands 支持
  多级参数/字面量（/gamemode、/time、/give、/effect 等）、`/help <command>`
  用法提示与未知命令近似建议；补全覆盖多参数与服务端注册表候选。
  新增 Serverbound Change Game Mode（0x04）解析与权限校验，F3+F4 切换器
  经 `/gamemode` 同一权限路径生效；新增 `TestChangeGameModePacketNetwork` 等。

## 已知限制

> 以下只保留仍未解决、或会改变可观察行为的事项。详细历史分类见
> §3.2–§3.6（C1–C5）；世界生成残差与历史细节见 §2.4。
>
> **复核声明（2026-12-13，HEAD `12b06e8`）**：本节 §3.2–§3.6 是人工归纳，
> 不是“绝对完整缺口清单”。近期已补入统计、主手元数据、移动 flags、
> 资源包、世界边界、音效粒子与 P2 AI/战斗等内容；旧条目可能仍提到这些
> 子项，阅读时应以代码、定向测试和 §2.2.5 的当前快照为准。

### 3.1 审计结论汇总

| 领域 | 当前结论 |
| --- | --- |
| 世界生成 | 纯地形与三组雕刻器当前隔离复跑均为 0。森林 4×4 树方块仍有差异，村庄隔离残差为 2。远区 forceload 边界为 0。128×128 全量历史参考差异为 1.2239%。 |
| 群系 | 65/65 有参数/地物运行时，但全部 `[~]`；逐群系地表/气候/生成表/客户端视觉未完成 |
| 地物 | 204/204 有运行时（旧口径 `[x]` 172、`[~]` 32、`[ ]` 0）；2026-12-10 严格审计 executed 22 / approximate 48 / unverified 134；32 个近似项未逐方块对齐 |
| 结构 | 34/34 有生成路径；2026-12-10 起生产默认放置（此前 `structuresEnabled` 默认 false）；仍无逐方块参考验收 |
| 方块 | 1,166 个注册项/state/碰撞已覆盖；特殊行为按类别部分实现，不能称全部完成 |
| 生物 | 基础类型覆盖较全；完整原版 AI/目标选择/生成配额/装备槽/客户端验证均未完成；0 个敌对生物达到完整逐项验证 |
| 非生物实体 | 主要投射物/载具路径已有；钓鱼浮标基础路径已接入；末影龙火球基础路径已接入；显示实体、鱼钩/鱼群细节、龙息云等仍缺失 |
| 维度 | 主世界/下界/末地全部 `[~]`；没有维度达到完整原版完成标准 |
| 测试/验证 | 2026-12-20 `scripts/test.sh --no-race` 全量通过（server 114.9s / world 3.0s / vanilla 24.5s）；`go test -race -count=1 -timeout=20m ./...` 通过（server 993.7s / world 27.5s / vanilla 311.2s，0 data race）；真实客户端视觉、2 小时稳定性/soak、100 次重连与线上公网仍未验证 |
| 代码标记 | 2026-12-20 HEAD `24be89bd` 快照：71/1305 个 Go 文件含 TODO/未实现/暂不支持标记（非测试 57、测试 14）；表内只列前 15 个非测试文件；未列出的文件为未复核，不等于无缺口 |

### 3.2 C1：数据、存储与协议

- 注册表、方块/物品/食物/堆叠上限由 `tools/genregistries` 从官方数据生成；
  更换 MC 版本必须重新生成，不能只改协议号。
- 非同步世界生成注册表（worldgen/structure 等）的标签不下发，依赖客户端
  本地数据包。
- 区块负载为 gmcs 自定义 v25（v1–v24 可读）：区域文件框架与原版一致，
  负载不是原版 NBT，不能与原版服务器直接互读；`tools/mapconvert` 可转换。
- 聊天校验消息签名/确认窗口与 Mojang 会话公钥 KeySignature；
  `ServerboundChatCommandSigned` 的命令参数签名仍未校验；尚未与真实正版客户端在线对测。
- 玩家数据为自定义 players.json，强杀最坏丢失一个保存周期；
  `playerdata/<uuid>.dat` 镜像已保存属性基础值/修饰符与吸收生命值；
  末影珍珠物品冷却按原版 `ItemCooldowns` 语义不持久化（重连清空）。
- 区块发送已按客户端 Chunk Batch Received 回报速率限制流 worker 每 50 ms
  窗口的区块数（`desiredChunksPerTick`）；区块卸载仍是 5 秒周期扫描而非
  即时；空闲释放依赖阶段定时器。
- Play/Configuration/Login 的 146 个编码函数均已接入实际运行的 oracle，
  服务端完整命令树也由官方客户端解码验证；没有插件 API。
  oracle 验证的是字段布局/解码，不等于所有语义都与真实客户端在线对测。

### 3.3 C2：世界生成

- 2026-12-22 主世界隔离复跑，纯地形与三组雕刻器均为 **0 / 6,291,456**。
  历史主世界密度探针 8×8 为 `0 / 6,291,456`，下界基础地形、末地基础地形和末地
  完整地物+结构各自的 8×8 参考为 `0 / 2,097,152`。
  主世界“基础地形 5,195”是含 `-ore-veins=true` 的旧记录，按
  `-ore-veins=false` 复跑为 0，差异不是含水层。
- 下界完整地物+结构 8×8 为 `399,359 / 2,097,152`；主世界完整 8×8 为
  `26,369 / 6,291,456`（2026-12-07 记录；2026-12-08 语义修正后未复跑）。
  这些不能标记为完成。
  阶段 5 尚未完全对齐：森林 4×4 橡木/白桦原木+树叶 **7,165 / 1,572,864**
  （2026-12-19 B3；全树种 10,378；历史 2026-12-11 全方块 21,505 为旧快照），
  村庄 16 区块隔离参考 **2 / 1,572,864**（174 片段布局全量对齐），新参考
  forceload 边界 **0 / 1,572,864**（历史 1,239 未复现）。这些数字不能标记
  为完成；详见 `docs/VANILLA_DIFF.md`。
- 文档历史中的森林 4 区块窗口 **5,394 / 393,216** 来自已删除的旧参考，
  当前不再引用。
- 树木剩余主要来自 selector 分支、树木成功位置与跨区块 feature 合并顺序；
  fancy oak 单树已按官方树干/树冠对齐，但不能据此宣称整片森林完成。
  geode/iceberg/dripstone/sculk/root system/monster room 等尚未全部单地物
  对拍。末地黑曜石柱的种子布局/柱顶已按官方修正，但完整 128×128 未复跑。
- 结构剩余主要来自结构片段的共享随机流顺序（template/processor/loot 与
  FeaturePoolElement）与逐方块结构家族参考缺失；村庄 bell 位置、174 片段
  布局与隔离 13 处差异已拆分；启用 Beardifier 在隔离参考中使残差从 8,607
  降至 13，但不能据此宣称所有结构对齐。
- 34/34 结构只有生成路径，`[x]` 为 0；没有结构通过完整逐方块参考验收。
- 末地城/折跃门已接入基础拼装；龙死后中心出口传送门、龙蛋与 20 个
  折跃门已生成，龙蛋受击瞬移、末地水晶放置、潜影贝射击/漂浮/受击传送
  已接入；但折跃门外岛联动、末地城递归细节、末影龙完整路径点 AI 与
  水晶光束目标仍为近似。
- 更换 `world_seed` 不会重建已有区块，新旧地形交界会出现接缝。
- 真实客户端区块边界/群系颜色/雾/天气/光照验证未完成；128×128 区块参考
  已于 2026-12-13 完成（16,384 区块、0 缺失），但仍有 1.2239% 差异。

### 3.4 C3：方块、物品、容器与红石

- 生物头颅已覆盖凋灵骷髅常规头、玩家击杀末影龙的 dragon_head 与充能苦力怕
  炸死的僵尸/骷髅/苦力怕/凋灵骷髅/猪灵/玩家；骷髅射死苦力怕的唱片也已覆盖。
  玩家头现携带完整 `minecraft:profile`（名称、UUID、皮肤属性），放置后的
  方块实体 profile 随区块 v23 持久化并在破坏/爆炸掉落还原；头颅立式/墙面
  朝向与支撑移除掉落、`/data` 嵌套 profile 与方块实体字段、容器掉落统一
  拾取延迟已接入；装饰罐图案、营火与合成器爆炸内容物已接入专属掉落路径。
  仍待：非玩家头颅方块实体
  细粒度状态与全部特殊容器爆炸对拍。
- 命令：`/locate structure` 搜索半径由 12 区块扩为 64 区块（1024 格），
  避免村庄等结构稍远即报未找到；`/effect give|clear` 已支持玩家与 `@e` 生物目标；
  `/execute positioned over <world_surface|ocean_floor|motion_blocking|motion_blocking_no_leaves>` 已支持；
  `/execute if items entity` 支持生物装备槽（主手/副手/盔甲/body）与物品名/标签谓词；
  `/execute if items block` 支持容器槽位（`container.N`/数字）读取与物品谓词；
  `/execute if|unless block` 支持方块状态属性子集匹配（如
  `minecraft:lever[facing=east]`）；目标选择器已补
  `gamemode`/`level`（含取反与范围）；`/summon` 已支持 `tnt`/`item`/
  `experience_orb`/`falling_block`/船与矿车/`lightning_bolt`/常见投射物（箭、三叉戟、雪球、蛋、末影珍珠、药水、fireball/wither_skull/wind_charge 等），
  并支持 item 完整组件与简单实体的 Pos/Rotation/Motion/Age/PickupDelay/Value NBT（2026-12-24）；
  非玩家实体跨维度传送与 `/execute as` 非玩家 actor（`@s` 与 `@s[...]` 选项
  实体命令）已接入。仍待：完整命令树参数候选与真实客户端逐参数对测。
- 出生点保护已接入；冒险模式 `mayBuild` 已实现 `can_place_on` / `can_break`
  的方块集合、标签与状态属性（精确/区间）谓词匹配，以及放置时
  `minecraft:block_state` 组件覆盖方块属性（2026-12-22，见
  `internal/item/adventure.go`、`TestAdventureModePlaceBreakComponents`）；
  NBT/嵌套组件谓词负载保守拒绝；`block_entity_data` 放置合并、容器槽位
  组件输出/回写与 `block_state` 组件校验已接入（2026-12-24），仍待完整谓词负载。
- 含水方块状态已支持环境判定、桶取放、waterlogged 状态切换与流体联动
  （作为水源参与水位重算/流向/推动）；流体顶面/水位与流动衰减有回归测试，
  真实客户端水面视觉仍待验证。
- 床已同步 occupied 与实体 Pose 元数据，但完整躺床位置/朝向仍由客户端本地
  交互表现；花盆/蜡烛/漏斗/堆肥桶/铁砧/砂轮/海龟蛋/末地烛/滴水石锥全部状态、
  大滴水叶全部状态已按原版常量精确化；蘑菇/可可豆/甘蔗/竹子沿用原版
  noCollission（无碰撞，仍有形状判定）；楼梯转角与门铰链侧仍是约定实现，
  待真实客户端验证。
- 马/狼/羊驼专用 body 装备槽已接入 Set Equipment（马铠/狼铠/羊驼地毯）；
  挽具与完整骑乘装备渲染仍待；猪鞍与马/骆驼基础骑乘已接入；
  物品自定义名/耐久/铁砧惩罚/附魔之外的组件不随槽位完整同步。
- 漏斗已连接箱子矿车/漏斗矿车/箱子船（快照事务，未逐 tick 对拍）；处理型
  容器只覆盖已实现的发射器/投掷器等方块实体。
- 特殊配方已覆盖装饰罐（无 pattern 组件）、修复/药箭/transmute 配方书显示，并支持切石/纹饰的配方书放置；
  燃料表按 1.21.11 FuelValues 数值维护；配方书“全部解锁”。
- 红石差异：活塞移动动画/收回推动实体已接入，但逐方块形状与真实客户端
  动画仍需对拍；地面/墙式火把、梯子、拉杆/按钮、墙式告示牌、铁轨、
  压力板、常见作物/花/树苗/蘑菇菌类/甘蔗/竹子/仙人掌/双格植物失去支撑
  会立即移除并掉落（`TestFloorTorchDropsWhenSupportRemoved`、
  `TestAttachedBlocksDropWithSupport`、`TestDoublePlantDropsWithSupport`、
  `TestSugarCaneLosesWater`），脚手架已有整链掉落；甘蔗已覆盖同层水源
  移除，可可豆/睡莲已按附着方向/下方方块掉落，西瓜/南瓜附着茎会随果实
  移除恢复；藤蔓按面更新支撑（`TestVineFacesUpdateWithSupport`），
  洞穴藤蔓与大滴水叶/茎的上下支撑链已按反编译补齐
  （`TestCaveVinesDropWhenCeilingRemoved`、`TestBigDripleafChainDropsWhenGroundRemoved`、
  `TestBigDripleafStemsDropWhenLeafRemoved`）；滴水石锥支撑/坠落石钟乳已接入
  （`TestPointedDripstoneStalagmiteDropsWhenSupportRemoved`、
  `TestPointedDripstoneStalactiteFallsWhenSupportRemoved`）；铁砧落地概率损坏已接入
  （`TestFallingAnvilDegradeChanceFormula`）。
  计划刻优先级、65536/tick 预算与按类型键共存/旧类型丢弃已按反编译对齐；
  比较器已读取物品展示框精确 rotation；
  阳光传感器与绊线电源已接入；
  压力板不参与漏斗/发射器读取容器。
- 细雪与喷溅水瓶会熄灭实体着火；含水方块不参与燃烧；环境效果只覆盖
  已实现的 gamerule 子集。

### 3.5 C4：实体、战斗与生物

- 生物寻路已有地表/对角 A*（含门/栅栏门/活板门/青蛙涉水）、3D 洞穴网格、
  水生/飞行 3D A*；2026-12-24 补齐地表真实支撑方块扫描（忽略高草/花等空碰撞
  植物、拒绝栅栏/墙/火把脚部）、空碰撞身体净空与支撑格地形代价（灵魂沙/
  灵魂土/岩浆块）。仍为近似：未逐项对拍原版 WalkNodeEvaluator/FlyNodeEvaluator
  全部代价与特殊方块规则，失败回退仍为直线/随机侧移。
- 生成循环不是完整原版：已加入 per-chunk 密度、类别计时、原版 mobcap 近似、
  模拟距离过滤与下界要塞/海底神殿结构刷怪，但密度/结构包围盒仍为近似，
  结构 `spawn_overrides` 已按官方 jar 数据接入要塞/海底神殿/沼泽小屋/
  掠夺者前哨站，以及远古城市/试炼密室的空列表禁刷（2026-12-22，见
  `internal/server/structure_spawns.go`）；结构包围盒查询按区块 4×4 采样
  近似，真实客户端配额验证仍缺。官方
  `MobCategory`、和平难度清理、模拟距离和距离/随机反弃用已接入；海豚、
  守卫者、村民等仍有生成权重或结构来源近似。下界已加入僵尸猪灵/恶魂/
  烈焰人/岩浆怪/猪灵/疣猪兽/僵尸疣猪兽/猪灵蛮兵/凋灵骷髅与炽足兽；
  下界要塞新增程序化主桥/房间/刷怪笼/下界疣/战利品箱生成器，下界化石使用
  官方模板；堡垒遗迹依赖通用 jigsaw，尚未逐结构验证。
- 特殊 AI 已完成 D4 服务端逐行为对拍（见 docs/AI.md 矩阵）；2026-12-24 补监守者
  EMERGING/SNIFFING/ROARING 与旋风人 INHALING/LONG_JUMPING/SHOOTING Pose、
  风弹散布、猪灵 120 tick 欣赏延迟、幼年避战与蛮兵狩猎。2026-12-22
  已按 1.21.11 反编译对齐末影龙火球（命中不爆炸/不破坏方块，只生成龙息
  云）与龙息云（waitTime 20、半径 3→7、寿命 620 tick、每次 6 点伤害）、
  唤魔者尖牙生命周期（warmup/实体事件 4/`warmupDelay == -8` 伤害/
  0.45 半宽×0.8 高受击盒/激活 22 tick 后移除），滑翔烟花改为生成跟随
  玩家的挂载火箭实体；末影龙水晶治疗改为原版“每 10 tick 有至少一颗
  32 格内水晶合计恢复 1 点”而非按水晶数量叠加；仍为近似：末影龙盘旋路径、
  水晶光束目标（已限制仅 32 格内治疗范围水晶绘制光束）、羊驼/雪傀儡 3D
  射程已对齐（导航代价与完整路径层仍近似）；生物效果中的跳跃提升/水下呼吸
  已参与 AI（`mob_effects.go`）；真实客户端视觉/音效未验证。
- 生物专用装备槽（马铠/狼铠/挽具）已接入；玩家实体同步范围 64/80 格的
  完整动态元数据仍待逐项验证。
  主手、吸收生命/分数的基础元数据已在加入时发送；吸收值变化（获得/移除
  效果、受伤消耗、图腾/死亡重置、到期）现在会向自身与附近观察者同步
  `EntityMetadataPlayerAbsorptionIndex`（`TestPlayerAbsorptionMetadataSync`）。
- 摔落/速度校验已加入小幅连续加速累计与无支撑悬停检测（鞘翅/漂浮/水/蛛网/细雪/缓降/骑乘豁免）。鞘翅已接入
  原版速度迭代轨迹、烟花推进、撞墙伤害、摔落免疫与玩家堆叠落地；活跃客户端
  仍以客户端物理为准，撞地保留保守 kinetic 近似；滑翔烟花已生成跟随玩家的
  挂载火箭实体（2026-12-22，`FireworkAttachedPlayerID`）。
- 三叉戟忠诚/引雷/穿刺/激流已实现，含 throw/return/hit/hit_ground/riptide
  音效与 channeled_lightning 进度；钓鱼基础与钩生物/雨中等待/粒子均已接入，真实客户端逐帧轨迹仍未对拍；
  横扫之刃已实现；弓/弩/三叉戟/进食/格挡/望远镜等使用物品状态已按 20% 移动速度倍率校验；盾牌格挡按原版
  水平 yaw 视线点积（俯仰不参与，正上/正下与背后不可格挡）。
- 下界/末地传送门：2026-12-22 已实现玩家下界传送门 80 tick 进入计时
  （创造模式 0 tick，离开后每 tick 衰减 4，站立不动由 tick 推进）、目标门
  保持源门 axis 朝向、破坏黑曜石框清除相连传送门；搜索半径与坐标 1:8
  缩放已按原版。仍为近似：框架搜索顺序与已存在门出口按门宽相对位点/
  碰撞安全落点、末地出口平台逐项布局；末地出口回主世界使用世界出生点
  与 1.21.11 `ServerLevel.getRespawnData()` 一致。
- 友好/敌对/中立生物的完整交互/AI 明细见 `2.2.3`；非生物实体缺失明细
  见 `2.2.4`。原 `*_MOBS_AUDIT.md`/`NON_MOB_ENTITIES_AUDIT.md` 基线已在
  `030efee` 删除，当前以 TODO 条目和测试为准。

### 3.6 C5：环境、农业与性能

- 作物随机刻已按模拟距离过滤（无玩家时保留测试用的确定性全量路径）；
  踩踏农田只对玩家判定，生物踩踏仍未建模。
- 天气抽样率/雪层预算为近似，无温度随高度修正；天空暴露用有碰撞形状的
  方块近似 MOTION_BLOCKING；细雪/粉雪锅等边角行为未全部覆盖。
- 空闲服务器（无已加入玩家）现在跳过实体/方块实体模拟并取消排队预生成，
  不再反复重新加载已卸载区块；最后一名玩家退出后仍可能有 ≤1 个在途预取
  在 1 秒卸载重试窗口外完成，由下一次空闲扫描回收。代价是无玩家窗口内
  熔炉/酿造台/红石/流体暂停推进（区块已卸载，重新加载后恢复）；与原版
  spawn chunk ticking 的差异已记录（PERFORMANCE 3.70b）。
- 完整区块生成器没有 region worker 与保存 IO 合并：并发上限是
  `internal/world/perf.go` 的 `tuningForLevel` → `GenerationConcurrency`
  （按档位 `min(CPU/2, 3/4/8)`，见 CONFIG_AND_TOOLS.md §1.1.1），不是完整
  region 池；单区块内邻域/基础地形预取并行度随档位与核数伸缩（历史记录
  “最多各 2 worker、3×3 邻域并行 3.64”是当时数值）。i5-10210U 历史约
  394 ms/区块；i7-12700F 实测连续相邻区块
  96–97 ms/区块（见 PERFORMANCE 3.67）。真实客户端流送、2 小时以上 soak、
  内存/句柄回落仍待验证。

## 已完成批次（归档）

已完成工作已移到 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)：本文件不再堆叠历史批次，
只保留待完成、已知限制与验收基线，避免历史记录淹没当前任务。

最近批次（完整索引见归档文件）：

| 编号 | 主题 | 日期 |
| --- | --- | --- |
| 1.89 | 区域效果云等待元数据与寻路支撑/净空/地形代价修正 | 2026-12-24 |
| 1.88 | 末地水晶持久化、告示牌 filtered_messages 全链路保留 | 2026-12-24 |
| 1.87 | 区域云采集、非生物乘客持久化、模板告示牌与分模式寻路代价 | 2026-12-24 |
| 1.86 | AEC 持久化/药水效果、告示牌样式存档与剩余残差对拍 | 2026-12-24 |
| 1.85 | P5 实体数据补全/P3 弩手劫掠兽与 3D 寻路代价接入 | 2026-12-24 |
| 1.84 | 世界生成高度查询复用高度图 | 2026-12-24 |
| 1.83 | 实体流体盒查询批量读取 | 2026-12-24 |
| 1.82 | 命令树/地图 NBT/组件校验/三维寻路代价/钓鱼幸运 | 2026-12-24 |
| 1.81 | P1/P2/P3/P5 剩余边界 | 2026-12-24 |
| 1.80 | 协议头颅/光照/末影龙/AI 残余/特殊爆炸与网络回归 | 2026-12-24 |
| 1.79 | 功能/工程残余：/data prepend/insert、繁殖变体、E1/E2 缓冲与注释清理 | 2026-12-19 |
| 1.78 | 要塞末地传送门框架修正 | 2026-12-13 |
| 1.77 | P2 AI/战斗四项 | 2026-12-13 |
| 1.76 | 音效/粒子二十项 | 2026-12-13 |
| 1.75 | 世界生成二十项 | 2026-12-13 |
| 1.74 | 红石二十项 | 2026-12-13 |
