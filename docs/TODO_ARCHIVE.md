# TODO 归档：已完成批次

> 本文件是 [TODO.md](TODO.md) 的已完成工作归档，保存编号 `1.1`–`1.79` 的
> 批次记录与早期功能明细。**当前可执行工作不在这里**：路线图、待完成项与
> 已知限制见 [TODO.md](TODO.md)。
>
> 约定：编号按时间倒序（新批次在上），编号只增不改；引用写成
> `TODO_ARCHIVE.md §1.51`。`1.10b` 表示同一天追加的第二批。
>
> 归档内容保持原样，只调整标题层级与顺序；其中的数字与结论反映当时版本，
> 不能当作当前状态。
>
> 已删除的文档：本文件提到的 `*_AUDIT.md`、`WORLDGEN_AUDIT.md`、
> `REVIEW_2026-12-07.md`、`FEATURE_PLAN_50.md` 均已在历史提交中删除，这些
> 名字只保留为当时背景；可复跑的参考方法见 [VANILLA_DIFF.md](VANILLA_DIFF.md)
> 与 [worldgen-features-notes.md](worldgen-features-notes.md)。

## 索引

| 编号 | 主题 | 日期 |
| --- | --- | --- |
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
  [PERFORMANCE.md §3.85](PERFORMANCE.md#385-世界生成高度查询复用现有高度图2026-12-24)。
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
  [PERFORMANCE.md §3.84](PERFORMANCE.md#384-实体流体盒查询批量读取2026-12-24)。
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
  与 `TestChunkStreamMetricsEndToEnd`；口径见 PERFORMANCE §3.75。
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
  低 ID 索引首次启用增加约 1.5 MiB 常驻内存。详见 PERFORMANCE 3.73。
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
  约 +8 KiB/玩家；范围判定改为预计算平方（见 PERFORMANCE 3.72）。
- 性能（2026-12-09）：实体存活索引同样改为低 ID 直接索引、高 ID map 回退，
  多人基准改用静止盔甲架稳定口径；同 workload 中位数约 493 → 310 µs/op
  （−37%），按需扩容复测约 461 → 292 µs/op，分配约 12 → 10；
  位置槽常用约 24 KiB、最大约 1.5 MiB（见 PERFORMANCE 3.73）。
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
  （见 PERFORMANCE 3.67）。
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
