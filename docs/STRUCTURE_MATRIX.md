# 结构参考矩阵

参考种子：4321。参考世界来自 `tmp-mcref/server`（官方 1.21.11 服务端）。
本文件只记录有可复现命令的条目；没有完整区块参考的条目明确写为 blocked，
不能把“结构能生成”当作“逐方块对齐”。

> 2026-12-10 起生产默认放置结构（此前 `structuresEnabled` 默认 false，
> 服务器实际不放置结构、`structure_starts` 也不创建）；本表残差仍以
> vancmp 的 `-structures=true` 参考为准。启用结构会改变新生区块，已有
> 区块不会回溯。

vancmp 参数基准：

```text
-features=false -carvers=false -ore-veins=false -structures=true
```

## 当前结果

| 家族 | 参考世界/区域 | 区块范围 | 残差 | 状态 |
| --- | --- | --- | ---: | --- |
| 村庄 plains | `refstruct/region/r.-5.2.mca` | (-136..-133, 73..76) | 13 / 1,572,864（隔离参考） | 布局已对齐；bell 已精确对齐（2026-12-09 模板空气修复后；旧 3,221） |
| 矿洞 mineshaft | `refdefault/region/r.0.1.mca` | (8..11, 31..34) | 62,938 / 884,736 | 不可采信：参考世界含其他结构/地物，需专门结构参考 |
| 试炼密室 trial_chambers | `refstruct/region/r.-5.2.mca` | (-130..-127, 69..72) | 0 / 0 | blocked：参考区块 status=structure_starts，不是 full |
| 下界要塞 fortress | `refcurrent/world/DIM-1/region/r.-1.0.mca` | (-10..-7, 0..3) | 0 / 0 | blocked：参考区块未到 full |
| 要塞 stronghold | 无 | - | - | 缺参考 |
| 海底神殿 monument | 官方 1.21.11 参考（seed 4321，`(-288,-288)`，`refserver/world/region/r.-1.-1.mca`） | (-21..-15, -21..-15) | 15,484 / 4,816,896（结构方块集合对拍） | 已有官方参考；当前程序化布局仍为近似 |
| 林地府邸 mansion | 官方 1.21.11 参考（seed 4321，`(-1840,2800)`，`refserver/world/region/r.-4.5.mca`） | (-118..-112, 170..180) | 83,329 / 7,569,408（结构方块集合对拍） | 已有官方参考；当前布局仍为近似 |
| 远古城市 ancient_city | 无 | - | - | 缺参考 |
| 堡垒遗迹 bastion | 无 | - | - | 缺参考 |
| 末地城 end_city | `refend7` 尚未提取结构坐标 | - | - | 缺参考 |
| 折跃门 end_gateway | 无 | - | - | 缺参考 |

## Beardifier 对比

村庄 2026-12-06 历史对比（随后模板空气修复后的记录为 1,735）：

```text
-beard=true   3,221 / 1,572,864
-beard=false   9,960 / 1,572,864
```

### 阶段 B 村庄样本

用官方 1.21.11、种子 4321、原版地物和雕刻器重新生成 `(-136..-133,73..76)`。
`r.-5.2.mca` 的 SHA-256 为 `98ac288f72fd483cb0614babd46b6c64d756a6bb947756d6f5c10808a5720c0d`。
官方与 gmcs 在 `(-136,73)` 都生成 174 个片段。回归锁定中心喷泉、钟的坐标，以及
街道 `crossroad_03` 的旋转和模板包围盒。原版 `PoolElementStructurePiece` 在展开时使用
扩展碰撞盒，在读取存档时从模板重建包围盒。

> 2026-12-19 重新用官方 1.21.11、seed 4321、关闭群系地物/雕刻器/矿脉并
> `tick freeze` 生成隔离参考后，残差复现为 **13 / 1,572,864**。同时把官方
> 区块 NBT 的 174 个 `Children` 与 gmcs `StructureStart` 全量对比：模板名、
> PosX/Y/Z、BB 尺寸、rotation 全部一致，回归见
> `internal/world/vanilla/b4_village_full_layout_test.go`。
> 13 处残差已拆分：2 处 FeaturePool oak 下方 dirt/grass、9 处 FeaturePool
> `pile_hay` 位置、2 处 FeaturePool flower。jigsaw 布局/片段包围盒本身已不是
> 当前残差来源；剩余问题在 `StructureStart.placeInChunk` 共享随机流下
> template/processor/loot 与 FeaturePoolElement 的消费顺序。
>
> 2026-12-21 已按 1.21.11 反编译对齐该共享随机流：`placeStructurePieces`
> 只处理与当前区块相交的片段；模板放置时当前区块内每个带 NBT 的
> `RandomizableContainer` 方块实体（chest/trapped_chest/barrel/shulker box/
> hopper/dispenser/dropper/crafter/decorated_pot）按模板方块顺序消耗一次
> `nextLong`，与官方 `StructureTemplate.placeInWorld` 写入 `LootTableSeed`
> 的消耗一致；回归为 `TestTemplateSharedRandomConsumesRandomizableContainerOnce`
> 与 `TestPlaceStructurePiecesSkipsNonIntersectingPieceSharedRandom`。
> 官方隔离参考世界需用最新代码复跑后才能更新上面的 13 处残差数字（尚未重跑）。
>
> 在该默认参考上用 `-features=false -carvers=false -ore-veins=false -structures=true`
测试 Beardifier，开启时 84,913 / 1,572,864，关闭时 92,616 / 1,572,864。
两个数字都包含地物、雕刻器与矿脉的差异。用无结构底图和模板方块名筛选后，
方块集合出入 92 处，另有 84,723 处因底图不一致而跳过。村庄隔离参考仍需复跑。

