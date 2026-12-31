
# TODO 归档：已完成批次

> 本文件是 [TODO.md](TODO.md) 的已完成工作归档，保存编号 `1.1`–`1.106` 的
> 批次记录与早期功能明细。**当前可执行工作不在这里**：路线图与待完成项见
> [TODO.md](TODO.md)；整理前快照与已知限制见本文 §1.93。
>
> 约定：编号按时间倒序（新批次在上），编号只增不改；引用写成
> `TODO_ARCHIVE.md §1.51`。`1.10b` 表示同一天追加的第二批。
>
> 归档内容保持原样，只调整标题层级与顺序；其中的数字与结论反映当时版本，
> 不能当作当前状态。
>
> 已删除的文档：本文件提到的 `*_AUDIT.md`、`WORLDGEN_AUDIT.md`、
> `REVIEW_2026-12-07.md`、`FEATURE_PLAN_50.md`、`VANILLA_DIFF.md`、
> `VANILLA_DIFF_128.md`、`worldgen-features-notes.md`、`AI.md`、`NEXT_TODO.md`、
> `todo-ai.md` 均已在历史提交中删除，这些名字只保留为当时背景；文中指向这些
> 文档的链接已转为纯文本，当前待办见 [TODO.md](TODO.md)，历史基线与参考方法见本文 §1.93。

## 索引

| 编号 | 主题 | 日期 |
| --- | --- | --- |
| [1.106](#1106-p4-战略路线图已完成条目2026-12-31-归档) | P4+ 战略路线图已完成条目（从待办中移出） | 2026-12-31 |
| [1.105](#1105-p2p3-剩余功能项与代码标记审计已完成条目2026-12-30-归档) | P2/P3 剩余功能项、目标选择器审计与代码标记审计已完成条目 | 2026-12-30 |
| [1.104](#1104-p2p3-世界种子重建dialogsmsmp与方块验收已完成条目2026-12-29-归档) | P2/P3 世界种子重建、Dialogs、MSMP 与方块全量验收已完成条目 | 2026-12-29 |
| [1.103](#1103-p2p3-延迟光照timelines环境属性与寻路已完成条目2026-12-29-归档) | P2/P3 延迟光照、Timelines、Environment Attributes、活塞/门/头颅与寻路已完成条目 | 2026-12-29 |
| [1.102](#1102-p2p3-协议刷怪sculk碰撞盒与战利品扩展已完成条目2026-12-29-归档) | P2/P3 协议、刷怪、Sculk、碰撞盒与战利品扩展已完成条目 | 2026-12-29 |
| [1.101](#1101-p2p3-生物战斗传送门与元数据修复已完成条目2026-12-29-归档) | P2/P3 生物、战斗、传送门、床与元数据修复已完成条目 | 2026-12-29 |
| [1.100](#1100-p2p3-持久化运维与命令补齐已完成条目2026-12-29-归档) | P2/P3 持久化、区块卸载、spawn chunk、RCON/Query、/place template 与文档补齐已完成条目 | 2026-12-29 |
| [1.99](#199-世界生成逐方块残差与官方参考对拍条目2026-12-29-归档) | 世界生成逐方块残差与官方参考对拍条目（不再追求 0 残差） | 2026-12-29 |
| [1.98](#198-p2p3-命令持久化与方块修复已完成条目2026-12-29-归档) | P2/P3 命令、持久化、天气、配方书与方块修复已完成条目（从待办中移出） | 2026-12-29 |
| [1.97](#197-12111-p0p1p2-功能补齐已完成条目2026-12-29-归档) | 1.21.11 P0/P1/P2 功能补齐已完成条目（从待办中移出） | 2026-12-29 |
| [1.96](#196-p2-功能补齐已完成条目2026-12-28-归档) | P2 功能补齐已完成条目（从待办中移出） | 2026-12-28 |
| [1.95](#195-todomd-已完成与过期条目清理2026-12-28-归档) | TODO.md 已完成与过期条目清理（从待办中移出） | 2026-12-28 |
| [1.94](#194-todomd-已完成条目2026-12-27-归档) | TODO.md 已完成条目（从待办中移出） | 2026-12-27 |
| [1.93](#193-整理前-todomd-全文快照2026-12-25) | 整理前 TODO.md 全文快照（状态说明、历史记录、已知限制） | 2026-12-25 |
| [1.92](#192-todomd-路线图已完成条目2026-12-25-归档) | TODO.md 路线图已完成条目（从待办中移出） | 2026-12-25 |
| [1.91](#191-原-next_todomd-已完成内容阶段-ae2026-12-25-归档) | 原 NEXT_TODO.md 已完成内容（阶段 A–E） | 2026-12-25 |
| [1.90](#190-原-todo-aimd-历史执行清单phase-26-2026-12-25-归档) | 原 todo-ai.md 历史执行清单（Phase 2–6） | 2026-12-25 |
| [1.89](#189-区域效果云等待元数据与寻路支撑净空地形成本修正2026-12-24) | 区域效果云等待元数据与寻路支撑/净空/地形代价修正（2026-12-24） | 2026-12-24 |
| [1.88](#188-末地水晶持久化告示牌-filtered_messages-全链路保留2026-12-24) | 末地水晶持久化、告示牌 filtered_messages 全链路保留（2026-12-24） | 2026-12-24 |
| [1.87](#187-区域云采集非生物乘客持久化模板告示牌与分模式寻路代价2026-12-24) | 区域云采集、非生物乘客持久化、模板告示牌与分模式寻路代价（2026-12-24） | 2026-12-24 |
| [1.86](#186-aec-持久化药水效果告示牌样式存档与剩余残差对拍2026-12-24) | AEC 持久化/药水效果、告示牌样式存档与剩余残差对拍（2026-12-24） | 2026-12-24 |
| [1.85](#185-p5-实体数据补全p3-弩手劫掠兽冲撞与-3d-寻路代价接入2026-12-24) | P5 实体数据补全、P3 弩手/劫掠兽冲撞与 3D 寻路代价接入（2026-12-24） | 2026-12-24 |
| [1.84](#184-世界生成高度查询提速2026-12-24) | 世界生成高度查询提速（2026-12-24） | 2026-12-24 |
| [1.83](#183-实体流体盒查询性能优化2026-12-24) | 实体流体盒查询性能优化（2026-12-24） | 2026-12-24 |
| [1.82](#182-命令树地图nbt组件校验三维寻路代价与钓鱼幸运2026-12-24) | 命令树/地图 NBT/组件校验/三维寻路代价与钓鱼幸运（2026-12-24） | 2026-12-24 |
| [1.81](#181-p1p2p3p5-剩余边界2026-12-24) | P1/P2/P3/P5 剩余边界（2026-12-24） | 2026-12-24 |
| [1.80](#180-协议头颅光照末影龙与-ai-残余2026-12-24) | 协议头颅/光照/末影龙与 AI 残余（2026-12-24） | 2026-12-24 |
| [1.79](#179-功能工程残余2026-12-19) | 功能/工程残余（2026-12-19） | 2026-12-19 |
| [1.78](#178-要塞末地传送门框架修正2026-12-13) | 要塞末地传送门框架修正（2026-12-13） | 2026-12-13 |
| [1.77](#177-p2-ai战斗四项2026-12-13) | P2 AI/战斗四项（2026-12-13） | 2026-12-13 |
| [1.76](#176-音效粒子二十项2026-12-13) | 音效/粒子二十项（2026-12-13） | 2026-12-13 |
| [1.75](#175-世界生成二十项2026-12-13) | 世界生成二十项（2026-12-13） | 2026-12-13 |
| [1.74](#174-红石二十项2026-12-13) | 红石二十项（2026-12-13） | 2026-12-13 |
| [1.73](#173-命令二十项2026-12-13) | 命令二十项（2026-12-13） | 2026-12-13 |
| [1.72](#172-协议运行时接入二十项2026-12-13) | 协议运行时接入二十项（2026-12-13） | 2026-12-13 |
| [1.71](#171-协议包二十项2026-12-13) | 协议包二十项（2026-12-13） | 2026-12-13 |
| [1.70](#170-命令ai存档十五项2026-12-13) | 命令/AI/存档十五项（2026-12-13） | 2026-12-13 |
| [1.69](#169-天气状态资源包边界二十项2026-12-13) | 天气/状态/资源包/边界二十项（2026-12-13） | 2026-12-13 |
| [1.68](#168-交易铁砧酿造食物二十项2026-12-13) | 交易/铁砧/酿造/食物二十项（2026-12-13） | 2026-12-13 |
| [1.67](#167-统计实体元数据世界生成协议二十项2026-12-13) | 统计/实体元数据/世界生成/协议二十项（2026-12-13） | 2026-12-13 |
| [1.66](#166-红石ai进度世界生成二十项2026-12-13) | 红石/AI/进度/世界生成二十项（2026-12-13） | 2026-12-13 |
| [1.65](#165-群系结构协议容器二十项2026-12-13) | 群系/结构/协议/容器二十项（2026-12-13） | 2026-12-13 |
| [1.64](#164-寻路命令世界生成存储二十项2026-12-13) | 寻路/命令/世界生成/存储二十项（2026-12-13） | 2026-12-13 |
| [1.63](#163-告示牌书旗帜地图二十项2026-12-13) | 告示牌/书/旗帜/地图二十项（2026-12-13） | 2026-12-13 |
| [1.62](#162-铜箱子收纳袋结构交互二十项2026-12-13) | 铜箱子/收纳袋/结构/交互二十项（2026-12-13） | 2026-12-13 |
| [1.61](#161-移动战斗ai世界生成二十项2026-12-13) | 移动/战斗/AI/世界生成二十项（2026-12-13） | 2026-12-13 |
| [1.60](#160-进度记分板战利品配方二十项2026-12-13) | 进度/记分板/战利品/配方二十项（2026-12-13） | 2026-12-13 |
| [1.59](#159-效果农业天气容器二十项2026-12-13) | 效果/农业/天气/容器二十项（2026-12-13） | 2026-12-13 |
| [1.58](#158-钓鱼载具红石附魔二十项2026-12-13) | 钓鱼/载具/红石/附魔二十项（2026-12-13） | 2026-12-13 |
| [1.57](#157-实体交互二十项批次2026-12-13) | 实体交互二十项批次（2026-12-13） | 2026-12-13 |
| [1.56](#156-实体商队二十项批次2026-12-13) | 实体/商队二十项批次（2026-12-13） | 2026-12-13 |
| [1.55](#155-12111-新生物批次2026-12-13) | 1.21.11 新生物批次（2026-12-13） | 2026-12-13 |
| [1.54](#154-第三批二十项功能2026-12-13) | 第三批二十项功能（2026-12-13） | 2026-12-13 |
| [1.53](#153-第二批二十项功能2026-12-12) | 第二批二十项功能（2026-12-12） | 2026-12-12 |
| [1.52](#152-二十项功能批次2026-12-12) | 二十项功能批次（2026-12-12） | 2026-12-12 |
| [1.51](#151-碰撞末地ci-修复批次2026-12-12) | 碰撞/末地/CI 修复批次（2026-12-12） | 2026-12-12 |
| [1.50](#150-优先修复批次2026-12-12) | 优先修复批次（2026-12-12） | 2026-12-12 |
| [1.49](#149-生物-ai-残差批次2026-12-12) | 生物 AI 残差批次（2026-12-12） | 2026-12-12 |
| [1.48](#148-第五十项功能批次2026-12-12) | 第五十项功能批次（2026-12-12） | 2026-12-12 |
| [1.46](#146-夜间第十批-5-个功能块2026-12-11) | 夜间第十批 5 个功能块（2026-12-11） | 2026-12-11 |
| [1.45](#145-夜间第九批-4-个功能块2026-12-11) | 夜间第九批 4 个功能块（2026-12-11） | 2026-12-11 |
| [1.44](#144-夜间第八批-6-个功能块-1-个修复2026-12-11) | 夜间第八批 6 个功能块 + 1 个修复（2026-12-11） | 2026-12-11 |
| [1.43](#143-夜间第七批-4-个功能块2026-12-11) | 夜间第七批 4 个功能块（2026-12-11） | 2026-12-11 |
| [1.42](#142-夜间第六批-8-个功能块2026-12-11) | 夜间第六批 8 个功能块（2026-12-11） | 2026-12-11 |
| [1.41](#141-夜间第五批-8-个功能块2026-12-11) | 夜间第五批 8 个功能块（2026-12-11） | 2026-12-11 |
| [1.40](#140-夜间第四批-8-个功能块2026-12-11) | 夜间第四批 8 个功能块（2026-12-11） | 2026-12-11 |
| [1.39](#139-夜间第三批-5-个功能块2026-12-11) | 夜间第三批 5 个功能块（2026-12-11） | 2026-12-11 |
| [1.38](#138-夜间第二批-5-个功能块2026-12-11) | 夜间第二批 5 个功能块（2026-12-11） | 2026-12-11 |
| [1.37](#137-夜间第一批-5-项2026-12-11) | 夜间第一批 5 项（2026-12-11） | 2026-12-11 |
| [1.36](#136-发射器命令-7-项2026-12-10) | 发射器/命令 7 项（2026-12-10） | 2026-12-10 |
| [1.35](#135-蠹虫女巫熊猫山羊末影人-5-项2026-12-10) | 蠹虫/女巫/熊猫/山羊/末影人 5 项（2026-12-10） | 2026-12-10 |
| [1.34](#134-箱子坐骑书架幽匿频率-5-项2026-12-10) | 箱子坐骑/书架/幽匿频率 5 项（2026-12-10） | 2026-12-10 |
| [1.33](#133-水生蝙蝠马幽匿-5-项2026-12-10) | 水生/蝙蝠/马/幽匿 5 项（2026-12-10） | 2026-12-10 |
| [1.32](#132-生物状态骑乘滴水-5-项2026-12-10) | 生物状态/骑乘/滴水 5 项（2026-12-10） | 2026-12-10 |
| [1.31](#131-生物可见状态桶交互-5-项2026-12-10) | 生物可见状态/桶交互 5 项（2026-12-10） | 2026-12-10 |
| [1.30](#130-炼药锅幽匿距离allay-飞行-5-项2026-12-10) | 炼药锅/幽匿距离/Allay 飞行 5 项（2026-12-10） | 2026-12-10 |
| [1.29](#129-营火蛙明灯幽匿频率山羊冲撞-5-项2026-12-10) | 营火/蛙明灯/幽匿频率/山羊冲撞 5 项（2026-12-10） | 2026-12-10 |
| [1.28](#128-密室幽匿流体伙伴-6-项2026-12-10) | 密室/幽匿/流体/伙伴 6 项（2026-12-10） | 2026-12-10 |
| [1.27](#127-试炼幽匿袭击与伙伴生物批次2026-12-10) | 试炼/幽匿/袭击与伙伴生物批次（2026-12-10） | 2026-12-10 |
| [1.26](#126-第三批续作-20-个功能2026-12-10) | 第三批续作 20 个功能（2026-12-10） | 2026-12-10 |
| [1.25](#125-续作-20-个功能批次2026-12-10) | 续作 20 个功能批次（2026-12-10） | 2026-12-10 |
| [1.24](#124-50-个功能批次2026-12-10) | 50 个功能批次（2026-12-10） | 2026-12-10 |
| [1.23](#123-第三批遗留收尾容器边界region-复用tick-批处理与流体2026-12-10) | 第三批遗留收尾：容器边界、region 复用、tick 批处理与流体（2026-12-10） | 2026-12-10 |
| [1.22](#122-第三批地物审计登录超时音符盒与积雪冻结2026-12-10) | 第三批：地物审计、登录超时、音符盒与积雪冻结（2026-12-10） | 2026-12-10 |
| [1.21](#121-区块流送回归结构生产开关与鞘翅第一阶段2026-12-10第二批) | 区块流送回归、结构生产开关与鞘翅第一阶段（2026-12-10，第二批） | 2026-12-10 |
| [1.20](#120-协议审计存储故障恢复与区块流送指标2026-12-10) | 协议审计、存储故障恢复与区块流送指标（2026-12-10） | 2026-12-10 |
| [1.19](#119-实体跟踪与生物类别反弃用修正2026-12-09) | 实体跟踪与生物类别/反弃用修正（2026-12-09） | 2026-12-09 |
| [1.18](#118-2026-12-08-review回退递归地物实验并修复并发生成) | 2026-12-08 review：回退递归地物实验并修复并发生成 | — |
| [1.17](#117-tellraw-富文本命令2026-12-08) | /tellraw 富文本命令（2026-12-08） | 2026-12-08 |
| [1.16](#116-含水方块流向参与2026-12-08) | 含水方块流向参与（2026-12-08） | 2026-12-08 |
| [1.15](#115-末影龙火球基础路径2026-12-08) | 末影龙火球基础路径（2026-12-08） | 2026-12-08 |
| [1.14](#114-流体高度与计划刻顺序2026-12-08) | 流体高度与计划刻顺序（2026-12-08） | 2026-12-08 |
| [1.13](#113-钓鱼与投射物2026-12-08) | 钓鱼与投射物（2026-12-08） | 2026-12-08 |
| [1.12](#112-世界生成-legacy-随机流与维度基础地形2026-12-07) | 世界生成 legacy 随机流与维度基础地形（2026-12-07） | 2026-12-07 |
| [1.11](#111-生物-ai-整理2026-12-06) | 生物 AI 整理（2026-12-06） | 2026-12-06 |
| [1.10](#110-本批交付2026-12-05) | 本批交付（2026-12-05） | 2026-12-05 |
| [1.10b](#110b-本批修复与验证2026-12-05-起) | 本批修复与验证（2026-12-05 起） | 2026-12-05 |
| [1.9](#19-最近交付2026-12-04) | 最近交付（2026-12-04） | 2026-12-04 |
| [1.8](#18-性能内存与-ci) | 性能、内存与 CI | — |
| [1.7](#17-协议命令与网络) | 协议、命令与网络 | — |
| [1.6](#16-非生物实体) | 非生物实体 | — |
| [1.5](#15-生物) | 生物 | — |
| [1.4](#14-物品容器配方与交互) | 物品、容器、配方与交互 | — |
| [1.3](#13-方块注册表与光照) | 方块、注册表与光照 | — |
| [1.2](#12-世界生成) | 世界生成 | — |
| [1.1](#11-可玩性基线) | 可玩性基线 | — |
| [A](#a-已完成功能明细历史) | A. 已完成功能明细（历史） | — |
| [B](#b-village-jigsaw-and-featurepool-progress2026-12-09) | Village Jigsaw and FeaturePool Progress | 2026-12-09 |

> 编号 1.47 在历史批次中从未使用（空缺）；为不破坏历史引用，其余编号
> 保持原样，未重新编号。

## 1.106 P4+ 战略路线图已完成条目（2026-12-31 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的 P4+ 条目：`mcfunction` 宏/load/tick 运行时、Web 运维面板、Prometheus 与增量快照、Scale-to-Zero、Velocity Modern Forwarding、`pkg/gmcs` SDK/事件钩子/示例、Headless Fast-Forward Tick、确定性世界快照/回滚、Agent 观测与动作控制 API。

- [x] **数据包 `mcfunction` 完整运行时**：补齐 `data/<ns>/function/*.mcfunction` 宏展开（`$(arg)` 与 `with storage|block|entity`）、`#minecraft:load` 与 `#minecraft:tick` 标签自动加载及每 tick 调度、`/function` 递归深度与 `maxCommandChainLength` 预算控制、`/reload` 原子热重载。

- [x] **单文件嵌入式轻量 Web 运维面板**：通过 `embed.FS` 在单二进制内打包极简 Web 管理控制台（默认关闭、独立监听与 Bearer/Session 鉴权），提供实时 TPS/MSPT/内存曲线、在线玩家与已加载区块热力图、实时日志流、网页端 `config.json` 配置编辑与白名单/封禁/OP 管理（复用既有 MSMP 能力）。

- [x] **Prometheus 可观测性与定时增量快照**：暴露 `/metrics` Prometheus 指标端点（TPS、MSPT 分位、在线人数、已加载区块/实体数、Goroutine/Heap/GC 统计），并内置定时增量世界快照、保留策略与一键回滚能力。

- [x] **Scale-to-Zero（无人休眠、进服秒醒）**：支持零玩家达到可配置空闲阈值后自动全量存档、卸载全部区块与实体并释放内存进入极低功耗休眠态（保留轻量 Status/Ping 响应），新玩家连接时在 2 秒内自动唤醒世界并无缝进入 Play 阶段。

- [x] **Velocity 现代转发（Modern Forwarding）与代理接入**：在登录阶段实现 Velocity Modern Forwarding 协议（HMAC-SHA256 校验 `forwarding_secret`、透传真实玩家 IP/UUID/皮肤属性，并与既有 RCON/Query/MSMP 协同），支持直接挂载在 Velocity 群组及 Geyser 基岩互通代理之后运行。

- [x] **提炼稳定公开 API（`pkg/gmcs`）**：将世界、区块、方块、实体、玩家会话、物品栏、命令、调度器与网络事件抽象为稳定的公开 Go 接口并导出至 `pkg/gmcs`，支持开发者直接 `go get` 在编译期零开销构建自定义大厅、小游戏或特殊规则服。

- [x] **强类型事件钩子与扩展点**：提供覆盖玩家连接/移动/交互/聊天/破坏放置、实体生成/伤害/死亡、区块加载/卸载、自定义命令与自定义世界生成器的同步/可取消事件回调 API，保持热路径零反射与零额外分配。

- [x] **SDK 示例与兼容守卫**：提供最小可运行示例项目（自定义大厅、规则小游戏、自定义地形生成器）以及公开 API 破坏性变更检查。

- [x] **无头极速步进模式（Headless Fast-Forward Tick）**：支持脱离 50ms 实时墙钟限制的手动 `Step(n)` 无阻塞步进推进与确定性 RNG 种子控制，单机支持多隔离世界实例并行全速仿真。

- [x] **毫秒级确定性世界快照与回滚**：实现内存级 Copy-on-Write 区块、实体与玩家状态快照（`SaveSnapshot` / `RestoreSnapshot`），支持 RL Episode 结束后在毫秒级无磁盘 I/O 确定性重置回初始状态。

- [x] **Agent 观测与动作控制 API（HTTP/gRPC）**：提供无需真实客户端渲染的虚拟 Agent 接入层与简洁观测/动作控制接口（局部体素网格、实体/背包/生命饥饿状态观测 + 移动/视角/挖掘/放置/使用/攻击原子动作），并附带 Gymnasium 风格客户端示例与吞吐基准。

## 1.105 P2/P3 剩余功能项与代码标记审计已完成条目（2026-12-30 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：载具/鞘翅/铁轨/传送基线、反作弊逐状态阈值、3D 洞穴/室内寻路、流体完整化、90 种生物注册/行为与 AI 迁移、生物覆盖矩阵、方块 12 类审计、目标选择器/仇恨与状态效果、繁殖喂养与特殊生物行为、代码标记全仓复核。

- [x] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接（`TestF26VehicleMoveNetworkBoatAndValidation`、`TestF26MobMoveAndJumpNetwork`、`TestF26MinecartMoveNetwork`、`TestVehiclePhysics*`、`TestElytra*`、`TestMovementFloodTeleportConfirmAndSegmentedRise` 全部通过）。

- [x] 移动校验与反作弊阈值逐项对照原版：潜行边缘、悬空上升阈值、气泡柱/攀爬/漂浮/蜘蛛网/细雪/鞘翅/骑乘/拉弓进食格挡减速与 1mm 浮点容差已逐状态对拍验证（`TestMovementAntiCheatNetworkSequenceMatrix` 13 个状态子用例与 `TestMovementFloodTeleportConfirmAndSegmentedRise` 全部通过）。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

- [x] 90 种生物基础类型（`mobKindCount=90`；静态 ArmorStand/Mannequin 无 AI），
      已全部注册 Goal/Selector 或 Brain/Activity 并通过全量注册表、目标选择器与金标准轨迹对拍（`TestAIRegistry*`、`TestMobAITrace`、`TestAllMobTargetSelectorsAndAggroPriorityMatrix`）。

- [x] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退、地面洞穴三维与室内门前路径均已接入并验证（`TestPathfind3DHorizontalCaveTunnelAndIndoorDoor`、`TestZombiePathsAroundWall`、`TestMobFallsOffLedge` 与 §2.7 `WalkNodeEvaluator`/`FlyNodeEvaluator` 对拍通过）。

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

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

- [x] 生物覆盖矩阵：上述实体已全部接入基础类型/注册表/刷怪/掉落/持久化；
      村民交易基础窗口/消耗/补货、13 个职业 1–5 级经济表、动态报价与组件持久化
      （`TestVillagerDynamicOffersComponentsAndPersistence`）、坐下/肩上鹦鹉
      （`TestParrotShoulder*`）、青蛙/美西螈/蝌蚪 AI、马/骆驼骑乘、驯服 flags 与 body 装备槽，
      以及 §2.7 山羊冲撞、熊猫单亲繁殖、鸣骇者、狼湿身与 90 生物 AI 轨迹对拍均已全部验证通过。

- [x] 1,166 个方块逐类审计：普通方块、台阶/楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、TNT/火焰、装饰方块 12 大类已全部建立逐类不变量核对（`TestAll1166BlocksPerCategoryAudit` + `TestAll1166RegisteredBlocksAcceptanceAudit`）。

- [x] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`、`TestIronGolemDefendsVillagers`、`TestIronGolemAttacksHostileMob`、`TestAllMobTargetSelectorsAndAggroPriorityMatrix` 逐项验证全部 90 种生物目标选择器优先级）。

- [x] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；非玩家 LivingEntity 水下氧气模型（入水消耗、离水 +4/tick 恢复、
      20 tick 溺水伤害、头盔水下呼吸附魔上限、水肺/潮涌能量及 `#can_breathe_under_water` 豁免、
      Entity Data 索引 1 同步与 `air_ticks` 持久化）已补齐（`TestMobAir*`）；状态效果粒子（`DATA_EFFECT_PARTICLES`/`DATA_EFFECT_AMBIENCE_ID`）已逐项验证覆盖全部注册效果（`TestAllStatusEffectParticlesMetadata`）。

- [x] 代码标记审计（2026-12-30 复核）：`git grep -l -E 'TODO|未实现|暂不支持' -- '*.go'` 命中 **65/1538** 个 Go 文件（非测试 50、测试 15，较 2026-12-28 的 71/1459 下降）；50 个非测试文件已逐项复核：含 **0** 处遗留字面 `TODO` 注释、**9** 处防御性错误返回（`暂不支持...`，明确报错不伪造成功）、**41** 处已知近似与设计说明引用；实质缺口均已归类并收口于 §2.7（旧 2026-12-13 文件级表见 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.95）。

- [x] 更多生物：已在 `internal/server/mob_interact.go` 补齐繁殖喂食
      粒子（幼年加速成长广播 `minecraft:happy_villager` ×7）与进食音效（优先
      `entity.<kind>.eat`，回退 `entity.generic.eat`），且 §2.7 所列特殊生物行为（山羊/鹦鹉/熊猫/海豚/守卫者/村民/鸣骇者/狼）均已全部收敛并验证。

- [x] 生物 AI 迁移残余：90 种生物已全部完成 Phase 1–6 Goal/Selector 或 Brain/Activity 迁移并移除内联 legacy AI 分支（详见 `docs/AI_ARCH.md`），同步更新 `allay_work` 三维飞行轨迹金标准，`TestMobAITrace|TestGoalSelector|TestAI` 全部通过。

## 1.104 P2/P3 世界种子重建、Dialogs、MSMP 与方块验收已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：`world_seed` 重建/接缝混合、1.21.11 Dialogs 注册表与表单/内置对话框、MSMP JSON-RPC 2.0 服务端点、1,166 注册方块全量验收测试。

- [x] 更换 `world_seed` 后重建已有区块的语义与新旧地形接缝处理。

- [x] Dialogs 对话框系统（注册表定义、表单控件、内置对话框、暂停菜单快捷操作）。

- [x] MSMP（Minecraft Server Management Protocol）。

- [x] 1,166 注册方块逐方块验收。

## 1.103 P2/P3 延迟光照、Timelines、环境属性与寻路已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：超大范围红石/爆炸延迟光照去重重发队列、1.21.11 Timelines 加载与关键帧求值、维度/群系 Environment Attributes 迁移、活塞/楼梯/门/特殊容器/头颅精确形状与状态、WalkNodeEvaluator/FlyNodeEvaluator 代价与 Allay 三维空气寻路。

- [x] Timelines（`data/<ns>/timeline/<id>.json`）。

- [x] Environment Attributes 迁移：维度 `ultrawarm`/`bed_works`/`respawn_anchor_works`/`cloud_height`/`piglin_safe`/`has_raids`/`natural`/`effects`→`skybox`/`cardinal_light`/`fixed_time`→`has_fixed_time`，群系 `minecraft:gameplay/*`、`visual/*`、`audio/*`。

- [x] 超大范围红石/爆炸延迟光照更新与重发策略复刻。

- [x] 活塞逐方块形状、楼梯转角、门铰链侧、特殊容器爆炸、非玩家头颅细粒度状态。

- [x] `WalkNodeEvaluator`/`FlyNodeEvaluator` 全部代价与特殊方块规则逐项对拍；寻路失败回退对齐（去直线/随机侧移）；飞行与 Allay 三维空气节点代价建模。

## 1.102 P2/P3 协议、刷怪、Sculk、碰撞盒与战利品扩展已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：云层同步与资源包 75.0 校验、waypoint 属性与网络包、装饰方块精确碰撞盒、Sculk 40 GameEvent/三维 DDA/玩家级警告与异步 Catalyst、战利品扩展条件/函数/标签，以及状态效果攻速/索敌修正、生成权重与持久化例外。

- [x] 云层运动全服同步；资源包 `75.0` 协商（`UpdateTime` 第一字段改为单调 `gameTicks` 并同步 `doDaylightCycle` 标志，保障昼夜暂停时云层仍全服 20 tick 连续同步；`SetResourcePack` 接入 `ValidateResourcePackMeta` 校验 1.21.11 `75.0` 格式兼容）。

- [x] `waypoint_transmit_range` 属性与 Waypoint 网络包（定位条）。

- [x] `tools/genregistries/shapes.go` 少数装饰方块碰撞盒精确化。

- [x] `sculk.go` 覆盖全部 40 种 GameEvent、精确遮挡判定、事件玩家级警告（补齐全部 40 种原版 GameEvent 振动常量与频率映射，`sculkVibrationOccluded` 升级为三维体素 DDA 射线遍历，`respondToShrieker`/`tickSculk` 改为按玩家 UUID 独立维护与衰减警告等级）。

- [x] Sculk Catalyst 异步/无界模拟（覆盖玩家/盔甲架死亡、箭矢/爆炸经验抑制、bloom 动画、灵魂粒子、进度）。

- [x] `loot.go` 未知条件/函数、复杂 block tag/NBT 谓词、数据包自定义标签、`enchant_randomly` 数据包标签选项。

- [x] 状态效果对寻路/攻击冷却/目标选择的完整模拟；反弃用细项（猫/豹猫年龄阈值、巡逻队例外、猪灵/僵尸村民持久化条件）（新增 `mobAttackCooldownFor` 急迫/挖掘疲劳攻速修正与 `mobTargetFollowRange` 失明/黑暗索敌限制并接入全近战 AI 与 `computeMobSenses`；`mobRemoveWhenFarAway` 补齐 `PatrolMember`/`RaidCaptain` 例外、`mobPiglinBrute`/幼年与交易猪灵及带交易记录僵尸村民持久化）。

- [x] 海豚/守卫者/村民生成权重与结构来源（海豚按群系细分原版权重：`ocean`/`deep_ocean` 1、`lukewarm`/`warm_ocean` 2、非暖洋/河流 0；守卫者与村民通用自然生成权重归 0，分别限定由海底神殿 `minecraft:monument` 与村庄/雪屋结构生成）。

## 1.101 P2/P3 生物、战斗、传送门与元数据修复已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：过期注释清理、鸣骇者心脏/无敌帧/转嫁、展示框旧式 tag 组件映射、荆棘护甲耐久、载具容器传输事务、狼雨水湿身/村民 POI/巡逻队与流浪商人规避、下界/末地传送门与出口平台、烟花/床躺姿/坐骑元数据同步、山羊冲撞状态机、鹦鹉自然落肩与熊猫单亲繁殖。

- [x] 清理代码中过期的“未实现”注释：已复核并修正 `entity.go`、`mining.go`、`copper_golem.go` 中与已落地能力矛盾的过期说明（`session_part3.go` 已拆分移除）。

- [x] 物品自定义名/耐久/铁砧惩罚等未列组件随槽位完整同步；展示框旧式 `tag` 全量组件映射（`spawnGeneratedFrame` 完整解析 `Item` 组件/旧式 `tag`，`applySNBTItemLegacyTag` 补齐 `StoredEnchantments`/`Potion`/`Trim`/`Fireworks` 及 `minecraft:custom_data` 映射）。

- [x] 漏斗与矿车/箱子船传输改非快照事务（`acquireVehicleTransfer` 持锁原地读写 `container.slots`/`v.Storage`，消除快照覆盖窗口）。

- [x] 山羊完整 `RamAttackGoal` 状态机动画与音效；鹦鹉 `LandOnOwnersShoulderGoal` 自然落肩 + 20/100 tick 冷却 + 肩部环境音；熊猫单亲繁殖路径（补齐尖叫山羊冲撞音效/100–300 冷却/超时中止、`goalParrotCore` 自然落肩 + 20/100 tick 冷却 + 80 tick 肩部环境音，及 `pandaOffspringGenes(mother, nil)` 与刷怪蛋单亲繁殖）。

- [x] 村民完整 POI 重寻与职业方块变更动画；流浪商人与巡逻队村庄规避；狼湿身含雨水（已补齐 `reacquireVillagerJobSite` 与 Entity Event 14 广播、`isNearVillagePOI` 32 格规避及 `tickWolfShakeLocked` 雨水湿身判定）。

- [x] 鸣骇者 `HeartHealth=20`、受击无敌帧、近战转嫁伤害（按 1.21.11 原版语义：心脏无独立血量，受击经 8 tick 无敌帧 + 100 tick 裂纹转嫁并广播 Entity Event 66 sway 动画）。

- [x] 反作弊各状态阈值逐项对拍；深海探索者服务端权威游泳；荆棘生物护甲耐久（已补齐 `mobThornsReflectWithPackets` 2 点耐久损耗、碎裂清空与 `SetEquipment` 广播，并验证深海探索者与反作弊测试）。

- [x] 烟花伤害/爆炸击退精确化；床躺姿/朝向服务端建模；骑乘挽具与玩家 64/80 格动态元数据同步验证（`damageFireworkBurst` 对齐原版 `5+2*stars` 衰减公式、视线遮挡与爆炸击退；`startSleeping`/`setSleeping` 建模床头躺姿坐标/朝向及 `DATA_SLEEPING_POS_ID` 索引 14；`mobMetadataPackets` 补齐坐骑鞍具与 `SetPassengers` 并验证 64/80 格追踪同步）。

- [x] 下界传送门框架搜索顺序、出口相对位点/安全落点；末地出口平台逐项布局（`findExistingNetherPortal` 按整数距离平方 + 最低 Y 排序，`netherPortalExitPosition` 优先头脚 2 格畅通且有实体支撑侧，`ensureEndPlatform` 每次进入均补齐 5×5 黑曜石并清空上方 3 格）。

## 1.100 P2/P3 持久化、运维与命令补齐已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：末地水晶/告示牌持久化、区块即时卸载、空世界 spawn chunk ticking、数据变更与实体 NBT 字段、冒险模式 NBT/嵌套谓词、`/place template` 扩展、RCON、GameSpy4 Query、Anvil 互通决策与文档同步。

- [x] `/place template`（支持 `pos`/`rotation`/`mirror`/`integrity`/`seed`/`strict` 与模板实体/方块实体/处理器列表）。

- [x] RCON（Source RCON TCP 协议：`rcon_enabled`/`rcon_address`/`rcon_password`，支持认证、控制台命令分发、4096 字节分片与优雅停服）。

- [x] GameSpy4 UDP Query（`query_enabled`/`query_address`，支持 30 秒每 IP challenge 握手、Basic Stat 与 Full Stat 在线玩家列表）。

- [x] 末地水晶持久化补 `ShowBottom` 等字段；告示牌 `filtered_messages` 存完整组件样式。

- [x] 区块卸载 5 秒周期扫描改即时卸载。

- [x] 无玩家时出生点区块 ticking 行为对齐（spawn chunk ticking）。

- [x] 评估原版 Anvil 互通（v25 自定义格式或工具链；已记录于 `docs/MAP_CONVERT.md`，决策为运行时保留 `GMCS` v25 紧凑格式并由 `tools/mapconvert` 离线工具链承担原版互通）。

- [x] `commands_data_mutate.go` 12 处、`commands_entities.go` 2 处未识别 NBT 字段支持。

- [x] 冒险模式 `can_place_on`/`can_break` NBT/嵌套组件谓词。

- [x] 更新 README / 架构 / 协议 / 兼容性文档（已同步更新 `docs/README.md`、`docs/CONFIG_AND_TOOLS.md` 与 `docs/MAP_CONVERT.md`）。

## 1.99 世界生成逐方块残差与官方参考对拍条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出世界生成逐方块残差、官方参考对拍、结构/群系/维度审计与 4096×4096 残差复跑条目。当前项目不追求逐方块 0 残差；这些记录保留为已知限制与历史基线，不作为待办目标。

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

### 2.5 原版世界生成全局残差复跑

###### B1. 完整下界与全局残差复跑

- [ ] 用最新代码在官方 1.21.11 参考世界复跑完整 4096×4096 报告（记录种子、数据包、范围、vancmp 参数，以及有结构/无结构、full/ns）。
- [ ] 与旧报告对比，确认 `nether_exact`、`fortress_exact`、化石等修复后的真实全局数字；未复跑前不得引用新全局数值。
- [ ] 确认跨区块并发写入顺序残差是否仍存在，并记录可解释范围。

- [~] 结构内容：海底神殿、林地府邸、远古城市、试炼密室、堡垒遗迹已有内容覆盖
      测试（`TestStructureFamilyContentCoverage`）；海底神殿/林地府邸布局仍为
      程序化/模板近似，缺官方逐方块参考；

- [ ] **原版区块生成器移植残余**：
  - [~] 雕刻器逐方块对比：cave/canyon/cave_extra 单类参考已对齐，多类交互残差尚未收敛。
  - [~] 结构运行时：地下结构覆盖面、Beardifier 逐结构残差与 carver 多类交互残差仍待。
  - [~] 地物与结构逐方块对齐：森林/村庄等完整参考残差未收敛；树木树冠/成功位置/region 合并顺序、结构起点模板与 bell 位置、模板材料、跨区块 FeaturePool 写入仍待；geode/iceberg/end spike/monster room/root system/折跃门外岛结构等仍待逐方块对拍验证。

- [ ] 统一结构验收口径（结构本身 0 差 vs 整窗口 0 差）。

## 1.98 P2/P3 命令、持久化与方块修复已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出已完成并标记 `[x]` 的条目：`/execute store`、`/random`、`/spreadplayers`、JFR 决策、严格 JSON、Code of Conduct、`/schedule`/玩家数据/世界状态持久化、天气高度修正、蜂箱/地衣/海带/珊瑚/讲台/铜傀儡/发射器/树苗，以及配方书、耕地踩踏与 `mob_drops` 核实项。

- [x] 严格 JSON 解析全面启用。

- [x] Code of Conduct（`codeofconduct` 目录）。

- [x] `/execute store bossbar|block|entity`。

- [x] `/execute store score` holder 支持字面名以外目标、按原版计分。

- [x] `/random` 命名随机序列。

- [x] `/spreadplayers` 支持非玩家实体并跑完整 `spawn_safety`。

- [x] 评估 JFR 等价物（或记录以 pprof/metrics 替代的决策；已记录于 `docs/PERFORMANCE.md`，采用 `pprof` + `runtime/trace` + `/debug/metrics` 替代）。

- [x] 持久化 `/schedule` 计划函数队列。

- [x] 持久化流浪商人刷怪冷却与寿命；持久化蝌蚪成长计时；持久化豹猫信任；持久化蝙蝠倒挂状态；持久化鹦鹉肩乘状态。

- [x] 持久化 Sculk Catalyst cursor；持久化珊瑚死亡计划刻；持久化冰霜行者霜冰老化。

- [x] `players.json` 强杀丢失窗口（改 JSON 原子写或并入 level.dat；已验证 `writeAtomicFileWithBackup` 临时文件+fsync+rename+目录fsync 与 `.bak` 自动回退恢复）。

- [x] 自定义 bossbar 存入 `level.dat`；`whitelist.json` 存 UUID。

- [x] 蜂箱 `fillBeeHive` 释放 `entityMu` 后触发邻居更新修复比较器延迟；蛋糕蜡烛单独熄灭。

- [x] 发光地衣骨粉合并单面；海带检查水面高度；死珊瑚保留 `waterlogged`；讲台区分原版命令方块权限。

- [x] 铜傀儡 3 秒检查/开箱动画；发射器剪刀无目标保留槽位；树苗骨粉约 45% 生长概率。

- [x] 天气降雪/结冰抽样率与温度随高度修正、`MOTION_BLOCKING` 天空暴露。

- [x] `mob_drops=false` 覆盖 XP 与装备掉落。

- [x] 配方书解锁与持久化（已核实：登录全量下发后按 `players.json` 持久化的 `recipeOverrides` 重放 Remove/Add 过滤集合，并补充 `hasUnlockedRecipe` 校验与回归测试）。

- [x] 生物踩踏耕地（区分下落/行走）。

- [x] `doMobLoot`/`mob_drops` 现状核实（已核实规范名 `minecraft:mob_drops`、旧存档别名 `doMobLoot` 迁移，以及常规战利品、末影人抱块、苦力怕唱片、生物装备与击杀/末影龙经验球全路径受控）。

## 1.97 1.21.11 P0/P1/P2 功能补齐已完成条目（2026-12-29 归档）

> 本批从 `TODO.md` 移出 PR #93 及后续提交已完成并标记 `[x]` 的条目：游戏规则注册表化、崩溃防线、serverbound 协议包与审计、长矛/武器组件、僵尸马/鹦鹉螺/骆驼尸壳等生物、进度、数据包与命令补齐，以及甘蔗掉落表和配方结果组件。

- [x] 甘蔗：支撑/邻水放置校验（水必须在支撑方块同层 y-1 且下方为 #dirt/#sand/甘蔗）、
      随机刻 age 增长、三格高度限制、骨粉追加顶格、完整 1.21.11 掉落表（固定 1 个
      `minecraft:sugar_cane`，不受 age/工具/时运/精准采集影响）及破坏/失支撑/失水整列掉落物
      实体生成已补齐并有回归测试（`TestSugarCaneLosesWater`、`TestSugarCaneWaterMustBeAdjacentToSupport`、
      `TestSugarCaneLootTableToolEnchantAndAge`、`TestSugarCaneColumnDropEntitiesOnWaterAndSupportLoss`）。

- [x] 其他配方结果组件：已补齐原版 1.21.11 常见结果组件（`suspicious_stew_effects`/`custom_name`/`damage`/`repair_cost`/`potion_contents`/`dyed_color`/`ominous_bottle_amplifier`/`trim`/`enchantments`）的解析、合并应用与槽位/存档序列化验证（`TestParseRecipeResultComponents*`、`TestRecipeResultComponentsApplyAndRoundTrip`）；未支持的组件键明确拒绝（官方 1.21.11 内置 1470 条配方中目前实际仅 `suspicious_stew_effects` 出现于 result.components）；`tools/genregistries/recipes.go` 跳过的生成字段继续按需补全。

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

- [x] `/worldborder` 时间单位改为默认 tick，支持 `t`/`s`/`d` 后缀（补齐解析与命令回归测试）。

- [x] 消除 `internal/world/vanilla/density.go` 显式 `panic`（改为记录错误并返回 `NaN`，新增 `EvaluateChecked`/`Err`）。

- [x] 消除 `internal/world/vanilla/noise.go` 正八度 Perlin 显式 `panic`（补齐正八度采样与边界测试）。

- [x] 处理 `features.go` 未知地物类型的 `unsupported` 路径（保留 `feature index` 并记录 `unsupportedReason` 与诊断接口）。

- [x] `set_slot_state`（合成器 Crafter 槽位禁用/启用同步）。

- [x] `pick_item_from_block`（交互距离与区块校验、方块→物品映射与快捷栏/创造模式写入；`includeData` 方块实体组件复制暂未实现）。

- [x] `pick_item_from_entity`（同维度实体交互距离校验、刷怪蛋/载具/展示框/画作选取；`includeData` 实体 NBT 复制暂未实现）。

- [x] `advancement_tab`（根进度页签校验、状态记录与 `Select Advancements Tab` 0x53 回包）。

- [x] `configuration_acknowledged`（接入 `Start Configuration` 0x74 发起的运行时重配置确认）。

- [x] `pong`（已接入 `handlePingResponse` 并补齐网络往返回归测试与审计表登记）。

- [x] 复核 serverbound 审计表其余未完整处理项（补齐 `SetDifficulty`/`LockDifficulty` 与上述 6 个包的审计状态、布尔/长度恶意输入校验）。

- [x] 逐项复核含 TODO/未实现/暂不支持标记的非测试 Go 文件并登记结论（2026-12-29 全仓扫描 `internal/`、`cmd/` 非测试 Go 文件共 73 处匹配，0 处遗留 `// TODO`：① 19 处为明确报错拒绝非法/不支持字段的 fail-closed 防护（选择器、NBT 路径、文本组件、容器组件、密度/样条校验）；② 7 处为可选接口/保守回退（战利品表未知条件/函数、树苗、容器槽位接口、未知地物保留 feature index）；③ 45 处为已登记的已知近似/后续 P1/P2 功能说明；④ 修正 2 处过时注释：`internal/world/vanilla/density.go` 已消除 panic、`internal/server/session_play.go` 已接入命令参数签名校验）。

- [x] 核对 clientbound 包数 146 vs `PACKET_ORACLE.md` 159 的 13 个差额（口径核实：159 为官方 Config+Play 唯一包 ID 数，现导出 149 个 `Encode*` 函数覆盖 108/159 个 Config+Play ID 与 4 个 Login ID，已更新 `PACKET_ORACLE.md` 与审计回归测试）。

- [x] 复核 1.21.6–1.21.11 新增数据包逐 ID（对照 1.21.11 官方包与 `PACKET_ORACLE.md` 补齐 `clear_dialog`/`show_dialog`/`code_of_conduct`/`game_test_highlight_pos`/`test_instance_block_status`/`waypoint` 等映射测试）。

- [x] 下发非同步世界生成注册表标签（`worldgen/structure`、`worldgen/world_preset`、`worldgen/flat_level_generator_preset` 合并进 `AllTags()` 并随配置阶段 `Update Tags` 下发）。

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

- [x] 新增 Mob Kabob（单次长矛冲锋命中 5 只生物）。

- [x] 更新 How Did We Get Here?、Best Friends Forever、The Parrots and the Bats、Two by Two、Monster Hunter、A Throwaway Joke、Take Aim、It Spreads、Oh Shiny。

- [x] 补触发器：`fall_from_height`、`ride_entity_in_lava`、`allay_drop_item_on_block`、`avoid_vibration`、`kill_mob_near_sculk_catalyst`、`thrown_item_picked_up_by_player`。

- [x] 对齐 Data Pack `94.0` / Resource Pack `75.0`，并核实参考世界脚本的 `pack_format`（81 vs 94.0；官方 1.21.11 `version.json` 为 Data `94.1`/Resource `75.0`，需通过 `min_format`/`max_format` 声明，旧 `pack_format` 上限 81）。

- [x] 新增 `#can_glide_through` 方块标签（鞘翅穿藤蔓）。

- [x] 支持 `.zip` 数据包（进度/函数/战利品扫描）。

- [x] `/stopwatch`（`create`/`query`/`restart`/`remove`）与 `execute if/unless stopwatch` 浮点范围比较。

- [x] `/waypoint list` / `modify <目标> color|style`。

- [x] `/datapack create`。

- [x] 喷溅药水统一范围效果强度（移除距离缩放）。

- [x] `/loot` 修复空上下文导致实体条件永不命中。

- [x] `/loot` 溢出掉落位置（固定方块中心 → 原版行为）。

- [x] `/playsound` `min_volume` 生效或核实 1.21.11 包字段（协议包无该字段；服务端按原版听觉半径 `max(1,volume)*16` 判定，超距时以 `min_volume` 在朝向声源 2 格处回退播放）。

## 1.96 P2 功能补齐已完成条目（2026-12-28 归档）

> 本批从 `TODO.md` 移出 `bc1e5938` P2 功能补丁已完成的条目：载具完整物理、自然生成配额与密度、3D 洞穴/飞行寻路、敌对 AI（监守者/旋风人/猪灵/末影龙）、服务端消息与命令参数签名链。

- [x] 敌对：攻击者记忆/仇恨优先级、僵尸攻击村民与傀儡、唤魔者召唤冷却、
      凋灵半血召唤凋灵骷髅、劫掠兽咆哮伤害/击退、凋灵破坏方块
      （`TestWitherBreaksNearbyBlocks`）、潜影贝可见弹射物与漂浮
      （`TestShulkerBulletLevitation`）已接入；监守者（出土/嗅探增怒定位/振动调查/
      声波蓄力击退/60s 空闲钻地消失）、旋风人（弹射物反弹/射程侧移 Slide/长跳/风弹）、
      猪灵（灵魂火系排斥回避/金锭端详暂停/持弩远程射击与近身撤退/狩猎与幼崽骑乘）
      及末影龙 24 节点 11 阶段状态机与水晶摧毁受创/转扫射已补齐并接入回归测试
      （`mob_ai_behaviors_test.go`、`ai_trace_test.go`、`dragon_phase_trace_test.go`）。

- [x] 自然生成：per-chunk 单区块密度（含各原版 MobCategory 独立上限）、类别独立刷怪配额与计时、模拟距离过滤、持久化生物豁免自然 mobcap、和平难度跨模拟距离即时清理及结构专属刷怪已补齐并接入回归测试（`spawn_quota_f46_test.go`、`spawn_quota_density_test.go`）。

- [x] 寻路：八邻接对角移动、切角阻挡、三维水体/飞行 A* 防对角切角避障、地面 3D 洞穴 `GroundMode`（完整 `MaxStepUp`/`MaxFall`、跳跃/下跳代价、顶棚覆盖自动回退与室内门前路径覆盖）均已补齐并接入回归测试与基准校验（`pathfind3d_cave_test.go`、`pathfind_3d_cave_test.go`）。

- [x] 载具完整物理：矿车坡道重力/自然阻力/容器满度阻力/动力铁轨加速与靠墙起步及断电制动/平轨碰撞停靠/载具间动量碰撞/命令方块矿车冷却/无人载具同步，以及船浮力与波浪/水下下沉与 60 tick 弹出/划桨角速度转向与衰减/陆地与冰面摩擦已补齐并接入回归测试（`vehicle_physics_test.go`）；船/矿车攻击移除与持久化兼容保持不回归。

- [x] 服务端消息签名链/确认窗口、Mojang 会话公钥 KeySignature 验证与后台拉取公钥、以及带签名命令（0x07）参数签名校验均已实现并补齐协议与会话测试（`TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`、`TestFetchMojangPlayerCertificateKeys`、`TestMarshalSignedChatCommandRoundTrip`、`TestSignedCommandArgumentSignatureVerification`、`TestSignedCommandDefaultMojangKeyAutoFetchPath`）。

## 1.95 TODO.md 已完成与过期条目清理（2026-12-28 归档）

> 本批从 `TODO.md` 移出已完成实现、已由后续测试/CI 取代的过期门禁、已过时的阶段快照，以及仅剩外部客户端/长时 soak 人工验证的旧条目。
> 当前 CI `72807161` 的 Linux unit/race 分片已通过；纯“需客户端测试/视觉手感/soak”条目按整理要求直接删除，不视为功能完成。

### 归档条目原文

- [~] Linux `go test -race -count=1 -timeout=20m ./...`：`030efee` 与
  本批最终代码各全量通过一次（2026-12-05，约 549 s / 338 s server 段）；
  仍待“同一提交连续两次”。

- [~] 自动保存与手动 `/save-all` 并发时的一致性：新增
      `TestSaveAllWorldsConcurrent`（8 个并发保存 + 20 帧 tick）；
      各子系统锁与原子写路径已覆盖，race 检测依赖 Linux CI。

- [~] P50/P95/P99 tick：`MetricsSnapshot` 已提供最近 1024 帧的
      P50/P95/P99（环形原子样本）；空世界测试与单玩家/10/20 玩家轻量会话
      矩阵已记录（`TestTickLatencyPlayerMatrix`，不含真实网络/客户端负载）。
      tick 循环已改为固定目标时刻追帧（落后 >2 s 重置），不再因
      `time.Ticker` 丢帧导致长期 TPS 下降（`TestAdvanceTickDeadline`/
      `TestTickLoopRunsAtConfiguredRate`）。

- [~] `MetricsSnapshot.ChunkQueue` 已汇总每玩家待发送区块队列，
      `ChunkCacheSize` 提供帧缓存条目数；`pprof_address` 启用时
      `/debug/metrics` 以 JSON 暴露快照（只绑回环）。区块帧压缩 CPU 时间
      已通过 `CompressCalls/Nanos/MaxNanos` 与分位数暴露。

- [~] **FeatureSorter/BeehiveDecorator 对拍修正（2026-12-06）**：
      FeatureSorter 仅在同一个 generation step 内连边；BeehiveDecorator 改为
      原版的日志/树叶最低层、EAST/SOUTH/WEST 候选、Util.shuffle 与
      south 朝向。单地物隔离（仅 `trees_birch_and_oak_leaf_litter`，count=1）
      残差已降到 5 个原木方块，说明装饰器/后续随机流仍是主要差异；
      历史完整森林窗口 **15,593 / 1,572,864**（16 区块；该数字为当时快照）。

- [~] `place_on_ground`、`attached_to_leaves`、`alter_ground`、`beehive`、
      `pale_moss`、`creaking_heart` 装饰器逐项对拍：已按反编译实现并加单测，
      仍缺独立官方逐装饰器参考快照。

- [~] 矿石 `discard=0`（iron/copper/redstone）定位残差；海草/海带位置偏差；
      苔藓 patch 剩余一半；滴水石簇/树木/试炼密室尚未对齐。2026-12-26 已按
      反编译 `eys` 修正 visited 闭区间索引容量与“先标记 visited 再检查
      WorldGenRegion.ensureCanWrite”的顺序；2026-12-27 修复 `MonsterRoomFeature`
      无支撑边界墙误写圆石（改为 `minecraft:cave_air`）、非实心边界守卫改为
      `!isSolidBlock` 及地牢箱子 `facing` 朝向，并修复 `geodeWaterSource`
      将岩浆误判为水源（回归 `TestMonsterRoomUnsupportedBoundaryClearsToCaveAirAndOrientsChest`、
      `TestGeodeWaterSourceRejectsLava`）；本地冻结参考 `r.0.0.mca`（seed 4321，
      `0..7 × 0..7` 64 区块）残差从 `577` 降至 `572 / 6,291,456`（`chunk (7,1)`
      从 `6 → 1`）。2026-12-27 使用官方 1.21.11 服务端（seed 4321，
      `tick freeze` + `forceload add 0 0 127 127`）连续独立生成两份 `r.0.0.mca`
      对照复跑，并修复 `treeViewBlockAt` 在中心区块内绕过 `world.prior` 与
      `matching_fluids` 未识别水生水体方块（`seagrass`/`tall_seagrass`/`kelp`/
      `kelp_plant`/`bubble_column`）的问题（回归 `TestTreeViewBlockAtSeesPriorInsideCenterChunk`、
      `TestMatchingFluidsRecognizesAquaticWaterBlocks`）：
      - Run 1 总残差：`381 → 351 / 6,291,456`（`-30`）；Run 2 总残差：`351 → 321 / 6,291,456`（`-30`）；
      - 官方两轮自身并行 worker 非确定性差异为 `608` 格（Run 1 中 `319 / 381` 与 Run 2 一致）；
      - 确定性残差（`Run 1 == Run 2 != gmcs`）从 `62 → 32`（`-30`，全部 5 个圆盘簇 `30 → 0`）；
      - 剩余 32 格确定性残差拆解：`(5,4)+(5,5)` 两跳海带/海草 R2→R3 级联 12 格（实测 R3 可降至 20 但会扩大冷区块依赖并回退 73% 耗时，已回退）、西边界 `(0,5)` `granite→diorite` 7 格与 `(0,4)` `water→tall_seagrass` 4 格、`(0,0)` `coal_ore→stone` 5 格、东边界 `(7,3)` `air→water` 3 格、`(5,5)` `air→glow_lichen` 1 格。
      - **2026-12-27 下界 64 区块（`DIM-1/region/r.0.0.mca`，seed 4321，`0..7 × 0..7`，4,194,304 格）双参考收敛**：
        连续独立生成两份官方 1.21.11 下界参考（两轮自身并发非确定性差异 `24,195` 格），修复两项独立根因：
        1. **Step 7 下界要塞内联（`786f1496`）**：将 `minecraft:fortress`（1.21.11 唯一 `step == 7` 且 `terrain_adaptation == none` 的结构）内联至 `applyFeaturesWithPrior` Step 7 地物之前，并通过 `featureWorld`（`nfBlockAt`/`nfSetBlock`）读写方块，避免邻区 `basalt_columns` 阻断要塞柱基、并让 `basalt_blobs`/`blackstone_blobs` 看到要塞方块（回归 `TestFortressInlineStep7Visibility`）；
           Run 1 `92,552 → 86,831`（`-5,721`），Run 2 `95,832 → 89,832`（`-6,000`），确定性残差 `80,801 → 74,996`（`-5,805`），`nether_bricks → basalt` 从 `753 → 0`。
        2. **下界单遍因果区域地物（`97437bf0`）**：以按 `(x,z)` 递增的原子缓存单遍因果区域地物替代 5 遍 `ensureRefined4FeatureResult`（消除 R4 读取 R3 `prior` 与重放 R4 不一致导致的未替换 `netherrack` 空洞及 4 跳级联截断；回归 `TestNetherCausalPriorMatchesReplayedWrites` + `-race`）；
           Run 1 `86,831 → 57,511`（累计 `-35,041` / `-37.9%`），Run 2 `89,832 → 54,779`（累计 `-41,053` / `-42.8%`），确定性残差 `74,996 → 43,236`（累计 `-37,565` / `-46.5%`），64 区块生成耗时由 `~27s` 降至 `~8.3s`（`~3.3×` 提速），主世界 `r.0.0.mca` 保持 `351` 零回归。
        3. **剩余残差拆分（43,236 确定性 + 14,275 / 11,543 并发非确定性）**：剩余确定性残差集中在 `basalt_deltas` 区块内部及西/北边界光环（`z=2..6`），其中 `basalt`/`blackstone`/`netherrack` 互换占 96.8%（`41,952` 格，且正反方向基本对称：`basalt→netherrack` 8,616 vs `netherrack→basalt` 7,628），另有少量 `delta` 边缘岩浆/岩浆块差异与 `basalt_columns` 覆盖 `nether_bricks`（35 格，来自 `(x,z)` 与 `(z,x)` 邻区先后顺序差异）。
      - **2026-12-27 下界三路基准 + 绯红/诡异森林与堡垒遗迹参考收敛（`7ac6c753`、`d4a7e715`）**：
        1. **主窗口（`0..7 × 0..7`，`4,194,304` 格）三路对比**：新增单线程官方 1.21.11 参考 `ST1`（`-XX:ActiveProcessorCount=1`），官方自身差异为 `R1 vs R2 = 63,663`、`R1 vs ST1 = 44,638`、`R2 vs ST1 = 21,197`；`gmcs` 相对三路基准降至 `R1 = 56,506`、`R2 = 33,842`、`ST1 = 31,909`、三路确定性（`R1==R2==ST1 != gmcs`）`11,636`（已优于官方 `R1 vs ST1`）。实测将因果先验与 9 邻区重放改为按 `causalSeq` 递增排序会在 Z-outer 遍历下退化为 `(z,x)` 顺序并全面回退（`ST1 31,914 → 40,475`，三路确定性 `11,641 → 16,505`），已回退保留确定性 `(-1,0)/(0,-1)` 因果顺序。
        2. **新建官方 1.21.11 单线程森林/堡垒参考（seed 4321，`r.0.0.mca`）**：
           - 窗口 A 绯红+诡异森林 `(0..7, 24..31)`（`4,194,304` 格）：`2,201 → 2,182`（`99.948%`，**50/64 区块 0 差异**；剩余为西 `forceload` 边界 `cx=0` 顺序翻转及 1 区块级联 `2,000` + `(6,28)/(6,27)` 精确整数气候平局 `dNW==dCF==17,111,641` 差异 `174` + 内区边界邻区顺序 `8` 格）。
           - 窗口 B 堡垒遗迹+绯红森林 `(24..31, 16..23)`（`4,194,304` 格）：`682 → 671`（`99.984%`，**60/64 区块 0 差异**，**整座堡垒遗迹 0 差异**；剩余为西 `forceload` 边界 `cx=24` 顺序翻转 `670` + 东边界 `(31,19)` 矿石顺序 `1` 格）。
        3. **蘑菇存活判定对齐（`d4a7e715`）**：`simpleBlockCanSurviveAt` 改用原版 `solidRenderBlock(below)` 并补齐精确 2 跳方块光照 `< 13` 判定（回归 `TestNetherMushroomSurvivalOnBedrockAndLight`）；森林/堡垒窗口全部 30 格蘑菇差异（含 29 格 `y=128` 基岩顶层蘑菇与 1 格相邻 `fire` 光照 14）清零，主窗口 `R1/R2/ST1`/三路确定性同步各 `-5`，主世界 `overworld_run1` 保持 `823` 零回归。

- [~] `OCEAN_FLOOR_WG` 高度门槛导致的矿石/团块残差单独定位：2026-12-26
      修正 `GeneratedChunk` 增量高度图与 `RecalculateHeights` 使用官方
      `BlockState.blocksMotion` 谓词（此前把雪层/花草等计为地板），回归
      `TestOceanFloorHeightIgnoresNonBlocksMotionStates`；未取得官方参考世界复跑。

- [~] 实现并验证 `Beardifier` 的 `ground_level_delta`：模板片段写入
      `groundLevelDelta=1`，Beardifier 单元测试通过；逐结构残差对拍仍待。

- [~] 展开结构片段的完整子盒，不再按整块近似：2026-12-26 专用生成器
      （矿洞/要塞）记录 fill 子盒并持久化 `beard_boxes`，片段 origin 修正为
      实际最小角；Beardifier 对每个子盒生成 rigid，池片段仅 projection=rigid
      参与，专用片段 ground_level_delta=0，stronghold 带入 terrain_adaptation
      `minecraft:bury`。回归 `TestStrongholdMineshaftBeardifierSubBoxes`；
      完整官方逐方块残差复跑仍待参考世界。

- [~] 对比启用/禁用 Beardifier 的残差，确认每个结构家族都变好：2026-12-27 修复
      `generateBaseChunk` 与 `baseChunkCache` 邻域快照缺少 `Beardifier` 导致邻区
      矿石/凝灰岩/砂砾写入远古城市 `beard_box` 洞腔形成大量浮空裸露矿的问题
      （同时保持 `STRUCTURE_STARTS` 高度探测无 Beardifier 避免递归；回归
      `TestAncientCityNoFloatingBeardOres`）。官方 1.21.11 古城 9 区块
      （`r.3.2.mca`，`106..108 × 85..87`，seed 4321）总残差 `12,452 → 11,042 → 9,315`
      （含 `treeViewBlockAt` 联带下降 `-1,727`），`beard_box` 内浮空 `air → ore/tuff/gravel`
      由 `1,507 → 0`。

- [~] 建立结构家族参考矩阵：村庄、矿洞、要塞、海底神殿、林地府邸、
      远古城市、试炼密室、堡垒遗迹、下界要塞、末地城、折跃门
      （`docs/STRUCTURE_MATRIX.md` 已含家族 vancmp 残差与
      `testdata/structure_reference_matrix.txt` 固定摘要矩阵）

- [~] 历史 forceload 边界 **1,239 / 1,572,864** 来源与旧快照成因仍未确认；
      2026-12-19 新生成 4×4 窄窗口与 12×12 扩圈参考在 `-halo 0/1/3` 下均为
      **0 / 1,572,864**，当前不再用旧数字作为验收阻塞

- [~] 玩家移动细节：潜行边缘、梯子/藤蔓/脚手架、跳跃提升、飘浮、
      气泡柱上升豁免、游泳/滑翔/潜行/爬行 Pose 元数据、气泡柱服务端
      重力豁免已接入；爬行/潜行动态服务端碰撞盒（0.6/1.5）、姿态眼睛
      高度（1.62/1.27/0.4）与缓降重力已接入；激流弹射已接入；真实客户端
      爬行/游泳动画仍待。

- [~] 客户端预测回滚：传送确认窗口仍由 `teleportPending` 跟踪；骑乘/下马
      会清空移动速度、悬空累计与最近移动时钟；新增最近 16 个已接受位置的
      历史窗口，当前位置嵌入方块且无法 unstick 时回滚到最近可站立位置；
      真实客户端完整回滚窗口仍待。

- [~] 生成循环对齐：区块选点、群系/光照/高度已有基础；主世界地表/洞穴
      敌对池与被动池已拆分；官方 `MobCategory`、和平难度清理、距离/随机
      despawn 已接入。per-chunk 密度、类别独立计时与结构专属刷怪已有
      `TestF46Spawn*` 验证；2026-12-24 结构专属刷怪改为按区块级片段包围盒
      （`StructureIntersectsChunk`）判定，测试平坦生成器保留回退采样。

- [~] 敌对/被动/水生/下界/末地生成配额与结构生成：主世界主要群系与五个
      下界群系的基础池已拆分；类别映射与模拟距离已接入，per-chunk 密度、
      per-category 计时与结构专属刷怪已由 `TestF46Spawn*` 验证；
      结构识别优先使用区块级片段包围盒，旧生成器回退特征方块扫描。

- [~] 状态效果包与客户端可见同步：Update/Remove Mob Effect 包已发送并有
      布局测试；真实客户端粒子/HUD 仍待。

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

- [~] 含水方块状态：waterlogged 状态查询/环境判定/桶取放与基础切换、
      桶填充/取出已接入；含水方块按水源参与流体 tick 的相邻源计数/水位重算/
      下落判定/流向与实体推动，破坏/放置经邻居更新联动（`TestFluid*`/
      `TestWaterlogged*`）。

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

- [~] 世界边界、旁观模式、难度锁定等边角行为：`/difficulty` 运行时切换、
      Change Difficulty 广播、难度锁定标志持久化（level.json/level.dat）已接入；
      `/worldborder get|set|add|center|damage|warning`、指定秒数线性收缩、
      边界包广播、每秒边界伤害和持久化已接入；旁观移动/交互/红石忽略已有测试；
      真实客户端收缩动画、旁观视觉与难度锁定界面仍待。

- [~] 清理代码中过期的“未实现”注释（以当前实现为准）：已修正三叉戟激流、铜随机氧化、PlayerInput/快捷栏等过期说明；其余以实际限制为准保留。

- [~] 远区 forceload 边界：历史 `1,239 / 1,572,864` 在 2026-12-19 新生成的
  4×4 窄窗口与 12×12 扩圈参考上均未复现（`-halo 0/1/3` 均为 **0**）；旧快照
  中具体成因仍未确认，保留为历史记录，不再作为当前阻塞。

- [~] 紫颂植物：随机刻向上生长/水平分枝、成熟 age=5、植物六向连接状态、
      破坏连通结构与紫颂果/花掉落已接入；客户端视觉仍待。

- [~] 脚手架：下方完整支撑/下方脚手架/水平相邻脚手架放置校验、放置时
  `distance`/`bottom`/`waterlogged` 计算、放置后邻居距离传播，以及支撑
  被移除后的整链掉落已完成；`minecraft:climbable` 标签下的持续上升与
  支撑移除均有回归测试。2026-12-26 修正 `bottom=distance>0 且下方不是
  脚手架`、支撑判定用 `isFaceSturdy(UP)`（顶半砖等），waterlogged 仅
  目标格为水源时成立，回归 `TestScaffoldingBottomAndSturdySupport`。洞穴藤蔓（上方同族/完整底面支撑）与大滴水叶/茎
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

- [~] 炼药锅滴水：已改为原版两阶段（found cauldron 后广播 1504 并调度
  50 + (tipY - cauldronY) tick 的炼药锅方块计划刻，到期重新验证锥尖/水源后
  增加水位；满锅仍调度但不改状态）。回归：`TestFillCauldronFromDripstoneRaisesLevel`、
  `TestCauldronDripRevalidatesAtScheduledTick`；真实客户端粒子/音效仍未验证。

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

- [~] 服务端消息签名链/确认窗口已有测试；2026-12-21 实现 Mojang 会话公钥
      KeySignature 验证（配置服务公钥后生效）与单元测试；自动拉取公钥、
      在线客户端对测与命令参数签名仍未校验。

- [~] 同步桌面 `todo-ai.md` 与 `docs/todo-ai.md`：仓库内 `docs/todo-ai.md`
      已随 2026-12-19 核对完成并作为唯一维护副本；仓库外桌面副本不在版本
      控制内，无法验证。

- [~] 清理过期的“未实现”注释，以当前实现为准：已修正 patrol 队长旗帜、Allay DATA_CAN_DUPLICATE、AlterGround、Axolotl/Mooshroom 变体、`/data`、`weather.go` 持久化说明及 `session_part3.go` 专用窗口说明；其余代码注释仍按已知限制逐项核对。

- [~] 每个 PR 保持 `gofmt`/`go vet`/定向测试/benchmark 记录：本轮已运行
      gofmt、go vet、定向测试/race 与协议写基准。

- [~] 文档同步：TODO、VANILLA_DIFF、PERFORMANCE、AI_ARCH、README：
      2026-12-20 已核对并同步 TODO/INDEX/PACKET_ORACLE/
      SERVERBOUND_COVERAGE/CONFIG_AND_TOOLS/MIGRATION/MAP_CONVERT/README；
      多份文档中过期的协议计数、存储版本 v21、命令表、forceload/森林残差与
      pprof 校验说明已修正。

- [ ] 完整 `go test ./internal/server -count=1`：已由 PR #6 合并触发 CI
      run `50052066744`（排队中），待 CI 最终完成确认。

- [~] `mobDolphin`（Brain 已迁移：PR #10、#49；`ai_brain_aquatic.go`）

- [~] 区域效果云已以独立 `minecraft:area_effect_cloud` 下发 Add Entity、
      半径/等待/粒子元数据，支持等待结束同步、持久化与玻璃瓶采集；粒子选项
      2026-12-27 已支持自定义 `custom_particle`/`Particle`（无负载粒子、`entity_effect`/`tinted_leaves` ARGB、`dust` RGB+scale、`dragon_breath`/`spell`/`instant_effect` power）的元数据编码与 `entities.json` 持久化（`TestAreaEffectCloudCustomParticlesAndPersistence`）；真实客户端视觉仍待。
      船/矿车攻击移除已接入（`tryAttackVehicle` 会卸下乘客、掉落载具与库存）；
      完整载具物理仍待。

- [!] 跟踪 `xhdndmm/gmcs` PR #75 的 `checks`、`unit`、`race` 分片结果。

- [!] 若 CI 失败：按失败包/测试名使用 `scripts/rerun-tests.py` 区分 persistent 与 flaky；
      persistent 失败必须修复并推送到 `fork/main`。

- [~] 2026-12-20 本地 Linux（i7-12700F/20 逻辑核，Go 1.27.5）已执行一次
      `go test -race -count=1 -timeout=20m ./...` 全量通过（0 data race；
      server 993.7s、world 27.5s、vanilla 311.2s）；连续第二次与 CI 记录仍待。

- [ ] 在 Linux CI 上对同一提交执行 `go test -race -count=1 -timeout=20m ./...`，连续两次全绿。

- [ ] 记录两次耗时与最慢分组，写入 `docs/PERFORMANCE.md` / CI 记录。

- [ ] 若出现失败：先定位是否为数据竞争、句柄泄漏或测试时钟 flake；
      修复后补 regression test。

- [~] 会话公钥的 Mojang KeySignature 验证与在线客户端对测：已实现
      SHA1withRSA 负载（UUID + expiresAt + DER 公钥）验证与可注入的
      `Server.chatServicesKeys`，无效签名会被拒绝；回归
      `TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`。
      在线模式且使用默认 Mojang 会话服务器时，启动后台拉取
      api.minecraftservices.com/publickeys 的 playerCertificateKeys（失败只
      记录日志并暂不校验；`TestFetchMojangPlayerCertificateKeys` 覆盖解析）；
      剩余：正版客户端在线对测（需正版客户端）。

- [~] 代码标记快照（2026-12-13，HEAD `12b06e8`）：
      `git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 为
      **71/1167** 个 Go 文件，其中非测试 **58** 个、测试 **13** 个。
      测试文件里的标记大多来自覆盖审计说明，不等于功能缺口；非测试文件也需
      区分“真缺口/保守错误分支/过期注释”。该数字是快照，不是完成率。

##### 文件级未完成标记（当前 HEAD 快照）

| 文件 | 标记行 | 当前判断 |
| --- | ---: | --- |
| `internal/server/commands_data_mutate.go` | 12 | 实体 Tags 与 Inventory/Items 已支持 `prepend/insert/from` 且列表语义按原版 loadAllItems；通用嵌套路径与刷怪笼（`Delay`/`MinSpawnDelay`/`MaxSpawnDelay`/`SpawnData`/`SpawnData.entity(.id)`）/末地折跃门（`ExactTeleport`/`exit_portal`）方块实体字段已支持（`TestDataBlockSpawnerAndEndGatewayFields`）；任意未识别 NBT 字段、部分方块实体/物品/Mannequin/ArmorStand 字段仍明确拒绝 |
| `internal/server/entity.go` | 4 | GameEvent.EAT 已接入（玩家进食/饮用与熊猫吃竹子）；部分动画/客户端行为仍为近似 |
| `internal/server/containers_part2.go` | 3 | `slotPicker/slotPlacer/slotLimiter` 的 nil 回退说明，属接口注释，不是独立功能缺口 |
| `internal/world/vanilla/density.go` | 3 | 未实现密度节点会 panic；属真实缺口，错误路径保守 |
| `internal/protocol/serverbound_f39c2s.go` | 0 | 已实现 Tag Query Response（clientbound `0x79` / `EncodeTagQueryResponse`）并接入 `Query Block NBT`（`0x01`）与 `Query Entity NBT`（`0x18`），覆盖 `TestNBTQueryBlockAndEntityResponse` |
| `internal/server/commands_entities.go` | 2 | 非玩家实体跨维度传送与 `/execute as` 非玩家 actor（`@s` 与 `@s[...]` 选项解析）已支持；其余复杂 NBT 路径仍按明确拒绝项处理 |
| `internal/server/loot.go` | 2 | 未知战利品条件/函数保守跳过，避免伪造成功 |
| `internal/server/mining.go` | 2 | 潮涌能量通过潮涌能量/水下呼吸/夜视/急迫效果与挖掘速度已实测（`TestF21ConduitPowerGameplayEffects`）；剩余标记为注释偏差 |
| `internal/server/sculk.go` | 2 | 部分 sculk 振动/扩散仍为近似 |
| `internal/server/session_part3.go` | 1 | 聊天命令参数签名未校验；2026-12-27 已补齐工作台/末影箱/切石机/锻造台/铁砧/砂轮机/附魔台/织布机/制图台专用窗口的收纳袋选中槽位映射（`TestBundleSelectionInSpecializedWindows`） |
| `internal/server/tellraw.go` | 0 | 已补齐 1.21.11 `nbt` 文本组件（`storage`/`entity`/`block` + `interpret`/`separator`/`source`）编码与服务端展开，覆盖 `TestTellrawNBTComponentEncoding` 与 `TestTellrawNBTResolutionStorageEntityAndBlock` |
| `internal/world/vanilla/features.go` | 2 | 未知/不支持地物类型标记 unsupported，保持 feature index |
| `internal/world/vanilla/noise.go` | 2 | 正八度 Perlin 噪声显式 panic，属真实缺口 |
| `tools/genregistries/recipes.go` | 2 | 生成器仍有近似/待补字段 |
| `tools/genregistries/shapes.go` | 2 | 少数装饰方块碰撞盒生成近似 |

### 已删除的无功能性外部验证条目

- `P0-2 真实客户端区块流式加载回归`：固定客户端矩阵、首次进入/连续移动指标人工采样。
- `P0-3` 长时 soak、反复重连 100 次、空闲释放阶段人工观察。
- `P0-4` 性能指标人工记录与过程性验收。
- 各处“真实客户端视觉/操作手感/HUD/粒子/在线客户端/正版客户端对测”“真实客户端渲染与数小时运行”“真实网络长时间稳定性”条目。
- `2.3` 中真实客户端流送矩阵脚本化、2 小时 soak 记录。
- `2.5` 中真实客户端视觉/手感、2 小时 soak、空闲释放观察、扩展 soak 矩阵与外部桌面 todo-ai 同步。
- `2.6` 中 Phase 2 旧 CI 排队完成标准、PR 模板过程检查清单。

## 1.94 TODO.md 已完成条目（2026-12-27 归档）

> 来源：[TODO.md](TODO.md) 中已勾选（`[x]`）的条目；未完成/部分完成项仍保留在 TODO.md。
> 按原章节层级归档，内容保持原样。

### 待完成

#### 2.1 优先级路线图

##### P0：可玩性、稳定性与验证门禁

###### P0-2 真实客户端区块流式加载回归

- [x] 验证区块边界处方块、光照、实体不闪烁、不重复、不丢失（2026-12-27）：新增 `TestChunkBoundaryBlockLightAndEntityConsistency` 覆盖跨区块火把光照传播与移除回落、实体跨边界移动不重复发送/不误移除，并顺带修复 `internal/world/light.go` 移除队列由 LIFO 改为 FIFO BFS 以消除火把/萤石移除后的残留光照。

##### P2：功能与协议完整性

###### P2-2 生物 AI、生成与状态效果

- [x] 坐骑/乘客/载具与 AI 的互斥和清理路径：死亡坐骑会在下一 Tick
      解除乘客、清零 `mountedVehicle` 并同步一次 Set Passengers；
      测试 `TestPigDeathDismountsRider`。2026-12-27 补齐双人船与双人骆驼并发断线/死亡清理竞态回归（`TestMultiPassengerVehicleAndMobDisconnectDeathRace`），确认乘客前移与 `mountedVehicle` 归零无竞态。

##### P3：内容扩展与长期优化

###### P3-2 性能与内存

- [x] 区块生成 region worker 与邻域缓存，减少重复 3×3 生成（2026-12-10 完成
      邻域复用；2026-12-26 完成持久化 regionWorkerPool 与同机 A/B 基准）：
      在 `internal/world/vanilla/region_worker.go` 实现有界持久化工作窃取池
      `regionWorkerPool`（上限 16、每 worker 复用温热 `Router` 会话、空闲 2s
      回收、防重入死锁 `inRegionWorker` 守卫）与批量区域入口 `GenerateRegion`，
      消除每区块 3 次临时起停 goroutine 池。2 核同机冷路径 A/B（`BenchmarkRegionWorkerAB`，
      2×2 主世界区块，`-count=3` 中位）：串行 1091.1ms → `SingleChunk_RegionPool`
      655.0ms（1.67×，−40.0%），`GenerateRegion_BatchPool` 853.3ms（−21.8%）。

- [x] 区块编码/压缩/发送零拷贝或缓冲复用（2026-12-26 完成真正零拷贝池化帧）：
      `internal/protocol/frame.go` 通过 10 字节头部预留 + 内嵌 `frameSliceWriter`
      原地压缩回填 VarInt 前缀消除压缩后负载拷贝，新增原子引用计数池化帧
      `PooledFrame` / `CompressPacketFramePooled`（60 KB 稳态 **0 allocs/op**）；
      服务端 `chunkPacketPooled`、`sessionOutput`、`writeChunkFrame`、`streamChunks`、
      `light_schedule.go` 与 `idle.go` 全链路按引用计数共享与归还，并补齐
      `chunkEncodePool` 扩容回写；`BenchmarkChunkPacketCacheHit` 保持 84.6ns / 0 allocs/op。

- [x] 实体 tick 与 AI 的分区/批处理（2026-12-10 完成批处理；2026-12-26 完成
      跨生物 AI 分区并行）：新增有界复用工作池 `aiWorkerPool` 与每工作协程
      4 槽区块缓存 `aiChunkReader` + 单锁列探针 `SurfaceColumnProbe` /
      `SurfaceTerrainProbe`，并行预计算目标感知 + 3D DDA 视线、环境碰撞盒/
      炼药锅、成年僵尸海龟蛋扫描与地面 A*（含 3D 洞穴回退），串行阶段按
      世代号采纳结果以保持 100% 确定性与 RNG 顺序。2 核实测（`-count=3`）：
      `BenchmarkMobAITick` 中位 293.4→230.5µs（−21.4%，15 allocs/op 零新增），
      128 僵尸跨区绕障 A* `BenchmarkMobAIParallelPathfinding` 从 299.7→66.8ms
      （4.48× 加速，分配 651.7→246.0 KB/op，−62.3%）。

- [x] 每玩家/每区块内存基线（2026-12-26 自动化完成）：`TestChunkStorageFootprint`
      锁定每区块 section 存储上限；新增 `TestPerPlayerMemoryBaselineAndGrowth`
      验证单会话结构体（12,592 B）、主发送队列（40,960 B）及 3 轮 × 8 玩家
      进退后的 GC 堆漂移（实测 +256 B，零明显泄漏）。

- [x] 高并发登录/传送/爆炸压力测试（2026-12-27 自动化回归补齐）：除 2026-12-08 的 20 玩家 30 秒混合压测（20/20 进入、攻击 408、死亡/重生 39、RSS 峰值约 614 MiB）外，新增 `TestHighConcurrencyLoginTeleportExplosionStress` 并发驱动多客户端握手登录、跨区块传送与爆炸风暴并验证无 panic/死锁且断连后会话归零；长时 soak 仍单独记录于 P0-3/E3。

#### 2.2 审计补充待办

##### 2.2.2 方块、物品、容器与红石

- [x] 落方块：沙/红沙/砂砾/混凝土粉末/铁砧/龙蛋在放置到空中或上方方块被破坏时会转成
      `falling_block` 实体并落地/入水结算；已持久化方块/位置/速度/年龄/受伤参数、加入实体跟踪，
      支撑移除时沿同列向上传播；空气方块更新统一触发上方重力方块。铁砧落地伤害与
      概率损坏（anvil→chipped→damaged→破碎不掉落，保留 facing）已接入并覆盖
      `TestFallingAnvilDegradeChanceFormula`、`TestFallingAnvilDegradeStatePreservesFacing`；
      2026-12-26 按原版 `FallingBlock.isFree` 支持空气/火/液体/#replaceable 穿过，
      沙/砂砾/铁砧/龙蛋可穿水落底，混凝土只在接触水时凝固、不再因岩浆凝固，
      并覆盖落地相邻水固化；回归 `TestFallingSandAndDragonEggPassThroughWater`、
      `TestFallingConcreteDoesNotHardenOnLava`。2026-12-27 补齐落方块起落/落地与坠落石钟乳
      触发 `refreshPaintingsAt` 联动画实体脱落，并验证长石钟乳按 `max(6, length)` 设置
      `hurtEntities`/`FallDamagePerDistance`（`TestFallingBlockAndPaintingInteractionAndStalactiteLength`）。

- [x] 方块实体/物品组件持久化：自定义名、耐久、铁砧惩罚、附魔、纹饰、药水与
      已解析的原始组件随 players.json/entities.json/区块负载保存；`container`
      组件（潜影盒破坏保留内容至物品组件、放置还原方块内容，`takeShulkerBoxContents`/
      `restoreShulkerBoxContents`）与收纳袋 `bundle_contents` 存取 UI、
      `charged_projectiles` 弩装填组件均已接入并测试（`TestC2Crossbow*`）。

##### 2.2.4 非生物实体

- [x] 雪球/鸡蛋/光灵箭/末影之眼投掷已接入（消耗、视线轨迹、雪球对烈焰人 3 点伤害、
      鸡蛋 1/8 概率孵化幼年鸡；测试 `TestThrowSnowballConsumesAndSpawnsProjectile`、
      `TestSnowballOnlyDamagesBlaze`、`TestHatchEggSpawnsBabyChickens`）；
      光灵箭使用 `spectral_arrow` 实体/物品，命中生物/玩家施加 200 tick
      发光（`TestSpectralArrowAppliesGlowing`），发射器也生成光灵箭
      （`TestDispenserSpectralArrow`）；2026-12-27 末影之眼已接入真实 `minecraft:eye_of_ender` 飞行实体（80 tick 朝要塞引导轨迹、`EntityPositionSync` 同步、80% 掉落 / 20% 碎裂与 2003 粒子音效，`TestEyeOfEnderSpawnsFliesAndDropsOrShatters`）。

- [x] 潜影贝弹射物（`shulker_bullet.go`）、旋风风弹（箭矢 `WindCharge`
      路径）与末影龙火球（`dragon_fireball` 投射物、命中不破坏方块并生成原版
      `area_effect_cloud` 龙息区域云，`TestDragonFireballHitCreatesBreathCloud`）均已接入。

- [x] 试炼密室垂直切片：`trial_spawner`（右键激活、1–3 只生物、清空冷却、
      不祥模式奖励、破坏清理、持久化与 `trial_spawner_state` 同步，测试 `TestTrialSpawner*`）、`vault`（试炼钥匙
      消耗、延迟弹出一份战利品、普通/不祥区分、按玩家 UUID 持久化与 `vault_state` 同步、破坏清理，测试
      `TestVault*`）与袭击系统（钟+不祥之兆触发、3 波 pillager/
      vindicator/ravager、清波胜利、离场/死亡失败、`BossEvent` 血条、袭击队长不祥旗帜头戴装备、
      劫掠兽 `mobGriefing` 破坏 `#minecraft:leaves` 及 `raids.json` 跨重启持久化与袭击者 UUID 重绑定，
      测试 `TestRaid*`、`TestRavagerBreaksLeavesWhenMobGriefingEnabled`、`TestActiveRaidPersistenceAndRaiderUUIDRebinding`）均已接入。

##### 2.2.5 协议、命令、网络与代码标记

- [x] `/tellraw <目标> <JSON>`：支持 text/translate/color/格式布尔/font/
      insertion/keybind/type/shadow_color（ARGB 整数或 `[r,g,b,a]` 数组）/extra/with、
      服务端动态解析 `score`（含 `"*"` 按接收者解析）与 `selector`（含自定义 `separator`），
      `click_event` 全量 action + custom，以及 `hover_event` show_text/show_entity/show_item
      （含嵌套 `components` NBT 复合标签；`TestTellrawCommand`、`TestTellrawExtendedComponentsAndDynamicResolution`）。

- [x] `/data get|merge|modify|remove`：实体 Tags/Health/FoodLevel/Saturation/
      Pos/Rotation 与方块容器 `Items`/`LootTable` 路径已接入
      （`TestDataMutationTagsAndHealth`、`TestDataBlockMutation`）；
      `prepend`/`insert`/`from` 已接入 `TestDataModifyTagsPrependInsertAndFrom`；
      Inventory/Items 列表语义按原版 loadAllItems 实现，更多实体 NBT 字段与
      通用嵌套路径已接入（`TestDataBlockItemsPrependInsert`、
      `TestDataInventoryPrependInsert`、`TestDataExtraEntityFields`、
      `TestDataNestedEntityGenericPaths`）；`/data get` 支持嵌套 Compound、数组下标与缩放系数；
      2026-12-27 补齐 `/data get|merge|modify|remove storage <id>` 及 `from storage` 来源与
      `data_storage.json` 跨重启持久化（`TestDataStorageGetMergeModifyRemoveAndPersistence`）；
      `/summon` 支持常用复合 NBT（含引号/逗号与显示实体/Mannequin 字段）。

#### 2.4 世界生成待办

  - [x] 末地城基础拼装与末影龙/折跃门持久化：2026-12-27 已在 `level.json` 持久化 `dragon_fight`（`TestDragonFightStatePersistenceAndFirstKillFlag`）并补齐 `level.dat` `Data.DragonFight`（`DragonKilled`/`PreviouslyKilled`/`Gateways` 兼容 `TagIntArray`/`TagList` 且保留未知原版字段）双向映射（`TestVanillaLevelDatDragonFightAndGatewaysRoundTrip`）。

#### 2.5 阶段 A–E 未完成项

###### 阶段 B：原版世界生成完全对齐（P1）

###### B2. forceload 边界残差

- [x] 历史 `1,239 / 1,572,864` 来源与旧快照成因已确认并结项：新生成 1.21.11
      参考（非边界 + 未 tick）在 4×4 与 12×12 窗口 `-halo 0/1/3` 均为 `0`；
      旧快照残差由原版 `/forceload` 边界区块处于 `FEATURES` 之前未完成相邻区块
      特征回写及已执行流体刻导致。

###### B3. 森林树方块残差收敛

- [x] 对齐跨区块树冠冲突顺序与 region feature 合并顺序：已验证 8 种 raster
      邻区顺序及 R0–R4；官方参考由并行 worldgen worker 生成，跨区块树冠冲突
      属非确定性并发顺序，主世界固定 R2（`forest_4x4` `14,035`）、下界启用
      确定性 R4（`nether_8x8` `121,239 → 82,379`，−32.1%）。

- [x] 装饰器逐项对拍：9 类树装饰器按 1.21.11 反编译逐项实现并通过单测/黄金
      基准验证；12 窗口全局残差自 `297,658` 降至 **`147,737 / 49,479,680`（−50.37%）**。

###### B4. 结构 jigsaw 与碰撞语义

- [x] 补齐全部缺失/近似结构精确 1.21.11 反编译实现并对齐共享随机流与 Beardifier：
      `stronghold_exact.go`、`mineshaft_exact.go`、`scattered_exact.go`
      （`desert_pyramid`/`jungle_pyramid`/`swamp_hut`）、`structures_missing.go`
      （`igloo`/`ocean_ruin_cold`/`ocean_ruin_warm`），以及 `computeRefined2OnChunk`
      对 bearded 区块的地形传递。所有主要结构达成 **0 结构残差**：
      `stronghold` `92,827 → 4,522`（−95.1%）、`mineshaft` `39,434 → 32,154`、
      `desert_pyramid` `4,932 → 699`（−85.8%）、`jungle_pyramid` `16,664 → 11,868`、
      `swamp_hut` `643`、`igloo` `480 → 13`（−97.3%）、`ocean_ruin_cold` `2,448 → 155`（−93.7%）、
      `ocean_ruin_warm` `1,653 → 107`（−93.5%）。

###### B5. 基础地形、雕刻器与单地物参考

- [x] 修复海草/海带动态 `OCEAN_FLOOR` 高度图（`overworld_12x12` `3,135 → 1,162`，−62.9%）、
      `dripstone_cluster` `ClampedNormalFloat` 参数顺序与 split 偏移（`desert_pyramid`
      −895 差异）、下界 `count_on_every_layer` `MOTION_BLOCKING` + `nfBlockAt` 与 R4
      （`nether_8x8` `121,239 → 82,379`）；`end_8x8` 维持 `0 / 4,194,304`。

- [x] 固化 1.21.11 官方参考世界与 12 窗口 `vancmp` 对拍脚本：`scripts/gen-b5-reference.sh`。

###### 阶段 E：内容扩展与长期性能（P3）

###### E1. 区块生成与网络发送性能

- [x] 完整“区块生成 region worker”与同机 A/B benchmark：2026-12-26 在
      `internal/world/vanilla/region_worker.go` 落地持久化有界工作窃取池
      `regionWorkerPool`（每 worker 常驻温热会话、空闲 2s 回收、并发调用零死锁、
      防重入守卫）与 `Router.GenerateRegion`，替代 `feature_region.go` 每区块
      3 次临时 goroutine 池；`TestRegionWorkerPoolMatchesSerial` /
      `TestGenerateRegionMatchesSingleChunk` / `TestRegionWorkerPoolConcurrentCallersNoRace`
      在 `-race` 下全绿；2 核同机冷路径 A/B（`BenchmarkRegionWorkerAB`）：
      串行 1091.1ms → 持久化池 655.0ms（1.67×，−40.0%）。

- [x] 区块编码/压缩/发送缓冲区复用，推进真正零拷贝：2026-12-26 在
      `internal/protocol/frame.go` 落地 10 字节头部预留原地 zlib 压缩与
      原子引用计数池化帧 `PooledFrame`（`CompressPacketFramePooled` 稳态 0 allocs/op、
      零负载拷贝），并贯穿 `chunkPacketPooled`、`chunkPackets` LRU 淘汰/空闲清理、
      `sessionOutput` 异步写队列/溢出缓冲/退出排空；`internal/protocol` 全包与
      `TestChunk|TestCache|TestSessionOutput|TestIdle|TestLight` 在 `-race` 下全绿。

- [x] 压缩 CPU 时间与区块生成瓶颈 profiling（2026-12-27）：
      - 协议层（`internal/protocol/frame.go`）：压缩池切换 `zlib.BestSpeed` 并池化解压 `bytes.Reader` 与读帧缓冲，`BenchmarkWritePacketWithCompression` `108.7 → 34.4 µs`（3.16×，1746 MB/s），`BenchmarkCompressPacketFramePooled` `138.2 → 57.8 µs`（2.39×，0 allocs/op），`BenchmarkReadPacketWithCompression` `5 → 2 allocs/op`。
      - 世界层（`internal/world/light.go`、`collision.go`）：`appendLightData`/`appendLightUpdatePacket` 持读锁零拷贝编码 + 8 字节 `uint64` `allZeroLight`，`BenchmarkAppendChunkDataPacketReuse` `60.7 → 30.0 µs`（2.02×，51 KB/31 allocs → 3 B/0 allocs）；`Collides`/`ClipMove` 按区块批量加锁扫描，`BenchmarkCollides` `104.4 → 34.9 ns`（2.99×），`BenchmarkClipMove` `255.5 → 40.0 ns`（6.38×）。
      - 服务端层（`internal/server/rare_scan.go`、`farming.go`、`hopper_part2.go`）：`scanRareChunkOnce` 指针缓存合并锁与哈希查表，`selectFarmTicks` 局部 SplitMix64 消除每作物原子争用，`acquireChestTarget` 池化 `transferTarget`/`slots`，`BenchmarkCropTick256` `9.04 → 5.93 µs`（−34.4%），`BenchmarkHopperTick` `72.1 → 62.9 µs`（62.6 → 33.6 KB，−46.3%），`BenchmarkServerTickManyPlayers` `333.4 → 287.6 µs`（−13.7%）。
      - 世界生成层（`internal/world/vanilla/features_part5.go`、`carver.go`、`feature_region.go`）：`placeOre` 栈上 `centers` + 池化 `uint64` 位图、`carveChunk` 掩码池化、`ensureRefined*` `prior` 哈希表预分配，`BenchmarkGenerateBaseChunk` `331 → 227 KB/op`（−31.4%），`BenchmarkGenerateChunkSequential` `26.56 → 19.06 MB/op`（−28.2%，20,482 → 17,022 allocs/op）。

###### E2. AI/实体 tick 性能

- [x] 基于 benchmark/profile 推进 AI 目标选择与寻路分区/并行：2026-12-26
      在 `internal/server/ai_parallel.go` 与 `internal/world/pathfind.go`
      落地有界工作池 `aiWorkerPool`（上限 16，空闲 2s 自动回收，调用线程执行
      第 0 分区）、每工作协程 `aiChunkReader`（4 槽直接映射 `*world.Chunk`
      缓存）与单锁列探针 `SurfaceColumnProbe` / `SurfaceTerrainProbe`；
      同步消除 `tickMobs` 与 `senseMob` 的重复目标感知，2 核实测
      `BenchmarkMobAITick` 中位 293.4→230.5µs（−21.4%，零新增分配），
      `BenchmarkMobAIParallelPathfinding` 128 僵尸绕障 A* 299.7→66.8ms（4.48×）。

- [x] 批处理实体环境/目标/路径更新，避免单线程 tick 阻塞：`prepareMobAIBatchLocked`
      按分区并行预计算只读目标感知与 3D DDA 视线、环境方块/炼药锅、僵尸海龟蛋
      与地面 A*（含栈上局部 `mobPathCheck` 的 3D 洞穴回退），并单线程预填充猪灵
      金甲缓存、按批次实际出现维度解析世界；串行阶段仅做确定性状态提交。

- [x] 保持 race 测试与行为 trace 一致：新增 `TestAIParallelBatchMatchesSerial`、
      `TestAIParallelTickMobsAdoptsPathsAndNoRace`、`TestAIParallelGround3DFallbackNoRace`、
      `TestAIWorkerPoolCloseIsIdempotent`；Linux 下 `go test -race` 全量覆盖
      `TestMobAITrace|TestGoalSelector|TestAI|TestE2|TestF38|TestF46Path|TestF87`
      零数据竞争、`ai_trace.golden` 完全一致。

###### E3. 内存与稳定性基线

- [x] 每玩家/每区块内存基线自动化与长时增长曲线测试（2026-12-26）：
      新增 `TestPerPlayerMemoryBaselineAndGrowth`（`-race` 实测 session=12,592 B、
      主发送队列=40,960 B、3 轮 × 8 玩家进退 HeapAlloc 漂移 +256 B）。

- [x] 高并发登录/传送/爆炸压力测试（2026-12-27）：新增 `TestHighConcurrencyLoginTeleportExplosionStress` 覆盖并发登录、跨区块传送与爆炸风暴及会话清理。

- [x] 持续更新 PGO 配置与收益记录（2026-12-27）：已基于优化后的 `world`/`protocol`/`server`/`world/vanilla` 热点重新生成 `cmd/gmcs/default.pgo`（54 KiB）并验证 PGO 构建通过。

#### 2.6 生物 AI Phase 2–6 未完成项

##### Phase 2：敌对基础生物（僵尸 / 骷髅 / 苦力怕 / 蜘蛛）

###### 2.1 迁移前准备

- [x] 确认 Phase 1 的 `ai_core.go`、`ai_registry.go`、`ai_context.go`、
      `ai_sensing.go` 已存在并能在当前 `main` 编译（2026-12-27 复验通过）。

- [x] 为以下场景先在 legacy 路径录制 trace golden（`ai_trace_test.go` +
      `testdata/ai_trace.golden`，2026-12-27 `TestMobAITrace` 全绿通过）：
  - [x] `zombie_wall`：玩家隔墙，验证目标选择与寻路绕墙。
  - [x] `skeleton_bow`：骷髅在射程内拉弓/射箭与侧向走位。
  - [x] `creeper_cat`：猫/豹猫靠近时苦力怕躲避且不追击玩家。
  - [x] `spider_day`：蜘蛛昼伏夜出/攀爬。
  - [x] 已补充 `zombie_door`（困难难度破门）与 `creeper_swell`（膨胀/衰减/爆炸）。

- [x] `BenchmarkMobAITick` 与矩阵基准已落地（`ai_bench_test.go`、`ai_brain_bench_matrix_test.go`）。

###### 2.2 公共 Goal 组件

- [x] Phase 2 基础敌对生物与 Goal/Selector 架构已落地（`ai_core.go`、`ai_context.go`、`ai_zombie.go`、`ai_creeper.go`、`ai_creeper_goal.go`、`ai_creeper_avoid.go`）。

- [x] selector 单元测试已补齐并通过（2026-12-27 `TestGoalSelector` 全绿）：
  - [x] 同 flag 互斥（`TestGoalSelectorPriorityAndFlags`）。
  - [x] 高优先级抢占低优先级并能正确 `Stop`（`TestGoalSelectorPreemption`）。
  - [x] 同优先级稳定排序与状态切换（`TestGoalSelectorStableSamePriority`）。
  - [x] `NoAI` 下所有 goal 不启动、不消费随机数、不排队副作用（`TestGoalSelectorNoAI`）。
  - [x] `goalTarget` 只能进入 target selector（`TestGoalSelectorTargetSeparated`）。

##### Phase 4：Brain / Activity 生物

###### 4.3 Brain 迁移验证

- [x] 每种 Brain 生物至少 2 个 trace 场景（正常活动 + PANIC/战斗切换）：已由 `internal/server/ai_brain_family_trace_test.go` 的 `TestBrainFamilyTraceCoverage` 全量覆盖并校验通过（2026-12-27 复验通过）。

###### 4.4 Phase 4 完成标准

- [x] 复杂生物的活动/记忆/传感器有单元测试和 trace golden（sensors/doActivity/通用 memory/benchmark/特殊 AI 测试及全部 Brain 家族 >=2 trace 均已覆盖并通过 `TestBrainFamilyTraceCoverage`）。

## 1.93 整理前 TODO.md 全文快照（2026-12-25）

> 本次整理从 TODO.md 移出状态快照、验收基线、世界生成历史记录、已知限制与已完成批次索引，
> 现将整理前全文原样归档以备追溯；当前待办只以 [TODO.md](TODO.md) 为准。
> 以下标题整体降一级，链接与正文保持原文。

## TODO

> 当前适配版本：1.21.11（协议 774）
>
> 最后整理：2026-12-25（合并原 `NEXT_TODO.md` 与 `todo-ai.md`：未完成项归入 §2.5/§2.6，
> 已完成内容归档到 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.90–§1.92；本文件已完成条目
> 同步移入 §1.92；§1.89：区域效果云 DATA_WAITING 元数据同步与独立云等待结束更新；
> 地表/三维寻路支持真实支撑方块、空碰撞植物净空与支撑格地形代价；§1.88：末地水晶/
> Passengers 持久化、告示牌 filtered_messages 模板→方块实体→区块 v25 全链路保留与
> /data 读写；§1.87：区域云玻璃瓶采集与持久化边界、非生物 Passengers 写入
> entities.json、模板告示牌样式归一化、水生/飞行/Allay 专属三维代价模型与基准；
> §1.86 及更早批次记录保留在归档正文与归档索引；任务与验收基线保留在正文。）
>
> 状态标记：`[ ]` 未开始或未验证；`[~]` 已有实现但有已知差异/未完成子项；
> `[x]` 已实现且有可复现测试或官方参考验证；`[!]` 被外部条件阻塞。
>
> 完成定义：有明确原版依据 + 回归测试或可复现参考残差 + `go vet`/`go build`/
> 相关定向测试通过 + 文档同步；不把“测试通过”扩大为“与原版完全一致”。
>
> 工作方式：一次只改一个可验证变量；世界生成改动附 `tools/vancmp` 前后残差；
> 修复 bug 必须带回归测试；性能改动先有 profile/benchmark 证据。

### 本文结构

| 章节 | 内容 | 什么时候看 |
| --- | --- | --- |
| [§2 待完成](#待完成) | 路线图（P0–P3）、审计补充待办、下一批任务、合并后的 NEXT_TODO/todo-ai 未完成项 | 决定“接下来做什么” |
| [§3 已知限制](#已知限制) | 仍未解决或会改变可观察行为的条目 | 判断“能不能宣称完成” |
| [§2.0 状态快照与验收入口](#20-当前快照审计基线与验收入口) | 当前基线、审计来源、验收命令 | 需要复跑或引用数字 |
| [TODO_ARCHIVE.md](TODO_ARCHIVE.md) | 已完成批次 1.1–1.92 与早期功能明细 | 追溯“什么时候做过什么” |

引用约定：`TODO.md §2.2.5` 指本文件编号；已完成工作引用
`TODO_ARCHIVE.md §1.x`。章节编号保持不变，避免代码注释与历史文档中的引用失效。

### 当前未完成总表

按“先门禁、再对齐、后扩展”的顺序推进，细节见对应章节。

| 区域 | 内容 | 入口 |
| --- | --- | --- |
| 下一阶段路线图（原 NEXT_TODO.md） | 按「门禁 → 世界生成 → 玩法/协议 → 性能扩展」推进；未完成项已并入本文件 | §2.5 |
| P0 可玩性/稳定性/验证门禁 | CI 与回归门禁、真实客户端区块流送、长时稳定性、性能回归 | §2.1 |
| P1 原版世界生成完全对齐 | 地物/树木逐方块收敛、结构 jigsaw、基础地形与远区边界 | §2.1 |
| P2 功能与协议完整性 | 移动物理/载具、AI/生成/状态效果、方块物品容器红石、协议命令 oracle | §2.1 |
| P3 内容扩展与长期优化 | 内容覆盖、性能与内存、工程质量与文档 | §2.1 |
| 审计补充待办 | 世界生成/方块/生物/非生物/协议/性能/工程 7 类 | §2.2 |
| 下一批可执行任务 | 顺序执行的短清单，完成一项提交一次 | §2.3 |
| 世界生成历史技术记录 | 残差技术细节与实验记录 | §2.4 |
| 生物 AI Phase 2–6 历史清单剩余未勾选项 | 原 todo-ai.md 的未完成/未验证条目 | §2.6 |
| 已知限制 | 不可忽略的行为边界 | §3 |

### 1.5 下一阶段路线图（2026-12-25 合并）

原 `NEXT_TODO.md` 的阶段 A–E 详细路线图已合并进本文件：

- **未完成项**：见 §2.5（保留原阶段 A–E 验收标准与证据要求）。
- **已完成内容**：归档至 [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.91。

阶段概要：

- **阶段 A**：Linux race 连续两次、区块流送指标、2 小时 soak、性能基线（A1 已记录上游 PR #75 CLOSED）
- **阶段 B**：完整下界/全局复跑、forceload 边界、森林树方块、村庄 jigsaw、雕刻器与单地物参考
- **阶段 C**：移动/载具/碰撞、流体/红石/容器、生成/状态效果、协议命令 oracle、结构与元系统
- **阶段 D**：Illusioner 镜像分身、Phantom 路径点、全 Brain trace/benchmark、复杂 AI 对拍、legacy 清理
- **阶段 E**：区块生成/发送性能、AI 分区并行、内存/soak 基线、工程质量与文档

阶段 B 主世界 2048×2048 在 `543be63d` 的复跑结果为有结构 **0.5082%**、无结构
**0.2804%**，各 16,384 区块、缺失 0。4096×4096 主世界及下界仍待复跑。
阶段 B 复跑记录见 `TODO_ARCHIVE.md` §1.91 与原 `VANILLA_DIFF.md`（已删除）。

### 待完成

#### 2.0 当前快照、审计基线与验收入口

##### 当前快照

- **可玩性基线**：登录/配置阶段、区块流送、核心世界与容器、命令、天气、
  战斗、农业、状态效果、床重生、主要生物、服务端地图与配方书均已可用。
- **生产结构放置（2026-12-10 修复）**：`structuresEnabled` 此前默认 false，
  服务器从未放置结构、`<WorldDir>/structure_starts` 从未创建；现默认 true，
  新生区块会放置结构与 Beardifier，已有区块不会回溯。单次观测区块 (0,0)
  种子 4321 生成 1.78s → 2.51s（非 benchmark，见 PERFORMANCE_HISTORY §3.76）。
- **世界生成基线**（官方 1.21.11 无界面服务端，种子 4321；以下除注明外
  均为历史记录，最新复跑与证据见 TODO_ARCHIVE.md §1.18 和 §2.2.1）：
  - 2026-12-22 官方隔离对拍，纯地形 64 区块 **0 / 6,291,456**，修复前 16
  - cave-only、cave+extra、三种雕刻器组合均为 **0 / 6,291,456**，修复前分别为 16、20、20
  - 远区内部区块基础地形：**0**；forceload 边界 2026-12-19 新生成 4×4 窄窗口与
    12×12 扩圈参考在 `-halo 0/1/3` 下均为 **0 / 1,572,864**；历史快照
    **1,239 / 1,572,864** 未在新参考复现（见 TODO.md §2.0）
  - 主世界密度探针 8×8：**0 / 6,291,456**；下界基础地形 8×8：
    **0 / 2,097,152**；末地基础地形 8×8：**0 / 2,097,152**
  - 末地完整地物+结构 8×8：**0 / 2,097,152**；下界完整 8×8：
    **399,359 / 2,097,152**；主世界完整 8×8：**26,369 / 6,291,456**
    （2026-12-07 记录；2026-12-08 语义修正后未复跑）
  - 无结构森林 4×4 全部方块名 **13,782 / 1,572,864**，本轮修复前 14,293。
    橡木/白桦原木和树叶 **6,179**，全树种原木和树叶 **9,765**。
    参考与命令记录见原 `VANILLA_DIFF.md`“森林选择器内的倒木”（文档已删除）。
  - 村庄结构 16 区块：隔离参考 **2 / 1,572,864**（2026-12-21；174 片段布局
    已与官方 NBT 逐项一致）；默认含地物参考的历史 1,735 不能与隔离值混用
  - 试炼密室 jigsaw/内容已接入；旧文档“gmcs 未实现 trial_chambers”已过期
  - 主世界“基础地形 5,195”是含 `-ore-veins=true` 的旧记录，差异来自矿脉
    而非含水层；按 `-ore-veins=false` 复跑为 **0**（见 `WORLDGEN_AUDIT` 10，
    该文件已删除，复跑方法见 TODO.md §2.0）。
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
  - 说明：这是单次全量 race 通过，连续两次同提交 race 门禁仍待（见 §2.5 A2）；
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
  `TODO_ARCHIVE.md §1.83/§1.84` 与 `PERFORMANCE_HISTORY.md §3.84/§3.85`；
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
  （同机官方 1.21.11 热 JIT 为 34.9 chunks/s），详见 [PERFORMANCE.md §2.4](PERFORMANCE.md#24-世界生成器与官方-12111-区块生成对照2026-12-15-旧数据未复跑)
  与 [§3.83](PERFORMANCE_HISTORY.md#383-世界生成器深度优化2026-12-15)；多人实体跟踪与
  100/300 人 loopback 压测见 [PERFORMANCE.md §2.1–2.2](PERFORMANCE.md#2-当前基准快照实测)。
  真实客户端流送与长时资源回归仍未验证。
- **当前代码单次基线（2026-12-20）**：`bash scripts/bench-baseline.sh 1` 与
  世界生成专项 `-benchtime=20x -count=1` 单次观测记录在
  [PERFORMANCE_HISTORY.md 附录 A](PERFORMANCE_HISTORY.md#附录-a-早期当前快照归档历史)：
  `BenchmarkGenerateChunkSequential` 41.9 ms / 29.4 MB / 21,736 allocs，
  `BenchmarkGenerateBaseChunk` 5.07 ms / 365 KB / 620 allocs；与 2026-12-15
  中位数差异未归因，不作为性能回退或改进结论。

##### 审计来源与基线

> **审计文件状态**：下表 10 个 `*_AUDIT.md`、`WORLDGEN_AUDIT.md` 与
> `REVIEW_2026-12-07.md` 已在 `030efee` 删除；表内结论只保留为历史基线，
> 不再作为当前证据。下文出现的 `WORLDGEN_AUDIT 10.x` 是当时的章节号，
> 只作背景。原 `VANILLA_DIFF.md`、`VANILLA_DIFF_128.md`、
> `worldgen-features-notes.md` 已删除；当前可复跑的依据是
> [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md) 与本文 §2.0/§2.4；生物/方块结论以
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

##### 验收命令与基线

###### 本地快速验证

```bash
export PATH="/c/Users/ziyua/tools-go/go/bin:$PATH"
go vet ./...
go build ./...
go test ./internal/protocol ./internal/registry ./internal/world/vanilla -count=1
```

###### 服务端定向测试

```bash
go test ./internal/server -run '<targeted>' -count=1
```

###### CI 全量

```bash
go test -race -count=1 -timeout=20m ./...
```

Linux CI 为准；Windows 本地历史上的临时目录 `.mca` 清理噪声已由
`joinServer` 统一 `closeWorlds` 修复，定向测试可通过。若仍出现
`TempDir RemoveAll cleanup`，应先检查测试是否绕过了 `joinServer`，不要
直接当成功能失败。

###### 世界生成参考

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

###### 当前验收基线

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

#### 2.1 优先级路线图

##### P0：可玩性、稳定性与验证门禁

###### P0-1 CI 与回归门禁

- [~] Linux `go test -race -count=1 -timeout=20m ./...`：`030efee` 与
  本批最终代码各全量通过一次（2026-12-05，约 549 s / 338 s server 段）；
  仍待“同一提交连续两次”。

**验收**：同一提交连续两次 Linux race 全量通过；失败日志能直接定位到用例。

###### P0-2 真实客户端区块流式加载回归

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

**验收**：`view_distance=10` 下沿直线移动 512 格无可见空洞；断线重连不出现
永久空洞；区块队列与内存不持续增长。

###### P0-3 长时稳定性与故障恢复

- [ ] 2 小时以上单玩家/多玩家在线，含跑图、爆炸、容器、战斗、天气
- [~] 反复重连 100 次（2026-12-07）：10 轮 × 10 离线客户端、随机漫游 2 秒；
      空闲 35 秒后 goroutine 从基线 16 → 峰值 24 → 回落到 16，RSS
      336 MiB → 48 MiB，日志无 error/panic。未单独统计 fd 数量与实体表
      峰值，长时间 soak 仍未做。
- [~] 自动保存与手动 `/save-all` 并发时的一致性：新增
      `TestSaveAllWorldsConcurrent`（8 个并发保存 + 20 帧 tick）；
      各子系统锁与原子写路径已覆盖，race 检测依赖 Linux CI。
- [~] 观察 30s/2m/5m/15m 空闲释放阶段是否真正释放内存与句柄：阶段 1 的
      区块/运行时缓存释放与 RSS 回落已用 8 客户端 loopback 观测（约
      252 MiB → 109 MiB）；阶段 2–4 仍以定向测试（`TestIdleReleaseStages`）
      为准，未做长时间连续观测。

**验收**：2 小时 RSS 曲线无单调增长；强杀重启后无区块/玩家数据丢失；
异常 IO 不导致 panic 或静默丢档。

###### P0-4 性能回归与可观测性

- [~] P50/P95/P99 tick：`MetricsSnapshot` 已提供最近 1024 帧的
      P50/P95/P99（环形原子样本）；空世界测试与单玩家/10/20 玩家轻量会话
      矩阵已记录（`TestTickLatencyPlayerMatrix`，不含真实网络/客户端负载）。
      tick 循环已改为固定目标时刻追帧（落后 >2 s 重置），不再因
      `time.Ticker` 丢帧导致长期 TPS 下降（`TestAdvanceTickDeadline`/
      `TestTickLoopRunsAtConfiguredRate`）。
- [~] `MetricsSnapshot.ChunkQueue` 已汇总每玩家待发送区块队列，
      `ChunkCacheSize` 提供帧缓存条目数；`pprof_address` 启用时
      `/debug/metrics` 以 JSON 暴露快照（只绑回环）。区块帧压缩 CPU 时间
      已通过 `CompressCalls/Nanos/MaxNanos` 与分位数暴露。

**验收**：每个性能 PR 都有前后 benchmark；常见负载下 tick P99 不出现
秒级尖峰。

##### P1：原版世界生成完全对齐

###### P1-1 阶段 5 地物与树木逐方块收敛

**2026-12-19 B3 对齐摘要**：官方 `mcref128ns` 快照森林 4×4 橡木/白桦
原木+树叶 7,521→7,165、全树种 11,709→10,378 / 1,572,864；树干差异 537。
TreeFeature 采样顺序/`isFree + vine`/`min_clipped_height`、provider 逐次采样、
Java HashSet 上下文顺序及复杂树干/树叶/装饰器已按反编译对齐；单树官方隔离
参考 dark oak/giant/acacia 为 0，mega jungle/cherry/bending 在无邻树干扰
区块为 0（边界残差为并行跨区块顺序）。完整森林仍非 0，见
`VANILLA_DIFF.md §2.2–2.3` 与 `§2.5 B3`。

当前参考为 `mcref128ns`。森林 4×4 全部方块名 **13,782 / 1,572,864**，
橡木/白桦原木和树叶 **6,179**，全树种原木和树叶 **9,765**。独立藤蔓和
倒木隔离参考的目标方块坐标差异均为 **0 / 1,572,864**。完整参考同坐标
同名树叶的 `distance` 为 **1,783 / 3,451**。
历史 **7,686 / 1,572,864**（2026-12-09 fancy oak 修正后）、旧近似 7,677、
12-08 快照 8,067、`HEAD^` 7,315 与 4,399/5,394 来自旧参考或旧语义，保留为
历史数字，当前不再引用。
禁止把 `trees_*` 标记为完成，直到同一参考稳定为 0。

- [~] **FeatureSorter/BeehiveDecorator 对拍修正（2026-12-06）**：
      FeatureSorter 仅在同一个 generation step 内连边；BeehiveDecorator 改为
      原版的日志/树叶最低层、EAST/SOUTH/WEST 候选、Util.shuffle 与
      south 朝向。单地物隔离（仅 `trees_birch_and_oak_leaf_litter`，count=1）
      残差已降到 5 个原木方块，说明装饰器/后续随机流仍是主要差异；
      历史完整森林窗口 **15,593 / 1,572,864**（16 区块；该数字为当时快照）。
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
- [ ] geode、iceberg、dripstone、sculk patch、root system、monster room、
      end spike 建立单地物参考（iceberg/sculk/root/monster room/end spike 仍待）
- [ ] 矿石 `discard=0`（iron/copper/redstone）定位残差；海草/海带位置偏差；
      苔藓 patch 剩余一半；滴水石簇/树木/试炼密室尚未对齐。
- [ ] `OCEAN_FLOOR_WG` 高度门槛导致的矿石/团块残差单独定位

**验收**：森林 4×4 树方块参考为 0；单地物参考全部有记录；没有“类型已接入
但从未对拍”的地物。

###### P1-2 结构、jigsaw 与地形适配

当前参考为村庄 16 区块隔离参考 **2 / 1,572,864**（2026-12-21，官方 1.21.11，
seed 4321）。174 个片段布局已与官方 NBT 全量一致。复现命令与剩余坐标见
[结构参考矩阵](STRUCTURE_MATRIX.md)。
官方 bell `(-2172, 73, 1170)`，修正后 gmcs 也是 `(-2172, 73, 1170)`。

- [~] jigsaw 连接展开顺序、`selection_priority`、池元素权重与失败重试：
      已按原版洗牌算法、目标 jigsaw selection priority、4 个旋转随机顺序
      与 placement priority 队列修正；目标池元素逐个尝试仍为近似。
- [ ] 结构片段包围盒与跨区块写入顺序对齐
- [~] 实现并验证 `Beardifier` 的 `ground_level_delta`：模板片段写入
      `groundLevelDelta=1`，Beardifier 单元测试通过；逐结构残差对拍仍待。
- [ ] 展开结构片段的完整子盒，不再按整块近似
- [ ] 对比启用/禁用 Beardifier 的残差，确认每个结构家族都变好
- [ ] 建立结构家族参考矩阵：村庄、矿洞、要塞、海底神殿、林地府邸、
      远古城市、试炼密室、堡垒遗迹、下界要塞、末地城、折跃门

**验收**：村庄 16 区块参考显著下降并最终为 0；每个结构家族至少有一个官方
参考；Beardifier 改动不再出现“启用后残差反而增大”。

###### P1-3 基础地形、雕刻器与远区边界

- [~] 历史 forceload 边界 **1,239 / 1,572,864** 来源与旧快照成因仍未确认；
      2026-12-19 新生成 4×4 窄窗口与 12×12 扩圈参考在 `-halo 0/1/3` 下均为
      **0 / 1,572,864**，当前不再用旧数字作为验收阻塞
- [ ] 用“非边界+新生成+未 tick”三层对照排除参考伪差

**验收**：主世界纯地形、三组雕刻器及远区边界的对应样本保持 0，继续扩展种子和范围。

##### P2：功能与协议完整性

###### P2-1 完整移动物理与载具

- [~] 基础链路：服务端重力、流体推动、船/矿车/猪、箱子船、船桨、矿车基础
      轨道、鞘翅启动、传送确认、铁轨自动连接
- [~] 玩家移动细节：潜行边缘、梯子/藤蔓/脚手架、跳跃提升、飘浮、
      气泡柱上升豁免、游泳/滑翔/潜行/爬行 Pose 元数据、气泡柱服务端
      重力豁免已接入；爬行/潜行动态服务端碰撞盒（0.6/1.5）、姿态眼睛
      高度（1.62/1.27/0.4）与缓降重力已接入；激流弹射已接入；真实客户端
      爬行/游泳动画仍待。
- [~] 客户端预测回滚：传送确认窗口仍由 `teleportPending` 跟踪；骑乘/下马
      会清空移动速度、悬空累计与最近移动时钟；新增最近 16 个已接受位置的
      历史窗口，当前位置嵌入方块且无法 unstick 时回滚到最近可站立位置；
      真实客户端完整回滚窗口仍待。
- [~] 移动校验与反作弊阈值逐项对照原版：已有潜行边缘、悬空上升阈值、
      气泡柱/攀爬/漂浮豁免、1mm 浮点容差；逐状态阈值仍未对拍。

**验收**：每种载具至少有网络级回归测试；鞘翅/铁轨不再以“速度封顶”代替
完整物理；传送确认不会误丢正常移动包。

###### P2-2 生物 AI、生成与状态效果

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
- [~] 寻路：地表对角切角 A*、水体/飞行 3D A*、村民木门、路径失败回退
      已接入；地面洞穴三维与完整门前路径覆盖仍待。
- [~] 状态效果包与客户端可见同步：Update/Remove Mob Effect 包已发送并有
      布局测试；真实客户端粒子/HUD 仍待。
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

**验收**：主要敌对生物不再是“直线追击+近战”单一行为；生成数量与类别可
用命令/日志统计；药箭对生物生效。

###### P2-3 方块、物品、容器与红石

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

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；方块交互不再
出现服务器与客户端碰撞形状不一致导致的回拉。

###### P2-4 协议、命令与客户端解码 oracle

**验收**：每个新增包都有编码/解码测试；oracle 覆盖率可统计；命令补全与
错误消息不使客户端崩溃。

##### P3：内容扩展与长期优化

###### P3-1 内容覆盖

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
- [~] 世界边界、旁观模式、难度锁定等边角行为：`/difficulty` 运行时切换、
      Change Difficulty 广播、难度锁定标志持久化（level.json/level.dat）已接入；
      `/worldborder get|set|add|center|damage|warning`、指定秒数线性收缩、
      边界包广播、每秒边界伤害和持久化已接入；旁观移动/交互/红石忽略已有测试；
      真实客户端收缩动画、旁观视觉与难度锁定界面仍待。

###### P3-2 性能与内存

- [~] 区块生成 region worker 与邻域缓存，减少重复 3×3 生成（2026-12-10 已完成
      邻域复用阶段）：plain 基础地形快照可复用，中心区块经
      `materializeCachedBase` 展开；8 个邻域地物与缺失 5×5 基础地形进同一
      region worker 池。测试/背景观测见 TODO_ARCHIVE.md §1.23；仍缺完整
      “区块生成 region worker”与冷路径基准的同机 A/B。
- [~] 区块编码/压缩/发送零拷贝或缓冲复用：区块编码缓冲池、共享压缩帧缓存、
      入站 zlib 解压器池与单次分配的压缩帧已接入（PERFORMANCE_HISTORY 3.70）；
      区块压缩发送仍是“压缩后复制进帧”，未做到真正零拷贝。
- [~] 实体 tick 与 AI 的分区/批处理（2026-12-10 已完成批处理阶段）：玩家目标
      按维度分桶、模拟距离缓存、trackedAlive 相邻帧比较跳过无变化清理、
      地面/水体列批量读取。隔离 benchmark 中位 556→204µs（−63%）；仍缺
      完整 AI 目标/寻路的分区与并行。
- [~] 每玩家/每区块内存基线：`TestChunkStorageFootprint` 对每区块 section
      存储有确定性上限，`TestChunkMemoryDemo` 可手工测量 HeapAlloc；
      每玩家实体/队列内存与长时间增长曲线仍待自动化。
- [~] 高并发登录/传送/爆炸压力测试：2026-12-08 完成 20 玩家 30 秒混合
      行为（登录/移动/攻击/死亡重生/聊天/命令），20/20 进入、攻击 408、
      死亡/重生 39、日志无 error/panic、RSS 峰值约 614 MiB；专项传送/
      爆炸风暴、真实网络与长时间稳定性仍待。

###### P3-3 工程质量与文档

- [~] 清理代码中过期的“未实现”注释（以当前实现为准）：已修正三叉戟激流、铜随机氧化、PlayerInput/快捷栏等过期说明；其余以实际限制为准保留。

#### 2.2 审计补充待办

> 以下条目来自各审计报告的“仍未完成/部分实现”部分，与 2.1 重复时以更具体
> 的条目为准；完成后把批次记录写入 TODO_ARCHIVE.md，并同步本文
> 「已知限制」与对应审计/参考文档。

##### 2.2.1 世界生成与群系

- [~] 远区 forceload 边界：历史 `1,239 / 1,572,864` 在 2026-12-19 新生成的
  4×4 窄窗口与 12×12 扩圈参考上均未复现（`-halo 0/1/3` 均为 **0**）；旧快照
  中具体成因仍未确认，保留为历史记录，不再作为当前阻塞。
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
- [ ] 远古城市逐方块对齐：整城比官方高 1 格，jigsaw 片段布局只有 ~32% 重合；
      需要逐片段对齐模板选择/旋转/`ancient_city_*_degradation` 与
      `start_jigsaw_name` 锚定的 ground level。见 `docs/VANILLA_DIFF_128.md` §8.5。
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

##### 2.2.2 方块、物品、容器与红石

- [~] 不把 1,166 个方块统称为完成；主世界方块审计表已建立，见
      历史方块审计记录；普通方块、台阶/
      楼梯/门、容器、红石、活塞、流体、农作物、发射器、工作台类、传送门、
      TNT/火焰、装饰方块）。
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
- [~] 落方块：沙/红沙/砂砾/混凝土粉末/铁砧/龙蛋在放置到空中或上方方块被破坏时会转成
      `falling_block` 实体并落地/入水结算；已持久化方块/位置/速度/年龄/受伤参数、加入实体跟踪，
      支撑移除时沿同列向上传播；空气方块更新统一触发上方重力方块。铁砧落地伤害与
      概率损坏（anvil→chipped→damaged→破碎不掉落，保留 facing）已接入并覆盖
      `TestFallingAnvilDegradeChanceFormula`、`TestFallingAnvilDegradeStatePreservesFacing`；
      坠落石钟乳（按锥体长度设置 hurtEntities）与画实体交互仍待补齐验证。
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
- [~] 炼药锅滴水：已改为原版两阶段（found cauldron 后广播 1504 并调度
  50 + (tipY - cauldronY) tick 的炼药锅方块计划刻，到期重新验证锥尖/水源后
  增加水位；满锅仍调度但不改状态）。回归：`TestFillCauldronFromDripstoneRaisesLevel`、
  `TestCauldronDripRevalidatesAtScheduledTick`；真实客户端粒子/音效仍未验证。
- [~] 方块实体/物品组件持久化：自定义名、耐久、铁砧惩罚、附魔、纹饰、药水与
      已解析的原始组件随 players.json/entities.json/区块负载保存；`container`
      组件（潜影盒/收纳袋嵌套物品）已支持网络跳过、原始负载保存与往返转发；
      潜影盒方块内容→物品组件/收纳袋 UI 的完整转移仍待（`charged_projectiles`
      弩装填组件已接入，见 `TestC2Crossbow*`）。
- [ ] 真实客户端放置、破坏、光照和红石行为验证。

##### 2.2.3 生物（友好/敌对/中立）

- [~] 敌对：攻击者记忆/仇恨优先级、僵尸攻击村民与傀儡、唤魔者召唤冷却、
      凋灵半血召唤凋灵骷髅、劫掠兽咆哮伤害/击退已接入；凋灵破坏方块
      （`TestWitherBreaksNearbyBlocks`）、潜影贝可见弹射物与漂浮
      （`TestShulkerBulletLevitation`）已接入；监守者/旋风人/猪灵仍为简化，
      末影龙路径点/阶段细节持续按前文回归测试对拍。
- [~] 中立/敌对仇恨：近战与玩家弓箭命中会记录攻击者并优先追击，
      僵尸家族 16 格内会同步仇恨；僵尸主动攻击村民/傀儡；傀儡/狼
      记录生物攻击者并优先反击；概率增援与增援上限已接入
      （`TestZombieReinforcement*`）；仍需所有生物间目标选择器的逐项对拍。
- [~] 跳跃提升已放宽寻路台阶与 tryMoveMob 上跳高度；力量/虚弱已参与
      生物近战伤害；水下呼吸（生物无氧气模型）与状态效果粒子逐项验证仍待。
- [~] 自然生成：按怪物/被动/水生/飞行的类别上限与模拟距离跳过远处 AI 已接入；
      per-chunk 密度、类别独立刷怪配额与真实客户端验证仍待。
- [~] 寻路：八邻接对角移动、切角阻挡、三维水体 A*、村民木门开关与
      路径失败直线回退已接入；地面 3D 洞穴/飞行避障与完整跳跃代价仍待。

##### 2.2.4 非生物实体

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

##### 2.2.5 协议、命令、网络与代码标记

> Clientbound / Serverbound 协议覆盖清单与复核计数只维护在 §2.1 P2-4、
> [PACKET_ORACLE.md](PACKET_ORACLE.md) 与 [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md)，
> 本节不重复列出；下面只保留协议之外的命令、网络与代码标记待办。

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
- [~] 服务端消息签名链/确认窗口已有测试；2026-12-21 实现 Mojang 会话公钥
      KeySignature 验证（配置服务公钥后生效）与单元测试；自动拉取公钥、
      在线客户端对测与命令参数签名仍未校验。
- [~] 代码标记快照（2026-12-13，HEAD `12b06e8`）：
      `git grep -l -E 'TODO|未实现|暂不支持' HEAD -- '*.go'` 为
      **71/1167** 个 Go 文件，其中非测试 **58** 个、测试 **13** 个。
      测试文件里的标记大多来自覆盖审计说明，不等于功能缺口；非测试文件也需
      区分“真缺口/保守错误分支/过期注释”。该数字是快照，不是完成率。

###### 文件级未完成标记（当前 HEAD 快照）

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

##### 2.2.6 性能、稳定性与验证

以下条目与 P0-2/P0-3/P0-4/P3-2 重复，状态以上文为准，避免维护两份勾选状态：
真实客户端流送矩阵 → P0-2；2 小时 soak、100 次重连、强杀/磁盘故障、
登录/配置上限、空闲释放阶段 → P0-3；基准入口/指标 → P0-4；
区块生成 worker、实体 tick 分区、内存基线、高并发压力 → P3-2。

##### 2.2.7 工程质量与文档

- [~] 清理代码中过期的“未实现”注释：已修正活塞动画、漏斗矿车、载具攻击、
  随机刻、投掷物等；审计表中剩余条目多为真实限制，仍需逐项甄别。

#### 2.3 下一批 10 个可执行任务

按顺序推进；完成一项就提交一次并更新本表。

5. [~] 整理 forceload 边界 1,239 差异：2026-12-19 新参考为 0；保留旧快照
   成因记录，不作为当前阻塞。
9. [ ] 真实客户端流送矩阵脚本化，至少覆盖 view_distance 10 直走。
10. [ ] 2 小时 soak 测试并记录 RSS/goroutine/fd 曲线。

#### 2.4 世界生成与历史待办技术记录

> 本节保留逐方块残差的技术细节与实验结论。下文出现的 `WORLDGEN_AUDIT`
> 章节号来自已删除的审计文件，只作背景；原 `VANILLA_DIFF.md`、
> `VANILLA_DIFF_128.md`、`worldgen-features-notes.md` 也已删除，当前参考基线
> 与残差记录见本文 §2.0/§2.4 与 [STRUCTURE_MATRIX.md](STRUCTURE_MATRIX.md)。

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

- [~] 完整移动物理（碰撞形状/逐轴碰撞/潜行边缘保护/悬空上升限制/游泳/台阶、
  梯子/藤蔓/脚手架攀爬豁免已完成；已加入无位置包时的服务端重力推进、
  预测位置回拉、玩家流体速度推送、船/矿车放置与骑乘及下马、矿车弯轨/坡道、
  箱子船库存持久化、载具攻击移除、船桨动画、猪坐骑、传送确认跟踪与铁轨
  自动连接；滑翔烟花加速、激流弹射、爬行/潜行动态碰撞盒、缓降重力已接入；
  其他坐骑 GUI/跳跃蓄力、完整鞘翅滑翔与装饰方块精确碰撞已补齐；真实客户端手感/动画仍待外部验证）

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

- [ ] 真实网络环境的负载与长时间稳定性测试（工具与单机 loopback 基线已有，
  见 PERFORMANCE.md）

#### 2.5 原 NEXT_TODO.md 未完成项（阶段 A–E，2026-12-25 合并）

> 来源：已删除的 `docs/NEXT_TODO.md`。该文件已完成条目已归档到
> [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.91；以下仅保留未勾选（`[ ]`/`[~]`/`[!]`）条目，
> 原验收标准与证据要求随条目保留。

###### 阶段 A：PR #75 合并与验证门禁（P0）

###### A1. 主仓库 PR #75 收尾

- [!] 跟踪 `xhdndmm/gmcs` PR #75 的 `checks`、`unit`、`race` 分片结果。

- [!] 若 CI 失败：按失败包/测试名使用 `scripts/rerun-tests.py` 区分 persistent 与 flaky；
      persistent 失败必须修复并推送到 `fork/main`。

###### A2. 同一提交连续两次 Linux race 全量通过

- [~] 2026-12-20 本地 Linux（i7-12700F/20 逻辑核，Go 1.27.5）已执行一次
      `go test -race -count=1 -timeout=20m ./...` 全量通过（0 data race；
      server 993.7s、world 27.5s、vanilla 311.2s）；连续第二次与 CI 记录仍待。

- [ ] 在 Linux CI 上对同一提交执行 `go test -race -count=1 -timeout=20m ./...`，连续两次全绿。

- [ ] 记录两次耗时与最慢分组，写入 `docs/PERFORMANCE.md` / CI 记录。

- [ ] 若出现失败：先定位是否为数据竞争、句柄泄漏或测试时钟 flake；
      修复后补 regression test。

###### A4. 区块流送服务端指标

- [ ] 真实客户端视觉/操作手感仍标记外部人工验证阻塞，不伪造结论。

###### A5. 长时稳定性与资源释放

- [ ] 2 小时以上单玩家/多玩家 soak：跑图、爆炸、容器、战斗、天气、重连。
      （2026-12-22 已跑 30 秒短时 soak，仅作冒烟数据，不能替代长期结论。）

- [ ] 验证空闲释放阶段 30s/2m/5m/15m 的真实内存/句柄回落。
      （2026-12-22 已观测阶段 1：空闲约 35s 触发 stage=1，RSS 244→79 MiB、
      goroutine 22→18、fd 189，Players/LoadedChunks/ChunkQueue/Cache 归零；
      阶段 2/3/4 的 2m/5m/15m 真实回落仍未观测，仅由注入延迟的单测覆盖。）

###### A6. 性能可观测性与基线补全

- [ ] 每次重要改动写前后 benchmark，不以“应该更快”作为论据。

###### 阶段 B：原版世界生成完全对齐（P1）

###### B1. 完整下界与全局残差复跑

- [ ] 用最新代码在官方 1.21.11 参考世界复跑完整 4096×4096 报告：
      - 记录种子、数据包、范围、vancmp 参数
      - 分别记录有结构/无结构、full/ns

- [ ] 与旧报告对比，确认 `nether_exact`、`fortress_exact`、化石等修复后的真实全局数字。

- [ ] 未复跑前不得引用新全局数值；更新 `docs/VANILLA_DIFF.md` 与 `docs/TODO.md`。

- [ ] 确认跨区块并发写入顺序残差是否仍存在，并记录可解释范围。

###### B2. forceload 边界残差

- [~] 历史 `1,239 / 1,572,864` 来源与旧快照成因：新参考未复现，仍需解释旧快照
      （官方参考边界未生成 / 流体 tick/后处理 / gmcs 邻区块依赖之一）以便追溯。

###### B3. 森林树方块残差收敛

- [~] 对齐跨区块树冠冲突顺序与 region feature 合并顺序：已试验 raster 的
      8 种 (x/z 升降) 邻区顺序、R0/R1/R2 与全邻区 prior；官方参考由并行
      worldgen worker 生成，同一快照的跨区块执行顺序不可由固定 raster 语义
      完全复现，剩余残差保留为已知限制。

- [~] 装饰器逐项对拍：`place_on_ground`、`attached_to_leaves`、`alter_ground`、
      `beehive`、`pale_moss`、`creaking_heart`、`trunk_vine`、`leave_vine`、
      `cocoa` 已按反编译逐项实现（含 hash 集合顺序、洗牌和逐次随机消费），
      并通过单测/单树参考验证；仍缺每个装饰器的独立官方参考世界快照。

###### B4. 结构 jigsaw 与碰撞语义

- [~] 对齐 `StructureStart.placeInChunk` 共享随机流：只对与当前区块相交的
      片段执行；模板内当前区块带 NBT 的 `RandomizableContainer` 按模板顺序
      消耗一次 `nextLong`（LootTableSeed），修复后续 FeaturePoolElement
      随机流错位。回归：
      `TestTemplateSharedRandomConsumesRandomizableContainerOnce`、
      `TestPlaceStructurePiecesSkipsNonIntersectingPieceSharedRandom`；最新官方
      隔离参考复跑为 2 处 flower_plain 差异，其中一处涉及跨区块写入。

###### B5. 基础地形、雕刻器与单地物参考

- [ ] 补单地物参考：iceberg、sculk patch、root system、monster room、end spike。

- [ ] 定位矿石 `discard=0`（iron/copper/redstone）残差、海草/海带位置偏差、
      苔藓 patch 剩余一半、滴水石簇/树木/试炼密室尚未对齐。

- [ ] 扩展其他种子、下界和末地纯地形窗口，核对方块状态、待执行流体刻及跨区块写入顺序。

- [ ] 把参考世界步骤、数据包、seed、坐标写入固定脚本并随改动记录 vancmp 参数。

###### 阶段 C：玩法与协议完整性（P2）

###### C3. 生物生成、状态效果与 AI 残余

- [ ] 真实客户端粒子/HUD/视觉验证（需外部客户端，本轮未运行）。

- [ ] 阶段 D 的 AI 残余项按 D1–D5 独立推进（不进 C 阶段验收）。

###### C4. 协议、命令与 oracle

- [~] 会话公钥的 Mojang KeySignature 验证与在线客户端对测：已实现
      SHA1withRSA 负载（UUID + expiresAt + DER 公钥）验证与可注入的
      `Server.chatServicesKeys`，无效签名会被拒绝；回归
      `TestMojangPlayerKeySignatureVerification`、`TestServerVerifyChatKeySignature`。
      在线模式且使用默认 Mojang 会话服务器时，启动后台拉取
      api.minecraftservices.com/publickeys 的 playerCertificateKeys（失败只
      记录日志并暂不校验；`TestFetchMojangPlayerCertificateKeys` 覆盖解析）；
      剩余：正版客户端在线对测（需正版客户端）。

###### 阶段 D：AI 残余收口（P2 并行）

###### D5. legacy 清理与回归冻结

- [~] 同步桌面 `todo-ai.md` 与 `docs/todo-ai.md`：仓库内 `docs/todo-ai.md`
      已随 2026-12-19 核对完成并作为唯一维护副本；仓库外桌面副本不在版本
      控制内，无法验证。

###### 阶段 E：内容扩展与长期性能（P3）

###### E1. 区块生成与网络发送性能

- [~] 完整“区块生成 region worker”与同机 A/B benchmark：已有区块帧
      缓存/编码池与 chunk 生成并行预取；完整 region worker 尚未落地。

- [~] 区块编码/压缩/发送缓冲区复用，推进真正零拷贝：本轮移除
      `WritePacketWithCompression` 的中间 frame 复制（同步写路径栈前缀 +
      池化压缩缓冲），并移除 sessionOutput 溢出批次的临时切片分配；
      见 `PERFORMANCE.md` E1/E2 记录。网络队列帧仍由接收方拥有。

- [ ] 压缩 CPU 时间与区块生成瓶颈 profiling。

###### E2. AI/实体 tick 性能

- [~] 基于 benchmark/profile 推进 AI 目标选择与寻路分区/并行：2026-12-22
      已按 profile 优化目标/猎物扫描（每 tick 复用的 `mobQueryIndex`，消除
      O(N²) 全表扫描）、环境方块扫描复用、流体状态表、海龟蛋/唱片机列读取、
      三维 A* scratch 池 + 无闭包 checker + 路径缓冲复用；跨生物 AI 分区/并行
      仍未实现（当前仅单 goroutine tick）。

- [~] 批处理实体环境/目标/路径更新，避免单线程 tick 阻塞：同 tick 内环境
      碰撞盒扫描与目标索引已合并/缓存，路径 A* 表复用；未引入异步/并行分区。

- [~] 保持 race 测试与行为 trace 一致：AI/neural trace golden 全部通过；
      race 由 GitHub Actions 最新提交验证（本地 Windows 缺 CGO/gcc）。

###### E3. 内存与稳定性基线

- [ ] 每玩家/每区块内存基线自动化与长时增长曲线测试。

- [ ] 高并发登录/传送/爆炸压力测试。

- [ ] 扩展 soak 矩阵并记录 RSS/goroutine/fd/实体峰值。

- [ ] 持续更新 PGO 配置与收益记录。

###### E4. 工程质量与文档

- [~] 清理过期的“未实现”注释，以当前实现为准：本轮已修正
      patrol 队长旗帜、Allay DATA_CAN_DUPLICATE、AlterGround、Axolotl/
      Mooshroom 变体与 /data 注释；其余代码注释仍按已知限制逐项核对。

- [~] 每个 PR 保持 `gofmt`/`go vet`/定向测试/benchmark 记录：本轮已运行
      gofmt、go vet、定向测试/race 与协议写基准。

- [~] 文档同步：TODO、VANILLA_DIFF、PERFORMANCE、AI_ARCH、README：
      2026-12-20 已核对并同步 TODO/INDEX/PACKET_ORACLE/
      SERVERBOUND_COVERAGE/CONFIG_AND_TOOLS/MIGRATION/MAP_CONVERT/README；
      多份文档中过期的协议计数、存储版本 v21、命令表、forceload/森林残差与
      pprof 校验说明已修正。
#### 2.6 原 todo-ai.md 未完成项（Phase 2–6 历史清单，2026-12-25 合并）

> 来源：已删除的 `docs/todo-ai.md`。其已完成记录与原清单正文归档到
> [TODO_ARCHIVE.md](TODO_ARCHIVE.md) §1.90；以下仅保留未勾选条目。注意其中一部分是
> “每个小 PR 的 PR 模板检查”与早期迁移过程项，原文件说明多数已在后续 PR 执行但未逐项勾选；
> 在逐项核验前仍按未完成/未验证保留，不与当前 AI 残余（AI_ARCH/AI.md）混同。
##### 0. 所有 Phase 的共同前置规则

- [ ] **先录制 legacy golden**：在 `ai_trace_test.go` 添加该生物场景，用
      `UPDATE_AI_TRACE=1` 生成/更新 `internal/server/testdata/ai_trace.golden`。

- [ ] **确认性能不回归**：在 `BenchmarkMobAITick` 或新增 benchmark 中比较迁移前后
      `ns/op`、`allocs/op`；legacy 生物必须保持零额外分配。

- [ ] **不改变随机数消费顺序**：Goal 内只能用 `ctx.random()` / `ctx.nextInt(n)`，
      保持与原内联分支相同的 `s.nextRandom()` 调用次数和顺序。

- [ ] **Goal 不直接产生副作用**：不能用 `entityMu` 内直接广播包、写方块、生成实体/
      掉落、调用会加锁的世界 API；只能使用 `aiContext` 的 pending helper。

- [ ] **测试通过**：
      - `go test ./internal/server -run 'TestMobAITrace|TestGoalSelector|TestAI' -count=1`
      - 对应生物既有测试
      - `go vet ./internal/server`
      - 最终全量 `go test ./internal/server -count=1`

- [ ] **文档同步**：更新 `docs/AI_ARCH.md` 的迁移清单、`docs/AI.md` 的实现现状与
      已知限制。

##### Phase 2：敌对基础生物（僵尸 / 骷髅 / 苦力怕 / 蜘蛛）

###### 2.1 迁移前准备

- [ ] 确认 Phase 1 的 `ai_core.go`、`ai_registry.go`、`ai_context.go`、
      `ai_sensing.go` 已存在并能在当前 `main` 编译。

- [ ] 为以下场景先在 legacy 路径录制 trace golden：
  - [ ] `zombie_wall`：玩家隔墙，验证目标选择与寻路绕墙。
  - [ ] `skeleton_bow`：骷髅在射程内拉弓/射箭与侧向走位。
  - [ ] `creeper_cat`：猫/豹猫靠近时苦力怕躲避且不追击玩家。
  - [ ] `spider_day`：蜘蛛昼伏夜出/攀爬。
  - [ ] 可补充 `zombie_door`：困难难度破门；`creeper_swell`：膨胀/衰减/爆炸。

- [ ] 为僵尸、骷髅、苦力怕、蜘蛛各记录基线 `BenchmarkMobAITick` 数据。

###### 2.2 公共 Goal 组件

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

###### 2.7 Phase 2 完成标准

- [ ] 完整 `go test ./internal/server -count=1`：已由 PR #6 合并触发 CI
      run `50052066744`（排队中），待 CI 最终完成确认。

##### Phase 4：Brain / Activity 生物

###### 4.2 迁移候选与拆批

###### 4.2.2 水域/两栖与特殊交互

- [~] `mobDolphin`（Brain 已迁移：PR #10、#49；`ai_brain_aquatic.go`）
  - [x] 海豚的恩惠效果（`dolphin.go`，周期性刷新附近水中玩家）。
  - [x] 水面换气：4800 tick 氧气、头部露出水面重置、耗尽后每 20 tick 2 点
        溺水伤害（PR #49，`f79` 测试）。
  - [x] 玩家附近引路：喂食生鳕鱼/生鲑鱼后查询最近 buried_treasure 并记录
        1200 tick 引路目标，水中游向目标（PR #54，`f82` 测试）；玩家离开/
        到达/冷却后清除。

###### 4.3 Brain 迁移验证

- [ ] 每种 Brain 生物至少 2 个 trace 场景（正常活动 + PANIC/战斗切换）。

###### 4.4 Phase 4 完成标准

- [ ] 复杂生物的活动/记忆/传感器有单元测试和 trace golden（sensors/doActivity/
      通用 memory/benchmark/特殊 AI 测试已完成，仍缺全部 Brain 家族的 2 trace）。

##### 每个小 PR 的 PR 模板检查

- [ ] 迁移了哪些 `mobKind`？

- [ ] legacy 分支删除了吗？回滚方式是什么？

- [ ] 新增了哪些 trace 场景与 golden？

- [ ] benchmark 前后数据（ns/op、allocs/op）？

- [ ] RNG 消费顺序是否与 legacy 一致？如何证明？

- [ ] 是否引入了新的每 tick 分配或锁？

- [ ] `go test ./internal/server -count=1`、`go vet`、test-groups verify 是否通过？

### 已知限制

> 以下只保留仍未解决、或会改变可观察行为的事项。详细历史分类见
> §3.2–§3.6（C1–C5）；世界生成残差与历史细节见 §2.4。
>
> **复核声明（2026-12-13，HEAD `12b06e8`）**：本节 §3.2–§3.6 是人工归纳，
> 不是“绝对完整缺口清单”。近期已补入统计、主手元数据、移动 flags、
> 资源包、世界边界、音效粒子与 P2 AI/战斗等内容；旧条目可能仍提到这些
> 子项，阅读时应以代码、定向测试和 §2.2.5 的当前快照为准。

#### 3.1 审计结论汇总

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

#### 3.2 C1：数据、存储与协议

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

#### 3.3 C2：世界生成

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

#### 3.4 C3：方块、物品、容器与红石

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

#### 3.5 C4：实体、战斗与生物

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

#### 3.6 C5：环境、农业与性能

- 作物随机刻已按模拟距离过滤（无玩家时保留测试用的确定性全量路径）；
  踩踏农田只对玩家判定，生物踩踏仍未建模。
- 天气抽样率/雪层预算为近似，无温度随高度修正；天空暴露用有碰撞形状的
  方块近似 MOTION_BLOCKING；细雪/粉雪锅等边角行为未全部覆盖。
- 空闲服务器（无已加入玩家）现在跳过实体/方块实体模拟并取消排队预生成，
  不再反复重新加载已卸载区块；最后一名玩家退出后仍可能有 ≤1 个在途预取
  在 1 秒卸载重试窗口外完成，由下一次空闲扫描回收。代价是无玩家窗口内
  熔炉/酿造台/红石/流体暂停推进（区块已卸载，重新加载后恢复）；与原版
  spawn chunk ticking 的差异已记录（PERFORMANCE_HISTORY 3.70b）。
- 完整区块生成器没有 region worker 与保存 IO 合并：并发上限是
  `internal/world/perf.go` 的 `tuningForLevel` → `GenerationConcurrency`
  （按档位 `min(CPU/2, 3/4/8)`，见 CONFIG_AND_TOOLS.md §1.1.1），不是完整
  region 池；单区块内邻域/基础地形预取并行度随档位与核数伸缩（历史记录
  “最多各 2 worker、3×3 邻域并行 3.64”是当时数值）。i5-10210U 历史约
  394 ms/区块；i7-12700F 实测连续相邻区块
  96–97 ms/区块（见 PERFORMANCE_HISTORY 3.67）。真实客户端流送、2 小时以上 soak、
  内存/句柄回落仍待验证。

### 已完成批次（归档）

已完成工作已移到 [TODO_ARCHIVE.md](TODO_ARCHIVE.md)：本文件不再堆叠历史批次，
只保留待完成、已知限制与验收基线，避免历史记录淹没当前任务。

最近批次（完整索引见归档文件）：

| 编号 | 主题 | 日期 |
| --- | --- | --- |
| 1.92 | TODO.md 路线图已完成条目（从待办中移出） | 2026-12-25 |
| 1.91 | 原 NEXT_TODO.md 已完成内容（阶段 A–E） | 2026-12-25 |
| 1.90 | 原 todo-ai.md 历史执行清单（Phase 2–6） | 2026-12-25 |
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



## 1.92 TODO.md 路线图已完成条目（2026-12-25 归档）

> 来源：[TODO.md](TODO.md) §2.1–§2.4 中已勾选（`[x]`）的条目；未完成项仍保留在 TODO.md。
> 按原章节层级归档，内容保持原样。

### 待完成

#### 2.1 优先级路线图

##### P0：可玩性、稳定性与验证门禁

###### P0-1 CI 与回归门禁

- [x] 全量 Linux `-race` 中暴露的 `TestIdleReleaseStages` 时钟问题

- [x] 载具库存 `vehicle.Storage` 的竞争写回（`flushContainer` 使用 `entityMu`）

- [x] 测试直接调用 `closeContainer` 与读循环竞争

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

###### P0-2 真实客户端区块流式加载回归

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
      说明见 `docs/PERFORMANCE_HISTORY.md` §3.75。仍是服务端发送侧代理指标，
      不代表客户端渲染/可交互时间。

###### P0-3 长时稳定性与故障恢复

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

###### P0-4 性能回归与可观测性

- [x] 固定基准入口 `scripts/bench-baseline.sh`：区块生成/暖缓存、编码、
      保存、实体 tick、服务端 tick。

- [x] `Server.MetricsSnapshot` 指标快照：tick、区块发送、缓存命中/未命中、
      玩家/生物/掉落物/经验球/载具/漏斗数量。

- [x] `MetricsSnapshot` 已暴露区块队列长度、加载中请求数、内存区块数；
      2026-12-07 增补：区块磁盘读取/未命中/生成次数与累计耗时、预取
      入队/命中/取消数、单帧最大耗时与超时次数；压缩耗时环形样本
      `CompressP50/P95/P99Nanos` 与累计 `CompressCalls/Nanos/MaxNanos`、
      输入/输出字节数已接入（`TestMetricsCompressionStats`）

- [x] pprof 入口只绑定本地，并验证不会暴露公网（`cmd/gmcs` 拒绝非回环地址）

- [x] 为性能回退设置可比较的基线表：`docs/PERFORMANCE.md` 第 2 节
      给出环境/命令/当前快照，`scripts/bench-baseline.sh` 固定入口；
      仍是人工对比，没有自动阈值门禁。

##### P1：原版世界生成完全对齐

###### P1-1 阶段 5 地物与树木逐方块收敛

- [x] 固定参考世界生成脚本与 `vancmp` 命令：`scripts/gen-reference-world.sh`
      （官方服务端 zip → 无界面 forceload → save）与
      `docs/worldgen-features-notes.md` 的森林窗口命令；2026-12-05 复跑
      4×4 窗口（区块 7..10 × 36..39，种子 4321，完整地物、无结构）在
      FancyTrunkPlacer 挂点修正前为 **11,927 / 1,572,864**、修正后为
      **12,026 / 1,572,864**（log/leaves 过滤）。该窗口与历史 4,399
      不是同一组数据包/坐标，不能混用；差异清单可复现，但尚未收敛到 0。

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

- [x] 审计 204 个 placed_feature：区分“已执行”“近似”“未验证”（2026-12-10）：
      `TestFeatureCoverageAudit` 机器校验 executed 22 / approximate 48 /
      unverified 134；数据共 258 个地物，54 个未被群系引用；严格口径与旧
      “有运行时” `[x]172` 分开记录。

- [x] 为每个地物家族增加 golden/参考测试：`TestFeatureFamilyGolden` 按
      configured_feature type 为每个运行时家族选代表地物，固定地形/种子/
      位置记录写入摘要（`internal/world/vanilla/testdata/feature_family_golden.txt`）；
      官方逐方块参考仍由 vancmp/WORLDGEN_AUDIT 单独跟踪。

###### P1-2 结构、jigsaw 与地形适配

- [x] 修正村庄起点模板选择与旋转：结构随机流按结构集网格单元播种，
      起点 origin 使用区块最小角；参考起点为 `plains_fountain_01` NONE，
      bell 精确对齐。回归测试 `TestVillageStartTemplateAndBellPosition`。

- [x] 模板空气不再覆盖已有非空气地形；`structure_void` 仍无条件跳过。
      村庄 16 区块残差从 3,221 降至 1,735 / 1,572,864。
      回归测试 `TestTemplateAirDoesNotReplaceExistingTerrain`。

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

###### P1-3 基础地形、雕刻器与远区边界

- [x] 下界/末地基础地形：legacy 随机流、below_top、模糊群系与
      EndIsland 种子修正后，8×8 清空地物/雕刻器/结构参考均为
      0 / 2,097,152（seed 4321）

- [x] 主世界密度探针 8×8：0 / 6,291,456；矿脉随机工厂已修正

- [x] 主世界基础地形含水层残差：2026-12-07 用 `refbase`（seed 4321，
      区块 -4..3×-4..3）复跑，`-features=false -carvers=false
      -structures=false -ore-veins=false`、aquifers 默认开启，合计
      **0 / 6,291,456**。旧记录 5,195 不适用于该参考；保留
      `-ore-veins=true` 会多出 4,483 个矿脉差异。详见 WORLDGEN_AUDIT 10。

- [x] 2026-12-22 复跑三组雕刻器和纯地形隔离样本，方块名残差均为 0。
      修复及复现命令见 地形液体后处理。

- [x] 把参考世界生成步骤、数据包、seed、坐标写入
      `scripts/vancmp-reference.sh`（固定 flag 与区域矩阵）。

##### P2：功能与协议完整性

###### P2-1 完整移动物理与载具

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

- [x] 碰撞形状逐方块精确化（漏斗/堆肥桶/蜡烛/铁砧/砂轮/花盆/海龟蛋/滴水石锥/末地烛），减少“服务器回拉/穿过装饰方块”

###### P2-2 生物 AI、生成与状态效果

- [x] 官方 `MobCategory` 与反弃用规则：`vanillaMobCategories`、
      命名/驯服/牵引/载客持久化、128/64 格距离、32 格 no-despawn 区和
      1/800 随机消失；测试 `TestVanillaMobCategoriesMatch12111`、
      `TestMobRemoveWhenFarAwayPolicy`、`TestMobDespawnDistanceAndPersistence`。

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

- [x] 生物装备槽：马铠、狼铠、羊驼/商队羊驼地毯、猪鞍、快乐恶魂挽具
      （`TestMobBodyEquipmentSlot`/`TestWolfArmorBodySlot`/
      `TestLlamaCarpetBodySlot`）。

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

###### P2-3 方块、物品、容器与红石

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

- [x] 双格植物覆盖：瓶子草可替换高草/大型蕨的上下两格

- [x] 容器审计：马铠/狼铠/羊驼地毯 body 槽、讲台/织布机/制图台
      主路径和边界测试已接入；2026-12-10 新增 10 个容器边界用例，并修复
      讲台破坏时方块实体被 flush 重建的真实 bug（`TestContainerEdge*`）；
      2026-12-18 补充潜影盒 container 组件持久化、比较器不可堆叠物品填充度
      与活塞推动含水方块边界测试（`TestC2*`/`TestShulkerComponent*`）。
      客户端视觉仍未验证。

###### P2-4 协议、命令与客户端解码 oracle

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

##### P3：内容扩展与长期优化

###### P3-1 内容覆盖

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

###### P3-2 性能与内存

- [x] 保存 IO 异步化与写合并：每个区域保存的 fsync 从 4 次降到 1 次、
      目录同步从 2 次降到 1 次（依赖已持久化的 sidecar 日志，崩溃恢复到
      日志重放）；异步保存队列与 coalesce 窗口已接入
      （`World.QueueFlushAsync`、`TestE1ServerAutosaveUsesAsyncCoalescedFlush`、
      `internal/world/async_save_test.go`），关服/卸载时仍同步排空保证落盘。

- [x] PGO 配置随代码更新并记录收益（`cmd/gmcs/default.pgo` + `scripts/genpgo.sh` + PERFORMANCE 记录）

###### P3-3 工程质量与文档

- [x] 为 docs/README、PERFORMANCE、TODO 建立一致性检查清单
      （`docs/DOCS_CHECKLIST.md`；自动链接检查在 `scripts/test.sh`）

- [x] 把参考世界生成、`vancmp`、oracle 命令写成可复制脚本
      （`scripts/vancmp-reference.sh`、`scripts/oracle-check.sh`）。

- [x] 归档历史进度，保持 TODO 可读（历史审计文件已从仓库移除；
      已完成批次在 TODO_ARCHIVE.md，本文件只保留待完成与已知限制）。

- [x] 新增 AGENTS 要求的测试/文档同步检查
      （`scripts/check_docs_links.py`，已接入 `scripts/test.sh`）。

#### 2.2 审计补充待办

##### 2.2.1 世界生成与群系

- [x] 2026-12-22 官方 1.21.11 隔离复跑，纯地形与三组雕刻器各为
      **0 / 6,291,456**，远区 forceload 窗口为 **0 / 1,572,864**。详见
      地形液体后处理。

- [x] vancmp 已加入 `-halo N` 诊断开关（预生成邻区块，丢弃结果），
      用于验证边界残差是否受邻区块生成影响。

- [x] 修复 vancmp/区域地物的 `featureAllow`/`featureIndexOffset` 继承：
      `NewSession` 未复制过滤器，导致 `-feature-filter` 只过滤中心区块、
      邻域仍写回未过滤地物；修复后单地物官方参考可复现。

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

- [x] **结构群系判定采样高度（2026-12-14）**：按原版 `Structure.isValidBiome`
      在生成点取 `getNoiseBiome`，带 `start_height` 的地下结构改用该 y 采样
      （此前固定 y=64）。`ancient_city` 因此重新进入生成路径：r.3.2 内城市方块
      0 → 11,884（官方 12,099），区域总残差 2,312,425 → 2,261,935。

- [x] 34 个结构本地逐结构参考矩阵：2026-12-23 新增
      `TestStructureReferenceMatrix` 与 `testdata/structure_reference_matrix.txt`，
      固定 seed=4321/origin=(0,0) 记录每个结构的片段数、模板方块数与片段摘要
      （`fortress` 等专用生成器同时检查可生成）；这是回归矩阵，不替代官方逐方块。

- [x] 地物家族 golden 空写入清零：`block_column`/`freeze_top_layer`/
      `spring_feature`/`underwater_magma` 均已产生非零写入。

- [x] 群系数据完整性审计：2026-12-23 新增 `TestBiomeAuditMatrix`，校验
      65 个群系气候/降水/冻结标志、主世界 54 + 下界 5 + 末地 5 + the_void
      的维度覆盖、参数区间合法性与群系 feature/carver 表齐备。

##### 2.2.2 方块、物品、容器与红石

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

- [x] 计划刻优先级与同 tick 结算顺序：红石已有火把/二极管优先级与稳定
      排序；流体计划刻按 `fluidOrder/fluidSeq` 稳定结算；跨类型顺序与优先级
      已有回归测试（`TestC2ScheduledTickPriorityOverridesSubOrder`/
      `TestC2BlockTicksSettleBeforeFluidTicks`），方块与流体各自的
      65536/tick 预算及溢出保留已由 `TestC2BlockTickBudgetPreservesOverflow`/
      `TestC2FluidTickBudgetPreservesOverflow` 覆盖；计划刻键包含类型名，
      同位置不同类型可共存、换方块后旧类型丢弃（`TestC2ScheduledTickStaleBlockTypeIgnored`、
      `TestC2ScheduledTicksOfDifferentBlockTypesCoexist`、`TestC2FluidTickTypeMismatchIgnored`）。

- [x] 漏斗与实体容器（漏斗矿车/箱子矿车/箱子船）。

- [x] 铜氧化家族：蜜脾打蜡、斧头除蜡/刮氧化、音效与随机氧化：
      随机刻登记已加载/玩家放置的铜方块，按 ChangeOverTimeBlock 的
      3/4096 选中、0.05688889 基础概率与 4 格邻域比例推进；保留台阶/半砖
      朝向、含水等属性，氧化到 oxidized 后注销。回归测试见
      `TestCopperOxidationNames`、`TestCopperApplyOxidationPreservesProperties`。

- [x] 花盆放入/取出与掉落、蜡烛叠加/点燃/掉落已实现；末地烛、滴水石锥、
      大滴水叶全状态碰撞形状按 1.21.11 反编译补齐（`TestShapeAllStatesEndRodDripstoneBigDripleaf`），
      修复石笋/石钟乳与末地烛非默认状态无碰撞或截面错误；蘑菇、可可豆、
      甘蔗、竹子沿用原版 noCollission（仅形状判定不参与碰撞）。

- [x] 大滴水叶多阶段倾斜与骨粉：none → unstable(10t) → partial(10t) → full(100t) → none，
  红石信号立即复位，骨粉把叶转为茎并在上方长出新叶，放置保留 facing/waterlogged；
  回归：`TestBigDripleafTiltsAfterStandingTicks`、`TestBigDripleafRedstoneSignalResetsTilt`、
  `TestBigDripleafBoneMealExtendsUpward`；真实客户端倾斜动画/视觉仍待。

- [x] 容器方块实体重启矩阵：新增 `TestContainerBlockEntitiesPersistAcrossReopen`
  覆盖保存→关闭世界→重开后箱子、熔炉、酿造台、营火、堆肥桶 level7 计时、
  漏斗内容/冷却与重开后继续搬运。

- [x] 装饰罐 `pot_decorations`（旧称 `pottery_patterns`）组件：合成、放置、
      破坏掉落与区块存档 v18 已接入。

##### 2.2.3 生物（友好/敌对/中立）

- [x] 友好：村民/流浪商人交易 GUI、消耗与补货（固定报价；职业/等级经济表
      与真实客户端视觉待验证）；驯服后的坐下切换/跟随主人/
      肩上海盗鹦鹉；驴/骡/骆驼箱子与多层乘客、挽具；美西螈/青蛙/蝌蚪完整
      AI 与成长；海龟产卵、嗅探兽挖掘、犰狳翻滚；盔甲架装备/姿势、画实体；
      发光鱿鱼发光/变种、快乐恶魂挽具/骑乘；繁殖/成长/求偶完整目标。

- [x] 中立：铁傀儡/雪傀儡主动索敌敌对生物、驯服狼跟随并保护主人、
      蜜蜂找花授粉/归巢、北极熊幼崽受击时成年个体护幼、山羊远距离加速冲撞、
      羊驼商队/箱子（`TestLlamaChestContainerColumnsAndPersistence`）、
      熊猫翻滚/隐藏基因（`TestPandaRollMovesEntity`/
      `TestPandaHiddenGeneMetadataAndPersistence`）、
      末影人受击/弹射物/水伤害传送（`TestEndermanTeleport*`）均已接入并测试。

- [x] 生物专用装备槽（马铠/狼铠/羊驼地毯/快乐恶魂挽具）已接入 Set Equipment
      与 body 元数据；玩家实体同步范围 64/80 格的完整动态元数据仍待逐项验证。

##### 2.2.4 非生物实体

- [x] 下落方块（`falling_block`，沙/砂砾/混凝土粉末/铁砧/龙蛋）基础路径。

- [x] 画（`painting`）与物品展示框：画放置/攻击/持久化已有测试；普通
      与发光展示框使用独立实体类型，支持旋转、内容物、攻击掉落和
      entities.json 持久化（`TestGlowItemFramePlacementAndDrop`、
      `TestItemFramePersistence`）；展示框已补支撑/占位复核与爆炸批量摧毁后的
      画/展示框刷新（`TestItemFrameDropsWhenSupportRemoved`、
      `TestItemFrameDropsWhenSpaceOccupied`、`TestItemFramePlacementRejectsNonSolidSupport`、
      `TestExplosionRemovesPaintingsAndFramesWithSupport`）。

##### 2.2.5 协议、命令、网络与代码标记

- [x] `/execute if|unless block|blocks|entity|items|score|data|dimension|loaded|biome`
      条件已接入；`data` 支持
      `entity <目标> <路径>` 与 `block <x> <y> <z> <路径>`，完整 Brigadier
      参数类型仍待。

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

- [x] 版本升级清单：`docs/UPGRADE.md`（协议号、注册表、数据生成器、
      资源包格式、参考世界与存档迁移检查）。

##### 2.2.7 工程质量与文档

- [x] 建立文档一致性检查清单：`docs/DOCS_CHECKLIST.md`，并说明自动检查
  （`scripts/check_docs_links.py` 已接入 `scripts/test.sh`）。

- [x] 参考世界生成、`vancmp`、oracle 命令已有可复制脚本：
  `scripts/vancmp-reference.sh`、`scripts/oracle-check.sh`、`scripts/gen-reference-world.sh`。

- [x] 本轮重要改动已同步 REVIEW/PERFORMANCE/TODO/WORLDGEN_AUDIT
      （REVIEW/WORLDGEN_AUDIT 现已删除，结论见 VANILLA_DIFF.md）。

- [x] AGENTS 要求的测试/文档同步检查已接入 `scripts/test.sh`。

#### 2.3 下一批 10 个可执行任务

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

6. [x] 骑马最小闭环：鞍、乘客、移动、下马、持久化。
   `TestHorseRiding` 与 `entities.json` 装备/乘客路径已覆盖。

7. [x] 鞘翅完整滑翔第一阶段：视线方向与俯仰加速（2026-12-10，服务端近似）。
   `physics_elytra_test.go` 覆盖视线/俯仰/速度上限；客户端仍是位置权威，
   完整原版轨迹与真实客户端验证仍待。

8. [x] 完整 `RailState` 第一阶段：多段直轨/坡道连接传播；
   回归测试 `TestRailStateMultiSegmentPropagation`。

#### 2.4 世界生成与历史待办技术记录

- [x] 实际测试中的悬空 sculk/滴水石/草花已修复：sculk 增加 `canSpreadFrom`
  与支撑检查、滴水石增加洞穴支撑搜索、`simple_block` 增加地表支撑检查、
  `SetBlock` 清空顶部方块时同步降低高度图；具体见 `docs/PERFORMANCE_HISTORY.md` §3.50。
  树叶 `distance` 已按原版 BFS 更新，并已用官方完整地物参考对拍；树木仍有
  跨区块顺序、fancy oak 树冠和少量成功位置残差。

- [x] 空闲内存释放：清理生成器地物/高度缓存、结构高度缓存改为高度图、
  空闲阶段主动 `FreeOSMemory`；20 客户端压测退出后 RSS 从约 242 MB 回落到
  约 55 MB（单机 loopback，非公网长时间验证）。

- [x] 区块生成吞吐：地物完整结果/prepared 区块复用、共享群系集合、噪声
  无锁绑定、OCEAN_FLOOR 增量高度图、预取高优先级队列；同一连续路径 benchmark
  约 200 ms → 81 ms/区块（单机、非稳定基线）。真实客户端移动仍在继续验证。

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

## 1.91 原 NEXT_TODO.md 已完成内容（阶段 A–E，2026-12-25 归档）

> 来源：已删除的 `docs/NEXT_TODO.md`（PR #75 合并后阶段 A–E 详细执行清单）。
> 未勾选条目已并入 [TODO.md](TODO.md) §2.5；此处保存其余已完成内容与阶段说明。
> 文中指向 `NEXT_TODO.md` 的自引用按历史原文保留。

### 下一阶段 TODO（PR #75 合并后）

> 本文件维护 PR #75（全生物 AI 迁移）之后的阶段 A–E 详细执行路线图。
> 当前总体待办/已知限制以 [TODO.md](TODO.md) 为准；本文件是阶段 A–E 的
> 可执行细化清单。所有项目都标注验收标准与证据要求；未运行/未验证的
> 条目必须保持 `[ ]`，不得把“代码写完”写成“已验证”。
>
> 最近同步：2026-12-21（协议覆盖 146 个编码函数 / 64 行 serverbound，
> oracle 实际运行通过全部 146 个编码函数 + 服务端完整命令树；阶段 C/D
> 残余项收口；结构参考矩阵补充海底神殿/林地府邸官方参考与 list_pool_element
> 展开；世界生成残差以 2026-12-19 隔离复跑为准；本地全量单测记录见
> [TODO.md §2.0](TODO.md#20-当前快照审计基线与验收入口)）。

> 本清单是 PR #75（全生物 AI 迁移）合并后的执行顺序。每个阶段都给出：
> **目标、具体任务、验收标准、证据/命令**。原则：先门禁、再对齐、后扩展；
> 一次只改一个可验证变量；每个改动独立 PR，附回归测试/对拍数据与文档同步；
> 未运行或未验证的项目必须如实保持 `[ ]`。

##### 阶段 A：PR #75 合并与验证门禁（P0）

**目标**：让 AI 大改动安全合入主仓库，并建立后续所有工作的稳定验证基线。

###### A1. 主仓库 PR #75 收尾

> 2026-12-19 核实：上游 `xhdndmm/gmcs` PR #75 已于 2026-12-18 **CLOSED，
> 未 merged**；fork 的 AI 迁移/修复已通过 `ziyuan77-gev/gmcs` PR #80、#81
> 合入 `fork/main`。因此原 A1 的“等待上游合并 PR #75”目标不再适用，
> 保留此记录用于追溯，不把它继续当作可执行门禁。

- [x] 处理评审意见；不绕过 branch protection，不直接修改主仓库 `main`。
- [x] 合并后同步 `docs/TODO.md` 中过期的 AI 阶段表述（PR #80/#81 已同步）。

**验收**：上游 PR 状态已记录；fork 集成已完成；本文不再把上游合并作为未完成项。

###### A2. 同一提交连续两次 Linux race 全量通过

**验收**：同一提交连续两次 race 全量通过，失败日志可直接定位用例。

###### A3. 本地 Windows 全量 flake 定位

- [x] 复跑完整 `go test ./internal/server -count=1`，确认当前结果：2026-12-22
      全量运行中仅命中 `TestKickReason`，其余测试通过。
- [x] 单独验证并定位：
      - `TestKickReason`：确认是生产关闭时序问题——Play 阶段异步 writer
        写完断连帧后立即 `conn.Close()`，Windows 上在有未读入站数据时可能
        触发 RST 丢弃断连包；已改为 FIFO closeAfter + `CloseWrite` 半关闭
        50ms 再 Close，`TestKickReason -count=20` 通过。
      - `TestPrimedTntExplodesAndDestroysBlocks`：`-count=10` 通过，未复现。
- [x] 已按真实 bug 修复并保留回归（`TestKickReason`），修复说明写入
      `docs/PERFORMANCE.md` 阶段 A3。

**验收**：Windows 本地全量测试或定向复跑结果可复现，flake 有明确结论。

###### A4. 区块流送服务端指标

- [x] 使用 `gmcsload` / `/debug/metrics` 记录 `view_distance=2/6/10/16`：
      - 7×7 中心区块铺满时间
      - 连续移动前方追平时间
      - 最大空洞数
      - 每玩家待发队列与缓存条目
      - RSS / goroutine 基线
      （2026-12-22 已记录：新增 `TestA4ChunkStreamViewDistanceMatrix` 矩阵
      与 `scripts/stream-matrix.sh` 真实进程采样，数据与口径见
      `docs/PERFORMANCE.md` 阶段 A4。）
- [x] 覆盖出生、直走、斜走、高速飞行、掉线重连、跨维度、死亡重生。
      （2026-12-22 新增 `TestA4ChunkStreamMovementScenarios` 覆盖全部服务端
      场景，数据见 `docs/PERFORMANCE.md` 阶段 A4；真实客户端视觉仍为外部项。）
- [x] 把采样命令、原始数据、结论写入 `docs/PERFORMANCE.md`。

**验收**：四个视距都有可复现服务端指标；队列/内存在长距离移动下不持续增长。

###### A5. 长时稳定性与资源释放

- [x] 记录 RSS 曲线、goroutine 数、实体/掉落物/载具数量、
      tick P50/P95/P99、日志 error/panic。
      （30 秒采样与 5 轮重连数据已写入 `docs/PERFORMANCE.md` 阶段 A5；
      长期 RSS 单调性仍未验证。）
- [x] 重复 100 次重连与自动保存/手动 `/save-all` 并发一致性。
      （100 次重连 100/100 通过；新增 `TestE1AsyncAutosaveAndSaveAllConcurrent`
      覆盖异步 autosaveLoop 与 `saveAllWorlds` 并发写入并重开校验，
      `-count=3` 通过，见 `docs/PERFORMANCE.md` 阶段 A5。）

**验收**：2 小时 RSS 无单调增长；空闲后回落；强杀重启无数据损坏。

###### A6. 性能可观测性与基线补全

- [x] 补单玩家/10/20 玩家 tick P50/P95/P99 矩阵：新增可复现测试
      `TestTickLatencyPlayerMatrix`（轻量会话、出生点 32 只静止盔甲架，
      每 10 tick 批平均后取 100 个样本）；本机 Windows/amd64 记录见
      `docs/PERFORMANCE.md` 阶段 A6。该矩阵为无网络服务端 tick，不含
      客户端渲染与真实网络负载。
- [x] `MetricsSnapshot` 增加区块帧压缩指标：`CompressCalls/Nanos/MaxNanos`、
      `CompressP50/P95/P99Nanos` 与 `CompressInputBytes/OutputBytes`；首次
      编码压缩时计时，命中帧缓存不重复计入。回归：
      `TestMetricsCompressionStats`、`TestCompressPercentilesRingWrap`。
- [x] 用固定入口 `scripts/bench-baseline.sh 1` 记录本机当前基线（2026-12-19，
      Windows amd64 / i5-10210U / Go 1.27.5，见 `docs/PERFORMANCE.md` 阶段 A6）；
      后续重要改动需按同一入口补优化前后数据。

**验收**：常见负载下 tick P99 无秒级尖峰；基准表可人工比较。

##### 阶段 B：原版世界生成完全对齐（P1）

**目标**：把已知逐方块残差从“有数字”收敛到 0 或可解释边界；
所有对拍都基于固定参考世界、数据包、种子与 vancmp 参数。

###### B1. 完整下界与全局残差复跑

- [x] 主世界 2048×2048 有结构、无结构各复跑 16,384 区块，缺失 0。见 复跑基线。

**验收**：最新完整报告可复现；文档数字与最新代码一致。

###### B2. forceload 边界残差

- [x] 用新生成的 4×4 窄窗口和 12×12 扩圈参考对拍。两份均在加载前冻结刻，`-halo 0/1/3` 均为 `0 / 1,572,864`。
- [x] 新参考边界残差为 0；保持新参考为当前验收值（历史 1,239 仅作背景）。

**验收**：新参考边界残差为 0；历史 1,239 已明确标注未复现及旧快照成因待查。

###### B3. 森林树方块残差收敛

同一无数据包官方快照（seed 4321，4×4 区块 7..10×36..39，无结构）复跑，
全部方块名残差从 `14,863` 降至 `14,293`，修复选择器内倒木后进一步降至
`13,782 / 1,572,864`。橡木/白桦原木和树叶为 `7,313 → 6,179`，全树种原木
和树叶为 `10,825 → 9,765`。独立藤蔓隔离参考为 `38 → 0`，倒木隔离参考中
原木、藤蔓及蘑菇坐标为 `371 → 0`。复现命令、第二份完整参考与树叶状态
结果见 VANILLA_DIFF.md。

历史 B3 复跑中，
森林橡木/白桦原木和树叶差异由 `7,521 / 1,572,864` 收敛到
`7,165 / 1,572,864`；全树种原木及树叶由 `11,709 / 1,572,864` 收敛到
`10,378 / 1,572,864`。树干类差异仅 `537`，其余主要在树叶/树冠及跨区块
合并。历史 `7,686 / 1,572,864` 与 `9,623 → 7,672` 来自先前参考/快照记录。
快照标识、命令和拆分见 VANILLA_DIFF.md §2.2
与 §2.3。

- [x] 按分类拆分残差，分别统计原木、树叶、同名树叶的 `distance` 和藤蔓坐标。
- [x] 对齐独立藤蔓的方向、支撑面和随机流，并按树木放置包围盒限制叶距传播、
      检查边缘藤蔓。隔离藤蔓坐标已逐项对齐。
- [x] 修复森林选择器子分派漏掉倒木和蘑菇装饰 provider 的问题，以隔离参考和
      共享随机流回归覆盖。
- [x] 对照单树参考逐类修正 `placeTrunk` 随机流与 `treeFits`：按反编译对齐
      `height → foliageHeight → foliageRadius → getFreeHeight` 顺序、
      `isFree = air || #replaceable_by_trees || #logs`、`ignore_vines` 与
      `min_clipped_height`；修正各 provider 按次采样及树叶/泥土写入用
      provider 采样。
- [x] 复杂树逐类单树对拍：官方隔离单树参考（configured tree 覆盖 +
      count=1）中 dark oak、giant（mega pine）、acacia 在 4 个测试区块内
      `0 / 393,216`；mega jungle、cherry、bending（azalea）在无相邻树冠
      干扰的 `(9,38)` 均 `0 / 98,304`，相邻区块重叠树冠的边界残差来自
      跨区块写入顺序/树藤树叶冲突。
- [x] 更新 `TestFeatureFamilyGolden` 与 `docs/VANILLA_DIFF.md`。

**验收进度**：森林 4×4 全部方块名 **13,782 / 1,572,864**，其中橡木/白桦
原木和树叶 **6,179 / 1,572,864**。树冠、跨区块放置与同名树叶 `distance`
仍待收敛。

###### B4. 结构 jigsaw 与碰撞语义

历史隔离参考为 `1,735 / 1,572,864`。在 `(-136,73)` 的新官方快照和当前 gmcs
中，村庄均有 174 个片段。[`STRUCTURE_MATRIX.md`](STRUCTURE_MATRIX.md) 记录本次布局校验与剩余差异。

关闭群系地物、雕刻器和矿脉的冻结刻隔离参考为 2 / 1,572,864（Beardifier 开启），
8,597 / 1,572,864（关闭）。

- [x] 按反编译复刻原版 jigsaw 碰撞/重叠语义与片段展开顺序；
      官方 174 片段的全量模板名/位置/BB 尺寸/rotation 已逐项一致
      （`TestVillageJigsawMatchesVanillaAllPieces`）。
- [x] 模板池元素权重展开、selection priority 稳定降序、旋转洗牌顺序与
      官方 `JigsawPlacement`/`SinglePoolElement` 语义对齐；`list_pool_element`
      现在按官方解析直接子元素数组、覆盖子元素 projection，并在放置阶段
      按顺序展开全部子模板（`TestListPoolElementChildrenMaterializeAndPlace`）。
- [x] 结构片段包围盒使用原版 1/4 方块精度自由空间（`jigsawFreeSpace`），
      `list_pool_element` 包围盒取全部子元素并集、连接点取首个子元素，
      不再把列表元素当空模板近似。
- [x] 为海底神殿、林地府邸和末地城实现原版布局生成。新增神殿方块集合、府邸
      565 片段与完整包围盒、末地城 41 片段及选中方块名的回归。
- [x] 扩充官方参考矩阵，登记远古城市、堡垒遗迹、要塞、末地城、试炼密室、
      下界要塞和矿洞的窗口、筛选列表及残差，补充折跃门命令放置参考。
- [x] 对比启用/禁用 Beardifier：村庄隔离参考开启 2 / 关闭 8,597
      （1,572,864 方块），见 `docs/STRUCTURE_MATRIX.md`。
- [x] 结构内容覆盖：processor、模板方块实体、战利品表、刷怪笼、告示牌由
      `TestStructureContentCoverage*` 与 `TestStructureFamilyContentCoverage` 覆盖。

**当前验收结果**：村庄 16 区块残差降至 2。海底神殿、末地城、堡垒遗迹、试炼密室和
下界要塞的筛选集合在对应样本内无残差。府邸包围盒仍有 309 个状态差异，远古城市仍有
781 个筛选集合差异，要塞和矿洞仍需精确化。

###### B5. 基础地形、雕刻器与单地物参考

- [x] 2026-12-22 复跑官方 1.21.11、seed 4321、区块 `0..7 × 0..7` 的隔离参考。
      补齐含水层的生成后液体扩散后，纯地形方块名残差由 16 降到 **0 / 6,291,456**。
      `cave`、`cave + cave_extra`、三种雕刻器组合的残差分别由 16、20、20 降到 0。
- [x] 核对 `full` 前后的液体状态。纯地形旧差异有 2 个源水、14 个流动水，
      其中两处扩散来自相邻区块。`TestChunkTerrainFluidsVanilla` 覆盖这 16 个坐标的水位，
      复现命令见 地形液体后处理。

**当前验收**：主世界隔离样本及三组雕刻器样本的方块名残差均为 0。
启用地物的森林样本仍有植物差异，沿用 B3 的单树和跨区块地物参考继续收敛。

##### 阶段 C：玩法与协议完整性（P2）

**目标**：从“主要路径可用”推进到“可观察行为与原版一致、协议可验证”。

###### C1. 移动物理、碰撞与载具

- [x] 逐方块精确碰撞形状：漏斗（按 facing 的 TOP/FUNNEL/漏斗嘴）、堆肥桶
      （底 2/16 + 四壁 2/16 厚至 16/16）、蜡烛 1–4 支、铁砧 X/Z 轴、
      砂轮 FACE/FACING、花盆与 potted_*、海龟蛋单/多颗、滴水石锥与末地烛
      默认状态已按 1.21.4/1.21.11 反编译常量精确化；
      `tools/genregistries/shapes.go` 同步生成常量，运行时由
      `internal/registry/block_shapes_exact.go` 覆盖表补齐；
      回归：`TestShapeExactDecorativeBlocks`。
- [x] 完整鞘翅滑翔：视线/pitch 迭代（俯冲/抬头/水平对齐/0.99/0.98 阻力）、
      烟花直接加速与消耗、撞墙 `fly_into_wall`（按损失水平速度）、
      落水/落地中断；回归：`TestF46Elytra*`、`TestPhysicsElytra*`。
- [x] 马/驴/骡/羊驼/骆驼/炽足兽：箱子 GUI（HorseInventoryMenu 3 列/5 列/
      羊驼 strength 列）、马跳跃蓄力与抬身窗口、多乘客座位（骆驼 +0.5/-0.7、
      快乐恶魂四座位）及乘客前移/断线清理；回归：`TestChested*`、
      `TestHorseJump*`、`TestF26CamelSecondSeatAndCleanup`、
      `TestF26MobMoveAndJumpNetwork`。
- [x] 完整 `RailState`：多段连接传播、上下层坡道、交叉直轨优先、
      四向组合与弯轨半径 0.5 的四分之一圆弧位置/切线速度插值；
      回归：`TestRail*`、`TestF26RailCurveInterpolationArc`、
      `TestF26RailCurveAllShapes`、`TestF26RailCrossPriority`。
- [x] 矿车变体：燃料矿车燃料标签/3600 tick/推力方向/持久化、TNT 矿车
      激活铁轨引信、漏斗矿车 5 格库存与激活铁轨禁用、箱子矿车库存持久化；
      回归：`TestFurnaceMinecartFuelAndPush`、`TestF26Vehicle*`、
      `Test*Minecart*`。
- [x] 船只完整物理：冰/浮冰/蓝冰滑行摩擦与速度上限、气泡柱灵魂沙上升/
      岩浆块下沉（垂直 ClipMove 防穿顶/穿底）、逐轴碰撞、双乘客座位与
      划桨同步；回归：`TestBoatIce*`、`TestF26BoatBubbleColumnVerticalPhysics`、
      `TestBoatPaddle*`、`TestF26VehicleBoatSecondPassengerSeat`。
- [x] 移动校验与反作弊阈值：Move Vehicle 按三维位移 100 格硬上限拒绝并
      回拉（含坐骑）、骑乘互斥、断线/死亡清理、潜行边缘/悬空上升/水中
      阈值与传送确认窗口；网络级回归：`TestF26VehicleMoveNetworkBoatAndValidation`、
      `TestF26MinecartMoveNetwork`、`TestF26MobMoveAndJumpNetwork`、
      `TestPaddleBoatServerboundWithoutEntityID`。

**验收**：每种载具至少一个网络级回归测试；常见移动不出现明显回拉。

###### C2. 方块、流体、容器与红石

- [x] 含水方块/流体高度/水位/流动衰减完整化，补流体碰撞顶面：
      `fluidLevels` 覆盖含水方块水源、水位重算、共享面遮挡与找坡不穿源；
      新增 `TestC2FluidDecayAndSlopeMatrix`、`TestC2LavaOverworldSpreadDecay`
      锁定水/岩浆（主世界/下界）delay/dropOff/slope 与实际扩散等级；实体
      碰撞盒/入水/水流推动统一走 `fluidSurfaceHeight`/`fluidHeightForBox`。
      真实客户端水面视觉与下雨/细雪等外部更新仍属客户端/外部验证项。
- [x] 计划刻优先级与同 tick 结算顺序逐项对拍：红石火把/二极管优先级与
      `TestRedstoneScheduledTickOrder`/`TestF26RedDiodeTickPriority`、
      流体 `fluidOrder` 稳定结算（`TestFluidTickOrderSequence`）已覆盖；
      新增 `TestC2ScheduledTickPriorityOverridesSubOrder`（同 tick 火把
      EXTREMELY_HIGH 先于 NORMAL 红石灯，先于调度序号）与
      `TestC2BlockTicksSettleBeforeFluidTicks`（对齐原版 ServerLevel 单 tick
      `blockTicks.tick` 先于 `fluidTicks.tick` 的顺序）。方块计划刻与流体计划刻
      各自执行原版 LevelTicks.tick 的 65536/tick 预算，超出预算的到期计划刻
      保留原优先级/调度顺序到下一 tick；回归：`TestC2BlockTickBudgetPreservesOverflow`、
      `TestC2FluidTickBudgetPreservesOverflow`。计划刻队列键补充类型名（对齐原版
      ScheduledTick type+pos）：同位置不同方块/流体类型计划刻可共存，换方块后旧类型
      到期因类型不匹配丢弃，流体同理；回归：`TestC2ScheduledTickStaleBlockTypeIgnored`、
      `TestC2ScheduledTicksOfDifferentBlockTypesCoexist`、`TestC2FluidTickTypeMismatchIgnored`。
- [x] 特殊方块碰撞与支撑链补齐：末地烛、滴水石锥、大滴水叶全状态碰撞形状按
      1.21.11 反编译常量写入 `block_shapes_exact.go`（`TestShapeAllStatesEndRodDripstoneBigDripleaf`）；
      洞穴藤蔓按上方同族藤蔓/完整底面支撑整链移除，大滴水叶按下方
      big_dripleaf/big_dripleaf_stem/big_dripleaf_placeable、茎按上下两端支撑
      整链移除（`TestCaveVinesDropWhenCeilingRemoved`、`TestCaveVinesKeepWhenSturdySlabAbove`、
      `TestBigDripleafChainDropsWhenGroundRemoved`、`TestBigDripleafStemsDropWhenLeafRemoved`、
      支撑被替换为非空气非支撑方块 `TestSpecialSupportBreaksWhenSupportReplacedByNonSupportBlock`）。
      滴水石锥支撑/坠落石钟乳按反编译补齐：石笋 1 tick 后破坏掉落、石钟乳 2 tick 后
      整段转 falling_block（tip/tip_merge 打开 hurtEntities，落地无法存活则掉落物品）；
      回归：`TestPointedDripstoneStalagmiteDropsWhenSupportRemoved`、
      `TestPointedDripstoneStalactiteFallsWhenSupportRemoved`、`TestFallingStalactiteDamageUsesHurtFields`。
      厚度重算、随机刻生长/合并、放置/含水与高速弹射物破坏由
      `TestPointedDripstoneThicknessCalculation`、`TestPointedDripstoneThicknessUpdatesOnNeighborChange`、
      `TestPointedDripstoneGrowthMergesAndGrows`、`TestPointedDripstonePlacementStateAndWaterlogged`、
      `TestPointedDripstoneBrokenByFastProjectile` 覆盖；真实客户端视觉仍未验证。
- [x] 大滴水叶原版多阶段倾斜：none→unstable(10t)→partial(10t)→full(100t)→none，
      红石信号复位，骨粉向上延伸，放置保留 facing/waterlogged；回归：
      `TestBigDripleafTiltsAfterStandingTicks`、`TestBigDripleafRedstoneSignalResetsTilt`、
      `TestBigDripleafBoneMealExtendsUpward`。
- [x] 容器持久化矩阵：`TestContainerBlockEntitiesPersistAcrossReopen` 覆盖保存、
      关闭世界、重新打开后的箱子/熔炉/酿造台/营火/堆肥桶/漏斗恢复与漏斗继续搬运。
- [x] 画/物品展示框交互边界：展示框支撑移除/占位侵入刷新与爆炸批量摧毁后刷新；
      回归：`TestItemFrameDropsWhenSupportRemoved`、`TestItemFrameDropsWhenSpaceOccupied`、
      `TestItemFramePlacementRejectsNonSolidSupport`、`TestExplosionRemovesPaintingsAndFramesWithSupport`。
- [x] 炼药锅滴水改为计划刻两阶段：找到锅后广播 1504 并调度
      50 + (tipY - cauldronY) tick 方块计划刻，到期重新验证上方锥尖/水源后
      增加水位，满锅仍调度但不改状态；回归：`TestFillCauldronFromDripstoneRaisesLevel`、
      `TestCauldronDripRevalidatesAtScheduledTick`。
- [x] 铁砧落地伤害补概率损坏：按原版
      `0.05 + ceil(fallDistance-1) × 0.05` 触发 anvil→chipped_anvil→damaged_anvil→
      破碎（不放置、不掉落），保留 FACING；回归：`TestFallingAnvilDegradeChanceFormula`、
      `TestFallingAnvilDegradeStatePreservesFacing`。
- [x] 物品组件持久化补充 `container` 等容器类组件：
      `TestShulkerComponentPersistsThroughPlayerRecord`、
      `TestShulkerComponentPersistsThroughItemEntity`、
      `TestBlockEntityRawComponentsRoundTrip`（world storage v15，含
      container/bundle_contents 嵌套负载逐字节往返）与潜影盒破坏/放置往返测试。
- [x] 三叉戟附魔统计/进度、横扫之刃、弩/盾牌细节逐项验证：
      新增 `shot_crossbow`、`channeled_lightning` 触发器与条件匹配测试
      （`TestC2AdvShotCrossbowTrigger`、`TestC2AdvChanneledLightningTrigger`）；
      修复盾牌格挡为原版水平 yaw 点积（忽略俯仰/垂直分量，
      `TestShieldBlockHorizontalViewCone`）；修复激流音效查询不存在条目并补
      三叉戟 throw/return/hit/hit_ground/riptide_1..3 音效测试；弩改为原版
      两段式装填/发射并建模 `minecraft:charged_projectiles` 组件
      （装填消耗弹药并持久化、再次使用发射；`TestC2Crossbow*`）。附魔台
      `enchant_item` 进度触发（item/levels 条件）与 `filled_bucket`
      进度触发已接入并由 `TestC2AdvEnchantItemTrigger`、
      `TestC2AdvFilledBucketTrigger` 覆盖；物品生命周期统计
      `broken/picked_up/dropped` 与 custom_stats
      `leave_game/play_time/drop/enchant_item/mob_kills/player_kills/fish_caught/traded_with_villager/eat_cake_slice/sleep_in_bed/bell_ring/raid_trigger/raid_win`
      （含记分板准则与物品注册表 ID 修复）由
      `TestStatsItemLifecycleBrokenPickedUpDropped`、
      `TestF35StatsCustomStatNames` 覆盖。
- [x] 农业随机刻/蜜蜂授粉/骨粉/双格植物完整统计与测试：
      新增 `TestC2CropRandomTickAndBoneMealMatrix`（小麦/胡萝卜/马铃薯/
      甜菜随机刻与骨粉到顶/满龄拒绝）、`TestC2PitcherBoneMealUpdatesBothHalves`
      （双格瓶子草上下半格同步与 age=4 上限）、`TestC2BeePollinatesTorchflowerAndCaps`；
      既有可可豆/茎/竹子/甘蔗/藤蔓/授粉测试保持通过。
- [x] 天气残余：玩家冻结、融化掉落雪球、`TicksFrozen` 重载持久化、逐格融化：
      `TestPlayerPowderSnowFreeze*`（Entity Data 7 同步与火/岩浆清零）、
      `TestSnowLayerMeltDropsSnowballs`（4 层雪融化掉 4 雪球）、
      `TestPlayerFrozenTicksSaveAndRestore`（重载限幅）、
      `TestTrySnowMeltColumnTopSnowMelts`/`TestTrySnowMeltAtMeltsCoveredSnow`
      （逐格融化）。真实客户端视觉仍未验证。
- [x] 补更多红石元件、方块实体与容器边界测试：
      `TestC2ComparatorContainerUsesStackMax`（不可堆叠物品填充度）、
      `TestC2PistonPreservesWaterloggedState`（活塞推动保留含水状态），
      以及上述方块实体组件持久化与既有容器边界套件。

**验收**：已知限制中每条“未实现”都有对应任务或明确非目标；
方块交互不存在服务器与客户端碰撞形状不一致导致的回拉。

###### C3. 生物生成、状态效果与 AI 残余

- [x] per-chunk 密度、类别独立计时与结构专属刷怪验证：
      `TestF46SpawnChunkDensityCap`、`TestF46SpawnCategoryTimerIndependence`、
      `TestF46SpawnSimulationDistanceFilter`、`TestF46SpawnVanillaMobCap`、
      `TestF46SpawnStructureSpawnSites`、`TestF46SpawnStructureMonumentSpawn`；
      结构专属刷怪仍是区块特征方块近似（未做结构包围盒查询）。
- [x] 状态效果对 AI 与网络同步的服务端验证：药箭/跳跃提升/水下呼吸/缓慢
      已有 `TestPotionEffectsApplyToMob` 等测试；Update/Remove Mob Effect 包有
      字节布局与 oracle 用例。
- [x] 繁殖/成长/求偶已验证部分：求偶时长/冷却、幼年成长与喂食加速、8 格
      成年跟随、熊猫双基因继承、猪灵/疣猪兽幼年变体；新增
      `TestBreedPartnerPriorityFilters` 锁定同类成年最近求偶目标过滤。
- [x] 其余物种完整变体继承表与更细原版目标优先级：
      已按官方反编译补齐 Axolotl、Mooshroom、Llama，以及 2026-12-21 新增的
      Cow/Pig/Chicken（寒冷/温暖群系标签，50% 继承父母）、Cat（swamp_hut
      结构片段或满月亮度 >=0.9 生成 all_black，其余 10 个默认变体随机，
      50% 继承）、Wolf（群系变体 + 7 种随机声音变体，50% 继承）、
      Rabbit（群系随机 + 1/20 父母继承）、Parrot（5 变体随机，不可繁殖）、
      Sheep（群系权重表生成、1/500 粉色、染色/剪毛掉落对应羊毛、原版
      染料混合配方与异色 50/50 继承），全部同步注册表 Holder/VarInt 元数据
      并持久化；目标来源优先级表按物种集中到 `aiTargetPriorityByKind`
      （默认 attacker > retained > nearest，狼 ownerAttacker > ownerTarget >
      attacker > retained > nearest），zombie/skeleton/spider/creeper/neutral
      目标解析统一走 `selectAITargetPlayer`。回归：
      `TestMobVariantBiomeSelection`、`TestMobVariantMetadataAndPersistence`、
      `TestMobVariantInheritanceRules`、`TestSheepColorSpawnBreedingAndWool`、
      `TestCatSpawnVariantStructureAndMoon`、`TestAITargetPriorityTable`。
- [x] 复杂 AI 逐行为对拍：Warden/Breeze/Piglin/Hoglin/鱼群/鲑鱼变体已有
      `f60`/`f72`/`f73`/`f78` 等定向测试与 trace；2026-12-22 在 D4 补齐
      Warden 声波击退、Breeze 风弹范围击退、Ravager 盾牌格挡眩晕/咆哮状态机、
      Illusioner 弓箭 Goal、Witch 浮点随机序列、SnowGolem/Llama RangedAttackGoal
      并移除 legacy Warden/Vex/Bee fallthrough，回归见 `f87` 与更新后的 trace。

**验收**：生成数量/类别可用命令或日志统计；药箭/状态效果对 AI 生效；
主要敌对生物不再是单一“直线追击+近战”。

###### C4. 协议、命令与 oracle

- [x] 列出并登记全部已发送 clientbound 编码函数：**146** 个编码函数全部
      登记且全部为 oracle 级别（oracle 146 / layout 0）；覆盖统计入口见
      `docs/PACKET_ORACLE.md` 与 `TestClientboundPacketAuditCoversAllEncoders`。
- [x] 全部编码函数接入 `packetoracle` 并实际运行 oracle：ClientOracle 从
      客户端 jar 内嵌 vanilla 数据包加载动态注册表，并支持 login 阶段；
      `TestClientboundOracleAuditSamples` 官方客户端 StreamCodec 实际通过
      146 个编码函数。新增 `TestServerCommandTreeOracle` 用官方客户端解码
      服务端完整命令树（含 integer/float/double/time/bool/entity/block_pos/
      item_stack 等全部 parser 属性）。同时修复 oracle 发现的布局与语义
      差异：ClearTitles resetTimes、SetEntityLink 定长 int32、
      PlaceGhostRecipe RecipeDisplay、MerchantOffers ItemCost Holder/组件
      列表，以及 holderRegistry 变体/村民字段误用 ID+1；证据见
      docs/PACKET_ORACLE.md。
- [x] 服务端聊天消息签名链与确认窗口已有测试（`TestChatSessionUpdateBroadcast`、
      `chat_validation` 系列），消息签名/会话公钥格式可解析并下发。
- [x] `/execute` 核心链、`/data get|merge|modify|remove` 常用与嵌套路径、
      `/scoreboard` 自动 criteria 均已有回归测试（`TestF32CmdExecute*`、
      `TestExecuteStore*`、`TestDataNested*`、`TestScoreboard*`）。
- [x] 完整 Brigadier 参数范围与任意 NBT 路径写入：
      本轮补齐 `/data modify` 的 `prepend` / `insert <下标>` / `from`
      形式（实体 Tags 列表保持真实顺序，越界/负数/不支持路径明确报错），
      并确认既有整数参数范围（give/xp/effect/enchant/clear/random/tick/
      scoreboard/op/title 等）与执行端校验一致；2026-12-21 补齐
      Inventory/Items 的 prepend/insert 原版 `ContainerHelper.loadAllItems`
      语义（Slot 决定槽位、缺失 Slot=0、重复槽位列表靠后者覆盖、超容量 Slot
      忽略，不再移动其它条目槽位），以及掉落物/箭矢/经验球/TNT/载具/展示框的
      Motion/Age/PickupDelay/fuse/Item/Rotation、生物 Fire/PortalCooldown/
      TicksFrozen 与全部生物 Equipment 字段；新增通用嵌套路径修改
      （`profile.properties[0].value`、`Equipment.head.id`、`Pose.Head[0]`，
      复合键缺失时按 NbtPath getOrCreateTag 创建）。回归：
      `TestDataBlockItemsPrependInsert`、`TestDataInventoryPrependInsert`、
      `TestDataExtraEntityFields`、`TestDataNestedEntityGenericPaths`。
      Brigadier 参数树补齐 float/double/bool/time/rotation 等 parser 常量与
      属性编码，覆盖 weather/particle/damage/spreadplayers/worldborder/
      attribute/schedule/item set_damage 等数字与时间范围，并由
      `TestServerCommandTreeOracle` 用官方客户端完整解码验证。
- [x] 命令错误消息与权限过滤逐项测试：新增 `TestCommandPermissionContract`
      （全命令表 canUseCommand/命令树/拒绝消息一致）、
      `TestCommandPermissionDenialNoSideEffect` 与
      `TestCommandErrorMessages`（execute/data/scoreboard/team/gamemode/
      difficulty/worldborder 常见错误路径）。
- [x] 每次新增/修改包必须有编码/解码/layout 测试：`TestPacketAudit`、
      `TestServerboundAudit` 与 `go test ./internal/protocol -run`
      布局/oracle 套件保持通过，覆盖率可由审计表统计。

**验收**：每个新增包都有编码/解码测试；oracle 覆盖率可统计；
命令补全与错误消息不使客户端崩溃。

###### C5. 结构与元系统内容

- [x] 五个结构家族内容覆盖验证：海底神殿（方块/箱子战利品）、林地府邸
      （1x1 房间/走廊/入口/方块实体）、远古城市（jigsaw 展开/方块实体）、
      试炼密室（jigsaw/战利品）、堡垒遗迹（jigsaw/战利品）；
      回归：`TestStructureFamilyContentCoverage`。
- [x] 海底神殿/林地府邸官方逐方块参考与布局精确化：已用官方 1.21.11
      服务器生成 seed 4321 参考世界（海底神殿 `(-288,-288)`、林地府邸
      `(-1840,2800)`）并加入 `docs/STRUCTURE_MATRIX.md`。海底神殿筛选集合残差为
      0 / 4,816,896，林地府邸完整 BB 状态残差为 309 / 149,389。另修复 `list_pool_element`（掠夺者前哨站
      瞭望塔）解析与子模板放置（`TestListPoolElementChildrenMaterializeAndPlace`）。
- [x] 村民职业经济表：13 个职业 1–5 级报价池（2–5 级每级 2 条）、
      升级即时解锁新报价、双购买物报价支持、售罄安排补货与到期重置；
      回归：`TestVillagerEconomyLevelTables`、`TestVillagerLevelUpUnlocksOffers`、
      `TestMerchantRestockSchedulesAndResets`，既有消耗/窗口/折扣/需求测试保持通过。
      需要动态数据组件（附魔、探索地图、药水）的报价仍不在表内。
- [x] 装饰实体细节与持久化：画（多尺寸/朝向/完整矩形/攻击掉落/entities.json）、
      物品展示框/发光展示框（旋转/内容物/掉落/持久化）、盔甲架（装备/姿态/
      flags/DisabledSlots/持久化）、display 实体与 interaction 持久化；由既有
      `TestF25Painting*`、`TestItemFramePersistence`、`TestF25ArmorStand*`、
      `TestDisplay*` 覆盖；展示框支撑/占位与爆炸批量刷新由
      `TestItemFrameDropsWhenSupportRemoved`、`TestItemFrameDropsWhenSpaceOccupied`、
      `TestExplosionRemovesPaintingsAndFramesWithSupport` 覆盖。客户端视觉仍未验证。
- [x] 原版元系统：进度/统计已有 players.json 往返测试；新增 `internal/mcnbt`
      NBT 编解码与 `level.dat`/`scoreboard.dat` 兼容镜像：保存时写入原版
      字段并保留未知字段，JSON 缺失时从原版文件恢复；2026-12-21 新增
      玩家 `stats/<uuid>.json` 与 `advancements/<uuid>.json` 原版 JSON 镜像
      （players.json 缺字段时回退读取，未知注册条目跳过，进度条件时间戳
      写出为保存时刻）；回归 `TestVanillaPlayerStatsAndAdvancementsMirror`、
      `TestVanillaPlayerDataFallbackAndUnknownEntries`、
      `TestVanillaPlayerExtrasAbsentFiles`。
      回归：`TestNBTCompoundRoundTripAllTypes`、`TestNBTDecodeRejectsMalformed`、
      `TestVanillaLevelDatRoundTrip`、`TestVanillaScoreboardDatRoundTrip`。
- [x] 世界边界/旁观/难度锁定：难度锁定标志随 level.json 与 level.dat 持久化，
      难度/锁定变更后立即保存；旁观者移动/交互与边界收缩/伤害/夹取已有回归
      （`TestSpectatorMovesThroughBlocks`、`TestF26RedPistonSkipsSpectatorPlayer`、
      `TestWorldBorderCommand`、`TestF37Border*`、`TestF40C2SDifficultyFollowsOperatorAndLock`）。
      真实客户端边界收缩动画/难度锁定界面/旁观视觉仍属外部客户端验证项。

**验收**：内容家族有测试/参考；元系统可与原版存档格式互操作（有测试/对拍）。

##### 阶段 D：AI 残余收口（P2 并行）

**目标**：在“全 mobKind 已注册 AI”基础上，把已知近似逐项收口到可验证状态。

###### D1. Illusioner 镜像分身

- [x] 核对原版：镜像分身是客户端根据 `isInvisible()` 与受伤/1200 tick 计时
      本地渲染的 4 个偏移副本，**不是服务端假实体**；服务端不生成假分身，
      通过隐身效果与共享 flags 同步让客户端渲染镜像，避免双份实体。
- [x] 失明/隐身法术各自独立冷却（180/340 tick）、20 tick 施法/10 tick
      warmup（`adjustedTickDelay(20)`）、Hard 难度与目标 ID 门控；
      `DATA_SPELL_CASTING_ID`（索引 17，Byte；DISAPPEAR=4/BLINDNESS=5）
      在开始/结束施法及迟到跟踪元数据中同步；施法期间停止走位/攻击并看向目标。
- [x] 重写 `f81_ai_phase4_illusioner_test.go` 覆盖 mirror→隐身→Hard 失明、
      Normal 无失明、隐身期间禁止重复 mirror、元数据索引/共享 flags；
      新增 `illusioner_mirror` trace。

**验收**：镜像分身具有独立生命周期与可验证行为测试（原版镜像为客户端
渲染偏移，服务端无假实体）。

###### D2. Phantom 精确盘旋路径点

- [x] 对照原版精确盘旋路径点、高度/半径与俯冲节奏：实现
      `PhantomAttackStrategyGoal` / `PhantomCircleAroundAnchorGoal` /
      `PhantomSweepAttackGoal` 常量与 RNG 顺序（5–15 半径、-4..5 高度、
      15° 步进、5 tick 初始 sweep、80–110 tick 间隔）。
- [x] 保留日光燃烧、受击 PANIC 逃跑、俯冲冷却与攻击窗口。
- [x] 更新 `f63`/`f84` 与 trace：`f63` 覆盖盘旋目标点/半径/高度、俯冲切换
      与命中后回到 CIRCLE；`f84` 日光燃烧/受击 PANIC 通过；
      `phantom_swoop` golden 更新。

**验收**：盘旋路径点不再是简化近似，相关测试通过。

###### D3. 全 Brain 家族 trace 与 benchmark

- [x] 为每个 Brain 家族至少补 2 个 trace 场景并更新 golden：
      `mobTraceScenarios()` 统一汇总，新增 41 个场景；`TestBrainFamilyTraceCoverage`
      校验 28 个 Brain 家族各 >=2 场景且所有已注册 Brain mobKind 均映射到家族。
- [x] 覆盖 IDLE/FIGHT/PANIC/HUNT/WORK/PLAY/PLAY_DEAD/CORE 等已实现活动：
      allay（idle/work/play）、axolotl（hunt/play_dead）、frog/tadpole、
      puffer/guardian/fish/aquatic、creaking/nautilus（core）及其他家族
      idle/fight 场景；`TestMobAITrace` golden 新增场景 42 行。
- [x] 建立统一 Brain benchmark 家族矩阵：
      `BenchmarkBrainFamilyMatrix` 覆盖 28 个家族代表生物（每家族 32 只），
      统一命令与基线表记录在 `docs/PERFORMANCE.md`。
- [x] 记录基准 CPU/alloc：见 `docs/PERFORMANCE.md` 阶段 D3 表；
      [ ] 优化前后差值（本轮只采集基线，待 E2 优化时补测）。

> 进度（2026-12-18）：PR #63 已接入通用 `aiBrainMemory` 与 `brainSpec.memory`
> trace 快照；本轮补齐全 Brain 家族 2 trace、活动覆盖与 benchmark 矩阵。

**验收**：每个 Brain 家族至少有 2 个 trace 场景与统一基准数据。

###### D4. 复杂 AI 逐行为对拍

- [x] Warden 振动/愤怒事件链、穿墙声波：`f22_ai_residual_test.go`（方块/
      投射物振动 anger）、`entities_warden_sonic_test.go`（蓄力/射程/黑暗/
      冷却）及 `TestD4WardenSonicBoomIgnoresWall`（无视线要求，穿墙命中）；
      `TestD4WardenSonicBoomAppliesKnockback` 覆盖原版 `2.5/0.5 × 方向单位向量`
      击退与伤害类型。
- [x] Breeze 服务端行为：`entities_breeze_test.go` 覆盖风弹/击退/不可拾取，
      `f73_ai_phase4_breeze_test.go` 覆盖 Brain，`TestD4BreezeCloseRangeLeap`
      覆盖贴脸跳跃后撤（LeapCooldown=40、Y+1.5）；`breeze_idle/fight` trace；
      `TestD4BreezeWindChargeBurstKnocksBackNearbyPlayer` 覆盖命中点半径 3.0
      的范围击退（damagesEntities=false，直接命中才 1 点伤害）与音效/粒子包。
      [ ] 客户端风弹动画视觉与天气交互仍待真实客户端外部验证。
- [x] Piglin/Hoglin/Zoglin/ZombifiedPiglin/PiglinBrute 目标细节：
      `f78_ai_phase4_piglin_family_test.go` 与 `entities_strider_hoglin_fox_test.go`
      / `entities_hoglin_conversion_test.go` 覆盖狩猎、交易/金甲、主世界转化、
      诡异菌排斥、群体仇恨与近战。
- [x] 鱼群合群游动、鲑鱼变体元数据：实现 `FollowFlockLeaderGoal` 版聚合
      （8 格、领队容量 Cod/TropicalFish=4、Salmon=5、11 格解除跟随、5 tick
      重新寻路）与 `AbstractSchoolingFish.tick` 1/200 清理；
      `TestD4FishSchoolingLeaderAndRange`；Salmon 生成权重 30/50/15 与
      `DATA_TYPE`（索引 17，VarInt）同步，`TestD4SalmonVariantMetadata`。
- [x] Witch/Vindicator/Evoker/Vex/Ravager/Pillager 细节：
      `f65`/`f66`/`f74`–`f76`/`f80` 与对应既有行为测试；D3 trace 补齐
      `witch_idle`、`evoker_*`、`vex_*`、`ravager_*`、`pillager_*`。
      - 女巫：自饮与远程虚弱分支改用真实 `nextFloat()` 24-bit 比较（0.15/0.15/
        0.05/0.5/0.25），不再用 `nextInt(100)` 近似；迅捷自饮 `>121`（含 Y）
        分支已有 `TestF21AIWitchDrinksSwiftnessAtDistantTarget`。
      - 幻术师：补 `BowAttackGoal(1.0, 20, 15.0f)`（1.6 速度、基础伤害 2），
        施法期间停止射击；`TestD4IllusionerBowAttackGoal` 覆盖射箭与冷却。
      - 劫掠兽：以原版 `blockedByItem`/`stunnedTick=40`/`roarTick=20`（第 10
        tick 执行）状态机替换按距离周期咆哮；`TestD4RavagerBlockedByShieldTriggersStunAndRoar`
        覆盖盾牌格挡、耐久损耗、眩晕→咆哮链，`f29`/`f46`/`mob_ai_test` 按新状态触发更新。
- [x] Wither/EnderDragon 阶段、路径点、破坏/召唤细节：
      `bossbar_test.go`（Wither 50%/25% 阶段）、`dragon_test.go`（环形路径点/
      栖息/龙息/水晶治疗）、`ai_brain_wither.go`/`ai_brain_dragon.go`；
      D3 `wither_idle/fight` trace。
- [x] SnowGolem/Llama 远程 Goal 原版对齐：移除 legacy switch fallthrough
      （原先会误执行 Warden/Vex/Bee 分支，错误累积监守者愤怒/发射声波/飞行移动）；
      按原版 `RangedAttackGoal` 使用 SnowGolem 10 格/20 tick、Llama 20 格/40 tick，
      超出射程或视线受阻时地面寻路；`TestD4SnowGolemAndLlamaRangedAttackGoal`
      覆盖射程、间隔与不再污染 WardenAnger，neutral trace golden 已更新。

**验收**：每个复杂家族至少有一组原版行为依据 + 定向测试/trace。

###### D5. legacy 清理与回归冻结

> 进度（2026-12-18）：PR #63 已删除 `tickMobs` 挂接点后的内联 legacy AI
> 大分支及 pre-hook 铁傀儡/雪傀儡/狼死分支；`doActivity`/完整 Activity 序列
> 与通用 trace memory 已完成，`docs/todo-ai.md` 已同步。

- [x] 清理已迁移生物遗留但已由 Goal/Brain hook 跳过的 legacy 分支（PR #63）。
- [x] 保留必要的 pre-AI（繁殖/特殊交互/RNG 消费顺序）并注释原因（PR #63）。
- [x] 更新覆盖守卫，保证静态实体无 AI、所有 mobKind 有注册
      （`TestAllMobKindsRegisteredOrStatic`，PR #63）。

**验收**：legacy 专属路径可删除；覆盖守卫与 trace golden 通过。

##### 阶段 E：内容扩展与长期性能（P3）

**目标**：在正确性与兼容性基础上，持续降低 CPU/内存/IO 瓶颈，并扩展内容。

###### E1. 区块生成与网络发送性能

- [x] 保存 IO 异步化与写合并，保持崩溃恢复一致性：新增
      `World.QueueFlushAsync` 单 worker + coalesce 窗口、`WaitAsyncSave`、
      `SaveStats`；`autosaveLoop`/`World.Autosave` 改异步入队，`Close` 排空
      最终同步 Flush；`/save-all` 与 `saveAllWorlds` 仍同步保证立即持久化。
      回归 `TestE1AsyncFlushCoalescesDirtyChunks`、
      `TestE1CloseDrainsPendingAsyncFlush`、
      `TestE1ServerAutosaveUsesAsyncCoalescedFlush`；同区域 16 区块合并写盘
      24.2ms vs 逐个 438.4ms，提交延迟约 59ns，见 `PERFORMANCE.md` 阶段 E1。

**验收**：每项优化有前后 benchmark/profile；不增加回拉/协议风险。

###### E2. AI/实体 tick 性能

- [x] 继续减少 per-mob map/闭包/临时分配：128 僵尸 43→22 allocs/op
      （940→约 300µs/op），128 青蛙 0 allocs 且 1.18ms→约 0.37ms/op；
      水生/飞行家族 1–3 allocs/op→0，见 `docs/PERFORMANCE.md` 阶段 E2。

**验收**：目标路径有稳定 benchmark 前后数据，alloc/CPU 下降且 trace 不变。
2026-12-22 前后 3 次中位数见 `docs/PERFORMANCE.md` 阶段 E2；追踪 golden 不变。

###### E3. 内存与稳定性基线

**验收**：内存曲线有界；压力测试无 error/panic；PGO 收益有记录。

###### E4. 工程质量与文档

- [x] 保持 `scripts/check_docs_links.py` 与测试分组检查通过：已将文档链接检查
      加入 CI checks（`python3 scripts/check_docs_links.py`），本地与测试分组
      完整性检查均通过。

**验收**：代码与文档无长期严重不一致；文档链接检查通过。

##### 下一步建议（直接开工顺序，2026-12-20）

1. **A2**：取得同一提交连续两次 Linux race 全量通过，并记录耗时。
2. **A4/A5**：记录四个视距的区块流送指标，补 2 小时 soak 的 RSS/goroutine/
   tick 曲线。
3. **B5**：扩展纯地形零残差验证范围，补充剩余单地物参考。
4. **B4**：继续收敛村庄剩余 2 处 flower_plain 差异，精确化要塞和矿洞布局，并扩展结构家族参考矩阵。
5. **B3**：继续核对森林跨区块树冠冲突/执行顺序（全窗口 13,782，橡木/白桦原木和树叶 6,179）。
6. **B1**：复跑完整 4096×4096 主世界与下界报告，更新全局数字。
7. **C4**：带 1.21.11 客户端 jar 运行 packet oracle，推进 layout-only 包迁移。
8. **C3/C5**：补齐剩余生物变体继承、结构内容与元系统互操作。
9. **E1/E2**：基于 profile 推进区块生成/发送与 AI/实体 tick 优化。
10. **E3/E4**：持续维护内存基线、PGO 与文档一致性门禁。


## 1.90 原 todo-ai.md 历史执行清单（Phase 2–6，2026-12-25 归档）

> 来源：已删除的 `docs/todo-ai.md`（生物 AI Goal/Selector 迁移 Phase 2–6 执行清单）。
> 未勾选条目已并入 [TODO.md](TODO.md) §2.6；此处保存其余历史记录与已完成清单。
> 文中指向 `todo-ai.md` 的自引用按历史原文保留。

### 生物 AI Goal/Selector 迁移 TODO（Phase 2–5）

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

#### 0. 所有 Phase 的共同前置规则

每个生物/家族迁移都必须遵守：

- [x] **只迁移一个家族**：一次 PR 只迁移一组相关 `mobKind`，不同时改未迁移
      生物的 legacy 行为（Phase 2.3 PR #2 已按此执行）。
- [x] **删除或封锁 legacy 分支**：迁移后将对应 `if Kind == ...` 分支删除，或改成
      `panic` 防止双路径；2026-12-18 已删除 `tickMobs` 内的内联 legacy AI 大分支
      及 pre-hook 死守卫，仅保留共享 pre-AI 与静态实体分支。
- [x] **回滚方式**：全部非静态 kind 已迁移并删除 legacy 回退分支；回滚需回退
      对应 commit，而不是删注册后悄悄退回旧内联逻辑。

---

#### Phase 2：敌对基础生物（僵尸 / 骷髅 / 苦力怕 / 蜘蛛）

目标：把最常用、行为相对独立的四类敌对生物迁移到 Goal/Selector，验证框架能承载
“目标选择 → 移动 → 攻击/特殊状态”的完整链路。

##### 2.1 迁移前准备

##### 2.2 公共 Goal 组件

##### 2.3 僵尸家族（主批次已完成；扩展变体已由后续 PR 迁移）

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

##### 2.4 骷髅家族（mobSkeleton / mobStray / mobBogged / mobWitherSkeleton）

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

##### 2.5 苦力怕（mobCreeper）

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

##### 2.6 蜘蛛（mobSpider / mobCaveSpider）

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

##### 2.7 Phase 2 完成标准

- [x] 僵尸、骷髅、苦力怕、蜘蛛均已 `registerGoalMob` 注册（PR #2–#5）。
- [x] 迁移生物 legacy 专属分支已清理/封锁：PR #6 删除蜘蛛白天中立、苦力怕
      躲避调用、僵尸猎物调用、Drowned/Skeleton/Creeper legacy case；保留
      `mobPillager`/`mobParched` 等未迁移 legacy。
- [x] 对应 trace golden 通过（`TestMobAITrace` 含 zombie_wall/zombie_door、
      skeleton_bow、creeper_cat/creeper_swell、spider_day/spider_climb 等）。
- [x] `BenchmarkMobAITick` 同机对比：Phase 1 基线约 `1.08–1.57 ms/op`、
      `19–24 allocs/op`，收尾后约 `0.71–0.74 ms/op`、`18 allocs/op`。
- [x] 更新 `docs/AI_ARCH.md` 迁移进度表，标记 Phase 2 完成。

---

#### Phase 3：被动/中立生物

目标：迁移没有复杂 Brain 的普通动物、中立生物与可驯服生物，统一游荡、逃跑、
繁殖/成长、跟随主人/父母、随机看向玩家等行为。

##### 3.1 公共被动 Goal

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

##### 3.2 普通陆生动物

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

##### 3.3 中立/防御型生物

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

##### 3.4 Phase 3 完成标准

- [x] 所有 `stats.passive` 且非 Brain 生物通过 `registerGoalMob`
      （`TestPhase3PassiveNeutralCoverage` + `TestAllMobKindsRegisteredOrStatic`）。
- [x] 驯服/繁殖/成长/幼年跟随/逃跑/游荡均有 Goal 级测试/trace
      （繁殖仍为共享前置逻辑，由 `cow_breed` 等覆盖）。
- [x] legacy 被动大分支已删除：`tickMobs` 挂接点之后的 legacy AI 分支已移除，
      pre-hook 中铁傀儡/雪傀儡/狼的 `tick == nil` 死分支同步删除；仅保留共享
      pre-AI 与 `mobArmorStand`/`mobMannequin` 静态分支。
- [x] 全量 `go test ./internal/server -count=1` 与 benchmark 通过（见收尾记录）。

---

#### Phase 4：Brain / Activity 生物

目标：为带原版 Brain/Activity 系统或复杂状态机的生物预留并落地 `mobAISpec.brain`
扩展点，把复杂目标选择/状态迁移到可测试的状态机，而不是继续堆叠 `if Kind ==`。

##### 4.1 先定义 Brain 接口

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

##### 4.2 迁移候选与拆批

建议按复杂度拆成三个小 PR：

###### 4.2.1 中级敌对/下界生物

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

###### 4.2.2 水域/两栖与特殊交互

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

###### 4.2.3 Boss 级实体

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

##### 4.3 Brain 迁移验证

- [x] 性能测试：新增 `BenchmarkBrainMobAITick`（128 Frog，本机约
      3.99 ms/op、242 KB/op、70 allocs/op；字段式 memory 无 per-mob map）。
- [x] 现有所有特殊 AI 测试：
      `TestWarden*`、`TestBreeze*`、`TestEvoker*`、`TestVex*`、`TestRavager*`、
      `TestPiglin*`、`TestHoglin*`、`TestWither*`、`TestDragon*`、
      `TestFrog*`、`TestAxolotl*`、`TestShulker*`、`TestAllay*` 通过。

##### 4.4 Phase 4 完成标准

- [x] `mobAISpec.brain` 接口落地并有真实生物使用（Frog/Tadpole/Aquatic 等）。
- [x] 不存在每 tick 堆分配 Brain map/闭包（字段式 per-mob memory + aiQueues）。
- [x] 所有非静态 `mobKind` 已注册 Goal/Brain 或明确静态无 AI（Guardian/Dolphin
      等残余见对应条目）。

---

#### Phase 5：1.21.11 新生物与专用 Goal

目标：补齐 1.21.11 新加入/重做的生物与 `SpearUseGoal` 等新行为，并纳入新框架。

##### 5.1 新生物类型与基础数据核对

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

##### 5.2 鹦鹉螺 / 僵尸鹦鹉螺 AI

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

##### 5.3 干尸（Parched）与 SpearUseGoal

- [x] 干尸：
  - [x] 敌对目标选择（沙漠/干燥环境相关，如适用）。
  - [x] 远程/近战武器行为、火焰/阳光免疫或伤害特性。
  - [x] 与 `mobParched` 已有箭矢/效果逻辑（`arrows.go` 中 parched 弱化）核对。
- [x] `SpearUseGoal` / 长矛使用行为：
  - [x] 核对 1.21.11 长矛物品、攻击距离、蓄力/投掷、骑乘/步行分支。
  - [x] 新增 `goalSpearUse` 或动作 helper，所有副作用走 `aiContext`。
  - [x] 确认玩家与生物共用哪些武器判定，避免重复实现。
  - [x] 单元测试：距离边界、目标丢失、冷却、骑乘状态。

##### 5.4 骆驼尸壳与僵尸马

- [x] `mobCamelHusk`
  - [x] 敌对/中立属性、目标选择、冲刺/坐骑行为与骆驼差异。
  - [x] 沙漠生成/持久化/掉落。
- [x] `mobZombieHorse`
  - [x] 敌对还是可骑乘、与骷髅马/僵尸马生成路径、骑乘控制。
  - [x] 冲刺/跳跃/水中行为如已有则保持。
- [x] 测试：现有 `mob_camel_dash_test.go`、`mob_bat_horse_test.go` + trace。

##### 5.5 假人（Mannequin）与铜傀儡

- [x] `mobMannequin`：
  - [x] 确认是否为静态展示实体/非 AI 生物；若是静态实体则补：
        元数据、姿势、装备槽、交互、持久化，不注册 Goal 生物。
  - [x] 若为可行动实体：补基础 AI、碰撞与交互测试。
- [x] `mobCopperGolem`：
  - [x] 核对现有 `copper_golem.go`（拾取/投递/铜箱/氧化/雕像）是否已覆盖；
        将移动/目标选择迁入 Goal/Selector，保留现有副作用队列。
  - [x] 铜傀儡 3 秒检查动画/开箱动画等未实现项按原版数据决定是否纳入。

##### 5.1 审计结论

- [x] 1.21.11 新增实体常量/属性/元数据已核对：`mobNautilus`、`mobZombieNautilus`、
      `mobParched`、`mobCamelHusk`、`mobZombieHorse`、`mobMannequin`、
      `mobCopperGolem` 均已在 `mobKinds` 与 `entity_metadata_audit_test.go` 中覆盖；
      刷怪蛋、掉落表、存档、刷怪池/结构来源由现有 `f23*`、`f24*`、`f25*`、
      `TestMobMetadataMatchesVanillaSchema`、`TestSpawnEggs`、`spawn_egg_test.go`
      与持久化测试覆盖。
- [x] 其余 1.21.11 实体类型常量（如 `mobCreaking`、`mobCamelHusk` 等）已确认
      存在于注册表/元数据审计表；没有新增未登记的 entity_type。

##### 5.2/5.3/5.4/5.5 实现摘要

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

##### 5.6 Phase 5 完成标准

- [x] 所有 1.21.11 新生物在实体注册表、元数据审计、存档、掉落、刷新逻辑中
      有测试覆盖。
- [x] 每个新增 AI/Goal 都有 trace 或行为测试；SpearUseGoal 有玩家/生物共用边界测试。
- [x] `go test ./internal/server -count=1`、`go vet ./internal/server`、
      `python3 scripts/test-groups.py --verify` 全部通过。
- [x] 更新 `docs/AI_ARCH.md`、`docs/AI.md`、`docs/TODO.md` 与兼容性说明。

#### Phase 6：文档缺项的其余既有生物 AI（新分组）

> 说明：本分组来自对桌面 `todo-ai.md` 与仓库 `docs/todo-ai.md` 的逐项核对
> （两者在本分组加入前完全一致）。以下 `mobKind` 存在于 `internal/server/entity.go`
> 的 `mobKinds`，但未出现在 Phase 2–5 的迁移清单中，且尚未迁移到 Goal/Brain
> 或仍有原版 AI 行为缺失。按“一次一个家族”拆 PR；已有 legacy 特殊行为必须保留
> 或拆成独立测试后再迁移。

##### 6.1 普通水生鱼群与河豚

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

##### 6.2 下界 / 末地 / 洞穴敌对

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

##### 6.3 灾厄 / 女巫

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

##### 6.4 夜行 / 飞行 / 特殊被动与中立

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

##### 6.5 非生物 AI 固定实体

- [x] `mobArmorStand`
  - 当前为静止展示实体（无移动/目标 AI），已有姿势、装备、交互、持久化与
    命令数据逻辑；**不注册 Goal/Brain**。
  - [x] 新增 `TestPhase6ArmorStandNoAIBranch` 回归检查（`f67`），确认
        `mobAISpecs[mobArmorStand]` 无 tick/brain/goals/targetGoals。

##### 6.6 Phase 6 完成标准

- [x] Phase 6 列出的每个 `mobKind` 均已明确标记为：已迁移 Goal/Brain、确认
      无 AI、或残余项已记录（6.1–6.5）。
- [x] 上述生物均有行为或 trace 测试：f60–f67 与贡献者 `TestPassiveMobAITrace`
      / `TestNeutralMobAITrace` 覆盖；迁移生物保持 RNG 顺序（trace golden）。
- [x] 不引入每 tick map/闭包分配；Brain 使用 mob 字段保存 memory；
      销毁/分裂/掉落/方块副作用走 `aiQueues` 或既有锁外队列。
- [x] 桌面与仓库 `todo-ai.md` 同步更新，且 `docs/AI_ARCH.md`、`docs/AI.md`、
      `docs/TODO.md` 同步记录 Phase 6 状态。

---

#### 推荐执行顺序（总览）

1. **先合 Phase 1**（或 cherry-pick `9e9d3fb7`）并修复与当前 `main` 的冲突。
2. Phase 2 先迁移 **僵尸 → 苦力怕 → 骷髅 → 蜘蛛**，每迁一个家族单独提交，
   保持可回滚。
3. Phase 3 先做**普通动物公共 Goal**，再迁驯服/中立生物，最后处理熊猫/蜜蜂/
   猪灵等复杂状态。
4. Phase 4 先落 **Brain 接口 + 1 个最简单 Brain 生物**验证设计，再拆批迁移。
5. Phase 5 先核对 1.21.11 注册表/元数据缺口，再做新生物与 `SpearUseGoal`。
6. Phase 6 补齐文档缺项的既有生物：先做鱼群/史莱姆岩浆怪公共移动，
   再迁女巫/卫道士/幻翼/蝙蝠/狐狸/苦力怕相关特殊 legacy 行为。

#### 每个小 PR 的 PR 模板检查

---

#### 已完成记录

##### 2026-12-17：Phase 2.3 僵尸家族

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

##### 2026-12-17：Phase 2.4 骷髅家族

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

##### 2026-12-17：Phase 2.5 苦力怕

- fork PR：#4 `feat(ai): 迁移苦力怕到 Goal/Selector（Phase 2.5）`
- 提交：`f8f74bc9`
- 新增 `ai_creeper_goal.go`、`f50_ai_phase25_test.go`
- 猫/豹猫躲避保持；`creeperSwellStep` 接线（3–7 保持/逐 tick 衰减）；
  爆炸通过 `removals` / `pendingExplosion` 队列结算
- trace：新增 `creeper_swell`，`creeper_cat` 按新膨胀规则更新

##### 2026-12-17：Phase 2.6 蜘蛛家族

- fork PR：#5 `feat(ai): 迁移蜘蛛家族到 Goal/Selector（Phase 2.6）`
- 提交：`268e9ff9`
- 迁移 `mobSpider`、`mobCaveSpider`
- 新增 `ai_spider_goal.go`、`f51_ai_phase26_test.go`
- 保留昼夜中立/敌对与贴墙攀爬；保留 legacy 随机流消费顺序
- trace：新增 `spider_climb`，`spider_day` 哈希不变

##### 2026-12-17：Phase 2.7 收尾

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

##### 2026-12-17：Phase 4 Brain/Activity 骨架与 Frog/Tadpole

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

##### 2026-12-17：Phase 4 第二批水域/两栖 Brain

- fork PR：#10 `feat(ai): 迁移水域与两栖生物到 Brain/Activity（Phase 4）`
- 提交：`ce1702a9`
- 迁移 `mobAxolotl`、`mobSquid`、`mobGlowSquid`、`mobDolphin` 到
  `ai_brain_aquatic.go`；Axolotl PLAY_DEAD/IDLE，其余 IDLE 水生游动/panic。
- 测试：`f53_ai_phase4_aquatic_test.go`。

##### 2026-12-17：Phase 4.2.2 / 4.2.3 迁移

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

##### 2026-12-17：Phase 6.1 鱼群与河豚

- fork PR：#24 `feat(ai): 迁移鱼群与河豚到 Brain/Activity（Phase 6.1）`
- 新增 `ai_brain_fish.go`：Cod/Salmon/TropicalFish IDLE 水生游动与离水窒息；
  Pufferfish PANIC/IDLE、DATA_PUFF_STATE 膨胀状态机、中毒/接触伤害与窒息。
- 测试：`f60_ai_phase6_fish_test.go`；trace 新增 `fish_idle`、`fish_panic`、
  `puffer_inflate`，既有 golden 不变。

##### 2026-12-17：Phase 6.2 下界/末地/洞穴敌对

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

##### 2026-12-17：Phase 6.3 灾厄/女巫

- fork PR：#31 Witch、#32 Vindicator。
- 新增 `ai_brain_witch.go`、`ai_vindicator_goal.go`。
- 测试：`f65`、`f66`；trace 新增 `witch_attack`。
- Vindicator 持斧破盾通过 `pendingAttack.disablesShield` 接入
  `performMobAttack`；已知残余：Johnny 命名攻击全部生物行为未实现。

##### 2026-12-17：Phase 6.4 / 6.5 / 6.6 收尾

- 贡献者 PR #29/#33 已完成 Phase 3 被动/中立生物（含 Fox/Bat/HappyGhast）
  的 Goal/Selector 迁移与覆盖守卫。
- fork PR #34：新增 `ai_brain_creaking.go`，将 Creaking 绑定/裂纹/注视/攻击
  迁移到 Brain CORE；NoAI 保留兼容 pre-AI；新增 `f67_ai_phase6_creaking_test.go`
  与 ArmorStand 无 AI 分支回归测试。
- Phase 6 全部条目已收口；已知残余已在对应条目中记录。

##### 2026-12-17：Phase 5 完成

- fork PR：#35 Nautilus/ZombieNautilus、#36 Parched+SpearUseGoal、
  #37 CamelHusk/ZombieHorse、#38 CopperGolem/Mannequin。
- 新增 `ai_brain_nautilus.go`、`ai_brain_parched.go`、`spear.go`、
  `ai_copper_golem_goal.go`；测试 f68–f71；trace 新增
  `nautilus_dash`、`zombie_nautilus_attack`、`parched_bow`、
  `camel_husk_wander`、`zombie_horse_wander`、`copper_golem_wander`。
- 5.1–5.6 清单已核对并勾选；桌面与仓库 `todo-ai.md` 同步。

##### 2026-12-17：Phase 4.2.1 中级敌对/下界生物迁移

- fork PR：#40 Warden、#41 Breeze、#42 Evoker/Vex、#43 Ravager、
  #44 Pillager、#45 Giant/Illusioner、#46 Piglin/Hoglin/Zoglin/ZombifiedPiglin/PiglinBrute。
- 新增 `ai_brain_warden.go`、`ai_brain_breeze.go`、`ai_brain_evoker_vex.go`、
  `ai_brain_ravager.go`、`ai_brain_pillager.go`、`ai_brain_giant_illusioner.go`、
  `ai_piglin_family_goal.go`；测试 f72–f78。
- 除 `mobArmorStand` / `mobMannequin` 两个固定静态实体外，所有 `mobKind`
  均已注册 Goal/Selector 或 Brain/Activity。
- 已知残余：幻术师法术、Guardian 尖刺、Dolphin 换气/引路、Warden/Breeze/
  Piglin 等原版细节仍按既有近似记录。

##### 2026-12-17：Phase 4 残余补全

- fork PR：#49 守卫者尖刺反弹 + 海豚水面换气；#50 Johnny 卫道士。
- 新增 `f79_ai_residual_guardian_dolphin_test.go`、
  `f80_ai_residual_johnny_test.go`。
- #53 幻术师失明/隐身法术（f81）；#54 海豚喂食引路查询 buried_treasure（f82）。
- 已知残余（后续 2026-12-18 阶段 D1/D3/D4 已收口，见文末）：幻术师镜像
  同步、全 Brain 家族 trace/benchmark 基线。

##### 2026-12-17：Phase 4.1 接口收尾

- fork PR：#52：新增结构化 `aiBrainSensors` 快照、`aiContext.doActivity` 入口、
  全 Activity 序列切换测试 `TestBrainFullActivitySequence` 与
  `TestBrainSensorSnapshot`；4.1 sensors/doActivity/活动序列勾选完成。

##### 2026-12-17：Phase 4 残余继续收口

- fork PR：#53 幻术师失明/隐身法术轮换；#54 海豚喂食引路到最近埋藏宝藏。
- 新增 `f81_ai_phase4_illusioner_test.go`、
  `f82_ai_residual_dolphin_guide_test.go`。

##### 2026-12-17：Phase 6 残余继续

- fork PR：#58 幻翼日光燃烧/受击逃跑 + 史莱姆/岩浆怪落地粒子。
- 新增 `f84_ai_phantom_slime_polish_test.go`，更新 f63 Phantom Activity 断言。

##### 2026-12-18：阶段 D1/D3/D4 AI 残余收口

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

##### 2026-12-19：D5 仓库文档与残余核对

- D1–D4 的 Phase 4/5/6 迁移、legacy 清理与 trace/benchmark 状态已与仓库
  代码和 `docs/NEXT_TODO.md` 对齐；本文件作为仓库内唯一维护副本，桌面副本
  不在版本控制范围内。
- 本次残余清理同时对齐了 Axolotl/Mooshroom 变体元数据与繁殖继承、Llama
  强度遗传；AI 行为 trace 与既有 AI benchmark 基线未改变。

##### 2026-12-22：D4 复杂 AI 残余逐行为补充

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


## 1.89 区域效果云等待元数据与寻路支撑/净空/地形代价修正（2026-12-24）

- **P5 区域效果云网络元数据**：`area_effect_cloud` 元数据补齐索引 9
  `DATA_WAITING`（Boolean），Add Entity 批次按 Add Entity、半径、waiting、粒子
  顺序下发；初始 waiting 为 `age < waitTime`，等待结束 tick 向附近玩家补发
  false（独立云与龙息云共享推进逻辑）；持久化重载后按 age/waitTicks 恢复。
- **P3 寻路真实支撑与空碰撞净空**：`SurfacePathGrid`/`SurfaceSwimPathGrid`
  从列顶向下寻找碰撞形状顶面满格的支撑方块，高草/花/火把等空碰撞植物不再
  抬高脚部；栅栏/墙等占用脚部的列不可站立。`mobPathGrid` 对基础列按
  `mobBodyHeight` 检查身体格，`mobGround3DPassable` 允许所有空碰撞方块
  通过（不再仅限空气/打开的门），仍拒绝水/岩浆与实体碰撞。
- **P3 地形代价**：地表代价检查脚部格与支撑格；三维地面代价同时检查节点格
  与支撑格 `(x,y-1,z)`，修正灵魂沙/灵魂土/岩浆块位于 y-1 时漏算 +0.5，
  甜浆果丛/火/细雪/蜘蛛网等脚部方块仍为 +8。
- **验证**：新增 `TestDragonBreathCloudWaitingMetadataTransition`、扩展
  `TestDragonBreathCloudMetadataLayout`、`TestSurfacePathGridIgnoresEmptyCollisionPlants`、
  `TestFPathEmptyCollisionPlantsHeadroomAndTerrainMalus`；
  `go test ./internal/world`、server 寻路/龙息定向测试通过。未与真实客户端
  对测。
- **已知限制**：区域云粒子选项仍固定为 `minecraft:dragon_breath`，未支持
  任意自定义粒子选项；寻路仍未实现完整原版 WalkNodeEvaluator 节点规则与
  失败回退细节。

## 1.88 末地水晶持久化、告示牌 filtered_messages 全链路保留（2026-12-24）

- **P5 末地水晶持久化**：`entityFile` 新增 `end_crystals`（`crystalRecord`：
  UUID/X/Y/Z/Passengers），`saveEntities` 跳过 `Dead` 水晶，重载后恢复
  `dragonCrystals` 与 `entityPassengers` 子生物关系；`tickDragon` 仅在末地
  没有存活水晶时生成默认 10 颗，避免覆盖从磁盘恢复的水晶。`resetDragonFight`
  与 `spawnDragonCrystalsLocked` 只替换末地维度水晶、保留其它维度放置的水晶，
  销毁与重生时调用 `detachAttachedPassengersLocked` 清理乘客。
- **P5 告示牌 filtered_messages**：`generatedBlockEntityFromNBT` 解析
  `front_text/back_text.filtered_messages` 并写入 `GeneratedBlockEntity`；
  `BlockEntityFromVanilla`/`MergePlacedBlockEntity` 传递到
  `world.BlockEntity`；区块存储升级到 v25（v24 及更早版本仍可读）保存前后各
  4 行；客户端 Block Entity Data NBT 在存在过滤文本时写入 `filtered_messages`；
  `/data get/modify/remove` 支持 `front_text.filtered_messages` 与
  `back_text.filtered_messages`。玩家通过 Sign Update 重新编辑一侧时清除该侧
  旧过滤文本，避免客户端继续显示过期内容。
- **验证**：新增 `TestP5EndCrystalPersistenceAndPassengers`、
  `TestP5SignFilteredMessagesPersistence` 与模板告示牌 filtered 对拍；
  定向 server 测试（Dragon/Crystal/Sign/Data/Template）、
  `internal/world` 存储与区块测试、`internal/world/vanilla` 结构与告示牌测试
  通过；`gofmt`/`go vet` 结果见本次提交。未与真实正版客户端在线对测。
- **已知限制**：末地水晶自身仍只有位置/UUID/Passengers 持久化（无 ShowBottom
  等其它字段）；`filtered_messages` 只保存展示文本而非完整文本组件样式；
  `ServerboundChatCommandSigned` 参数签名、剩余遗留项见 TODO.md。

## 1.87 区域云采集、非生物乘客持久化、模板告示牌与分模式寻路代价（2026-12-24）

- **P5 区域云玻璃瓶与边界**：`collectDragonBreath` 统一处理龙息云与独立
  `areaEffectClouds`（龙息优先、每次只采集一个），命中后半径减少 1/4 并在
  仍 >0 时广播半径包，否则移除。`entities.json` 加载对独立区域云增加上限与
  有限性校验：`remaining` 1..2,400,000、`waitTicks` 0..2,400,000、
  `reapplyTicks` 1..2,400,000、效果 `duration` 1..1,200,000、`amplifier`
  0..255，并跳过非有限/负的半径、伤害与 `potionScale`。
- **P5 非生物 Passengers 持久化**：`paintingRecord`、`frameRecord`、
  `displayRecord` 写入 `passengers`，重载通过 `restoreAttachedPassengersLocked`
  重建运行时乘客表；保存时跳过已随父实体写入的 mob；移除父实体时调用
  `detachAttachedPassengersLocked` 清理关系。末地水晶仍无 Passengers 持久化。
- **P5 告示牌样式与结构模板互操作**：`GeneratedBlockEntity` 与
  `BlockEntityFromVanilla`/`MergePlacedBlockEntity` 传递颜色、发光与蜡封；
  模板具体告示牌名（`oak_sign`、`*_wall_sign`、`*_hanging_sign`）归一化为
  `minecraft:sign`/`minecraft:hanging_sign`；`filtered_messages` 仍不保留。
- **P3 分模式三维寻路代价**：水生模式使用 `mobPathWaterCost3D`（水体节点
  malus 8、不套用地形 malus）；飞行与 Allay 使用 `mobPathFlightCost3D`
  （OPEN 0、水体 8）；地面模式保持地形 malus、甜甜浆果/灵魂沙等代价与
  门/栅栏门可开代价。AI 矩阵复核确认女巫迅捷自饮与箭矢命中僵尸增援已有
  定向测试；`ai_trace.golden` 与 `ai_passive_trace.golden` 均无变化。
- **P1/P2 破坏链/网络边界测试**：新增实际 `destroyBlockByPlayer` 的精准采集+
  时运+效率+不灭组合与纯时运对比测试；钓鱼入水 tick 的
  Entity Position Sync → 音效 → 粒子网络顺序测试；烟花到期 Explode 包
  （半径/破坏方块数 0、ParticleExplosion、无方块碎片）与实体移除顺序测试。
- **Benchmark**：新增 `BenchmarkMobPath3DModes`（Windows i5-10210U，
  `-benchtime=100ms`）：Water 588,571 ns/op、Flying 733,046 ns/op、
  Allay 108,816 ns/op，三者均为 0 allocs/op（路径规模 16 格对角）。
- **验证**：新增定向测试通过；`internal/world/vanilla`、`internal/world`、
  `internal/item`、`internal/protocol` 全包测试通过；`TestMobAITrace` 与
  `TestPassiveMobAITrace` 通过且 golden 未变化；gofmt、`go vet ./...`、
  `go test ./... -run '^$'`、`scripts/test-groups.py --verify`（misc=0）与
  `scripts/check_docs_links.py` 在提交前执行。
- **未验证/已知限制**：本机未运行 Linux/CGO race（交由 CI）；完整
  `go test ./internal/server` 全量仍受既有 `TestPlaceStructureCommand` 影响；
  末地水晶乘客未持久化；告示牌 `filtered_messages` 未进入模板模型；
  飞行/Allay 代价模型当前对可通行空气节点均为 0，仅保留水体/未来模式扩展点。

## 1.86 AEC 持久化/药水效果、告示牌样式存档与剩余残差对拍（2026-12-24）

- **P5 区域云**：`/summon area_effect_cloud` 支持 `Potion` 与 `effects` 列表
  （id/amplifier/duration），每 `ReapplicationDelay` 对半径内玩家/生物重新施用；
  独立云写入 `entities.json`（半径/寿命/等待/重复间隔/效果等）并重载恢复。
  无龙息伤害（harmless），仍保留原龙息云的 HARMING 伤害路径。
- **P5 告示牌样式持久化**：`world.BlockEntity` 新增 `HasSignStyle`、前后颜色、
  发光与蜡封字段；区块存储版本 v24 追加样式字段；`appendSignText` 网络 NBT
  携带 `color`/`has_glowing_text`；染料/发光墨囊/蜡封、编辑提交与 `/data`
  修改同步写入方块实体，运行时表缺失时从方块实体样式恢复。
- **P5 画命令选择器**：新增 `commandEntityPainting` 快照，支持
  `/data get entity @e[type=painting]` 的 `Variant/Facing`、`/data modify`
  `Variant/Facing`（含尺寸/占用支撑校验）、`/tp` 与 `/kill`。
- **P5 更多实体 Passengers**：展示框/画/末地水晶/显示实体支持 `/data modify
  entity ... Passengers set [...]`，生成子生物并广播 Set Passengers；子生物
  每 tick 跟随父实体位置（运行时表保存，本轮未写入 entities.json）。
- **P3 三维寻路代价接入**：水生/飞行/Allay 路径改走带
  `mobPath3DCostForMode` 的 `planMobPath3DWithCosts`，地面模式保留地形+门
  代价，其余模式接入地形代价回调；新增模式代价测试。
- **AI 矩阵核对**：核对 `docs/AI.md` 矩阵，更新女巫迅捷自饮/劫掠兽冲撞/
  掠夺者弩装填条目；`ai_trace.golden` 无变化。
- **P1/P2 对拍测试**：补充爆炸 `power=0/1` 掉落概率边界、掉落速度与拾取延迟；
  烟花有效爆炸计数、5 格半径边缘与 0 爆炸伤害边界；钓鱼雨天/天空遮挡等待
  扣减测试已在上一批基础上保留。方块破坏链附魔组合与弩/发射器现有测试保留。
- **验证**：gofmt、`go vet ./...`、item/protocol/world 全包测试、server 定向
  回归（含 `TestMobAITrace`，golden 无变化）、`go test ./... -run '^$'`、
  `scripts/test-groups.py --verify`（misc=0）。
- **未验证/已知限制**：完整 server 全量与 Linux/CGO race 未运行；官方客户端
  新字段/效果逐包 oracle 与真实客户端验证未做；展示框等非生物 Passengers
  子生物尚未持久化；告示牌样式仅存入 gmcs 区块 v24（不写入结构模板 NBT）；
  烟花伤害/爆炸击退仍为既有近似。

## 1.85 P5 实体数据补全、P3 弩手/劫掠兽冲撞与 3D 寻路代价接入（2026-12-24）

- **P5 /summon 剩余非生物实体**：新增 `painting`（Variant 校验、Facing
  2–5/水平朝向校验、墙面支撑与空气占位校验）、`firework_rocket`（Life/
  LifeTime 与 Fireworks 物品组件解析）、`fishing_bobber` 与
  `area_effect_cloud`（Radius/Duration/WaitTime/ReapplicationDelay/
  RadiusPerTick，独立实体表、跟踪/过期与无害云标记）。
- **展示框完整物品组件**：`frameEntity` 新增完整 `item.Stack`，协议物品元数据、
  放置/取出/旋转/破坏掉落、`/data get` Item 与 `/data modify` Item、
  `entities.json` 持久化均保留数据组件；保留 ItemID 兼容字段并同步。
- **P5 告示牌与蜂箱 `/data`**：告示牌 `front_text/back_text` 支持
  `messages/color/has_glowing_text/glowing` 顶层与嵌套 get/modify/remove，
  并与运行时样式表同步下发 Block Entity Data；蜂箱 `bees` 支持列表
  set/append/prepend/merge/insert、按项 modify/remove 与字段读写，并接入
  `block_entity_data` 合并。
- **P5 边界测试**：补充 block_entity_data 类型不匹配/Items/Book/
  RecordItem/pot_decorations/front_text/bees 合并边界；地图可选字段缺失
  默认值；原版 playerdata 缺失字段与未知字段兼容测试；爆炸特殊方块实体
  掉落新增书架覆盖。
- **P3 弩手装填/后退**：掠夺者新增 25 tick 弩装填状态（`PillagerCharge`），
  装填完成才发射，发射后进入 40 tick 装填间隔，冷却期间贴脸目标后退。
- **P3 劫掠兽冲撞**：目标 4–16 格、视线通畅且冷却结束时进入 20 tick
  冲撞（速度 ×1.8），冲撞中近战冷却命中并设置 80 tick 冷却，结束后回到
  普通近战/咆哮状态机。
- **P3 三维寻路代价接入**：`FindPath3DCheckerWithCostsInto` 接入
  `mobPathCheck` 三维地面寻路，追加地形 malus（水/岩浆/火焰等 +8、灵魂沙/
  岩浆块 +0.5）与门/栅栏门开门代价；新增 3D 地形/门/栅栏门代价测试。
- **P2 补充测试**：钓鱼等待阶段雨天/遮挡天空扣减测试；多个烟花爆炸伤害
  叠加与单爆炸比例测试。
- **AI golden 更新**：使用
  `UPDATE_AI_TRACE=1 go test ./internal/server -run '^TestMobAITrace$' -count=1`
  重新生成；仅 `pillager_fight` 与 `ravager_fight` 两个场景哈希变化，其余
  场景保持基线。原始哈希变化：`pillager_fight 71764dd64cc97399 →
  9372ded54d836ed9`，`ravager_fight 827421e890fe139d →
  c6d4ff4b50de251b`。
- **验证**：gofmt、`go vet ./...`、`go test ./internal/server` 定向回归、
  `go test ./internal/world ./internal/item ./internal/protocol -count=1`、
  `go test ./... -run '^$'`、`scripts/test-groups.py --verify`（misc=0）。
- **未验证**：完整 `go test ./internal/server -count=1`、Linux/CGO `-race`、
  官方客户端 oracle 新增包/实体对拍、真实客户端视觉与逐帧 AI 对拍。
- **已知限制**：AEC 未写入 entities.json（运行时不持久化）、未支持药水效果
  与玻璃瓶采集；告示牌 color/glowing/waxed 仍主要保存在运行时表（未进入
  区块存档格式）；painting 未加入命令实体选择器；展示框修改不支持旧式
  `tag` 全量组件映射的未列组件。

## 1.84 世界生成高度查询提速（2026-12-24）

- CPU profile 定位到地物高度查询反复扫描顶部空气层。`chunkHeightmap`
  复用已有 WORLD_SURFACE_WG 高度图，地表查询直接返回，其他谓词从最高
  非空气格开始扫描。
- 新增 `TestChunkHeightmapMatchesFullScan`，与原完整扫描逐列比较，覆盖
  高度图类型、方块更新、空气/流体/树叶/雪、世界边界与三维度完整区块。
  新基准 `BenchmarkChunkHeightmap` 与原文件一起归入 vanilla/terrain。
- 同机独立进程前后各 6 组交替测试，8 核连续生成由 95.55 → 89.34 ms/区块，
  2 核由 127.70 → 118.63 ms/区块。8 核峰值工作集中位数为
  165.885 → 162.174 MiB，峰值私有提交为 197.100 → 193.418 MiB。
  详细分配、波动范围与复现命令见
  [PERFORMANCE_HISTORY.md §3.85](PERFORMANCE_HISTORY.md#385-世界生成高度查询复用现有高度图2026-12-24)。
- [x] `gofmt`、`go vet ./...`、vanilla 与 world 全包测试、全仓测试编译。
- [x] 测试分组校验 misc 均为 0，文档链接检查通过。
- [ ] 本批 Linux/CGO race。
- [ ] 真实跑图负载、Linux 运存及长期水位。

## 1.83 实体流体盒查询性能优化（2026-12-24）

- AI 家族与 Tick 的 CPU profile 定位到 `fluidHeightForBox` 逐格读取成本。
  多格实体盒改用栈上缓冲按列批量读取至多 8 层及其上方一格，并复用已读取
  状态计算流体顶面。单格盒复用原逐格查询函数。
- 新增等价性回归，将运行时实现与原逐格算法比较，覆盖水、岩浆、含水方块、
  流体等级、跨区块、世界高度边界、未加载区块与高盒体。
- Windows amd64 / i5-10210U / Go 1.27.5 同机前后各 6 次测量，专项查询全部
  为 0 B/op、0 allocs/op。完整数据、profile 与复现命令见
  [PERFORMANCE_HISTORY.md §3.84](PERFORMANCE_HISTORY.md#384-实体流体盒查询批量读取2026-12-24)。
- [x] `scripts/test-groups.py --verify`，server、world、vanilla misc 均为 0。
- [x] `gofmt`、`go vet ./...`、item/protocol/world 全包测试、全仓测试编译与文档链接检查。
- [x] `go test ./internal/server -run '(Fluid|Water|Environment|MobAITrace|NeutralMobAITrace|BrainFamilyTraceCoverage)' -count=1`。
- [ ] 本批 Linux/CGO race、官方实体物理逐帧对拍与真实服务器负载收益。

## 1.82 命令树/地图 NBT/组件校验/三维寻路代价与钓鱼幸运（2026-12-24）

- **P5 命令树与补全**：`commandArguments` 补齐 `say`/`teammsg`/`me`/
  `msg`/`tell`/`w`/`tellraw`/`spawnpoint`/`setworldspawn`/`difficulty`/
  `loot`/`function`/`advancement`/`recipe` 的结构化参数树，并扩展 `execute`
  的 `align`/`anchored`/`facing`/`in`/`if`/`unless`/`store` 分支；修复
  `commandSuggestions` 对末尾空格重复追加空参数导致 `/<cmd> <word> `
  的 current 下标偏移一位、补全候选全部错过的 bug；新增 loot/advancement/
  recipe/summon 候选测试（`commands_hints_test.go`）。
- **P5 `/summon` 非生物实体**：新增 `item_frame`/`glow_item_frame`（Facing/
  Rotation/Item 解析、朝向映射与追踪广播）与 `end_crystal`（末地水晶表、
  末地龙战重置）生成；新增回归测试。
- **P5 组件校验与访问器**：新增 `pot_decorations` 完整负载校验（数量、
  物品 ID、尾部字节）、`instrument` Holder 校验与 `InstrumentID`/
  `InstrumentName` 访问器、`lodestone_tracker` 尾部校验，并接入
  `WithRawComponents` 的 `rawComponentSafe`；新增组件往返/拒绝测试。
- **P5 地图 NBT 扩展**：`mapState`/`maps.json`/`data/map_<id>.dat` 新增
  `trackingPosition`、`unlimitedTracking`、`banners`（pos/Color/Name）与
  `frames`（Pos/Rotation/EntityId）双向读写；新增往返测试。
- **P5 方块实体容器边界**：`minecraft:shelf` 物品槽位上限补为 3；
  `block_entity_data` 合并补上 `pot_decorations` 列表；新增回归测试。
- **P2/P5 钓鱼幸运**：新增 `generic.luck` 属性（`luck`，协议属性 ID 17）
  接入 `/attribute`、更新属性包与 players.json 持久化；钓鱼幸运改为浮点
  `generic.luck + 幸运/霉运效果`，权重按原版 `floor(weight + quality*luck)`
  计算；新增属性命令与浮点权重测试。
- **P3 三维寻路代价模型**：新增 `Path3DCost`（Terrain/Openable/OpenableCost）
  与 `FindPath3DWithCosts`/`FindPath3DWithCostsInto`，保持 nil 代价与原
  `FindPath3D` 等价；新增地形绕行、开门代价绕行/唯一通路与 nil 等价测试。
  本机 Windows amd64 / i5-10210U 基准：
  `BenchmarkFindPath3DFlat` 14,604 ns/op（751 B/op，5 allocs/op），
  `BenchmarkFindPath3DFlatWithCosts` 34,604 ns/op（744 B/op，5 allocs/op）；
  带代价查询约慢 2.37×，为可选路径的额外回调成本，未做进一步优化。
- **验证**：`gofmt`、定向 `go test ./internal/server`、`go test ./internal/item`、
  `go test ./internal/world` 与相关基准；Windows 本地 `go test -race` 因
  `CGO_ENABLED=0` 未运行，race 需在 Linux/CGO CI 验证。
- **已知限制**：`item_frame` 生成仍不保存完整物品组件（只保留 ItemID），
  未实现 painting/area_effect_cloud/firework_rocket/fishing_bobber 的
  `/summon`；三维寻路的调用方尚未全部接入代价模型；未与原版逐帧对拍。

## 1.81 P1/P2/P3/P5 剩余边界（2026-12-24）

- **P1 方块/方块实体/命令数据**：玩家/生物头颅支持立式与墙面状态、朝向、
  支撑移除掉落和方块实体清理；容器槽位掉落统一为 `spawnContainerDrop`
  （中心抖动、随机水平速度、拾取延迟）；爆炸销毁特殊方块实体关闭观察
  窗口并保留内容物；`/data get|modify|remove block` 支持嵌套 profile、
  容器物品组件与讲台/营火/书架/合成器/唱片机等方块实体字段；新增
  `minecraft:block_entity_data` 组件在放置时合并 NBT；新增
  `internal/server/p1_residual_test.go`。
- **P2 钓鱼/载具/烟花**：浮标漂浮阶段接入水流漂移与气泡柱升降并同步位置；
  船在水面接入流体推动；爆炸按距离衰减伤害载具并下船清空 Set Passengers；
  烟花按 `hasEffects()` 过滤伤害爆炸组件、保留完整组件并携带随机寿命，
  修正贴边伤害小于 1 被跳过的问题；新增 `internal/server/p2_residual_test.go`。
- **P3 AI/寻路**：监守者新增 EMERGING/SNIFFING/ROARING Pose 元数据，旋风人
  新增 INHALING/LONG_JUMPING/SHOOTING Pose、长跳速度常量与风弹散布；猪灵
  以物易物改为 120 tick 欣赏延迟并同步状态，幼年猪灵/疣猪兽不主动参战，
  猪灵蛮兵参与疣猪兽狩猎；新增 `internal/server/p3_residual_test.go` 并更新
  既有交易测试 tick 数（`ai_trace.golden` 保持基线不变）。
- **P5 命令/组件/地图互操作**：`/summon` 的 `item` 解析完整物品组件，
  `tnt`/`item`/`experience_orb`/`vehicle`/投射物支持 Pos/Rotation/Motion/
  Age/PickupDelay/Value 等 NBT；协议 `minecraft:block_state` 组件校验解码；
  地图数据写出原版 `data/map_<id>.dat` 并在 `maps.json` 缺失时导入原版 NBT；
  新增 `internal/server/p5_residual_test.go`。
- **验证**：定向 server 测试、`internal/item`、`internal/protocol`、
  `internal/world` 及 `scripts/test-groups.py --verify`；未与真实客户端逐帧对拍。

## 1.80 协议头颅光照末影龙与 AI 残余（2026-12-24）

- **玩家头颅 profile**：新增 `minecraft:profile` 组件编解码（组件 ID 68）与
  皮肤属性序列化，充能苦力怕击杀玩家掉落的玩家头携带名称/UUID/属性；
  新增 `internal/item/profile_test.go` 与 `feature_gap_test.go`。
- **延迟光照调度**：`World.SetBlockDeferred` / `ProcessLightUpdates` 按 BFS
  预算分帧处理延迟方块光照变化；爆炸改用延迟路径，服务端每 tick 按预算
  广播 dirty chunk Light Update 并执行完整区块重发兜底；新增
  `internal/world/light_queue_test.go`。
- **末影龙细节**：水晶光束目标改用原版 `getEyeY = y + 8×0.85`；无存活水晶
  时盘旋目标切换到中圈节点 12..19。
- **验证补充**：`internal/server` 新增 fishing/firework 网络同步测试与
  explosion special drops 测试。
- **AI 细节**：监守者加入出土/嗅探/振动调查；旋风人射击高度、长跳吸气/
  滞空与净空检查；猪灵狩猎冷却与 8 格群体共享目标、幼年骑乘幼年疣猪兽；
  地表寻路接入水/岩浆/火焰/甜浆果丛/细雪/蜘蛛网/灵魂沙/岩浆块地形代价。
- **烟花伤害**：寿命结束按爆炸组件结算 5 格内衰减伤害。
- **玩家头方块链路**：玩家头放置为方块后把 `minecraft:profile` 写入方块
  实体，区块存储版本 v23 持久化，网络方块实体 NBT / `/data get block`
  暴露 profile，破坏与爆炸掉落还原物品组件；新增方块实体/放置/掉落测试。
- **爆炸特殊方块实体**：爆炸破坏装饰罐保留 `pot_decorations`，营火与合成器
  调用专属内容物掉落，避免运行时状态丢失；新增特殊方块实体爆炸回归测试。
- **网络级回归**：钓鱼浮标逐 tick Entity Position Sync 与入水音效、烟花
  爆炸伤害测试已新增；载具既有 Move Vehicle/船冰面网络测试保留。

验证：`go test ./internal/item ./internal/protocol ./internal/world -count=1`
通过；server 定向测试通过；完整 server 套件在 90s 超时于既有
`TestFetchMojangPlayerCertificateKeys` RSA 生成，未作为本轮失败。

## 1.79 功能/工程残余（2026-12-19）

- **C4 /data**：补齐 `/data modify` 的 `prepend`、`insert <下标>` 与
  `from` 形式；实体 Tags 保持列表顺序，越界/负数/不支持路径明确报错
  （`TestDataModifyTagsPrependInsertAndFrom`）。
- **C3 变体**：Axolotl 自然生成 4 种非蓝变体、繁殖 1/1200 蓝色或随机
  继承父母、元数据索引 17 与桶往返同步；Mooshroom 红/棕 1/1024 翻转、
  父母继承、剪取对应蘑菇、元数据/持久化；Llama 强度遗传；新增
  `TestBreedingVariantInheritanceRules`、
  `TestAxolotlMooshroomVariantMetadataAndPersistence`、
  `TestAxolotlBucketVariantSync`；更新 `ai_trace.golden` 两个 Axolotl
  场景（自然生成变体消费一次随机数）。
- **E1/E2**：`WritePacketWithCompression` 移除中间 frame 复制（同步写
  路径栈前缀 + 池化压缩缓冲）；`sessionOutput` 溢出批次复用批次缓冲
  （`appendSpill`），见 `PERFORMANCE.md`。
- **D5/E4**：更新 `todo-ai.md`、清理巡逻队长/Allay/AlterGround/变体/
  `/data` 过期注释，同步 NEXT_TODO/TODO/VANILLA_DIFF/PERFORMANCE。

验证：定向 server/protocol/worldgen 测试、WSL `-race` 定向测试、
`go vet`、`test-groups.py --verify`、`check_docs_links.py` 通过；
`TestMobAITrace` 更新 golden 后通过。

## 1.78 要塞末地传送门框架修正（2026-12-13）

- 修复要塞传送门房把 5×5 外圈四角也放成框架的问题；改为原版 12 个框架、
  四角留空，框架朝向环内。
- 新增结构测试：框架数必须为 12，且四角无框架。

验证：`go build ./...`、`go test ./internal/world/vanilla`（80s）通过；
`test-groups.py --verify` 退出 0。


## 1.77 P2 AI/战斗四项（2026-12-13）

- **寻路门/活板门**：开放节点代价、木门/栅栏门能力、活板门上下半格通行、
  开关门保持/超时/离开关闭；铁门不可开。
- **特殊 AI**：女巫饮用减速、末影人自发放置（canSurvive/实体碰撞/接线）、
  唤魔者尖牙 5+8/16 布局与恼鬼上限、劫掠兽咆哮伤害+击退、监守者
  AngerLevel 39/79 分档。
- **鞘翅**：原版速度迭代轨迹、烟花推进、撞墙损失速度伤害、摔落免疫/
  落地取消、玩家堆叠落地减免。
- **生成配额**：per-chunk 密度、类别计时、结构专属刷怪（要塞/神殿）、
  模拟距离过滤、原版 mobcap 近似。

验证：`go build ./...`、`go vet ...`、F46 定向测试、完整
`go test ./internal/server`（703s，跳过既有 4 项与偶发商人测试）、
`go test ./internal/world ./internal/world/vanilla` 通过；
`test-groups.py --verify` 退出 0。


## 1.76 音效/粒子二十项（2026-12-13）

- 方块放置/脚步/箱子开关/熔炉/火/营火/传送门音效与粒子。
- 雪球、药水、钓鱼、附魔台、末影人、附魔之瓶、盾牌、弩等
  音效或粒子残差，均有 `TestF45Fx*` 定向测试。

验证：`go build ./...`、`go vet ...`、F45 定向测试、完整
`go test ./internal/server`（304s，跳过既有 4 项与偶发商人测试）通过；
`test-groups.py --verify` 退出 0。


## 1.75 世界生成二十项（2026-12-13）

- 树/花/草/巨型蘑菇/仙人掌/甘蔗/南瓜/西瓜/海带/珊瑚/矿石/滴水石/
  紫水晶/冰/沙/黏土/砾石/雪的支撑、标签、跨区块、随机流与水位边界。
- 新增 `TestF43Feat*` 定向测试，disk golden 按新行为更新。

验证：`go build ./...`、`go vet ./internal/world/...`、F43 定向测试、
完整 `go test ./internal/world/vanilla`（77s）通过；
`test-groups.py --verify` 退出 0。


## 1.74 红石二十项（2026-12-13）

- 交互音效：拉杆、木/石按钮、比较器模式、中继器延迟、铜灯泡、活塞。
- 状态：锁定中继器禁止改延迟、火把熔断历史失效/清理、红石线 0–15 夹紧、
  钟上升沿供电/下降沿清零。
- 活塞推动：经验球、箭矢、矿车/船、点燃 TNT、落方块。
- 其余按钮/压力板/红石线边界共 20 项，均有 `TestF42Red*` 定向测试。

验证：`go build ./...`、`go vet ...`、F42 定向测试、完整
`go test ./internal/server`（296s，跳过既有 4 项与偶发商人测试）通过；
`test-groups.py --verify` 退出 0。


## 1.73 命令二十项（2026-12-13）

- `/execute`：函数宏参数、facing entity 默认 feet、条件无 run 用法。
- `/data`：Health/Food/Saturation 浮点后缀与 NaN 拒绝；标量拒绝 append/merge；
  get 数组下标路径标签。
- `/item`：modify block 后通知比较器。
- `/setblock destroy` 掉落容器内容物。
- `/summon` Health 后缀与 NaN 回滚。
- `/tp`：facing location/entity、默认 feet、保持朝向、execute in 维度。
- `/spreadplayers` 严格布尔；`/fill` 高度与标签过滤；`/clone` 重叠/高度/
  标签过滤；`/function` 宏名与布尔 1/0。

验证：`go build ./...`、`go vet ...`、F41 定向测试、完整
`go test ./internal/server`（417s，跳过既有 4 项与偶发商人测试）通过；
`test-groups.py --verify` 退出 0。


## 1.72 协议运行时接入二十项（2026-12-13）

- **Clientbound 运行时（10）**：open_book、ping、边界 center/lerp/size/
  warning×2、set_camera、chunk_cache_radius、simulation_distance 均接入
  对应命令/会话路径。
- **Serverbound 分发（10）**：query_block_nbt、set_difficulty、
  configuration_acknowledged、set_slot_state、query_entity_nbt、
  lock_difficulty、pick_item_from_block、pick_item_from_entity、pong、
  advancement_tab 均加入会话分发。其中 difficulty/lock 有真实状态变更，
  8 项为显式解析后忽略，等待 NBT 回包/Crafter/选取映射/页签回包编码器。

验证：`go build ./...`、`go vet ...`、F40 定向测试、完整
`go test ./internal/server`（441s，跳过既有 4 项与偶发
`TestWanderingTraderSpawnedOffersOpenTradeWindow`）通过；
`test-groups.py --verify` 退出 0。`test-groups.py --verify` 退出 0。


## 1.71 协议包二十项（2026-12-13）

- **客户端包编码（10）**：open_book、ping、set_border_center、set_border_lerp_size、
  set_border_size、set_border_warning_delay、set_border_warning_distance、
  set_camera、set_chunk_cache_radius、set_simulation_distance；加入 packet audit 表。
- **服务端包解析（10）**：query_block_nbt、set_difficulty、configuration_acknowledged、
  set_slot_state、query_entity_nbt、lock_difficulty、pick_item_from_block、
  pick_item_from_entity、pong、advancement_tab；加入 serverbound audit 表。

验证：`go build ./...`、`go vet ./internal/protocol`、`go test ./internal/protocol`
（含 F39 定向）通过；`test-groups.py --verify` 退出 0。未改 server 运行路径，
未运行完整 server 套件。


## 1.70 命令/AI/存档十五项（2026-12-13）

- **命令（5）**：`/time` 溢出/CAS；`/weather` 类型优先校验；`/gamemode`
  目标补全；`/difficulty` 查询用法；`/seed` 多余参数拒绝。
- **AI（5）**：苦力怕膨胀衰减；骷髅射击侧移；蜘蛛贴墙攀爬；末影人放置
  携带方块；僵尸破坏海龟蛋。注意：step 函数尚未接入 tickMobs。
- **存档（5）**：末影箱槽位清洗；效果边界；配方名规范化；进度条件合并；
  统计重复键 last-wins。
- **结构（5，已回退）**：村庄/前哨站/神殿/府邸/远古城市改动导致
  `TestVillageJigsawMatchesVanilla` 回归（pieces 147 vs 174），整批回退。

验证：`go build ./...`、`go vet ...`、`go test ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（427s，跳过既有
问题）通过；`test-groups.py --verify` 退出 0。结构批未保留。


## 1.69 天气/状态/资源包/边界二十项（2026-12-13）

- **天气（5）**：降雨火焰浇灭（不受 infiniburn 影响）；降雪只冻结水源；
  闪电火排程与灵魂火；睡眠跳到清晨并放晴；光照传感器状态/排程（连续
  状态区间测试暂停，待 registry 顺序复核）。
- **状态（5）**：协议版本回退；玩家 sample/online；server-icon favicon；
  协议不匹配提示；JSON 转义与超长降级。
- **资源包（5）**：配置阶段 Push；prompt/forced；hash/UUID；客户端 status；
  必需包拒绝断开。
- **世界边界（5）**：伤害缩放/0 系数；收缩 lerp 时长；命令不打断收缩；
  玩家位置夹取；全玩家边界广播。

验证：`go build ./...`、`go vet ...`、F37 定向测试通过。全量 server
在 415s 运行时发现 `TestWeatherExtinguishesFire` 回归，修复后定向测试
通过；修复后未重新执行完整 server 套件，剩余全量结果未验证。


## 1.68 交易/铁砧/酿造/食物二十项（2026-12-13）

- **交易（5）**：成交奖励 3+nextInt(4) 经验；失站村民重认同职业工作站；
  需求价格公式与成交后 updateDemand；流浪商人不受村庄英雄折扣；成交
  `entity.villager.trade` 音效。
- **铁砧/附魔（5）**：附魔台青金石支付与创造豁免；普通书转附魔书保留
  组件；铁砧复合 `custom_name`；12% 损坏随机边界；铁砧/砂轮结果槽
  Shift 整栈写回。
- **酿造/药水（5）**：喷溅距离缩放；喷溅水瓶 AOE/灭火；滞留命中交给
  效果云；效果云 10 tick 等待/600 tick/半径衰减；槽位变化刷新比较器。
- **食物/钓鱼（5）**：河豚/腐肉/生鸡肉/蜘蛛眼/毒马铃薯概率效果；进食
  动画时长；宝藏附魔书等级预算；鱼桶返还空桶；营火熟鱼。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（875s，跳过既有
网络/容器/织布机/结构命令用例）通过；`test-groups.py --verify` 退出 0。
未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.67 统计/实体元数据/世界生成/协议二十项（2026-12-13）

- **统计（5）**：Client Status action 1 请求应答；Award Statistics 0x03；
  分类/自定义统计按注册名持久化；行走/飞行/游泳距离；跳跃/掉落/死亡计数。
- **实体元数据（5）**：Pose 迟到跟踪补发；Player Input 即时同步姿态/flags；
  living flags 与主手；共享 flags 集中编码；元数据可选包不再截断后续字段。
- **世界生成（5）**：晶洞内层/裂纹比例；sculk patch/catalyst；矿脉空气
  暴露/深层变种；植被/树密度边界与通用世界底部校验。
- **协议（5）**：Client Information view_distance 接入区块重排；Player
  Movement Flags；Swing Arm 广播；Spectate 目标校验；Seen Messages 校验。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（826s，跳过既有
网络/容器/织布机/结构命令用例）通过；`test-groups.py --verify` 退出 0。
未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.66 红石/AI/进度/世界生成二十项（2026-12-13）

- **红石（5）**：红石火把强充能上方；探测铁轨强充能下方；比较器读取
  堆肥桶/蛋糕模拟输出；粘性活塞失败拉取时同步移除活塞头。
- **AI（5）**：村民工作/休息日程；铁傀儡巡逻；灾厄村民攻击村民；
  蜜蜂夜间/降雨回巢；猪灵狩猎疣猪兽。
- **进度（5）**：`changed_dimension` 触发器；`rewards.function`；Update
  Advancements 增量包；`announce_to_chat`；完整进度树快照。
- **世界生成（5）**：`pointed_dripstone` 原版柱生成；下界熔岩上方
  `cave_air`；carver `replaceable` 标签；`ConstantHeight`；`TrapezoidHeight`
  的 `plateau`。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（386s，跳过既有
网络/容器/织布机/结构命令用例）通过；`test-groups.py --verify` 退出 0。
未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.65 群系/结构/协议/容器二十项（2026-12-13）

- **群系/地表（5）**：降水三态 API；高度调整温度 80 格阈值；legacy 维度
  列采样高度；参数表↔气候表构建期校验；`biome_is` 引用校验。
- **结构（5）**：林地府邸走廊/楼梯；雪屋地下室；海底废墟 cold RotProcessor；
  trail_ruins `start_height` 叠加；试炼密室 `dimension_padding`。
- **协议（5）**：Player Abilities 飞行切换；Custom Payload/Brand；Chat Ack；
  Bundle Item Selected；Ping Request/Pong Response。
- **容器（5）**：双箱 54 格合并；漏斗跳过合成器禁用槽；交易窗口快速移动/
  数字键；潜影盒玩家槽位边界；双击收集跳过结果槽。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（跳过基线
`TestPlaceStructureCommand` 与既有网络/容器/织布机抖动用例）315s 通过；
`test-groups.py --verify` 退出 0。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.64 寻路/命令/世界生成/存储二十项（2026-12-13）

- **寻路（5）**：洞穴 3D 网格支撑；门/栅栏门交互；飞行节点净空；卡住
  侧移清理旧路径；跳跃代价与水面/水域寻路。
- **命令（5）**：`/execute facing`/`anchored` 边界；`/data` 复杂路径；
  `/attribute` 修饰符边界；补全与错误反馈。
- **世界生成（5）**：canyon 垂直半径不再错误乘水平因子；深海废墟群系
  温度模板；沉船搁浅模板选择；树跨区块读取邻区；Xoroshiro
  nextIntBetweenInclusive。
- **存储（5）**：实体装备完整字段；马跳跃强度/史莱姆体型；玩家属性
  修饰符/重生点兼容；旧字段缺省回退。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world
./internal/world/vanilla`、`go test ./internal/server`（跳过基线
`TestPlaceStructureCommand` 与既有网络/容器/织布机抖动用例）通过；
`test-groups.py --verify` 退出 0。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.63 告示牌/书/旗帜/地图二十项（2026-12-13）

- **告示牌（5）**：Sign Update 解析；Open Sign Editor；前后文本与格式过滤；
  Block Entity Data 同步；染料/发光/蜡封与文本持久化、破坏清理。
- **书与笔（5）**：Edit Book 解析；无标题编辑 writable_book_content；签名
  成书；讲台/雕纹书架兼容；组件往返持久化。
- **旗帜/织布机（5）**：组件写入先校验；两个图案访问器一致；非法客户端
  组件不落地；织布机 6 层上限与选择边界；复制/盾牌配方同上限。
- **地图/制图台（5）**：玩家图标只来自携带者；无携带者清空图标；制图台
  只接受 filled_map；缩放/锁定通知全部携带者；空地图转填充地图保留组件。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world/vanilla`、
`go test ./internal/server`（跳过基线 `TestPlaceStructureCommand` 与两个
既有网络/容器抖动用例）481s 通过；`test-groups.py --verify` 退出 0。
未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.62 铜箱子/收纳袋/结构/交互二十项（2026-12-13）

- **铜箱子（5）**：8 个氧化/打蜡变体共用 27 格箱子容器；比较器；漏斗
  插入/抽取；铜傀儡从铜箱子取物；氧化/打蜡转换保留库存。
- **收纳袋（5）**：按下标取出条目；服务端选中条目；长按每 2 tick 连续
  取出；存入/取出音效；窗口右键存入。
- **结构（5）**：ancient_city start_jigsaw 锚定；trial_chambers pool_aliases；
  ruined_portal 非空气 protected/lava 边界；林地府邸 3×3 房间网格；
  jigsaw start_height absolute/uniform 不再 +1。
- **方块/物品交互（5）**：锹削雪层/整平；斧头去皮；剪刀雕刻南瓜；
  剪刀切换绊线 disarmed。

验证：`go build ./...`、`go vet ...`、`go test ./internal/item
./internal/protocol ./internal/registry ./internal/world/vanilla`、
`go test ./internal/server`（跳过基线 `TestPlaceStructureCommand` 与两个
既有网络/容器抖动用例）325s 通过；`test-groups.py --verify` 退出 0。
未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.61 移动/战斗/AI/世界生成二十项（2026-12-13）

- **玩家移动（5）**：`fall_damage_resetting` 标签覆盖；气泡柱/粉雪重置摔落；
  潜行边缘仅在地面生效；方块状态摔落倍率；相关回归。
- **战斗（5）**：三叉戟 10 tick 最低蓄力；无水域激流拒绝投掷；弓满蓄力
  暴击；穿透箭连续命中玩家；不死图腾先清空效果。
- **特殊 AI（5）**：监守者声波穿墙；旋风人跳跃落点碰撞；唤魔者固定 3 只
  恼鬼；劫掠兽咆哮 AoE；末影龙 40 tick 起飞阶段。
- **世界生成（5）**：monster_room 箱子/刷怪笼方块实体；sculk extra_rare_
  growths int provider；large_dripstone 配置搜索范围；root_system 垂直空间；
  pointed_dripstone 含水。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
333s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.60 进度/记分板/战利品/配方二十项（2026-12-13）

- **进度触发器（5）**：consume_item、placed_block、bred_animals/tame_animal、
  villager_trade、changed_dimension/slept_in_bed。
- **记分板统计（5）**：stat.useItem、stat.mineBlock、stat.killEntity、
  死亡/玩家击杀、记分板显示与同步边界。
- **战利品函数（5）**：set_damage、set_count/add、enchant_randomly（含
  附魔标签展开）、set_name/components、survives_explosion/looting 条件。
- **配方书（5）**：获得材料/使用工作台解锁；配方书点击合成；熔炉/烟熏炉/
  高炉配方书；配方解锁持久化。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
328s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.59 效果/农业/天气/容器二十项（2026-12-13）

- **状态效果/药水（5）**：饥饿疲劳、饱和恢复；亡灵治疗/伤害反转；喷溅/
  滞留药水覆盖生物；钓鱼幸运/霉运影响战利品。
- **农业/骨粉（5）**：可可豆单级骨粉；西瓜/南瓜茎 farmland/泥土支撑与
  光照门槛；竹子 16 格骨粉上限；垂泪藤/缠怨藤骨粉；甘蔗三格上限回归。
- **天气/火焰（5）**：闪电点火要求完整顶面；雨天阻止火焰蔓延；新火方块
  自行排程计划刻；雪层支撑黑名单/白名单；雪融化覆盖下界/末地。
- **容器/漏斗（5）**：信标不参与搬运；合成器仅输入槽；潜影盒拒绝嵌套；
  箱子矿车/箱子船窗口事务；讲台窗口与漏斗同步。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
406s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.58 钓鱼/载具/红石/附魔二十项（2026-12-13）

- **钓鱼（5）**：靠近阶段鱼群粒子；宝藏随机附魔池；抛竿时捕获海之眷顾/
  鱼饵；鱼竿 0/1/2/3/5 分档耐久；open_water 5×5×4 与流动水/waterlogged
  边界。
- **载具（5）**：船/矿车推动玩家与生物；坡道与上下平轨/弯轨衔接；载具
  40 点受击耐久与创造模式无掉落；普通船双乘客座位；载具速度/OnGround
  与漏斗矿车库存持久化。
- **红石（5）**：信号源集合补齐；二极管 TickPriority 三档；校准幽匿
  传感器输入面不输出；活塞不推动旁观者/方块实体；相关回归测试。
- **附魔（5）**：穿刺近战伤害；冰霜行者免疫 hot_floor；Wind Burst 冲量/
  击退/音效粒子；Quick Charge 线性冷却；荆棘每件独立掷骰与耐久损耗。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
320s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.57 实体交互二十项批次（2026-12-13）

- **Copper Golem（5）**：铜箱子取物最多 16 件；投递目标修正为木箱/陷阱箱；
  雕像 pose/facing/waterlogged；剪刀取天线（仅雷针上）；雷击重置氧化计时。
- **Allay（5）**：liked_player 记忆/免伤；优先投递给 liked_player；同类
  合并与 60 tick 拾取冷却；手持物品装备同步；6000 tick 复制冷却与持久化。
- **Armor Stand（5）**：装备槽交互/ShowArms/DisabledSlots；flags/姿态/
  隐身；`/data` 与 entities.json；攻击掉落/无生命伤害；发射器装备。
- **Painting（5）**：完整墙面矩形与 placeable 变体选择；多格画 AABB /
  支撑破坏；攻击掉落与创造模式无掉落；Add Entity block_pos/朝向；放置
  朝向/音效/消耗。另修复 `refreshPaintingsAt` 在持有 entityMu 时重入
  导致的死锁（TryLock 跳过嵌套刷新）。

验证：`go build ./...`、`go vet ...`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
324s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.56 实体/商队二十项批次（2026-12-13）

- **Happy Ghast（5）**：幼年 Ghastling/成长与 Baby 元数据；body 挽具装备；
  4 乘客座位；挽具后 Move Vehicle 飞行控制；云层/降水连续治疗。
- **Mannequin（5）**：hidden_layers 可见掩码语义；Profile 线上布局；
  描述/hide_description；equipment data 合并/清空/持久化；LivingEntity
  受伤/死亡/空掉落路径。
- **Creaking（5）**：心脏绑定恢复；34 格绑定边界；注视冻结/雕刻南瓜免疫/
  攻击冷却；夜晚心脏自然生成；心脏破坏/无掉落/0 经验。
- **Wandering Trader（5）**：9 条原版报价池与不补货；交易经验球；夜晚
  隐身/白天牛奶；敌对生物规避；商队羊驼自动牵引。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
348s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.55 1.21.11 新生物批次（2026-12-13）

按四种新生物各 5 项推进，累计 20 个可独立测试的功能块：

- **Nautilus（5）**：离水氧气/溺水；pufferfish 驯服与鱼桶返还；驯服后
  上鞍骑乘；冲刺/DASH/骑手 Breath of the Nautilus；nautilus_food 繁殖。
- **Zombie Nautilus（5）**：只攻击水中的河豚并反击；ChargeAttack 伤害/
  冷却/击退；驯服后无鞍骑乘；nautilus armor body 槽；腐肉掉落、属性与
  不会幼年。
- **Parched（5）**：弓箭射程/伤害；普通/困难射击冷却；命中施加 Weakness；
  Weakness 免疫；Weakness 药箭掉落；最大生命修正为 16。
- **Camel Husk（5）**：双乘客骑乘；CamelHusk 冲刺音效；rabbit_foot 治疗
  且不繁殖；交互设置 PersistenceRequired；被动/无近战属性修正。

验证：`go build ./...`、`go vet ...`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）
276s 通过；`test-groups.py --verify` 退出 0。未运行完整 `-race`
（本机 cgo/GCC 不可用）。


## 1.54 第三批二十项功能（2026-12-13）

- **容器/红石（5）**：雪球/雪块叠加雪层到 8 层；漏斗向空唱片机插唱片；
  漏斗向空讲台插成书；陷阱箱打开时相邻红石供电；架子内容变化下发
  Block Entity Data（Items）。
- **废弃传送门（5）**：gold/lava/netherrack rule processor；can_be_cold
  岩浆转下界岩/岩浆块；postProcess 标记随结构缓存恢复；air pocket
  受 protected_blocks/lava_submerged 约束；BlockAge 随机源改为
  LegacyRandomSource 并补模板 air 覆盖规则。
- **AI/袭击（5）**：监守者响应方块/投射物振动累积 anger；成年猪灵拾取
  金锭以物易物；袭击 Boss 血条按存活袭击者推进并在失败当 tick 移除；
  凋灵按 `wither_immune_to` 免疫溺水；龙息云作为独立 area_effect_cloud
  实体下发并在过期/采集/龙死亡时移除。
- **战斗/玩家（5）**：穿透箭无视盾牌；盾牌格挡不再施加击退/插箭/附加
  效果；激流弹射粒子与拖尾；鞘翅撞墙伤害；重锤下落攻击音效/粒子。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）通过；
`test-groups.py --verify` 退出 0。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.53 第二批二十项功能（2026-12-12）

- **苔藓/架子（5）**：苔藓骨粉生成短草、杜鹃花丛、苔藓地毯、高草；架子
  潜行右键单件搬运，普通右键整组。
- **动物元数据/持久化（5）**：驯服狼最大生命 40（按 1.21.11 `cxu.gP`，
  不是旧版 20）；猫项圈颜色元数据与染料改色；马铠/羊驼地毯 body 装备标签
  收紧；犰狳蜷缩/窥视状态持久化；骆驼冲刺冷却持久化。
- **游戏机制（5）**：酿造台龙息 remainder 回玻璃瓶/掉落；切走鱼竿时浮标
  清除且不扣耐久；玩家拴绳右键栅栏生成 leash_knot；铜栏杆与铁栏杆互连；
  潮涌能量挖掘/水下氧气覆盖测试。
- **AI/实体（5）**：女巫远距离自饮迅捷；箭矢命中僵尸触发困难增援；袭击
  队长 `DATA_IS_CAPTAIN` 元数据；猫对幻翼嘶嘶/躲避；玩家投掷物激怒监守者。

验证：`go build ./...`、`go vet ...`、`go test ./internal/protocol
./internal/registry ./internal/world/vanilla`、`go test ./internal/server`
（跳过基线 `TestPlaceStructureCommand` 与两个既有网络/容器抖动用例）通过；
`test-groups.py --verify` 退出 0。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.52 二十项功能批次（2026-12-12）

按四个子系统各 5 项推进，累计 20 个可独立测试的功能块：

- **试炼刷怪笼/宝库（5）**：生成失败进入 cooldown 方块状态并持久化；
  中断的 Starting 恢复；宝库 ejecting 结束复位 inactive；不祥物品生成器
  未加载区块暂停倒计时；奖励生成失败保持 waiting 并下一 tick 重试。
- **Allay/铜傀儡（5）**：Allay 到期优先放入 8 格内玩家物品栏，剩余掉落；
  不安全落点保留携带物品；Allay 携带/倒计时持久化；铜傀儡携带、氧化、
  打蜡状态持久化；铜傀儡支持全部铜箱子变体投递，满箱不丢失。
- **末影龙/末地（5）**：栖息 Y 按出口传送门/地形计算；水晶光束使用龙眼
  高度；出口传送门/龙蛋按地形高度；光束按水晶位置广播；龙死亡清除光束。
- **废弃传送门 processor（5）**：mossiness、blackstone 替换、air pocket、
  overgrown 表面、vines；并接入 setup processor 与 postProcess。

验证：`go build ./...`、`go vet ./internal/server ./internal/world/...
./internal/registry`、`go test ./internal/protocol ./internal/registry`、
`go test ./internal/world/vanilla`、`go test ./internal/server`（跳过基线
`TestPlaceStructureCommand` 及两个既有网络/容器抖动用例）通过；
`test-groups.py --verify` 退出 0。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.51 碰撞/末地/CI 修复批次（2026-12-12）

- **末地传送门框架卡玩家**：框架碰撞盒由误生成的 15/16 改为原版 13/16；
  `eye=true` 仍取底座 13/16。新增 `TestShapeEndPortalFrameBase` 与站在框架
  顶面水平移动的玩家回归测试。
- **末地水晶高度**：不再使用固定 `dragonCrystalHeight`；`dragonCrystalY`
  读取末地已加载列最高固体方块，水晶放在柱顶上一格，无世界数据时回退旧值。
  新增 `TestDragonCrystalUsesPillarTop`。
- **苔藓放置**：新增 `TestPlaceBlockOnMoss`，覆盖 moss_block、moss_carpet、
  pale_moss_block、pale_moss_carpet 四种表面及“禁止被误判为可替换方块”；
  当前实现通过，若客户端仍有特定物品/朝向问题需要坐标复现。
- **CI 测试分组**：更新 `scripts/test-groups.py`，把新增 AI、攻击距离、制图台、
  Cookie、回归修复、创造组件、湖/废弃传送门、biome_set 等测试归入既有分组；
  `py -3 scripts/test-groups.py --verify` 现在 server/world/vanilla 的 misc
  均为 0。

验证：`go build ./...`、`go vet ...`、`go test ./internal/registry`、
`go test ./internal/world/vanilla`、`go test ./internal/server`（跳过基线已有的
`TestPlaceStructureCommand`）通过；`test-groups.py --verify` 退出 0。


## 1.50 优先修复批次（2026-12-12）

- **旁观者穿墙/飞行**：切换游戏模式时补发 Player Abilities（包 ID 0x3E）；
  旁观者 flags=0x07（invulnerable+flying+allow flying），创造模式 0x0F；
  旁观者不再应用潜行边缘钳制。客户端现在能收到原版能力状态进入无碰撞飞行。
- **悬空岩浆湖**：修正 `placeLake` 的 `pos.below(4)`、barrier/fluid 层次与
  `CAVE_AIR` 上半形状；写入前逐列校验最低流体层下方为实心，无支撑时整湖
  放弃；同步更新 lake 地物家族 golden。
- **废弃传送门覆盖草方块**：解析 `ruined_portal*.json` 的 `setups`，按 weight
  选择 underground/on_land_surface/partly_buried/in_mountain/on_ocean_floor/
  in_nether，并按原版公式投影起点；underground 模板不再出现在草方块地表。
  `mossiness/overgrown/vines/blackstone` 等 processor 仍待补。
- **僵尸/苦力怕概率行为**：僵尸增援改为困难难度 + `spawn_reinforcements`
  属性概率 + 7–40 格落点采样，锁外生成；困难僵尸可累计 240 tick 破坏关闭
  木门（每 20 tick 敲门事件/破坏进度，铁门不破）。苦力怕反编译未发现新的
  未实现概率逻辑，已有猫躲避保留。

验证：`go build ./...`、`go vet ./internal/server ./internal/protocol
./internal/world/...`、`go test ./internal/protocol`、`go test
./internal/world/vanilla`、`go test ./internal/server`（跳过基线已有的
`TestPlaceStructureCommand`）通过。未运行完整 `-race`（本机 cgo/GCC 不可用）。


## 1.49 生物 AI 残差批次（2026-12-12）

在 §1.48 之后补四处 AI 可观察行为，全部有定向测试：

- 普通生物初次选择最近玩家时要求方块视线；被墙挡住时改选更远但可见玩家，
  HurtBy/保留目标/主人保护不受限制（原版 `NearestAttackableTargetGoal`
  `mustSee` 的近似，3D DDA + 碰撞形状）。
- 苦力怕在 6 格内躲避猫/豹猫；已点燃的苦力怕保持引信，不取消爆炸。
- Allay 朝掉落物飞行改用 3D 空气 A*，门洞拐角先单轴移动，找不到路径时
  原地等待，不再直线穿墙。
- 女巫远程攻击按 1.21.11 `Witch.performRangedAttack` 分支选择缓慢/中毒/
  虚弱/伤害药水；自饮期间不投掷。目标距离 >11 的迅捷自饮仍未实现。

验证：`go build ./...`、`go vet ./internal/server`、`go test ./internal/server`
（跳过基线已有的 `TestPlaceStructureCommand` 失败）通过；定向测试与
`-run` 组合通过。未运行完整 `-race`（本机 cgo/GCC 不可用）。
新增文件：`ai_target_sight.go`、`ai_creeper_avoid.go`、`ai_allay_flight_test.go`、
`ai_witch_potion_test.go` 及对应测试。


## 1.48 第五十项功能批次（2026-12-12）

本批按 10 组、每组 5 项推进，累计新增/补齐 **50 个可观察功能块**。
验证：`go build ./...`、`go vet ./internal/server ./internal/protocol ./internal/world/...`、
各批次定向测试通过；未运行全量 `go test ./...` / race。

1. 实体与交互：铁傀儡铁锭修复、海豚恩惠、蜂箱破坏释放激怒蜜蜂、疣猪兽转化音效、鹦鹉跳舞元数据。
2. 方块：刷子考古、岩浆炼药锅节奏回归、望远镜 scoping、架子存储、干燥恶魂水合复活。
3. 命令：`/version`、`/transfer`、`/fillbiome`、`/place feature`、`/place structure`。
4. 战斗：盾牌 3D 锥形格挡、弓/弩/三叉戟使用标志、激流碰撞、攻击距离校验、实体顶摔落减免。
5. AI：村民 gossip/铁傀儡、炽足兽寒冷、铜傀儡拾取、铜傀儡投递、狼尾巴生命元数据。
6. 协议：Cookie Request/Response、Server Links、Use Item yaw/pitch、创造槽完整组件保留。
7. 树木：2×2 巨型橡木/云杉/丛林/深色橡木、红/棕巨型蘑菇骨粉生长。
8. 命令/数据：`/item modify`、`/data` 嵌套路径、`/recipe` 解锁持久化、`/fetchprofile`、`/place jigsaw`。
9. 方块/红石：铜栏杆连接、铜灯笼、铜火把、架子 side_chain/powered、幽匿新增振动源。
10. 持久化与内容：试炼刷怪笼状态、宝库按玩家奖励、制图台地图缩放/锁定、地图克隆共享、铜傀儡氧化/打蜡/刮削/雕像。

已知限制：铜傀儡雕像固定 standing pose；试炼刷笼重启后实体 ID 可能重排；制图台地图更新只立即发给取走者；
部分 `/place` 与振动/铜方块状态为近似实现，详见对应源文件注释与测试。


## 1.46 夜间第十批 5 个功能块（2026-12-11）

在 §1.45 的累计 211 项之后继续完成 5 个功能块，累计 **216** 个功能块。

- `/loot insert|replace block`：insert 把抽取结果放入方块容器（溢出掉落），
  replace block 替换指定数字槽（空表清空槽位）；容器/槽位/未知表均有校验。
  `/loot` 补全仍只提示 give/spawn，溢出掉落为固定方块中心。
- Update Attributes（0x81）：新增协议编码器（entityID、属性 holder+base+
  UUID/amount/operation 修饰符，详见 `docs/PACKET_ORACLE.md` 129 行），
  属性 base/修饰符变化时向玩家发送；`/attribute max_health` 修改解除限制，
  降低上限仍同步 Set Health。属性注册表顺序使用 1.21.11 内置顺序回退。
- 流浪商人生命周期：24000 tick 基础冷却 + 0–12000 随机抖动，在玩家 24–48
  格安全地面生成 1 名；48000 tick 寿命或 128 格远离玩家时下架并关闭交易
  窗口；peaceful/mobsEnabled/邻近已有商人门控，最多 1 名。状态不持久化。
- 流体表面修复：`fluidTopAboveBox` 不再把与盒底齐平的流体顶面算作相交
  （对齐原版 1e-3 内缩语义），避免零高度方块污染流动推力平均；含水方块
  水位/碰撞测试补齐（8/9、流动 level 1–7、齐平边界）。
- 蝌蚪成长：24000 tick 后蝌蚪替换为青蛙，按所在地群系选择 warm/cold/
  temperate 变体，保留位置/朝向/自定义名并清理旧跟踪；计时器不持久化，
  桶交互不变。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 协议审计/布局、属性包、`/loot`、流浪商人、流体、蝌蚪定向测试通过
- `test-groups.py --verify`：server 1941，misc=0
- 远端 `mi` 全量 r10full 待结果；本批定向 `-race` 待执行


## 1.45 夜间第九批 4 个功能块（2026-12-11）

在 §1.44 的累计 207 项之后继续完成 4 个功能块，累计 **211** 个功能块。
本批另评估“活塞推动方块实体”任务：该行为在原版 Java 中不可用，属于
非原版扩展，已拒绝合入，不计数。

- `/item replace`：支持 entity/block 两种目标；entity 支持 hotbar/inventory/
  weapon.mainhand/offhand/armor.* 与原始槽位，block 支持数字槽位并校验容器
  槽数；数量钳制、未知槽/物品报错。未实现 `/item modify`、组件语法、已打开
  窗口的实时重同步；漏斗/酿造等运行时状态容器写回可能延迟。
- 村民元数据：新增 `DATA_VILLAGER_DATA`（index 18、serializer 18）编码器，
  Holder 线上值为注册表 ID+1；同步职业/等级/类型并在生成、追踪、变化时
  广播。静态注册表缺失时使用 1.21.11 内置职业/类型顺序回退，客户端可正确
  显示职业外观。未实现村民类型随群系变化/职业方块变更动画。
- `/advancement grant` 奖励：grant 全部/单 criteria 后只在“新完成”时发放
  经验/战利品/配方奖励；重复 grant 不重复，revoke 后重新完成可再次领取。
- 掠夺者巡逻队：按 1200–2400 tick 冷却在玩家 26–46 格附近生成 2–4 名
  掠夺者，首个为队长；受 peaceful/doMobSpawning/mobsEnabled 与邻近袭击/
  巡逻抑制，最多 2 队。队长死亡沿用 Bad Omen 路径，不自动开袭击。无队长
  旗帜视觉、村庄规避或离线持久化。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 协议审计与 `VillagerData` 布局测试通过
- 定向测试：ItemReplace、VillagerMetadata、Advancement grant rewards、
  Patrol 全部通过
- `test-groups.py --verify`：server 1915，misc=0
- 远端 `mi` 全量 r9full 待结果；新增测试定向 `-race` 待执行


## 1.44 夜间第八批 6 个功能块 + 1 个修复（2026-12-11）

在 §1.43 的累计 201 项之后继续完成 6 个功能块，累计 **207** 个功能块；
另修复讲台窗口切换的真实缺陷（翻页同步本身已存在，不重复计数）。

- `/loot give|spawn`：向目标玩家发放/在坐标生成战利品表产物，支持懒加载
  数据包表、目标选择器、背包溢出掉落；未知表报错。roll 上下文为空，
  实体条件类条目不会命中。
- 实体战利品表：怪物死亡时若存在 `minecraft:entities/<kind>` 表，则用
  roll 结果替换硬编码掉落，否则完全保留旧行为；支持 killed_by_player/
  luck 上下文，遵守 doMobLoot/幼年规则。首次死亡会做一次 data pack 扫描。
- 进度位置触发：新增 `enter_block` / `location` 条件（block/state、
  dimension/biome/position），加载时按 trigger 建索引，避免每 tick 全表
  扫描；完成时复用经验/战利品/配方奖励。block tag/NBT 等复杂 predicate
  保守不匹配。
- 下界传送门实体：怪物/掉落物在传送门内累积 20 tick 后传送，使用既有
  1:8 坐标/寻门/建门逻辑，实体类型与物品堆保持不变；每实体 300 tick
  冷却避免回环。延迟为近似值，带玩家乘客的怪物跳过。
- 树苗长树：橡木/白桦 4–6 原木 + 团块树冠，云杉 5–7 原木 + 锥形树冠
  （含树顶叶）；随机刻 1/7、骨粉 100%（原版约 45%，已记录近似），要求
  `#minecraft:dirt` 土壤、体积为空气/树叶且区块已加载。
- 气泡柱：灵魂沙柱向上、岩浆块柱向下，支持怪物/掉落物与服务端玩家
  物理回退；柱外保持原行为，速度有上限与阻尼。玩家正常在线时仍以客户端
  位置为准。
- 讲台修复：打开其它容器时关闭旧讲台窗口，防止新窗口编号的按钮包被旧
  讲台状态误处理；翻页数据槽同步与页码写回已有实现。新增页码/越界/窗口
  切换回归测试。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 定向测试：Loot 命令/实体表、Advancement 位置触发、实体传送门、
  树苗、讲台页、气泡柱全部通过
- `test-groups.py --verify`：server 1898，misc=0
- 远端 `mi` 全量 r8full3：server 368.4s / protocol 0.6s 通过
- 本批新增测试定向 `-race`：102.7s 通过


## 1.43 夜间第七批 4 个功能块（2026-12-11）

在 §1.42 的累计 197 项之后继续完成 4 个功能块，累计 **201** 个功能块。
本批另确认“铁砧成本窗口属性”已由既有实现覆盖，未重复计为新增。

- 进度配方奖励：新完成进度按 `rewards.recipes` 逐条调用既有 Recipe Book
  Add 路径解锁（与 `/recipe give` 同语义）；未知配方忽略。当前玩家模型没有
  独立的已解锁集合，重进仍发送全部配方。
- 战利品 `enchant_randomly`：支持 options/only_compatible，默认从全部附魔
  随机选一个并按等级上限均匀附魔；普通书转为附魔书；未知/不兼容/不可附魔
  物品保守跳过。数据包标签选项形状暂不支持。
- 豹猫信任/鹦鹉模仿/狼抖水：喂生鳕鱼/鲑鱼按 1/3 建立非驯服信任并停止躲避；
  鹦鹉在 20 格敌对生物附近按 100 tick 冷却播放 imitate 音效，坐下不播放；
  湿狼上岸播放 `entity.wolf.shake` 并清湿身（40 tick 冷却）。豹猫信任尚未
  写入 entities.json，狼湿身只建模水体不含雨。
- 藤蔓生长：`minecraft:vine` 随机刻按面向掩码向相邻实心面扩散/向上生长；
  `weeping_vines`/`twisting_vines` 按 age 上限 25 向下/向上生长，只进入空气；
  新藤蔓立即登记随机刻并广播。原版逐分支概率未反编译对拍，已按近似记录。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 定向测试：AdvancementRecipeReward、LootEnchantRandomly、Ocelot/Parrot/
  WolfShake、Vine/Weeping/Twisting 全部通过
- `test-groups.py --verify`：server 1856，misc=0
- 远端 `mi` r7full 待最终结果；r6full（round 6）358.8s 通过


## 1.42 夜间第六批 8 个功能块（2026-12-11）

在 §1.41 的累计 189 项之后继续完成 8 个功能块，累计 **197** 个功能块。

- 进度持久化与战利品奖励：`players.json` 新增可选 `advancements`（id +
  已完成 criteria），读取时丢弃未知进度；新完成进度按 `rewards.loot` 抽取
  并放入背包/溢出掉落，经验奖励仍只发一次。奖励未覆盖 recipe/function。
- 战利品 bonus_rolls/标签条目：`bonus_rolls` 按 `rolls + floor(bonus*luck)`
  计入总抽取数；`minecraft:tag` 条目从内置物品标签随机选成员并应用
  weight/quality/functions/conditions。数据包新增标签不参与解析。
- `/reload`：原子重扫 data pack 函数/标签，成功后下一次 tick 重跑
  `#minecraft:load`，失败保留旧注册表；计划函数保留，目标缺失时执行报错。
- 装备属性：按 registry.ArmorStats 为护甲槽生成 armor/armor_toughness 修饰
  符，按槽位稳定 ID 替换/移除，并从玩家属性持久化中排除；物品攻击力数据
  不存在，未伪造攻击力表（直接属性修饰符仍可测试）。
- 生物：烈焰/雪傀儡等既有；本批补 Strider 岩浆伤害免疫、Hoglin 避开诡异
  菌并在下界外 15 秒转 Zoglin、Zoglin 攻击附近生物、狐狸白天睡眠/受击唤醒。
- 滴水石锥：按 1.21.11 `PointedDripstoneBlock.fallOn`，朝上 tip 落地使用
  `floor((fall+2.5-3)*2)` 伤害，并补虚拟支撑面避免客户端落点检测不到。
- 村民价格同步：Merchant Offers 包按查看者的村庄英雄等级、SpecialPrice、
  Demand/PriceMultiplier 编码折后首价，服务端结算与显示一致；存储报价不变。
- 船冰面摩擦：冰/浮冰/蓝冰使用更低摩擦与更高速度上限，陆地高摩擦，水面
  行为不变；乘客/碰撞路径未改。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 定向测试：AdvancementPersistence/LootReward、LootBonus/Tag、Reload、
  EquipmentAttributes、Strider/Hoglin/Fox、PointedDripstone、MerchantOffers、
  BoatIce 全部通过
- `test-groups.py --verify`：server 1830，misc=0
- 远端 `mi` r6full 待最终结果；r5full3（round 5+修复）355.7s 通过


## 1.41 夜间第五批 8 个功能块（2026-12-11）

在 §1.40 的累计 181 项之后继续完成 8 个功能块，累计 **189** 个功能块。

- 进度击杀触发：`player_killed_entity`/`kill_entity` criteria 在玩家近战击杀
  后触发；支持简单 entity type/tag 条件；新完成进度发放一次经验奖励。
  局限：未接投射物/横扫击杀、NBT/位置条件、loot/recipe/function 奖励或
  客户端包/持久化。
- 战利品函数/条件：新增 `set_damage`（常量/uniform，按最大耐久夹取）与
  `entity_properties`（type/type_specific/flags.is_on_fire）；未知 predicate
  保守 false。仍未覆盖全部 loot function/condition。
- 函数链上限：新增 `maxCommandChainLength` gamerule（默认 65536，最小 1），
  `/function`、标签、load/tick、schedule 共用每次执行预算，嵌套调用共享；
  超限停止并提示。计数按函数行近似，可能与原版内部记账略有差异。
- `/attribute`：支持 get、base get/set、modifier add/remove/value get，
  名称可带/不带 minecraft:，目标选择器；max_health 修改被明确拒绝，等待
  Update Attributes 包，避免客户端最大生命不同步。未接装备修饰符/持久化
  之外的同步。
- 村民交易：成功交易增加 TradeXP，10/70/150/250 XP 升级；按 SpecialPrice、
  PriceMultiplier、Demand 与村庄英雄折扣计算实际买入价，服务端结算使用
  折后价。局限：Merchant Offers 包仍显示基础价，固定交易表不因升级解锁
  新报价，无升级粒子/音效。
- 草/菌丝/菌岩：按 1.21.11 `SpreadingSnowyDirtBlock` 随机刻扩散草与菌丝
  到泥土（光照 ≥9、上方不完整遮光、snowy 变体），菌岩在上方完全遮光时
  退化为下界岩；新增方块立即登记随机刻。原“炼药锅药水”经确认不是 Java
  版功能，已取消，不伪造方块。
- 熔炉/酿酒窗口属性：打开时发送初始 data slots（熔炉 4 项、酿酒 2 项），
  之后仅变化时发送，关闭/重开重置；避免每 tick 重复属性包。
- 漏斗矿车/TNT 矿车：漏斗矿车在铁轨上按冷却向下方容器传输/从上方吸取；
  TNT 矿车在通电激活铁轨上移除矿车并生成 80 tick 引信 TNT，不再立即爆炸。
  局限：传输为快照事务，并发直接改槽位可能被覆盖；TNT 爆炸位置继承现有
  引信实体初速度，可能略偏离矿车位置。

验证状态：
- LF 模拟 gofmt、`go build ./...`、`go vet ./...` 通过
- 定向测试：AdvancementKillTrigger、LootSetDamage/EntityProperties、
  FunctionChainLimit、AttributeCommand、MerchantXP/Price、BlockSpread、
  Furnace/BrewingProperties、Hopper/TNT Minecart 全部通过
- `test-groups.py --verify`：server 1790，misc=0
- 远端 `mi` 全量 r5full 待执行结果


## 1.40 夜间第四批 8 个功能块（2026-12-11）

在 §1.39 的累计 173 项之后继续完成 8 个功能块，累计 **181** 个功能块。

- `/advancement grant|revoke`：支持目标选择器、全量/单 criteria、未知目标与
  条件错误；仍无客户端 Update Advancements 包、奖励发放或持久化。
- 数据包方块战利品：扫描 `<world>/datapacks/*/data/*/loot_table/**`，存在
  `minecraft:blocks/<block>` 表时用 `rollLootTable` 生成掉落，否则完全保留
  硬编码掉落；只支持目录包，复杂条件/函数仍按保守 false/忽略。
- 函数宏：`/function <id> {json}`，`$` 行中的 `$(name)` 替换；缺失参数整体
  中止，非法 JSON/非对象参数报错；#tag 不接受宏参数。非宏函数忽略参数
  （已记录保守选择）。
- movement_speed 属性：移动校验预算按 `attribute/0.1` 缩放，0/负值落到
  0.01 下限；速度/缓慢/潜行乘数仍叠加。未改跳跃/客户端位置接受逻辑。
- 海龟产卵：成年海龟在沙上按 6000–12000 tick 周期产 1–4 枚海龟蛋；无
  原版 home beach 记忆，每周期只尝试脚下格。兔子跳跃：地面移动时 1/10
  概率起跳并走服务端弹道。蜜蜂授粉检查后发现已存在，未重复实现。
- 水炼药锅：玩家/生物在水中锅（1–3 层）熄灭着火、清除细雪冻结且不受伤；
  空锅/岩浆锅行为不变。
- 容器 state_id：非零 StateID 与当前 windowState 不匹配时丢弃点击并重发
  完整窗口内容+光标；StateID=0 作为初始/兼容状态始终接受（已记录限制：
  未应用首个槽位更新的客户端不会被纠正）；仅在真正写槽位时推进 state。
- 探测/动力铁轨：探测铁轨被矿车占用时保持 15 信号并刷新 20 tick 释放，
  移除后断电；只有 `minecraft:powered_rail && powered` 提供加速，其它铁轨
  （探测/激活/普通/未供电动力）制动。激活铁轨/TNT 分支未改。

验证状态：
- LF 模拟 gofmt（archive + 去 CRLF 后 `gofmt -l`）通过
- `go build ./...`、`go vet ./...` 通过
- 定向测试：AdvancementCommand、BlockLootTable、FunctionMacro、
  MovementSpeedAttribute、Turtle/Rabbit、CauldronWater、ContainersStateID、
  Detector/PoweredRail 全部通过
- `test-groups.py --verify`：server 1752，misc=0
- 远端 `mi` 全量 server/protocol：319.1s / 0.6s，通过


## 1.39 夜间第三批 5 个功能块（2026-12-11）

在 §1.38 的累计 168 项之后继续完成 5 个功能块，累计 **173** 个功能块。

- 进度（advancements）基础：新增 `advancements.go`，扫描
  `<world>/datapacks/<pack>/data/<ns>/advancement/**/*.json`，解析
  display/parent/criteria/requirements/rewards；校验父链缺失与循环；为玩家
  增加按 criteria 的进度表，支持 AND 与 OR-of-AND requirements、
  grant/revoke/completion。局限：未发送 Update Advancements 包，未接
  `/advancement` 命令、事件触发条件、奖励发放或持久化；只支持目录数据包。
- 战利品抽取：`loot.go` 新增确定性 roll，支持池条件、constant/uniform
  rolls、weight+quality×luck 的加权条目、item/empty/alternatives/group、
  `set_count`、`random_chance`、`killed_by_player`、按最大堆叠拆分；未知
  物品跳过。局限：只解释上述函数/条件，`bonus_rolls`、tag 条目、其它
  loot function 仍未求值；尚未接 `/loot` 或方块/实体掉落。
- 计划函数：新增 `/schedule function|clear`（t/s/d 后缀、到期刻溢出检查），
  每 tick 执行到期函数；函数标签 `#minecraft:load` 在首次 tick 执行一次，
  `#minecraft:tick` 每 tick 执行。局限：计划队列只在内存，重启丢失；没有
  `/reload`；`#tick` 每 tick 执行可能放大数据包函数成本。
- 玩家属性持久化：`players.json` 新增可选 `attributes`（id/base/modifiers），
  读取时忽略未知名称、非法 operation、空 modifier ID 与 NaN/Inf；旧记录
  无字段时使用默认值且读取默认值不再分配属性表；max_health 恢复后夹当前
  生命。局限：未同步 Update Attributes 包，客户端最大生命显示仍可能不同；
  未接 `/attribute` 命令或装备修饰符。
- 袭击队长：每波第一个掠夺者标记为队长并随 entities.json 持久化；队长
  被玩家杀死时给予 Bad Omen I 120000 tick（非队长/环境死亡/无玩家击杀不
  给）；弓/弩/三叉戟致死现在记录击杀者。局限：无队长旗帜视觉/元数据；
  袭击状态本身仍不持久化；Boss 血条进度仍按当前波实体数近似。

验证状态：
- LF 模拟 gofmt（git archive + 去 CRLF 后 `gofmt -l`）通过
- `go build ./...`、`go vet ./...` 通过
- 新增定向测试通过：Advancement 加载/requirements/进度、Loot roll 各分支、
  Schedule/load/tick 标签、Attribute 持久化、Raid captain/Bad Omen
- `test-groups.py --verify` 待本批最终执行
- 远端 `mi` 全量 server/protocol 测试待本批最终执行


## 1.38 夜间第二批 5 个功能块（2026-12-11）

在 §1.37 的累计 163 项之后继续完成 5 个功能块，累计 **168** 个功能块。
本批开始转向系统级/多行为功能，块内子项均有独立测试（子项计数见桌面
进度文件，不计入本节功能块数）。

- 村民职业与工作站：新增 13 个职业常量、14 种工作站方块映射；放置工作站
  时在 8 格内认领最近的成年无业村民（3D 距离/ID 决定），破坏时释放
  `JobSite` 但保留职业；按职业生成 3 条交易报价；`entities.json` 持久化
  `profession`/`job_site`，缺失或越界回退无业。局限：无原版 POI/村民 AI
  重寻工作站，认领半径 8（原版约 48），职业不写实体元数据（客户端外观仍
  为无业），失去工作站的村民不会重新认领；傻瓜村民回退无业报价。
- 战利品表加载器：新增 `loot.go`，解析 `pools/rolls/entries`，支持常量与
  `minecraft:uniform` 数值提供器、`item/empty/alternatives/group` 条目、
  `weight/quality`、原始 conditions/functions；按 id 注册并支持重复覆盖。
  局限：只加载不求值；`minecraft:tag` 条目和 `bonus_rolls` 暂不支持；
  未接入数据包扫描、方块/实体掉落。
- 数据包函数：新增 `functions.go`，扫描
  `<world>/datapacks/<pack>/data/<ns>/function/**/*.mcfunction`，解析 BOM/
  CRLF/注释/空行/前导 `/`；加载 `tags/function/*.json` 并展开嵌套标签，
  循环回边跳过但保留环外命令；新增 `/function <id>` 与
  `/function #tag`（Level 2，递归上限 8）。局限：只支持未压缩目录数据包，
  标签只扫描 `tags/function` 直接子目录，没有宏、`#tick/#load` 自动执行、
  `/reload` 或 `/schedule`。
- 玩家属性：新增 `attributes.go`，提供 max_health/movement_speed/
  attack_damage/armor/armor_toughness 的惰性存储、三种原版修饰符运算
  （ADD、MULTIPLY_BASE、MULTIPLY_TOTAL）、同 ID 替换/移除与最终值夹取；
  `maxHealthLocked` 改用 max_health 属性，生命提升效果仍在其上叠加，
  降低上限会夹当前生命。局限：只覆盖玩家，未接入 Update Attributes 包、
  `/attribute` 命令、装备修饰符与持久化；movement/attack 尚未使用属性值。
- 水生敏感生物：末影人/烈焰人/雪傀儡在水、雨或气泡柱中每 tick 受 1 点
  drown 伤害（受击无敌帧生效）；末影人受伤后随机传送并同步声音/位置；
  雪傀儡在无降水群系（沙漠/恶地/下界/末地）每 tick 受 1 点 on_fire 伤害。
  局限：伤害节奏依赖现有 HurtCooldown，未逐 tick 对拍；粉末雪不触发；
  未实现完整 `isSensitiveToWater` 标签覆盖。

验证状态：
- `go build ./...`、`go vet ./...` 通过
- 新增定向测试通过：Villager 职业/工作站/持久化、LootTable 解析与注册、
  Function 解析/标签/命令/递归、PlayerAttribute 运算与 max_health、
  WaterSensitive/雪傀儡干群系
- `test-groups.py --verify`：server 1676，misc=0
- 已推送 `fork/main` 至 `5848411`（作者已统一为 ziyuan77）
- 远端 `mi` 分组测试与真实客户端验证尚未执行


## 1.37 夜间第一批 5 项（2026-12-11）

在 §1.36 的累计 158 项之后继续完成 5 项，累计 **163** 项。

- 蜂箱/蜂巢比较器：`hasAnalogOutputSignal` 与 `containerAnalogSignal` 读取
  `honey_level` 0–5；采集（剪刀/玻璃瓶）后重算周边红石。蜜蜂归巢采蜜
  （`fillBeeHive`）在持有 `entityMu` 时改变状态，未额外触发邻居更新，比较器
  要等下一次方块更新才刷新。
- 哞菇剪取：成年哞菇 + 剪刀掉落 5 个红蘑菇、损耗 1 点耐久、播放剪取音效，
  并在原位置生成牛（保留自定义名/可见标记/朝向）后移除哞菇。仅建模红色
  哞菇；音效在 RemoveEntities 前发送，包序与原版不完全逐字节一致。
- 可疑炖菜：食用时按 `minecraft:suspicious_stew_effects` 组件逐条施加效果
  （I 级、非环境效果）；组件缺失/损坏时仍正常食用。未实现碗返还（原版也
  不返还）。
- `/spreadplayers`：玩家目标、1000 次尝试、落点间距与 `maxRange` 校验、
  `respectTeams` 按队伍共享落点；先算完所有落点再统一传送。仅玩家；
  落点高度用 `GroundY`（未跑完整 `spawn_safety`），Tab 补全未扩展。
- 冰融化：`IceBlock.randomTick` 等价逻辑接入雪层融化的有界抽样；方块光
  > 11 才融化；有降水群系留下水源并调度流体刻，下界/末地/无降水群系直接
  移除；`packed_ice`/`blue_ice`/`frosted_ice` 不融化。融化与降雪共用
  64 次/ tick 抽样预算，速率低于原版随机刻。

验证状态：
- `go build ./...`、`go vet ./...` 通过
- 新增定向测试通过：BeehiveComparator、ShearMooshroom、SuspiciousStew、
  SpreadPlayers、TryIceMelt/TryMeltSample
- `commands_test.go` 的命令清单补充 `recipe`（前一批遗漏）与
  `spreadplayers`
- 远端 `mi` 分组测试与真实客户端验证尚未执行


## 1.36 发射器/命令 7 项（2026-12-10）

在 §1.35 的累计 151 项之后继续完成 7 项，累计 **158** 项。

- 发射器剪刀：剪前方成年羊/哞菇，掉落羊毛/蘑菇并播放剪取音效；哞菇
  转换为牛；按任务约定无目标时回退弹出。
- 发射器载具：按水/铁轨条件放置船/矿车，成功才消耗，失败回退弹出。
- 发射器烟花：按已验证的位置/速度/寿命生成烟花火箭，播放 1004 事件。
- 发射器盔甲：给发射口前方玩家/盔甲架的空装备槽装备 1 件，占用槽位
  或没有目标时回退弹出。
- 发射器药水：喷溅/滞留药水按投掷配置发射并消耗 1 件；普通药水回退。
- `/recipe give|take`：按配方名向目标玩家发送 Recipe Book Add/Remove；
  支持无命名空间名称与目标选择器。
- `/execute store result|success`：支持 score 目标存储；result/success
  当前按命令 dispatch 成功/失败计 1/0。

已知限制：
- 剪刀失败弹出是任务指定行为，与 1.21.11 原版“失败保留在槽位”不同。
- 哞菇剪取转换为牛时保留自定义名但不保留旋转/生命；无爆炸粒子。
- 发射器烟花随机序列使用 gmcs 的确定性 RNG，值域与原版一致但序列不同。
- 发射器盔甲只扫描玩家/盔甲架，不含副手；药水只覆盖喷溅/滞留。
- `/recipe` 解锁状态不持久化，重复 give 可能重复显示；特殊配方
  `crafting_special_*` 没有可寻址的注册名。
- `/execute store` 只支持 score，且仅按 dispatch 计 1/0；bossbar/block/
  entity 目标被拒绝；holder 只支持字面名称。
- 完整 runner 分组尚未运行，定向测试已通过。

验证状态：
- gofmt、`go build ./...`、`go vet ./...`、协议审计、`test-groups.py --verify`
  通过（misc=0）
- 新增定向测试通过：Recipe、ExecuteStore、Dispenser


## 1.35 蠹虫/女巫/熊猫/山羊/末影人 5 项（2026-12-10）

在 §1.34 的累计 146 项之后继续完成 5 项，累计 **151** 项。

- 蠹虫增援：受有来源伤害后 20 tick 唤醒，按 y±5、x/z±10 扫描
  感染方块；`mobGriefing` 时破坏并生成蠹虫，否则恢复宿主方块；
  每破坏/恢复一个方块以 50% 概率提前结束。
- 女巫自饮：按原版顺序检查水下呼吸（<0.15）、抗火（<0.15）、
  治疗（<0.05），使用 32 tick 饮用并在第 33 个 aiStep 应用药水效果。
- 熊猫进食：`PandaEatTicks` 同步 metadata 19；坐着且主手有食物时
  1/80 开始，每 5 tick 吃音效，>80 后按 1/20 停止，>100 且
  `panda_eats_from_ground` 清空主手并站起。
- 山羊冲撞：补全 20 tick 低头准备（事件 58/59）、1.25× 准备速度、
  3.0× 冲刺速度、prepare/impact 音效与 600–6000 tick 冷却
  （screaming 100–300）。
- 末影人搬方块：`DATA_CARRY_STATE`（可选方块状态，索引 16）同步；
  只拾取 `enderman_holdable` 方块，遵守 `mobGriefing`；死亡掉落
  携带方块；`entities.json` 持久化方块状态与名称回退。

已知限制：
- 蠹虫扫描在 `entityMu` 内读方块，范围有界但未做跨区块异步。
- 女巫未实现完整 Witch AI；只补自饮分支。
- 熊猫进食的 GameEvent.EAT 振动未广播；进食停止条件按反编译近似。
- 山羊冲撞状态机为服务端近似，未做真实客户端低头动画对拍。
- 末影人未实现自发放置（需要完整的 placement/canSurvive/实体碰撞
  规则）；拾取视线为两点近似；死亡掉落使用现有 blockDrops 表。
- 以上测试未由本机执行完整分组，runner 仍需验证。

验证状态：
- `go build ./...`、`go vet ./...` 通过
- 协议审计通过（新增 OptionalBlockState 编码器已入表）
- 新增 20 个定向测试通过（panda/goat/enderman/silverfish/witch）
- `test-groups.py --verify`：misc=0


## 1.34 箱子坐骑/书架/幽匿频率 5 项（2026-12-10）

在 §1.33 的累计 141 项之后继续完成 5 项，累计 **146** 项。

- 箱子坐骑：驴/骡/羊驼/商队羊驼装备箱子后可打开骑乘容器窗口，
  15/27 格库存随 `entities.json` 持久化；`Mount Screen Open`（0x28）
  使用已验证的窗口 ID/库存列数/实体 ID 布局。
- 多乘客：骆驼使用已验证的两个座位偏移（Y=2.0，Z=+0.5/-0.7）；
  羊驼按原版只允许 1 名乘客，不虚构多乘客。
- 载具破坏下客：船/矿车/坐骑被移除或死亡时清理 `mountedVehicle`、
  安全下客并广播实体状态；避免留下幽灵乘客。
- 雕纹书架：方块状态加入 `facing` 与 `slot_0_occupied`…`slot_5_occupied`
  （256 状态）；放入/取出/漏斗/发射器变更同步状态位，比较器与
  6 槽方块实体保持权威。
- Calibrated Sculk：补全 1.21.11 `VibrationSystem` 频率表（40 个
  GameEvent + resonate_1..15），calibrated 传感器按 facing 侧输入过滤，
  0 输入接受全部；普通传感器行为不变。

已知限制：
- 羊驼只支持 1 名乘客（与原版一致），不实现骆驼式双座；命令删除实体
  路径（`commands_entities.go`）和 `/ride` 座位放置仍未覆盖。
- 箱子 GUI 通过潜行右键打开（原版 secondary-use 路径）；鞍的客户端
  渲染仍依赖既有逻辑，没有新增专用装备槽。
- 雕纹书架 `BlockPropertyStates` 计数从 108 增至 109；生成文件由
  `tools/genregistries` 重建，未做真实客户端视觉对拍。
- Sculk 频率表只接入当前已发出的 step/block_place/block_destroy/shriek
  等 vibration kind；未新增振动源；calibrated 过滤为精确频率匹配。
- 本批未运行完整 server/world 分组；已做 build/vet、协议审计和新增
  定向测试。

验证状态：
- `go build ./...`、`go vet ./...` 通过
- `test-groups.py --verify`：server 1590 个测试，`misc=0`（新增测试已归组）
- 协议审计 `TestClientboundPacketAuditCoversAllEncoders` 通过
- 新增箱子/书架/幽匿频率测试已编写，runner 仍需执行完整分组


## 1.33 水生/蝙蝠/马/幽匿 5 项（2026-12-10）

在 §1.32 的累计 136 项之后继续完成 5 项，累计 **141** 项；测试已写入，
尚未由本机执行（runner 负责验证）。

- 美西螈装死：非幼年、在水中、受到有实体来源的非致命伤害时按原版
  概率/生命阈值进入 200 tick 装死，移动/索敌停止并同步
  `DATA_PLAYING_DEAD`，结束后恢复。
- 青蛙舌头：成年青蛙对 10 格内、体型为 1 的史莱姆/岩浆怪执行
  6 tick 捕捉 + 10 tick 动画，命中后播放舌头/进食音效并保留原有蛙明灯
  掉落逻辑。
- 蝙蝠倒挂：头顶可渲染实体方块时按 1/100 尝试倒挂，玩家靠近 4 格、
  头顶方块移除或失去生命时唤醒；同步 `Bat.DATA_IDLE` 与起飞事件。
- 马跳跃：马/驴/骡/骷髅马/僵尸马通过 `START_RIDING_JUMP` 进入
  `DATA_ID_FLAGS` bit5 站立状态，按已核实的跳跃力度与服务端垂直弹道
  结算，播放对应跳跃音效；水平位置继续由客户端 `Move Vehicle` 权威。
- Sculk Catalyst：生物死亡时按 8 格监听范围把自然经验转为 catalyst
  charge；按 10 生长成本、4 格禁生长半径、10/5 衰减、1/11 尖啸者概率
  转化/生长 sculk 方块与脉络，并在 melee 击杀路径抑制被消耗的经验球。

已知限制：
- 美西螈装死由玩家近战路径立即触发；其他伤害仍依赖下一 tick 的生命差
  检测，完全被无敌帧吸收的伤害不会触发。
- 青蛙舌头只覆盖体型 1 的史莱姆/岩浆怪，未实现完整 `ShootTongue` 目标
  选择器/客户端动画对拍。
- 蝙蝠倒挂状态不写入 `entities.json`，重启后丢失；伤害唤醒依赖生命差。
- 马跳跃力度只在生成时初始化，不持久化；水平冲量仍由客户端负责。
- Sculk Catalyst 的 cursor 不持久化，采用同步有界模拟（512 步/512 方块
  写入上限）；玩家/盔甲架死亡、箭矢/爆炸经验抑制、bloom 方块状态动画、
  灵魂粒子与进度未覆盖；vein 多面传播为近似。
- 以上功能均未做真实客户端视觉/音效对拍。

验证状态：`gofmt` 已执行；以下测试已编写但未运行：
`TestAxolotlPlayDead*`、`TestFrogTongue*`、`TestBat*`、`TestHorseJump*`、
`TestSculkCatalyst*`。等待 runner 执行 server 分组。


## 1.32 生物状态/骑乘/滴水 5 项（2026-12-10）

在 §1.31 的累计 131 项之后继续完成 5 项，累计 **136** 项；测试已写入，
尚未由本机执行（runner 负责验证）。

- 鹦鹉肩乘：右键已驯服且属于该玩家的鹦鹉可放到左/右肩；潜行或受伤触发
  下肩；玩家实体通过 `DATA_SHOULDER_PARROT_LEFT/RIGHT`（OptionalInt，
  索引 19/20）同步；死亡/断线/切换旁观时清理并尽可能恢复实体。
- 犰狳：`DATA_STATE`（索引 17，类型 32）idle/rolling/scared/unrolling，
  受威胁进入蜷缩，威胁消失后窥视/展开；蜷缩时通用伤害按
  `(amount-1)/2` 减免，0 伤害不进入受击结算。
- 骆驼冲刺：`START_RIDING_JUMP` 触发 55 tick 冷却、至少 5 tick 冲刺，
  `Camel.DASH` 元数据（索引 18）、dash/dash_ready 音效与服务端位移。
- 熊猫：隐藏基因持久化/繁殖继承、主/隐藏基因元数据（20/21）、喷嚏
  状态机（婴儿 1/6000，weak 1/500）、喷嚏 Slime Ball 礼物与附近熊猫
  跳跃反应、坐下/仰卧标志。
- 滴水石锥：水源经滴水石锥向下方炼药锅滴水，概率 45/256，每次 +1 水位，
  满锅不变，细雪锅/岩浆锅不接收；只处理静止水源与有效锥尖范围。

已知限制：
- 鹦鹉右键上肩、潜行/受伤下肩是任务指定的扩展行为，不是原版 1.21.11
  `LandOnOwnersShoulderGoal` 的自然落肩；肩乘状态只存在内存，崩溃会丢失；
  20 tick/100 tick 冷却和肩部环境音未实现。
- 犰狳状态机/伤害减免按反编译核对，但测试尚未运行；蜷缩移动完全停止是
  服务端近似。
- 骆驼冲刺物理用服务端 ClipMove/摩擦近似，真实客户端同时发送 Move Vehicle
  时可能与服务端位移交错。
- 熊猫未实现进食元数据与单亲繁殖路径；喷嚏礼物不受 `mob_drops` 规则控制
  （gmcs 尚无该规则）；附近熊猫跳跃只是有界动画，不模拟碰撞/伤害。
- 滴水石锥只处理随机刻路径，未做真实客户端粒子/音效对拍。

验证状态：`gofmt` 已执行；以下测试已编写但未运行：
`TestParrotShoulder*`、`TestArmadillo*`、`TestCamelDash*`、
`TestPanda*`、`TestCauldronDripstone*`。等待 runner 执行 server 分组。


## 1.31 生物可见状态/桶交互 5 项（2026-12-10）

在 §1.30 的累计 126 项之后继续完成 5 项，累计 **131** 项；测试已写入，
尚未由本机执行（runner 负责验证）。

- 青蛙变体：`DATA_VARIANT_ID`（索引 17、`FROG_VARIANT` 序列化器 25）
  在生成、持久化恢复后再次可见和新玩家跟踪补发时同步；线上值是
  `minecraft:frog_variant` 同步注册表 ID + 1（cold/temperate/warm =
  1/2/3 的 holder 编码）。
- Allay 舞蹈：`DATA_DANCING`（索引 16、BOOLEAN）按 3 格内正在播放的
  唱片机计算，状态变化时只广播一次；生成/跟踪补发当前值。
- 水炼药锅：水桶把空锅或任意水位水锅设为 level=3（满锅也走原版交互并
  消耗桶）；空桶只从 level=3 水锅取水并清空；生存/创造 remainder 与
  音效沿用现有桶路径。
- 玩家主手：Client Information 的 `main_hand` 映射到玩家元数据索引 15
  （HumanoidArm，0=左、1=右）；进入世界、跨维度重加实体和值变化时广播，
  非法值回退右手。
- 闪电转化：村民被闪电命中后替换为女巫；既有猪→僵尸猪灵与苦力怕充能
  保持不变。

本批另修正 Swing Arm 审计表：生产代码早已按 hand 0/3 广播主动画/副手动
画，旧 `partial` 标记删除；这是审计清理，不计入 5 项新增功能。

已知限制：
- 青蛙 Holder 编码依赖同步注册表 ID + 1；未做真实客户端视觉对拍。
- Allay 每 tick 对每只 Allay 扫描 7×7×7 方块，未做性能基准；恢复存档的
  Allay 可能有一 tick 的旧舞蹈状态。
- 主手的后加入观察者路径只覆盖进入世界/跨维度/值变化；实体跟踪晚加入
  的观察者仍需后续统一补发。
- 水炼药锅满锅重复倒水会消耗水桶的行为来自 1.21.11 本地服务器 jar 的
  `CauldronInteraction` 反编译；未做真实客户端交互对拍。
- 闪电村民→女巫只做物种替换，不保留村民交易/职业数据（原版女巫也不保留）。

验证状态：`gofmt` 已执行；以下测试已编写但未运行：
`TestFrogVariantMetadataOnSpawnAndJoin`、`TestAllayDancingMetadata`、
`TestWaterCauldronBucket*`、`TestPlayerMainHand*`、`TestLightningTransformsVillager`。
等待 runner 执行 server 相关分组。


## 1.30 炼药锅/幽匿距离/Allay 飞行 5 项（2026-12-10）

在 §1.29 的累计 121 项之后继续完成 5 项，累计 **126** 项；均有回归测试。

- 炼药锅（3）：岩浆桶倒入空炼药锅、空桶从岩浆锅取出岩浆桶；
  细雪桶把空锅填满 3 层、空桶从满层细雪锅取出细雪桶（非满层不取出）；
  玩家/生物站在岩浆锅内受到 1 点岩浆伤害并被点燃，抗火效果免疫；
  比较器读取炼药锅：空锅 0、水/细雪按水位 1–3、岩浆锅固定 3。
- 幽匿（1）：sculk_sensor / calibrated_sculk_sensor 的红石强度改为按振动源
  到传感器中心的距离衰减：`max(1, 15 - floor(15/detectionRange*distance))`，
  普通传感器范围 8、calibrated 16；比较器频率通道保持不变。
- 伙伴（1）：空手 Allay 选择 8 格内最近、已过拾取延迟的掉落物作为目标，
  每 tick 以约 0.25 格/tick 直线飞向目标，靠近到 1.25 格才拾取；位置经
  `tickMobs` 常规移动同步广播，目标消失/超距/携带物品时清除目标。

已知限制（保留）：
- 炼药锅桶交互未覆盖水锅/药水锅/染色水等其余分支；岩浆锅伤害数值与点燃
  时长为近似，未建模粒子；比较器只覆盖直接/穿过导体读取；
- 幽匿距离公式来自公开近似，未与官方字节码逐项对拍；calibrated 的频谱
  过滤、精确遮挡与客户端相位动画仍未建模；
- Allay 飞行不检查方块碰撞、不做 Brain 寻路；0.25 格/tick 与 1.25 格拾取
  距离均为近似值；投递仍在 Allay 位置掉落，不是玩家物品栏投递；
- 本批另修复区块方块实体网络 NBT 匿名根/蜂箱重复 0x0A、雪层与无碰撞方块
  形状、进食状态并发访问、蛋糕放置测试时序与监守者声波测试无敌帧时序
  （这些是 bugfix，不计入功能数）；
- 真实客户端视觉/音效、2h soak、Linux `-race` 全量矩阵仍未全部完成。

本批验证（本机/远端）：server 分组 gameplay 524（Linux `-race` 分组全通过）、
entities 431、blocks 232、world 193、commands 127；`scripts/test-groups.py
--verify` 退出 0（1507 个测试全部归组）；`gofmt` stdin 检查（仅 CRLF 警告）、
`go build ./...`、`go vet ./...` 通过；监守者声波用例本机 `-count=20` 通过。


## 1.29 营火/蛙明灯/幽匿频率/山羊冲撞 5 项（2026-12-10）

在 §1.28 的累计 116 项之后继续完成 5 项，累计 **121** 项；均有回归测试。

- 营火（2）：玩家与生物站在点燃的营火/灵魂营火上分别受到 1/2 点
  `minecraft:campfire` 伤害，频率由 0.5 秒受击无敌帧限制；打火石可把
  `lit=false` 的普通/灵魂营火重新点亮，并保留 facing/signal_fire/
  waterlogged 等其余属性。
- 伙伴（1）：青蛙生成时按 `spawns_warm_variant_frogs` /
  `spawns_cold_variant_frogs` 群系标签记录变体；吞食 Size==1 的史莱姆/
  岩浆怪后分别生成 pearlescent（warm）/verdant（cold）/ochre（temperate）
  蛙明灯，变体随 entities.json 持久化，旧存档缺字段回退 temperate。
- 幽匿（1）：比较器读取 sculk_sensor 最近一次振动频率，与向红石网络发出的
  15 分成两个通道；频率取公开 1.21 振动表 step=1、block_destroy=12、
  block_place=13，频率随传感器 active/cooldown 相位保留，回到 inactive
  时归零并刷新相邻用电器。
- 中立（1）：山羊在目标 3–8 格、视线畅通、站在可站立地面且不在水中时进入
  冲撞冲刺（速度 ×1.8），蓄力 10 tick 后命中造成 2 倍近战伤害（4）与强
  击退（水平 1.2–1.7、垂直 0.4–0.6），随后进入 100 tick 冷却；冷却内或
  贴身时走普通近战。

已知限制（保留）：
- 营火伤害没有粒子；打火石重新点燃不建模耐久消耗；点燃已点燃的营火仍走
  常规火焰放置逻辑；
- 青蛙变体没有接入客户端元数据同步；群系标签之外的未知群系回退
  temperate，越界存档值夹到 cold；
- 幽匿只覆盖 step/放置/破坏三种振动来源，频率值未直接对官方源码逐项验证；
  频率只保留到传感器 inactive，calibrated_sculk_sensor 的频谱过滤与精确
  遮挡仍未建模；
- 山羊没有原版 `RamAttackGoal` 状态机、低头动画与冲撞音效，3–8 格、2 倍
  伤害、100 tick 冷却与击退强度均为近似值；冲撞只对玩家目标生效，冷却/
  冲刺状态不持久化；
- 真实客户端视觉/音效、2h soak、Linux `-race` 仍未验证。

本批验证（本机）：targeted 测试；server 分组 gameplay 516 / entities 431 /
blocks 228 / world 192 / commands 127 全部通过（gameplay 首次
`TestCakePlacementAndFirstSlice` flaky，复跑通过）；
`scripts/test-groups.py --verify` 退出 0（1494 个测试全部归组）；
`gofmt` stdin 检查（仅 CRLF 警告）、`go build ./...`、`go vet ./...` 通过；
`-race` 未运行（Windows 本机 cgo 未启用）。


## 1.28 密室/幽匿/流体/伙伴 6 项（2026-12-10）

在 §1.27 的累计 110 项之后继续完成 6 项，累计 **116** 项；均有回归测试。

- 密室（2）：vault 按玩家 UUID 记录 `Rewarded`，同一玩家每个宝库只领取
  一次，其他玩家仍可领取；trial_spawner 清空后进入
  `waiting_for_reward_ejection`（20 tick）→ `ejecting_reward`（20 tick）→
  `cooldown`，普通奖励弹出一次战利品，不祥奖励额外生成不祥物品生成器。
- 幽匿（1）：sculk_shrieker 警告升到第 3 级时，对 40 格球形半径内同维度、
  非创造/旁观玩家施加 260 tick Darkness；第 4 级仍召唤监守者，重复触发
  只刷新时长。
- 流体（1）：玩家碰撞盒、生物碰撞盒与实体环境盒改用
  `fluidHeightForBox`/`boxInWater` 判定水相交；悬在 1/9 高流动水上方或站在
  水面顶面不再算浸入，掉落物顶面判定沿用 §1.27。
- 伙伴（1）：空手 Allay 拾取 8 格内最近掉落物并携带，40 tick 后在自身位置
  投递；投递后 40 tick 拾取冷却，携带中死亡会把物品掉回地面。
- 鸣骇者（1）：鸣骇者伤害转嫁给绑定心脏的 `HeartHealth`（近似 20），耗尽后
  移除心脏方块并由 `releaseCreakingHeart` 杀死鸣骇者；近战与通用伤害路径
  都走转嫁，绑定缺失时回退普通伤害。

已知限制（保留）：
- vault/trial_spawner 的领取记录、奖励相位与心脏生命仍只存内存，重启不恢复；
  试炼普通奖励复用宝库战利品随机池，不是逐结构战利品表；
- Darkness 的 40 格半径与 260 tick 时长未与官方源码逐项核对；警告等级仍是
  服务器单份计数，创造模式也不施加；
- 流体方块碰撞、岩浆/气泡柱等其余流体分支仍是旧逻辑；
- Allay 不做寻路/飞到物品旁，投递目标不是玩家物品栏；拾取冷却数值未对拍；
- HeartHealth=20、无受击无敌帧、近战只转嫁基础伤害，心脏绑定/生命不持久化；
- 真实客户端视觉/音效、2h soak、Linux `-race` 仍未验证。

本批验证（本机）：targeted 测试；server 分组 gameplay 508 / entities 422 /
blocks 228 / world 192 / commands 127 全部通过（commands 首次
`TestKickReason` flaky，单独复跑通过）；`scripts/test-groups.py --verify`
退出 0；`gofmt` stdin 检查（仅 CRLF 警告）、`go build ./...`、`go vet ./...`
通过；`-race` 未运行（Windows 本机 cgo 未启用）。


## 1.27 试炼/幽匿/袭击与伙伴生物批次（2026-12-10）

在 §1.26 的累计 90 项之后继续完成 20 项，累计 **110** 项。前 9 项来自
试炼密室/幽匿垂直切片与流体修复，后 11 项补齐这些系统的可见行为：

- 试炼/袭击（10）：trial_spawner 激活/波次/冷却/不祥模式、vault 钥匙/延迟
  战利品/不祥奖励、ominous_item_spawner 倒计时掉落、Bad Omen 敲钟触发三波
  袭击与胜利/失败、袭击 Boss 血条、trial_spawner/vault 方块状态同步。
- 幽匿/鸣骇者（5）：sculk_sensor 振动→红石输出、sculk_shrieker 累计警告并
  召唤监守者、传感器 phase/尖啸者 shrieking 方块状态同步、Creaking Heart
  绑定与破坏死亡、心脏存活时鸣骇者免疫伤害、心脏 awake 状态。
- 伙伴/战斗/流体（5）：Allay 紫水晶复制、Allay 携带/投递物品、Panda 翻滚
  实际位移、Fox 扑击鸡/兔、Trader Llama 跟随流浪商人、弩发射烟花火箭、
  掉落物按流体顶面判定浮力/重力。

验证工具（不计入 20 项）：新增 `scripts/soak.sh`、`scripts/reconnect-stress.sh`、
`scripts/linux-race.sh` 与 `scripts/lib/metrics.sh`；已做 `bash -n` 与 `--help`
烟测，尚未在 Linux 上跑完整 2h/race。

已知限制（均需保留）：
- 试炼密室/宝库/袭击状态只存内存；宝库已按玩家记录领取（§1.28），但没有
  持久化；袭击由钟触发而非完整村庄判定，无袭击者专属增援/劫掠兽破坏/
  村庄英雄经济；
- 幽匿传感器只覆盖 step/放置/破坏，比较器已能读“最近一次振动频率”（step=1、
  block_destroy=12、block_place=13，按公开的 1.21 振动频率表；与红石输出 15
  分开）；频率只保留到传感器回到 inactive；仍未建模精确遮挡与 calibrated
  频谱；警告等级是服务器全局而非按玩家；第 3 级警告的 Darkness 只按 40 格
  球形半径近似筛选玩家，持续时间取公开资料的 260 tick（均未与官方源码逐项
  核对）；
- Creaking Heart 现在把鸣骇者伤害转嫁给心脏并扣 HeartHealth，但 HeartHealth
  数值/受击无敌帧是近似、未与原版对拍，近战只转嫁基础伤害（不叠加暴击/
  附魔）；心脏状态与生命绑定都不持久化；
- Allay 复制要求附近唱片机播放；主动拾取/投递简化为 8 格直接拾取、40 tick
  后原地掉落，不飞到物品旁，也不进玩家物品栏；
- Fox 扑击是单次水平跃迁近似；Panda 翻滚每 2 tick 前进 0.18 格；
- 弩未建模 charged_projectiles，直接使用栏内烟花；firework 投射物不做伤害；
- 流体顶面判定已覆盖掉落物浮力/重力与玩家/生物入水/浮力/减速
  （`fluidHeightForBox`/`boxInWater`），方块碰撞仍是旧逻辑；
- 世界生成残差（森林/村庄/forceload/结构逐方块）本批未收敛；
- 真实客户端、2h soak、当前提交的 Linux race 仍未验证。

本批验证（本机）：targeted 测试、server 分组 gameplay 501 / entities 413 /
blocks 228 / world 192 / commands 127 全部通过（gameplay 首次
`TestCakePlacementAndFirstSlice` flaky，复跑通过）；`gofmt` stdin 检查（仅
CRLF 警告）、`go build ./...`、`go vet ./internal/server ./internal/protocol
./internal/item` 通过；`-race` 未运行（Windows 本机 cgo 未启用）。


## 1.26 第三批续作 20 个功能（2026-12-10）

在 §1.25 的累计 70 项之后继续完成 20 项可观察功能，累计 **90** 项；
全部有回归测试。按类别：

- 方块/物品（9）：蛋糕插蜡烛（放置/点燃/吃片掉蜡烛/破坏掉蜡烛）、
  混凝土粉末遇水凝固（直接放入/相邻水/下落接触水）、无水珊瑚变 dead_
  珊瑚、火焰弹点燃 TNT/营火/蜡烛/蜡烛蛋糕、发光地衣骨粉扩散、
  苔藓块骨粉替换石头类方块、海泡菜骨粉增殖、水瓶/喷溅水瓶熄灭营火、
  竹筏/带箱竹筏。
- 植物生长（6）：海龟蛋 hatch 0→2 并孵化幼年海龟、仙人掌 age/三格
  上限、竹子 age/12 格上限、海带 age/25 格并在水中向上生长、海龟成年
  掉鳞甲、剪毛后的羊吃草重新长毛。
- 生物行为（5）：河豚使附近玩家中毒、僵尸受击 5% 增援、鸣骇者被注视
  冻结、青蛙吞食小史莱姆生成 ochre 蛙明灯、鱿鱼受击喷墨粒子/音效。

已知近似/限制：
- 蜡烛蛋糕未实现“单独点蜡烛部分熄灭”，且破坏/吃片掉蜡烛是简化战利品；
- 珊瑚死亡计划刻不写入区块存档；dead 珊瑚默认状态不保留 waterlogged 面；
- 发光地衣只新增单面，不合并已有面；苔藓只替换石头类，不生成植被；
- 海龟蛋孵化未按昼夜/沙地细化，随机刻登记仅放置时建立；
- 竹子取 12 格上限（原版可更高），无 leaves/stage 外观变化；
- 海带不检查水面高度；海泡菜只支持 waterlogged 状态；
- 河豚用 2.5 格邻近 + 100 tick 冷却近似接触；僵尸增援固定 5% 且无
  难度/空间检查；鸣骇者仅跳过 AI，不含 Creaking Heart 联动；
- 青蛙固定 ochre 蛙明灯，未按青蛙变体映射 pearlescent/verdant；
- 羊吃草不发送 sheared 元数据/动画/音效；
- 鱿鱼墨云只发粒子/音效，不施加 Java 版没有的失明效果；
- 竹筏客户端渲染与实体尺寸未验证。

最终验证（本机）：`gofmt` 经 `scripts/check_gofmt.py`（仅 CRLF 警告）、
`go build ./...`、`go vet ./internal/server ./internal/protocol ./internal/item`
通过；server 分组 gameplay 489 / entities 403 / blocks 225 / world 192 /
commands 127 通过（commands 首次 flaky `TestKickReason`，单独复跑通过），
`scripts/test-groups.py --verify` 退出 0。`-race` 仍未运行（本机 cgo 未启用）。


## 1.25 续作 20 个功能批次（2026-12-10）

在 §1.24 的 50 项之后继续完成 20 项可观察功能，累计 **70** 项；每项都有
回归测试。按行为拆分：

- 附魔/移动（5）：灵魂疾行、迅捷潜行、深海探索者、冰霜行者、荆棘。
  - 深海探索者接在 `acceptMove` 的水中分支，按 `water_movement_efficiency`
    缩放水平允许位移；这是 anti-cheat 近似，不是服务端权威游泳模拟。
  - 冰霜行者由会话登记霜冰格并在每帧玩家遍历中老化，不是区块方块计划刻；
    玩家退出后其霜冰停止推进（代码注释已标注）。
  - 荆棘反弹伤害取附魔等级（近似），生物护甲耐久未建模。
- 物品/实体（5）：末影之眼投掷、不祥之瓶不祥之兆、附魔之瓶、龙息云、
  玻璃瓶收集龙息。末影之眼是沿视线直线投射，不做要塞寻路；龙息云只有
  服务端伤害，无客户端粒子。
- 方块/交互（6）：合成器破坏掉落、信标主/副效果选择、蜂箱/蜂巢采蜜、
  钟敲响与袭击者发光、海绵吸水、下界湿海绵变干。信标改用 1.21.11 的
  Set Beacon Effect（0x33）而非已不再发送的 Container Button Click；
  激活/支付仍是“放入支付槽即扣 1”的近似。蜂箱采集不建模蜜蜂激怒。
- 其余（4）：雨天钓鱼等待加速、火焰箭点燃 TNT、紫颂果随机传送、雪傀儡
  剪切雕刻南瓜。雨天等待、紫颂果落点、TNT 点火与雪傀儡装备均为可复现
  服务端行为，数值/顺序按原版资料近似并在代码注释标注。

未完成/未验证仍按原条目保留：真实 1.21.11 客户端视觉/音效、2h soak、
完整流体碰撞、试炼刷怪笼与不祥物品生成器、袭击系统、蝙蝠/粒子细节、
结构逐方块参考、目标方块状态布局的官方 reports 核对等。

最终验证（本机）：`gofmt` 经 `scripts/check_gofmt.py` 检查（仅 CRLF 警告）、
`go build ./...`、`go vet ./internal/server ./internal/protocol ./internal/item`
通过；server 分组 gameplay 464 / entities 392 / blocks 225 / world 192 /
commands 127 全部通过，`scripts/test-groups.py --verify` 退出 0。`-race`
未在本机运行（Windows 本机 cgo 未启用，`go test -race` 报
`-race requires cgo`）；因此本批不能声称已通过 race 门禁。


## 1.24 50 个功能批次（2026-12-10）

本批在第三批 3A–3E 与 R1–R3 之后继续完成并合入 50 个可观察功能，
按行为拆分计数；全部有回归测试，验证记录见 §1.23、REVIEW §7/§8 与
`PERFORMANCE.md`。

- 协议/容器/交互（7）：玩家粉雪冻结、Player Rotation flags、SwingArm
  副手、SetCreativeSlot 组件白名单、避雷针红石、潜影盒 container 组件、
  铁砧落方块伤害。
- 环境/积雪/流体（3）：雪层每层掉雪球、生物 TicksFrozen 持久化、逐格
  积雪融化；流体/碰撞仍未完整，保持 `[~]`。
- 方块/红石/物品（16）：蛋糕、唱片机、标靶、岩浆块、营火、雕纹书架、
  海龟蛋、大滴水叶、黏液块、蜜块、洞穴藤蔓、紫水晶、山羊角、收纳袋、
  合成器、灵魂营火、织布机、制图台、信标、潮涌核心、重生锚、磁石、
  回溯指南针、重锤、陷阱箱开窗供电等（部分条目在 §2.2 仍有近似项）。
- 生物（17）：甜浆果、美西螈桶、蜜蜂蜇刺、嗅探兽、沼骸毒箭、旋风人、
  狼铠、末影龙水晶治疗、监守者音波、僵尸村民治愈、雪傀儡、猫礼物、
  潜影贝/末影人传送、铁傀儡、犰狳等。
- 未达到/未验证：真实客户端视觉、2h soak、public 负载、完整 fluid
  collision、合成器破坏掉落/窗口/持久化、信标按钮选择、结构逐方块
  参考等；这些在对应条目保留 `[~]`，不得因本批计数而标 `[x]`。
- 最终验证：`gofmt`（stdin 检查）、`go build ./...`、`go vet ./...`、
  `go test ./internal/protocol ./internal/item ./internal/world`，
  server 分组 entities 380 / gameplay 402 / world 192 / blocks 225 /
  commands 127 全通过；`scripts/test-groups.py --verify` 退出 0。


## 1.23 第三批遗留收尾：容器边界、region 复用、tick 批处理与流体（2026-12-10）

- **3E 容器边界**：新增 `containers_edge_test.go` 10 个边界用例（窗口 id
  不匹配、超距关闭/归还、满背包 Shift、组件不同不合、双击上限、拖拽非法槽、
  铁砧/制图台替换、破坏打开的箱子/讲台）。测试抓到并修复“讲台破坏时
  dropLecternBook 删除实体后 closeLectern/flushLectern 又把书/实体重建”的
  真实 bug（改为先关窗口再掉落/删除）。提交 `e73dd5c` + `39934cd`。
- **R1 region/邻域复用**：plain 基础地形快照可复用，中心区块直接展开
  `materializeCachedBase`；8 个邻域地物与缺失 5×5 基础地形进入同一个有界
  region worker 池，结果按固定 dx/dz 顺序合并。提交 `c63b398`。
  测试：`TestMaterializeCachedBase*`、`TestGenerateChunkWithWarmBaseMatchesCold`、
  density/feature golden。背景观测 warm ~58ms→~2.7ms（mi，未做最终同机 A/B）。
- **R2 entity tick 批处理**：玩家目标按维度分桶、模拟距离每帧缓存；
  `trackedAliveIndex` 用相邻帧位图/位置比较跳过无变化的清理扫描；
  `mobGroundY`/`mobBoxHasWater` 列批量读取。提交 `531061f`。
  隔离 A/B：`BenchmarkServerTickManyPlayers` 中位 ~556µs→~204µs（−63%），
  allocs 10→10；测试 1.9s 通过。
- **R3 流体**：含水方块按水源参与相邻源/水位/下落，增加共享面遮挡；
  `fluidSurfaceHeight` 与找坡使用 `fluidInfoForFlow`。提交 `d89fff9`。
  9 个 waterlogged/水位/衰减测试通过；仍缺碰撞顶面/真实客户端/完整衰减矩阵。
- 验证：四项已合并到 main；`go build ./...`、`go vet`、真实 gofmt、
  `test-groups.py --verify`、合并后 server 定向 19.6s、vanilla 14.2s 均通过。


## 1.22 第三批：地物审计、登录超时、音符盒与积雪冻结（2026-12-10）

- **placed_feature 审计**：新增
  `internal/world/vanilla/feature_coverage_audit_test.go`（758 行）。从内置
  数据现算被群系引用的 204 个 placed_feature，按严格口径分为 executed 22 /
  approximate 48 / unverified 134（原 TODO 的 `[x]172` 是“有运行时”口径，
  不是逐项验证）；数据共 258 个地物，54 个未被任何群系引用。测试用 `go/ast`
  解析真实分派、校验 evidence 令牌、缺项/过期项双向报告。
- **登录/配置超时真实连接**：`loginTimeout`/`configurationTimeout` 改为可注入
  包级 var（生产默认仍 30s）；新增
  `TestLoginTimeoutClosesStalledConnection`（不发/半包）与
  `TestConfigurationTimeoutClosesPartialFrame`，断言连接由读超时关闭、
  goroutine 回落到基线 +8，正常 `joinServer` 流程仍通过。
- **音符盒计划刻**：供电沿不再当帧播放，而是复用既有红石计划刻队列延迟
  1 tick；到点时若已断电则不播，同 tick 重复邻居更新不重复调度。测试
  `TestNoteBlock*` 与红石/活塞/灯回归通过；客户端音效仍待验证。
- **积雪融化 + 生物粉雪冻结**：按 1.21.11 反编译实现雪层方块光 > 11 融化
  （任意天气抽样）与生物细雪冻结（140 tick 阈值、每 40 tick 1 点伤害、
  免疫标签/皮革护甲、火/岩浆清零）。测试
  `TestSnowLayerMeltsInBlockLight` 等；玩家冻结、融化掉落表、
  `TicksFrozen` 持久化、逐格融化与客户端视觉仍是已知缺口。
- 验证：上述 4 项定向测试、真实 `gofmt -l . | check_gofmt.py`、
  `test-groups.py --verify` 通过；已提交并推送到 `fork/main`。


## 1.21 区块流送回归、结构生产开关与鞘翅第一阶段（2026-12-10，第二批）

- **传送/重生/维度切换区块重发**：新增 `internal/server/dimension_chunk_resend_test.go`
  4 个协议级测试（同维度近距/远距 `/tp`、死亡重生、跨维度切换、旧 generation
  帧隔离）。修复两个真实缺陷：
  - `teleportTo` 此前同维度 `/tp` 也清空 `sentChunks`，导致窗口内区块重复
    ChunkData、视距外旧区块永远收不到 Forget；改为仅跨维度重置（原版
    ChunkMap 语义）。
  - `streamChunks` 的“generation 校验→帧入队”不是原子的，旧维度帧可能排到
    Respawn/新中心之后；改为先编码/预压缩，再持 `chunkSendMu → chunkMu`
    （与既有 `broadcastBlockUpdate → queueBlockUpdate` 同序）做非阻塞入队，
    锁内不做阻塞网络写。
  回归：34 个既有 chunk/teleport/dimension/portal/respawn 测试通过；mi 上
  `-race` 通过。
- **预取队列积压降级**：新增 `internal/world/prefetch_degrade_test.go`
  （队列满不阻塞/撤销 pending、优先级回退、双队列满 future 失败、排空后恢复）
  与 `internal/server/session_chunk_backlog_test.go`（视距 10 积压、tick 持续
  前进、`/list` 不被阻塞、rate=1 限速、队列有界并最终排空）。未改生产代码
  （审计确认 `Prefetch`/`PrefetchPriority` 已是非阻塞降级）。
- **结构起点持久化重启**：新增
  `internal/world/vanilla/structure_store_restart_test.go`（7 个测试：重启后
  pieces/方块/方块实体/junction 一致、缓存驱逐后读盘、读盘而非重建、重复
  save 幂等、不可用目录、Router 接线）与 `internal/server/world_structure_test.go`
  （真实 server 的 `<WorldDir>/structure_starts` 跨重启一致）。
- **修复生产缺口：结构从未放置**：`router.go` 的 `structuresEnabled` 自引入
  以来默认 false，`applyStructures`/`BeardifierForChunk` 全被挡住，服务器与
  `structure_starts` 持久化从未生效。现默认开启，`SetStructuresEnabled(false)`
  保留给 vancmp/诊断。**可观察行为变化**：新生区块开始放置结构；已有区块不会
  回溯。单次观测区块 (0,0) 种子 4321 生成 1.78s → 2.51s（非 benchmark）。
- **结构内容覆盖**：新增
  `internal/world/vanilla/structure_content_coverage_test.go`（processor_type
  数据↔运行时双向校验、1202 个模板方块实体分类、刷怪笼/告示牌往返、34 张
  战利品表引用）。修复告示牌 `front_text.messages` 为 NBT compound 时文本被
  静默清空的缺陷（`block_entity.go`）。
- **鞘翅滑翔第一阶段**：`player_physics.go` 增加视线向量与俯仰加速的
  服务端补算（俯冲加下落/前向速度、抬头减速/上升，带上限与逐轴 ClipMove），
  明确是服务端近似；客户端仍是位置权威。新增 `physics_elytra_test.go` 5 个测试，
  既有 `TestElytra*` 保持通过。
- **并发修复**：启用结构后暴露 `structureStartStore.dir` 的并发读写（prefetch
  worker 与 `SetStructureCacheDir`）。store 改为不可变 + 指针原子替换；
  mi 上 `-race` 覆盖 server/vanilla 结构路径通过。
- 验证：`go build ./...`、`go vet ./...`、`test-groups.py --verify`、文档链接、
  gofmt、上述定向测试；C 的全组回归（vanilla structures/terrain/features/data、
  world core/storage、server world）通过，未改既有测试；未跑全量/本机 race。


## 1.20 协议审计、存储故障恢复与区块流送指标（2026-12-10）

- **clientbound 审计 + 布局测试**：新增 `internal/protocol/packet_audit_test.go`
  （116 个 `Encode*` 全覆盖；`go/ast` 双向校验、`sample()` 校验实际包 ID）与
  `packet_layout_test.go`（55 个逐字段布局测试）。`docs/PACKET_ORACLE.md`
  新增 116 行验证级别表：oracle 23 / layout 93 / server 0 / none 0。
  本机无 1.21.11 客户端 jar，oracle 用例本轮未运行（测试会 Skip），
  不得据此声称与官方解码器逐包对拍。
- **serverbound 审计 + 解析校验收紧**：新增
  `internal/protocol/serverbound_audit_test.go`（43 行清单，`go/ast` 校验
  常量/ID/分发/ignored 原因/测试依据）、`serverbound_layout_test.go`
  （12 个解析测试）与 `internal/server/session_serverbound_test.go`
  （忽略包/未知 ID/畸形包后会话仍存活）。补齐
  `ParseContainerButtonClick`/`ParsePlaceRecipe`/`ParseRecipeBookChangeSettings`/
  `ParseRecipeBookSeenRecipe` 的包 ID 校验，以及 `ParseRenameItem`/
  `ParseConfirmTeleportation`/`ParseSelectTrade`/`ParseContainerClose`/
  `ParseMoveVehicle`/`ParsePaddleBoat` 的尾部字节校验与 `ParseSwingArm`
  的 hand 枚举校验。新增 `docs/SERVERBOUND_COVERAGE.md`。
- **崩溃重启数据安全**：新增 `internal/world/region_recovery_test.go`
  （无日志/部分应用/清零/截断/`*.journal.tmp`/损坏日志/连续提交 6 类窗口）、
  `internal/server/save_crash_test.go`（players/entities 临时文件残留、
  损坏文件报错、保存后快照重开、实体存档原子性）、
  `internal/world/vanilla/structure_store_crash_test.go`。修复
  `saveEntities` 用无 fsync 的 `os.WriteFile + Rename`，改走 `writeAtomicFile`。
- **IO 故障错误处理与可恢复性**：新增
  `internal/world/region_io_failure_test.go`（目录不可用、区域文件只读、
  journal 路径被占用、255 扇区超限、zlib 损坏）与
  `internal/server/save_io_failure_test.go`（save-all 失败保留内存 dirty、
  tick 继续、恢复后仍能保存；players/entities 失败保留旧文件与内存；
  `writeAtomicFile` 失败保留旧内容）。产品代码无改动：审计确认
  `Flush`/`unloadChunks`/`saveRegion`/`saveAllWorlds` 已返回错误并保留
  dirty/journal。
- **区块流送服务端指标**：`MetricsSnapshot` 新增 `ChunkFill*`（进入世界 →
  中心窗口铺满）、`ChunkStreamHoles*`（中心变化时窗口空洞）、
  `ChunkStreamCatchUp*`（中心变化 → 窗口补满）、`ChunkStreamQueue*`；
  `/debug/metrics` 直接输出。埋点只在中心变化与每区块首次标记发送时做
  O(1) 计数（无新锁、无每区块分配）。测试
  `TestChunkStreamWindowHoles/FillSample/StaleGeneration/SessionsIndependent`
  与 `TestChunkStreamMetricsEndToEnd`；口径见 PERFORMANCE_HISTORY §3.75。
- 验证：`go build ./...`、`go vet ./...`、`internal/protocol` 整包、上述
  定向测试、`test-groups.py --verify`、文档链接与 gofmt 检查均通过。
  按要求未运行全量测试；真实客户端视觉与 `-race` 仍由 CI/外部验证。


## 1.19 实体跟踪与生物类别/反弃用修正（2026-12-09）

- 新增官方 1.21.11 `MobCategory` 独立映射，不再用 `mobStats.passive` 代替
  生成类别。和平难度只清理 MONSTER；蜜蜂、山羊、熊猫、北极熊、狼、傀儡、
  村民等中立/生物盟友保留。自然生成地表光照与幼年动物战利品条件同步使用
  官方类别。测试：`TestVanillaMobCategoriesMatch12111`、
  `TestPeacefulRemovesOnlyMonsterCategory`。
- 反弃用改为官方主要规则：多数类别 128 格、WATER_AMBIENT 64 格、
  32 格内重置 `noActionTime`，超过 600 tick 且仍在 32 格外时按 1/800 概率
  随机消失；命名、驯服、牵引、载客及官方 `removeWhenFarAway=false` 的生物
  不按距离清理。测试：`TestMobRemoveWhenFarAwayPolicy`、
  `TestMobDespawnDistanceAndPersistence`。
- 补齐未驯服猫/未信任豹猫的 2400 tick 成年门槛；已驯服/已信任个体
  始终保留。`TicksLived` 只在猫科实体累计并饱和，避免扩大所有生物的
  计时状态。
- 实体跟踪存活索引改为低 ID 直接索引 + 高 ID map 回退；`tickMobs` 的玩家
  距离选择先用平方距离，避免每只生物对每个玩家重复开方。
  多人基准改用静止盔甲架，消除玩家死亡与移动广播造成的口径漂移。
- 修复“实体发布后解锁再构造生成包”的并发读：生物、载具、展示框、画、
  水晶、尖牙、潜影贝弹射物、闪电、药水/发射器投射物的 Add/Metadata 在
  发布前构造；掉落方块物理字段更新收回 `entityMu`，广播/掉落/Remove
  延后到解锁后。
- 新增 `TestProjectileSpawnAndTickConcurrent` 与
  `TestFallingBlockSpawnAndTickConcurrent` 并发回归；本机 `-count=10` 通过，
  完整 `-race` 仍由 CI 执行。
- 新增显示实体运行时 `text_display`/`item_display`/`block_display`：
  官方元数据索引 8–27（`tools/vgoracle/DisplayEntityData.java` 反射导出）、
  变换/插值/文本/物品/方块状态、`/summon`、`@e`、`/data`、`/kill`、
  实体跟踪和 entities.json 持久化。修复空闲释放未清空画/展示框/载具/
  落方块表导致重载重复的问题。
- `interaction` 已按官方 1.21.11 `Interaction` 类实现：宽度/高度/响应
  元数据索引 8/9/10、攻击/交互的玩家 UUID 与 worldAge 记录、
  `/data` 路径、`/kill`、`@e`、实体跟踪和 entities.json 持久化；
  回归测试见 `TestInteraction*`。
- `/data` 选择器定位字段在 `entityMu` 内冻结；真正读取实体数据时再次
  进入 `entityMu`，命令线程不再在锁外读取已发布生物/掉落物/箭矢等可变
  指针，且无需为每个候选实体预先生成 SNBT；覆盖
  `TestCommandEntityDataReadsCurrentMobState`。
- 旧 Display JSON 缺少 `display_configured` 时按字段实际存在性恢复，
  避免把显式零值误判为缺省；覆盖
  `TestLegacyDisplayPersistencePreservesDefaultsAndExplicitZeros`。
- 玩家实体交互距离改为官方 `entity_interaction_range` 基础值 3.0；
  创造模式按官方 `creative_mode_entity_range` 修正增加 2.0。回归测试见
  `TestPlayerEntityInteractionRangeMatchesVanillaAttribute`。
- 生物/载具右键交互（上鞍、骑乘、载具容器、驯服宠物切换）统一复用同一
  实体交互距离，不再使用硬编码的 4/6 格；测试
  `TestMobInteractionUsesEntityInteractionRange`。
- 生物 `PersistenceRequired` 已可通过 `/data`/`/summon NBT` 设置并随
  entities.json 持久化；反弃用逻辑会保留显式持久化的生物。
- `NoAI` 已支持 `/data`/`/summon NBT`，停止寻路、游荡和主动攻击，同时
  保留生命/环境结算；与 `PersistenceRequired` 一起持久化。
- `Invulnerable` 已支持 `/data`/`/summon NBT` 与持久化，普通近战/环境
  伤害被忽略，`/kill` 仍可移除；回归测试
  `TestInvulnerableMobIgnoresAttackButKillCommandWorks`。
- `Glowing` 已支持 `/data`/NBT 与实体共享 flags 同步；与 `NoAI`、
  `Invulnerable`、`PersistenceRequired` 一起持久化。
- 修复无玩家空闲全量卸载的帧缓存残留：`unloadAllChunks` 统一清空 LRU
  `entries/order`，不依赖本次 `UnloadAllExcept` 返回的位置；回归测试
  `TestIdleServerReleasesChunks`。
- 修正 1.21.11 实体元数据序列化器类型：Pose 使用 POSE=20、
  HangingEntity 朝向使用 DIRECTION=12、Painting variant 使用
  registry-holder=30；回归测试
  `TestEncodeEntityMetadataPose` 与
  `TestEncodeEntityMetadataDirectionAndPaintingVariant`。
- Windows i5-10210U、Go 1.27.4、同一 workload、`-benchtime=3s -count=3`
  中位数约 **493 → 310 µs/op（−37%）**，分配约 12 → 10 allocs/op；
  低 ID 索引首次启用增加约 1.5 MiB 常驻内存。详见 PERFORMANCE_HISTORY 3.73。
- 验证：`go build ./...`、`go vet ./...`、本轮文件 gofmt、文档链接检查、
  生物/生成/维度/实体跟踪定向测试、协议 20s fuzz 均通过。按要求未运行全量
  测试；真实客户端与 `-race` 仍由 CI/外部验证。


## 1.18 2026-12-08 review：回退递归地物实验并修复并发生成

- `7a78585` 的 depth-12 前序邻居递归在默认配置下，每个中心区块会拉起
  247 个不同区块的地物计算（4 个前序邻居逐层递归；feature 缓存上限
  32/96/160 均小于工作集），单区块 `TestRegionFeatureCacheDeterministic`
  超过 10 分钟仍未完成；同时升级路径在 `done` 未清零时会向并发调用方
  返回旧深度的结果，`setPrepared/takePrepared` 与新的 entry 锁还存在
  发布竞争。
- 回退 `internal/world/vanilla/feature_region.go` 到 `sync.Once`，移除
  `featurePriorDepth`、深度升级、`newFeatureWorld` 的缓存 overlay 与
  `GMCS_DEBUG_TREE_TRACE` 热路径环境变量/打印；保留 `features_part3/5`
  中经官方 1.21.11 jar 反编译确认的语义修正。
- 修复并发生成同一区块时中心地物丢失：`applyRegionFeatures` 在
  `centerResult == nil` 分支调用 `ensureFeatureResult` 后，不再假设本次
  调用一定执行了 `applyFeatures`（另一个 goroutine 可能赢得
  `sync.Once`）；现在无条件重放返回结果（对已写方块幂等）。新增
  `TestRegionFeatureCacheConcurrentDeterministic`（4 个会话并发 vs 串行）。
- 保留的官方语义修正（均有测试/反编译证据）：
  - `OCEAN_FLOOR`/`OCEAN_FLOOR_WG` 谓词为
    `BlockStateBase.blocksMotion()`（官方 jar `euq$a` + `euq.c =
    eog$a::d`）；已用 `tools/vgoracle/BlockMotion.java` 导出全部 29,671 个
    状态的位集（`internal/registry/block_motion_generated.go`）。树叶计入，
    花草/流体不计入；雪层/地毯/蜘蛛网不能用碰撞形状代替。
  - `MOTION_BLOCKING` = blocksMotion 或含流体；`NO_LEAVES` 再排除树叶。
  - `SurfaceWaterDepthFilter` = `WORLD_SURFACE - OCEAN_FLOOR <=
    max_water_depth`（官方 `ffb` 字节码）。
  - `place_on_ground` 目标为 air/vine，ground 使用
    `BlockStateBase.isSolidRender()`，heightmap 位置比较使用“最高方块 +1”
    （官方 `fcx` 字节码）。
  - `would_survive` 的树苗支撑只接受 `#minecraft:dirt`/farmland。
  - `treeLogs` 只记录原木/树枝，不再混入 `setTreeDirt` 的泥土；
    `treeLogPositions` 优先使用当前树的日志列表，空时回退扫描。
- 参考结果（`tools/vancmp`，seed 4321，`forestclean3` 区块 5..8 × 35..38，
  仅 oak/birch log/leaves）：当前 **7,686 / 1,572,864**；fancy oak 官方
  树形/树冠修正后，旧近似为 7,677，12-08 快照为 8,067，`HEAD^` 7,315。
  在完整官方谓词组合下单独回退：OCEAN_FLOOR
  树叶 → 8,510；
  `place_on_ground` 目标 air/vine → 7,806；solidRender 地面 → 7,526。
  这说明官方谓词与剩余树型/selector/合并顺序近似存在耦合；当前保留
  官方谓词，不声称降低森林总残差。单地物
  强制 fancy-oak count=1（7,36）当前 0 / 98,304（旧近似 96）；完整
  selector/region 目标区块仍为 309 / 98,304，剩余来自 selector 与跨区块
  feature 合并顺序。
- 性能：实体跟踪 `trackedIDSet` 对 ID < 65536 使用精确位图、高 ID 回退 map；
  `BenchmarkServerTickManyPlayers` 3 次中位数约 693 → 511 µs/op（−26%），
  约 +8 KiB/玩家；范围判定改为预计算平方（见 PERFORMANCE_HISTORY 3.72）。
- 性能（2026-12-09）：实体存活索引同样改为低 ID 直接索引、高 ID map 回退，
  多人基准改用静止盔甲架稳定口径；同 workload 中位数约 493 → 310 µs/op
  （−37%），按需扩容复测约 461 → 292 µs/op，分配约 12 → 10；
  位置槽常用约 24 KiB、最大约 1.5 MiB（见 PERFORMANCE_HISTORY 3.73）。
- 性能（Windows 同机 `BenchmarkGenerateChunkSequential`，
  `-benchtime=5x -count=3` 中位数）：修复前 `HEAD^` 387.7 ms/op、
  60.1 MB/op、219,465 allocs/op；修复后 385.7 ms/op、60.1 MB/op、
  219,463 allocs/op（同机同 workload，无回退）。
- 命令词法：`splitCommandTokens` 增加带原始区间的变体；`/execute` 现在接收
  `/execute` 之后的原始参数，`run tellraw` 使用 `run` 之后的原始子串，
  `/tellraw` 支持带空格 JSON 与外层单/双引号。新增
  `TestTellrawQuotedAndExecuteRawJSON`；命令相关定向测试通过。
- `/fill` 写入/覆盖台阶后按 `StairsBlock.getStairsShape` 刷新水平邻域
  shape（`TestFillUpdatesStairShapes`）；`/setblock`/`/fill` 现在支持台阶/半砖、
  门/活板门/栅栏门/告示牌/梯子/栅栏/玻璃板的完整属性
  （`Registry.StairState`/`SlabState`/`DoorState`/`TrapdoorState`/
  `FenceGateState`/`SignState`/`LadderState`/`FenceState`/`PaneState`/
  `WallState`，`TestParseBlockStateSpec`）。红石线全状态、告示牌 attached
  变体等少量复杂状态仍按注册表已有属性或默认状态。
  `/fill` 在全部写入完成后统一对变化位置调用
  `updateRedstoneAround`/`updateFluidsAround`；新增 `TestFillUpdatesRedstone`/
  `TestFillUpdatesFluids` 覆盖红石灯点亮与水流扩散。
- `/fill ... replace <过滤方块>` 支持只替换匹配方块；新增 `TestFillReplaceFilter`。
- 新增 `/clone <begin> <end> <destination> [replace|masked|filtered <方块>]`：
  先完整读取源区域，复制方块状态与方块实体数据；支持 replace/masked/filtered、
  目标方块实体清理、光照/红石/流体/台阶 shape 更新。测试：
  `TestCloneCommandReplaceAndMasked`、`TestCloneCommandCopiesBlockEntity`、
  `TestCloneCommandFiltered`。
- 新增 `/title <目标> title|subtitle|actionbar <JSON> | times <淡入> <停留> <淡出> |
  clear|reset`，使用 `EncodeSetTitleText`/`EncodeSetSubtitleText`/
  `EncodeSetActionBarText`/`EncodeSetTitlesAnimation`/`EncodeClearTitles`；
  测试 `TestTitleCommand` 与协议布局测试 `TestEncodeTitlePackets`。
- 新增 `/stopsound <目标> [source] [sound]` 与 `EncodeStopSound`；
  支持 11 个 SoundSource 类别和具体声音 ID；测试 `TestStopSoundCommand`/
  `TestEncodeStopSound`。
- 新增 `/bossbar add|remove|list|get|set`：名称组件、颜色、样式、值、最大值、
  可见性、玩家列表；玩家列表按 UUID 保存，断线只停止当前显示、UUID 保留（对齐官方
  `CustomBossEvent`），复用实体 Boss 条的 add/health/title/style/flags/remove
  同步。测试 `TestBossBarCommandLifecycle`/`TestBossBarCommandValidation`/
  `TestBossBarCommandListAndGet`/`TestBossBarCommandStatePersists`。自定义条
  持久化到 gmcs 的 `command_state.json`（非官方 level.dat），重启后保留；
  与原版 level.dat 的自定义条不互通。
- `/effect give` 增加可选 `隐藏粒子` 参数与 `infinite` 时长（-1），
  设置 visible flag（图标仍显示）；`TestEffectCommand` 覆盖无限时长与隐藏粒子。
- 审计修复：World 卸载在快照内清除 dirty 并在写盘前复核 chunk revision，
  避免卸载期间方块修改丢失；空闲维度释放保留 forceload；修正 forceload/tick
  命令树、query 参数与 nil 世界、teammsg 使用队伍显示名。
- 钓鱼靠近阶段广播 `minecraft:fishing` 粒子（每 4 tick、count=2）。
- 钓鱼宝藏随机附魔：弓/鱼竿/附魔书生成非诅咒附魔（等级 1..max）；
  `TestFishingTreasureEnchanted`。
- 钓鱼 junk 战利品：皮革靴/鱼竿按 set_damage 生成合法未损坏耐久；
  `TestFishingJunkDamage`。
- 钓鱼天气修正：靠近阶段按原版 `FishingHook.catchingFish` 的 step
  （雨天 +1、上方遮挡 -1）递减；等待阶段保持不变。`TestFishing*` 通过。
- 牵引绳：右键生物使用 lead 绑定到玩家，Set Entity Link 同步；超过 6 格
  向持有者拉近；再次使用解除；UUID 随 entities.json 持久化。当前只支持
  玩家牵引，不支持栅栏绳结/掉落返还。`TestLeadAttachPullDetach`。
- 命名牌：右键生物使用物品自身的 `custom_name`，同步 Optional<Component>
  与 visible 元数据；空名称不消耗，名称随 entities.json 持久化。
  `/data get entity <目标> CustomName` / `CustomNameVisible` 可读取；
  `TestNameTagNamesMob`/协议布局测试。
- 新增 `/ban-ip <IP|玩家> [原因]` 与 `/pardon-ip <IP>`：`banned-ips.json`
  持久化，登录阶段优先拒绝；支持在线玩家名解析远端 IP。
  `TestBanIPCommandAndPersistence`/`TestBanIPLoginRejected`。
- 新增 `/forceload add|remove|query`：世界目录 `forceload.json` 持久化，
  最多 256 区块；卸载循环用 keep 谓词保留，Serve 每秒确保加载。
  `TestForceloadCommandAndPersistence`。
- 新增 `/random value|roll`，使用服务器确定性随机源；不支持命名随机序列。
- `/clear` 支持 `#minecraft:*` 物品标签过滤；`TestClearCommandItemTag`
  验证标签匹配与数量限制。
  `TestRandomCommand`。
- 新增 `/teammsg <消息>` 与 `/tm` 别名，只向同队在线玩家发送聊天；
  `TestTeamMsgOnlyTeamMembers`。
- 新增 `/tick freeze|unfreeze|step|rate|query`：冻结/恢复/单步控制
  tickLoop，运行时覆盖 tick 间隔；`TestTickCommandFreezeAndQuery`/
  `TestTickCommandStepAndRate`。确定性 `tick()` 测试入口不受影响。
- 新增 `/ride <目标> mount <载具>|dismount`：玩家强制骑乘可骑乘生物或载具，
  不要求鞍/交互距离；目标/载具已有乘客时拒绝。`TestRideCommandMountDismount`。
- `/execute if|unless loaded <x y z>`、`biome <x y z> <群系>`、
  `blocks <起点> <终点> <目标起点> [all|masked]` 与
  `items entity <目标> <槽位> <物品谓词>` 已接入；
  `TestExecuteIfUnlessConditions` 覆盖加载/未加载区块、群系、区域比较与
  快捷栏物品谓词。
- 新增 `/damage <目标> <伤害> [伤害类型] [at <x y z>|by <实体>]`：
  玩家/生物伤害，默认 `minecraft:generic`，支持来源位置/实体；测试
  `TestDamageCommandPlayer`。无 `by` 时沿用普通 hurt 流程，不额外绕过无敌帧。
- `/kick` 增加可选 `原因`，写入断开提示与广播；目标选择器仍可用。
- 控制台新增 `op <玩家> [等级]`/`deop <玩家>`，用于恢复被误删的
  `ops.json` 管理员（`TestConsoleOpDeopRecovery`）。
- CI 修复：空闲 `unloadAllChunks` 递增 chunk cache generation 并设置
  `chunkCacheIdle`，丢弃卸载窗口内完成的迟到区块帧且无玩家时禁止回填缓存；`showDeathMessages` 测试不再裸写
  players map，改为验证受害者连接没有死亡聊天，消除 race。
- Review 收口：`/stop` 现在取消并等待全部后台循环后才 `closeWorlds`；
  管理名单损坏时启动 fail-fast；白名单/封禁/管理员/玩家数据写入使用
  fsync+rename；`/save-on` 独立权限节点；`/kick`/`/ban` 命令树可执行；
  `/help` 补齐管理员命令并加缺失说明回退；命令锁改为 per-server。
  已知：白名单仍按玩家名，不保存 UUID。
- 新增 `/save-off`/`/save-on`：关闭/开启周期自动保存（区块、实体、玩家、
  命令状态），显式 `/save-all` 与关闭流程仍保存；`TestSaveOffOnCommands`。
- 新增 `/stop`：通过服务器级 stop channel 触发 `Serve` 优雅关闭，
  由原有 shutdown 路径关闭连接并保存世界；`TestStopCommandSignalsServe`/
  `TestStopChannelStopsServe`（真实 Serve 等待循环退出）。
- 新增 `/op <玩家> [等级]`、`/deop <玩家>`，名单保存到世界目录 `ops.json`；
  存在时优先于 `gmcs.json` 的 `ops`，避免 `/deop` 后重启恢复权限。测试
  `TestOpCommandAndPersistence`。
- 新增 `/ban <玩家> [原因]`、`/pardon <玩家>`、`/banlist`，名单保存到
  世界目录 `banned-players.json`（name + reason）；登录阶段优先于白名单拒绝
  封禁玩家并展示原因。测试 `TestBanCommandAndPersistence`/
  `TestBanLoginRejected`。
- 新增 `/whitelist on|off|add|remove|list|reload`，状态保存在世界目录
  `whitelist.json`；登录阶段拒绝未列入名单的玩家。测试
  `TestWhitelistCommandAndPersistence`/`TestWhitelistLoginRejected`（登录阶段
  Login Disconnect 已覆盖）。
- `/playsound` 扩展为官方参数顺序：`sound [source] [targets] [x y z] [volume] [pitch] [min_volume]`；
  复用 `soundSourceByName` 与 `parseCommandPositionFrom`，新增
  `TestPlaySoundSourcePosition`。`min_volume` 因 1.21.11 Sound Effect 包没有该字段
  只解析校验，不声称线上对齐。
- 新增 `/particle` 的无参数粒子子集（58 种，ID 由 `tools/genregistries`
  生成的 `minecraft:particle_type` 静态表提供），新增 `EncodeLevelParticles`（0x2E，字段顺序按
  官方 `ClientboundLevelParticlesPacket`）；支持坐标/`~`/`^`、delta、speed、
  count、force/normal、viewers；block/dust/item 等带数据粒子明确拒绝。
  测试 `TestEncodeLevelParticles`/`TestParticleCommandPacket`/
  `TestParticleCommandRejectsDataParticle`。

- 验证（本地 Windows，无 CGO）：`go build ./...`、`go vet ./...`、
  `go test ./internal/world/vanilla -run '<定向>' -count=1`
  （区域缓存/并发/树木/高度图/golden）通过；`-race` 未在本机运行
  （无 CGO），由 CI 覆盖。按操作者要求未运行 `go test ./...`。
- 已知限制：前序邻居可见性仍未实现为稳定的 region 调度；森林/村庄/
  下界残差仍非 0；真实客户端视觉未验证。


## 1.17 /tellraw 富文本命令（2026-12-08）

- 新增 `/tellraw <目标> <JSON>`，支持根字符串、`text`/`translate`、
  `color`、格式布尔、`extra`/`with` 的常用文本组件；使用网络 NBT 组件下发
  System Chat。
- 测试：`TestTellrawComponentEncoding`、`TestTellrawRejectsUnsupportedField`、
  `TestTellrawCommand`、`TestTellrawClickAndHoverEvents`。
- `font`、`click_event`（open_url/open_file/run_command/suggest_command/
  change_page/copy_to_clipboard/show_dialog/custom）与 `hover_event`
  （show_text/show_item/show_entity）已支持；custom 的 payload 支持
  字符串/布尔/数字/对象/列表的通用 NBT 转换。
  `/execute run tellraw` 的原始 JSON 参数已在 2026-12-08 修复（见 §1.18）。


## 1.16 含水方块流向参与（2026-12-08）

- `fluidInfoForFlow` 把 waterlogged 方块视为 amount=8 的水源，用于水流
  向量、掉落物推动、生物入水判定与海水判定；normal 流体状态解析保持不变，
  含水方块不会被水替换。
- 测试：`TestFluidInfoForFlowWaterlogged`、`TestWaterloggedCountsAsSource`。
- 未完成：含水方块仍不参与流体自身 tick、水位重算、完整流动衰减与实体
  碰撞顶面；桶的填充/取出逻辑独立于流体模拟。


## 1.15 末影龙火球基础路径（2026-12-08）

- `internal/server/dragon.go` 增加龙火球：环绕阶段每 100 tick 向 80 格内的
  末地玩家发射 `minecraft:dragon_fireball`，投射物复用箭矢/实体跟踪系统，
  命中后走现有爆炸结算；测试 `TestSpawnDragonFireball`。
- 已知差异：尚未实现原版龙息区域云、精确爆炸半径/伤害与客户端粒子；
  火球爆炸沿用现有 Ghast 2 格半径近似，不能称为完整原版龙火球。


## 1.14 流体高度与计划刻顺序（2026-12-08）

- `fluidSurfaceHeight` 对齐原版 `FlowingFluid.getHeight`：上方仍是同种流体时
  顶面高度为 1.0，否则为 `amount/9`；掉落物水流推动使用该高度判定流体是否
  接触碰撞盒。
- 流体计划刻新增调度序号，同一 tick 到期的多个流体位置按调度顺序稳定结算，
  不再依赖 Go map 遍历顺序；区块卸载/空闲释放同步清理序号表。
- 测试：`TestFluidSurfaceHeightAboveWater`、`TestFluidTickOrderSequence`。


## 1.13 钓鱼与投射物（2026-12-08）

- 新增 `internal/server/fishing.go`：鱼竿右键抛竿生成 `minecraft:fishing_bobber`
  投射物；浮标受重力/阻力与方块碰撞，落入水体后等待 100–599 tick（鱼饵每级
  −100 tick），再经过 20–80 tick 靠近与 20–40 tick 咬钩窗口；再次右键收杆按
  原版根表 quality 权重（85/10/5，宝藏受 open_water 限制）抽取战利品，
  生成 1–6 经验并损耗鱼竿耐久。
- 浮标复用箭矢投射物表，因此自动接入实体跟踪、Add/Remove 与位置同步；
  断开/死亡/换维度/超过 32 格时由 Tick 清理，静默移除不播放箭矢命中音效。
  飞行/漂浮时碰到掉落物/生物/玩家会钩住并跟随；收杆时对掉落物施加拉力、
  对生物尝试移动、对玩家发送速度包，钩住实体时不产出钓鱼战利品。
- 测试：`TestFishingCastAndReel`、`TestFishingBobberBiteCatchesLoot`、
  `TestFishingBiteWindowExpires`、`TestFishingLootTableValid`、
  `TestFishingRodBreaksAfterReel`、`TestFishingLureWaitTicks`、
  `TestFishingBobberHooksItem`、`TestFishingBobberHooksMob`、
  `TestFishingCategoryWeights`、`TestFishingOpenWaterVolume`。
- 未验证/已知限制：真实客户端抛竿/收杆视觉与音效、钩住生物/玩家的完整
  物理/客户端验证、雨量等待修正、原版逐项战利品附魔/损坏状态、鱼群靠近
  粒子；宝藏的 open_water 已改为 5×5×4 水源且要求空碰撞形状，流动水和
  waterlogged 固体不再计入，真实客户端视觉仍待验证。


## 1.12 世界生成 legacy 随机流与维度基础地形（2026-12-07）

- 修正 legacy 维度的 `old_blended_noise`：使用 `LegacyRandomSource(seed)`
  与顺序八度随机流，不再复用 `fromHashOf("terrain")`；末地下界密度探针
  8×8 均为 0。
- 修正下界 climate：temperature/vegetation 使用硬编码
  `firstOctave=-7, amplitudes=[1,1]` 与 `LegacyRandomSource(seed+0/1)`；
  legacy `minecraft:offset`（SHIFT）使用零噪声。
- 修正 `ImprovedNoise.noiseWithYScale` 的 y 插值系数（使用未抹平 hy）与
  `EndIslandDensityFunction` 的世界种子、`consumeCount(17292)`、abs/147
  取模。
- 修正 MultiNoise fitness 为平方和、k-d 树下界、section 中心群系采样；
  SurfaceSystem 改用 `BiomeManager.getBiome` 模糊群系；`below_top` 修正为
  `minY + height - 1 - belowTop`。
- 修正 OreVeinifier 使用 `fromHashOf("minecraft:ore").forkPositional()`。
- 修正末地黑曜石柱：空 `spikes` 配置回退 `SpikeFeature.getSpikesForLevel`
  （LegacyRandomSource 洗牌 0..9），补齐柱顶基岩/火/铁栏；不再每个区块
  原点生成 10 格假柱。
- 复跑结果（官方 1.21.11，seed 4321，8×8）：主世界密度 0、下界基础地形
  0、末地基础地形 0、末地完整地物+结构 0；下界完整 399,359、主世界完整
  26,369。含水层 5,195 是含矿脉采样的旧记录，`-ore-veins=false` 为 0。
  详见 `WORLDGEN_AUDIT` 10/11。
- 新增 `tools/vancmp -biome-at` 诊断；新增 legacy 随机流、末地柱、群系
  目标与注册表计数回归测试。
- 验证（2026-12-07 记录；2026-12-08 review 未重跑全量）：
  `go test ./...` 通过；`go test -race ./internal/world/vanilla` 通过。
  真实客户端视觉与下界完整地物/结构对齐仍未验证。


## 1.11 生物 AI 整理（2026-12-06）

- 新增 `docs/AI.md`，记录目标选择优先级、地表/水体/飞行寻路、特殊 AI、
  状态效果、生成上限与验证边界。
- 目标仇恨：玩家近战/箭矢与生物近战/雪球会记录攻击者；僵尸家族群体仇恨、
  僵尸攻击村民/傀儡、傀儡/狼优先反击生物攻击者。
- 寻路：地表八邻接对角 A*、三维水体/空气 A*、村民木门、路径失败回退。
- 特殊：唤魔者召唤冷却、凋灵半血召唤、劫掠兽咆哮、熊猫主基因、
  蜜蜂授粉/归巢、北极熊护幼、山羊冲撞加速。
- 生成：类别上限与模拟距离；状态效果：跳跃提升、力量/虚弱。
- 验证：完整 `go test ./...` 与完整 `go test -race ./...` 通过（Linux mi，
  2026-12-06）。真实客户端验证仍被环境阻塞，不计入完成。


## 1.10 本批交付（2026-12-05）

- 性能：实体跟踪集合改为 map 下标 + 切片遍历；`tickMobs` 每帧只构建一次
  玩家快照（位置/维度/可攻击/隐身），金盔甲懒计算；密度节点类型数值化。
  同机同时刻 A/B：`BenchmarkServerTickManyPlayers` 约 −31%、
  `BenchmarkEntityTracking` 约 −17%、`BenchmarkServerTick`（无玩家）约
  −5%、`BenchmarkGenerateChunkWarm` 约 −2%；分配不增加
  （见 PERFORMANCE_HISTORY 3.67）。
- 安全：网络 NBT 嵌套限制 512 层，修复深层 Compound/List 的栈溢出 DoS
  （见 SECURITY 7）。
- 可靠性：日志轮转失败后重新打开原文件，不再把日志永久写向已关闭句柄
  （新增回归测试）。
- 验证：最终代码 `go test ./...` 全量通过，`go test -race ./...` 全量通过
  （0 data race）；真实客户端渲染与长时间稳定性仍未验证。


## 1.10b 本批修复与验证（2026-12-05 起）

- [x] **饥饿系统对照 1.21.11 `FoodData.tick` 重写**：疲惫度每 tick 最多结算 1 点、
  快速/慢速自然恢复的两个计时器、Hard 难度饥饿可致死；新增
  `TestHungerExhaustionDrainsOnePerTick`、`TestHungerFastRegeneration`，
  并更新难度矩阵测试。
- [x] **伤害标签修正**：`bypasses_effects`（starve 不受抗性提升影响）与
  `bypasses_invulnerability`（/kill 不再被 0.5 秒受伤冷却吞掉）已接入
  `applyDamage`；新增 `TestDamageTagBypassesEffectsAndInvulnerability`。
- [x] **数据竞争修复**：`stateProvider.sample` 的 `randomized_property` 曾直接写
  共享 `SurfaceBlock.Properties` map；现按放置复制 map，新增
  `TestStateProviderRandomizedPropertyDoesNotMutateSharedState`。
- [x] **容器窗口指针竞争**：`session.openContainer` 在测试直接调用容器处理器与
  会话断开 `closeContainer` 之间无同步；新增 `windowMu`、
  `connContainer`/`setConnContainer` 访问器。`TestMerchantOpenTradeAndRestock`
  在 `-race -count=20` 下稳定通过，全量 `go test -race ./...` 通过。
- [x] **FancyTrunkPlacer 初始树冠挂点**：按 1.21.11 反编译改为
  `pos.above(trunkHeight-5)`，branchBase 仍为树干顶端。
- [x] **`BlendedNoise` 跨会话共享**：由 `NoiseRegistry` 按节点缓存只读实例，
  避免每个 3×3 邻域求值会话重建 16+16+8 八度 Perlin 树。
  49 区块冷预取基准的内存分配从约 1.13–1.15 GB 降至约 1.11–1.14 GB
  （单次 profile 中 `NewImprovedNoise` 的 29 MB 分配消失），耗时在噪声范围内
  无显著变化。
- [x] **`/data` 方块写路径**：`merge|modify|remove block` 支持容器 `Items`
      （set/append/merge、`Slot`/`id`/`count`）与 `LootTable`；实体路径继续
      支持 Tags/Health/FoodLevel/Saturation。测试：`TestDataBlockMutation`。
- [x] **`/data entity` 位置/朝向**：`Pos`、`Rotation` 支持实体传送与朝向
      同步；测试 `TestDataEntityPosAndRotation`。
- [x] **记分项 modify 与队伍侧栏**：`/scoreboard objectives modify <obj>
      displayname|rendertype <value>`；`sidebar.team.<color>` 映射到官方
      DisplaySlot 3..18，并与 `command_state.json` 持久化。测试：
      `TestScoreboardObjectiveModifyAndTeamSlot`、`TestSetObjectiveRenderType`。
- [x] **`/save-all` 完整性**：除区块外同时保存 players.json、entities.json、
      maps.json、command_state.json 与 level.json；测试
      `TestSaveAllPersistsPlayerData`。
- [x] **队伍系统**：`/team add|remove|empty|join|leave|list|modify`，
      支持 displayName/color/friendlyFire/seeFriendlyInvisibles/
      nametagVisibility/deathMessageVisibility/collisionRule/prefix/suffix；
      使用 Set Player Team（0x6B）下发 add/change/join/leave/remove，
      同队友伤在 `damagePlayer` 与玩家箭矢路径中拦截。
      测试：`TestSetPlayerTeamPacketLayout`、`TestTeamCommandsAndFriendlyFire`、
      `TestTeamCommandRejectsDuplicate`。队伍随 command_state.json 持久化，
      并纳入自动保存与 /save-all。
- [x] **三叉戟附魔**：忠诚命中后返回主人并保留完整物品堆栈；引雷在雷暴
  命中时在命中点生成闪电；穿刺对 `minecraft:sensitive_to_impaling` 目标
  每级 +2.5 伤害。激流仍未实现。
  测试：`TestTridentImpalingDamagesAquaticMobs`、`TestTridentLoyaltyReturnsToOwner`、
  `TestTridentChannelingStrikesLightning`。
- [x] **`/execute if|unless data`**：支持实体与方块实体的只读数据路径判定，
  路径存在即成立；Tab 补全加入 `if/unless`、`block/entity/score/data`。
  测试：`TestExecuteIfDataCondition`。
- [x] **`/scoreboard players operation`**：支持 `= += -= *= /= %= < > ><`，
  除零与只读 criteria 拒绝，按原版 `OperationArgument` 的 floorDiv /
  positiveModulo 语义。测试：`TestScoreboardPlayersOperation`。
- [x] **可观测性**：`MetricsSnapshot` 新增 `ChunkQueue`、`PendingChunks`、
  `LoadedChunks`，便于压测时观察区块流送积压与生成队列；预取命中率与
  单区块耗时分布仍未接入。
- [x] **末影珍珠使用冷却**：按 1.21.11 `use_cooldown` 默认 1 秒（20 tick）
  限制重复投掷，冷却期间不消耗物品；发送 `Set Cooldown`，
  `tickPortals` 每帧递减。原版 `ItemCooldowns` 不持久化，故重连清空。
  测试：`TestEnderPearlCooldown`。
- [x] **记分板自动计分**：`health/food/air/armor/xp/level` 按
  `ServerPlayer.tick` 的 `ceil` 语义持续写入；玩家死亡累加 `deathCount`，
  PvP 击杀累加 `playerKillCount`，玩家近战/横扫/箭矢与 PvP 击杀累加
  `totalKillCount`；只读 criteria 拒绝 `/scoreboard players set|add|remove`
  手动改写。广播只在分数变化时发送。
  测试：`TestScoreboardAutoCriteriaValues`、`TestScoreboardDeathAndPvPCriteria`、
  `TestScoreboardArrowKillIncrementsTotalKill`。
- [x] **协议解析 fuzz/边界**：新增 `FuzzServerboundParsers`，对本批全部
  serverbound 解析器运行 120 秒 / 约 147 万次输入，未发现 panic；同时为
  `readStringAt`、`SkipNBT`、`decodeVarIntAt` 与固定长度解码补负/越界 offset
  检查，并拒绝协议字符串中的非法 UTF-8
  （`TestReadStringAtRejectsInvalidOffset`）。回归种子随 `go test` 执行。
- [x] **参考世界复现**：新增 `scripts/gen-reference-world.sh`；用官方
  1.21.11 服务端（种子 4321，forceload 区块 5..10 × 35..39，完整地物、
  关闭结构）复跑树木窗口。当前 4×4 窗口（7..10 × 36..39）log/leaves
  残差在 FancyTrunkPlacer 挂点修正前为 **11,927 / 1,572,864**、修正后为
  **12,026 / 1,572,864**；不能与历史 4,399 的数字混用。该残差说明区域级
  feature 合并顺序仍是主要差异，单点几何修正不足以让它归零。
- [x] 全量 `go test -race -count=1 ./...` 通过（server 378.2 s、world 21.5 s、
  world/vanilla 200.8 s，0 个 data race）；`go vet ./...`、`gofmt`、
  `scripts/check_docs_links.py` 通过。
- 未验证：真实客户端渲染、2 小时 soak、100 次重连仍未执行；森林/村庄结构
  残差未收敛到 0。


## 1.9 最近交付（2026-12-04）

- 移动：服务端重力/流体推动、船/矿车/猪骑乘、箱子船库存、载具持久化、
  船桨动画、矿车基础轨道、鞘翅启动、传送确认、铁轨自动连接。
- 战斗/效果：力量/虚弱近战、隐身索敌、抗性/火焰抗性、药箭基础。
- CI：低分辨率时钟防御、传送确认不再丢弃正常位置包、载具库存与测试竞争修复。
- 世界生成：结构随机流、jigsaw 顺序、树木 FeatureSorter/Blob/PlaceOnGround
  对齐，村庄与树木参考残差已记录。
- 性能：区块冷加载使用 LRU 基础地形缓存（160）、3 路预生成并发与地物邻域
  并行；7×7 参考从约 13.5 s 降至约 4.6–4.8 s，21×21 从约 107.7 s 降至约 38.3 s；基础地形缓存改为紧凑调色板快照，冷加载常驻内存明显下降。
- 实际冷加载验证：4 客户端 30 s 生成 545 个 ChunkData（≈18.2 区块/s），
  服务端 Working Set 峰值约 386 MiB，满足 >10 区块/s 且 <500 MiB 的目标。
- 世界生成器整理：统一 `SurfaceBlock.Equal`、`absInt/floorDouble/maxInt/minInt`
  等基础工具，移除地物/结构处理器中的重复比较实现；复用 transient map 容量。
- 命令：Brigadier 风格引号/转义词法、`@p/@a/@r/@s` 目标选择器与距离/数量/排序
  过滤、`~`/`^` 坐标、实体/方块/物品/维度参数类型声明；`/say` 支持引号消息；
  `/enchant` 支持目标选择器，`/fill` 支持 hollow/outline；新增 `/execute`
  核心链（`as/at/positioned/rotated/run`）、`@e` 玩家/生物/掉落物选择器、
  `/clear` 物品过滤与数量；新增 `/data get` 只读、`/locate biome`、`/tag`
  与内存 `/scoreboard`，并声明整数参数范围。
- 方块：waterlogged 状态查询、实体水域判定、桶取放、比较器读取物品展示框
  与阳光传感器已接入；活塞移动动画/MOVING_PISTON、绊线电源已接入，跨类型
  计划刻顺序仍待逐项对拍。
- 下界：新增炽足兽与自然僵尸猪灵生成，补齐下界生物池；下界要塞/堡垒遗迹
  结构仍待专用生成与参考对拍。
- 实体覆盖：新增 25 种基础实体类型（村民/流浪商人、猫/豹猫、鹦鹉/蝙蝠、
  马/驴/骡/骷髅马/僵尸马/骆驼、悦灵、美西螈/青蛙/蝌蚪/海龟/河豚、守卫者、
  史莱姆、哞菇、嗅探兽、犰狳、商队羊驼、盔甲架）；已接入注册表、刷怪表、
  掉落、持久化和 `/summon`。本批同时补上史莱姆体型/分裂、守卫者光束伤害、
  哞菇挤奶、马/驴/骡/骆驼/骷髅马/僵尸马基础骑乘与 body 装备槽（马铠/狼铠/
  羊驼地毯）；猫/豹猫/鹦鹉/狼驯服 flags 与持久化也已接入；特殊 AI 仍按实体
  家族继续收敛。
- 小型兼容：猪鞍同步元数据（Pig 索引 17）、瓶子草覆盖高草/大型蕨双格、
  床 occupied 与 Pose 元数据同步、充能苦力怕头颅与骷髅射杀苦力怕的唱片掉落、
  海豚自然生成候选、原版额外生物战利品、细雪/喷溅水瓶灭火、不死图腾、
  玩家基础元数据（主手/吸收/分数）。

> 更细的逐项交付记录见 `已完成` 附录 A 与 `待完成` 附录 B；新增记录不要再复制到本节。


## 1.8 性能、内存与 CI

- PGO 配置随代码更新并记录收益（`cmd/gmcs/default.pgo` +
  `scripts/genpgo.sh` + `PERFORMANCE.md`）。
- 区块冷加载使用 LRU 基础地形缓存、预生成并发、地物邻域并行与结果复用；
  7×7 参考从约 13.5 s 降至约 4.6–4.8 s，21×21 从约 107.7 s 降至约 38.3 s。
- 空闲内存释放：清理生成器缓存并在空闲阶段主动 `FreeOSMemory`；20 客户端
  压测退出后 RSS 约 242 MB → 55 MB（单机 loopback）。
- 审计基线 `04b36d1` 记录 Linux 普通全量、`-race` 全量与模拟 12 客户端
  三维度并发通过；`030efee` 的全量 `-race` 已通过一次（2026-12-05），
  本批修改后的定向 `-race` 也通过；“同一提交连续两次”门禁仍未完成。


## 1.7 协议、命令与网络

- Play/Configuration 主要包、区块批处理按客户端回报速率限流、有界帧缓存、
  传送确认跟踪已接入。
- 命令：Brigadier 风格引号/转义词法、`@p/@a/@r/@s` 与部分 `@e` 过滤、
  `~`/`^` 坐标、`/execute` 核心链、`/clear`、`/data get`、`/locate biome`、
  `/tag`、内存 `/scoreboard`、`/gamemode` 与 F3+F4 权限路径已接入。
- `packetoracle`/`internal/protocol/oracle` 已覆盖主要爆炸/实体/方块更新包，
  新增包有布局回归测试。


## 1.6 非生物实体

- 已有主要路径：玩家、掉落物、经验球、箭/光灵箭、三叉戟、雪球、末影珍珠、
  小火球/火球/凋灵头颅/旋风风弹/羊驼唾液、喷溅/滞留药水、TNT、闪电、
  物品展示框、末影龙、末地水晶、各类船/箱子船、各类矿车。


## 1.5 生物

- 友好/被动：牛/哞菇/猪/羊/鸡/兔/马/驴/骡/骷髅马/僵尸马/骆驼/羊驼/
  商队羊驼/狼/猫/豹猫/鹦鹉/狐狸/熊猫/北极熊/山羊/蜜蜂/海龟/美西螈/
  青蛙/蝌蚪/悦灵/蝙蝠/村民/流浪商人/雪傀儡/铁傀儡/炽足兽/发光鱿鱼/
  快乐恶魂/嗅探兽/犰狳等已有基础类型、掉落与部分交互。
- 敌对：僵尸/骷髅/苦力怕/蜘蛛/洞穴蜘蛛/蠹虫/末影螨/溺尸/尸壳/流浪者/
  沼泽骷髅/僵尸村民/僵尸猪灵/猪灵/猪灵蛮兵/疣猪兽/僵尸疣猪兽/烈焰人/
  恶魂/岩浆怪/凋灵骷髅/女巫/掠夺者/卫道士/唤魔者/劫掠兽/恼鬼/监守者/
  旋风人/凋灵/守卫者/远古守卫者/幻翼/潜影贝/史莱姆/末影龙/骆驼尸壳/
  鸣骇者/干枯者/僵尸鹦鹉螺/幻术师/巨人等已有基础类型与部分特殊行为。
- 中立：末影人/猪灵/僵尸猪灵/狼/羊驼/商队羊驼/熊猫/北极熊/山羊/蜜蜂/
  铁傀儡/雪傀儡等已有受击/注视/条件触发路径与部分群体仇恨（山羊冲撞见
  §1.29）。
- 幼年变体、喂食繁殖、求偶冷却、挤奶、鸡蛋、剪羊毛、部分驯服 flags 与
  body 装备槽已接入。


## 1.4 物品、容器、配方与交互

- 处理型容器（熔炉族/酿造台/切石机/锻造台/铁砧/附魔台/砂轮机/堆肥桶/
  发射器/投掷器）与讲台/织布机/制图台已接入。
- 特殊配方覆盖护甲染色、旗帜复制、盾牌装饰、书复制、地图复制/缩放、
  烟花之星/火箭、装饰罐、修复、药箭、32 条 transmute；配方书总条目 1470。
- 物品组件（旗帜图案、成书、地图、染色、可疑炖菜、烟花等）随容器、
  `players.json`、`entities.json` 持久化；组件 ID 升序写出。
- 地图数据基础颜色/玩家标记/缩放/锁定与 `maps.json` 持久化已实现。


## 1.3 方块、注册表与光照

- 1,166 个方块注册项、全部 state ID、碰撞形状、光照/硬度/爆炸抗性基础表
  来自官方数据生成。
- 方块光照属性由 `tools/vgoracle/BlockLight.java` 逐状态导出紧凑表
  （29,671 个状态，运行时 59,342 字节）；`TestBlockLightMatchesOfficialSnapshot`
  逐状态对拍。
- 普通放置/破坏、台阶/楼梯/门/活板门/栅栏门、床、箱子/桶/漏斗/熔炉/
  酿造台、红石线/中继器/比较器/火把/按钮/压力板、活塞、流体基础、
  农作物/骨粉、发射器/投掷器、铁砧/砂轮/切石机/锻造台/附魔台、
  末地传送门/折跃门、TNT/火焰等已有按类别实现（均为 `[~]`，不是逐方块完成）。


## 1.2 世界生成

- **数据管线**：`tools/genworldgen` 从官方 jar 提取噪声设置、密度函数、
  噪声参数、群系气候/参数、雕刻器、地物、结构、模板与战利品表；未知节点
  类型/缺失引用 fail-fast。
- **基础地形**：密度函数图、`BlendedNoise`、含水层（`aquifer.go`）、
  表面规则全部 15 种节点、侵蚀恶地/冰山扩展、温度/Simplex/Perlin 噪声已移植。
- **雕刻器**：cave/canyon/cave_extra 按 1.21.11 反编译逐条校正；生成顺序为
  `NOISE → SURFACE → CARVERS`。
- **群系**：65 个 1.21.11 群系有官方参数、气候与表面规则引用；主世界使用
  多噪声群系源，下界/末地使用各自群系源。
- **地物**：204/204 被群系引用的 placed_feature 有运行时（`[x]` 172、
  `[~]` 32、`[ ]` 0）；矿石、树木、植被、湖泊、下界/末地地物均已接入。
- **结构**：34/34 官方结构有生成路径（`[x]` 0、`[~]` 34）；jigsaw、
  `random_spread`、`concentric_rings`、模板旋转/镜像、跨区块写入、基础
  processor、结构起点持久化已接入。
- **维度**：下界噪声/密度/表面/群系/地物/传送门/要塞/化石/废弃传送门已接入；
  末地噪声/密度/五群系/末地城/折跃门/末影龙/水晶/BossBar/通关事件已接入。
- **参考结果（历史记录，需按最新代码复跑）**：
  - 纯地形 64 区块：`0 / 6,291,456`
  - cave-only / cave+extra 64 区块：`0 / 6,291,456`
  - 远区内部基础地形：`0`
  - 远区 forceload 边界：`1,239 / 1,572,864`（未解释清楚，不计入完成）
  - 森林 4×4 树方块：`7,686 / 1,572,864`（fancy oak 官方树形/树冠修正后；
    历史 8,067/7,315）
  - 村庄 16 区块：`1,735 / 1,572,864`（2026-12-09 模板空气修复后复跑）

> 以上只要仍有非零残差，就不能把对应群系/地物/结构标记为完成。


## 1.1 可玩性基线

- 登录/配置阶段、区块流送、核心世界与容器、命令、天气、战斗、农业、
  状态效果、床重生、主要生物、服务端地图与配方书均已可用。
- 78 种生物已有基础类型/注册表/刷怪蛋/`/summon`/掉落/持久化路径；幼年变体、
  喂食繁殖、挤奶、鸡蛋、部分骑乘与载具已接入。
- 光照引擎（天空光/方块光传播、增量更新、Light Update 下发、区块持久化）
  已接入玩法判定与自然刷怪/刷怪笼光照门槛。


## A. 已完成功能明细（历史）

- [x] 项目初始化与 Go 模块骨架

- [x] 配置项与命令行参数

- [x] 配置文件持久化（gmcs.json，不存在时自动生成；缺失字段回退默认值；原子写入）

- [x] VarInt 与数据包帧处理

- [x] Minecraft 握手与状态协议解析

- [x] Server List Ping 响应

- [x] ping / pong 往返

- [x] 基础测试与 race 检查

- [x] 玩家登录（Login Start → Set Compression → Login Success → Login Acknowledged）

- [x] Configuration 阶段（Brand、Feature Flags、Known Packs 协商、Registry Data、Update Tags、Finish Configuration）

- [x] 全部 23 个同步注册表同步（完整条目列表，条目 NBT 由 Known Packs 提供）

- [x] 全部所需标签同步（Update Tags：8 个同步注册表 + 6 个静态注册表，静态注册表 ID 来自官方数据生成器报告）

- [x] Play 阶段进入世界流程（Login、Spawn、Game Event、Center Chunk、Chunk Data、Synchronize Player Position、Player Info、System Chat）

- [x] Play 阶段 Keep Alive 与并发写保护

- [x] 区块 1.21.11 序列化（单值调色板与 4–8 位间接调色板、紧密位流打包、真实天空光/方块光与 Light Update）

- [x] 区块逐格存储（16×16×16 section 惰性分配，支持任意方块混排）

- [x] 地形生成（超平坦：基岩 + 两层泥土 + 草方块，与原版超平坦预设一致；**已被原版算法生成器取代**）

- [x] 地图存储（区域文件：32×32 区块/文件、与原版一致的头部布局、zlib 压缩、
  copy-on-write 增量写入 + sidecar 日志崩溃恢复、空闲扇区复用/truncate、
  自动保存与关闭保存）

- [x] 物品基础（ItemStack 协议编解码、物品注册表 ID 表、玩家背包 41 槽、快捷栏初始物品下发）

- [x] 聊天（Serverbound Chat 解析、未签名 Player Chat 广播、加入/退出系统消息、玩家列表同步与移除）

- [x] 离线 UUID 与用户名校验

- [x] 客户端命令支持（Declare Commands 命令树；/help、/list、/say、/spawn、/gamemode 服务端执行）

- [x] 正版登录（online_mode：AES-128/CFB8 加密握手、会话服务器 hasJoined 验证、玩家属性透传）

- [x] 多区块加载与视距控制（进入世界发送视距内区块；跨区块移动增量发送与卸载，Set Center Chunk）

- [x] 种子地形生成（值噪声高度图、水域与沙滩、橡树；同种子确定性生成，出生点取实际地形；**已被原版算法生成器取代**）

- [x] 首次运行时随机生成世界种子并写入配置文件（之后固定）

- [x] 世界边界（world_border_size：初始化边界包、越界移动回正、生物不越界生成/移动）

- [x] 游戏模式（配置默认模式、/gamemode 切换、创造/旁观免伤）

- [x] 玩家位置跟踪（移动数据包解析、NaN/越界校验）

- [x] 生物/NPC（僵尸生成与上限、追击/游荡 AI、Entity Position Sync 广播、死亡/远离清理）

- [x] 伤害系统（玩家攻击生物、僵尸攻击玩家、伤害事件/痛动画/音效/生命同步、死亡消息与重生流程）

- [x] 战斗手感完善（攻击抬手 0.5 秒与挥手动画、受伤动画、视线遮挡判定、受击无敌帧、击退）

- [x] 真实 1.21.11 客户端实机验证（OptiFine，完成登录 → 配置 → 进入世界 → 渲染区块）

- [~] 客户端解码 oracle（`tools/packetoracle` + `internal/protocol/oracle`）：
  使用 1.21.11 客户端 jar 的真实 `StreamCodec` 与
  `RegistryFriendlyByteBuf` 解码服务端编码，校验完整消费；已覆盖
  `Add Entity`、`Set Entity Data`（TNT fuse/block_state）、`Explode`、
  `Block Update`、`Sound`、`Set Entity Motion`、`Remove Entities`、
  `Entity Event`、`Set Health`、`Player Combat Kill`，以及 Configuration 的
  brand 与 finish；清单见 `docs/PACKET_ORACLE.md`（159 个 clientbound 包）。
  剩余包尚未接入 oracle；oracle 依赖客户端 jar 与 Java，默认 Skip，
  通过 `GMCS_ORACLE=1` 开启


- [x] 生物持久化（世界目录 entities.json：位置/生命/朝向；周期自动保存与关闭保存，重启恢复）

- [x] 生物行为完善（转向时广播头部朝向、被挡住时随机侧移避障、移动仅广播给一定距离内的玩家）

- [x] 初始物品数量（`starting_items` 支持 `name*count`，上限 64）

- [x] 关键路径 benchmark（区块生成/编码、实体包、服务器 Tick；见 docs/PERFORMANCE.md）

- [x] 区块编码热路径优化（调色板线性查找、消除中间数组与缓冲区重复增长；实测约 12.8× 提速）

- [x] 区块内存卸载（远离所有玩家的区块移出内存缓存；脏区块卸载前先写盘，重新接近时从磁盘恢复）

- [x] 玩家数据持久化（players.json：位置/生命/饥饿/经验/游戏模式/物品栏；退出/关闭与
  周期（30 秒）保存，重连恢复；死亡状态持久化，重连后保持死亡需重生）

- [x] 正版模式完善（服务器列表 enforcesSecureChat、玩家列表携带皮肤属性；快速重连不再误删新会话）

- [x] 玩家实体同步（Add Entity/移动与朝向广播/退出移除；攻击其他玩家与挥手动画）

- [x] 方块交互（生存/创意破坏与放置、Block Update 广播、创造物品栏、修改随区块保存持久化）

- [x] 贡献指南与迁移指南（docs/CONTRIBUTING.md、docs/MIGRATION.md）

- [x] CI/CD（GitHub Actions：gofmt/vet/测试/race/交叉编译矩阵；tag 推送构建并发布多平台产物）

- [x] 完整挖掘系统（对齐原版 ServerPlayerGameMode 1.21.11 字节码）：
  1104 个方块硬度表（含 requiresCorrectToolForDrops）与 38 种工具的
  minecraft:tool 规则（正确工具除数 30 / 非正确 100）；挖掘进度（0.7 阈值
  完成、延迟破坏、瞬时破坏）、Block Destruction 进度动画、Block Changed Ack
  （下一 tick 回显 sequence）、方块交互距离按原版 4.5/5.0 + 1.0 容差
  （眼睛到碰撞盒）、悬空挖掘 ÷5；掉落仅在“正确工具”满足时生成；
  工具耐久按 damage_per_block 损耗（损坏时移除并广播 Entity Event 0）；
  创造模式：剑/三叉戟/重锤不可破坏（can_destroy_blocks_in_creative）、
  命令方块/结构方块等 GameMasterBlock 不可破坏（无权限系统按非管理员处理）、
  可破坏基岩（与原版一致）；F 键主副手交换（状态 6）；
  破坏粒子/音效（LevelEvent 2001）；
  实测对照（官方服务端探针）：Block Changed Ack 回显 sequence（仅
  START/ABORT/STOP，同一 tick 多个动作取最后序号、下一 tick 下发；
  2026-12-03 补：UseItemOn/UseItem 的 sequence 也必须确认，否则客户端
  方块预测不会撤销——TNT 幽灵方块的根因）、
  无 STOP 不破坏、新目标 START 时对旧跟踪位置回传 Block Update 纠正；
  掉落状态编号 3=DROP_ALL_ITEMS / 4=DROP_ITEM 由 1.21.11 包枚举顺序
  （readEnum 即序号）与 ServerPlayer.drop(boolean) 分支字节码确定；
  探针为伪客户端（官方服务端因未完成区块跟踪不下发区块包、setblock 报
  "Could not set the block"），挖掘时序/破坏动画/掉落生成的原版端到端
  对照未完成，待真实客户端复测

- [x] 玩家摔落伤害（着地标志跟踪、下落 >3 格落地掉血、落水免疫、`minecraft:fall` 伤害类型）

- [x] 命令权限系统（配置 `ops` 名单；管理命令按玩家过滤命令树并在执行时再次校验）

- [x] 命令补全建议（Command Suggestion Request/Response；命令名与多参数补全，
  含 `/gamemode` 目标、`/give` 玩家、物品/方块/实体/效果/附魔名，按权限过滤）

- [x] 构建产物优化（PGO：`cmd/gmcs/default.pgo` + `scripts/genpgo.sh`；链接参数 `-buildid=`；实测与体积数据见 docs/PERFORMANCE.md）

- [x] 内存与热路径优化（压缩对象池、区块发送缓冲复用、列高度缓存；实测见 docs/PERFORMANCE.md）

- [x] 区块 heightmap（Chunk Data 发送 WORLD_SURFACE/MOTION_BLOCKING，9 位/列、37 long，随方块修改即时生效）

- [x] 掉落物与拾取（Q/Ctrl+Q 丢弃与视线抛掷、重力/摩擦物理、拾取合并与动画音效、死亡掉落、到期/虚空消失、entities.json 持久化）

- [x] 区块批量协议（进入世界与跨区块发送以 Chunk Batch Start/Finished 包裹；按客户端 Chunk Batch Received 速率限制流 worker 每 50ms 窗口的区块数）

- [x] 命令权限等级与 `/kick`（`ops` 支持 `name` 或 `name:level`（1–4）；`/say`、`/gamemode` 需 2 级，`/kick` 需 3 级；`/kick` 支持玩家名补全）

- [x] 摔落保护方块（干草堆 ×0.2、床 ×0.5、粘液/蜂蜜/细雪免疫；落水免疫已有）

- [x] 方块破坏掉落（简化掉落表：石头→圆石、草方块/土径/耕地→泥土、矿石→原矿/宝石、
  黏土→4 黏土球等；玻璃/树叶/冰/水/基岩无掉落；创造模式不掉落；
  掉落按原版“正确工具”门控（见下“完整挖掘系统”）；无精准采集/时运/概率掉落）

- [x] 单包位移校验（超过 100 格/包的位置包被拒绝并回拉；已有 NaN/越界 Y/世界边界校验）

- [x] pprof 诊断监听（配置 `pprof_address`，默认关闭；`/debug/pprof/*` 提供 CPU/内存分析）

- [x] 负载压测工具（`cmd/gmcsload`：离线模式模拟并发客户端，输出进入世界耗时、
  收包量、流量、包类型分布与模拟行为统计；单机 50 玩家实测见 PERFORMANCE.md）。
  逐步补充了随机漫游、疾跑/潜行输入、跳跃、视角转动、挥手、攻击最近实体、
  离线聊天、重复命令、Client Tick End 与死亡自动重生。

- [x] 区块紧凑存储（section 调色板 + 位流；每区块内存 ≈72 KiB → ≈9 KiB，
  1600 区块 HeapAlloc ≈111.9 MiB → ≈12.3 MiB；生成/编码同步提速，实测见
  PERFORMANCE.md）

- [x] 区块存储管线优化（按槽位读取不整区解压、区域文件 copy-on-write
  增量写入与 sidecar 日志恢复、空闲扇区复用、压缩器对象池、精确大小写入、
  区域文件最多 4 路并行保存；保存编码+压缩分配 ≈1.39 MB/区块 → ≈129 KB/区块）

- [x] 区块磁盘格式 v13：section 调色板 + 连续位流（uvarint 调色板、单值 section
  省略位流、16 位直接存储），真实区块未压缩负载约 -74%、zlib 后约 -17%；
  保留 v1–v12 读取兼容，`tools/mapconvert` 自动使用新格式（见 PERFORMANCE.md）

- [x] 容器交互与方块实体（箱子/陷阱箱/木桶/发射器/投掷器/漏斗/潜影盒 17 色；
  打开/关闭窗口、取放/Shift 快速移动/数字键交换/创造复制/Q 丢弃/拖拽分发/双击收集、
  玩家物品栏窗口 0 的非合成槽位、内容随区块持久化、破坏掉落、开合动画与距离校验；
  方块实体随区块负载 v2 存储，向后兼容读取 v1）

- [x] 服务器端移动物理（逐 tick 速度上限 10×√tick、穿墙检测、服务器端地面检测驱动的
  摔落伤害；不再依赖客户端的着地标志）

- [x] 掉落物物理完善（逐轴 AABB 碰撞、周期合并（每 4 tick、0.5 格内、不隔墙）、
  按来源区分拾取延迟（挖掘 10 tick / 玩家与死亡 40 tick）、岩浆/火/仙人掌销毁、
  水中漂浮、未加载区块冻结）

- [x] 命令级节点权限（`permissions` 按玩家授予节点，支持 `gmcs.command.*` 与 `*` 通配、
  `"*"` 玩家条目；等级或节点任一满足；命令树/补全/执行统一校验）与聊天玩家名补全

- [x] 聊天消息签名（消息链跟踪、RSA-SHA256 签名验证、消息确认窗口（offset/位图/校验和）
  与签名转发；失败按原版组件断开连接）与聊天会话分发（解析并保存 `chat_session_update` 公钥、
  通过 Player Info 的 Initialize Chat 动作分发给其他玩家；重复上报忽略、公钥降级断开）

- [x] 饥饿系统（按 1.21.11 `FoodData.tick` 逐条实现：疲惫度 >4 每 tick 最多扣 1 点
  饱食度/饥饿值；满饥饿 + 饱食度时每 10 tick 快速恢复 `min(saturation,6)/6`；
  饥饿 ≥18 时每 80 tick 慢速恢复 1 点；饥饿 0 时每 80 tick 按难度判定饥饿伤害，
  Hard 可致死；和平难度不掉饥饿值）；进食支持 44 种食物，数值来自官方物品数据；
  蜂蜜瓶额外清除中毒并返还玻璃瓶。经验击杀获得、随玩家数据持久化、死亡清空。

- [x] 难度与最小游戏规则（对照 1.21.11 `Difficulty` / `GameRules`）：
  `difficulty` 配置（peaceful/easy/normal/hard，默认 easy）与 `difficulty_locked`，
  Join/Respawn/跨维度 teleport 发送 Change Difficulty；火焰蔓延概率、
  饥饿伤害分支、和平难度清除敌对生物且不因疲劳降低饥饿值、自然恢复/疲劳消耗
  已按 `FoodData.tick` 接入。
  `/gamerule`（等级 2，含补全）支持 `doWeatherCycle`、`doDaylightCycle`、
  `keepInventory`、`mobGriefing`、`fire_spread_radius_around_player`、
  `naturalRegeneration`、`doMobSpawning`、`showDeathMessages`、`doTileDrops`、
  `doMobLoot`、`doInsomnia`、`doEntityDrops`，并持久化到
  `world/level.json`；
  `showDeathMessages=false` 只抑制聊天广播，死者仍收到 Player Combat Kill
  死亡界面（`TestShowDeathMessagesSuppressesChat`）；`doTileDrops=false` 抑制
  方块掉落（`TestDoTileDropsSuppressesBlockDrops`/`TestDoTileDropsSuppressesCommandDestroy`）；
  `doMobLoot=false` 抑制
  生物死亡掉落（`TestDoMobLootSuppressesMobDrops`；XP 与装备掉落暂不在该规则内，
  未与原版逐项对拍）；`doInsomnia=false` 禁止
  幻翼生成（`TestDoInsomniaPreventsPhantomSpawns`）；`doEntityDrops=false`
  抑制展示框/画/载具掉落。

- [~] 状态效果（效果 ID 来自官方 `minecraft:mob_effect` 静态注册表，
  持续时间/等级来自 `Potions` 构造）：已实现 Update/Remove Mob Effect 包、
  持续时间递减、再生/中毒/凋零/瞬间治疗/瞬间伤害/饱和/抗性/火焰抗性/
  水下呼吸/急迫/挖掘疲劳，以及药水、金苹果/附魔金苹果、牛奶来源；
  玩家效果随 players.json 保存。吸收已实现为吸收生命值（金苹果/附魔金苹果
  会先消耗黄心，剩余吸收值随玩家数据保存）；已接入速度/缓慢的移动速度
  乘数、跳跃提升的腾空上限、飘浮的飞行检测豁免与缓降的摔落伤害免疫；
  生命提升（每级 +4 最大生命，到期/移除/饮用牛奶时夹回上限）已实现；
  喷溅药水已实现（4 格半径、距离衰减、命中方块/生物/玩家碎裂，
  客户端物品元数据同步）；滞留药水已实现 3 格、30 秒服务端效果云，每 20 tick
  结算一次（未发送客户端云粒子）；效果粒子细节仍未实现；药箭已实现
  （制作、发射、命中玩家施加药水效果）；命中生物现在也会施加药水效果，
  广播 Update Mob Effect，推进中毒/凋零/再生周期；速度/缓慢影响移动，
  抗性降低伤害，火焰抗性阻止火焰/岩浆伤害；生物效果粒子仍由客户端按效果
  状态播放。
- [x] 药水/金苹果使用修复：创造模式 `Set Creative Mode Slot` 现在解析
  `potion_contents`（组件 49）并保留药水 ID；`/give` 支持
  `minecraft:potion[potion_contents={potion:"minecraft:regeneration"}]`；
  金苹果在饥饿值已满时仍可食用并结算吸收/再生。落叶修复见下条。



- [x] 昼夜循环与夜晚刷怪（24000 tick/天、Update Time 同步；敌对生物只在夜晚生成）

- [x] 生物掉落与跳跃暴击（僵尸掉落腐肉与稀有物品；下落攻击 ×1.5 伤害）

- [x] 按物品数据的堆叠上限（官方 `minecraft:max_stack_size`，1505 项；背包/容器/创造/
  掉落物统一按实际上限处理）

- [x] 移动广播零分配（实体包编码精确预分配、Append 变体 + sync.Pool 缓冲复用；
  EncodeEntityPositionSync 0 分配、ServerTick 分配 −92%，实测见 PERFORMANCE.md）

- [x] 合成系统（玩家物品栏 2×2 与工作台 3×3：有序/无序/标签配方匹配（706 有序、320 无序、
  116 烹饪，由 `tools/genregistries` 从官方 recipe 数据生成）、结果槽实时计算、
  取走消耗原料、Shift 快速合成、关闭窗口合成格归还）

- [x] 熔炉家族（熔炉/高炉/烟熏炉：熔炼/燃烧双进度、燃料表（wiki 数值）、
  高炉烟熏炉双倍速、熔炼经验、Set Container Property 进度条广播、
  燃料槽限制（只接受燃料，空桶例外）与湿海绵特判（空桶→水桶）、
  燃烧/烹饪进度随区块负载 v3 持久化（修复 v2 方块实体 Y 坐标截断缺陷））

- [x] 末影箱（按玩家独立存储 27 槽、窗口取放/快速移动、随 players.json 的
  `ender_inventory` 字段持久化）

- [x] Shift 快速移动对齐原版（对照 1.21.11 服务端字节码逐条移植 `quickMoveStack`：
  每个窗口的分支顺序与方向、合并后仅放入一个空槽、“命中即不回退”；
  熔炉燃料/可熔炼、酿造原料/火药/瓶子、切石机输入、附魔台单件搬运、
  铁砧/砂轮/锻造台输入判定全部按原版；酿造台药水槽堆叠上限 1；
  修复熔炉结果槽点击未走结果槽处理的缺陷）

- [x] 拖拽分发按原版实现（对照 1.21.11 服务端字节码逐条移植，并以官方服务端实测校验：
  逐槽校验只把可接受的槽位加入集合、集合去重、非创造拖拽要求“携带数量 > 已收集槽位数”、
  结束阶段左键 `floor(数量/槽位数)` 均分与右键每槽 1 个（中键创造整栈）、
  单槽拖拽回退为普通点击、拖拽中收到的其他点击被取消并丢弃）

- [x] 玩家装备槽对齐原版（从 `reports/items.json` 的 `minecraft:equippable` 组件提取
  可由玩家装备的物品 → 部位，共 39 项：头盔类 16（含头颅/南瓜）、胸甲 8（含鞘翅）、
  护腿 7、靴子 7、盾牌 1；马铠/狼铠/挽具/鞍因 allowed_entities 不含玩家而排除）：
  盔甲槽 `Slot.mayPlace` 与槽位上限 1（可堆叠装备也只能放 1 个）、整栈点到空装备槽
  只放入上限数量、不同物品数量不超上限才允许交换、右键不同物品按原版整栈交换、
  Shift 点击自动装备（对应装备槽为空时只尝试那一个槽位，否则回退主背包 ↔ 快捷栏）；
  均为字节码 + 官方服务端实测双重校验

- [x] 玩家实体元数据（皮肤层：Avatar 索引 16 Set Entity Data，随实体生成下发、
  Client Information 变更时广播）

- [x] 方块碰撞形状（collision shapes）：`tools/genregistries` 生成全部方块状态的碰撞盒表
  （1/16 单位；常量取自原版方块类字节码：半砖/台阶/栅栏/墙/栅栏门/门/活板门/雪层/
  仙人掌/蛋糕/耕地/床/箱子/压力板/营火/切石机/酿造台/讲台/灯笼/铃等）；`internal/world`
  提供共享 AABB 查询（Collides、逐轴扫描 ClipMove、支撑面 SurfaceBelow），
  玩家防穿墙/站立/摔落判定与掉落物物理统一走形状级碰撞

- [x] 移动校验升级：潜行边缘保护（无支撑的目标沿边缘滑动或保持原位）与
  悬空上升限制（防飞行：一次腾空累计上升 ≤1.3 格，覆盖原版跳跃弧顶 1.2522 格；
  落地/入水清零；被回拉不清零，防止“分段上升”绕过）

- [x] 多玩家共享与性能（50 玩家实测：峰值内存 −26%、常驻 −38%、CPU −68%）：
  区块/注册表数据包压缩一次后跨连接共享（2048 项 LRU 区块帧缓存，按修改计数
  失效）、编码缓冲池化、保存压缩移出世界锁、区域文件句柄缓存

- [x] 网络安全加固：会话级令牌桶限流（聊天/命令、移动、交互、挥臂），
  防止包洪泛放大广播成本（长度/包大小限制已有）；Play 阶段异步有界写队列
  与写截止时间，避免慢客户端阻塞 Tick；配置阶段绝对 60 秒超时、每 IP
  预认证连接配额（16）；NaN/Inf 朝向在协议与会话层拒绝并在存档前清理；
  压缩缓冲池在最终复制后才归还；同 UUID 重连踢出旧会话并等待其保存完成

- [x] 地形多样性与生物群系：大陆度/山脊/丘陵/细节噪声高度图（深海—平原—山地）、
  温度/湿度噪声划分 12 种群系（雪原/针叶林/平原/森林/沼泽/沙漠/稀树草原/丛林/海洋/
  深海/沙滩）、群系化地表与植被（雪层/橡树/云杉/金合欢/仙人掌/草丛）、4×4 格群系网格
  随区块数据下发（单值或 1–3 位调色板）；出生点在世界边界内螺旋搜索陆地。
  **已被原版算法生成器取代**

- [x] 放置方块推起实体（原版 Block.pushEntitiesUp 行为）：在实体脚下放置方块时把
  玩家/生物/掉落物推到方块顶面并同步位置，修复“脚下放方块卡进方块被反复回拉”

- [x] 修复 ChunkLoaded 坐标语义（入参误当区块坐标）：掉落物在非原点区块被误判
  “未加载”而冻结物理；同时修复摔落结算/测试辅助的地形假设

- [x] 区块生成完善：24 种群系（雪原/针叶/桦木/深色橡木/沼泽/沙漠/恶地/稀树/丛林/
  草甸/雪坡/冻峰/石峰/河流/沙滩/石岸/雪滩/海洋/深海等）、河流噪声雕刻、深板岩
  （y<0）、3D 噪声大型洞穴（cheese caves）与随机游走隧道（worm，保留地表密封与
  基岩）、8 种矿物随机游走成脉（含深板岩变种）、新增植被（桦木/深色橡木/丛林/
  金合欢/仙人掌/甘蔗/向日葵/莲蓬等）；生成器 benchmark 458µs/区块（见 PERFORMANCE.md）。
  **已被原版算法生成器取代**

- [x] 多维度世界：下界（基岩地板/天花板、净岩、岩浆海、石英/远古残骸、萤石/灵魂沙/
  玄武岩装饰、3D 洞穴）与末地（主岛/黑曜石柱/外岛/虚空）生成器；按维度独立区块
  高度与 section 范围、按需创建与持久化（`world/the_nether/`、`world/the_end/`）、
  玩家维度持久化与重连恢复、`/dimension` 切换（Respawn 流程经实机协议验证）

- [x] 生物扩展：骷髅（保持距离射箭：箭矢实体 + 重力/碰撞/命中判定）、苦力怕
  （引信点燃与爆炸：球形销毁方块、伤害与击退）、蜘蛛；按权重生成与掉落表
  （骨头/箭/火药/线/蜘蛛眼）；生物数据按维度分文件持久化

- [x] 红石系统：拉杆/按钮（石 20 tick、木 30 tick 自动弹起）/红石块/红石火把电源，
  红石线 BFS 衰减（15−距离、多电源取最大）与连接方向渲染，红石灯联动，
  放置/破坏/切换后重算并仅广播变化（含 `TestRedstone*` 测试）

- [x] 命令扩展：`/tp`（坐标或玩家，含跨维度）、`/give`、`/time set|add|query`、
  `/xp add`、`/clear`、`/kill`、`/seed`、`/save-all`、`/dimension`；补全与会话审计

- [x] 日志与审计：`internal/logging`（按大小轮转的文件输出、TeeHandler、JSONL 审计）、
  配置 `log_file`/`log_level`/`log_max_size_mb`/`audit_log_file`（含单元测试）

- [x] 异步区块预生成：进入世界/跨区块发送前由 8 个 worker 并行生成并去重（请求 future），
  主流程只等待结果；预生成与同步生成结果一致性测试

- [x] 长时多玩家压测（100 玩家 5 分钟 loopback，结果见 PERFORMANCE.md）

- [x] 修复区块包调色板容器线上布局错误：5–7 位网络的方块状态数据数组改为与客户端
  BitStorage 一致的“每 long 独立”打包（长度 = ceil(4096/(64/bits))）；此前按连续位流
  打包会少发 long，客户端解析到包尾越界并断线（IndexOutOfBoundsException）

- [x] 修复悬空上升限制截断原版跳跃：预算 1.2 → 1.3（原版跳跃弧顶约 1.2522），
  正常跳跃不再被回拉

- [x] 修复创造模式物品栏槽位错乱：Set Creative Mode Slot 线上使用玩家菜单槽位号
  （5–8 盔甲、9–35 主背包、36–44 快捷栏、45 副手，经官方 mappings + 反汇编字节码确认），
  服务端改为映射到物品栏内部槽位后再存储与回执；负数槽位与原版一致地掉落到世界。
  修复前创造模式把物品放到快捷栏会存进盔甲/副手槽（并回执错误槽位），
  导致客户端物品错乱、丢弃/拾取结果不符

- [x] 修复区块卸载未驱逐区块帧缓存：帧缓存条目强引用 *world.Chunk，阻止已卸载区块
  被 GC（长时间跑图内存只增不减）；UnloadFar 现返回卸载位置，卸载时同步驱逐缓存条目

- [x] 空闲服务器释放资源：最后一名玩家退出时唤醒卸载循环，立即卸载全部维度的
  全部区块（脏区块先写盘）、驱逐区块帧缓存，并回收区域文件句柄缓存
  （`UnloadAll` / `ReleaseRegionHandles`；含 TestIdleServerReleasesChunks 等测试）；
  空闲持续时再按阶段释放运行时缓存（30s）、实体表（2m）、非主世界维度（5m）
  和全部维度（15m），由 `internal/server/idle.go` 实现（含 TestIdleReleaseStages）

- [x] 传送门：下界传送门（黑曜石框 2×3–21×21 + 打火石点燃、1:8 坐标缩放、到达侧
  自动建造出口、回程与冷却）、末地传送门（12 个框架 + 末影之眼激活、第一次进入生成
  出口平台、主世界出生点返回）；破坏框架清理附近传送门方块（含 `TestPortal*` 测试）

- [x] 红石扩展：中继器（朝向单向、右键 1–4 档延迟、每档 2 tick）与侦测器（面向方块
  变化输出 2 tick 脉冲），参与网络重算（含 `TestRepeater*`/`TestObserver*` 测试）

- [x] 红石完善（对照 1.21.11 官方 mappings 反编译的组件类移植）：
  比较器（比较/减法模式、右键切换、容器填充度读取、侧输入压制、后方容器/穿过
  导体方块的读取）、活塞与粘性活塞（结构解算器 12 格限制、粘性链与分支、
  DESTROY/BLOCK/PUSH_ONLY 推反应、不可推动方块、活塞头与基座联动、准连接 QC、
  实体推动）、方块强充能（`:genregistries` 从反编译数据生成推反应/非导体表；
  中继器/比较器/拉杆/火把的 direct signal 经导体方块传导）、红石线连接方向按原版
  `getConnectionState` 计算（含直线贯通规则、上下跨格连接、向机构方块的指向规则）、
  火把熔断（60 tick 内 8 次切换 → 160 tick）、中继器侧向锁定、红石灯 4 tick
  熄灭延迟
  （含 `TestPiston*`/`TestSticky*`/`TestComparator*`/`TestTorch*`/`TestWire*` 测试）

- [x] 生物扩展：牛/猪/羊（被动、白天地表草地生成、掉落）与末影人（被注视/受击仇恨、
  随机瞬移、末地生成、掉落末影珍珠）

- [x] 进食过程：长按 1.6 秒完成进食，切换槽位/松开使用键中断（含 `TestEating*` 测试）

- [x] 爆炸实体交互：对范围内生物按距离线性衰减结算伤害（致死走死亡动画与掉落），
  并击飞范围内的掉落物（`TestExplosionDamagesMobsAndItems`）

- [x] 生物 A* 寻路：地表 4 邻接网格（绕障、上跳 1 格、下落 ≤3 格、
  512 节点/48 格搜索上限），路径每 10 tick 重算，被完全堵住时回退随机侧移；
  生物可走下最多 3 格落差（含 `TestZombiePathsAroundWall`/`TestMobFallsOffLedge`）

- [x] 玩家环境效果：接触岩浆 4 点/0.5 秒并着火 15 秒（每秒 1 点火焰伤害、入水熄灭）、
  溺水（头部浸水 15 秒后每秒 2 点）、岩浆块每 0.5 秒 1 点、着火/氧气状态同步
  （`TestLava*`/`TestFireDamage*`/`TestDrowning*`/`TestMagma*`）

- [x] 水中游泳与台阶：入水时悬空上升预算清零（可持续上游），
  走上半砖/台阶（≤1 格高差）被正确接受（`TestSwimUpwardInWater`/`TestStepUpOntoSlab`）

- [x] 压力板红石（对照 1.21.11 反编译的 BasePressurePlateBlock/PressurePlateBlock/
  WeightedPressurePlateBlock）：全部 16 种压力板（12 木质 + 石质/抛光黑石 + 金/铁加权）；
  检测盒 (1/16–15/16, 0–4/16, 1/16–15/16)；木质检测全部实体、石质仅生物、
  加权检测全部实体；加权信号 = ceil(min(数量, 上限) × 15 / 上限)（金 15/铁 150），
  松开延迟 20/10 tick；实体进入立即重算、计划刻续期、按下/弹起音效
  （`TestWoodenPressurePlate*`/`TestStonePressurePlate*`/`TestWeightedPressurePlate*`/
  `TestPressurePlateStateTable`）

- [x] 经验球实体（对照反编译的 ExperienceOrb）：按原版拆分表（2477/…/3/1）生成，
  生成时并入同组（ID % 40）同值经验球；重力 0.03/阻力 0.98、水中上浮、岩浆随机跳、
  落地弹起；8 格内追踪玩家（(1−√距离/8)² × 0.1）、每 20 tick 合并 0.5 格内同值经验球；
  拾取后发放经验并广播拾取动画（2 tick 冷却、合并计数）；击杀生物与玩家死亡
  （min(等级×7, 100)）掉落（`TestXPOrb*`/`TestPlayerDeathDropsExperienceOrbs`/
  `TestMobKillRewardsExperience`）

- [x] 实体进入方块与方块读取热路径：`Entity.checkInsideBlocks` 等价扫描
  （边界 1e-7 收缩）+ 状态数组查表过滤；世界层新增区块读锁快路径与按列批量读取
  （`world.LoadedColumn`/`Chunk.CopyColumn`，区块只解析/加锁一次）；压力板扫描
  46 ns/实体（`BenchmarkEntityInsideBlocks`，见 PERFORMANCE.md）

- [x] 配方体系扩展：`tools/genregistries` 新增 stonecutting（254 条）与
  smithing_transform（12 条下界合金升级）配方生成；切石机与锻造台窗口
  （打开/取放/Shift 快速移动/数字键/拖拽、结果实时计算、取走消耗输入、
  关闭归还输入；切石机配方选择走 Container Button Click，含 `TestStonecutter*`/`TestSmithing*`）

- [x] 配方书 UI：Update Recipes（1154 条配方 + 254 条切石机）、
  Recipe Book Add（全部解锁，含合成/烹饪/锻造显示条目）、Recipe Book Settings，
  处理 Place Recipe（把原料放入当前合成格，`makeAll` 循环合成；
  含 `TestRecipeBook*`）

- [x] 漏斗物品传输（对照 1.21.11 反编译的 `HopperBlockEntity`/`Hopper` 接口）：
  每 tick 推出/吸入 1 个（最左优先；两者互不排斥，结果取或）、成功搬运后
  冷却 8 tick（`MOVE_ITEM_SPEED`）、插入前完全为空的目标漏斗按 `custom cooldown`
  设置错峰冷却（目标最近搬运时刻不早于本漏斗时 7，否则 8）；
  推出的面规则与槽位过滤（`getSlotsForFace`/`canPlaceItem`：箱子类全槽、
  熔炉上方→原料槽/侧面→燃料槽/产物槽不可插入且燃料槽不抽走桶装物）；
  吸入盒 (0, 11/16, 0)–(1, 2, 1)（`SUCK_AABB`）内的掉落物整堆收集，
  上方有容器时按原版优先抽取（含蜂巢/蜂箱 `does_not_block_hoppers` 例外：
  非完整碰撞形状的方块不阻挡吸入）；
  红石锁定（`enabled=false` 不推不吸，仍可被输入/抽取）；
  放置朝向按点击面反方向（竖直退化为 DOWN）；内容随区块持久化、破坏掉落、
  与打开的窗口共享同一份槽位状态（含事务化搬运与窗口点击的并发保护）；
  注册表新增漏斗方块状态表（`enabled`/`facing`）；
  区块加载时增量注册（`world.TakeLoadedChunks` + 单区块扫描）、
  卸载时丢弃注册、每 600 tick 全量扫描兜底
  （`TestHopper*`/`TestChunkLoadTracking`/`TestChunkBlockStatePositions`）

- [x] 酿造台（对照 1.21.11 反编译的 `BrewingStandBlockEntity`/`PotionBrewing` 逐条移植）：
  5 槽窗口（3 瓶子 + 材料 + 燃料）、400 tick 酿造周期、烈焰粉 1 个 = 20 次；
  63 条药水配方 + 2 条容器配方（水瓶→粗制→效果→延长/强化/腐化；火药→喷溅、
  龙息→滞留）为字节码对照的手写表（`registry/brewing.go`）；完成时广播
  World Event 1035 音效/粒子；`has_bottle_*` 方块状态联动；瓶子/材料/燃料槽
  放置规则（窗口 + 漏斗统一）；药水以 `potion_contents` 组件随 Slot 下发
  （客户端显示颜色与名称），药水 ID 随区块存储 v5 与玩家数据持久化；
  槽位规则：瓶子槽只接受药水类/玻璃瓶且必须为空、材料槽只接受酿造材料、
  燃料槽只接受烈焰粉；漏斗面规则与抽取过滤同原版
  （含 `TestBrewing*`/`TestHopperIntoBrewingStand` 测试）

- [x] 铁砧（对照 1.21.11 反编译的 `AnvilMenu.createResult`/`onTake` 逐字节码移植）：
  材料修复（每材料修复 min(当前损坏, 耐久上限/4)、成本 +1/个）、同物品合并
  （剩余耐久 + 12% 上限奖励、成本 +2）、附魔合并（同名附魔取高等级/同级 +1
  并钳制最大等级；supported_items 筛选 + 创造/附魔书豁免；冲突附魔每项 +1 成本
  且不生效、全部冲突整单无效；anvil_cost × 等级、附魔书减半、堆叠 >1 成本 40）、
  重命名（custom_name、成本 +1；与默认
  悬停名相同则不设组件；空白输入清除名字）；成本 = 两输入 repair_cost 之和 + 操作成本，
  40 级上限（纯重命名封顶 39）、取走扣等级（创造豁免）/消耗材料/清空输入、
  12% 损坏降级（事件 1029/1030）；damage/custom_name/repair_cost 与附魔
  （物品 enchantments 13、附魔书 stored_enchantments 41）组件随
  Slot 编码与存储 v6/玩家数据持久化；放置朝向按原版（视线顺时针）；
  （含 `TestComputeAnvilResult*`/`TestAnvilMergeEnchantments`/
  `TestComputeAnvilResultEnchantmentMerge`/`TestAnvilWindowRenameAndTake`/
  `TestAnvilWindowEnchantMerge`/`TestAnvilCloseReturnsInputs`）

- [x] 附魔台（对照 1.21.11 反编译的 `EnchantmentMenu`/`EnchantmentTableBlock` 逐字节码移植）：
  输入槽（至多 1 个）+ 青金石槽 + 三个随机选项；书架计数（32 偏移、书架 +
  中点 #replaceable，上限 15）；随机序列与 java.util.Random 逐位一致（JDK
  参考值验证）；附魔选取复刻 EnchantmentHelper（等级修正 ±15%、加权随机、
  互斥过滤、等级减半循环、书特例）；候选筛选按 supported_items 且
  primary_items 命中（书不受限制）；普通书 → 附魔书；附魔组件
  （物品 enchantments 13、附魔书 stored_enchantments 41）随槽位与存储 v7/玩家数据持久化；扣 id+1 级 + 重播附魔种子；
  数据槽 10 个（成本/线索/种子）；音效 block.enchantment_table.use；
  附魔注册表（43 条）与物品池由 genregistries 生成（ID = 文件路径字典序，
  与外部数据源交叉验证）；（含 `TestJavaRandomMatchesJava`/
  `TestEnchantmentCostFormula`/`TestEnchantingTablePrimaryItems`/
  `TestEnchantingWindowFlow`/`TestEnchantingBookshelfCount`/
  `TestEnchantingBookBecomesEnchantedBook` 测试）

- [x] 砂轮机（对照 1.21.11 反编译的 `GrindstoneMenu` 逐字节码移植）：
  输入槽 2 个 + 结果槽（39 槽）；输入只接受可损坏/带附魔物品；同物品合并
  （剩余耐久 + 5% 上限奖励、上限取两者较大值）；祛魔保留诅咒、重置 repair_cost、
  附魔书变为普通书；不可损坏的堆叠物品要求组件一致（结果 2 个）；
  取走发放经验球（`ceil(total/2) + random(0, ceil/2)`）与世界事件 1042；
  （含 `TestGrindstoneRemoveNonCurses`/`TestGrindstoneComputeResult`/
  `TestGrindstoneExperience`/`TestGrindstoneWindowDisenchant`/
  `TestGrindstoneCloseReturnsInputs` 测试）

- [x] 堆肥桶（对照 1.21.11 反编译的 `ComposterBlock` 逐字节码移植）：
  115 种可堆肥物品表（字节码提取，见 `internal/registry/compost.go`）；
  空桶必定成功、其余按概率掷骰（世界事件 1500）；level 7 → 8 的 20 tick
  定时转换（就绪音效）与周期兜底扫描；满桶使用弹出骨粉并重置；
  漏斗面规则（输入只允许上方插入、产出只允许下方抽出）；level 随方块状态
  随区块持久化；（含 `TestComposter*`/`TestCompostChances` 测试）

- [x] Tick 热路径优化（以 CPU/分配 profile 定位，实测见 PERFORMANCE.md）：
  A* 寻路改为复用工作区（开放寻址表 + 显式堆，无逐节点堆分配与接口装箱；
  单次搜索 78 µs→7.6 µs、969→1 allocs）；`Chunk.Column`/`ChunkLoaded`/`worldFor`
  读锁快路径；tickMobs/tickItems/tickXPOrbs 临时切片复用（ServerTick 85→1 allocs）；
  掉落物/经验球合并改为空间索引（逐物品全表 O(n²) → 3×3 邻桶，256 物品
  243→87 µs）；碰撞查询按列批量读取（Collides 137→50 ns、ClipMove 269→94 ns）

- [x] 锻造纹饰（smithing_trim，对照 1.21.11 反编译的 `SmithingTrimRecipe`/`ArmorTrim`
  与官方服务端实测移植）：18 条纹饰配方（模板 + 基底 + 添加物 + 图案，由
  `tools/genregistries` 生成）；物品→纹饰材质映射取自 items.json 的
  `minecraft:provides_trim_material` 组件（原版 `TrimMaterials.createFromIngredient`）；
  产物为基底副本 + `minecraft:trim` 组件（保留耐久/附魔等其他组件），
  相同图案与材质重复应用无产物（原版 `applyTrim` 语义）；纹饰随
  players.json、容器区块负载（v8）与掉落物记录持久化；锻造台输入槽限制
  （模板/基底/添加物属性集，与原版槽位 mayPlace 一致）

- [x] 修复附魔与药水组件的 Holder 编码（实测修正）：`minecraft:enchantments`（13）
  与 `minecraft:potion_contents`（49）的注册表引用应为**裸 ID**（原版
  `holderRegistry` 无内联回退；gmcs 此前的 +1 会让客户端解析成错误条目），
  纹饰材质/图案（54）与音效等“可内联”Holder 仍为 ID+1；用官方服务端抓包
  逐字节回归（`internal/item/vanilla_components_test.go`）

- [x] 修复 Update Recipes（0x83）数据包语义：改为发送原版 7 个配方属性集
  （smithing_base/template/addition 与 furnace/blast_furnace/smoker/campfire_input）；
  客户端锻造台槽位的放入校验（`Slot.mayPlace`）依赖 smithing_* 属性集，
  此前按配方名发送伪条目导致客户端拒绝把任何物品放入锻造槽；物品集合规模
  与官方服务端实测一致（37/19/11/156/62/9/9）

- [x] 切石机选择语义对齐原版（对照 1.21.11 反编译的 `StonecutterMenu`）：
  输入物品类型变化（含变空）清空选择、放入原料不再自动选中（点击配方列表项
  后才计算产物）、取走产物后输入仍有剩余时保留选择（原版结果槽 `onTake`
  重新应用当前下标）、点击相同下标不重算；选中下标经 Set Container Property
  0 号属性同步（原版 `DataSlot` 槽 0 存过滤后下标），仅变化时发包

- [x] 漏斗传送冷却持久化（原版 `TransferCooldown`）：区块负载 v9 追加该字段；
  搬运后写回、逐 tick 递减就地写回（新增 `World.SetTransferCooldown`，不重建槽位
  数组避免每 tick 分配）、冷却归零且槽位已空时记录被清除；重启后从剩余冷却继续

- [x] 长时负载复测（单机 loopback，默认配置、视距 10）：100 玩家 × 3 分钟
  100/100 成功、无断开、服务器日志 0 ERROR/WARN；100 玩家 × 60 秒采样服务器
  CPU ≈1.12 核、VmHWM 76.6 MB（数据与阶段说明见 PERFORMANCE.md）

- [x] 掉落物持久化完善：速度、存活时间（Age）与拾取延迟随 entities.json 保存（对照
  原版 `ItemEntity` 的存档字段 Age/PickupDelay，速度属于实体基础字段）；读取时对
  异常值限幅（|速度| ≤ 100、年龄 ∈ [0, 6000]、拾取延迟 ∈ [0, 40]），并新增
  回归测试覆盖往返与异常值清理

- [x] 窗口有效性实时校验（对照原版 `ServerPlayer.doTick`：每 tick 检查
  `AbstractContainerMenu.stillValid`，失效即关闭并通知客户端）：容器/工作台/
  切石机/锻造台/铁砧/砂轮机/附魔台窗口在方块被破坏/替换或玩家离开交互距离时
  主动关闭（读循环处理完每个数据包后校验，客户端每 tick 都会发包）；
  容器被破坏时（含爆炸等非玩家来源）向所有观察者发送关闭包，各会话在
  下一个数据包时经校验清理自身状态与光标；合成格/输入槽物品按原规则归还背包

- [x] 玩家装备同步（Set Equipment，0x64，对照官方服务端抓包实测——
  带主手钻石剑与头盔的盔甲架配对数据 `64 56 80 01 a8 07 00 00 05 01 ca 07 00 00`）：
  其他玩家可见手持物品与盔甲；玩家实体出现在视野（进入世界/维度切换/新玩家加入）时
  下发全部 6 个装备槽（主手/副手/靴子/护腿/胸甲/头盔，槽位编号为原版 EquipmentSlot 顺序），
  此后变更（物品栏点击/拾取/切换快捷栏/盔甲变化）时广播给 64 格内玩家；
  空槽也下发（count=0）以避免观察者保留旧物品；槽位字节高位 0x80 表示“后面还有条目”；
  变更检测在会话读循环维护快照（物品栏由会话串行访问，每包刷新 ≈126 ns、零分配），
  Tick 线程只读取快照后广播；生物装备由同一 Set Equipment 包下发，
  自然生成的僵尸/骷髅带随机武器/盔甲，装备随 entities.json 持久化，
  死亡时掉落并按盔甲减伤

- [x] 火焰蔓延（对照 1.21.11 反编译的 `FireBlock`/`BaseFireBlock`/`SoulFireBlock`）：
  可燃数值表为机械提取的 206 个方块（鼓励值/燃烧速率，`internal/registry/fire_flammables.go`）；
  age 推进 `min(15, age+rand(0..2)/2)`；无燃料时“下方顶面完整且 age ≤ 3 才保留，
  否则熄灭”；有燃料时 age 到 15 后每 tick 1/4 概率在下方不是可燃方块时熄灭；
  六邻域燃烧判定（水平 300/垂直 250 基数，命中后按 `rand(age+10) < 5` 决定
  点燃该方块或直接烧毁，TNT 会被点燃）；3×3×6 空气蔓延
  （`(可燃度+40+难度×7)/(age+30)`，越往上越难，群系 `increased_fire_burnout` 减半）；
  维度永燃标签（下界岩/岩浆块）、灵魂火（无 tick、不蔓延、需灵魂沙/灵魂土）、
  放置规则“目标必须是空气”；火焰只在 `fire_spread_radius_around_player`
  规则半径内（默认 128，-1 不限制）有非旁观玩家时推进

- [x] 生物与玩家在火方块中着火（对照 1.21.11 反编译的 `BaseFireBlock` 方块内效果
  与 `Entity.baseTick`）：站在火/灵魂火方块上点燃 8 秒（玩家额外每 tick +rand(1..2)）、
  接触岩浆点燃 15 秒并受 4 点岩浆伤害、着火每秒 1 点火焰伤害（受受伤无敌帧限制）、
  入水立即熄灭；着火状态通过实体共享标志（Set Entity Data 索引 0 bit0，变化才发包）
  同步，并随 entities.json 持久化（原版实体存档的 Fire 字段，0 时省略字段，
  读档限幅 ≤300）；死亡时清除火焰标志并掉落战利品

- [x] 水流推动掉落物（对照 1.21.11 反编译的 `FlowingFluid.getFlow` 与
  `Entity.updateFluidHeightAndDoFluidPushing`）：水位差流向（含“邻格为空时看
  其下方同流体水位”的分支）、下落水流被侧面挡住时附加 -6 垂直分量、
  实体盒覆盖方块取平均后归一化、运动比例 0.014、低速时流向抬升到 0.0045；
  仅应用于掉落物（玩家由客户端移动负责，生物不建模水流漂流）；
  `BenchmarkItemWaterFlowPush` 实测 ≈0.39 µs/物品·tick（零分配）

- [x] 生物看向附近玩家（对照 1.21.11 反编译的 `LookAtPlayerGoal` 与 `LookControl`）：
  未移动的生物每 tick 2% 概率选中 8 格内最近玩家，注视 40–79 tick，
  以每 tick ≤10° 的速度把朝向（含俯仰）转向玩家；目标离开范围/换维度时立即停止；
  朝向变化时沿既有实体同步路径发包（含头部转向）

- [x] 实体跟踪生命周期（修复多人可见性缺陷）：为每名玩家维护“客户端当前持有的
  实体集合”（生物/掉落物/箭矢/TNT/经验球/其他玩家），每 tick 增量同步——
  实体进入 64 格补发 Add Entity（含元数据），离开 80 格（64+16 滞回）补发
  Remove Entities；修复三类问题：（1）实体只在生成瞬间发给范围内玩家，
  后来靠近的玩家永远收不到（多人游戏里生物/掉落物/玩家互相不可见）、
  （2）离开范围的实体不移除（客户端留下冻结的幽灵实体）、
  （3）维度切换/死亡重生后客户端清空实体列表但服务端不补发（新维度/重生点
  附近的实体不可见）；生成路径登记“当时在范围内”的玩家并即时下发（低延迟），
  越界与销毁由 tick 增量对账（对“跟踪集中已不存在”的实体补发一次幂等移除，
  可治愈销毁包与补发加入包发生线上乱序的极端情形）；加入时只发送 64 格内的
  实体（此前把整个维度的实体全部发给新玩家，玩家多/掉落物多时加入流量巨大），
  并补上此前完全漏发的经验球；
  `TestItemSentWhenPlayerApproaches`/`TestEntityRemovedWhenPlayerLeavesRange`/
  `TestMobSentToApproachingPlayer`/`TestPlayerEntitySentWhenOtherApproaches`/
  `TestRespawnResendsNearbyEntities`/`TestDimensionChangeResyncsEntities`；
  `BenchmarkEntityTracking` 实测 ≈4.7 µs/tick（1 玩家 + 128 掉落物 + 16 生物，
  零分配；`BenchmarkServerTick` 32 生物场景 15.8–16.4 → 16.4–17.0 µs/op）

- [x] 掉落物运动与原版 `ItemEntity` 对齐（对照 1.21.11 反编译）：水中分支改为
  水平 ×0.99 + 垂直提速 5.0E-4（阈值 0.06、不减重力、不设垂直上限；此前是
  ×0.8 阻尼 + 0.02/0.1 的“快速上浮”近似）；移除人造终端速度（改由垂直
  ×0.98 阻尼自然收敛，终端 ≈-1.96）；落地反弹（垂直速度取碰撞裁剪值 ×-0.5，
  此前直接归零）；水平摩擦改为“空中 0.98 / 落地 脚下方块 slipperiness×0.98”
  （普通方块 0.6×0.98、冰 0.98、蓝冰 0.989、粘液块 0.8；此前落地固定 ×0.6）；
  合并检查间隔对齐原版（跨方块边界移动时每 2 tick、静止时每 40 tick；此前
  固定每 4 tick）；`BenchmarkItemTick` 128 掉落物 ≈40 → ≈31 µs（移除多余的
  碰撞探测查询，顺带更快）

- [x] 火/水/岩浆判定改为按实体碰撞盒覆盖的方块（收缩 1e-7，与原版
  `Entity.checkInsideBlocks` 的 AABB 处理一致；此前只看“脚部 + 上方一格”单列，
  站在方块边缘、盒子越过边界时漏判，短实体被上方一格误判）：玩家与生物共用
  `environmentInBox`（按列批量读取，最多 2×2 列）；
  `TestEnvironmentBoxOverlapIgnites`（边缘生物/玩家被相邻火方块点燃）与
  `TestEnvironmentBoxDoesNotOverreach`（不重叠不点燃）

- [x] 并发与热路径性能批次（见 PERFORMANCE.md）：
  方块状态类别位表（`StateKindOf`，替换 tick 热路径的字符串 map 查找）；
  玩家位置/维度/死亡状态改为原子快照（`playerPose` + atomic，消除实体 Tick
  每 mob × 每玩家的 `stateMu` 争用）；`mobKinds` 数组化、`worldFor` 无锁快照；
  会话写批处理（8 KiB `bufio` + Tick 尾/读循环底/进出世界刷出时机，多目标
  广播压缩帧惰性构造一次共享）；`World.Chunk` 缓存命中读锁、缺失时锁外
  加载/生成（`publishChunkLoad` 与预生成去重共用）；
  实测：`ServerTick` -27%、新增 `ServerTickManyPlayers`（32 生物 + 100 玩家）
  -34%/分配 -97%、100 玩家 loopback 压测 CPU -52%（基准与压测细节见文档）

- [x] 安全加固补充：`max_players` 人数上限强制执行
  （`multiplayer.disconnect.server_full`，同 UUID 重连允许替换）；
  容器点击 / 创造模式物品操作 / Tab 补全令牌桶限流（与移动/聊天一致的
  防洪泛策略）

- [x] 内存装载/释放与预加载批次（见 PERFORMANCE.md）：
  卸载宽限（区块连续远离超过 15 秒才卸载，边界来回移动不再反复
  加载/卸载/写盘）；无玩家维度空闲 30 秒后释放全部区块（切维度后旧
  维度不再长期占用内存，快速切回无需重建）；预取范围扩大为视距+1
  （跨区块发送无需等待磁盘/生成器）；区块编码 singleflight（并发
  未命中只编码一次、共享帧）与帧缓存上限 2048→4096；卸载编码移出
  世界锁。实测：50 玩家视距 10 场景 CPU -80%、峰值内存 -30%，
  100 玩家视距 6 场景 CPU 持平、内存 -5%~-12%

- [x] 护甲、附魔数值效果与掉落表批次（对照 1.21.11 官方数据）：
  - 护甲值与韧性由 `tools/genregistries` 从 `reports/items.json` 的
    `minecraft:attribute_modifiers` 生成（41 项）；玩家受伤按原版
    `CombatRules.getDamageAfterAbsorb` 结算（韧性参与的钳制公式），保护类附魔
    （protection 1 EPF/级、火焰/爆炸/弹射 2 EPF/级、摔落 3 EPF/级，上限 20）
    再按 `getDamageAfterMagicAbsorb` 减免；`bypasses_armor`/`bypasses_enchantments`
    伤害类型标签来自数据包标签；
  - 护甲耐久：非穿甲伤害按 `max(1, 伤害/4)` 损耗每件护甲（不灭附魔按
    护甲 2L/(10+5(L-1))、非护甲 L/(L+1) 概率免除），损坏时移除并广播事件；
  - 近战附魔：锋利（1+0.5×(L-1)）、亡灵杀手/节肢杀手（2.5×L，按实体类型标签）、
    击退（0.4+0.5×L 格）、火焰附加（4 秒×L）、抢夺（常规掉落 +uniform(0..L)、
    稀有掉落 2.5%+1%×L）；
  - 挖掘附魔：效率（工具速度 >1 时 +L²+1）、水下速掘（免除头部浸水的 ÷5）、
    不灭；呼吸附魔提高氧气上限（300+L×20，缓存到原子字段避免每 tick 读物品栏）；
  - 精准采集/时运/剪刀掉落：玻璃/冰/树叶/草方块/矿石/西瓜/黏土/雪块保留自身；
    矿石 ore_drops、红石/西瓜 uniform_bonus_count、青金石/铜矿/下界金矿、
    砂砾燧石 table_bonus、树叶树苗/木棍/苹果概率；墙式告示牌/旗帜/火把掉落
    站立变体；
  - 经验修补（拾取经验修复带 mending 的物品，2 耐久/点经验）、
    绑定诅咒（生存不可取出盔甲）、消失诅咒（死亡销毁）；
  - 新增 `BenchmarkPlayerDamageMitigation`（336 ns/op，0 alloc）与
    `BenchmarkBlockDropsFortune`（60.5 ns/op，24 B/1 alloc）；
    `BenchmarkServerTick` 17.5 µs/1 alloc、`ServerTickManyPlayers` 327 µs
    （与 3.26 记录持平，未引入 tick 路径回退）；测试与 race 全绿

- [x] 玩家远程武器与盾牌：
  - 弓（主手/副手）蓄力 1 秒满蓄力，释放使用键时按蓄力发射；箭速 = 蓄力×3，
    伤害 = ceil(箭速×(2+0.5×力量等级))；力量/冲击/火矢/无限/不灭附魔生效；
    消耗箭与 1 点弓耐久（创造与无限不消耗箭）；箭矢支持玩家归属，命中
    生物或其他玩家（跳过射手本人），结算伤害/击退/点燃，玩家击杀生物
    仍掉落经验球；
  - 盾牌按住右键格挡正面伤害（`bypasses_shield` 标签伤害不可格挡），
    按 1+floor(伤害) 损耗耐久（不灭可免除），损坏自动解除；
    Use Item 包新增 hand/sequence/rotation 解析，主手与副手均可进食/使用；
  - 测试：`TestParseUseItem`、`TestBowFiresArrow`、`TestBowRequiresArrow`、
    `TestBowInfinityKeepsArrow`、`TestShieldBlocksFrontDamage`、
    `TestShieldDoesNotBlockBypassingDamage`；
  - 复测 `BenchmarkServerTick` 16.8 µs/1 alloc、`ServerTickManyPlayers` 321 µs、
    `BenchmarkEntityTracking` 5.1 µs/0 alloc（与上批持平）

- [x] 正确性与稳定性修复批次：
  - 箭矢命中改为线段扫掠（slab）判定，修复 3 格/tick 箭矢穿过 0.6 格宽生物
    的问题；箭矢移除只通知同维度玩家（此前向所有维度广播 Entity Destroy）；
  - 经验球持久化：各维度 entities.json 新增 `xp_orbs`（Value/Count/Age
    与速度；对照原版 `ExperienceOrb` 保存 Age/Value），重启/区块重载后恢复；
  - 持久化输入校验：生物/掉落物/箭矢/经验球与玩家记录拒绝非有限/越界坐标，
    限幅生命、伤害、耐久、堆叠数与药水 ID（异常存档不会产生 NaN 物理或
    协议编码异常）；
  - 新加载区块扫描同时为 level 7 堆肥桶重新登记 20 tick 转换（重启后不再
    等待 600 tick 兜底扫描），测试 `TestComposterScheduledOnChunkLoad`；
  - KeepAlive 严格校验：未请求/过期的响应按 `disconnect.timeout` 断开，
    上一轮未响应时不再发送新包而是超时断开；
  - 新增测试：`TestSegmentIntersectsBox`、`TestArrowHitsMobAtHighSpeed`、
    `TestXPOrbPersistence`、`TestEntityPersistenceRejectsInvalidCoordinates`、
    `TestUnsolicitedKeepAliveDisconnects`；
  - 复测 `BenchmarkServerTick` 15.8–16.3 µs/1 alloc、`BenchmarkEntityTracking`
    4.7–4.8 µs/0 alloc；本轮未新增箭矢专项基准，扫掠判定的单次成本未单独测量。

- [x] 并发安全与玩家数据完善批次：
  - 物品栏耐久/修复改为锁内读-改-写（`Inventory.Damage` / `Inventory.Repair`）：
    Tick 线程的护甲损耗、经验修补与读循环的槽位操作不再互相覆盖；
    旧的 `Get` → 修改 → `Set` 在并发下会丢失耐久更新（已加回归测试）；
  - 选中快捷栏槽位改为原子字段并持久化（`players.json` 新增可选
    `selected_slot`，对应原版 `SelectedItemSlot`）；进入世界、跨维度传送与
    重生后发送 Clientbound `set_held_slot`（0x67，VarInt 槽位），
    包 ID 取自 1.21.11 官方 `packets.json`，字段类型经
    `ClientboundSetHeldSlotPacket` 字节码（`ByteBufCodecs` 的 VarInt）核对；
    serverbound `set_carried_item` 的越界槽位被忽略
    （原版 `Inventory.setSelectedSlot` 会抛异常断开客户端）；
  - 周期自动保存（后台 goroutine）与玩家数据快照现在可安全读取选中槽位；
  - 新增测试：`TestInventoryDamageBreaksItem`、
    `TestInventoryDamageRejectsNonDamageable`、`TestInventoryRepair`、
    `TestInventoryDamageConcurrentAccumulates`、`TestEncodeSetHeldSlot`、
    `TestSelectedHotbarSlotPersists`；
  - 新增 `BenchmarkArrowSweepAgainstMobs`（每次 32 个目标，121–123 ns/op、
    0 alloc，约 3.8 ns/目标）；复测 `BenchmarkServerTick` 15.4–16.1 µs/1 alloc、
    `BenchmarkEntityTracking` 4.7–4.9 µs/0 alloc（与前两批持平）。

- [x] 玩家环境状态持久化批次：
  - `players.json` 新增可选字段 `air`（指针，区分“0 氧气”与旧记录缺失）、
    `fire_ticks`、`exhaustion`、`food_timer`，对应原版 playerdata 的
    `Air`/`Fire`/`foodExhaustionLevel`/`foodTickTimer`；重连后继续着火/溺水倒计时，
    不再无条件满氧气；旧存档缺省按满氧气处理；
  - 非法值限幅：氧气 [-20, 360]（360 = 300 + 呼吸 III）、着火 [0, 300]、
    疲劳度 [0, 40]、饥饿计时 [0, 80]；NaN 疲劳度归零；
  - `fireTicks`/`air` 改为 `atomic.Int32`（原为 Tick goroutine 独占字段），
    周期自动保存（后台 goroutine）可安全读取；环境 Tick 内改用 Load/Store，
    无新增分配；
  - 新增测试 `TestEnvironmentStatePersists`（保存 + 重连恢复）。

- [x] 作物与浆果掉落表批次：
  - 按 1.21.11 官方 `data/minecraft/loot_table/blocks` 逐条移植：
    小麦/甜菜根（未成熟只掉种子，成熟掉作物 + 1+Binomial(3+时运, 0.5714) 种子）、
    胡萝卜/马铃薯（成熟掉 1+Binomial(3+时运) 个，马铃薯额外 2% 毒马铃薯；
    未成熟掉 1 个）、下界疣（成熟 2–4 + uniform(0..时运)，未成熟 1）、
    甜浆果丛（age 3 → 2–3 + uniform、age 2 → 1–2 + uniform、更低无掉落）、
    火把花作物（任何年龄 1 种子）；
  - 新增 `registry.BlockStateAge`：作物方块只有 age 属性、状态区间按年龄升序，
    用状态区间反推 age 并校验区间长度（不依赖未收录作物的 `BlockPropertyStates`）；
  - 测试 `TestBlockDropsCrops` 覆盖成熟/未成熟/时运/精准采集不影响作物；
  - 行为变化：此前作物无论成熟度都固定掉 1 个同名物品，现在按原版掉落。

- [x] 剩余植物掉落与双格植物修复批次：
  - 可可豆（age 2 → 3 个，其余 1）、海泡菜（数量 = pickles 属性 1–4，
    含水与水上方块一致）、瓜类茎（Bin(3, (age+1)/15) 个种子）、
  - 瓶子草作物（age 0–3 掉荚、age 4 掉瓶子草，上下半格一致）；
  - 修复双格植物重复掉落与悬空半格：此前依赖 `StateProps` 读取 `half`，
    但 `BlockPropertyStates` 未收录高草/大型蕨等，导致上下半格各掉一次；
    现由 `registry.BlockStateHalfUpper`/`BlockStateCropUpperHalf` 从状态区间
    判定，破坏任一半时按下半格战利品表结算一次，并移除另一半（不掉落），
    对应原版 `DoublePlantBlock` 的邻居更新语义；
  - `registry.BlockStateAge` 支持 age 主序 + 固定 stride 的方块
    （可可豆 stride=4、瓶子草 stride=2）；新增 `BlockStateRangeOf` 便于按
    区间起点构造状态（`BlockStateID` 返回默认状态，不一定是起点）；
  - 新增测试：`TestBlockStateHalfUpper`、`TestBlockStateCropUpperHalf`、
    `TestBlockStatePickleCount`、`TestRemoveDoublePlantPair`，并扩展
    `TestBlockDropsCrops`；
  - 行为变化：双格植物不再双倍掉落，且不会留下悬空的另一半。

- [x] 农业系统批次：
  - 锄头耕地（对照 `HoeItem.useOn` 字节码）：草方块/土径/泥土 → 耕地
    （moisture=0），砂土 → 泥土，缠根泥土 → 泥土并掉落 1 个垂滴根须；
    要求点击面不是底面且上方为空气；播放 `item.hoe.till`、消耗 1 点耐久
    （不灭附魔按既有规则免除）；
  - 作物种植（`BlockItem.place` + `CropBlock.canSurvive`）：小麦/甜菜根/
    胡萝卜/马铃薯/火把花种在耕地上、下界疣只能种在灵魂沙；非创造模式消耗
    1 个物品，播放 `item.crop.plant`；新增耕地属性状态表（8 档 moisture）；
  - 作物随机刻（`CropBlock.randomTick`/`NetherWartBlock.randomTick`）：
    每登记位置 3/4096 概率被选中（等价原版“每 section 3 个随机位置”），
    作物按 `getGrowthSpeed`（3×3 耕地含水量、行列/对角减半）与
    `nextInt(25/speed+1) == 0` 生长；下界疣不看光照、按 1/10 概率生长；
  - 耕地随机刻（`FarmBlock.randomTick`）：4 格半径内有水 → 湿度 7；
    否则湿度递减，湿度 0 且上方不是 `maintains_farmland` 标签方块 → 泥土；
  - 踩踏农田（`FarmBlock.fallOn` 玩家分支）：下落 >0.5 格时按
    `nextFloat() < fall-0.5` 判定退化为泥土；
  - 骨粉（`BoneMealItem.useOn`/`applyBonemeal`）：先试被点击方块、再试点击
    面外侧；催熟 2–5 级（钳制到最大年龄），满龄不接受，成功时消耗 1 个并
    广播世界事件 1505；下界疣不是可催熟方块（原版如此）；
  - 作物/耕地注册：新加载区块增量扫描 + 种植/耕作时即时登记，方块移除时
    注销，区块卸载时丢弃；随机刻使用复用的键快照（零分配）；
  - 新增测试：`TestHoeTillsSoil`、`TestHoeTillingRequiresAirAbove`、
    `TestHoeTillsCoarseAndRootedDirt`、`TestPlantCropOnFarmland`、
    `TestPlantCropRequiresFarmland`、`TestPlantCropRequiresSkyLight`、
    `TestBoneMealGrowsCrop`、`TestNetherWartPlantAndGrowth`、
    `TestCropRandomTickGrowth`、`TestCropGrowthSpeed`、
    `TestFarmlandMoistureNearWater`、`TestFarmlandWithCropStaysFarmland`、
    `TestTrampleFarmland`（registry 侧：`TestFarmlandMoistureStates`、
    `TestBlockStateAgeRoundTrip`）；
  - 新增基准 `BenchmarkCropTick`（1 作物 + 1 耕地）与
    `BenchmarkCropTick256`（16×16 农田），实测见
    PERFORMANCE.md。

- [x] 方块放置形态批次：
  - 台阶（`StairBlock.getStateForPlacement`）：facing = 玩家水平朝向，
    half 由点击面/点击高度决定（点击顶面或侧面低处 → bottom）；
  - 半砖（`SlabBlock.getStateForPlacement`）：type 判定同上；点击同种单半砖
    时叠成双半砖（原版“单半砖可替换”，放置位置即被点击的半砖）；
  - 柱状方块（`RotatedPillarBlock`）：axis = 点击面的轴（原木/木头/菌柄/
    菌核/玄武岩/深板岩/锁链/干草块等 67 个方块）；
  - 朝向方块（`HorizontalDirectionalBlock`）：facing = 水平朝向的反方向
    （箱子/陷阱箱/末影箱/熔炉/烟熏炉/高炉/南瓜灯/织布机/切石机/蜂箱/营火/
    讲台/带釉陶瓦）；木桶/潜影盒使用六向 facing（含上下）；
  - 活板门（`TrapDoorBlock`）：facing = 水平朝向的反方向、half 由点击面
    决定；右键开合（`useWithoutItem`，保留 facing/half/powered）；
  - 梯子（`LadderBlock`）：只能贴在水平面，facing = 点击面的反方向；
  - 火把（`WallOrFloorItem`）：点击顶面放地面火把、点击侧面放墙式变体
    （facing = 点击面的反方向）、点击底面不放置；
  - 拉杆/按钮（`FaceAttachedHorizontalDirectionalBlock`）：按点击面决定
    face（floor/wall/ceiling）与 facing（顶面/底面用玩家水平朝向，侧面用
    点击面的反方向）；墙式附着方向直接决定红石供电目标（`connectedDirection`）；
  - 门（`DoorBlock`）：facing = 玩家水平朝向、hinge 按点击位置回退分支；
    放置时同时创建上下两格（需要两格空间）；右键开合同步两半（铁门只能由
    红石开合）；破坏任一半移除另一半，且只有下半格掉落 1 个门（对应战利品表
    的 half=lower 条件，`mining.go` 跳过上半格掉落）；
  - 栅栏门（`FenceGateBlock`）：facing = 玩家水平朝向，放置位置通电时直接以
    打开状态放置，右键开合；
  - 可开合方块的红石联动（`neighborChanged` 语义）：门/活板门/栅栏门在邻居
    信号变化时把 powered 与 open 一起设置（门的两半同步；手动打开且未通电
    的方块不会被误关）；新增 `server/openables.go`，接入
    `refreshRedstoneConsumers`；
  - 生成器新增 `PlacementDoorsPowered`/`PlacementTrapdoorsPowered` 与
    `PlacementFenceGates`/`Open`/`Powered` 表；
  - 新增生成器 `tools/genregistries/placement.go`：只生成放置会用到的属性
    组合（台阶 58、半砖 62、轴 67、朝向 48、活板门 21），找不到匹配状态时
    生成失败（版本升级后属性变化会立即暴露）；
  - 新增测试：`TestOrientPlacementStairs`/`Slab`/`Axis`/`Facing`/`Trapdoor`/
    `Ladder`/`Torch`/`FaceAttached`、`TestPlaceChestFacing`、`TestPlaceLogAxis`、
    `TestPlaceStairsOrientation`、`TestMergeSlabIntoDouble`、
    `TestToggleTrapdoor`、`TestPlaceTorchOnWall`、`TestPlaceLeverOnGround`、
    `TestDoorHingeIndex`、`TestPlaceDoorBothHalves`、`TestDoorRequiresTwoBlocks`、
    `TestDoorToggleBothHalves`、`TestDoorBreakDropsOnce`、
    `TestIronDoorNotToggledByHand`、`TestPlaceFenceGateFacing`、
    `TestToggleFenceGate`、`TestRedstoneOpensTrapdoor`、`TestRedstoneOpensDoor`、
    `TestRedstoneOpensFenceGate`；
    registry 侧 `TestPlacementTablesConsistent`（状态 ID 必须属于对应方块）。

- [x] 台阶形状 / 床 / 告示牌批次：
  - 台阶邻居形状（`StairsBlock.getStairsShape`）：前方（facing 方向）垂直
    台阶 → outer_left/outer_right，后方 → inner_left/outer_right，否则
    straight；`canTakeShape` 与 `Direction.getCounterClockWise` 按字节码顺序
    判定；方块变化后在同层 3×3 邻域统一刷新（原版由 `updateShape` 逐邻居触发），
    接入放置与破坏路径；
  - 床（`BedBlock`）：占两格，脚格放在放置位置、头格在 facing 方向；两格都要
    可替换且下方有支撑；破坏任一半同步移除另一半（掉落由被破坏格结算，
    因此只掉 1 张床）；
  - 告示牌（`StandingSignBlock` / `WallSignBlock`）：立式 rotation 按
    `floor((180+yaw)*16/360+0.5) & 15`，点击侧面时改用
    `*_wall_sign` / `*_wall_hanging_sign` 变体并按点击面取 facing；
  - 生成器新增 `PlacementStairsShape`（58 个台阶 × 2 half × 4 facing × 5 shape）、
    `PlacementBeds`（16 张床）、`PlacementStandingSigns`（rotation 0–15）、
    `PlacementWallSigns`；`propStateBlocks` 增加 `minecraft:snow`
    （供降落雪层按 layers 查状态）；
  - 新增测试：`TestOrientPlacementStandingSign`、`TestOrientPlacementWallSign`、
    `TestPlaceBedTwoHalves`、`TestRemoveBedPair`、`TestStairsShapeRefresh`。

- [x] 天气系统批次：
  - 周期推进（对照 `ServerLevel.advanceWeatherCycle` 字节码）：
    `clearWeatherTime` 强制放晴倒计时；`rainTime`/`thunderTime` 递减到 0 时
    翻转状态，随后按原版区间重掷（下雨 3600–15600、放晴 12000–180000、
    打雷 12000–24000、不打雷 12000–180000）；
  - 客户端同步：`rainLevel`/`thunderLevel` 以 0.01 步进逼近 0/1 并 clamp，
    值变化时广播 Game Event 7（雨强度）/8（雷强度）；下雨状态翻转时广播
    Game Event 1（开始）/2（停止）并补发一次强度；进入世界时额外同步一次
    当前天气（原版只在变化时广播）；
  - `isRainingAt`（`Level.getPrecipitationAt`）：未下雨、维度不是主世界、
    区块未加载、**群系不降水**（沙漠/热带草原/恶地）、上方有阻挡方块时为否；
    天空暴露用“有碰撞形状”近似 `Heightmap.MOTION_BLOCKING`（水/火/草/花不阻挡降水）；
  - **群系降水类型**（`world.PrecipitationAt`，对照原版 `Biome.hasPrecipitation` +
    `coldEnoughToSnow`）：沙漠/热带草原/恶地为 NONE，积雪群系（雪原/积雪针叶林/
    积雪沙滩）为 SNOW，其余为 RAIN；降雪群系在 `isRainingAt` 里同样算“在下”；
    新增 `Server.tickPrecipitation`（对照 `ServerLevel.tickChunk → tickPrecipitation`）：
    每名玩家每 tick 在视距内抽样 64 列，雪原群系把表层水冻成冰、或在最高方块
    上方放一层雪；抽样率约为原版（每区块每 tick 一列）的 15%，因此积雪/结冰比
    原版慢；
  - 联动：雨天滋润耕地（`FarmBlock.randomTick` 的 `isRainingAt(pos.above())`）、
    浇灭火焰（`FireBlock.tick`：自身 + 四个水平邻居任一降雨时按
    0.2 + age × 0.03 概率熄灭）、雨天阻止火焰蔓延、雨中清除玩家与生物着火
    （`Entity.baseTick` + `Entity.isInRain` 的脚部/包围盒顶部两次判定）；
  - 新增命令 `/weather <clear|rain|thunder> [秒]`（权限等级 2、
    节点 `gmcs.command.weather`，含 Tab 补全与帮助文本）；
  - 测试确定性：天气使用独立随机流（`weatherRand`），不影响既有的
    `nextRandom` 序列；`joinServer`/`newHopperTestServer` 关闭天气推进
    （`weatherEnabled=false`），天气行为由 `weather_test.go` 显式驱动；
  - 新增测试：`TestWeatherCycleTogglesRain`、`TestWeatherClearCountdownRestartsRain`、
    `TestWeatherBroadcastTransition`、`TestWeatherJoinSync`、
    `TestWeatherRainHydratesFarmland`、`TestWeatherExtinguishesFire`、
    `TestWeatherExtinguishesPlayerFire`、`TestWeatherCommand`、
    `TestWeatherSkyExposure`、`TestWeatherDisabled`；
    群系降水：`TestPrecipitationAtBiomes`、`TestTryPrecipitationSnow`、
    `TestTryPrecipitationFreezesWater`、`TestTryPrecipitationDesertNoSnow`、
    `TestIsRainingAtRespectsBiomePrecipitation`；
  - 新增基准 `BenchmarkWeatherTick`（稳态）与 `BenchmarkWeatherTickTransition`
    （状态翻转 + 3 个包编码），实测见 PERFORMANCE.md。

- [x] 可开合方块音效批次：
  - 门/活板门/栅栏门开合广播 Sound Effect 包（方块类别、音量 1、音高
    0.9–1.0），对应原版 `DoorBlock`/`TrapDoorBlock`/`FenceGateBlock` 的
    `level.playSound(null, pos, open ? xxxOpen : xxxClose, BLOCKS, 1.0F,
    random*0.1F+0.9F)`；手动右键与红石驱动两条路径都播放；
  - 音效集合按方块材质分组（对照 `BlockSetType`）：木质 `block.wooden_door.*`/
    `block.wooden_trapdoor.*`、铁质 `block.iron_*`、铜质（含氧化与打蜡变体）
    `block.copper_*`、竹 `block.bamboo_wood_*`、樱花木 `block.cherry_wood_*`、
    下界木 `block.nether_wood_*`，栅栏门统一 `block.fence_gate.*`；
    音效 ID 在 `New` 中解析（缺失时静默跳过）；
  - 音高抖动复用与天气共享的独立随机流 `fxRand`（不消耗玩法随机数
    `nextRandom`，因此不改变既有测试依赖的随机序列）；
  - 新增测试：`TestOpenableSoundGroups`、`TestTrapdoorTogglePlaysSound`、
    `TestFenceGateTogglePlaysSound`、`TestDoorTogglePlaysSound`、
    `TestRedstoneOpenablePlaysSound`。

- [x] 栅栏门 in_wall 批次：
  - 对照 1.21.11 `FenceGateBlock.getStateForPlacement` 与 `updateShape`（javap 字节码）：
    `in_wall` 由**沿 facing 轴的前后两个邻居**是否为 `minecraft:walls` 标签方块决定
    （不是垂直方向），放置时计算、邻块变化时重新计算，且不影响 open/powered；
  - 生成器：`PlacementFenceGates`/`Open`/`Powered` 从 `[facing]` 扩展为
    `[inWall][facing]`（每方块 24 个状态，整体表仍小于 1 KiB），
    registry 测试新增“in_wall 必须区分状态”断言；
  - 服务端：`placeFenceGate` 按邻居墙选择状态；`refreshOpenable` 对栅栏门同时
    维护 in_wall 与 open/powered（邻居区块未加载时保留原值，避免跨区块边界误判）；
    开合音效只在开合变化时播放，in_wall 变化静默；
  - 新增测试：`TestFenceGateInWallOnPlacement`、
    `TestFenceGateInWallUpdatesOnNeighborChange`、
    `TestFenceGateInWallIgnoresPerpendicularWalls`。

- [x] 门铰链与通电放置批次：
  - 对照 1.21.11 `DoorBlock.getHinge` 字节码：以点击面为基准，逆时针侧（含
    上方一格）每个“面坚固”邻居计 −1、顺时针侧计 +1 得到 i；逆时针侧是门的下
    半格且顺时针侧不是（或 i > 0）→ right；顺时针侧是下半格门且逆时针侧不是
    （或 i < 0）→ left；否则按点击位置相对门坐标的水平偏移回退（点击顶面/底面
    时恒为 left）；
  - `DoorBlock.getStateForPlacement`：放置位置或其上方一格有邻居信号时，
    门以 `open=true、powered=true` 放置（铁门因此能直接被红石打开）；
  - 旧实现的回退分支误用了玩家朝向而非**点击面**，导致点击顶面时铰链随点击
    横向位置变化（与原版不一致），本批一并修正；
  - 新增测试：`TestDoorHingeIndex`（回退、两侧坚固面、两侧下半格门）、
    `TestPlaceDoorPoweredWhenSignal`（无信号→关闭、相邻红石块→通电打开）。

- [x] 玩法缺陷修复批次（熔炉点燃/窗口自动关闭/树叶衰减/出生点卡住）：
  - 熔炉 `lit` 属性：对照原版 `AbstractFurnaceBlockEntity.setLit`，燃烧开始/结束时
    写回方块状态并广播 Block Update；为此把熔炉族（`furnace`/`blast_furnace`/
    `smoker`）加入生成器的属性状态表（`propStateBlocks`），使 `StateProps`/
    `BlockStateWithProps` 能读写 `facing`+`lit`；新增 `TestFurnaceLitPropertyFollowsBurning`；
  - 窗口自动关闭：原版在 `ServerPlayer#tick` 用 `containerMenu.stillValid` 关闭
    离得太远的窗口；gmcs 在读循环处理每个包前调用 `closeWindowOutOfReach`，
    覆盖箱子/木桶/漏斗等容器、熔炉族、酿造台、铁砧、砂轮机、附魔台、切石机、
    锻造台、工作台合成格（会话 goroutine 串行访问窗口字段，无跨线程竞态）；
    新增 `TestContainerClosesWhenOutOfReach`；
  - 落叶修复：`place_on_ground` 树装饰器在采样 `leaf_litter` 前排除树叶/
    原木支撑，并对采样状态执行 `simpleBlockCanSurvive`，避免落叶生成在树冠/
    树干顶面；方块放置与支撑移除路径也加入 `leaf_litter` 的支撑判定和掉落。
  - 树叶衰减：新增 `internal/server/leaves.go`。玩家放置的树叶用生成器产出的
    `LeafPersistentStates`（`persistent=true、distance=7`）且永不衰减；自然树叶
    在原木/树叶被移除（含爆炸摧毁）时对周围 15³ 做一次“6 格内是否仍有原木”
    判定，没有则按方块战利品表掉落并移除；新增 `TestLeavesDecayAfterLogRemoved`、
    `TestPlacedLeavesDoNotDecay`；
  - 出生点碰撞：`world.FindSpawn` 的候选列新增“玩家碰撞盒不与碰撞形状相交且确有
    支撑面”的校验（栅栏/墙/箱子顶面等此前会被当作可站立地面，导致玩家包围盒嵌进
    方块、所有移动被穿墙校验拒绝）；进入世界时再对恢复位置做一次兜底（
    `unstickPlayerPosition`：先向上推、再逐圈找空位）；新增
    `TestUnstickPlayerPosition`、`TestJoinPositionIsMovable`、
    `TestSpawnColumnAvoidsCollisionShapes`；
  - `TestCloseWaitsForInFlightPrefetch` 偶发失败（CI 红）：`World.Chunk` 的缓存命中快速路径
    未读取 `closed`，预取 worker 在 Close 前发布的区块会在 Close 后被当作成功返回；
    改为在同一次 RLock 内读取 `closed`。

- [x] 玩法缺陷批次（地形观感/配方书/仙人掌/动物逃跑/旁观者/时间持久化/海洋生物/移动/日光）：
  - **地形**：洞穴噪声阈值 0.66→0.76、蠕虫隧道数量/半径/长度减半（地下空腔从
    20–25% 降到 1–7%）；河流带宽 0.045→0.09 并改为二次衰减的缓坡河岸（原来只有
    4 格宽、十余格深的笔直峭壁），高处下切强度在 88–108 连续渐隐（不再按高度硬
    截断产生断崖）；新增第二层丘陵噪声；树木装饰改为世界坐标，每个区块额外补上
    相邻区块树干伸入本区块的树叶（不再沿区块边界留 2 格无树走廊，也不会切掉树冠）；
  - **配方书**：对齐原版 1.21.2+ `ServerPlaceRecipe`：单击每格放 1 个（已摆好则
    每格 +1），Shift 把可用原料尽可能多地放进合成格（**不再自动合成**）；原料
    不足时清空合成格并发送 Place Ghost Recipe（0x3D），合成格物品退不回背包时
    不执行任何操作；
  - **仙人掌**：`StateKindCactus` 位表 + 玩家/生物接触每 0.5 秒 1 点伤害
    （原版 `CactusBlock.entityInside`，死亡消息 “was pricked to death”）；
  - **动物逃跑**：受击设置 `PanicTicks=100`/威胁位置，之后以 1.25 倍速度远离
    攻击者（原版 PanicGoal）；水生生物改为加速游动；
  - **旁观者**：移动校验跳过穿墙检查（原版 `Player.isSpectator` 的 noPhysics），
    可以下潜观察地下；
  - **移动**：位置校验加 1 毫米容差（浮点误差）；玩家已经嵌在方块里时（活塞/关闭
    的门/恢复存档）先把玩家推出到空位，而不是永久回拉（此前会“完全无法移动”）；
  - **世界时间**：新增 `world/level.json`（gmcs 自定义格式）持久化世界时间与天气，
    自动保存与关服时原子写入，重启后继续原来的昼夜与天气；
  - **海洋生物**：新增鳕鱼/鲑鱼/热带鱼/鱿鱼（实体类型、音效、掉落、持久化），
    水域生成（独立配额，避免占满总上限），水体内三维游动；
  - **日光**：僵尸/骷髅在白天、主世界、头顶可见天空、不在水/雨中时持续着火 8 秒
    （原版 `Mob.isSunBurnTick`），天亮后不再“怪物不在乎天亮”；
  - 新增测试（历史名称，部分在后续重构中删除）：`TestTreeCanopyCrossesChunkBorder`、
    `TestUndergroundIsMostlySolid`、`TestRiverBanksAreSmooth`、
    `TestRecipeBookPlaceCraft`（更新为原版语义）、
    `TestRecipeBookGhostRecipeWhenInsufficient`、`TestCactusDamagesPlayerAndMob`、
    `TestPassiveMobPanicsWhenHurt`、`TestSpectatorMovesThroughBlocks`、
    `TestStuckPlayerIsPushedOut`、`TestSunlightBurnsUndead`、
    `TestAquaticMobsSpawnAndSwim`、`TestSpawnMobInOceanSpawnsAquatic`、
    `TestLevelStatePersistence`、`TestGhostRecipePacketEncoding`。

- [x] 玩家死亡界面与雷暴闪电（本批，已实现并测试）：
  - **Player Combat Kill（0x42）**：玩家死亡时先给自己下发该包（客户端据此
    显示死亡界面），再把死亡消息广播到聊天栏；字段为 VarInt 玩家实体 ID +
    死亡消息 Text Component（网络 NBT String Tag）；
  - **雷暴闪电**：按原版 `ServerLevel.tickChunk` 的概率落雷（每区块每 tick
    1/100000，gmcs 用“视距内 17×17 区块 / 100000”的等效单次掷骰，每名主世界
    玩家一次），落雷点需 `isRainingAt`（下雨 + 可见天空）；生成 Lightning Bolt
    实体（2 tick 后移除）、播放 `lightning_bolt.thunder`/`impact` 音效、
    雷击点空气且下方为固体时点火、`AABB.inflate(3,6,3)` 内生物与玩家受到
    5 点闪电伤害并点燃 8 秒（死亡消息 “%s was struck by lightning”）；
  - 注册表缺少闪电实体/音效/伤害类型时只禁用闪电，不影响其它系统；
  - 新增测试：`TestEncodePlayerCombatKillLayout`、
    `TestEncodePlayerCombatKillEmptyMessage`、`TestDeathScreenPacketOnDeath`、
    `TestDeathScreenUsesCustomTemplate`、`TestLightningStrikeEffects`、
    `TestLightningRequiresRain`、`TestLightningChancePerTick`；
    新增基准：`BenchmarkLightningTickClear`（≈ 20 ns/op、零分配）、
    `BenchmarkLightningTickThunder`（4 名玩家 ≈ 75 ns/op）。

- [x] `/setblock` 命令（本批）：支持绝对/`~` 相对坐标与方块状态文本；
  裸名取默认状态，柱状方块支持 `axis=x/y/z`，树叶支持
  `distance=1..7`、`persistent`、`waterlogged`，其他属性方块从
  `registry.BlockPropertyStates` 合并默认属性后匹配；坐标为整数方块坐标，
  不支持 `^` 局部坐标。替换旧方块不产生掉落、不创建新方块实体，
  仅当替换为空气时触发树叶衰减。新增 `TestParseBlockStateSpec`、
  `TestSetBlockCommand`。

- [x] **蜂箱/蜂巢蜜蜂 NBT（本批）**：`BeehiveDecorator` 放置 bee_nest 后写入
  2–3 只蜜蜂（原版 `2 + nextInt(2)`），每只 `ticks_in_hive=nextInt(599)`、
  `min_ticks_in_hive=600`；方块实体新增 `Bees`，区块负载 v17 持久化，
  Chunk Data 的 NBT 写入 `bees[].entity_data.id=minecraft:bee`、
  `ticks_in_hive`、`min_ticks_in_hive`。新增
  `TestBeehiveDecoratorWritesBees`、`TestBlockEntityBeesRoundTrip`、
  `TestChunkPacketContainsBeeNBT`。

- [x] **pale moss 地面 patch 与植被 patch 方向对齐（本批）**：
  - `pale_moss` 装饰器在 `ground_probability` 命中时直接执行 configured
    `minecraft:pale_moss_patch`（不套用 placed_feature 的 placement），位置取
    最低树干日志的 `above()`，随机流继续由真实 vegetation patch 消费；
  - 修正 `placeVegetationPatch` 的 floor/ceiling 扫描方向：原版
    `CaveSurface.direction` 为 floor=DOWN、ceiling=UP，旧实现弄反，导致
    floor patch 在实心地面以下扫描后找不到可替换表面；
  - 新增 `TestPaleMossDecoratorPlacesGroundPatch`、
    `TestVegetationPatchFloorAndCeilingOrientation`。

- [x] **/experience 别名（本批）**：`/experience add|set|query` 与 `/xp`
  共享实现与权限节点；新增 `TestExperienceAlias`。

- [x] **/enchant 命令（本批）**：`/enchant <附魔> [等级]` 给主手物品
  附加附魔，校验 `supported_items`；新增 `TestEnchantCommand`。

- [x] **/effect 命令（本批）**：`/effect give|clear <玩家> <效果> [秒] [等级]`，
  支持给予/移除单个效果或清空全部效果。新增 `TestEffectCommand`。

- [x] **/summon 命令（本批）**：`/summon <实体> [x y z]` 生成已支持的
  生物，坐标支持 ~；未知实体给出错误。新增 `TestSummonCommand`。

- [x] **/fill 命令（本批）**：`/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态>
  [keep|replace|destroy]`，支持 ~ 相对坐标、最大 32768 格与 destroy 掉落。
  新增 `TestFillCommand`。

- [x] **/setblock 模式（本批）**：支持 `replace`（默认）/`keep`/`destroy`；
  `destroy` 按战利品表掉落旧方块。新增模式回归断言。

- [x] **/tp 玩家到玩家（本批）**：`/tp <玩家> <目标玩家>` 将前者
  传送到后者所在维度与位置。扩展 `TestTeleportTargetCommand`。

- [x] **/tp 指定目标玩家坐标（本批）**：`/tp <玩家> <x> <y> <z>`
  可把其他在线玩家传送到坐标；新增 `TestTeleportTargetCommand`。

- [x] **/time query 子类型（本批）**：支持 `daytime`/`gametime`/`day`，
  分别输出当日时间、总游戏 tick 与世界天数。新增 `TestTimeQueryVariants`。

- [x] **/xp 目标与 set/query（本批）**：支持 `/xp add|set|query [数量] [玩家]`，
  可修改/查询指定在线玩家经验；新增 `TestXPTargetAndSet`。

- [x] **/tp 相对坐标（本批）**：`/tp <x> <y> <z>` 的每个坐标支持
  `~` 相对当前玩家位置（如 `~2 ~3 ~-1`）；新增网络回归断言。

- [x] **/give 指定目标玩家（本批）**：`/give <物品> [数量] [玩家]`，
  省略数量时默认 1；目标不存在时不发放物品。新增 `TestGiveTarget`。

- [x] **破盾客户端冷却同步（本批）**：新增 Set Cooldown 编码，斧头破盾时
  发送 `minecraft:shield` 100 tick 冷却包，客户端显示盾牌冷却。新增
  `TestEncodeSetCooldown`。

- [x] **细雪锅降雪填充（本批）**：降雪群系最高方块为空炼药锅或
  细雪锅时逐级填充 `powder_snow_cauldron` level 1–3。新增
  `TestSnowCauldronFillsFromSnowfall`。

- [x] **炼药锅玻璃瓶取水（本批）**：手持玻璃瓶右键 water_cauldron 时，
  水位减 1 并把玻璃瓶替换为水瓶；取完最后一格后变为空锅。新增
  `TestCauldronBottleFill`。

- [x] **/gamemode 指定目标玩家（本批）**：`/gamemode <模式> [玩家]` 可修改
  在线玩家模式；目标不存在时不改变任何玩家；命令树改为 greedy 字符串以
  接受第二个参数。新增 `TestGamemodeTarget`。

- [x] **/time 时间后缀（本批）**：`/time set|add` 支持裸数字（tick）
  与 `t`/`s`/`d` 后缀及可选负号；新增 `TestParseTimeTicks`。

- [x] **炼药锅接雨水（本批）**：降雨群系的最高方块为炼药锅时，
  逐级填充 `water_cauldron` level 1–3，满水位不再变化。新增
  `TestCauldronFillsFromRain`。

- [x] **横扫之刃（本批）**：剑、非疾跑且附魔等级 >0 时，对主目标周围
  1×1×1 范围内的其他生物造成 `1 + 攻击力×level/(level+1)` 伤害并施加
  较弱击退；新增 `TestSweepingEdgeHitsNearbyMob`。

- [x] **盾牌格挡击退减免（本批）**：抽出无副作用的 `canBlockDamage`，
  爆炸击退在盾牌格挡时减半；新增 `TestCanBlockDamage`。

- [x] **闪电转化猪为僵尸猪灵（本批）**：新增 `mobZombifiedPiglin` 生物
  类型（不参与自然生成）；闪电范围内的猪被移除并在原位置生成僵尸
  猪灵，广播 Remove Entities 与 Add Entity。新增
  `TestLightningTransformsPig`。

- [x] **斧头破盾（本批）**：玩家用斧头命中格挡中的玩家时，本次伤害被
  盾牌挡住，但盾牌禁用 5 秒；禁用期内 `tryBlockDamage` 返回 false，伤害
  穿透。新增 `TestAxeDisablesShield`。

- [x] **闪电充能苦力怕（本批）**：落雷范围内苦力怕设置 Charged，
  爆炸半径 6/爆心伤害 48（普通为 3/24），并通过元数据索引 17 同步
  Powered 标志；Charged 随 entities.json 持久化。新增
  `TestLightningChargesCreeper`。

- [x] **避雷针引导落雷（本批）**：维护已加载区块的避雷针索引（放置/
  破坏/区块加载/卸载同步），落雷时在 128 格内选择最近避雷针，将雷击
  位置移到避雷针上方并跳过点火。新增 `TestLightningRedirectsToRod`。

- [x] **/weather 时长后缀（本批）**：时长解析支持裸数字（秒）与
  `t`（tick）/ `s`（秒）/ `d`（天）后缀，大小写不敏感，并按原版
  1000000 秒上限截断；新增 `TestParseDurationTicks`。

- [x] **悬挂告示牌 attached 状态（本批）**：立式悬挂告示牌按上方方块
  是否提供完整中心向下支撑设置 attached：完整方块= false，按钮/台阶等
  非完整方块= true，玩家潜行时也置 true；墙式悬挂告示牌不受影响。
  新增 `TestHangingSignAttachedState`。

- [x] **瓶子草双格作物（本批）**：种植时同时放置 lower/upper 两格，
  随机刻与骨粉催熟同步更新上下半格并保持 half 属性；上下任一格被破坏
  由既有 `removeDoublePlantPair` 清理另一半。新增
  `TestPlantAndGrowPitcherCrop`。

- [x] **西瓜/南瓜茎结果（本批）**：茎进入 age=7 后，随机选择水平方向；
  目标为空气且下方属于 `minecraft:dirt` 标签时生成西瓜/南瓜，茎替换为
  指向果实的 `attached_*_stem`；果实被移除后恢复为 age=7 的普通茎。
  新增 `TestStemGrowsFruit`（覆盖 attached 状态与恢复）。

- [x] **可可豆种植与生长（本批）**：可可豆只能贴在水平朝向的丛林原木/
  木块侧面，按点击面设置 facing；随机刻 age<2 时 1/5 概率增长并保留
  facing；骨粉催熟同样保留 facing。新增 `TestPlantCocoaOnJungleLog`。

- [x] **作物种植目标替换（本批）**：种子/作物不再只接受空气，允许替换
  短草、蕨、枯灌木、常见花与雪层；新增
  `TestPlantCropReplacesShortGrass`。

- [x] **出生点搜索的海平面提示修正**：非原版生成器的 `spawnHint` 原要求
  地表高度 `> SeaLevel+1`，导致地表 y=64（海平面 63 上方一格，测试用
  `testGenerator`）被误判为海洋，每次测试/登录都打印
  “未在搜索范围内找到出生点，回退到原点”。现改为 `> SeaLevel`，实际水域
  仍由 `spawnGroundY` 的流体/安全地面检查拒绝；新增
  `TestFindSpawnSurfaceJustAboveSeaLevel`。


## B. Village Jigsaw and FeaturePool Progress（2026-12-09）

- [x] Match all 174 official plains-village Jigsaw pieces.
- [x] Align Beardifier rigid/junction boxes, union-then-expand bounds, and
  float32-squared kernels.
- [x] Execute structure feature_pool_element with the structure random stream.
- [x] Align RandomPatch, state-provider, and BlockPile random consumption.
- [~] Village 16 chunks: 1,735 / 1,572,864; not complete.
- [ ] Align adjusted template material and add cross-chunk FeaturePool region
  results before expecting zero residual.

- [x] Defer rule processors to world placement and honor location_predicate.
- [~] Village 16 chunks: 1,735 / 1,572,864; still non-zero.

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
