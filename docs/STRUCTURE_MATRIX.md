# 结构参考矩阵

参考世界用官方 Java Edition 1.21.11 服务端和种子 4321 生成。
`-only-block` 统计筛选集合的坐标出入。同一坐标上两个不同的选中方块仍计为集合命中。
完整方块状态与实体另由 fixture 回归比较。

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
| 村庄 plains | `gmcs-stage-b-village-isolated/world/region/r.-5.2.mca` | (-136..-133, 73..76) | 2 / 1,572,864（完整方块名对拍） | 174 片段布局已对齐；剩余 flower_plain 差异 |
| 矿洞 mineshaft | `gmcs-b4-official/world/region/r.0.0.mca`、`r.0.1.mca` | (6..14, 29..37) | 1,702 / 7,962,624（筛选集合） | 已补官方隔离参考；生成器仍为近似 |
| 试炼密室 trial_chambers | `gmcs-b4-official/world/region/r.-5.2.mca`、`r.-4.2.mca` | (-133..-125, 66..74) | 0 / 7,962,624（筛选集合） | 官方 273 片段布局逐项一致 |
| 下界要塞 fortress | `gmcs-b4-official/world/DIM-1/region/r.0.0.mca`、`r.0.-1.mca` | (1..11, -1..9) | 0 / 7,929,856（筛选集合） | 本窗口筛选方块集合一致 |
| 要塞 stronghold | `gmcs-b4-official/world/region/r.-3.0.mca`、`r.-3.1.mca` | (-94..-82, 31..43) | 25,402 / 16,613,376（筛选集合） | 已补官方隔离参考；生成器仍为近似 |
| 海底神殿 monument | `gmcs-b4-official/world/region/r.-1.-1.mca`，起点 (-288,-288) | (-21..-15, -21..-15) | 0 / 4,816,896（筛选集合） | 13,569 个选中坐标的方块名也逐项一致 |
| 林地府邸 mansion | `gmcs-b4-official/world/region/r.-4.5.mca`，起点 (-1840,2800) | (-118..-112, 170..180) | 309 / 149,389（完整 BB 方块状态） | 官方 565 片段逐项一致；32 个方块名差异 |
| 远古城市 ancient_city | `gmcs-b4-official/world/region/r.3.2.mca`，起点 (1712,1376) | (102..112, 81..91) | 781 / 11,894,784（筛选集合） | 官方 88 片段布局逐项一致；放置仍有残差 |
| 堡垒遗迹 bastion | `gmcs-b4-official/world/DIM-1/region/r.-1.-1.mca`，起点 (-288,-96) | (-23..-13, -11..-1) | 0 / 7,929,856（筛选集合） | 官方 81 片段布局逐项一致 |
| 末地城 end_city | `gmcs-b4-official/world/DIM1/region/r.1.1.mca`、`r.2.1.mca`，起点 (992,672) | (57..67, 37..47) | 0 / 7,929,856（筛选集合） | 官方 41 片段布局逐项一致 |
| 折跃门 end_gateway | 官方服务端 `/place feature`，末地 (1007,150,687) | (62..63, 42..43)，只比较 3×5×3 放置范围 | 0 / 45（完整方块名及状态） | NBT 出口 (100,50,0)、精确传送标记已核对；自然生成的位置待验证 |


## 结构片段子盒与 ground_level_delta（2026-12-26）

- Beardifier 构造按原版 `eud.a`：以 structure 的 `terrain_adaptation` 作为
  整个 start 的 rigid 调整类型；jigsaw 池片段仅在 `projection=rigid` 时
  进入 rigid，专用生成器片段 `ground_level_delta=0`。
- 矿洞/要塞等专用生成器现在暴露完整 fill 子盒（`structurePiece.beardBoxes`，
  结构缓存持久化为 `beard_boxes`），片段 `origin` 改为实际最小角；stronghold
  带入 `terrain_adaptation=minecraft:bury`。回归
  `TestStrongholdMineshaftBeardifierSubBoxes`。
- 固定种子/原点的 34 个结构家族摘要矩阵由
  `internal/world/vanilla/testdata/structure_reference_matrix.txt` 锁定；
  mineshaft/stronghold origin 修正后摘要已同步更新。官方逐方块残差矩阵仍
  以本文件上表及以下复现命令为准（本次未重新生成官方参考世界）。