随后使用同一版本的官方数据包关闭群系地物、雕刻器和矿脉，并冻结游戏刻生成
`(-136..-133,73..76)`。该隔离参考的结构差异为 Beardifier 开启 **13 / 1,572,864**，
关闭 **8,607 / 1,572,864**。剩余开启 Beardifier 的差异包括两处地表 dirt/grass、
村庄 FeaturePool 的 hay block 方向，以及两处花草。该结果不能替代完整结构家族矩阵。

## Processor、方块实体与持久化

已由单元/结构测试覆盖：

```text
TestProcessorListApplied
TestProcessorListDataCoverage
TestGenerateBlockEntityFromLootTableNBT
TestLootTableEvaluatesEndCityTreasure
TestTemplateLootTableBlockEntity
TestGeneratedBlockEntityParsesSpawnerAndSign
TestTemplatePlacementBlockEntities
TestNetherFortressBuildsBridgeSpawnerAndWart
TestStructureStartStoreRoundTrip
TestStructureStartCacheReloads
TestStructureContentCoverageProcessorTypes
TestStructureContentCoverageProcessorRuntime
TestStructureContentCoverageProcessorListsApply
TestStructureContentCoverageBlockEntityTypes
TestStructureContentCoverageSpawnerRoundTrip
TestStructureContentCoverageSignRoundTrip
TestStructureContentCoverageLootReferences
TestStructureStartRestartPreservesGeneratedStart
TestStructureStartRestartTemplatePiecesKeepMaterializedLoot
TestStructureStartRestartAfterCacheEviction
TestStructureStartRestartReadsDiskInsteadOfRebuilding
TestWorldStructureStartCacheSurvivesRestart
```

2026-12-10 新增的数据驱动覆盖：processor_type 数据↔运行时双向校验、
1202 个模板方块实体分类、刷怪笼/告示牌往返、34 张战利品表引用；
并修复了 1.21 模板告示牌 `front_text.messages` 为 NBT compound 时文本
被清空的问题。

2026-12-21 使用官方 1.21.11 服务器 jar（seed 4321，默认生成开关）生成
海底神殿 `(-288,-288)` 与林地府邸 `(-1840,2800)` 参考区块，并分别对
结构方块集合做逐方块对拍：
- 海底神殿 `(-21..-15,-21..-15)`：15,484 / 4,816,896（结构方块集合；
  `-only-block` 过滤 prismarine/dark_prismarine/sea_lantern/sponge/gold_block
  及对应 stairs/slab）。
- 林地府邸 `(-118..-112,170..180)`：83,329 / 7,569,408（结构方块集合；
  `-only-block` 过滤 dark_oak/birch/oak 的 planks/log/stairs/fence/door/slab/
  trapdoor/pressure_plate、glass_pane、carpet、cobblestone、bookshelf 等）。
这些数字表明程序化/近似布局尚未与原版逐方块一致；参考世界与命令已固定，
后续改动应以此为基础收敛到 0。
`list_pool_element`（pillager_outpost/towers）此前未解析直接子元素数组且
放置阶段跳过子模板，现已按官方顺序展开并放置全部子模板
（`TestListPoolElementChildrenMaterializeAndPlace`）。

2026-12-18 新增家族内容覆盖测试 `TestStructureFamilyContentCoverage`：
海底神殿（程序化方块/箱子战利品）、林地府邸（1x1 房间、走廊、入口、
方块实体）、远古城市/试炼密室/堡垒遗迹（jigsaw 展开、模板片段、方块
实体/战利品引用）。该测试只锁定内容存在性，不替代下方“缺参考”家族
的官方逐方块对拍。

仍缺：从完整官方区块逐方块验证告示牌文本、刷怪笼实体、箱子战利品 RNG、
processor 随机种子与原版逐字节对拍，以及结构逐方块验收。结构起点在真实
服务器重启后的“读盘而非重建/不重复”已由 2026-12-10 的 store 重启测试覆盖，
但尚未与原版区块 NBT 互读。

## 复现命令

村庄：

```bash
go run ./tools/vancmp \
  -mca tmp-mcref/server/refstruct/region/r.-5.2.mca \
  -seed 4321 -limit 100 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -ore-veins=false -structures=true
```

关闭 Beardifier 对比：

```bash
... -structures=true -beard=false
```