## Beardifier 对比

村庄 2026-12-06 历史对比（随后模板空气修复后的旧记录为 1,735）：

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
> `tick freeze` 生成隔离参考后，历史残差为 **13 / 1,572,864**。同时把官方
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
> 最新代码已复跑同一隔离参考。开启 Beardifier 时残差降为 **2 / 1,572,864**，
> 关闭时为 **8,597 / 1,572,864**。
> `(-2137,77,1211)` 官方 cornflower、gmcs air；`(-2134,77,1217)` 官方 air、
> gmcs dandelion。两处均落在 flower_plain FeaturePool，第一处涉及跨区块写入。
>
> 在该默认参考上用 `-features=false -carvers=false -ore-veins=false -structures=true`
测试 Beardifier，开启时 84,913 / 1,572,864，关闭时 92,616 / 1,572,864。
两个数字都包含地物、雕刻器与矿脉的差异。用无结构底图和模板方块名筛选后，
方块集合出入 92 处，另有 84,723 处因底图不一致而跳过。最新隔离参考见上文。

随后使用同一版本的官方数据包关闭群系地物、雕刻器和矿脉，并冻结游戏刻生成
`(-136..-133,73..76)`。该隔离参考的历史结构差异为 Beardifier 开启 **13 / 1,572,864**，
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

2026-12-21 使用官方 1.21.11 服务器 jar（seed 4321，关闭群系地物、雕刻器和矿脉，
`tick freeze`，固定 forceload 窗口）生成下列结构参考区块。vancmp 使用
`-features=false -carvers=false -ore-veins=false -structures=true -beard=true`，
并用 `-only-block` 筛选结构方块集合：
- 海底神殿 `(-21..-15,-21..-15)`：0 / 4,816,896，官方与 gmcs 选中坐标均为 13,569。
- 林地府邸 `(-118..-112,170..180)`：完整 BB fixture 为 309 / 149,389 个状态差异，
  其中 32 个方块名差异。
- 远古城市 `r.3.2`：781 / 11,894,784；堡垒遗迹 `DIM-1/r.-1.-1`：0 / 7,929,856。
- 末地城 `DIM1/r.1.1` 与 `r.2.1`：0 / 5,046,272 和 0 / 2,883,584。
- 试炼密室 `r.-5.2` 与 `r.-4.2`：0 / 4,423,680 和 0 / 3,538,944。
- 下界要塞 `DIM-1/r.0.0` 与 `r.0.-1`：0 / 7,208,960 和 0 / 720,896。
- 矿洞 `r.0.1` 与 `r.0.0`：1,342 / 5,308,416 和 360 / 2,654,208。
- 要塞 `r.-3.0`（z=31）与 `r.-3.1`（z=32..43）：0 / 1,277,952 和 25,402 / 15,335,424。
`list_pool_element`（pillager_outpost/towers）此前未解析直接子元素数组且
放置阶段跳过子模板，现已按官方顺序展开并放置全部子模板
（`TestListPoolElementChildrenMaterializeAndPlace`）。

2026-12-18 新增家族内容覆盖测试 `TestStructureFamilyContentCoverage`：
海底神殿（结构方块、金块、远古守卫者）、林地府邸（房间、走廊、入口和方块实体）、
远古城市/试炼密室/堡垒遗迹（jigsaw 展开、模板片段、方块实体和战利品引用）。

仍缺：从完整官方区块逐方块验证告示牌文本、刷怪笼实体、箱子战利品 RNG、
processor 随机种子与原版逐字节对拍，以及结构逐方块验收。结构起点在真实
服务器重启后的“读盘而非重建/不重复”已由 2026-12-10 的 store 重启测试覆盖，
但尚未与原版区块 NBT 互读。

## 复现命令

### 官方隔离世界

从官方 1.21.11 服务端内层 jar 复制 `data/minecraft/worldgen/biome/*.json` 和
`data/minecraft/worldgen/noise_settings/{overworld,nether,end}.json` 到新世界的
`world/datapacks/terrain`，保留 `data/minecraft/worldgen` 下的目录结构。
将每个 biome 的 `features` 改成 11 个空列表、`carvers` 改成空列表。
将三个 noise settings 的 `ore_veins_enabled` 改成 `false`。结构、模板池与 processor 均取自 vanilla。
实际参考数据包的 `pack.mcmeta` 使用 `pack_format: 81`，由 1.21.11 服务端成功载入。

```properties
level-name=world
level-seed=4321
level-type=minecraft\:normal
generate-structures=true
initial-enabled-packs=vanilla,file/terrain
view-distance=4
simulation-distance=4
```

运行 `java -Xmx2G -jar server.jar nogui`。控制台执行 `datapack list enabled` 检查启用列表，
然后执行 `tick freeze`。逐个加载以下窗口，等区块生成到 `minecraft:full` 并执行
`save-all flush`。最后执行 `stop`。下列方块坐标按参考日志中的强加载区块范围换算。

```text
forceload add -2176 1168 -2128 1231
forceload add -1904 2704 -1729 2911
forceload add -336 -336 -225 -225
forceload add 1632 1296 1807 1471
forceload add -1504 496 -1297 703
execute in minecraft:the_nether run forceload add -368 -176 -193 -1
execute in minecraft:the_nether run forceload add 16 -16 191 159
execute in minecraft:the_end run forceload add 912 592 1087 767
forceload add -2128 1056 -1985 1199
forceload add 96 464 239 607
```

折跃门另用同一隔离数据包生成新世界，在冻结状态下执行下面两条命令并保存。
从 `DIM1/region/r.1.1.mca` 读出中心 3×5×3 的完整方块状态，以及中心方块实体的
`exit_portal`、`ExactTeleport`。`TestEndGatewayVanillaFeature` 比较这 45 个方块和出口字段。

```text
execute in minecraft:the_end run forceload add 992 672 1023 703
execute in minecraft:the_end run place feature minecraft:end_gateway_return 1007 150 687
```

### 区块对拍

村庄使用独立的隔离世界目录。下例从仓库根目录运行，`REF` 和 `VILLAGE` 指向两份参考的 `world` 目录。

```bash
go run ./tools/vancmp \
  -mca "$VILLAGE/region/r.-5.2.mca" \
  -seed 4321 -limit 100 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -ore-veins=false -structures=true -beard=true \
  -diff-out village.tsv
go run ./tools/vancmp \
  -mca "$REF/region/r.-1.-1.mca" \
  -seed 4321 -limit 1024 \
  -cx-min -21 -cx-max -15 -cz-min -21 -cz-max -15 \
  -features=false -carvers=false -ore-veins=false -structures=true -beard=true \
  -only-block prismarine,prismarine_bricks,dark_prismarine,sea_lantern,sponge,wet_sponge,gold_block \
  -block-out monument.blocks -diff-out monument.tsv
```

其余结构沿用神殿命令，替换为上表的 MCA、范围与下表的 `-only-block`。
分别为下界和末地传入 `-dimension nether` 或 `-dimension end`，跨 region 窗口对每个 MCA 各跑一次。
`-block-out` 可用于对比选中坐标上的具体方块名。

| 家族 | `-only-block` |
| --- | --- |
| 远古城市 | `reinforced_deepslate,soul_lantern,sculk_catalyst,sculk_shrieker,chiseled_deepslate,deepslate_bricks` |
| 堡垒遗迹 | `blackstone,polished_blackstone,polished_blackstone_bricks,cracked_polished_blackstone_bricks,chiseled_polished_blackstone,gilded_blackstone,gold_block` |
| 末地城 | `end_rod,end_stone_bricks,magenta_stained_glass,purpur_block,purpur_pillar,purpur_slab,purpur_stairs` |
| 试炼密室 | `tuff_bricks,polished_tuff,chiseled_tuff,chiseled_tuff_bricks,trial_spawner,vault,copper_bulb` |
| 下界要塞 | `nether_bricks,nether_brick_fence,nether_brick_stairs,spawner,nether_wart` |
| 矿洞 | `oak_planks,oak_fence,rail,cobweb,spawner` |
| 要塞 | `stone_bricks,mossy_stone_bricks,cracked_stone_bricks,stone_brick_stairs,stone_brick_slab,bookshelf,end_portal_frame,iron_bars,spawner` |

府邸的主要验收使用 `go test ./internal/world/vanilla -run '^TestMansionVanillaBlocks$' -v -count=1`。
fixture 来自官方结构起点的 565 个 `Children` 和其包围盒内所有方块状态，
包围盒从 `(-1900,62,2788)` 开始，尺寸 `79×31×61`。
